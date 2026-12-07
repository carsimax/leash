package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/statecoord"
)

// ===========================================================================
// A. Deleted working directory (#2148)
//
// A Node.js child resolves its cwd while bootstrapping and dies with ENOENT
// (uv_cwd) when its parent sits in a directory that was removed. Every entry
// point that runs a command must hand the child a directory that exists. The
// tests below re-run this test binary as that child.
// ===========================================================================

// TestHelperProcessGetwd is the child side of the deleted-cwd tests. It does
// nothing unless LSH_WANT_GETWD_HELPER=1; then it reports whether os.Getwd
// works and exits. helperGetwdArgv selects it by this exact name.
func TestHelperProcessGetwd(t *testing.T) {
	if os.Getenv("LSH_WANT_GETWD_HELPER") != "1" {
		return
	}
	if _, err := os.Getwd(); err != nil {
		fmt.Fprintf(os.Stderr, "getwd failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintln(os.Stdout, "child working directory is valid")
	os.Exit(0)
}

// helperGetwdArgv returns the argv that re-runs this binary as the getwd
// child, and exports the variable that arms it.
func helperGetwdArgv(t *testing.T) []string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("resolve test binary: %v", err)
	}
	t.Setenv("LSH_WANT_GETWD_HELPER", "1")
	return []string{exe, "-test.run=^TestHelperProcessGetwd$"}
}

// chdirIntoDeletedDir moves the process into a directory and then removes
// it. t.Chdir puts the original cwd back when the test ends.
func chdirIntoDeletedDir(t *testing.T) {
	t.Helper()
	gone := filepath.Join(t.TempDir(), "gone")
	if err := os.Mkdir(gone, 0o755); err != nil {
		t.Fatalf("create soon-deleted dir: %v", err)
	}
	t.Chdir(gone)
	if err := os.Remove(gone); err != nil {
		t.Fatalf("remove current dir: %v", err)
	}
}

func TestExecuteCommandSurvivesDeletedWorkingDirectory(t *testing.T) {
	argv := helperGetwdArgv(t)
	chdirIntoDeletedDir(t)
	if err := executeCommand(argv[0], argv[1:]...); err != nil {
		t.Fatalf("executeCommand from a deleted cwd: %v", err)
	}
}

func TestCodeGraphInitSurvivesDeletedWorkingDirectory(t *testing.T) {
	argv := helperGetwdArgv(t)
	chdirIntoDeletedDir(t)
	if err := codeGraphInit(argv[0], argv[1:]...); err != nil {
		t.Fatalf("codeGraphInit from a deleted cwd: %v", err)
	}
}

func TestCodeGraphHomeRunnerSurvivesDeletedWorkingDirectory(t *testing.T) {
	argv := helperGetwdArgv(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("no home directory available: %v", err)
	}
	chdirIntoDeletedDir(t)
	// homeDir equals the current HOME, so the runner keeps the inherited
	// environment and the child still sees LSH_WANT_GETWD_HELPER.
	if err := (codeGraphHomeRunner{homeDir: home}).Run(argv[0], argv[1:]...); err != nil {
		t.Fatalf("codeGraphHomeRunner.Run from a deleted cwd: %v", err)
	}
}

func TestDefaultGoEnvSurvivesDeletedWorkingDirectory(t *testing.T) {
	if testing.Short() {
		t.Skip("requires the real go toolchain")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skipf("go toolchain not on PATH: %v", err)
	}
	chdirIntoDeletedDir(t)
	if _, err := defaultGoEnv("GOBIN"); err != nil {
		t.Fatalf("defaultGoEnv from a deleted cwd: %v", err)
	}
}

// ===========================================================================
// B. An engram deadline is reported as a deadline (#3068)
// ===========================================================================

// errProbeAnsweredWrong is a stdio probe failure that is not a timeout.
type errProbeAnsweredWrong struct{}

func (errProbeAnsweredWrong) Error() string {
	return "engram mcp exited without answering initialize"
}

