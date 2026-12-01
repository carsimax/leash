package system

import (
	"os"
	"path/filepath"
	"strings"
)

// UserPathAddition records the PATH entries this invocation created.
type UserPathAddition struct {
	ProcessAdded    bool
	PersistentAdded bool
}

// AddToUserPath adds a directory to the current process PATH. macOS has no
// user PATH registry; shell profiles are not touched.
func AddToUserPath(dir string) error {
	_, err := AddToUserPathWithResult(dir)
	return err
}

// AddToUserPathWithResult adds dir and reports exactly which PATH scopes changed.
func AddToUserPathWithResult(dir string) (UserPathAddition, error) {
	addition := UserPathAddition{ProcessAdded: !processPathContains(dir)}
	return addition, addToProcessPath(dir)
}

// RemoveFromUserPath removes one matching directory from the current process PATH.
func RemoveFromUserPath(dir string) error {
	return removeFromProcessPath(dir)
}

// RollbackUserPathAddition restores only PATH entries created by
// AddToUserPathWithResult.
func RollbackUserPathAddition(dir string, addition UserPathAddition) error {
	if addition.ProcessAdded {
		return removeFromProcessPath(dir)
	}
	return nil
}

// addToProcessPath prepends dir to the current process PATH if it is not already
// present. This is a low-level helper called by AddToUserPath.
func addToProcessPath(dir string) error {
	currentPath := os.Getenv("PATH")

	// Already present in process PATH? Skip.
	for _, p := range filepath.SplitList(currentPath) {
		if strings.EqualFold(filepath.Clean(p), filepath.Clean(dir)) {
			return nil
		}
	}

	if currentPath == "" {
		return os.Setenv("PATH", dir)
	}
	return os.Setenv("PATH", dir+string(os.PathListSeparator)+currentPath)
}

func processPathContains(dir string) bool {
	for _, entry := range filepath.SplitList(os.Getenv("PATH")) {
		if strings.EqualFold(filepath.Clean(entry), filepath.Clean(dir)) {
			return true
		}
	}
	return false
}

func removeFromProcessPath(dir string) error {
	currentPath := os.Getenv("PATH")
	entries := filepath.SplitList(currentPath)
	for index, entry := range entries {
		if strings.EqualFold(filepath.Clean(strings.Trim(strings.TrimSpace(entry), `"`)), filepath.Clean(strings.Trim(strings.TrimSpace(dir), `"`))) {
			return os.Setenv("PATH", strings.Join(append(entries[:index], entries[index+1:]...), string(os.PathListSeparator)))
		}
	}
	return nil
}
