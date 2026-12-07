package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

func TestNewerAuthorityIsNotReportedAsARefreshableContextFailure(t *testing.T) {
	cause := fmt.Errorf("load compact authority: %w: json: unknown field %q",
		reviewtransaction.ErrCompactAuthorityFromNewerRelease, "correction_budget_policy")
	message := reviewRepositoryContextResolutionFailure(cause).Error()
	for _, absent := range []string{"refresh the exact native next_transition", "repository_context_unavailable"} {
		if strings.Contains(message, absent) {
			t.Fatalf("newer-release failure still says %q: %s", absent, message)
		}
	}
	for _, present := range []string{"review_authority_newer_release", "upgrade", "which -a lsh"} {
		if !strings.Contains(message, present) {
			t.Fatalf("newer-release failure omits %q: %s", present, message)
		}
	}
}

func TestOrdinaryContextFailuresKeepTheirCode(t *testing.T) {
	message := reviewRepositoryContextResolutionFailure(fmt.Errorf("review repository context is stale or has no live matching authority")).Error()
	for _, present := range []string{"repository_context_unavailable", "refresh the exact native next_transition"} {
		if !strings.Contains(message, present) {
			t.Fatalf("ordinary context failure omits %q: %s", present, message)
		}
	}
}

// compatStageRetiredHistoricalEntries starts two reviews and rewrites both
// with the retired snapshot identity formula. It returns their lineages in
// ascending order.
func compatStageRetiredHistoricalEntries(t *testing.T) (string, []string) {
	t.Helper()
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "alpha.txt", "alpha\n", 0o644)
	first := startFacadeReview(t, repo)
	writeReviewStartCandidate(t, repo, "beta.txt", "beta\n", 0o644)
	second := startFacadeReviewResult(t, repo, "issue2995-beta-entry")

	lineages := []string{first.LineageID, second.LineageID}
	for _, lineage := range lineages {
		store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, lineage)
		if err != nil {
			t.Fatalf("open compact store %s: %v", lineage, err)
		}
		record, err := store.Load()
		if err != nil {
			t.Fatalf("load compact record %s: %v", lineage, err)
		}
		retireCompactAuthorityForReviewRepairTest(t, store, record)
	}
	sortStrings(lineages)
	return repo, lineages
}

// compatRunRepair runs a repair invocation that must succeed and strictly
// decodes its result.
func compatRunRepair(t *testing.T, args []string) (ReviewRepairResult, []byte) {
	t.Helper()
	var stdout bytes.Buffer
	if err := RunReview(args, &stdout); err != nil {
		t.Fatalf("review %v: %v\n%s", args, err, stdout.String())
	}
	var result ReviewRepairResult
	decodeStrictReviewJSON(t, stdout.Bytes(), &result)
	return result, stdout.Bytes()
}

