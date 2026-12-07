package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/pathquote"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// ReviewModeSchema identifies the JSON document `lsh review mode --json` prints.
const ReviewModeSchema = "lsh.review-mode/v1"

// Scopes a review mode result can report. status reports both sources.
const (
	reviewModeScopeGlobal  = "global"
	reviewModeScopeBoth    = "both"
	r5ReviewModeScopeClone = "clone"
)

// Operations accepted by `lsh review mode`.
const (
	r5ReviewModeEnable  = "enable"
	r5ReviewModeDisable = "disable"
	r5ReviewModeStatus  = "status"
)

const r5ReviewModeUsage = "Usage: lsh review mode <enable|disable|status> [--cwd <repo>] [--scope <global|clone>] [--expected-revision <revision>] [--global-only] [--json]\n" +
	"User-owned switch. Receipt-driven development is on by default: run 'lsh review mode disable' to opt out. Any off wins: a repository may disable it for this clone but can never require it, and no other clone inherits the override. status is read-only and reports both sources plus the effective mode. Enabling applies to future candidates only.\n" +
	"--global-only reads or writes only the global HOME source, without repository resolution; it requires global scope and no --expected-revision. This is a global-source view, not a project override: clone-local off still wins in ordinary status and later review operations.\n"

const r5ReviewModeDetails = "Read or set the user-controlled receipt-driven-development kill switch."

const r5ReviewModeUnavailableLine = "receipt-driven development: unavailable (the review mode could not be resolved)\n"

const r5ReviewModeCloneEnableNote = "  note:        a clone-local override can only disable, so this cleared the clone's off opinion and the global switch still decides; run `lsh review mode enable --scope global` to turn receipt-driven development on\n"

// ReviewModeResult is the machine-readable answer of `lsh review mode`.
type ReviewModeResult struct {
	Schema    string                          `json:"schema"`
	Operation string                          `json:"operation"`
	Scope     string                          `json:"scope"`
	Status    reviewtransaction.RDDModeStatus `json:"status"`
}

func r5IsHelpWord(arg string) bool {
	return arg == "help" || arg == "-h" || arg == "--help"
}

// RunReviewMode reads or writes the user's receipt-driven review switch.
func RunReviewMode(args []string, stdout io.Writer) error {
	if len(args) == 0 || r5IsHelpWord(args[0]) {
		_, err := io.WriteString(stdout, r5ReviewModeUsage)
		return err
	}
	operation := args[0]
	switch operation {
	case r5ReviewModeEnable, r5ReviewModeDisable, r5ReviewModeStatus:
	default:
		return fmt.Errorf("unknown review mode command %q", operation)
	}

	rest := args[1:]
	flags := newReviewFlagSet("review mode "+operation, stdout, r5ReviewModeDetails)
	cwd := flags.String("cwd", ".", "repository path")
	expectedRevision := flags.String("expected-revision", "", "exact clone-local revision this write replaces")
	globalOnly := flags.Bool("global-only", false, "read/write only the global HOME source; no repository resolution or project override (global scope only)")
	jsonOutput := flags.Bool("json", false, "emit the machine-readable review mode result")
	scopeFlag := flags.String("scope", reviewModeScopeGlobal, "mode source to write: global or clone")
	if err := parseReviewFlags(flags, rest); err != nil {
		return err
	}
	if reviewHelpRequested(rest) {
		return nil
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected review mode argument %q", flags.Arg(0))
	}
	scope := strings.TrimSpace(*scopeFlag)
	if scope != reviewModeScopeGlobal && scope != r5ReviewModeScopeClone {
		return fmt.Errorf("unknown review mode scope %q", *scopeFlag)
	}
	expectedGiven := false
	flags.Visit(func(f *flag.Flag) {
		if f.Name == "expected-revision" {
			expectedGiven = true
		}
	})
	if *globalOnly && (scope == r5ReviewModeScopeClone || expectedGiven) {
		return errors.New("--global-only requires --scope global (the default) and cannot be combined with --expected-revision; run `lsh review mode help` for supported combinations")
	}

	ctx := reviewtransaction.WithGitIdentityMemo(context.Background())
	result := ReviewModeResult{Schema: ReviewModeSchema, Operation: operation, Scope: scope}
	var status reviewtransaction.RDDModeStatus
	var opErr error
	switch {
	case *globalOnly:
		status, opErr = r5RunGlobalOnlyReviewMode(operation)
	case operation == r5ReviewModeStatus:
		result.Scope = reviewModeScopeBoth
		status, opErr = ReviewModeStatus(ctx, *cwd)
	case scope == reviewModeScopeGlobal:
		status, opErr = SetGlobalReviewMode(ctx, *cwd, operation == r5ReviewModeEnable)
	default:
		status, opErr = r5ApplyReviewMode(ctx, *cwd, operation, scope, *expectedRevision)
	}
	result.Status = status
	return r5EmitReviewMode(stdout, *jsonOutput, result, opErr)
}

