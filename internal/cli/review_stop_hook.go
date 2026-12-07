package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const (
	reviewStopHookSchema         = "lsh.review-stop-hook/v1"
	reviewStopHookReminderSchema = "lsh.review-stop-hook-reminder/v1"
)

// maxReviewStopHookPayloadBytes caps the hook payload read from stdin.
const maxReviewStopHookPayloadBytes = 1 << 20

// reviewStopHookSessionIDPattern is the session id shape safe to use as a
// file name; any other id is reminded every time and never recorded.
var reviewStopHookSessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

const (
	r9StopHookDetails       = "Read one Claude Code hook payload from stdin (SessionStart or Stop). On SessionStart, record the repository's current unreviewed-candidate identity as this session's baseline, with no output. On Stop, when receipt-driven development is enabled and the repository holds a candidate the session did not start with, print one reminder that routes the agent through the selectorless STATUS preflight before it reports completion. Every other case -- including an unrecognized hook_event_name -- is silent, and this command never runs review start itself."
	r9HookEventSessionStart = "SessionStart"
	r9HookEventStop         = "Stop"
	r9DecisionBlock         = "block"
	r9NoPendingChanges      = "has no pending changes"
)

type reviewStopHookPayload struct {
	SessionID      string `json:"session_id"`
	TranscriptPath string `json:"transcript_path"`
	Cwd            string `json:"cwd"`
	HookEventName  string `json:"hook_event_name"`
	StopHookActive bool   `json:"stop_hook_active"`
}

type reviewStopHookOutput struct {
	Schema   string `json:"schema"`
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

type reviewStopHookReminderRecord struct {
	Schema                 string `json:"schema"`
	TargetIdentity         string `json:"target_identity,omitempty"`
	BaselineTargetIdentity string `json:"baseline_target_identity,omitempty"`
	LastSeenTargetIdentity string `json:"last_seen_target_identity,omitempty"`
}

// RunReviewStopHook is `lsh review stop-hook`, reading the payload from
// os.Stdin and writing diagnostics to os.Stderr.
func RunReviewStopHook(args []string, stdout io.Writer) error {
	return runReviewStopHook(args, os.Stdin, stdout, os.Stderr)
}

func runReviewStopHook(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	flags := newReviewFlagSet("review stop-hook", stderr, r9StopHookDetails)
	agentFlag := flags.String("agent", "", "required; generated active runtime identity (only claude-code is accepted today)")
	cwdFlag := flags.String("cwd", "", "optional; overrides the hook payload's cwd")
	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() > 0 {
		// refusal:by-design operator-knowledge: the hook command line is generated configuration; only its author knows the intended arguments
		return reviewPreflightError(fmt.Errorf("unexpected review stop-hook argument %q", flags.Arg(0)))
	}
	agent := strings.TrimSpace(*agentFlag)
	if agent != string(model.AgentClaudeCode) {
		// refusal:by-design operator-knowledge: the hook command line is generated configuration; only its author knows which runtime installed it
		return reviewPreflightError(fmt.Errorf("review stop-hook requires --agent to be claude-code; got %q", agent))
	}
	raw, err := io.ReadAll(io.LimitReader(stdin, maxReviewStopHookPayloadBytes))
	if err != nil {
		return fmt.Errorf("review stop-hook: read hook payload: %w", err)
	}
	var payload reviewStopHookPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return fmt.Errorf("review stop-hook: decode hook payload: %w", err)
	}
	repo := strings.TrimSpace(*cwdFlag)
	if repo == "" {
		repo = strings.TrimSpace(payload.Cwd)
	}
	ctx := reviewtransaction.WithGitIdentityMemo(context.Background())
	switch payload.HookEventName {
	case r9HookEventSessionStart:
		return runReviewStopHookSessionStart(ctx, agent, repo, payload)
	case r9HookEventStop:
		return runReviewStopHookStop(ctx, agent, repo, payload, stdout)
	default:
		return nil
	}
}

