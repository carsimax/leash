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

// reviewSessionScope makes the current process look like it runs inside the
// Claude Code session id: the session hook's ledger exists under HOME and
// TMPDIR is the scratch directory that ledger names. It returns a function
// that switches the process to another session. It must run after the test's
// repository exists, because t.TempDir follows TMPDIR.
func reviewSessionScope(t *testing.T, id string) (switchTo func(id string)) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	enter := func(id, scratchName string) {
		scratch := filepath.Join(root, scratchName)
		if err := os.MkdirAll(scratch, 0o700); err != nil {
			t.Fatal(err)
		}
		ledgerDir := filepath.Join(home, ".lsh", "scratch")
		if err := os.MkdirAll(ledgerDir, 0o700); err != nil {
			t.Fatal(err)
		}
		payload, err := json.Marshal(map[string]any{"session_id": id, "pid": os.Getpid(), "temp_root": root, "scratch_dir": scratch})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ledgerDir, id+".json"), payload, 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("TMPDIR", scratch)
	}
	enter(id, "lshAAAAAA")
	count := 0
	return func(next string) {
		count++
		enter(next, "lshBBBBB"+string(rune('A'+count)))
	}
}

func startRelayArgs(repo, lineage, consent string) []string {
	return []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", lineage, "--consent", consent}
}

// Break: dropping the third line from the console prompt fails the label and
// count assertions; offering it without a session fails the fail-closed case.
func TestConsolePromptOffersSessionAnswerOnlyWithAResolvedSession(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	console := stubReviewConsole(t, true, "1\n")
	writeReviewStartCandidate(t, repo, "internal/app.go", "package internal\n", 0o644)
	var output bytes.Buffer
	if err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "review-session-nosession"}, &output); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(console.String(), "Review and allow this session") || strings.Contains(console.String(), "3)") ||
		!strings.Contains(console.String(), "Choose 1 or 2 [1]: ") {
		t.Fatalf("no session id: the third answer must not be offered:\n%s", console.String())
	}

	repo = initReviewCLIRepo(t)
	console = stubReviewConsole(t, true, "1\n")
	reviewSessionScope(t, "session-one")
	writeReviewStartCandidate(t, repo, "internal/app.go", "package internal\n", 0o644)
	output.Reset()
	if err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "review-session-offer"}, &output); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"1) Review this change", "2) Skip this time", "3) Review and allow this session", "Choose 1, 2, or 3 [1]: "} {
		if !strings.Contains(console.String(), want) {
			t.Fatalf("prompt missing %q:\n%s", want, console.String())
		}
	}
	if choices := reviewConsentChoicePattern.FindAllString(console.String(), -1); len(choices) != 3 {
		t.Fatalf("prompt offers %d numbered choices, want 3:\n%s", len(choices), console.String())
	}
}

// Break: not persisting on "3", persisting without the session scope, or
// latching the clone-wide asked flag all fail here.
func TestConsoleSessionAnswerSkipsTheQuestionForThatSessionOnly(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	console := stubReviewConsole(t, true, "3\n")
	switchSession := reviewSessionScope(t, "session-one")
	writeReviewStartCandidate(t, repo, "internal/app.go", "package internal\n", 0o644)

	var output bytes.Buffer
	if err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "review-session-a"}, &output); err != nil {
		t.Fatalf("session answer start: %v\n%s", err, output.String())
	}
	var started ReviewFacadeStartResult
	decodeStrictReviewJSON(t, output.Bytes(), &started)
	if len(started.SelectedLenses) != 1 {
		t.Fatalf("answer 3 did not review the candidate: %#v", started)
	}
	ctx := context.Background()
	if granted, err := reviewtransaction.RDDSessionPermissionGranted(ctx, repo, "session-one"); err != nil || !granted {
		t.Fatalf("permission not stored: %v, %v", granted, err)
	}
	if granted, _ := reviewtransaction.RDDSessionPermissionGranted(ctx, repo, "session-two"); granted {
		t.Fatal("permission leaked to another session id")
	}
	if asked, err := reviewtransaction.RDDConsentAsked(ctx, repo); err != nil || asked {
		t.Fatalf("answer 3 must not set the clone-wide asked latch: %v, %v", asked, err)
	}

	console.Reset()
	writeReviewStartCandidate(t, repo, "internal/second.go", "package internal\n", 0o644)
	output.Reset()
	if err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "review-session-b"}, &output); err != nil {
		t.Fatal(err)
	}
	decodeStrictReviewJSON(t, output.Bytes(), &started)
	if console.Len() != 0 || len(started.SelectedLenses) != 1 {
		t.Fatalf("same session was asked again (or not reviewed): %q %#v", console.String(), started)
	}

	switchSession("session-two")
	writeReviewStartCandidate(t, repo, "internal/third.go", "package internal\n", 0o644)
	console2 := stubReviewConsole(t, true, "2\n")
	output.Reset()
	if err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "review-session-c"}, &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(console2.String(), "3) Review and allow this session") {
		t.Fatalf("another session must be asked again:\n%s", console2.String())
	}
}

