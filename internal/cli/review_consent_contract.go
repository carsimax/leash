package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/consentenvelope"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Schema identities of the relayed consent question. v2 is historical: it is
// still accepted by Validate but never built.
const (
	ReviewIntegrationConsentSchemaV2   = "lsh.review-integration.consent/v2"
	ReviewIntegrationConsentSchemaV3   = "lsh.review-integration.consent/v3"
	ReviewIntegrationConsentSchemaIDV2 = "https://lsh.dev/contracts/review-integration/v2/schemas/consent.schema.json"
	ReviewIntegrationConsentSchemaIDV3 = "https://lsh.dev/contracts/review-integration/v2/schemas/consent-v3.schema.json"
)

const (
	reviewConsentActionRequired = "consent_required"
	r5ReviewConsentOperation    = "review.start"
	r5ReviewConsentDefaultAgent = "claude-code"
)

// ReviewIntegrationConsentChoice is one answer of the consent question.
type ReviewIntegrationConsentChoice = consentenvelope.Choice

// ReviewIntegrationConsentOffPath documents the way to turn reviews off.
type ReviewIntegrationConsentOffPath = consentenvelope.OffPath

// ReviewIntegrationConsentResult is the typed blocking consent question a
// runtime relays to its user before START.
type ReviewIntegrationConsentResult struct {
	Schema         string                           `json:"schema"`
	Contract       string                           `json:"contract"`
	Operation      string                           `json:"operation"`
	Action         string                           `json:"action"`
	Agent          string                           `json:"agent,omitempty"`
	Blocking       bool                             `json:"blocking"`
	TargetIdentity string                           `json:"target_identity"`
	Projection     reviewtransaction.Projection     `json:"projection"`
	RiskLevel      reviewtransaction.RiskLevel      `json:"risk_level"`
	ChangedFiles   int                              `json:"changed_files"`
	ChangedLines   int                              `json:"changed_lines"`
	Headline       string                           `json:"headline"`
	Reason         string                           `json:"reason"`
	Value          string                           `json:"value"`
	RiskEvidence   []string                         `json:"risk_evidence"`
	Choices        []ReviewIntegrationConsentChoice `json:"choices"`
	OffPath        ReviewIntegrationConsentOffPath  `json:"off_path"`
}

// r5ConsentWording is one language's set of question texts.
type r5ConsentWording struct {
	headline       string
	value          string
	grantedLabel   string
	declinedLabel  string
	sessionLabel   string
	grantedEffect  string
	declinedEffect string
	sessionEffect  string
	offPathNote    string
	reason         func(reviewtransaction.RiskAssessment) string
	evidence       func(reviewtransaction.RiskAssessment) []string
}

var r5EnglishConsentWording = r5ConsentWording{
	headline:       r5ReviewConsentHeadline,
	value:          r5ReviewConsentValue,
	grantedLabel:   r5ReviewConsentRunLabel,
	declinedLabel:  r5ReviewConsentNotNowLabel,
	sessionLabel:   r5ReviewConsentSessionLabel,
	grantedEffect:  "Reviews only this change; later medium- or high-risk changes ask again, and delivery needs separate approval.",
	declinedEffect: "Skips only this change; no review record is created, and future reviews stay enabled.",
	sessionEffect:  "Reviews this change and skips this question for the rest of this Claude Code session in this repository; every other review gate still applies. Revoke with 'lsh review consent revoke'.",
	offPathNote:    r5ReviewConsentOffPathNote,
	reason:         reviewConsentReason,
	evidence:       reviewConsentRiskEvidence,
}

