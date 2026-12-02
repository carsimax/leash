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

func TestOrchestratorModeSetOrganicPersistsAndSyncs(t *testing.T) {
	home, calls := orchestratorModeHome(t)
	out, err := runOrchestratorMode(t, "organic")
	if err != nil || out != "orchestrator mode: organic; guidance re-rendered\n" || *calls != 1 {
		t.Fatalf("set = %q, %v, syncs %d", out, err, *calls)
	}
	raw, _ := os.ReadFile(state.Path(home))
	if !strings.Contains(string(raw), `"orchestrator_mode": "organic"`) && !strings.Contains(string(raw), `"orchestrator_mode":"organic"`) {
		t.Fatalf("state missing orchestrator_mode: %s", raw)
	}
	out, err = runOrchestratorMode(t, "organic")
	if err != nil || out != "orchestrator mode already organic; nothing to do\n" || *calls != 1 {
		t.Fatalf("repeat = %q, %v, syncs %d", out, err, *calls)
	}
	out, err = runOrchestratorMode(t, "full-delegation")
	if err != nil || out != "orchestrator mode: full-delegation; guidance re-rendered\n" || *calls != 2 {
		t.Fatalf("back = %q, %v, syncs %d", out, err, *calls)
	}
}

func TestOrchestratorModeInvalidValueLeavesStateUnchanged(t *testing.T) {
	home, calls := orchestratorModeHome(t)
	for _, args := range [][]string{{"bogus"}, {"organic", "--bad"}} {
		if _, err := runOrchestratorMode(t, args...); err == nil {
			t.Fatalf("%v: expected usage error", args)
		}
	}
	if _, statErr := os.Stat(state.Path(home)); statErr == nil || *calls != 0 {
		t.Fatalf("state written or synced on invalid input (stat err %v, syncs %d)", statErr, *calls)
	}
}

func TestOrchestratorModeJSONShape(t *testing.T) {
	orchestratorModeHome(t)
	out, err := runOrchestratorMode(t, "organic", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var got OrchestratorModeResult
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	want := OrchestratorModeResult{Schema: OrchestratorModeSchema, Operation: "organic", Mode: "organic", Stored: "organic", Changed: true}
	if got != want {
		t.Fatalf("json = %+v, want %+v", got, want)
	}
}

func TestOrchestratorModeSyncFailureIsReported(t *testing.T) {
	orchestratorModeHome(t)
	orchestratorModeSync = func() error { return os.ErrPermission }
	if _, err := runOrchestratorMode(t, "organic"); err == nil || !strings.Contains(err.Error(), "lsh sync") {
		t.Fatalf("err = %v", err)
	}
}

func TestReviewModeStatusStillWorksWithoutOrchestratorSetting(t *testing.T) {
	orchestratorModeHome(t)
	var out bytes.Buffer
	if err := RunReviewMode([]string{"status", "--global-only"}, &out); err != nil || !strings.Contains(out.String(), "receipt-driven development: on") {
		t.Fatalf("review mode = %q, %v", out.String(), err)
	}
}
