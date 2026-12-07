package organicruntime_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// organicRepository is a seeded worktree with a bare remote holding main.
type organicRepository struct {
	worktree     string
	bare         string
	baseRevision string
}

// k8GitSetup are the commands that make a fresh repository usable without
// touching the developer's own git configuration.
var k8GitSetup = [][]string{
	{"init", "--quiet", "--initial-branch=main", "."},
	{"config", "user.name", "Organic E2E"},
	{"config", "user.email", "organic-e2e@example.invalid"},
	{"config", "commit.gpgsign", "false"},
}

func k8MustGit(t *testing.T, repo string, args ...string) string {
	t.Helper()
	out, err := organicGitOutput(context.Background(), repo, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// initOrganicRepository seeds one commit on main and publishes it to a bare
// remote, so delivery journeys have something to compare-and-swap against.
func initOrganicRepository(t *testing.T) organicRepository {
	t.Helper()
	repo := t.TempDir()
	for _, step := range k8GitSetup {
		k8MustGit(t, repo, step...)
	}
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("organic runtime\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	k8MustGit(t, repo, "add", "--", "tracked.txt")
	k8MustGit(t, repo, "commit", "-q", "-m", "test: seed the organic repository")
	base := k8MustGit(t, repo, "rev-parse", "HEAD")

	bare := filepath.Join(t.TempDir(), "origin.git")
	k8MustGit(t, repo, "init", "--bare", "--quiet", bare)
	k8MustGit(t, repo, "remote", "add", "origin", bare)
	k8MustGit(t, repo, "push", "--quiet", "--set-upstream", "origin", "main:refs/heads/main")
	k8RequireOnlyMainRef(t, bare)
	return organicRepository{worktree: repo, bare: bare, baseRevision: base}
}

// initOrganicCurrentUnbornRepository is a configured repository without any
// commit or remote.
func initOrganicCurrentUnbornRepository(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	for _, step := range k8GitSetup {
		k8MustGit(t, repo, step...)
	}
	return repo
}

func organicGitOutput(parent context.Context, repo string, args ...string) (string, error) {
	return k8RunGit(parent, slices.Concat([]string{"-C", repo}, args), fmt.Sprintf("git -C %q %v", repo, args))
}

func organicBareGitOutput(parent context.Context, bare string, args ...string) (string, error) {
	return k8RunGit(parent, slices.Concat([]string{"--git-dir=" + bare}, args), fmt.Sprintf("git --git-dir=%q %v", bare, args))
}

func k8RunGit(parent context.Context, args []string, label string) (string, error) {
	ctx, cancel := context.WithTimeout(parent, organicLocalTimeout)
	defer cancel()
	cmd := organicCommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s: %w\n%s", label, err, out)
	}
	return strings.TrimSpace(string(out)), nil
}

// sameOrganicDirectory compares directory identity, not spelling.
func sameOrganicDirectory(left, right string) bool {
	leftInfo, err := os.Stat(left)
	if err != nil || !leftInfo.IsDir() {
		return false
	}
	rightInfo, err := os.Stat(right)
	if err != nil || !rightInfo.IsDir() {
		return false
	}
	return os.SameFile(leftInfo, rightInfo)
}

func k8RequireOnlyMainRef(t *testing.T, bare string) {
	t.Helper()
	refs, err := organicBareGitOutput(context.Background(), bare, "for-each-ref", "--format=%(refname)")
	if err != nil {
		t.Fatal(err)
	}
	if refs != "refs/heads/main" {
		t.Fatalf("bare repository refs = %q, want only refs/heads/main", refs)
	}
}

// organicHarness drives the built lsh binary against one repository with an
// isolated HOME.
type organicHarness struct {
	t    *testing.T
	repo organicRepository
	home string
}

func newOrganicHarness(t *testing.T) *organicHarness {
	t.Helper()
	return k8NewHarness(t, initOrganicRepository(t))
}

func newOrganicHarnessForWorktree(t *testing.T, worktree string) *organicHarness {
	t.Helper()
	return k8NewHarness(t, organicRepository{worktree: worktree})
}

// k8NewHarness opts review in globally, so journeys never depend on the
// default and the kill-switch journeys have a persisted ON to override.
func k8NewHarness(t *testing.T, repo organicRepository) *organicHarness {
	t.Helper()
	h := &organicHarness{t: t, repo: repo, home: t.TempDir()}
	payload := h.gentle("review", "mode", "enable", "--cwd", repo.worktree, "--scope", "global", "--json")
	mode := h.k8DecodeMode(payload)
	if mode.Status.Effective != organicModeOn {
		t.Fatalf("global opt-in left review off: %#v", mode)
	}
	return h
}

// organicEnvironment builds a child environment from nothing, so the
// developer's own configuration and review mode never leak into a journey.
func organicEnvironment(home string) []string {
	env := []string{
		"HOME=" + home,
		"USERPROFILE=" + home,
		"XDG_CONFIG_HOME=" + filepath.Join(home, ".config"),
		"XDG_DATA_HOME=" + filepath.Join(home, ".local", "share"),
		"XDG_STATE_HOME=" + filepath.Join(home, ".local", "state"),
		"XDG_CACHE_HOME=" + filepath.Join(home, ".cache"),
		"PATH=" + os.Getenv("PATH"),
		"LC_ALL=C",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0",
		// CI keeps the one-time consent question non-interactive.
		"CI=1",
	}
	for _, name := range []string{"SYSTEMROOT", "TMPDIR"} {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	return env
}

func (h *organicHarness) environment() []string {
	return organicEnvironment(h.home)
}

func runOrganicCommand(t *testing.T, binary, dir string, environment []string, args ...string) (string, string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), organicLocalTimeout)
	defer cancel()
	cmd := organicCommandContext(ctx, binary, args...)
	cmd.Dir = dir
	cmd.Env = environment
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func (h *organicHarness) gentle(args ...string) []byte {
	h.t.Helper()
	stdout, stderr, err := h.gentleAllowFailure(args...)
	if err != nil {
		h.t.Fatalf("lsh %v: %v\nstdout:\n%s\nstderr:\n%s", args, err, stdout, stderr)
	}
	return []byte(stdout)
}

func (h *organicHarness) gentleAllowFailure(args ...string) (string, string, error) {
	h.t.Helper()
	return runOrganicCommand(h.t, organicBinary, h.repo.worktree, h.environment(), args...)
}

func (h *organicHarness) git(args ...string) string {
	h.t.Helper()
	return k8MustGit(h.t, h.repo.worktree, args...)
}

func (h *organicHarness) bareGit(args ...string) string {
	h.t.Helper()
	out, err := organicBareGitOutput(context.Background(), h.repo.bare, args...)
	if err != nil {
		h.t.Fatal(err)
	}
	return out
}

// commonDir resolves the repository the way the product does.
func (h *organicHarness) commonDir() string {
	h.t.Helper()
	dir := h.git("rev-parse", "--git-common-dir")
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(h.repo.worktree, dir)
	}
	resolved, err := filepath.EvalSymlinks(filepath.Clean(dir))
	if err != nil {
		h.t.Fatal(err)
	}
	return resolved
}

func (h *organicHarness) k8LshPath(parts ...string) string {
	return filepath.Join(append([]string{h.commonDir(), "lsh"}, parts...)...)
}

// writeFiles writes and indexes each file; a new file only joins a
// candidate once git knows about it.
func (h *organicHarness) writeFiles(files map[string]string) {
	h.t.Helper()
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	for _, path := range paths {
		target := filepath.Join(h.repo.worktree, path)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			h.t.Fatal(err)
		}
		if err := os.WriteFile(target, []byte(files[path]), 0o644); err != nil {
			h.t.Fatal(err)
		}
	}
	for _, path := range paths {
		h.git("add", "--", path)
	}
}

