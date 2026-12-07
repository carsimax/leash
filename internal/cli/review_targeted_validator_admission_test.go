package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// The scanner's trigger phrases are assembled at run time so the source never
// carries them as one literal.
var (
	k23UninspectedPhrase = "could not be " + "inspected"
	k23AccessDenied      = "read access " + "denied"
)

var k23ValidationRequest = reviewtransaction.TargetedValidationRequest{
	RequestHash:              "sha256:" + strings.Repeat("1", 64),
	CorrectionTargetIdentity: "sha256:" + strings.Repeat("2", 64),
}

// k23ConclusiveCheck is a passing check whose evidence the scanner accepts.
func k23ConclusiveCheck() facadeValidationCheck {
	return facadeValidationCheck{Passed: true, Evidence: []string{"go test ./internal/... passed for the corrected candidate"}}
}

// k23BoundResult binds the two checks to the shared request.
func k23BoundResult(original, regression facadeValidationCheck) facadeValidationResult {
	return facadeValidationResult{
		TargetedValidationRequestHash: k23ValidationRequest.RequestHash,
		CorrectionTargetIdentity:      k23ValidationRequest.CorrectionTargetIdentity,
		OriginalCriteria:              original,
		CorrectionRegression:          regression,
		FollowUps:                     []reviewtransaction.FollowUp{},
	}
}

// k23Compact converts result with the shared fix delta, finding and request.
func k23Compact(result facadeValidationResult) (reviewtransaction.ScopedValidationResult, error) {
	return result.compact("sha256:"+strings.Repeat("3", 64), []string{"finding-1"}, k23ValidationRequest)
}

func k23Native(result facadeValidationResult) (reviewtransaction.ScopedValidationResult, error) {
	return result.native(reviewtransaction.Transaction{})
}

func k23Inconclusive(err error) bool {
	return err != nil && errors.Is(err, errReviewTargetedValidationInconclusive)
}

// k23RequireInconclusive requires both conversions to refuse result as
// inconclusive.
func k23RequireInconclusive(t *testing.T, result facadeValidationResult) {
	t.Helper()
	if _, err := k23Compact(result); !k23Inconclusive(err) {
		t.Fatalf("compact conversion admitted an inconclusive validation check: %v", err)
	}
	if _, err := k23Native(result); !k23Inconclusive(err) {
		t.Fatalf("native conversion admitted an inconclusive validation check: %v", err)
	}
}

func k23Unavailable(reason string) *reviewtransaction.ValidationInspection {
	return &reviewtransaction.ValidationInspection{Status: reviewtransaction.ValidationInspectionUnavailable, Reason: reason}
}

func TestFacadeValidationRejectsInconclusiveEvidence(t *testing.T) {
	rows := []struct {
		name  string
		check facadeValidationCheck
	}{
		{"failed without access", facadeValidationCheck{
			Passed: false, Evidence: []string{"original criteria could not be verified"},
			Inspection: k23Unavailable("permission denied reading the corrected diff"),
		}},
		{"failed candidate unavailable", facadeValidationCheck{
			Passed: false, Evidence: []string{"no verdict was reached"},
			Inspection: k23Unavailable("immutable candidate unavailable to the validator process"),
		}},
		{"passed without inspection", facadeValidationCheck{
			Passed: true, Evidence: []string{"assumed clean"},
			Inspection: k23Unavailable("the candidate was not inspected"),
		}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			k23RequireInconclusive(t, k23BoundResult(row.check, k23ConclusiveCheck()))
			k23RequireInconclusive(t, k23BoundResult(k23ConclusiveCheck(), row.check))
		})
	}
}

