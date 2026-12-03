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
- S8: Engram and CodeGraph guidance stay always-on and must be robust after the move: (a) each lands in its own rule file (`rules/lsh-engram.md`, `rules/lsh-codegraph.md`) with content byte-identical to what its marker block holds today; (b) slim/full engram protocol selection by engram version still applies; (c) the codegraph rule is written only when the codegraph community tool is selected, refreshed by the existing refresh path (`RefreshCodeGraphGuidanceIfConfigured` / `InjectCodeGraphGuidanceIfSelected`), and removed when deselected or uninstalled; (d) native agent bodies keep their injected codegraph section unchanged; (e) a second `lsh sync` is a no-op; (f) doctor/verify readiness checks that look for these blocks look in the new location.
- S9 (from L8): the `persona` residual block no longer lives in `CLAUDE.md` nor in any rule for Claude global scope: the managed output style already covers tone, response length, one question at a time, verification discipline and explaining why when the user is wrong. Sync migrates the existing `persona` block out of `CLAUDE.md`. The single directive the style does not carry, `- Never add "Co-Authored-By" or AI attribution to commits. Use conventional commits only.`, stays always-on in `rules/lsh-commits.md`. The output-style file install is unchanged; workspace scope and other agents keep the residual block (S7).

### Mapping

Sizes are approximate body bytes of the installed `~/.claude/CLAUDE.md` (heading lines excluded). Source marker: P=`persona`, E=`engram-protocol`, O=`orchestrator`, R=`agent-routing`, RA=`remote-authorization` (nested in R), C=`codegraph-guidance`. Destination: RULE = always-on file, SKILL = on-demand skill. J = judgment call (see Notes).

| Heading (CLAUDE.md line) | Source | Bytes | Destination | Reason |
|---|---|---|---|---|
| Rules, Expertise, Contextual Skill Loading, Persona Voice (2-33) | P (components/persona/inject.go) | 1,926 | DROPPED from CLAUDE.md (L8). Only the commit-attribution line stays, in RULE `lsh-commits.md` | Output style covers the rest; see the dropped-lines list in the Log (L10). Workspace scope keeps the residual block (S7). |
| Engram Persistent Memory (35) | E (assets/engram/protocol.md) | 2,594 | RULE `lsh-engram.md` (done in first unit) | Always-on memory discipline; slim/full by engram version (S8). |
| Agent Teams Lite header + Agent Teams Orchestrator (77-81) | O (assets/claude/orchestrator.md) | 94 | RULE `lsh-orchestrator.md` | Title lines. |
| Identity Contract | O | 178 | RULE `lsh-orchestrator.md` | Every request. |
| Core Role | O | 813 | RULE `lsh-orchestrator.md` | States the coordinator role on every request. |
| Authorized work continuity | O | 2,311 | RULE `lsh-orchestrator.md` | Applies to every turn. |
| Mental Model | O | 383 | RULE `lsh-orchestrator.md` | Every request. |
| ODD Is The Default Workflow | O | 303 | RULE `lsh-orchestrator.md` | Entry to the protocol, every request. |
| Lossless Blocking Prompts + lsh Provider Defect Handoff (122-134) | O | 3,727 | SKILL `lsh-blocking-prompts` | Only when a tool or sub-agent returns a blocking prompt. J2 resolved by parent: stays a SKILL; the rule keeps a one-line pointer. |
| Language Domain Contract | O | 914 | RULE `lsh-orchestrator.md` | Every artifact written or delegated. |
| Delegation Rules | O | 1,930 | RULE `lsh-orchestrator.md` | Who acts, decided every request; its "On demand: read module X" lines become skill pointers. |
| Delegation Triggers (orchestrator, 164) | O | 1,923 | RULE `lsh-orchestrator.md` | Routing boundaries used on every request. |
| Delegated Verification Gate (MANDATORY) | O | 3,834 | RULE `lsh-orchestrator.md` | Runs after every delegated write. J3 resolved by parent: stays always-on in the orchestrator rule. |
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
| CodeGraph | C (communitytool/codegraph_guidance.go) | 4,281 | RULE `lsh-codegraph.md` (done in first unit) | L7: stays always-on, written only when the codegraph tool is selected (S8). |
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