// writeJSON keeps review inputs outside the repository so they never join
// the candidate.
func (h *organicHarness) writeJSON(name string, value any) string {
	h.t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		h.t.Fatal(err)
	}
	path := filepath.Join(h.t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		h.t.Fatal(err)
	}
	return path
}

// runActor re-executes the test binary as an implementing actor.
func (h *organicHarness) runActor(role, path, body, message, marker string) {
	h.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), organicLocalTimeout)
	defer cancel()
	cmd := organicCommandContext(ctx, os.Args[0])
	cmd.Dir = h.repo.worktree
	cmd.Env = append(h.environment(),
		organicActorRoleEnvironment+"="+role,
		organicActorRepoEnvironment+"="+h.repo.worktree,
		organicActorPathEnvironment+"="+path,
		organicActorBodyEnvironment+"="+body,
		organicActorMessageEnvironment+"="+message,
		organicActorBinaryEnvironment+"="+organicBinary,
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		h.t.Fatalf("%s actor: %v\nstdout:\n%s\nstderr:\n%s", role, err, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), marker) {
		h.t.Fatalf("%s actor did not report %q: %s", role, marker, stdout.String())
	}
}

func (h *organicHarness) k8DecodeMode(payload []byte) k8ModeResult {
	h.t.Helper()
	var mode k8ModeResult
	if err := json.Unmarshal(payload, &mode); err != nil {
		h.t.Fatalf("decode review mode: %v\n%s", err, payload)
	}
	return mode
}