var errStdioProbeTest error = errProbeAnsweredWrong{}

func TestEngramDeadlineIsReportedAsADeadline(t *testing.T) {
	t.Setenv(engramHealthEnvVar, "")
	setStdioProbeForTest(t, context.DeadlineExceeded)
	home, agents := doctorStdioConfig(t)

	got := checkEngramReachable(context.Background(), home, agents)
	if got.Status != CheckStatusFail {
		t.Fatalf("status = %v, want fail", got.Status)
	}
	if strings.Contains(got.Detail, "handshake failed") {
		t.Fatalf("a deadline is reported as a handshake failure: %q", got.Detail)
	}
	if !strings.Contains(got.Detail, "did not answer within") {
		t.Fatalf("detail %q does not say engram did not answer in time", got.Detail)
	}
	if got.Remedy == nil {
		t.Fatal("deadline failure has no remedy")
	}
	if strings.Contains(got.Remedy.Description, "command and arguments") {
		t.Fatalf("deadline remedy blames the command line: %q", got.Remedy.Description)
	}
	if !strings.Contains(got.Remedy.Description, "timeout") {
		t.Fatalf("deadline remedy %q does not mention the timeout", got.Remedy.Description)
	}
}

func TestEngramNonDeadlineFailureKeepsItsRemedy(t *testing.T) {
	if errors.Is(errStdioProbeTest, context.DeadlineExceeded) {
		t.Fatal("fixture error must not look like a deadline")
	}
	t.Setenv(engramHealthEnvVar, "")
	setStdioProbeForTest(t, errStdioProbeTest)
	home, agents := doctorStdioConfig(t)

	got := checkEngramReachable(context.Background(), home, agents)
	if got.Status != CheckStatusFail {
		t.Fatalf("status = %v, want fail", got.Status)
	}
	if !strings.Contains(got.Detail, "handshake failed") {
		t.Fatalf("detail %q does not report a handshake failure", got.Detail)
	}
	if got.Remedy == nil || !strings.Contains(got.Remedy.Description, "command and arguments") {
		t.Fatalf("remedy = %+v, want one about the command and arguments", got.Remedy)
	}
}

// ===========================================================================
// C. Install-state lock (#3926 and lost-update re-reads)
// ===========================================================================

const regressionWriterDigest = "sha256:current-writer"

// mustInstallStateLockPath returns the install-state lock path for home. The
// lock it names is non-blocking and non-reentrant: while a test holds it, a
// production write in this process fails fast.
func mustInstallStateLockPath(t *testing.T, home string) string {
	t.Helper()
	path, err := statecoord.LockPath(home)
	if err != nil {
		t.Fatalf("install state lock path: %v", err)
	}
	return path
}

func acquireInstallStateLockForTest(t *testing.T, home string) *reviewtransaction.AuthorityFileLock {
	t.Helper()
	lock, err := reviewtransaction.AcquireAuthorityFileLock(mustInstallStateLockPath(t, home))
	if err != nil {
		t.Fatalf("acquire install state lock: %v", err)
	}
	return lock
}

// symlinkedHome returns a fresh link (in its own temp dir) pointing at real.
func symlinkedHome(t *testing.T, real string) string {
	t.Helper()
	link := filepath.Join(t.TempDir(), "home-link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatalf("symlink home: %v", err)
	}
	return link
}

func TestSyncStatePersistenceReReadsAfterLockContention(t *testing.T) {
	home := t.TempDir()
	held := acquireInstallStateLockForTest(t, home)

	err := persistSyncManagedAssetState(home, model.Selection{}, regressionWriterDigest)
	if err == nil || !strings.Contains(err.Error(), "acquire install state lock") {
		t.Fatalf("persist under contention = %v, want an acquire install state lock error", err)
	}
	if err := state.Write(home, state.InstallState{Persona: "concurrent"}); err != nil {
		t.Fatalf("concurrent state write: %v", err)
	}
	if err := held.Release(); err != nil {
		t.Fatalf("release lock: %v", err)
	}

	selection := model.Selection{CommunityTools: []model.CommunityToolID{model.CommunityToolCodeGraph}}
	if err := persistSyncManagedAssetState(home, selection, regressionWriterDigest); err != nil {
		t.Fatalf("persist after release: %v", err)
	}
	got, err := state.Read(home)
	if err != nil || got.Persona != "concurrent" || got.ManagedAssetDigest != regressionWriterDigest ||
		!got.CommunityToolsConfigured || len(got.CommunityTools) != 1 || got.CommunityTools[0] != "codegraph" {
		t.Fatalf("state after re-read persistence = %+v (err %v)", got, err)
	}
}

