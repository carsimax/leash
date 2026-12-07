package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const (
	// k18CandidateV1 is the wrong candidate the committed corrections start from.
	k18CandidateV1 = "package candidate\nfunc value() int {\n\treturn 1\n}\n"
	// k18CandidateV2 is the corrected candidate.
	k18CandidateV2 = "package candidate\nfunc value() int {\n\treturn 2\n}\n"
	// k18OneLineCandidateV1 and k18OneLineCandidateV2 are the compact
	// single-function candidates of the base-diff correction fixtures.
	k18OneLineCandidateV1 = "package candidate\n\nfunc value() int { return 1 }\n"
	k18OneLineCandidateV2 = "package candidate\n\nfunc value() int { return 2 }\n"
)

// k18R3Finding returns the blocking deterministic finding on candidate.go:3,
// with or without its R3-001 identifier.
func k18R3Finding(withID bool) facadeFinding {
	finding := facadeFinding{
		Location:          "candidate.go:3",
		Severity:          "CRITICAL",
		Claim:             "candidate is wrong",
		ProofRefs:         []string{"candidate.go:3 changed hunk"},
		EvidenceClass:     reviewtransaction.EvidenceDeterministic,
		CausalDisposition: reviewtransaction.CausalIntroduced,
	}
	if withID {
		finding.ID = "R3-001"
	}
	return finding
}

// k18LegacyStart runs the test-only legacy START and strictly decodes it.
func k18LegacyStart(t *testing.T, args ...string) ReviewFacadeStartResult {
	t.Helper()
	payload, err := runLegacyFacadeStartForTestBytes(t, args)
	if err != nil {
		t.Fatalf("legacy START %v: %v\n%s", args, err, payload)
	}
	var started ReviewFacadeStartResult
	decodeStrictReviewJSON(t, payload, &started)
	return started
}

// k18LoadRecord opens the lineage's authoritative compact store and loads its
// current record.
func k18LoadRecord(t *testing.T, repo, lineage string) reviewtransaction.CompactRecord {
	t.Helper()
	store, err := reviewtransaction.CompactAuthoritativeStore(t.Context(), repo, lineage)
	if err != nil {
		t.Fatalf("open compact store for %s: %v", lineage, err)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatalf("load compact record for %s: %v", lineage, err)
	}
	return record
}

// k18StatusTokens returns the verb of execution (its operation without the
// review. prefix) followed by every argument token.
func k18StatusTokens(execution *ReviewTransitionExecution) []string {
	args := []string{strings.TrimPrefix(execution.Operation, "review.")}
	for _, argument := range execution.Arguments {
		args = append(args, argument.Token)
	}
	return args
}

// k18StubProviderLane makes the provider adapter answer raw for agent and fail
// for any other runtime until the test ends.
func k18StubProviderLane(t *testing.T, agent model.AgentID, raw []byte) {
	t.Helper()
	previous := reviewProviderAdapterFor
	reviewProviderAdapterFor = func(_ reviewerprovider.Contract, requested model.AgentID) (reviewerprovider.Adapter, error) {
		if requested != agent {
			return nil, errors.New("unexpected runtime")
		}
		return providerTestAdapter{raw: raw}, nil
	}
	t.Cleanup(func() { reviewProviderAdapterFor = previous })
}

