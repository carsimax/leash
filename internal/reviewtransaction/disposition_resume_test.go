package reviewtransaction

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// quarantineDirsFor lists the quarantine directories of lineage under base.
// A missing quarantine root means none.
func quarantineDirsFor(t *testing.T, base, lineage string) []string {
	t.Helper()
	root := filepath.Join(base, "quarantine")
	entries, err := os.ReadDir(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatalf("read %s: %v", root, err)
	}
	var dirs []string
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), lineage+"-") {
			dirs = append(dirs, entry.Name())
		}
	}
	return dirs
}

// residueFilesFor reads the residue files of the single quarantine entry of
// lineage. The reclaim record is skipped on purpose: it carries a timestamp.
func residueFilesFor(t *testing.T, base, lineage string) map[string]string {
	t.Helper()
	dirs := quarantineDirsFor(t, base, lineage)
	if len(dirs) != 1 {
		t.Fatalf("lineage %s has quarantine entries %v, want exactly one", lineage, dirs)
	}
	residueDir := filepath.Join(base, "quarantine", dirs[0], "residue")
	entries, err := os.ReadDir(residueDir)
	if err != nil {
		t.Fatalf("read %s: %v", residueDir, err)
	}
	files := map[string]string{}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		files[entry.Name()] = string(readFileBytes(t, filepath.Join(residueDir, entry.Name())))
	}
	return files
}

func requireQuarantineCount(t *testing.T, base, lineage string, want int) {
	t.Helper()
	if got := quarantineDirsFor(t, base, lineage); len(got) != want {
		t.Fatalf("lineage %s has %d quarantine entries %v, want %d", lineage, len(got), got, want)
	}
}

func requireCommittedSeed(t *testing.T, record CompactReclaimRecord, seed string) {
	t.Helper()
	if record.Status != CompactReclaimCommitted {
		t.Fatalf("Status = %q, want %q", record.Status, CompactReclaimCommitted)
	}
	if record.LineageID != seed {
		t.Fatalf("LineageID = %q, want seed %q", record.LineageID, seed)
	}
}

func lastClosureMember(plan AuthorityDispositionPlan) string {
	return plan.Closure[len(plan.Closure)-1]
}

// restampDispositionPlan copies plan with a different digest and a binding
// re-issued for that digest.
func restampDispositionPlan(plan AuthorityDispositionPlan, digest string) AuthorityDispositionPlan {
	copied := plan
	copied.PlanDigest = digest
	copied.Authorization = authorityDispositionAuthorizationBinding(copied)
	return copied
}

func TestAuthorityDispositionResumeSkipsCommittedAndFinishesPrepared(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	plan, child, grandchild := buildThreeNodeClosure(t, repo, "resume")
	seed := lastClosureMember(plan)
	base := authorityBaseOfRepo(t, repo)

	injected, restore := injectReclaimFault(t, compactReclaimPhaseCommitted, grandchild.State.LineageID, false,
		"injected interruption after grandchild commits")
	if _, err := executeAuthorityDisposition(ctx, repo, plan); !errors.Is(err, injected) {
		t.Fatalf("interrupted execute: err = %v, want the injected error", err)
	}
	requireQuarantineCount(t, base, grandchild.State.LineageID, 1)

	restore()
	record, err := executeAuthorityDisposition(ctx, repo, plan)
	if err != nil {
		t.Fatalf("resumed execute: %v", err)
	}
	requireCommittedSeed(t, record, seed)
	for _, lineage := range []string{grandchild.State.LineageID, child.State.LineageID, seed} {
		requireQuarantineCount(t, base, lineage, 1)
	}
	requireRetainedGraphValid(t, repo)
}

func TestAuthorityDispositionResumeNeverReprocessesCommittedNode(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	plan, _, grandchild := buildThreeNodeClosure(t, repo, "no-reprocess")
	base := authorityBaseOfRepo(t, repo)
	source := filepath.Join(base, "v2", grandchild.State.LineageID)

	injected, restore := injectReclaimFault(t, compactReclaimPhaseCommitted, grandchild.State.LineageID, true,
		"injected interruption after grandchild commits")
	if _, err := executeAuthorityDisposition(ctx, repo, plan); !errors.Is(err, injected) {
		t.Fatalf("interrupted execute: err = %v, want the injected error", err)
	}
	requirePathAbsent(t, source)

	restore()
	if _, err := executeAuthorityDisposition(ctx, repo, plan); err != nil {
		t.Fatalf("resumed execute: %v", err)
	}
	requirePathAbsent(t, source)
}

