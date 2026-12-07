package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// ReviewStoreResetSchema identifies the store-reset JSON output.
const ReviewStoreResetSchema = "lsh.review-store-reset-result/v1"

// ReviewStoreResetResult wraps the store reset report for --json.
type ReviewStoreResetResult struct {
	Schema    string                             `json:"schema"`
	Operation string                             `json:"operation"`
	Report    reviewtransaction.StoreResetReport `json:"report"`
}

const r8ReviewStoreResetDetails = "Remove this clone's accumulated review lineage state so reviews start from nothing. Previews by default and reports what it would remove per category; --confirm applies it. Removal is irreversible: nothing is copied aside. The receipt-driven-development kill switch, legacy attempt state, defect reports, the adapter-written reviews/ graph store, and any path this command does not recognize are preserved and reported. Reviews that have not reached a terminal state are refused unless --include-in-flight is given."

// RunReviewStoreReset previews, or with --confirm removes, this clone's
// review lineage state.
func RunReviewStoreReset(args []string, stdout io.Writer) error {
	flags := newReviewFlagSet("review store-reset", stdout, r8ReviewStoreResetDetails)
	cwd := flags.String("cwd", ".", "repository path")
	confirm := flags.Bool("confirm", false, "apply the removal instead of previewing it")
	includeInFlight := flags.Bool("include-in-flight", false, "also remove reviews that have not reached a terminal state")
	includeAdapterReviews := flags.Bool("include-adapter-reviews", false, "also remove the adapter-written reviews/ graph store, which this command's maintenance lease and in-flight refusal do not cover")
	asJSON := flags.Bool("json", false, "emit the machine-readable review store reset report")
	if err := parseReviewFlags(flags, args); err != nil {
		return err
	}
	if reviewHelpRequested(args) {
		return nil
	}
	if flags.NArg() > 0 {
		// refusal:by-design operator-knowledge: the verb takes no positional argument; its flags are listed by --help
		return fmt.Errorf("unexpected review store-reset argument %q", flags.Arg(0))
	}

	ctx := reviewtransaction.WithGitIdentityMemo(context.Background())
	request := reviewtransaction.StoreResetRequest{IncludeInFlight: *includeInFlight, IncludeAdapterReviews: *includeAdapterReviews}
	var report reviewtransaction.StoreResetReport
	var err error
	if *confirm {
		report, err = reviewtransaction.ResetReviewStore(ctx, *cwd, request)
	} else {
		report, err = reviewtransaction.SurveyReviewStore(ctx, *cwd, request)
	}
	var inFlight *reviewtransaction.StoreResetInFlightError
	attempted := *confirm && !errors.As(err, &inFlight)
	if report.Schema != "" {
		if printErr := emitReviewStoreReset(stdout, report, *asJSON, attempted, *confirm); printErr != nil && err == nil {
			return printErr
		}
	}
	return err
}

func emitReviewStoreReset(stdout io.Writer, report reviewtransaction.StoreResetReport, asJSON, attempted, confirmed bool) error {
	if !asJSON {
		return renderReviewStoreReset(stdout, report, attempted, confirmed)
	}
	payload, err := json.MarshalIndent(ReviewStoreResetResult{Schema: ReviewStoreResetSchema, Operation: "review/store-reset", Report: report}, "", "  ")
	if err != nil {
		return err
	}
	_, err = stdout.Write(append(payload, '\n'))
	return err
}

