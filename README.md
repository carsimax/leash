# leash

`lsh` keeps one macOS Claude Code setup (`~/.claude`) in a known, reproducible state. It installs and syncs:

- **Guidance:** the ODD workflow for everyday work and the review contract for high-risk changes.
- **Skills and agents:** curated skills plus the reviewer and judge agents.
- **Memory and tools:** Engram persistent memory and CodeGraph.
- **Claude settings:** permissions and hooks.

It never installs Claude Code itself. It configures the one you already have, and it snapshots every file before writing to it.

## Install

```bash
# Needs Go 1.25.10+ and macOS
git clone https://github.com/carsimax/leash.git && cd leash
go install ./cmd/lsh        # builds lsh into $(go env GOPATH)/bin
lsh                         # interactive setup
lsh doctor                  # read-only health check
```

To update, run `git pull && go install ./cmd/lsh && lsh sync`. `lsh` has no releases and no self-update.

## How sync works

```mermaid
flowchart LR
    A[lsh install / sync / TUI] --> B[Detect Claude Code<br/>and normalize flags]
    B --> C[Planner<br/>components + order]
    C --> D[Pipeline]
    D --> E[(Backup snapshot)]
    D --> F[Write managed blocks<br/>marker-based merge]
    F --> G{Step failed?}
    G -- yes --> H[Roll back from snapshot]
    G -- no --> I[Verify readiness]
```

For Claude Code, lsh guidance installs as `~/.claude/rules/lsh-*.md` (always loaded) plus `~/.claude/skills/lsh-*/` (loaded on demand); `CLAUDE.md` is left to you. Other managed content lives between `<!-- lsh:ID -->` markers, so your own text in `settings.json` and other prompt files is never overwritten. `lsh sync` is idempotent: when everything is current, it changes nothing.

## How Claude works with the installed guidance (ODD)

```mermaid
flowchart TD
    R[Request] --> A{Change authorized?}
    A -- no --> RO[Read-only answer]
    A -- yes --> X[Explore just enough]
    X --> S{Small task?<br/>understood, contained,<br/>resumable from the diff}
    S -- yes --> IN[Work inline<br/>RED → GREEN → suite]
    S -- no --> DOC[lsh/tasks/FEATURE.md<br/>+ Engram mirror]
    DOC --> T[Task by task,<br/>work-unit commits]
    IN --> C[Close with Risk line]
    T --> C
```

A task gets a subagent only for a named reason (mapping, parallel units, or verification of a high-risk change), never for its size alone.

## How review works

```mermaid
sequenceDiagram
    participant C as Claude
    participant L as lsh review
    participant U as You
    C->>L: assess (risk of the commit)
    L-->>C: review_due?
    alt high risk or asked
        C->>L: status --next-transition
        L-->>U: consent for this candidate
        U-->>L: granted / declined
        L->>L: freeze candidate, run lenses<br/>(risk, resilience, readability, reliability)
        L-->>C: approved or one bounded correction
        C->>L: acknowledge (burns the authority)
    else low or medium risk
        L-->>C: continue under normal policy
    end
```

Turn reviews off or on with `lsh review mode disable|enable`. Turning them off never blocks delivery.

## Commands

| Command | What it does |
| :--- | :--- |
| `lsh` | Interactive setup (TUI) |
| `lsh install` / `lsh sync` | Configure, or refresh managed assets to this version |
| `lsh doctor` | Read-only health check |
| `lsh review …` | Review lifecycle (`assess`, `status`, `start`, `mode`) |
| `lsh codegraph init --cwd <repo>` | Index a project for CodeGraph |
| `lsh skill-registry refresh` | Write the skill index to `.atl/` on demand (hooks no longer do) |
| `lsh update` / `lsh upgrade` | Check or upgrade Engram |
| `lsh restore` | Restore a config backup |
| `lsh uninstall` | Remove the managed files |

State lives in `~/.lsh` (`state.json`, backups). Set `LSH_HOME` to move it.

## Documentation

| Page | Topic |
| :--- | :--- |
| [Intended usage](docs/intended-usage.md) | The mental model |
| [Quickstart](docs/quickstart.md) · [Usage](docs/usage.md) | Every command and flag |
| [Routing](docs/trigger-rules.md) | When work is delegated |
| [Review](docs/review-integration.md) | The review contract and lifecycle |
| [Engram](docs/engram.md) · [Components](docs/components.md) | Memory, skills, persona |
| [Rollback](docs/rollback.md) | Restoring a snapshot |
| [Codebase guide](docs/CODEBASE-GUIDE.md) | Working on lsh itself |

## License

MIT. See [LICENSE](LICENSE), which carries the upstream notice and the lsh copyright line. The rewritten prompt assets under `internal/assets` are MIT under their own notice in [internal/assets/LICENSE](internal/assets/LICENSE).
