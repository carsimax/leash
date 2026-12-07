package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// k24BackgroundCommand adapts a context-taking review command to the
// argument-and-writer shape the tests call, running it on a background
// context and returning its error untouched.
func k24BackgroundCommand(command func(context.Context, []string, io.Writer) error) func([]string, io.Writer) error {
	return func(args []string, stdout io.Writer) error {
		return command(context.Background(), args, stdout)
	}
}

// Direct entry points into individual review commands.
var (
	RunReviewFacadeStart    = k24BackgroundCommand(runReviewFacadeStart)
	RunReviewFacadeValidate = k24BackgroundCommand(runReviewFacadeValidateNonDeciding)
	RunReviewStatus         = k24BackgroundCommand(runReviewStatus)
)

// startLowRiskFacadeReview writes a plain documentation candidate that START
// classifies low risk with no lenses, so the review closes approved at once,
// and returns its lineage.
func startLowRiskFacadeReview(t *testing.T, repo string) string {
	t.Helper()
	var contents strings.Builder
	for line := 1; line <= 129; line++ {
		fmt.Fprintf(&contents, "ordinary documentation line %03d\n", line)
	}
	writeReviewStartCandidate(t, repo, "docs/ordinary-guide.md", contents.String(), 0o644)

	var output bytes.Buffer
	args := boundNegotiatedStartArgs(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo})
	if err := RunReview(args, &output); err != nil {
		t.Fatalf("low-risk START: %v\n%s", err, output.String())
	}
	var started ReviewIntegrationStartResult
	decodeStrictReviewJSON(t, output.Bytes(), &started)
	if started.RiskLevel != reviewtransaction.RiskLow || started.State != reviewtransaction.StateApproved || started.Action != "closed" {
		t.Fatalf("low-risk START = %#v", started)
	}
	return started.LineageID
}

// startFacadeReview opens a reviewing lineage over the current workspace
// changes through the atomic START boundary, on the manual route (no runtime
// agent), with the lenses the reliability focus selects.
func startFacadeReview(t *testing.T, repo string) ReviewFacadeStartResult {
	t.Helper()
	ctx := context.Background()
	root, err := reviewtransaction.SnapshotBuilder{Repo: repo}.ResolveRepositoryRoot(ctx)
	if err != nil {
		t.Fatalf("resolve facade review repository root: %v", err)
	}
	builder := reviewtransaction.SnapshotBuilder{Repo: root}
	target := reviewtransaction.Target{
		Kind:              reviewtransaction.TargetCurrentChanges,
		Projection:        reviewtransaction.ProjectionWorkspace,
		IntendedUntracked: []string{},
	}
	snapshot, err := builder.Build(ctx, target)
	if err != nil {
		t.Fatalf("build facade review target: %v", err)
	}
	assessment, err := builder.AssessSnapshotRisk(ctx, snapshot)
	if err != nil {
		t.Fatalf("classify facade review target: %v", err)
	}
	lenses, err := facadeSelectedLenses(assessment, "reliability")
	if err != nil {
		t.Fatalf("select facade review lenses: %v", err)
	}
	request, err := prepareReviewFacadeCompactAtomicStart(ctx, root, "", "", target, snapshot, assessment, assessment.ChangedLines, lenses, "")
	if err != nil {
		t.Fatalf("prepare facade review compact atomic fixture: %v", err)
	}
	started, err := runReviewFacadeCompactAtomicStart(ctx, root, request)
	if err != nil {
		t.Fatalf("start facade review compact atomic fixture: %v", err)
	}
	return reviewFacadeStartResultFor(k24StartAction(started), len(started.Record.State.SelectedLenses) > 0, started.Record.State)
}

// k24StartAction names what an atomic START did with the lineage.
func k24StartAction(result reviewtransaction.CompactAtomicStartResult) string {
	if result.Replayed {
		return "replayed"
	}
	return "created"
}

// prepareReviewFacadeCompactAtomicStart is the atomic START request with the
// tier's default lens selection (no agent-provided selection reason).
func prepareReviewFacadeCompactAtomicStart(
	ctx context.Context, root, explicitLineage, policySource string,
	target reviewtransaction.Target, snapshot reviewtransaction.Snapshot,
	assessment reviewtransaction.RiskAssessment, changedLines int, lenses []string, runtimeAgent model.AgentID,
) (reviewtransaction.CompactAtomicStartRequest, error) {
	return prepareReviewFacadeCompactAtomicStartFor(ctx, root, explicitLineage, policySource, target, snapshot, assessment, changedLines, lenses, "", runtimeAgent)
}

// captureReviewCLIResultFiles admits one reviewer result per selected lens
// through the public capture-result command. Each file supplies the findings
// and evidence verbatim; the binding fields (subject hash and inspection) are
// filled from the preflight, and nothing else is added, so an incomplete file
// is refused by admission exactly as an agent's would be.
func captureReviewCLIResultFiles(t *testing.T, repo, lineage string, resultPaths []string) error {
	t.Helper()
	root, err := reviewtransaction.SnapshotBuilder{Repo: repo}.ResolveRepositoryRoot(context.Background())
	if err != nil {
		t.Fatalf("resolve review repository root: %v", err)
	}
	_, record, err := discoverCompactFacadeReview(context.Background(), root, lineage, false)
	if err != nil {
		return err
	}
	lenses := record.State.SelectedLenses
	if len(resultPaths) != len(lenses) {
		return fmt.Errorf("capture reviewer results requires %d --result files for the selected lenses, got %d", len(lenses), len(resultPaths))
	}
	for order, lens := range lenses {
		if err := k24CaptureReviewCLIResultFile(t, root, record.State, lens, order, resultPaths[order]); err != nil {
			return err
		}
	}
	return nil
}

// k24CaptureReviewCLIResultFile runs the preflight and the admission of one
// lens result.
func k24CaptureReviewCLIResultFile(t *testing.T, root string, state reviewtransaction.CompactState, lens string, order int, path string) error {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read reviewer result %q: %v", path, err)
	}
	var result facadeReviewerResult
	if err := decodeFacadeJSONBytes(raw, &result); err != nil {
		return err
	}
	binding := []string{
		"--cwd", root,
		"--lineage", state.LineageID,
		"--target", state.InitialSnapshot.Identity,
		"--lens", lens,
		"--order", strconv.Itoa(order),
	}

	var preflightOutput bytes.Buffer
	if err := RunReviewCaptureResult(k24WithArgs(binding, "--preflight"), &preflightOutput); err != nil {
		return err
	}
	var preflight reviewCapturePreflightResult
	if err := json.Unmarshal(preflightOutput.Bytes(), &preflight); err != nil {
		t.Fatal(err)
	}
	paths := make([]string, 0, len(preflight.ChangedPathManifest))
	for _, entry := range preflight.ChangedPathManifest {
		paths = append(paths, entry.Path)
	}
	result.SubjectHash = preflight.ArtifactSubject.SubjectHash
	result.Inspection = reviewtransaction.ArtifactInspection{Status: reviewtransaction.ArtifactInspectionCompleted, Paths: paths}

	bound := filepath.Join(t.TempDir(), fmt.Sprintf("bound-%d.json", order))
	writeReviewCLIJSON(t, bound, result)
	return RunReviewCaptureResult(k24WithArgs(binding, "--input", bound), io.Discard)
}
