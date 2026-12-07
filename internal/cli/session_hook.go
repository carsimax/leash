package cli

import (
	"errors"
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

const sessionUsage = "usage: lsh session start|end"

type sessionInput struct {
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	Source    string `json:"source"`
}

// RunSession runs `lsh session start|end` with the process stdin and stderr.
func RunSession(args []string, stdout io.Writer) error {
	return runSession(args, os.Stdin, stdout, os.Stderr)
}

func runSession(args []string, stdin io.Reader, stdout, stderr io.Writer) (err error) {
	if len(args) != 1 || (args[0] != "start" && args[0] != "end") {
		return errors.New(sessionUsage)
	}
	verb := args[0]
	defer func() {
		if recovered := recover(); recovered != nil {
			_, _ = fmt.Fprintf(stderr, "lsh guard: session %s panicked, no notice: %v\n", verb, recovered)
			err = nil
		}
	}()

	var in sessionInput
	if decodeHookInput(stdin, &in) != nil {
		return nil
	}
	if verb == "end" {
		session.End(session.DefaultEnv(), in.SessionID)
		return nil
	}
	startSession(in, stdout)
	return nil
}

func startSession(in sessionInput, stdout io.Writer) {
	session.Start(session.DefaultEnv(), in.SessionID)
	if in.Source == "compact" {
		recordCompaction(in.SessionID)
	}

	home, _ := os.UserHomeDir()
	var blocks []string
	for _, block := range []string{skillsContext(in.Cwd, home), openFeaturesContext(in.Cwd)} {
		if block != "" {
			blocks = append(blocks, block)
		}
	}
	if len(blocks) > 0 {
		writeHookContext(stdout, "SessionStart", strings.Join(blocks, "\n"))
	}
}

// recordCompaction clears the context tiers of a compacted session; failures
// are ignored.
func recordCompaction(sessionID string) {
	store, err := oddsignal.DefaultStore()
	if err != nil {
		return
	}
	state := store.Load(sessionID)
	state.Compacted(time.Now())
	_ = store.Save(sessionID, state)
}

// skillsContext tells the session where Claude Code lists skills and tables the
// skills it does not list. It writes nothing to the project.
func skillsContext(cwd, home string) string {
	if cwd == "" || home == "" || skillregistry.RefreshSkip(cwd, home) != skillregistry.SkipNone {
		return ""
	}
	entries := skillregistry.List(cwd, home)
	if len(entries) == 0 {
		return ""
	}
	userDir := filepath.Join(home, ".claude", "skills")
	projectDir := filepath.Join(cwd, ".claude", "skills")
	text := "Pass the exact SKILL.md paths to subagents under `## Skills to load before work`. Skills Claude Code lists are at `" +
		userDir + "/<name>/SKILL.md` (user) or `" + projectDir + "/<name>/SKILL.md` (project)."

	var rows []string
	for _, entry := range entries {
		dir := filepath.Dir(filepath.Dir(entry.Path))
		if dir == userDir || dir == projectDir {
			continue
		}
		rows = append(rows, "| `"+tableCell(entry.Name)+"` | "+tableCell(entry.Description)+" | `"+tableCell(entry.Path)+"` |")
	}
	if len(rows) == 0 {
		return text
	}
	return text + "\n\nSkills Claude Code does not list; match the task against Trigger:\n\n" +
		"| Skill | Trigger | Path |\n| --- | --- | --- |\n" + strings.Join(rows, "\n")
}

func tableCell(text string) string {
	return strings.NewReplacer("|", `\|`, "\n", " ").Replace(text)
}
