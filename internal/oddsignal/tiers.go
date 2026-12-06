package oddsignal

import (
	"fmt"
	"math"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/contextbridge"
)

// Tier thresholds are percentages of context remaining.
const (
	warningRemaining  = 35
	criticalRemaining = 25
	tierDebounceCalls = 5
	compactionGrace   = 60 * time.Second
)

// Compacted clears the tier level and counter and records the compaction time;
// bridge readings not newer than that time plus a grace are ignored.
func (s *State) Compacted(now time.Time) {
	s.TierLevel, s.TierCalls, s.CompactedAt = 0, 0, now.Unix()
}

// tier returns the context-tier notice for this tool call, or "".
func tier(in Input, st *State, d Deps) string {
	now := time.Now
	if d.Now != nil {
		now = d.Now
	}
	read := d.Bridge
	if read == nil {
		read = contextbridge.Read
	}
	at := now()
	r, ok := read(in.SessionID, at)
	if !ok {
		return ""
	}
	if st.CompactedAt > 0 && !r.Timestamp.After(time.Unix(st.CompactedAt, 0).Add(compactionGrace)) {
		return ""
	}
	level := 0
	switch {
	case r.RemainingPercentage <= criticalRemaining:
		level = 2
	case r.RemainingPercentage <= warningRemaining:
		level = 1
	}
	if level == 0 {
		st.TierLevel, st.TierCalls = 0, 0
		return ""
	}
	if st.TierLevel > 0 {
		st.TierCalls++
	}
	fire := false
	switch {
	case level > st.TierLevel:
		fire = true
	case level < st.TierLevel:
		st.TierLevel, st.TierCalls = level, 0
	case st.TierCalls >= tierDebounceCalls:
		fire = true
	}
	if !fire {
		return ""
	}
	st.TierLevel, st.TierCalls = level, 0
	// Round up so the shown number never contradicts the tier (<=35, <=25).
	shown := math.Ceil(r.RemainingPercentage)
	if level == 2 {
		return fmt.Sprintf("Context critical: %.0f%% of the context window remains. Finish the current unit or hand it off, write the next step into the feature document `## Log` and its Engram mirror now, and expect compaction. This is runtime context, not a new user request.", shown)
	}
	return fmt.Sprintf("Context warning: %.0f%% of the context window remains. Keep this thread thin: delegate the next multi-step unit to a writer (`lsh-work`), and refresh the feature document and its Engram mirror at the next task transition. This is runtime context, not a new user request.", shown)
}
