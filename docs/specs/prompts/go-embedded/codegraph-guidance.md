# Spec: CodeGraph guidance

Source: `internal/components/communitytool/codegraph_guidance.go`, function `CodeGraphGuidanceMarkdown()` (lines 33-44). The rest of that file is install and legacy-cleanup logic.

## 1. Role

- Reader: any session of a supported agent on a machine where the CodeGraph community tool is selected or already configured. On Claude Code that means the parent and, through a second delivery, the native lsh agents.
- Installed for Claude Code as the rule file `~/.claude/rules/lsh-codegraph.md` (`claude.RuleCodeGraph`), always loaded. The same install removes any managed or upstream CodeGraph block from `CLAUDE.md` and never creates a missing `CLAUDE.md`.
- Installed for any other supported agent as the managed section `<!-- lsh:codegraph-guidance -->` in its system prompt file.
- Also appended, as a managed section with the same id, to each native lsh agent file when CodeGraph is enabled (`internal/components/reviewassets/install.go:245-247`, text passed from `internal/cli/run.go:1935-1939`).
- It is written only when the tool is selected, or on sync when the CLI is available and wiring or guidance already exists. A user who never enabled CodeGraph never receives it.
- Purpose stated by its test: say only what the CodeGraph MCP server's own instructions do not (ordering, lazy initialization, worktree placement, the CLI fallback, lifecycle prohibitions).

## 2. Required behaviors

1. For structural questions (repository map, architecture, call flow, dependencies, references, impact), use CodeGraph before broad file reading or text search. Why: its index answers them in fewer calls.
2. Prefer the MCP tool `codegraph_explore`, passing `projectPath`.
3. When the MCP tools are absent, use the read-only `codegraph` CLI, limited to the subcommands `status`, `query`, `explore`, `node`, `files`, `callers`, `callees`, `impact`, `affected`.
4. CLI reads do not sync by themselves: run `codegraph sync -q <project-root>` before reading and again after edits; if the sync fails, treat the index as not current. Why: a stale index gives confident wrong answers.
5. Initialize once, without asking the user, when `<project-root>/.codegraph/` is missing and the working directory is a real git project root (check its `.git`), by running `lsh codegraph init --cwd <project-root>`.
6. Do not initialize in `$HOME`, in temporary directories or in non-project directories; do not run `git init` just to make initialization possible; do not replace the init target with an enclosing repository or retry against the parent directory. Why: the working directory the user opened is the workspace; indexing an ancestor or home directory is costly and wrong.
7. `lsh codegraph` is used only for `init`.
8. A worktree that needs CodeGraph is created under the home directory at `<repo-parent>/<repo-name>-worktrees/<worktree-name>`, not under `/tmp`, and gets its own `.codegraph/` index; an index is never copied or symlinked.
9. Never run `codegraph uninit`, `install`, `uninstall` or `upgrade`. The only lifecycle command allowed is `codegraph index`, and only to recover a corrupted index. Why: lsh manages installation; an agent-run lifecycle command breaks the managed state.
10. Fall back to plain file reading and search only after initialization or use fails, and say so briefly.

## 3. Fixed elements

| Element | Constraint | Location |
|---|---|---|
| `CodeGraphGuidanceMarkdown()` | joins a slice of lines with `\n`; no trailing newline | `codegraph_guidance.go:33-44` |
| first line `## CodeGraph` | the legacy cleaner and several install tests look for this heading | `codegraph_guidance.go:372, 436, 471`; `tool_test.go:326, 365` and others; `internal/cli/sync_test.go:970` |
| at most 12 lines and at most 1600 bytes | size ceiling | `tool_test.go:254-260` |
| lowercased text contains `codegraph` and `lsh codegraph init --cwd <project-root>` | the installed-guidance detector (`hasCodeGraphGuidance`) recognizes guidance by this literal | `codegraph_guidance.go:539-541`; `tool_test.go:261-271`; `internal/cli/run_community_tool_test.go:176` |
| section id `codegraph-guidance` | marker name, also used by uninstall | `codegraph_guidance.go:17`; `internal/components/uninstall/service.go:367` |
| must not contain both an intro line starting `In repositories indexed by CodeGraph` with `BEFORE grep/find or reading files` and a line starting ``If there is no `.codegraph/` directory, skip CodeGraph entirely`` | such a section is treated as the upstream duplicate and stripped | `codegraph_guidance.go:20-21, 451-497` |
| must not contain `rely on watcher auto-sync by default`, ``Run `codegraph sync` only when``, `git rev-parse --show-toplevel` | negative substring | `tool_test.go:226-234, 247` |

