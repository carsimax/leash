# Orchestrator prompt unit: rewrite plan

Owner decisions (2026-12-05): full redesign; full eval budget (about 440 sessions); a PostToolUse assessment fact
after a writer returns, as its own unit after the A/B; workspace scope stays a single concatenated block.

Inputs: `docs/specs/prompts/go-embedded/`, `docs/specs/prompts/core/orchestrator.md`,
`docs/specs/prompts/core/lsh-orchestrator-sections.md`, `docs/research/prompt-authoring-guide.md`.

## 1. Text architecture

The installed set does not change: three rules and nine generated skills, same names and paths.

| File | Owns (always loaded) | Ceiling |
|---|---|---|
| `lsh-orchestrator.md` | Who acts and when to stop: the delegation mode as fact, reason and "a hook enforces it"; what stays in the parent; writer launch essentials (named agents, no `model`/`effort` parameters, a literal `## Allowed edit surfaces` example, the `Spec:` form or the verbatim request); explorer and verifier thresholds with their cost; the after-writer step (assess command, when a verifier runs, when review runs; the verifier handoff gives the path of `_shared/verify-method.md`); narrow approvals list; end-of-turn and continuity; three-line language contract; one compact skill index, one line per skill | 700 words, 80 lines |
| `lsh-odd.md` | How a request proceeds: seven steps at one line each; the small/large test; six-item risk table with exclusions; the Risk line; evidence numbers; one line each for tracking, slices and resume | 850 words, 90 lines |
| `lsh-safety.md` | Unchanged (already rewritten) | 253 words |

Moves on demand: feature document layout, mirror rules, slice and commit detail, resume sequence and delivery
(`lsh-odd-feature-tracking`); parallel writers, invariants, preparation, route declaration and handoff checklist
(`lsh-writer-handoff`); tiers, correction bounds, verify handoff and native checking (`lsh-verification`); incident
workflow (`lsh-maintenance-workflows`); test-strength rules (`lsh-odd-reference`).

Dropped: mental model, identity line, cost-and-context paragraph, one-line flow diagrams, repeated statements of
"size never decides who writes", dead non-receipt-driven variants.

Stated once because code enforces or announces it: parent edits (`internal/guard/fulldelegation.go`); surfaces shape
and verifier-only-on-`Risk: item N` (`internal/guard/admission.go`); context backstop, exploration budget and the
400-line slice (`internal/oddsignal`); review switch status; open features at session start. The backstop row
leaves prose; the three-lookup threshold stays.

## 2. Code architecture

Each installed file is authored as its own embedded markdown under `internal/assets/claude/orchestrator/`:
`rules/lsh-orchestrator.md`, `rules/lsh-odd.md`, `skills/<name>.md` with real frontmatter.

- Renderer (about 100 lines): substitutes `{{LSH_RUNTIME_AGENT_ID}}`, the manifest-number placeholders and three
  includes (review contract, stop-code block, worker-assignments table); fails on any leftover `{{LSH_`.
- One anchor survives: the stop-code cut inside the review contract; it moves to `reviewassets`.
- Workspace scope: concatenate rule and skill bodies under `### <skill-name>` headings into the same two managed
  sections; no skills generated there.
- Deleted: `routing.go` prose and canon constants; `orchestrator_modules.go`; `orchestrator_module_fragments.go`;
  in `claude_global_delivery.go` the splitter, bullet and fragment tables, folded fragments, merged triggers,
  moved-detail references, fact stubs and descriptions map; section expansion in `orchestrator.go`; the assignments
  paragraph in `inject.go`; assets `claude/orchestrator.md` and `skills/_shared/lsh-orchestrator-sections.md` with
  the exclusion in `internal/components/skills/support.go`.
- Kept: names, paths, `commitClaudeGlobalFiles`, the ledger-based legacy retirement. `RetireClaudeGlobalModules`
  calls `RenderOrchestratorWithSource`, which keeps returning the monolith.

Migration order: (1) new tests plus a transitional sha256 golden of the twelve installed files from current HEAD;
(2) renderer swap with assets seeded mechanically from the current installed output, global delivery byte-identical,
second `lsh sync` reports no change, old pin tests deleted in the same commit; (3) assets blanked to one-line
placeholders, clean-room writers run; (4) golden removed.

## 3. Test strategy

Exact, wording-independent checks: file set and frontmatter shape; no leftover placeholder or marker; per-file word
and line ceilings that only ratchet down; skill body at most 20,000 bytes and description at most 1,536
characters; every `lsh-*` skill named in a rule exists and every generated skill is indexed exactly once;
deterministic render; idempotent sync; the monolith contains every body; `TestSkillRouting` unchanged; the
retired-workflow ratchet; an emphasis lint (no all-caps words outside code).

Strings code matches, tested through the code: feed the text's own `Risk:` and `Spec:` examples and its surfaces
example to the guard's parsers; extract every backticked `lsh ...` invocation and parse it with the real
dispatcher; check the handoff headings `lsh-work` reads.

Behavior checklist: one Go table of about 45 rows (spec id, owning file, always-loaded or on-demand, eval scenario
id). The token is a real identifier where one exists (`lsh/tasks/`, `--escalate-item`, `review_due`,
`lsh review mode`), otherwise an anchor comment such as `<!-- b:O21 -->` stripped at render. Each id appears in
exactly one file; always-loaded ids sit in a rule.

Deleted: the substring pins, sentence-shape parsers, negative list, byte-equal constants, `routing-sha256.json`,
line-preservation tests, raw-template literal tests in `internal/assets`. `docs/trigger-rules.md` and
`docs/usage.md` pins are converted the same way.

## 4. Eval acceptance

Baseline is the commit before the text rewrite. Behavior scenarios 10 runs per side pooled into families; policy
scenarios 15 runs; any scenario down 3 of 10 is rerun at 25 per side. Accept when: policy 100%; no family down more
than 10 points; no confirmed 20-point drop; launches, tokens and turns not up more than 20%;
`writer-launch-wellformed` improves.

## 5. Units

| Unit | Kind | Surface |
|---|---|---|
| U1 eval harness and scenarios | mechanical | `evals/**` |
| U2 new tests and transitional golden | mechanical | new tests in `agentguidance`; guard parser exports |
| U3 renderer swap; old machinery and tests deleted | mechanical | `internal/components/agentguidance/**`, `internal/assets/**`, `reviewassets` |
| U4 term and heading sheet, checklist rows | planning | checklist table |
| U5 `lsh-odd.md` | clean room | one asset |
| U6 `lsh-orchestrator.md` (after U5) | clean room | one asset |
| U7 the two ODD skills with descriptions | clean room | two assets |
| U8 the other seven skills with descriptions | clean room | seven assets |
| U9 hook and deny wording, docs pins | mechanical | `internal/guard`, `internal/oddsignal`, `docs/` |
| U10 A/B and section ablation | eval | none |
| U11 PostToolUse assessment fact after a writer returns | code | hooks |

Risks: the eval sees only parent tool calls; BM25 routing prompts constrain description wording; hook and deny
strings quote rule vocabulary and must follow U4; a few literals in `internal/cli`, `internal/app` and `e2e` tests
are not yet inventoried.