// startReview runs `review start` and remembers the status selectors it
// was given.
func (h *organicHarness) startReview(lineage string, extra ...string) (organicStartResult, string) {
	h.t.Helper()
	args := []string{"review", "start", "--cwd", h.repo.worktree}
	if lineage != "" {
		args = append(args, "--lineage", lineage)
	}
	args = append(args, extra...)
	stdout, stderr, err := h.gentleAllowFailure(args...)
	if err != nil {
		h.t.Fatalf("review start %v: %v\nstdout:\n%s\nstderr:\n%s", args, err, stdout, stderr)
	}
	var started organicStartResult
	if err := json.Unmarshal([]byte(stdout), &started); err != nil {
		h.t.Fatalf("decode review start: %v\n%s", err, stdout)
	}
	started.selectors = k8StatusSelectors(extra)
	return started, stderr
}

// k8StatusSelectors keeps the start arguments that also select a status
// target and drops everything else.
func k8StatusSelectors(extra []string) []string {
	var kept []string
	for i := 0; i < len(extra); i++ {
		switch extra[i] {
		case "--base-ref", "--projection":
			if i+1 < len(extra) {
				kept = append(kept, extra[i], extra[i+1])
				i++
			}
		case "--committed-only", "--workspace-overlay":
			kept = append(kept, extra[i])
		}
	}
	return kept
}

// k8AcknowledgementSelectors derives the status selectors for a start
// result, preferring the ones recorded at start.
func k8AcknowledgementSelectors(started organicStartResult) []string {
	if len(started.selectors) > 0 {
		return started.selectors
	}
	switch {
	case started.TargetMode == "base-diff" && started.BaseTree != "":
		return []string{"--base-ref", started.BaseTree, "--committed-only"}
	case started.TargetMode == "base-workspace-overlay" && started.BaseTree != "":
		selectors := []string{"--base-ref", started.BaseTree, "--workspace-overlay"}
		if started.Projection == "staged" {
			selectors = append(selectors, "--projection", "staged")
		}
		return selectors
	case started.TargetMode == "current-changes" && started.Projection == "staged":
		return []string{"--projection", "staged"}
	}
	return nil
}

func k8TargetIdentity(started organicStartResult) string {
	if started.TargetIdentity != "" {
		return started.TargetIdentity
	}
	return started.RepositoryCtx.TargetIdentity
}