func TestAuthorityDispositionResumeAmbiguousResidueRefusesPerNode(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	plan, _, grandchild := buildThreeNodeClosure(t, repo, "ambiguous")
	base := authorityBaseOfRepo(t, repo)

	injected, restore := injectReclaimFault(t, compactReclaimPhaseRenamed, grandchild.State.LineageID, false,
		"injected interruption after grandchild residue rename")
	if _, err := executeAuthorityDisposition(ctx, repo, plan); !errors.Is(err, injected) {
		t.Fatalf("interrupted execute: err = %v, want the injected error", err)
	}
	restore()

	requireQuarantineCount(t, base, grandchild.State.LineageID, 1)
	// Bring the source back so both the source and the renamed residue exist.
	if err := os.MkdirAll(filepath.Join(base, "v2", grandchild.State.LineageID), 0o755); err != nil {
		t.Fatalf("recreate grandchild source: %v", err)
	}
	_, err := executeAuthorityDisposition(ctx, repo, plan)
	if err == nil || !strings.Contains(err.Error(), "ambiguous prepared residue state") {
		t.Fatalf("resume over ambiguous residue: err = %v, want an ambiguous prepared residue state refusal", err)
	}
}

func TestAuthorityDispositionResumeDigestMismatchRefusesNamingQuarantinePath(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	plan, _, grandchild := buildThreeNodeClosure(t, repo, "digest-mismatch")

	injected, restore := injectReclaimFault(t, compactReclaimPhaseCommitted, grandchild.State.LineageID, false,
		"injected interruption after grandchild commits")
	if _, err := executeAuthorityDisposition(ctx, repo, plan); !errors.Is(err, injected) {
		t.Fatalf("interrupted execute: err = %v, want the injected error", err)
	}
	restore()

	drifted := restampDispositionPlan(plan, "sha256:a-completely-different-plan-digest-simulating-drift")
	_, err := executeAuthorityDisposition(ctx, repo, drifted)
	if err == nil {
		t.Fatal("resume under a different plan digest succeeded")
	}
	message := err.Error()
	for _, want := range []string{grandchild.State.LineageID, "quarantine"} {
		if !strings.Contains(message, want) {
			t.Fatalf("refusal %q does not mention %q", message, want)
		}
	}
	for _, promise := range []string{"will ship", "will land", "scheduled for"} {
		if strings.Contains(message, promise) {
			t.Fatalf("refusal %q makes a delivery promise with %q", message, promise)
		}
	}
}

func TestAuthorityDispositionResumeStalePlanRefusesNotProceeds(t *testing.T) {
	repo := initSnapshotRepo(t)
	plan, child, grandchild := buildThreeNodeClosure(t, repo, "stale-plan")
	base := authorityBaseOfRepo(t, repo)

	stale := restampDispositionPlan(plan, "sha256:stale-plan-digest-does-not-match-current-graph-state")
	if _, err := executeAuthorityDisposition(context.Background(), repo, stale); !errors.Is(err, ErrConcurrentUpdate) {
		t.Fatalf("execute a stale plan: err = %v, want ErrConcurrentUpdate", err)
	}
	for _, lineage := range []string{grandchild.State.LineageID, child.State.LineageID, lastClosureMember(plan)} {
		requireQuarantineCount(t, base, lineage, 0)
	}
}

func TestRepairAuthorityDispositionResumesThroughPublicEntrypoint(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	plan, _, grandchild := buildThreeNodeClosure(t, repo, "public-resume")
	repair := func() (CompactReclaimRecord, error) {
		return RepairAuthorityDisposition(ctx, repo, plan.PlanDigest, plan.AuthorityInventoryRevision,
			plan.Actor, plan.Reason, plan.Authorization)
	}

	injected, restore := injectReclaimFault(t, compactReclaimPhaseCommitted, grandchild.State.LineageID, false,
		"injected interruption after grandchild commits")
	if _, err := repair(); !errors.Is(err, injected) {
		t.Fatalf("interrupted repair: err = %v, want the injected error", err)
	}

	restore()
	record, err := repair()
	if err != nil {
		t.Fatalf("resumed repair: %v", err)
	}
	requireCommittedSeed(t, record, lastClosureMember(plan))
}

