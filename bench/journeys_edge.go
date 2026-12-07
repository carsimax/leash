package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Capabilities the edge journeys declare beyond the shared ones.
var (
	startContractCapability      = &Capability{Verb: []string{"review", "start"}, Flags: []string{"--cwd", "--contract"}}
	recoverCapability            = &Capability{Verb: []string{"review", "recover"}, Flags: []string{"--cwd", "--predecessor-lineage", "--expected-predecessor-revision", "--successor-lineage", "--disposition"}}
	finalizeFailedCapability     = &Capability{Verb: []string{"review", "finalize"}, Flags: []string{"--cwd", "--evidence", "--failed"}}
	finalizeCorrectionCapability = &Capability{Verb: []string{"review", "finalize"}, Flags: []string{"--cwd", "--correction-lines"}}
	statusOnlyCapability         = &Capability{Verb: []string{"review", "status"}, Flags: []string{"--cwd"}}
)

// globalModeRecord is the part of ~/.lsh/state.json that carries the global
// review switch.
type globalModeRecord struct {
	InstalledAgents any    `json:"installed_agents"`
	RDDMode         string `json:"rdd_mode"`
	RDDModeRecorded string `json:"rdd_mode_recorded_at"`
}

// gateDenial is the subset of a refused gate result that names the
// predecessor a scope-change recovery has to continue from.
type gateDenial struct {
	Result  string `json:"result"`
	Context struct {
		ScopeChange struct {
			PredecessorLineageID  string   `json:"predecessor_lineage_id"`
			PredecessorRevision   string   `json:"predecessor_revision"`
			RecoveryOperation     string   `json:"recovery_operation"`
			RecoveryRequiredInput []string `json:"recovery_required_inputs"`
		} `json:"scope_change"`
	} `json:"context"`
}

// authorityHead is the subset of plain `review status` JSON that the recovery
// and abandon drives read.
type authorityHead struct {
	Status  string           `json:"status"`
	Entries []authorityEntry `json:"entries"`
}

// authorityDiscardedWork is what abandoning a lineage would throw away.
type authorityDiscardedWork struct {
	CapturedLensResults    []string `json:"captured_lens_results"`
	FindingsPresent        bool     `json:"findings_present"`
	EvidenceRecordsPresent bool     `json:"evidence_records_present"`
}

// authorityEntry is one lineage in the authority inventory.
type authorityEntry struct {
	LineageID        string                 `json:"lineage_id"`
	State            string                 `json:"state"`
	Revision         string                 `json:"revision"`
	SnapshotIdentity string                 `json:"snapshot_identity"`
	DiscardedWork    authorityDiscardedWork `json:"discarded_work"`
}

// renderAbandonAuthorization renders the V2 abandon authorization text bound
// to one inventory entry. The entry's state is not part of it.
func renderAbandonAuthorization(entry authorityEntry, actor, reason string) string {
	fields := []string{
		"lsh.review-abandon-authorization/v2",
		"lineage=" + entry.LineageID,
		"revision=" + entry.Revision,
		"snapshot_identity=" + entry.SnapshotIdentity,
		"reason=" + reason,
		"captured_lens_results=" + strings.Join(entry.DiscardedWork.CapturedLensResults, ","),
		fmt.Sprintf("findings_present=%t", entry.DiscardedWork.FindingsPresent),
		fmt.Sprintf("evidence_records_present=%t", entry.DiscardedWork.EvidenceRecordsPresent),
		"actor=" + actor,
	}
	return strings.Join(fields, "\n")
}

// ---------------------------------------------------------------------------
// Git read-back helpers
// ---------------------------------------------------------------------------

// b4UntracedEnv copies env with git tracing switched off.
func b4UntracedEnv(env []string) []string {
	out := make([]string, 0, len(env)+1)
	replaced := false
	for _, entry := range env {
		if strings.HasPrefix(entry, "GIT_TRACE=") {
			out = append(out, "GIT_TRACE=")
			replaced = true
			continue
		}
		out = append(out, entry)
	}
	if !replaced {
		out = append(out, "GIT_TRACE=")
	}
	return out
}

// gitOut runs git in dir with the sandbox environment, untraced, and returns
// its stdout with trailing newlines removed. On failure it returns the raw
// stdout and an error carrying the full stderr.
func gitOut(sandbox *Sandbox, dir string, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = b4UntracedEnv(sandbox.env())
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, stderr.String())
	}
	return strings.TrimRight(stdout.String(), "\n"), nil
}

// gitExpectFailure runs a git command the fixture needs to fail (a conflict).
func gitExpectFailure(sandbox *Sandbox, dir string, args ...string) error {
	if _, err := gitOut(sandbox, dir, args...); err != nil {
		return nil
	}
	return fmt.Errorf("git %s succeeded but the fixture needs it to conflict", strings.Join(args, " "))
}

// gitDir reports the absolute git directory of dir (per worktree).
func gitDir(sandbox *Sandbox, dir string) (string, error) {
	return gitOut(sandbox, dir, "rev-parse", "--absolute-git-dir")
}

