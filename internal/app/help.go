package app

import (
	"io"
	"strings"
)

// versionPlaceholder marks where printHelp puts the running version.
const versionPlaceholder = "<version>"

// helpText is the global help, verbatim; only the placeholder is replaced.
const helpText = `lsh — leash: a managed Claude Code setup (<version>)

USAGE
  lsh                     Launch interactive TUI
  lsh <command> [flags]

COMMANDS
  install      Configure AI coding agents on this machine
  uninstall    Remove lsh managed files from this machine
  sync         Sync agent configs and skills to current version
  codegraph init --cwd <project-root>
               Initialize a project's CodeGraph index; codegraph [init] --help shows local help
  skill-registry refresh [--force] [--quiet] [--no-gitignore] [--cwd <project>]
               Rescan disk skills and update the shared index only when bytes change
  skill-registry list [--json] [--cwd <project>]
               List the same disk skill winners without writing
  guard pre-tool
               Claude Code PreToolUse safety and ODD admission hook: reads the hook JSON
               on stdin, prints a deny or ask decision or nothing (asks before a Write/Edit/MultiEdit
               that guts a feature document in lsh/tasks or odd/tasks); installed by 'install' and 'sync'
  guard post-tool
               Claude Code PostToolUse hook: exploration budget, context backstop, context-tier warnings
               (35% and 25% remaining, from the statusline bridge) and
               commit-slice notices as additional context (primary session only), plus an advisory
               injection scan of Read, WebFetch and WebSearch content (all sessions, never blocks)
  guard prompt
               Claude Code UserPromptSubmit hook: resets the per-turn budget and adds the
               receipt-driven development status line
  guard floor [--cwd <repo>] [--base-ref <ref>] [--json]
               Read-only detector of weakened checks in the working-tree diff against the base ref
               (skipped or deleted tests, removed assertions, silenced linters, unfinished stand-ins);
               exit 0 clean, 1 findings, 2 could not run
  statusline --segment
               Prints one statusline segment (ODD phase, receipt-driven mode, session cost) from Claude
               Code's statusLine JSON on stdin; append it to your own statusline script
  session start
               Claude Code SessionStart hook: creates a private per-session TMPDIR, sweeps scratch of
               ended sessions and adds the project skill registry and the open ODD features as context; after a compaction
               it resets the context-tier warnings; installed by 'install' and 'sync'
  session end
               Claude Code SessionEnd hook: removes the session's scratch directory
  review start [--cwd <repo>] [--base-ref <ref>] [--focus <risk|resilience|readability|reliability>] [--locale <en|es>]
  review capture-result --lineage <id> --target <id> --lens <lens> --order <n> --input <review.json>
               Admit one reviewer result; the final capture closes and burns its review
  review capture-correction-plan --lineage <id> --target <id> --expected-revision <rev> --request-hash <hash> --correction-lines <n>
               Capture the positive bounded correction forecast before editing
  review capture-refuter --lineage <id> --target <id> --expected-revision <rev> --input <refuter.json>
               Admit the provider-bound refuter result when STATUS requests it
  review capture-validation --lineage <id> --target <id> --expected-revision <rev> --request-hash <hash> --input <validator.json>
               Admit targeted validator evidence; a passing capture closes and burns its review
  review inspect-candidate --repository-context <handle> --expected-revision <rev> --lineage <id> --target <id> --lens <lens> --order <n> --operation <operation>
               Read one bounded immutable candidate view through provider authority
  review validate --gate <gate> [--cwd <repo>]
               Validate delivery-gate syntax; ordinary repository policy decides delivery
  review status [--cwd <repo>]
               Read-only inventory of compact-v2 authority
  review repair --preflight [--cwd <repo>]
               Classify the complete authority inventory before provider-owned repair
  review consent <status|revoke> [--cwd <repo>]
               Report or revoke the remembered 'Review and allow this session' answer;
               revoke clears it for every session in this repository
  review mode <enable|disable|status> [--cwd <repo>] [--scope <global|clone>]
               User-owned kill switch; off wins, no clone inherits an override,
               status never mutates, and re-enabling applies to future candidates only
               'review start' asks per candidate before a review that would do work;
               accepting covers that candidate only, unless you choose 'Review and allow this
               session', which remembers the answer for the current Claude Code session and repository,
               'not now' applies to that candidate only and persists nothing, turning reviews
               off for good needs a deliberate 'lsh review mode disable', and a session
               without a terminal reviews the change and says so instead of asking

  orchestrator mode <full-delegation|status> [--json]
               Show or confirm the Claude orchestrator workflow; full delegation is the only
               mode and sends every repository edit to a writer. Setting it runs sync to
               re-render the guidance

  update       Check for available updates
  upgrade      Apply updates to managed tools
  restore      Restore a config backup
  doctor       Run ecosystem health diagnostics (bounded tool version probes)
  version      Print version

FLAGS
  --help, -h    Show global help; every review subcommand also supports help

Run 'lsh help' for this message.
Documentation: https://github.com/Gentleman-Programming/gentle-ai
`

// printHelp writes the global help for the given version.
func printHelp(w io.Writer, version string) {
	_, _ = io.WriteString(w, strings.Replace(helpText, versionPlaceholder, version, 1))
}

// hasHelpFlag reports whether any argument is one of the accepted help spellings.
func hasHelpFlag(args []string) bool {
	for _, arg := range args {
		switch arg {
		case "--help", "-help", "-h", "--h":
			return true
		}
	}
	return false
}
