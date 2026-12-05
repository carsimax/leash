package system

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// The functions in this file change the PATH of the current process only.
// Nothing persistent is touched. They are not synchronised.

// UserPathAddition records what an addition changed, so it can be undone.
// PersistentAdded is never set.
type UserPathAddition struct {
	ProcessAdded    bool
	PersistentAdded bool
}

const pathEnv = "PATH"

var errEmptyPathDir = errors.New("cannot add an empty directory to PATH")

// AddToUserPath puts dir first in the process PATH unless it is already there.
func AddToUserPath(dir string) error {
	return addToProcessPath(dir)
}

// AddToUserPathWithResult is AddToUserPath that also reports whether PATH
// changed. An empty dir is rejected: an empty PATH entry means the current
// directory to a shell.
func AddToUserPathWithResult(dir string) (UserPathAddition, error) {
	want := pathEntryKey(dir)
	if want == "" {
		return UserPathAddition{}, errEmptyPathDir
	}
	current := os.Getenv(pathEnv)
	if indexPathEntry(strings.Split(current, string(os.PathListSeparator)), want) >= 0 {
		return UserPathAddition{}, nil
	}

	updated := dir
	if current != "" {
		updated += string(os.PathListSeparator) + current
	}
	if err := os.Setenv(pathEnv, updated); err != nil {
		return UserPathAddition{}, err
	}
	return UserPathAddition{ProcessAdded: true}, nil
}

func addToProcessPath(dir string) error {
	_, err := AddToUserPathWithResult(dir)
	return err
}

// RemoveFromUserPath removes the first PATH entry that names dir and keeps
// the others as they are spelled.
func RemoveFromUserPath(dir string) error {
	return removeFromProcessPath(dir)
}

// RollbackUserPathAddition undoes an addition that changed the process PATH.
func RollbackUserPathAddition(dir string, addition UserPathAddition) error {
	if !addition.ProcessAdded {
		return nil
	}
	return removeFromProcessPath(dir)
}

func removeFromProcessPath(dir string) error {
	want := pathEntryKey(dir)
	if want == "" {
		return nil
	}
	entries := strings.Split(os.Getenv(pathEnv), string(os.PathListSeparator))
	i := indexPathEntry(entries, want)
	if i < 0 {
		return nil
	}
	entries = append(entries[:i], entries[i+1:]...)
	return os.Setenv(pathEnv, strings.Join(entries, string(os.PathListSeparator)))
}

// pathEntryKey is the form in which PATH entries are compared: padding and
// surrounding double quotes dropped, then lexically cleaned. It is "" for an
// entry that names nothing.
func pathEntryKey(entry string) string {
	entry = strings.Trim(strings.TrimSpace(entry), `"`)
	if entry == "" {
		return ""
	}
	return filepath.Clean(entry)
}

// indexPathEntry returns the index of the first entry whose key equals want
// ignoring letter case, or -1.
func indexPathEntry(entries []string, want string) int {
	for i, entry := range entries {
		if key := pathEntryKey(entry); key != "" && strings.EqualFold(key, want) {
			return i
		}
	}
	return -1
}