// captureReviewerResult binds a reviewer result to the frozen candidate via
// preflight and submits it, returning the raw outcome.
func (h *organicHarness) captureReviewerResult(lineage string, started organicStartResult, order int, result k8ReviewerResult) (string, string, error) {
	h.t.Helper()
	lens := started.SelectedLenses[order]
	binding := []string{
		"review", "capture-result", "--cwd", h.repo.worktree,
		"--lineage", lineage, "--target", k8TargetIdentity(started),
		"--lens", lens, "--order", strconv.Itoa(order),
	}
	var preflight k8CapturePreflight
	if err := json.Unmarshal(h.gentle(slices.Concat(binding, []string{"--preflight"})...), &preflight); err != nil {
		h.t.Fatalf("decode capture-result preflight for %s: %v", lens, err)
	}
	paths := make([]string, 0, len(preflight.ChangedPathManifest))
	for _, entry := range preflight.ChangedPathManifest {
		paths = append(paths, entry.Path)
	}
	result.SubjectHash = preflight.ArtifactSubject.SubjectHash
	result.Inspection = &k8Inspection{Status: "completed", Paths: paths}
	input := h.writeJSON(fmt.Sprintf("reviewer-%d.json", order), result)
	return h.gentleAllowFailure(slices.Concat(binding, []string{"--input", input})...)
}

// approveReview submits a clean result for every selected lens and proves
// the approved review can be acknowledged once and then leaves nothing.
func (h *organicHarness) approveReview(lineage string, started organicStartResult) organicFinalizeResult {
	h.t.Helper()
	var finalized organicFinalizeResult
	if len(started.SelectedLenses) == 0 {
		finalized = organicFinalizeResult{
			LineageID:       lineage,
			State:           started.State,
			Action:          started.Action,
			Acknowledgement: started.Acknowledgement,
		}
	} else {
		var last string
		for order, lens := range started.SelectedLenses {
			stdout, stderr, err := h.captureReviewerResult(lineage, started, order, k8ReviewerResult{
				Lens:     lens,
				Findings: []k8Finding{},
				Evidence: []string{"inspected every frozen candidate path for " + lens},
			})
			if err != nil {
				h.t.Fatalf("capture reviewer result for %s: %v\n%s", lens, err, stderr)
			}
			last = stdout
		}
		if err := json.Unmarshal([]byte(last), &finalized); err != nil {
			h.t.Fatalf("decode terminal reviewer capture: %v\n%s", err, last)
		}
	}
	finalized.selectors = k8AcknowledgementSelectors(started)
	h.assertReviewAcknowledgedAndBurned(lineage, finalized)
	return finalized
}

// assertReviewAcknowledgedAndBurned pins the terminal ownership boundary:
// an approved review offers exactly one acknowledgement, refuses a wrong
// binding, accepts the exact one once, and then holds no authority.
func (h *organicHarness) assertReviewAcknowledgedAndBurned(lineage string, finalized organicFinalizeResult) {
	h.t.Helper()
	if finalized.State != organicStateApproved {
		h.t.Fatalf("review %q finalized as %q, want %q: %#v", lineage, finalized.State, organicStateApproved, finalized)
	}
	if finalized.ReceiptPath != "" {
		h.t.Fatalf("approved review %q retained receipt path %q", lineage, finalized.ReceiptPath)
	}
	tokens := h.organicAcknowledgementArguments(finalized.Acknowledgement, lineage)
	h.k8RequireRestartedAcknowledgement(lineage, finalized)

	wrong := slices.Clone(tokens)
	forged := strings.Repeat("0", 64)
	if finalized.Acknowledgement.Arguments[4].Value == forged {
		forged = strings.Repeat("1", 64)
	}
	wrong[len(wrong)-1] = "--token=" + forged
	if _, _, err := h.gentleAllowFailure(slices.Concat([]string{"review", "acknowledge-approved"}, wrong)...); err == nil {
		h.t.Fatal("wrong acknowledgement binding burned authority")
	}
	h.k8RequireRestartedAcknowledgement(lineage, finalized)

	exact := slices.Concat([]string{"review", "acknowledge-approved"}, tokens)
	if _, stderr, err := h.gentleAllowFailure(exact...); err != nil {
		h.t.Fatalf("exact acknowledgement failed: %v\n%s", err, stderr)
	}
	if _, _, err := h.gentleAllowFailure(exact...); err == nil {
		h.t.Fatal("replayed acknowledgement recreated or burned authority")
	}

	authority := h.k8AuthorityDir(lineage)
	if _, err := os.Stat(authority); !errors.Is(err, fs.ErrNotExist) {
		h.t.Fatalf("approved review %q retained authority after acknowledgement at %q: %v", lineage, authority, err)
	}
}

