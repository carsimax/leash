package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

const installChannelHelp = "lsh channel: stable (default), beta, or nightly (alias for beta) — env: LSH_CHANNEL"

// InstallFlags holds the parsed `lsh install` command line. No value is
// validated here; NormalizeInstallFlags does that.
type InstallFlags struct {
	Agents                    []string
	Components                []string
	Skills                    []string
	SDDMode                   string
	Scope                     string
	Channel                   string
	DryRun                    bool
	ForceCommunityTools       bool
	ClaudeOrchestratorModules bool
}

// ParseInstallFlags parses the arguments that follow `lsh install`.
func ParseInstallFlags(args []string) (InstallFlags, error) {
	var flags InstallFlags
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	fs.SetOutput(ioDiscard{})

	registerListFlag(fs, "agent", &flags.Agents)
	registerListFlag(fs, "agents", &flags.Agents)
	registerListFlag(fs, "component", &flags.Components)
	registerListFlag(fs, "components", &flags.Components)
	registerListFlag(fs, "skill", &flags.Skills)
	registerListFlag(fs, "skills", &flags.Skills)
	fs.StringVar(&flags.Scope, "scope", "", "install scope: global (default) or workspace — env: LSH_INSTALL_SCOPE")
	fs.StringVar(&flags.Channel, "channel", "", installChannelHelp)
	fs.BoolVar(&flags.ClaudeOrchestratorModules, "claude-orchestrator-modules", false, "global Claude only: install the orchestrator as a core plus on-demand modules")
	fs.BoolVar(&flags.ForceCommunityTools, "force-community-tools", false, "reinstall the selected community tools at @latest and re-run their reconcile even when the installed CLI is current")
	fs.BoolVar(&flags.DryRun, "dry-run", false, "preview plan without executing")

	if err := fs.Parse(args); err != nil {
		return InstallFlags{}, err
	}
	if fs.NArg() > 0 {
		return InstallFlags{}, fmt.Errorf("unexpected install argument %q", fs.Arg(0))
	}
	return flags, nil
}

// PrintInstallHelp writes the `lsh install --help` text.
func PrintInstallHelp(w io.Writer) {
	fmt.Fprint(w, installHelpText)
}

const installHelpText = `USAGE
  lsh install [flags]

FLAGS
  --agent, --agents <list>           Agents to install
  --component, --components <list>   Components to install
  --skill, --skills <list>           Skills to install (requires skills in the resolved plan)
  --scope global|workspace           Install scope (env: LSH_INSTALL_SCOPE)
  --channel stable|beta|nightly      Release channel; nightly is an alias for beta (env: LSH_CHANNEL)
  --force-community-tools            Reinstall the selected community tools at @latest and re-run their reconcile
                                     even when the installed CLI is already current and reconciled; nothing is uninstalled first
  --claude-orchestrator-modules      Global Claude only: redundant, lsh guidance already installs as ~/.claude/rules/lsh-*.md (always
                                     loaded) plus ~/.claude/skills/lsh-*/ (on demand); CLAUDE.md is left to you (see docs/rollback.md)
  --dry-run                          Preview plan without executing
  --help, -h                         Show this help

ISOLATED INSTALLS (absolute paths; all unset by default)
  LSH_HOME=<dir>               lsh state and backups instead of ~/.lsh
  LSH_ENGRAM_BIN=<file>        Use this Engram executable: no download, go install or PATH change,
                                     and dependency detection runs no git, curl, node, npm or go command

ORPHAN MODIFIERS
  Rerun lsh install with the required consumer added to your existing
  component list, or remove the modifier. Components are not added automatically.
`

// csvListFlag is a repeatable flag whose every occurrence holds a
// comma-separated list. Items are trimmed and blank ones dropped.
type csvListFlag struct {
	target *[]string
}

func (f *csvListFlag) String() string {
	if f == nil || f.target == nil {
		return ""
	}
	return strings.Join(*f.target, ",")
}

func (f *csvListFlag) Set(value string) error {
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			*f.target = append(*f.target, item)
		}
	}
	return nil
}

// registerListFlag adds a comma-separated list flag; aliases registered with
// the same target share it.
func registerListFlag(fs *flag.FlagSet, name string, values *[]string) {
	fs.Var(&csvListFlag{target: values}, name, "comma-separated list")
}

// ioDiscard is a writer that accepts and drops everything.
type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) { return len(p), nil }