func TestSyncStatePersistenceRefusesCorruptLatestState(t *testing.T) {
	home := t.TempDir()
	if err := state.Write(home, state.InstallState{}); err != nil {
		t.Fatalf("seed state: %v", err)
	}
	if err := os.WriteFile(state.Path(home), []byte("{not valid json\n"), 0o644); err != nil {
		t.Fatalf("corrupt state: %v", err)
	}

	err := persistSyncManagedAssetState(home, model.Selection{}, regressionWriterDigest)
	if err == nil || !strings.Contains(err.Error(), "run `lsh install`") {
		t.Fatalf("persist over corrupt state = %v, want a run `lsh install` refusal", err)
	}
}

func TestInstallStatePersistenceMergesAgentsFromLatestState(t *testing.T) {
	home := t.TempDir()
	held := acquireInstallStateLockForTest(t, home)
	if err := state.Write(home, state.InstallState{InstalledAgents: []string{"claude-code"}, Persona: "concurrent"}); err != nil {
		t.Fatalf("concurrent state write: %v", err)
	}
	if err := held.Release(); err != nil {
		t.Fatalf("release lock: %v", err)
	}

	err := persistInstallState(home, state.InstallState{InstalledAgents: []string{"codex"}}, []string{"codex"},
		InstallFlags{Agents: []string{"codex"}}, regressionWriterDigest)
	if err != nil {
		t.Fatalf("persistInstallState: %v", err)
	}
	got, err := state.Read(home)
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	if !slices.Equal(got.InstalledAgents, []string{"claude-code", "codex"}) {
		t.Fatalf("installed agents = %q, want [claude-code codex]", got.InstalledAgents)
	}
	if got.Persona != "concurrent" || got.ManagedAssetDigest != regressionWriterDigest {
		t.Fatalf("persona/digest = %q/%q, want concurrent/%s", got.Persona, got.ManagedAssetDigest, regressionWriterDigest)
	}
}

// #3926: with HOME behind a symlink, enabling review globally must write the
// state. The O_NOFOLLOW walk used to receive the unresolved path and fail with
// "not a directory".
func TestReviewModeEnableAcceptsSymlinkedHome(t *testing.T) {
	real := t.TempDir()
	link := symlinkedHome(t, real)
	t.Setenv("HOME", link)
	t.Setenv("USERPROFILE", link)

	var output bytes.Buffer
	if err := RunReviewMode([]string{"enable", "--cwd", t.TempDir(), "--scope", "global", "--json"}, &output); err != nil {
		t.Fatalf("enable review through a symlinked home: %v\n%s", err, output.String())
	}
	got, err := state.Read(real)
	if err != nil {
		t.Fatalf("read state under the real home: %v", err)
	}
	if got.RDDMode != string(reviewtransaction.RDDModeOn) || got.RDDModeRecordedAt == nil {
		t.Fatalf("RDDMode = %q, recorded at %v; want on with a timestamp", got.RDDMode, got.RDDModeRecordedAt)
	}
}

