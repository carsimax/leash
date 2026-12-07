package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// ---------------------------------------------------------------------------
// Legacy facade START
// ---------------------------------------------------------------------------

// k24LegacyStartOptions holds the flags the legacy START accepts.
type k24LegacyStartOptions struct {
	cwd                     string
	lineage                 string
	policy                  string
	focus                   string
	baseRef                 string
	projection              string
	committedOnly           bool
	workspaceOverlay        bool
	allowDuplicateAuthority bool
	untrackedScope          reviewSingleValueFlag
	intendedUntracked       reviewRepeatedPathFlag
	expectedInventory       reviewSingleValueFlag
}

func k24ParseLegacyStart(args []string) (k24LegacyStartOptions, error) {
	var options k24LegacyStartOptions
	flags := flag.NewFlagSet("review start", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&options.cwd, "cwd", ".", "")
	flags.StringVar(&options.lineage, "lineage", "", "")
	flags.StringVar(&options.policy, "policy", "", "")
	flags.StringVar(&options.focus, "focus", "reliability", "")
	flags.StringVar(&options.baseRef, "base-ref", "", "")
	flags.StringVar(&options.projection, "projection", "workspace", "")
	flags.BoolVar(&options.committedOnly, "committed-only", false, "")
	flags.BoolVar(&options.workspaceOverlay, "workspace-overlay", false, "")
	flags.BoolVar(&options.allowDuplicateAuthority, "allow-duplicate-authority", false, "")
	flags.Var(&options.untrackedScope, "untracked-scope", "")
	flags.Var(&options.intendedUntracked, "intended-untracked", "")
	flags.Var(&options.expectedInventory, "expected-untracked-inventory", "")
	if err := flags.Parse(args); err != nil {
		return options, err
	}
	if flags.NArg() > 0 {
		return options, fmt.Errorf("unexpected review start argument %q", flags.Arg(0))
	}
	return options, nil
}

// k24ReviewProjection accepts the two projections a review can freeze.
func k24ReviewProjection(raw string) (reviewtransaction.Projection, bool) {
	switch projection := reviewtransaction.Projection(strings.TrimSpace(raw)); projection {
	case reviewtransaction.ProjectionWorkspace, reviewtransaction.ProjectionStaged:
		return projection, true
	}
	return "", false
}

// k24OverlayAllowed is the rule for --workspace-overlay: it needs a base ref,
// the workspace projection and no --committed-only.
func k24OverlayAllowed(baseRef string, committedOnly bool, projection reviewtransaction.Projection) bool {
	return baseRef != "" && !committedOnly && projection == reviewtransaction.ProjectionWorkspace
}

const k24OverlayRefusal = "--workspace-overlay requires --base-ref with workspace projection and is incompatible with --committed-only"

// k24ReviewTargetFor shapes the START target: current changes by default,
// a base diff with a base ref, a base-workspace overlay with the overlay.
func k24ReviewTargetFor(projection reviewtransaction.Projection, baseRef string, overlay bool) reviewtransaction.Target {
	target := reviewtransaction.Target{
		Kind:              reviewtransaction.TargetCurrentChanges,
		Projection:        projection,
		IntendedUntracked: []string{},
	}
	if baseRef != "" {
		target.Kind = reviewtransaction.TargetBaseDiff
		target.BaseRef = baseRef
		if overlay {
			target.Kind = reviewtransaction.TargetBaseWorkspaceOverlay
		}
	}
	return target
}

