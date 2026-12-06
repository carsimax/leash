package oddsignal

import (
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/contextbridge"
)

var tierT0 = time.Unix(1_800_000_000, 0)

// tierRig drives PostTool with a fake clock and a settable bridge reading.
type tierRig struct {
	st        *State
	remaining float64
	present   bool
	stamp     time.Time
	agent     string
}

func newTierRig() *tierRig { return &tierRig{st: &State{}, present: true, stamp: tierT0} }

func (r *tierRig) call(t *testing.T) []string {
	t.Helper()
	in := Input{SessionID: "s", ToolName: "Write", ToolResponse: []byte(`"ok"`), AgentID: r.agent}
	return PostTool(in, r.st, Deps{
		Now: func() time.Time { return tierT0 },
		Bridge: func(id string, now time.Time) (contextbridge.Reading, bool) {
			return contextbridge.Reading{RemainingPercentage: r.remaining, Timestamp: r.stamp}, r.present
		},
	})
}

func (r *tierRig) expect(t *testing.T, label, want string) {
	t.Helper()
	n := r.call(t)
	if want == "" {
		if len(n) != 0 {
			t.Fatalf("%s: unexpected notice %v", label, n)
		}
		return
	}
	if len(n) != 1 || !strings.Contains(n[0], want) {
		t.Fatalf("%s: notices %v, want one containing %q", label, n, want)
	}
}

// Break: moving the warning threshold off 35 (> vs >=) changes 40/35 outcomes.
func TestTierWarningBoundary(t *testing.T) {
	r := newTierRig()
	r.remaining = 40
	r.expect(t, "40", "")
	r.remaining = 35.5
	r.expect(t, "35.5", "")
	r.remaining = 35
	r.expect(t, "35", "Context warning: 35% of the context window remains. Keep this thread thin: delegate the next multi-step unit to a writer (`lsh-work`),")
}

// Break: a critical threshold other than 25 (e.g. < 25) keeps 25 at warning.
func TestTierCriticalBoundary(t *testing.T) {
	r := newTierRig()
	r.remaining = 25.5
	r.expect(t, "25.5", "Context warning")
	r2 := newTierRig()
	r2.remaining = 25
	r2.expect(t, "25", "Context critical: 25% of the context window remains")
}

// Break: debounce off by one (4 or 6 calls) or no debounce at all.
func TestTierDebounceRepeatsOnSixthCall(t *testing.T) {
	r := newTierRig()
	r.remaining = 35
	r.expect(t, "first", "Context warning:")
	for i := 2; i <= 5; i++ {
		r.expect(t, "debounced", "")
	}
	r.expect(t, "sixth", "Context warning:")
	for i := 2; i <= 5; i++ {
		r.expect(t, "debounced again", "")
	}
	r.expect(t, "eleventh", "Context warning:")
}

// Break: escalation obeying the debounce.
func TestTierEscalationBypassesDebounce(t *testing.T) {
	r := newTierRig()
	r.remaining = 35
	r.expect(t, "warn", "Context warning:")
	r.remaining = 25
	r.expect(t, "escalate", "Context critical")
	r.expect(t, "debounced", "")
}

// Break: not clearing the level when remaining recovers above 35.
func TestTierClearsWhenRemainingRecovers(t *testing.T) {
	r := newTierRig()
	r.remaining = 35
	r.expect(t, "warn", "Context warning:")
	r.expect(t, "debounced", "")
	r.remaining = 50
	r.expect(t, "recovered", "")
	r.remaining = 34
	r.expect(t, "again", "Context warning: 34%")
}

// Break: emitting a tier notice without a fresh bridge reading.
func TestTierStaleOrAbsentBridgeIsSilent(t *testing.T) {
	r := newTierRig()
	r.remaining, r.present = 10, false
	r.expect(t, "absent", "")
	if r.st.TierLevel != 0 || r.st.TierCalls != 0 {
		t.Fatalf("state changed: %+v", r.st)
	}
}

// Break: running tiers for subagent calls.
func TestTierSubagentIsSilent(t *testing.T) {
	r := newTierRig()
	r.remaining, r.agent = 10, "a1"
	r.expect(t, "subagent", "")
	if r.st.TierLevel != 0 {
		t.Fatalf("subagent changed state: %+v", r.st)
	}
}

// Break: ResetTurn clearing tier state would re-announce every user turn.
func TestTierSurvivesResetTurn(t *testing.T) {
	r := newTierRig()
	r.remaining = 30
	r.expect(t, "warn", "Context warning:")
	r.st.ResetTurn()
	r.expect(t, "same level after new turn", "")
}

// Break: coupling the backstop to the tiers (or the reverse).
func TestTierAndBackstopAreIndependent(t *testing.T) {
	r := newTierRig()
	r.remaining = 90
	in := Input{SessionID: "s", ToolName: "Write", TranscriptPath: "t", ToolResponse: []byte(`"ok"`)}
	d := Deps{
		Now: func() time.Time { return tierT0 },
		Bridge: func(string, time.Time) (contextbridge.Reading, bool) {
			return contextbridge.Reading{RemainingPercentage: 90, Timestamp: tierT0}, true
		},
		Tokens: func(string) (int, bool) { return 160_000, true },
	}
	n := PostTool(in, r.st, d)
	if len(n) != 1 || !strings.Contains(n[0], "Context backstop") {
		t.Fatalf("backstop only expected: %v", n)
	}
	d.Bridge = func(string, time.Time) (contextbridge.Reading, bool) {
		return contextbridge.Reading{RemainingPercentage: 30, Timestamp: tierT0}, true
	}
	n = PostTool(in, r.st, d)
	if len(n) != 1 || !strings.Contains(n[0], "Context warning") {
		t.Fatalf("tier only expected (backstop latched): %v", n)
	}
}

// Break: dropping the compaction grace (> vs >=, or missing +60 s).
func TestTierIgnoresReadingsNotAfterCompactionPlusGrace(t *testing.T) {
	r := newTierRig()
	r.remaining = 10
	r.st.Compacted(tierT0)
	r.stamp = tierT0.Add(-5 * time.Second)
	r.expect(t, "older than compaction", "")
	r.stamp = tierT0.Add(60 * time.Second)
	r.expect(t, "exactly compaction+60s", "")
	r.stamp = tierT0.Add(61 * time.Second)
	r.expect(t, "after grace", "Context critical")
}

// Break: Compacted not clearing level and counter.
func TestCompactedClearsTierState(t *testing.T) {
	r := newTierRig()
	r.remaining = 30
	r.expect(t, "warn", "Context warning:")
	r.st.Compacted(tierT0)
	if r.st.TierLevel != 0 || r.st.TierCalls != 0 || r.st.CompactedAt != tierT0.Unix() {
		t.Fatalf("state = %+v", r.st)
	}
	r.stamp = tierT0.Add(120 * time.Second)
	r.expect(t, "re-notified after compaction", "Context warning:")
}

// Break: rounding the shown remaining to nearest instead of up shows "25%" under
// warning (25.4) or "35%" for 34.6, so the number disagrees with the tier.
func TestTierShownRemainingRoundsUp(t *testing.T) {
	r := newTierRig()
	r.remaining = 25.4
	r.expect(t, "25.4", "Context warning: 26% of the context window remains")
	r2 := newTierRig()
	r2.remaining = 25
	r2.expect(t, "25.0", "Context critical: 25% of the context window remains")
	r3 := newTierRig()
	r3.remaining = 24.2
	r3.expect(t, "24.2", "Context critical: 25% of the context window remains")
}
