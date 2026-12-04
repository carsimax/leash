package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/session"
)

const (
	reviewConsentAnswerRunSession      = "3"
	reviewConsentAnswerRunSessionLabel = "Review and allow this session"
	reviewConsentAnswersWithSession    = reviewConsentAnswers + "  3) " + reviewConsentAnswerRunSessionLabel + "\n"
	reviewConsentQuestionWithSession   = "Choose 1, 2, or 3 [1]: "

	reviewConsentSessionGrantedEffect = "Reviews this change and skips this question for the rest of this Claude Code session in this repository; every other review gate still applies. Revoke with 'lsh review consent revoke'."

	reviewSessionPermissionNoSession = "no Claude Code session could be resolved"
)

var (
	// reviewSessionScratchName and reviewSessionSafeID mirror the session hook's
	// own naming rules: a ledger or scratch directory that does not follow them
	// never identifies a session.
	reviewSessionScratchName = regexp.MustCompile(`^lsh[A-Za-z0-9]{6}$`)
	reviewSessionSafeID      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

	errReviewSessionUnavailable = errors.New("review session permission is unavailable: " + reviewSessionPermissionNoSession)

	// reviewPreflightSessionUnavailableReason classifies a granted-session answer
	// that cannot be remembered because no Claude Code session resolves. Nothing
	// has started and nothing was persisted, so the same candidate can be
	// answered again with the granted or declined choice.
	reviewPreflightSessionUnavailableReason = reviewPreflightReason{
		Code:       "session_permission_unavailable",
		Message:    "The review session permission cannot be remembered because no Claude Code session could be resolved; answer this candidate with the granted or declined choice instead.",
		NextAction: "review.start",
	}
)

// resolveReviewSessionID names the Claude Code session this process runs in, or
// "" when it cannot be proven. The SessionStart hook records a ledger
// (~/.lsh/scratch/<session_id>.json) naming the private scratch directory it
// exports as TMPDIR into every Bash tool call, so the session is the ledger
// whose scratch directory is this process's TMPDIR. Anything short of an exact
// match fails closed: the third consent answer is then not offered.
//
// The ledger is user-writable and its owner process is not re-checked here, so
// this identifies the session for convenience only: a forged ledger can at most
// skip a prompt the same agent could already answer.
func resolveReviewSessionID() string {
	tmp := strings.TrimSpace(os.Getenv("TMPDIR"))
	if tmp == "" || !filepath.IsAbs(tmp) {
		return ""
	}
	realTmp, err := filepath.EvalSymlinks(tmp)
	if err != nil || !reviewSessionScratchName.MatchString(filepath.Base(realTmp)) {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	dir := filepath.Join(home, ".lsh", "scratch")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		name := entry.Name()
		id, ok := strings.CutSuffix(name, ".json")
		if !ok || entry.IsDir() || !reviewSessionSafeID.MatchString(id) {
			continue
		}
		payload, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		var ledger session.Ledger
		if json.Unmarshal(payload, &ledger) != nil || ledger.SessionID != id {
			continue
		}
		if scratch, err := filepath.EvalSymlinks(ledger.ScratchDir); err == nil && scratch == realTmp {
			return id
		}
	}
	return ""
}

// reviewSessionPermissionHeld reports whether the current session holds the
// standing permission for repo. Every failure reads as not held, so the
// question is asked as it is today.
func reviewSessionPermissionHeld(ctx context.Context, repo string) bool {
	id := resolveReviewSessionID()
	if id == "" {
		return false
	}
	granted, err := reviewtransaction.RDDSessionPermissionGranted(ctx, repo, id)
	return err == nil && granted
}

// rememberReviewSessionPermission persists the permission for the current
// session, or refuses when no session can be resolved.
func rememberReviewSessionPermission(ctx context.Context, repo string) error {
	id := resolveReviewSessionID()
	if id == "" {
		return reviewPreflightRefusal(reviewPreflightSessionUnavailableReason, errReviewSessionUnavailable)
	}
	if err := reviewtransaction.RecordRDDSessionPermission(ctx, repo, id); err != nil {
		return fmt.Errorf("remember the review session permission: %w", err)
	}
	return nil
}

// RunReviewConsent runs `lsh review consent <status|revoke>`: the read-only
// view of, and the way out of, the "Review and allow this session" answer.
func RunReviewConsent(args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintln(stdout, "Usage: lsh review consent <status|revoke>")
		_, _ = fmt.Fprintln(stdout, "Flag: --cwd <repo> selects the repository (default: the current directory).")
		_, _ = fmt.Fprintln(stdout, "Manages the 'Review and allow this session' answer to the review consent question. status is read-only and reports whether the current Claude Code session holds the permission in this repository. revoke removes the permission for every session in this repository. 'lsh review mode disable' also clears it.")
		return nil
	}
	operation := args[0]
	if operation != "status" && operation != "revoke" {
		return fmt.Errorf("unknown review consent command %q; run `lsh review consent help` for the supported commands", operation)
	}
	flags := newReviewFlagSet("review consent "+operation, stdout, "Inspect or revoke the review session permission.")
	cwd := flags.String("cwd", ".", "repository path")
	if err := parseReviewFlags(flags, args[1:]); err != nil {
		return err
	}
	if reviewHelpRequested(args[1:]) {
		return nil
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected review consent argument %q; run `lsh review consent help` for usage", flags.Arg(0))
	}
	ctx := reviewtransaction.WithGitIdentityMemo(context.Background())
	if operation == "revoke" {
		removed, err := reviewtransaction.RevokeRDDSessionPermissions(ctx, *cwd)
		if err != nil {
			return fmt.Errorf("revoke the review session permission: %w", err)
		}
		if removed == 0 {
			_, _ = fmt.Fprintln(stdout, "review session permission: nothing to revoke for this repository")
			return nil
		}
		_, _ = fmt.Fprintf(stdout, "review session permission: revoked for this repository (%d removed)\n", removed)
		return nil
	}
	id := resolveReviewSessionID()
	if id == "" {
		_, _ = fmt.Fprintln(stdout, "review session permission: unavailable, "+reviewSessionPermissionNoSession)
		return nil
	}
	granted, err := reviewtransaction.RDDSessionPermissionGranted(ctx, *cwd, id)
	if err != nil {
		return fmt.Errorf("read the review session permission: %w", err)
	}
	if granted {
		_, _ = fmt.Fprintln(stdout, "review session permission: granted for this session")
	} else {
		_, _ = fmt.Fprintln(stdout, "review session permission: not granted for this session")
	}
	return nil
}
