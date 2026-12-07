package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// acknowledgedRestartCommand captures a backticked "lsh review start ..."
// command without its backticks.
var acknowledgedRestartCommand = regexp.MustCompile("`(lsh review start [^`]*)`")

// k14AcknowledgedCommittedRange commits a zero-lens documentation candidate
// on top of an origin/main base, starts the committed range STATUS offers and
// acknowledges its approval. It returns the repo and the first offer.
func k14AcknowledgedCommittedRange(t *testing.T) (string, ReviewTargetStatusResult) {
	t.Helper()
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	runReviewCLIGit(t, repo, "update-ref", "refs/remotes/origin/main", "HEAD")
	runReviewCLIGit(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	writeZeroLensDocumentationCandidate(t, repo)
	runReviewCLIGit(t, repo, "add", "docs/ordinary-guide.md")
	runReviewCLIGit(t, repo, "commit", "-qm", "documentation candidate")

	offered := derivedRangeTerminalStatus(t, repo)
	if offered.NextTransition == nil || offered.NextTransition.Execute == nil {
		t.Fatalf("no committed-range START: %#v", offered.NextTransition)
	}
	runTransitionTokens(t, "start", offered.NextTransition.Execute.Arguments)

	pending := derivedRangeTerminalStatus(t, repo)
	if pending.NextTransition == nil || pending.NextTransition.Execute == nil ||
		pending.NextTransition.ReasonCode != "approved_acknowledgement_required" {
		t.Fatalf("no pending acknowledgement: %#v", pending.NextTransition)
	}
	runTransitionTokens(t, "acknowledge-approved", pending.NextTransition.Execute.Arguments)
	return repo, offered
}

// k14SeedLegacyStart writes a tracked change and runs a legacy START with a
// generated lineage.
func k14SeedLegacyStart(t *testing.T) (string, ReviewFacadeStartResult) {
	t.Helper()
	repo := initReviewCLIRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("seed\n"), 0o644); err != nil {
		t.Fatalf("write tracked.txt: %v", err)
	}
	var out bytes.Buffer
	if err := runLegacyFacadeStartForTest(t, []string{"--cwd", repo}, &out); err != nil {
		t.Fatalf("legacy START: %v\n%s", err, out.String())
	}
	var started ReviewFacadeStartResult
	if err := json.Unmarshal(out.Bytes(), &started); err != nil {
		t.Fatalf("decode legacy START: %v\n%s", err, out.String())
	}
	return repo, started
}

func TestNegotiatedStatusNeverOffersAStartItsOwnPreflightRefuses(t *testing.T) {
	for _, row := range []struct {
		name    string
		arrange func(t *testing.T) (repo string, extra []string)
		reason  string // empty when STATUS must offer a runnable START
	}{
		{"dirty workspace offers a start that runs", func(t *testing.T) (string, []string) {
			repo := initReviewCLIRepo(t)
			if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("base\nchanged\n"), 0o644); err != nil {
				t.Fatalf("write tracked.txt: %v", err)
			}
			return repo, nil
		}, ""},
		{"committed-only with a distinct base offers a start that runs", func(t *testing.T) (string, []string) {
			repo := initReviewCLIRepo(t)
			base := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
			if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("base\nnext\n"), 0o644); err != nil {
				t.Fatalf("write tracked.txt: %v", err)
			}
			runReviewCLIGit(t, repo, "add", "-A")
			runReviewCLIGit(t, repo, "commit", "-m", "next change")
			return repo, []string{"--base-ref", base, "--committed-only"}
		}, ""},
		{"committed-only base equal to candidate stops up front", func(t *testing.T) (string, []string) {
			repo := initReviewCLIRepo(t)
			head := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
			return repo, []string{"--base-ref", head, "--committed-only"}
		}, "empty_base_diff_bootstrap_required"},
		{"clean workspace collects a base instead of offering a start", func(t *testing.T) (string, []string) {
			return initReviewCLIRepo(t), nil
		}, "empty_candidate_base_ref_required"},
	} {
		t.Run(row.name, func(t *testing.T) {
			reviewEnabledHome(t)
			repo, extra := row.arrange(t)
			kind, reason, operation, tokens := reviewNegotiatedTransition(t, repo, extra...)
			executable := kind == "execute" && operation == "review.start"

			if row.reason != "" {
				if executable {
					t.Fatalf("STATUS offered a START it should have refused up front: %q", tokens)
				}
				if reason != row.reason {
					t.Fatalf("reason = %q, want %q", reason, row.reason)
				}
				return
			}
			if !executable {
				t.Fatalf("STATUS offered %s/%s (%s), want execute review.start", kind, operation, reason)
			}
			advertised := ""
			for _, token := range tokens {
				if strings.HasPrefix(token, "--target=") {
					advertised = strings.TrimPrefix(token, "--target=")
				}
			}
			text := runReviewStartFollowingConsent(t, tokens)
			if strings.Contains(text, `"phase": "preflight"`) || strings.Contains(text, "empty_candidate_scope") {
				t.Fatalf("the offered START failed preflight:\n%s", text)
			}
			if !strings.Contains(text, `"lineage_id"`) {
				t.Fatalf("the offered START bound no lineage:\n%s", text)
			}
			if advertised != "" && !strings.Contains(text, advertised) {
				t.Fatalf("the offered START did not bind the advertised target %q:\n%s", advertised, text)
			}
		})
	}
}

