package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// k18ForecastCommittedCorrection leaves lineage committed-correction, frozen
// against the frozen-base branch, in correction_required with an accepted
// two-line correction plan. It returns the repository, the base branch name
// and the lineage.
func k18ForecastCommittedCorrection(t *testing.T) (string, string, string) {
	t.Helper()
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	const base = "frozen-base"
	runReviewCLIGit(t, repo, "branch", base, "HEAD")
	writeReviewStartCandidate(t, repo, "candidate.go", k18CandidateV1, 0o755)
	runReviewCLIGit(t, repo, "add", "candidate.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "wrong candidate")

	const lineage = "committed-correction"
	started := k18LegacyStart(t, "--cwd", repo, "--lineage", lineage, "--base-ref", base, "--committed-only")
	resultDir := t.TempDir()
	resultPaths := make([]string, 0, len(started.SelectedLenses))
	for index, lens := range started.SelectedLenses {
		findings := []facadeFinding{}
		if index == 0 {
			findings = append(findings, k18R3Finding(false))
		}
		path := filepath.Join(resultDir, fmt.Sprintf("reviewer-%d.json", index))
		writeReviewCLIJSON(t, path, facadeReviewerResult{
			Lens:     lens,
			Findings: findings,
			Evidence: []string{"reviewed frozen committed candidate"},
		})
		resultPaths = append(resultPaths, path)
	}
	if err := captureReviewCLIResultFiles(t, repo, lineage, resultPaths); err != nil {
		t.Fatalf("capture committed correction reviewer results: %v", err)
	}
	captureCorrectionPlanFromCurrentStatus(t, repo, lineage, 2)

	record := k18LoadRecord(t, repo, lineage)
	planned := record.State.ProposedCorrectionLines
	if record.State.State != reviewtransaction.StateCorrectionRequired || planned == nil || *planned != 2 {
		t.Fatalf("committed correction fixture = %s, want an open two-line compact correction", k18JSON(record.State))
	}
	return repo, base, lineage
}

// k18CommitCandidateCorrection commits candidate v2 over the wrong candidate.
func k18CommitCandidateCorrection(t *testing.T, repo string) {
	t.Helper()
	writeReviewStartCandidate(t, repo, "candidate.go", k18CandidateV2, 0o644)
	runReviewCLIGit(t, repo, "add", "candidate.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "correct candidate")
}

// k18StartSecondCommittedCorrection opens another committed-only lineage on
// baseRef, optionally selecting intended untracked paths, blocks it with the
// R3 finding on its first lens and accepts a correction plan of
// correctionLines lines.
func k18StartSecondCommittedCorrection(t *testing.T, repo, lineage, baseRef string, intendedUntracked []string, correctionLines int) {
	t.Helper()
	args := []string{"--cwd", repo, "--lineage", lineage, "--base-ref", baseRef, "--committed-only"}
	if len(intendedUntracked) > 0 {
		_, digest, err := reviewtransaction.SnapshotBuilder{Repo: repo}.IntendedUntrackedInventory(t.Context())
		if err != nil {
			t.Fatalf("intended untracked inventory: %v", err)
		}
		args = append(args, "--untracked-scope", "select", "--expected-untracked-inventory", digest)
		for _, path := range intendedUntracked {
			args = append(args, "--intended-untracked", path)
		}
	}
	started := k18LegacyStart(t, args...)
	for order := range started.SelectedLenses {
		findings := []facadeFinding{}
		if order == 0 {
			findings = []facadeFinding{k18R3Finding(false)}
		}
		var discarded bytes.Buffer
		captureCLIReviewerResultWithFindings(t, repo, started, order, findings, &discarded)
	}
	captureCorrectionPlanFromCurrentStatus(t, repo, lineage, correctionLines)
}

// TestSelectorlessCommittedCorrectionFailsClosedForUnreadableAuthority checks
// that an unreadable authority state makes the lineage-bound committed STATUS
// fail with a path error instead of choosing another lineage.
func TestSelectorlessCommittedCorrectionFailsClosedForUnreadableAuthority(t *testing.T) {
	repo, base, lineage := k18ForecastCommittedCorrection(t)
	record := k18LoadRecord(t, repo, lineage)
	k18CommitCandidateCorrection(t, repo)
	runReviewCLIGit(t, repo, "branch", "-f", base, "HEAD")

	blocked := filepath.Join(reviewCLICompactStoreDir(repo, "unreadable-authority"), "review-state.json")
	if err := os.MkdirAll(blocked, 0o755); err != nil {
		t.Fatalf("create unreadable authority: %v", err)
	}

	var out bytes.Buffer
	err := RunReview([]string{
		"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition",
		"--lineage", "unreadable-authority", "--base-ref", record.State.InitialSnapshot.BaseTree, "--committed-only",
	}, &out)
	if err == nil {
		t.Fatalf("selector-less status selected a recoverable lineage despite unreadable authority: %s", out.String())
	}
	var pathErr *os.PathError
	if !errors.As(err, &pathErr) {
		t.Fatalf("selector-less status error = %T %v, want operational path error", err, err)
	}
}

// TestSelectorlessCommittedCorrectionFailsClosedForOperationalReconstruction
// checks that a second committed correction whose frozen untracked file is
// gone makes selectorless STATUS fail with the Git command error.
func TestSelectorlessCommittedCorrectionFailsClosedForOperationalReconstruction(t *testing.T) {
	repo, _, lineage := k18ForecastCommittedCorrection(t)
	k18CommitCandidateCorrection(t, repo)
	record := k18LoadRecord(t, repo, lineage)
	if err := os.WriteFile(filepath.Join(repo, "missing-reconstruction.txt"), []byte("reconstruction fixture\n"), 0o644); err != nil {
		t.Fatalf("write untracked reconstruction input: %v", err)
	}
	k18StartSecondCommittedCorrection(t, repo, "operational-reconstruction", record.State.InitialSnapshot.BaseTree,
		[]string{"missing-reconstruction.txt"}, 2)
	if err := os.Remove(filepath.Join(repo, "missing-reconstruction.txt")); err != nil {
		t.Fatalf("remove reconstruction input: %v", err)
	}

	var out bytes.Buffer
	err := RunReview([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2}, &out)
	if err == nil {
		t.Fatalf("selector-less correction selected an authority despite operational reconstruction failure: %s", out.String())
	}
	var gitErr *reviewtransaction.GitCommandError
	if !errors.As(err, &gitErr) {
		t.Fatalf("selector-less correction error = %T %v, want operational Git command error", err, err)
	}
}

// TestSelectorlessCommittedCorrectionFailsClosedForOverBudgetReconstruction
// checks that a rebuilt committed correction over its remaining budget fails
// selectorless STATUS with the 3/2 budget error before any lineage is named.
func TestSelectorlessCommittedCorrectionFailsClosedForOverBudgetReconstruction(t *testing.T) {
	repo, base, _ := k18ForecastCommittedCorrection(t)
	writeReviewStartCandidate(t, repo, "candidate.go",
		"package candidate\nfunc value() int {\n\treturn 2\n}\nvar repaired = true\nvar extraOne = 1\nvar extraTwo = 2\nvar extraThree = 3\nvar extraFour = 4\nvar extraFive = 5\n", 0o644)
	runReviewCLIGit(t, repo, "add", "candidate.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "large candidate")
	k18StartSecondCommittedCorrection(t, repo, "healthy-reconstruction", base, nil, 5)
	writeReviewStartCandidate(t, repo, "candidate.go",
		"package candidate\nfunc value() int {\n\treturn 2\n}\nvar repaired = true\n", 0o644)
	runReviewCLIGit(t, repo, "add", "candidate.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "over-budget correct candidate")
	runReviewCLIGit(t, repo, "branch", "-f", base, "HEAD")

	var out bytes.Buffer
	err := RunReview([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2}, &out)
	var budgetErr *reviewtransaction.CorrectionBudgetExceededError
	if !errors.As(err, &budgetErr) || budgetErr.Actual != 3 || budgetErr.Remaining != 2 {
		t.Fatalf("selector-less correction error = %T %v, want rebuilt 3/2 budget failure", err, err)
	}
	if text := out.String(); strings.Contains(text, "committed-correction") || strings.Contains(text, "healthy-reconstruction") {
		t.Fatalf("selector-less correction exposed a lineage before budget refusal: %s", text)
	}
}
