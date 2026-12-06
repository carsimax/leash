// Package upgrade installs the newer tool binaries that internal/update
// found, after snapshotting the configuration files lsh manages. It never
// installs or syncs agent configuration and never upgrades lsh itself.
package upgrade

import (
	"errors"
	"io"

	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
)

// ToolUpgradeStatus is the outcome of one tool's upgrade.
type ToolUpgradeStatus string

const (
	UpgradeSucceeded ToolUpgradeStatus = "succeeded"
	UpgradeFailed    ToolUpgradeStatus = "failed"
	UpgradeSkipped   ToolUpgradeStatus = "skipped"
)

// ManualFallbackError says lsh will not upgrade a tool itself; Hint tells
// the user what to do instead.
type ManualFallbackError struct{ Hint string }

func (e *ManualFallbackError) Error() string { return e.Hint }

// AsManualFallback returns the hint of a ManualFallbackError found anywhere
// in err's chain.
func AsManualFallback(err error) (string, bool) {
	var fallback *ManualFallbackError
	if errors.As(err, &fallback) {
		return fallback.Hint, true
	}
	return "", false
}

// ToolUpgradeResult is what happened to one tool.
type ToolUpgradeResult struct {
	ToolName   string
	OldVersion string
	NewVersion string
	Method     update.InstallMethod
	Status     ToolUpgradeStatus
	// Err is set only when Status is UpgradeFailed.
	Err error
	// ManualHint is set when the tool was skipped for the user to handle.
	ManualHint    string
	ExitRequested bool
}

// UpgradeReport is the outcome of one upgrade run.
type UpgradeReport struct {
	// BackupID names the pre-upgrade snapshot, when one was taken.
	BackupID      string
	BackupWarning string
	Results       []ToolUpgradeResult
	DryRun        bool
	ExitRequested bool
}

// ExecuteOptions tunes ExecuteWithOptions. Nil writers mean no output.
type ExecuteOptions struct {
	Progress          io.Writer
	BackupDiagnostics io.Writer
	SkipBackup        bool
}
