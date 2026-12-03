# claude-md-split

Objective: phase 1 of shrinking the always-loaded Claude Code context: mechanically split the lsh-managed content of `~/.claude/CLAUDE.md` (83 KB) into lsh-owned `~/.claude/rules/lsh-*.md` files (always-on) and lsh-installed skills (on demand). Text is moved, not rewritten or shortened; rewriting is a later phase.
Branch: `feat/claude-md-split` (based on `feat/orchestration-eval`). Delivery: `single-pr`. Test runner: `go test ./...` and `scripts/test.sh -count=1`; behavior check with `eval/orchestration` (spends real tokens, run by the parent).

## Specs

- S1: lsh-managed guidance leaves `~/.claude/CLAUDE.md`; CLAUDE.md keeps only user-authored content outside lsh markers. Existing installs migrate on `lsh sync`: lsh marker blocks (`persona`, `engram-protocol`, `orchestrator`, `agent-routing` with its nested `remote-authorization`, `codegraph-guidance`) are removed from CLAUDE.md (with backup and rollback like other managed writes) and `lsh sync` stays idempotent (a second run is a no-op).
- S2: always-on invariants go to lsh-owned files `~/.claude/rules/lsh-*.md`, with no `paths:` frontmatter, so they load at launch like CLAUDE.md.
- S3: procedures needed only sometimes go to lsh-installed skills (`~/.claude/skills/lsh-*/SKILL.md`; reuse the path and installer leash already uses for skills such as `lsh-judgment`), each body at most 5,000 tokens (about 20 KB) with the critical part first, and a description that says when to invoke it. The rules keep a one-line pointer per skill.
- S4: the existing on-demand module files (`~/.claude/lsh/orchestrator/*.md` and `.lsh-orchestrator-module-ownership.json`) are replaced by skills or rules and retired on sync.
- S5: uninstall removes the new rules files and skills.
- S6: `eval/orchestration` re-run versus `runs/baseline`: expectations not worse than 30/30; report the token and cost delta (baseline mean $0.597 and 338,759 tokens per task).
- S7: Claude-global scope only; other agents and workspace scope are unchanged.

### Mapping

Sizes are approximate body bytes of the installed `~/.claude/CLAUDE.md` (heading lines excluded). Source marker: P=`persona`, E=`engram-protocol`, O=`orchestrator`, R=`agent-routing`, RA=`remote-authorization` (nested in R), C=`codegraph-guidance`. Destination: RULE = always-on file, SKILL = on-demand skill. J = judgment call (see Notes).

