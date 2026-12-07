package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewerprovider"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// Shared test helpers for the cli package. The package sandbox (HOME,
// USERPROFILE, runtime-dir overrides) lives in the TestMain of
// protocol_probe_test.go; nothing here replaces it.

// ---------------------------------------------------------------------------
// Repository and git
// ---------------------------------------------------------------------------

// canonicalReviewCLITempDir returns a symlink-resolved t.TempDir().
func canonicalReviewCLITempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("resolve temp dir: %v", err)
	}
	return dir
}

// runReviewCLIGit runs git in repo and returns its combined output untrimmed.
func runReviewCLIGit(t *testing.T, repo string, args ...string) string {
	t.Helper()
	output, err := gitCommandOutput(repo, args...)
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
	return output
}

func gitCommandOutput(repo string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	output, err := cmd.CombinedOutput()
	return string(output), err
}

// initReviewCLIRepo creates a repository with one commit holding
// tracked.txt = "base\n" and a local Test <test@example.com> identity.
func initReviewCLIRepo(t *testing.T) string {
	t.Helper()
	repo := canonicalReviewCLITempDir(t)
	runReviewCLIGit(t, repo, "init", "-q")
	runReviewCLIGit(t, repo, "config", "user.email", "test@example.com")
	runReviewCLIGit(t, repo, "config", "user.name", "Test")
	runReviewCLIGit(t, repo, "config", "core.autocrlf", "false")
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatalf("write tracked.txt: %v", err)
	}
	runReviewCLIGit(t, repo, "add", "tracked.txt")
	runReviewCLIGit(t, repo, "commit", "-qm", "base")
	return repo
}

// configureCLIReviewPublicationRemote gives repo a bare origin clone and makes
// branch track it.
func configureCLIReviewPublicationRemote(t *testing.T, repo, branch string) {
	t.Helper()
	origin := filepath.Join(t.TempDir(), "origin.git")
	runReviewCLIGit(t, repo, "clone", "--bare", repo, origin)
	runReviewCLIGit(t, repo, "remote", "add", "origin", origin)
	runReviewCLIGit(t, repo, "config", "branch."+branch+".remote", "origin")
	runReviewCLIGit(t, repo, "config", "branch."+branch+".merge", "refs/heads/"+branch)
}

// reviewCLIAuthorityRoot returns <git-common-dir>/lsh/review-transactions.
func reviewCLIAuthorityRoot(t *testing.T, repo string) string {
	t.Helper()
	common := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "--path-format=absolute", "--git-common-dir"))
	return filepath.Join(filepath.Clean(common), "lsh", "review-transactions")
}

// reviewCLICompactStoreDir is the v2 store directory of lineage in a
// non-worktree repository.
func reviewCLICompactStoreDir(repo, lineage string) string {
	return filepath.Join(repo, ".git", "lsh", "review-transactions", "v2", lineage)
}

// reviewDefectReportDir returns <git-common-dir>/lsh/defect-reports, made
// absolute against repo without resolving symlinks.
func reviewDefectReportDir(t *testing.T, repo string) string {
	t.Helper()
	common := strings.TrimSpace(runReviewCLIGit(t, repo, "rev-parse", "--git-common-dir"))
	if !filepath.IsAbs(common) {
		common = filepath.Join(repo, common)
	}
	return filepath.Join(common, "lsh", reviewDefectReportDirName)
}

// ---------------------------------------------------------------------------
// JSON files and records
// ---------------------------------------------------------------------------