var r5SpanishConsentWording = r5ConsentWording{
	headline:       "lsh puede revisar este cambio antes de que lo des por terminado.",
	value:          "La revisión lleva un poco más de tiempo y hace que el resultado sea considerablemente más seguro.",
	grantedLabel:   "Revisar este cambio",
	declinedLabel:  "Omitir esta vez",
	sessionLabel:   "Revisar y permitir esta sesión",
	grantedEffect:  "Revisa solo este cambio; los cambios posteriores de riesgo medio o alto vuelven a pedir confirmación y la entrega requiere otra aprobación.",
	declinedEffect: "Omite solo este cambio; no crea un registro de revisión y las revisiones futuras siguen activas.",
	sessionEffect:  "Revisa este cambio y no vuelve a preguntar durante el resto de esta sesión de Claude Code en este repositorio; el resto de las comprobaciones de revisión siguen aplicando. Se revoca con 'lsh review consent revoke'.",
	offPathNote:    "Para desactivar las revisiones de forma permanente, ejecuta '" + reviewConsentOffPathCommand + "'.",
	reason:         reviewConsentSpanishReason,
	evidence:       reviewConsentSpanishRiskEvidence,
}

// newReviewIntegrationConsentResult builds the question, offering the session
// answer exactly when a Claude Code session resolves.
func newReviewIntegrationConsentResult(snapshot reviewtransaction.Snapshot, assessment reviewtransaction.RiskAssessment, followUpBase string, runtimeAgent string, locale reviewConsentLocale) (ReviewIntegrationConsentResult, error) {
	return newReviewIntegrationConsentResultOffering(snapshot, assessment, followUpBase, runtimeAgent, locale, resolveReviewSessionID() != "")
}

func newReviewIntegrationConsentResultOffering(snapshot reviewtransaction.Snapshot, assessment reviewtransaction.RiskAssessment, followUpBase string, runtimeAgent string, locale reviewConsentLocale, offerSession bool) (ReviewIntegrationConsentResult, error) {
	wording := r5EnglishConsentWording
	if locale == reviewConsentLocaleSpanish {
		wording = r5SpanishConsentWording
	}
	evidence := wording.evidence(assessment)
	if evidence == nil {
		evidence = []string{}
	}
	projection := facadeProjection(snapshot.Projection)
	if projection == "" {
		projection = reviewtransaction.ProjectionWorkspace
	}
	agent := strings.TrimSpace(runtimeAgent)
	if agent == "" {
		agent = r5ReviewConsentDefaultAgent
	}
	invocation := func(answer reviewStartConsentMode) string {
		return followUpBase + " --consent " + string(answer)
	}
	choices := []ReviewIntegrationConsentChoice{
		{Answer: string(reviewConsentModeGranted), Label: wording.grantedLabel, Effect: wording.grantedEffect, Invocation: invocation(reviewConsentModeGranted)},
		{Answer: string(reviewConsentModeDeclined), Label: wording.declinedLabel, Effect: wording.declinedEffect, Invocation: invocation(reviewConsentModeDeclined)},
	}
	if offerSession {
		choices = append(choices, ReviewIntegrationConsentChoice{
			Answer: string(reviewConsentModeGrantedSession), Label: wording.sessionLabel, Effect: wording.sessionEffect, Invocation: invocation(reviewConsentModeGrantedSession),
		})
	}
	result := ReviewIntegrationConsentResult{
		Schema:         ReviewIntegrationConsentSchemaV3,
		Contract:       ReviewIntegrationContractV2,
		Operation:      r5ReviewConsentOperation,
		Action:         reviewConsentActionRequired,
		Agent:          agent,
		Blocking:       true,
		TargetIdentity: snapshot.Identity,
		Projection:     projection,
		RiskLevel:      assessment.Level,
		ChangedFiles:   len(snapshot.Paths),
		ChangedLines:   assessment.ChangedLines,
		Headline:       wording.headline,
		Reason:         wording.reason(assessment),
		Value:          wording.value,
		RiskEvidence:   evidence,
		Choices:        choices,
		OffPath:        ReviewIntegrationConsentOffPath{Note: wording.offPathNote, Command: reviewConsentOffPathCommand},
	}
	if err := result.Validate(); err != nil {
		return ReviewIntegrationConsentResult{}, fmt.Errorf("validate consent question: %w", err)
	}
	if err := validateReviewConsentInvocations(result, followUpBase); err != nil {
		return ReviewIntegrationConsentResult{}, fmt.Errorf("validate consent invocations: %w", err)
	}
	return result, nil
}

