package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	rt "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// A correction lineage keeps the untracked scope, projection and base it was
// frozen with, from correction planning through the corrected candidate.

func TestWorkspaceCorrectionKeepsFrozenEmptyUntrackedExclusion(t *testing.T) {
	testWorkspaceCorrectionKeepsFrozenEmptyUntrackedExclusion(t, rt.TargetCurrentChanges)
}

func TestWorkspaceOverlayCorrectionKeepsFrozenEmptyUntrackedExclusion(t *testing.T) {
	testWorkspaceCorrectionKeepsFrozenEmptyUntrackedExclusion(t, rt.TargetBaseWorkspaceOverlay)
}

// k17RequireCollect returns the inputs of a collect transition with the
// given reason, failing on any other transition.
func k17RequireCollect(t *testing.T, status ReviewTargetStatusResult, reason string) []ReviewTransitionInput {
	t.Helper()
	next := status.NextTransition
	if next == nil || next.Kind != reviewNextTransitionCollect || next.ReasonCode != reason || next.Collect == nil || len(next.Collect.Inputs) == 0 {
		t.Fatalf("STATUS transition = %+v, want collect/%s", next, reason)
	}
	return next.Collect.Inputs
}

// k17RunReviewOrFail runs the dispatcher and returns stdout, failing on error.
func k17RunReviewOrFail(t *testing.T, args []string) []byte {
	t.Helper()
	out, err := k17RunReview(args...)
	if err != nil {
		t.Fatalf("review %q: %v\n%s", args, err, out)
	}
	return out
}