// writeReviewCLIJSON writes value as two-space indented JSON plus a newline.
func writeReviewCLIJSON(t *testing.T, path string, value any) {
	t.Helper()
	payload, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
	if err := os.WriteFile(path, append(payload, '\n'), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func readReviewOperationFile(t *testing.T, path string) []byte {
	t.Helper()
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

// writeReconcileCLIRecord stores state as a v2 record directly on disk,
// bypassing the product write path, and returns the record revision.
func writeReconcileCLIRecord(t *testing.T, repo string, compact reviewtransaction.CompactState) string {
	t.Helper()
	revision, err := reviewtransaction.CompactRevisionForState(compact)
	if err != nil {
		t.Fatalf("compact revision for %q: %v", compact.LineageID, err)
	}
	record := reviewtransaction.CompactRecord{
		Schema:   "lsh.review-state-record/v2",
		Revision: revision,
		State:    compact,
	}
	dir := filepath.Join(reviewCLIAuthorityRoot(t, repo), "v2", compact.LineageID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll(%s): %v", dir, err)
	}
	writeReviewCLIJSON(t, filepath.Join(dir, "review-state.json"), record)
	return revision
}

// newInspectCLIState builds a lens-free compact state for snapshot.
func newInspectCLIState(t *testing.T, builder reviewtransaction.SnapshotBuilder, lineage string, generation int, snapshot reviewtransaction.Snapshot) reviewtransaction.CompactState {
	t.Helper()
	risk, lines, err := builder.ClassifySnapshotRisk(context.Background(), snapshot)
	if err != nil {
		t.Fatalf("classify snapshot risk for %q: %v", lineage, err)
	}
	digest := sha256.Sum256([]byte("inspect-authority-policy-" + lineage))
	compact, err := reviewtransaction.NewCompactState(reviewtransaction.Start{
		LineageID:            lineage,
		Mode:                 reviewtransaction.ModeOrdinaryBounded,
		Generation:           generation,
		Snapshot:             snapshot,
		PolicyHash:           "sha256:" + hex.EncodeToString(digest[:]),
		RiskLevel:            risk,
		SelectedLenses:       []string{},
		OriginalChangedLines: &lines,
	})
	if err != nil {
		t.Fatalf("new compact state for %q: %v", lineage, err)
	}
	return compact
}

// writeInspectCLIRecoveryPair seeds an escalated predecessor and a successor
// that records recovering from it. An empty authorization is replaced by the
// canonical recovery authorization text.
func writeInspectCLIRecoveryPair(t *testing.T, repo, prefix string, unchanged bool, authorization string) {
	t.Helper()
	ctx := context.Background()
	name := "docs/" + prefix + ".md"
	path := filepath.Join(repo, filepath.FromSlash(name))
	writeFile := func(content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("MkdirAll(%s): %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	builder := reviewtransaction.SnapshotBuilder{Repo: repo}
	snapshot := func() reviewtransaction.Snapshot {
		t.Helper()
		built, err := builder.Build(ctx, reviewtransaction.Target{
			Kind:              reviewtransaction.TargetCurrentChanges,
			IntendedUntracked: []string{name},
		})
		if err != nil {
			t.Fatalf("build snapshot for %s: %v", name, err)
		}
		return built
	}

	writeFile("predecessor\n")
	predecessor := newInspectCLIState(t, builder, prefix+"-predecessor", 1, snapshot())
	predecessor.State = reviewtransaction.StateEscalated
	predecessorRevision := writeReconcileCLIRecord(t, repo, predecessor)

	if !unchanged {
		writeFile("successor\n")
	}
	successor := newInspectCLIState(t, builder, prefix+"-successor", 2, snapshot())
	if authorization == "" {
		authorization = strings.Join([]string{
			"lsh.review-recovery-authorization/v1",
			"predecessor_lineage=" + predecessor.LineageID,
			"predecessor_revision=" + predecessorRevision,
			"target_identity=" + successor.InitialSnapshot.Identity,
			"actor=maintainer@example.com",
			"reason=retry",
		}, "\n")
	}
	successor.Recovery = &reviewtransaction.CompactRecoveryProvenance{
		PredecessorLineageID:    predecessor.LineageID,
		PredecessorRevision:     predecessorRevision,
		Disposition:             reviewtransaction.RecoveryEscalated,
		Reason:                  "retry",
		Actor:                   "maintainer@example.com",
		RecoveredAt:             time.Date(2026, time.July, 21, 12, 0, 0, 0, time.UTC),
		MaintainerAuthorization: authorization,
	}
	writeReconcileCLIRecord(t, repo, successor)
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove %s: %v", name, err)
	}
}

// writeReviewerOutputWithOptionalEcho writes a reviewer result file that
// echoes the subject hash only when echo is not empty.
func writeReviewerOutputWithOptionalEcho(t *testing.T, result facadeReviewerResult, echo string) string {
	t.Helper()
	output := map[string]any{
		"inspection": result.Inspection,
		"findings":   result.Findings,
		"evidence":   result.Evidence,
	}
	if echo != "" {
		output["subject_hash"] = echo
	}
	path := filepath.Join(t.TempDir(), "result.json")
	writeReviewCLIJSON(t, path, output)
	return path
}

// admissibleOpaqueReviewerResult asks capture-result for its preflight and
// writes a clean, completed reviewer result bound to that subject.
func admissibleOpaqueReviewerResult(t *testing.T, binding []string, evidence string) string {
	t.Helper()
	var output bytes.Buffer
	args := append(slices.Clone(binding), "--preflight")
	if err := RunReviewCaptureResult(args, &output); err != nil {
		t.Fatalf("capture preflight failed: %v\n%s", err, output.String())
	}
	var preflight reviewCapturePreflightResult
	if err := json.Unmarshal(output.Bytes(), &preflight); err != nil {
		t.Fatalf("decode capture preflight: %v\n%s", err, output.String())
	}
	paths := make([]string, 0, len(preflight.ChangedPathManifest))
	for _, entry := range preflight.ChangedPathManifest {
		paths = append(paths, entry.Path)
	}
	path := filepath.Join(t.TempDir(), "reviewer-result.json")
	writeReviewCLIJSON(t, path, facadeReviewerResult{
		SubjectHash: preflight.ArtifactSubject.SubjectHash,
		Inspection: reviewtransaction.ArtifactInspection{
			Status: reviewtransaction.ArtifactInspectionCompleted,
			Paths:  paths,
		},
		Findings: []facadeFinding{},
		Evidence: []string{evidence},
	})
	return path
}

// ---------------------------------------------------------------------------
// Strict decoding and assertions
// ---------------------------------------------------------------------------

func strictJSONDecode(payload []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}

// decodeStrictReviewJSON decodes the first JSON value of payload, refusing
// unknown fields.
func decodeStrictReviewJSON(t *testing.T, payload []byte, target any) {
	t.Helper()
	if err := strictJSONDecode(payload, target); err != nil {
		t.Fatal(err)
	}
}

// decodeReviewIntegrationFailure strictly decodes and validates a failure
// envelope.
func decodeReviewIntegrationFailure(t *testing.T, payload []byte) ReviewIntegrationFailure {
	t.Helper()
	var failure ReviewIntegrationFailure
	if err := strictJSONDecode(payload, &failure); err != nil {
		t.Fatalf("decode failure envelope %q: %v", payload, err)
	}
	if err := failure.Validate(); err != nil {
		t.Fatalf("validate failure envelope: %v\n%s", err, payload)
	}
	return failure
}

// decodeCaptureRefusalEnvelope requires a typed integration failure whose
// stdout envelope matches it and uses the v2 schema and contract.
func decodeCaptureRefusalEnvelope(t *testing.T, err error, output []byte) ReviewIntegrationFailure {
	t.Helper()
	if err == nil {
		t.Fatalf("capture succeeded, want a refusal; output:\n%s", output)
	}
	var typed *ReviewIntegrationFailureError
	if !errors.As(err, &typed) {
		t.Fatalf("capture error %T (%v) is not a typed integration failure", err, err)
	}
	if strings.TrimSpace(string(output)) == "" {
		t.Fatalf("capture refusal printed no envelope: %v", err)
	}
	var failure ReviewIntegrationFailure
	if decodeErr := strictJSONDecode(output, &failure); decodeErr != nil {
		t.Fatalf("decode refusal envelope %q: %v", output, decodeErr)
	}
	if failure.Code != typed.Failure.Code || failure.Operation != typed.Failure.Operation {
		t.Fatalf("refusal envelope %s/%s, typed error %s/%s", failure.Operation, failure.Code, typed.Failure.Operation, typed.Failure.Code)
	}
	if failure.Schema != ReviewIntegrationFailureSchemaV2 || failure.Contract != ReviewIntegrationContractV2 {
		t.Fatalf("refusal envelope schema/contract = %q/%q", failure.Schema, failure.Contract)
	}
	return failure
}

func decodeReviewModeResult(t *testing.T, payload []byte) ReviewModeResult {
	t.Helper()
	var result ReviewModeResult
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatalf("decode review mode result: %v", err)
	}
	return result
}

// assertDisabledUnmanagedGate requires a non-allowing, non-denying gate result
// that hands delivery back to ordinary repository policy.
func assertDisabledUnmanagedGate(t *testing.T, runErr error, payload []byte) ReviewValidateResult {
	t.Helper()
	var denied ReviewGateDeniedError
	if errors.As(runErr, &denied) {
		t.Fatalf("disabled unmanaged gate was denied: %v\n%s", runErr, payload)
	}
	if runErr != nil {
		t.Fatalf("disabled unmanaged gate failed: %v\n%s", runErr, payload)
	}
	var result ReviewValidateResult
	decodeStrictReviewJSON(t, payload, &result)
	if result.Delivery != reviewtransaction.RDDDeliveryDisabledUnmanaged {
		t.Fatalf("gate delivery = %q, want %q", result.Delivery, reviewtransaction.RDDDeliveryDisabledUnmanaged)
	}
	if result.Allowed || result.Result == reviewtransaction.GateAllow {
		t.Fatalf("disabled unmanaged gate allowed delivery: %#v", result)
	}
	if result.Context.Denial != nil {
		t.Fatalf("disabled unmanaged gate carries a denial: %#v", result.Context.Denial)
	}
	if result.Reason != reviewDisabledUnmanagedReason {
		t.Fatalf("gate reason = %q, want %q", result.Reason, reviewDisabledUnmanagedReason)
	}
	return result
}

// assertEnabledUnmanagedGatePayload requires an invalidated, unmanaged gate
// result that names only the gate and leaks no receipt vocabulary.
func assertEnabledUnmanagedGatePayload(t *testing.T, payload []byte, gate reviewtransaction.GateKind) {
	t.Helper()
	var result struct {
		Schema   string         `json:"schema"`
		Result   string         `json:"result"`
		Allowed  bool           `json:"allowed"`
		Action   string         `json:"action"`
		Context  map[string]any `json:"context"`
		Delivery string         `json:"delivery"`
	}
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatalf("decode gate payload: %v\n%s", err, payload)
	}
	if result.Schema != ReviewValidateSchema || result.Result != string(reviewtransaction.GateInvalidated) || result.Allowed ||
		result.Action != reviewDeliveryPolicyAction || result.Delivery != string(reviewtransaction.RDDDeliveryUnmanaged) {
		t.Fatalf("enabled unmanaged gate payload = %#v\n%s", result, payload)
	}
	if len(result.Context) != 1 || result.Context["gate"] != string(gate) {
		t.Fatalf("gate context = %#v, want only gate %q", result.Context, gate)
	}
	normalized := strings.NewReplacer(" ", "", "\n", "", "\t", "", "\r", "").Replace(strings.ToLower(string(payload)))
	for _, forbidden := range []string{`"result":"allow"`, `"allowed":true`, "approved", "receipt", "lineage", "receipt_governed", "disabled"} {
		if strings.Contains(normalized, forbidden) {
			t.Fatalf("enabled unmanaged gate payload contains %q:\n%s", forbidden, payload)
		}
	}
}

// reviewConsentChoicePattern matches one numbered choice line such as "1) ...".
var reviewConsentChoicePattern = regexp.MustCompile(`(?m)^\s*\d+\)\s`)

// assertReviewConsentPrompt checks the plain two-choice consent prompt.
func assertReviewConsentPrompt(t *testing.T, prompt, reason string) string {
	t.Helper()
	for _, want := range []string{reason, "takes a little longer", "result safer", "1) Review this change", "2) Skip this time", "lsh review mode disable"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("consent prompt missing %q:\n%s", want, prompt)
		}
	}
	if choices := reviewConsentChoicePattern.FindAllString(prompt, -1); len(choices) != 2 {
		t.Fatalf("consent prompt offers %d numbered choices, want 2:\n%s", len(choices), prompt)
	}
	for _, forbidden := range []string{"Never ask again", "never ask again", "3)", "lsh.", "sha256:", "lineage", "schema", "contract", "lens"} {
		if strings.Contains(prompt, forbidden) {
			t.Fatalf("consent prompt contains %q:\n%s", forbidden, prompt)
		}
	}
	return prompt
}

// withoutReplayRuntimeIdentity requires that arguments carry no runtime
// identity and returns a copy of them.
func withoutReplayRuntimeIdentity(t *testing.T, arguments []string) []string {
	t.Helper()
	for _, argument := range arguments {
		if argument == "--agent" || strings.Contains(argument, reviewUndeclaredRuntimeIdentitySlot) {
			t.Fatalf("replay arguments carry a runtime identity: %q", arguments)
		}
	}
	return slices.Clone(arguments)
}

func containsString(values []string, want string) bool {
	return slices.Contains(values, want)
}

// reviewShellWords splits a printed command line the way a POSIX shell would
// for the quoting reviewTransitionShellWord produces: single quotes and
// backslash escapes outside quotes.
func reviewShellWords(t *testing.T, line string) []string {
	t.Helper()
	words := []string{}
	var current strings.Builder
	inWord, quoted, escaped := false, false, false
	for _, r := range line {
		switch {
		case escaped:
			current.WriteRune(r)
			escaped = false
		case quoted:
			if r == '\'' {
				quoted = false
			} else {
				current.WriteRune(r)
			}
		case r == '\'':
			quoted, inWord = true, true
		case r == '\\':
			escaped, inWord = true, true
		case r == ' ' || r == '\t' || r == '\n':
			if inWord {
				words = append(words, current.String())
				current.Reset()
				inWord = false
			}
		default:
			current.WriteRune(r)
			inWord = true
		}
	}
	if quoted || escaped {
		t.Fatalf("printed command does not close its quoting: %q", line)
	}
	if inWord {
		words = append(words, current.String())
	}
	return words
}

// ---------------------------------------------------------------------------
// Review commands, mode and seams
// ---------------------------------------------------------------------------

// reviewModeHome points HOME and USERPROFILE at a fresh temp directory for
// this test. Tests that use it cannot run in parallel.
func reviewModeHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

// reviewEnabledHome is reviewModeHome with receipt-driven review turned on
// globally in the sandboxed home.
func reviewEnabledHome(t *testing.T) string {
	t.Helper()
	home := reviewModeHome(t)
	now := time.Now().UTC()
	if err := state.Write(home, state.InstallState{RDDMode: string(reviewtransaction.RDDModeOn), RDDModeRecordedAt: &now}); err != nil {
		t.Fatalf("enable review mode for this test: %v", err)
	}
	return home
}

// disableReviewForClone turns review off for repo's clone scope.
func disableReviewForClone(t *testing.T, repo string) {
	t.Helper()
	var output bytes.Buffer
	if err := RunReviewMode([]string{"disable", "--cwd", repo, "--scope", "clone", "--json"}, &output); err != nil {
		t.Fatalf("disable review for clone: %v\n%s", err, output.String())
	}
	result := decodeReviewModeResult(t, output.Bytes())
	if result.Status.Effective != reviewtransaction.RDDModeOff {
		t.Fatalf("effective review mode = %q, want %q", result.Status.Effective, reviewtransaction.RDDModeOff)
	}
}

// enableReviewStopHookRDD turns review on globally under the current HOME.
func enableReviewStopHookRDD(t *testing.T, repo string) {
	t.Helper()
	if err := RunReviewMode([]string{"enable", "--cwd", repo, "--scope", "global"}, io.Discard); err != nil {
		t.Fatalf("enable review mode: %v", err)
	}
}

// stubReviewConsole replaces the consent console for this test. The answer
// reader is shared across calls, so it is consumed once.
func stubReviewConsole(t *testing.T, interactive bool, answer string) *bytes.Buffer {
	t.Helper()
	output := &bytes.Buffer{}
	previous := reviewConsole
	reviewConsole = func() reviewConsentSession {
		return reviewConsentSession{Interactive: interactive, Input: strings.NewReader(answer), Output: output}
	}
	t.Cleanup(func() { reviewConsole = previous })
	return output
}

// recordingProviderAdapter replaces the provider adapter with one that records
// every prompt and returns the scripted answers in order.
func recordingProviderAdapter(t *testing.T, answers ...func() ([]byte, error)) *[][]byte {
	t.Helper()
	prompts := &[][]byte{}
	previous := reviewProviderAdapterFor
	reviewProviderAdapterFor = func(_ reviewerprovider.Contract, agent model.AgentID) (reviewerprovider.Adapter, error) {
		if agent != model.AgentClaudeCode {
			return nil, errors.New("unexpected runtime")
		}
		return providerTestAdapterFunc(func(_ context.Context, invocation reviewerprovider.Invocation) ([]byte, error) {
			*prompts = append(*prompts, invocation.Prompt())
			call := len(*prompts)
			if call > len(answers) {
				t.Fatalf("provider adapter called %d times, only %d answers scripted", call, len(answers))
			}
			return answers[call-1]()
		}), nil
	}
	t.Cleanup(func() { reviewProviderAdapterFor = previous })
	return prompts
}

func startFacadeReviewResult(t *testing.T, repo, lineage string) ReviewFacadeStartResult {
	t.Helper()
	var output bytes.Buffer
	if err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", lineage}, &output); err != nil {
		t.Fatalf("review start: %v\n%s", err, output.String())
	}
	var result ReviewFacadeStartResult
	decodeStrictReviewJSON(t, output.Bytes(), &result)
	return result
}

