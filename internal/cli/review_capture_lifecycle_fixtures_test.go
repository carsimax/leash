package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// startHighRiskCLIReview stages an authentication source file and starts a
// legacy facade review over it. The fixture must be high risk and select all
// four lenses. HOME is left to the caller.
func startHighRiskCLIReview(t *testing.T, repo string) ReviewFacadeStartResult {
	t.Helper()
	dir := filepath.Join(repo, "internal", "auth")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	source := "package auth\n\n// CheckToken reports whether a session token is present.\nfunc CheckToken(token string) bool {\n\treturn token != \"\"\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "session.go"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	runReviewCLIGit(t, repo, "add", "-A")
	var out bytes.Buffer
	if err := runLegacyFacadeStartForTest(t, []string{"--cwd", repo}, &out); err != nil {
		t.Fatalf("review start: %v", err)
	}
	var started ReviewFacadeStartResult
	if err := json.Unmarshal(out.Bytes(), &started); err != nil {
		t.Fatal(err)
	}
	if started.RiskLevel != reviewtransaction.RiskHigh || len(started.SelectedLenses) != 4 {
		t.Fatalf("fixture risk = %q with lenses %v, want high risk selecting four lenses", started.RiskLevel, started.SelectedLenses)
	}
	return started
}

// captureCLIReviewerResult preflights the lens slot at order and captures a
// clean, completed reviewer result bound to the preflight subject.
func captureCLIReviewerResult(t *testing.T, repo string, started ReviewFacadeStartResult, order int) {
	t.Helper()
	lens := started.SelectedLenses[order]
	binding := []string{"--cwd", repo, "--lineage", started.LineageID, "--target", started.TargetIdentity, "--lens", lens, "--order", strconv.Itoa(order)}

	var preflightOut bytes.Buffer
	preflightArgs := append(append([]string{}, binding...), "--preflight")
	if err := RunReviewCaptureResult(preflightArgs, &preflightOut); err != nil {
		t.Fatalf("capture-result --preflight for lens %q: %v", lens, err)
	}
	var preflight reviewCapturePreflightResult
	if err := json.Unmarshal(preflightOut.Bytes(), &preflight); err != nil {
		t.Fatal(err)
	}

	paths := make([]string, 0, len(preflight.ChangedPathManifest))
	for _, entry := range preflight.ChangedPathManifest {
		paths = append(paths, entry.Path)
	}
	path := filepath.Join(t.TempDir(), "reviewer-"+strconv.Itoa(order)+".json")
	writeReviewCLIJSON(t, path, facadeReviewerResult{
		SubjectHash: preflight.ArtifactSubject.SubjectHash,
		Inspection:  reviewtransaction.ArtifactInspection{Status: reviewtransaction.ArtifactInspectionCompleted, Paths: paths},
		Findings:    []facadeFinding{},
		Evidence:    []string{"inspected the complete frozen candidate scope named by the capture binding"},
	})

	captureArgs := append(append([]string{}, binding...), "--input", path)
	if err := RunReviewCaptureResult(captureArgs, io.Discard); err != nil {
		t.Fatalf("capture-result for lens %q: %v", lens, err)
	}
}

// partiallyCapturedReview starts a high-risk review and captures every lens
// except the last one, which it returns as missing. HOME is left to the caller.
func partiallyCapturedReview(t *testing.T) (repo, lineage, snapshotIdentity string, captured []string, missing string) {
	t.Helper()
	repo, started, _, record := newArtifactReview(t, true)
	lenses := record.State.SelectedLenses
	if len(lenses) < 2 {
		t.Fatalf("high-risk selected lenses = %v, want a multi-lens plan", lenses)
	}
	target := record.State.InitialSnapshot.Identity
	dir := t.TempDir()
	for order := 0; order < len(lenses)-1; order++ {
		path := filepath.Join(dir, strconv.Itoa(order)+".json")
		if err := os.WriteFile(path, admittedReviewerPayloadForTest(t, repo, record, lenses[order], order), 0o600); err != nil {
			t.Fatal(err)
		}
		var discard bytes.Buffer
		args := []string{"--cwd", repo, "--lineage", started.LineageID, "--target", target, "--lens", lenses[order], "--order", strconv.Itoa(order), "--input", path}
		if err := RunReviewCaptureResult(args, &discard); err != nil {
			t.Fatal(err)
		}
	}
	return repo, started.LineageID, target, lenses[:len(lenses)-1], lenses[len(lenses)-1]
}