func TestInstallStateLockPathStableAcrossStateDirCreation(t *testing.T) {
	real := t.TempDir()
	resolvedReal, err := filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatalf("resolve real home: %v", err)
	}
	link := symlinkedHome(t, real)

	before := mustInstallStateLockPath(t, link)
	if err := os.MkdirAll(filepath.Dir(state.Path(real)), 0o755); err != nil {
		t.Fatalf("create state dir: %v", err)
	}
	after := mustInstallStateLockPath(t, link)
	if want := state.Path(resolvedReal) + ".lock"; after != before || after != want {
		t.Fatalf("lock path before=%q after=%q, want both %q", before, after, want)
	}

	if _, err := statecoord.LockPath(filepath.Join(real, "missing-home")); err == nil {
		t.Fatal("lock path for a missing home succeeded, want a fail-closed error")
	}
}

// ===========================================================================
// D. Abandon while the kill switch is disabled (#2528, #3124)
// ===========================================================================

const staleReviewingLineage = "abandon-stale-reviewing"

// pristineReviewingCLIFixture starts a review in repo with no lens captured
// and then makes it stale against the live tree (#2528). It returns the
// record's revision and initial snapshot identity.
func pristineReviewingCLIFixture(t *testing.T, repo string) (revision, snapshotIdentity string) {
	t.Helper()
	stale := filepath.Join(repo, "stale.go")
	if err := os.WriteFile(stale, []byte("package stale\n"), 0o644); err != nil {
		t.Fatalf("write stale.go: %v", err)
	}
	runReviewCLIGit(t, repo, "add", "stale.go")
	runReviewCLIGit(t, repo, "commit", "-qm", "stale baseline")
	if err := os.WriteFile(stale, []byte("package stale\n\nvar Value = true\n"), 0o644); err != nil {
		t.Fatalf("modify stale.go: %v", err)
	}

	started := atomicStartV2(t, repo, staleReviewingLineage)
	store := atomicCompactStartStore(t, repo, started.LineageID)
	record, err := store.Load()
	if err != nil {
		t.Fatalf("load started lineage: %v", err)
	}
	// Dropping the candidate leaves the lineage stale against the worktree.
	if err := os.Remove(stale); err != nil {
		t.Fatalf("remove stale.go: %v", err)
	}
	return record.Revision, record.State.InitialSnapshot.Identity
}

// abandonBindingFromInventory renders the maintainer authorization for
// abandoning lineage from the discarded-work summary review status publishes.
func abandonBindingFromInventory(t *testing.T, repo, lineage, revision, snapshotIdentity, actor, reason string) string {
	t.Helper()
	report, err := reviewtransaction.InventoryAuthority(context.Background(), repo)
	if err != nil {
		t.Fatalf("inventory authority: %v", err)
	}
	for _, entry := range report.Entries {
		if entry.LineageID == lineage && entry.DiscardedWork != nil {
			return reviewtransaction.RenderCompactAbandonAuthorization(lineage, revision, snapshotIdentity, actor, reason, *entry.DiscardedWork)
		}
	}
	t.Fatalf("review status publishes no abandoned-work summary for %q", lineage)
	return ""
}

func staleReviewingAbandonBinding(t *testing.T, repo, revision, snapshotIdentity string) string {
	t.Helper()
	return abandonBindingFromInventory(t, repo, staleReviewingLineage, revision, snapshotIdentity,
		"maintainer@example.com", reviewtransaction.CompactAbandonReasonOperatorDisposition)
}

func staleReviewingAbandonArgs(repo, revision, authorization string) []string {
	return []string{
		"abandon", "--cwd", repo,
		"--lineage", staleReviewingLineage,
		"--expected-revision", revision,
		"--reason", "operator_disposition",
		"--actor", "maintainer@example.com",
		"--maintainer-authorization", authorization,
	}
}

