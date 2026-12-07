package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// ReviewAbandonResult is the audit output of `lsh review abandon`.
type ReviewAbandonResult struct {
	Operation string                                   `json:"operation"`
	Record    reviewtransaction.CompactReclaimRecord   `json:"record"`
	Cascaded  []reviewtransaction.CompactReclaimRecord `json:"cascaded,omitempty"`
}

const r8ReviewAbandonDetails = "Declare one review lineage lost and move it to the audited quarantine, bound to the maintainer's exact authorization of what moves. Accepts every state: terminal (approved, escalated, invalidated) and unreadable or missing review-state.json. Recovery successors of the lineage are abandoned with it, deepest first, so no orphan recovery edge remains; ancestors and unrelated lineages are never touched. Nothing is deleted. The authorization binding names the lineage and every successor that moves with it. The v2 store lock is taken without waiting: a live holder fails the command with the lock-busy error and nothing moves. An exact replay of a committed abandonment converges idempotently. On partial failure the prepared audit record JSON is still emitted to stdout and the command exits non-zero."

// RunReviewAbandon quarantines one lineage, and its recovery successors,
// bound to an exact maintainer authorization.
func RunReviewAbandon(args []string, stdout io.Writer) error {
	flags := newReviewFlagSet("review abandon", stdout, r8ReviewAbandonDetails)
	cwd := flags.String("cwd", ".", "repository path")
	lineage := flags.String("lineage", "", "compact store lineage to abandon")
	revision := flags.String("expected-revision", "", "exact current authority revision")
	reason := flags.String("reason", "", "abandonment reason: operator_disposition or retired_schema")
	actor := flags.String("actor", "", "abandonment actor")
	authorization := flags.String("maintainer-authorization", "", "exact LF-only v2 binding (eight lines, plus one line per extra entry that moves); run review abandon with no flags to print the template and where every value is read")
	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected review abandon argument %q", flags.Arg(0))
	}
	for _, value := range []string{*lineage, *revision, *reason, *actor, *authorization} {
		if strings.TrimSpace(value) == "" {
			return errors.New(reviewAbandonInputsRefusal(*cwd))
		}
	}

	ctx := reviewtransaction.WithGitIdentityMemo(context.Background())
	root, err := resolveReviewOperationRoot(ctx, *cwd, reviewtransaction.RDDOperationAbandon)
	if err != nil {
		return withPlainReviewContinuation(fmt.Errorf("resolve review repository root: %w", err))
	}
	result, err := reviewtransaction.AbandonCompactStore(ctx, root, reviewtransaction.CompactAbandonRequest{
		LineageID:               *lineage,
		ExpectedRevision:        *revision,
		Reason:                  *reason,
		Actor:                   *actor,
		MaintainerAuthorization: *authorization,
	})
	output := ReviewAbandonResult{Operation: "review/abandon", Record: result.CompactReclaimRecord, Cascaded: result.Cascaded}
	if err != nil {
		if result.QuarantinePath != "" || len(result.Cascaded) > 0 {
			_ = encodeReviewJSON(stdout, output)
		}
		return err
	}
	return encodeReviewJSON(stdout, output)
}

// reviewAbandonInputsRefusal tells the maintainer where every abandon input is
// read and prints the authorization template with placeholders.
func reviewAbandonInputsRefusal(cwd string) string {
	template := reviewtransaction.RenderCompactAbandonAuthorization(
		"<--lineage>", "<--expected-revision>", "<entries[].snapshot_identity>", "<--actor>", "<--reason>",
		reviewtransaction.CompactDiscardedWorkSummary{},
	)
	placeholders := strings.NewReplacer(
		"captured_lens_results=\n", "captured_lens_results=<entries[].discarded_work.captured_lens_results comma-joined with \",\" in listed order>\n",
		"findings_present=false\n", "findings_present=<entries[].discarded_work.findings_present>\n",
		"evidence_records_present=false\n", "evidence_records_present=<entries[].discarded_work.evidence_records_present>\n",
	)
	return "review abandon requires --lineage, --expected-revision, --reason, --actor, and --maintainer-authorization.\n" +
		"Read every value you cannot invent from the persisted authority, in the entries[] row for the lineage you are abandoning, with:\n" +
		"lsh review status --cwd " + cwd + "\n" +
		"--lineage = entries[].lineage_id\n" +
		"--expected-revision = entries[].revision\n" +
		"snapshot_identity = entries[].snapshot_identity\n" +
		"discarded_work = entries[].discarded_work; use captured_lens_results comma-joined with \",\" in listed order\n" +
		fmt.Sprintf("--reason = %q or %q\n", reviewtransaction.CompactAbandonReasonOperatorDisposition, reviewtransaction.CompactAbandonReasonRetiredSchema) +
		"You choose --actor; the binding uses it with surrounding whitespace trimmed.\n" +
		"For an entry whose record cannot be read (unreadable or missing review-state.json) revision and snapshot_identity are \"unavailable\".\n" +
		"If abandoning the lineage also moves recovery successors, or its discarded work cannot be verified, the binding gains extra lines after actor= (discarded_work=unverifiable, one cascade=<lineage>@<revision> ... line per successor); a refusal for a wrong binding prints the exact one, so the human reads and approves exactly what moves.\n" +
		"--maintainer-authorization is exactly these final eight lines, joined by LF, with no trailing newline:\n" +
		placeholders.Replace(template)
}
