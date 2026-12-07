package cli

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// k14BoundSilentStart builds a runtime-bound negotiated START for lineage.
func k14BoundSilentStart(t *testing.T, repo, lineage string, extra ...string) []string {
	t.Helper()
	args := append([]string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--lineage", lineage}, extra...)
	return boundNegotiatedStartArgs(t, args)
}

// k14WriteDeployScript writes the executable deploy candidate.
func k14WriteDeployScript(t *testing.T, repo string) {
	t.Helper()
	writeReviewStartCandidate(t, repo, "scripts/deploy.sh", "echo deploy\n", 0o644)
}

// k14RunSilentStatus runs the runtime-bound negotiated STATUS and strictly
// decodes it.
func k14RunSilentStatus(t *testing.T, repo string) ReviewTargetStatusResult {
	t.Helper()
	var out bytes.Buffer
	if err := RunReview([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--agent", "claude-code", "--next-transition"}, &out); err != nil {
		t.Fatalf("negotiated STATUS: %v\n%s", err, out.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	return status
}

// k14AssertConsentLatches checks the asked latch and the notice latch.
func k14AssertConsentLatches(t *testing.T, repo string, wantAsked bool) {
	t.Helper()
	ctx := context.Background()
	asked, err := reviewtransaction.RDDConsentAsked(ctx, repo)
	if err != nil || asked != wantAsked {
		t.Fatalf("RDDConsentAsked = (%v, %v), want (%v, nil)", asked, err, wantAsked)
	}
	shown, err := reviewConsentNoticeAlreadyShown(ctx, repo)
	if err != nil || shown {
		t.Fatalf("reviewConsentNoticeAlreadyShown = (%v, %v), want (false, nil)", shown, err)
	}
}

func TestNegotiatedStatusSuccessIsByteSilentOnStderr(t *testing.T) {
	reviewModeHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "docs/notes.md", "silent status\n", 0o644)
	stderr := captureReviewProcessStderr(t)

	status := k14RunSilentStatus(t, repo)
	if status.NextTransition == nil || status.Forecast == nil || len(status.Forecast.Steps) == 0 {
		t.Fatalf("STATUS lacks its structural continuation: %#v", status)
	}
	if got := stderr(); got != "" {
		t.Fatalf("negotiated STATUS wrote to stderr: %q", got)
	}
}

func TestNegotiatedStatusStopIsByteSilentOnStderr(t *testing.T) {
	reviewModeHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "docs/notes.md", "disabled stop\n", 0o644)
	_ = RunReviewMode([]string{"disable", "--cwd", repo, "--scope", "global"}, &bytes.Buffer{})
	stderr := captureReviewProcessStderr(t)

	status := k14RunSilentStatus(t, repo)
	if status.NextTransition == nil || status.NextTransition.Kind != reviewNextTransitionStop || status.NextTransition.ReasonCode != "review_disabled" {
		t.Fatalf("disabled STATUS transition = %#v", status.NextTransition)
	}
	if got := stderr(); got != "" {
		t.Fatalf("negotiated stop wrote to stderr: %q", got)
	}
}

func TestNegotiatedStartUndeclaredConsentIsByteSilentOnStderr(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	console := stubReviewConsole(t, false, "")
	k14WriteDeployScript(t, repo)
	stderr := captureReviewProcessStderr(t)

	started := decodeNegotiatedReviewStart(t, runConsentRelayStart(t, k14BoundSilentStart(t, repo, "review-negotiated-silent")).Bytes())
	if started.Action != "created" || len(started.SelectedLenses) != 4 {
		t.Fatalf("undeclared START = %#v", started)
	}
	if console.Len() != 0 {
		t.Fatalf("negotiated START wrote to the consent console: %q", console.String())
	}
	if got := stderr(); got != "" {
		t.Fatalf("negotiated START wrote to stderr: %q", got)
	}
	k14AssertConsentLatches(t, repo, false)
}

func TestNegotiatedStartConsentAnswersStayByteSilentOnStderr(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	console := stubReviewConsole(t, false, "")
	k14WriteDeployScript(t, repo)
	stderr := captureReviewProcessStderr(t)

	question := decodeConsentQuestion(t, runConsentRelayStart(t, k14BoundSilentStart(t, repo, "review-negotiated-consents", "--consent", "relay")).Bytes())
	if question.Action != "consent_required" || !question.Blocking {
		t.Fatalf("relayed question = %#v", question)
	}
	started := decodeNegotiatedReviewStart(t, runConsentRelayStart(t, k14BoundSilentStart(t, repo, "review-negotiated-consents", "--consent", "granted")).Bytes())
	if started.Action != "created" {
		t.Fatalf("granted START = %#v", started)
	}
	if console.Len() != 0 {
		t.Fatalf("consent answers wrote to the console: %q", console.String())
	}
	if got := stderr(); got != "" {
		t.Fatalf("consent answers wrote to stderr: %q", got)
	}
}

func TestNegotiatedLifecycleOperationsAreByteSilentOnStderr(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	var mode bytes.Buffer
	if err := RunReviewMode([]string{"enable", "--scope", "global", "--cwd", repo}, &mode); err != nil {
		t.Fatalf("enable review mode: %v\n%s", err, mode.String())
	}
	stubReviewConsole(t, false, "")
	writeReviewStartCandidate(t, repo, "docs/notes.md", "lifecycle\n", 0o644)
	stderr := captureReviewProcessStderr(t)

	status := negotiatedStartStatusForContract(t, repo, ReviewIntegrationContractV2, "--agent", "claude-code")
	started := executeStartTransition(t, repo, status)
	if started.RiskLevel != reviewtransaction.RiskLow || len(started.SelectedLenses) != 0 ||
		started.State != reviewtransaction.StateApproved || started.Action != "closed" {
		t.Fatalf("low-risk START = %#v", started)
	}

	runReviewCLIGit(t, repo, "add", "--", "docs/notes.md")
	var out bytes.Buffer
	if err := RunReview([]string{"validate", "--contract", ReviewIntegrationContractV2, "--gate", "pre-commit", "--cwd", repo}, &out); err != nil {
		t.Fatalf("negotiated validate: %v\n%s", err, out.String())
	}
	var operation ReviewIntegrationOperationResult
	decodeStrictReviewJSON(t, out.Bytes(), &operation)
	var validated ReviewValidateResult
	decodeStrictReviewJSON(t, operation.Result, &validated)
	if validated.Result != reviewtransaction.GateInvalidated || validated.Allowed || validated.Delivery != reviewtransaction.RDDDeliveryUnmanaged {
		t.Fatalf("validate result = %#v", validated)
	}
	if got := stderr(); got != "" {
		t.Fatalf("negotiated lifecycle wrote to stderr: %q", got)
	}
}

func TestNegotiatedStartUndeclaredInteractiveKeepsConsentCeremony(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	console := stubReviewConsole(t, true, "2\n")
	k14WriteDeployScript(t, repo)

	var out bytes.Buffer
	err := RunReview(k14BoundSilentStart(t, repo, "review-negotiated-interactive"), &out)
	if !errors.Is(err, errReviewDeclinedForCandidate) {
		t.Fatalf("interactive decline = %v\n%s", err, out.String())
	}
	prompt := assertReviewConsentPrompt(t, console.String(), "Review can help detect execution issues in these changes.")
	if !strings.Contains(prompt, "lsh can review this change before you call it done.") {
		t.Fatalf("interactive prompt lacks its headline:\n%s", prompt)
	}
}

func TestNegotiatedStartUndeclaredAskedLatchProceedsSilently(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	console := stubReviewConsole(t, false, "")
	k14WriteDeployScript(t, repo)
	if err := recordReviewConsentAsked(context.Background(), repo); err != nil {
		t.Fatalf("record consent asked: %v", err)
	}

	started := decodeNegotiatedReviewStart(t, runConsentRelayStart(t, k14BoundSilentStart(t, repo, "review-negotiated-asked-latch")).Bytes())
	if started.Action != "created" {
		t.Fatalf("START after the asked latch = %#v", started)
	}
	if console.Len() != 0 {
		t.Fatalf("START after the asked latch wrote to the console: %q", console.String())
	}
	k14AssertConsentLatches(t, repo, true)
}

func TestPlainStartConsentNoticeStaysByteIdentical(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	console := stubReviewConsole(t, false, "")
	k14WriteDeployScript(t, repo)

	var out bytes.Buffer
	if err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "review-plain-notice"}, &out); err != nil {
		t.Fatalf("plain START: %v\n%s", err, out.String())
	}
	if got := console.String(); got != reviewConsentSkippedNotice+"\n" {
		t.Fatalf("plain START notice = %q, want %q", got, reviewConsentSkippedNotice+"\n")
	}
}
