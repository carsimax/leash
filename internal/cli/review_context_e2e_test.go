package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// rctx2ReviewRepositoryContextForTest derives the opaque repository context
// for binding and moves the process into repo, because commands that take the
// handle without --cwd check it against the working directory. Deriving a
// handle grants no authority by itself.
func rctx2ReviewRepositoryContextForTest(t *testing.T, repo string, binding reviewtransaction.ReviewRepositoryContextBinding) string {
	t.Helper()
	handle, err := reviewtransaction.DeriveReviewRepositoryContextHandle(t.Context(), repo, binding)
	if err != nil {
		t.Fatalf("derive repository context: %v", err)
	}
	t.Chdir(repo)
	return handle
}

// replaceReviewContextArgument swaps the value of --repository-context.
func replaceReviewContextArgument(t *testing.T, args []string, handle string) []string {
	t.Helper()
	return replaceReviewArgument(t, args, "--repository-context", handle)
}

// replaceReviewArgument returns a copy of args whose first `name value` pair
// carries value instead.
func replaceReviewArgument(t *testing.T, args []string, name, value string) []string {
	t.Helper()
	out := slices.Clone(args)
	for i := 0; i+1 < len(out); i++ {
		if out[i] == name {
			out[i+1] = value
			return out
		}
	}
	t.Fatalf("review arguments omit %q: %v", name, args)
	return nil
}

// fakeDigest is a well-formed sha256 digest made of one repeated hex digit.
func fakeDigest(digit string) string {
	return "sha256:" + strings.Repeat(digit, 64)
}

func requireCompactStore(t *testing.T, repo, lineage string) reviewtransaction.CompactStore {
	t.Helper()
	store, err := reviewtransaction.CompactAuthoritativeStore(t.Context(), repo, lineage)
	if err != nil {
		t.Fatalf("open compact store for %s: %v", lineage, err)
	}
	return store
}

func requireCompactRecord(t *testing.T, store reviewtransaction.CompactStore) reviewtransaction.CompactRecord {
	t.Helper()
	record, err := store.Load()
	if err != nil {
		t.Fatalf("load compact record: %v", err)
	}
	return record
}

func withoutArgumentPair(args []string, name string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == name && i+1 < len(args) {
			i++
			continue
		}
		out = append(out, args[i])
	}
	return out
}

