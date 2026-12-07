package cli

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	rt "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Pure START and consent-copy rules: no repository and no HOME.

func TestReviewStartContractValidatesDangerousSinkReason(t *testing.T) {
	valid := rt.RiskReason{Code: rt.RiskReasonDangerousSink, Signal: rt.SignalDangerousSink, Path: "internal/client/tls.go"}
	if err := validateReviewStartRiskReasons([]rt.RiskReason{valid}); err != nil {
		t.Fatalf("valid dangerous-sink reason rejected: %v", err)
	}
	if got := reviewStartRiskLevel([]rt.RiskReason{valid}); got != rt.RiskHigh {
		t.Fatalf("dangerous-sink level = %q, want %q", got, rt.RiskHigh)
	}

	strayModes := valid
	strayModes.OldMode = "100644"
	strayModes.NewMode = "100755"
	malformed := map[string]rt.RiskReason{
		"wrong signal":   {Code: rt.RiskReasonDangerousSink, Signal: rt.SignalShellProcess, Path: valid.Path},
		"missing signal": {Code: rt.RiskReasonDangerousSink, Path: valid.Path},
		"missing path":   {Code: rt.RiskReasonDangerousSink, Signal: rt.SignalDangerousSink},
		"stray modes":    strayModes,
	}
	for name, reason := range malformed {
		if err := validateReviewStartRiskReasons([]rt.RiskReason{reason}); err == nil {
			t.Fatalf("%s: malformed dangerous-sink reason accepted: %+v", name, reason)
		}
	}

	if got, want := reviewConsentEvidencePhrases([]rt.RiskReason{valid}), []string{"a dangerous code pattern in internal/client/tls.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("English evidence = %q, want %q", got, want)
	}
	if got, want := reviewConsentSpanishEvidencePhrases([]rt.RiskReason{valid}), []string{"un patrón de código peligroso en internal/client/tls.go"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Spanish evidence = %q, want %q", got, want)
	}
}

func TestNegotiatedReviewStartPreservesPrePolicyLargeDocumentationAuthority(t *testing.T) {
	fullLenses := []string{rt.LensRisk, rt.LensResilience, rt.LensReadability, rt.LensReliability}
	aligned, err := reviewStartAssessmentForFrozenAuthority(
		ReviewFacadeStartResult{RiskLevel: rt.RiskHigh, SelectedLenses: fullLenses, ChangedLines: 401},
		rt.RiskAssessment{
			Level:        rt.RiskMedium,
			ChangedLines: 401,
			DominantLens: rt.LensReadability,
			Reasons:      []rt.RiskReason{{Code: rt.RiskReasonLargeChange}, {Code: rt.RiskReasonNonExecutableOnly}},
		},
	)
	if err != nil {
		t.Fatalf("align to frozen high authority: %v", err)
	}
	if aligned.Level != rt.RiskHigh || aligned.DominantLens != "" {
		t.Fatalf("aligned = level %q dominant %q, want high and no dominant lens", aligned.Level, aligned.DominantLens)
	}
	if want := []rt.RiskReason{{Code: rt.RiskReasonLargeChange}}; !reflect.DeepEqual(aligned.Reasons, want) {
		t.Fatalf("aligned reasons = %+v, want %+v", aligned.Reasons, want)
	}

	replayed, err := reviewStartAssessmentForFrozenAuthority(
		ReviewFacadeStartResult{Action: "replayed", RiskLevel: rt.RiskMedium, SelectedLenses: []string{rt.LensReliability}, ChangedLines: 1},
		rt.RiskAssessment{
			Level:        rt.RiskHigh,
			ChangedLines: 1,
			Reasons:      []rt.RiskReason{{Code: rt.RiskReasonShellSource, Signal: rt.SignalShellProcess, Path: "scripts/replayed.sh"}},
		},
	)
	if err != nil {
		t.Fatalf("align to frozen medium authority: %v", err)
	}
	if replayed.Level != rt.RiskMedium {
		t.Fatalf("replayed level = %q, want medium", replayed.Level)
	}
	if want := []rt.RiskReason{{Code: rt.RiskReasonExecutableChange, Path: "scripts/replayed.sh"}}; !reflect.DeepEqual(replayed.Reasons, want) {
		t.Fatalf("replayed reasons = %+v, want %+v", replayed.Reasons, want)
	}
}

