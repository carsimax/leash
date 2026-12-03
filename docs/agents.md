# Supported Agents

> [!NOTE]
> These docs track `main`, which may include unreleased changes. For the latest release, see the [v4.0.0 docs](https://github.com/Gentleman-Programming/gentle-ai/tree/v4.0.0/docs).

← [Back to README](../README.md)

lsh configures agents you already have; it does not install an AI agent for you. ODD is the development workflow. Capabilities and delegation primitives depend on the client. [Usage](usage.md) covers installation and sync.

| Agent | ID | Integration notes |
| --- | --- | --- |
| <a id="claude-code"></a>Claude Code | `claude-code` | Task subagents, MCP, skills, output styles, skill-registry and review hooks |

## Agent guidance and ownership

lsh installs or refreshes managed guidance, skills, and supported agents for selected clients. Installing a single agent merges it into the recorded installed-agent selection; sync normally refreshes only that selection. `lsh install --scope=workspace` places supported agent-scoped files in the project instead of the global agent configuration, while global-only settings remain global.

Delegated work stays focused: the parent supplies task context and exact relevant skill paths, then checks the outcome. A client without native delegation can perform smaller work inline; native availability does not grant permission for extra writes. Review agents are separate from ordinary ODD implementation agents; review runs only under the user-owned switch and candidate consent when applicable.

## Client-specific details

- **Claude Code:** native Task subagents, skill-registry startup hook, and managed review hooks. Review authority remains native, not a hook-generated approval.

Model assignment is client-specific and applies to supported generic and review roles, not a formal development-phase matrix. Use the TUI **Configure Models** screen to inspect available roles, including Judgment Day review roles. Strict TDD is an independently configured ODD mode, not inferred from the presence of tests. ODD Explorer, Worker, and Verify are installed as the Claude Code agents `lsh-explore`, `lsh-work` and `lsh-verify` (with `lsh-fix` for Judgment Day fixes); each agent file carries its role's model and effort in its frontmatter (effort needs Claude Code 2.1.292 or later), and the orchestrator launches them by `subagent_type`. The `lsh guard pre-tool` hook denies an `lsh-work`/`lsh-fix` launch without a valid `## Allowed edit surfaces` section and an `lsh-verify` launch that names no `Risk: item N` or feature-document task. The six worker agents (`lsh-work`, `lsh-verify`, `lsh-explore`, `lsh-fix`, `lsh-judge-a`, `lsh-judge-b`) set `omitClaudeMd: true` right after `name:` in their frontmatter, so they start without the user and project `CLAUDE.md` and the `rules` directories (Claude Code 2.1.271 or later; older versions ignore the field). They receive project conventions only through the orchestrator's handoff prompt, and `lsh-fix` and the judges use Engram only with the project name the parent passes. No `review-*` agent files are installed: reviewers run as `claude -p` with the model and effort saved for their role in the TUI "Claude Model Assignments" screen (risk, readability, reliability, resilience, refuter, validator). Every role has a built-in default (for example `lsh-explore` is `haiku`/`medium` and `lsh-verify` is `opus`/`medium`). A role set to `default` effort keeps its model and omits `effort`. The orchestrator launches the `lsh-*` agents without `model` or `effort` parameters, so each agent uses the model and effort in its own frontmatter. Run `lsh doctor` for read-only installation diagnostics and `lsh sync --dry-run` to preview managed updates. Uninstall previews and backs up managed configuration; it must preserve unrelated user files. [Full CLI guidance](usage.md#cli-commands).