// renderReviewStoreReset writes the human report in one write.
func renderReviewStoreReset(stdout io.Writer, report reviewtransaction.StoreResetReport, attempted, confirmed bool) error {
	var text strings.Builder
	text.WriteString("review store: " + report.StoreRoot + "\n")

	removable := reviewStoreResetPresent(report.Removable)
	if len(removable) == 0 {
		text.WriteString("\nnothing to remove: this clone holds no review lineage state.\n")
	} else {
		if attempted {
			text.WriteString("\nremoved:\n")
		} else {
			text.WriteString("\nwould remove:\n")
		}
		for _, entry := range removable {
			fmt.Fprintf(&text, "  %-34s %6d file(s)  %10s%s\n", entry.Name, entry.Files, reviewStoreResetBytes(entry.Bytes), r8StoreResetStatus(entry, attempted))
		}
	}

	if preserved := reviewStoreResetPresent(report.Preserved); len(preserved) > 0 {
		text.WriteString("\npreserved:\n")
		for _, entry := range preserved {
			fmt.Fprintf(&text, "  %-34s %10s  %s\n", entry.Name, reviewStoreResetBytes(entry.Bytes), entry.Reason)
		}
	}
	if len(report.Unrecognized) > 0 {
		text.WriteString("\nleft in place, not recognized by this command:\n")
		for _, entry := range report.Unrecognized {
			fmt.Fprintf(&text, "  %-34s %10s\n", entry.Name, reviewStoreResetBytes(entry.Bytes))
		}
	}

	fmt.Fprintf(&text, "\n%d settled review(s)", report.Settled)
	if len(report.InFlight) > 0 {
		open := "still open"
		if attempted {
			open = "removed while still open"
		}
		fmt.Fprintf(&text, ", %d %s: %s", len(report.InFlight), open, strings.Join(reviewStoreResetLineages(report.InFlight), ", "))
	}
	text.WriteString("\n")
	text.WriteString(r8StoreResetClosing(report, attempted, confirmed, len(removable) > 0))

	_, err := io.WriteString(stdout, text.String())
	return err
}

func r8StoreResetStatus(entry reviewtransaction.StoreResetEntry, attempted bool) string {
	switch {
	case entry.Skipped != "":
		return "  SKIPPED: " + entry.Skipped
	case attempted && !entry.Removed:
		return "  SKIPPED"
	default:
		return ""
	}
}

func r8StoreResetClosing(report reviewtransaction.StoreResetReport, attempted, confirmed, anyRemovable bool) string {
	switch {
	case attempted:
		var text strings.Builder
		fmt.Fprintf(&text, "freed %s across %d file(s).\n", reviewStoreResetBytes(report.RemovedBytes), report.RemovedFiles)
		if report.Residue != "" {
			text.WriteString("staging directory " + report.Residue + " still exists; the bytes it holds are not reclaimed.\n")
		}
		if len(report.UnrestoredAdminDirs) > 0 {
			text.WriteString("this reset was incomplete, and it did not leave everything it skipped untouched.\n")
			text.WriteString("these worktree administrative directories were moved aside for a SKIPPED category and could not be put back:\n")
			for _, dir := range report.UnrestoredAdminDirs {
				text.WriteString("  " + dir.Original + "\n    now at " + dir.Staged + "\n")
			}
			text.WriteString("move each one back to its original path before using those candidate views again.\n")
		} else if !report.Complete {
			text.WriteString("this reset was incomplete; nothing above marked SKIPPED was removed.\n")
		}
		return text.String()
	case confirmed:
		return "nothing was removed.\n"
	case anyRemovable:
		return "nothing was removed. Re-run with --confirm to apply this. Removal is irreversible: nothing is copied aside.\n"
	default:
		return ""
	}
}

func reviewStoreResetPresent(entries []reviewtransaction.StoreResetEntry) []reviewtransaction.StoreResetEntry {
	present := make([]reviewtransaction.StoreResetEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.Present {
			present = append(present, entry)
		}
	}
	return present
}

func reviewStoreResetLineages(lineages []reviewtransaction.StoreResetLineage) []string {
	names := make([]string, 0, len(lineages))
	for _, lineage := range lineages {
		if lineage.Unreadable != "" {
			names = append(names, lineage.LineageID+" (unreadable)")
			continue
		}
		names = append(names, lineage.LineageID+" ("+string(lineage.State)+")")
	}
	sort.Strings(names)
	return names
}

// reviewStoreResetBytes renders a byte count in B, KB, MB, GB or TB.
func reviewStoreResetBytes(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	value := float64(size) / 1024
	unit := 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	return fmt.Sprintf("%.1f %s", value, units[unit])
}
