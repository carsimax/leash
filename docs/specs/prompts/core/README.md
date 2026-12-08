# Behavior specifications: core installed prompts

These files describe what each core installed prompt must make its reader do, so that a writer who has never seen the current text can produce a replacement. Each spec has the same six sections: Role, Required behaviors, Fixed elements, Relations, Size today, Observations.

How to use a spec as a writer:

- Section 2 is the content. Every numbered behavior must be reachable from the new text; the wording, order and structure are yours.
- Section 3 is the only part to copy literally. It has two layers: a hand-written table (structure, frontmatter, markers, negative lists, with the test that checks each) and a mechanically extracted list of test literals. The table is authoritative; the extracted list is a safety net.
- Section 6 holds notes for the person deciding the rewrite, not requirements.

## Assets and specs

| Asset (under `internal/assets/`) | Spec | Delivered as | Loaded |
|---|---|---|---|
| `claude/agents/lsh-explore.md` | `lsh-explore.md` | `~/.claude/agents/lsh-explore.md` | when launched |
| `claude/agents/lsh-work.md` | `lsh-work.md` | `~/.claude/agents/lsh-work.md` | when launched |
| `claude/agents/lsh-verify.md` | `lsh-verify.md` | `~/.claude/agents/lsh-verify.md` | when launched |
| `claude/agents/lsh-fix.md` | `lsh-fix.md` | `~/.claude/agents/lsh-fix.md` | when launched |
| `claude/agents/lsh-judge-a.md` | `lsh-judge-a.md` | `~/.claude/agents/lsh-judge-a.md` | when launched |
| `claude/agents/lsh-judge-b.md` | `lsh-judge-b.md` | `~/.claude/agents/lsh-judge-b.md` | when launched |
| `claude/orchestrator.md` | `orchestrator.md` | template; split into rules `lsh-orchestrator.md`, `lsh-odd.md`, `lsh-safety.md` and nine `lsh-*` skills | rules always; skills on demand |
| `skills/_shared/lsh-orchestrator-sections.md` | `lsh-orchestrator-sections.md` | never installed as a file; section bodies of the orchestrator | via the orchestrator |
| `skills/_shared/review-ledger-contract.md` | `review-ledger-contract.md` | injected into the orchestrator (skills `lsh-review-lifecycle`, `lsh-review-stop-codes`) and copied to `_shared` | on demand |
| `skills/_shared/verify-method.md` | `verify-method.md` | `~/.claude/skills/_shared/` | read by `lsh-verify` |
| `skills/_shared/skill-resolver.md` | `skill-resolver.md` | `~/.claude/skills/_shared/` | on demand |
| `skills/_shared/persistence-contract.md` | `persistence-contract.md` | `~/.claude/skills/_shared/` | on demand (no pointer) |
| `skills/_shared/engram-convention.md` | `engram-convention.md` | `~/.claude/skills/_shared/` | on demand (no pointer) |
| `skills/_shared/research-lifecycle.md` | `research-lifecycle.md` | `~/.claude/skills/_shared/` | on demand (no pointer) |
| `skills/_shared/README.md` | `shared-readme.md` | `~/.claude/skills/_shared/` | not loaded |
| `engram/protocol.md` | `engram-protocol.md` | `~/.claude/rules/lsh-engram.md` (slim or full section) or a `CLAUDE.md` block | always |
| `claude/output-style-neutral.md` | `output-style-neutral.md` | `~/.claude/output-styles/neutral.md` | always (output style) |
| `claude/persona-neutral-residual.md` | `persona-neutral-residual.md` | `CLAUDE.md` persona block, workspace scope only | always in that scope |
| `generic/persona-neutral.md` | `persona-neutral.md` | not installed by the Claude runtime; kept in parity with the output style by tests | never |
| `claude/rule-commits.md` | `rule-commits.md` | `~/.claude/rules/lsh-commits.md` | always |
| `generic/agent-language-contract.md` | `agent-language-contract.md` | appended to every native agent as a managed block | with each agent |
| `generic/remote-authorization-contract.md` | `remote-authorization-contract.md` | rule `lsh-safety.md` and a block appended to every native agent | always |
| `claude/statusline/lsh-statusline.sh` | `lsh-statusline.md` | `~/.claude/lsh-statusline.sh` | never (script) |

Out of scope here: the skills other than `_shared`, and prompt text held in Go (the routing block `## Implementation Routing` in `internal/components/agentguidance/routing.go`, skill descriptions and trigger lines in `claude_global_delivery.go`, the concurrent-review group in `reviewassets/contract.go`, hook messages). Several core assets must agree with that Go text; each spec names the points.

## Where Go assembles, splits or post-processes

| Package | What it does to core assets |
|---|---|
| `internal/components/reviewassets` (`install.go`) | Renders agents: substitutes `{{CLAUDE_MODEL}}`, `{{CLAUDE_EFFORT_FRONTMATTER}}`, `{{ENGRAM_TOOL_PREFIX}}`; appends the language-contract and remote-authorization blocks (and a codegraph block when enabled). `contract.go` builds the review contract from `review-ledger-contract.md` plus Go text. `statusline.go` installs the script and the settings entry. |
| `internal/components/agentguidance` | `orchestrator.go` expands `{{LSH_ODD_SECTION:<name>}}` from the sections file, injects the review contract under its heading, substitutes `{{LSH_RUNTIME_AGENT_ID}}`, fails on any leftover `{{LSH_`, strips fragment markers. `orchestrator_modules.go` and `orchestrator_module_fragments.go` cut the result into modules by fragment markers. `claude_global_delivery.go` turns modules into three rules and nine skills, using headings as anchors, folding some fragments and rewriting moved references. |
| `internal/components/engram` | `protocol.go` selects the full or slim section by marker; `inject.go` writes the rule file or the `CLAUDE.md` block. |
| `internal/components/persona` | `inject.go` writes the commits rule, the output style and the settings key (user scope), or the residual persona block (workspace scope). |
| `internal/components/skills` (`support.go`) | Copies `_shared` files, excluding the sections file, substituting the runtime id in the review contract copy, removing retired references. |

