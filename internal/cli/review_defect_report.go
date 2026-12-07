package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

const (
	reviewDefectReportDirName         = "defect-reports"
	reviewDefectReportRedactionMarker = "<redacted>"
	reviewToolFaultDefectClausePrefix = " A defect report was saved at "

	r4ResidueDefectPrecondition = "a mutating review operation failed in a way no typed classification anticipated, so its true outcome is unknown to the tool"
)

// Patterns of the defect-report privacy gate. Product contract and schema
// ids are protected first; the three redactions then run in this order.
var (
	reviewDefectReportPublicIdentifierRegexp = regexp.MustCompile(`lsh\.[A-Za-z0-9.-]+/v[0-9]+`)
	reviewDefectReportEnvAssignmentRegexp    = regexp.MustCompile(`\b[A-Z][A-Z0-9_]{2,}=\S+`)
	reviewDefectReportEmailRegexp            = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	reviewDefectReportAbsolutePathRegexp     = regexp.MustCompile("(?:[A-Za-z]:)?[\\\\/][^\\s\"'`]+")
)

// reviewDefectReportInput is the caller-supplied content of a defect report.
type reviewDefectReportInput struct {
	Operation            string
	ReasonCode           string
	ErrorMessage         string
	TerminalPrecondition string
	StateIdentifiers     map[string]string
}

// reviewDefectReport is a complete, scrubbed defect report.
type reviewDefectReport struct {
	Version   string
	Commit    string
	OS        string
	Arch      string
	Input     reviewDefectReportInput
	Generated time.Time
}

// reviewLshVersionAndCommit reports the running build's version and commit.
func reviewLshVersionAndCommit() (string, string) {
	version, commit := "dev", "unknown"
	stamped := strings.TrimSpace(AppVersion)
	if stamped != "" && stamped != "dev" {
		version = stamped
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return version, commit
	}
	if version == "dev" && info.Main.Version != "" && info.Main.Version != "(devel)" {
		version = strings.TrimPrefix(info.Main.Version, "v")
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" && setting.Value != "" {
			commit = setting.Value
		}
	}
	return version, commit
}

// newReviewDefectReport stamps and scrubs a report for the running build.
func newReviewDefectReport(input reviewDefectReportInput) reviewDefectReport {
	version, commit := reviewLshVersionAndCommit()
	return reviewDefectReport{
		Version:   version,
		Commit:    commit,
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
		Input:     reviewScrubDefectReportInput(input),
		Generated: time.Now().UTC(),
	}
}

func reviewDefectReportPlaceholder(index int) string {
	return "\x00" + strconv.Itoa(index) + "\x00"
}

// reviewScrubDefectReportField is the privacy gate for caller-visible prose:
// first line only, environment assignments, emails and paths redacted, with
// product contract ids kept.
func reviewScrubDefectReportField(value string) string {
	if value == "" {
		return ""
	}
	if index := strings.IndexByte(value, '\n'); index >= 0 {
		value = value[:index]
	}
	var protected []string
	value = reviewDefectReportPublicIdentifierRegexp.ReplaceAllStringFunc(value, func(match string) string {
		protected = append(protected, match)
		return reviewDefectReportPlaceholder(len(protected) - 1)
	})
	value = reviewDefectReportEnvAssignmentRegexp.ReplaceAllLiteralString(value, reviewDefectReportRedactionMarker)
	value = reviewDefectReportEmailRegexp.ReplaceAllLiteralString(value, reviewDefectReportRedactionMarker)
	value = reviewDefectReportAbsolutePathRegexp.ReplaceAllLiteralString(value, reviewDefectReportRedactionMarker)
	for index, identifier := range protected {
		value = strings.ReplaceAll(value, reviewDefectReportPlaceholder(index), identifier)
	}
	return strings.TrimSpace(value)
}

// reviewScrubDefectReportIdentifierValue scrubs a value that must read as a
// single token; anything still holding a space is redacted whole.
func reviewScrubDefectReportIdentifierValue(value string) string {
	scrubbed := reviewScrubDefectReportField(value)
	if strings.Contains(scrubbed, " ") {
		return reviewDefectReportRedactionMarker
	}
	return scrubbed
}

func reviewScrubDefectReportInput(input reviewDefectReportInput) reviewDefectReportInput {
	scrubbed := reviewDefectReportInput{
		Operation:            reviewScrubDefectReportField(input.Operation),
		ReasonCode:           reviewScrubDefectReportField(input.ReasonCode),
		ErrorMessage:         reviewScrubDefectReportField(input.ErrorMessage),
		TerminalPrecondition: reviewScrubDefectReportField(input.TerminalPrecondition),
	}
	if len(input.StateIdentifiers) > 0 {
		scrubbed.StateIdentifiers = make(map[string]string, len(input.StateIdentifiers))
		for key, value := range input.StateIdentifiers {
			scrubbed.StateIdentifiers[reviewScrubDefectReportField(key)] = reviewScrubDefectReportIdentifierValue(value)
		}
	}
	return scrubbed
}

