package reviewtransaction

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	gphash "hash"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/pathidentity"
)

// ---------------------------------------------------------------------------
// Vocabulary and persisted shapes
// ---------------------------------------------------------------------------

// TargetKind names what a review candidate is measured against.
type TargetKind string

// Projection selects which view of the working copy forms the candidate.
type Projection string

const (
	TargetCurrentChanges       TargetKind = "current-changes"
	TargetBaseDiff             TargetKind = "base-diff"
	TargetBaseWorkspaceOverlay TargetKind = "base-workspace-overlay"
	// TargetExactRevision travels on the wire as "commit-range".
	TargetExactRevision TargetKind = "commit-range"
	TargetFixDiff       TargetKind = "fix-diff"

	ProjectionWorkspace Projection = "workspace"
	ProjectionStaged    Projection = "staged"

	// GeneratedPathInterpretationSummaryV1 marks snapshots whose generated
	// path handling follows the summary/v1 rules. It is not part of identity.
	GeneratedPathInterpretationSummaryV1 = "generated-summary/v1"
)

// Target is the caller's request for a snapshot. IntendedUntracked carries no
// omitempty on purpose: nil and an empty list mean different things.
type Target struct {
	Kind              TargetKind `json:"kind"`
	Projection        Projection `json:"projection,omitempty"`
	BaseRef           string     `json:"base_ref,omitempty"`
	Revision          string     `json:"revision,omitempty"`
	IntendedUntracked []string   `json:"intended_untracked"`
	LedgerIDs         []string   `json:"ledger_ids,omitempty"`
}

// Snapshot is a content-addressed record of a review candidate. Its field
// order, names and tags are persisted authority.
type Snapshot struct {
	Kind                        TargetKind `json:"kind"`
	Projection                  Projection `json:"projection,omitempty"`
	UnbornHead                  bool       `json:"unborn_head,omitempty"`
	GeneratedPathInterpretation string     `json:"generated_path_interpretation,omitempty"`
	BaseTree                    string     `json:"base_tree"`
	CandidateTree               string     `json:"candidate_tree"`
	PathsDigest                 string     `json:"paths_digest"`
	IntendedUntracked           []string   `json:"intended_untracked"`
	IntendedUntrackedProof      string     `json:"intended_untracked_proof"`
	LedgerIDs                   []string   `json:"ledger_ids,omitempty"`
	Paths                       []string   `json:"paths"`
	Identity                    string     `json:"identity"`
}

// UnmarshalJSON decodes exactly one JSON object with no unknown fields and a
// supported generated path interpretation. A refused payload leaves the
// receiver untouched.
func (snapshot *Snapshot) UnmarshalJSON(payload []byte) error {
	type plainSnapshot Snapshot
	decoder := json.NewDecoder(bytes.NewReader(payload))
	decoder.DisallowUnknownFields()
	var decoded plainSnapshot
	if err := decoder.Decode(&decoded); err != nil {
		return err
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return errors.New("multiple JSON values in snapshot") // refusal:by-design world-action: a stored snapshot record is malformed; the exit is repairing the stored record, not a command
		}
		return err
	}
	if err := validateGeneratedPathInterpretation(decoded.GeneratedPathInterpretation); err != nil {
		return err
	}
	*snapshot = Snapshot(decoded)
	return nil
}

func validateGeneratedPathInterpretation(value string) error {
	if value == "" || value == GeneratedPathInterpretationSummaryV1 {
		return nil
	}
	return fmt.Errorf("unsupported generated path interpretation %q", value) // refusal:by-design world-action: the record was written by an unknown format version; the exit is using a build that understands it
}

// CanonicalTarget maps a staged base-diff request onto the workspace
// projection; every other target is returned unchanged.
func CanonicalTarget(target Target) Target {
	if target.Kind == TargetBaseDiff && target.Projection == ProjectionStaged {
		target.Projection = ProjectionWorkspace
	}
	return target
}

func canonicalProjection(projection Projection) (Projection, error) {
	switch projection {
	case "", ProjectionWorkspace:
		return "", nil
	case ProjectionStaged:
		return ProjectionStaged, nil
	}
	return "", fmt.Errorf("unsupported projection %q", projection)
}

// ---------------------------------------------------------------------------
// Digests and identity
// ---------------------------------------------------------------------------

type byteWriter interface {
	Write([]byte) (int, error)
}

// writeLengthPrefixed writes the decimal length of value, a NUL, the bytes of
// value and a closing NUL. Write errors are ignored.
func writeLengthPrefixed(writer byteWriter, value []byte) {
	_, _ = writer.Write([]byte(strconv.Itoa(len(value))))
	_, _ = writer.Write([]byte{0})
	_, _ = writer.Write(value)
	_, _ = writer.Write([]byte{0})
}

func gpDigestOf(sum gphash.Hash) string {
	return "sha256:" + hex.EncodeToString(sum.Sum(nil))
}

func gpDomainHash(domain string) gphash.Hash {
	sum := sha256.New()
	_, _ = sum.Write([]byte(domain))
	_, _ = sum.Write([]byte{0})
	return sum
}

func hashCanonical(domain string) string {
	return gpDigestOf(gpDomainHash(domain))
}

func digestPaths(paths []string) string {
	sum := gpDomainHash("lsh.paths/v1")
	for _, path := range paths {
		writeLengthPrefixed(sum, []byte(path))
	}
	return gpDigestOf(sum)
}

func intendedUntrackedInventoryDigest(paths []string) string {
	sum := sha256.New()
	writeLengthPrefixed(sum, []byte("lsh.intended-untracked-inventory/v1"))
	for _, path := range paths {
		writeLengthPrefixed(sum, []byte(path))
	}
	return gpDigestOf(sum)
}

// snapshotIdentityForProjection derives the content identity of a snapshot.
// proof and intended are accepted for call-site symmetry and do not enter the
// hash; a "workspace" projection hashes exactly like the empty projection.
func snapshotIdentityForProjection(kind TargetKind, projection Projection, baseTree, candidateTree, pathsDigest, proof string, intended, ledgerIDs []string) string {
	_, _ = proof, intended
	staged := projection == ProjectionStaged
	domain := "lsh.review-snapshot/v3"
	switch {
	case kind == TargetBaseWorkspaceOverlay:
		domain = "lsh.review-snapshot/base-workspace-overlay/v2"
	case staged:
		domain = "lsh.review-snapshot/v4"
	}
	sum := gpDomainHash(domain)
	writeLengthPrefixed(sum, []byte(kind))
	if staged {
		writeLengthPrefixed(sum, []byte(ProjectionStaged))
	}
	writeLengthPrefixed(sum, []byte(baseTree))
	writeLengthPrefixed(sum, []byte(candidateTree))
	writeLengthPrefixed(sum, []byte(pathsDigest))
	for _, id := range ledgerIDs {
		writeLengthPrefixed(sum, []byte(id))
	}
	return gpDigestOf(sum)
}

// snapshotIdentity is the projection-free form of the identity.
func snapshotIdentity(kind TargetKind, baseTree, candidateTree, pathsDigest, proof string, intended, ledgerIDs []string) string {
	return snapshotIdentityForProjection(kind, "", baseTree, candidateTree, pathsDigest, proof, intended, ledgerIDs)
}

// IdentityForComponents derives the identity of a snapshot without ledger IDs.
func IdentityForComponents(kind TargetKind, projection Projection, baseTree, candidateTree, pathsDigest string) string {
	return snapshotIdentityForProjection(kind, projection, baseTree, candidateTree, pathsDigest, "", nil, nil)
}

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

var (
	ErrGitCommandTimeout = errors.New("git command timed out")
	ErrGitOutputLimit    = errors.New("git output exceeded deterministic byte limit")
	// refusal:by-design world-action: Git wrote diagnostics while producing a machine inventory; the exit is fixing the repository condition Git reports
	ErrGitInventoryDiagnostics        = errors.New("git inventory produced diagnostics")
	ErrBareRepositoryHasNoWorkingTree = errors.New("review needs a working tree")
	errUnbornStagedCandidateEmpty     = errors.New("unborn repository has no staged changes; stage the review candidate with git add")
	gpErrRealIndexChanged             = errors.New("real index changed while being copied")
)

// exactObjectPattern accepts a full SHA-1 or SHA-256 object ID in either case.
var exactObjectPattern = regexp.MustCompile(`^[0-9a-fA-F]{40}(?:[0-9a-fA-F]{24})?$`)

const intendedUntrackedInventoryCommand = "lsh review status --cwd <repo> --contract lsh.review-integration/v2 --agent <runtime> --next-transition"

// GitCommandTimeoutError reports a Git child cut by its budget or by the
// caller's context.
type GitCommandTimeoutError struct {
	Args      []string
	Timeout   time.Duration
	Remote    bool
	Aggregate bool
	Elapsed   time.Duration
	Cause     error
}

func (err *GitCommandTimeoutError) Error() string {
	scope := "local"
	switch {
	case err.Aggregate:
		scope = "aggregate"
	case err.Remote:
		scope = "remote"
	}
	message := fmt.Sprintf("git command timed out within %s %s budget", err.Timeout, scope)
	if len(err.Args) > 0 {
		message += ": git " + strings.Join(err.Args, " ")
	}
	if err.Elapsed > 0 {
		message += " ran " + err.Elapsed.Round(time.Millisecond).String() + " before cancellation"
	}
	return message
}

func (err *GitCommandTimeoutError) Unwrap() []error {
	if err.Cause == nil {
		return []error{ErrGitCommandTimeout}
	}
	return []error{ErrGitCommandTimeout, err.Cause}
}

// GitCommandError reports a Git child that ran and failed.
type GitCommandError struct {
	Args     []string
	ExitCode int
	Remote   bool
	Cause    error
	Output   string
}

func (err *GitCommandError) Error() string {
	message := fmt.Sprintf("git %s failed with exit code %d", strings.Join(err.Args, " "), err.ExitCode)
	if err.Output != "" {
		message += ": " + err.Output
	}
	return message
}

func (err *GitCommandError) Unwrap() error { return err.Cause }

// GitOutputLimitError reports a stream that produced more bytes than the
// caller allowed.
type GitOutputLimitError struct {
	Args    []string
	Limit   int
	Actual  int
	Entries int
}

