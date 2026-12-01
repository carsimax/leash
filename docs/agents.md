# Supported Agents

> [!NOTE]
> These docs track `main`, which may include unreleased changes. For the latest release, see the [v4.0.0 docs](https://github.com/Gentleman-Programming/gentle-ai/tree/v4.0.0/docs).

← [Back to README](../README.md)

Gentle AI configures agents you already have; it does not install an AI agent for you. ODD is the development workflow. Capabilities and delegation primitives depend on the client. [Usage](usage.md) covers installation and sync.

| Agent | ID | Integration notes |
| --- | --- | --- |
| <a id="claude-code"></a>Claude Code | `claude-code` | Task subagents, MCP, skills, output styles, skill-registry and review hooks |
| <a id="kilo-code"></a>Kilo Code | `kilocode` | OpenCode-compatible configuration, skills and MCP |
| <a id="cursor"></a>Cursor | `cursor` | Native subagents, rules, skills and MCP |
| <a id="vs-code-copilot"></a>VS Code Copilot | `vscode-copilot` | `runSubagent`, user instructions, skills and MCP |
| <a id="windsurf"></a>Windsurf | `windsurf` | Native skills, global rules and MCP |
| <a id="kimi-code"></a>Kimi Code | `kimi` | Native custom agents, skills and MCP |
| <a id="qwen-code"></a>Qwen Code | `qwen-code` | Native subagents, skills and MCP |
| <a id="kiro-ide"></a>Kiro IDE | `kiro-ide` | Native agents, steering, skills and MCP |
| <a id="openclaw"></a>OpenClaw | `openclaw` | Workspace instructions, skills and global MCP config |
| <a id="trae"></a>Trae | `trae-ide` | User rules, skills and MCP |
| <a id="github-copilot-cli"></a>GitHub Copilot CLI | `github-copilot-cli` | Standalone CLI assistant, user instructions, skills and MCP |
| <a id="hermes"></a>Hermes | `hermes` | Ephemeral `delegate_task` workers, skills and MCP |
| <a id="conductor"></a>Conductor | `conductor` | Workspace orchestrator that inherits Claude Code configuration; detection and catalog only — no managed writes |

## Agent guidance and ownership

Gentle AI installs or refreshes managed guidance, skills, and supported review agents for selected clients. Installing a single agent merges it into the recorded installed-agent selection; sync normally refreshes only that selection. `gentle-ai install --scope=workspace` places supported agent-scoped files in the project instead of the global agent configuration, while global-only settings remain global.

Delegated work stays focused: the parent supplies task context and exact relevant skill paths, then checks the outcome. A client without native delegation can perform smaller work inline; native availability does not grant permission for extra writes. Hermes workers require explicit mission context, tools and skills rather than assuming inheritance. Codex multi-agent execution depends on native tools and configuration. Review agents are separate from ordinary ODD implementation agents; RDD runs only under the user-owned switch and candidate consent when applicable.

## Client-specific details

- **Claude Code:** native Task subagents, skill-registry startup hook, and managed review/telemetry hooks. Review authority remains native, not a hook-generated approval.
- **Cursor:** installs `jd-judge-a`, `jd-judge-b`, and `jd-fix-agent` in `~/.cursor/agents/`. Judgment Day runs two independent judges and, after user-approved corrections, scoped re-judgment over the frozen ledger plus fix delta (maximum two fix rounds). These agents are independent of RDD; Cursor does not receive managed `review-*` agents. Run `gentle-ai sync --agent cursor` to refresh an existing installation.
- **Kilo Code:** uses an OpenCode-compatible adapter; do not assume OpenCode runtime-specific guarantees automatically apply to Kilo.
- **Kimi Code:** the system prompt hub includes its persona/output-style modules (`KIMI.md` for the legacy layout, `AGENTS.md` for the current layout); no Claude-style `settings.json` output-style mechanism is assumed. Config paths prefer the current kimi-code v0.11+ root `~/.kimi-code` when it exists as a directory and fall back to the legacy `~/.kimi` root; a plain file named `.kimi-code` is not treated as the current layout, and unexpected stat failures on the current root are surfaced instead of silently selecting the legacy root. Current-layout skills install to `~/.kimi-code/skills`; legacy installs keep the shared `~/.config/agents/skills` path. YAML agents (only discoverable by the legacy CLI via `--agent-file`) always install to the legacy `~/.kimi/agents` directory, so the current layout never receives agent files it cannot load.
- **OpenClaw:** reads the active workspace from its configuration and writes managed `AGENTS.md`/`SOUL.md` there. MCP entries remain in global OpenClaw configuration.
- **Hermes:** detected from its configuration directory; installation of the client itself is manual. Existing top-level configuration is preserved when MCP entries are merged.
- **GitHub Copilot CLI:** detected from the `copilot` binary on PATH and the `~/.copilot` (or `$COPILOT_HOME`) configuration directory. Gentle AI manages its instruction file (`copilot-instructions.md`), skills, and MCP configuration (`mcp-config.json`).
- **Conductor:** detected from the `~/.conductor` directory; installation of the desktop app itself is manual. Conductor workspaces inherit Claude Code configuration, so Gentle AI makes no Conductor-specific writes: it does not install skills, MCP servers, or system prompt files for Conductor — configure those through Claude Code instead.

Model assignment is client-specific and applies to supported generic and review roles, not a formal development-phase matrix. Use the TUI **Configure Models** screen to inspect available roles, including Judgment Day review roles. Strict TDD is an independently configured ODD mode, not inferred from the presence of tests. ODD Explorer, Worker, and Verify are worker classes, not installed agents: Codex receives their model and reasoning effort as a routing table for `spawn_agent`, and Claude Code receives their model and effort as a routing table for the Agent tool `model` and `effort` parameters (effort needs Claude Code 2.1.292 or later). General delegation applies only to roles without their own assignment. For example, with General delegation set to `opus`/`low`, unassigned `odd-verify` gets `opus`/`low`; `odd-explorer` set to `haiku`/`default` keeps `haiku` and omits `effort`. Also omit `effort` if the Agent tool doesn't offer it. Kiro does not offer ODD role models; previously saved values are kept but unused. Run `gentle-ai doctor` for read-only installation diagnostics and `gentle-ai sync --dry-run` to preview managed updates. Uninstall previews and backs up managed configuration; it must preserve unrelated user files. [Full CLI guidance](usage.md#cli-commands).