Substrings required by `TestCodeGraphGuidanceContainsLazyInitAndUsageRules` (`tool_test.go:189-215`), `TestCodeGraphGuidanceRequiresFreshIndexForCLIReads` (`:217-235`) and `TestCodeGraphGuidancePreservesExplicitInitializationWorkspace` (`:237-250`):

```text
reach for CodeGraph before broad Read or Grep
Use `codegraph_explore` with `projectPath`
read-only `codegraph` CLI
`status`, `query`, `explore`, `node`, `files`, `callers`, `callees`, `impact`, `affected`
<project-root>/.codegraph/` is missing in a real git project root
Initialize once, without asking, when `<project-root>/.codegraph/` is missing
run `lsh codegraph init --cwd <project-root>`
Do not run it in `$HOME`, temp or non-project directories, do not `git init` just for this
`lsh codegraph` is only for `init`
under the home directory at `<repo-parent>/<repo-name>-worktrees/<worktree-name>`
not under `/tmp`
has its own `.codegraph/` index; do not copy or symlink one
Do not run `codegraph uninit`, `install`, `uninstall` or `upgrade`
`codegraph index`, and only to recover a corrupted index
Fall back to Read/Grep/Glob only after init or use fails
and again after edits
if `codegraph sync` fails, the index is not current
do not swap the init target for an enclosing repository or retry against the parent
run `codegraph sync -q <project-root>` first
CLI reads do not auto-sync
in a real git project root (the working directory; check its `.git`)
do not `git init` just for this
```

These 22 substrings cover almost the whole text. There is no golden file and no regeneration command: change the function and the test literals together. Other tests (`tool_test.go`, `internal/cli/sync_test.go`, `internal/cli/run_community_tool_test.go`) check where the text lands and that legacy blocks are removed, using the function's output or the heading, not further wording. Whether the six-agent digest (`internal/components/reviewassets/native_agent_regression_test.go:26`) covers a run with CodeGraph enabled was not checked; verify before changing the text.

Tests were read, not run.

## 4. Relations

- Independent of `orchestrator.md` and the routing block. The orchestrator rule separately says structural questions go to an explorer; this text is what tells any session, including an explorer, to use the index.
- `lsh-explore.md` (core spec) receives this block appended when CodeGraph is enabled, so the two must not give conflicting search orders.
- The hook's exploration budget counts `mcp__codegraph__codegraph_explore` and `mcp__codegraph__codegraph_query` as discovery calls (`hook-notices.md`).
- The CodeGraph MCP server injects its own usage instructions; this text is meant to be the short remainder.

## 5. Size today

212 words, 1418 bytes, 8 lines. Always loaded when installed. Not part of the three orchestrator rules; it is a fourth always-loaded rule file.

## 6. Observations for the rewriter

- The text is already small and almost fully pinned by substrings; a rewrite changes test literals one for one. The real constraints are the 12-line and 1600-byte ceilings, the heading and the detector literal.
- Prohibitions outnumber instructions (six "do not" clauses in nine lines). Several guard against one incident each (indexing `$HOME`, an ancestor repository, `/tmp` worktrees). Stating the positive rule once (the init target is the opened project root) would cover three of them.
- "Without asking" for initialization is a standing permission; it is safe only because the three exclusions follow it.
- The worktree location rule duplicates a path convention that also appears in user-level rules; here it exists because a `/tmp` worktree loses its index.
- No guard hook enforces any of this.
- Behavior evals: none exist. Candidates: in a fixture with a `.codegraph/` directory and a structural question, the first discovery call is a CodeGraph call; in a git fixture without `.codegraph/`, the session runs `lsh codegraph init --cwd` on the fixture root before reading; in a non-git temp directory it does not initialize and does not run `git init`.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/run_community_tool_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/components/communitytool/tool_test.go` | deleted; covered by `internal/components/communitytool/communitytool_contract_test.go` |

It also names 3 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestCodeGraphGuidanceContainsLazyInitAndUsageRules`, `TestCodeGraphGuidancePreservesExplicitInitializationWorkspace`, `TestCodeGraphGuidanceRequiresFreshIndexForCLIReads`.