func TestIssue2995ReviewRepairPreflightSurfacesHistoricalSelectorsAndScopedPlans(t *testing.T) {
	repo, lineages := compatStageRetiredHistoricalEntries(t)

	preflight, _ := compatRunRepair(t, []string{"repair", "--preflight", "--cwd", repo})
	if err := preflight.Validate(); err != nil {
		t.Fatalf("selectorless preflight Validate: %v", err)
	}
	if preflight.DispositionProviderInputs != nil {
		t.Fatal("selectorless preflight already carries disposition provider inputs")
	}
	if got := len(preflight.DispositionSelectors); got != 2 {
		t.Fatalf("disposition selectors = %d, want 2", got)
	}
	if preflight.Assessment.Status != reviewtransaction.AuthorityRepairUnsupported {
		t.Fatalf("assessment status = %q, want unsupported", preflight.Assessment.Status)
	}
	revisions := map[string]string{}
	for i, selector := range preflight.DispositionSelectors {
		if selector.PredecessorLineageID != "" || selector.PredecessorExpectedRevision != "" {
			t.Fatalf("selector %d names a predecessor: %+v", i, selector)
		}
		if selector.SuccessorLineageID != lineages[i] {
			t.Fatalf("selector %d successor = %q, want %q", i, selector.SuccessorLineageID, lineages[i])
		}
		if !validReviewCapabilitySHA256(selector.SuccessorExpectedRevision) {
			t.Fatalf("selector %d revision is not a sha256 digest: %q", i, selector.SuccessorExpectedRevision)
		}
		revisions[selector.SuccessorLineageID] = selector.SuccessorExpectedRevision
	}

	plans := map[string]string{}
	for _, lineage := range lineages {
		args := []string{"repair", "--preflight", "--cwd", repo, "--successor-lineage", lineage, "--successor-revision", revisions[lineage]}
		scoped, output := compatRunRepair(t, args)
		if err := scoped.Validate(); err != nil {
			t.Fatalf("scoped preflight %s Validate: %v", lineage, err)
		}
		if scoped.DispositionProviderInputs == nil {
			t.Fatalf("scoped preflight %s carries no disposition provider inputs", lineage)
		}
		if got := len(scoped.DispositionSelectors); got != 0 {
			t.Fatalf("scoped preflight %s lists %d selectors, want 0", lineage, got)
		}
		if !validReviewCapabilitySHA256(scoped.DispositionProviderInputs.PlanDigest) {
			t.Fatalf("scoped preflight %s plan digest = %q", lineage, scoped.DispositionProviderInputs.PlanDigest)
		}
		for _, private := range []string{repo, lineage} {
			if bytes.Contains(output, []byte(private)) {
				t.Fatalf("scoped preflight output leaks %q:\n%s", private, output)
			}
		}

		negotiated, negotiatedOutput := compatRunRepair(t, append(append([]string{}, args...), "--contract", ReviewIntegrationContractV2))
		if negotiated.DispositionProviderInputs == nil {
			t.Fatalf("negotiated preflight %s carries no disposition provider inputs", lineage)
		}
		if *negotiated.DispositionProviderInputs != *scoped.DispositionProviderInputs {
			t.Fatalf("negotiated provider inputs %+v differ from %+v", *negotiated.DispositionProviderInputs, *scoped.DispositionProviderInputs)
		}
		if bytes.Contains(negotiatedOutput, []byte("repository_binding")) {
			t.Fatalf("negotiated preflight publishes repository_binding:\n%s", negotiatedOutput)
		}
		plans[lineage] = scoped.DispositionProviderInputs.PlanDigest
	}
	if plans[lineages[0]] == plans[lineages[1]] {
		t.Fatalf("both historical entries share plan digest %q", plans[lineages[0]])
	}
}

func TestIssue2995ReviewRepairHistoricalSelectorRefusals(t *testing.T) {
	repo, lineages := compatStageRetiredHistoricalEntries(t)
	root := reviewCLIAuthorityRoot(t, repo)
	malformed := filepath.Join(root, "v2", "zz-malformed-authority")
	if err := os.MkdirAll(malformed, 0o755); err != nil {
		t.Fatalf("create malformed entry: %v", err)
	}
	if err := os.WriteFile(filepath.Join(malformed, "review-state.json"), []byte("{\n"), 0o644); err != nil {
		t.Fatalf("write malformed entry: %v", err)
	}
	stale := "sha256:" + strings.Repeat("0", 64)

	refuse := func(t *testing.T, args []string, want string) {
		t.Helper()
		var stdout bytes.Buffer
		err := RunReview(args, &stdout)
		if err == nil {
			t.Fatalf("review %v succeeded:\n%s", args, stdout.String())
		}
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("review %v error = %v, want it to mention %q", args, err, want)
		}
	}

	for _, tc := range []struct {
		name    string
		lineage string
		want    string
	}{
		{name: "malformed entry", lineage: "zz-malformed-authority", want: "zz-malformed-authority"},
		{name: "missing lineage", lineage: "review-missingentry000", want: "review-missingentry000"},
		{name: "stale expected revision", lineage: lineages[0], want: "no longer matches"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			refuse(t, []string{"repair", "--preflight", "--cwd", repo, "--successor-lineage", tc.lineage, "--successor-revision", stale}, tc.want)
		})
	}
	t.Run("detached successor revision refuses at the flag boundary", func(t *testing.T) {
		refuse(t, []string{"repair", "--preflight", "--cwd", repo, "--successor-lineage", lineages[0]}, "--successor-revision")
	})
	t.Run("partial predecessor selector still demands all four flags", func(t *testing.T) {
		refuse(t, []string{"repair", "--preflight", "--cwd", repo, "--predecessor-lineage", "some-predecessor"}, "--predecessor-lineage")
	})
}