// runReviewStopHookSessionStart records the session's baseline candidate.
func runReviewStopHookSessionStart(ctx context.Context, agent, repo string, payload reviewStopHookPayload) error {
	_, target, _, ok, err := reviewStopHookResolveTargetIdentity(ctx, agent, repo)
	if err != nil || !ok {
		return err
	}
	if !reviewStopHookSessionIDPattern.MatchString(payload.SessionID) {
		return nil
	}
	if err := recordReviewStopHookBaseline(payload.SessionID, target); err != nil {
		return fmt.Errorf("review stop-hook: record baseline: %w", err)
	}
	return nil
}

// runReviewStopHookStop prints at most one blocking reminder.
func runReviewStopHookStop(ctx context.Context, agent, repo string, payload reviewStopHookPayload, stdout io.Writer) error {
	if payload.StopHookActive {
		return nil
	}
	var review bytes.Buffer
	target, reminded, err := runReviewStopHookReviewReminder(ctx, agent, repo, payload.SessionID, &review)
	if err != nil {
		return err
	}
	if err := writeStopHookOutput(stdout, verifierSettleReminder(payload.TranscriptPath), review.String()); err != nil {
		return err
	}
	if reminded && reviewStopHookSessionIDPattern.MatchString(payload.SessionID) {
		return recordReviewStopHookReminder(payload.SessionID, target)
	}
	return nil
}

// runReviewStopHookReviewReminder writes the review reminder line into out
// when one is due, and returns the reminded target.
func runReviewStopHookReviewReminder(ctx context.Context, agent, repo, sessionID string, out io.Writer) (string, bool, error) {
	root, target, status, ok, err := reviewStopHookResolveTargetIdentity(ctx, agent, repo)
	if err != nil || !ok {
		return "", false, err
	}
	transition := status.NextTransition
	if transition == nil || transition.Kind != reviewNextTransitionExecute || transition.Execute == nil || transition.Execute.Operation != r9OperationStart {
		return "", false, nil
	}
	start := transition.Execute
	if !reviewStopHookReviewDue(ctx, agent, root, start.Arguments) {
		return "", false, nil
	}
	if reviewStopHookSessionIDPattern.MatchString(sessionID) {
		quiet, err := r9StopHookQuiet(root, target, sessionID)
		if err != nil || quiet {
			return "", false, err
		}
	}
	line, err := json.Marshal(reviewStopHookOutput{
		Schema:   reviewStopHookSchema,
		Decision: r9DecisionBlock,
		Reason:   reviewStopHookReasonText(root, agent, target, start.Command),
	})
	if err != nil {
		return "", false, err
	}
	if _, err := out.Write(append(line, '\n')); err != nil {
		return "", false, err
	}
	return target, true, nil
}

// r9StopHookQuiet reports whether this session must not be reminded about
// target: it started with it, was already reminded about it, or a fresh
// consent-stale marker says the candidate is still moving.
func r9StopHookQuiet(root, target, sessionID string) (bool, error) {
	record, err := readReviewStopHookRecord(sessionID)
	if err != nil {
		return false, err
	}
	if r9RecordCovers(record, target) {
		return true, nil
	}
	marker, found, markerErr := readReviewConsentStaleMarker(root)
	if markerErr != nil || !found || time.Since(marker.LastRefusedAt) >= reviewConsentStaleMarkerWindow {
		return false, nil
	}
	if record.LastSeenTargetIdentity == target {
		return false, nil
	}
	return true, recordReviewStopHookLastSeen(sessionID, target)
}

// r9RecordCovers: the recorded baseline or reminded target is this target.
func r9RecordCovers(record reviewStopHookReminderRecord, target string) bool {
	return record.BaselineTargetIdentity != "" && record.BaselineTargetIdentity == target ||
		record.TargetIdentity != "" && record.TargetIdentity == target
}