// r5EmitReviewMode prints the result and returns the operation error first;
// a write failure surfaces only when the operation itself succeeded.
func r5EmitReviewMode(stdout io.Writer, jsonOutput bool, result ReviewModeResult, opErr error) error {
	var writeErr error
	switch {
	case jsonOutput:
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		writeErr = encoder.Encode(result)
	case opErr != nil && !reviewModeStatusResolved(result.Status):
		_, writeErr = io.WriteString(stdout, r5ReviewModeUnavailableLine)
	default:
		status := result.Status
		text := "receipt-driven development: " + reviewModeLabel(status.Effective) + " (decided by " + string(status.Source) + ")\n" +
			"  global:      " + reviewModeLabel(status.Global) + "\n" +
			"  clone-local: " + reviewModeLabel(status.CloneLocal) + "\n"
		if result.Operation == r5ReviewModeEnable && result.Scope == r5ReviewModeScopeClone &&
			status.Effective == reviewtransaction.RDDModeOff && status.Source == reviewtransaction.RDDModeSourceGlobal {
			text += r5ReviewModeCloneEnableNote
		}
		_, writeErr = io.WriteString(stdout, text)
	}
	if opErr != nil {
		return opErr
	}
	return writeErr
}

// reviewModeLabel renders a mode value for humans; the empty mode is "unset".
func reviewModeLabel(mode reviewtransaction.RDDMode) string {
	if mode == reviewtransaction.RDDModeUnset {
		return "unset"
	}
	return string(mode)
}

// reviewModeStatusResolved reports whether status names a real decision, as
// opposed to the fail-closed placeholder a failed read returns.
func reviewModeStatusResolved(status reviewtransaction.RDDModeStatus) bool {
	switch status.Source {
	case reviewtransaction.RDDModeSourceDefault:
		return status.Global == reviewtransaction.RDDModeUnset && status.CloneLocal == reviewtransaction.RDDModeUnset &&
			status.Effective == reviewtransaction.RDDModeOn
	case reviewtransaction.RDDModeSourceGlobal:
		return status.Global != reviewtransaction.RDDModeUnset
	case reviewtransaction.RDDModeSourceCloneLocal:
		return status.CloneLocal != reviewtransaction.RDDModeUnset
	}
	return false
}

func r5FailClosedReviewModeStatus() reviewtransaction.RDDModeStatus {
	return reviewtransaction.RDDModeStatus{Schema: reviewtransaction.RDDModeStatusSchema, Effective: reviewtransaction.RDDModeOff}
}

// readGlobalRDDMode reads the machine-wide switch from the install state.
func readGlobalRDDMode() (reviewtransaction.RDDGlobalMode, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return reviewtransaction.RDDGlobalMode{}, fmt.Errorf("resolve user home directory: %w", err)
	}
	current, err := state.Read(home)
	if errors.Is(err, os.ErrNotExist) {
		return reviewtransaction.RDDGlobalMode{}, nil
	}
	if err != nil {
		return reviewtransaction.RDDGlobalMode{}, fmt.Errorf("read global review mode: %w", err)
	}
	global := reviewtransaction.RDDGlobalMode{Value: current.RDDMode}
	if current.RDDModeRecordedAt != nil {
		global.RecordedAt = current.RDDModeRecordedAt.UTC()
	}
	return global, nil
}

// writeGlobalRDDMode records the machine-wide switch, keeping every other
// install state field as it was.
func writeGlobalRDDMode(operation string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve user home directory: %w", err)
	}
	return withInstallStateLock(home, func() error {
		current, err := state.Read(home)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("read global review mode: %w", err)
			}
			current = state.InstallState{}
		}
		value := string(reviewtransaction.RDDModeOff)
		if operation == r5ReviewModeEnable {
			value = string(reviewtransaction.RDDModeOn)
		}
		recordedAt := time.Now().UTC()
		current.RDDMode = value
		current.RDDModeRecordedAt = &recordedAt
		if err := state.Write(home, current); err != nil {
			return fmt.Errorf("persist global review mode: %w", err)
		}
		return nil
	})
}

// ReviewModeStatus resolves the effective review mode of repo without writing.
func ReviewModeStatus(ctx context.Context, repo string) (reviewtransaction.RDDModeStatus, error) {
	return reviewModeStatus(ctx, repo)
}

func reviewModeStatus(ctx context.Context, repo string) (reviewtransaction.RDDModeStatus, error) {
	global, err := readGlobalRDDMode()
	if err != nil {
		return r5FailClosedReviewModeStatus(), err
	}
	status, err := reviewtransaction.ResolveRDDMode(ctx, repo, global)
	if err != nil && reviewtransaction.ReviewRootResolutionReportsNoRepository(err) {
		return globalOnlyReviewModeStatus(global), nil
	}
	return status, reviewModeUnreadable(ctx, repo, global, err)
}

// SetGlobalReviewMode writes the machine-wide switch and returns the resulting
// status of repo.
func SetGlobalReviewMode(ctx context.Context, repo string, enabled bool) (reviewtransaction.RDDModeStatus, error) {
	operation := r5ReviewModeDisable
	if enabled {
		operation = r5ReviewModeEnable
	}
	return r5ApplyReviewMode(ctx, repo, operation, reviewModeScopeGlobal, "")
}