// gitCommonDir reports the absolute common git directory of dir.
func gitCommonDir(sandbox *Sandbox, dir string) (string, error) {
	return gitOut(sandbox, dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
}

// ---------------------------------------------------------------------------
// Fixtures
// ---------------------------------------------------------------------------

// stageProse stages docs/<name>.md in repo. An empty repo means the sandbox's
// Repo, captured on the builder's first call and kept for every later call.
func stageProse(repo, name string) func(*Sandbox) error {
	return func(sandbox *Sandbox) error {
		if repo == "" {
			repo = sandbox.Repo
		}
		path := filepath.Join(repo, "docs", name+".md")
		if err := sandbox.write(path, "# "+name+"\n\nplain prose, no executable content.\n"); err != nil {
			return err
		}
		return sandbox.git(repo, "add", "-A")
	}
}

// linkedWorktree adds a linked worktree on a new branch and proves it is
// linked, shares the main store and sits on its own HEAD.
func linkedWorktree(sandbox *Sandbox) error {
	if err := baseRepo(sandbox); err != nil {
		return err
	}
	mainTree := sandbox.Repo
	worktree := filepath.Join(sandbox.Home, "demo-worktree")
	if err := sandbox.git(mainTree, "worktree", "add", "-q", "-b", "feature", worktree); err != nil {
		return err
	}
	info, err := os.Stat(filepath.Join(worktree, ".git"))
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("fixture claims a linked worktree but .git is a directory")
	}
	ownDir, err := gitDir(sandbox, worktree)
	if err != nil {
		return err
	}
	commonDir, err := gitCommonDir(sandbox, worktree)
	if err != nil {
		return err
	}
	mainDir, err := gitDir(sandbox, mainTree)
	if err != nil {
		return err
	}
	if ownDir == commonDir {
		return fmt.Errorf("fixture claims a linked worktree but git dir and common dir are both %q", ownDir)
	}
	if commonDir != mainDir {
		return fmt.Errorf("fixture claims a shared store but common dir %q is not the main git dir %q", commonDir, mainDir)
	}
	mainHead, err := gitOut(sandbox, mainTree, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return err
	}
	linkedHead, err := gitOut(sandbox, worktree, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return err
	}
	if mainHead == linkedHead {
		return fmt.Errorf("fixture claims two heads but both worktrees are on %q", mainHead)
	}
	if sandbox.Scratch == nil {
		sandbox.Scratch = map[string]string{}
	}
	sandbox.Scratch["main"] = mainTree
	sandbox.Scratch["worktree"] = worktree
	sandbox.Repo = worktree
	return nil
}

// b4GitSteps runs git commands in dir one after another, stopping at the
// first failure.
func b4GitSteps(sandbox *Sandbox, dir string, commands ...[]string) error {
	for _, args := range commands {
		if err := sandbox.git(dir, args...); err != nil {
			return err
		}
	}
	return nil
}

// b4WriteAndCommit writes one file in Repo, stages everything and commits.
func b4WriteAndCommit(sandbox *Sandbox, rel, content, subject string) error {
	if err := sandbox.write(filepath.Join(sandbox.Repo, rel), content); err != nil {
		return err
	}
	return b4GitSteps(sandbox, sandbox.Repo, []string{"add", "-A"}, []string{"commit", "-qm", subject})
}

// b4WriteAndStage writes one file in Repo and stages everything.
func b4WriteAndStage(sandbox *Sandbox, rel, content string) error {
	if err := sandbox.write(filepath.Join(sandbox.Repo, rel), content); err != nil {
		return err
	}
	return sandbox.git(sandbox.Repo, "add", "-A")
}

// detachedHead commits a second revision, detaches HEAD and stages docs.
func detachedHead(sandbox *Sandbox) error {
	if err := baseRepo(sandbox); err != nil {
		return err
	}
	if err := b4WriteAndCommit(sandbox, "README.md", "# demo\n\nhello\n\nsecond\n", "second"); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "checkout", "-q", "--detach", "HEAD"); err != nil {
		return err
	}
	if _, err := gitOut(sandbox, sandbox.Repo, "symbolic-ref", "-q", "HEAD"); err == nil {
		return fmt.Errorf("fixture claims a detached HEAD but HEAD is still a symbolic ref")
	}
	branch, err := gitOut(sandbox, sandbox.Repo, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return err
	}
	if branch != "HEAD" {
		return fmt.Errorf("fixture claims a detached HEAD but the branch reads %q", branch)
	}
	return stageProse(sandbox.Repo, "detached")(sandbox)
}

// bareRepository points Repo at an empty bare repository.
func bareRepository(sandbox *Sandbox) error {
	bare := filepath.Join(sandbox.Home, "bare.git")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Home, "init", "--bare", "-q", bare); err != nil {
		return err
	}
	answer, err := gitOut(sandbox, bare, "rev-parse", "--is-bare-repository")
	if err != nil {
		return err
	}
	if answer != "true" {
		return fmt.Errorf("fixture claims a bare repository but --is-bare-repository says %q", answer)
	}
	sandbox.Repo = bare
	return nil
}