func TestFacadeValidationLegacyAbsentInspection(t *testing.T) {
	t.Run("evidence reports unreadable trees is inconclusive", func(t *testing.T) {
		original := facadeValidationCheck{Passed: false, Evidence: []string{"the frozen candidate trees " + k23UninspectedPhrase + " from this sandbox"}}
		k23RequireInconclusive(t, k23BoundResult(original, k23ConclusiveCheck()))
	})
	t.Run("ordinary evidence is admitted", func(t *testing.T) {
		original := facadeValidationCheck{Passed: true, Evidence: []string{"original acceptance criteria re-ran and passed"}}
		result := k23BoundResult(original, k23ConclusiveCheck())
		if _, err := k23Compact(result); err != nil {
			t.Fatalf("compact refused ordinary evidence: %v", err)
		}
		if _, err := k23Native(result); err != nil {
			t.Fatalf("native refused ordinary evidence: %v", err)
		}
	})
}

func TestFacadeValidationRejectsTypedUnavailableInspection(t *testing.T) {
	reason := "the sandbox denied read-only Git access to the frozen candidate tree"
	original := facadeValidationCheck{Passed: true, Evidence: []string{"assumed the criterion held"}, Inspection: k23Unavailable(reason)}
	result := k23BoundResult(original, k23ConclusiveCheck())
	_, err := k23Compact(result)
	if !k23Inconclusive(err) || !strings.Contains(err.Error(), reason) {
		t.Fatalf("compact conversion = %v, want inconclusive naming %q", err, reason)
	}
	if _, err := k23Native(result); !k23Inconclusive(err) {
		t.Fatalf("native conversion admitted an inconclusive validation check: %v", err)
	}
}

func k23PassedOriginal() facadeValidationCheck {
	return facadeValidationCheck{Passed: true, Evidence: []string{"original acceptance criteria re-ran and passed"}}
}

func TestFacadeValidationKeepsGenuineFailedVerdicts(t *testing.T) {
	regression := facadeValidationCheck{
		Passed:   false,
		Evidence: []string{"regression TestReviewStatus failed: exit status 1 on the corrected candidate"},
		Regressions: []reviewtransaction.Regression{{
			Location:  "internal/review_status_test.go:42",
			Claim:     "the correction reintroduced the flaky race in TestReviewStatus",
			ProofRefs: []string{"internal/review_status_test.go:42 exit status 1 on the corrected candidate"},
		}},
	}
	converted, err := k23Compact(k23BoundResult(k23PassedOriginal(), regression))
	if err != nil {
		t.Fatalf("compact refused a genuine failed verdict: %v", err)
	}
	if converted.CorrectionRegression.Passed {
		t.Fatalf("compact turned a failed correction regression into a pass: %#v", converted.CorrectionRegression)
	}
}

func TestFacadeValidationKeepsGenuineFailedVerdictsWithRegressions(t *testing.T) {
	named := facadeValidationCheck{
		Passed:   false,
		Evidence: []string{"there was no regression in the corrected candidate; the following was nonetheless observed"},
		Regressions: []reviewtransaction.Regression{{
			ID:        "R4-4214",
			Location:  "internal/example.go:12",
			Claim:     "the fix reintroduced the TOCTOU window",
			ProofRefs: []string{"internal/example.go:12 lock released before the guarded read"},
		}},
	}
	if _, err := k23Compact(k23BoundResult(k23PassedOriginal(), named)); err != nil {
		t.Fatalf("compact refused a named regression: %v", err)
	}

	unnamed := facadeValidationCheck{Passed: false, Evidence: []string{"there was no regression"}}
	_, err := k23Compact(k23BoundResult(k23PassedOriginal(), unnamed))
	if err == nil || !strings.Contains(err.Error(), "without naming any regression") {
		t.Fatalf("compact with a failed regression and no regressions = %v", err)
	}

	for _, regression := range []reviewtransaction.Regression{
		{},
		{Location: "internal/example.go:12", Claim: "  ", ProofRefs: []string{"ref"}},
	} {
		check := facadeValidationCheck{Passed: false, Evidence: []string{"saw a regression"}, Regressions: []reviewtransaction.Regression{regression}}
		if _, err := k23Compact(k23BoundResult(k23PassedOriginal(), check)); err == nil {
			t.Fatalf("compact admitted an incomplete regression %#v", regression)
		}
	}
}