// r5ApplyReviewMode writes one switch source; a successful disable also
// forgets every stored session permission of the clone.
func r5ApplyReviewMode(ctx context.Context, repo, operation, scope, expectedRevision string) (reviewtransaction.RDDModeStatus, error) {
	status, err := r5WriteReviewModeSwitch(ctx, repo, operation, scope, expectedRevision)
	if err != nil || operation != r5ReviewModeDisable {
		return status, err
	}
	if _, revokeErr := reviewtransaction.RevokeRDDSessionPermissions(ctx, repo); revokeErr != nil {
		var bare *reviewtransaction.BareRepositoryError
		noRepository := reviewtransaction.ReviewRootResolutionReportsNoRepository(revokeErr) || errors.As(revokeErr, &bare)
		if scope == reviewModeScopeGlobal && noRepository {
			return status, nil
		}
		return status, fmt.Errorf("review mode is off, but clearing the review session permission failed: %w", revokeErr)
	}
	return status, nil
}

func r5WriteReviewModeSwitch(ctx context.Context, repo, operation, scope, expectedRevision string) (reviewtransaction.RDDModeStatus, error) {
	if scope == reviewModeScopeGlobal {
		if err := writeGlobalRDDMode(operation); err != nil {
			return r5FailClosedReviewModeStatus(), err
		}
		return reviewModeStatus(ctx, repo)
	}
	global, err := readGlobalRDDMode()
	if err != nil {
		return r5FailClosedReviewModeStatus(), err
	}
	// A clone may only disable: enabling clears its own opinion.
	target := reviewtransaction.RDDModeUnset
	if operation == r5ReviewModeDisable {
		target = reviewtransaction.RDDModeOff
	}
	token := expectedRevision
	if token == "" {
		current, resolveErr := reviewtransaction.ResolveRDDMode(ctx, repo, reviewtransaction.RDDGlobalMode{})
		switch {
		case resolveErr == nil:
			token = current.Revision
		case errors.Is(resolveErr, reviewtransaction.ErrRDDModeCorrupt):
			token = ""
		default:
			return current, reviewModeUnreadable(ctx, repo, global, resolveErr)
		}
	}
	status, err := reviewtransaction.SetCloneLocalRDDMode(ctx, repo, target, token, global)
	return status, reviewModeUnreadable(ctx, repo, global, err)
}

// globalOnlyReviewModeStatus projects the global value alone, without any
// repository.
func globalOnlyReviewModeStatus(global reviewtransaction.RDDGlobalMode) reviewtransaction.RDDModeStatus {
	status := reviewtransaction.RDDModeStatus{Schema: reviewtransaction.RDDModeStatusSchema}
	switch strings.TrimSpace(global.Value) {
	case "":
		status.Effective = reviewtransaction.RDDModeOn
		status.Source = reviewtransaction.RDDModeSourceDefault
	case string(reviewtransaction.RDDModeOn):
		status.Global = reviewtransaction.RDDModeOn
		status.Effective = reviewtransaction.RDDModeOn
		status.Source = reviewtransaction.RDDModeSourceGlobal
	case string(reviewtransaction.RDDModeOff):
		status.Global = reviewtransaction.RDDModeOff
		status.Effective = reviewtransaction.RDDModeOff
		status.Source = reviewtransaction.RDDModeSourceGlobal
	default:
		status.Effective = reviewtransaction.RDDModeOff
		status.Source = reviewtransaction.RDDModeSourceDefault
	}
	return status
}

func r5RunGlobalOnlyReviewMode(operation string) (reviewtransaction.RDDModeStatus, error) {
	if operation != r5ReviewModeStatus {
		if err := writeGlobalRDDMode(operation); err != nil {
			return r5FailClosedReviewModeStatus(), err
		}
	}
	global, err := readGlobalRDDMode()
	if err != nil {
		return r5FailClosedReviewModeStatus(), err
	}
	status := globalOnlyReviewModeStatus(global)
	value := strings.TrimSpace(global.Value)
	if value == "" || !reviewtransaction.RDDModeValueUnintelligible(value) {
		return status, nil
	}
	status.Source = reviewtransaction.RDDModeSourceGlobal
	cause := fmt.Errorf("%w: %q", reviewtransaction.ErrRDDModeUnknown, global.Value)
	home, homeErr := os.UserHomeDir()
	if homeErr != nil {
		return status, cause
	}
	return status, &ReviewModeUnreadableError{
		Scopes: []ReviewModeUnreadableScope{{Scope: reviewModeScopeGlobal, Path: state.Path(home), GlobalOnly: true}},
		Cause:  cause,
	}
}

// ReviewModeUnreadableScope names one switch source holding a value that is
// not a mode.
type ReviewModeUnreadableScope struct {
	Scope      string
	Path       string
	Repo       string
	GlobalOnly bool
}

func (scope ReviewModeUnreadableScope) r5Label() string {
	if scope.Scope == r5ReviewModeScopeClone {
		return "clone-local"
	}
	return "global"
}

// commands returns the enable and disable commands that overwrite the source.
func (scope ReviewModeUnreadableScope) commands() []string {
	suffix := " --scope=" + scope.Scope
	if scope.GlobalOnly {
		suffix += " --global-only"
	}
	if scope.Scope == r5ReviewModeScopeClone {
		suffix += " --cwd " + scope.Repo
	}
	return []string{
		"`lsh review mode enable" + suffix + "`",
		"`lsh review mode disable" + suffix + "`",
	}
}

