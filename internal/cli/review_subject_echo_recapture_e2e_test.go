package cli

import (
	"bytes"
	"io"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const k16PreservedPayloadMarker = "; the rejected reviewer payload was preserved at "

// k16CutCause splits a refused capture error into its cause and the path of
// the preserved reviewer payload.
func k16CutCause(err error) (cause, path string) {
	text := strings.TrimSuffix(err.Error(), " [invalid_request]")
	cause, path, _ = strings.Cut(text, k16PreservedPayloadMarker)
	return cause, path
}

func TestReviewCaptureResultRecapturesSameLensAfterForeignEcho(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, _, record := newArtifactReview(t, false)
	lens := record.State.SelectedLenses[0]
	result := admittedReviewerResultForTest(t, repo, record, lens, 0)
	foreign := writeReviewerOutputWithOptionalEcho(t, result, "sha256:"+strings.Repeat("b", 64))
	args := []string{"capture-result", "--cwd", repo, "--lineage", started.LineageID, "--target", started.TargetIdentity, "--lens", lens, "--order", "0", "--input"}

	before := explicitFrozenReviewingStatus(t, repo, started.LineageID)
	var refused bytes.Buffer
	err := RunReview(append(append([]string{}, args...), foreign), &refused)
	after := explicitFrozenReviewingStatus(t, repo, started.LineageID)
	if !reflect.DeepEqual(before, after) {
		t.Errorf("foreign echo changed STATUS authority or slot offers:\nbefore %+v\nafter  %+v", before, after)
	}
	failure := decodeCaptureRefusalEnvelope(t, err, refused.Bytes())

	want := "reviewer artifact admission binding_mismatch: reviewer result echoed a different artifact subject: the rejected admission did not consume the lens slot, so re-run the lens and invoke lsh review capture-result again on the same lineage with a result that echoes the binding's top-level subject_hash, which is " + result.SubjectHash
	if failure.Cause != want+k16PreservedPayloadMarker+"<redacted>" {
		t.Fatalf("envelope cause = %q, want the redacted foreign-echo guidance", failure.Cause)
	}
	cause, path := k16CutCause(err)
	if cause != want {
		t.Fatalf("error cause = %q, want %q", cause, want)
	}
	if !filepath.IsAbs(path) {
		t.Fatalf("preserved payload path %q is not absolute", path)
	}
	if !strings.HasSuffix(err.Error(), " [invalid_request]") {
		t.Fatalf("error %q does not end with its code", err)
	}
	if failure.Code != "invalid_request" || failure.Phase != "preflight" || failure.MutationOutcome != ReviewMutationNotStarted {
		t.Fatalf("refusal = %+v, want a not_started invalid_request at preflight", failure)
	}

	corrected := writeReviewerOutputWithOptionalEcho(t, result, result.SubjectHash)
	var captured bytes.Buffer
	if err := RunReview(append(append([]string{}, args...), corrected), &captured); err != nil {
		t.Fatalf("corrected capture: %v", err)
	}
	var closure reviewLastEventClosureResult
	decodeStrictReviewJSON(t, captured.Bytes(), &closure)
	if closure.Schema != "lsh.review-last-event-closure/v1" || closure.Operation != "review/capture-result" || closure.LineageID != started.LineageID || closure.State != "approved" {
		t.Fatalf("closure = %+v, want an approved capture-result closure for %q", closure, started.LineageID)
	}
}

func TestReviewCaptureResultRecapturesSameLensAfterBindingMismatch(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, _, record := newArtifactReview(t, true)
	lens := record.State.SelectedLenses[0]
	result := admittedReviewerResultForTest(t, repo, record, lens, 0)
	otherSubjectHash := admittedReviewerResultForTest(t, repo, record, record.State.SelectedLenses[1], 1).SubjectHash
	input := filepath.Join(t.TempDir(), "result.json")
	writeReviewCLIJSON(t, input, result)
	captureArgs := []string{"capture-result", "--cwd", repo, "--lineage", started.LineageID, "--target", record.State.InitialSnapshot.Identity, "--lens", lens, "--order", "0", "--input", input, "--subject-hash"}

	before := explicitFrozenReviewingStatus(t, repo, started.LineageID)
	var refused bytes.Buffer
	err := RunReview(append(append([]string{}, captureArgs...), otherSubjectHash), &refused)
	after := explicitFrozenReviewingStatus(t, repo, started.LineageID)
	if !reflect.DeepEqual(before, after) {
		t.Errorf("binding mismatch changed STATUS authority or slot offers:\nbefore %+v\nafter  %+v", before, after)
	}
	failure := decodeCaptureRefusalEnvelope(t, err, refused.Bytes())
	if failure.Code != "capture_binding_mismatch" || failure.Phase != "preflight" || failure.NextAction != "review.status" ||
		failure.MutationOutcome != ReviewMutationNotStarted || !failure.RetrySafe || failure.LineageID != started.LineageID {
		t.Fatalf("refusal = %+v, want a retry-safe capture_binding_mismatch pointing at review.status", failure)
	}
	wantMessage := "review capture subject hash does not match the provider-owned authority; refresh the binding with lsh review status --cwd <repo> --contract <same-contract> --next-transition"
	if !strings.Contains(err.Error(), wantMessage) {
		t.Fatalf("error %q does not contain %q", err, wantMessage)
	}

	var captured bytes.Buffer
	if err := RunReview(append(append([]string{}, captureArgs...), result.SubjectHash), &captured); err != nil {
		t.Fatalf("recapture with the bound subject: %v", err)
	}
	var artifact reviewResultArtifact
	decodeStrictReviewJSON(t, captured.Bytes(), &artifact)
	if artifact.Schema != "lsh.review-result-artifact/v2" || artifact.AdmissionDecision != "completed" || artifact.LineageID != started.LineageID ||
		artifact.Lens != lens || artifact.SelectedOrder != 0 || artifact.SubjectHash != result.SubjectHash {
		t.Fatalf("result artifact = %+v, want the completed admission of %s order 0", artifact, lens)
	}
}

func TestReviewCaptureResultRecapturesSameLensAfterEmptyEcho(t *testing.T) {
	cases := []struct {
		name string
		echo any
	}{
		{"empty echo", ""},
		{"null echo", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reviewEnabledHome(t)
			repo, started, _, record := newArtifactReview(t, false)
			lens := record.State.SelectedLenses[0]
			result := admittedReviewerResultForTest(t, repo, record, lens, 0)
			path := filepath.Join(t.TempDir(), "result.json")
			writeReviewCLIJSON(t, path, map[string]any{
				"inspection":   result.Inspection,
				"findings":     result.Findings,
				"evidence":     result.Evidence,
				"subject_hash": tc.echo,
			})
			args := []string{"capture-result", "--cwd", repo, "--lineage", started.LineageID, "--target", started.TargetIdentity, "--lens", lens, "--order", "0", "--input"}

			before := explicitFrozenReviewingStatus(t, repo, started.LineageID)
			var refused bytes.Buffer
			err := RunReview(append(append([]string{}, args...), path), &refused)
			after := explicitFrozenReviewingStatus(t, repo, started.LineageID)
			if !reflect.DeepEqual(before, after) {
				t.Errorf("empty echo changed STATUS authority or slot offers:\nbefore %+v\nafter  %+v", before, after)
			}
			failure := decodeCaptureRefusalEnvelope(t, err, refused.Bytes())

			want := "reviewer artifact admission incomplete: reviewer result omitted the provider-owned artifact subject: the rejected admission did not consume the lens slot, so re-run the lens and invoke lsh review capture-result again on the same lineage with a result that echoes the binding's top-level subject_hash, which is " + result.SubjectHash
			if cause, _ := k16CutCause(err); cause != want {
				t.Fatalf("error cause = %q, want %q", cause, want)
			}
			if failure.Code != "invalid_request" || failure.MutationOutcome != ReviewMutationNotStarted {
				t.Fatalf("refusal = %+v, want a not_started invalid_request", failure)
			}

			corrected := writeReviewerOutputWithOptionalEcho(t, result, result.SubjectHash)
			if err := RunReview(append(append([]string{}, args...), corrected), io.Discard); err != nil {
				t.Fatalf("corrected capture: %v", err)
			}
		})
	}
}
