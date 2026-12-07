package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const (
	k19PreflightMarker     = "For read-only maintainer inspection, run "
	k19RejectedActionLead  = "the targeted validator rejected the correction; the lineage is stopped. "
	k19RejectedClosureNext = "Compare a successor-only disposition selector's successor_lineage_id and successor_expected_revision to this closure's lineage_id and store_revision. Only on an exact match, consult `lsh review repair --help`. Preflight neither authorizes nor performs release."
	k19RecipeMarker        = "--authorization is exactly eight LF-separated lines with no trailing newline:\n\n"
	k19ReleaseActor        = "operator"
	k19ReleaseReason       = "release rejected review"
)

// k19PrintedPreflight splits text at the printed read-only preflight: the
// CommonMark code span after the marker is the command, the text after its
// closing delimiter and ". " is the guidance.
func k19PrintedPreflight(t *testing.T, text string, backtickPath bool) (command, guidance string) {
	t.Helper()
	start := strings.Index(text, k19PreflightMarker)
	ok := start >= 0
	var delimiter string
	if ok {
		rest := text[start+len(k19PreflightMarker):]
		delimiter = rest[:len(rest)-len(strings.TrimLeft(rest, "`"))]
		body := rest[len(delimiter):]
		end := -1
		if delimiter != "" {
			end = strings.Index(body, delimiter+". ")
		}
		ok = end >= 0
		if ok {
			command = body[:end]
			guidance = body[end+len(delimiter)+2:]
		}
	}
	ok = ok && delimiter != "" && !strings.Contains(command, delimiter)
	if ok && !strings.Contains(command, "`") {
		ok = delimiter == "`"
	}
	if ok && backtickPath {
		ok = len(delimiter) > 4
	}
	if !ok {
		t.Fatalf("preflight has an ambiguous CommonMark delimiter: %q", text)
	}
	return command, guidance
}

// k19ReplaceFlagValue returns a copy of args with the value after flag set.
func k19ReplaceFlagValue(args []string, flag, value string) []string {
	out := slices.Clone(args)
	if i := slices.Index(out, flag); i >= 0 && i+1 < len(out) {
		out[i+1] = value
	}
	return out
}

func TestRejectedValidatorDispositionCompiledCLI(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the CLI in disposable state")
	}
	t.Run("ordinary path", func(t *testing.T) {
		k19RejectedValidatorRelease(t, false)
	})
	t.Run("path with Markdown delimiters", func(t *testing.T) {
		if _, err := os.Stat("/bin/sh"); err != nil {
			t.Skip("requires /bin/sh")
		}
		hostile := filepath.Join(t.TempDir(), "repo`. west $literal ```` tail")
		if err := os.MkdirAll(hostile, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Setenv("TMPDIR", hostile)
		t.Run("verbatim shell preflight", func(t *testing.T) {
			k19RejectedValidatorRelease(t, true)
		})
	})
}

