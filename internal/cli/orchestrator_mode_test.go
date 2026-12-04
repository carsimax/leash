package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

func orchestratorModeHome(t *testing.T) (string, *int) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	calls := 0
	prev := orchestratorModeSync
	orchestratorModeSync = func() error { calls++; return nil }
	t.Cleanup(func() { orchestratorModeSync = prev })
	return home, &calls
}

func runOrchestratorMode(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := RunOrchestratorMode(args, &out)
	return out.String(), err
}

func TestOrchestratorModeStatusDefaultIsReadOnly(t *testing.T) {
	home, calls := orchestratorModeHome(t)
	out, err := runOrchestratorMode(t, "status")
	if err != nil || out != "orchestrator mode: full-delegation (default)\n" {
		t.Fatalf("status = %q, %v", out, err)
	}
	if _, statErr := os.Stat(state.Path(home)); statErr == nil || *calls != 0 {
		t.Fatalf("status must not write state or sync (stat err %v, syncs %d)", statErr, *calls)
	}
}

func writeLegacyOrganicState(t *testing.T, home string) {
	t.Helper()
	if err := state.Write(home, state.InstallState{OrchestratorMode: "organic"}); err != nil {
		t.Fatal(err)
	}
}

// Break: a mode switch that still accepts organic, or one that accepts it
// without the explanation, would leave users guessing why nothing changed.
func TestOrchestratorModeRejectsRemovedOrganicMode(t *testing.T) {
	home, calls := orchestratorModeHome(t)
	for _, args := range [][]string{{"organic"}, {"organic", "--json"}} {
		out, err := runOrchestratorMode(t, args...)
		const want = `orchestrator mode "organic" was removed: full delegation is the only mode; use full-delegation or status (run ` + "`lsh orchestrator mode status`" + ` to see the current one)`
		if err == nil || err.Error() != want || out != "" {
			t.Fatalf("%v: err = %v, stdout = %q; want error %q and no stdout", args, err, out, want)
		}
	}
	if _, statErr := os.Stat(state.Path(home)); statErr == nil || *calls != 0 {
		t.Fatalf("state written or synced on a rejected mode (stat err %v, syncs %d)", statErr, *calls)
	}
}

// PRESERVE: confirming full delegation on a default install changes nothing.
func TestOrchestratorModeSetFullDelegationIsANoOpByDefault(t *testing.T) {
	home, calls := orchestratorModeHome(t)
	out, err := runOrchestratorMode(t, "full-delegation")
	if err != nil || out != "orchestrator mode already full-delegation; nothing to do\n" || *calls != 0 {
		t.Fatalf("set = %q, %v, syncs %d", out, err, *calls)
	}
	if _, statErr := os.Stat(state.Path(home)); statErr == nil {
		t.Fatal("confirming the default wrote state")
	}
}

// Break: reading a persisted "organic" value as anything but the default, or
// failing on it, would strand every install that chose organic before the removal.
func TestOrchestratorModeLoadsPersistedOrganicAsFullDelegation(t *testing.T) {
	home, calls := orchestratorModeHome(t)
	writeLegacyOrganicState(t, home)

	out, err := runOrchestratorMode(t, "status")
	if err != nil || out != "orchestrator mode: full-delegation (default)\n" || *calls != 0 {
		t.Fatalf("status = %q, %v, syncs %d", out, err, *calls)
	}
	out, err = runOrchestratorMode(t, "status", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var got OrchestratorModeResult
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	want := OrchestratorModeResult{Schema: OrchestratorModeSchema, Operation: "status", Mode: "full-delegation", Stored: "", Default: true}
	if got != want {
		t.Fatalf("json = %+v, want %+v", got, want)
	}
	if stored, effective, err := ReadOrchestratorMode(home); err != nil || stored != "" || effective != "full-delegation" {
		t.Fatalf("ReadOrchestratorMode = %q, %q, %v", stored, effective, err)
	}
}

// Setting full delegation replaces the retired value and re-renders the guidance.
func TestOrchestratorModeSetReplacesPersistedOrganic(t *testing.T) {
	home, calls := orchestratorModeHome(t)
	writeLegacyOrganicState(t, home)
	out, err := runOrchestratorMode(t, "full-delegation")
	if err != nil || out != "orchestrator mode: full-delegation; guidance re-rendered\n" || *calls != 1 {
		t.Fatalf("set = %q, %v, syncs %d", out, err, *calls)
	}
	raw, _ := os.ReadFile(state.Path(home))
	if strings.Contains(string(raw), "organic") || !strings.Contains(string(raw), `"orchestrator_mode": "full-delegation"`) {
		t.Fatalf("state still holds the retired value: %s", raw)
	}
	out, err = runOrchestratorMode(t, "full-delegation")
	if err != nil || out != "orchestrator mode already full-delegation; nothing to do\n" || *calls != 1 {
		t.Fatalf("repeat = %q, %v, syncs %d", out, err, *calls)
	}
}

func TestOrchestratorModeInvalidValueLeavesStateUnchanged(t *testing.T) {
	home, calls := orchestratorModeHome(t)
	for _, args := range [][]string{{"bogus"}, {"full-delegation", "--bad"}} {
		if _, err := runOrchestratorMode(t, args...); err == nil {
			t.Fatalf("%v: expected usage error", args)
		}
	}
	if _, err := runOrchestratorMode(t, "bogus"); err == nil || !strings.Contains(err.Error(), "use full-delegation or status") {
		t.Fatalf("unknown mode error = %v", err)
	}
	if _, statErr := os.Stat(state.Path(home)); statErr == nil || *calls != 0 {
		t.Fatalf("state written or synced on invalid input (stat err %v, syncs %d)", statErr, *calls)
	}
}

func TestOrchestratorModeJSONShape(t *testing.T) {
	home, _ := orchestratorModeHome(t)
	writeLegacyOrganicState(t, home)
	out, err := runOrchestratorMode(t, "full-delegation", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var got OrchestratorModeResult
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	want := OrchestratorModeResult{Schema: OrchestratorModeSchema, Operation: "full-delegation", Mode: "full-delegation", Stored: "full-delegation", Changed: true}
	if got != want {
		t.Fatalf("json = %+v, want %+v", got, want)
	}
}

func TestOrchestratorModeSyncFailureIsReported(t *testing.T) {
	home, _ := orchestratorModeHome(t)
	writeLegacyOrganicState(t, home)
	orchestratorModeSync = func() error { return os.ErrPermission }
	if _, err := runOrchestratorMode(t, "full-delegation"); err == nil || !strings.Contains(err.Error(), "lsh sync") {
		t.Fatalf("err = %v", err)
	}
}

// The help names only the modes that exist.
func TestOrchestratorModeHelpDoesNotOfferOrganic(t *testing.T) {
	orchestratorModeHome(t)
	out, err := runOrchestratorMode(t, "--help")
	if err != nil || !strings.Contains(out, "Usage: lsh orchestrator mode <full-delegation|status> [--json]") || strings.Contains(strings.ToLower(out), "organic") {
		t.Fatalf("help = %q, %v", out, err)
	}
}

func TestReviewModeStatusStillWorksWithoutOrchestratorSetting(t *testing.T) {
	orchestratorModeHome(t)
	var out bytes.Buffer
	if err := RunReviewMode([]string{"status", "--global-only"}, &out); err != nil || !strings.Contains(out.String(), "receipt-driven development: on") {
		t.Fatalf("review mode = %q, %v", out.String(), err)
	}
}