func startReviewOperationFixture(t *testing.T, repo, lineage string) ReviewFacadeStartResult {
	t.Helper()
	output, err := runLegacyFacadeStartForTestBytes(t, []string{"--cwd", repo, "--lineage", lineage})
	if err != nil {
		t.Fatal(err)
	}
	var result ReviewFacadeStartResult
	decodeStrictReviewJSON(t, output, &result)
	return result
}

// runtimeBudgetRolePromptRequest is a minimal refuter request whose only
// evidence is path.txt with content.
func runtimeBudgetRolePromptRequest(content string) reviewProviderRefuterRequest {
	return reviewProviderRefuterRequest{
		Schema:           "lsh.review-provider-refuter-request/v1",
		LineageID:        "lineage",
		AuthorityVersion: "revision",
		TargetIdentity:   "target",
		SnapshotIdentity: "target",
		Claims:           []reviewtransaction.RefuterClaim{},
		Evidence:         []reviewProviderEvidence{{Path: "path.txt", Content: content}},
	}
}

// ---------------------------------------------------------------------------
// Stop hook
// ---------------------------------------------------------------------------

// reviewStopHookTestPayload builds a Stop hook event; extra keys override the
// defaults.
func reviewStopHookTestPayload(t *testing.T, sessionID, cwd string, stopHookActive bool, extra map[string]any) string {
	t.Helper()
	payload := map[string]any{
		"session_id":       sessionID,
		"transcript_path":  "/tmp/does-not-matter.jsonl",
		"cwd":              cwd,
		"hook_event_name":  "Stop",
		"stop_hook_active": stopHookActive,
	}
	for key, value := range extra {
		payload[key] = value
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("encode stop hook payload: %v", err)
	}
	return string(encoded)
}

