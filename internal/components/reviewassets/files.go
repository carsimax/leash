package reviewassets

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// probeFile reads the regular file at path. It reports exists == false for a
// missing path and an error for anything that is not a regular file. One
// probe serves agents, themes, the status line script and settings, and its
// messages name the first of them.
func probeFile(path string) (data []byte, exists bool, err error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("stat native agent %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, false, fmt.Errorf("native agent is not a regular file: %s", path)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		return nil, false, fmt.Errorf("read native agent %s: %w", path, err)
	}
	return data, true, nil
}

// restoreAfter undoes a journal after cause and returns the error to report:
// cause itself, or cause with the restore failure when the undo failed too.
func restoreAfter(cause error, restore func() error) error {
	if restoreErr := restore(); restoreErr != nil {
		return fmt.Errorf("%w (restore failed: %v)", cause, restoreErr)
	}
	return cause
}