func testWorkspaceCorrectionKeepsFrozenEmptyUntrackedExclusion(t *testing.T, kind rt.TargetKind) {
	t.Helper()
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	const (
		lineage   = "frozen-empty-untracked-6225"
		candidate = "candidate.go"
		excluded  = "local-only.txt"
	)
	overlay := kind == rt.TargetBaseWorkspaceOverlay
	baseTree := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD^{tree}"))
	bound := []string{"--agent=claude-code", "--lineage=" + lineage}

	if overlay {
		// The overlay base is the original commit; HEAD moves past it so the
		// candidate is a committed change plus a workspace edit.
		baseCommit := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
		bound = append(bound, "--base-ref="+baseCommit, "--workspace-overlay")
		writeReviewStartCandidate(t, repo, candidate, "package candidate\n\nfunc value() int { return 0 }\n", 0o644)
		runReviewCLIGit(t, repo, "commit", "-qm", "advance past the overlay base")
	}
	writeReviewStartCandidate(t, repo, candidate, "package candidate\n\nfunc value() int { return 1 }\n", 0o644)
	writeUndeclaredWorkspaceFile(t, repo, excluded, "unrelated workspace file\n", 0o644)

	digest, eligible := intendedUntrackedSelection(t, intendedUntrackedStatus(t, repo, bound...))
	if !slices.Equal(eligible, []string{excluded}) {
		t.Fatalf("eligible untracked paths = %v, want only %s", eligible, excluded)
	}

	exclusion := []string{"--untracked-scope=exclude", "--expected-untracked-inventory=" + digest}
	ready := intendedUntrackedStatus(t, repo, append(slices.Clone(bound), exclusion...)...)
	if ready.NextTransition == nil || ready.NextTransition.Execute == nil || ready.NextTransition.Execute.Operation != "review.start" {
		t.Fatalf("explicit exclusion did not yield START: %+v", ready.NextTransition)
	}

	startArgs := invocationArgs(t, ready.NextTransition.Execute.Command)
	started := decodeNegotiatedReviewStart(t, []byte(runReviewStartFollowingConsent(t, startArgs[1:])))
	manifest := startedChangedPathManifest(t, started)
	frozenTarget := ready.TargetIdentity
	if started.LineageID != lineage || started.Projection != rt.ProjectionWorkspace || ready.Projection.Kind != kind ||
		started.BaseTree != baseTree || started.State != rt.StateReviewing ||
		started.RepositoryContext == nil || started.RepositoryContext.TargetIdentity != frozenTarget ||
		len(manifest) != 1 || manifest[0].Path != candidate || manifest[0].IntendedUntracked {
		t.Fatalf("started = %+v (status kind %s), manifest = %+v; want a %s workspace START of %s over base %s bound to %s",
			started, ready.Projection.Kind, manifest, kind, candidate, baseTree, frozenTarget)
	}

	facade := ReviewFacadeStartResult{LineageID: started.LineageID, TargetIdentity: frozenTarget, SelectedLenses: started.SelectedLenses}
	for order := range started.SelectedLenses {
		findings := []facadeFinding{}
		if order == 0 {
			findings = append(findings, facadeFinding{
				ID:                "R3-001",
				Location:          "candidate.go:3",
				Severity:          "CRITICAL",
				Claim:             "candidate is wrong",
				ProofRefs:         []string{"candidate.go:3 changed hunk"},
				EvidenceClass:     rt.EvidenceDeterministic,
				CausalDisposition: rt.CausalIntroduced,
			})
		}
		captureCLIReviewerResultWithFindings(t, repo, facade, order, findings, &bytes.Buffer{})
	}

	closure := corroborateRefuterClaimsForTest(t, repo, lineage)
	continuation := closure.StatusContinuation
	if closure.LineageID != lineage || closure.State != rt.StateCorrectionRequired || continuation == nil ||
		continuation.Operation != "review.status" || continuation.Binding.TargetIdentity != frozenTarget {
		t.Fatalf("expected correction_required with a bound STATUS continuation: %+v", closure)
	}

	if overlay {
		named, err := reviewTransitionArgumentMap(continuation.Arguments)
		if err != nil {
			t.Fatal(err)
		}
		// The continuation pins the base tree, not the base commit.
		if named["base-ref"] != baseTree || named["workspace-overlay"] != "true" {
			t.Fatalf("overlay continuation arguments = %v, want base-ref %s and workspace-overlay true", named, baseTree)
		}
	}

	statusArgs := []string{strings.TrimPrefix(continuation.Operation, "review.")}
	for _, argument := range continuation.Arguments {
		statusArgs = append(statusArgs, argument.Token)
	}
	boundStatus := func(phase string) ReviewTargetStatusResult {
		t.Helper()
		var status ReviewTargetStatusResult
		decodeStrictReviewJSON(t, k17RunReviewOrFail(t, statusArgs), &status)
		if err := status.Validate(); err != nil {
			t.Fatalf("%s: bound STATUS failed validation: %v", phase, err)
		}
		projection := status.Projection
		if projection.Kind != kind || projection.Projection != rt.ProjectionWorkspace || projection.BaseTree != baseTree {
			t.Fatalf("%s: bound STATUS changed the %s workspace projection with base %s: %+v", phase, kind, baseTree, projection)
		}
		if status.NextTransition != nil {
			t.Logf("%s: transition %s/%s", phase, status.NextTransition.Kind, status.NextTransition.ReasonCode)
		}
		return status
	}

	planStatus := boundStatus("before correction")
	if planStatus.Authority == nil || planStatus.Authority.LineageID != lineage || planStatus.Authority.State != rt.StateCorrectionRequired ||
		planStatus.TargetIdentity != frozenTarget || planStatus.Authority.Revision != continuation.Binding.Revision {
		t.Fatalf("pre-correction STATUS = authority %+v target %s, want %s at %s bound to %s",
			planStatus.Authority, planStatus.TargetIdentity, lineage, continuation.Binding.Revision, frozenTarget)
	}
	plan := k17RequireCollect(t, planStatus, "correction_plan_required")[0]

	planArgs := append(reviewTransitionInputTokens(t, repo, plan), "--correction-lines=2")
	var forecast reviewCorrectionPlanCaptureResult
	decodeStrictReviewJSON(t, k17RunReviewOrFail(t, append([]string{"capture-correction-plan"}, planArgs...)), &forecast)
	if forecast.LineageID != lineage || forecast.TargetIdentity != frozenTarget || forecast.CorrectionLines != 2 {
		t.Fatalf("correction forecast = %+v, want 2 lines for %s bound to %s", forecast, lineage, frozenTarget)
	}

	writeReviewStartCandidate(t, repo, candidate, "package candidate\n\nfunc value() int { return 2 }\n", 0o644)

	corrected := boundStatus("after correction")
	if corrected.Authority == nil || corrected.Authority.LineageID != lineage || corrected.Authority.State != rt.StateCorrectionRequired ||
		corrected.Authority.Revision != forecast.StoreRevision || corrected.AuthorityTargetIdentity != frozenTarget ||
		len(corrected.Projection.IntendedUntracked) != 0 || !slices.Equal(corrected.Projection.Paths, []string{candidate}) {
		t.Fatalf("corrected STATUS = authority %+v authority target %s projection %+v", corrected.Authority, corrected.AuthorityTargetIdentity, corrected.Projection)
	}
	if corrected.EligibleUntrackedInventory != digest {
		t.Fatalf("corrected STATUS inventory = %s, want the frozen exclusion digest %s", corrected.EligibleUntrackedInventory, digest)
	}

	validation := k17RequireCollect(t, corrected, "targeted_validation_required")[0]
	named, err := reviewTransitionArgumentMap(validation.Arguments)
	if err != nil {
		t.Fatal(err)
	}
	if validation.CaptureOperation != "review.capture-validation" || validation.ValidationRequest == nil ||
		named["lineage"] != lineage || named["target"] != validation.ValidationRequest.CorrectionTargetIdentity ||
		named["target"] == frozenTarget {
		t.Fatalf("targeted validation input = %+v (arguments %v), want one bound to the corrected candidate", validation, named)
	}
}