func (h *organicHarness) k8AuthorityDir(lineage string) string {
	return h.k8LshPath("review-transactions", "v2", lineage)
}

// k8RequireRestartedAcknowledgement asks a fresh status for the approved
// lineage and requires the same acknowledgement the closure returned.
func (h *organicHarness) k8RequireRestartedAcknowledgement(lineage string, finalized organicFinalizeResult) {
	h.t.Helper()
	args := slices.Concat([]string{
		"review", "status", "--cwd", h.repo.worktree, "--contract", k8ReviewContract,
		"--lineage", lineage, "--next-transition",
	}, finalized.selectors)
	payload := h.gentle(args...)
	var status k8ProviderStatus
	if err := json.Unmarshal(payload, &status); err != nil {
		h.t.Fatalf("decode approved acknowledgement STATUS: %v\n%s", err, payload)
	}
	next := status.NextTransition
	if status.Authority.LineageID != lineage || status.Authority.State != organicStateApproved ||
		status.Authority.Revision == "" || next == nil || next.Kind != "execute" ||
		next.ReasonCode != "approved_acknowledgement_required" || next.Execute == nil {
		h.t.Fatalf("approved acknowledgement STATUS = %#v", status)
	}
	h.organicAcknowledgementArguments(next.Execute, lineage)
	got, want := next.Execute, finalized.Acknowledgement
	if got.Operation != want.Operation || len(got.Arguments) != len(want.Arguments) {
		h.t.Fatalf("acknowledgement restart = %#v, want %#v", got, want)
	}
	for i := range want.Arguments {
		if got.Arguments[i] != want.Arguments[i] {
			h.t.Fatalf("acknowledgement restart argument %d = %#v, want %#v", i, got.Arguments[i], want.Arguments[i])
		}
	}
}

// organicAcknowledgementArguments checks the exact v2 acknowledgement shape and
// returns its five CLI tokens in order.
func (h *organicHarness) organicAcknowledgementArguments(execute *k8Execute, lineage string) []string {
	h.t.Helper()
	names := []string{"cwd", "lineage", "target", "expected-revision", "token"}
	if execute == nil || execute.Operation != "review.acknowledge-approved" || len(execute.Arguments) != len(names) {
		h.t.Fatalf("acknowledgement execution = %#v, want exact v2 acknowledgement", execute)
	}
	tokens := make([]string, 0, len(names))
	for i, argument := range execute.Arguments {
		if argument.Name != names[i] || argument.Value == "" || argument.Token == "" {
			h.t.Fatalf("acknowledgement argument %d = %#v, want named non-empty %q argument", i, argument, names[i])
		}
		tokens = append(tokens, argument.Token)
	}
	// The harness may hold a symlinked temporary path while the product
	// reports the canonical one, so the worktree is compared by identity.
	arguments := execute.Arguments
	if !sameOrganicDirectory(arguments[0].Value, h.repo.worktree) || arguments[1].Value != lineage ||
		len(arguments[4].Value) != 64 || !strings.HasPrefix(arguments[4].Token, "--token=") {
		h.t.Fatalf("acknowledgement binding = %#v, want exact repo/lineage and canonical token", arguments)
	}
	return tokens
}

