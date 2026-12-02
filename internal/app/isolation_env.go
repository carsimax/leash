package app

import (
	"os"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/engram"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// validateIsolationEnv rejects an invalid LSH_HOME or
// LSH_ENGRAM_BIN before detection or any write, then
// applies LSH_HOME to backup checks.
func validateIsolationEnv() error {
	for _, validate := range []func() error{state.ValidateHomeEnv, engram.ValidateCallerBinary} {
		if err := validate(); err != nil {
			return err
		}
	}
	applyStateHome()
	return nil
}

// applyStateHome points backup deletion checks at LSH_HOME/backups,
// where install and sync write backups when that variable is set.
func applyStateHome() {
	if os.Getenv(state.HomeEnv) == "" {
		return
	}
	backup.BackupRootFn = func() (string, error) { return state.BackupsDir(""), nil }
}