// k17StartSelectingNotes freezes a single-lens review of candidate.go that
// explicitly selects notes.txt as intended untracked content.
func k17StartSelectingNotes(t *testing.T, repo, lineage string) ReviewFacadeStartResult {
	t.Helper()
	started := k17LegacyStart(t, []string{
		"--cwd", repo, "--lineage", lineage,
		"--untracked-scope=select",
		"--expected-untracked-inventory=" + k17InventoryDigest(t, repo),
		"--intended-untracked", "notes.txt",
	})
	if len(started.SelectedLenses) != 1 {
		t.Fatalf("started lenses = %v, want exactly one selected lens", started.SelectedLenses)
	}
	return started
}

func TestNegotiatedStatusPreservesUntrackedBindingThroughCorrectionLineage(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	const lineage = "correction-untracked-binding-3849"
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc value() int { return 1 }\n", 0o644)
	writeUndeclaredWorkspaceFile(t, repo, "notes.txt", "untracked but explicitly selected\n", 0o644)

	started := k17StartSelectingNotes(t, repo, lineage)
	finding := k17SevereFinding("candidate.go:1", "candidate exposes the wrong behavior")
	captureCLIReviewerResultWithFindings(t, repo, started, 0, []facadeFinding{finding}, &bytes.Buffer{})
	captureCorrectionPlanFromCurrentStatus(t, repo, lineage, 1)

	_, record := k17LoadAuthority(t, repo, lineage)
	if !reflect.DeepEqual(record.State.InitialSnapshot.IntendedUntracked, []string{"notes.txt"}) {
		t.Fatalf("fixture did not freeze the declared untracked selection: %v", record.State.InitialSnapshot.IntendedUntracked)
	}
	identity := record.State.CurrentSnapshot.Identity

	status := negotiatedReviewStatusForLineage(t, repo, lineage)
	next := status.NextTransition
	if next == nil {
		t.Fatal("correction lineage STATUS produced no next transition")
	}
	if next.Kind == reviewNextTransitionCollect && next.ReasonCode == "intended_untracked_selection_required" {
		t.Fatalf("correction lineage dead-ended into a fresh intended-untracked declaration: %+v", next)
	}
	if next.ReasonCode != "corrected_candidate_unavailable" {
		t.Fatalf("correction lineage reason = %s, want corrected_candidate_unavailable", next.ReasonCode)
	}
	if status.TargetIdentity != identity {
		t.Fatalf("correction lineage STATUS target = %s, want the authority's own %s", status.TargetIdentity, identity)
	}
	if next.Collect == nil {
		return
	}
	for _, input := range next.Collect.Inputs {
		for _, argument := range input.Arguments {
			if argument.Name == "target_identity" && argument.Value != identity {
				t.Fatalf("collect input %s binds target_identity %s, want %s", input.Name, argument.Value, identity)
			}
		}
	}
}