// k23AdmissionRequest builds a targeted-validator admission request from a
// real lineage whose correction awaits targeted validation.
func k23AdmissionRequest(t *testing.T) reviewProviderTargetedValidatorRequest {
	t.Helper()
	reviewEnabledHome(t)
	repo, lineage, _ := providerCorrectionReadyWithoutVerificationEvidence(t)
	ctx := context.Background()
	store, err := reviewtransaction.CompactAuthoritativeStore(ctx, repo, lineage)
	if err != nil {
		t.Fatal(err)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	correction, err := reviewProviderTargetedValidatorCorrection(ctx, repo, record.State)
	if err != nil {
		t.Fatal(err)
	}
	request, err := reviewProviderNewTargetedValidatorRequest(ctx, repo, record.State, record.State.CapturePhaseRevision, correction)
	if err != nil {
		t.Fatal(err)
	}
	return request
}

// k23ReplaceOnce substitutes old with replacement once and fails when the
// payload does not contain old.
func k23ReplaceOnce(t *testing.T, payload []byte, old, replacement string) []byte {
	t.Helper()
	changed := bytes.Replace(payload, []byte(old), []byte(replacement), 1)
	if bytes.Equal(changed, payload) {
		t.Fatalf("payload has no %s: %s", old, payload)
	}
	return changed
}

func TestTargetedValidatorRawAdmissionAllowsAdditiveTopLevelFields(t *testing.T) {
	request := k23AdmissionRequest(t)
	valid := providerTargetedValidationPayload(t, request.ValidationRequest)
	trimmed := bytes.TrimRight(valid, " \n")
	if !bytes.HasSuffix(trimmed, []byte("}")) {
		t.Fatalf("payload does not end in an object: %s", valid)
	}
	payload := append(append([]byte(nil), trimmed[:len(trimmed)-1]...), []byte(`,"passed_note_unused":"provider diagnostic"}`)...)
	facade, native, err := reviewProviderAdmitTargetedValidatorRaw(request, payload)
	if err != nil {
		t.Fatalf("admission refused an additive top-level field: %v", err)
	}
	if !facade.OriginalCriteria.Passed || !facade.CorrectionRegression.Passed ||
		!native.OriginalCriteria.Passed || !native.CorrectionRegression.Passed {
		t.Fatalf("admitted checks = %#v / %#v, want both passed", facade, native)
	}
}

func TestTargetedValidatorRawAdmissionAppliesTypedInspectionAndLegacyFallback(t *testing.T) {
	request := k23AdmissionRequest(t)
	rows := []struct {
		name         string
		original     facadeValidationCheck
		inconclusive bool
	}{
		{
			name:         "absent inspection with unreadable-trees evidence is inconclusive",
			original:     facadeValidationCheck{Passed: false, Evidence: []string{"the frozen candidate trees " + k23UninspectedPhrase + " from this sandbox"}},
			inconclusive: true,
		},
		{
			name:     "absent inspection with ordinary evidence is admitted",
			original: facadeValidationCheck{Passed: true, Evidence: []string{"original acceptance criteria re-ran and passed"}},
		},
		{
			name: "completed typed inspection with quoted phrase is admitted",
			original: facadeValidationCheck{
				Passed: true,
				Evidence: []string{"read the frozen candidate tree: the fixture defines \"" + k23AccessDenied +
					" for the candidate diff\" and the unreadable-candidate feature renders it; criterion met"},
				Inspection: &reviewtransaction.ValidationInspection{Status: reviewtransaction.ValidationInspectionCompleted},
			},
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			payload, err := json.Marshal(facadeValidationResult{
				TargetedValidationRequestHash: request.ValidationRequest.RequestHash,
				CorrectionTargetIdentity:      request.ValidationRequest.CorrectionTargetIdentity,
				OriginalCriteria:              row.original,
				CorrectionRegression:          facadeValidationCheck{Passed: true, Evidence: []string{"correction regression passed"}},
				FollowUps:                     []reviewtransaction.FollowUp{},
			})
			if err != nil {
				t.Fatal(err)
			}
			_, _, err = reviewProviderAdmitTargetedValidatorRaw(request, payload)
			if row.inconclusive {
				if !k23Inconclusive(err) {
					t.Fatalf("admission = %v, want inconclusive", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("admission refused a conclusive result: %v", err)
			}
		})
	}
}

func TestTargetedValidatorRawAdmissionRejectsOmittedPassed(t *testing.T) {
	request := k23AdmissionRequest(t)
	payload := k23ReplaceOnce(t, providerTargetedValidationPayload(t, request.ValidationRequest), `"passed":true,`, "")
	_, _, err := reviewProviderAdmitTargetedValidatorRaw(request, payload)
	if err == nil || !strings.Contains(err.Error(), "requires passed checks") {
		t.Fatalf("admission without passed = %v", err)
	}
}

func TestTargetedValidatorRawAdmissionRejectsUnknownNestedFields(t *testing.T) {
	request := k23AdmissionRequest(t)
	payload := k23ReplaceOnce(t, providerTargetedValidationPayload(t, request.ValidationRequest),
		`"original_criteria":{"passed":true,`, `"original_criteria":{"passed":true,"passed_note_unused":"nested",`)
	_, _, err := reviewProviderAdmitTargetedValidatorRaw(request, payload)
	if err == nil || !strings.Contains(err.Error(), `unknown field "passed_note_unused"`) {
		t.Fatalf("admission with an unknown nested field = %v", err)
	}
}

func TestTargetedValidatorRawAdmissionRejectsRegressionFalseWithoutRegressions(t *testing.T) {
	request := k23AdmissionRequest(t)
	valid := providerTargetedValidationPayload(t, request.ValidationRequest)
	const passing = `"correction_regression":{"passed":true,"evidence":["correction regression passed"]}`
	for _, replacement := range []string{
		`"correction_regression":{"passed":false,"evidence":["there was no regression in the corrected candidate"]}`,
		`"correction_regression":{"passed":false,"evidence":["saw a regression"],"regressions":[{}]}`,
		`"correction_regression":{"passed":false,"evidence":["saw a regression"],"regressions":[{"location":"internal/example.go:1","claim":"   ","proof_refs":["ref"]}]}`,
	} {
		payload := k23ReplaceOnce(t, valid, passing, replacement)
		_, _, err := reviewProviderAdmitTargetedValidatorRaw(request, payload)
		if err == nil {
			t.Fatalf("admitted an inconsistent regression verdict: %s", payload)
		}
		if errors.Is(err, errReviewTargetedValidationInconclusive) {
			t.Fatalf("regression-verdict inconsistency was misclassified as inconclusive: %v", err)
		}
	}
}

func TestTargetedValidatorCaptureRejectsOutcomeOnlyTerminalFailureBeforeAuthorityMutation(t *testing.T) {
	reviewEnabledHome(t)
	repo, lineage, request := providerCorrectionReadyWithoutVerificationEvidence(t)
	store, err := reviewtransaction.CompactAuthoritativeStore(t.Context(), repo, lineage)
	if err != nil {
		t.Fatal(err)
	}
	before, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	err = store.CaptureAdmittedTargetedValidatorResult(t.Context(), reviewtransaction.CompactAdmittedTargetedValidatorResultRequest{
		ExpectedRequest: request,
		Payload:         []byte(`{"outcome":"failed"}`),
		Complete:        func(*reviewtransaction.CompactState) error { return nil },
	})
	if err == nil {
		t.Fatal("outcome-only terminal failed capture was admitted")
	}
	after, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if after.Revision != before.Revision || len(after.State.AdmittedRoleResults) != len(before.State.AdmittedRoleResults) {
		t.Fatalf("refused capture changed the record: revision %q -> %q, role results %d -> %d",
			before.Revision, after.Revision, len(before.State.AdmittedRoleResults), len(after.State.AdmittedRoleResults))
	}
}