// reviewStopHookReasonText is the six-line reminder.
func reviewStopHookReasonText(root, agent, target, startCommand string) string {
	return strings.Join([]string{
		fmt.Sprintf("Receipt-driven development is enabled for this repository, and it holds an unreviewed candidate (target_identity %s).", target),
		"By the review contract entry rule, you must run the selectorless STATUS preflight below and route only from its returned next_transition before reporting completion; never infer a command from prose or a stale reply.",
		fmt.Sprintf("Run: lsh review status --cwd %s --contract %s --agent %s --next-transition", root, ReviewIntegrationContractV2, agent),
		fmt.Sprintf("STATUS returned this exact provider-issued START (carrying --consent=relay); run it unchanged: %s", startCommand),
		"If that START returns a consent envelope, relay it to the human losslessly and never answer it on the human's behalf.",
		"This hook never runs review start itself, and it reminds once per session and candidate.",
	}, "\n")
}

// reviewStopHookResolveTargetIdentity resolves the repository's current
// candidate through STATUS. ok is false whenever the hook has nothing to say.
func reviewStopHookResolveTargetIdentity(ctx context.Context, agent, repo string) (string, string, ReviewTargetStatusResult, bool, error) {
	var none ReviewTargetStatusResult
	if repo == "" {
		return "", "", none, false, nil
	}
	root, err := (reviewtransaction.SnapshotBuilder{Repo: repo}).ResolveRepositoryRoot(ctx)
	if err != nil {
		return "", "", none, false, nil
	}
	global, err := readGlobalRDDMode()
	if err != nil {
		return "", "", none, false, fmt.Errorf("review stop-hook: read global review mode: %w", err)
	}
	mode, err := reviewtransaction.ResolveRDDMode(ctx, root, global)
	if err != nil {
		if reviewStopHookAuthorityUnsupported(err) {
			return "", "", none, false, nil
		}
		return "", "", none, false, fmt.Errorf("review stop-hook: resolve review mode: %w", err)
	}
	if !mode.Enabled() {
		return "", "", none, false, nil
	}
	var out bytes.Buffer
	statusArgs := []string{"--cwd", root, "--contract", ReviewIntegrationContractV2, "--agent", agent, "--next-transition"}
	if err := runReviewStatus(ctx, statusArgs, &out); err != nil {
		if reviewStopHookAuthorityUnsupported(err) {
			return "", "", none, false, nil
		}
		return "", "", none, false, fmt.Errorf("review stop-hook: review status: %w", err)
	}
	var status ReviewTargetStatusResult
	if err := json.Unmarshal(out.Bytes(), &status); err != nil {
		return "", "", none, false, fmt.Errorf("review stop-hook: decode review status: %w", err)
	}
	return root, status.TargetIdentity, status, true, nil
}

// reviewStopHookAuthorityUnsupported reports a review authority that cannot
// live on this filesystem anywhere in the error chain.
func reviewStopHookAuthorityUnsupported(err error) bool {
	var unsupported *reviewtransaction.UnsupportedAuthorityFilesystemError
	return errors.As(err, &unsupported)
}

// reviewStopHookReviewDue asks assess, in process and with the offered
// START's selectors, whether the candidate is due. It fails closed.
func reviewStopHookReviewDue(ctx context.Context, agent, root string, startArguments []ReviewTransitionArgument) bool {
	args := []string{"--cwd", root, "--json"}
	if strings.TrimSpace(agent) != "" {
		args = append(args, "--agent", agent)
	}
	args = append(args, reviewStopHookAssessSelectors(startArguments)...)
	var out bytes.Buffer
	if err := RunReviewAssess(args, &out); err != nil {
		return !strings.Contains(err.Error(), r9NoPendingChanges)
	}
	var assessment ReviewAssessmentResult
	if json.Unmarshal(out.Bytes(), &assessment) != nil {
		return true
	}
	if assessment.ReviewDue {
		return true
	}
	switch assessment.ReviewDueReason {
	case reviewAssessDueReasonPassive, reviewAssessDueReasonAlreadyReviewed:
		return reviewStopHookLiveReviewInFlight(ctx, root)
	default:
		return false
	}
}

