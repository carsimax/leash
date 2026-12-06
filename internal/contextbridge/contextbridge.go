// Package contextbridge hands the context-window usage that Claude Code gives
// only to the status line command over to the hooks. The status line side
// stores one small JSON file per session under ~/.lsh/context and the hook
// side reads it back, treating an old sample as absent.
package contextbridge

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

// MaxReadAge is how old a stored sample may be and still be returned by Read.
const MaxReadAge = 60 * time.Second

// pruneAge is how long a file may sit untouched in the context directory
// before a later Write removes it.
const pruneAge = 7 * 24 * time.Hour

const maxSessionIDLength = 128

// Reading is one context-window sample of a session.
type Reading struct {
	UsedPercentage      float64
	RemainingPercentage float64
	ContextWindowSize   int64
	Timestamp           time.Time
}

// record is the on-disk shape; member order is part of the format.
type record struct {
	SessionID           string  `json:"session_id"`
	UsedPercentage      float64 `json:"used_percentage"`
	RemainingPercentage float64 `json:"remaining_percentage"`
	ContextWindowSize   int64   `json:"context_window_size"`
	Timestamp           int64   `json:"timestamp"`
}

// Write stores the sample for sessionID, replacing an earlier one, and then
// removes stale files from the context directory. A nil remaining is derived
// as 100 - *used. Nothing is created when the arguments are rejected.
func Write(sessionID string, used, remaining *float64, windowSize int64, now time.Time) error {
	if !validSessionID(sessionID) {
		return errors.New("contextbridge: invalid session id")
	}
	if used == nil {
		return errors.New("contextbridge: missing used percentage")
	}
	dir, err := contextDir()
	if err != nil {
		return err
	}

	left := 100 - *used
	if remaining != nil {
		left = *remaining
	}
	data, err := json.Marshal(record{
		SessionID:           sessionID,
		UsedPercentage:      *used,
		RemainingPercentage: left,
		ContextWindowSize:   windowSize,
		Timestamp:           now.Unix(),
	})
	if err != nil {
		return err
	}

	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	name := sessionID + ".json"
	if _, err := filemerge.WriteFileAtomic(filepath.Join(dir, name), data, 0o600); err != nil {
		return err
	}
	prune(dir, name, now)
	return nil
}

// Read returns the stored sample for sessionID. It reports false when there
// is none, when it cannot be decoded, or when it is older than MaxReadAge
// relative to now.
func Read(sessionID string, now time.Time) (Reading, bool) {
	if !validSessionID(sessionID) {
		return Reading{}, false
	}
	dir, err := contextDir()
	if err != nil {
		return Reading{}, false
	}
	data, err := os.ReadFile(filepath.Join(dir, sessionID+".json"))
	if err != nil {
		return Reading{}, false
	}
	var stored record
	if err := json.Unmarshal(data, &stored); err != nil || stored.Timestamp <= 0 {
		return Reading{}, false
	}
	taken := time.Unix(stored.Timestamp, 0)
	if now.Sub(taken) > MaxReadAge {
		return Reading{}, false
	}
	return Reading{
		UsedPercentage:      stored.UsedPercentage,
		RemainingPercentage: stored.RemainingPercentage,
		ContextWindowSize:   stored.ContextWindowSize,
		Timestamp:           taken,
	}, true
}

func contextDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".lsh", "context"), nil
}

// validSessionID accepts 1 to 128 ASCII letters, digits, '_' or '-'. The id
// becomes a file name, so nothing that could leave the directory is allowed.
func validSessionID(id string) bool {
	if id == "" || len(id) > maxSessionIDLength {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_', c == '-':
		default:
			return false
		}
	}
	return true
}

// prune removes every non-directory entry of dir, other than keep, that was
// last modified more than pruneAge before now. Failures are ignored: pruning
// is housekeeping and must not fail the write that triggered it.
func prune(dir, keep string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == keep {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if now.Sub(info.ModTime()) > pruneAge {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}