func TestRepositoryContextCaptureFromUnrelatedCWDClosesOnLastCapture(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc capture() {}\n", 0o644)
	const lineage = "repository-context-capture"
	started := runNegotiatedReviewStart(t, repo, lineage)
	if started.RepositoryContext == nil || len(started.SelectedLenses) != 1 {
		t.Fatalf("START context = %+v, lenses = %v; want a context and one lens", started.RepositoryContext, started.SelectedLenses)
	}
	context := started.RepositoryContext
	lens := started.SelectedLenses[0]

	store := requireCompactStore(t, repo, lineage)
	record := requireCompactRecord(t, store)
	handle := rctx2ReviewRepositoryContextForTest(t, repo, reviewtransaction.ReviewRepositoryContextBinding{
		LineageID: lineage, TargetIdentity: context.TargetIdentity, Revision: context.Revision,
	})

	reviewer := filepath.Join(t.TempDir(), "reviewer.json")
	if err := os.WriteFile(reviewer, admittedReviewerPayloadForTest(t, repo, record, lens, 0), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())

	binding := []string{
		"--cwd", repo, "--repository-context", handle, "--lineage", lineage,
		"--target", context.TargetIdentity, "--expected-revision", context.Revision,
		"--lens", lens, "--order", "0",
	}

	var preflightOut bytes.Buffer
	if err := RunReviewCaptureResult(append(slices.Clone(binding), "--preflight"), &preflightOut); err != nil {
		t.Fatalf("preflight from an unrelated cwd: %v\n%s", err, preflightOut.String())
	}
	var preflight reviewCapturePreflightResult
	decodeStrictReviewJSON(t, preflightOut.Bytes(), &preflight)
	if preflight.RepositoryRoot != "" || strings.Contains(preflightOut.String(), repo) {
		t.Fatalf("preflight exposed the repository path:\n%s", preflightOut.String())
	}

	statePath := store.StatePath()
	beforeRefusal := readBytes(t, statePath)
	damaged := map[string][]string{
		"malformed handle": replaceReviewContextArgument(t, binding, "rctx2_not-base64"),
		"foreign revision": replaceReviewArgument(t, binding, "--expected-revision", fakeDigest("0")),
	}
	for name, args := range damaged {
		err := RunReviewCaptureResult(append(args, "--preflight"), io.Discard)
		if err == nil {
			t.Fatalf("%s: preflight accepted a damaged binding", name)
		}
		if !strings.Contains(err.Error(), "rctx2_binding_unusable") || strings.Contains(err.Error(), repo) {
			t.Fatalf("%s: error = %v, want rctx2_binding_unusable without the repository path", name, err)
		}
		if after := readBytes(t, statePath); !bytes.Equal(after, beforeRefusal) {
			t.Fatalf("%s: refused preflight changed review authority", name)
		}
	}

	capture := append(slices.Clone(binding), "--input", reviewer)
	if err := RunReviewCaptureResult(withoutArgumentPair(capture, "--expected-revision"), io.Discard); err == nil {
		t.Fatal("capture without --expected-revision succeeded")
	}

	var captureOut bytes.Buffer
	if err := RunReviewCaptureResult(capture, &captureOut); err != nil {
		t.Fatalf("capture: %v\n%s", err, captureOut.String())
	}
	var closure reviewLastEventClosureResult
	decodeStrictReviewJSON(t, captureOut.Bytes(), &closure)
	if closure.Operation != "review/capture-result" || closure.LineageID != lineage || closure.State != reviewtransaction.StateApproved {
		t.Fatalf("closure = %s %s %s, want review/capture-result %s approved", closure.Operation, closure.LineageID, closure.State, lineage)
	}
	if closure.Acknowledgement == nil {
		t.Fatal("last capture returned no acknowledgement transition")
	}
	assertApprovedAcknowledgementTransition(t, closure.Acknowledgement, repo, lineage, closure.Acknowledgement.Binding.TargetIdentity, closure.StoreRevision)
}

func TestOpaqueContextErrorsDoNotExposeProviderPaths(t *testing.T) {
	for _, damage := range []string{"authority"} {
		t.Run(damage, func(t *testing.T) {
			home := reviewEnabledHome(t)
			repo := initReviewCLIRepo(t)
			writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc opaqueFailure() {}\n", 0o644)
			const lineage = "opaque-error-authority"
			started := runNegotiatedReviewStart(t, repo, lineage)
			context := started.RepositoryContext
			if context == nil {
				t.Fatal("START published no repository context")
			}
			store := requireCompactStore(t, repo, lineage)
			if err := os.Remove(store.StatePath()); err != nil {
				t.Fatal(err)
			}

			err := RunReviewCaptureResult([]string{
				"--cwd", repo, "--repository-context", context.Handle, "--lineage", lineage,
				"--target", context.TargetIdentity, "--expected-revision", context.Revision,
				"--lens", started.SelectedLenses[0], "--order", "0", "--preflight",
			}, io.Discard)
			if err == nil {
				t.Fatal("preflight succeeded without review authority")
			}
			message := err.Error()
			if strings.Contains(message, repo) || strings.Contains(message, home) {
				t.Fatalf("error exposes a local path: %v", err)
			}
			if !strings.Contains(message, "rctx2_resolution_failed") || !strings.Contains(message, "underlying cause") {
				t.Fatalf("error = %v, want rctx2_resolution_failed with its underlying-cause action", err)
			}
		})
	}
}