// runLegacyFacadeStartForTest is the retired direct facade START, rebuilt on
// the current atomic START boundary. It writes a ReviewFacadeStartResult so
// tests keep driving status, correction and capture flows from it. The
// negotiated-contract flags (--contract, --target, --agent, --consent,
// --locale, --trace) are not supported; RunReviewFacadeStart covers them.
func runLegacyFacadeStartForTest(t *testing.T, args []string, stdout io.Writer) error {
	t.Helper()
	ctx := context.Background()
	options, err := k24ParseLegacyStart(args)
	if err != nil {
		return err
	}
	root, err := reviewtransaction.SnapshotBuilder{Repo: options.cwd}.ResolveRepositoryRoot(ctx)
	if err != nil {
		return fmt.Errorf("resolve review repository root: %w", err)
	}
	builder := reviewtransaction.SnapshotBuilder{Repo: root}
	baseRef := strings.TrimSpace(options.baseRef)

	projection, ok := k24ReviewProjection(options.projection)
	if !ok {
		return fmt.Errorf("unsupported review projection %q", options.projection)
	}
	if options.workspaceOverlay && !k24OverlayAllowed(baseRef, options.committedOnly, projection) {
		return errors.New(k24OverlayRefusal)
	}
	if projection == reviewtransaction.ProjectionStaged && baseRef != "" && !options.workspaceOverlay {
		return fmt.Errorf("review start with --projection staged and --base-ref is refused because intent is ambiguous: for a staged-index review rerun with %q; for a base-diff review rerun with %q",
			"lsh review start --projection staged", "lsh review start --base-ref <ref> --committed-only")
	}
	if baseRef != "" && !options.workspaceOverlay {
		dirty, err := builder.HasDirtyTrackedChanges(ctx)
		if err != nil {
			return fmt.Errorf("detect dirty tracked changes for committed review: %w", err)
		}
		if dirty && !options.committedOnly {
			return errors.New("review start with --base-ref omits dirty tracked changes; rerun with --committed-only to acknowledge committed-only review scope")
		}
	}

	target := k24ReviewTargetFor(projection, baseRef, options.workspaceOverlay)
	scope, err := reviewIntendedUntrackedScopeForTarget(ctx, builder, options.untrackedScope, options.intendedUntracked, options.expectedInventory)
	if err != nil {
		return err
	}
	if scope.NeedsSelection {
		return reviewIntendedUntrackedSelectionRequired(scope)
	}
	target.IntendedUntracked = scope.Intended

	snapshot, err := builder.Build(ctx, target)
	if err != nil {
		return fmt.Errorf("build facade review target: %w", err)
	}
	assessment, err := builder.AssessSnapshotRisk(ctx, snapshot)
	if err != nil {
		return fmt.Errorf("classify facade review target: %w", err)
	}
	lenses, err := facadeSelectedLenses(assessment, options.focus)
	if err != nil {
		return err
	}
	lineage := strings.TrimSpace(options.lineage)
	if options.allowDuplicateAuthority && lineage == "" {
		return errors.New("--allow-duplicate-authority requires --lineage")
	}

	request, err := prepareReviewFacadeCompactAtomicStart(ctx, root, lineage, options.policy, target, snapshot, assessment, assessment.ChangedLines, lenses, "")
	if err != nil {
		return fmt.Errorf("prepare compact atomic test fixture: %w", err)
	}
	started, err := runReviewFacadeCompactAtomicStart(ctx, root, request)
	if err != nil {
		return fmt.Errorf("start compact atomic test fixture: %w", err)
	}
	state := started.Record.State
	result := reviewFacadeStartResultFor(k24StartAction(started), len(state.SelectedLenses) > 0, state)
	if state.InitialSnapshot.Identity == snapshot.Identity {
		result.RiskEvidence = reviewConsentRiskEvidence(assessment)
		switch {
		case result.ChangedFiles == 0 && state.InitialSnapshot.Kind == reviewtransaction.TargetCurrentChanges:
			result.Hint = reviewStartEmptyCandidateHint
		case result.LensesRequired:
			result.Hint = "this response's selected lenses require the frozen Git trees, changed-path manifest, and artifact subjects, which only the negotiated contract form returns; rerun with `" +
				reviewNegotiatedStartCommand(state.InitialSnapshot, "") + "` to receive them"
		}
	}
	return encodeReviewJSON(stdout, result)
}

// runLegacyFacadeStartForTestBytes runs the legacy START into a buffer.
func runLegacyFacadeStartForTestBytes(t *testing.T, args []string) ([]byte, error) {
	t.Helper()
	var output bytes.Buffer
	err := runLegacyFacadeStartForTest(t, args, &output)
	return output.Bytes(), err
}

// ---------------------------------------------------------------------------
// Compact capture straight through the store
// ---------------------------------------------------------------------------

// k24SevereSeverities and k24CandidateCausal decide which findings count as
// candidate-caused blockers.
var (
	k24SevereSeverities = map[string]bool{"CRITICAL": true, "BLOCKER": true}
	k24CandidateCausal  = map[reviewtransaction.CausalDisposition]bool{
		reviewtransaction.CausalIntroduced:        true,
		reviewtransaction.CausalBehaviorActivated: true,
		reviewtransaction.CausalWorsened:          true,
	}
)