func (err *GitOutputLimitError) Error() string {
	message := fmt.Sprintf("git %s output exceeds deterministic %d-byte limit", strings.Join(err.Args, " "), err.Limit)
	if err.Entries > 0 {
		message += fmt.Sprintf(" (%d NUL-terminated entries)", err.Entries)
	}
	return message
}

func (err *GitOutputLimitError) Unwrap() error { return ErrGitOutputLimit }

// GitProcessControlError reports a child that could not be started or put
// under process-tree control.
type GitProcessControlError struct {
	Args  []string
	Cause error
}

func (err *GitProcessControlError) Error() string {
	return fmt.Sprintf("git %s subprocess start or process-tree control failed: %v", strings.Join(err.Args, " "), err.Cause)
}

func (err *GitProcessControlError) Unwrap() error { return err.Cause }

// GitInventoryDiagnosticsError reports stderr output from a command whose
// stdout is a machine inventory.
type GitInventoryDiagnosticsError struct {
	Diagnostics string
}

func (err *GitInventoryDiagnosticsError) Error() string {
	return "git inventory produced diagnostics: " + err.Diagnostics
}

func (err *GitInventoryDiagnosticsError) Unwrap() error { return ErrGitInventoryDiagnostics }

// BareRepositoryError reports that the requested path is a bare repository.
type BareRepositoryError struct {
	Path string
}

func (err *BareRepositoryError) Error() string {
	return "review needs a working tree: " + err.Path + " is a bare repository, and a review candidate is a working-tree diff; run the same command again from a checkout, or point it at one with `--cwd <path-to-a-checkout>`"
}

func (err *BareRepositoryError) Unwrap() error { return ErrBareRepositoryHasNoWorkingTree }

// UntrackedScopeRefusalError marks a refusal to derive the untracked review
// scope. Its text is the cause's text.
type UntrackedScopeRefusalError struct {
	Cause error
}

func (err *UntrackedScopeRefusalError) Error() string { return err.Cause.Error() }

func (err *UntrackedScopeRefusalError) Unwrap() error { return err.Cause }

// LocalGraftActiveError marks an exact-revision refusal caused by an active
// repository-local graft file.
type LocalGraftActiveError struct {
	Cause error
}

func (err *LocalGraftActiveError) Error() string { return err.Cause.Error() }

func (err *LocalGraftActiveError) Unwrap() error { return err.Cause }

// ---------------------------------------------------------------------------
// Limits, budgets and seams
// ---------------------------------------------------------------------------

const (
	defaultGitOutputLimit    = 8 << 20
	defaultGitInventoryLimit = 64 << 20
	defaultGitStderrLimit    = 64 << 10
)

var (
	LocalGitCommandTimeout  = 120 * time.Second
	RemoteGitCommandTimeout = 180 * time.Second
	gitCommandWaitDelay     = time.Second

	// StagingCommandTimeoutFloor is a copy of the local budget taken at
	// package initialization.
	StagingCommandTimeoutFloor          = LocalGitCommandTimeout
	StagingCommandTimeoutPerTrackedPath = 25 * time.Millisecond
	StagingCommandTimeoutCeiling        = 10 * time.Minute

	gitCommandContext     = exec.CommandContext
	gitProcessTreeStarter = startGitProcessTree
)

// stagingCommandTimeout scales the budget of a staging command with the
// number of tracked paths, between the floor and a positive ceiling.
func stagingCommandTimeout(trackedPaths int) time.Duration {
	budget := StagingCommandTimeoutFloor
	if scaled := time.Duration(trackedPaths) * StagingCommandTimeoutPerTrackedPath; scaled > budget {
		budget = scaled
	}
	if StagingCommandTimeoutCeiling > 0 && budget > StagingCommandTimeoutCeiling {
		budget = StagingCommandTimeoutCeiling
	}
	return budget
}

// ---------------------------------------------------------------------------
// Git environment
// ---------------------------------------------------------------------------

var gpStrippedGitVariables = map[string]bool{
	"GIT_ALTERNATE_OBJECT_DIRECTORIES": true,
	"GIT_CEILING_DIRECTORIES":          true,
	"GIT_COMMON_DIR":                   true,
	"GIT_DIR":                          true,
	"GIT_DISCOVERY_ACROSS_FILESYSTEM":  true,
	"GIT_GRAFT_FILE":                   true,
	"GIT_IMPLICIT_WORK_TREE":           true,
	"GIT_INDEX_FILE":                   true,
	"GIT_INTERNAL_SUPER_PREFIX":        true,
	"GIT_ICASE_PATHSPECS":              true,
	"GIT_NAMESPACE":                    true,
	"GIT_LITERAL_PATHSPECS":            true,
	"GIT_GLOB_PATHSPECS":               true,
	"GIT_NOGLOB_PATHSPECS":             true,
	"GIT_NO_REPLACE_OBJECTS":           true,
	"GIT_OBJECT_DIRECTORY":             true,
	"GIT_PREFIX":                       true,
	"GIT_QUARANTINE_PATH":              true,
	"GIT_REPLACE_REF_BASE":             true,
	"GIT_SHALLOW_FILE":                 true,
	"GIT_WORK_TREE":                    true,
	"LC_ALL":                           true,
}

var gpIsolatedKeptVariables = map[string]bool{
	"COMSPEC":     true,
	"PATH":        true,
	"PATHEXT":     true,
	"SYSTEMDRIVE": true,
	"SYSTEMROOT":  true,
	"TEMP":        true,
	"TMP":         true,
	"TMPDIR":      true,
	"WINDIR":      true,
}

// sanitizedGitEnvironmentForRun filters environment for a Git child, then
// appends LC_ALL=C and the caller's extra entries in order. Names compare
// case-insensitively; kept entries keep their order and duplicates.
func sanitizedGitEnvironmentForRun(environment, extra []string, isolateConfig bool) []string {
	result := make([]string, 0, len(environment)+1+len(extra))
	for _, entry := range environment {
		name, _, _ := strings.Cut(entry, "=")
		name = strings.ToUpper(name)
		if isolateConfig {
			if !gpIsolatedKeptVariables[name] {
				continue
			}
		} else if gpStrippedGitVariables[name] || strings.HasPrefix(name, "GIT_TRACE") {
			continue
		}
		result = append(result, entry)
	}
	result = append(result, "LC_ALL=C")
	return append(result, extra...)
}

// ---------------------------------------------------------------------------
// Bounded capture
// ---------------------------------------------------------------------------

// boundedGitOutput drains a child stream, retaining at most limit bytes that
// start at stream position offset while counting every byte and NUL.
type boundedGitOutput struct {
	buffer   bytes.Buffer
	offset   int
	limit    int
	exceeded bool
	total    int
	entries  int
}

func (output *boundedGitOutput) Write(payload []byte) (int, error) {
	written := len(payload)
	if written == 0 {
		return 0, nil
	}
	start := output.total
	output.total += written
	output.entries += bytes.Count(payload, []byte{0})
	if skip := output.offset - start; skip > 0 {
		if skip >= written {
			return written, nil
		}
		payload = payload[skip:]
	}
	room := output.limit - output.buffer.Len()
	if room < 0 {
		room = 0
	}
	if len(payload) > room {
		output.exceeded = true
		payload = payload[:room]
	}
	output.buffer.Write(payload)
	return written, nil
}

func (output *boundedGitOutput) Bytes() []byte {
	return output.buffer.Bytes()
}

// gitOutputOverflow types the overflow of either stream when the caller
// rejects overflow; stdout is reported first.
func gitOutputOverflow(args []string, outputLimit int, stdout *boundedGitOutput, stderr *boundedGitOutput, rejectOverflow bool) error {
	if !rejectOverflow {
		return nil
	}
	var overflows []error
	if stdout.exceeded {
		overflows = append(overflows, &GitOutputLimitError{Args: append([]string(nil), args...), Limit: outputLimit, Actual: stdout.total, Entries: stdout.entries})
	}
	if stderr.exceeded {
		overflows = append(overflows, &GitOutputLimitError{Args: append([]string(nil), args...), Limit: stderr.limit, Actual: stderr.total})
	}
	switch len(overflows) {
	case 0:
		return nil
	case 1:
		return overflows[0]
	}
	return errors.Join(overflows...)
}

func joinGitOutputOverflow(err, overflow error) error {
	if overflow == nil {
		return err
	}
	return errors.Join(err, overflow)
}

// ---------------------------------------------------------------------------
// Git runners
// ---------------------------------------------------------------------------

// runGit runs an ordinary Git command with the standard limits. Within an
// operation that carries an identity memo, a few read-only identity probes
// are answered from the memo.
func runGit(ctx context.Context, repo string, extraEnv []string, stdin []byte, args ...string) ([]byte, error) {
	memo := gitIdentityMemoFrom(ctx)
	key := ""
	if memo != nil && extraEnv == nil && stdin == nil {
		key = gitIdentityProbeKey(repo, args)
	}
	if key != "" {
		if answer, ok := memo.load(key); ok {
			return answer, nil
		}
	}
	output, _, err := runGitCapturedRange(ctx, repo, extraEnv, stdin, 0, defaultGitOutputLimit, false, false, true, args...)
	if err != nil {
		return nil, err
	}
	if key != "" {
		memo.store(key, output)
	}
	return output, nil
}

func runGitInventory(ctx context.Context, repo string, args ...string) ([]byte, error) {
	return runGitInventoryWithEnv(ctx, repo, nil, args...)
}

// runGitInventoryWithEnv runs a command whose stdout is a machine inventory:
// a larger limit, and any stderr byte is refused.
func runGitInventoryWithEnv(ctx context.Context, repo string, extraEnv []string, args ...string) ([]byte, error) {
	output, _, err := runGitCapturedRange(ctx, repo, extraEnv, nil, 0, defaultGitInventoryLimit, false, true, true, args...)
	return output, err
}

// runGitIsolated runs Git with an environment reduced to process essentials.
func runGitIsolated(ctx context.Context, repo string, extraEnv []string, stdin []byte, args ...string) ([]byte, error) {
	output, _, err := runGitCapturedRange(ctx, repo, extraEnv, stdin, 0, defaultGitOutputLimit, true, false, true, args...)
	return output, err
}