// render produces the Markdown body of the report.
func (report reviewDefectReport) render() string {
	var body strings.Builder
	body.WriteString("# Bug Description\n\n")
	body.WriteString("lsh reached a tool-internal fault state (`" + report.Input.ReasonCode + "`) that should never happen. " + report.Input.TerminalPrecondition + "\n\n")
	body.WriteString("## Steps to Reproduce\n\n")
	body.WriteString("Not automatically captured. Re-run the operation that surfaced this:\n\n")
	body.WriteString("```\n" + report.Input.Operation + "\n```\n\n")
	body.WriteString("## Expected Behavior\n\nThe operation completes, or reports a caller-actionable stop.\n\n")
	body.WriteString("## Actual Behavior\n\n" + report.Input.ErrorMessage + "\n\n")
	body.WriteString("## lsh Version\n\n" + report.Version + " (" + report.Commit + ")\n\n")
	body.WriteString("## Operating System\n\n" + report.OS + "/" + report.Arch + "\n\n")
	body.WriteString("## AI Agent / Client\n\nUnspecified (filled automatically; edit if known)\n\n")
	body.WriteString("## Affected Area\n\nCLI (commands, flags)\n\n")
	body.WriteString("## Logs / Error Output\n\n```\n")
	body.WriteString("reason_code: " + report.Input.ReasonCode + "\n")
	keys := make([]string, 0, len(report.Input.StateIdentifiers))
	for key := range report.Input.StateIdentifiers {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		body.WriteString(key + ": " + report.Input.StateIdentifiers[key] + "\n")
	}
	body.WriteString("generated_at: " + report.Generated.Format(time.RFC3339) + "\n```\n")
	return body.String()
}

// reviewDefectReportFileName derives a stable file name from the reason and
// the content digest, so identical reports collapse onto one file.
func reviewDefectReportFileName(reasonCode, content string) string {
	slug := "tool-fault"
	if reasonCode != "" {
		slug = strings.Map(func(char rune) rune {
			switch {
			case char >= 'a' && char <= 'z', char >= '0' && char <= '9', char == '-':
				return char
			case char >= 'A' && char <= 'Z':
				return char - 'A' + 'a'
			}
			return '-'
		}, reasonCode)
	}
	sum := sha256.Sum256([]byte(content))
	return slug + "-" + hex.EncodeToString(sum[:])[:12] + ".md"
}

// writeReviewDefectReport saves the report under the Git common directory,
// never in the working tree, and returns its path.
func writeReviewDefectReport(ctx context.Context, root string, report reviewDefectReport) (string, error) {
	lease, err := reviewtransaction.OpenRepositoryIdentityLease(ctx, root)
	if err != nil {
		return "", fmt.Errorf("resolve repository identity for defect report: %w", err)
	}
	directory := filepath.Join(lease.Identity().GitCommonDir, "lsh", reviewDefectReportDirName)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return "", fmt.Errorf("create defect report directory: %w", err)
	}
	content := report.render()
	path := filepath.Join(directory, reviewDefectReportFileName(report.Input.ReasonCode, content))
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return "", fmt.Errorf("write defect report: %w", err)
	}
	return path, nil
}

func reviewToolFaultDefectClause(reportPath string) string {
	return reviewToolFaultDefectClausePrefix + reportPath + "."
}

// reviewGenerateToolFaultDefectReport saves a report and returns the clause
// naming it; a failed save yields no clause and never masks the fault.
func reviewGenerateToolFaultDefectReport(ctx context.Context, root string, input reviewDefectReportInput) string {
	path, err := writeReviewDefectReport(ctx, root, newReviewDefectReport(input))
	if err != nil {
		return ""
	}
	return reviewToolFaultDefectClause(path)
}

// reviewUnexpectedFaultDefectReportClause saves a report only for residue
// failures of operations that mutate for these arguments.
func reviewUnexpectedFaultDefectReportClause(ctx context.Context, operation string, args []string, failure ReviewIntegrationFailure) string {
	if failure.Code != r4CodeOutcomeUnknown {
		return ""
	}
	row, ok := reviewIntegrationOperationByName(operation)
	if !ok || !reviewIntegrationOperationMutates(row, args) {
		return ""
	}
	values, _ := safeReviewIntegrationArguments(operation, args)
	root := strings.TrimSpace(values["cwd"])
	if root == "" {
		root = "."
	}
	errorText := failure.Cause
	if errorText == "" {
		errorText = failure.Message
	}
	identifiers := map[string]string{"operation": operation, "phase": failure.Phase}
	if failure.LineageID != "" {
		identifiers["lineage"] = failure.LineageID
	}
	return reviewGenerateToolFaultDefectReport(ctx, root, reviewDefectReportInput{
		Operation:            reviewDefectReportOperationShape(row.Command, operation, args),
		ReasonCode:           r4CodeOutcomeUnknown,
		ErrorMessage:         errorText,
		TerminalPrecondition: r4ResidueDefectPrecondition,
		StateIdentifiers:     identifiers,
	})
}

// reviewDefectReportOperationShape renders the invocation without any value:
// the verb, then the parsed flag names in order when the arguments are valid.
func reviewDefectReportOperationShape(command, operation string, args []string) string {
	shape := "review " + command
	values, valid := safeReviewIntegrationArguments(operation, args)
	if !valid {
		return shape
	}
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		shape += " --" + name
	}
	return shape
}

// reviewAppendUnexpectedFaultDefectClause decorates a residue error with the
// clause of the report it caused; every other error passes unchanged.
func reviewAppendUnexpectedFaultDefectClause(ctx context.Context, operation string, args []string, err error) error {
	if err == nil {
		return nil
	}
	if operation == "" {
		return err
	}
	failure := newReviewIntegrationFailure(operation, args, err)
	clause := reviewUnexpectedFaultDefectReportClause(ctx, operation, args, failure)
	if clause == "" {
		return err
	}
	return fmt.Errorf("%w%s", err, clause)
}