func TestSelectorlessStatusPreservesIntendedUntrackedBindingBeforeCorrectionPlan(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	const lineage = "correction-untracked-selectorless-status-4435"
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc value() int { return 1 }\n", 0o644)
	writeUndeclaredWorkspaceFile(t, repo, "notes.txt", "untracked but explicitly selected\n", 0o644)
	writeUndeclaredWorkspaceFile(t, repo, "local-only.txt", "eligible but deliberately unselected\n", 0o644)

	started := k17StartSelectingNotes(t, repo, lineage)
	var closureOutput bytes.Buffer
	finding := k17SevereFinding("candidate.go:1", "candidate exposes the wrong behavior")
	captureCLIReviewerResultWithFindings(t, repo, started, 0, []facadeFinding{finding}, &closureOutput)

	var closure reviewLastEventClosureResult
	decodeStrictReviewJSON(t, closureOutput.Bytes(), &closure)
	if closure.Schema != "lsh.review-last-event-closure/v1" || closure.Operation != "review/capture-result" ||
		closure.LineageID != lineage || closure.State != rt.StateCorrectionRequired {
		t.Fatalf("final reviewer capture closure = %+v", closure)
	}
	continuation := closure.StatusContinuation
	if continuation == nil {
		t.Fatalf("final reviewer capture closure lacks status_continuation: %s", closureOutput.String())
	}
	if continuation.Operation != "review.status" {
		t.Fatalf("status continuation operation = %s, want review.status", continuation.Operation)
	}
	for _, argument := range continuation.Arguments {
		for _, flag := range []string{"--untracked-scope", "--expected-untracked-inventory", "--intended-untracked"} {
			if argument.Token == flag || strings.HasPrefix(argument.Token, flag+"=") {
				t.Fatalf("selectorless status continuation leaked %s: %+v", flag, continuation.Arguments)
			}
		}
	}

	_, record := k17LoadAuthority(t, repo, lineage)
	statusArgs := []string{"status"}
	for _, argument := range continuation.Arguments {
		statusArgs = append(statusArgs, argument.Token)
	}
	out, err := k17RunReview(statusArgs...)
	if err != nil {
		t.Fatalf("run selectorless status continuation unchanged: %v\n%s", err, out)
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out, &status)
	if status.Authority == nil || status.Authority.LineageID != lineage || status.Authority.State != rt.StateCorrectionRequired {
		t.Fatalf("selectorless STATUS authority = %+v", status.Authority)
	}
	next := status.NextTransition
	if next == nil || next.Kind != reviewNextTransitionCollect || next.ReasonCode != "correction_plan_required" || next.CorrectionRequest == nil {
		t.Fatalf("selectorless STATUS transition = %+v, want collect/correction_plan_required with a request", next)
	}
	request := next.CorrectionRequest
	identity := record.State.CurrentSnapshot.Identity
	if status.TargetIdentity != identity || request.TargetIdentity != identity ||
		status.Authority.Revision != record.Revision ||
		request.ExpectedRevision != record.State.CapturePhaseRevision || request.LineageID != lineage {
		t.Fatalf("selectorless correction offer = status target %s revision %s, request %+v; want target %s revision %s",
			status.TargetIdentity, status.Authority.Revision, request, identity, record.Revision)
	}

	// Losing a selected path is real drift: the frozen selection no longer
	// describes the workspace, so STATUS asks for a fresh declaration.
	if err := os.Remove(filepath.Join(repo, "notes.txt")); err != nil {
		t.Fatal(err)
	}
	out, err = k17RunReview(statusArgs...)
	if err != nil {
		t.Fatalf("selectorless STATUS after removing notes.txt: %v\n%s", err, out)
	}
	var drifted ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out, &drifted)
	if drifted.NextTransition == nil || drifted.NextTransition.Kind != reviewNextTransitionCollect ||
		drifted.NextTransition.ReasonCode != "intended_untracked_selection_required" {
		t.Fatalf("drifted selection transition = %+v, want collect/intended_untracked_selection_required", drifted.NextTransition)
	}
}