| Heading (CLAUDE.md line) | Source | Bytes | Destination | Reason |
|---|---|---|---|---|
| Rules, Expertise, Contextual Skill Loading, Persona Voice (2-33) | P (components/persona/inject.go) | 1,926 | RULE `lsh-persona.md` | Applies to every response. J1: these are the user's own preferences injected by the persona block; they could stay in user CLAUDE.md instead. |
| Engram Persistent Memory (35) | E (assets/engram/protocol.md) | 2,594 | RULE `lsh-engram.md` | Always-on memory discipline. |
| Agent Teams Lite header + Agent Teams Orchestrator (77-81) | O (assets/claude/orchestrator.md) | 94 | RULE `lsh-orchestrator.md` | Title lines. |
| Identity Contract | O | 178 | RULE `lsh-orchestrator.md` | Every request. |
| Core Role | O | 813 | RULE `lsh-orchestrator.md` | States the coordinator role on every request. |
| Authorized work continuity | O | 2,311 | RULE `lsh-orchestrator.md` | Applies to every turn. |
| Mental Model | O | 383 | RULE `lsh-orchestrator.md` | Every request. |
| ODD Is The Default Workflow | O | 303 | RULE `lsh-orchestrator.md` | Entry to the protocol, every request. |
| Lossless Blocking Prompts + lsh Provider Defect Handoff (122-134) | O | 3,727 | SKILL `lsh-blocking-prompts` | Only when a tool or sub-agent returns a blocking prompt. J2: it is a MANDATORY contract; risk of not being invoked. Rule keeps a one-line pointer. |
| Language Domain Contract | O | 914 | RULE `lsh-orchestrator.md` | Every artifact written or delegated. |
| Delegation Rules | O | 1,930 | RULE `lsh-orchestrator.md` | Who acts, decided every request; its "On demand: read module X" lines become skill pointers. |
| Delegation Triggers (orchestrator, 164) | O | 1,923 | RULE `lsh-orchestrator.md` | Routing boundaries used on every request. |
| Delegated Verification Gate (MANDATORY) | O | 3,834 | RULE `lsh-orchestrator.md` | Runs after every delegated write. J3: long; could be a skill with a rule pointer. |
| Native Checking Contract | O | 1,976 | SKILL `lsh-verification` | Only when review or verification applies. |
| Review Execution Contract + Native Compact Review Orchestration (201-208) | O (+ review contract rendered in) | 421 | SKILL `lsh-review-lifecycle` | Review only. |
| Entry rule | O (review) | 1,268 | SKILL `lsh-review-lifecycle` | Review only; the Gate rule keeps the `review assess` step. |
| Preferred driver: `lsh review run` | O (review) | 2,219 | SKILL `lsh-review-lifecycle` | Review only. |
| Lens selection | O (review) | 920 | SKILL `lsh-review-lifecycle` | Review only. |
| Atomic lifecycle + Cross-repository lifecycle root | O (review) | 4,521 | SKILL `lsh-review-lifecycle` | Review only. |
| Capture and correction | O (review) | 2,431 | SKILL `lsh-review-lifecycle` | Review only. |
| Consent and immutable inspection + Authority-First Terminal Procedure | O (review) | 2,281 | SKILL `lsh-review-lifecycle` | Review only; consent envelope must be loaded before START. |
| Continue after a stop reason code (stop reason table) | O (review) | 4,148 | SKILL `lsh-review-stop-codes` | Reference table used only after a `stop`; keeps lifecycle under the cap. J4: separate skill is for size and load-on-need. |
| Delivery follows ordinary repository policy | O (review) | 752 | SKILL `lsh-review-lifecycle` | Review only. |
| Concurrent Reviewer Group | O (review) | 977 | SKILL `lsh-review-lifecycle` | Review only. |
| Cost and Context Balance | O | 456 | RULE `lsh-orchestrator.md` | Every request. |
| Work Routing Ladder | O | 628 | RULE `lsh-orchestrator.md` | Every request. |
| Canonical Lightweight Workflows (pointer stub) | O | 431 | SKILL `lsh-maintenance-workflows` | Bugfix, conflict cleanup; replaces module `orchestrator-delegation.md` (683 B). |
| Allowed edit surfaces (pointer stub) | O | 223 | SKILL `lsh-writer-handoff` | Replaces module `orchestrator-writer.md` (4.9 KB); rule keeps pointer. J5: "MANDATORY" heading, but the detail is only needed when launching a writer. |
| Delivery strategy (pointer) | O | 145 | RULE `lsh-orchestrator.md` | Points to ODD detail. |
| Verifier recovery + Parallel review protocol (pointer stubs) | O | 502 | SKILL `lsh-verification` | Replaces module `orchestrator-verification.md` (4.5 KB). |
| Worker-prohibited maintenance (pointer stub) | O | 238 | SKILL `lsh-maintenance-workflows` | Replaces module `orchestrator-maintenance.md` (927 B). |
| Intent-Driven Skill Discovery + Skill Registry Protocol (pointer stubs) | O | 448 | SKILL `lsh-skill-discovery` | Replaces module `orchestrator-skills.md` (3.4 KB). |
| Safety | O | 674 | RULE `lsh-orchestrator.md` | Every request. |
| Implementation Routing (intro) | R (agentguidance/routing.go) | 256 | RULE `lsh-odd.md` | Header. |
| ODD protocol (MANDATORY, 7 steps) | R | 6,392 | RULE `lsh-odd.md` | Stated as applying on every request. |
| Task Size | R | 3,346 | RULE `lsh-odd.md` | Classification step 4, every request. |
| Delegation Triggers (routing, 439) | R | 3,668 | RULE `lsh-odd.md` | Trigger conditions used on every request. |
| Organic Driven Development, bullets on research, assumption challenge, test-first policy, per-commit review assessment | R | ~8,000 | SKILL `lsh-odd-reference` | Reference detail, used when implementing or researching. J6: bullet-level split of one 14 KB section; no text change. |
| Organic Driven Development, bullets on feature document, mirror, resume, accepted changes, delivery strategy, work-unit commits | R | ~6,000 | SKILL `lsh-odd-feature-tracking` | Only for large authorized work; protocol step 5 keeps a pointer. |
| Receipt-driven development is user-owned | R | 1,166 | RULE `lsh-odd.md` | Short guard that prohibits toggling the switch automatically. |
| Claude ODD worker assignments | R | 540 | SKILL `lsh-writer-handoff` | Needed only when launching a worker; installed agents set model and effort in frontmatter. |
| Remote operation authorization | RA nested in R | 1,334 | RULE `lsh-safety.md` | Safety invariant, every request. Same text is injected in agents; marker preserved in the rule so agents keep parity tests. |
| CodeGraph | C (communitytool/codegraph_guidance.go) | 4,281 | SKILL `lsh-codegraph` | Only for structural or codebase questions. J7: it is stated as a hard ordering rule; if the eval regresses, move a 2-line version to `lsh-safety.md`. |
| (new) one-line skill pointers | generated | ~1,500 | RULE `lsh-orchestrator.md` | One line per skill (9 skills). |
| (user content outside markers) | user | 0 | stays `CLAUDE.md` | Nothing user-authored today; file may end up empty. |

