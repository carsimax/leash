package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	rt "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Direct legacy START evidence and hints. These tests keep the package's
// sandbox HOME, where review mode inherits ON.

// legacyEvidenceStart runs the legacy direct START for lineage and returns the
// raw output and its lenient decode.
func legacyEvidenceStart(t *testing.T, repo, lineage string) ([]byte, ReviewFacadeStartResult) {
	t.Helper()
	var out bytes.Buffer
	if err := runLegacyFacadeStartForTest(t, []string{"--cwd", repo, "--lineage", lineage}, &out); err != nil {
		t.Fatalf("legacy START %s: %v\n%s", lineage, err, out.String())
	}
	var started ReviewFacadeStartResult
	if err := json.Unmarshal(out.Bytes(), &started); err != nil {
		t.Fatalf("decode legacy START: %v\n%s", err, out.String())
	}
	return out.Bytes(), started
}

// rebuildCandidateAssessment assesses the current workspace candidate of repo
// independently of START.
func rebuildCandidateAssessment(t *testing.T, repo string) rt.RiskAssessment {
	t.Helper()
	ctx := context.Background()
	builder := rt.SnapshotBuilder{Repo: repo}
	intended, err := builder.DiscoverUnignoredUntracked(ctx)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := builder.Build(ctx, rt.Target{Kind: rt.TargetCurrentChanges, Projection: rt.ProjectionWorkspace, IntendedUntracked: intended})
	if err != nil {
		t.Fatal(err)
	}
	assessment, err := builder.AssessSnapshotRisk(ctx, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return assessment
}

// assertConsentPromptHidesPath requires that the consent prompt carries the
// reason and never names path.
func assertConsentPromptHidesPath(t *testing.T, assessment rt.RiskAssessment, path string) {
	t.Helper()
	prompt := reviewConsentPrompt(assessment)
	if !strings.Contains(prompt, reviewConsentReason(assessment)) {
		t.Fatalf("prompt lacks the reason: %q", prompt)
	}
	if strings.Contains(prompt, path) {
		t.Fatalf("prompt names %s: %q", path, prompt)
	}
}

// assertNoTopLevelKey requires that a JSON object lacks key.
func assertNoTopLevelKey(t *testing.T, payload []byte, key string) {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields[key]; ok {
		t.Fatalf("START carries %q: %s", key, payload)
	}
}

func TestReviewFacadeStartHighRiskCarriesConsentEvidencePhrases(t *testing.T) {
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "service-token.ts", "export const token = 'candidate'\n", 0o644)
	_, started := legacyEvidenceStart(t, repo, "evidence-high")
	if started.RiskLevel != rt.RiskHigh {
		t.Fatalf("risk = %q, want high", started.RiskLevel)
	}
	if want := []string{"service credentials in service-token.ts"}; !reflect.DeepEqual(started.RiskEvidence, want) {
		t.Fatalf("evidence = %q, want %q", started.RiskEvidence, want)
	}
	assessment := rebuildCandidateAssessment(t, repo)
	if want := reviewConsentEvidencePhrases(assessment.Reasons); !reflect.DeepEqual(started.RiskEvidence, want) {
		t.Fatalf("START evidence %q differs from the assessment's %q", started.RiskEvidence, want)
	}
	assertConsentPromptHidesPath(t, assessment, "service-token.ts")
}

func TestReviewFacadeStartMediumRiskCarriesConsentReason(t *testing.T) {
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "view.go", "package view\n\nconst label = \"candidate\"\n", 0o644)
	_, started := legacyEvidenceStart(t, repo, "evidence-medium")
	if started.RiskLevel != rt.RiskMedium || len(started.RiskEvidence) == 0 || started.RiskEvidence[0] != reviewConsentMediumReason {
		t.Fatalf("medium START = %q %q", started.RiskLevel, started.RiskEvidence)
	}
	if want := []string{"an executable change in view.go"}; !reflect.DeepEqual(started.RiskEvidence[1:], want) {
		t.Fatalf("evidence tail = %q, want %q", started.RiskEvidence[1:], want)
	}
	assertConsentPromptHidesPath(t, rebuildCandidateAssessment(t, repo), "view.go")
}

func TestReviewFacadeStartDocsOnlyOmitsRiskEvidence(t *testing.T) {
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "docs/guide.md", "passive documentation\n", 0o644)
	payload, started := legacyEvidenceStart(t, repo, "evidence-docs")
	if started.RiskLevel != rt.RiskLow {
		t.Fatalf("risk = %q, want low", started.RiskLevel)
	}
	assertNoTopLevelKey(t, payload, "risk_evidence")
}

func TestReviewFacadeStartEmptyCandidateHintsBaseRef(t *testing.T) {
	repo := initReviewCLIRepo(t)
	_, started := legacyEvidenceStart(t, repo, "evidence-empty")
	if started.ChangedFiles != 0 {
		t.Fatalf("changed files = %d, want 0", started.ChangedFiles)
	}
	if started.Hint != reviewStartEmptyCandidateHint || !strings.Contains(started.Hint, "--base-ref") {
		t.Fatalf("hint = %q", started.Hint)
	}
}

func TestReviewFacadeStartNonEmptyCandidateWithoutLensesHasNoHint(t *testing.T) {
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "docs/guide.md", "passive documentation\n", 0o644)
	payload, started := legacyEvidenceStart(t, repo, "evidence-nonempty")
	if started.RiskLevel != rt.RiskLow || started.LensesRequired {
		t.Fatalf("START = %q lenses required %v", started.RiskLevel, started.LensesRequired)
	}
	assertNoTopLevelKey(t, payload, "hint")
}

func TestReviewFacadeStartLensesRequiredHintsNegotiatedContract(t *testing.T) {
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "service-token.ts", "export const token = 'candidate'\n", 0o644)
	_, started := legacyEvidenceStart(t, repo, "evidence-hint-contract")
	if !started.LensesRequired || len(started.SelectedLenses) == 0 {
		t.Fatalf("START requires no lenses: %+v", started)
	}
	contractCommand := "lsh review start --contract lsh.review-integration/v2 --target " + started.TargetIdentity + " --target-evidence "
	if !strings.Contains(started.Hint, contractCommand) {
		t.Fatalf("hint %q lacks %q", started.Hint, contractCommand)
	}
	if projection := " --projection " + string(started.Projection); !strings.Contains(started.Hint, projection) {
		t.Fatalf("hint %q lacks %q", started.Hint, projection)
	}
}
