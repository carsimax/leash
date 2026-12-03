package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

type InstallFlags struct {
	Agents     []string
	Components []string
	Skills     []string
	SDDMode    string
	Scope      string
	Channel    string
	DryRun     bool

	ForceCommunityTools bool

	ClaudeOrchestratorModules bool
}

const installChannelHelp = "lsh channel: stable (default), beta, or nightly (alias for beta) — env: LSH_CHANNEL"

func PrintInstallHelp(w io.Writer) {
	fmt.Fprint(w, `USAGE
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
`)
}

func ParseInstallFlags(args []string) (InstallFlags, error) {
	var opts InstallFlags

	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	fs.SetOutput(ioDiscard{})
	registerListFlag(fs, "agent", &opts.Agents)
	registerListFlag(fs, "agents", &opts.Agents)
	registerListFlag(fs, "component", &opts.Components)
	registerListFlag(fs, "components", &opts.Components)
	registerListFlag(fs, "skill", &opts.Skills)
	registerListFlag(fs, "skills", &opts.Skills)
	fs.StringVar(&opts.Scope, "scope", "", "install scope: global (default) or workspace — env: LSH_INSTALL_SCOPE")
	fs.StringVar(&opts.Channel, "channel", "", installChannelHelp)
	fs.BoolVar(&opts.ClaudeOrchestratorModules, "claude-orchestrator-modules", false, "global Claude only: install the orchestrator as a core plus on-demand modules")
	fs.BoolVar(&opts.ForceCommunityTools, "force-community-tools", false, "reinstall the selected community tools at @latest and re-run their reconcile even when the installed CLI is current")
	fs.BoolVar(&opts.DryRun, "dry-run", false, "preview plan without executing")

	if err := fs.Parse(args); err != nil {
		return InstallFlags{}, err
	}

	if fs.NArg() > 0 {
		return InstallFlags{}, fmt.Errorf("unexpected install argument %q", fs.Arg(0))
	}
	return opts, nil
}

type csvListFlag struct {
	values *[]string
}

func (f csvListFlag) String() string {
	if f.values == nil {
		return ""
	}

	return strings.Join(*f.values, ",")
}

func (f csvListFlag) Set(value string) error {
	for _, part := range strings.Split(value, ",") {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		*f.values = append(*f.values, item)
	}

	return nil
}

func registerListFlag(fs *flag.FlagSet, name string, values *[]string) {
	fs.Var(csvListFlag{values: values}, name, "comma-separated list")
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) {
	return len(p), nil
}