// stageReviewStopHookCandidate leaves a high-risk candidate in repo.
func stageReviewStopHookCandidate(t *testing.T, repo string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatalf("write tracked.txt: %v", err)
	}
	writeReviewStartCandidate(t, repo, "service-token.ts", "export const token = 1;\n", 0o644)
}

func reviewStopHookStateFile(home, sessionID string) string {
	return filepath.Join(home, ".lsh", "review-stop-hook", "v1", sessionID+".json")
}

// ---------------------------------------------------------------------------
// Trees
// ---------------------------------------------------------------------------

// snapshotAuthorityTree concatenates every file under root in path order; it
// returns "" when root does not exist.
func snapshotAuthorityTree(t *testing.T, root string) string {
	t.Helper()
	if _, err := os.Lstat(root); errors.Is(err, fs.ErrNotExist) {
		return ""
	}
	contents := map[string][]byte{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		contents[relative] = data
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	paths := make([]string, 0, len(contents))
	for path := range contents {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	var tree strings.Builder
	for _, path := range paths {
		tree.WriteString(path)
		tree.WriteByte('\n')
		tree.Write(contents[path])
		tree.WriteString("\n---\n")
	}
	return tree.String()
}

// snapshotTree records the mode and content digest of every entry under root,
// without following symlinks.
func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		switch {
		case info.IsDir():
			tree[relative] = fmt.Sprintf("dir:%o", info.Mode().Perm())
		case info.Mode()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			tree[relative] = "symlink:" + target
		default:
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			digest := sha256.Sum256(data)
			tree[relative] = fmt.Sprintf("%o:%s", info.Mode().Perm(), hex.EncodeToString(digest[:]))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot tree %q: %v", root, err)
	}
	return tree
}

// ---------------------------------------------------------------------------
// Doctor
// ---------------------------------------------------------------------------

// setStdioProbeForTest makes every engram stdio probe return err.
func setStdioProbeForTest(t *testing.T, err error) {
	t.Helper()
	previous := engramProbeStdioFn
	engramProbeStdioFn = func(context.Context, time.Duration, string, ...string) error { return err }
	t.Cleanup(func() { engramProbeStdioFn = previous })
}

// writeDoctorEngramConfig writes a compact .claude.json with one engram MCP
// server entry and returns its path.
func writeDoctorEngramConfig(t *testing.T, homeDir, command string, args []string) string {
	t.Helper()
	quoted := make([]string, len(args))
	for index, arg := range args {
		quoted[index] = fmt.Sprintf("%q", arg)
	}
	body := fmt.Sprintf(`{"mcpServers":{"engram":{"command":%q,"args":[%s]}}}`, command, strings.Join(quoted, ","))
	path := filepath.Join(homeDir, ".claude.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

// doctorStdioConfig returns a home with an engram stdio config and the agent
// list to check. It does not set HOME.
func doctorStdioConfig(t *testing.T) (string, []string) {
	t.Helper()
	home := t.TempDir()
	writeDoctorEngramConfig(t, home, "engram", []string{"mcp", "--tools=agent"})
	return home, []string{"claude-code"}
}