// Break: honoring "3" when it was never offered would persist an unscoped grant.
// A seeded permission is the positive control: it proves the store exists, so
// the final count can only be 1 if the answer wrote nothing.
func TestConsoleAnswerThreeWithoutSessionPersistsNothing(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	console := stubReviewConsole(t, true, "3\n")
	writeReviewStartCandidate(t, repo, "internal/app.go", "package internal\n", 0o644)
	ctx := context.Background()
	if err := reviewtransaction.RecordRDDSessionPermission(ctx, repo, "seeded-session"); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "review-session-unoffered"}, &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(console.String(), "did not recognize") {
		t.Fatalf("unoffered answer not reported:\n%s", console.String())
	}
	if asked, err := reviewtransaction.RDDConsentAsked(ctx, repo); err != nil || asked {
		t.Fatalf("unoffered answer latched the question: %v, %v", asked, err)
	}
	if removed, err := reviewtransaction.RevokeRDDSessionPermissions(ctx, repo); err != nil || removed != 1 {
		t.Fatalf("stored permissions = %d, %v, want only the seeded one", removed, err)
	}
}

// The three-choice fixture must satisfy the published schema, and a fourth or
// foreign third choice must not.
func TestSessionConsentFixtureValidatesAgainstPublishedSchema(t *testing.T) {
	schema := compileWholePublishedReviewSchema(t, "v2", "consent-v3.schema.json")
	payload, err := os.ReadFile(filepath.Join("testdata", "consent-v3-session.fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	validatePublishedReviewSchema(t, schema, payload)
	var document map[string]any
	if err := json.Unmarshal(payload, &document); err != nil {
		t.Fatal(err)
	}
	choices := document["choices"].([]any)
	for name, mutate := range map[string]func() []any{
		"fourth choice": func() []any { return append(append([]any{}, choices...), choices[2]) },
		"foreign third": func() []any {
			third := map[string]any{}
			for k, v := range choices[2].(map[string]any) {
				third[k] = v
			}
			third["answer"] = "granted-always"
			return []any{choices[0], choices[1], third}
		},
	} {
		document["choices"] = mutate()
		mutated, _ := json.Marshal(document)
		var generic any
		_ = json.Unmarshal(mutated, &generic)
		if err := schema.Validate(generic); err == nil {
			t.Fatalf("schema accepted %s", name)
		}
	}
}

// Break: removing the skip-this-time non-persistence (S5) fails the decline case.
func TestSkipThisTimeDoesNotRememberAnythingEvenWithASession(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	stubReviewConsole(t, true, "2\n")
	reviewSessionScope(t, "session-one")
	writeReviewStartCandidate(t, repo, "internal/app.go", "package internal\n", 0o644)
	var output bytes.Buffer
	if err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "review-session-skip"}, &output); err != nil {
		t.Fatal(err)
	}
	var started ReviewFacadeStartResult
	decodeStrictReviewJSON(t, output.Bytes(), &started)
	if started.Consent != ReviewStartConsentDeclinedThisCandidate {
		t.Fatalf("consent = %q", started.Consent)
	}
	if granted, _ := reviewtransaction.RDDSessionPermissionGranted(context.Background(), repo, "session-one"); granted {
		t.Fatal("skip this time persisted a session permission")
	}
}

