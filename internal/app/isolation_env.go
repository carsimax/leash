package app

import (
	"os"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/engram"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// validateIsolationEnv rejects unusable isolation variables and then points
// the backup root at the isolated state folder.
func validateIsolationEnv() error {
	if err := state.ValidateHomeEnv(); err != nil {
		return err
	}
	if err := engram.ValidateCallerBinary(); err != nil {
		return err
	}
	applyStateHome()
	return nil
}

// applyStateHome makes backup deletion checks follow LSH_HOME when it is set.
// The assignment lasts for the rest of the process.
func applyStateHome() {
	if os.Getenv(state.HomeEnv) == "" {
		return
	}
	backup.BackupRootFn = func() (string, error) {
		return state.BackupsDir(""), nil
	}
}
