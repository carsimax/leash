package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// unavailableProcessTemp points every temp variable at a path that is
// never created and returns it. Call it after setup that needs a temp dir.
func unavailableProcessTemp(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "unavailable-process-temp")
	for _, name := range []string{"TEMP", "TMP", "TMPDIR"} {
		t.Setenv(name, path)
	}
	return path
}

// requireNoReviewProcessTempResidue reports every temporary Git artifact
// review left under the repository's git directories.
func requireNoReviewProcessTempResidue(t *testing.T, repo string) {
	t.Helper()
	walked := map[string]bool{}
	for _, selector := range []string{"--git-dir", "--git-common-dir"} {
		dir := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", selector))
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(repo, dir)
		}
		if walked[dir] {
			continue
		}
		walked[dir] = true
		err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			name := entry.Name()
			if strings.HasPrefix(name, ".lsh-review-index-") || strings.HasPrefix(name, ".lsh-frozen-git-") {
				t.Errorf("review left a temporary Git artifact behind: %s", path)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
}

// negotiatedStatusArgs is the manual compatibility STATUS, without a
// runtime agent.
func negotiatedStatusArgs(repo, contract string, selectors ...string) []string {
	return append([]string{"status", "--cwd", repo, "--contract", contract, "--next-transition"}, selectors...)
}

// dirtyTrackedCandidate modifies the tracked file only.
func dirtyTrackedCandidate(t *testing.T, repo string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("base\ncandidate\n"), 0o644); err != nil {
		t.Fatalf("write tracked.txt: %v", err)
	}
}

func TestNegotiatedStatusUnderUnavailableProcessTempOffersFreshStartOnBothContracts(t *testing.T) {
	reviewEnabledHome(t)
	for _, contract := range []string{ReviewIntegrationContractV2, ReviewIntegrationContractV2} {
		t.Run(contract, func(t *testing.T) {
			repo := initReviewCLIRepo(t)
			dirtyTrackedCandidate(t, repo)
			unavailableProcessTemp(t)

			var out bytes.Buffer
			if err := RunReview(negotiatedStatusArgs(repo, contract), &out); err != nil {
				t.Fatalf("STATUS without process temp: %v\n%s", err, out.String())
			}
			var status ReviewTargetStatusResult
			decodeStrictReviewJSON(t, out.Bytes(), &status)
			if status.Contract != contract ||
				status.Applicability != reviewtransaction.TargetApplicabilityUnrelated ||
				status.Action != reviewtransaction.TargetStatusActionStart ||
				status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionExecute ||
				status.NextTransition.Execute == nil || status.NextTransition.Execute.Operation != "review.start" ||
				status.Authority != nil {
				t.Fatalf("STATUS without process temp = %s", out.String())
			}
			requireNoReviewProcessTempResidue(t, repo)
		})
	}
}

