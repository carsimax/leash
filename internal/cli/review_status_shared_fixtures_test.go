package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// k14JSONPayloadPattern spans the first opening brace to the last closing
// brace of an output, which is where a negotiated envelope sits.
var k14JSONPayloadPattern = regexp.MustCompile(`(?s)\{.*\}`)

// intendedUntrackedStatus runs a plain negotiated STATUS for repo with the
// extra arguments and strictly decodes the result.
func intendedUntrackedStatus(t *testing.T, repo string, args ...string) ReviewTargetStatusResult {
	t.Helper()
	full := append([]string{"--contract", ReviewIntegrationContractV2, "--next-transition", "--cwd", repo}, args...)
	var out bytes.Buffer
	if err := RunReviewStatus(full, &out); err != nil {
		t.Fatalf("review status %v: %v\n%s", args, err, out.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	return status
}

// intendedUntrackedSelection reads the single intended-untracked collect input
// of status and returns its inventory digest and the eligible paths.
func intendedUntrackedSelection(t *testing.T, status ReviewTargetStatusResult) (string, []string) {
	t.Helper()
	transition := status.NextTransition
	if transition == nil || transition.Kind != reviewNextTransitionCollect || transition.Collect == nil || len(transition.Collect.Inputs) != 1 {
		t.Fatalf("selection transition = %#v", transition)
	}
	input := transition.Collect.Inputs[0]
	if input.Name != "intended_untracked_selection" ||
		input.Schema != reviewIntendedUntrackedSelectionSchema ||
		input.CaptureOperation != "external.select_intended_untracked" {
		t.Fatalf("selection input = %#v", input)
	}
	arguments, err := reviewTransitionArgumentMap(input.Arguments)
	if err != nil {
		t.Fatalf("selection arguments: %v", err)
	}
	var paths []string
	if err := json.Unmarshal([]byte(arguments["eligible_paths_json"]), &paths); err != nil {
		t.Fatalf("decode eligible_paths_json: %v", err)
	}
	return arguments["expected_untracked_inventory"], paths
}

// explicitFrozenReviewingStatus runs a negotiated STATUS, bound to lineage when
// one is given, and strictly decodes it.
func explicitFrozenReviewingStatus(t *testing.T, repo, lineage string) ReviewTargetStatusResult {
	t.Helper()
	args := []string{"status", "--contract", ReviewIntegrationContractV2, "--next-transition", "--cwd", repo}
	if lineage != "" {
		args = append(args, "--lineage", lineage)
	}
	var out bytes.Buffer
	if err := RunReview(args, &out); err != nil {
		t.Fatalf("frozen STATUS: %v\n%s", err, out.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	return status
}

// frozenReviewingStatusFixture creates an open reviewing compact authority of
// the given kind directly in the store, without a CLI START.
func frozenReviewingStatusFixture(t *testing.T, kind reviewtransaction.TargetKind, intended []string) (string, reviewtransaction.CompactStore, reviewtransaction.CompactRecord) {
	t.Helper()
	if kind == reviewtransaction.TargetBaseWorkspaceOverlay {
		if len(intended) != 0 {
			t.Fatal("staged frozen fixture does not support intended untracked paths")
		}
		return frozenStagedReviewingStatusFixture(t)
	}
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	base := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
	writeReviewStartCandidate(t, repo, "service-token.ts", "export const token = 'frozen'\n", 0o644)
	target := reviewtransaction.Target{Kind: kind, IntendedUntracked: append([]string{}, intended...)}
	for _, path := range intended {
		writeUndeclaredWorkspaceFile(t, repo, path, "frozen intended\n", 0o644)
	}
	if kind == reviewtransaction.TargetBaseDiff {
		runReviewCLIGit(t, repo, "add", "service-token.ts")
		runReviewCLIGit(t, repo, "commit", "-qm", "frozen base diff")
		target.BaseRef = base
	}
	lineage := "frozen-status-" + strings.ReplaceAll(string(kind), "_", "-")
	store, record := createFrozenReviewingStatusRecord(t, repo, lineage, target)
	return repo, store, record
}

// createFrozenReviewingStatusRecord snapshots target, classifies it and stores
// a fresh reviewing authority for lineage through the atomic START path.
func createFrozenReviewingStatusRecord(t *testing.T, repo, lineage string, target reviewtransaction.Target) (reviewtransaction.CompactStore, reviewtransaction.CompactRecord) {
	t.Helper()
	builder := reviewtransaction.SnapshotBuilder{Repo: repo}
	snapshot, err := builder.BuildStoredSnapshot(t.Context(), target)
	if err != nil {
		t.Fatalf("build frozen snapshot: %v", err)
	}
	risk, lines, err := builder.ClassifySnapshotRisk(t.Context(), snapshot)
	if err != nil {
		t.Fatalf("classify frozen snapshot: %v", err)
	}
	var lenses []string
	switch risk {
	case reviewtransaction.RiskMedium:
		lenses = []string{reviewtransaction.LensReliability}
	case reviewtransaction.RiskHigh:
		lenses = []string{
			reviewtransaction.LensRisk,
			reviewtransaction.LensResilience,
			reviewtransaction.LensReadability,
			reviewtransaction.LensReliability,
		}
	default:
		t.Fatalf("fixture must select reviewer lenses: risk=%s lines=%d", risk, lines)
	}
	state, err := reviewtransaction.NewCompactState(reviewtransaction.Start{
		LineageID:            lineage,
		Mode:                 reviewtransaction.ModeOrdinaryBounded,
		Generation:           1,
		Snapshot:             snapshot,
		PolicyHash:           "sha256:" + strings.Repeat("1", 64),
		RiskLevel:            risk,
		SelectedLenses:       lenses,
		OriginalChangedLines: &lines,
	})
	if err != nil {
		t.Fatalf("new frozen compact state: %v", err)
	}
	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, state.LineageID)
	if err != nil {
		t.Fatalf("open frozen compact store: %v", err)
	}
	lease, err := reviewtransaction.OpenRepositoryIdentityLease(t.Context(), repo)
	if err != nil {
		t.Fatalf("open repository identity lease: %v", err)
	}
	started, err := store.CreateOrReplayAtomicStart(t.Context(), reviewtransaction.CompactAtomicStartRequest{
		State: state,
		Binding: reviewtransaction.CompactAtomicStartBinding{
			LineageID:              state.LineageID,
			WorktreeIdentity:       lease.Identity().RepositoryRef,
			TargetIdentity:         snapshot.Identity,
			Selector:               target,
			PolicyHash:             state.PolicyHash,
			Tier:                   state.RiskLevel,
			SelectedLenses:         append([]string{}, state.SelectedLenses...),
			OriginalChangedLines:   state.OriginalChangedLines,
			CorrectionBudget:       state.CorrectionBudget,
			CorrectionBudgetPolicy: state.CorrectionBudgetPolicy,
		},
	})
	if err != nil {
		t.Fatalf("create frozen atomic start: %v", err)
	}
	return store, started.Record
}

// frozenStagedReviewingStatusFixture keeps an unrelated open lineage next
// to a staged base-workspace-overlay authority under test.
func frozenStagedReviewingStatusFixture(t *testing.T) (string, reviewtransaction.CompactStore, reviewtransaction.CompactRecord) {
	t.Helper()
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "unrelated-token.ts", "export const unrelated = 'open'\n", 0o644)
	_, unrelated := createFrozenReviewingStatusRecord(t, repo, "frozen-staged-unrelated", reviewtransaction.Target{
		Kind:              reviewtransaction.TargetCurrentChanges,
		IntendedUntracked: []string{},
	})
	if unrelated.State.State != reviewtransaction.StateReviewing || len(unrelated.State.SelectedLenses) == 0 {
		t.Fatalf("unrelated open frozen authority = %#v", unrelated.State)
	}
	runReviewCLIGit(t, repo, "commit", "-qm", "commit unrelated authority subject")

	base := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
	writeReviewStartCandidate(t, repo, "service-token.ts", "export const token = 'frozen'\n", 0o644)
	store, record := createFrozenReviewingStatusRecord(t, repo, "frozen-staged-reviewing", reviewtransaction.Target{
		Kind:              reviewtransaction.TargetBaseWorkspaceOverlay,
		BaseRef:           base,
		Projection:        reviewtransaction.ProjectionStaged,
		IntendedUntracked: []string{},
		LedgerIDs:         []string{},
	})
	initial := record.State.InitialSnapshot
	if record.State.State != reviewtransaction.StateReviewing ||
		len(record.State.SelectedLenses) == 0 ||
		initial.Kind != reviewtransaction.TargetBaseWorkspaceOverlay ||
		initial.Projection != reviewtransaction.ProjectionStaged ||
		len(initial.Paths) != 1 || initial.Paths[0] != "service-token.ts" ||
		record.State.Recovery != nil {
		t.Fatalf("open frozen staged authority = %#v", record.State)
	}
	return repo, store, record
}

// captureReviewProcessStderr points os.Stderr at a pipe until the returned
// function is called; that function restores os.Stderr and returns every byte
// written meanwhile. Nothing drains the pipe while capturing, so callers must
// stay under the pipe buffer.
func captureReviewProcessStderr(t *testing.T) func() string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("open stderr pipe: %v", err)
	}
	saved := os.Stderr
	os.Stderr = writer
	var once sync.Once
	var captured string
	stop := func() string {
		once.Do(func() {
			os.Stderr = saved
			_ = writer.Close()
			data, readErr := io.ReadAll(reader)
			_ = reader.Close()
			if readErr != nil {
				t.Fatalf("read captured stderr: %v", readErr)
			}
			captured = string(data)
		})
		return captured
	}
	t.Cleanup(func() { stop() })
	return stop
}

