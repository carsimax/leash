package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const (
	reviewCaptureUnachievableCaptureOperation = "review.capture-unachievable"
	reviewUnachievableLensCaptureSchema       = "lsh.review-capture-unachievable/v1"
	reviewUnachievableLensWithdrawalSchema    = "lsh.review-capture-unachievable-withdrawal/v1"
	reviewUnachievableLensDetailLimit         = 512
)

// reviewUnachievableLensCaptureArtifact reports a recorded declaration.
type reviewUnachievableLensCaptureArtifact struct {
	Schema         string `json:"schema"`
	LineageID      string `json:"lineage_id"`
	TargetIdentity string `json:"target_identity"`
	Lens           string `json:"lens"`
	SelectedOrder  int    `json:"selected_order"`
	Reason         string `json:"reason"`
	Recorded       bool   `json:"recorded"`
}

// reviewUnachievableLensWithdrawalArtifact reports a withdrawal; Withdrawn is
// false when no declaration was recorded for the hash.
type reviewUnachievableLensWithdrawalArtifact struct {
	Schema         string `json:"schema"`
	LineageID      string `json:"lineage_id"`
	TargetIdentity string `json:"target_identity"`
	Withdrawn      bool   `json:"withdrawn"`
}

// RunReviewCaptureUnachievable records, or with --withdraw=true retracts, a
// declaration that one outstanding selected lens slot cannot be completed.
func RunReviewCaptureUnachievable(args []string, stdout io.Writer) error {
	flags := newReviewFlagSet("review capture-unachievable", stdout,
		"Declare one selected lens slot unachievable under current conditions, or retract that declaration with --withdraw=true, bound to the exact frozen request the collect transition offered for it.")
	cwd := flags.String("cwd", ".", "repository path")
	detailFlag := flags.String("detail", "", "optional bounded evidence, e.g. elapsed and limit; refused together with --withdraw")
	revision := flags.String("expected-revision", "", "exact reviewing authority revision")
	lineage := flags.String("lineage", "", "exact review lineage identifier")
	reasonFlag := flags.String("reason", "", "short machine-readable cause, e.g. relay_transport_bound_exceeded; required unless --withdraw is set")
	contextFlag := flags.String("repository-context", "", "opaque provider-issued repository context; supplied by the collect transition and verified against --cwd")
	requestHash := flags.String("request-hash", "", "exact subject-hash the collect transition offered for the declared or withdrawn slot")
	target := flags.String("target", "", "exact frozen target identity")
	withdraw := flags.Bool("withdraw", false, "retract a previously recorded unachievable declaration for the exact --request-hash instead of recording a new one")
	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() != 0 || strings.TrimSpace(*lineage) == "" || strings.TrimSpace(*target) == "" ||
		strings.TrimSpace(*revision) == "" || strings.TrimSpace(*requestHash) == "" {
		return reviewPreflightError(errors.New("review capture-unachievable requires --lineage, --target, --expected-revision, and --request-hash; `lsh review status --contract lsh.review-integration/v2 --next-transition` prints the exact bindings"))
	}
	reason := strings.TrimSpace(*reasonFlag)
	detail := strings.TrimSpace(*detailFlag)
	if *withdraw && (reason != "" || detail != "") {
		// refusal:by-design world-action: a withdrawal carries no evidence, so the operator drops --reason and --detail
		return reviewPreflightError(errors.New("review capture-unachievable --withdraw=true cannot be combined with --reason or --detail: a withdrawal retracts the exact recorded declaration and carries no new evidence"))
	}
	if !*withdraw && reason == "" {
		return reviewPreflightError(errors.New("review capture-unachievable requires --reason unless --withdraw=true is set; `lsh review status --contract lsh.review-integration/v2 --next-transition` prints the exact bindings"))
	}
	if len(detail) > reviewUnachievableLensDetailLimit {
		// refusal:by-design operator-knowledge: only the operator can shorten the evidence they supplied
		return reviewPreflightError(errors.New("review capture-unachievable --detail exceeds 512 bytes"))
	}

	ctx := reviewtransaction.WithGitIdentityMemo(context.Background())
	handle := strings.TrimSpace(*contextFlag)
	var root string
	if handle != "" {
		resolved, err := resolveOpaqueReviewRepositoryRoot(ctx, *cwd, handle, reviewtransaction.ReviewRepositoryContextBinding{
			LineageID: *lineage, TargetIdentity: *target, Revision: *revision,
		})
		if err != nil {
			return err
		}
		root = resolved
	} else {
		resolved, err := reviewtransaction.SnapshotBuilder{Repo: *cwd}.ResolveRepositoryRoot(ctx)
		if err != nil {
			return fmt.Errorf("resolve review repository root: %w", err)
		}
		root = resolved
	}
	if err := authorizeReviewAuthorityMutation(ctx, root); err != nil {
		return err
	}

	store, record, err := discoverCompactFacadeReview(ctx, root, *lineage, false)
	if err != nil {
		if handle != "" {
			return reviewOpaqueContextCause(r7AuthorityUnavailableCode, r7OpaqueContextRefresh, err)
		}
		return reviewPreflightError(fmt.Errorf("resolve reviewing authority for lineage %q under repository %q: %w", *lineage, root, err))
	}
	state := record.State
	if state.State != reviewtransaction.StateReviewing || state.LineageID != *lineage ||
		state.InitialSnapshot.Identity != *target || state.CapturePhaseRevision != *revision {
		if handle != "" {
			return reviewPreflightRefusal(reviewPreflightCaptureBindingMismatchReason,
				errors.New("review capture-unachievable binding does not match the current reviewing authority; refresh the exact native next transition by running "+reviewNextTransitionRefreshCommand+" and retry with the tokens it returns"))
		}
		return reviewPreflightRefusal(reviewPreflightCaptureBindingMismatchReason,
			fmt.Errorf("review capture-unachievable binding does not match the reviewing authority under repository %q; rerun `%s` for the exact bindings", root, reviewNextTransitionRefreshCommand))
	}

	if *withdraw {
		removed, err := store.WithdrawUnachievableLensAttempt(ctx, reviewtransaction.CompactUnachievableLensWithdrawalRequest{
			ExpectedRevision: *revision,
			TargetIdentity:   state.InitialSnapshot.Identity,
			SubjectHash:      *requestHash,
		})
		if err != nil {
			return reviewPreflightError(err)
		}
		return encodeReviewJSON(stdout, reviewUnachievableLensWithdrawalArtifact{
			Schema:         reviewUnachievableLensWithdrawalSchema,
			LineageID:      state.LineageID,
			TargetIdentity: state.InitialSnapshot.Identity,
			Withdrawn:      removed,
		})
	}

	frozen, err := reviewtransaction.SnapshotBuilder{Repo: root}.FrozenCandidateContext(ctx, state.InitialSnapshot)
	if err != nil {
		return reviewPreflightError(fmt.Errorf("derive reviewer artifact subject: %w", err))
	}
	slotLens, slotOrder, found := "", 0, false
	for order, lens := range state.SelectedLenses {
		_, active, err := state.ActiveAdmittedLensResult(order)
		if err != nil {
			return reviewPreflightError(err)
		}
		if active {
			continue
		}
		subject, err := reviewtransaction.NewArtifactSubject(state, state.CapturePhaseRevision, frozen, lens, order, "")
		if err != nil {
			return reviewPreflightError(fmt.Errorf("derive reviewer artifact subject: %w", err))
		}
		if subject.SubjectHash == *requestHash {
			slotLens, slotOrder, found = lens, order, true
			break
		}
	}
	if !found {
		return reviewPreflightRefusal(reviewPreflightCaptureBindingMismatchReason,
			errors.New("review capture-unachievable request hash does not match any outstanding selected lens slot; refresh the binding with lsh review status --cwd <repo> --contract <same-contract> --next-transition"))
	}
	if _, err := store.RecordUnachievableLensAttempt(ctx, reviewtransaction.CompactUnachievableLensAttemptRequest{
		ExpectedRevision: *revision,
		TargetIdentity:   state.InitialSnapshot.Identity,
		Lens:             slotLens,
		SelectedOrder:    slotOrder,
		SubjectHash:      *requestHash,
		Reason:           reason,
		Detail:           detail,
	}); err != nil {
		return reviewPreflightError(err)
	}
	return encodeReviewJSON(stdout, reviewUnachievableLensCaptureArtifact{
		Schema:         reviewUnachievableLensCaptureSchema,
		LineageID:      state.LineageID,
		TargetIdentity: state.InitialSnapshot.Identity,
		Lens:           slotLens,
		SelectedOrder:  slotOrder,
		Reason:         reason,
		Recorded:       true,
	})
}
