package cli

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	rt "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Correction-chain fixtures shared by the correction and recovery tests of
// this package and by other units. Their names and signatures are a contract:
// other test files call them unchanged.

// k17StatusTargetSelectors returns the STATUS flags that re-describe the
// frozen target of an authority, so a STATUS read lands on that same target.
func k17StatusTargetSelectors(t *testing.T, initial rt.Snapshot) []string {
	t.Helper()
	staged := initial.Projection == rt.ProjectionStaged
	switch initial.Kind {
	case rt.TargetCurrentChanges:
		if staged {
			return []string{"--projection", "staged"}
		}
		return nil
	case rt.TargetBaseDiff:
		return []string{"--base-ref", initial.BaseTree, "--committed-only"}
	case rt.TargetBaseWorkspaceOverlay:
		flags := []string{"--base-ref", initial.BaseTree, "--workspace-overlay"}
		if staged {
			flags = append(flags, "--projection", "staged")
		}
		return flags
	default:
		t.Fatalf("unsupported correction authority target kind %q", initial.Kind)
		return nil
	}
}

// captureCorrectionPlanFromCurrentStatus drives a correction_required lineage
// through the provider-facing path: it reads the STATUS the agent would read
// (corroborating refuter claims first when the lineage still reviews), checks
// that STATUS asks for a correction plan, and captures that plan with the
// given forecast through the exact rendered argument tokens.
func captureCorrectionPlanFromCurrentStatus(t *testing.T, cwd, lineage string, correctionLines int) {
	t.Helper()
	ctx := context.Background()

	root, err := rt.SnapshotBuilder{Repo: cwd}.ResolveRepositoryRoot(ctx)
	if err != nil {
		t.Fatalf("resolve correction repository root for STATUS: %v", err)
	}
	_, record, err := discoverCompactFacadeReview(ctx, root, lineage, false)
	if err != nil {
		t.Fatalf("discover correction authority for STATUS: %v", err)
	}
	if record.State.State == rt.StateReviewing {
		corroborateRefuterClaimsForTest(t, root, lineage)
		if _, record, err = discoverCompactFacadeReview(ctx, root, lineage, false); err != nil {
			t.Fatalf("discover corroborated correction authority: %v", err)
		}
	}

	initial := record.State.InitialSnapshot
	args := []string{"status", "--cwd", cwd, "--contract", ReviewIntegrationContractV2, "--next-transition", "--lineage", lineage}
	args = append(args, k17StatusTargetSelectors(t, initial)...)

	inventory, digest, err := rt.SnapshotBuilder{Repo: root}.IntendedUntrackedInventory(ctx)
	if err != nil {
		t.Fatalf("discover correction untracked inventory for STATUS: %v", err)
	}
	if len(inventory) > 0 {
		scope := "exclude"
		if len(initial.IntendedUntracked) > 0 {
			scope = "select"
		}
		args = append(args, "--untracked-scope", scope, "--expected-untracked-inventory", digest)
		for _, path := range initial.IntendedUntracked {
			args = append(args, "--intended-untracked", path)
		}
	}

	var out bytes.Buffer
	if err := RunReview(args, &out); err != nil {
		t.Fatalf("read correction-plan STATUS: %v\n%s", err, out.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	if err := status.Validate(); err != nil {
		t.Fatalf("correction-plan STATUS failed validation: %v", err)
	}

	next := status.NextTransition
	offersPlan := next != nil && next.Kind == reviewNextTransitionCollect &&
		next.ReasonCode == "correction_plan_required" && next.CorrectionRequest != nil &&
		next.Collect != nil && len(next.Collect.Inputs) == 1 &&
		next.Collect.Inputs[0].CaptureOperation == "review.capture-correction-plan"
	if !offersPlan {
		t.Fatalf("correction-plan STATUS = %+v", next)
	}

	capture := append(reviewTransitionInputTokens(t, cwd, next.Collect.Inputs[0]), "--correction-lines", strconv.Itoa(correctionLines))
	if err := RunReviewCaptureCorrectionPlan(capture, &bytes.Buffer{}); err != nil {
		t.Fatalf("capture current correction plan: %v", err)
	}
}

// closeReviewLineageIntoCorrectionRequired starts a negotiated review of a
// fresh Go candidate, captures one severe finding from the first lens and
// corroborates it. The lineage ends correction_required with no plan
// captured; callers depend on that and the helper does not assert it.
func closeReviewLineageIntoCorrectionRequired(t *testing.T, repo, lineage string) string {
	t.Helper()
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc value() int { return 1 }\n", 0o644)
	started := runNegotiatedReviewStart(t, repo, lineage)
	if err := captureReviewCLIResultFiles(t, repo, started.LineageID, k17WriteSevereResultFiles(t, started.SelectedLenses, "candidate.go")); err != nil {
		t.Fatal(err)
	}
	corroborateRefuterClaimsForTest(t, repo, started.LineageID)
	return started.LineageID
}

// k17SevereFinding is the single blocking finding the correction fixtures
// report: critical, deterministic and introduced by the candidate.
func k17SevereFinding(location, claim string) facadeFinding {
	return facadeFinding{
		Location:          location,
		Severity:          "CRITICAL",
		Claim:             claim,
		ProofRefs:         []string{"exact changed hunk", "reproduced candidate failure"},
		EvidenceClass:     rt.EvidenceDeterministic,
		CausalDisposition: rt.CausalIntroduced,
	}
}

// k17WriteResultFiles writes one reviewer result per selected lens into a
// fresh directory and returns their paths in lens order. Only the first lens
// carries the given finding; every other lens reports no findings.
func k17WriteResultFiles(t *testing.T, lenses []string, first facadeFinding) []string {
	t.Helper()
	dir := t.TempDir()
	paths := make([]string, 0, len(lenses))
	for index, lens := range lenses {
		findings := []facadeFinding{}
		if index == 0 {
			findings = append(findings, first)
		}
		path := filepath.Join(dir, "result-"+strconv.Itoa(index)+".json")
		writeReviewCLIJSON(t, path, facadeReviewerResult{
			Lens:     lens,
			Findings: findings,
			Evidence: []string{"inspected the exact frozen candidate"},
		})
		paths = append(paths, path)
	}
	return paths
}

// k17WriteSevereResultFiles is k17WriteResultFiles with the standard severe
// finding at line one of path.
func k17WriteSevereResultFiles(t *testing.T, lenses []string, path string) []string {
	t.Helper()
	return k17WriteResultFiles(t, lenses, k17SevereFinding(path+":1", "candidate exposes the wrong behavior"))
}

// negotiatedReviewStatusForLineage reads the bound negotiated STATUS of one
// lineage and returns it after the envelope validates.
func negotiatedReviewStatusForLineage(t *testing.T, repo, lineage string) ReviewTargetStatusResult {
	t.Helper()
	var out bytes.Buffer
	args := []string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition", "--lineage", lineage}
	if err := RunReview(args, &out); err != nil {
		t.Fatalf("negotiated STATUS for lineage %q: %v\n%s", lineage, err, out.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	if err := status.Validate(); err != nil {
		t.Fatalf("negotiated STATUS for lineage %q failed validation: %v", lineage, err)
	}
	return status
}

// reviewTransitionInputTokens turns a collect input into capture arguments.
// The rendered transition never carries a filesystem path, so the host
// supplies the repository as --cwd; every argument must already be tokenized.
func reviewTransitionInputTokens(t *testing.T, repo string, input ReviewTransitionInput) []string {
	t.Helper()
	tokens := []string{"--cwd=" + repo}
	for _, argument := range input.Arguments {
		if argument.Token == "" {
			t.Fatalf("transition argument %q has no exact token", argument.Name)
		}
		tokens = append(tokens, argument.Token)
	}
	return tokens
}

// k17WriteRepoFile writes repo-relative path with mode 0644 and runs no Git
// command, leaving an unstaged modification or an untracked file.
func k17WriteRepoFile(t *testing.T, repo, path, contents string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, path), []byte(contents), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// k17InventoryDigest returns the digest of the current intended-untracked
// inventory of repo.
func k17InventoryDigest(t *testing.T, repo string) string {
	t.Helper()
	_, digest, err := rt.SnapshotBuilder{Repo: repo}.IntendedUntrackedInventory(context.Background())
	if err != nil {
		t.Fatalf("discover intended-untracked inventory: %v", err)
	}
	return digest
}

// k17RunReview runs the production review dispatcher and returns its stdout
// together with its error.
func k17RunReview(args ...string) ([]byte, error) {
	var out bytes.Buffer
	err := RunReview(args, &out)
	return out.Bytes(), err
}

// k17RequireSuccessorAbsent proves that a refused recovery persisted no
// authority for the successor lineage.
func k17RequireSuccessorAbsent(t *testing.T, repo, successor string) {
	t.Helper()
	store, _ := rt.CompactAuthoritativeStore(context.Background(), repo, successor)
	if _, err := os.Stat(store.StatePath()); !os.IsNotExist(err) {
		t.Fatalf("rejected recovery created a successor: %v", err)
	}
}

// readLegacyAuthorityTree snapshots every regular file under root, keyed by
// its root-relative path, so callers can prove a tree did not change. A
// missing root fails the test rather than reading as an empty tree.
func readLegacyAuthorityTree(t *testing.T, root string) map[string][]byte {
	t.Helper()
	tree := map[string][]byte{}
	walkErr := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		contents, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		tree[relative] = contents
		return nil
	})
	if walkErr != nil {
		t.Fatalf("read authority tree %s: %v", root, walkErr)
	}
	return tree
}