// runGitLimited runs an isolated command with the caller's output limit. A
// non-positive limit is refused without spawning anything.
func runGitLimited(ctx context.Context, repo string, extraEnv []string, stdin []byte, outputLimit int, args ...string) ([]byte, error) {
	if outputLimit <= 0 {
		return nil, &GitOutputLimitError{Args: append([]string(nil), args...), Limit: outputLimit}
	}
	output, _, err := runGitCapturedRange(ctx, repo, extraEnv, stdin, 0, outputLimit, true, false, true, args...)
	return output, err
}

func runGitCaptured(ctx context.Context, repo string, extraEnv []string, stdin []byte, outputLimit int, isolateConfig, rejectStderr bool, args ...string) ([]byte, error) {
	output, _, err := runGitCapturedRange(ctx, repo, extraEnv, stdin, 0, outputLimit, isolateConfig, rejectStderr, true, args...)
	return output, err
}

func runGitCapturedRange(ctx context.Context, repo string, extraEnv []string, stdin []byte, outputOffset, outputLimit int, isolateConfig, rejectStderr, rejectOverflow bool, args ...string) ([]byte, int, error) {
	return runGitCapturedRangeWithTimeout(ctx, repo, extraEnv, stdin, outputOffset, outputLimit, isolateConfig, rejectStderr, rejectOverflow, 0, args...)
}

// runGitDiscardOutput runs a command whose output only matters on failure;
// overflow is tolerated and a positive timeout replaces the standard budget.
func runGitDiscardOutput(ctx context.Context, repo string, extraEnv []string, stdin []byte, timeout time.Duration, args ...string) error {
	_, _, err := runGitCapturedRangeWithTimeout(ctx, repo, extraEnv, stdin, 0, defaultGitOutputLimit, false, false, false, timeout, args...)
	return err
}

// runGitCapturedRangeWithTimeout is the single engine behind every runner.
func runGitCapturedRangeWithTimeout(ctx context.Context, repo string, extraEnv []string, stdin []byte, outputOffset, outputLimit int, isolateConfig, rejectStderr, rejectOverflow bool, timeoutOverride time.Duration, args ...string) ([]byte, int, error) {
	if memo := gitIdentityMemoFrom(ctx); memo != nil {
		memo.invalidateFor(args)
		defer memo.invalidateFor(args)
	}
	remote := len(args) > 0 && args[0] == "ls-remote"
	budget := timeoutOverride
	if budget <= 0 {
		budget = LocalGitCommandTimeout
		if remote {
			budget = RemoteGitCommandTimeout
		}
	}
	commandContext, cancel := context.WithTimeout(ctx, budget)
	defer cancel()

	argv := append([]string{"--no-replace-objects", "-C", repo}, args...)
	command := gitCommandContext(commandContext, "git", argv...)
	command.Cancel = nil
	command.WaitDelay = gitCommandWaitDelay
	command.Env = sanitizedGitEnvironmentForRun(os.Environ(), extraEnv, isolateConfig)
	if stdin != nil {
		command.Stdin = bytes.NewReader(stdin)
	}
	if outputLimit <= 0 {
		outputLimit = defaultGitOutputLimit
	}
	stdout := &boundedGitOutput{offset: outputOffset, limit: outputLimit}
	stderr := &boundedGitOutput{limit: defaultGitStderrLimit}
	command.Stdout = stdout
	command.Stderr = stderr

	started := time.Now()
	release, startErr := gitProcessTreeStarter(command)
	runErr := startErr
	if startErr == nil {
		released := make(chan struct{})
		stopAfter := context.AfterFunc(commandContext, func() {
			_ = release()
			close(released)
		})
		runErr = command.Wait()
		if stopAfter() {
			_ = release()
		} else {
			<-released
		}
	}
	if runErr != nil && command.ProcessState == nil {
		if release != nil {
			_ = release()
		}
		if command.Process != nil {
			_ = command.Process.Kill()
			_ = command.Wait()
		}
	}
	if errors.Is(runErr, exec.ErrWaitDelay) && commandContext.Err() == nil {
		runErr = nil
	}

	overflow := gitOutputOverflow(args, outputLimit, stdout, stderr, rejectOverflow)
	if runErr != nil {
		argsCopy := append([]string(nil), args...)
		var failure error
		switch {
		case commandContext.Err() != nil:
			aggregate := ctx.Err() != nil
			cause := commandContext.Err()
			if aggregate {
				cause = ctx.Err()
			}
			failure = &GitCommandTimeoutError{Args: argsCopy, Timeout: budget, Remote: remote, Aggregate: aggregate, Elapsed: time.Since(started), Cause: cause}
		case startErr != nil:
			failure = &GitProcessControlError{Args: argsCopy, Cause: startErr}
		default:
			exitCode := -1
			var exitErr *exec.ExitError
			if errors.As(runErr, &exitErr) {
				exitCode = exitErr.ExitCode()
			}
			failure = &GitCommandError{Args: argsCopy, ExitCode: exitCode, Remote: remote, Cause: runErr, Output: strings.TrimSpace(string(stderr.Bytes()))}
		}
		return nil, 0, joinGitOutputOverflow(failure, overflow)
	}
	if overflow != nil {
		return nil, 0, overflow
	}
	if rejectStderr && stderr.total > 0 {
		return nil, 0, &GitInventoryDiagnosticsError{Diagnostics: strings.TrimSpace(string(stderr.Bytes()))}
	}
	return stdout.Bytes(), stdout.total, nil
}

// ---------------------------------------------------------------------------
// Repository resolution
// ---------------------------------------------------------------------------

func canonicalRepositoryPath(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", err
	}
	return filepath.Clean(resolved), nil
}

func resolveGitDirectory(ctx context.Context, repo, selector string) (string, error) {
	switch selector {
	case "--show-toplevel", "--git-common-dir", "--git-dir":
	default:
		return "", fmt.Errorf("unsupported Git directory selector %q", selector)
	}
	output, err := runGit(ctx, repo, nil, nil, "rev-parse", selector)
	if err != nil {
		if selector == "--show-toplevel" {
			return "", bareRepositoryFailure(ctx, repo, err)
		}
		return "", err
	}
	return canonicalGitDirectory(repo, output)
}

// bareRepositoryFailure replaces err with a BareRepositoryError when repo is
// a bare repository; otherwise err is returned unchanged.
func bareRepositoryFailure(ctx context.Context, repo string, err error) error {
	if err == nil {
		return nil
	}
	output, probeErr := runGit(ctx, repo, nil, nil, "rev-parse", "--is-bare-repository")
	if probeErr == nil && strings.TrimSpace(string(output)) == "true" {
		return &BareRepositoryError{Path: repo}
	}
	return err
}

// canonicalGitDirectory turns one rev-parse path record into a canonical
// existing directory. Relative records resolve against repo and may not
// escape it.
func canonicalGitDirectory(repo string, output []byte) (string, error) {
	if len(output) == 0 || bytes.IndexByte(output, 0) >= 0 {
		return "", errors.New("Git directory output is empty or contains NUL")
	}
	record := strings.TrimSuffix(string(output), "\n")
	record = strings.TrimSuffix(record, "\r")
	if record == "" || strings.ContainsAny(record, "\r\n") || strings.TrimSpace(record) == "" || strings.HasPrefix(record, "--") {
		return "", errors.New("Git directory output is not exactly one valid path record")
	}
	root, err := canonicalRepositoryPath(repo)
	if err != nil {
		return "", err
	}
	directory := record
	if !filepath.IsAbs(directory) {
		joined := filepath.Join(root, directory)
		relative, relErr := filepath.Rel(root, joined)
		if relErr != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
			return "", errors.New("relative Git directory escapes the repository root")
		}
		directory = joined
	}
	canonical, err := canonicalRepositoryPath(directory)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(canonical)
	if err != nil || !info.IsDir() {
		return "", errors.New("Git directory output is not a directory")
	}
	return canonical, nil
}

// ---------------------------------------------------------------------------
// Snapshot builder
// ---------------------------------------------------------------------------

// SnapshotBuilder derives and checks snapshots of the repository at Repo.
type SnapshotBuilder struct {
	Repo       string
	unbornHead bool
}

// ResolveRepositoryRoot returns the canonical worktree root that contains
// Repo; any directory inside the worktree is accepted.
func (builder SnapshotBuilder) ResolveRepositoryRoot(ctx context.Context) (string, error) {
	if strings.TrimSpace(builder.Repo) == "" {
		return "", errors.New("snapshot repository path is required")
	}
	absolute, err := canonicalRepositoryPath(builder.Repo)
	if err != nil {
		return "", err
	}
	root, err := resolveGitDirectory(ctx, absolute, "--show-toplevel")
	if err != nil {
		return "", err
	}
	if !pathidentity.Contains(root, absolute) {
		return "", errors.New("resolved repository root does not contain the requested path")
	}
	return root, nil
}

// repositoryRoot requires Repo to be the worktree root itself.
func (builder SnapshotBuilder) repositoryRoot(ctx context.Context) (string, error) {
	root, err := builder.ResolveRepositoryRoot(ctx)
	if err != nil {
		return "", err
	}
	absolute, err := canonicalRepositoryPath(builder.Repo)
	if err != nil {
		return "", err
	}
	if !pathidentity.SameDirectory(root, absolute) {
		return "", fmt.Errorf("snapshot repo %s is not the repository root %s", absolute, root)
	}
	return root, nil
}

// Build derives a fresh snapshot of target.
func (builder SnapshotBuilder) Build(ctx context.Context, target Target) (Snapshot, error) {
	if target.Kind == TargetBaseDiff && target.Projection == ProjectionStaged && len(target.IntendedUntracked) > 0 {
		return Snapshot{}, errors.New("staged projection does not accept intended-untracked paths")
	}
	return builder.build(ctx, CanonicalTarget(target), false)
}

// BuildStagedWorkspaceOverlayRecovery rebuilds a staged workspace-overlay
// snapshot from the real index alone.
func (builder SnapshotBuilder) BuildStagedWorkspaceOverlayRecovery(ctx context.Context, target Target) (Snapshot, error) {
	if target.Kind != TargetBaseWorkspaceOverlay || target.Projection != ProjectionStaged || target.IntendedUntracked == nil || len(target.IntendedUntracked) != 0 || len(target.LedgerIDs) != 0 {
		return Snapshot{}, errors.New("staged workspace-overlay recovery requires an explicit empty intended_untracked list and no ledger IDs")
	}
	return builder.build(ctx, target, true)
}