Rule files (always-on): `lsh-commits.md` 0.1 KB (persona dropped, L8), `lsh-engram.md` 2.6 KB, `lsh-codegraph.md` 4.3 KB, `lsh-orchestrator.md` ~16 KB (14.6 KB moved text + pointers), `lsh-odd.md` ~14.8 KB, `lsh-safety.md` 1.3 KB. Total about 36.7 KB always-on versus 83.3 KB today (about -56%), plus the skill name/description list (10 skills, about 3 KB/turn). CLAUDE.md itself drops to the user-authored remainder (0 today).

Notes:
- Rules without `paths:` do not save tokens by themselves; the saving comes only from the skills (about 60 KB moved on demand). A rules file loses nothing on compaction; skill bodies are re-injected at most 5,000 tokens each.
- Custom subagents load CLAUDE.md and rules unless `omitClaudeMd: true`, so the always-on bytes are paid by every subagent too; making the agents lean is a separate later phase.
- The ODD "Organic Driven Development" section (14 KB) is split by bullet; if any bullet is referenced by the 7-step protocol, the protocol text is not changed, only the pointer line added.

### Open questions (resolved by the parent, 2026-12-02)

1. CodeGraph: always-on rule `lsh-codegraph.md` (L7). Lossless Blocking Prompts: skill `lsh-blocking-prompts` with a one-line pointer.
2. Delegated Verification Gate: stays always-on in `lsh-orchestrator.md`.
3. Persona: not in CLAUDE.md and not in a persona rule (L8). Only `lsh-commits.md` survives, lsh-owned.

## Tasks

- T0 [S1-S7] this feature document — route: lsh-work (writer trigger) — status: done — commit: pending (parent)
- T1 [S1, S8, S9] marker-block removal and migration: done for all five lsh marker blocks (persona, engram-protocol, codegraph-guidance in the first unit; orchestrator and agent-routing with nested remote-authorization in the second unit via `claude.RemovePromptSections` inside `commitClaudeGlobalFiles`), backup targets cover CLAUDE.md, idempotent second sync observed, user text outside markers kept. Risk: item 5 — route: lsh-work — status: done — commit: pending (parent)
- T2 [S2, S5, S7] rules installer: rules written through `claude.WriteRule` (first unit helpers), uninstall removes them (`uninstall/service.go`), workspace scope and other agents unchanged (monolithic delivery kept). Risk: item 5 — route: lsh-work — status: done — commit: pending (parent)
- T3 [S2] rule content: `lsh-orchestrator.md`, `lsh-odd.md`, `lsh-safety.md` built by `agentguidance.buildClaudeGlobalFiles` from the rendered text (moved unchanged; `TestClaudeGlobalDeliveryKeepsEveryRenderedLine` asserts no rendered line is lost). Risk: item 3 — route: lsh-work — status: done — commit: pending (parent)
- T4 [S3] skill content: nine skills (`lsh-review-lifecycle`, `lsh-review-stop-codes`, `lsh-verification`, `lsh-writer-handoff`, `lsh-skill-discovery`, `lsh-maintenance-workflows`, `lsh-blocking-prompts`, `lsh-odd-reference`, `lsh-odd-feature-tracking`), description starts with `Trigger:`, body budget enforced at build time and by test. `lsh-codegraph` skill not built: CodeGraph stays an always-on rule (L7). Risk: item 3 — route: lsh-work — status: done — commit: pending (parent)
- T5 [S3, S5] skill installation: generated content (review contract and model assignments are rendered), so it is written to `~/.claude/skills/<name>/SKILL.md` with `filemerge.WriteFileAtomic`, not through `skills.InjectDirectory` (embedded assets only); no new model/catalog IDs. Uninstall removes them. Risk: item 5 — route: lsh-work — status: done — commit: pending (parent)
- T6 [S4] retire module files: sync retires hash-owned `~/.claude/lsh/orchestrator/*.md` and the ledger (`planLegacyClaudeModuleRetirement`, malformed ledger refuses before any write); module install code moved to test helpers; budget test rewritten for rules plus skills; `orchestrator-module-baseline.json` unchanged (default monolith not touched). Risk: item 3 and 5 — route: lsh-work — status: done — commit: pending (parent)
- T7 [S1-S7] docs and sweep: `docs/rollback.md` and `docs/usage.md` updated; README.md line 38 and `internal/cli/install.go` help text still describe the old layout (outside the allowed surfaces of the second unit). `go vet`, `scripts/test.sh -count=1`, `scripts/deadcode-ratchet.sh`: see L13 — route: lsh-work — status: partial, see L13 — commit: pending (parent)
- T8 [S6] eval re-run of the full corpus against the new install and report versus `runs/baseline` — route: parent (spends real tokens) — status: pending — commit: n/a

