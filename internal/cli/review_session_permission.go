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

const r5ReviewConsentUsage = "Usage: lsh review consent <status|revoke>\n" +
	"Flag: --cwd <repo> selects the repository (default: the current directory).\n" +
	"Manages the 'Review and allow this session' answer to the review consent question. status is read-only and reports whether the current Claude Code session holds the permission in this repository. revoke removes the permission for every session in this repository. 'lsh review mode disable' also clears it.\n"

const r5ReviewConsentDetails = "Inspect or revoke the review session permission."

const r5ReviewSessionUnavailableText = "review session permission is unavailable: no Claude Code session could be resolved"

// errReviewSessionUnavailable reports that no Claude Code session owns this
// process, so a session answer cannot be stored.
var errReviewSessionUnavailable = errors.New(r5ReviewSessionUnavailableText)

var r5ReviewSessionUnavailableReason = reviewPreflightReason{
	Code:       "session_permission_unavailable",
	Message:    "The review session permission cannot be remembered because no Claude Code session could be resolved; answer this candidate with the granted or declined choice instead.",
	NextAction: "review.start",
}

var (
	r5ReviewSessionScratchName = regexp.MustCompile(`^lsh[A-Za-z0-9]{6}$`)
	r5ReviewSessionLedgerID    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
)

// resolveReviewSessionID names the Claude Code session this process runs in,
// or "" when none can be matched exactly.
func resolveReviewSessionID() string {
	tmp := strings.TrimSpace(os.Getenv("TMPDIR"))
	if tmp == "" || !filepath.IsAbs(tmp) {
		return ""
	}
	scratch, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		return ""
	}
	scratch = filepath.Clean(scratch)
	if !r5ReviewSessionScratchName.MatchString(filepath.Base(scratch)) {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	ledgers := filepath.Join(home, ".lsh", "scratch")
	entries, err := os.ReadDir(ledgers)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.HasSuffix(name, ".json") {
			continue
		}
		id := strings.TrimSuffix(name, ".json")
		if !r5ReviewSessionLedgerID.MatchString(id) {
			continue
		}
		payload, err := os.ReadFile(filepath.Join(ledgers, name))
		if err != nil {
			continue
		}
		var ledger session.Ledger
		if json.Unmarshal(payload, &ledger) != nil || ledger.SessionID != id || ledger.ScratchDir == "" {
			continue
		}
		owned, err := filepath.EvalSymlinks(ledger.ScratchDir)
		if err != nil || filepath.Clean(owned) != scratch {
			continue
		}
		return id
	}
	return ""
}

// reviewSessionPermissionHeld reports whether the current session holds the
// permission in repo; any failure counts as not held.
func reviewSessionPermissionHeld(ctx context.Context, repo string) bool {
	id := resolveReviewSessionID()
	if id == "" {
		return false
	}
	granted, err := reviewtransaction.RDDSessionPermissionGranted(ctx, repo, id)
	return err == nil && granted
}

// rememberReviewSessionPermission stores the permission for the current
// session in repo.
func rememberReviewSessionPermission(ctx context.Context, repo string) error {
	id := resolveReviewSessionID()
	if id == "" {
		return reviewPreflightRefusal(r5ReviewSessionUnavailableReason, errReviewSessionUnavailable)
	}
	if err := reviewtransaction.RecordRDDSessionPermission(ctx, repo, id); err != nil {
		return fmt.Errorf("remember the review session permission: %w", err)
	}
	return nil
}

// RunReviewConsent shows or revokes the review session permission.
func RunReviewConsent(args []string, stdout io.Writer) error {
	if len(args) == 0 || r5IsHelpWord(args[0]) {
		_, err := io.WriteString(stdout, r5ReviewConsentUsage)
		return err
	}
	operation := args[0]
	if operation != "status" && operation != "revoke" {
		return fmt.Errorf("unknown review consent command %q; run `lsh review consent help` for the supported commands", operation)
	}
	rest := args[1:]
	flags := newReviewFlagSet("review consent "+operation, stdout, r5ReviewConsentDetails)
	cwd := flags.String("cwd", ".", "repository path")
	if err := parseReviewFlags(flags, rest); err != nil {
		return err
	}
	if reviewHelpRequested(rest) {
		return nil
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected review consent argument %q; run `lsh review consent help` for usage", flags.Arg(0))
	}
	ctx := reviewtransaction.WithGitIdentityMemo(context.Background())
	if operation == "revoke" {
		removed, err := reviewtransaction.RevokeRDDSessionPermissions(ctx, *cwd)
		if err != nil {
			return fmt.Errorf("revoke the review session permission: %w", err)
		}
		if removed == 0 {
			_, err = io.WriteString(stdout, "review session permission: nothing to revoke for this repository\n")
			return err
		}
		_, err = fmt.Fprintf(stdout, "review session permission: revoked for this repository (%d removed)\n", removed)
		return err
	}
	id := resolveReviewSessionID()
	if id == "" {
		_, err := io.WriteString(stdout, "review session permission: unavailable, no Claude Code session could be resolved\n")
		return err
	}
	granted, err := reviewtransaction.RDDSessionPermissionGranted(ctx, *cwd, id)
	if err != nil {
		return fmt.Errorf("read the review session permission: %w", err)
	}
	line := "review session permission: not granted for this session\n"
	if granted {
		line = "review session permission: granted for this session\n"
	}
	_, err = io.WriteString(stdout, line)
	return err
}