// TestCommittedBaseDiffLastReviewerCapturePublishesExactStatusContinuation
// checks that the last reviewer capture of a committed base-diff review
// closing correction_required publishes a runnable status continuation bound
// to the frozen base tree, which keeps answering after the base branch moves.
func TestCommittedBaseDiffLastReviewerCapturePublishesExactStatusContinuation(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	runReviewCLIGit(t, repo, "branch", "frozen-base", "HEAD")
	writeReviewStartCandidate(t, repo, "candidate.go", k18CandidateV1, 0o755)
	runReviewCLIGit(t, repo, "add", "candidate.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "wrong candidate")

	const lineage = "committed-last-capture-continuation"
	started := k18LegacyStart(t, "--cwd", repo, "--lineage", lineage, "--base-ref", "frozen-base", "--committed-only")
	record := k18LoadRecord(t, repo, lineage)

	last := len(started.SelectedLenses) - 1
	var closureOut bytes.Buffer
	for order := range started.SelectedLenses {
		if order == last {
			captureCLIReviewerResultWithFindings(t, repo, started, order, []facadeFinding{k18R3Finding(true)}, &closureOut)
			continue
		}
		var discarded bytes.Buffer
		captureCleanCLIReviewerResult(t, repo, started, order, &discarded)
	}

	var closure struct {
		Schema             string                     `json:"schema"`
		Operation          string                     `json:"operation"`
		LineageID          string                     `json:"lineage_id"`
		State              reviewtransaction.State    `json:"state"`
		StatusContinuation *ReviewTransitionExecution `json:"status_continuation"`
	}
	if err := json.Unmarshal(closureOut.Bytes(), &closure); err != nil {
		t.Fatalf("decode committed final capture closure: %v\n%s", err, closureOut.String())
	}
	if closure.Schema != reviewLastEventClosureSchema || closure.Operation != "review/capture-result" ||
		closure.LineageID != lineage || closure.State != reviewtransaction.StateCorrectionRequired {
		t.Fatalf("committed final capture closure = %s, want correction-required public closure", closureOut.String())
	}
	continuation := closure.StatusContinuation
	if continuation == nil {
		t.Fatalf("committed correction closure lacks required status_continuation: %s", closureOut.String())
	}
	if continuation.Operation != "review.status" || continuation.Command == "" {
		t.Fatalf("status continuation = %s, want a review.status command", k18JSON(continuation))
	}

	arguments, err := reviewTransitionArgumentMap(continuation.Arguments, continuation.Operation)
	if err != nil {
		t.Fatalf("status continuation argument map: %v", err)
	}
	want := map[string]string{
		"cwd":             repo,
		"contract":        ReviewIntegrationContractV2,
		"next-transition": "true",
		"lineage":         lineage,
		"base-ref":        record.State.InitialSnapshot.BaseTree,
		"committed-only":  "true",
	}
	if len(arguments) != len(want) {
		t.Fatalf("status continuation arguments = %v, want exactly %v", arguments, want)
	}
	for name, value := range want {
		if arguments[name] != value {
			t.Fatalf("status continuation argument %q = %s, want %s; all=%v", name, arguments[name], value, arguments)
		}
	}
	for _, argument := range continuation.Arguments {
		if argument.Token != "--"+argument.Name+"="+argument.Value {
			t.Fatalf("status continuation token %q, want --%s=%s", argument.Token, argument.Name, argument.Value)
		}
	}
	if line := reviewTransitionCommandLine(continuation.Operation, continuation.Arguments); continuation.Command != line {
		t.Fatalf("status continuation command = %q, want %q", continuation.Command, line)
	}

	runReviewCLIGit(t, repo, "branch", "-f", "frozen-base", "HEAD")
	var statusOut bytes.Buffer
	if err := RunReview(k18StatusTokens(continuation), &statusOut); err != nil {
		t.Fatalf("run closure status continuation unchanged: %v\n%s", err, statusOut.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, statusOut.Bytes(), &status)
	if status.NextTransition == nil || status.NextTransition.ReasonCode != "correction_plan_required" {
		t.Fatalf("continuation STATUS transition = %s, want correction_plan_required", k18JSON(status.NextTransition))
	}
}

// TestCommittedBaseDiffCorrectionReentryRunsReturnedContinuationForAdvertisedLanes
// checks, for every in-process capture lane, that a blocking capture on a
// committed START returns a continuation carrying the lane and the frozen
// committed selectors, which re-enters the lineage at its correction plan.
func TestCommittedBaseDiffCorrectionReentryRunsReturnedContinuationForAdvertisedLanes(t *testing.T) {
	for _, agent := range []model.AgentID{model.AgentClaudeCode} {
		t.Run(string(agent), func(t *testing.T) {
			reviewEnabledHome(t)
			repo := initReviewCLIRepo(t)
			baseTree := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD^{tree}"))
			writeReviewStartCandidate(t, repo, "candidate.go", k18CandidateV1, 0o644)
			runReviewCLIGit(t, repo, "add", "candidate.go")
			runReviewCLIGit(t, repo, "commit", "-qm", "candidate")

			lineage := "committed-" + string(agent) + "-closure"
			startArgs := boundNegotiatedStartArgs(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", lineage, "--base-ref", baseTree})
			var startOut bytes.Buffer
			if err := RunReview(startArgs, &startOut); err != nil {
				t.Fatal(negotiatedReviewStartFailure(err, startOut.String()))
			}
			started := decodeNegotiatedReviewStart(t, startOut.Bytes())
			if started.LineageID != lineage || len(started.SelectedLenses) == 0 {
				t.Fatalf("committed negotiated START = %s", startOut.String())
			}
			record := k18LoadRecord(t, repo, lineage)
			if got := record.State.InitialSnapshot.BaseTree; got != baseTree {
				t.Fatalf("committed START base tree = %s, want frozen %s", got, baseTree)
			}
			context := started.RepositoryContext
			if context == nil || len(started.SelectedLenses) != 1 {
				t.Fatalf("committed START = %s, want one provider-owned lens", startOut.String())
			}

			lens := started.SelectedLenses[0]
			result := admittedReviewerResultForTest(t, repo, record, lens, 0)
			result.Findings = []facadeFinding{k18R3Finding(true)}
			payload, err := json.Marshal(result)
			if err != nil {
				t.Fatalf("marshal reviewer payload: %v", err)
			}
			k18StubProviderLane(t, agent, payload)

			var captureOut bytes.Buffer
			captureArgs := []string{
				"--cwd", repo, "--repository-context", context.Handle, "--lineage", lineage,
				"--target", context.TargetIdentity, "--expected-revision", context.Revision,
				"--lens", lens, "--order", "0", "--agent", string(agent),
			}
			if err := RunReviewCaptureResult(captureArgs, &captureOut); err != nil {
				t.Fatalf("%s final capture: %v\n%s", agent, err, captureOut.String())
			}
			var closure reviewLastEventClosureResult
			decodeStrictReviewJSON(t, captureOut.Bytes(), &closure)
			if closure.LineageID != lineage || closure.State != reviewtransaction.StateCorrectionRequired || closure.StatusContinuation == nil {
				t.Fatalf("%s terminal committed closure = %s", agent, captureOut.String())
			}
			continuation := closure.StatusContinuation
			if continuation.Operation != "review.status" {
				t.Fatalf("%s continuation operation = %s, want review.status", agent, continuation.Operation)
			}
			selectors, err := reviewTransitionArgumentMap(continuation.Arguments, continuation.Operation)
			if err != nil || selectors["agent"] != string(agent) || selectors["base-ref"] != baseTree || selectors["committed-only"] != "true" {
				t.Fatalf("%s continuation selectors = %v (err %v)", agent, selectors, err)
			}
			verb, ok := reviewTransitionCommandVerb(continuation.Operation)
			if !ok {
				t.Fatalf("%s continuation operation %s has no dispatched verb", agent, continuation.Operation)
			}
			args := []string{verb}
			for _, argument := range continuation.Arguments {
				args = append(args, argument.Token)
			}
			var statusOut bytes.Buffer
			if err := RunReview(args, &statusOut); err != nil {
				t.Fatalf("%s closure re-entry: %v\n%s", agent, err, statusOut.String())
			}
			var status ReviewTargetStatusResult
			decodeStrictReviewJSON(t, statusOut.Bytes(), &status)
			if status.Authority == nil || status.Authority.LineageID != lineage ||
				status.NextTransition == nil || status.NextTransition.ReasonCode != "correction_plan_required" {
				t.Fatalf("%s closure re-entry = authority=%s transition=%s", agent, k18JSON(status.Authority), k18JSON(status.NextTransition))
			}
		})
	}
}

// TestCorrectionStatusContinuationUsesFrozenTargetSelectors checks that the
// correction continuation carries exactly the selectors of the frozen kind and
// projection, and no agent for an empty runtime.
func TestCorrectionStatusContinuationUsesFrozenTargetSelectors(t *testing.T) {
	const baseTree = "0123456789abcdef0123456789abcdef01234567"
	rows := []struct {
		name       string
		kind       reviewtransaction.TargetKind
		projection reviewtransaction.Projection
		required   map[string]string
		absent     []string
	}{
		{
			name: "workspace", kind: reviewtransaction.TargetCurrentChanges, projection: reviewtransaction.ProjectionWorkspace,
			absent: []string{"agent", "base-ref", "committed-only", "workspace-overlay", "projection"},
		},
		{
			name: "staged", kind: reviewtransaction.TargetCurrentChanges, projection: reviewtransaction.ProjectionStaged,
			required: map[string]string{"projection": "staged"},
			absent:   []string{"agent", "base-ref", "committed-only", "workspace-overlay"},
		},
		{
			name: "workspace-overlay", kind: reviewtransaction.TargetBaseWorkspaceOverlay, projection: reviewtransaction.ProjectionWorkspace,
			required: map[string]string{"base-ref": baseTree, "workspace-overlay": "true"},
			absent:   []string{"agent", "committed-only", "projection"},
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			state := reviewtransaction.CompactState{
				LineageID: "correction-status-" + row.name,
				InitialSnapshot: reviewtransaction.Snapshot{
					Kind:       row.kind,
					Projection: row.projection,
					BaseTree:   baseTree,
					Identity:   "sha256:" + strings.Repeat("a", 64),
				},
			}
			continuation := reviewCorrectionStatusContinuation("/frozen/repository", state, "sha256:"+strings.Repeat("b", 64), "")
			if continuation == nil {
				t.Fatalf("%s continuation is nil", row.name)
			}
			arguments, err := reviewTransitionArgumentMap(continuation.Arguments, continuation.Operation)
			if err != nil {
				t.Fatalf("%s continuation argument map: %v", row.name, err)
			}
			for name, want := range row.required {
				if got := arguments[name]; got != want {
					t.Fatalf("%s selector %q = %s, want %s", row.name, name, got, want)
				}
			}
			for _, name := range row.absent {
				if _, present := arguments[name]; present {
					t.Fatalf("%s continuation added non-applicable selector %q: %v", row.name, name, arguments)
				}
			}
		})
	}
}

// TestCorrectionStatusContinuationRefusesUnsupportedTargetKind checks that
// kinds outside the supported three produce no continuation at all.
func TestCorrectionStatusContinuationRefusesUnsupportedTargetKind(t *testing.T) {
	for _, kind := range []reviewtransaction.TargetKind{
		reviewtransaction.TargetExactRevision,
		reviewtransaction.TargetFixDiff,
		reviewtransaction.TargetKind("malformed-target-kind"),
	} {
		t.Run(string(kind), func(t *testing.T) {
			state := reviewtransaction.CompactState{
				LineageID: "unsupported-correction-status",
				InitialSnapshot: reviewtransaction.Snapshot{
					Kind:     kind,
					Identity: "sha256:" + strings.Repeat("a", 64),
				},
			}
			if continuation := reviewCorrectionStatusContinuation("/frozen/repository", state, "sha256:"+strings.Repeat("b", 64), model.AgentClaudeCode); continuation != nil {
				t.Fatalf("unsupported target kind %q emitted selector-incomplete continuation %s", kind, k18JSON(continuation))
			}
		})
	}
}