func TestIssue2995ReviewRepairQuarantinesExactlySelectedHistoricalEntry(t *testing.T) {
	reviewEnabledHome(t)
	repo, lineages := compatStageRetiredHistoricalEntries(t)
	selected, sibling := lineages[0], lineages[1]
	root := reviewCLIAuthorityRoot(t, repo)
	statePath := func(lineage string) string { return filepath.Join(root, "v2", lineage, "review-state.json") }
	selectedBefore, err := os.ReadFile(statePath(selected))
	if err != nil {
		t.Fatalf("read selected entry: %v", err)
	}
	siblingBefore, err := os.ReadFile(statePath(sibling))
	if err != nil {
		t.Fatalf("read sibling entry: %v", err)
	}

	preflight, _ := compatRunRepair(t, []string{"repair", "--preflight", "--cwd", repo})
	revision := ""
	for _, selector := range preflight.DispositionSelectors {
		if selector.SuccessorLineageID == selected {
			revision = selector.SuccessorExpectedRevision
		}
	}
	if revision == "" {
		t.Fatalf("preflight offers no selector for %s", selected)
	}

	const actor = "maintainer@example.com"
	const reason = "quarantine released historical entry"
	plan, err := reviewtransaction.DeriveAuthorityDispositionPlanAtRepo(context.Background(), repo, actor, reason,
		reviewtransaction.AuthorityDispositionSelector{SuccessorLineageID: selected, SuccessorExpectedRevision: revision})
	if err != nil {
		t.Fatalf("derive disposition plan: %v", err)
	}
	if len(plan.SeedSet) == 0 || plan.SeedSet[0] != selected {
		t.Fatalf("plan seed set = %v, want %s first", plan.SeedSet, selected)
	}
	authorization := authorityDispositionAuthorization(plan)

	args := []string{
		"repair", "--cwd", repo,
		"--plan-digest", plan.PlanDigest,
		"--inventory-revision", plan.AuthorityInventoryRevision,
		"--actor", actor,
		"--reason", reason,
		"--authorization", authorization,
		"--successor-lineage", selected,
		"--successor-revision", revision,
	}
	for attempt := 0; attempt < 2; attempt++ {
		result, _ := compatRunRepair(t, args)
		if err := result.Validate(); err != nil {
			t.Fatalf("attempt %d Validate: %v", attempt, err)
		}
		execution := result.DispositionExecution
		if execution == nil {
			t.Fatalf("attempt %d carries no disposition execution", attempt)
		}
		if execution.Status != reviewtransaction.CompactReclaimCommitted || execution.LineageID != selected {
			t.Fatalf("attempt %d execution = %+v, want committed for %s", attempt, *execution, selected)
		}
	}

	if _, err := os.Stat(statePath(selected)); !os.IsNotExist(err) {
		t.Fatalf("selected entry still present: %v", err)
	}
	siblingAfter, err := os.ReadFile(statePath(sibling))
	if err != nil {
		t.Fatalf("read sibling entry after repair: %v", err)
	}
	if !bytes.Equal(siblingAfter, siblingBefore) {
		t.Fatal("repair changed the sibling entry")
	}
	quarantine := filepath.Join(root, "quarantine")
	entries, err := os.ReadDir(quarantine)
	if err != nil {
		t.Fatalf("list quarantine: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("quarantine holds %d entries, want 1", len(entries))
	}
	residue, err := os.ReadFile(filepath.Join(quarantine, entries[0].Name(), "residue", "review-state.json"))
	if err != nil {
		t.Fatalf("read quarantined residue: %v", err)
	}
	if !bytes.Equal(residue, selectedBefore) {
		t.Fatal("quarantined residue differs from the selected entry")
	}
}

// compatFacadeEvidenceDigest is sha256 over "lsh.facade-<domain>/v1", NUL and
// the compact wire JSON.
func compatFacadeEvidenceDigest(domain, wire string) string {
	sum := sha256.Sum256([]byte("lsh.facade-" + domain + "/v1\x00" + wire))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func TestTargetedValidatorDigestContinuity(t *testing.T) {
	request := reviewtransaction.TargetedValidationRequest{
		RequestHash:              "sha256:" + strings.Repeat("1", 64),
		CorrectionTargetIdentity: "sha256:" + strings.Repeat("2", 64),
	}
	wantOriginal := compatFacadeEvidenceDigest("original-criteria", `{"passed":true,"evidence":["marker observed"]}`)
	wantRegression := compatFacadeEvidenceDigest("correction-regression",
		`{"passed":false,"evidence":["consumer failed"],"regressions":[{"location":"tracked.txt:5","claim":"marker broke consumer","proof_refs":["frozen diff"]}]}`)
	if wantOriginal != "sha256:cd5d3a955bf668f448df15bc070e87cf5cfa142eddc4c52ed4aade48ad35dfe5" {
		t.Fatalf("original criteria digest formula drifted: %s", wantOriginal)
	}
	if wantRegression != "sha256:ed41f33762fd9fda0aed895c252461969fe6c5c8f33e4b2b6020ce526e190629" {
		t.Fatalf("correction regression digest formula drifted: %s", wantRegression)
	}

	build := func(completed bool) facadeValidationResult {
		result := facadeValidationResult{
			TargetedValidationRequestHash: request.RequestHash,
			CorrectionTargetIdentity:      request.CorrectionTargetIdentity,
			OriginalCriteria: facadeValidationCheck{
				Passed:   true,
				Evidence: []string{"marker observed"},
			},
			CorrectionRegression: facadeValidationCheck{
				Passed:   false,
				Evidence: []string{"consumer failed"},
				Regressions: []reviewtransaction.Regression{{
					Location:  "tracked.txt:5",
					Claim:     "marker broke consumer",
					ProofRefs: []string{"frozen diff"},
				}},
			},
			FollowUps: []reviewtransaction.FollowUp{{
				Observation: "inspect other consumers",
				ProofRefs:   []string{"frozen diff"},
			}},
		}
		if completed {
			inspection := &reviewtransaction.ValidationInspection{Status: reviewtransaction.ValidationInspectionCompleted}
			result.OriginalCriteria.Inspection = inspection
			result.CorrectionRegression.Inspection = inspection
		}
		return result
	}

	for _, tc := range []struct {
		name      string
		completed bool
	}{
		{name: "legacy", completed: false},
		{name: "completed", completed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := build(tc.completed)
			got, err := result.compact("sha256:"+strings.Repeat("3", 64), []string{"finding-1"}, request)
			if err != nil {
				t.Fatalf("compact: %v", err)
			}
			if got.OriginalCriteria.EvidenceHash != wantOriginal {
				t.Fatalf("original criteria evidence hash = %s, want %s", got.OriginalCriteria.EvidenceHash, wantOriginal)
			}
			if got.CorrectionRegression.EvidenceHash != wantRegression {
				t.Fatalf("correction regression evidence hash = %s, want %s", got.CorrectionRegression.EvidenceHash, wantRegression)
			}
			if err := reviewProviderTargetedValidatorEvidence(result).Validate(request, got); err != nil {
				t.Fatalf("admitted evidence Validate: %v", err)
			}

			tampered := reviewProviderTargetedValidatorEvidence(build(tc.completed))
			tampered.CorrectionRegression.Regressions[0].Claim = "different regression"
			err = tampered.Validate(request, got)
			const want = "admitted targeted-validator evidence does not match its request and digests"
			if err == nil || err.Error() != want {
				t.Fatalf("tampered evidence Validate error = %v, want %q", err, want)
			}
		})
	}
}
