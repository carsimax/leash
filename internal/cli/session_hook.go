package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/oddsignal"
	"github.com/gentleman-programming/gentle-ai/v5/internal/session"
	"github.com/gentleman-programming/gentle-ai/v5/internal/skillregistry"
)

// RunSession runs `lsh session start|end`, the SessionStart and SessionEnd hooks.
func RunSession(args []string, stdout io.Writer) error {
	return runSession(args, os.Stdin, stdout, os.Stderr)
}

// runSession always returns nil for a known subcommand: a failing hook must never block the session.
func runSession(args []string, stdin io.Reader, stdout, stderr io.Writer) (err error) {
	if len(args) != 1 || (args[0] != "start" && args[0] != "end") {
		return fmt.Errorf("usage: lsh session start|end")
	}
	defer recoverGuardSignal("session "+args[0], stderr, &err)
	var in struct {
		SessionID string `json:"session_id"`
		Cwd       string `json:"cwd"`
		Source    string `json:"source"`
	}
	if json.NewDecoder(io.LimitReader(stdin, maxGuardPayloadBytes)).Decode(&in) != nil {
		return nil
	}
	env := session.DefaultEnv()
	if args[0] == "end" {
		session.End(env, in.SessionID)
		return nil
	}
	session.Start(env, in.SessionID)
	if in.Source == "compact" {
		resetContextTiers(in.SessionID)
	}
	var blocks []string
	if ctx := skillRegistryContext(in.Cwd, env.Home); ctx != "" {
		blocks = append(blocks, ctx)
	}
	if ctx := openFeaturesContext(in.Cwd); ctx != "" {
		blocks = append(blocks, ctx)
	}
	return emitHookContext(stdout, "SessionStart", blocks)
}

// resetContextTiers clears the session's tier state after a compaction; silent on any failure.
func resetContextTiers(sessionID string) {
	store, err := oddsignal.DefaultStore()
	if err != nil {
		return
	}
	st := store.Load(sessionID)
	st.Compacted(time.Now())
	_ = store.Save(sessionID, st)
}

// skillRegistryContext renders what Claude Code's own skill list lacks, in memory (nothing is written to the project): the path pattern of the skills it lists and a table of the skills it does not list. It is "" when there is no skill at all.
func skillRegistryContext(cwd, home string) string {
	if cwd == "" || home == "" || skillregistry.RefreshSkip(cwd, home) != skillregistry.SkipNone {
		return ""
	}
	entries := skillregistry.List(cwd, home)
	if len(entries) == 0 {
		return ""
	}
	userRoot := filepath.Join(home, ".claude", "skills")
	projectRoot := filepath.Join(cwd, ".claude", "skills")
	cell := func(s string) string { return strings.NewReplacer("|", `\|`, "\n", " ").Replace(s) }
	var b strings.Builder
	fmt.Fprintf(&b, "Pass the exact SKILL.md paths to subagents under `## Skills to load before work`. Skills Claude Code lists are at `%s/<name>/SKILL.md` (user) or `%s/<name>/SKILL.md` (project).", userRoot, projectRoot)
	var others []skillregistry.SkillEntry
	for _, e := range entries {
		if root := filepath.Dir(filepath.Dir(e.Path)); root != userRoot && root != projectRoot {
			others = append(others, e)
		}
	}
	if len(others) > 0 {
		b.WriteString("\n\nSkills Claude Code does not list; match the task against Trigger:\n\n")
		b.WriteString("| Skill | Trigger | Path |\n| --- | --- | --- |\n")
		for _, e := range others {
			fmt.Fprintf(&b, "| `%s` | %s | `%s` |\n", cell(e.Name), cell(e.Description), cell(e.Path))
		}
	}
	return strings.TrimRight(b.String(), "\n")
}