## Log

- L1 (user, original request, 2026-12-02): "Y de primeras quiero atacar eso investigar a fondo sobre el claude.md global y las ~/.claude/rules investiga"
- L2 (user, 2026-12-02): "Vamos conso primero separar el claude.md en skills y rules, esa sera nuestra primera fase"
- L3 (evidence, Claude Code docs: code.claude.com/docs/en/memory, /skills, /context-window): `~/.claude/rules/*.md` without `paths:` load at launch like CLAUDE.md (no token saving, but separate lsh-owned files); `paths:` is the only rule frontmatter field; path-scoped rules load on Read/Write/Edit of matching files and are lost on compaction. Skills: only name and description are listed every turn (description plus when_to_use truncated at 1,536 chars), the body loads on invoke and is re-injected after compaction capped at 5,000 tokens per skill and 25,000 total (keeping the start). `@` imports do not save tokens. Custom subagents load the full CLAUDE.md and rules hierarchy unless `omitClaudeMd: true`. Anthropic guidance: CLAUDE.md for facts needed every session; multi-step procedures in skills; guarantees in hooks; target under 200 lines.
- L4 (evidence, installed baseline): `~/.claude/CLAUDE.md` is 543 lines / 83,287 bytes. By size: Implementation Routing 29.7 KB, Agent Teams Orchestrator 18.7 KB, review lifecycle sections about 24.5 KB (Consent 6.5, Delivery 5.9, Atomic 4.6, Capture 2.5, Preferred driver 2.3, Entry 1.3, Lens 0.9), CodeGraph 4.3 KB, Engram 2.6 KB. Baseline eval (`eval/orchestration`, `runs/baseline`): 30/30 after the check fix, mean $0.597 and 338,759 tokens per task; the trivial read-only question costs 132k tokens.
- L5 (evidence, code map): marker sections `<!-- lsh:ID -->...<!-- /lsh:ID -->` are written by `filemerge.InjectMarkdownSection` (`internal/components/filemerge/section.go:96`): `persona` (`components/persona/inject.go`), `engram-protocol` (`components/engram/inject.go`, `protocol.go`; asset `internal/assets/engram/protocol.md`), `codegraph-guidance` (`components/communitytool/codegraph_guidance.go`, Go literal), `orchestrator` (`components/agentguidance/orchestrator.go:357`, asset `internal/assets/claude/orchestrator.md` with the review contract rendered in), `agent-routing` (`agentguidance/inject.go:116`, `routing.go:78-238`, `full_delegation.go`), `remote-authorization` nested in `agent-routing`. `ClaudeGlobalModules` (`agentguidance/inject.go:42-46`, on by default for global scope via `cli/run.go:1781-1795`) already moves fragments to `~/.claude/lsh/orchestrator/*.md` read on demand (5 files, about 14.4 KB: delegation, maintenance, skills, verification, writer). Nothing writes `~/.claude/rules` today. Skills are already installed under `~/.claude/skills` (for example `lsh-judgment`) via `internal/components/skills/inject.go`. Goldens pinning content: `agentguidance/testdata/routing-sha256.json`, `orchestrator-module-baseline.json`, `orchestrator_module_budget_test.go` hand table, `engram/testdata/protocol-*.md`, parity and ratchet tests.
- L6 (design, 2026-12-02): mapping computed from the installed file by heading; byte sizes exclude heading lines. Always-on estimate 36.7 KB versus 83.3 KB. Judgment calls J1-J7 are flagged in the Mapping table; three open questions are listed under Specs.
- L7 (user, 2026-12-02): "Solo aseguremos dejar robusto le tema de engram y codegraph"
- L8 (user, 2026-12-02): "La persona no debe ser parte del claude ya deberia cubrirlo el outputstyle"
- L9 (implementation, first unit): standalone marker blocks moved out of `~/.claude/CLAUDE.md` for Claude global scope only. `engram-protocol` -> `rules/lsh-engram.md`; `codegraph-guidance` -> `rules/lsh-codegraph.md`; `persona` -> removed, `rules/lsh-commits.md` keeps one line. Migration uses `claude.RemovePromptSections` (wraps `filemerge.InjectMarkdownSection(existing, id, "")`), files written with `filemerge.WriteFileAtomic` and declared as backup targets so the install/sync snapshot and rollback cover them. `remote-authorization` stays nested in `agent-routing` until the orchestrator unit.
- L10 (dropped persona lines, L8): `Response-length contract`, `Ask at most one question at a time`, `Do not present option menus`, `If unsure about length or detail`, `When asking a question, STOP and wait`: covered by the neutral output style. `Never agree with user claims without verification`, `If user is wrong, explain WHY`, `Always propose alternatives with tradeoffs`, `Verify technical claims before stating them`: verification discipline covered by the output style (parent-verified). `## Expertise` line: user decision L8, not behavior-critical. `## Contextual Skill Loading (MANDATORY)`: Claude Code does it natively. `## Persona Voice` pointer: redundant once the block is gone. Kept: the Co-Authored-By line (not in the style).
- L11 (verifier of af6f081fb, pinned in 0e58c0232): Probes from the verifier of af6f081fb pinned as regression tests (0e58c0232): RemoveRule/RemovePromptSections preserve user content and are idempotent; engram rule follows slim/full by version; codegraph rule survives select/deselect/reselect byte-identically; failed rule write leaves home files unchanged (rollback leaves empty dirs, observed, not pinned); complete uninstall leaves a user rule byte-identical. A4 fixed.
- L12 (implementation, second unit, orchestrator + agent-routing): Claude global scope only. `InjectRoutingWithOptions` with `ClaudeGlobalModules` now calls `buildClaudeGlobalFiles` (agentguidance/claude_global_delivery.go): the existing fragment split still carves the former module bodies (they fill skills), headings carve the other moved sections, bullets of the ODD reference section are routed by prefix (a new or reworded bullet fails the split). Rules: `lsh-orchestrator.md`, `lsh-odd.md`, `lsh-safety.md` (the remote-authorization marker block, same text agents carry). Moved sections keep their heading in the rule with one `On demand: when ..., invoke skill` pointer; "On demand: read <module file>" pointers were rewritten the same way. Deviation from the Mapping: the "After tooling/worktree incident" paragraph under Canonical Lightweight Workflows stays in the rule (the original design kept incident handling in the core). Decisions honored: Delegated Verification Gate and ODD protocol and Task Size stay always-on; Lossless Blocking Prompts is a skill. Sync order: rules and skills first, then CLAUDE.md blocks removed, then legacy modules and ledger retired. Readers of the old layout: `uninstall/service.go` changed (rules, skills); `cli/doctor_status.go` `doctorModulesLine` and `cli/install.go` help left unchanged (outside surface; the doctor line now reports "layout missing (no ledger)" after migration); `update/upgrade/executor.go` unchanged (its backup planner picks up the new paths from `RoutingPathsWithOptions`); review stop-hook and guard code read none of these texts.
- L13 (verification evidence, second unit): RED observed on the base tree (`TestClaudeGlobalDelivery*` fail on af6f081fb), GREEN after the change. `go vet ./...` clean; `scripts/deadcode-ratchet.sh`: no new unreachable functions; `scripts/test.sh -count=1`: all packages pass except `internal/app` `TestTuiSyncPreservesClaudeAssignments` and `TestTuiSyncClaudeModelConfigWritesSelectedAssignments`, which read `~/.claude/CLAUDE.md` (no longer created) in `internal/app/app_test.go` lines 750 and 806 (outside the surface, pending). Differential sync of a copy of the real home: CLAUDE.md 83,287 B (real file) / 74,483 B (base after sync) to 0 B; always-on 40,715 B (rules) plus nine skills on demand; second sync a no-op.
- L14 (implementation, readers of unit 2, 2026-12-02): `app_test.go` assignment tests now read `~/.claude/skills/lsh-writer-handoff/SKILL.md` (same assertions). `doctorModulesLine` reports `orchestrator layout: present|incomplete, N/3 rule(s), M/9 skill(s) installed` (or `missing (no lsh rules or skills)`) using `agentguidance.ClaudeGlobalRuleNames/SkillNames`, `claude.RulePath` and the adapter `SkillsDir`; tests updated plus one partial-layout test. `install.go` help and `README.md` describe the rules + skills layout; CLAUDE.md is left to the user.
