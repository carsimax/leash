package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agenthooks"
)

// expectedClaudeHook is one hook lsh installs into Claude's settings.
type expectedClaudeHook struct {
	event   string
	command string
}

var expectedClaudeHooks = []expectedClaudeHook{
	{"PreToolUse", agenthooks.GuardPreToolCommand},
	{"PostToolUse", agenthooks.GuardPostToolCommand},
	{"UserPromptSubmit", agenthooks.GuardPromptCommand},
	{"SessionStart", agenthooks.SessionStartCommand},
	{"SessionEnd", agenthooks.SessionEndCommand},
}

var expectedClaudeAgents = []string{"lsh-explore", "lsh-work", "lsh-verify"}

// claudeSettingsHooks is the part of settings.json the status reads.
type claudeSettingsHooks struct {
	Hooks map[string][]struct {
		Hooks []struct {
			Command string `json:"command"`
		} `json:"hooks"`
	} `json:"hooks"`
}

// writeDoctorStatus prints the informational Claude status section. It
// only reads, and never fails.
func writeDoctorStatus(ctx context.Context, w io.Writer, homeDir string) error {
	claudeDir := filepath.Join(homeDir, ".claude")
	var lines []string
	lines = append(lines, claudeHookStatusLines(filepath.Join(claudeDir, "settings.json"))...)
	lines = append(lines, orchestratorLayoutLine(homeDir))
	for _, name := range expectedClaudeAgents {
		presence := "missing"
		if fileExists(filepath.Join(claudeDir, "agents", name+".md")) {
			presence = "present"
		}
		lines = append(lines, fmt.Sprintf("agent %s: %s", name, presence))
	}
	lines = append(lines, reviewModeStatusLine(ctx))
	lines = append(lines, fmt.Sprintf("session scratch ledgers: %d", countScratchLedgers(filepath.Join(homeDir, ".lsh", "scratch"))))

	fmt.Fprint(w, "\nClaude status (informational)\n-----------------------------\n")
	for _, line := range lines {
		fmt.Fprintf(w, "  %s\n", line)
	}
	return nil
}

// claudeHookStatusLines reports the settings file, the managed hook counts
// per expected event, and the expected events with no managed hook.
func claudeHookStatusLines(settingsPath string) []string {
	var lines []string
	counts := map[string]int{}
	data, err := os.ReadFile(settingsPath)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		lines = append(lines, "settings.json: not found at "+settingsPath)
	case err != nil:
		lines = append(lines, fmt.Sprintf("settings.json: unreadable (%v)", err))
	default:
		var settings claudeSettingsHooks
		if err := json.Unmarshal(data, &settings); err != nil {
			lines = append(lines, fmt.Sprintf("settings.json: unreadable (%v)", err))
			break
		}
		for _, hook := range expectedClaudeHooks {
			for _, group := range settings.Hooks[hook.event] {
				for _, entry := range group.Hooks {
					if isManagedHookCommand(entry.Command) {
						counts[hook.event]++
					}
				}
			}
			if n := counts[hook.event]; n > 0 {
				lines = append(lines, fmt.Sprintf("hooks %s: %d managed", hook.event, n))
			}
		}
	}
	for _, hook := range expectedClaudeHooks {
		if counts[hook.event] == 0 {
			lines = append(lines, fmt.Sprintf("missing hook: %s (%s)", hook.command, hook.event))
		}
	}
	return lines
}

func isManagedHookCommand(command string) bool {
	return strings.HasPrefix(command, "lsh ") || strings.Contains(command, "lsh skill-registry refresh")
}

// orchestratorLayoutLine counts the installed lsh rules and skills.
func orchestratorLayoutLine(homeDir string) string {
	ruleNames := agentguidance.ClaudeGlobalRuleNames()
	skillNames := agentguidance.ClaudeGlobalSkillNames()
	rules := 0
	for _, name := range ruleNames {
		if fileExists(claude.RulePath(homeDir, name)) {
			rules++
		}
	}
	skillsDir := claude.NewAdapter().SkillsDir(homeDir)
	skills := 0
	for _, name := range skillNames {
		if fileExists(filepath.Join(skillsDir, name, "SKILL.md")) {
			skills++
		}
	}
	if rules == 0 && skills == 0 {
		return "orchestrator layout: missing (no lsh rules or skills)"
	}
	state := "incomplete"
	if rules == len(ruleNames) && skills == len(skillNames) {
		state = "present"
	}
	return fmt.Sprintf("orchestrator layout: %s, %d/%d rule(s), %d/%d skill(s) installed", state, rules, len(ruleNames), skills, len(skillNames))
}

func reviewModeStatusLine(ctx context.Context) string {
	cwd, _ := os.Getwd()
	status, err := ReviewModeStatus(ctx, cwd)
	if err != nil {
		return fmt.Sprintf("receipt-driven development: unknown (%v)", err)
	}
	return fmt.Sprintf("receipt-driven development: %s (source: %s)", status.Effective, status.Source)
}

// countScratchLedgers counts the *.json entries of dir.
func countScratchLedgers(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	count := 0
	for _, entry := range entries {
		if matched, _ := filepath.Match("*.json", entry.Name()); matched {
			count++
		}
	}
	return count
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