// awkwardPath builds a repository whose path holds spaces and non-ASCII
// characters, proves git sees that exact path and stages a unicode file name.
func awkwardPath(sandbox *Sandbox) error {
	repo := filepath.Join(sandbox.Home, "demo repo ñ 日本 dir")
	if err := sandbox.initRepo(repo); err != nil {
		return err
	}
	if err := sandbox.write(filepath.Join(repo, "README.md"), "# demo\n\nhello\n"); err != nil {
		return err
	}
	if err := b4GitSteps(sandbox, repo, []string{"add", "-A"}, []string{"commit", "-qm", "initial"}); err != nil {
		return err
	}
	toplevel, err := gitOut(sandbox, repo, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	if toplevel != repo {
		return fmt.Errorf("fixture claims path %q but git reports %q", repo, toplevel)
	}
	sandbox.Repo = repo
	return b4WriteAndStage(sandbox, filepath.Join("docs", "ünïcödé.md"), "# unicode\n\nplain prose, no executable content.\n")
}

// submoduleCandidate stages a submodule, which the index records as a gitlink.
func submoduleCandidate(sandbox *Sandbox) error {
	if err := baseRepo(sandbox); err != nil {
		return err
	}
	sub := filepath.Join(sandbox.Home, "sub")
	if err := sandbox.initRepo(sub); err != nil {
		return err
	}
	if err := sandbox.write(filepath.Join(sub, "sub.txt"), "sub\n"); err != nil {
		return err
	}
	if err := b4GitSteps(sandbox, sub, []string{"add", "-A"}, []string{"commit", "-qm", "sub initial"}); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "-c", "protocol.file.allow=always", "submodule", "add", "-q", sub, "vendor/sub"); err != nil {
		return err
	}
	entry, err := gitOut(sandbox, sandbox.Repo, "ls-files", "-s", "vendor/sub")
	if err != nil {
		return err
	}
	if !strings.HasPrefix(entry, "160000 ") {
		return fmt.Errorf("fixture claims a gitlink but the index entry is %q", entry)
	}
	return nil
}

// symlinkCandidate stages a symlink to README.md.
func symlinkCandidate(sandbox *Sandbox) error {
	if err := baseRepo(sandbox); err != nil {
		return err
	}
	if err := os.Symlink("README.md", filepath.Join(sandbox.Repo, "LINK.md")); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "add", "-A"); err != nil {
		return err
	}
	entry, err := gitOut(sandbox, sandbox.Repo, "ls-files", "-s", "LINK.md")
	if err != nil {
		return err
	}
	if !strings.HasPrefix(entry, "120000 ") {
		return fmt.Errorf("fixture claims a symlink but the index entry is %q", entry)
	}
	return nil
}

// modeOnlyChange commits a script and stages only its executable bit.
func modeOnlyChange(sandbox *Sandbox) error {
	if err := baseRepo(sandbox); err != nil {
		return err
	}
	if err := b4WriteAndCommit(sandbox, "tool.sh", "#!/bin/sh\necho hi\n", "add tool"); err != nil {
		return err
	}
	before, err := gitOut(sandbox, sandbox.Repo, "ls-files", "-s", "tool.sh")
	if err != nil {
		return err
	}
	if err := os.Chmod(filepath.Join(sandbox.Repo, "tool.sh"), 0o755); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "add", "-A"); err != nil {
		return err
	}
	after, err := gitOut(sandbox, sandbox.Repo, "ls-files", "-s", "tool.sh")
	if err != nil {
		return err
	}
	if !strings.HasPrefix(before, "100644 ") || !strings.HasPrefix(after, "100755 ") {
		return fmt.Errorf("fixture claims a mode-only change but the index went %q -> %q", before, after)
	}
	numstat, err := gitOut(sandbox, sandbox.Repo, "diff", "--cached", "--numstat")
	if err != nil {
		return err
	}
	if !strings.HasPrefix(numstat, "0\t0\t") {
		return fmt.Errorf("fixture claims a mode-only change but the diff is %q", numstat)
	}
	return nil
}

// pureRename commits a guide and stages its move to a new path.
func pureRename(sandbox *Sandbox) error {
	if err := baseRepo(sandbox); err != nil {
		return err
	}
	if err := b4WriteAndCommit(sandbox, filepath.Join("docs", "guide.md"), "# guide\n\nprose line one.\nprose line two.\n", "add guide"); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "mv", "docs/guide.md", "docs/handbook.md"); err != nil {
		return err
	}
	summary, err := gitOut(sandbox, sandbox.Repo, "diff", "--cached", "-M", "--summary")
	if err != nil {
		return err
	}
	if !strings.Contains(summary, "rename ") {
		return fmt.Errorf("fixture claims a pure rename but the summary is %q", summary)
	}
	return nil
}

// deletionOnly commits a file and stages its removal.
func deletionOnly(sandbox *Sandbox) error {
	if err := baseRepo(sandbox); err != nil {
		return err
	}
	if err := b4WriteAndCommit(sandbox, filepath.Join("docs", "old.md"), "# old\n\nplain prose.\n", "add old"); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "rm", "-q", "docs/old.md"); err != nil {
		return err
	}
	staged, err := gitOut(sandbox, sandbox.Repo, "diff", "--cached", "--name-status")
	if err != nil {
		return err
	}
	if staged != "D\tdocs/old.md" {
		return fmt.Errorf("fixture claims a deletion-only change but the staged diff is %q", staged)
	}
	return nil
}