func TestReviewStatusLineageInventoryContinuationAndSelectorValidation(t *testing.T) {
	repo, started := k14SeedLegacyStart(t)

	var out bytes.Buffer
	if err := RunReviewStatus([]string{"--cwd", repo, "--lineage", started.LineageID}, &out); err != nil {
		t.Fatalf("lineage STATUS: %v\n%s", err, out.String())
	}
	var report reviewtransaction.AuthorityStatusReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("decode lineage STATUS: %v\n%s", err, out.String())
	}
	if len(report.Entries) != 1 || report.Entries[0].LineageID != started.LineageID || report.Status != reviewtransaction.AuthorityStatusActive {
		t.Fatalf("lineage inventory = %s", out.String())
	}

	out.Reset()
	err := RunReviewStatus([]string{"--cwd", repo, "--lineage", "review-0000000000000000"}, &out)
	if err == nil || !strings.Contains(err.Error(), "review-0000000000000000") {
		t.Fatalf("unknown lineage STATUS = %v\n%s", err, out.String())
	}

	out.Reset()
	err = RunReviewStatus([]string{"--cwd", repo, "--base-ref", "HEAD"}, &out)
	if err == nil || !strings.Contains(err.Error(), reviewStatusTargetSelectorsRequireContractReason) {
		t.Fatalf("uncontracted selector STATUS = %v\n%s", err, out.String())
	}
	if !strings.Contains(reviewStatusTargetSelectorsRequireContractReason, ReviewIntegrationContractV2) {
		t.Fatalf("selector refusal names no contract: %q", reviewStatusTargetSelectorsRequireContractReason)
	}
}

