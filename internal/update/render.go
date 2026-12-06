package update

import (
	"fmt"
	"strings"
)

// RenderCLI formats the results as the plain-text report of `lsh update`.
func RenderCLI(results []UpdateResult) string {
	var b strings.Builder
	b.WriteString("Update Check\n============\n\n")
	for _, result := range results {
		b.WriteString(renderRow(result))
	}
	b.WriteString("\n")

	updates := countStatus(results, UpdateAvailable)
	failures := countStatus(results, CheckFailed)
	unknown := countStatus(results, VersionUnknown)
	switch {
	case updates > 0 && failures > 0:
		fmt.Fprintf(&b, "%d update(s) available. %d check(s) failed.\n", updates, failures)
	case updates > 0:
		fmt.Fprintf(&b, "%d update(s) available.\n", updates)
	case failures > 0:
		fmt.Fprintf(&b, "Update check incomplete: %d tool(s) failed to check.\n", failures)
	case unknown == 0:
		b.WriteString("All tools are up to date!\n")
	}
	if unknown > 0 {
		fmt.Fprintf(&b, "Update state could not be determined for %d tool(s).\n", unknown)
	}
	fmt.Fprintf(&b, "lsh is updated manually: %s\n", LshManualUpdateHint)
	return b.String()
}

func renderRow(result UpdateResult) string {
	row := fmt.Sprintf("  %s %-12s  installed: %-10s  latest: %-10s",
		statusIcon(result.Status), result.Tool.Name,
		versionOrDash(result.InstalledVersion), versionOrDash(result.LatestVersion))
	switch {
	case result.Status == UpdateAvailable && result.UpdateHint != "":
		row += "  " + result.UpdateHint
	case result.Status == CheckFailed && result.Err != nil:
		row += "  check failed: " + result.Err.Error()
	case result.Status == CheckFailed:
		row += "  check failed"
	}
	return row + "\n"
}

func versionOrDash(version string) string {
	if version == "" {
		return "-"
	}
	return version
}

func statusIcon(status UpdateStatus) string {
	switch status {
	case UpToDate:
		return "[ok]"
	case UpdateAvailable:
		return "[UP]"
	case NotInstalled:
		return "[--]"
	case VersionUnknown:
		return "[??]"
	case CheckFailed:
		return "[!!]"
	case DevBuild:
		return "[dev]"
	default:
		return "[  ]"
	}
}

func countStatus(results []UpdateResult, status UpdateStatus) int {
	count := 0
	for _, result := range results {
		if result.Status == status {
			count++
		}
	}
	return count
}

// UpdateSummaryLine lists the available updates on one line, or "".
func UpdateSummaryLine(results []UpdateResult) string {
	var updates []string
	for _, result := range results {
		if result.Status == UpdateAvailable {
			updates = append(updates, fmt.Sprintf("%s %s -> %s", result.Tool.Name, result.InstalledVersion, result.LatestVersion))
		}
	}
	return strings.Join(updates, ", ")
}

// HasUpdates reports whether any tool has an update available.
func HasUpdates(results []UpdateResult) bool {
	return countStatus(results, UpdateAvailable) > 0
}

// CheckFailures returns the names of the tools whose check failed, in order.
func CheckFailures(results []UpdateResult) []string {
	failed := []string{}
	for _, result := range results {
		if result.Status == CheckFailed {
			failed = append(failed, result.Tool.Name)
		}
	}
	return failed
}

// HasCheckFailures reports whether any tool's check failed.
func HasCheckFailures(results []UpdateResult) bool {
	return len(CheckFailures(results)) > 0
}