// breakForeignCompactSnapshotIdentity rewrites lineage's state file so its
// snapshot identity no longer matches the metadata. Validation runs before the
// checksum check, so Load reports the typed semantic error a released binary
// gives for a record it cannot read (#3124).
func breakForeignCompactSnapshotIdentity(t *testing.T, repo, lineage string) {
	t.Helper()
	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, lineage)
	if err != nil {
		t.Fatalf("open lineage %q: %v", lineage, err)
	}
	statePath := store.StatePath()
	payload, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read %s: %v", statePath, err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatalf("fixture lineage %q does not load before it is broken: %v", lineage, err)
	}
	retired := "sha256:" + strings.Repeat("c", 64)
	broken := strings.ReplaceAll(string(payload), loaded.State.InitialSnapshot.Identity, retired)
	if broken == string(payload) {
		t.Fatalf("snapshot identity of %q not found in %s", lineage, statePath)
	}
	if err := os.WriteFile(statePath, []byte(broken), 0o644); err != nil {
		t.Fatalf("write %s: %v", statePath, err)
	}
	_, err = store.Load()
	if err == nil {
		t.Fatalf("lineage %q still loads after its identity was broken", lineage)
	}
	if !strings.Contains(err.Error(), "identity does not match its metadata") {
		t.Fatalf("broken lineage load error = %v, want an identity mismatch", err)
	}
}

func staleReviewingStatePath(t *testing.T, repo string) string {
	t.Helper()
	return filepath.Join(reviewCLIAuthorityRoot(t, repo), "v2", staleReviewingLineage, "review-state.json")
}

func readFileForTest(t *testing.T, path string) []byte {
	t.Helper()
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return payload
}

func requireUnchangedFile(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s after the refusal: %v", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("refused abandon changed %s", path)
	}
}

// #2528: disabling review must not strand a stale lineage; abandon still works.
func TestReviewAbandonSucceedsWhileKillSwitchDisabled(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	revision, snapshot := pristineReviewingCLIFixture(t, repo)
	disableReviewForClone(t, repo)

	// The binding is computed after disabling: inventory has to work then too.
	binding := staleReviewingAbandonBinding(t, repo, revision, snapshot)
	var output bytes.Buffer
	if err := RunReview(staleReviewingAbandonArgs(repo, revision, binding), &output); err != nil {
		t.Fatalf("abandon while disabled: %v\n%s", err, output.String())
	}
	var result ReviewAbandonResult
	decodeStrictReviewJSON(t, output.Bytes(), &result)
	if result.Operation != "review/abandon" || result.Record.LineageID != staleReviewingLineage ||
		result.Record.Status != reviewtransaction.CompactReclaimCommitted || result.Record.Abandonment == nil ||
		result.Record.Abandonment.Schema != reviewtransaction.CompactAbandonAuthorizationSchema {
		t.Fatalf("abandon result = %+v", result)
	}

	entryDir := filepath.Join(reviewCLIAuthorityRoot(t, repo), "v2", staleReviewingLineage)
	if _, err := os.Stat(entryDir); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("abandoned entry still present: %v", err)
	}
	if _, err := os.Stat(filepath.Join(result.Record.QuarantinePath, "reclaim-record.json")); err != nil {
		t.Fatalf("abandon left no audit record: %v", err)
	}
}

func TestReviewAbandonWhileDisabledStillRequiresTheExactBinding(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	revision, snapshot := pristineReviewingCLIFixture(t, repo)
	statePath := staleReviewingStatePath(t, repo)
	payload := readFileForTest(t, statePath)
	disableReviewForClone(t, repo)

	wrong := staleReviewingAbandonBinding(t, repo, snapshot, revision)
	err := RunReview(staleReviewingAbandonArgs(repo, revision, wrong), io.Discard)
	if err == nil || !strings.Contains(err.Error(), "exact maintainer authorization binding") {
		t.Fatalf("abandon with a swapped binding = %v, want an exact-binding refusal", err)
	}
	requireUnchangedFile(t, statePath, payload)
}

func TestReviewAbandonWhileDisabledKeepsEligibilityAndRevisionChecks(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	revision, snapshot := pristineReviewingCLIFixture(t, repo)
	statePath := staleReviewingStatePath(t, repo)
	payload := readFileForTest(t, statePath)
	disableReviewForClone(t, repo)

	binding := staleReviewingAbandonBinding(t, repo, revision, snapshot)
	staleRevision := "sha256:" + strings.Repeat("0", 64)
	err := RunReview(staleReviewingAbandonArgs(repo, staleRevision, binding), io.Discard)
	if !errors.Is(err, reviewtransaction.ErrConcurrentUpdate) {
		t.Fatalf("abandon at a stale revision = %v, want ErrConcurrentUpdate", err)
	}
	requireUnchangedFile(t, statePath, payload)
}