func (h *organicHarness) assertInvalidatedUnmanagedGate(gate k8GateResult) {
	h.t.Helper()
	if gate.Schema != organicGateSchema || gate.Allowed || gate.Result != "invalidated" || gate.Delivery != "unmanaged" {
		h.t.Fatalf("delivery gate = %#v, want invalidated/unmanaged informational result", gate)
	}
	if gate.Action != "repository-policy" {
		h.t.Fatalf("delivery gate action = %q, want repository-policy", gate.Action)
	}
}

func (h *organicHarness) k8GateArguments(gate string, extra []string) []string {
	return slices.Concat([]string{"review", "validate", "--cwd", h.repo.worktree, "--gate", gate}, extra)
}

func (h *organicHarness) gate(gate string, extra ...string) k8GateResult {
	h.t.Helper()
	payload := h.gentle(h.k8GateArguments(gate, extra)...)
	var result k8GateResult
	if err := json.Unmarshal(payload, &result); err != nil {
		h.t.Fatalf("decode review validate: %v\n%s", err, payload)
	}
	return result
}

// gateAllowFailure ignores the exit status and reads the first JSON value
// the gate printed.
func (h *organicHarness) gateAllowFailure(gate string, extra ...string) k8GateResult {
	h.t.Helper()
	stdout, _, _ := h.gentleAllowFailure(h.k8GateArguments(gate, extra)...)
	var result k8GateResult
	if err := json.NewDecoder(strings.NewReader(stdout)).Decode(&result); err != nil {
		h.t.Fatalf("decode denied review validate: %v\n%s", err, stdout)
	}
	return result
}

func (h *organicHarness) disableReview() k8ModeResult {
	h.t.Helper()
	return h.k8DecodeMode(h.gentle("review", "mode", "disable", "--cwd", h.repo.worktree, "--scope", "clone", "--json"))
}

// enableReview clears the clone's OFF so the fixture's global ON applies.
func (h *organicHarness) enableReview() k8ModeResult {
	h.t.Helper()
	return h.k8DecodeMode(h.gentle("review", "mode", "enable", "--cwd", h.repo.worktree, "--scope", "clone", "--json"))
}

func harnessCorrectionStatus(t *testing.T, h *organicHarness, lineage string) k8CorrectionStatus {
	t.Helper()
	payload := h.gentle("review", "status", "--cwd", h.repo.worktree, "--lineage", lineage,
		"--contract", k8ReviewContract, "--next-transition")
	var status k8CorrectionStatus
	if err := json.Unmarshal(payload, &status); err != nil {
		t.Fatalf("decode correction status: %v\n%s", err, payload)
	}
	return status
}

// reviewModeGenerations lists the compare-and-swap generations of the
// stored review mode.
func (h *organicHarness) reviewModeGenerations() []string {
	h.t.Helper()
	entries, err := os.ReadDir(h.k8LshPath("review-mode", "rar-authority", "v1", "rdd-mode"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		h.t.Fatal(err)
	}
	var generations []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "gen-") {
			generations = append(generations, entry.Name())
		}
	}
	slices.Sort(generations)
	return generations
}

func (h *organicHarness) assertNoSDDArtifacts() {
	h.t.Helper()
	root := h.k8LshPath()
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		h.t.Fatal(err)
	}
	for _, entry := range entries {
		name := strings.ToLower(entry.Name())
		if strings.HasPrefix(name, "sdd-") || name == "sdd" || name == "trace" || name == "evaluation" {
			h.t.Fatalf("organic implementation created forbidden SDD/trace/evaluation artifact %q", filepath.Join(root, entry.Name()))
		}
	}
}

func (h *organicHarness) assertOnlyMainRef() {
	h.t.Helper()
	k8RequireOnlyMainRef(h.t, h.repo.bare)
}

