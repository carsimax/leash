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

const maxAge = 7 * 24 * time.Hour

var validSession = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Store keeps one small JSON file per session under Dir (~/.lsh/odd-signal).
type Store struct{ Dir string }

// DefaultStore resolves ~/.lsh/odd-signal.
func DefaultStore() (Store, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Store{}, err
	}
	return Store{Dir: filepath.Join(home, ".lsh", "odd-signal")}, nil
}

// Load returns the session state; a missing or corrupt file is a fresh state.
func (s Store) Load(session string) State {
	var st State
	if !validSession.MatchString(session) {
		return st
	}
	if data, err := os.ReadFile(filepath.Join(s.Dir, session+".json")); err == nil && json.Unmarshal(data, &st) != nil {
		return State{}
	}
	return st
}

// Save writes the state atomically. shortcut: concurrent hooks of one session
// may lose an update (read-modify-write without a lock); a notice is advisory.
func (s Store) Save(session string, st State) error {
	if !validSession.MatchString(session) {
		return errors.New("oddsignal: invalid session id")
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	_, err = filemerge.WriteFileAtomic(filepath.Join(s.Dir, session+".json"), data, 0o600)
	return err
}

// Prune removes state files older than 7 days.
func (s Store) Prune(now time.Time) {
	entries, _ := os.ReadDir(s.Dir)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && !e.IsDir() && now.Sub(info.ModTime()) > maxAge {
			_ = os.Remove(filepath.Join(s.Dir, e.Name()))
		}
	}
}
