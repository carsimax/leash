// Package contextbridge hands the context-window reading that Claude Code gives
// the statusline to the hooks, through one small file per session under
// ~/.lsh/context.
package contextbridge

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

const (
	// MaxReadAge is how old a reading may be before Read reports it absent.
	MaxReadAge = 60 * time.Second
	maxFileAge = 7 * 24 * time.Hour
)

// Same rule as the odd-signal store: only safe file names.
var validSession = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

// Reading is one context-window sample. Timestamp is stored as Unix seconds.
type Reading struct {
	UsedPercentage      float64
	RemainingPercentage float64
	ContextWindowSize   int64
	Timestamp           time.Time
}

type record struct {
	SessionID           string  `json:"session_id"`
	UsedPercentage      float64 `json:"used_percentage"`
	RemainingPercentage float64 `json:"remaining_percentage"`
	ContextWindowSize   int64   `json:"context_window_size"`
	Timestamp           int64   `json:"timestamp"`
}

// dir resolves ~/.lsh/context the way oddsignal.DefaultStore resolves ~/.lsh/odd-signal.
func dir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".lsh", "context"), nil
}

// Write stores a reading atomically and prunes files older than 7 days. A nil
// remaining is derived as 100 - used. Unsafe session ids write nothing.
func Write(sessionID string, used, remaining *float64, windowSize int64, now time.Time) error {
	if !validSession.MatchString(sessionID) {
		return errors.New("contextbridge: invalid session id")
	}
	if used == nil {
		return errors.New("contextbridge: missing used percentage")
	}
	rem := 100 - *used
	if remaining != nil {
		rem = *remaining
	}
	d, err := dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(d, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(record{sessionID, *used, rem, windowSize, now.Unix()})
	if err != nil {
		return err
	}
	if _, err := filemerge.WriteFileAtomic(filepath.Join(d, sessionID+".json"), data, 0o600); err != nil {
		return err
	}
	prune(d, sessionID+".json", now)
	return nil
}

// Read returns the session's reading; it reports false when the file is
// missing, unparsable, or older than MaxReadAge (60 s) at now.
func Read(sessionID string, now time.Time) (Reading, bool) {
	if !validSession.MatchString(sessionID) {
		return Reading{}, false
	}
	d, err := dir()
	if err != nil {
		return Reading{}, false
	}
	data, err := os.ReadFile(filepath.Join(d, sessionID+".json"))
	if err != nil {
		return Reading{}, false
	}
	var r record
	if json.Unmarshal(data, &r) != nil || r.Timestamp <= 0 {
		return Reading{}, false
	}
	ts := time.Unix(r.Timestamp, 0)
	if now.Sub(ts) > MaxReadAge {
		return Reading{}, false
	}
	return Reading{r.UsedPercentage, r.RemainingPercentage, r.ContextWindowSize, ts}, true
}

func prune(d, keep string, now time.Time) {
	entries, _ := os.ReadDir(d)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && !e.IsDir() && e.Name() != keep && now.Sub(info.ModTime()) > maxFileAge {
			_ = os.Remove(filepath.Join(d, e.Name()))
		}
	}
}
