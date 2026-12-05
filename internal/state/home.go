// Package state persists lsh's install state and the managed-assets manifest
// and journal inside the lsh state folder.
package state

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	// HomeEnv names the environment variable that relocates the state folder.
	HomeEnv = "LSH_HOME"
	// StateDirName is the state folder's name under the user's home.
	StateDirName = ".lsh"

	stateDir = StateDirName

	backupsDirName = "backups"
	stateFileName  = "state.json"

	dirMode  = 0o755
	fileMode = 0o644
)

// Dir returns the state folder: an absolute LSH_HOME (cleaned) when set,
// otherwise <homeDir>/.lsh. A relative LSH_HOME is ignored here.
func Dir(homeDir string) string {
	if override := os.Getenv(HomeEnv); override != "" && filepath.IsAbs(override) {
		return filepath.Clean(override)
	}
	return filepath.Join(homeDir, stateDir)
}

// BackupsDir returns the backups folder inside the state folder.
func BackupsDir(homeDir string) string {
	return filepath.Join(Dir(homeDir), backupsDirName)
}

// ValidateHomeEnv rejects a non-empty LSH_HOME that is not an absolute path.
func ValidateHomeEnv() error {
	value := os.Getenv(HomeEnv)
	if value == "" || filepath.IsAbs(value) {
		return nil
	}
	return fmt.Errorf("%s must be an absolute path, got %q", HomeEnv, value)
}

// Path returns the location of state.json.
func Path(homeDir string) string {
	return filepath.Join(Dir(homeDir), stateFileName)
}