func k19RejectedValidatorRelease(t *testing.T, backtickPath bool) {
	const v2 = ReviewIntegrationContractV2

	// 1. A provider-ready correction whose targeted validator rejects it.
	reviewEnabledHome(t)
	repo, lineage, request := providerCorrectionReadyWithoutVerificationEvidence(t)
	store, err := reviewtransaction.CompactAuthoritativeStore(t.Context(), repo, lineage)
	if err != nil {
		t.Fatal(err)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	validation, err := canonicalProviderRoleResult(facadeValidationResult{
		TargetedValidationRequestHash: request.RequestHash,
		CorrectionTargetIdentity:      request.CorrectionTargetIdentity,
		OriginalCriteria:              facadeValidationCheck{Passed: true, Evidence: []string{"original correction criteria pass"}},
		CorrectionRegression: facadeValidationCheck{
			Evidence: []string{"named notification regression"},
			Regressions: []reviewtransaction.Regression{{
				ID:        "successful-off-notification-suppressed",
				Location:  "tracked.txt:1",
				Claim:     "successful OFF notification is suppressed",
				ProofRefs: []string{"corrected candidate inspection"},
			}},
		},
		FollowUps: []reviewtransaction.FollowUp{},
	})
	if err != nil {
		t.Fatal(err)
	}
	stubClaudeProviderResult(t, validation)
	capture := func() []byte {
		t.Helper()
		var out bytes.Buffer
		if err := RunReview([]string{
			"capture-validation", "--cwd", repo, "--lineage", lineage,
			"--target", request.CorrectionTargetIdentity,
			"--expected-revision", record.State.CapturePhaseRevision,
			"--request-hash", request.RequestHash,
			"--agent", "claude-code", "--execute=true",
		}, &out); err != nil {
			t.Fatalf("capture-validation: %v\n%s", err, out.String())
		}
		return out.Bytes()
	}

	// 2. The compiled CLI and its runners.
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "lsh")
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	build := exec.CommandContext(ctx, "go", "build", "-modcacherw", "-buildvcs=false", "-o", binary, "./cmd/lsh")
	build.Dir = root
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}
	cli := func(code int, args ...string) ([]byte, []byte) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		command := exec.CommandContext(ctx, binary, append([]string{"review"}, args...)...)
		command.Dir = repo
		command.Stdout = &stdout
		command.Stderr = &stderr
		runErr := command.Run()
		exit := -1
		var exitErr *exec.ExitError
		switch {
		case runErr == nil:
			exit = 0
		case errors.As(runErr, &exitErr):
			exit = exitErr.ExitCode()
		}
		if exit != code || (code == 0 && stderr.Len() != 0) {
			t.Fatalf("CLI wanted exit %d, err=%v\nstdout=%s\nstderr=%s", code, runErr, stdout.String(), stderr.String())
		}
		return stdout.Bytes(), stderr.Bytes()
	}
	cliRead := func(dst any, args ...string) []byte {
		t.Helper()
		stdout, _ := cli(0, args...)
		decodeStrictReviewJSON(t, stdout, dst)
		return stdout
	}

	// 3. The rejected closure, and its exact replay.
	closureJSON := capture()
	var closure reviewLastEventClosureResult
	decodeStrictReviewJSON(t, closureJSON, &closure)
	validatePublishedReviewSchema(t, compileWholePublishedReviewSchema(t, "v2", "last-event-closure.schema.json"), closureJSON)
	if closure.State != reviewtransaction.StateEscalated || closure.LineageID != lineage || closure.Escalation == nil ||
		closure.Escalation.Cause != "targeted_validator_rejected" || closure.TargetedValidatorEvidence == nil ||
		closure.TargetedValidatorEvidence.CorrectionRegression.Passed || closure.StatusContinuation != nil || closure.Acknowledgement != nil {
		t.Fatalf("expected a non-actionable, canonical rejected closure: %s", closureJSON)
	}
	before, err := os.ReadFile(store.StatePath())
	if err != nil {
		t.Fatal(err)
	}
	if replay := capture(); !bytes.Equal(replay, closureJSON) {
		t.Fatalf("exact capture replay changed closure:\nfresh=%s\nreplay=%s", closureJSON, replay)
	}

	// 4. Bound STATUS stops on the exact closure authority.
	statusArgs := []string{"status", "--cwd", repo, "--lineage", lineage, "--contract", v2, "--next-transition"}
	var status ReviewTargetStatusResult
	statusJSON := cliRead(&status, statusArgs...)
	next := status.NextTransition
	if status.Action != reviewtransaction.TargetStatusActionStop || next == nil || next.Kind != reviewNextTransitionStop ||
		next.ReasonCode != "native_stop_required" || next.Execute != nil || next.Collect != nil || next.Continuation != nil ||
		status.Authority == nil || status.Authority.State != closure.State || status.Authority.LineageID != closure.LineageID ||
		status.Authority.Revision != closure.StoreRevision {
		t.Fatalf("unchanged rejection must still stop on the exact closure authority: %s", statusJSON)
	}
	validatePublishedReviewSchema(t, compileWholeNativeStatusSchema(t, "status-v9.schema.json"), statusJSON)
	forecast := status.Forecast
	if forecast == nil || forecast.Horizon != ForecastHorizonTerminal || len(forecast.Steps) != 1 || forecast.Steps[0].Step != 1 ||
		forecast.Steps[0].Kind != next.Kind || forecast.Steps[0].ReasonCode != next.ReasonCode {
		t.Fatalf("expected structural terminal forecast: %s", statusJSON)
	}

	// 5. Unbound STATUS never carries the terminal handoff.
	for _, row := range []struct {
		name string
		args []string
	}{
		{"selectorless", []string{"status", "--cwd", repo, "--contract", v2, "--next-transition"}},
		{"unrelated lineage", []string{"status", "--cwd", repo, "--contract", v2, "--next-transition", "--lineage", "review-unrelated"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			if stdout, _ := cli(0, row.args...); bytes.Contains(stdout, []byte("lsh review repair")) {
				t.Fatalf("terminal handoff escaped its bound v2 STATUS: %s", stdout)
			}
		})
	}

	// 6. Disabling review keeps the existing lineage's stop unchanged.
	t.Run("review disabled", func(t *testing.T) {
		reviewEnabledHome(t)
		if _, err := SetGlobalReviewMode(t.Context(), repo, false); err != nil {
			t.Fatal(err)
		}
		var bound ReviewTargetStatusResult
		boundJSON := cliRead(&bound, statusArgs...)
		if bound.NextTransition == nil || bound.NextTransition.ReasonCode != "native_stop_required" ||
			bytes.Contains(boundJSON, []byte("lsh review repair")) {
			t.Fatalf("terminal handoff changed STATUS for an existing lineage with review disabled: %s", boundJSON)
		}
		var unrelated ReviewTargetStatusResult
		unrelatedJSON := cliRead(&unrelated, k19ReplaceFlagValue(statusArgs, "--lineage", "review-unrelated")...)
		if unrelated.NextTransition == nil || unrelated.NextTransition.ReasonCode != "review_disabled" ||
			bytes.Contains(unrelatedJSON, []byte("lsh review repair")) {
			t.Fatalf("terminal handoff escaped into an review_disabled stop: %s", unrelatedJSON)
		}
	})

	// 7. One active authority.
	inspectArgs := []string{"inspect-authority", "--cwd", repo}
	var inspection ReviewInspectAuthorityResult
	inspectionJSON := cliRead(&inspection, inspectArgs...)
	if !inspection.Complete || inspection.Totals.CompactEntries != 1 {
		t.Fatalf("expected one active authority: %s", inspectionJSON)
	}

	// 8. The closure prints a read-only preflight.
	closureCommand, closureGuidance := k19PrintedPreflight(t, closure.Action, backtickPath)
	if !strings.HasPrefix(closure.Action, k19RejectedActionLead) || closureGuidance != k19RejectedClosureNext {
		t.Fatalf("closure action lacks read-only preflight and exact-selector guidance: %q", closure.Action)
	}
	argv, err := SplitPrintedCommandWords(closureCommand)
	wantArgv := []string{"lsh", "review", "repair", "--cwd=" + repo, "--contract=" + v2, "--preflight=true"}
	if err != nil || !reflect.DeepEqual(argv, wantArgv) {
		t.Fatalf("closure printed unexpected preflight argv %q (%v), want %q", argv, err, wantArgv)
	}
	preflightArgs := argv[2:]
	base := slices.Clip(preflightArgs[:len(preflightArgs)-1])

	// 9. Selectorless preflight offers one exact successor-only choice.
	var choices ReviewRepairResult
	choicesJSON := cliRead(&choices, preflightArgs...)
	if choices.DispositionProviderInputs != nil || len(choices.DispositionSelectors) != 1 {
		t.Fatalf("selectorless preflight must offer an exact choice, not authority: %s", choicesJSON)
	}
	selector := choices.DispositionSelectors[0]
	if selector.SuccessorLineageID != closure.LineageID || selector.SuccessorExpectedRevision != closure.StoreRevision ||
		selector.PredecessorLineageID != "" || selector.PredecessorExpectedRevision != "" {
		t.Fatalf("incorrect selector: %+v", selector)
	}

	// 10. STATUS prints the same preflight for its own authority.
	description := status.Forecast.Steps[0].Description
	statusCommand, statusGuidance := k19PrintedPreflight(t, description, backtickPath)
	if statusCommand != closureCommand || !strings.Contains(statusGuidance, "authority.lineage_id and authority.revision") ||
		strings.Contains(statusGuidance, "closure") {
		t.Fatalf("bound STATUS lacks read-only preflight for its own authority: %q", description)
	}
	statusArgv, err := SplitPrintedCommandWords(statusCommand)
	if err != nil || !reflect.DeepEqual(statusArgv, argv) {
		t.Fatalf("STATUS printed unexpected preflight argv %q (%v), want %q", statusArgv, err, argv)
	}

	// 11. The printed commands run as printed.
	var statusChoices ReviewRepairResult
	var statusChoicesJSON []byte
	if backtickPath {
		git, err := exec.LookPath("git")
		if err != nil || !filepath.IsAbs(git) {
			t.Fatalf("expected absolute path to fixture Git: %q %v", git, err)
		}
		if pandoc, err := exec.LookPath("pandoc"); err == nil {
			for _, text := range []string{closure.Action, description} {
				render := exec.CommandContext(ctx, pandoc, "--from=commonmark", "--to=html")
				render.Stdin = strings.NewReader(text)
				rendered, err := render.Output()
				code := string(rendered)
				open := strings.Index(code, "<code>")
				var inner string
				if open >= 0 {
					code = code[open+len("<code>"):]
					if end := strings.Index(code, "</code>"); end >= 0 {
						inner = html.UnescapeString(code[:end])
					}
				}
				if err != nil || inner != closureCommand {
					t.Fatalf("CommonMark did not render the complete command: %v\n%s", err, rendered)
				}
			}
		} else {
			t.Log("pandoc unavailable; skipped CommonMark rendering smoke check")
		}
		for _, command := range []string{closureCommand, statusCommand} {
			var stdout, stderr bytes.Buffer
			shell := exec.CommandContext(ctx, "/bin/sh", "-c", command)
			shell.Dir = t.TempDir()
			shell.Env = append(os.Environ(), "PATH="+filepath.Dir(binary)+string(os.PathListSeparator)+filepath.Dir(git))
			shell.Stdout = &stdout
			shell.Stderr = &stderr
			if err := shell.Run(); err != nil || stderr.Len() != 0 || !bytes.Equal(stdout.Bytes(), choicesJSON) {
				t.Fatalf("verbatim preflight differed: %v\nstdout=%s\nstderr=%s", err, stdout.String(), stderr.String())
			}
			statusChoicesJSON = stdout.Bytes()
		}
		statusChoices = ReviewRepairResult{}
		decodeStrictReviewJSON(t, statusChoicesJSON, &statusChoices)
	} else {
		statusChoicesJSON = cliRead(&statusChoices, statusArgv[2:]...)
	}
	if !bytes.Equal(statusChoicesJSON, choicesJSON) || len(statusChoices.DispositionSelectors) == 0 ||
		statusChoices.DispositionSelectors[0].SuccessorLineageID != status.Authority.LineageID ||
		statusChoices.DispositionSelectors[0].SuccessorExpectedRevision != status.Authority.Revision {
		t.Fatalf("STATUS preflight did not find its exact authority: %s", statusChoicesJSON)
	}

	// 12. The exact selector yields path-free provider inputs.
	selection := []string{"--successor-lineage", selector.SuccessorLineageID, "--successor-revision", selector.SuccessorExpectedRevision}
	var selected ReviewRepairResult
	selectedJSON := cliRead(&selected, append(slices.Clone(preflightArgs), selection...)...)
	for _, payload := range [][]byte{statusJSON, inspectionJSON, choicesJSON} {
		if bytes.Contains(payload, []byte(`"repository_binding"`)) {
			t.Fatalf("repository binding escaped exact v2 preflight: %s", payload)
		}
	}
	var public struct {
		DispositionProviderInputs map[string]string `json:"disposition_provider_inputs"`
	}
	if err := json.Unmarshal(selectedJSON, &public); err != nil {
		t.Fatal(err)
	}
	inputs := public.DispositionProviderInputs
	for _, field := range []string{"repository_binding", "plan_digest", "authority_inventory_revision"} {
		if !validReviewCapabilitySHA256(inputs[field]) {
			t.Fatalf("exact preflight lacks public authorization input %s: %s", field, selectedJSON)
		}
	}
	if len(inputs) != 3 || bytes.Contains(selectedJSON, []byte(repo)) || bytes.Contains(selectedJSON, []byte(lineage)) ||
		len(selected.DispositionSelectors) != 0 {
		t.Fatalf("exact preflight published more than the path-free provider inputs: %s", selectedJSON)
	}

	// 13. The repair schema accepts both outputs and refuses private inputs.
	schema := compileWholePublishedReviewSchema(t, "v2", "repair.schema.json")
	validatePublishedReviewSchema(t, schema, choicesJSON)
	validatePublishedReviewSchema(t, schema, selectedJSON)
	var document map[string]any
	if err := json.Unmarshal(selectedJSON, &document); err != nil {
		t.Fatal(err)
	}
	documentInputs, _ := document["disposition_provider_inputs"].(map[string]any)
	if documentInputs == nil {
		t.Fatalf("selected preflight has no disposition_provider_inputs object: %s", selectedJSON)
	}
	for _, field := range []string{"actor", "reason", "authorization"} {
		documentInputs[field] = "private value"
		if schema.Validate(document) == nil {
			t.Fatalf("schema accepted %s in disposition provider inputs", field)
		}
		delete(documentInputs, field)
	}

	// 14. Compiled help and the threat model publish one recipe.
	helpOut, _ := cli(0, "repair", "--help")
	help := string(helpOut)
	var template string
	recipeFound := false
	if start := strings.Index(help, k19RecipeMarker); start >= 0 {
		rest := help[start+len(k19RecipeMarker):]
		if end := strings.Index(rest, "\n\n"); end >= 0 {
			template = rest[:end]
			recipeFound = true
		}
	}
	if !recipeFound || strings.Count(template, "\n") != 7 || strings.Contains(help, "lsh.review-repair-authorization/v1") {
		t.Fatalf("missing disposition authorization recipe: %s", help)
	}
	threatModel, err := os.ReadFile(filepath.Join(root, "docs", "review-authority-threat-model.md"))
	documented := "   ```text\n   " + strings.ReplaceAll(template, "\n", "\n   ") + "\n   ```"
	if err != nil || !strings.Contains(string(threatModel), documented) {
		t.Fatalf("documented binding differs from compiled help: %v\nwant block:\n%s", err, documented)
	}

	// 15. The authorization assembled from that recipe.
	authorization := strings.NewReplacer(
		"<repository_binding>", inputs["repository_binding"],
		"<plan_digest>", inputs["plan_digest"],
		"<authority_inventory_revision>", inputs["authority_inventory_revision"],
		"<actor>", k19ReleaseActor,
		"<reason>", k19ReleaseReason,
	).Replace(template)
	args := append(slices.Clone(base), selection...)
	args = append(args,
		"--plan-digest", inputs["plan_digest"],
		"--inventory-revision", inputs["authority_inventory_revision"],
		"--actor", k19ReleaseActor,
		"--reason", k19ReleaseReason,
	)
	quarantine := filepath.Join(reviewCLIAuthorityRoot(t, repo), "quarantine")

	// 16. Refused executions change nothing.
	const unbound = "authority disposition plan refused: authorization does not bind to plan_digest and authority_inventory_revision"
	for _, row := range []struct{ name, authorization, cause string }{
		{"missing authorization", "", "review repair leaf authority disposition execution requires --plan-digest --inventory-revision --actor --reason --authorization; run `lsh review repair --preflight` first to obtain --plan-digest and --inventory-revision"},
		{"tampered repository", strings.Replace(authorization, inputs["repository_binding"], k19SHA("0"), 1), unbound},
		{"trailing newline", authorization + "\n", unbound},
	} {
		t.Run(row.name, func(t *testing.T) {
			refused := slices.Clone(args)
			if row.authorization != "" {
				refused = append(refused, "--authorization", row.authorization)
			}
			stdout, stderr := cli(1, refused...)
			var failure ReviewIntegrationFailure
			decodeStrictReviewJSON(t, stdout, &failure)
			if failure.MutationOutcome != ReviewMutationNotStarted || failure.Code != "invalid_request" || failure.Cause != row.cause ||
				string(stderr) != "Error: The negotiated review request is invalid. [invalid_request]\n" ||
				bytes.Contains(stdout, []byte(k19ReleaseActor)) || bytes.Contains(stdout, []byte(k19ReleaseReason)) {
				t.Fatalf("unexpected refusal: %+v\nstdout=%s\nstderr=%s", failure, stdout, stderr)
			}
			if current, err := os.ReadFile(store.StatePath()); err != nil || !bytes.Equal(current, before) {
				t.Fatalf("refused invocation changed authority: %v", err)
			}
			if entries, err := os.ReadDir(quarantine); err == nil && len(entries) != 0 {
				t.Fatalf("refused invocation left audit residue: %v", entries)
			} else if err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("refused invocation left audit residue: %v", err)
			}
		})
	}

	// 17. Reads are unchanged by inspection and refusals.
	if stdout, _ := cli(0, statusArgs...); !bytes.Equal(stdout, statusJSON) {
		t.Fatalf("inspection and refused executions changed terminal STATUS: %s", stdout)
	}
	if stdout, _ := cli(0, inspectArgs...); !bytes.Equal(stdout, inspectionJSON) {
		t.Fatalf("inspection and refused executions changed authority inventory: %s", stdout)
	}

	// 18. The authorized disposition commits once and replays identically.
	authorized := append(slices.Clone(args), "--authorization", authorization)
	var executions []*ReviewRepairDispositionExecution
	for range 2 {
		var result ReviewRepairResult
		stdout := cliRead(&result, authorized...)
		validatePublishedReviewSchema(t, schema, stdout)
		execution := result.DispositionExecution
		if execution == nil || execution.LineageID != selector.SuccessorLineageID || execution.Status != "committed" ||
			execution.AnomalyClass != "rejected_targeted_validator_terminal" || execution.PlanDigest != inputs["plan_digest"] ||
			execution.AuthorityInventoryRevision != inputs["authority_inventory_revision"] ||
			bytes.Contains(stdout, []byte(repo)) || bytes.Contains(stdout, []byte(k19ReleaseActor)) || bytes.Contains(stdout, []byte(k19ReleaseReason)) {
			t.Fatalf("disposition execution = %s", stdout)
		}
		executions = append(executions, execution)
	}
	if !reflect.DeepEqual(*executions[0], *executions[1]) {
		t.Fatalf("exact replay changed audit proof: %+v vs %+v", *executions[0], *executions[1])
	}

	// 19. The authority is released and its bytes retained in quarantine.
	var released ReviewInspectAuthorityResult
	releasedJSON := cliRead(&released, "inspect-authority", "--cwd", repo)
	if !released.Complete || released.Totals.CompactEntries != 0 {
		t.Fatalf("active authority not released: %s", releasedJSON)
	}
	entries, err := os.ReadDir(quarantine)
	if err != nil || len(entries) != 1 {
		t.Fatalf("exactly one retained audit expected: %v %v", entries, err)
	}
	retained, err := os.ReadFile(filepath.Join(quarantine, entries[0].Name(), "residue", "review-state.json"))
	if err != nil || !bytes.Equal(retained, before) {
		t.Fatalf("historical rejected authority bytes changed: %v", err)
	}
}
