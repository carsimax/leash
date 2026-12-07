package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// A correction-plan STATUS is read-only and prints the same bytes every time.
func TestCorrectionPlanStatusIsStableAcrossRestart(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc value() int { return 1 }\n", 0o644)
	started := runNegotiatedReviewStart(t, repo, "correction-routing")
	lineage := started.LineageID

	legacy := ReviewFacadeStartResult{
		LineageID:      started.LineageID,
		TargetIdentity: started.RepositoryContext.TargetIdentity,
		SelectedLenses: started.SelectedLenses,
	}
	k13CaptureAllLenses(t, repo, legacy, len(legacy.SelectedLenses)-1, "candidate.go:3", "candidate value is wrong")
	corroborateRefuterClaimsForTest(t, repo, lineage)

	store := k13Store(t, repo, lineage)
	before := k13MustStateBytes(t, store)

	args := []string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition", "--lineage", lineage}
	first, err := k13RunStatus(args...)
	if err != nil {
		t.Fatalf("first STATUS: %v\n%s", err, first)
	}
	second, err := k13RunStatus(args...)
	if err != nil {
		t.Fatalf("second STATUS: %v\n%s", err, second)
	}
	if string(first) != string(second) {
		t.Fatalf("correction-plan STATUS is not stable:\nfirst:  %s\nsecond: %s", first, second)
	}

	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, first, &status)
	next := status.NextTransition
	if next == nil || next.Kind != reviewNextTransitionCollect || next.ReasonCode != "correction_plan_required" {
		t.Fatalf("next transition = %#v, want collect/correction_plan_required", next)
	}
	if next.Collect == nil || len(next.Collect.Inputs) != 1 || next.Collect.Inputs[0].CaptureOperation != reviewCaptureCorrectionPlanOperation {
		t.Fatalf("collection = %#v, want one correction-plan input", next.Collect)
	}

	if after := k13MustStateBytes(t, store); !bytes.Equal(after, before) {
		t.Fatal("correction-plan STATUS changed the stored authority")
	}
}

// A restarted negotiated STATUS hands every missing reviewer the frozen
// context it needs, committing to the manifest through the artifact subject.
func TestNegotiatedRestartStatusSuppliesFrozenContextForEveryMissingReviewer(t *testing.T) {
	repo, started, _, record := newArtifactReview(t, true)
	ctx := context.Background()

	output, err := k13RunStatus("status", "--contract", ReviewIntegrationContractV2, "--next-transition", "--cwd", repo, "--lineage", started.LineageID)
	if err != nil {
		t.Fatalf("STATUS: %v\n%s", err, output)
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, output, &status)
	if status.NextTransition == nil || status.NextTransition.Collect == nil {
		t.Fatalf("next transition = %#v, want a collection", status.NextTransition)
	}
	inputs := status.NextTransition.Collect.Inputs
	if len(inputs) != len(record.State.SelectedLenses) {
		t.Fatalf("collect inputs = %d, want %d", len(inputs), len(record.State.SelectedLenses))
	}

	want, err := reviewtransaction.SnapshotBuilder{Repo: repo}.FrozenCandidateContext(ctx, record.State.InitialSnapshot)
	if err != nil {
		t.Fatalf("frozen candidate context: %v", err)
	}
	digest, err := reviewtransaction.ChangedPathManifestDigest(want.ChangedPathManifest)
	if err != nil {
		t.Fatalf("manifest digest: %v", err)
	}

	for order, input := range inputs {
		encoded, err := json.Marshal(input)
		if err != nil {
			t.Fatalf("encode input %d: %v", order, err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(encoded, &fields); err != nil {
			t.Fatalf("decode input %d: %v", order, err)
		}
		for _, key := range []string{"artifact_subject", "base_tree", "candidate_tree"} {
			if len(fields[key]) == 0 {
				t.Fatalf("input %d lacks %s: %s", order, key, encoded)
			}
		}
		if _, ok := fields["changed_path_manifest"]; ok {
			t.Fatalf("input %d inlines changed_path_manifest: %s", order, encoded)
		}
		var subject reviewtransaction.ArtifactSubject
		if err := json.Unmarshal(fields["artifact_subject"], &subject); err != nil {
			t.Fatalf("decode artifact subject %d: %v", order, err)
		}
		if subject.LineageID != record.State.LineageID ||
			subject.AuthorityRevision != record.State.CapturePhaseRevision ||
			subject.TargetIdentity != record.State.InitialSnapshot.Identity ||
			subject.Lens != record.State.SelectedLenses[order] ||
			subject.SelectedOrder != order ||
			subject.BaseTree != want.BaseTree ||
			subject.CandidateTree != want.CandidateTree ||
			subject.ChangedPathManifestSHA256 != digest {
			t.Fatalf("artifact subject %d = %#v does not match the frozen record", order, subject)
		}
		if input.BaseTree != want.BaseTree || input.CandidateTree != want.CandidateTree {
			t.Fatalf("input %d trees = %s/%s, want %s/%s", order, input.BaseTree, input.CandidateTree, want.BaseTree, want.CandidateTree)
		}
	}
}

// A negotiated STATUS forecast mirrors its single next transition, and a
// successful run writes nothing to stderr.
func TestNegotiatedStatusForecastStaysStructural(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("forecast\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stderr := captureReviewProcessStderr(t)

	var stdout bytes.Buffer
	if err := RunReviewStatus([]string{"--cwd", repo, "--contract", ReviewIntegrationContractV2, "--next-transition"}, &stdout); err != nil {
		t.Fatalf("STATUS: %v\n%s", err, stdout.String())
	}
	var status ReviewTargetStatusResult
	if err := json.Unmarshal(stdout.Bytes(), &status); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
	}
	if err := status.Validate(); err != nil {
		t.Fatalf("status does not validate: %v", err)
	}
	if status.NextTransition == nil || status.Forecast == nil || len(status.Forecast.Steps) != 1 {
		t.Fatalf("status lacks a one-step forecast: next=%#v forecast=%#v", status.NextTransition, status.Forecast)
	}
	step := status.Forecast.Steps[0]
	if status.Forecast.Horizon != ForecastHorizonPartial {
		t.Fatalf("horizon = %q, want partial", status.Forecast.Horizon)
	}
	if step.Step != 1 || step.Kind != status.NextTransition.Kind || step.ReasonCode != status.NextTransition.ReasonCode || strings.TrimSpace(step.Description) == "" {
		t.Fatalf("forecast step %#v does not mirror %s/%s", step, status.NextTransition.Kind, status.NextTransition.ReasonCode)
	}

	if written := stderr(); written != "" {
		t.Errorf("negotiated STATUS wrote to stderr: %q", written)
	}
}
