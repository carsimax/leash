package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// k15BoundStart runs a negotiated START with the frozen target bound and
// returns the decoded envelope and its raw bytes.
func k15BoundStart(t *testing.T, repo string, extra ...string) (ReviewIntegrationStartResult, []byte) {
	t.Helper()
	args := boundNegotiatedStartArgs(t, append([]string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo}, extra...))
	var output bytes.Buffer
	if err := RunReview(args, &output); err != nil {
		t.Fatalf("bound START: %v\n%s", err, output.String())
	}
	var started ReviewIntegrationStartResult
	decodeStrictReviewJSON(t, output.Bytes(), &started)
	return started, output.Bytes()
}

// k15WriteRepoFile writes a file under repo, creating its parent directory.
func k15WriteRepoFile(t *testing.T, repo, path, contents string) {
	t.Helper()
	full := filepath.Join(repo, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("create parent of %s: %v", path, err)
	}
	if err := os.WriteFile(full, []byte(contents), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// k15AssertStateFileGone requires the lineage state file to be absent.
func k15AssertStateFileGone(t *testing.T, store reviewtransaction.CompactStore) {
	t.Helper()
	if _, err := os.Stat(store.StatePath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("state file %s survived: %v", store.StatePath(), err)
	}
}

func TestOrdinaryMarkdownLowRiskLifecycleNeedsNoExternalEvidence(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "docs/ordinary-guide.md", k15OrdinaryDocumentation(), 0o644)

	started, raw := k15BoundStart(t, repo)
	if started.RiskLevel != reviewtransaction.RiskLow || started.ChangedLines != 129 || started.CorrectionBudget != 65 ||
		started.State != reviewtransaction.StateApproved || started.Action != "closed" || started.LensesRequired ||
		!reflect.DeepEqual(started.SelectedLenses, []string{}) {
		t.Fatalf("low-risk START = %s", raw)
	}
	if !strings.Contains(string(raw), `"selected_lenses": []`) {
		t.Fatalf("START output lacks an explicit empty lens list:\n%s", raw)
	}

	store := k15OpenStore(t, repo, started.LineageID)
	assertApprovedCompactAuthorityBurned(t, store, started.LineageID)
	k15AssertStateFileGone(t, store)

	var direct bytes.Buffer
	if err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", started.LineageID}, &direct); err != nil {
		t.Fatalf("direct START replay: %v\n%s", err, direct.String())
	}
	var replayed ReviewFacadeStartResult
	decodeStrictReviewJSON(t, direct.Bytes(), &replayed)
	if replayed.State != reviewtransaction.StateApproved || replayed.Action != "closed" || !reflect.DeepEqual(replayed.SelectedLenses, []string{}) {
		t.Fatalf("direct START replay = %s", direct.String())
	}
	if !strings.Contains(direct.String(), `"selected_lenses": []`) {
		t.Fatalf("direct START output lacks an explicit empty lens list:\n%s", direct.String())
	}
	assertApprovedCompactAuthorityBurned(t, store, started.LineageID)
}

func TestActiveMDXRequiresReviewerEvidence(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "docs/guide.mdx", "import Widget from './widget'\n\n# Active guide\n", 0o644)

	started, raw := k15BoundStart(t, repo)
	if started.RiskLevel != reviewtransaction.RiskMedium || len(started.SelectedLenses) != 1 {
		t.Fatalf("MDX START = %s", raw)
	}
	output := bytes.NewBuffer(append([]byte{}, raw...))
	legacy := ReviewFacadeStartResult{
		LineageID:      started.LineageID,
		TargetIdentity: started.RepositoryContext.TargetIdentity,
		SelectedLenses: started.SelectedLenses,
	}
	captureCleanCLIReviewerResult(t, repo, legacy, 0, output)
	if !strings.Contains(output.String(), reviewLastEventClosureSchema) {
		t.Fatalf("MDX review did not close on captured evidence:\n%s", output.String())
	}
}

func TestLowRiskNativeVerificationSupportsStagedProjection(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	k15WriteRepoFile(t, repo, "docs/staged-guide.md", "staged documentation\n")
	runReviewCLIGit(t, repo, "add", "--", "docs/staged-guide.md")

	started, raw := k15BoundStart(t, repo, "--projection", string(reviewtransaction.ProjectionStaged))
	if started.RiskLevel != reviewtransaction.RiskLow || started.Projection != reviewtransaction.ProjectionStaged ||
		!reflect.DeepEqual(started.SelectedLenses, []string{}) {
		t.Fatalf("staged START = %s", raw)
	}
	var output bytes.Buffer
	if err := RunReview([]string{"validate", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", started.LineageID, "--gate", string(reviewtransaction.GatePreCommit)}, &output); err != nil {
		t.Fatalf("staged pre-commit gate: %v\n%s", err, output.String())
	}
}

func TestLowRiskNativeVerificationSupportsBaseWorkspaceOverlay(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	base := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
	k15WriteRepoFile(t, repo, "docs/committed.md", "committed documentation\n")
	runReviewCLIGit(t, repo, "add", "docs/committed.md")
	runReviewCLIGit(t, repo, "commit", "-qm", "branch documentation")
	k15WriteRepoFile(t, repo, "docs/overlay.md", "overlay documentation\n")

	_, digest, err := reviewtransaction.SnapshotBuilder{Repo: repo}.IntendedUntrackedInventory(context.Background())
	if err != nil {
		t.Fatalf("intended untracked inventory: %v", err)
	}
	var output bytes.Buffer
	if err := RunReviewFacadeStart([]string{
		"--cwd", repo,
		"--base-ref", base,
		"--workspace-overlay",
		"--lineage", "low-risk-overlay",
		"--untracked-scope=exclude",
		"--expected-untracked-inventory=" + digest,
	}, &output); err != nil {
		t.Fatalf("overlay START: %v\n%s", err, output.String())
	}
	var started ReviewFacadeStartResult
	decodeStrictReviewJSON(t, output.Bytes(), &started)
	if started.State != reviewtransaction.StateApproved || started.Action != "closed" {
		t.Fatalf("overlay START = %s", output.String())
	}
}

func TestMediumReviewClosesOnCapturedEvidence(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("candidate\n"), 0o644); err != nil {
		t.Fatalf("write candidate: %v", err)
	}
	started := startReviewOperationFixture(t, repo, "review-medium-needs-evidence")
	reviewer := k15WritePayload(t, "reviewer.json", []byte(`{"lens":"reliability","findings":[],"evidence":["reviewed the exact candidate tree"]}`))
	store := k15OpenStore(t, repo, started.LineageID)

	if err := captureReviewCLIResultFiles(t, repo, started.LineageID, []string{reviewer}); err != nil {
		t.Fatalf("capture reviewer evidence: %v", err)
	}
	assertApprovedCompactAuthorityBurned(t, store, started.LineageID)
	k15AssertStateFileGone(t, store)
}
