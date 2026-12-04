# Components, Skills & Presets

> [!NOTE]
> These docs track `main`, which may include unreleased changes. For the latest release, see the [v4.0.0 docs](https://github.com/Gentleman-Programming/gentle-ai/tree/v4.0.0/docs).

← [Back to README](../README.md)

---

## Components

| Component | ID | Description |
|-----------|-----|-------------|
| Engram™ | `engram` | Persistent cross-session memory via MCP — auto-detection of project name, full-text search, git sync, project consolidation. See [engram repo](https://github.com/Gentleman-Programming/engram) |
| Skills | `skills` | Curated coding skill library |
| Persona | `persona` | Managed neutral persona injection |
| Permissions | `permissions` | Security-first defaults and guardrails. Applied to Claude Code. Default sensitive-paths `ask` list (a human confirms each read or edit; the four `rm -rf` rules for `/` and `~` stay in `deny`): `~/.ssh/*`, `~/.ssh/**/*`, `**/*.pem`, `**/*.key`, `**/.env*`, `~/.credentials/*`, `~/.aws/credentials`, `~/.config/gh/hosts.yml`, `~/Library/Keychains/*`, `**/secrets/*`, `**/*.p12`, `**/*.pfx`. Also sets `permissions.defaultMode` to `auto` in `~/.claude/settings.json` (a classifier model reviews actions before they run; Claude Code ignores `auto` in project settings, so only the user file is written). A sync replaces only a missing `defaultMode` or the `bypassPermissions` that earlier releases installed; a mode you set by hand is kept. |

ODD (Organic Driven Development) is shared routing guidance, not a separate component to install. It is the only implementation workflow for direct and delegated work. See [ODD and recovery](usage.md#organic-driven-development-odd).

> **Since v4.0.0:** the SDD (Spec-Driven Development) component and its `sdd-*` skills are retired in favor of ODD. A legacy `sdd` selection persisted in state is still read, but install and sync no longer write its assets. Files earlier releases installed for SDD are not touched; remove them yourself if any remain.

## Claude Code permission customization

For Claude Code, the `permissions` component seeds `permissions.deny` (the four
`Bash(rm -rf ...)` rules) and `permissions.ask` (the 20 sensitive `Read(...)` and
`Edit(...)` rules, so a human confirms each one) only when those keys are absent.
Later installs or permission-enabled syncs preserve an existing list, including
its order and an explicit empty list (`[]`), without appending managed defaults.
Other permission settings retain their existing merge behavior.

Earlier releases listed the sensitive `Read(...)` and `Edit(...)` rules in
`permissions.deny`. Only when `deny` still holds all 20 of those default rules
(after stale cwd-relative rules are anchored), a sync moves them to the end of
`permissions.ask` (skipping one already there) and leaves every other `deny` entry
where it is. A `deny` list missing any of them is treated as yours and is not
touched, so a default rule you deliberately keep in `deny` stays there. If `ask` is
absent it is seeded with the defaults; if it exists, defaults you removed are not
added back. The migration is idempotent.

Edit `~/.claude/settings.json` to customize either list. Remove the `deny` or
`ask` key and rerun `lsh install --agent claude-code --component permissions` to
restore its current default list. An empty list disables those default
guardrails; it does not request a reset.

The default `.env.*` rules are unchanged (they now ask) and still match `.env.schema` and
`.env.example`. Existing default lists are not automatically narrowed. Preserving
custom rules does not establish that files named as schemas or examples are
secret-free.

## Explicit install modifiers

Explicit `--skill` / `--skills` options require the `skills` component in the
resolved install plan.
An orphaned modifier is rejected before self-update or any install files or state
are written, including with `--dry-run`. The validated plan is reused for execution.
The diagnostic names `lsh install` as the continuation. Rerun it with the
required `--component` added to your existing component list, or remove the
modifier. Keep your other agents and flags unchanged; components are not added
automatically.

```bash
lsh install --agent claude-code --component skills --skill go-testing --dry-run
```

Implicit defaults do not require additional components. `--persona`, `--preset`
and `--sdd-mode` are retired and not accepted by install.

**Compatibility change:** commands that previously succeeded while silently
ignoring an explicit modifier now fail with a diagnostic and a nonzero exit code.

## Retired Context7

The Context7 component (`context7`) is retired. `lsh install --component context7` is rejected like any unknown component. A `~/.lsh/state.json` written by an older release may still list `context7`; the next `lsh sync` or `lsh install` then removes `mcpServers.context7` from `~/.claude.json` once, only when the entry is exactly one leash shipped (the unpinned `npx -y @upstash/context7-mcp` launcher or the `2.2.5` pinned one; key order and whitespace do not matter), and drops `context7` from the state. Every other key in `~/.claude.json` is kept, and an entry you edited (other command, arguments, environment, URL or headers) stays untouched. The pre-change snapshot makes the removal restorable, and `sync --dry-run` / `install --dry-run` list it as the `cleanup:retired:context7` step. For library docs, Claude Code's own WebSearch and WebFetch replace it.

## Primary remote-authorization guidance

Always-installed agent guidance includes a canonical remote-operation boundary, independent of the optional persona and permissions components. Local-development access does not authorize remote execution, transfer, or discovery/reuse of ambient SSH agents, ControlMaster sockets, credentials, or sessions. Ask for explicit destination, operation, and credential/session authorization; authorized work remains allowed within stricter user/runtime restrictions.

This first delivery covers the primary instruction carrier, not every executor role or named profile. The behavioral section provides no sandbox or fresh-human-per-execution guarantee. See [sync update instructions and limitations](usage.md#sync).

## Retired GGA

The GGA component (`gga`) is retired. `lsh install --component gga` is rejected like any unknown component. A `~/.lsh/state.json` written by an older release may still list `gga`; the next `lsh sync` or `lsh install` then removes the files leash managed for it once (`~/.config/gga/config`, `~/.config/gga/AGENTS.md`, `~/.local/share/gga/lib/pr_mode.sh`, plus those directories when they end up empty) and drops `gga` from the state. The pre-change snapshot makes that removal restorable, and `sync --dry-run` / `install --dry-run` list it as the `cleanup:retired:gga` step. The `gga` binary and anything else you keep in those directories are left alone.

---

## Community Tools

CodeGraph is part of every install (`install` and the TUI's Start installation) and `sync` keeps it current. There is no separate menu for community tools.

| Tool | Behavior | Removal |
|---|---|---|
| CodeGraph | Installs its CLI and configures supported agent MCP/guidance integration. | Use CodeGraph’s upstream lifecycle commands. |

---

## Skills

### Included Skills (installed by lsh)

Skill files organized by category, embedded in the binary and injected into your agent's configuration:

#### Review

| Skill | ID | Description |
|-------|-----|-------------|
| Judgment Day | `lsh-judgment` | Parallel adversarial review — two independent judges review the same target |

#### Foundation

| Skill | ID | Description |
|-------|-----|-------------|
| Go Testing | `go-testing` | Go testing patterns including Bubbletea TUI testing |
| Skill Creator | `skill-creator` | Create new AI agent skills following the Agent Skills spec |
| Skill Improver | `skill-improver` | Audit and improve existing skills against the repository style guide |
| Skill Registry | `skill-registry` | Build an index of installed skills with triggers, scopes, and exact `SKILL.md` paths |
| Chained PR | `chained-pr` | Plan and create reviewable stacked/chained pull requests |
| Cognitive Doc Design | `cognitive-doc-design` | Write docs that reduce review and onboarding cognitive load |
| TUI Design | `tui-design` | Design and critique terminal UIs with a visual verification loop |
| Work Unit Commits | `work-unit-commits` | Split implementation into reviewable work units |
| Debugging | `lsh-debugging` | Find the root cause before fixing, one hypothesis at a time, with a debug log that survives `/clear` |
| Diagnose | `lsh-diagnose` | Read-only diagnosis of a Claude Code session transcript: where the context went, which tools got stuck, which error repeated |
| Review Defect Workflow | `lsh-review-defect-workflow` | Guide receipt-driven defect work with truthful evidence and authority boundaries |

Of these, `go-testing`, `skill-creator`, `skill-improver`, `skill-registry`, `chained-pr`, `cognitive-doc-design`, `tui-design`, `work-unit-commits`, `lsh-debugging` and `lsh-diagnose` are installed by default. `lsh-review-defect-workflow` is an opt-in workflow skill: it remains selectable with an explicit `--skills <id>`, but the default selection does not install it.

### Coding Skills (separate repository)

For framework-specific skills (React 19, Angular, TypeScript, Tailwind 4, Zod 4, Playwright, etc.), see [Gentleman-Programming/Gentleman-Skills](https://github.com/Gentleman-Programming/Gentleman-Skills). These are maintained by the community and installed separately by cloning the repo and copying skills to your agent's skills directory.

---

## Presets

Every install uses one setup, recorded as preset `full-gentleman` (Dev Stack + Permissions): Engram, Skills, Permissions and the neutral Persona, all default skills, and the CodeGraph community tool. `--component` and `--skill` narrow it from the CLI. State files that recorded the retired `gentleman` or `custom` persona are read as neutral.