// Break: omitting the third choice from the envelope, a wrong token, or an
// invocation that is not the provider-owned bytes fails here.
func TestRelayEnvelopeOffersSessionChoiceOnlyWithASessionAndItIsRunnable(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	stubReviewConsole(t, false, "")
	writeReviewStartCandidate(t, repo, "scripts/deploy.sh", "echo deploy\n", 0o644)

	plain := decodeConsentQuestion(t, runConsentRelayStart(t, boundNegotiatedStartArgs(t, startRelayArgs(repo, "review-session-relay-plain", "relay"))).Bytes())
	if len(plain.Choices) != 2 {
		t.Fatalf("no session id: %d choices, want 2", len(plain.Choices))
	}

	reviewSessionScope(t, "session-one")
	question := decodeConsentQuestion(t, runConsentRelayStart(t, boundNegotiatedStartArgs(t, startRelayArgs(repo, "review-session-relay", "relay"))).Bytes())
	if err := question.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(question.Choices) != 3 {
		t.Fatalf("choices = %#v", question.Choices)
	}
	third := question.Choices[2]
	if third.Answer != "granted-session" || third.Label != "Review and allow this session" ||
		question.Choices[0].Answer != "granted" || question.Choices[1].Answer != "declined" ||
		!strings.Contains(third.Effect, "rest of this Claude Code session") ||
		!strings.Contains(third.Invocation, "--consent granted-session") {
		t.Fatalf("third choice = %#v", third)
	}

	started := decodeNegotiatedReviewStart(t, runConsentRelayStart(t, invocationArgs(t, third.Invocation)).Bytes())
	if started.Action != "created" || started.RiskLevel != reviewtransaction.RiskHigh {
		t.Fatalf("granted-session did not start the review: %#v", started)
	}
	if granted, err := reviewtransaction.RDDSessionPermissionGranted(context.Background(), repo, "session-one"); err != nil || !granted {
		t.Fatalf("permission not stored: %v, %v", granted, err)
	}
	if asked, _ := reviewtransaction.RDDConsentAsked(context.Background(), repo); asked {
		t.Fatal("granted-session touched the legacy latch")
	}

	// Read-back: the next candidate no longer produces the question.
	writeReviewStartCandidate(t, repo, "scripts/second.sh", "echo second\n", 0o644)
	next := decodeNegotiatedReviewStart(t, runConsentRelayStart(t, boundNegotiatedStartArgs(t, startRelayArgs(repo, "review-session-relay-next", "relay"))).Bytes())
	if next.Action != "created" || next.LineageID != "review-session-relay-next" {
		t.Fatalf("read-back did not skip the question: %#v", next)
	}
}

// Break: accepting granted-session without a session would remember nothing yet
// pretend to; the refusal must name the cause and leave no state.
func TestRelayGrantedSessionWithoutASessionIsRefused(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	stubReviewConsole(t, false, "")
	writeReviewStartCandidate(t, repo, "scripts/deploy.sh", "echo deploy\n", 0o644)
	var output bytes.Buffer
	err := RunReview(boundNegotiatedStartArgs(t, startRelayArgs(repo, "review-session-nosession-grant", "granted-session")), &output)
	if err == nil || !strings.Contains(err.Error()+output.String(), "no Claude Code session") {
		t.Fatalf("granted-session without a session = %v\n%s", err, output.String())
	}
	// It is a typed preflight refusal, not an unknown operation outcome: nothing
	// started, a retry is safe, and no defect report is written.
	var failure ReviewIntegrationFailure
	decodeStrictReviewJSON(t, output.Bytes(), &failure)
	if failure.Code == "operation_outcome_unknown" || failure.MutationOutcome != "not_started" || !failure.RetrySafe {
		t.Fatalf("refusal = code %q mutation %q retry_safe %v", failure.Code, failure.MutationOutcome, failure.RetrySafe)
	}
	if _, statErr := os.Stat(filepath.Join(repo, ".git", "lsh", "defect-reports")); !os.IsNotExist(statErr) {
		t.Fatalf("the refusal wrote a defect report: %v", statErr)
	}
	if store, storeErr := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, "review-session-nosession-grant"); storeErr == nil {
		if _, loadErr := store.Load(); !os.IsNotExist(loadErr) {
			t.Fatalf("refused answer created authority: %v", loadErr)
		}
	}
}

// Break: a read-back that runs before the mode gate lets a permission outlive
// the kill switch.
func TestModeOffWinsOverAStoredSessionPermission(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	stubReviewConsole(t, false, "")
	reviewSessionScope(t, "session-one")
	writeReviewStartCandidate(t, repo, "scripts/deploy.sh", "echo deploy\n", 0o644)
	var modeOutput bytes.Buffer
	if err := RunReviewMode([]string{"disable", "--scope", "clone", "--cwd", repo, "--json"}, &modeOutput); err != nil {
		t.Fatal(err)
	}
	if err := reviewtransaction.RecordRDDSessionPermission(context.Background(), repo, "session-one"); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	err := RunReview(boundNegotiatedStartArgs(t, startRelayArgs(repo, "review-session-off", "relay")), &output)
	if err == nil || !strings.Contains(output.String(), "review_disabled") {
		t.Fatalf("mode off must refuse the start despite the permission: %v\n%s", err, output.String())
	}
}

// Break: dropping the clear in applyReviewMode leaves the permission behind.
func TestReviewModeDisableClearsSessionPermissions(t *testing.T) {
	for _, scope := range []string{"clone", "global"} {
		t.Run(scope, func(t *testing.T) {
			reviewEnabledHome(t)
			repo := initReviewCLIRepo(t)
			if err := reviewtransaction.RecordRDDSessionPermission(context.Background(), repo, "session-one"); err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			if err := RunReviewMode([]string{"disable", "--scope", scope, "--cwd", repo, "--json"}, &output); err != nil {
				t.Fatal(err)
			}
			if granted, _ := reviewtransaction.RDDSessionPermissionGranted(context.Background(), repo, "session-one"); granted {
				t.Fatal("mode disable left the session permission behind")
			}
		})
	}
}