Skills (body sizes, all under the 20 KB cap):

| Skill | Content | Approx size |
|---|---|---|
| `lsh-review-lifecycle` | review lifecycle sections | 15.8 KB |
| `lsh-review-stop-codes` | stop reason table | 4.1 KB |
| `lsh-verification` | Native Checking Contract + former module `orchestrator-verification.md` | 6.5 KB |
| `lsh-writer-handoff` | former module `orchestrator-writer.md` + worker assignments + edit surfaces | 5.7 KB |
| `lsh-skill-discovery` | former module `orchestrator-skills.md` + stubs | 3.9 KB |
| `lsh-maintenance-workflows` | former modules `orchestrator-delegation.md` and `orchestrator-maintenance.md` + stubs | 2.3 KB |
| `lsh-blocking-prompts` | Lossless Blocking Prompts + Provider Defect Handoff | 3.7 KB |
| `lsh-odd-reference` | research, test-first, review-per-commit bullets | ~8 KB |
| `lsh-odd-feature-tracking` | feature document, mirror, resume, delivery bullets | ~6 KB |
| `lsh-codegraph` | CodeGraph guidance | 4.3 KB |

Rule files (always-on): `lsh-persona.md` 1.9 KB, `lsh-engram.md` 2.6 KB, `lsh-orchestrator.md` ~16 KB (14.6 KB moved text + pointers), `lsh-odd.md` ~14.8 KB, `lsh-safety.md` 1.3 KB. Total about 36.7 KB always-on versus 83.3 KB today (about -56%), plus the skill name/description list (10 skills, about 3 KB/turn). CLAUDE.md itself drops to the user-authored remainder (0 today).

Notes:
- Rules without `paths:` do not save tokens by themselves; the saving comes only from the skills (about 60 KB moved on demand). A rules file loses nothing on compaction; skill bodies are re-injected at most 5,000 tokens each.
- Custom subagents load CLAUDE.md and rules unless `omitClaudeMd: true`, so the always-on bytes are paid by every subagent too; making the agents lean is a separate later phase.
- The ODD "Organic Driven Development" section (14 KB) is split by bullet; if any bullet is referenced by the 7-step protocol, the protocol text is not changed, only the pointer line added.

### Open questions

1. Keep CodeGraph (4.3 KB) and Lossless Blocking Prompts (3.7 KB) as skills with a one-line pointer (smaller context, risk that the model does not invoke them), or keep them always-on in the rules (about 8 KB more, no behavioral risk)?
2. Keep the Delegated Verification Gate (3.8 KB) always-on, as mapped, or move it to a skill?
3. Should the persona block (your own preferences: no Co-Authored-By, response length, one question at a time) stay in your user-owned `~/.claude/CLAUDE.md` outside lsh markers, or move into `rules/lsh-persona.md` and be lsh-owned?

## Tasks

- T0 [S1-S7] this feature document — route: lsh-work (writer trigger) — status: done — commit: pending (parent)
- T1 [S1] marker-block removal and migration: `lsh sync` strips the five lsh marker blocks from `~/.claude/CLAUDE.md` through the existing filemerge/mutationjournal/backup path, stops injecting them, idempotent second run, user content outside markers untouched. Tests: migration on a fixture CLAUDE.md, rollback, idempotency. Risk: item 5 (installer writes and removes content in user config), own commit — route: lsh-work — status: pending — commit: n/a
- T2 [S2, S5, S7] rules installer: new component writing `~/.claude/rules/lsh-*.md` (Claude-global only, reusing filemerge writer and journal), ownership marker per file, uninstall removes them. Tests: write, idempotent sync, uninstall, other agents and workspace scope unchanged. Risk: item 5, own commit — route: lsh-work — status: pending — commit: n/a
- T3 [S2] rule content: embed `lsh-persona`, `lsh-engram`, `lsh-orchestrator`, `lsh-odd`, `lsh-safety` assets by moving existing text unchanged from their source files (persona inject, engram protocol, orchestrator.md, routing.go, remote-authorization); regenerate goldens. Test asserts byte-equality of moved text. Risk: item 3 (mirrored prompts), own commit — route: lsh-work — status: pending — commit: n/a
- T4 [S3] skill content: embed the review, verification, writer, discovery, maintenance, blocking-prompts, odd-reference, odd-feature-tracking and codegraph skill bodies (moved text, critical part first, description with invocation condition); budget test asserts every body at most 20 KB and starts with its critical part. Risk: item 3, own commit — route: lsh-work — status: pending — commit: n/a
- T5 [S3, S5] skill installation: register the new `lsh-*` skill IDs in model/catalog/assets, install to `~/.claude/skills` via `skills.InjectDirectory`, uninstall removes them, rule pointers resolve to installed skills. Risk: item 5 — route: lsh-work — status: pending — commit: n/a
- T6 [S4] retire module files: sync removes `~/.claude/lsh/orchestrator/*.md` and its ownership manifest after the replacements exist; drop `ClaudeGlobalModules` rendering and update `orchestrator_module_budget_test.go`, `orchestrator-module-baseline.json` and `routing-sha256.json`. Risk: item 3 and 5, own commit — route: lsh-work — status: pending — commit: n/a
- T7 [S1-S7] docs and sweep: update README/docs describing the new layout; `go vet`, `scripts/test.sh -count=1`, `scripts/deadcode-ratchet.sh` — route: lsh-work — status: pending — commit: n/a
- T8 [S6] eval re-run of the full corpus against the new install and report versus `runs/baseline` — route: parent (spends real tokens) — status: pending — commit: n/a

