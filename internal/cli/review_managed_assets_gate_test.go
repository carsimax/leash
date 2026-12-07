package cli

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// k19SplitContinuationCommand turns one rendered continuation command into
// argv by undoing its quoting. It never invokes a shell and deliberately does
// not share code with the production renderer.
func k19SplitContinuationCommand(command string) []string {
	var argv []string
	var token strings.Builder
	inToken := false
	var quote byte
	flush := func() {
		if inToken {
			argv = append(argv, token.String())
			token.Reset()
			inToken = false
		}
	}
	for i := 0; i < len(command); i++ {
		c := command[i]
		switch quote {
		case '"':
			if c == '\\' && i+1 < len(command) && command[i+1] == '"' {
				token.WriteByte('"')
				i++
			} else if c == '"' {
				quote = 0
			} else {
				token.WriteByte(c)
			}
			continue
		case '\'':
			if c == '\'' {
				quote = 0
			} else {
				token.WriteByte(c)
			}
			continue
		}
		switch {
		case c == '\\' && i+1 < len(command) && (command[i+1] == '\'' || command[i+1] == '"'):
			token.WriteByte(command[i+1])
			inToken = true
			i++
		case c == '\'' || c == '"':
			quote = c
			inToken = true
		case c == ' ' || c == '\t':
			flush()
		default:
			token.WriteByte(c)
			inToken = true
		}
	}
	flush()
	return argv
}

func k19RequireNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func k19RequireErrorContaining(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("delivery error = %v, want %s", err, want)
	}
}

// k19FreshManagedAssetHome points HOME and USERPROFILE at a new empty dir.
func k19FreshManagedAssetHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

// k19TestContinuationCommand is the sync continuation this test binary must
// advertise for agent; an empty agent yields the agentless form.
func k19TestContinuationCommand(t *testing.T, agent string) string {
	t.Helper()
	executable, err := os.Executable()
	k19RequireNoError(t, err)
	command := managedAssetsExecutableToken(executable) + " sync"
	if agent != "" {
		command += " --agent " + agent
	}
	return command
}

func k19ManagedAssetRefusalText(t *testing.T) string {
	t.Helper()
	digest, err := managedAssetDigest()
	k19RequireNoError(t, err)
	return managedAssetProvenanceRefusal + " (recorded digest sha256:stale, this binary embeds " + digest + ")"
}