// ReviewModeUnreadableError refuses to treat an unreadable switch as off.
type ReviewModeUnreadableError struct {
	Scopes []ReviewModeUnreadableScope
	Cause  error
}

func (err *ReviewModeUnreadableError) Error() string {
	places := make([]string, 0, len(err.Scopes))
	enables := make([]string, 0, len(err.Scopes))
	disables := make([]string, 0, len(err.Scopes))
	for _, scope := range err.Scopes {
		places = append(places, "the "+scope.r5Label()+" value in "+scope.Path)
		commands := scope.commands()
		enables = append(enables, commands[0])
		disables = append(disables, commands[1])
	}
	subject := "both review mode sources hold a value this product cannot read as a mode: " + strings.Join(places, " and ")
	if len(places) == 1 {
		subject = places[0] + " is not a mode this product can read"
	}
	return fmt.Sprintf("%s; an unreadable switch is not a disabled switch, so receipt-driven development stays managed until the value is overwritten: run %s to turn reviews on, or %s to turn them off",
		subject, strings.Join(enables, " and "), strings.Join(disables, " and "))
}

func (err *ReviewModeUnreadableError) Unwrap() error { return err.Cause }

type reviewModeUnsafePathError struct {
	Path      string
	Directory bool
	Cause     error
}

func (err *reviewModeUnsafePathError) Error() string {
	mode := "600"
	if err.Directory {
		mode = "700"
	}
	return fmt.Sprintf("the clone-local review mode path %s is unsafe; run `chmod %s %s`, then rerun the original command",
		pathquote.Quote(err.Path), mode, quotePOSIXShellToken(err.Path))
}

func (err *reviewModeUnsafePathError) Unwrap() error { return err.Cause }

type reviewModePrivateModeIneffectiveError struct {
	Path  string
	Cause error
}

func (err *reviewModePrivateModeIneffectiveError) Error() string {
	return fmt.Sprintf("the clone-local review mode path %s cannot be made private: the filesystem hosting it does not persist POSIX permission modes (WSL DrvFS without the metadata option, exFAT, and SMB without POSIX extensions all behave this way), so chmod cannot repair it; remount the drive with POSIX metadata enabled or move the repository to a filesystem that does, then rerun the original command",
		pathquote.Quote(err.Path))
}

func (err *reviewModePrivateModeIneffectiveError) Unwrap() error { return err.Cause }

type reviewModeUnsupportedFilesystemError struct {
	Refusal *reviewtransaction.UnsupportedAuthorityFilesystemError
	Cause   error
}

func (err *reviewModeUnsupportedFilesystemError) Error() string {
	return "the clone-local review mode is unavailable: " + err.Refusal.Error()
}

func (err *reviewModeUnsupportedFilesystemError) Unwrap() error { return err.Cause }

type reviewModeRepositoryRequiredError struct{ Cause error }

func (err *reviewModeRepositoryRequiredError) Error() string {
	return "clone-local review mode requires a Git repository; rerun the original command with --cwd pointing at the intended repository, or use `lsh review mode enable --scope global` or `lsh review mode disable --scope global` for machine-wide state"
}

func (err *reviewModeRepositoryRequiredError) Unwrap() error { return err.Cause }

// quotePOSIXShellToken single-quotes path for a POSIX shell.
func quotePOSIXShellToken(path string) string {
	return "'" + strings.ReplaceAll(path, "'", `'"'"'`) + "'"
}

func reviewModeUnsupportedFilesystemRefusal(err error) error {
	var unsupported *reviewtransaction.UnsupportedAuthorityFilesystemError
	if !errors.As(err, &unsupported) {
		return nil
	}
	return &reviewModeUnsupportedFilesystemError{Refusal: unsupported, Cause: err}
}

func reviewModeUnsafePathRefusal(err error) error {
	var unsafe *reviewtransaction.UnsafeRARPathError
	if !errors.As(err, &unsafe) {
		return nil
	}
	var ineffective *reviewtransaction.PrivateModeIneffectiveError
	if errors.As(err, &ineffective) {
		return &reviewModePrivateModeIneffectiveError{Path: unsafe.Path, Cause: err}
	}
	return &reviewModeUnsafePathError{Path: unsafe.Path, Directory: unsafe.Directory, Cause: err}
}

func reviewModeRepositoryRequiredRefusal(err error) error {
	if !reviewtransaction.ReviewRootResolutionReportsNoRepository(err) {
		return nil
	}
	return &reviewModeRepositoryRequiredError{Cause: err}
}