func TestNegotiatedStatusUnderUnavailableProcessTempResolvesWorkspaceOverlayBaseRef(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	base := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "--abbrev-ref", "HEAD"))
	dirtyTrackedCandidate(t, repo)
	unavailableProcessTemp(t)

	var out bytes.Buffer
	if err := RunReview(negotiatedStatusArgs(repo, ReviewIntegrationContractV2, "--workspace-overlay", "--base-ref", base), &out); err != nil {
		t.Fatalf("overlay STATUS without process temp: %v\n%s", err, out.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	if strings.Contains(out.String(), "operation_outcome_unknown") {
		t.Fatalf("overlay STATUS reports an unknown outcome:\n%s", out.String())
	}
	if status.Applicability != reviewtransaction.TargetApplicabilityUnrelated ||
		status.Action != reviewtransaction.TargetStatusActionStart ||
		status.NextTransition == nil || status.NextTransition.Execute == nil ||
		status.NextTransition.Execute.Operation != "review.start" ||
		status.Authority != nil {
		t.Fatalf("overlay STATUS without process temp = %s", out.String())
	}
	requireNoReviewProcessTempResidue(t, repo)
}

func TestNegotiatedStatusUnderUnavailableProcessTempContinuesCompactCorrection(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "internal/candidate.go", "package candidate\n\nfunc value() int { return 1 }\n", 0o644)

	payload, err := runLegacyFacadeStartForTestBytes(t, []string{"--cwd", repo, "--lineage", "restricted-temp-correction-continuation"})
	if err != nil {
		t.Fatalf("legacy START: %v\n%s", err, payload)
	}
	var started ReviewFacadeStartResult
	decodeStrictReviewJSON(t, payload, &started)
	if len(started.SelectedLenses) == 0 {
		t.Fatalf("legacy START selected no lens: %#v", started)
	}
	lineage := started.LineageID

	captureCLIReviewerResultWithFindings(t, repo, started, 0, []facadeFinding{{
		Location:          "internal/candidate.go:3",
		Severity:          "CRITICAL",
		Claim:             "candidate value is wrong",
		ProofRefs:         []string{"internal/candidate.go:3 changed hunk"},
		EvidenceClass:     reviewtransaction.EvidenceDeterministic,
		CausalDisposition: reviewtransaction.CausalIntroduced,
	}}, &bytes.Buffer{})
	captureCorrectionPlanFromCurrentStatus(t, repo, lineage, 1)
	writeReviewStartCandidate(t, repo, "internal/candidate.go", "package candidate\n\nfunc value() int { return 2 }\n", 0o644)

	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		t.Fatalf("open compact store: %v", err)
	}
	before, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatalf("read authority state: %v", err)
	}
	unavailableProcessTemp(t)

	var out bytes.Buffer
	if err := RunReview(negotiatedStatusArgs(repo, ReviewIntegrationContractV2, "--lineage", lineage), &out); err != nil {
		t.Fatalf("correction STATUS without process temp: %v\n%s", err, out.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	if status.Authority == nil || status.Authority.State != reviewtransaction.StateCorrectionRequired ||
		status.ValidationRequest != nil ||
		status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionStop ||
		status.NextTransition.ReasonCode != "manual_intervention_required" {
		t.Fatalf("correction STATUS without process temp = %s", out.String())
	}

	after, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatalf("reread authority state: %v", err)
	}
	if !bytes.Equal(after, before) {
		t.Fatal("STATUS rewrote the authority state")
	}
	requireNoReviewProcessTempResidue(t, repo)
}

func TestNegotiatedStatusLeavesNoTemporaryGitArtifactsAfterFailure(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	dirtyTrackedCandidate(t, repo)

	var startOut bytes.Buffer
	if err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "restricted-temp-unreadable-authority"}, &startOut); err != nil {
		t.Fatalf("START: %v\n%s", err, startOut.String())
	}
	var started ReviewFacadeStartResult
	if err := json.Unmarshal(startOut.Bytes(), &started); err != nil {
		t.Fatalf("decode START: %v\n%s", err, startOut.String())
	}

	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, started.LineageID)
	if err != nil {
		t.Fatalf("open compact store: %v", err)
	}
	if err := os.Remove(store.StatePath()); err != nil {
		t.Fatalf("remove authority state: %v", err)
	}
	if err := os.Mkdir(store.StatePath(), 0o755); err != nil {
		t.Fatalf("replace authority state with a directory: %v", err)
	}
	unavailableProcessTemp(t)

	var out bytes.Buffer
	if err := RunReview(negotiatedStatusArgs(repo, ReviewIntegrationContractV2, "--lineage", started.LineageID), &out); err == nil {
		t.Fatalf("negotiated status converted unreadable authority into semantic output\n%s", out.String())
	}
	if failure := decodeReviewIntegrationFailure(t, out.Bytes()); failure.MutationOutcome != ReviewMutationNotStarted {
		t.Fatalf("failure mutation outcome = %q", failure.MutationOutcome)
	}
	requireNoReviewProcessTempResidue(t, repo)
}