func TestReviewStartStaysRefusedWhileKillSwitchDisabled(t *testing.T) {
	reviewModeHome(t)
	repo := initReviewCLIRepo(t)
	if err := os.WriteFile(filepath.Join(repo, "candidate.go"), []byte("package candidate\n"), 0o644); err != nil {
		t.Fatalf("write candidate.go: %v", err)
	}
	runReviewCLIGit(t, repo, "add", "candidate.go")
	disableReviewForClone(t, repo)

	authorityRoot := reviewCLIAuthorityRoot(t, repo)
	before := snapshotAuthorityTree(t, authorityRoot)
	var output bytes.Buffer
	err := RunReviewFacadeStart([]string{"--cwd", repo, "--lineage", "review-disabled-start"}, &output)
	if !errors.Is(err, reviewtransaction.ErrRDDDisabled) {
		t.Fatalf("start while disabled = %v, want ErrRDDDisabled\n%s", err, output.String())
	}
	if after := snapshotAuthorityTree(t, authorityRoot); after != before {
		t.Fatalf("refused start changed authority:\nbefore:\n%s\nafter:\n%s", before, after)
	}
}

// #2528 help half: a boolean flag takes no separate value, so its help must
// not show a value placeholder.
func TestReviewStartBooleanFlagHelpDoesNotSuggestSeparateValue(t *testing.T) {
	cases := []struct {
		verb    string
		boolean string
	}{
		{verb: "start", boolean: "committed-only"},
	}
	for _, tc := range cases {
		t.Run(tc.verb+" --"+tc.boolean, func(t *testing.T) {
			var help bytes.Buffer
			if err := RunReview([]string{tc.verb, "--help"}, &help); err != nil {
				t.Fatalf("%s --help: %v", tc.verb, err)
			}
			text := help.String()
			flag := "--" + tc.boolean
			if strings.Contains(text, flag+" <value>") {
				t.Errorf("help shows a value placeholder for boolean %s:\n%s", flag, text)
			}
			if !strings.Contains(text, flag) {
				t.Errorf("help does not list %s:\n%s", flag, text)
			}
			if !strings.Contains(text, "--cwd <value>") {
				t.Errorf("help does not show --cwd <value>:\n%s", text)
			}

			err := RunReview([]string{tc.verb, flag, "true"}, io.Discard)
			if err == nil || !strings.Contains(err.Error(), "not a separate value") {
				t.Fatalf("%s %s true = %v, want a not a separate value refusal", tc.verb, flag, err)
			}
		})
	}
}

// #3124: a different lineage whose record cannot be read must not block
// abandoning this one, and abandon must not repair it on the side.
func TestReviewAbandonOfAPristineLineageIgnoresAnUnrelatedUnloadableLineage(t *testing.T) {
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	writeReviewStartCandidate(t, repo, "foreign.go", "package foreign\n", 0o644)
	foreign := atomicStartV2(t, repo, "abandon-foreign-active")
	runReviewCLIGit(t, repo, "commit", "-qm", "foreign active candidate")
	breakForeignCompactSnapshotIdentity(t, repo, foreign.LineageID)

	revision, snapshot := pristineReviewingCLIFixture(t, repo)
	binding := staleReviewingAbandonBinding(t, repo, revision, snapshot)
	var output bytes.Buffer
	if err := RunReview(staleReviewingAbandonArgs(repo, revision, binding), &output); err != nil {
		t.Fatalf("abandon beside an unloadable lineage: %v\n%s", err, output.String())
	}
	var result ReviewAbandonResult
	decodeStrictReviewJSON(t, output.Bytes(), &result)
	if result.Record.Status != reviewtransaction.CompactReclaimCommitted || result.Record.LineageID != staleReviewingLineage {
		t.Fatalf("abandon record = %+v", result.Record)
	}

	store, err := reviewtransaction.CompactAuthoritativeStore(context.Background(), repo, foreign.LineageID)
	if err != nil {
		t.Fatalf("open foreign lineage: %v", err)
	}
	if _, err := store.Load(); err == nil {
		t.Fatalf("the unrelated lineage became readable: abandon must not repair %q", foreign.LineageID)
	}
}