// reviewNegotiatedTransition runs a runtime-bound negotiated STATUS and
// returns the next transition's kind, reason, execute operation and tokens.
func reviewNegotiatedTransition(t *testing.T, repo string, extra ...string) (kind, reason, operation string, tokens []string) {
	t.Helper()
	args := append([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--agent", "claude-code", "--next-transition"}, extra...)
	var out bytes.Buffer
	if err := RunReview(args, &out); err != nil {
		t.Fatalf("negotiated status failed: %v\n%s", err, out.String())
	}
	payload := k14JSONPayloadPattern.Find(out.Bytes())
	if payload == nil {
		t.Fatal("negotiated status produced no JSON payload")
	}
	var envelope struct {
		NextTransition struct {
			Kind       string `json:"kind"`
			ReasonCode string `json:"reason_code"`
			Execute    *struct {
				Operation string `json:"operation"`
				Arguments []struct {
					Token string `json:"token"`
				} `json:"arguments"`
			} `json:"execute"`
		} `json:"next_transition"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil {
		t.Fatalf("parse negotiated status: %v\n%s", err, payload)
	}
	next := envelope.NextTransition
	if next.Execute != nil {
		operation = next.Execute.Operation
		for _, argument := range next.Execute.Arguments {
			tokens = append(tokens, argument.Token)
		}
	}
	return next.Kind, next.ReasonCode, operation, tokens
}

// runReviewStartFollowingConsent runs the START tokens STATUS offered and,
// when START answers with a consent question, runs its granted invocation.
func runReviewStartFollowingConsent(t *testing.T, tokens []string) string {
	t.Helper()
	var out bytes.Buffer
	if err := RunReview(append([]string{"start"}, tokens...), &out); err != nil {
		t.Fatalf("the exact START that STATUS offered failed: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "lsh.review-integration.consent/v3") {
		return out.String()
	}
	var envelope struct {
		Choices []struct {
			Answer     string `json:"answer"`
			Invocation string `json:"invocation"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(k14JSONPayloadPattern.Find(out.Bytes()), &envelope); err != nil {
		t.Fatalf("parse consent envelope: %v\n%s", err, out.String())
	}
	for _, choice := range envelope.Choices {
		if choice.Answer != "granted" {
			continue
		}
		var granted bytes.Buffer
		if err := RunReview(invocationArgs(t, choice.Invocation), &granted); err != nil {
			t.Fatalf("the granted invocation the consent envelope named failed: %v\n%s", err, granted.String())
		}
		return granted.String()
	}
	t.Fatalf("consent envelope carries no granted choice\n%s", out.String())
	return ""
}

// runTransitionTokens runs verb with the tokens of arguments, in order.
func runTransitionTokens(t *testing.T, verb string, arguments []ReviewTransitionArgument) {
	t.Helper()
	args := []string{verb}
	for _, argument := range arguments {
		args = append(args, argument.Token)
	}
	var out bytes.Buffer
	if err := RunReview(args, &out); err != nil {
		t.Fatalf("%s: %v\n%s", verb, err, out.String())
	}
}
