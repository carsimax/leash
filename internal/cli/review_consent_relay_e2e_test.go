package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	rt "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Consent copy every relayed question carries.
const (
	consentHeadline      = "lsh can review this change before you call it done."
	consentValue         = "Reviewing takes a little longer and makes the result safer."
	consentGrantEffect   = "Reviews only this change; later medium- or high-risk changes ask again, and delivery needs separate approval."
	consentDeclineEffect = "Skips only this change; no review record is created, and future reviews stay enabled."
)

// writeDeployCandidate declares the shell-script candidate most consent tests use.
func writeDeployCandidate(t *testing.T, repo string) {
	t.Helper()
	writeReviewStartCandidate(t, repo, "scripts/deploy.sh", "echo deploy\n", 0o644)
}

// relayStartArgs returns the bound negotiated START that declares a consent relay.
func relayStartArgs(t *testing.T, repo, lineage string) []string {
	t.Helper()
	return boundNegotiatedStartArgs(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", lineage, "--consent", "relay"})
}

// assertConsentNotLatched requires that the clone recorded no consent question.
func assertConsentNotLatched(t *testing.T, repo string) {
	t.Helper()
	asked, err := rt.RDDConsentAsked(context.Background(), repo)
	if err != nil || asked {
		t.Fatalf("consent latch = %v, %v; want false, nil", asked, err)
	}
}

// normalizeConsentFixtureCWD replaces the machine-specific --cwd of every
// choice invocation in payload with /repo, rendering the command the way the
// CLI prints it.
func normalizeConsentFixtureCWD(t *testing.T, payload []byte, root string) []byte {
	t.Helper()
	var question struct {
		Choices []struct {
			Invocation string `json:"invocation"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(payload, &question); err != nil {
		t.Fatalf("decode consent fixture: %v", err)
	}
	normalized := append([]byte(nil), payload...)
	for _, choice := range question.Choices {
		args := invocationArgs(t, choice.Invocation)
		cwdIndex := -1
		for index, arg := range args {
			if arg != "--cwd" {
				continue
			}
			if cwdIndex >= 0 {
				t.Fatal("consent invocation repeats --cwd")
			}
			cwdIndex = index
		}
		if cwdIndex < 0 || cwdIndex+1 >= len(args) || args[cwdIndex+1] != root {
			t.Fatalf("consent invocation does not name --cwd %q: %q", root, choice.Invocation)
		}
		args[cwdIndex+1] = "/repo"
		words := []string{"lsh", "review"}
		for _, arg := range args {
			words = append(words, reviewTransitionShellWord(arg))
		}
		original, err := json.Marshal(choice.Invocation)
		if err != nil {
			t.Fatal(err)
		}
		rebuilt, err := json.Marshal(strings.Join(words, " "))
		if err != nil {
			t.Fatal(err)
		}
		replaced := bytes.ReplaceAll(normalized, original, rebuilt)
		if bytes.Equal(replaced, normalized) {
			t.Fatal("consent invocation not found in fixture payload")
		}
		normalized = replaced
	}
	return normalized
}

func TestInvocationArgsParsesQuotedWindowsConsentFollowUp(t *testing.T) {
	root := `C:\Users\Jane Doe\repo`
	got := invocationArgs(t, "lsh review start --cwd '"+root+"' --contract "+ReviewIntegrationContractV2)
	want := []string{"start", "--cwd", root, "--contract", ReviewIntegrationContractV2}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("args = %q, want %q", got, want)
	}
}

func TestConsentFixtureNormalizationStripsRenderedWindowsCWDQuoting(t *testing.T) {
	root := `C:\Users\Jane Doe\repo`
	payload, err := json.Marshal(ReviewIntegrationConsentResult{Choices: []ReviewIntegrationConsentChoice{{
		Invocation: "lsh review start --cwd '" + root + "' --contract " + ReviewIntegrationContractV2,
	}}})
	if err != nil {
		t.Fatal(err)
	}
	normalized := string(normalizeConsentFixtureCWD(t, payload, root))
	if !strings.Contains(normalized, "--cwd /repo") || strings.Contains(normalized, "--cwd '/repo'") {
		t.Fatalf("normalized payload = %s", normalized)
	}
}

func TestNegotiatedHighRiskStartWithRelayDeclarationEmitsBlockingConsentQuestion(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	console := stubReviewConsole(t, false, "")
	writeDeployCandidate(t, repo)
	const lineage = "review-consent-question"

	question := decodeConsentQuestion(t, runConsentRelayStart(t, relayStartArgs(t, repo, lineage)).Bytes())
	if err := question.Validate(); err != nil {
		t.Fatalf("consent question invalid: %v", err)
	}
	if question.Schema != ReviewIntegrationConsentSchemaV3 || question.Contract != ReviewIntegrationContractV2 ||
		question.Operation != "review.start" || question.Action != reviewConsentActionRequired || !question.Blocking {
		t.Fatalf("question envelope = %+v", question)
	}
	if question.RiskLevel != rt.RiskHigh || question.ChangedFiles != 1 || question.ChangedLines != 1 || !strings.HasPrefix(question.TargetIdentity, "sha256:") {
		t.Fatalf("question scope = %q %d files %d lines %q", question.RiskLevel, question.ChangedFiles, question.ChangedLines, question.TargetIdentity)
	}
	if question.Headline != consentHeadline || question.Value != consentValue {
		t.Fatalf("question copy = %q / %q", question.Headline, question.Value)
	}
	if question.Reason != "Review can help detect execution issues in these changes." || strings.Contains(question.Reason, "scripts/deploy.sh") {
		t.Fatalf("question reason = %q", question.Reason)
	}
	if evidence := strings.Join(question.RiskEvidence, "\n"); !strings.Contains(evidence, "shell scripting in scripts/deploy.sh") {
		t.Fatalf("question evidence = %q", question.RiskEvidence)
	}
	if len(question.Choices) != 2 {
		t.Fatalf("question has %d choices, want 2", len(question.Choices))
	}
	wantChoices := []struct{ answer, label, effect string }{
		{"granted", "Review this change", consentGrantEffect},
		{"declined", "Skip this time", consentDeclineEffect},
	}
	for index, want := range wantChoices {
		choice := question.Choices[index]
		if choice.Answer != want.answer || choice.Label != want.label || choice.Effect != want.effect {
			t.Fatalf("choice %d = %+v, want %+v", index, choice, want)
		}
	}
	for _, choice := range question.Choices {
		for _, part := range []string{
			"--consent " + choice.Answer,
			"--target " + question.TargetIdentity,
			"--contract " + ReviewIntegrationContractV2,
			"--lineage " + lineage,
		} {
			if !strings.Contains(choice.Invocation, part) {
				t.Fatalf("choice %s invocation %q lacks %q", choice.Answer, choice.Invocation, part)
			}
		}
		if choice.Effect == "" {
			t.Fatalf("choice %s has no effect", choice.Answer)
		}
		spoken := strings.ToLower(choice.Label + " " + choice.Effect)
		for _, jargon := range []string{"frozen candidate", "lineage", "receipt", "grant scope"} {
			if strings.Contains(spoken, jargon) {
				t.Fatalf("choice %s speaks internal term %q: %q", choice.Answer, jargon, spoken)
			}
		}
	}
	if question.OffPath.Command != reviewConsentOffPathCommand || !strings.Contains(question.OffPath.Note, "for good") {
		t.Fatalf("off path = %+v", question.OffPath)
	}
	assertReviewLineageAbsent(t, repo, lineage)
	assertConsentNotLatched(t, repo)
	if console.Len() != 0 {
		t.Fatalf("relay wrote to the console: %q", console.String())
	}
}

func TestRelayedConsentMediumRiskKeepsBriefDecisionAndRiskContext(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	stubReviewConsole(t, false, "")
	writeReviewStartCandidate(t, repo, "internal/app.go", "package internal\n", 0o644)

	question := decodeConsentQuestion(t, runConsentRelayStart(t, relayStartArgs(t, repo, "review-consent-medium-copy")).Bytes())
	if question.RiskLevel != rt.RiskMedium || question.Headline != consentHeadline || question.Value != consentValue {
		t.Fatalf("medium question = %+v", question)
	}
	if len(question.Choices) != 2 || question.Choices[0].Effect != consentGrantEffect || question.Choices[1].Effect != consentDeclineEffect {
		t.Fatalf("medium choices = %+v", question.Choices)
	}
	if question.Reason != "Review can help detect regressions in these changes." || strings.Contains(question.Reason, "internal/app.go") {
		t.Fatalf("medium reason = %q", question.Reason)
	}
	if len(question.RiskEvidence) == 0 || !strings.Contains(question.RiskEvidence[0], "consolidated review") {
		t.Fatalf("medium evidence = %q", question.RiskEvidence)
	}
}

func TestRelayedConsentGrantRunsTheReviewAndIsReplaySafe(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	stubReviewConsole(t, false, "")
	writeDeployCandidate(t, repo)
	const lineage = "review-consent-grant"

	question := decodeConsentQuestion(t, runConsentRelayStart(t, relayStartArgs(t, repo, lineage)).Bytes())
	if question.Contract != ReviewIntegrationContractV2 || question.Schema != ReviewIntegrationConsentSchemaV3 || question.Agent != "claude-code" {
		t.Fatalf("question envelope = %q %q %q", question.Contract, question.Schema, question.Agent)
	}

	grantArgs := invocationArgs(t, question.Choices[0].Invocation)
	started := decodeNegotiatedReviewStart(t, runConsentRelayStart(t, grantArgs).Bytes())
	if started.Action != "created" || started.LineageID != lineage || started.RiskLevel != rt.RiskHigh || len(started.SelectedLenses) != 4 {
		t.Fatalf("granted START = %q %q %q %d lenses", started.Action, started.LineageID, started.RiskLevel, len(started.SelectedLenses))
	}
	assertConsentNotLatched(t, repo)

	replayed := decodeNegotiatedReviewStart(t, runConsentRelayStart(t, grantArgs).Bytes())
	if replayed.Action != "replayed" || replayed.LineageID != lineage {
		t.Fatalf("repeated grant = %q %q, want replayed %q", replayed.Action, replayed.LineageID, lineage)
	}

	writeReviewStartCandidate(t, repo, "scripts/second.sh", "echo second\n", 0o644)
	next := decodeConsentQuestion(t, runConsentRelayStart(t, relayStartArgs(t, repo, "review-consent-grant-next")).Bytes())
	if next.Action != reviewConsentActionRequired || next.TargetIdentity == question.TargetIdentity {
		t.Fatalf("next candidate question = %q %q (first %q)", next.Action, next.TargetIdentity, question.TargetIdentity)
	}
}

func TestPriorCloneLatchCannotSuppressNegotiatedRelay(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	stubReviewConsole(t, false, "")
	writeDeployCandidate(t, repo)
	if err := rt.RecordRDDConsentAsked(context.Background(), repo); err != nil {
		t.Fatal(err)
	}
	question := decodeConsentQuestion(t, runConsentRelayStart(t, relayStartArgs(t, repo, "review-consent-prior-latch")).Bytes())
	if question.Action != reviewConsentActionRequired || question.Contract != ReviewIntegrationContractV2 {
		t.Fatalf("question = %q %q", question.Action, question.Contract)
	}
}

func TestGlobalReviewModeEnabledPermitsButDoesNotGrantV2Consent(t *testing.T) {
	reviewModeHome(t)
	repo := initReviewCLIRepo(t)
	stubReviewConsole(t, false, "")
	var modeOut bytes.Buffer
	if err := RunReviewMode([]string{"enable", "--cwd", repo, "--json"}, &modeOut); err != nil {
		t.Fatalf("enable review mode: %v\n%s", err, modeOut.String())
	}
	if mode := decodeReviewModeResult(t, modeOut.Bytes()); mode.Status.Effective != rt.RDDModeOn {
		t.Fatalf("effective mode = %q, want on", mode.Status.Effective)
	}
	writeDeployCandidate(t, repo)
	status := negotiatedStartStatusForContract(t, repo, ReviewIntegrationContractV2, "--lineage", "review-consent-global-enabled")
	args := transitionStartArgs(repo, status)
	for index, arg := range args {
		if arg == "--consent=granted" {
			args[index] = "--consent=relay"
		}
	}
	question := decodeConsentQuestion(t, runConsentRelayStart(t, args).Bytes())
	if question.Action != reviewConsentActionRequired || !question.Blocking {
		t.Fatalf("question = %q blocking %v", question.Action, question.Blocking)
	}
}

func TestGlobalReviewModeOffRefusesBeforeV2Consent(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	stubReviewConsole(t, false, "")
	writeDeployCandidate(t, repo)
	status := negotiatedStartStatusForContract(t, repo, ReviewIntegrationContractV2, "--lineage", "review-consent-global-off")
	var modeOut bytes.Buffer
	if err := RunReviewMode([]string{"disable", "--cwd", repo, "--json"}, &modeOut); err != nil {
		t.Fatalf("disable review mode: %v\n%s", err, modeOut.String())
	}
	startArgs := transitionStartArgs(repo, status)
	if joined := strings.Join(startArgs, " "); strings.Contains(joined, "--agent=") {
		t.Fatalf("transition START names an agent: %s", joined)
	}
	var out bytes.Buffer
	if err := RunReview(startArgs, &out); err == nil {
		t.Fatalf("START ran with review mode off:\n%s", out.String())
	}
	if strings.Contains(out.String(), reviewConsentActionRequired) {
		t.Fatalf("disabled review mode still asked for consent:\n%s", out.String())
	}
}

func TestRelayedConsentDeclineIsScopedToTheCandidate(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	stubReviewConsole(t, false, "")
	writeDeployCandidate(t, repo)
	const lineage = "review-consent-decline"
	relayArgs := relayStartArgs(t, repo, lineage)
	question := decodeConsentQuestion(t, runConsentRelayStart(t, relayArgs).Bytes())

	declineArgs := invocationArgs(t, question.Choices[1].Invocation)
	first := runConsentRelayStart(t, declineArgs).Bytes()
	var declined ReviewFacadeStartResult
	decodeStrictReviewJSON(t, first, &declined)
	if declined.Action != "declined" || declined.Consent != ReviewStartConsentDeclinedThisCandidate ||
		declined.TargetIdentity != question.TargetIdentity || declined.LineageID != "" || len(declined.SelectedLenses) != 0 {
		t.Fatalf("decline = %+v", declined)
	}
	assertReviewLineageAbsent(t, repo, lineage)
	assertConsentNotLatched(t, repo)

	if again := runConsentRelayStart(t, declineArgs).Bytes(); !bytes.Equal(again, first) {
		t.Fatalf("repeated decline differs:\n%s\nvs\n%s", again, first)
	}
	asked := decodeConsentQuestion(t, runConsentRelayStart(t, relayArgs).Bytes())
	if asked.Action != reviewConsentActionRequired || asked.TargetIdentity != question.TargetIdentity {
		t.Fatalf("relay after decline = %q %q", asked.Action, asked.TargetIdentity)
	}
}

func TestNegotiatedStartWithoutConsentDeclarationKeepsTodaysEnvelope(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	console := stubReviewConsole(t, false, "")
	writeDeployCandidate(t, repo)
	out := runConsentRelayStart(t, boundNegotiatedStartArgs(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", "review-undeclared"}))
	// The strict decode would reject any consent field in the envelope.
	started := decodeNegotiatedReviewStart(t, out.Bytes())
	if started.Action != "created" || len(started.SelectedLenses) != 4 {
		t.Fatalf("undeclared START = %q with %d lenses", started.Action, len(started.SelectedLenses))
	}
	if strings.Contains(out.String(), "consent") {
		t.Fatalf("undeclared START mentions consent:\n%s", out.String())
	}
	if console.Len() != 0 {
		t.Fatalf("undeclared START wrote to the console: %q", console.String())
	}
}

func TestLowRiskStartWithRelayDeclarationProceedsWithoutQuestion(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	console := stubReviewConsole(t, false, "")
	writeReviewStartCandidate(t, repo, "docs/notes.md", "notes\n", 0o644)
	status := negotiatedStartStatusForContract(t, repo, ReviewIntegrationContractV2, "--lineage", "review-consent-low")
	started := decodeNegotiatedReviewStart(t, runConsentRelayStart(t, transitionStartArgs(repo, status)).Bytes())
	if started.RiskLevel != rt.RiskLow || len(started.SelectedLenses) != 0 || started.Action != "closed" || started.State != rt.StateApproved {
		t.Fatalf("low-risk START = %q %d lenses %q %q", started.RiskLevel, len(started.SelectedLenses), started.Action, started.State)
	}
	if console.Len() != 0 {
		t.Fatalf("low-risk START wrote to the console: %q", console.String())
	}
}

func TestConsentDeclineOnLowRiskCandidateIsRefused(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	stubReviewConsole(t, false, "")
	writeReviewStartCandidate(t, repo, "docs/notes.md", "notes\n", 0o644)
	var out bytes.Buffer
	args := boundNegotiatedStartArgs(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", "review-consent-low-decline", "--consent", "declined"})
	if err := RunReview(args, &out); err == nil {
		t.Fatalf("decline of a low-risk candidate succeeded:\n%s", out.String())
	}
	for _, want := range []string{"nothing to decline", "rerun lsh review start without --consent"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("refusal lacks %q:\n%s", want, out.String())
		}
	}
}

func TestConsentFlagRequiresNegotiatedContract(t *testing.T) {
	reviewModeHome(t)
	repo := initReviewCLIRepo(t)
	stubReviewConsole(t, false, "")
	writeDeployCandidate(t, repo)
	var out bytes.Buffer
	err := RunReview([]string{"start", "--cwd", repo, "--consent", "relay"}, &out)
	if err == nil || !strings.Contains(err.Error(), "--contract") {
		t.Fatalf("direct START with --consent error = %v", err)
	}
	out.Reset()
	args := boundNegotiatedStartArgs(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--consent", "sometimes"})
	if err := RunReview(args, &out); err == nil {
		t.Fatal("START accepted an unknown consent value")
	}
	if !strings.Contains(out.String(), "relay, granted, or declined") {
		t.Fatalf("unknown consent refusal:\n%s", out.String())
	}
}

func TestHeadlessSkipNoticeFollowsDefaultAndExplicitOn(t *testing.T) {
	reviewModeHome(t)
	repo := initReviewCLIRepo(t)
	inherited := stubReviewConsole(t, false, "")
	writeDeployCandidate(t, repo)
	var out bytes.Buffer
	if err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "review-provenance-default"}, &out); err != nil {
		t.Fatalf("headless START with inherited mode: %v\n%s", err, out.String())
	}
	if !strings.Contains(inherited.String(), reviewConsentSkippedNotice) {
		t.Fatalf("inherited-mode notice = %q", inherited.String())
	}

	reviewEnabledHome(t)
	repo2 := initReviewCLIRepo(t)
	explicit := stubReviewConsole(t, false, "")
	writeDeployCandidate(t, repo2)
	out.Reset()
	if err := RunReviewFacadeStart([]string{"--cwd", repo2, "--lineage", "review-provenance-explicit"}, &out); err != nil {
		t.Fatalf("headless START with explicit mode: %v\n%s", err, out.String())
	}
	if !strings.Contains(explicit.String(), reviewConsentSkippedNotice) || strings.Contains(explicit.String(), "by default") {
		t.Fatalf("explicit-mode notice = %q", explicit.String())
	}
}

func TestConsentQuestionMatchesVersionedFixture(t *testing.T) {
	rows := []struct {
		name     string
		contract string
		fixture  string
		schema   string
	}{
		{"v2.1", ReviewIntegrationContractV2, "v2/fixtures/consent-v3.fixture.json", "v2/schemas/consent-v3.schema.json"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			reviewEnabledHome(t)
			repo := initReviewCLIRepo(t)
			root, err := resolveReviewMutationRoot(context.Background(), repo)
			if err != nil {
				t.Fatal(err)
			}
			stubReviewConsole(t, false, "")
			writeDeployCandidate(t, repo)
			args := boundNegotiatedStartArgs(t, []string{"start", "--contract", row.contract, "--cwd", repo, "--lineage", "review-consent-fixture", "--consent", "relay"})
			out := runConsentRelayStart(t, args)
			if err := decodeConsentQuestion(t, out.Bytes()).Validate(); err != nil {
				t.Fatalf("consent question invalid: %v", err)
			}
			normalized := normalizeConsentFixtureCWD(t, out.Bytes(), root)

			fixturePath := filepath.Join("..", "..", "contracts", "review-integration", filepath.FromSlash(row.fixture))
			if os.Getenv("LSH_CONSENT_FIXTURE_UPDATE") == "1" {
				if err := os.WriteFile(fixturePath, normalized, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			fixture, err := os.ReadFile(fixturePath)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(fixture, normalized) {
				t.Fatalf("consent question drifted from %s:\n--- got\n%s\n--- want\n%s", row.fixture, normalized, fixture)
			}

			schemaBytes, err := os.ReadFile(filepath.Join("..", "..", "contracts", "review-integration", filepath.FromSlash(row.schema)))
			if err != nil {
				t.Fatal(err)
			}
			var schema map[string]any
			if err := json.Unmarshal(schemaBytes, &schema); err != nil {
				t.Fatal(err)
			}
			if schema["$id"] != ReviewIntegrationConsentSchemaIDV3 || schema["additionalProperties"] != false {
				t.Fatalf("schema $id %v additionalProperties %v", schema["$id"], schema["additionalProperties"])
			}
			required := map[string]bool{}
			list, _ := schema["required"].([]any)
			for _, name := range list {
				if key, ok := name.(string); ok {
					required[key] = true
				}
			}
			var document map[string]any
			if err := json.Unmarshal(fixture, &document); err != nil {
				t.Fatal(err)
			}
			for key := range document {
				if !required[key] {
					t.Fatalf("fixture key %q is not required by the schema", key)
				}
			}
			if len(list) != len(document) {
				t.Fatalf("schema requires %d keys, fixture has %d", len(list), len(document))
			}
		})
	}
}

func TestV21ConsentInvocationMustMatchProviderOwnedRequest(t *testing.T) {
	payload, err := os.ReadFile(filepath.Join("..", "..", "contracts", "review-integration", "v2", "fixtures", "consent-v3.fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var question ReviewIntegrationConsentResult
	if err := json.Unmarshal(payload, &question); err != nil {
		t.Fatal(err)
	}
	base := reviewConsentFollowUpBase("/repo", question.TargetIdentity,
		testTargetEvidenceFromInvocation(t, question.Choices[0].Invocation), question.Projection,
		"review-consent-fixture", "", "", "reliability", "", false, false,
		ReviewIntegrationContractV2, "", "", reviewIntendedUntrackedScope{})
	if err := validateReviewConsentInvocations(question, base); err != nil {
		t.Fatalf("fixture invocations rejected: %v", err)
	}

	rows := []struct{ name, replacement string }{
		{"unexpected Claude agent", " --agent claude-code --consent granted"},
		{"unexpected OpenCode agent", " --agent claude-code --consent granted"},
		{"duplicate unexpected agent", " --agent claude-code --agent claude-code --consent granted"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			mutated := question
			mutated.Choices = append([]ReviewIntegrationConsentChoice(nil), question.Choices...)
			mutated.Choices[0].Invocation = strings.Replace(mutated.Choices[0].Invocation, " --consent granted", row.replacement, 1)
			if err := validateReviewConsentInvocations(mutated, base); err == nil {
				t.Fatalf("invocation with %q accepted", row.replacement)
			}
		})
	}
}