// reviewModeUnreadable turns a resolver failure into the refusal that names
// what the operator can do about it.
func reviewModeUnreadable(ctx context.Context, repo string, global reviewtransaction.RDDGlobalMode, err error) error {
	if err == nil {
		return nil
	}
	if refusal := reviewModeUnsupportedFilesystemRefusal(err); refusal != nil {
		return refusal
	}
	if refusal := reviewModeUnsafePathRefusal(err); refusal != nil {
		return refusal
	}
	if refusal := reviewModeRepositoryRequiredRefusal(err); refusal != nil {
		return refusal
	}
	var scopes []ReviewModeUnreadableScope
	if reviewtransaction.RDDModeValueUnintelligible(global.Value) {
		if home, homeErr := os.UserHomeDir(); homeErr == nil {
			scopes = append(scopes, ReviewModeUnreadableScope{Scope: reviewModeScopeGlobal, Path: state.Path(home), Repo: repo})
		}
	}
	if _, cloneErr := reviewtransaction.ResolveRDDMode(ctx, repo, reviewtransaction.RDDGlobalMode{}); cloneErr != nil {
		if path, _ := reviewtransaction.CloneLocalRDDModeRecordPath(ctx, repo); path != "" {
			scopes = append(scopes, ReviewModeUnreadableScope{Scope: r5ReviewModeScopeClone, Path: path, Repo: repo})
		}
	}
	if len(scopes) == 0 {
		return err
	}
	return &ReviewModeUnreadableError{Scopes: scopes, Cause: err}
}

// --- START authorization and the console consent ceremony ---------------

type reviewStartConsentMode string

const (
	reviewConsentModeNone           reviewStartConsentMode = ""
	reviewConsentModeRelay          reviewStartConsentMode = "relay"
	reviewConsentModeGranted        reviewStartConsentMode = "granted"
	reviewConsentModeDeclined       reviewStartConsentMode = "declined"
	reviewConsentModeGrantedSession reviewStartConsentMode = "granted-session"
)

var (
	errReviewDeclinedForCandidate = errors.New("review declined for this candidate")

	errReviewConsentDeclineWithoutQuestion = errors.New("this low-risk candidate asks no consent question, so there is nothing to decline; rerun lsh review start without --consent")

	errReviewConsentQuestionRequired = errors.New("the review consent question awaits a relayed answer; rerun lsh review start with --consent granted or --consent declined for the exact frozen candidate")
)

// reviewConsentSession is the terminal the consent question is asked on.
type reviewConsentSession struct {
	Interactive bool
	Input       io.Reader
	Output      io.Writer
}

// reviewConsole yields the console; tests replace it.
var reviewConsole = defaultReviewConsole

// defaultReviewConsole asks on stderr so stdout keeps only command output.
func defaultReviewConsole() reviewConsentSession {
	return reviewConsentSession{Interactive: r5ReviewConsoleInteractive(), Input: os.Stdin, Output: os.Stderr}
}

func r5ReviewConsoleInteractive() bool {
	if strings.TrimSpace(os.Getenv("CI")) != "" {
		return false
	}
	return r5IsCharacterDevice(os.Stdin) && r5IsCharacterDevice(os.Stderr)
}

