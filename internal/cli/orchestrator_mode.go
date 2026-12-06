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
// state holds no explicit choice, which is the default (full delegation). A
// retired value left by an older release is reported as the default.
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
	stored = persisted.OrchestratorMode
	if stored != state.OrchestratorModeFullDelegation {
		// "organic" was the other mode of older releases; it now means the default.
		stored = ""
	}
	return stored, persisted.EffectiveOrchestratorMode(), nil
}

// SetOrchestratorMode persists the mode and reports whether it changed. Only
// full delegation exists; storing it also replaces a retired "organic" value.
func SetOrchestratorMode(home, mode string) (bool, error) {
	changed := false
	err := withInstallStateLock(home, func() error {
		persisted, err := state.Read(home)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("read orchestrator mode: %w", err)
		}
		if persisted.OrchestratorMode == "" || persisted.OrchestratorMode == mode {
			// Nothing stored is already full delegation; nothing to change.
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

// RunOrchestratorMode implements `lsh orchestrator mode <full-delegation|status> [--json]`.
func RunOrchestratorMode(args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		_, _ = fmt.Fprintln(stdout, "Usage: lsh orchestrator mode <full-delegation|status> [--json]")
		_, _ = fmt.Fprintln(stdout, "Shows or confirms the Claude orchestrator workflow. Full delegation is the only mode: the parent session never implements and every repository edit goes to an lsh-work writer. A mode the state holds from an older release is read as full delegation. Setting the mode replaces any such stored value and runs 'lsh sync' so the installed guidance is re-rendered; status is read-only.")
		return nil
	}
	operation := args[0]
	switch operation {
	case state.OrchestratorModeFullDelegation, "status":
	case "organic":
		return fmt.Errorf("orchestrator mode %q was removed: full delegation is the only mode; use full-delegation or status (run `lsh orchestrator mode status` to see the current one)", operation)
	default:
		return fmt.Errorf("unknown orchestrator mode %q; use full-delegation or status (run `lsh orchestrator mode status` to see the current one)", operation)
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