// validateReviewConsentInvocations requires every choice to carry exactly the
// command the provider asked for, plus its answer.
func validateReviewConsentInvocations(result ReviewIntegrationConsentResult, followUpBase string) error {
	for _, choice := range result.Choices {
		if choice.Invocation != followUpBase+" --consent "+choice.Answer {
			// refusal:by-design world-action: the builder bound a command other than the provider's request; only a code change corrects it
			return fmt.Errorf("consent choice %q invocation does not match the provider-owned request", choice.Answer)
		}
	}
	return nil
}

// Validate checks the identity, target, tier, choices and off path of the
// question; the first broken rule is returned.
func (result ReviewIntegrationConsentResult) Validate() error {
	historical := result.Schema == ReviewIntegrationConsentSchemaV2 && result.Contract == ReviewIntegrationContractV2 && result.Agent == ""
	current := result.Schema == ReviewIntegrationConsentSchemaV3 && result.Contract == ReviewIntegrationContractV2 && result.Agent != "" &&
		reviewImmutableRuntimeCapability(model.AgentID(result.Agent)).supportsImmutableReceiptReview()
	if !(historical || current) || result.Operation != r5ReviewConsentOperation || result.Action != reviewConsentActionRequired || !result.Blocking {
		// refusal:by-design world-action: the builder emitted a question shape this contract does not define; only a code change corrects it
		return errors.New("invalid consent question identity")
	}
	if !validReviewCapabilitySHA256(result.TargetIdentity) {
		// refusal:by-design world-action: the builder left the frozen candidate unnamed; only a code change binds it
		return errors.New("consent question requires the exact frozen target identity")
	}
	if result.Projection != reviewtransaction.ProjectionWorkspace && result.Projection != reviewtransaction.ProjectionStaged {
		// refusal:by-design world-action: the builder named a projection the question cannot describe; only a code change corrects it
		return fmt.Errorf("unsupported consent question projection %q", result.Projection)
	}
	if result.RiskLevel != reviewtransaction.RiskMedium && result.RiskLevel != reviewtransaction.RiskHigh {
		// refusal:by-design world-action: a tier that asks nothing must not be turned into a question; only a code change stops that
		return fmt.Errorf("consent question tier %q asks no question", result.RiskLevel)
	}
	if result.ChangedFiles < 0 || result.ChangedLines < 0 {
		// refusal:by-design world-action: the builder counted the change wrongly; only a code change corrects it
		return errors.New("consent question change counts cannot be negative")
	}
	core := result.Choices
	if len(core) == 3 {
		third := core[2]
		if result.Schema != ReviewIntegrationConsentSchemaV3 || third.Answer != string(reviewConsentModeGrantedSession) ||
			third.Label == "" || third.Effect == "" || third.Invocation == "" {
			// refusal:by-design world-action: the builder emitted an extra choice the schema does not allow; only a code change removes it
			return errors.New("consent question allows only a complete granted-session third choice on the current schema")
		}
		core = core[:2]
	}
	envelope := consentenvelope.Core{
		Headline: result.Headline,
		Reason:   result.Reason,
		Value:    result.Value,
		Evidence: result.RiskEvidence,
		Choices:  core,
		OffPath:  result.OffPath,
	}
	if err := envelope.ValidateCompleteness(string(reviewConsentModeGranted), string(reviewConsentModeDeclined)); err != nil {
		return err
	}
	for _, choice := range result.Choices {
		if !strings.HasPrefix(choice.Invocation, "lsh review start ") ||
			!strings.Contains(choice.Invocation, " --target "+result.TargetIdentity) ||
			!strings.Contains(choice.Invocation, " --consent "+choice.Answer) {
			// refusal:by-design world-action: the builder attached a command that does not start this exact candidate; only a code change corrects it
			return fmt.Errorf("consent choice %q does not name a runnable candidate-scoped invocation", choice.Answer)
		}
	}
	if result.OffPath.Note == "" || result.OffPath.Command != reviewConsentOffPathCommand {
		// refusal:by-design world-action: the builder documented a different way out; only a code change restores it
		return errors.New("consent question must document the deliberate off path")
	}
	return nil
}