// emptyFile stages a zero-byte file.
func emptyFile(sandbox *Sandbox) error {
	if err := baseRepo(sandbox); err != nil {
		return err
	}
	if err := b4WriteAndStage(sandbox, "EMPTY", ""); err != nil {
		return err
	}
	info, err := os.Stat(filepath.Join(sandbox.Repo, "EMPTY"))
	if err != nil {
		return err
	}
	if info.Size() != 0 {
		return fmt.Errorf("fixture claims an empty file but it holds %d bytes", info.Size())
	}
	entry, err := gitOut(sandbox, sandbox.Repo, "ls-files", "-s", "EMPTY")
	if err != nil {
		return err
	}
	if !strings.Contains(entry, "e69de29bb2d1d6434b8b29ae775ad8c2e48c5391") {
		return fmt.Errorf("fixture claims an empty blob but the index entry is %q", entry)
	}
	return nil
}

// noTrailingNewline stages a file whose last line has no terminator.
func noTrailingNewline(sandbox *Sandbox) error {
	if err := baseRepo(sandbox); err != nil {
		return err
	}
	rel := filepath.Join("docs", "nonewline.md")
	if err := b4WriteAndStage(sandbox, rel, "# nonewline\n\nlast line without a terminator"); err != nil {
		return err
	}
	raw, err := os.ReadFile(filepath.Join(sandbox.Repo, rel))
	if err != nil {
		return err
	}
	if len(raw) == 0 || raw[len(raw)-1] == '\n' {
		return fmt.Errorf("fixture claims no trailing newline but the file ends with one")
	}
	diff, err := gitOut(sandbox, sandbox.Repo, "diff", "--cached")
	if err != nil {
		return err
	}
	if !strings.Contains(diff, `\ No newline at end of file`) {
		return fmt.Errorf("fixture claims no trailing newline but git's diff does not mark one")
	}
	return nil
}

// crlfContent stages a file with CRLF line endings.
func crlfContent(sandbox *Sandbox) error {
	if err := baseRepo(sandbox); err != nil {
		return err
	}
	if err := b4WriteAndStage(sandbox, filepath.Join("docs", "crlf.md"), "# crlf\r\n\r\nplain prose with carriage returns.\r\n"); err != nil {
		return err
	}
	blob, err := gitOut(sandbox, sandbox.Repo, "cat-file", "-p", ":docs/crlf.md")
	if err != nil {
		return err
	}
	if !strings.Contains(blob, "\r\n") {
		return fmt.Errorf("fixture claims CRLF content but the staged blob carries no carriage return")
	}
	return nil
}

// divergeOnProse leaves main and other with conflicting edits of one file.
func divergeOnProse(sandbox *Sandbox) error {
	if err := baseRepo(sandbox); err != nil {
		return err
	}
	shared := filepath.Join("docs", "shared.md")
	if err := b4WriteAndCommit(sandbox, shared, "# shared\n\nshared prose.\n", "shared base"); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "checkout", "-q", "-b", "other"); err != nil {
		return err
	}
	if err := b4WriteAndCommit(sandbox, shared, "# shared\n\nother side prose.\n", "other side"); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "checkout", "-q", "main"); err != nil {
		return err
	}
	return b4WriteAndCommit(sandbox, shared, "# shared\n\nmain side prose.\n", "main side")
}

// resolveConflict writes the combined resolution and stages it.
func resolveConflict(sandbox *Sandbox) error {
	if err := sandbox.write(filepath.Join(sandbox.Repo, "docs", "shared.md"), "# shared\n\nresolved prose combining both sides.\n"); err != nil {
		return err
	}
	return sandbox.git(sandbox.Repo, "add", "docs/shared.md")
}

// requireMidOperationMarker proves a git state file exists in Repo's git dir.
func requireMidOperationMarker(sandbox *Sandbox, marker, operation string) error {
	dir, err := gitDir(sandbox, sandbox.Repo)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, marker)); err != nil {
		return fmt.Errorf("fixture claims a %s in progress but %s is absent: %w", operation, marker, err)
	}
	return nil
}

// b4ConflictThenResolve drives a conflicting operation, proves its marker,
// resolves, and proves the marker survived.
func b4ConflictThenResolve(sandbox *Sandbox, marker, operation string, args ...string) error {
	if err := divergeOnProse(sandbox); err != nil {
		return err
	}
	if err := gitExpectFailure(sandbox, sandbox.Repo, args...); err != nil {
		return err
	}
	if err := requireMidOperationMarker(sandbox, marker, operation); err != nil {
		return err
	}
	if err := resolveConflict(sandbox); err != nil {
		return err
	}
	return requireMidOperationMarker(sandbox, marker, operation)
}

// mergeInProgress leaves a resolved merge waiting for its commit.
func mergeInProgress(sandbox *Sandbox) error {
	return b4ConflictThenResolve(sandbox, "MERGE_HEAD", "merge", "merge", "other")
}

