package engram

import (
	"strings"
	"testing"
)

// The save cadence in the full protocol must agree with the gentle-engram Pi
// plugin protocol (engram #2348): a request with several fixes is saved once,
// when the request is done, instead of an immediate save after every trigger.
func TestProtocolFullUsesPerRequestSaveCadence(t *testing.T) {
	got := protocolFull()

	for _, want := range []string{
		"Call `mem_save` without being asked after any of these:",
		"When one request produces several fixes, save once when the request is done, unless a fix has a non-obvious root cause that deserves its own entry. A save can share a turn with other tool calls and does not need a turn of its own.",
		"If yes, call `mem_save` before your final answer.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("protocolFull() missing cadence text %q", want)
		}
	}

	for _, stale := range []string{
		"Call `mem_save` IMMEDIATELY",
		"call mem_save NOW",
	} {
		if strings.Contains(got, stale) {
			t.Errorf("protocolFull() still carries per-trigger immediate-save text %q", stale)
		}
	}
}

// The cadence change must not drop the rules around it.
func TestProtocolFullKeepsRulesAroundSaveCadence(t *testing.T) {
	got := protocolFull()

	for _, want := range []string{
		"### Proactive save triggers",
		"- A bug fix is completed, with its root cause",
		"Self-check at the end of each task",
		"### Delivery guarantee — saving is not replying",
		"- **title**:",
		"- **type**:",
		"- **scope**:",
		"- **topic_key**",
		"- **content**",
		"### Session close",
		"### After compaction",
		"- **session_id**:",
		"- **capture_prompt**:",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("protocolFull() lost kept rule %q", want)
		}
	}
}

// Emphasis markers are dropped from every Engram text leash installs.
func TestProtocolSurfacesCarryNoEmphasisMarkers(t *testing.T) {
	for name, got := range map[string]string{"full": protocolFull(), "slim": protocolSlim()} {
		for _, banned := range []string{"(mandatory", "MANDATORY", "MUST", "NEVER", "ALWAYS", "ACTIVE", "IMMEDIATELY", "PROACTIVELY", "WITHOUT BEING ASKED", "NOT optional"} {
			if strings.Contains(got, banned) {
				t.Errorf("protocol %s still carries emphasis %q", name, banned)
			}
		}
	}
}
