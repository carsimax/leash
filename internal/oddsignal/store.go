package oddsignal

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

const g1StateMaxAge = 7 * 24 * time.Hour

var g1SessionID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Store keeps one JSON state file per session in Dir. It does no locking.
type Store struct{ Dir string }

// DefaultStore is the store under ~/.lsh/odd-signal.
func DefaultStore() (Store, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Store{}, err
	}
	return Store{Dir: filepath.Join(home, ".lsh", "odd-signal")}, nil
}

func (s Store) g1StatePath(session string) string {
	return filepath.Join(s.Dir, session+".json")
}

// Load returns the saved state of a session, or a zero State when the id is
// invalid or the file is missing, unreadable or corrupt.
func (s Store) Load(session string) State {
	if !g1SessionID.MatchString(session) {
		return State{}
	}
	data, err := os.ReadFile(s.g1StatePath(session))
	if err != nil {
		return State{}
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return State{}
	}
	return st
}

// Save writes the state of a session atomically.
func (s Store) Save(session string, st State) error {
	if !g1SessionID.MatchString(session) {
		return errors.New("oddsignal: invalid session id")
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	_, err = filemerge.WriteFileAtomic(s.g1StatePath(session), data, 0o600)
	return err
}

// Prune removes every non-directory entry of Dir last modified more than
// seven days before now. Errors are ignored.
func (s Store) Prune(now time.Time) {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if now.Sub(info.ModTime()) > g1StateMaxAge {
			_ = os.Remove(filepath.Join(s.Dir, e.Name()))
		}
	}
}
