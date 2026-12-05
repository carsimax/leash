// Package verify runs caller-supplied post-install checks, summarizes them
// into a report and renders that report as plain text.
package verify

import (
	"context"
	"fmt"
	"strings"
)

// CheckStatus is the outcome of one check.
type CheckStatus string

const (
	CheckStatusPassed  CheckStatus = "passed"
	CheckStatusFailed  CheckStatus = "failed"
	CheckStatusSkipped CheckStatus = "skipped"
	CheckStatusWarning CheckStatus = "warning"
)

// The exported constants are compared by importers; the unexported pair is
// used by this package's tests. They must never diverge.
const (
	readyMessage              = "You're ready. Start building."
	verificationIssuesMessage = "Installation completed with verification issues."

	ReadyMessage              = readyMessage
	VerificationIssuesMessage = verificationIssuesMessage
)

// Check is one verification. A Soft check warns instead of failing; a
// NoRollback check never asks for the install to be rolled back.
type Check struct {
	ID          string
	Description string
	Run         func(context.Context) error
	Soft        bool
	NoRollback  bool
}

// CheckResult is the recorded outcome of a Check.
type CheckResult struct {
	ID          string
	Description string
	Status      CheckStatus
	Error       string
	NoRollback  bool
}

// RunChecks runs every check once, in order, and returns one result each.
// A failing check does not stop later ones; ctx is passed through untouched.
func RunChecks(ctx context.Context, checks []Check) []CheckResult {
	results := make([]CheckResult, len(checks))
	for i, check := range checks {
		result := CheckResult{
			ID:          check.ID,
			Description: check.Description,
			Status:      CheckStatusPassed,
			NoRollback:  check.NoRollback,
		}
		if check.Run == nil {
			result.Status = CheckStatusSkipped
			result.Error = "check not implemented"
		} else if err := check.Run(ctx); err != nil {
			result.Status = CheckStatusFailed
			if check.Soft {
				result.Status = CheckStatusWarning
			}
			result.Error = err.Error()
		}
		results[i] = result
	}
	return results
}

// Report summarizes a set of check results.
type Report struct {
	Checks           []CheckResult
	Passed           int
	Failed           int
	Skipped          int
	Warnings         int
	Ready            bool
	RollbackRequired bool
	FinalNote        string
}

// BuildReport counts results by status. The install is ready when nothing
// failed, and needs a rollback when a failed check allows one.
func BuildReport(results []CheckResult) Report {
	report := Report{Checks: append([]CheckResult(nil), results...)}
	for _, result := range results {
		switch result.Status {
		case CheckStatusPassed:
			report.Passed++
		case CheckStatusFailed:
			report.Failed++
			if !result.NoRollback {
				report.RollbackRequired = true
			}
		case CheckStatusSkipped:
			report.Skipped++
		case CheckStatusWarning:
			report.Warnings++
		}
	}
	report.Ready = report.Failed == 0
	report.FinalNote = VerificationIssuesMessage
	if report.Ready {
		report.FinalNote = ReadyMessage
	}
	return report
}

// RenderReport formats the report's fields as they are; nothing is
// recomputed.
func RenderReport(report Report) string {
	var b strings.Builder
	b.Grow(96 + 64*len(report.Checks) + len(report.FinalNote))

	fmt.Fprintf(&b, "Verification checks: %d passed, %d failed, %d warnings, %d skipped\n",
		report.Passed, report.Failed, report.Warnings, report.Skipped)

	for _, check := range report.Checks {
		b.WriteString(marker(check.Status))
		b.WriteByte(' ')
		b.WriteString(check.ID)
		if check.Description != "" {
			b.WriteString(" - ")
			b.WriteString(check.Description)
		}
		if check.Error != "" {
			b.WriteString(" (")
			b.WriteString(check.Error)
			b.WriteByte(')')
		}
		b.WriteByte('\n')
	}

	b.WriteString(report.FinalNote)
	if !strings.HasSuffix(report.FinalNote, "\n") {
		b.WriteByte('\n')
	}
	return b.String()
}

func marker(status CheckStatus) string {
	switch status {
	case CheckStatusPassed:
		return "[ok]"
	case CheckStatusFailed:
		return "[!!]"
	case CheckStatusWarning:
		return "[??]"
	case CheckStatusSkipped:
		return "[--]"
	default:
		return "[ ]"
	}
}

// ReadyMessageForCommands returns the ready sentence naming the commands the
// user can run: "`a`, `b` or `c`". Without commands it is ReadyMessage.
func ReadyMessageForCommands(commands []string) string {
	if len(commands) == 0 {
		return ReadyMessage
	}
	var b strings.Builder
	b.WriteString("You're ready. Run ")
	last := len(commands) - 1
	for i, command := range commands {
		switch {
		case i == 0:
		case i == last:
			b.WriteString(" or ")
		default:
			b.WriteString(", ")
		}
		b.WriteByte('`')
		b.WriteString(command)
		b.WriteByte('`')
	}
	b.WriteString(" and start building.")
	return b.String()
}

// VerificationIssuesMessageForCommand returns the failure sentence with a
// hint to retry through command. Whitespace only decides whether a command
// was given; the command is inserted verbatim.
func VerificationIssuesMessageForCommand(command string) string {
	if strings.TrimSpace(command) == "" {
		return VerificationIssuesMessage
	}
	return VerificationIssuesMessage + " Run `" + command + "` to retry the failed checks."
}