func TestReviewStatusContractedLineageScopesInventoryInsteadOfLiveTarget(t *testing.T) {
	repo, started := k14SeedLegacyStart(t)

	var out bytes.Buffer
	if err := RunReviewStatus([]string{"--cwd", repo, "--contract", ReviewIntegrationContractV2, "--lineage", started.LineageID}, &out); err != nil {
		t.Fatalf("contracted lineage STATUS: %v\n%s", err, out.String())
	}
	var bound ReviewTargetStatusResult
	if err := json.Unmarshal(out.Bytes(), &bound); err != nil {
		t.Fatalf("decode contracted lineage STATUS: %v\n%s", err, out.String())
	}
	if bound.Authority == nil || bound.Authority.LineageID != started.LineageID {
		t.Fatalf("contracted lineage authority = %#v", bound.Authority)
	}

	out.Reset()
	if err := RunReview([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--lineage", "review-0000000000000000"}, &out); err == nil {
		t.Fatalf("contracted unknown lineage reported the live target\n%s", out.String())
	}
	failure := decodeReviewIntegrationFailure(t, out.Bytes())
	if !strings.Contains(failure.Cause, "review-0000000000000000") || failure.AuthorityApplicability == "current_target" {
		t.Fatalf("unknown lineage failure = %#v", failure)
	}

	out.Reset()
	if err := RunReviewStatus([]string{"--cwd", repo, "--contract", ReviewIntegrationContractV2}, &out); err != nil {
		t.Fatalf("contracted selectorless STATUS: %v\n%s", err, out.String())
	}
	var live ReviewTargetStatusResult
	if err := json.Unmarshal(out.Bytes(), &live); err != nil {
		t.Fatalf("decode contracted selectorless STATUS: %v\n%s", err, out.String())
	}
	if live.Applicability == "" {
		t.Fatalf("selectorless STATUS has no applicability:\n%s", out.String())
	}
}

func TestReviewStatusContractedAbandonedLineageMatchesUncontractedExistenceCheck(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	revision, snapshot := pristineReviewingCLIFixture(t, repo)
	var abandon bytes.Buffer
	if err := RunReview(staleReviewingAbandonArgs(repo, revision, staleReviewingAbandonBinding(t, repo, revision, snapshot)), &abandon); err != nil {
		t.Fatalf("abandon: %v\n%s", err, abandon.String())
	}

	uncontractedErr := RunReviewStatus([]string{"--cwd", repo, "--lineage", "abandon-stale-reviewing"}, &bytes.Buffer{})
	if uncontractedErr == nil {
		t.Fatal("uncontracted STATUS found the abandoned lineage")
	}

	var out bytes.Buffer
	if err := RunReview([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--lineage", "abandon-stale-reviewing"}, &out); err == nil {
		t.Fatalf("contracted STATUS found the abandoned lineage\n%s", out.String())
	}
	failure := decodeReviewIntegrationFailure(t, out.Bytes())
	if failure.Cause != uncontractedErr.Error() {
		t.Fatalf("contracted cause = %q, uncontracted error = %q", failure.Cause, uncontractedErr.Error())
	}
	if !strings.Contains(failure.Cause, "abandon-stale-reviewing") {
		t.Fatalf("cause does not name the lineage: %q", failure.Cause)
	}
}

func TestBaseRefStatusUntrackedDeclarationRequiredOverAcknowledgedTarget(t *testing.T) {
	if testing.Short() {
		t.Skip("requires git fixtures")
	}
	repo, _ := k14AcknowledgedCommittedRange(t)
	acknowledged := derivedRangeTerminalStatus(t, repo)
	if acknowledged.NextTransition == nil || acknowledged.NextTransition.ReasonCode != "target_already_acknowledged" {
		t.Fatalf("acknowledged STATUS = %#v", acknowledged.NextTransition)
	}

	if err := os.WriteFile(filepath.Join(repo, "unrelated-helper.txt"), []byte("scratch"), 0o644); err != nil {
		t.Fatalf("write unrelated helper: %v", err)
	}
	selectorless := derivedRangeTerminalStatus(t, repo)
	if selectorless.NextTransition == nil || selectorless.NextTransition.Kind != reviewNextTransitionCollect ||
		selectorless.NextTransition.ReasonCode != "intended_untracked_selection_required" {
		t.Fatalf("selectorless STATUS = %#v", selectorless.NextTransition)
	}
	digest := selectorless.EligibleUntrackedInventory
	if digest == "" {
		t.Fatal("selectorless STATUS publishes no inventory digest")
	}

	args := []string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--agent", "claude-code", "--next-transition",
		"--base-ref", acknowledged.Projection.BaseTree, "--committed-only=true"}
	var out bytes.Buffer
	if err := RunReview(args, &out); err != nil {
		t.Fatalf("base-ref STATUS with undeclared untracked failed: %v\n%s", err, out.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	validatePublishedReviewSchema(t, compileWholeNativeStatusSchema(t, "status-v9.schema.json"), out.Bytes())
	if status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionCollect ||
		status.NextTransition.ReasonCode != "intended_untracked_selection_required" ||
		status.EligibleUntrackedInventory != digest {
		t.Fatalf("base-ref STATUS = %s", out.String())
	}
	if status.NextTransition.Collect == nil || len(status.NextTransition.Collect.Inputs) == 0 || status.NextTransition.Collect.Inputs[0].Submission == nil {
		t.Fatalf("base-ref STATUS selection has no submission: %s", out.String())
	}
	tokens := status.NextTransition.Collect.Inputs[0].Submission.ArgumentTokens
	want := []string{"--base-ref=" + status.Projection.BaseTree, "--committed-only=true"}
	if len(tokens) < 4 || !reflect.DeepEqual(tokens[3:len(tokens)-1], want) {
		t.Fatalf("submission tokens = %q, want selector %q", tokens, want)
	}

	out.Reset()
	if err := RunReview(append(args, "--untracked-scope=exclude", "--expected-untracked-inventory="+digest), &out); err != nil {
		t.Fatalf("declared base-ref STATUS: %v\n%s", err, out.String())
	}
	var declared ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &declared)
	if declared.NextTransition == nil || declared.NextTransition.Kind != reviewNextTransitionStop ||
		declared.NextTransition.ReasonCode != "target_already_acknowledged" {
		t.Fatalf("declared base-ref STATUS = %s", out.String())
	}
}

func TestNegotiatedStatusRoutesHistoricalScopeChangeToRecovery(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "docs/attempt.md", "# reviewed\n", 0o644)
	historical := seedHistoricalApprovalForRepo(t, repo, "scope-recovery-historical")
	writeReviewStartCandidate(t, repo, "docs/attempt.md", "# changed\n", 0o644)

	var out bytes.Buffer
	if err := RunReview([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--lineage", historical.Record.State.LineageID, "--next-transition"}, &out); err != nil {
		t.Fatalf("historical lineage STATUS: %v\n%s", err, out.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	if status.Applicability != reviewtransaction.TargetApplicabilityUnrelated ||
		status.Action != reviewtransaction.TargetStatusActionStart ||
		status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionExecute ||
		status.NextTransition.ReasonCode != "fresh_target_ready" {
		t.Fatalf("historical scope change STATUS = %s", out.String())
	}
}

func TestRejectedTargetedValidatorCaptureRoutesEscalatedRecovery(t *testing.T) {
	reviewEnabledHome(t)
	repo, lineage, request := providerCorrectionReadyWithoutVerificationEvidence(t)
	store, err := reviewtransaction.CompactAuthoritativeStore(t.Context(), repo, lineage)
	if err != nil {
		t.Fatalf("open compact store: %v", err)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatalf("load authority: %v", err)
	}

	payload, err := canonicalProviderRoleResult(facadeValidationResult{
		TargetedValidationRequestHash: request.RequestHash,
		CorrectionTargetIdentity:      request.CorrectionTargetIdentity,
		OriginalCriteria: facadeValidationCheck{
			Passed:   false,
			Evidence: []string{"inspected the correction candidate: the critical finding remains"},
		},
		CorrectionRegression: facadeValidationCheck{
			Passed:   true,
			Evidence: []string{"inspected the correction candidate: no unrelated regression"},
		},
		FollowUps: []reviewtransaction.FollowUp{},
	})
	if err != nil {
		t.Fatalf("canonical validator result: %v", err)
	}
	_, _, closure, err := reviewProviderCloseTargetedValidatorRaw(t.Context(), repo, store, record.State, record.State.CapturePhaseRevision, payload)
	if err != nil || closure == nil || closure.State != reviewtransaction.StateEscalated {
		t.Fatalf("rejected validator closure = %#v, %v", closure, err)
	}

	if err := os.WriteFile(filepath.Join(repo, "recovery.go"), []byte("package candidate\n"), 0o644); err != nil {
		t.Fatalf("write recovery.go: %v", err)
	}
	runReviewCLIGit(t, repo, "add", "recovery.go")

	for _, row := range []struct {
		name, contract, schema string
	}{
		{"v2", ReviewIntegrationContractV2, ReviewIntegrationStatusSchemaV9},
	} {
		t.Run(row.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := RunReview([]string{"status", "--cwd", repo, "--contract", row.contract, "--lineage", lineage, "--next-transition"}, &out); err != nil {
				t.Fatalf("escalated STATUS: %v\n%s", err, out.String())
			}
			var status ReviewTargetStatusResult
			decodeStrictReviewJSON(t, out.Bytes(), &status)
			if status.Schema != row.schema ||
				status.Action != reviewtransaction.TargetStatusActionRecover ||
				status.ActionDisposition != reviewtransaction.RecoveryEscalated ||
				status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionExecute ||
				status.NextTransition.Execute == nil || status.NextTransition.Execute.Operation != "review.recover" {
				t.Fatalf("escalated STATUS = %s", out.String())
			}
			if err := status.Validate(); err != nil {
				t.Fatalf("escalated STATUS invalid: %v", err)
			}
			if status.Escalation == nil {
				t.Fatalf("escalated STATUS carries no escalation:\n%s", out.String())
			}
			validatePublishedReviewSchema(t, compileWholeNativeStatusSchema(t, "status-v9.schema.json"), out.Bytes())
		})
	}
}

func TestAcknowledgedTargetRestartIsTheDocumentedStartNotStatus(t *testing.T) {
	if testing.Short() {
		t.Skip("requires git fixtures")
	}
	repo, offered := k14AcknowledgedCommittedRange(t)

	var acknowledged ReviewTargetStatusResult
	for attempt := 0; attempt < 2; attempt++ {
		acknowledged = derivedRangeTerminalStatus(t, repo)
		if acknowledged.TargetIdentity != offered.TargetIdentity ||
			acknowledged.NextTransition == nil || acknowledged.NextTransition.Kind != reviewNextTransitionStop ||
			acknowledged.NextTransition.ReasonCode != "target_already_acknowledged" {
			t.Fatalf("attempt %d: acknowledged STATUS = %#v", attempt, acknowledged.NextTransition)
		}
	}

	row := reviewStopReasonDocsContinuations(t, reviewStopReasonDocsSection(t, assets.MustRead(reviewLedgerContractAsset)))["target_already_acknowledged"]
	matches := acknowledgedRestartCommand.FindAllStringSubmatch(row, -1)
	if len(matches) != 1 {
		t.Fatalf("documented restart commands = %d in row:\n%s", len(matches), row)
	}
	documented := matches[0][1]
	if !strings.Contains(documented,
		"--agent {{LSH_RUNTIME_AGENT_ID}} ") {
		t.Fatalf("documented restart does not declare the runtime: %s", documented)
	}
	if strings.Contains(row, "lsh review status") {
		t.Fatalf("acknowledged row names STATUS as the restart:\n%s", row)
	}
	if !strings.Contains(row,
		"`--base-ref <projection.base_tree> --committed-only`") {
		t.Fatalf("acknowledged row does not name the committed range selector:\n%s", row)
	}

	command := strings.NewReplacer(
		"{{LSH_RUNTIME_AGENT_ID}}", "claude-code",
		"<B>", repo,
		"<target_identity>", acknowledged.TargetIdentity,
		"<projection.projection>", string(acknowledged.Projection.Projection),
	).Replace(documented)
	words := append(strings.Fields(command), "--base-ref", acknowledged.Projection.BaseTree, "--committed-only")

	var out bytes.Buffer
	if err := RunReview(words[2:], &out); err != nil {
		t.Fatalf("documented restart: %v\n%s", err, out.String())
	}
	if strings.Contains(out.String(), "target_already_acknowledged") {
		t.Fatalf("documented restart never reached START:\n%s", out.String())
	}
}
