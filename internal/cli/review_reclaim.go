package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// ReviewReclaimResult is the audit output of `lsh review reclaim`.
type ReviewReclaimResult struct {
	Operation string                                 `json:"operation"`
	Record    reviewtransaction.CompactReclaimRecord `json:"record"`
}

const r8ReviewReclaimDetails = "Quarantine one explicit incomplete compact-v2 store entry with a persisted audit record; entries holding any authoritative artifact are refused, and the refusal names the operation that admits that entry's shape when one exists — review abandon for a pristine entry — or the exact diagnosis to capture when none does. On partial failure the prepared audit record JSON is still emitted to stdout and the command exits non-zero."

// RunReviewReclaim quarantines one incomplete compact-v2 store entry.
func RunReviewReclaim(args []string, stdout io.Writer) error {
	flags := newReviewFlagSet("review reclaim", stdout, r8ReviewReclaimDetails)
	cwd := flags.String("cwd", ".", "repository path")
	lineage := flags.String("lineage", "", "explicit incomplete compact store lineage")
	reason := flags.String("reason", "", "non-empty reclaim reason")
	actor := flags.String("actor", "", "reclaim actor")
	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected review reclaim argument %q", flags.Arg(0))
	}
	if strings.TrimSpace(*lineage) == "" || strings.TrimSpace(*reason) == "" || strings.TrimSpace(*actor) == "" {
		return errors.New("review reclaim requires --lineage, --reason, and --actor")
	}

	ctx := reviewtransaction.WithGitIdentityMemo(context.Background())
	root, err := resolveReviewMutationRoot(ctx, *cwd)
	if err != nil {
		return fmt.Errorf("resolve review repository root: %w", err)
	}
	record, err := reviewtransaction.ReclaimIncompleteCompactStore(ctx, root, reviewtransaction.CompactReclaimRequest{
		LineageID: *lineage,
		Reason:    *reason,
		Actor:     *actor,
	})
	output := ReviewReclaimResult{Operation: "review/reclaim", Record: record}
	if err != nil {
		if record.QuarantinePath != "" {
			_ = encodeReviewJSON(stdout, output)
		}
		return err
	}
	return encodeReviewJSON(stdout, output)
}