// rebaseInProgress leaves a resolved rebase stopped on its conflict.
func rebaseInProgress(sandbox *Sandbox) error {
	if err := divergeOnProse(sandbox); err != nil {
		return err
	}
	if err := gitExpectFailure(sandbox, sandbox.Repo, "rebase", "other"); err != nil {
		return err
	}
	dir, err := gitDir(sandbox, sandbox.Repo)
	if err != nil {
		return err
	}
	found := false
	for _, name := range []string{"rebase-merge", "rebase-apply"} {
		if info, statErr := os.Stat(filepath.Join(dir, name)); statErr == nil && info.IsDir() {
			found = true
		}
	}
	if !found {
		return fmt.Errorf("fixture claims a rebase in progress but neither rebase-merge nor rebase-apply exists")
	}
	return resolveConflict(sandbox)
}

// cherryPickInProgress leaves a resolved cherry-pick waiting for its commit.
func cherryPickInProgress(sandbox *Sandbox) error {
	return b4ConflictThenResolve(sandbox, "CHERRY_PICK_HEAD", "cherry-pick", "cherry-pick", "other")
}

// nonsenseGlobalMode writes a readable global record whose mode is neither on
// nor off.
func nonsenseGlobalMode(sandbox *Sandbox) error {
	if err := baseRepo(sandbox); err != nil {
		return err
	}
	if err := stageProse(sandbox.Repo, "nonsense")(sandbox); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(globalModeRecord{RDDMode: "sometimes", RDDModeRecorded: "2026-01-01T00:00:00Z"}, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(sandbox.Home, ".lsh", "state.json")
	if err := sandbox.write(path, string(encoded)+"\n"); err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var record globalModeRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return fmt.Errorf("fixture claims a readable record but it does not parse: %w", err)
	}
	if record.RDDMode != "sometimes" {
		return fmt.Errorf("fixture claims the value \"sometimes\" but read back %q", record.RDDMode)
	}
	return nil
}

// ---------------------------------------------------------------------------
// Argument builders
// ---------------------------------------------------------------------------

// productArgsFor appends --cwd <Repo> to a copy of parts.
func productArgsFor(r *journeyRun, parts ...string) []string {
	out := make([]string, 0, len(parts)+2)
	out = append(out, parts...)
	return append(out, "--cwd", r.sandbox.Repo)
}

// scratchArgs builds argv aimed at a named Scratch repository.
func scratchArgs(key string, parts ...string) func(*Sandbox) ([]string, error) {
	return func(sandbox *Sandbox) ([]string, error) {
		dir, ok := sandbox.Scratch[key]
		if !ok {
			return nil, fmt.Errorf("no scratch repository named %q", key)
		}
		out := make([]string, 0, len(parts)+2)
		out = append(out, parts...)
		return append(out, "--cwd", dir), nil
	}
}

// ---------------------------------------------------------------------------
// Composites
// ---------------------------------------------------------------------------

// b4RecoverArgs is the argv of one review recover against Repo.
func b4RecoverArgs(r *journeyRun, lineage, revision, successor, disposition string) []string {
	return productArgsFor(r, "review", "recover",
		"--predecessor-lineage", lineage,
		"--expected-predecessor-revision", revision,
		"--successor-lineage", successor,
		"--disposition", disposition)
}

// b4PreCommitArgs is the argv of the pre-commit gate against Repo.
func b4PreCommitArgs(r *journeyRun) []string {
	return productArgsFor(r, "review", "validate", "--gate", "pre-commit")
}

// recoverScopeChangeRoundTrip reads the predecessor from the gate's own
// denial, recovers it as a scope change into successor, finalizes and gates.
func recoverScopeChangeRoundTrip(successor string) func(*journeyRun) error {
	return func(r *journeyRun) error {
		gate := r.run(b4PreCommitArgs(r), false)
		var denial gateDenial
		if err := json.Unmarshal([]byte(strings.TrimSpace(gate.Stdout)), &denial); err != nil {
			return fmt.Errorf("parse gate denial: %w (stderr: %s)", err, firstLine(gate.Stderr))
		}
		change := denial.Context.ScopeChange
		if change.PredecessorLineageID == "" || change.PredecessorRevision == "" {
			return fmt.Errorf("gate result %q named no recoverable predecessor", denial.Result)
		}
		r.run(b4RecoverArgs(r, change.PredecessorLineageID, change.PredecessorRevision, successor, "scope_changed"), false)
		r.run(productArgsFor(r, "review", "finalize"), false)
		r.run(b4PreCommitArgs(r), false)
		return nil
	}
}

// finalizeAsFailedVerification finalizes against evidence of a failed run.
func finalizeAsFailedVerification(r *journeyRun) error {
	path, err := writeScratch(r.sandbox, "failed-verification.txt", []byte("go build ./... ok\ngo test ./... FAIL\n2 packages failed\n"))
	if err != nil {
		return err
	}
	r.run(productArgsFor(r, "review", "finalize", "--evidence", path, "--failed=true"), false)
	return nil
}

// b4ReadAuthority runs plain review status and decodes the inventory.
func b4ReadAuthority(r *journeyRun) (authorityHead, error) {
	observation := r.run(productArgsFor(r, "review", "status"), false)
	var head authorityHead
	if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &head); err != nil {
		return head, fmt.Errorf("parse review status: %w (stderr: %s)", err, firstLine(observation.Stderr))
	}
	return head, nil
}

