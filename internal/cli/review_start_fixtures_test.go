package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	rt "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Shared START fixtures. Many test files in this package build candidates and
// run negotiated START through these helpers, so their names and signatures
// are fixed.

// gitKnowsReviewPath reports whether Git already tracks path in repo; a path
// that is only in the index counts as known.
func gitKnowsReviewPath(repo, path string) bool {
	cmd := exec.Command("git", "-C", repo, "ls-files", "--error-unmatch", "--", path)
	return cmd.Run() == nil
}

// writeReviewStartCandidate writes a declared candidate file. A path Git does
// not know yet is staged (and marked executable in the index when mode has an
// execute bit); a known path is rewritten and left unstaged.
func writeReviewStartCandidate(t *testing.T, repo, path, contents string, mode os.FileMode) {
	t.Helper()
	full := filepath.Join(repo, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("create directory for %s: %v", path, err)
	}
	known := gitKnowsReviewPath(repo, path)
	if err := os.WriteFile(full, []byte(contents), mode); err != nil {
		t.Fatalf("write candidate %s: %v", path, err)
	}
	if known {
		return
	}
	runReviewCLIGit(t, repo, "add", "--", path)
	if mode&0o111 != 0 {
		runReviewCLIGit(t, repo, "update-index", "--chmod=+x", "--", path)
	}
}

// writeUndeclaredWorkspaceFile writes a file into the workspace without telling
// Git about it, so it stays untracked.
func writeUndeclaredWorkspaceFile(t *testing.T, repo, path, contents string, mode os.FileMode) {
	t.Helper()
	full := filepath.Join(repo, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("create directory for %s: %v", path, err)
	}
	if err := os.WriteFile(full, []byte(contents), mode); err != nil {
		t.Fatalf("write workspace file %s: %v", path, err)
	}
}

// boundNegotiatedStartArgs returns a copy of args that also names the frozen
// target identity the request selects, as a negotiated START requires.
func boundNegotiatedStartArgs(t *testing.T, args []string) []string {
	t.Helper()
	bound := append([]string(nil), args...)
	cwd := "."
	projection := string(rt.ProjectionWorkspace)
	projectionGiven := false
	baseRef := ""
	overlay := false
	for index, token := range bound {
		name, value := token, ""
		if before, after, found := strings.Cut(token, "="); found {
			name, value = before, after
		} else if index+1 < len(bound) && !strings.HasPrefix(bound[index+1], "--") {
			value = bound[index+1]
		}
		switch name {
		case "--cwd":
			cwd = value
		case "--projection":
			projection = value
			projectionGiven = true
		case "--base-ref":
			baseRef = value
		case "--workspace-overlay":
			overlay = true
		}
	}
	target := rt.Target{
		Kind:              rt.TargetCurrentChanges,
		Projection:        rt.Projection(projection),
		IntendedUntracked: []string{},
	}
	if baseRef != "" {
		target.Kind = rt.TargetBaseDiff
		target.BaseRef = baseRef
	}
	if overlay {
		target.Kind = rt.TargetBaseWorkspaceOverlay
	}
	snapshot, err := rt.SnapshotBuilder{Repo: cwd}.Build(context.Background(), target)
	if err != nil {
		t.Fatalf("build bound START target: %v", err)
	}
	bound = append(bound, "--target", snapshot.Identity)
	if !projectionGiven {
		bound = append(bound, "--projection", projection)
	}
	if baseRef != "" && !overlay {
		bound = append(bound, "--committed-only")
	}
	return bound
}

// decodeNegotiatedReviewStart strictly decodes one negotiated START envelope.
func decodeNegotiatedReviewStart(t *testing.T, payload []byte) ReviewIntegrationStartResult {
	t.Helper()
	var result ReviewIntegrationStartResult
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&result); err != nil {
		t.Fatalf("decode negotiated START: %v\n%s", err, payload)
	}
	return result
}

// negotiatedReviewStartFailure formats a failed START with its full output, so
// the failure's cause and details reach the test log.
func negotiatedReviewStartFailure(err error, output string) string {
	return fmt.Sprintf("negotiated review START failed: %v\noutput:\n%s", err, output)
}