func k8LeasePush(expected string) []string {
	return []string{"push", "--quiet", "--force-with-lease=refs/heads/main:" + expected, "origin", "HEAD:refs/heads/main"}
}

// pushWithLease publishes HEAD with an ordinary compare-and-swap.
func (h *organicHarness) pushWithLease(expected string) {
	h.t.Helper()
	h.git(k8LeasePush(expected)...)
	remote := h.bareGit("rev-parse", "refs/heads/main")
	local := h.git("rev-parse", "HEAD")
	if remote != local {
		h.t.Fatalf("remote ref = %s, want the delivered candidate %s", remote, local)
	}
}

// assertStaleLeaseIsRejected needs a fresh commit to publish, otherwise git
// never consults the lease.
func (h *organicHarness) assertStaleLeaseIsRejected(stale string) {
	h.t.Helper()
	before := h.bareGit("rev-parse", "refs/heads/main")
	h.writeFiles(map[string]string{"docs/lease-probe.md": "lease probe\n"})
	h.git("commit", "-q", "-m", "test: probe the publication lease")
	if _, err := organicGitOutput(context.Background(), h.repo.worktree, k8LeasePush(stale)...); err == nil {
		h.t.Fatal("a stale compare-and-swap lease was accepted")
	}
	if after := h.bareGit("rev-parse", "refs/heads/main"); after != before {
		h.t.Fatalf("a rejected compare-and-swap still moved the remote: %s -> %s", before, after)
	}
	h.git("reset", "--quiet", "--hard", before)
}

func (h *organicHarness) assertRemoteBlob(path, body string) {
	h.t.Helper()
	entry := h.bareGit("ls-tree", "refs/heads/main", "--", path)
	if entry == "" {
		h.t.Fatalf("delivered path %q is absent from the remote tree", path)
	}
	fields := strings.Fields(entry)
	if len(fields) < 3 {
		h.t.Fatalf("unreadable remote tree entry %q", entry)
	}
	if fields[0] != "100644" {
		h.t.Fatalf("delivered mode = %q, want 100644", fields[0])
	}
	want := strings.TrimRight(body, "\n")
	if blob := h.bareGit("cat-file", "blob", fields[2]); blob != want {
		h.t.Fatalf("delivered blob content differs:\nwant:\n%s\ngot:\n%s", want, blob)
	}
	remote := h.bareGit("rev-parse", "refs/heads/main^{tree}")
	local := h.git("rev-parse", "HEAD^{tree}")
	if remote != local {
		h.t.Fatalf("delivered tree = %s, want the reviewed tree %s", remote, local)
	}
}

// organicLines renders count numbered lines with the given prefix.
func organicLines(prefix string, count int) string {
	var b strings.Builder
	for i := 1; i <= count; i++ {
		fmt.Fprintf(&b, "%s %03d\n", prefix, i)
	}
	return b.String()
}

// organicMechanicalFiles is a large, purely mechanical source change.
func organicMechanicalFiles(files, linesPerFile int) map[string]string {
	out := make(map[string]string, files)
	for i := 1; i <= files; i++ {
		var b strings.Builder
		b.WriteString("package mechanical\n\n")
		for line := 1; line <= linesPerFile; line++ {
			fmt.Fprintf(&b, "// mechanical line %03d\n", line)
		}
		out[fmt.Sprintf("internal/mechanical/unit%02d.go", i)] = b.String()
	}
	return out
}

// organicLimitSource is a small source file whose Limit returns the wrong
// terminal value.
func organicLimitSource() string {
	var b strings.Builder
	b.WriteString("package feature\n\n")
	for note := 1; note <= 12; note++ {
		fmt.Fprintf(&b, "// Limit documents the bounded terminal value, note %02d.\n", note)
	}
	b.WriteString("func Limit() int {\n\treturn -1\n}\n")
	return b.String()
}
