package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agenthooks"
)

// doctorExpectedHooks lists the lsh-managed Claude hook events and the command
// each is expected to run.
var doctorExpectedHooks = []struct{ event, command string }{
	{"PreToolUse", agenthooks.GuardPreToolCommand},
	{"PostToolUse", agenthooks.GuardPostToolCommand},
	{"UserPromptSubmit", agenthooks.GuardPromptCommand},
	{"SessionStart", agenthooks.SessionStartCommand},
	{"SessionEnd", agenthooks.SessionEndCommand},
}

var doctorNamedAgents = []string{"lsh-explore", "lsh-work", "lsh-verify"}

// writeDoctorStatus prints an informational, read-only status section. It
// never repairs anything and never affects doctor's check results.
func writeDoctorStatus(ctx context.Context, w io.Writer, homeDir string) error {
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Claude status (informational)")
	fmt.Fprintln(w, "-----------------------------")

	claude := filepath.Join(homeDir, ".claude")
	settingsPath := filepath.Join(claude, "settings.json")
	counts, err := doctorManagedHookCounts(settingsPath)
	switch {
	case os.IsNotExist(err):
		fmt.Fprintf(w, "  settings.json: not found at %s\n", settingsPath)
	case err != nil:
		fmt.Fprintf(w, "  settings.json: unreadable (%v)\n", err)
	}
	if err == nil {
		for _, h := range doctorExpectedHooks {
			if counts[h.event] > 0 {
				fmt.Fprintf(w, "  hooks %s: %d managed\n", h.event, counts[h.event])
			}
		}
	}
	for _, h := range doctorExpectedHooks {
		if counts[h.event] == 0 {
			fmt.Fprintf(w, "  missing hook: %s (%s)\n", h.command, h.event)
		}
	}

	fmt.Fprintf(w, "  %s\n", doctorModulesLine(homeDir))

	for _, name := range doctorNamedAgents {
		state := "present"
		if _, err := os.Stat(filepath.Join(claude, "agents", name+".md")); err != nil {
			state = "missing"
		}
		fmt.Fprintf(w, "  agent %s: %s\n", name, state)
	}

	cwd, _ := os.Getwd()
	if status, err := ReviewModeStatus(ctx, cwd); err != nil {
		fmt.Fprintf(w, "  receipt-driven development: unknown (%v)\n", err)
	} else {
		fmt.Fprintf(w, "  receipt-driven development: %s (source: %s)\n", status.Effective, status.Source)
	}

	ledgers, _ := filepath.Glob(filepath.Join(homeDir, ".lsh", "scratch", "*.json"))
	fmt.Fprintf(w, "  session scratch ledgers: %d\n", len(ledgers))
	return nil
}

// doctorManagedHookCounts counts hooks per event whose command is lsh-managed.
func doctorManagedHookCounts(settingsPath string) (map[string]int, error) {
	data, err := os.ReadFile(settingsPath)
	if err != nil {
		return nil, err
	}
	var settings struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(data, &settings); err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for event, entries := range settings.Hooks {
		for _, entry := range entries {
			for _, hook := range entry.Hooks {
				if strings.HasPrefix(hook.Command, "lsh ") || strings.Contains(hook.Command, "lsh skill-registry refresh") {
					counts[event]++
				}
			}
		}
	}
	return counts, nil
}

func doctorModulesLine(homeDir string) string {
	paths, err := agentguidance.ClaudeGlobalModulePaths(homeDir)
	if err != nil {
		return fmt.Sprintf("orchestrator modules: unreadable (%v)", err)
	}
	if len(paths) < 3 { // core, modules..., ledger; nil when no ledger exists
		return "orchestrator modules: layout missing (no ledger)"
	}
	count := 0
	for _, p := range paths[1 : len(paths)-1] {
		if _, err := os.Stat(p); err == nil {
			count++
		}
	}
	return fmt.Sprintf("orchestrator modules: layout present, %d module(s) installed", count)
}