// captureCompactTestReview admits one reviewer result per selected lens of
// record directly through the store, with findingsByOrder[order] as that
// lens's findings (none when absent), and returns the reloaded record.
func captureCompactTestReview(t *testing.T, repo string, store reviewtransaction.CompactStore, record reviewtransaction.CompactRecord, findingsByOrder map[int][]reviewtransaction.Finding) reviewtransaction.CompactRecord {
	t.Helper()
	state := record.State
	frozen, err := reviewtransaction.SnapshotBuilder{Repo: repo}.FrozenCandidateContext(t.Context(), state.InitialSnapshot)
	if err != nil {
		t.Fatal(err)
	}
	paths := make([]string, 0, len(frozen.ChangedPathManifest))
	for _, entry := range frozen.ChangedPathManifest {
		paths = append(paths, entry.Path)
	}
	inspection := reviewtransaction.ArtifactInspection{Status: reviewtransaction.ArtifactInspectionCompleted, Paths: paths}

	for order, lens := range state.SelectedLenses {
		subject, err := reviewtransaction.NewArtifactSubject(state, state.CapturePhaseRevision, frozen, lens, order, "")
		if err != nil {
			t.Fatal(err)
		}
		findings := append([]reviewtransaction.Finding{}, findingsByOrder[order]...)
		causal := []string{}
		for _, finding := range findings {
			if k24SevereSeverities[finding.Severity] && k24CandidateCausal[finding.CausalDisposition] {
				causal = append(causal, finding.ID)
			}
		}
		_, err = store.CaptureAdmittedReviewerResult(t.Context(), reviewtransaction.CompactAdmittedReviewerResultRequest{
			ExpectedRevision: state.CapturePhaseRevision,
			TargetIdentity:   state.InitialSnapshot.Identity,
			FrozenContext:    frozen,
			ArtifactSubject:  subject,
			Inspection:       inspection,
			Result: reviewtransaction.LensResult{
				Lens:     lens,
				Findings: findings,
				Evidence: []string{"historical compatibility review completed"},
			},
			CandidateCausalFindingIDs: causal,
			RawPayload:                []byte("historical reviewer output\n"),
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	reloaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return reloaded
}

// ---------------------------------------------------------------------------
// Historical approval seeding
// ---------------------------------------------------------------------------

// historicalCompatibilityCompactReceiptFixture is an approved compact
// authority persisted directly, as a receipt minted before last-event
// closure burned approvals would look.
type historicalCompatibilityCompactReceiptFixture struct {
	Record reviewtransaction.CompactRecord
	Store  reviewtransaction.CompactStore
}

// seedHistoricalApprovalForRepo seeds a historical approval for the current
// workspace changes of repo. No caller narrows the target today, so any
// startExtra argument is refused.
func seedHistoricalApprovalForRepo(t *testing.T, repo, lineage string, startExtra ...string) historicalCompatibilityCompactReceiptFixture {
	t.Helper()
	if len(startExtra) > 0 {
		t.Fatalf("historical approval fixture takes no START arguments, got %q", startExtra)
	}
	target := k24ReviewTargetFor(reviewtransaction.ProjectionWorkspace, "", false)
	return seedHistoricalCompatibilityApprovedCompactReceipt(t, repo, lineage, target)
}

// seedHistoricalCompatibilityApprovedCompactReceipt persists a reviewing
// authority for target (which the caller prepared) without dispatching any
// closure, then approves it directly.
func seedHistoricalCompatibilityApprovedCompactReceipt(t *testing.T, repo, lineage string, target reviewtransaction.Target) historicalCompatibilityCompactReceiptFixture {
	t.Helper()
	ctx := t.Context()
	root, err := reviewtransaction.SnapshotBuilder{Repo: repo}.ResolveRepositoryRoot(ctx)
	if err != nil {
		t.Fatalf("resolve historical compatibility repository root: %v", err)
	}
	builder := reviewtransaction.SnapshotBuilder{Repo: root}
	snapshot, err := builder.Build(ctx, target)
	if err != nil {
		t.Fatalf("build historical compatibility target: %v", err)
	}
	assessment, err := builder.AssessSnapshotRisk(ctx, snapshot)
	if err != nil {
		t.Fatalf("classify historical compatibility target: %v", err)
	}
	lenses, err := facadeSelectedLenses(assessment, "reliability")
	if err != nil {
		t.Fatalf("select historical compatibility lenses: %v", err)
	}
	policy, err := facadePolicyBytes("")
	if err != nil {
		t.Fatalf("load historical compatibility policy: %v", err)
	}
	state, err := reviewtransaction.NewCompactState(reviewtransaction.Start{
		LineageID:            lineage,
		Mode:                 reviewtransaction.ModeOrdinaryBounded,
		Generation:           1,
		Snapshot:             snapshot,
		PolicyHash:           facadePayloadHash(policy),
		RiskLevel:            assessment.Level,
		SelectedLenses:       lenses,
		OriginalChangedLines: &assessment.ChangedLines,
	})
	if err != nil {
		t.Fatalf("create historical compatibility reviewing state: %v", err)
	}
	store, err := reviewtransaction.CompactAuthoritativeStore(ctx, root, lineage)
	if err != nil {
		t.Fatalf("open historical compatibility review store: %v", err)
	}
	if _, err := store.Replace("", "review/start", state); err != nil {
		t.Fatalf("persist historical compatibility reviewing state: %v", err)
	}
	return seedHistoricalApprovalForLineage(t, root, lineage)
}

// seedHistoricalApprovalForLineage captures every lens of a reviewing
// lineage with no findings, completes the review and closes it clean,
// persisting the approval directly.
func seedHistoricalApprovalForLineage(t *testing.T, repo, lineage string) historicalCompatibilityCompactReceiptFixture {
	t.Helper()
	store, err := reviewtransaction.CompactAuthoritativeStore(t.Context(), repo, lineage)
	if err != nil {
		t.Fatalf("open historical compatibility review store: %v", err)
	}
	record, err := store.Load()
	if err != nil {
		t.Fatalf("load historical compatibility reviewing authority: %v", err)
	}
	if record.State.LineageID != lineage || record.State.State != reviewtransaction.StateReviewing {
		t.Fatalf("historical compatibility reviewing precondition failed: %#v", record)
	}
	captured := captureCompactTestReview(t, repo, store, record, nil)

	state := captured.State
	view, err := state.CompactReviewView()
	if err != nil {
		t.Fatal(err)
	}
	if err := state.CompleteReview(compactReviewInputFromView(view)); err != nil {
		t.Fatalf("complete historical compatibility review: %v", err)
	}
	if err := state.CloseCleanReviewOnLastEvent(); err != nil {
		t.Fatalf("close historical compatibility review: %v", err)
	}
	return k24PersistHistoricalApproval(t, store, captured, "review/complete-review", state)
}

// k24PersistHistoricalApproval writes an approved state over expected and
// checks that the store holds exactly that approval, with the recovery
// provenance of expected left as it was.
func k24PersistHistoricalApproval(t *testing.T, store reviewtransaction.CompactStore, expected reviewtransaction.CompactRecord, operation string, next reviewtransaction.CompactState) historicalCompatibilityCompactReceiptFixture {
	t.Helper()
	if next.State != reviewtransaction.StateApproved {
		t.Fatalf("historical compatibility terminal state = %q, want approved", next.State)
	}
	revision, err := store.Replace(expected.Revision, operation, next)
	if err != nil {
		t.Fatalf("persist historical compatibility approved review: %v", err)
	}
	approved, err := store.Load()
	if err != nil || approved.Revision != revision || approved.State.State != reviewtransaction.StateApproved ||
		approved.State.InitialSnapshot.Identity != expected.State.InitialSnapshot.Identity {
		t.Fatalf("historical compatibility approved record = %#v, %v", approved, err)
	}
	before, after := expected.State.Recovery, approved.State.Recovery
	switch {
	case before == nil && after != nil:
		t.Fatalf("historical compatibility direct approval acquired unexpected recovery provenance: %#v", after)
	case before != nil && (after == nil || after.PredecessorLineageID != before.PredecessorLineageID || after.PredecessorRevision != before.PredecessorRevision):
		t.Fatalf("historical compatibility recovery provenance changed: %#v", after)
	}
	return historicalCompatibilityCompactReceiptFixture{Record: approved, Store: store}
}