func TestNativeNextTransitionCarriesRepositoryContextCaptureBinding(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc transition() {}\n", 0o644)
	const lineage = "repository-context-transition"
	started := runNegotiatedReviewStart(t, repo, lineage)
	context := started.RepositoryContext
	if context == nil {
		t.Fatal("START published no repository context")
	}

	var out bytes.Buffer
	if err := RunReview([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--lineage", lineage, "--next-transition"}, &out); err != nil {
		t.Fatalf("status: %v\n%s", err, out.String())
	}
	if strings.Contains(out.String(), repo) {
		t.Fatalf("status exposed the repository path:\n%s", out.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	if status.NextTransition == nil || status.NextTransition.Collect == nil || len(status.NextTransition.Collect.Inputs) != 1 {
		t.Fatalf("next transition does not collect exactly one input: %s", out.String())
	}

	input := status.NextTransition.Collect.Inputs[0]
	if input.CaptureOperation != "review.capture-result" {
		t.Fatalf("capture operation = %q", input.CaptureOperation)
	}
	if input.ArtifactSubject == nil {
		t.Fatal("input carries no artifact subject")
	}
	argument := func(name, value string) ReviewTransitionArgument {
		return ReviewTransitionArgument{Name: name, Value: value, Token: "--" + name + "=" + value}
	}
	want := []ReviewTransitionArgument{
		argument("lineage", lineage),
		argument("expected-revision", context.Revision),
		argument("target", context.TargetIdentity),
		argument("repository-context", context.Handle),
		argument("lens", started.SelectedLenses[0]),
		argument("order", "0"),
		argument("subject-hash", input.ArtifactSubject.SubjectHash),
	}
	if !slices.Equal(input.Arguments, want) {
		t.Fatalf("capture arguments =\n%+v\nwant\n%+v", input.Arguments, want)
	}

	tampered := status
	next := *status.NextTransition
	collect := *next.Collect
	collect.Inputs = slices.Clone(collect.Inputs)
	collect.Inputs[0].Arguments = slices.Clone(collect.Inputs[0].Arguments)
	for i := range collect.Inputs[0].Arguments {
		if collect.Inputs[0].Arguments[i].Name == "target" {
			collect.Inputs[0].Arguments[i].Value = fakeDigest("f")
		}
	}
	next.Collect = &collect
	tampered.NextTransition = &next
	if err := tampered.Validate(); err == nil {
		t.Fatal("status with a tampered capture target validated")
	}
	if !slices.Equal(status.NextTransition.Collect.Inputs[0].Arguments, want) {
		t.Fatal("tampering the copy changed the original status")
	}
}

func TestNegotiatedStatusAcceptsCorrectionSubsetDigest(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	source := func(name string, value int) string {
		return "package candidate\n\nfunc " + name + "() int { return " + string(rune('0'+value)) + " }\n"
	}
	corrected := filepath.Join(repo, "corrected.go")
	untouched := filepath.Join(repo, "untouched.go")
	writeReviewStartCandidate(t, repo, "corrected.go", source("correctedSubset", 0), 0o644)
	writeReviewStartCandidate(t, repo, "untouched.go", source("untouchedSubset", 0), 0o644)
	runReviewCLIGit(t, repo, "add", "corrected.go", "untouched.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "add correction subset fixture")
	runReviewCLIGit(t, repo, "config", "core.trustctime", "false")

	fixed := time.Unix(1_700_000_000, 0)
	rewrite := func(path, contents string, stamp time.Time) {
		t.Helper()
		if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	rewrite(corrected, source("correctedSubset", 1), fixed)
	rewrite(untouched, source("untouchedSubset", 1), fixed)
	runReviewCLIGit(t, repo, "add", "corrected.go", "untouched.go")
	index := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "--git-path", "index"))
	if !filepath.IsAbs(index) {
		index = filepath.Join(repo, index)
	}
	if err := os.Chtimes(index, fixed, fixed); err != nil {
		t.Fatal(err)
	}

	const lineage = "targeted-validation-subset"
	started := runNegotiatedReviewStart(t, repo, lineage)
	blocking := filepath.Join(t.TempDir(), "blocking-result.json")
	writeReviewCLIJSON(t, blocking, facadeReviewerResult{
		Lens: started.SelectedLenses[0],
		Findings: []facadeFinding{{
			Location:          "corrected.go:3",
			Severity:          "CRITICAL",
			Claim:             "corrected subset remains wrong",
			ProofRefs:         []string{"corrected.go:3 changed hunk"},
			EvidenceClass:     reviewtransaction.EvidenceDeterministic,
			CausalDisposition: reviewtransaction.CausalIntroduced,
		}},
		Evidence: []string{"inspected exact two-path candidate"},
	})
	if err := captureReviewCLIResultFiles(t, repo, lineage, []string{blocking}); err != nil {
		t.Fatalf("capture blocking result: %v", err)
	}
	captureCorrectionPlanFromCurrentStatus(t, repo, lineage, 1)

	status := func(failure string) ReviewTargetStatusResult {
		t.Helper()
		var out bytes.Buffer
		if err := RunReview([]string{"status", "--cwd", repo, "--contract", ReviewIntegrationContractV2, "--lineage", lineage, "--next-transition"}, &out); err != nil {
			t.Fatalf("%s: %v\n%s", failure, err, out.String())
		}
		var result ReviewTargetStatusResult
		decodeStrictReviewJSON(t, out.Bytes(), &result)
		return result
	}

	rewrite(corrected, source("correctedSubset", 2), fixed)
	subset := status("status rejected a correction-only subset digest")
	if subset.ValidationRequest != nil {
		t.Fatalf("correction-only subset issued a validation request: %+v", subset.ValidationRequest)
	}
	if want := []string{"corrected.go", "untouched.go"}; !slices.Equal(subset.Projection.Paths, want) {
		t.Fatalf("projection paths = %v, want %v", subset.Projection.Paths, want)
	}

	rewrite(corrected, source("correctedSubset", 0), fixed.Add(time.Second))
	restored := status("status rejected a correction path restored exactly to base")
	if restored.ValidationRequest != nil {
		t.Fatalf("restored path issued a validation request: %+v", restored.ValidationRequest)
	}
	if want := []string{"untouched.go"}; !slices.Equal(restored.Projection.Paths, want) {
		t.Fatalf("projection paths = %v, want %v", restored.Projection.Paths, want)
	}
}

func TestNegotiatedStartPublishesStableOpaqueRepositoryContext(t *testing.T) {
	home := reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc value() int { return 2 }\n", 0o644)
	const lineage = "repository-context-start"
	args := boundNegotiatedStartArgs(t, []string{"--cwd", repo, "--contract", ReviewIntegrationContractV2, "--lineage", lineage})

	var out bytes.Buffer
	if err := RunReviewFacadeStart(args, &out); err != nil {
		t.Fatalf("START: %v\n%s", err, out.String())
	}
	var started ReviewIntegrationStartResult
	decodeStrictReviewJSON(t, out.Bytes(), &started)
	validatePublishedReviewSchema(t, compileWholePublishedReviewSchema(t, "v2", "start-v4.schema.json"), out.Bytes())

	context := started.RepositoryContext
	if context == nil {
		t.Fatal("START published no repository context")
	}
	if context.Capability != reviewtransaction.ReviewRepositoryContextCapability || !strings.HasPrefix(context.Handle, "rctx2_") || !validReviewCapabilitySHA256(context.Revision) {
		t.Fatalf("repository context = %+v", context)
	}
	if _, err := os.Stat(filepath.Join(home, ".lsh", "review-contexts")); !os.IsNotExist(err) {
		t.Fatalf("retired locator store exists, stat err = %v", err)
	}
	if strings.Contains(out.String(), repo) || strings.Contains(out.String(), filepath.Join(repo, ".git")) {
		t.Fatalf("START exposed a repository path:\n%s", out.String())
	}

	resolved, err := reviewtransaction.ResolveReviewRepositoryContext(t.Context(), repo, context.Handle, reviewtransaction.ReviewRepositoryContextBinding{
		LineageID: lineage, TargetIdentity: context.TargetIdentity, Revision: context.Revision,
	})
	if err != nil || resolved != repo {
		t.Fatalf("resolve context = %q, %v; want %q", resolved, err, repo)
	}

	var replayOut bytes.Buffer
	if err := RunReviewFacadeStart(args, &replayOut); err != nil {
		t.Fatalf("replayed START: %v\n%s", err, replayOut.String())
	}
	var replayed ReviewIntegrationStartResult
	decodeStrictReviewJSON(t, replayOut.Bytes(), &replayed)
	if replayed.Action != "replayed" || replayed.RepositoryContext == nil ||
		replayed.RepositoryContext.Handle != context.Handle || replayed.RepositoryContext.Revision != context.Revision {
		t.Fatalf("replay = %s %+v, want replayed with the same context", replayed.Action, replayed.RepositoryContext)
	}

	var statusOut bytes.Buffer
	if err := RunReviewStatus([]string{"--cwd", repo, "--contract", ReviewIntegrationContractV2, "--lineage", lineage, "--next-transition"}, &statusOut); err != nil {
		t.Fatalf("status: %v\n%s", err, statusOut.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, statusOut.Bytes(), &status)
	if status.RepositoryContext == nil || status.RepositoryContext.Handle != context.Handle {
		t.Fatalf("status context = %+v, want handle %s", status.RepositoryContext, context.Handle)
	}

	record := requireCompactRecord(t, requireCompactStore(t, repo, lineage))
	if status.Authority == nil || status.RepositoryContext.Revision != record.State.CapturePhaseRevision {
		t.Fatalf("status authority = %+v, context revision %s, record capture revision %s", status.Authority, status.RepositoryContext.Revision, record.State.CapturePhaseRevision)
	}
	// The capture-phase revision stays off the wire; put it back for the
	// in-memory validation below.
	status.Authority.CapturePhaseRevision = record.State.CapturePhaseRevision

	tamperStatus := func(edit func(*ReviewRepositoryContextReference)) ReviewTargetStatusResult {
		copied := status
		contextCopy := *status.RepositoryContext
		edit(&contextCopy)
		copied.RepositoryContext = &contextCopy
		return copied
	}
	if err := tamperStatus(func(c *ReviewRepositoryContextReference) { c.Revision = fakeDigest("e") }).Validate(); err == nil {
		t.Fatal("status with a foreign context revision validated")
	}
	if err := tamperStatus(func(c *ReviewRepositoryContextReference) { c.TargetIdentity = fakeDigest("f") }).Validate(); err == nil {
		t.Fatal("status with a foreign context target validated")
	}
	startCopy := started
	startContext := *started.RepositoryContext
	startContext.Revision = fakeDigest("f")
	startCopy.RepositoryContext = &startContext
	if err := startCopy.Validate(); err == nil {
		t.Fatal("START result with a foreign context revision validated")
	}

	if err := RunReviewCaptureResult([]string{
		"--repository-context", status.RepositoryContext.Handle, "--lineage", status.Authority.LineageID,
		"--target", context.TargetIdentity, "--expected-revision", fakeDigest("f"),
		"--lens", started.SelectedLenses[0], "--order", "0", "--preflight",
	}, io.Discard); err == nil {
		t.Fatal("capture preflight accepted a foreign expected revision")
	}
}

func TestNegotiatedStartRepositoryContextCoversWorkspaceStagedAndOverlay(t *testing.T) {
	rows := []struct {
		name  string
		setup func(t *testing.T, repo string) []string
	}{
		{name: "workspace", setup: func(t *testing.T, repo string) []string {
			writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc workspace() {}\n", 0o644)
			return nil
		}},
		{name: "staged", setup: func(t *testing.T, repo string) []string {
			writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc staged() {}\n", 0o644)
			runReviewCLIGit(t, repo, "add", "candidate.go")
			return []string{"--projection", "staged"}
		}},
		{name: "workspace overlay", setup: func(t *testing.T, repo string) []string {
			base := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "HEAD"))
			writeReviewStartCandidate(t, repo, "committed.go", "package candidate\n", 0o644)
			runReviewCLIGit(t, repo, "add", "committed.go")
			runReviewCLIGit(t, repo, "commit", "-m", "add committed candidate")
			writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc overlay() {}\n", 0o644)
			return []string{"--base-ref", base, "--workspace-overlay"}
		}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			reviewEnabledHome(t)
			repo := initReviewCLIRepo(t)
			extra := row.setup(t, repo)
			lineage := "repository-context-" + strings.ReplaceAll(row.name, " ", "-")
			args := boundNegotiatedStartArgs(t, append([]string{"--cwd", repo, "--contract", ReviewIntegrationContractV2, "--lineage", lineage}, extra...))

			var out bytes.Buffer
			if err := RunReviewFacadeStart(args, &out); err != nil {
				t.Fatalf("START: %v\n%s", err, out.String())
			}
			var started ReviewIntegrationStartResult
			decodeStrictReviewJSON(t, out.Bytes(), &started)
			if started.State != reviewtransaction.StateReviewing || started.RepositoryContext == nil {
				t.Fatalf("START state = %s, context = %+v", started.State, started.RepositoryContext)
			}
			if started.RepositoryContext.TargetIdentity != "" {
				copied := started
				contextCopy := *started.RepositoryContext
				contextCopy.TargetIdentity = fakeDigest("f")
				copied.RepositoryContext = &contextCopy
				if err := copied.Validate(); err == nil {
					t.Fatal("START result with a foreign context target validated")
				}
			}
		})
	}
}

func TestLegacyStartBytesDoNotContainRepositoryContext(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "candidate.go", "package candidate\n\nfunc legacy() {}\n", 0o644)
	args := []string{"--cwd", repo, "--lineage", "legacy-no-context"}

	var out bytes.Buffer
	if err := RunReviewFacadeStart(args, &out); err != nil {
		t.Fatalf("legacy START: %v\n%s", err, out.String())
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(out.Bytes(), &fields); err != nil {
		t.Fatal(err)
	}
	if _, ok := fields["repository_context"]; ok {
		t.Fatalf("legacy START published repository_context:\n%s", out.String())
	}
	if err := RunReviewFacadeStart(args, io.Discard); err != nil {
		t.Fatalf("repeated legacy START: %v", err)
	}
}

func writeCrossRepositoryCandidate(t *testing.T, repo, marker string) {
	t.Helper()
	writeReviewStartCandidate(t, repo, "internal/auth/session.go",
		"package auth\n\nfunc CheckToken(token string) bool {\n\treturn token == \""+marker+"\"\n}\n", 0o644)
}

func crossRepositoryStatus(t *testing.T, cwd, lineage, runtime string) ReviewTargetStatusResult {
	t.Helper()
	var out bytes.Buffer
	if err := RunReview([]string{
		"status", "--cwd", cwd, "--contract", ReviewIntegrationContractV2, "--agent", runtime, "--next-transition", "--lineage", lineage,
	}, &out); err != nil {
		t.Fatalf("status in %s: %v\n%s", cwd, err, out.String())
	}
	var status ReviewTargetStatusResult
	decodeStrictReviewJSON(t, out.Bytes(), &status)
	if status.NextTransition == nil {
		t.Fatalf("status in %s has no next transition:\n%s", cwd, out.String())
	}
	return status
}

func assertCrossRepositoryStartTransition(t *testing.T, status ReviewTargetStatusResult, root, lineage, runtime string) {
	t.Helper()
	execute := status.NextTransition.Execute
	if execute == nil || execute.Operation != "review.start" || execute.Binding.LineageID != lineage {
		t.Fatalf("next transition is not a START for %s: %+v", lineage, execute)
	}
	var cwdBound, agentBound bool
	for _, argument := range execute.Arguments {
		if argument.Token == "" {
			t.Fatalf("START argument %q has no token", argument.Name)
		}
		cwdBound = cwdBound || (argument.Name == "cwd" && argument.Value == root)
		agentBound = agentBound || (argument.Name == "agent" && argument.Value == runtime)
	}
	if !cwdBound || !agentBound {
		t.Fatalf("START arguments do not bind cwd=%s and agent=%s: %+v", root, runtime, execute.Arguments)
	}
}

func startCrossRepositoryFromTransition(t *testing.T, status ReviewTargetStatusResult, runtime string) ReviewIntegrationStartResult {
	t.Helper()
	execute := status.NextTransition.Execute
	if execute == nil || execute.Operation != "review.start" {
		t.Fatalf("next transition is not a START: %+v", execute)
	}
	args := []string{"start"}
	for _, argument := range execute.Arguments {
		if argument.Token == "" {
			t.Fatalf("START argument %q has no token", argument.Name)
		}
		args = append(args, argument.Token)
	}
	question := decodeConsentQuestion(t, runConsentRelayStart(t, args).Bytes())
	if question.Agent != runtime {
		t.Fatalf("consent question agent = %q, want %q", question.Agent, runtime)
	}
	for _, choice := range question.Choices {
		if choice.Answer == "granted" {
			return decodeNegotiatedReviewStart(t, runConsentRelayStart(t, invocationArgs(t, choice.Invocation)).Bytes())
		}
	}
	t.Fatalf("consent question offers no granted choice: %+v", question.Choices)
	return ReviewIntegrationStartResult{}
}

func assertCrossRepositoryContinuation(t *testing.T, status ReviewTargetStatusResult, started ReviewIntegrationStartResult, lineage, label string) {
	t.Helper()
	if started.RepositoryContext == nil {
		t.Fatalf("%s START has no repository context", label)
	}
	if status.Authority == nil || status.Authority.LineageID != lineage || status.RepositoryContext == nil ||
		status.RepositoryContext.TargetIdentity != started.RepositoryContext.TargetIdentity {
		t.Fatalf("%s continuation does not resume its own START: authority=%+v context=%+v", label, status.Authority, status.RepositoryContext)
	}
}

func assertUnsupportedCrossRepositoryRuntime(t *testing.T, targetNested, runtime string) {
	t.Helper()
	targetRoot := filepath.Dir(filepath.Dir(targetNested))
	tracked := filepath.Join(targetRoot, "tracked.txt")
	before := readBytes(t, tracked)

	var out bytes.Buffer
	err := RunReview([]string{
		"status", "--cwd", targetNested, "--contract", ReviewIntegrationContractV2, "--agent", runtime, "--next-transition",
	}, &out)
	if err == nil {
		t.Fatalf("status accepted unsupported runtime %q:\n%s", runtime, out.String())
	}
	failure := decodeReviewIntegrationFailure(t, out.Bytes())
	if failure.Code != "immutable_review_transport_unsupported" || failure.MutationOutcome != ReviewMutationOutcome("not_started") ||
		failure.AuthorityApplicability != "not_evaluated" {
		t.Fatalf("failure = %s %s %s", failure.Code, failure.MutationOutcome, failure.AuthorityApplicability)
	}
	if after := readBytes(t, tracked); !bytes.Equal(after, before) {
		t.Fatal("unsupported runtime changed tracked.txt")
	}
	stores, err := reviewtransaction.DiscoverCompactStores(t.Context(), targetRoot)
	if err != nil {
		t.Fatalf("discover stores: %v", err)
	}
	if len(stores) != 0 {
		t.Fatalf("unsupported runtime created %d review stores", len(stores))
	}
}

func TestCrossRepositoryLifecycleRootConformance(t *testing.T) {
	const lineage = "cross-repository-lifecycle-root"
	rows := []struct {
		name      string
		runtime   string
		supported bool
	}{
		{name: "Claude Code", runtime: string(model.AgentClaudeCode), supported: true},
		{name: "unsupported runtime", runtime: "unsupported-runtime"},
	}
	supported := 0
	for _, row := range rows {
		if row.supported {
			supported++
		}
		t.Run(row.name, func(t *testing.T) {
			reviewEnabledHome(t)
			sessionRoot := initReviewCLIRepo(t)
			targetRoot := initReviewCLIRepo(t)
			targetNested := filepath.Join(targetRoot, "nested", "requested")
			if err := os.MkdirAll(targetNested, 0o755); err != nil {
				t.Fatal(err)
			}
			t.Chdir(sessionRoot)

			if !row.supported {
				assertUnsupportedCrossRepositoryRuntime(t, targetNested, row.runtime)
				return
			}

			writeCrossRepositoryCandidate(t, sessionRoot, "session")
			writeCrossRepositoryCandidate(t, targetRoot, "target")

			sessionStatus := crossRepositoryStatus(t, sessionRoot, lineage, row.runtime)
			sessionStarted := startCrossRepositoryFromTransition(t, sessionStatus, row.runtime)
			sessionStore := requireCompactStore(t, sessionRoot, lineage)
			sessionState := readBytes(t, sessionStore.StatePath())
			sessionCandidatePath := filepath.Join(sessionRoot, "internal", "auth", "session.go")
			sessionCandidate := readBytes(t, sessionCandidatePath)

			t.Chdir(sessionRoot)
			targetStatus := crossRepositoryStatus(t, targetNested, lineage, row.runtime)
			if targetStatus.Authority != nil {
				t.Fatalf("selectorless B STATUS selected A authority: %+v", targetStatus.Authority)
			}
			assertCrossRepositoryStartTransition(t, targetStatus, targetRoot, lineage, row.runtime)

			t.Chdir(targetRoot)
			targetStarted := startCrossRepositoryFromTransition(t, targetStatus, row.runtime)
			if sessionStarted.RepositoryContext == nil || targetStarted.RepositoryContext == nil {
				t.Fatal("a START published no repository context")
			}
			if sessionStarted.RepositoryContext.Handle == targetStarted.RepositoryContext.Handle {
				t.Fatal("two repositories share one repository context handle")
			}
			targetStore := requireCompactStore(t, targetRoot, lineage)
			if sessionStore.Dir == targetStore.Dir {
				t.Fatalf("both repositories use store %s", targetStore.Dir)
			}

			targetContinuation := crossRepositoryStatus(t, targetRoot, lineage, row.runtime)
			assertCrossRepositoryContinuation(t, targetContinuation, targetStarted, lineage, "B")
			t.Chdir(sessionRoot)
			sessionContinuation := crossRepositoryStatus(t, sessionRoot, lineage, row.runtime)
			assertCrossRepositoryContinuation(t, sessionContinuation, sessionStarted, lineage, "A")
			if targetContinuation.RepositoryContext.Handle == sessionContinuation.RepositoryContext.Handle {
				t.Fatal("continuations of two repositories share one handle")
			}

			t.Chdir(targetRoot)
			facade := ReviewFacadeStartResult{
				LineageID:      targetStarted.LineageID,
				TargetIdentity: targetStarted.RepositoryContext.TargetIdentity,
				SelectedLenses: slices.Clone(targetStarted.SelectedLenses),
			}
			for order := range facade.SelectedLenses {
				captureCLIReviewerResult(t, targetRoot, facade, order)
			}
			assertApprovedCompactAuthorityBurned(t, targetStore, lineage)

			t.Chdir(sessionRoot)
			if after := readBytes(t, sessionStore.StatePath()); !bytes.Equal(after, sessionState) {
				t.Fatal("closing B changed A's review authority")
			}
			if after := readBytes(t, sessionCandidatePath); !bytes.Equal(after, sessionCandidate) {
				t.Fatal("closing B changed A's candidate")
			}
			if record := requireCompactRecord(t, sessionStore); record.State.State != reviewtransaction.StateReviewing {
				t.Fatalf("A state = %s, want reviewing", record.State.State)
			}
		})
	}
	if supported != 1 {
		t.Fatalf("supported runtime rows = %d, want 1", supported)
	}
}