## Log

- L1 (user, original request, 2026-12-02): "Y de primeras quiero atacar eso investigar a fondo sobre el claude.md global y las ~/.claude/rules investiga"
- L2 (user, 2026-12-02): "Vamos conso primero separar el claude.md en skills y rules, esa sera nuestra primera fase"
- L3 (evidence, Claude Code docs: code.claude.com/docs/en/memory, /skills, /context-window): `~/.claude/rules/*.md` without `paths:` load at launch like CLAUDE.md (no token saving, but separate lsh-owned files); `paths:` is the only rule frontmatter field; path-scoped rules load on Read/Write/Edit of matching files and are lost on compaction. Skills: only name and description are listed every turn (description plus when_to_use truncated at 1,536 chars), the body loads on invoke and is re-injected after compaction capped at 5,000 tokens per skill and 25,000 total (keeping the start). `@` imports do not save tokens. Custom subagents load the full CLAUDE.md and rules hierarchy unless `omitClaudeMd: true`. Anthropic guidance: CLAUDE.md for facts needed every session; multi-step procedures in skills; guarantees in hooks; target under 200 lines.
- L4 (evidence, installed baseline): `~/.claude/CLAUDE.md` is 543 lines / 83,287 bytes. By size: Implementation Routing 29.7 KB, Agent Teams Orchestrator 18.7 KB, review lifecycle sections about 24.5 KB (Consent 6.5, Delivery 5.9, Atomic 4.6, Capture 2.5, Preferred driver 2.3, Entry 1.3, Lens 0.9), CodeGraph 4.3 KB, Engram 2.6 KB. Baseline eval (`eval/orchestration`, `runs/baseline`): 30/30 after the check fix, mean $0.597 and 338,759 tokens per task; the trivial read-only question costs 132k tokens.
- L5 (evidence, code map): marker sections `<!-- lsh:ID -->...<!-- /lsh:ID -->` are written by `filemerge.InjectMarkdownSection` (`internal/components/filemerge/section.go:96`): `persona` (`components/persona/inject.go`), `engram-protocol` (`components/engram/inject.go`, `protocol.go`; asset `internal/assets/engram/protocol.md`), `codegraph-guidance` (`components/communitytool/codegraph_guidance.go`, Go literal), `orchestrator` (`components/agentguidance/orchestrator.go:357`, asset `internal/assets/claude/orchestrator.md` with the review contract rendered in), `agent-routing` (`agentguidance/inject.go:116`, `routing.go:78-238`, `full_delegation.go`), `remote-authorization` nested in `agent-routing`. `ClaudeGlobalModules` (`agentguidance/inject.go:42-46`, on by default for global scope via `cli/run.go:1781-1795`) already moves fragments to `~/.claude/lsh/orchestrator/*.md` read on demand (5 files, about 14.4 KB: delegation, maintenance, skills, verification, writer). Nothing writes `~/.claude/rules` today. Skills are already installed under `~/.claude/skills` (for example `lsh-judgment`) via `internal/components/skills/inject.go`. Goldens pinning content: `agentguidance/testdata/routing-sha256.json`, `orchestrator-module-baseline.json`, `orchestrator_module_budget_test.go` hand table, `engram/testdata/protocol-*.md`, parity and ratchet tests.
- L6 (design, 2026-12-02): mapping computed from the installed file by heading; byte sizes exclude heading lines. Always-on estimate 36.7 KB versus 83.3 KB. Judgment calls J1-J7 are flagged in the Mapping table; three open questions are listed under Specs.
