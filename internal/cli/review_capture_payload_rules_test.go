package cli

import (
	"errors"
	"strings"
	"testing"
)

// k15PayloadErrorCode returns the code of a reviewer payload pre-check
// refusal, failing when err is nil or of another type.
func k15PayloadErrorCode(t *testing.T, payload []byte, err error) string {
	t.Helper()
	if err == nil {
		t.Fatalf("payload %q was accepted", payload)
	}
	var payloadErr *ReviewerResultPayloadError
	if !errors.As(err, &payloadErr) {
		t.Fatalf("payload %q error %v is not a ReviewerResultPayloadError", payload, err)
	}
	return payloadErr.Code
}

func TestValidateReviewerResultPayloadEmptyResult(t *testing.T) {
	for _, payload := range [][]byte{nil, {}, []byte("   "), []byte("\n\t\r\n")} {
		if code := k15PayloadErrorCode(t, payload, validateReviewerResultPayload(payload)); code != "empty_result" {
			t.Fatalf("payload %q code = %q, want empty_result", payload, code)
		}
	}
}

func TestValidateReviewerResultPayloadNestedEnvelope(t *testing.T) {
	for _, payload := range []string{
		"<task_result>\n{\"findings\":[]}\n</task_result>",
		"some prefix <task_result> content </task_result> suffix",
		"</task_result>",
		"<task_result>",
	} {
		raw := []byte(payload)
		if code := k15PayloadErrorCode(t, raw, validateReviewerResultPayload(raw)); code != "nested_envelope" {
			t.Fatalf("payload %q code = %q, want nested_envelope", payload, code)
		}
	}
}

func TestValidateReviewerResultPayloadDistinguishesErrorCodes(t *testing.T) {
	empty := []byte("")
	nested := []byte("<task_result>{}</task_result>")
	emptyErr := validateReviewerResultPayload(empty)
	nestedErr := validateReviewerResultPayload(nested)
	if emptyErr == nil || nestedErr == nil {
		t.Fatalf("empty error %v, nested error %v; want both refused", emptyErr, nestedErr)
	}
	for _, payload := range []string{
		`{"findings":[],"evidence":["ok"]}`,
		`{"findings":[],"evidence":["<task_result>"]}`,
	} {
		if err := validateReviewerResultPayload([]byte(payload)); err != nil {
			t.Fatalf("payload %s refused: %v", payload, err)
		}
	}
	emptyCode := k15PayloadErrorCode(t, empty, emptyErr)
	nestedCode := k15PayloadErrorCode(t, nested, nestedErr)
	if emptyCode == nestedCode {
		t.Fatalf("empty and nested payloads share code %q", emptyCode)
	}
}

// k15CaptureRawPayloadErrors captures raw bytes as the first lens result of a
// fresh medium review and returns the refusal.
func k15CaptureRawPayloadErrors(t *testing.T, payloads ...string) []error {
	t.Helper()
	reviewEnabledHome(t)
	repo, started, _, record := newArtifactReview(t, false)
	errs := make([]error, 0, len(payloads))
	for _, payload := range payloads {
		input := k15WritePayload(t, "result.json", []byte(payload))
		errs = append(errs, RunReviewCaptureResult(k15DefaultCaptureBinding(repo, started.LineageID, record, input), new(strings.Builder)))
	}
	return errs
}

func TestReviewCaptureResultRejectsEmptyPayload(t *testing.T) {
	payloads := []string{"", "   ", "\n\t"}
	for index, err := range k15CaptureRawPayloadErrors(t, payloads...) {
		if err == nil {
			t.Fatalf("empty payload %q was captured", payloads[index])
		}
		if !strings.Contains(err.Error(), "empty_result") && !strings.Contains(err.Error(), "empty") {
			t.Fatalf("empty payload %q error = %v", payloads[index], err)
		}
	}
}

func TestReviewCaptureResultRejectsNestedEnvelope(t *testing.T) {
	err := k15CaptureRawPayloadErrors(t, "<task_result>\n{\"findings\":[],\"evidence\":[\"checked\"]}\n</task_result>")[0]
	if err == nil {
		t.Fatal("nested envelope was captured")
	}
	if !strings.Contains(err.Error(), "nested_envelope") && !strings.Contains(err.Error(), "envelope") {
		t.Fatalf("nested envelope error = %v", err)
	}
}