func r5IsCharacterDevice(file *os.File) bool {
	if file == nil {
		return false
	}
	info, err := file.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// authorizeReviewStart gates a START: the switch, the managed assets, the
// decline shortcut, the preparation and finally the consent decision.
func authorizeReviewStart(ctx context.Context, repo string, assessment reviewtransaction.RiskAssessment, consent reviewStartConsentMode,
	negotiated bool, runtimeAgent string, prepare func() (reviewtransaction.CompactAtomicStartRequest, error)) (reviewtransaction.CompactAtomicStartRequest, error) {
	var none reviewtransaction.CompactAtomicStartRequest
	if err := r5AuthorizeReviewRDDOperation(ctx, repo, reviewtransaction.RDDOperationStart); err != nil {
		return none, err
	}
	if provenance := checkManagedReviewerAssets(); provenance.stale() {
		return none, reviewPreflightRefusalWithContinuation(reviewPreflightManagedAssetsReason, provenance.refusal(),
			managedAssetsContinuation(runtimeAgent, provenance.staleAssetIdentities()))
	}
	if consent == reviewConsentModeDeclined {
		if assessment.Level == reviewtransaction.RiskLow {
			return none, errReviewConsentDeclineWithoutQuestion
		}
		return none, fmt.Errorf("%w: the next candidate is asked again", errReviewDeclinedForCandidate)
	}
	request, err := prepare()
	if err != nil {
		return none, err
	}
	if err := authorizeReviewStartConsent(ctx, repo, assessment, consent, negotiated); err != nil {
		return none, err
	}
	return request, nil
}

// authorizeReviewStartConsent decides whether the candidate may be reviewed
// now, asking on the console when nothing else has answered.
func authorizeReviewStartConsent(ctx context.Context, repo string, assessment reviewtransaction.RiskAssessment, consent reviewStartConsentMode, negotiated bool) error {
	if assessment.Level == reviewtransaction.RiskLow {
		return nil
	}
	if reviewSessionPermissionHeld(ctx, repo) {
		return nil
	}
	switch consent {
	case reviewConsentModeGrantedSession:
		return rememberReviewSessionPermission(ctx, repo)
	case reviewConsentModeRelay:
		return errReviewConsentQuestionRequired
	case reviewConsentModeGranted:
		return nil
	}
	console := reviewConsole()
	if negotiated && !console.Interactive {
		return nil
	}
	asked, err := reviewtransaction.RDDConsentAsked(ctx, repo)
	if err != nil {
		fmt.Fprintf(console.Output, "lsh reviewed this change without asking: %v.\n", err)
		return nil
	}
	if asked {
		return nil
	}
	if !console.Interactive {
		if shown, shownErr := reviewConsentNoticeAlreadyShown(ctx, repo); shownErr != nil || !shown {
			fmt.Fprint(console.Output, reviewConsentSkippedNotice+"\n")
			_ = r5RecordReviewConsentNotice(ctx, repo)
		}
		return nil
	}
	session := resolveReviewSessionID() != ""
	prompt := reviewConsentPrompt(assessment)
	if session {
		prompt = reviewConsentPromptWithSession(assessment)
	}
	fmt.Fprint(console.Output, prompt)
	answer, err := readReviewConsentAnswer(console.Input)
	if err != nil {
		fmt.Fprint(console.Output, r5ReviewConsentUnreadableNotice+"\n")
		return nil
	}
	switch {
	case answer == "1":
		return recordReviewConsentAsked(ctx, repo)
	case answer == "2":
		fmt.Fprint(console.Output, r5ReviewConsentDeclinedNotice+"\n")
		return fmt.Errorf("%w: the next candidate is asked again", errReviewDeclinedForCandidate)
	case answer == "3" && session:
		if err := rememberReviewSessionPermission(ctx, repo); err != nil {
			fmt.Fprintf(console.Output, "lsh reviewed this change but could not remember the answer: %v.\n", err)
		}
		return nil
	}
	fmt.Fprint(console.Output, r5ReviewConsentUnknownNotice+"\n")
	return nil
}

// recordReviewConsentAsked sets the one-shot latch of this clone.
func recordReviewConsentAsked(ctx context.Context, repo string) error {
	if err := reviewtransaction.RecordRDDConsentAsked(ctx, repo); err != nil {
		return fmt.Errorf("record the review question as asked: %w", err)
	}
	return nil
}

func r5ReviewConsentNoticePath(ctx context.Context, repo string) (string, error) {
	lease, err := reviewtransaction.OpenRepositoryIdentityLease(ctx, repo)
	if err != nil {
		return "", err
	}
	return filepath.Join(lease.Identity().GitCommonDir, "lsh", "review-mode", "non-interactive-notice-shown"), nil
}

// reviewConsentNoticeAlreadyShown reports whether the non-interactive notice
// marker exists for this clone.
func reviewConsentNoticeAlreadyShown(ctx context.Context, repo string) (bool, error) {
	path, err := r5ReviewConsentNoticePath(ctx, repo)
	if err != nil {
		return false, err
	}
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func r5RecordReviewConsentNotice(ctx context.Context, repo string) error {
	path, err := r5ReviewConsentNoticePath(ctx, repo)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create the review notice directory: %w", err)
	}
	payload := []byte(time.Now().UTC().Format(time.RFC3339Nano) + "\n")
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		return fmt.Errorf("write the review notice marker: %w", err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		return fmt.Errorf("set the review notice marker mode: %w", err)
	}
	return nil
}

// readReviewConsentAnswer reads one answer line; an empty line means 1.
func readReviewConsentAnswer(input io.Reader) (string, error) {
	if input == nil {
		return "", errors.New("review consent console has no input")
	}
	line, err := bufio.NewReader(input).ReadString('\n')
	answer := strings.TrimSpace(line)
	if err != nil && answer == "" {
		return "", err
	}
	if answer == "" {
		return "1", nil
	}
	return answer, nil
}

// --- Consent wording ------------------------------------------------------

type reviewConsentLocale string

const (
	reviewConsentLocaleEnglish reviewConsentLocale = "en"
	reviewConsentLocaleSpanish reviewConsentLocale = "es"
)

// normalizeReviewConsentLocale accepts the two supported locales.
func normalizeReviewConsentLocale(value string) (reviewConsentLocale, error) {
	switch strings.TrimSpace(value) {
	case "", string(reviewConsentLocaleEnglish):
		return reviewConsentLocaleEnglish, nil
	case string(reviewConsentLocaleSpanish):
		return reviewConsentLocaleSpanish, nil
	}
	// refusal:by-design operator-knowledge: only the caller knows which of the two supported languages its user reads
	return "", errors.New("review consent locale must be en or es")
}

const (
	r5ReviewConsentHeadline            = "lsh can review this change before you call it done."
	r5ReviewConsentValue               = "Reviewing takes a little longer and makes the result safer."
	r5ReviewConsentRunLabel            = "Review this change"
	r5ReviewConsentNotNowLabel         = "Skip this time"
	r5ReviewConsentSessionLabel        = "Review and allow this session"
	r5ReviewConsentAnswers             = "  1) " + r5ReviewConsentRunLabel + "\n  2) " + r5ReviewConsentNotNowLabel + "\n"
	r5ReviewConsentSessionAnswer       = "  3) " + r5ReviewConsentSessionLabel + "\n"
	reviewConsentOffPathCommand        = "lsh review mode disable"
	r5ReviewConsentOffPathNote         = "To turn reviews off for good, run '" + reviewConsentOffPathCommand + "'."
	r5ReviewConsentQuestion            = "Choose 1 or 2 [1]: "
	r5ReviewConsentSessionQuestion     = "Choose 1, 2, or 3 [1]: "
	reviewConsentSkippedNotice         = "lsh reviewed this change without asking, because this session has no terminal to answer on. Run 'lsh review mode disable' to turn reviews off, or 'lsh review mode status' to see the current setting."
	r5ReviewConsentUnreadableNotice    = "lsh could not read an answer, so it reviewed this change and will ask again next time."
	r5ReviewConsentUnknownNotice       = "lsh did not recognize that answer, so it reviewed this change and will ask again next time."
	r5ReviewConsentDeclinedNotice      = "Review skipped for this candidate at your request. It will be offered again on the next change."
	reviewConsentMediumReason          = "this change is not purely passive documentation, so it gets one consolidated review."
	r5ReviewConsentSpanishMediumReason = "este cambio no es documentación puramente pasiva, por lo que recibe una revisión consolidada."
)

// reviewConsentPrompt is the two-answer console question.
func reviewConsentPrompt(assessment reviewtransaction.RiskAssessment) string {
	return r5ReviewConsentPromptHead(assessment) + r5ReviewConsentOffPathNote + "\n" + r5ReviewConsentQuestion
}

// reviewConsentPromptWithSession adds the session answer.
func reviewConsentPromptWithSession(assessment reviewtransaction.RiskAssessment) string {
	return r5ReviewConsentPromptHead(assessment) + r5ReviewConsentSessionAnswer + r5ReviewConsentOffPathNote + "\n" + r5ReviewConsentSessionQuestion
}

func r5ReviewConsentPromptHead(assessment reviewtransaction.RiskAssessment) string {
	return r5ReviewConsentHeadline + "\nWhy: " + reviewConsentReason(assessment) + "\n" + r5ReviewConsentValue + "\n" + r5ReviewConsentAnswers
}

type r5ConsentCategory int

const (
	r5ConsentCategoryBehavior r5ConsentCategory = iota
	r5ConsentCategorySecurity
	r5ConsentCategoryExecution
	r5ConsentCategoryUpdates
)

// r5ReviewConsentCategoryOf picks the reason category from structured
// signals only, never from paths or free text.
func r5ReviewConsentCategoryOf(assessment reviewtransaction.RiskAssessment) r5ConsentCategory {
	present := map[reviewtransaction.RiskSignal]bool{}
	for _, reason := range assessment.Reasons {
		present[reason.Signal] = true
	}
	for _, signal := range []reviewtransaction.RiskSignal{
		reviewtransaction.SignalAuth, reviewtransaction.SignalSecurity, reviewtransaction.SignalPayments,
		reviewtransaction.SignalDataExposure, reviewtransaction.SignalDataLoss, reviewtransaction.SignalPermissions,
	} {
		if present[signal] {
			return r5ConsentCategorySecurity
		}
	}
	if present[reviewtransaction.SignalShellProcess] {
		return r5ConsentCategoryExecution
	}
	if present[reviewtransaction.SignalUpdate] {
		return r5ConsentCategoryUpdates
	}
	return r5ConsentCategoryBehavior
}

// reviewConsentReason is the English "Why" sentence.
func reviewConsentReason(assessment reviewtransaction.RiskAssessment) string {
	switch r5ReviewConsentCategoryOf(assessment) {
	case r5ConsentCategorySecurity:
		return "Review can help identify potential security issues."
	case r5ConsentCategoryExecution:
		return "Review can help detect execution issues in these changes."
	case r5ConsentCategoryUpdates:
		return "Review can help detect update-related issues."
	}
	return "Review can help detect regressions in these changes."
}

// reviewConsentSpanishReason is the Spanish "Why" sentence.
func reviewConsentSpanishReason(assessment reviewtransaction.RiskAssessment) string {
	switch r5ReviewConsentCategoryOf(assessment) {
	case r5ConsentCategorySecurity:
		return "La revisión puede ayudar a identificar posibles problemas de seguridad."
	case r5ConsentCategoryExecution:
		return "La revisión puede ayudar a detectar problemas de ejecución en estos cambios."
	case r5ConsentCategoryUpdates:
		return "La revisión puede ayudar a detectar problemas relacionados con las actualizaciones."
	}
	return "La revisión puede ayudar a detectar regresiones en estos cambios."
}

// r5ConsentPhrasebook holds the per-language pieces of an evidence phrase.
type r5ConsentPhrasebook struct {
	preposition string
	emptyFile   string
	subjects    map[reviewtransaction.RiskReasonCode]string
	hotPaths    map[reviewtransaction.RiskSignal]string
	hotPathElse string
}

var r5EnglishPhrasebook = r5ConsentPhrasebook{
	preposition: " in ",
	emptyFile:   ", an empty file whose type cannot be determined from its content",
	subjects: map[reviewtransaction.RiskReasonCode]string{
		reviewtransaction.RiskReasonServiceToken:        "service credentials",
		reviewtransaction.RiskReasonShellSource:         "shell scripting",
		reviewtransaction.RiskReasonProcessBoundary:     "code that starts other processes",
		reviewtransaction.RiskReasonProcessScanLimit:    "code that starts other processes",
		reviewtransaction.RiskReasonDangerousSink:       "a dangerous code pattern",
		reviewtransaction.RiskReasonAgentEscalation:     "the agent that made this change flagged it as high risk",
		reviewtransaction.RiskReasonExecutableMode:      "an executable permission change",
		reviewtransaction.RiskReasonExecutableChange:    "an executable change",
		reviewtransaction.RiskReasonConfigurationChange: "a configuration change",
	},
	hotPaths: map[reviewtransaction.RiskSignal]string{
		reviewtransaction.SignalAuth:         "authentication",
		reviewtransaction.SignalSecurity:     "security",
		reviewtransaction.SignalPayments:     "payments",
		reviewtransaction.SignalDataExposure: "data exposure",
		reviewtransaction.SignalDataLoss:     "data loss",
		reviewtransaction.SignalPermissions:  "permissions",
		reviewtransaction.SignalUpdate:       "the update path",
		reviewtransaction.SignalShellProcess: "shell or process execution",
	},
	hotPathElse: "a sensitive area",
}

var r5SpanishPhrasebook = r5ConsentPhrasebook{
	preposition: " en ",
	emptyFile:   ", un archivo vacío cuyo tipo no puede determinarse por su contenido",
	subjects: map[reviewtransaction.RiskReasonCode]string{
		reviewtransaction.RiskReasonServiceToken:        "credenciales de servicio",
		reviewtransaction.RiskReasonShellSource:         "scripts de shell",
		reviewtransaction.RiskReasonProcessBoundary:     "código que inicia otros procesos",
		reviewtransaction.RiskReasonProcessScanLimit:    "código que inicia otros procesos",
		reviewtransaction.RiskReasonDangerousSink:       "un patrón de código peligroso",
		reviewtransaction.RiskReasonAgentEscalation:     "el agente que hizo este cambio lo marcó como de alto riesgo",
		reviewtransaction.RiskReasonExecutableMode:      "un cambio de permiso ejecutable",
		reviewtransaction.RiskReasonExecutableChange:    "un cambio ejecutable",
		reviewtransaction.RiskReasonConfigurationChange: "un cambio de configuración",
	},
	hotPaths: map[reviewtransaction.RiskSignal]string{
		reviewtransaction.SignalAuth:         "autenticación",
		reviewtransaction.SignalSecurity:     "seguridad",
		reviewtransaction.SignalPayments:     "pagos",
		reviewtransaction.SignalDataExposure: "exposición de datos",
		reviewtransaction.SignalDataLoss:     "pérdida de datos",
		reviewtransaction.SignalPermissions:  "permisos",
		reviewtransaction.SignalUpdate:       "la ruta de actualización",
		reviewtransaction.SignalShellProcess: "ejecución de shell o procesos",
	},
	hotPathElse: "un área sensible",
}

func (book r5ConsentPhrasebook) phrase(reason reviewtransaction.RiskReason) string {
	located := strings.TrimSpace(reason.Path) != ""
	if reason.Code == reviewtransaction.RiskReasonEmptyContent {
		if !located {
			return ""
		}
		return reason.Path + book.emptyFile
	}
	subject := book.subjects[reason.Code]
	if reason.Code == reviewtransaction.RiskReasonHotPath {
		subject = book.hotPathElse
		if named, ok := book.hotPaths[reason.Signal]; ok {
			subject = named
		}
	}
	if subject == "" {
		return ""
	}
	if located {
		return subject + book.preposition + reason.Path
	}
	return subject
}

func (book r5ConsentPhrasebook) phrases(reasons []reviewtransaction.RiskReason) []string {
	var phrases []string
	for _, reason := range reasons {
		if phrase := book.phrase(reason); phrase != "" {
			phrases = append(phrases, phrase)
		}
	}
	return phrases
}

// reviewConsentEvidencePhrases speaks each reason in English; nil when none
// can be spoken.
func reviewConsentEvidencePhrases(reasons []reviewtransaction.RiskReason) []string {
	return r5EnglishPhrasebook.phrases(reasons)
}

// reviewConsentSpanishEvidencePhrases speaks each reason in Spanish.
func reviewConsentSpanishEvidencePhrases(reasons []reviewtransaction.RiskReason) []string {
	return r5SpanishPhrasebook.phrases(reasons)
}

func r5ReviewConsentEvidence(assessment reviewtransaction.RiskAssessment, mediumReason string, phrases func([]reviewtransaction.RiskReason) []string) []string {
	switch assessment.Level {
	case reviewtransaction.RiskHigh:
		return phrases(assessment.Reasons)
	case reviewtransaction.RiskMedium:
		return append([]string{mediumReason}, phrases(assessment.Reasons)...)
	}
	return nil
}

// reviewConsentRiskEvidence lists the English evidence for the question.
func reviewConsentRiskEvidence(assessment reviewtransaction.RiskAssessment) []string {
	return r5ReviewConsentEvidence(assessment, reviewConsentMediumReason, reviewConsentEvidencePhrases)
}

// reviewConsentSpanishRiskEvidence lists the Spanish evidence for the question.
func reviewConsentSpanishRiskEvidence(assessment reviewtransaction.RiskAssessment) []string {
	return r5ReviewConsentEvidence(assessment, r5ReviewConsentSpanishMediumReason, reviewConsentSpanishEvidencePhrases)
}