// ===========================================================================
// E. Capture subject boundary
//
// How capture-result treats the host-supplied --subject-hash and the subject
// hash the reviewer output echoes itself.
// ===========================================================================

const captureSubjectMismatchCause = "review capture subject hash does not match the provider-owned authority; " +
	"refresh the binding with lsh review status --cwd <repo> --contract <same-contract> --next-transition"

func captureResultBaseArgs(repo string, started ReviewFacadeStartResult, lens, input string) []string {
	return []string{
		"capture-result", "--cwd", repo,
		"--lineage", started.LineageID,
		"--target", started.TargetIdentity,
		"--lens", lens,
		"--order", "0",
		"--input", input,
	}
}

// runCaptureKeepingStatus runs args and records an Error when the frozen
// review status changed across the call.
func runCaptureKeepingStatus(t *testing.T, repo, lineage string, args []string, output *bytes.Buffer) error {
	t.Helper()
	before := explicitFrozenReviewingStatus(t, repo, lineage)
	err := RunReview(args, output)
	after := explicitFrozenReviewingStatus(t, repo, lineage)
	if !reflect.DeepEqual(before, after) {
		t.Errorf("refused capture changed review status:\nbefore %+v\nafter  %+v", before, after)
	}
	return err
}

func TestCaptureExplicitEmptyOrMalformedSubjectHashRefusesWithoutConsumingTheSlot(t *testing.T) {
	reviewEnabledHome(t)
	cases := []struct {
		name  string
		extra []string
	}{
		{name: "separate empty value", extra: []string{"--subject-hash", ""}},
		{name: "inline empty value", extra: []string{"--subject-hash="}},
		{name: "malformed value", extra: []string{"--subject-hash=not-a-hash"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, started, _, record := newArtifactReview(t, true)
			lens := record.State.SelectedLenses[0]
			result := admittedReviewerResultForTest(t, repo, record, lens, 0)
			input := writeReviewerOutputWithOptionalEcho(t, result, result.SubjectHash)
			args := append(captureResultBaseArgs(repo, started, lens, input), tc.extra...)

			var output bytes.Buffer
			err := runCaptureKeepingStatus(t, repo, started.LineageID, args, &output)
			if err == nil {
				t.Fatalf("capture with %q succeeded:\n%s", tc.extra, output.String())
			}
			failure := decodeCaptureRefusalEnvelope(t, err, output.Bytes())
			if failure.Code != "capture_binding_mismatch" || failure.Phase != "preflight" ||
				failure.MutationOutcome != ReviewMutationNotStarted || failure.NextAction != "review.status" ||
				!failure.RetrySafe || failure.LineageID != started.LineageID ||
				failure.Cause != captureSubjectMismatchCause ||
				!strings.HasPrefix(err.Error(), captureSubjectMismatchCause) {
				t.Fatalf("refusal = %+v\nerror = %v", failure, err)
			}
		})
	}
}