// recoverEscalated recovers the escalated lineage, fixes the candidate and
// recovers again, then finalizes and gates.
func recoverEscalated(r *journeyRun) error {
	head, err := b4ReadAuthority(r)
	if err != nil {
		return err
	}
	if len(head.Entries) == 0 {
		return fmt.Errorf("review status listed no authority to recover")
	}
	escalated := head.Entries[0]
	if escalated.State != "escalated" {
		return fmt.Errorf("expected an escalated lineage, got state %q", escalated.State)
	}
	recovery := b4RecoverArgs(r, escalated.LineageID, escalated.Revision, "review-after-escalation", "escalated")
	r.run(recovery, false)
	sandbox := r.sandbox
	fix := "# escalated\n\nplain prose, no executable content.\nthe failure the verification named is fixed.\n"
	if err := sandbox.write(filepath.Join(sandbox.Repo, "docs", "escalated.md"), fix); err != nil {
		return err
	}
	if err := sandbox.git(sandbox.Repo, "add", "-A"); err != nil {
		return err
	}
	r.run(recovery, false)
	r.run(productArgsFor(r, "review", "finalize"), false)
	r.run(b4PreCommitArgs(r), false)
	return nil
}

// ---------------------------------------------------------------------------
// Journeys
// ---------------------------------------------------------------------------

func b4FixtureStep(name string, fixture func(*Sandbox) error) Step {
	return Step{Name: name, Fixture: fixture}
}

func b4StartStep(name string) Step {
	return Step{Name: name, Requires: startCapability, Args: productArgs("review", "start"), After: rememberLineage}
}

func b4FinalizeStep(name string) Step {
	return Step{Name: name, Requires: finalizeCapability, Args: productArgs("review", "finalize"), After: rememberLineage}
}

func b4GateStep(name, gate string) Step {
	return Step{Name: name, Requires: validateCapability, Args: productArgs("review", "validate", "--gate", gate)}
}

func b4CaptureLensesStep() Step {
	return Step{Name: "capture every lens", Requires: captureResultCapability, Composite: captureAllLenses}
}

func b4FinalizeResultsStep() Step {
	return Step{Name: "finalize with captured results", Requires: finalizeResultsCapability, Args: productArgs("review", "finalize", "--captured-results=true")}
}

func b4CaptureEvidenceStep() Step {
	return Step{Name: "capture final evidence", Requires: captureEvidenceCapability, Composite: captureFinalEvidence}
}

func b4FinalizeEvidenceStep() Step {
	return Step{Name: "finalize with captured evidence", Requires: finalizeEvidenceCapability, Args: productArgs("review", "finalize", "--captured-evidence=true")}
}

// b4ShortCycle is fixture, start, finalize and the pre-commit gate.
func b4ShortCycle(fixture Step) []Step {
	return []Step{fixture, b4StartStep("review start"), b4FinalizeStep("review finalize"), b4GateStep("gate pre-commit", "pre-commit")}
}

// b4FullCycle drives every lens and the final evidence before post-apply.
func b4FullCycle(fixture Step) []Step {
	return []Step{
		fixture,
		b4StartStep("review start"),
		b4CaptureLensesStep(),
		b4FinalizeResultsStep(),
		b4CaptureEvidenceStep(),
		b4FinalizeEvidenceStep(),
		b4GateStep("gate post-apply", "post-apply"),
	}
}

func b4EdgeJourney(id, title, source string, steps []Step) Journey {
	return Journey{ID: id, Title: title, Source: source, Review: reviewOptedIn, Steps: steps}
}