// BuildStoredSnapshot rebuilds a stored target, routing staged overlays to
// the recovery builder.
func (builder SnapshotBuilder) BuildStoredSnapshot(ctx context.Context, target Target) (Snapshot, error) {
	stop := StartStatusPhase(ctx, StatusPhaseSnapshotConstruction)
	defer stop()
	if target.Kind == TargetBaseWorkspaceOverlay && target.Projection == ProjectionStaged {
		return builder.BuildStagedWorkspaceOverlayRecovery(ctx, target)
	}
	return builder.Build(ctx, target)
}

func (builder SnapshotBuilder) build(ctx context.Context, target Target, allowStagedIntended bool) (Snapshot, error) {
	root, err := builder.repositoryRoot(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	builder.Repo = root
	builder.unbornHead = false

	projection, err := canonicalProjection(target.Projection)
	if err != nil {
		return Snapshot{}, err
	}
	if projection == ProjectionStaged {
		switch {
		case target.Kind == TargetCurrentChanges, target.Kind == TargetBaseDiff, target.Kind == TargetFixDiff:
		case target.Kind == TargetBaseWorkspaceOverlay && allowStagedIntended:
		default:
			return Snapshot{}, errors.New("staged projection is only supported for current-changes, base-diff, and fix-diff targets")
		}
	}
	ledgerIDs, err := canonicalStrings(target.LedgerIDs, "ledger id")
	if err != nil {
		return Snapshot{}, err
	}

	var baseTree, candidateTree, proof string
	intended := []string{}
	switch target.Kind {
	case TargetCurrentChanges:
		if target.IntendedUntracked == nil {
			return Snapshot{}, errors.New("current-changes requires an explicit intended_untracked list")
		}
		if intended, err = canonicalPaths(target.IntendedUntracked); err != nil {
			return Snapshot{}, err
		}
		if projection == ProjectionStaged && len(intended) > 0 {
			return Snapshot{}, errors.New("staged projection does not accept intended-untracked paths")
		}
		if baseTree, candidateTree, proof, err = builder.buildCurrentChanges(ctx, intended, allowStagedIntended, projection); err != nil {
			return Snapshot{}, err
		}
	case TargetBaseDiff:
		if strings.TrimSpace(target.BaseRef) == "" {
			return Snapshot{}, errors.New("base-diff requires base_ref")
		}
		if strings.Contains(target.BaseRef, "..") {
			return Snapshot{}, errors.New("base-diff base_ref must be one revision, not a range")
		}
		if intended, err = canonicalPaths(target.IntendedUntracked); err != nil {
			return Snapshot{}, err
		}
		if projection == ProjectionStaged && len(intended) > 0 {
			return Snapshot{}, errors.New("staged projection does not accept intended-untracked paths")
		}
		if baseTree, err = builder.resolveTree(ctx, target.BaseRef); err != nil {
			return Snapshot{}, err
		}
		if projection == ProjectionStaged {
			if candidateTree, err = builder.resolveTree(ctx, "HEAD"); err != nil {
				return Snapshot{}, err
			}
			if proof, err = builder.untrackedProof(ctx, candidateTree, intended); err != nil {
				return Snapshot{}, err
			}
		} else if candidateTree, proof, err = builder.buildHeadWithIntended(ctx, intended); err != nil {
			return Snapshot{}, err
		}
	case TargetBaseWorkspaceOverlay:
		if strings.TrimSpace(target.BaseRef) == "" || strings.Contains(target.BaseRef, "..") {
			return Snapshot{}, errors.New("base-workspace-overlay requires one base_ref revision")
		}
		if (projection == ProjectionStaged && !allowStagedIntended) || target.IntendedUntracked == nil {
			return Snapshot{}, errors.New("base-workspace-overlay requires workspace projection and explicit intended_untracked")
		}
		if intended, err = canonicalPaths(target.IntendedUntracked); err != nil {
			return Snapshot{}, err
		}
		if baseTree, err = builder.resolveTree(ctx, target.BaseRef); err != nil {
			return Snapshot{}, err
		}
		if _, candidateTree, proof, err = builder.buildCurrentChanges(ctx, intended, allowStagedIntended, projection); err != nil {
			return Snapshot{}, err
		}
	case TargetExactRevision:
		if baseTree, candidateTree, err = builder.resolveExactRevision(ctx, target.Revision); err != nil {
			return Snapshot{}, err
		}
		proof = hashCanonical("lsh.intended-untracked/v1")
	case TargetFixDiff:
		if strings.TrimSpace(target.BaseRef) == "" || len(ledgerIDs) == 0 {
			return Snapshot{}, errors.New("fix-diff requires base_ref and ledger_ids")
		}
		if target.IntendedUntracked == nil {
			return Snapshot{}, errors.New("fix-diff requires an explicit intended_untracked list")
		}
		if intended, err = canonicalPaths(target.IntendedUntracked); err != nil {
			return Snapshot{}, err
		}
		if projection == ProjectionStaged && len(intended) > 0 {
			return Snapshot{}, errors.New("staged projection does not accept intended-untracked paths")
		}
		if _, candidateTree, proof, err = builder.buildCurrentChanges(ctx, intended, false, projection); err != nil {
			return Snapshot{}, err
		}
		if baseTree, err = builder.resolveTree(ctx, target.BaseRef); err != nil {
			return Snapshot{}, err
		}
	default:
		return Snapshot{}, fmt.Errorf("unsupported target kind %q", target.Kind)
	}

	if strings.TrimSpace(baseTree) == "" {
		return Snapshot{}, fmt.Errorf("base tree empty after resolving target %s; review the repository state and rerun with a valid base_ref", target.Kind) // refusal:by-design world-action: Git answered a tree lookup with nothing; the exit is inspecting the repository and choosing a valid base
	}
	if strings.TrimSpace(candidateTree) == "" {
		return Snapshot{}, fmt.Errorf("candidate tree empty after building target %s; the working tree or staged index may be corrupted", target.Kind) // refusal:by-design world-action: Git wrote no candidate tree; the exit is repairing the working tree or index
	}
	paths, err := builder.changedPaths(ctx, baseTree, candidateTree)
	if err != nil {
		return Snapshot{}, err
	}
	pathsDigest := digestPaths(paths)
	return Snapshot{
		Kind:                        target.Kind,
		Projection:                  projection,
		UnbornHead:                  builder.unbornHead,
		GeneratedPathInterpretation: GeneratedPathInterpretationSummaryV1,
		BaseTree:                    baseTree,
		CandidateTree:               candidateTree,
		PathsDigest:                 pathsDigest,
		IntendedUntracked:           intended,
		IntendedUntrackedProof:      proof,
		LedgerIDs:                   ledgerIDs,
		Paths:                       paths,
		Identity:                    snapshotIdentityForProjection(target.Kind, projection, baseTree, candidateTree, pathsDigest, proof, intended, ledgerIDs),
	}, nil
}

func (builder SnapshotBuilder) resolveTree(ctx context.Context, revision string) (string, error) {
	output, err := runGit(ctx, builder.Repo, nil, nil, "rev-parse", "--verify", strings.TrimSpace(revision)+"^{tree}")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func (builder SnapshotBuilder) emptyTree(ctx context.Context) (string, error) {
	output, err := runGit(ctx, builder.Repo, nil, []byte{}, "mktree")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

// changedPaths lists the sorted logical paths that differ between two trees.
func (builder SnapshotBuilder) changedPaths(ctx context.Context, baseTree, candidateTree string) ([]string, error) {
	output, err := runGit(ctx, builder.Repo, nil, nil, "diff-tree", "--no-commit-id", "--name-only", "-r", "-z", "--no-renames", "--ignore-submodules=none", baseTree, candidateTree)
	if err != nil {
		return nil, err
	}
	paths := []string{}
	for _, record := range bytes.Split(output, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		path, err := normalizeLogicalPath(string(record))
		if err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths, nil
}

// buildCurrentChanges builds the candidate tree of the current changes in a
// private scratch copy of the real index; the real index is never written.
func (builder *SnapshotBuilder) buildCurrentChanges(ctx context.Context, intended []string, allowStagedIntended bool, projection Projection) (string, string, string, error) {
	baseTree, unborn, err := builder.resolveCurrentChangesBase(ctx, projection)
	if err != nil {
		return "", "", "", err
	}
	builder.unbornHead = unborn

	located, err := runGit(ctx, builder.Repo, nil, nil, "rev-parse", "--git-path", "index")
	if err != nil {
		return "", "", "", fmt.Errorf("locate real index: %w", err)
	}
	indexPath := strings.TrimSpace(string(located))
	if !filepath.IsAbs(indexPath) {
		indexPath = filepath.Join(builder.Repo, indexPath)
	}
	realIndex, realInfo, err := readSnapshotIndex(indexPath)
	missingIndex := false
	switch {
	case err == nil:
	case errors.Is(err, os.ErrNotExist):
		missingIndex = true
	case errors.Is(err, gpErrRealIndexChanged):
		return "", "", "", err
	default:
		return "", "", "", fmt.Errorf("read real index: %w", err)
	}

	stagedIntended := 0
	if len(intended) > 0 {
		tracked, err := runGitInventory(ctx, builder.Repo, "ls-files", "--cached", "-z", "--")
		if err != nil {
			return "", "", "", err
		}
		trackedSet := nulSeparatedPathSet(tracked)
		for _, path := range intended {
			if _, ok := trackedSet[path]; !ok {
				continue
			}
			if !allowStagedIntended {
				return "", "", "", fmt.Errorf("intended-untracked path %q is already tracked", path)
			}
			stagedIntended++
		}
		if stagedIntended != 0 && stagedIntended != len(intended) {
			return "", "", "", errors.New("intended-untracked paths must be either all untracked or all staged")
		}
	}
	if stagedIntended == 0 {
		if err := builder.rejectIgnoredIntended(ctx, intended); err != nil {
			return "", "", "", err
		}
	}
	for _, path := range intended {
		info, err := os.Lstat(filepath.Join(builder.Repo, filepath.FromSlash(path)))
		if err != nil {
			return "", "", "", fmt.Errorf("intended-untracked path %q: %w", path, err)
		}
		if info.IsDir() {
			return "", "", "", fmt.Errorf("intended-untracked path %q must name a file or symlink, not a directory", path)
		}
	}

	scratchFile, cleanup, err := createSnapshotIndex(filepath.Dir(indexPath))
	if err != nil {
		return "", "", "", err
	}
	scratch := scratchFile.Name()
	_ = scratchFile.Close()
	defer cleanup()
	scratchEnv := []string{"GIT_INDEX_FILE=" + scratch}

	if missingIndex {
		if err := os.Remove(scratch); err != nil {
			return "", "", "", err
		}
		if _, err := runGit(ctx, builder.Repo, scratchEnv, nil, "read-tree", "--empty"); err != nil {
			return "", "", "", err
		}
	} else {
		if err := os.WriteFile(scratch, realIndex, 0o600); err != nil {
			return "", "", "", err
		}
		// Keep the real index's timestamp so Git's racily-clean detection
		// judges the copied entries exactly as it would judge the originals.
		if err := os.Chtimes(scratch, realInfo.ModTime(), realInfo.ModTime()); err != nil {
			return "", "", "", err
		}
	}

	listing, err := runGitInventoryWithEnv(ctx, builder.Repo, scratchEnv, "ls-files", "--cached", "-z")
	if err != nil {
		return "", "", "", err
	}
	if projection != ProjectionStaged {
		if len(listing) > 0 {
			budget := stagingCommandTimeout(bytes.Count(listing, []byte{0}))
			if err := runGitDiscardOutput(ctx, builder.Repo, scratchEnv, nil, budget, "add", "-u", "--", "."); err != nil {
				return "", "", "", err
			}
		}
		if len(intended) > 0 {
			if err := addIntendedPathspecs(ctx, builder.Repo, scratchEnv, intended); err != nil {
				return "", "", "", err
			}
		}
	}
	written, err := runGit(ctx, builder.Repo, scratchEnv, nil, "write-tree")
	if err != nil {
		return "", "", "", err
	}
	candidateTree := strings.TrimSpace(string(written))
	if builder.unbornHead && projection == ProjectionStaged && candidateTree == baseTree {
		return "", "", "", errUnbornStagedCandidateEmpty
	}
	if allowStagedIntended && projection != ProjectionStaged {
		if _, err := runGit(ctx, builder.Repo, nil, nil, "diff", "--cached", "--quiet", candidateTree, "--"); err != nil {
			return "", "", "", errors.New("staged tree does not exactly match the complete reviewed candidate")
		}
	}
	proof, err := builder.untrackedProof(ctx, candidateTree, intended)
	if err != nil {
		return "", "", "", err
	}
	return baseTree, candidateTree, proof, nil
}

// readSnapshotIndex reads the real index and proves it did not change while
// being read.
func readSnapshotIndex(path string) ([]byte, os.FileInfo, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	before, err := file.Stat()
	if err != nil {
		return nil, nil, err
	}
	content, err := io.ReadAll(file)
	if err != nil {
		return nil, nil, err
	}
	after, err := file.Stat()
	if err != nil {
		return nil, nil, err
	}
	if before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) || int64(len(content)) != after.Size() {
		return nil, nil, gpErrRealIndexChanged
	}
	return content, after, nil
}

// resolveCurrentChangesBase returns the HEAD tree, or the empty tree when HEAD
// names a branch that has no commit yet. The projection is not consulted.
func (builder SnapshotBuilder) resolveCurrentChangesBase(ctx context.Context, projection Projection) (string, bool, error) {
	_ = projection
	tree, headErr := builder.resolveTree(ctx, "HEAD")
	if headErr == nil {
		return tree, false, nil
	}
	symbolic, err := runGit(ctx, builder.Repo, nil, nil, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		return "", false, headErr
	}
	ref := strings.TrimSpace(string(symbolic))
	branch, isBranch := strings.CutPrefix(ref, "refs/heads/")
	if !isBranch || branch == "" {
		return "", false, headErr
	}
	_, err = runGit(ctx, builder.Repo, nil, nil, "show-ref", "--verify", "--quiet", "--", ref)
	if err == nil {
		return "", false, headErr
	}
	var commandErr *GitCommandError
	if !errors.As(err, &commandErr) || commandErr.ExitCode != 1 {
		return "", false, err
	}
	empty, err := builder.emptyTree(ctx)
	if err != nil {
		return "", false, err
	}
	return empty, true, nil
}

// buildHeadWithIntended builds HEAD plus the intended untracked paths in a
// scratch index.
func (builder SnapshotBuilder) buildHeadWithIntended(ctx context.Context, intended []string) (string, string, error) {
	inHead := 0
	if len(intended) > 0 {
		entries, err := listTreeEntries(ctx, builder.Repo, "HEAD")
		if err != nil {
			return "", "", err
		}
		for _, path := range intended {
			if _, ok := entries[path]; ok {
				inHead++
			}
		}
		if inHead != 0 && inHead != len(intended) {
			return "", "", errors.New("intended-untracked paths must transition into HEAD all-or-none")
		}
	}
	if inHead == 0 {
		if err := builder.rejectIgnoredIntended(ctx, intended); err != nil {
			return "", "", err
		}
	}
	gitDir, err := resolveGitDirectory(ctx, builder.Repo, "--git-dir")
	if err != nil {
		return "", "", err
	}
	scratchFile, cleanup, err := createSnapshotIndex(gitDir)
	if err != nil {
		return "", "", err
	}
	scratch := scratchFile.Name()
	_ = scratchFile.Close()
	defer cleanup()
	scratchEnv := []string{"GIT_INDEX_FILE=" + scratch}

	if _, err := runGit(ctx, builder.Repo, scratchEnv, nil, "read-tree", "HEAD"); err != nil {
		return "", "", err
	}
	if len(intended) > 0 && inHead == 0 {
		if err := addIntendedPathspecs(ctx, builder.Repo, scratchEnv, intended); err != nil {
			return "", "", err
		}
	}
	written, err := runGit(ctx, builder.Repo, scratchEnv, nil, "write-tree")
	if err != nil {
		return "", "", err
	}
	candidateTree := strings.TrimSpace(string(written))
	proof, err := builder.untrackedProof(ctx, candidateTree, intended)
	if err != nil {
		return "", "", err
	}
	return candidateTree, proof, nil
}

// resolveExactRevision resolves one exact commit (against its first parent,
// or the empty tree for a root commit) or an A..B pair of exact commits.
func (builder SnapshotBuilder) resolveExactRevision(ctx context.Context, revision string) (string, string, error) {
	revision = strings.TrimSpace(revision)
	if revision == "" || strings.Contains(revision, "...") {
		return "", "", errors.New("commit-range requires one exact commit or A..B range")
	}
	if err := builder.rejectActiveLocalGraft(ctx); err != nil {
		return "", "", err
	}
	if strings.Contains(revision, "..") {
		endpoints := strings.Split(revision, "..")
		if len(endpoints) != 2 || !exactObjectPattern.MatchString(endpoints[0]) || !exactObjectPattern.MatchString(endpoints[1]) {
			return "", "", errors.New("commit-range endpoints must be full hexadecimal commit IDs")
		}
		baseTree, err := builder.resolveTree(ctx, endpoints[0])
		if err != nil {
			return "", "", err
		}
		candidateTree, err := builder.resolveTree(ctx, endpoints[1])
		if err != nil {
			return "", "", err
		}
		return baseTree, candidateTree, nil
	}
	if !exactObjectPattern.MatchString(revision) {
		return "", "", errors.New("commit-range revision must be a full hexadecimal commit ID")
	}
	verified, err := runGit(ctx, builder.Repo, nil, nil, "rev-parse", "--verify", revision+"^{commit}")
	if err != nil {
		return "", "", err
	}
	commit := strings.TrimSpace(string(verified))
	candidateTree, err := builder.resolveTree(ctx, commit)
	if err != nil {
		return "", "", err
	}
	parents, err := runGit(ctx, builder.Repo, nil, nil, "rev-list", "--parents", "-n", "1", commit)
	if err != nil {
		return "", "", err
	}
	var baseTree string
	if fields := strings.Fields(string(parents)); len(fields) > 1 {
		baseTree, err = builder.resolveTree(ctx, fields[1])
	} else {
		baseTree, err = builder.emptyTree(ctx)
	}
	if err != nil {
		return "", "", err
	}
	return baseTree, candidateTree, nil
}

// rejectActiveLocalGraft refuses while the repository-local graft file holds
// an effective line, because a graft can rewrite a commit's parents.
func (builder SnapshotBuilder) rejectActiveLocalGraft(ctx context.Context) error {
	commonDir, err := resolveGitDirectory(ctx, builder.Repo, "--git-common-dir")
	if err != nil {
		return err
	}
	graftPath := filepath.Join(commonDir, "info", "grafts")
	content, err := os.ReadFile(graftPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read repository-local Git graft file %s: %w", graftPath, err)
	}
	if !activeGraftFileContent(content) {
		return nil
	}
	return &LocalGraftActiveError{Cause: fmt.Errorf("repository-local Git graft file %s is active; it can substitute an arbitrary parent for a commit's true one, so an exact-revision snapshot cannot be trusted while it exists -- remove it (`rm %s`) or delete its offending lines before deriving one", graftPath, graftPath)} // refusal:by-design world-action: the exit is removing or editing the graft file, which the message names
}

// activeGraftFileContent reports whether a graft file holds any line other
// than blanks and comments.
func activeGraftFileContent(content []byte) bool {
	for _, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		return true
	}
	return false
}

// rejectIgnoredIntended refuses the first intended path, in canonical order,
// that the repository's ignore rules exclude.
func (builder SnapshotBuilder) rejectIgnoredIntended(ctx context.Context, intended []string) error {
	if len(intended) == 0 {
		return nil
	}
	var stdin []byte
	for _, path := range intended {
		stdin = append(stdin, path...)
		stdin = append(stdin, 0)
	}
	output, err := runGit(ctx, builder.Repo, nil, stdin, "check-ignore", "-z", "--stdin", "--no-index")
	if err != nil {
		var commandErr *GitCommandError
		if errors.As(err, &commandErr) && commandErr.ExitCode == 1 {
			return nil
		}
		return err
	}
	ignored := nulSeparatedPathSet(output)
	for _, path := range intended {
		if _, ok := ignored[path]; ok {
			return fmt.Errorf("intended-untracked path %q is ignored", path)
		}
	}
	return nil
}

// addIntendedPathspecs stages the intended paths into the index named by env.
// The paths travel on stdin as literal pathspecs, never in argv.
func addIntendedPathspecs(ctx context.Context, repo string, env []string, intended []string) error {
	if len(intended) == 0 {
		return nil
	}
	_, err := runGit(ctx, repo, env, nulJoinedPathspecs(intended), "add", "--pathspec-from-file=-", "--pathspec-file-nul")
	return err
}

func literalPathspec(logicalPath string) string {
	return ":(literal)" + logicalPath
}

func literalPathspecs(logicalPaths []string) []string {
	pathspecs := make([]string, 0, len(logicalPaths))
	for _, path := range logicalPaths {
		pathspecs = append(pathspecs, literalPathspec(path))
	}
	return pathspecs
}

func nulJoinedPathspecs(logicalPaths []string) []byte {
	if len(logicalPaths) == 0 {
		return nil
	}
	return []byte(strings.Join(literalPathspecs(logicalPaths), "\x00"))
}

// untrackedProof binds the intended paths to their complete entries in the
// candidate tree.
func (builder SnapshotBuilder) untrackedProof(ctx context.Context, candidateTree string, intended []string) (string, error) {
	if len(intended) == 0 {
		return hashCanonical("lsh.intended-untracked/v1"), nil
	}
	entries, err := listTreeEntries(ctx, builder.Repo, candidateTree)
	if err != nil {
		return "", err
	}
	sum := gpDomainHash("lsh.intended-untracked/v1")
	for _, path := range intended {
		entry, ok := entries[path]
		if !ok {
			return "", fmt.Errorf("intended-untracked path %q is absent from candidate tree", path)
		}
		writeLengthPrefixed(sum, []byte(path))
		writeLengthPrefixed(sum, entry)
	}
	return gpDigestOf(sum), nil
}

func listTreeEntries(ctx context.Context, repo string, tree string) (map[string][]byte, error) {
	output, err := runGitInventory(ctx, repo, "ls-tree", "-r", "-t", "-z", tree)
	if err != nil {
		return nil, err
	}
	return parseTreeEntries(output)
}

// parseTreeEntries maps each path of NUL-terminated ls-tree output to its
// complete record, trailing NUL included.
func parseTreeEntries(output []byte) (map[string][]byte, error) {
	entries := map[string][]byte{}
	if len(output) == 0 {
		return entries, nil
	}
	if output[len(output)-1] != 0 {
		return nil, errors.New("unexpected unterminated tree entry") // refusal:by-design world-action: Git emitted a malformed tree listing; the exit is repairing the repository, not a command
	}
	for _, record := range bytes.Split(output[:len(output)-1], []byte{0}) {
		if len(record) == 0 {
			continue
		}
		tab := bytes.IndexByte(record, '\t')
		if tab < 0 {
			return nil, fmt.Errorf("unexpected tree entry %q", string(record)) // refusal:by-design world-action: Git emitted a malformed tree record; the exit is repairing the repository, not a command
		}
		entry := make([]byte, 0, len(record)+1)
		entry = append(entry, record...)
		entries[string(record[tab+1:])] = append(entry, 0)
	}
	return entries, nil
}

func nulSeparatedPathSet(output []byte) map[string]struct{} {
	set := map[string]struct{}{}
	for _, record := range bytes.Split(output, []byte{0}) {
		if len(record) > 0 {
			set[string(record)] = struct{}{}
		}
	}
	return set
}

// ---------------------------------------------------------------------------
// Scratch index
// ---------------------------------------------------------------------------

// createSnapshotIndex creates the scratch index file. It prefers a private
// directory under a safe process temp directory and otherwise falls back to
// gitDir. The returned cleanup removes whatever was created.
func createSnapshotIndex(gitDir string) (*os.File, func(), error) {
	if base, err := filepath.Abs(os.TempDir()); err == nil && snapshotTempBaseSafe(base) {
		if directory, err := os.MkdirTemp(base, ".lsh-review-index-*"); err == nil {
			cause := validatePrivateRARDirectory(directory)
			var file *os.File
			if cause == nil {
				file, cause = createPrivateRARTempFile(directory)
			}
			if cause == nil {
				return file, func() { _ = os.RemoveAll(directory) }, nil
			}
			if removeErr := os.Remove(directory); removeErr != nil {
				return nil, nil, errors.Join(cause, removeErr)
			}
		}
	}
	file, err := os.CreateTemp(gitDir, ".lsh-review-index-*")
	if err != nil {
		return nil, nil, err
	}
	name := file.Name()
	return file, func() { _ = os.Remove(name) }, nil
}

// ---------------------------------------------------------------------------
// Validation of existing snapshots
// ---------------------------------------------------------------------------

// ValidateEvidence proves that snapshot's paths, digest, proof and identity
// follow from its trees in this repository.
func (builder SnapshotBuilder) ValidateEvidence(ctx context.Context, snapshot Snapshot) error {
	if err := validateGeneratedPathInterpretation(snapshot.GeneratedPathInterpretation); err != nil {
		return err
	}
	root, err := builder.repositoryRoot(ctx)
	if err != nil {
		return err
	}
	builder.Repo = root
	paths, err := builder.changedPaths(ctx, snapshot.BaseTree, snapshot.CandidateTree)
	if err != nil {
		return err
	}
	proof, err := builder.untrackedProof(ctx, snapshot.CandidateTree, snapshot.IntendedUntracked)
	if err != nil {
		return err
	}
	pathsDigest := digestPaths(paths)
	projection, err := canonicalProjection(snapshot.Projection)
	if err != nil {
		return err
	}
	identity := snapshotIdentityForProjection(snapshot.Kind, projection, snapshot.BaseTree, snapshot.CandidateTree, pathsDigest, proof, snapshot.IntendedUntracked, snapshot.LedgerIDs)
	if !equalStrings(paths, snapshot.Paths) || pathsDigest != snapshot.PathsDigest || proof != snapshot.IntendedUntrackedProof || identity != snapshot.Identity {
		return errors.New("snapshot paths, digests, or identity do not match Git tree evidence")
	}
	return nil
}

// BuildCorrectedCandidate combines a reviewed snapshot with an exact fix over
// it into one snapshot spanning the original base and the fixed candidate.
func (builder SnapshotBuilder) BuildCorrectedCandidate(ctx context.Context, initial, correction Snapshot) (Snapshot, error) {
	if correction.Kind != TargetFixDiff || correction.Projection != initial.Projection || correction.BaseTree != initial.CandidateTree ||
		correction.CandidateTree == correction.BaseTree || !equalStrings(correction.IntendedUntracked, initial.IntendedUntracked) {
		return Snapshot{}, errors.New("corrected candidate requires an exact fix over the reviewed snapshot") // refusal:by-design world-action: the supplied snapshots do not chain; the exit is supplying the fix built over the reviewed candidate
	}
	if err := builder.ValidateEvidence(ctx, initial); err != nil {
		return Snapshot{}, err
	}
	if err := builder.ValidateEvidence(ctx, correction); err != nil {
		return Snapshot{}, err
	}
	root, err := builder.repositoryRoot(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	builder.Repo = root
	result := initial
	result.UnbornHead = correction.UnbornHead
	result.CandidateTree = correction.CandidateTree
	result.IntendedUntrackedProof = correction.IntendedUntrackedProof
	paths, err := builder.changedPaths(ctx, initial.BaseTree, correction.CandidateTree)
	if err != nil {
		return Snapshot{}, err
	}
	result.Paths = paths
	result.PathsDigest = digestPaths(paths)
	projection, err := canonicalProjection(initial.Projection)
	if err != nil {
		return Snapshot{}, err
	}
	result.Identity = snapshotIdentityForProjection(initial.Kind, projection, result.BaseTree, result.CandidateTree, result.PathsDigest, result.IntendedUntrackedProof, result.IntendedUntracked, initial.LedgerIDs)
	if err := builder.ValidateEvidence(ctx, result); err != nil {
		return Snapshot{}, err
	}
	return result, nil
}

// ValidateLiveSnapshot proves that rebuilding expected's target from the live
// repository reproduces expected exactly.
func (builder SnapshotBuilder) ValidateLiveSnapshot(ctx context.Context, expected Snapshot) error {
	if err := builder.ValidateEvidence(ctx, expected); err != nil {
		return fmt.Errorf("validate frozen snapshot Git evidence: %w", err)
	}
	target := Target{
		Kind:              expected.Kind,
		Projection:        expected.Projection,
		IntendedUntracked: append([]string{}, expected.IntendedUntracked...),
		LedgerIDs:         append([]string(nil), expected.LedgerIDs...),
	}
	switch expected.Kind {
	case TargetBaseDiff, TargetBaseWorkspaceOverlay, TargetFixDiff:
		target.BaseRef = expected.BaseTree
	case TargetCurrentChanges:
	default:
		return fmt.Errorf("unsupported live snapshot target kind %q", expected.Kind)
	}
	live, err := builder.BuildStoredSnapshot(ctx, target)
	if err != nil {
		return fmt.Errorf("rebuild live snapshot target: %w", err)
	}
	live.GeneratedPathInterpretation = expected.GeneratedPathInterpretation
	if live.UnbornHead != expected.UnbornHead || !snapshotsEqual(expected, live) {
		return fmt.Errorf("live repository snapshot no longer matches frozen target: expected %s, got %s", expected.Identity, live.Identity)
	}
	return nil
}

// rebuildCurrentSnapshotEvidence proves that a live current-changes, base-diff
// or overlay snapshot still matches the repository at repo.
func rebuildCurrentSnapshotEvidence(ctx context.Context, repo string, snapshot Snapshot) error {
	if strings.TrimSpace(repo) == "" {
		return errors.New("repository evidence is required for invalidation")
	}
	target := Target{Kind: snapshot.Kind, Projection: snapshot.Projection}
	switch snapshot.Kind {
	case TargetCurrentChanges:
	case TargetBaseDiff, TargetBaseWorkspaceOverlay:
		target.BaseRef = snapshot.BaseTree
	default:
		return errors.New("invalidation supports only live current-changes or base-diff snapshots")
	}
	target.IntendedUntracked = append([]string{}, snapshot.IntendedUntracked...)
	live, err := (SnapshotBuilder{Repo: repo}).BuildStoredSnapshot(ctx, target)
	if err != nil {
		return err
	}
	live.GeneratedPathInterpretation = snapshot.GeneratedPathInterpretation
	if !snapshotsEqual(snapshot, live) {
		return fmt.Errorf("live repository snapshot no longer matches the reviewing authority: expected %s, got %s", snapshot.Identity, live.Identity)
	}
	return nil
}

// RebuildCommittedBaseDiffCorrectionCandidate reconstructs the base-diff
// candidate of a committed correction from a clean worktree and proves it
// stays inside the frozen authority and the remaining correction budget.
func RebuildCommittedBaseDiffCorrectionCandidate(ctx context.Context, repo string, state CompactState) (Snapshot, error) {
	if err := state.Validate(); err != nil {
		return Snapshot{}, fmt.Errorf("validate committed correction authority: %w", err)
	}
	initial := state.InitialSnapshot
	if state.State != StateCorrectionRequired || state.ProposedCorrectionLines == nil || state.CorrectionAttemptConsumed() || initial.Kind != TargetBaseDiff {
		return Snapshot{}, errors.New("committed correction reconstruction is not eligible") // refusal:by-design human-authority: only a lineage awaiting an unconsumed base-diff correction qualifies; the lifecycle state decides
	}
	builder := SnapshotBuilder{Repo: repo}
	clean, err := builder.WorktreeClean(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	if !clean {
		return Snapshot{}, errors.New("committed correction reconstruction requires a clean worktree") // refusal:by-design world-action: the exit is committing or stashing the pending worktree changes
	}
	projection, err := canonicalProjection(initial.Projection)
	if err != nil {
		return Snapshot{}, err
	}
	live, err := builder.BuildStoredSnapshot(ctx, Target{
		Kind:              TargetBaseDiff,
		Projection:        projection,
		BaseRef:           initial.BaseTree,
		IntendedUntracked: append([]string{}, initial.IntendedUntracked...),
	})
	if err != nil {
		return Snapshot{}, err
	}
	if err := builder.ValidateEvidence(ctx, live); err != nil {
		return Snapshot{}, fmt.Errorf("validate rebuilt committed correction: %w", err)
	}
	if live.UnbornHead != initial.UnbornHead || live.BaseTree != initial.BaseTree || live.Projection != initial.Projection ||
		!equalStrings(live.IntendedUntracked, initial.IntendedUntracked) || live.IntendedUntrackedProof != initial.IntendedUntrackedProof {
		return Snapshot{}, errors.New("committed correction reconstruction does not match frozen authority") // refusal:by-design world-action: the repository no longer matches the frozen review; the exit is restoring the reviewed state
	}
	if _, err := admitCorrectionScope(live.Paths, state.GenesisPaths); err != nil {
		return Snapshot{}, fmt.Errorf("committed correction exceeds frozen genesis paths: %w", err)
	}
	fix, err := builder.Build(ctx, Target{
		Kind:              TargetFixDiff,
		Projection:        projection,
		BaseRef:           state.CurrentSnapshot.CandidateTree,
		IntendedUntracked: append([]string{}, initial.IntendedUntracked...),
		LedgerIDs:         append([]string(nil), state.FixFindingIDs...),
	})
	if err != nil {
		return Snapshot{}, fmt.Errorf("rebuild committed correction delta: %w", err)
	}
	if fix.CandidateTree != live.CandidateTree {
		return Snapshot{}, fmt.Errorf("%w: rebuilt committed correction candidate changed while measuring", ErrConcurrentUpdate)
	}
	remaining, err := compactCorrectionRemainingBudget(state)
	if err != nil {
		return Snapshot{}, fmt.Errorf("derive rebuilt committed correction remaining budget: %w", err)
	}
	changed, err := builder.ChangedLines(ctx, fix)
	if err != nil {
		return Snapshot{}, fmt.Errorf("measure rebuilt committed correction: %w", err)
	}
	if changed > remaining {
		return Snapshot{}, fmt.Errorf("rebuild committed correction: %w", &CorrectionBudgetExceededError{Actual: changed, Remaining: remaining})
	}
	return live, nil
}

// ---------------------------------------------------------------------------
// Finding causality
// ---------------------------------------------------------------------------

// CandidateLocationSupportsCausality reports whether a finding location is
// supported by the candidate under the claimed causality, and whether the
// answer is degraded (binary or empty diff evidence).
func (builder SnapshotBuilder) CandidateLocationSupportsCausality(ctx context.Context, snapshot Snapshot, location string, causality CausalDisposition) (bool, bool, error) {
	if err := builder.ValidateEvidence(ctx, snapshot); err != nil {
		return false, false, err
	}
	finding, err := parseFindingLocation(location)
	if err != nil {
		return false, false, err
	}
	return builder.candidateFindingSupportsCausality(ctx, snapshot, finding, causality)
}

func (builder SnapshotBuilder) candidateFindingSupportsCausality(ctx context.Context, snapshot Snapshot, finding findingLocation, causality CausalDisposition) (bool, bool, error) {
	if stringIndex(snapshot.Paths, finding.Path) < 0 || !findingLocationHasPositiveLines(finding) {
		return false, false, nil
	}
	if causality == CausalBehaviorActivated {
		listing, err := runGit(ctx, builder.Repo, nil, nil, "ls-tree", "-z", snapshot.CandidateTree, "--", literalPathspec(finding.Path))
		if err != nil || len(listing) == 0 {
			return false, false, err
		}
		content, err := runGit(ctx, builder.Repo, nil, nil, "show", snapshot.CandidateTree+":"+finding.Path)
		if err != nil {
			return false, false, err
		}
		lines := bytes.Count(content, []byte{'\n'})
		if len(content) > 0 && content[len(content)-1] != '\n' {
			lines++
		}
		return finding.EndLine <= lines, false, nil
	}
	if causality != CausalIntroduced && causality != CausalWorsened {
		return false, false, nil
	}
	output, err := runGit(ctx, builder.Repo, nil, nil, "diff", "--unified=0", "--no-renames", "--no-ext-diff", "--no-textconv", snapshot.BaseTree, snapshot.CandidateTree, "--", literalPathspec(finding.Path))
	if err != nil {
		return false, false, err
	}
	hunkHeader := regexp.MustCompile(`(?m)^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)
	hunks := hunkHeader.FindAllSubmatch(output, -1)
	if len(hunks) == 0 && diffReportsBinaryContent(output) {
		return false, true, nil
	}
	for _, hunk := range hunks {
		start, err := strconv.Atoi(string(hunk[3]))
		if err != nil {
			continue
		}
		count := 1
		if len(hunk[4]) > 0 {
			if count, err = strconv.Atoi(string(hunk[4])); err != nil {
				continue
			}
		}
		if count > 0 && start <= finding.StartLine && finding.EndLine < start+count {
			return true, false, nil
		}
	}
	if len(hunks) == 0 && len(bytes.TrimSpace(output)) == 0 {
		return false, true, nil
	}
	return false, false, nil
}

// diffReportsBinaryContent reports whether some whole line of a diff is Git's
// binary-difference marker.
func diffReportsBinaryContent(output []byte) bool {
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.HasPrefix(line, "Binary files ") && strings.HasSuffix(line, " differ") {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Diff statistics
// ---------------------------------------------------------------------------

type rawDiffModes struct {
	status    CandidatePathStatus
	oldMode   string
	newMode   string
	oldObject string
	newObject string
}

// DiffStats measures every snapshot path between the immutable trees with an
// isolated Git configuration.
func (builder SnapshotBuilder) DiffStats(ctx context.Context, snapshot Snapshot) ([]DiffStat, error) {
	root, err := builder.repositoryRoot(ctx)
	if err != nil {
		return nil, err
	}
	isolation, cleanup, err := isolatedImmutableTreeGit(ctx, root)
	if err != nil {
		return nil, err
	}
	defer func() { _ = cleanup() }()

	numstat, err := runGitIsolated(ctx, root, isolation, nil, "diff", "--numstat", "-z", "--no-renames", "--no-ext-diff", "--no-textconv", "--ignore-submodules=none", snapshot.BaseTree, snapshot.CandidateTree, "--")
	if err != nil {
		return nil, err
	}
	stats := map[string]DiffStat{}
	for _, record := range strings.Split(string(numstat), "\x00") {
		if record == "" {
			continue
		}
		fields := strings.Split(record, "\t")
		if len(fields) != 3 {
			return nil, fmt.Errorf("unexpected immutable diff stat %q", record)
		}
		path, err := normalizeLogicalPath(fields[2])
		if err != nil {
			return nil, err
		}
		if _, duplicate := stats[path]; duplicate {
			return nil, fmt.Errorf("duplicate immutable diff stat path %q", path)
		}
		stat := DiffStat{Path: path, Generated: isGeneratedGoldenPath(path)}
		if fields[0] == "-" && fields[1] == "-" {
			stat.Binary = true
		} else {
			if stat.Additions, err = strconv.Atoi(fields[0]); err != nil {
				return nil, fmt.Errorf("parse additions for %q: %w", path, err)
			}
			if stat.Deletions, err = strconv.Atoi(fields[1]); err != nil {
				return nil, fmt.Errorf("parse deletions for %q: %w", path, err)
			}
		}
		stats[path] = stat
	}

	raw, err := runGitIsolated(ctx, root, isolation, nil, "diff", "--raw", "-z", "--no-ext-diff", "--no-textconv", "--no-renames", "--ignore-submodules=none", snapshot.BaseTree, snapshot.CandidateTree, "--")
	if err != nil {
		return nil, err
	}
	modes, err := parseRawDiffModes(raw)
	if err != nil {
		return nil, err
	}

	result := make([]DiffStat, 0, len(snapshot.Paths))
	for _, path := range snapshot.Paths {
		stat, ok := stats[path]
		if !ok {
			return nil, fmt.Errorf("immutable snapshot path %q is missing from tree diff stats", path)
		}
		mode, ok := modes[path]
		if !ok {
			return nil, fmt.Errorf("immutable snapshot path %q is missing from raw tree diff", path)
		}
		stat.OldMode = mode.oldMode
		stat.NewMode = mode.newMode
		stat.ModeOnly = mode.oldObject == mode.newObject && mode.oldMode != mode.newMode
		result = append(result, stat)
	}
	if len(stats) > len(snapshot.Paths) || len(modes) > len(snapshot.Paths) {
		return nil, errors.New("immutable tree diff contains paths outside the review snapshot")
	}
	return result, nil
}

// parseRawDiffModes parses NUL-separated `git diff --raw -z` output without
// renames into per-path modes and object IDs.
func parseRawDiffModes(payload []byte) (map[string]rawDiffModes, error) {
	records := strings.Split(string(payload), "\x00")
	modes := map[string]rawDiffModes{}
	for index := 0; index < len(records); index++ {
		header := records[index]
		if header == "" {
			continue
		}
		fields := strings.Fields(header)
		if len(fields) != 5 || len(fields[0]) != 7 || fields[0][0] != ':' || index+1 >= len(records) || records[index+1] == "" {
			return nil, fmt.Errorf("unexpected immutable raw diff record %q", header)
		}
		status := fields[4]
		if len(status) != 1 || !strings.Contains("ADMT", status) {
			return nil, fmt.Errorf("unexpected immutable raw diff status %q", status)
		}
		oldMode, newMode := fields[0][1:], fields[1]
		if !validRawGitMode(oldMode) || !validRawGitMode(newMode) {
			return nil, fmt.Errorf("unexpected immutable raw diff modes %q and %q", oldMode, newMode)
		}
		index++
		path, err := normalizeLogicalPath(records[index])
		if err != nil {
			return nil, err
		}
		if _, duplicate := modes[path]; duplicate {
			return nil, fmt.Errorf("duplicate immutable raw diff path %q", path)
		}
		modes[path] = rawDiffModes{
			status:    CandidatePathStatus(status),
			oldMode:   oldMode,
			newMode:   newMode,
			oldObject: fields[2],
			newObject: fields[3],
		}
	}
	return modes, nil
}

// validRawGitMode reports whether mode is exactly six octal digits.
func validRawGitMode(mode string) bool {
	if len(mode) != 6 {
		return false
	}
	for index := 0; index < len(mode); index++ {
		if mode[index] < '0' || mode[index] > '7' {
			return false
		}
	}
	return true
}

// isGeneratedGoldenPath reports whether a path is a golden file under a
// testdata/golden directory.
func isGeneratedGoldenPath(logicalPath string) bool {
	normalized := "/" + strings.TrimPrefix(filepath.ToSlash(logicalPath), "./")
	return strings.Contains(normalized, "/testdata/golden/") && strings.HasSuffix(normalized, ".golden")
}

// ---------------------------------------------------------------------------
// Canonical lists
// ---------------------------------------------------------------------------

// canonicalPaths normalizes, sorts and deduplicates logical paths. A nil
// input gives an empty, non-nil slice.
func canonicalPaths(values []string) ([]string, error) {
	paths := make([]string, 0, len(values))
	for _, value := range values {
		path, err := normalizeLogicalPath(value)
		if err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for index := 1; index < len(paths); index++ {
		if paths[index] == paths[index-1] {
			return nil, fmt.Errorf("duplicate intended-untracked path %q", paths[index])
		}
	}
	return paths, nil
}

// canonicalStrings trims, sorts and deduplicates identifiers named by label.
func canonicalStrings(values []string, label string) ([]string, error) {
	canonical := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" || strings.Contains(trimmed, "\x00") {
			return nil, fmt.Errorf("%s must be non-empty", label)
		}
		canonical = append(canonical, trimmed)
	}
	sort.Strings(canonical)
	for index := 1; index < len(canonical); index++ {
		if canonical[index] == canonical[index-1] {
			return nil, fmt.Errorf("duplicate %s %q", label, canonical[index])
		}
	}
	return canonical, nil
}

func gpPathsAlreadyCanonical(paths []string) bool {
	canonical, err := canonicalPaths(paths)
	return err == nil && equalStrings(canonical, paths)
}

// pathsAreSubset requires both lists to be canonical and every path to lie
// inside genesis.
func pathsAreSubset(paths, genesis []string) error {
	if !gpPathsAlreadyCanonical(paths) {
		return errors.New("snapshot paths must be canonical")
	}
	if !gpPathsAlreadyCanonical(genesis) {
		return errors.New("genesis snapshot paths must be canonical")
	}
	for _, path := range paths {
		position := sort.SearchStrings(genesis, path)
		if position >= len(genesis) || genesis[position] != path {
			return fmt.Errorf("correction path %q is outside immutable genesis scope", path)
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Workspace inventory and state probes
// ---------------------------------------------------------------------------

// DiscoverUnignoredUntracked lists the untracked, unignored paths of the
// worktree that contains Repo.
func (builder SnapshotBuilder) DiscoverUnignoredUntracked(ctx context.Context) ([]string, error) {
	root, err := builder.ResolveRepositoryRoot(ctx)
	if err != nil {
		return nil, err
	}
	output, err := runGit(ctx, root, nil, nil, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	var paths, nested []string
	for _, record := range strings.Split(string(output), "\x00") {
		switch {
		case record == "":
		case strings.HasSuffix(record, "/"):
			nested = append(nested, record)
		default:
			paths = append(paths, record)
		}
	}
	if len(nested) > 0 {
		if err := excludeRegisteredNestedWorktrees(ctx, root, nested); err != nil {
			return nil, err
		}
	}
	canonical, err := canonicalPaths(paths)
	if err != nil {
		return nil, &UntrackedScopeRefusalError{Cause: err}
	}
	return canonical, nil
}

// excludeRegisteredNestedWorktrees accepts nested repository directories only
// when they are linked worktrees of this repository.
func excludeRegisteredNestedWorktrees(ctx context.Context, root string, nested []string) error {
	registered, err := linkedWorktreeDirectories(ctx, root)
	if err != nil {
		return err
	}
	for _, record := range nested {
		directory := strings.TrimSuffix(record, "/")
		logical, err := normalizeLogicalPath(directory)
		if err != nil {
			return &UntrackedScopeRefusalError{Cause: fmt.Errorf("untracked nested repository directory %q is not addressable as review scope: %w; add it to .gitignore or move it outside this repository", directory, err)}
		}
		candidate := filepath.Join(root, filepath.FromSlash(logical))
		excluded := false
		for _, worktree := range registered {
			if pathidentity.SameDirectory(candidate, worktree) {
				excluded = true
				break
			}
		}
		// guard:population nested-worktree-scope too-tight: legitimate nested repositories are linked worktrees registered with this repository
		if !excluded {
			return &UntrackedScopeRefusalError{Cause: fmt.Errorf("untracked directory %q holds another Git repository that is not a linked worktree of this one, so it cannot enter the review candidate: add it to .gitignore, move it outside this repository, or register it as a linked worktree", logical)} // refusal:by-design world-action: the exit is ignoring, moving, or registering the nested repository, which the message names
		}
	}
	return nil
}

func linkedWorktreeDirectories(ctx context.Context, root string) ([]string, error) {
	output, err := runGit(ctx, root, nil, nil, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var directories []string
	for _, line := range strings.Split(string(output), "\n") {
		if directory, ok := strings.CutPrefix(line, "worktree "); ok && directory != "" {
			directories = append(directories, directory)
		}
	}
	return directories, nil
}

// IntendedUntrackedInventory returns the eligible untracked paths and their
// inventory digest.
func (builder SnapshotBuilder) IntendedUntrackedInventory(ctx context.Context) ([]string, string, error) {
	stop := StartStatusPhase(ctx, StatusPhaseSnapshotConstruction)
	defer stop()
	paths, err := builder.DiscoverUnignoredUntracked(ctx)
	if err != nil {
		return nil, "", err
	}
	return paths, intendedUntrackedInventoryDigest(paths), nil
}

// ValidateIntendedUntrackedSelection checks a selection against the inventory
// the caller saw and returns it canonicalized.
func (builder SnapshotBuilder) ValidateIntendedUntrackedSelection(ctx context.Context, expectedDigest string, selected []string) ([]string, error) {
	inventory, digest, err := builder.IntendedUntrackedInventory(ctx)
	if err != nil {
		return nil, err
	}
	if digest != expectedDigest {
		return nil, errors.New("untracked inventory changed; rerun `" + intendedUntrackedInventoryCommand + "` before selecting paths")
	}
	canonical, err := canonicalPaths(selected)
	if err != nil {
		return nil, err
	}
	eligible := make(map[string]struct{}, len(inventory))
	for _, path := range inventory {
		eligible[path] = struct{}{}
	}
	for _, path := range canonical {
		if _, ok := eligible[path]; !ok {
			return nil, fmt.Errorf("intended-untracked path %q is not in the current eligible inventory; rerun `"+intendedUntrackedInventoryCommand+"`", path)
		}
	}
	return canonical, nil
}

// StillUntracked returns the declared entries that are not tracked, in their
// declared order.
func (builder SnapshotBuilder) StillUntracked(ctx context.Context, declared []string) ([]string, error) {
	if len(declared) == 0 {
		return []string{}, nil
	}
	root, err := builder.ResolveRepositoryRoot(ctx)
	if err != nil {
		return nil, err
	}
	tracked, err := runGitInventory(ctx, root, "ls-files", "--cached", "-z", "--")
	if err != nil {
		return nil, err
	}
	trackedSet := nulSeparatedPathSet(tracked)
	remaining := []string{}
	for _, path := range declared {
		if _, ok := trackedSet[path]; !ok {
			remaining = append(remaining, path)
		}
	}
	return remaining, nil
}

// HasDirtyTrackedChanges reports whether a tracked file differs from HEAD.
func (builder SnapshotBuilder) HasDirtyTrackedChanges(ctx context.Context) (bool, error) {
	root, err := builder.ResolveRepositoryRoot(ctx)
	if err != nil {
		return false, err
	}
	output, err := runGit(ctx, root, nil, nil, "diff", "--name-only", "-z", "HEAD", "--")
	if err != nil {
		return false, err
	}
	return len(output) > 0, nil
}

// WorktreeClean reports whether the worktree has no change, untracked files
// included.
func (builder SnapshotBuilder) WorktreeClean(ctx context.Context) (bool, error) {
	root, err := builder.ResolveRepositoryRoot(ctx)
	if err != nil {
		return false, err
	}
	output, err := runGit(ctx, root, nil, nil, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return false, err
	}
	return len(output) == 0, nil
}