func TestCaptureMissingInspectionStatusKeepsItsRefusal(t *testing.T) {
	reviewEnabledHome(t)
	repo, started, _, record := newArtifactReview(t, true)
	lens := record.State.SelectedLenses[0]
	result := admittedReviewerResultForTest(t, repo, record, lens, 0)

	input := filepath.Join(t.TempDir(), "result.json")
	writeReviewCLIJSON(t, input, map[string]any{
		"inspection": map[string]any{"paths": result.Inspection.Paths},
		"findings":   result.Findings,
		"evidence":   result.Evidence,
	})
	args := append(captureResultBaseArgs(repo, started, lens, input), "--subject-hash", result.SubjectHash, "--preflight")

	var output bytes.Buffer
	err := runCaptureKeepingStatus(t, repo, started.LineageID, args, &output)
	failure := decodeCaptureRefusalEnvelope(t, err, output.Bytes())
	const cause = "reviewer artifact admission incomplete: reviewer did not report completed candidate inspection"
	if failure.Code != "invalid_request" || failure.Phase != "preflight" ||
		failure.MutationOutcome != ReviewMutationNotStarted || failure.Cause != cause ||
		err.Error() != cause+" [invalid_request]" {
		t.Fatalf("refusal = %+v\nerror = %v", failure, err)
	}
}

func TestCaptureManualSubjectEchoBoundary(t *testing.T) {
	reviewEnabledHome(t)
	cases := []struct {
		name     string
		decision reviewtransaction.ArtifactAdmissionDecision
		// input writes the reviewer output for this row and returns its path.
		input func(t *testing.T, repo string, record reviewtransaction.CompactRecord, result facadeReviewerResult) string
	}{
		{
			name:     "foreign echo",
			decision: reviewtransaction.ArtifactAdmissionBindingMismatch,
			input: func(t *testing.T, repo string, record reviewtransaction.CompactRecord, result facadeReviewerResult) string {
				other := admittedReviewerResultForTest(t, repo, record, record.State.SelectedLenses[1], 1)
				result.SubjectHash = other.SubjectHash
				path := filepath.Join(t.TempDir(), "result.json")
				writeReviewCLIJSON(t, path, result)
				return path
			},
		},
		{
			name:     "present but empty echo",
			decision: reviewtransaction.ArtifactAdmissionIncomplete,
			input: func(t *testing.T, _ string, _ reviewtransaction.CompactRecord, result facadeReviewerResult) string {
				// The struct tag has no omitempty, so the key is written as "".
				result.SubjectHash = ""
				path := filepath.Join(t.TempDir(), "result.json")
				writeReviewCLIJSON(t, path, result)
				return path
			},
		},
		{
			name:     "omitted echo",
			decision: reviewtransaction.ArtifactAdmissionCompleted,
			input: func(t *testing.T, _ string, _ reviewtransaction.CompactRecord, result facadeReviewerResult) string {
				return writeReviewerOutputWithOptionalEcho(t, result, "")
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo, started, _, record := newArtifactReview(t, true)
			lens := record.State.SelectedLenses[0]
			result := admittedReviewerResultForTest(t, repo, record, lens, 0)
			boundHash := result.SubjectHash
			input := tc.input(t, repo, record, result)
			args := captureResultBaseArgs(repo, started, lens, input)

			var output bytes.Buffer
			if tc.decision == reviewtransaction.ArtifactAdmissionCompleted {
				if err := RunReview(args, &output); err != nil {
					t.Fatalf("capture without an echo: %v\n%s", err, output.String())
				}
				var artifact reviewResultArtifact
				decodeStrictReviewJSON(t, output.Bytes(), &artifact)
				if artifact.Schema != reviewResultArtifactSchema || artifact.AdmissionDecision != tc.decision ||
					artifact.LineageID != started.LineageID || artifact.Lens != lens ||
					artifact.SelectedOrder != 0 || artifact.SubjectHash != boundHash {
					t.Fatalf("artifact = %+v", artifact)
				}
				return
			}

			err := runCaptureKeepingStatus(t, repo, started.LineageID, args, &output)
			failure := decodeCaptureRefusalEnvelope(t, err, output.Bytes())
			prefix := "reviewer artifact admission " + string(tc.decision) + ":"
			if failure.Phase != "preflight" || failure.Code != "invalid_request" ||
				failure.MutationOutcome != ReviewMutationNotStarted ||
				!strings.HasPrefix(failure.Cause, prefix) || !strings.HasPrefix(err.Error(), prefix) {
				t.Fatalf("refusal = %+v\nerror = %v\nwant prefix %q", failure, err, prefix)
			}
		})
	}
}