// runNegotiatedReviewStartWith runs a bound negotiated START for lineage with
// extra arguments and returns the validated envelope.
func runNegotiatedReviewStartWith(t *testing.T, repo, lineage string, extra ...string) ReviewIntegrationStartResult {
	t.Helper()
	args := append([]string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", lineage}, extra...)
	var out bytes.Buffer
	if err := RunReview(boundNegotiatedStartArgs(t, args), &out); err != nil {
		t.Fatal(negotiatedReviewStartFailure(err, out.String()))
	}
	result := decodeNegotiatedReviewStart(t, out.Bytes())
	if err := result.Validate(); err != nil {
		t.Fatalf("negotiated START envelope invalid: %v\n%s", err, out.String())
	}
	return result
}

// runNegotiatedReviewStart runs a bound negotiated START with no extra arguments.
func runNegotiatedReviewStart(t *testing.T, repo, lineage string) ReviewIntegrationStartResult {
	t.Helper()
	return runNegotiatedReviewStartWith(t, repo, lineage)
}

// runConsentRelayStart runs START with args as given and returns its output.
func runConsentRelayStart(t *testing.T, args []string) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	if err := RunReview(args, &out); err != nil {
		t.Fatalf("negotiated START: %v\n%s", err, out.String())
	}
	return &out
}

// decodeConsentQuestion strictly decodes a consent question.
func decodeConsentQuestion(t *testing.T, payload []byte) ReviewIntegrationConsentResult {
	t.Helper()
	var question ReviewIntegrationConsentResult
	decodeStrictReviewJSON(t, payload, &question)
	return question
}

// invocationArgs parses a printed consent follow-up and returns its words from
// "start" on, ready to pass to RunReview.
func invocationArgs(t *testing.T, invocation string) []string {
	t.Helper()
	words, err := SplitPrintedCommandWords(invocation)
	if err != nil {
		t.Fatalf("parse consent invocation: %v", err)
	}
	if len(words) < 3 || words[0] != "lsh" || words[1] != "review" || words[2] != "start" {
		t.Fatalf("consent invocation is not a runnable lsh review start command: %q", invocation)
	}
	return words[2:]
}

// reviewRecoveryAuthorization renders the canonical maintainer authorization
// text that review recover accepts.
func reviewRecoveryAuthorization(lineage, revision, identity, actor, reason string) string {
	return strings.Join([]string{
		"lsh.review-recovery-authorization/v1",
		"predecessor_lineage=" + lineage,
		"predecessor_revision=" + revision,
		"target_identity=" + identity,
		"actor=" + actor,
		"reason=" + reason,
	}, "\n")
}

// approvedWorkspaceOverlayRecoveryPredecessor builds a repository with an
// approved, closed workspace-overlay review under lineage. The caller sets HOME.
func approvedWorkspaceOverlayRecoveryPredecessor(t *testing.T, lineage string) (string, rt.CompactRecord) {
	t.Helper()
	repo := initReviewCLIRepo(t)
	base := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
	if err := os.WriteFile(filepath.Join(repo, "committed.txt"), []byte("committed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runReviewCLIGit(t, repo, "add", "committed.txt")
	runReviewCLIGit(t, repo, "commit", "-qm", "branch")
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("overlay\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The CLI refuses a direct overlay START now; the legacy route only sets up authority.
	if err := runLegacyFacadeStartForTest(t, []string{"--cwd", repo, "--base-ref", base, "--workspace-overlay", "--lineage", lineage}, io.Discard); err != nil {
		t.Fatalf("legacy overlay START: %v", err)
	}
	store, err := rt.CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		t.Fatal(err)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	record = captureCompactTestReview(t, repo, store, record, nil)
	state := record.State
	view, err := state.CompactReviewView()
	if err != nil {
		t.Fatal(err)
	}
	if err := state.CompleteReview(compactReviewInputFromView(view)); err != nil {
		t.Fatal(err)
	}
	if err := state.CloseCleanReviewOnLastEvent(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Replace(record.Revision, "review/complete-review", state); err != nil {
		t.Fatal(err)
	}
	record, err = store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return repo, record
}
