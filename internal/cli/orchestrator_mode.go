package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// OrchestratorModeSchema identifies the JSON output of the mode command.
const OrchestratorModeSchema = "lsh.orchestrator-mode/v1"

const orchestratorModeUsage = "Usage: lsh orchestrator mode <full-delegation|status> [--json]\n" +
	"Shows or confirms the Claude orchestrator workflow. Full delegation is the only mode: the parent session never implements and every repository edit goes to an lsh-work writer. A mode the state holds from an older release is read as full delegation. Setting the mode replaces any such stored value and runs 'lsh sync' so the installed guidance is re-rendered; status is read-only.\n"

const (
	orchestratorModeOpStatus = "status"
	orchestratorModeRetired  = "organic"
)

// OrchestratorModeResult is the JSON form of the mode command's outcome.
type OrchestratorModeResult struct {
	Schema    string `json:"schema"`
	Operation string `json:"operation"`
	Mode      string `json:"mode"`
	Stored    string `json:"stored"`
	Default   bool   `json:"default"`
	Changed   bool   `json:"changed"`
}

// orchestratorModeSync re-renders the installed guidance after the mode
// changed. Tests replace it.
var orchestratorModeSync = func() error {
	_, err := RunSync(nil)
	return err
}

// RunOrchestratorMode runs `lsh orchestrator mode <op> [--json]`.
func RunOrchestratorMode(args []string, stdout io.Writer) error {
	if len(args) == 0 || isOrchestratorModeHelp(args[0]) {
		_, err := io.WriteString(stdout, orchestratorModeUsage)
		return err
	}
	operation := args[0]
	if err := validateOrchestratorModeOperation(operation); err != nil {
		return err
	}
	asJSON := false
	for _, arg := range args[1:] {
		if arg != "--json" {
			return fmt.Errorf("unexpected orchestrator mode argument %q; run `lsh orchestrator mode status` to see the current mode", arg)
		}
		asJSON = true
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("resolve user home directory: %w", err)
	}

	changed := false
	if operation == state.OrchestratorModeFullDelegation {
		changed, err = SetOrchestratorMode(home, operation)
		if err != nil {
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
	return writeOrchestratorModeOutput(stdout, OrchestratorModeResult{
		Schema:    OrchestratorModeSchema,
		Operation: operation,
		Mode:      effective,
		Stored:    stored,
		Default:   stored == "",
		Changed:   changed,
	}, asJSON)
}

func isOrchestratorModeHelp(arg string) bool {
	return arg == "help" || arg == "-h" || arg == "--help"
}

func validateOrchestratorModeOperation(operation string) error {
	switch operation {
	case state.OrchestratorModeFullDelegation, orchestratorModeOpStatus:
		return nil
	case orchestratorModeRetired:
		return fmt.Errorf("orchestrator mode %q was removed: full delegation is the only mode; use full-delegation or status (run `lsh orchestrator mode status` to see the current one)", operation)
	default:
		return fmt.Errorf("unknown orchestrator mode %q; use full-delegation or status (run `lsh orchestrator mode status` to see the current one)", operation)
	}
}

func writeOrchestratorModeOutput(stdout io.Writer, result OrchestratorModeResult, asJSON bool) error {
	if asJSON {
		data, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "%s\n", data)
		return err
	}
	var line string
	switch {
	case result.Operation == orchestratorModeOpStatus:
		origin := "set"
		if result.Default {
			origin = "default"
		}
		line = fmt.Sprintf("orchestrator mode: %s (%s)", result.Mode, origin)
	case result.Changed:
		line = fmt.Sprintf("orchestrator mode: %s; guidance re-rendered", result.Mode)
	default:
		line = fmt.Sprintf("orchestrator mode already %s; nothing to do", result.Mode)
	}
	_, err := fmt.Fprintln(stdout, line)
	return err
}

// ReadOrchestratorMode returns the stored mode ("" when none or a retired
// one is stored) and the mode in effect, which is always full delegation.
func ReadOrchestratorMode(home string) (stored, effective string, err error) {
	current, err := readOrchestratorModeState(home)
	if err != nil {
		return "", "", err
	}
	if current.OrchestratorMode == state.OrchestratorModeFullDelegation {
		stored = current.OrchestratorMode
	}
	return stored, current.EffectiveOrchestratorMode(), nil
}

// SetOrchestratorMode stores mode under the install state lock. It changes
// nothing, and returns false, when no mode is stored or mode is already
// stored.
func SetOrchestratorMode(home, mode string) (bool, error) {
	changed := false
	err := withInstallStateLock(home, func() error {
		current, err := readOrchestratorModeState(home)
		if err != nil {
			return err
		}
		if current.OrchestratorMode == "" || current.OrchestratorMode == mode {
			return nil
		}
		current.OrchestratorMode = mode
		if err := state.Write(home, current); err != nil {
			return fmt.Errorf("persist orchestrator mode: %w", err)
		}
		changed = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return changed, nil
}

// readOrchestratorModeState reads the install state; a missing file reads
// as the empty state.
func readOrchestratorModeState(home string) (state.InstallState, error) {
	current, err := state.Read(home)
	switch {
	case err == nil:
		return current, nil
	case errors.Is(err, fs.ErrNotExist):
		return state.InstallState{}, nil
	default:
		return state.InstallState{}, fmt.Errorf("read orchestrator mode: %w", err)
	}
}