func TestNegotiatedReviewStartFailurePreservesCauseDetails(t *testing.T) {
	output := `{"code":"operation_outcome_unknown","cause":"native START cause","details":"native START details"}`
	text := negotiatedReviewStartFailure(errors.New("start failed"), output)
	for _, want := range []string{"start failed", `"cause":"native START cause"`, `"details":"native START details"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("failure text %q lacks %q", text, want)
		}
	}
}

func TestReviewConsentRiskEvidenceMediumNamesEvidencePath(t *testing.T) {
	assessment := rt.RiskAssessment{
		Level:   rt.RiskMedium,
		Reasons: []rt.RiskReason{{Code: rt.RiskReasonExecutableChange, Path: "internal/counter/counter.go"}},
	}
	want := []string{reviewConsentMediumReason, "an executable change in internal/counter/counter.go"}
	if got := reviewConsentRiskEvidence(assessment); !reflect.DeepEqual(got, want) {
		t.Fatalf("evidence = %q, want %q", got, want)
	}
	reason := reviewConsentReason(assessment)
	if reason != "Review can help detect regressions in these changes." {
		t.Fatalf("reason = %q", reason)
	}
	if strings.Contains(reason, "internal/counter/counter.go") {
		t.Fatalf("reason names the evidence path: %q", reason)
	}
}

func TestReviewConsentRiskEvidenceMediumWithoutSpeakableReasonsStaysSingle(t *testing.T) {
	assessment := rt.RiskAssessment{Level: rt.RiskMedium}
	if got, want := reviewConsentRiskEvidence(assessment), []string{reviewConsentMediumReason}; !reflect.DeepEqual(got, want) {
		t.Fatalf("evidence = %q, want %q", got, want)
	}
	if got := reviewConsentReason(assessment); got != "Review can help detect regressions in these changes." {
		t.Fatalf("reason = %q", got)
	}
}

func TestReviewConsentRiskEvidenceHighTierUnchanged(t *testing.T) {
	assessment := rt.RiskAssessment{
		Level:   rt.RiskHigh,
		Reasons: []rt.RiskReason{{Code: rt.RiskReasonServiceToken, Signal: rt.SignalAuth, Path: "service-token.ts"}},
	}
	if got, want := reviewConsentRiskEvidence(assessment), []string{"service credentials in service-token.ts"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("evidence = %q, want %q", got, want)
	}
}

func TestReviewConsentReasonUsesAuthoritativeRiskSignals(t *testing.T) {
	const (
		securityEN    = "Review can help identify potential security issues."
		securityES    = "La revisión puede ayudar a identificar posibles problemas de seguridad."
		executionEN   = "Review can help detect execution issues in these changes."
		executionES   = "La revisión puede ayudar a detectar problemas de ejecución en estos cambios."
		updateEN      = "Review can help detect update-related issues."
		updateES      = "La revisión puede ayudar a detectar problemas relacionados con las actualizaciones."
		regressionsEN = "Review can help detect regressions in these changes."
		regressionsES = "La revisión puede ayudar a detectar regresiones en estos cambios."
	)
	hot := func(signal rt.RiskSignal, path string) rt.RiskReason {
		return rt.RiskReason{Code: rt.RiskReasonHotPath, Signal: signal, Path: path}
	}
	rows := []struct {
		name    string
		level   rt.RiskLevel
		reasons []rt.RiskReason
		english string
		spanish string
	}{
		{"security signal", rt.RiskHigh, []rt.RiskReason{hot(rt.SignalSecurity, "security.go")}, securityEN, securityES},
		{"execution signal", rt.RiskHigh, []rt.RiskReason{{Code: rt.RiskReasonShellSource, Signal: rt.SignalShellProcess, Path: "scripts/deploy.sh"}}, executionEN, executionES},
		{"update signal", rt.RiskHigh, []rt.RiskReason{hot(rt.SignalUpdate, "update.go")}, updateEN, updateES},
		{"security takes precedence", rt.RiskHigh, []rt.RiskReason{hot(rt.SignalUpdate, "update.go"), hot(rt.SignalSecurity, "security.go")}, securityEN, securityES},
		{"no specific signal", rt.RiskMedium, []rt.RiskReason{{Code: rt.RiskReasonExecutableChange, Path: "internal/app.go"}}, regressionsEN, regressionsES},
		{"unsupported signal", rt.RiskHigh, []rt.RiskReason{hot(rt.RiskSignal("unsupported"), "unknown.go")}, regressionsEN, regressionsES},
		{"high without evidence is not security", rt.RiskHigh, nil, regressionsEN, regressionsES},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			assessment := rt.RiskAssessment{Level: row.level, Reasons: row.reasons}
			english := reviewConsentReason(assessment)
			spanish := reviewConsentSpanishReason(assessment)
			if english != row.english {
				t.Fatalf("English reason = %q, want %q", english, row.english)
			}
			if spanish != row.spanish {
				t.Fatalf("Spanish reason = %q, want %q", spanish, row.spanish)
			}
			for _, text := range []string{english, spanish} {
				if words := len(strings.Fields(text)); words > 25 {
					t.Fatalf("reason has %d words, want at most 25: %q", words, text)
				}
				if strings.Contains(text, ".go") || strings.Contains(text, ".sh") {
					t.Fatalf("reason names a source file: %q", text)
				}
			}
		})
	}
}

func TestReviewFacadeStartResultOmitsAdditiveFieldsWhenAbsent(t *testing.T) {
	payload, err := json.Marshal(ReviewFacadeStartResult{
		Operation:        "review/start",
		Action:           "created",
		LineageID:        "shape-guard",
		SelectedLenses:   []string{},
		LensBindings:     []ReviewFacadeLensBinding{},
		Projection:       rt.ProjectionWorkspace,
		ChangedFiles:     1,
		ChangedLines:     1,
		CorrectionBudget: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"risk_evidence", "hint"} {
		if strings.Contains(string(payload), key) {
			t.Fatalf("START document carries %q when absent: %s", key, payload)
		}
	}
}
