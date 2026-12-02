package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// OrchestratorModeSchema identifies the orchestrator-mode projection.
const OrchestratorModeSchema = "lsh.orchestrator-mode/v1"

// OrchestratorModeResult reports the resulting mode. Stored is empty when the
// state holds no explicit choice, which is the default (full delegation).
type OrchestratorModeResult struct {
	Schema    string `json:"schema"`
	Operation string `json:"operation"`
	Mode      string `json:"mode"`
	Stored    string `json:"stored"`
	Default   bool   `json:"default"`
	Changed   bool   `json:"changed"`
}

// orchestratorModeSync re-renders the installed guidance after a mode change.
// It is a variable so tests do not run a real sync.
var orchestratorModeSync = func() error {
	_, err := RunSync(nil)
	return err
}

// ReadOrchestratorMode returns the stored and effective orchestrator mode.
func ReadOrchestratorMode(home string) (stored, effective string, err error) {
	persisted, err := state.Read(home)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", "", fmt.Errorf("read orchestrator mode: %w", err)
	}
	return persisted.OrchestratorMode, persisted.EffectiveOrchestratorMode(), nil
}

// SetOrchestratorMode persists the mode and reports whether it changed.
func SetOrchestratorMode(home, mode string) (bool, error) {
	changed := false
	err := withInstallStateLock(home, func() error {
		persisted, err := state.Read(home)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("read orchestrator mode: %w", err)
		}
		if persisted.EffectiveOrchestratorMode() == mode {
			return nil
		}
		persisted.OrchestratorMode = mode
		changed = true
		if err := state.Write(home, persisted); err != nil {
			return fmt.Errorf("persist orchestrator mode: %w", err)
		}
		return nil
	})
	return changed, err
}

// RunOrchestratorMode implements `lsh orchestrator mode <full-delegation|organic|status> [--json]`.
func RunOrchestratorMode(args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintln(stdout, "Usage: lsh orchestrator mode <full-delegation|organic|status> [--json]")
		_, _ = fmt.Fprintln(stdout, "Selects the Claude orchestrator workflow. Full delegation (the default) sends every repository edit to a bounded writer; organic lets the coordinator write small changes inline. Setting a mode stores it and runs 'lsh sync' so the installed guidance is re-rendered; status is read-only.")
		return nil
	}
	operation := args[0]
	switch operation {
	case state.OrchestratorModeFullDelegation, state.OrchestratorModeOrganic, "status":
	default:
		return fmt.Errorf("unknown orchestrator mode %q; use full-delegation, organic or status (run `lsh orchestrator mode status` to see the current one)", operation)
	}
	emitJSON := false
	for _, arg := range args[1:] {
		if arg != "--json" {
			return fmt.Errorf("unexpected orchestrator mode argument %q; run `lsh orchestrator mode status` to see the current mode", arg)
		}
		emitJSON = true
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve user home directory: %w", err)
	}
	changed := false
	if operation != "status" {
		if changed, err = SetOrchestratorMode(home, operation); err != nil {
			return err
		}
		if changed {
			if err := orchestratorModeSync(); err != nil {
				return fmt.Errorf("orchestrator mode saved but the sync failed; run 'lsh sync' to re-render: %w", err)
			}
		}
	}
	stored, effective, err := ReadOrchestratorMode(home)
	if err != nil {
		return err
	}
	result := OrchestratorModeResult{Schema: OrchestratorModeSchema, Operation: operation, Mode: effective, Stored: stored, Default: stored == "", Changed: changed}
	if emitJSON {
		payload, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "%s\n", payload)
		return err
	}
	switch {
	case operation == "status":
		suffix := "set"
		if result.Default {
			suffix = "default"
		}
		_, err = fmt.Fprintf(stdout, "orchestrator mode: %s (%s)\n", effective, suffix)
	case changed:
		_, err = fmt.Fprintf(stdout, "orchestrator mode: %s; guidance re-rendered\n", effective)
	default:
		_, err = fmt.Fprintf(stdout, "orchestrator mode already %s; nothing to do\n", effective)
	}
	return err
}

// CurrentOrchestratorMode is the TUI entry point: the effective mode of the real home.
func CurrentOrchestratorMode() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home directory: %w", err)
	}
	_, effective, err := ReadOrchestratorMode(home)
	return effective, err
}

// SetCurrentOrchestratorMode stores the mode for the real home without syncing;
// the TUI runs its own sync step afterwards.
func SetCurrentOrchestratorMode(mode string) (bool, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return false, fmt.Errorf("resolve user home directory: %w", err)
	}
	return SetOrchestratorMode(home, mode)
}