// reviewStopHookAssessSelectors mirrors a committed-only START selector set.
func reviewStopHookAssessSelectors(arguments []ReviewTransitionArgument) []string {
	var baseRef, committedOnly string
	for _, argument := range arguments {
		switch argument.Name {
		case "base-ref":
			baseRef = argument.Value
		case "committed-only":
			committedOnly = argument.Value
		}
	}
	if strings.TrimSpace(baseRef) == "" || committedOnly != "true" {
		return nil
	}
	return []string{"--base-ref", baseRef, "--committed-only"}
}

// reviewStopHookLiveReviewInFlight reports a compact store of root whose
// review has not reached a settled state. Unreadable stores do not count.
func reviewStopHookLiveReviewInFlight(ctx context.Context, root string) bool {
	stores, err := reviewtransaction.DiscoverCompactStores(ctx, root)
	if err != nil {
		return false
	}
	for _, store := range stores {
		record, err := store.LoadContext(ctx)
		if err != nil {
			continue
		}
		switch record.State.State {
		case reviewtransaction.StateApproved, reviewtransaction.StateEscalated, reviewtransaction.StateInvalidated:
		default:
			return true
		}
	}
	return false
}

// reviewStopHookRecordPath is the per-session record under HOME.
func reviewStopHookRecordPath(sessionID string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home directory: %w", err)
	}
	return filepath.Join(home, ".lsh", "review-stop-hook", "v1", sessionID+".json"), nil
}

// readReviewStopHookRecord reads the session record; a missing or corrupt
// record reads as empty.
func readReviewStopHookRecord(sessionID string) (reviewStopHookReminderRecord, error) {
	path, err := reviewStopHookRecordPath(sessionID)
	if err != nil {
		return reviewStopHookReminderRecord{}, err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return reviewStopHookReminderRecord{}, nil
		}
		return reviewStopHookReminderRecord{}, err
	}
	var record reviewStopHookReminderRecord
	if json.Unmarshal(raw, &record) != nil {
		return reviewStopHookReminderRecord{}, nil
	}
	return record, nil
}

// r9UpdateStopHookRecord applies change to the session record and writes it
// back atomically, unless change reports there is nothing to write.
func r9UpdateStopHookRecord(sessionID string, change func(*reviewStopHookReminderRecord) bool) error {
	record, err := readReviewStopHookRecord(sessionID)
	if err != nil {
		return err
	}
	if !change(&record) {
		return nil
	}
	record.Schema = reviewStopHookReminderSchema
	path, err := reviewStopHookRecordPath(sessionID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	encoded, err := json.Marshal(record)
	if err != nil {
		return err
	}
	_, err = filemerge.WriteFileAtomic(path, encoded, 0o644)
	return err
}

func recordReviewStopHookBaseline(sessionID, target string) error {
	return r9UpdateStopHookRecord(sessionID, func(record *reviewStopHookReminderRecord) bool {
		record.BaselineTargetIdentity = target
		return true
	})
}

func recordReviewStopHookLastSeen(sessionID, target string) error {
	return r9UpdateStopHookRecord(sessionID, func(record *reviewStopHookReminderRecord) bool {
		if record.LastSeenTargetIdentity == target {
			return false
		}
		record.LastSeenTargetIdentity = target
		return true
	})
}

func recordReviewStopHookReminder(sessionID, target string) error {
	return r9UpdateStopHookRecord(sessionID, func(record *reviewStopHookReminderRecord) bool {
		if r9RecordCovers(*record, target) {
			return false
		}
		record.TargetIdentity = target
		return true
	})
}