## Pins and how to regenerate them

Run after any rewrite:

```bash
go test ./internal/assets ./internal/components/... ./internal/app ./internal/cli
# or the whole suite, sharded:
scripts/test.sh -count=1
```

`./internal/cli` takes about seven minutes. All four package groups passed on the tree these specs were written from (an earlier run in the same session could not build `internal/assets` and `agentguidance` because another package was mid-rewrite; that was transient).

| Pin | Kind | Assets it covers | How to regenerate |
|---|---|---|---|
| `testdata/golden/persona-claude-neutral.golden`, `persona-claude-neutral-outputstyle.golden`, `engram-claude-claudemd.golden`, `combined-claude-claudemd.golden` | byte-exact goldens | residual persona, output style, Engram protocol | `go test ./internal/components -update`, then review the diff |
| `internal/components/engram/testdata/protocol-full.md`, `protocol-slim.md` | byte-exact fixtures | Engram protocol (each section) | no flag; replace by hand with the new section text |
| digest constant in `internal/components/reviewassets/native_agent_regression_test.go:26` | sha256 over the six rendered agents | all six agents plus both appended contracts | no flag; run the test, copy the reported digest into the constant |
| rule text literal in `internal/components/golden_test.go:122` and `internal/components/persona/rules_test.go:14` | byte-exact string | `rule-commits.md` | edit both literals by hand |
| `internal/components/agentguidance/orchestrator_module_budget_test.go` | size ceilings (always-loaded rule bytes, skill body at most 20,000 bytes, rules smaller than the monolith) | orchestrator template, sections, review contract | none; stay under the ceilings |
| `go test ./internal/components/agentguidance -update` | rewrites the routing digest and routing eval baseline | Go routing text only | not needed for a core-asset rewrite |
| substring, normalized-substring and negative-substring tests | several hundred literals | every asset | none; the new text must contain them (lists in each spec, section 3) |
| structural tests (frontmatter keys, tool lists, section and fragment markers, heading anchors, table shapes, required order of some phrases) | parsing | agents, orchestrator, sections, review contract, Engram protocol | none |
| cross-document parity tests | the same sentence required in two assets, or an asset required to match Go text or `docs/` | output style and generic persona; review contract and `docs/review-integration.md` and Go stop codes; sections and `routing.go` | change both sides together |

Guards that apply to every embedded asset (details in `lsh-explore.md`, section 3): no line mentioning the retired workflow names; no literal runtime id after `--agent` or `agent:`; the phrase `launched together` must continue with ` in one turn`; no dispatcher-bypass phrasing; at least 50 bytes; exactly six agents and fourteen skill directories.

Limits of the extracted lists: they come from a script that matched test string literals against today's asset text. Short tokens are excluded (they are in the tables), negative lists were collected by reading the tests and may be incomplete, and a few entries may match by coincidence. The tests are the final authority: a rewrite is done when the commands above pass.

## Suggested rewrite order

Dependencies run from shared vocabulary to the documents that quote it.

1. Leaf contracts: `agent-language-contract`, `remote-authorization-contract`, `rule-commits`. Small; the first two change the six-agent digest, so do them before the agents.
2. Judges and fixer together: `lsh-judge-a` and `lsh-judge-b` (one body, two identities), then `lsh-fix`, which consumes their finding format.
3. `lsh-explore`, then `lsh-work` (its return template is parsed by the orchestrator and the verifier).
4. `verify-method` and `lsh-verify` together; they share the verdict vocabulary and the return format.
5. Update the six-agent digest once, after steps 1-4.
6. `review-ledger-contract`: stop codes and transitions must match Go and `docs/review-integration.md`; nothing above depends on its prose, but the orchestrator embeds it.
7. `lsh-orchestrator-sections` and `orchestrator` as one unit: the template is mostly placeholders and anchors, the sections hold the prose, and the Go splitter constrains both. Keep the routing block (Go) open while writing; one rule must match it byte for byte.
8. Small shared references: `skill-resolver` (after step 7, since it mirrors two orchestrator fragments), `persistence-contract`, `engram-convention`, `research-lifecycle`, `shared-readme` last because it indexes the others.
9. `output-style-neutral`, `persona-neutral` and `persona-neutral-residual` as one unit: the parity tests require the same sentences in the first two. Regenerate the persona goldens.
10. `engram-protocol` last: two byte fixtures, two goldens, and the largest set of normalized-phrase and mutation tests. Write full and slim sections together.
11. `lsh-statusline`: a script reimplementation, independent of everything else.

## Vocabulary shared across assets

Keep these identical wherever they appear: the handoff headings `## Allowed edit surfaces` (matched by the guard hook) and `## Skills to load before work`; the block heading `## Implementation Routing`; the five `skill_resolution` values; agent names `lsh-explore`, `lsh-work`, `lsh-verify`, `lsh-fix`, `lsh-judge-a`, `lsh-judge-b`; the `Risk: item N (reason)` and `Risk: none` line; the review stop codes; Engram tool names and the `capture_prompt: false` field; feature document path `lsh/tasks/<feature-name>.md` and mirror key `lsh/<feature-name>/tasks`.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/components/golden_test.go` | deleted; rewritten as `internal/components/installed_golden_test.go` (`tests-k5.md`) |
| `internal/components/persona/rules_test.go` | deleted; covered by `internal/components/persona/persona_contract_test.go` |