// Break: status that mutates, mis-reports the session, or revoke that leaves
// state or exits non-zero.
func TestReviewConsentStatusAndRevoke(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	switchSession := reviewSessionScope(t, "session-one")
	ctx := context.Background()
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := RunReviewConsent(args, &out)
		return out.String(), err
	}

	out, err := run("status", "--cwd", repo)
	if err != nil || out != "review session permission: not granted for this session\n" {
		t.Fatalf("status before = %q, %v", out, err)
	}
	if err := reviewtransaction.RecordRDDSessionPermission(ctx, repo, "session-one"); err != nil {
		t.Fatal(err)
	}
	if err := reviewtransaction.RecordRDDSessionPermission(ctx, repo, "session-other"); err != nil {
		t.Fatal(err)
	}
	out, err = run("status", "--cwd", repo)
	if err != nil || out != "review session permission: granted for this session\n" {
		t.Fatalf("status granted = %q, %v", out, err)
	}
	if granted, _ := reviewtransaction.RDDSessionPermissionGranted(ctx, repo, "session-one"); !granted {
		t.Fatal("status mutated the stored permission")
	}
	switchSession("session-third")
	out, _ = run("status", "--cwd", repo)
	if out != "review session permission: not granted for this session\n" {
		t.Fatalf("status for another session = %q", out)
	}

	out, err = run("revoke", "--cwd", repo)
	if err != nil || out != "review session permission: revoked for this repository (2 removed)\n" {
		t.Fatalf("revoke = %q, %v", out, err)
	}
	for _, id := range []string{"session-one", "session-other"} {
		if granted, _ := reviewtransaction.RDDSessionPermissionGranted(ctx, repo, id); granted {
			t.Fatalf("%s survived revoke", id)
		}
	}
	out, err = run("revoke", "--cwd", repo)
	if err != nil || out != "review session permission: nothing to revoke for this repository\n" {
		t.Fatalf("second revoke = %q, %v", out, err)
	}
}

func TestReviewConsentStatusWithoutASessionSaysSo(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	var out bytes.Buffer
	if err := RunReviewConsent([]string{"status", "--cwd", repo}, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "review session permission: unavailable, no Claude Code session could be resolved\n" {
		t.Fatalf("status = %q", out.String())
	}
}

func TestReviewConsentRejectsUnknownUsage(t *testing.T) {
	var out bytes.Buffer
	if err := RunReviewConsent([]string{"bogus"}, &out); err == nil || !strings.Contains(err.Error(), `unknown review consent command "bogus"`) {
		t.Fatalf("unknown subcommand = %v", err)
	}
	out.Reset()
	if err := RunReviewConsent([]string{"--help"}, &out); err != nil ||
		!strings.Contains(out.String(), "Usage: lsh review consent <status|revoke>") {
		t.Fatalf("help = %v %q", err, out.String())
	}
}

// Break: loosening the envelope validation to accept a wrong third token, a
// fourth choice, or a third choice on the historical schema.
func TestConsentEnvelopeValidationIsStrictAboutTheThirdChoice(t *testing.T) {
	payload, err := os.ReadFile(filepath.Join("testdata", "consent-v3-session.fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	load := func() ReviewIntegrationConsentResult {
		var result ReviewIntegrationConsentResult
		if err := json.Unmarshal(payload, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	if err := load().Validate(); err != nil {
		t.Fatalf("session fixture must validate: %v", err)
	}
	for name, mutate := range map[string]func(r *ReviewIntegrationConsentResult){
		"wrong third token":  func(r *ReviewIntegrationConsentResult) { r.Choices[2].Answer = "granted-always" },
		"fourth choice":      func(r *ReviewIntegrationConsentResult) { r.Choices = append(r.Choices, r.Choices[2]) },
		"empty third effect": func(r *ReviewIntegrationConsentResult) { r.Choices[2].Effect = "" },
		"historical schema": func(r *ReviewIntegrationConsentResult) {
			r.Schema, r.Agent = ReviewIntegrationConsentSchemaV2, ""
		},
		"third invocation for another target": func(r *ReviewIntegrationConsentResult) {
			r.Choices[2].Invocation = "lsh review start --target sha256:" + strings.Repeat("0", 64) + " --consent granted-session"
		},
	} {
		result := load()
		mutate(&result)
		if err := result.Validate(); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
}

// Break: dropping the consent command from the review usage text.
func TestReviewHelpMentionsConsentCommand(t *testing.T) {
	var out bytes.Buffer
	if err := RunReview([]string{"--help"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "review consent <status|revoke>") {
		t.Fatalf("review help does not mention the consent command:\n%s", out.String())
	}
}