func TestAuthorityDispositionResumeRefusesForgedAuthorization(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	plan, child, grandchild := buildThreeNodeClosure(t, repo, "forged-resume")
	base := authorityBaseOfRepo(t, repo)

	injected, restore := injectReclaimFault(t, compactReclaimPhaseCommitted, grandchild.State.LineageID, false,
		"injected interruption after grandchild commits")
	if _, err := executeAuthorityDisposition(ctx, repo, plan); !errors.Is(err, injected) {
		t.Fatalf("interrupted execute: err = %v, want the injected error", err)
	}
	restore()

	forged := plan
	forged.Actor = "attacker"
	forged.Authorization = "garbage authorization forged by an attacker"
	_, err := executeAuthorityDisposition(ctx, repo, forged)
	if err == nil || !strings.Contains(err.Error(), "authorization does not bind") {
		t.Fatalf("resume with a forged authorization: err = %v, want an authorization does not bind refusal", err)
	}
	requireQuarantineCount(t, base, child.State.LineageID, 0)
	requireQuarantineCount(t, base, lastClosureMember(plan), 0)
	requireQuarantineCount(t, base, grandchild.State.LineageID, 1)
}

// resumeMatrixFixture is one repository holding a witness lineage and a
// three-node closure built after it.
type resumeMatrixFixture struct {
	repo         string
	plan         AuthorityDispositionPlan
	child        CompactRecord
	grandchild   CompactRecord
	witnessStore CompactStore
}

func buildResumeMatrixFixture(t *testing.T, suffix string) resumeMatrixFixture {
	t.Helper()
	repo := initSnapshotRepo(t)
	witness := newCompactTestState(t, repo, "matrix-witness-"+suffix)
	writeRawAuthority(t, repo, witness)
	witnessStore := openAuthoritativeStore(t, repo, witness.LineageID)
	plan, child, grandchild := buildThreeNodeClosure(t, repo, suffix)
	return resumeMatrixFixture{repo: repo, plan: plan, child: child, grandchild: grandchild, witnessStore: witnessStore}
}

func (fixture resumeMatrixFixture) members() map[string]string {
	return map[string]string{
		"grandchild": fixture.grandchild.State.LineageID,
		"child":      fixture.child.State.LineageID,
		"seed":       lastClosureMember(fixture.plan),
	}
}

func TestAuthorityDispositionResumeCrashPositionMatrix(t *testing.T) {
	roles := []string{"grandchild", "child", "seed"}
	for _, phase := range []string{compactReclaimPhasePrepared, compactReclaimPhaseCommitted} {
		for _, role := range roles {
			t.Run(phase+"-"+role, func(t *testing.T) {
				ctx := context.Background()
				suffix := "matrix-" + phase + "-" + role

				// Control: an uninterrupted run gives the expected residue.
				control := buildResumeMatrixFixture(t, suffix)
				if _, err := executeAuthorityDisposition(ctx, control.repo, control.plan); err != nil {
					t.Fatalf("control execute: %v", err)
				}
				controlBase := authorityBaseOfRepo(t, control.repo)
				controlResidue := map[string]map[string]string{}
				for memberRole, lineage := range control.members() {
					controlResidue[memberRole] = residueFilesFor(t, controlBase, lineage)
				}

				// Experiment: the same lineages in a fresh repository, crashed once.
				experiment := buildResumeMatrixFixture(t, suffix)
				witnessBefore := readFileBytes(t, experiment.witnessStore.StatePath())
				members := experiment.members()
				injected, restore := injectReclaimFault(t, phase, members[role], true,
					"injected crash at "+phase+"/"+role)
				if _, err := executeAuthorityDisposition(ctx, experiment.repo, experiment.plan); !errors.Is(err, injected) {
					t.Fatalf("interrupted execute: err = %v, want the injected error", err)
				}

				restore()
				record, err := executeAuthorityDisposition(ctx, experiment.repo, experiment.plan)
				if err != nil {
					t.Fatalf("resumed execute: %v", err)
				}
				requireCommittedSeed(t, record, members["seed"])
				base := authorityBaseOfRepo(t, experiment.repo)
				for _, lineage := range members {
					requireQuarantineCount(t, base, lineage, 1)
				}
				requireRetainedGraphValid(t, experiment.repo)

				for memberRole, lineage := range members {
					got := residueFilesFor(t, base, lineage)
					want := controlResidue[memberRole]
					if len(got) != len(want) {
						t.Fatalf("%s residue has %d files, control has %d", memberRole, len(got), len(want))
					}
					for name, content := range want {
						if got[name] != content {
							t.Fatalf("%s residue file %s differs from the control run", memberRole, name)
						}
					}
				}
				if witnessAfter := readFileBytes(t, experiment.witnessStore.StatePath()); string(witnessAfter) != string(witnessBefore) {
					t.Fatal("the witness lineage changed across the interrupted closure")
				}
			})
		}
	}
}