// edgeJourneys covers repository shapes, candidate content, git
// mid-operation states and lifecycle and contract edges, each reproducible on
// Linux. Cases the bench cannot build live in
// docs/testing/organic-review-testing-guide.md instead.
func edgeJourneys() []Journey {
	operatorKnowledge := func(next string) *ByDesignDeclaration {
		return &ByDesignDeclaration{Shape: ByDesignOperatorKnowledge, NextAction: next}
	}
	nonsense := b4EdgeJourney("j31-nonsense-mode-value",
		"Kill-switch record readable but holding a value that is not on/off",
		"shape 2 (a correctable input read as terminal) + shape 4 (a refusal naming nothing runnable)",
		[]Step{
			b4FixtureStep(`fixture: readable record holding "sometimes"`, nonsenseGlobalMode),
			{Name: "mode status with a nonsense value", Requires: modeCapability, Args: productArgs("review", "mode", "status", "--json")},
			{Name: "review start with a nonsense value", Requires: startCapability, Args: productArgs("review", "start"), AbortOnBlock: true},
		})
	nonsense.Review = reviewUntouched

	return []Journey{
		b4EdgeJourney("j15-linked-worktree",
			"Linked worktree shares the review store: both trees review, approve and gate independently",
			"shape 1 (asymmetric comparison) + shape 5 (two sources of truth about repository identity)",
			[]Step{
				b4FixtureStep("fixture: linked worktree proven linked", linkedWorktree),
				b4FixtureStep("fixture: stage docs in the linked worktree", func(sandbox *Sandbox) error {
					return stageProse(sandbox.Scratch["worktree"], "worktree")(sandbox)
				}),
				b4StartStep("review start in the linked worktree"),
				b4FinalizeStep("review finalize in the linked worktree"),
				b4GateStep("gate post-apply in the linked worktree", "post-apply"),
				b4FixtureStep("fixture: stage docs in the main worktree", func(sandbox *Sandbox) error {
					return stageProse(sandbox.Scratch["main"], "main")(sandbox)
				}),
				{Name: "review start in the main worktree", Requires: startCapability, Args: scratchArgs("main", "review", "start")},
				{Name: "review finalize in the main worktree", Requires: finalizeCapability, Args: scratchArgs("main", "review", "finalize")},
				{Name: "gate pre-commit in the main worktree", Requires: validateCapability, Args: scratchArgs("main", "review", "validate", "--gate", "pre-commit")},
				b4GateStep("gate pre-commit in the linked worktree again", "pre-commit"),
			}),
		b4EdgeJourney("j16-detached-head",
			"Detached HEAD: the whole cycle works with no branch at all",
			"shape 3 (a guard gated on HEAD being a branch, which is not its own precondition)",
			b4ShortCycle(b4FixtureStep("fixture: detached HEAD with staged docs", detachedHead))),
		b4EdgeJourney("j17-bare-repository",
			"Bare repository: a refusal that must name what to do instead",
			"shape 4 (a refusal naming nothing runnable) + shape 2 (a shape error read as a state error)",
			[]Step{
				b4FixtureStep("fixture: bare repository proven bare", bareRepository),
				{Name: "review start in a bare repository", Requires: startCapability, Args: productArgs("review", "start"), AbortOnBlock: true,
					ByDesign: operatorKnowledge("run the same command again from a checkout")},
			}),
		b4EdgeJourney("j18-space-and-non-ascii-path",
			"Repository path with spaces and non-ASCII: the whole cycle works",
			"shape 1 (one operand path-canonicalized, the other not)",
			b4ShortCycle(b4FixtureStep("fixture: repository behind a space/non-ASCII path", awkwardPath))),
		b4EdgeJourney("j19-submodule-gitlink",
			"Gitlink in the candidate: a tree entry with no blob behind it",
			"shape 1 (comparing a 160000 entry as if it had content)",
			b4FullCycle(b4FixtureStep("fixture: submodule staged as a gitlink", submoduleCandidate))),
		b4EdgeJourney("j20-symlink-candidate",
			"Symlink in the candidate: mode 120000 whose blob is a path",
			"shape 1 (link target read as file content on one side only)",
			b4FullCycle(b4FixtureStep("fixture: symlink proven recorded as a symlink", symlinkCandidate))),
		b4EdgeJourney("j21-mode-only-change",
			"Mode-only change 100644 to 100755: identical blob on both sides",
			"shape 1 (a content-only comparison sees no change at all)",
			b4FullCycle(b4FixtureStep("fixture: mode bit proven flipped, zero lines changed", modeOnlyChange))),
		b4EdgeJourney("j22-pure-rename",
			"Pure rename: every byte identical, only the path moved",
			"shape 1 (a rename read as one deletion plus one creation)",
			b4ShortCycle(b4FixtureStep("fixture: rename proven detected by git", pureRename))),
		b4EdgeJourney("j23-deletion-only",
			"Deletion-only candidate: nothing added anywhere",
			"shape 1 (a candidate whose new side is empty)",
			b4ShortCycle(b4FixtureStep("fixture: deletion proven to be the whole staged diff", deletionOnly))),
		b4EdgeJourney("j24-empty-file",
			"Empty file: zero bytes, zero changed lines",
			"shape 4 (a message describing content that is not there)",
			b4FullCycle(b4FixtureStep("fixture: empty blob proven empty", emptyFile))),
		b4EdgeJourney("j25-no-trailing-newline",
			"File with no trailing newline: the last line has no terminator",
			"shape 1 (one side line-terminated, the other not)",
			b4ShortCycle(b4FixtureStep("fixture: missing terminator proven by git's own marker", noTrailingNewline))),
		b4EdgeJourney("j26-crlf-content",
			"CRLF content: carriage returns survive into the staged blob",
			"shape 1 (line endings normalized on one operand only)",
			b4ShortCycle(b4FixtureStep("fixture: CRLF proven present in the staged blob", crlfContent))),
		b4EdgeJourney("j27-merge-in-progress",
			"Merge in progress: review a conflict resolution before the merge commit exists",
			"shape 3 (a guard gated on a clean git state rather than on its own precondition)",
			b4ShortCycle(b4FixtureStep("fixture: MERGE_HEAD proven present after resolving", mergeInProgress))),
		b4EdgeJourney("j28-rebase-in-progress",
			"Rebase in progress: detached HEAD plus a rebase state directory",
			"shape 3 (a guard gated on a clean git state)",
			b4ShortCycle(b4FixtureStep("fixture: rebase state directory proven present", rebaseInProgress))),
		b4EdgeJourney("j29-cherry-pick-in-progress",
			"Cherry-pick in progress: CHERRY_PICK_HEAD present throughout",
			"shape 3 (a guard gated on a clean git state)",
			b4ShortCycle(b4FixtureStep("fixture: CHERRY_PICK_HEAD proven present after resolving", cherryPickInProgress))),
		b4EdgeJourney("j30-kill-switch-flipped-mid-review",
			"Kill switch flipped between START and FINALIZE: the documented answer is that FINALIZE is refused",
			"shape 3 (the mutate guard sits behind the start path) + shape 5 (rdd_mode.go documents a rejection the code never issues)",
			[]Step{
				b4FixtureStep("fixture: repo", baseRepo),
				b4FixtureStep("fixture: stage docs", stageProse("", "flipped")),
				b4StartStep("review start with reviews on"),
				{Name: "mode disable mid-review", Requires: modeCapability, Args: productArgs("review", "mode", "disable", "--json")},
				{Name: "mode status confirms off", Requires: modeCapability, Args: productArgs("review", "mode", "status", "--json")},
				b4FinalizeStep("review finalize while reviews are off"),
				{Name: "review status while reviews are off", Requires: statusOnlyCapability, Args: productArgs("review", "status")},
				b4GateStep("gate pre-commit while reviews are off", "pre-commit"),
			}),
		nonsense,
		b4EdgeJourney("j32-recovery-of-a-recovery",
			"Recovery of a recovery: the named continuation has to work twice",
			"shape 4 (guide flow 9 step 7 — the message named a recovery that landed you back at the same denial)",
			[]Step{
				b4FixtureStep("fixture: repo", baseRepo),
				b4FixtureStep("fixture: stage first docs", stageProse("", "one")),
				b4StartStep("review start"),
				b4FinalizeStep("review finalize"),
				b4FixtureStep("fixture: widen the candidate scope", stageProse("", "two")),
				{Name: "first recovery, following exactly what the gate named", Requires: recoverCapability, Composite: recoverScopeChangeRoundTrip("review-successor-one")},
				b4FixtureStep("fixture: widen the candidate scope again", stageProse("", "three")),
				{Name: "second recovery, of the successor the first one created", Requires: recoverCapability, Composite: recoverScopeChangeRoundTrip("review-successor-two")},
			}),
		b4EdgeJourney("j33-escalate-then-recover",
			"Escalate on a failed verification, then recover once the candidate is fixed",
			"shape 2 (an escalation is recoverable, not terminal) + shape 4 (the refusal must say the candidate has to change)",
			[]Step{
				b4FixtureStep("fixture: repo", baseRepo),
				b4FixtureStep("fixture: stage docs", stageProse("", "escalated")),
				b4StartStep("review start"),
				{Name: "finalize binding a FAILED verification", Requires: finalizeFailedCapability, Composite: finalizeAsFailedVerification},
				{Name: "gate pre-commit on an escalated lineage", Requires: validateCapability, Args: productArgs("review", "validate", "--gate", "pre-commit"),
					ByDesign: operatorKnowledge("change the candidate and review the fix as a successor")},
				{Name: "recover before and after fixing the candidate", Requires: recoverCapability, Composite: recoverEscalated},
			}),
		b4EdgeJourney("j34-abandon-then-start-again",
			"Abandon a non-terminal lineage, then start a fresh review of the same candidate",
			"shape 2 (an abandoned lineage must not poison the repository permanently)",
			[]Step{
				b4FixtureStep("fixture: repo", baseRepo),
				b4FixtureStep("fixture: stage high-risk code", stageAuthCode),
				b4StartStep("review start"),
				{Name: "abandon a non-terminal lineage with its V2 discarded-work binding", Requires: abandonCapability, Composite: abandonNonTerminalLineage},
				b4StartStep("review start again after the abandonment"),
				{Name: "fresh active lineage remains abandonable instead of reusing the quarantined authority", Requires: abandonCapability, Composite: abandonNonTerminalLineage},
			}),
		b4EdgeJourney("j35-correction-budget-exactly-zero",
			"Correction budget of exactly zero: forecasting a correction against it",
			"shape 3 (the budget check sitting behind a different precondition) + shape 4 (guide flow 17 promises spent/remaining/total)",
			[]Step{
				b4FixtureStep("fixture: mode-only change, zero changed lines", modeOnlyChange),
				b4StartStep("review start reporting correction_budget 0"),
				b4CaptureLensesStep(),
				b4FinalizeResultsStep(),
				{Name: "forecast one correction line against a budget of zero", Requires: finalizeCorrectionCapability, Args: productArgs("review", "finalize", "--correction-lines", "1")},
				b4CaptureEvidenceStep(),
				b4FinalizeEvidenceStep(),
			}),
		b4EdgeJourney("j36-contract-right-name-wrong-version",
			"Negotiated contract with the right name and a version this build does not have",
			"shape 2 (a correctable request read as terminal) + shape 4 (the continuation must be runnable, not a category)",
			[]Step{
				b4FixtureStep("fixture: repo", baseRepo),
				b4FixtureStep("fixture: stage docs", stageProse("", "contract")),
				{Name: "review start with contract version v2", Requires: startContractCapability, Args: productArgs("review", "start", "--contract", "lsh.review-integration/v2"), AbortOnBlock: true},
			}),
	}
}