// k19SelectorlessStatus runs negotiated STATUS without a lineage selector.
func k19SelectorlessStatus(t *testing.T, repo, step string) (ReviewTargetStatusResult, []byte) {
	t.Helper()
	var out bytes.Buffer
	if err := RunReview([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--agent", "claude-code", "--next-transition"}, &out); err != nil {
		t.Fatalf("%s STATUS: %v\n%s", step, err, out.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	return status, out.Bytes()
}

func k19ValidateStatusV9(t *testing.T, payload []byte) {
	t.Helper()
	validatePublishedReviewSchema(t, compileWholeNativeStatusSchema(t, "status-v9.schema.json"), payload)
}

// k19SwapExecutableIdentity replaces the executable resolver and argv zero
// for the rest of the test, restoring both at cleanup.
func k19SwapExecutableIdentity(t *testing.T, resolve func() (string, error), argvZero string) {
	t.Helper()
	savedResolver := reviewManagedAssetsExecutablePath
	savedArgs := os.Args
	t.Cleanup(func() {
		reviewManagedAssetsExecutablePath = savedResolver
		os.Args = savedArgs
	})
	reviewManagedAssetsExecutablePath = resolve
	os.Args = append([]string{argvZero}, savedArgs[1:]...)
}

// k19ExpectedExecutableToken quotes path the way a POSIX shell needs it,
// independently of the production renderer.
func k19ExpectedExecutableToken(path string) string {
	bare := path != ""
	for i := 0; i < len(path) && bare; i++ {
		c := path[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case strings.IndexByte("/._+=@:,-", c) >= 0:
		default:
			bare = false
		}
	}
	if bare {
		return path
	}
	return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
}

func k19WriteNewCandidate(t *testing.T, repo, path string) {
	t.Helper()
	writeReviewStartCandidate(t, repo, path, "# Candidate\n", 0o644)
}

func TestManagedReviewerAssetProvenanceRefusesOnlyRecordedSkew(t *testing.T) {
	digest, err := managedAssetDigest()
	k19RequireNoError(t, err)

	accepted := map[string]func(t *testing.T, home string){
		"no state file at all": func(*testing.T, string) {},
		"state without a recorded digest": func(t *testing.T, home string) {
			k19RequireNoError(t, state.Write(home, state.InstallState{InstalledAgents: []string{"claude-code"}}))
		},
		"digest matching this binary's assets": func(t *testing.T, home string) {
			k19RequireNoError(t, state.Write(home, state.InstallState{ManagedAssetDigest: digest}))
		},
	}
	for name, persist := range accepted {
		t.Run(name, func(t *testing.T) {
			home := k19FreshManagedAssetHome(t)
			persist(t, home)
			if err := authorizeManagedReviewerAssets(); err != nil {
				t.Fatalf("authorize = %v, want no refusal", err)
			}
		})
	}

	t.Run("recorded digest that disagrees", func(t *testing.T) {
		home := k19FreshManagedAssetHome(t)
		staleManagedReviewerAssets(t, home)
		k19RequireErrorContaining(t, authorizeManagedReviewerAssets(), managedAssetProvenanceRefusal)
	})
}

func TestPlainReviewVerbsRenderManagedAssetsContinuation(t *testing.T) {
	t.Run("abandon", func(t *testing.T) {
		home := reviewEnabledHome(t)
		repo := initReviewCLIRepo(t)
		staleManagedReviewerAssets(t, home)

		var out bytes.Buffer
		err := RunReviewAbandon([]string{
			"--cwd", repo, "--lineage", "lineage", "--expected-revision", "revision",
			"--reason", "reason", "--actor", "actor", "--maintainer-authorization", "authorization",
		}, &out)
		if err == nil {
			t.Fatalf("stale managed assets abandon succeeded: %s", out.String())
		}
		command := managedAssetsContinuation("", nil).Command
		text := err.Error()
		for _, want := range []string{managedAssetProvenanceRefusal, "recorded digest sha256:stale", "this binary embeds ", "continue with: " + command} {
			if !strings.Contains(text, want) {
				t.Fatalf("abandon refusal = %q, want it to contain %q", text, want)
			}
		}
		var typed *reviewIntegrationPreflightError
		if !errors.As(err, &typed) || typed.continuation == nil || typed.continuation.Command != command {
			t.Fatalf("abandon refusal lost the typed continuation: %T %v", err, err)
		}
		if out.Len() != 0 {
			t.Fatalf("refused abandon wrote output: %s", out.String())
		}
	})
}

func TestPlainReviewContinuationLeavesOtherErrorsUnchanged(t *testing.T) {
	for _, err := range []error{
		nil,
		errors.New("plain failure"),
		reviewPreflightRefusal(reviewPreflightManagedAssetsReason, errors.New("typed without continuation")),
	} {
		if got := withPlainReviewContinuation(err); got != err {
			t.Fatalf("withPlainReviewContinuation(%v) = %v, want the same error", err, got)
		}
	}
}

func TestNegotiatedReviewStartClassifiesStaleManagedAssetsBeforeAuthority(t *testing.T) {
	home := reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	k19WriteNewCandidate(t, repo, "docs/stale-assets.md")
	staleManagedReviewerAssets(t, home)

	var out bytes.Buffer
	args := boundNegotiatedStartArgs(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--agent", "claude-code", "--consent", "granted"})
	if err := RunReview(args, &out); err == nil {
		t.Fatalf("stale managed assets START succeeded: %s", out.String())
	}
	failure := decodeReviewIntegrationFailure(t, out.Bytes())
	if failure.Operation != "review.start" || failure.Phase != "preflight" || failure.Code != "managed_assets_outdated" ||
		failure.MutationOutcome != ReviewMutationNotStarted || failure.NextAction != "stop" {
		t.Fatalf("stale managed assets failure = %+v", failure)
	}
	if want := k19ManagedAssetRefusalText(t); failure.Cause != want {
		t.Fatalf("stale managed assets cause = %q, want %q", failure.Cause, want)
	}
	cont := failure.Continuation
	if cont == nil || cont.Operation != "sync" || cont.Command != k19TestContinuationCommand(t, "claude-code") ||
		cont.Agent != "claude-code" || !reflect.DeepEqual(cont.StaleAssets, []string{"sha256:stale"}) {
		t.Fatalf("stale managed assets continuation = %+v", cont)
	}
	if err := failure.Validate(); err != nil {
		t.Fatalf("stale managed assets failure does not satisfy its published contract: %v", err)
	}

	multiline := failure
	forged := *failure.Continuation
	forged.Command = "'/tmp/gentle\nai' sync --agent claude-code"
	multiline.Continuation = &forged
	if multiline.Validate() == nil {
		t.Fatal("FAILURE accepted a multiline managed-assets continuation command")
	}
}

func TestCaptureResultClassifiesStaleManagedAssetsAsTypedRefusal(t *testing.T) {
	home := reviewEnabledHome(t)
	repo, started, _, record := newArtifactReview(t, false)
	lens := record.State.SelectedLenses[0]
	input := filepath.Join(t.TempDir(), "result.json")
	if err := os.WriteFile(input, admittedReviewerPayloadForTest(t, repo, record, lens, 0), 0o600); err != nil {
		t.Fatal(err)
	}
	store, before, err := discoverCompactFacadeReview(t.Context(), repo, started.LineageID, false)
	k19RequireNoError(t, err)
	staleManagedReviewerAssets(t, home)

	var out bytes.Buffer
	runErr := RunReview([]string{
		"capture-result", "--cwd", repo, "--lineage", started.LineageID,
		"--target", record.State.InitialSnapshot.Identity, "--lens", lens, "--order", "0", "--input", input,
	}, &out)
	envelope := decodeCaptureRefusalEnvelope(t, runErr, out.Bytes())
	if envelope.Operation != "review.capture-result" || envelope.Phase != "preflight" || envelope.Code != "managed_assets_outdated" ||
		envelope.MutationOutcome != ReviewMutationNotStarted || envelope.NextAction != "stop" || envelope.LineageID != started.LineageID {
		t.Fatalf("stale managed assets capture envelope = %+v", envelope)
	}
	if !strings.HasPrefix(envelope.Cause, managedAssetProvenanceRefusal) {
		t.Fatalf("stale managed assets cause = %q, want prefix %q", envelope.Cause, managedAssetProvenanceRefusal)
	}
	cont := envelope.Continuation
	if cont == nil || cont.Operation != "sync" || cont.Command != k19TestContinuationCommand(t, "") ||
		cont.Agent != "" || !reflect.DeepEqual(cont.StaleAssets, []string{"sha256:stale"}) {
		t.Fatalf("stale managed assets capture continuation = %+v", cont)
	}
	validatePublishedReviewSchema(t, compileWholePublishedReviewSchema(t, "v2", "failure.schema.json"), out.Bytes())
	assertReviewAuthorityUnchanged(t, repo, started.LineageID, store, before)
}

func TestManagedAssetsGateRefusalIsTypedForEveryCaller(t *testing.T) {
	home := k19FreshManagedAssetHome(t)
	staleManagedReviewerAssets(t, home)

	err := authorizeManagedReviewerAssets()
	var typed *reviewIntegrationPreflightError
	if !errors.As(err, &typed) {
		t.Fatalf("managed-asset gate error = %T %v, want a typed preflight refusal", err, err)
	}
	if want := k19ManagedAssetRefusalText(t); err.Error() != want {
		t.Fatalf("managed-asset gate text = %q, want %q", err.Error(), want)
	}
	failure := newReviewIntegrationFailure("review.repair", []string{"--contract", ReviewIntegrationContractV2}, err)
	if failure.Code != "managed_assets_outdated" || failure.Phase != "preflight" ||
		failure.MutationOutcome != ReviewMutationNotStarted || failure.Continuation == nil {
		t.Fatalf("managed-asset gate failure = %+v", failure)
	}
	if err := failure.Validate(); err != nil {
		t.Fatalf("managed-asset gate failure does not satisfy its contract: %v", err)
	}
}

func TestManagedAssetsNarrationMatchesTheAgentlessContinuation(t *testing.T) {
	statement := reviewStopReasonNarration["managed_assets_outdated"]
	for _, want := range []string{
		"`lsh sync`",
		"`lsh sync --agent " + reviewUndeclaredRuntimeIdentitySlot + "`",
		"the one the last sync recorded and the one this binary carries",
		"still differ after a sync that completed successfully (a failed or partial sync",
	} {
		if !strings.Contains(statement, want) {
			t.Errorf("managed_assets_outdated narration lacks %q: %s", want, statement)
		}
	}
	if strings.HasPrefix(statement, "Run `lsh sync --agent") || strings.Contains(statement, "stops before it starts") {
		t.Errorf("managed_assets_outdated narration still reads as a START-only refusal: %s", statement)
	}
}

func TestCollectCaptureManagedAssetsRefusalPublishesOnlyUnderV2(t *testing.T) {
	home := k19FreshManagedAssetHome(t)
	staleManagedReviewerAssets(t, home)

	rows := 0
	for _, row := range reviewIntegrationOperationRegistry {
		if !row.CollectCapture {
			continue
		}
		rows++
		t.Run(row.Command, func(t *testing.T) {
			failure := newReviewIntegrationFailure(row.Operation, nil, authorizeManagedReviewerAssets())
			if failure.Contract != ReviewIntegrationContractV2 || failure.Code != "managed_assets_outdated" || failure.Continuation == nil {
				t.Fatalf("classified collect capture failure = %+v, want the v2 envelope carrying the continuation", failure)
			}
			k19RequireNoError(t, failure.Validate())
			var emitted bytes.Buffer
			k19RequireNoError(t, emitReviewIntegrationFailure(&emitted, failure))
			decoded := decodeReviewIntegrationFailure(t, emitted.Bytes())
			if decoded.Contract != ReviewIntegrationContractV2 || decoded.Continuation == nil {
				t.Fatalf("emitted collect capture failure = %+v", decoded)
			}
		})
	}
	if rows == 0 {
		t.Fatal("no CollectCapture rows in reviewIntegrationOperationRegistry; the extraction is stale")
	}
}

func TestNegotiatedReviewStartWithCurrentManagedAssetsStillStarts(t *testing.T) {
	home := reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	k19WriteNewCandidate(t, repo, "docs/current-assets.md")
	k19ConvergeManagedReviewerAssets(t, home)

	var out bytes.Buffer
	args := boundNegotiatedStartArgs(t, []string{"start", "--contract", ReviewIntegrationContractV2, "--cwd", repo, "--agent", "claude-code", "--consent", "granted"})
	if err := RunReview(args, &out); err != nil {
		t.Fatalf("current managed assets START refused: %v\n%s", err, out.String())
	}
	started := decodeNegotiatedReviewStart(t, out.Bytes())
	if err := started.Validate(); err != nil || started.LineageID == "" {
		t.Fatalf("current managed assets START = %+v, validate = %v", started, err)
	}
}

func TestNegotiatedStatusReportsManagedAssetsOutdatedBeforeOfferingStart(t *testing.T) {
	home := reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	k19WriteNewCandidate(t, repo, "docs/status-stale-assets.md")
	staleManagedReviewerAssets(t, home)

	stale, payload := k19SelectorlessStatus(t, repo, "stale")
	next := stale.NextTransition
	if stale.Applicability != reviewtransaction.TargetApplicabilityUnrelated || next == nil ||
		next.Kind != reviewNextTransitionStop || next.ReasonCode != "managed_assets_outdated" || next.Execute != nil {
		t.Fatalf("stale managed assets STATUS transition = %+v (%+v)", next, stale)
	}
	cont := next.Continuation
	if cont == nil || cont.Operation != "sync" || cont.Command != k19TestContinuationCommand(t, "claude-code") ||
		cont.Agent != "claude-code" || !reflect.DeepEqual(cont.StaleAssets, []string{"sha256:stale"}) {
		t.Fatalf("stale managed assets STATUS continuation = %+v", cont)
	}
	k19ValidateStatusV9(t, payload)

	k19ConvergeManagedReviewerAssets(t, home)
	converged, _ := k19SelectorlessStatus(t, repo, "converged")
	next = converged.NextTransition
	if next == nil || next.Kind != reviewNextTransitionExecute || next.ReasonCode != "fresh_target_ready" ||
		next.Execute == nil || next.Execute.Operation != "review.start" {
		t.Fatalf("converged managed assets STATUS transition = %+v", next)
	}
}

func TestNegotiatedBoundStatusResumesSameCaptureAfterManagedAssetsConverge(t *testing.T) {
	t.Run("reviewer", func(t *testing.T) {
		home := reviewEnabledHome(t)
		repo, _, _, record := newArtifactReview(t, false)
		lineage := record.State.LineageID
		store, before, err := discoverCompactFacadeReview(t.Context(), repo, lineage, false)
		k19RequireNoError(t, err)

		boundStatus := func(step string) ReviewTargetStatusResult {
			t.Helper()
			var out bytes.Buffer
			if err := RunReview([]string{"status", "--cwd", repo, "--lineage", lineage, "--contract", ReviewIntegrationContractV2, "--agent", "claude-code", "--next-transition"}, &out); err != nil {
				t.Fatalf("%s bound STATUS: %v\n%s", step, err, out.String())
			}
			var status ReviewTargetStatusResult
			decodeStrictReviewJSON(t, out.Bytes(), &status)
			k19RequireNoError(t, status.Validate())
			k19ValidateStatusV9(t, out.Bytes())
			return status
		}

		initial := boundStatus("initial")
		if initial.NextTransition == nil || initial.NextTransition.Collect == nil || len(initial.NextTransition.Collect.Inputs) == 0 {
			t.Fatalf("initial STATUS did not offer a capture: %+v", initial.NextTransition)
		}
		if initial.NextTransition.Collect.Inputs[0].ArtifactSubject == nil {
			t.Fatalf("initial STATUS did not offer a provider-bound capture: %+v", initial.NextTransition.Collect.Inputs[0])
		}

		staleManagedReviewerAssets(t, home)
		stale := boundStatus("stale")
		next := stale.NextTransition
		if next == nil || next.Kind != reviewNextTransitionStop || next.ReasonCode != "managed_assets_outdated" ||
			next.Execute != nil || next.Collect != nil || next.CorrectionRequest != nil || next.UnachievableLensSlots != nil {
			t.Fatalf("stale bound STATUS must offer only stop/managed_assets_outdated: %+v", next)
		}
		cont := next.Continuation
		if cont == nil || cont.Operation != "sync" || cont.Agent != "claude-code" ||
			cont.Command != k19TestContinuationCommand(t, "claude-code") || !reflect.DeepEqual(cont.StaleAssets, []string{"sha256:stale"}) {
			t.Fatalf("stale bound STATUS continuation = %+v", cont)
		}
		if !reflect.DeepEqual(stale.Authority, initial.Authority) || stale.TargetIdentity != initial.TargetIdentity {
			t.Fatal("stale STATUS changed authority or target")
		}
		assertReviewAuthorityUnchanged(t, repo, lineage, store, before)

		argv := k19SplitContinuationCommand(cont.Command)
		sync := exec.CommandContext(t.Context(), argv[0], argv[1:]...)
		sync.Env = append(os.Environ(), "LSH_TEST_CLI_STANDIN=1")
		if output, err := sync.CombinedOutput(); err != nil {
			t.Fatalf("advertised sync failed: %v\n%s", err, output)
		}

		converged := boundStatus("converged")
		if !reflect.DeepEqual(converged.NextTransition, initial.NextTransition) ||
			!reflect.DeepEqual(converged.Authority, initial.Authority) || converged.TargetIdentity != initial.TargetIdentity {
			t.Fatal("converged STATUS did not resume the identical authority and capture slot")
		}
		assertReviewAuthorityUnchanged(t, repo, lineage, store, before)
	})
}

func TestManagedAssetsStopTransitionCarriesExactlyOneSignal(t *testing.T) {
	home := reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	k19WriteNewCandidate(t, repo, "docs/dual-signal.md")
	staleManagedReviewerAssets(t, home)

	stale, _ := k19SelectorlessStatus(t, repo, "stale")
	if stale.NextTransition == nil || stale.NextTransition.Kind != reviewNextTransitionStop ||
		stale.NextTransition.ReasonCode != "managed_assets_outdated" || stale.NextTransition.Continuation == nil {
		t.Fatalf("baseline stale managed assets STATUS = %+v", stale.NextTransition)
	}
	if err := stale.Validate(); err != nil {
		t.Fatalf("baseline stale managed assets STATUS should validate: %v", err)
	}

	// Each variant mutates its own copies of the result, transition and
	// continuation so the baseline stays intact.
	variant := func(edit func(*ReviewNextTransition)) ReviewTargetStatusResult {
		result := stale
		transition := *stale.NextTransition
		if transition.Continuation != nil {
			cont := *transition.Continuation
			transition.Continuation = &cont
		}
		edit(&transition)
		result.NextTransition = &transition
		return result
	}
	multiline := variant(func(next *ReviewNextTransition) {
		next.Continuation.Command = "'/tmp/gentle\rai' sync --agent claude-code"
	})
	if multiline.Validate() == nil {
		t.Fatal("STATUS accepted a multiline managed-assets continuation command")
	}
	bare := variant(func(next *ReviewNextTransition) { next.Continuation = nil })
	if bare.Validate() == nil {
		t.Fatal("STATUS accepted a managed_assets_outdated stop with no sync continuation")
	}

	k19ConvergeManagedReviewerAssets(t, home)
	converged, _ := k19SelectorlessStatus(t, repo, "converged")
	if converged.NextTransition == nil || converged.NextTransition.Kind != reviewNextTransitionExecute {
		t.Fatalf("converged managed assets STATUS = %+v", converged.NextTransition)
	}
	attached := converged
	transition := *converged.NextTransition
	transition.Continuation = &ReviewStopContinuation{Operation: "sync", Command: "lsh sync --agent claude-code", Agent: "claude-code"}
	attached.NextTransition = &transition
	if attached.Validate() == nil {
		t.Fatal("STATUS accepted a sync continuation attached to an executable START transition")
	}
}

func TestManagedAssetsContinuationUsesInvokingExecutable(t *testing.T) {
	invoking, err := os.Executable()
	if err != nil {
		t.Skipf("invoking executable unresolvable: %v", err)
	}

	type renderRow struct {
		path string
		err  error
		want string
	}
	renders := map[string]renderRow{
		"posix path with shell expansion uses single quotes":  {"/opt/$HOME/lsh", nil, "'/opt/$HOME/lsh' sync --agent claude-code"},
		"posix path with an embedded single quote escapes it": {"/opt/o'brien/lsh", nil, `'/opt/o'\''brien/lsh' sync --agent claude-code`},
		"posix path over the safe bare class stays bare":      {"/opt/lsh/bin/lsh", nil, "/opt/lsh/bin/lsh sync --agent claude-code"},
		"unresolvable executable keeps the bare fallback":     {"", errors.New("unresolvable"), "lsh sync --agent claude-code"},
	}
	for name, row := range renders {
		t.Run(name, func(t *testing.T) {
			k19SwapExecutableIdentity(t, func() (string, error) { return row.path, row.err }, "lsh")
			command := managedAssetsContinuation("claude-code", []string{"sha256:stale"}).Command
			if command != row.want {
				t.Fatalf("continuation command = %q, want %q", command, row.want)
			}
			if !validManagedAssetsContinuationCommand(command) {
				t.Fatalf("continuation command %q does not satisfy the published pattern", command)
			}
		})
	}
	if validManagedAssetsContinuationCommand("/opt/$HOME/lsh sync --agent pi") {
		t.Fatal("published pattern accepted a shell-significant bare executable token")
	}

	for _, row := range []struct{ name, path string }{
		{"posix safe path", "/opt/lsh/bin/lsh"},
		{"posix path with expansion", "/opt/$HOME/lsh"},
		{"posix path with apostrophe", "/opt/o'brien/lsh"},
		{"posix path with backslashes", `/opt/we ird\x\lsh`},
	} {
		t.Run("round-trip "+row.name, func(t *testing.T) {
			token := managedAssetsExecutableToken(row.path)
			argv := k19SplitContinuationCommand(token + " sync --agent claude-code")
			if want := []string{row.path, "sync", "--agent", "claude-code"}; !reflect.DeepEqual(argv, want) {
				t.Fatalf("round-trip of %q rendered %q split to argv %q, want the original path plus the sync dispatch", row.path, token, argv)
			}
		})
	}

	home := reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	k19WriteNewCandidate(t, repo, "docs/invoking-executable.md")
	staleManagedReviewerAssets(t, home)

	stale, payload := k19SelectorlessStatus(t, repo, "stale")
	if stale.NextTransition == nil || stale.NextTransition.Continuation == nil {
		t.Fatalf("stale managed assets STATUS transition = %+v", stale.NextTransition)
	}
	command := stale.NextTransition.Continuation.Command
	if want := k19ExpectedExecutableToken(invoking) + " sync --agent claude-code"; command != want {
		t.Fatalf("STATUS continuation command = %q, want %q (rooted at the invoking executable %q)", command, want, invoking)
	}
	k19ValidateStatusV9(t, payload)
	if argv := k19SplitContinuationCommand(command); !reflect.DeepEqual(argv, []string{invoking, "sync", "--agent", "claude-code"}) {
		t.Fatalf("continuation command %q split to argv %q, want the invoking executable %q plus the sync dispatch", command, argv, invoking)
	}

	shell := exec.CommandContext(t.Context(), "sh", "-c", command)
	shell.Env = append(os.Environ(), "LSH_TEST_CLI_STANDIN=1")
	if output, err := shell.CombinedOutput(); err != nil {
		t.Fatalf("executing the advertised continuation %q failed: %v\n%s", command, err, output)
	}

	after, _ := k19SelectorlessStatus(t, repo, "post-continuation")
	if after.NextTransition == nil || after.NextTransition.Kind != reviewNextTransitionExecute || after.NextTransition.ReasonCode != "fresh_target_ready" {
		t.Fatalf("post-continuation STATUS transition = %+v, want execute/fresh_target_ready", after.NextTransition)
	}
}

func TestManagedAssetsContinuationRejectsUnsafeExecutableIdentities(t *testing.T) {
	dir := t.TempDir()
	abs := filepath.Join(dir, "lsh")
	unavailable := errors.New("executable unavailable")
	anchored := managedAssetsExecutableToken(abs) + " sync --agent claude-code"
	const fallback = "lsh sync --agent claude-code"

	for _, row := range []struct {
		name, executable string
		err              error
		argvZero, want   string
	}{
		{"resolver failure accepts absolute argv zero", "", unavailable, abs, anchored},
		{"multiline resolver falls through to absolute argv zero", filepath.Join(dir, "gentle\nai"), nil, abs, anchored},
		{"multiline argv zero falls through to canonical fallback", "", unavailable, filepath.Join(dir, "gentle\rai"), fallback},
		{"relative argv zero falls through to canonical fallback", "", unavailable, "lsh", fallback},
	} {
		t.Run(row.name, func(t *testing.T) {
			k19SwapExecutableIdentity(t, func() (string, error) { return row.executable, row.err }, row.argvZero)
			command := managedAssetsContinuation("claude-code", nil).Command
			if strings.ContainsAny(command, "\r\n") || command != row.want {
				t.Fatalf("continuation command = %q, want %q", command, row.want)
			}
		})
	}
}

func TestManagedAssetsPreflightDoesNotClassifyUnrelatedRuntimeRefusal(t *testing.T) {
	failure := newReviewIntegrationFailure("review.start", nil, errors.New("unrelated runtime refusal"))
	if failure.Code != "operation_outcome_unknown" || failure.Phase != "native_running" ||
		failure.MutationOutcome != ReviewMutationUnknown || failure.NextAction != "review.status" ||
		!strings.Contains(failure.Cause, "unrelated runtime refusal") {
		t.Fatalf("unrelated runtime failure = %+v", failure)
	}
}

func TestManagedAssetDigestIsStableAndAssetBound(t *testing.T) {
	first, err := managedAssetDigest()
	k19RequireNoError(t, err)
	second, err := managedAssetDigest()
	k19RequireNoError(t, err)
	if first == "" || first != second {
		t.Fatalf("digest is not stable: %q then %q", first, second)
	}
	build, err := reviewCapabilitiesBuildIdentity(AppVersion)
	k19RequireNoError(t, err)
	if build.ID == first {
		t.Fatal("digest equals the build identity, so it still carries build metadata")
	}
}
