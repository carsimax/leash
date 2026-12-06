package update

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/statecoord"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// UpdateCheckTTL is how long a successful check stays fresh.
const UpdateCheckTTL = 6 * time.Hour

// CheckState says what the cooldown gate did.
type CheckState int

const (
	// CheckCompleted: the check ran and no tool failed.
	CheckCompleted CheckState = iota
	// CheckSkipped: the last successful check is still fresh.
	CheckSkipped
	// CheckUnsuccessful: the check ran and at least one tool failed.
	CheckUnsuccessful
)

// CheckReport is the outcome of a gated check. A skipped report has no
// results.
type CheckReport struct {
	Results []UpdateResult
	State   CheckState
}

type checkAllFn func(ctx context.Context, currentVersion string, profile system.PlatformProfile) []UpdateResult

// CheckAllWithCooldownReport runs checkFn unless a successful check was
// recorded under homeDir less than ttl ago, and records a successful run.
// An empty homeDir disables the gate.
func CheckAllWithCooldownReport(ctx context.Context, currentVersion string, profile system.PlatformProfile,
	homeDir string, ttl time.Duration, nowFn func() time.Time, checkFn checkAllFn) CheckReport {
	return checkAllWithCooldownReport(ctx, currentVersion, profile, homeDir, ttl, nowFn, checkFn, persistLastUpdateCheck)
}

func checkAllWithCooldownReport(ctx context.Context, currentVersion string, profile system.PlatformProfile,
	homeDir string, ttl time.Duration, nowFn func() time.Time, checkFn checkAllFn,
	persistTimestamp func(string, time.Time) error) CheckReport {
	now := nowFn()
	if homeDir != "" && checkedWithin(homeDir, now, ttl) {
		return CheckReport{State: CheckSkipped}
	}

	results := checkFn(ctx, currentVersion, profile)
	if !checkSucceeded(results) {
		return CheckReport{Results: results, State: CheckUnsuccessful}
	}
	if homeDir != "" {
		// Best effort: a lost timestamp only means the next launch checks again.
		_ = persistTimestamp(homeDir, now)
	}
	return CheckReport{Results: results, State: CheckCompleted}
}

// checkedWithin reports whether the recorded last check is less than ttl old.
// Unreadable state, no timestamp or a timestamp in the future all say no.
func checkedWithin(homeDir string, now time.Time, ttl time.Duration) bool {
	installState, err := state.Read(homeDir)
	if err != nil || installState.LastUpdateCheck == nil {
		return false
	}
	elapsed := now.Sub(*installState.LastUpdateCheck)
	return elapsed >= 0 && elapsed < ttl
}

// checkSucceeded reports whether no tool failed its check.
func checkSucceeded(results []UpdateResult) bool {
	for _, result := range results {
		if result.Status == CheckFailed {
			return false
		}
	}
	return true
}

// persistLastUpdateCheck records timestamp as the last successful check.
func persistLastUpdateCheck(homeDir string, timestamp time.Time) error {
	return persistLastUpdateCheckWithWriter(homeDir, timestamp, state.WriteReconciled)
}

// persistLastUpdateCheckWithWriter rereads the install state under its lock
// so that concurrent changes to other members survive, sets the timestamp
// and hands the state to write. A state that exists but cannot be read is
// left alone.
func persistLastUpdateCheckWithWriter(homeDir string, timestamp time.Time, write func(string, state.InstallState) error) error {
	return statecoord.WithLock(homeDir, func() error {
		current, err := state.Read(homeDir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		current.LastUpdateCheck = &timestamp
		return write(homeDir, current)
	})
}
