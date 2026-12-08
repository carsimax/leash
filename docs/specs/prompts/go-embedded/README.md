# Behavior specifications: prompt text held in Go

> These files describe the pre-migration pipeline, in which `routing.go`, the orchestrator template, `skills/_shared/lsh-orchestrator-sections.md` and the module splitter produced the installed text. That pipeline is gone: the orchestrator rules and skills are now one markdown asset per installed file under `internal/assets/claude/orchestrator/`, rendered by `internal/components/agentguidance/render.go`. Read these specs as the record of the behaviors that were carried over; the migration is described in `docs/specs/prompts/orchestrator-rewrite-plan.md` and `docs/specs/prompts/orchestrator-allocation.md`. The hook-notice and deny-reason specs (`hook-notices.md`, `guard-deny-reasons.md`) still describe text held in Go, with the wording changes listed in section 3.6 of the allocation.

These files describe the model-facing text that lives in Go source instead of in a markdown asset, so that a writer who has never seen the current text can replace it. They follow the format of `docs/specs/prompts/core/README.md`: Role, Required behaviors, Fixed elements, Relations, Size today, Observations. Section 2 of each spec is the content to write; section 3 is the only part to copy literally; section 6 is advice for whoever plans the rewrite.

How these were checked: tests were read, not run. Several markdown assets under `internal/assets` hold a one-line placeholder while other writers work, so the packages that render the orchestrator fail for reasons unrelated to this text. `RenderRouting` does not read assets; it was executed once through a build overlay (no repository file touched) and its sha256 equals the pinned digest. Installed sizes were measured in `~/.claude`.

## Artifacts and specs

| Go source | Spec | Installed as | Loaded |
|---|---|---|---|
| `internal/components/agentguidance/routing.go` (`RenderRouting`, canon constants) | `lsh-odd-rules.md`, with `lsh-odd-rules-literals.md` | `~/.claude/rules/lsh-odd.md` (global) or the `agent-routing` section of `CLAUDE.md` | always |
| same file: the reference bullets and the receipt-driven section | `generated-skills.md`, sections 2.4 to 2.6 | skills `lsh-odd-reference`, `lsh-odd-feature-tracking`, `lsh-review-lifecycle` | on demand |
| `internal/components/agentguidance/inject.go:73-76` (worker assignments) | `generated-skills.md`, section 2.7 | skill `lsh-writer-handoff` | on demand |
| `internal/components/agentguidance/claude_global_delivery.go` (nine descriptions, pointer sentences, two always-on fact stubs, split anchors) | `generated-skills.md` | frontmatter of nine `~/.claude/skills/lsh-*/SKILL.md`; lines inside `lsh-orchestrator.md` and `lsh-odd.md` | descriptions and pointers always; bodies on demand |
| `internal/components/agentguidance/orchestrator_modules.go`, `orchestrator_module_fragments.go` (fragment ids, titles, trigger reasons, marker grammar, legacy module intro) | `generated-skills.md`, section 3 | skill section titles; pointer triggers; the legacy module intro is no longer installed | as above |
| `internal/components/reviewassets/contract.go` (`concurrentGroup`) | `review-reviewer-contract.md` | tail of the review contract inside skill `lsh-review-lifecycle` | on demand |
| `internal/components/communitytool/codegraph_guidance.go` (`CodeGraphGuidanceMarkdown`) | `codegraph-guidance.md` | `~/.claude/rules/lsh-codegraph.md`; a managed section appended to native agents | always, when CodeGraph is enabled |
| `internal/oddsignal` (`oddsignal.go`, `backstop.go`, `tiers.go`, `commit.go`), `internal/guard/injection.go` | `hook-notices.md` | nothing on disk; hook `additionalContext` | when a condition fires |
| `internal/guard` (deny and ask reasons) | `guard-deny-reasons.md` | nothing on disk; hook `permissionDecisionReason` | when a tool call is refused or held |

Other files of the `agentguidance` package (`orchestrator.go`, `remote_authorization.go`, install and transaction files) hold no prose beyond headings used as anchors; those anchors are listed in `generated-skills.md`, section 3. `internal/model` renders the worker-assignment table rows.

Out of scope and not specified: CLI help and human-facing output in `internal/app` and `internal/cli`. Two SessionStart context blocks built in `internal/cli` are model-facing and are only noted in `hook-notices.md`, section 4.

## Assembly pipeline, from sources to installed files

User-global Claude delivery (`InjectRoutingWithOptions` with `ClaudeGlobalModules`), in execution order:

1. `RenderRouting("claude-code")` builds the routing block from literals, the canon constants and the capability-manifest numbers.
2. `inject.go` appends the `### Claude ODD worker assignments` section and the table from `model.RenderClaudeODDAssignments`.
3. `renderOrchestrator(annotate=true)` reads `claude/orchestrator.md`, expands each `{{LSH_ODD_SECTION:<name>}}` from `skills/_shared/lsh-orchestrator-sections.md` keeping fragment markers, replaces the body under `#### Review Execution Contract` with the review contract, substitutes `{{LSH_RUNTIME_AGENT_ID}}`, and fails on any leftover `{{LSH_`.
4. The review contract itself is `review-ledger-contract.md` (trimmed) plus the Go section `concurrentGroup`, with the runtime id substituted (`reviewassets.ReviewExecutionContractFor`).
5. `splitOrchestratorModules` decodes the eight fragment marker pairs, removes each fragment body from the core and leaves an intermediate pointer line in its place.
6. `buildClaudeGlobalFiles`:
   - folds five fragment stubs into the pointer of the same skill and rewrites every intermediate pointer into ``On demand: when <triggers>, invoke skill `<name>`.``;
   - rewrites three sentences that referred to `## Implementation Routing` so they name the rule `lsh-odd.md`;
   - cuts `### Lossless Blocking Prompts`, `#### Delegated Verification Gate` (leaving three facts and a pointer), `#### Native Checking Contract` (no stub) and `#### Review Execution Contract` (leaving two pointers) out of the core; inside the contract, cuts `### Continue after a stop reason code`;
   - in the routing text, routes each bullet of `### Organic Driven Development` to the reference or the tracking skill by its opening words and leaves two pointers; cuts the receipt-driven section (leaving one sentence of facts) and the worker-assignments section (leaving one sentence);
   - joins the bodies per skill, checks the byte and character budgets, and writes frontmatter with the Go-held description.
7. Output: rules `lsh-orchestrator.md` (the remaining core), `lsh-odd.md` (the remaining routing), `lsh-safety.md` (the remote-authorization marker block from `generic/remote-authorization-contract.md`), and nine `SKILL.md` files.
8. `commitClaudeGlobalFiles` writes rules, then skills, then removes the old marker sections from `CLAUDE.md` and retires legacy module files.

Any other scope: steps 1 to 4 with markers stripped, then the orchestrator section and the routing section (with the remote-authorization block nested) are merged into the prompt file. No skills are generated.

Separate, independent deliveries: `CodeGraphGuidanceMarkdown()` is written by the community-tool component; hook text is produced at run time by `lsh guard pre-tool`, `lsh guard post-tool` and `lsh guard prompt`.

## Pins and how to regenerate them

| Pin | Kind | Covers | Regenerate |
|---|---|---|---|
| `internal/components/agentguidance/testdata/routing-sha256.json` | sha256 of `RenderRouting` per agent | every byte of the routing block | `go test ./internal/components/agentguidance -run '^TestRenderRoutingMatchesGoldens$' -update` |
| `internal/components/agentguidance/testdata/routing/_baseline.json` and `<skill>.json` | routing eval: accuracy floors, accepted similar pairs, prompts | the nine descriptions (and every hand-written skill description) | `go test ./internal/components/agentguidance -run '^TestSkillRouting' -update` raises floors and rewrites accepted pairs; prompts are edited by hand |
| about 390 substrings of the routing block | substring, some with order or count | `routing.go` | none; listed in `lsh-odd-rules-literals.md` |
| negative list for the routing block | negative substring | `routing.go` | none; `lsh-odd-rules.md`, section 3 |
| step 3 sentence-shape checks | parser over the rendered line | `resolveUncertaintyStep` | none |
| canon constants repeated in tests | byte-equal | `routing.go` constants | edit `decision_routing_test.go:21-39`, `harness_continuity_test.go:22-26` |
| continuity sentence | byte-equal between `continueAuthorizedWorkRule` and `lsh-orchestrator-sections.md` | Go and one asset | edit both |
| three "moved detail" sentences | byte-equal between `movedDetailReferences` and the orchestrator assets | Go and assets | edit both, and `claude_global_delivery_test.go:108-113` |
| 22 bullet prefixes, eight headings, five folded stubs, eight fragment ids and titles, four merged-trigger keys | anchors matched at install time | Go and assets | none; a drift aborts the install or silently changes a pointer |
| line-preservation of the split | every rendered line must reappear in a rule or skill, in order per file | all text that passes through the split | none |
| counts across the two rules | "exactly once" checks for skill pointers, gate facts and budget phrases | pointers, stubs, routing | none |
| `orchestrator_module_budget_test.go` | size ceilings: rules smaller than the monolith; skill at most 21,736 bytes; overhead at most 6,144 bytes | everything delivered | none |
| `maxSkillBodyBytes` 20,000, `maxSkillDescriptionChars` 1,536 | build-time limits | skills | none |
| CodeGraph guidance | 22 substrings, 3 negatives, at most 12 lines and 1,600 bytes, detector literal | `codegraph_guidance.go` | none |
| concurrent reviewer group | 10 substrings and lens order | `contract.go` | none |
| hook notices | substrings, one whole-string commit line, the status line | `internal/oddsignal`, `internal/guard/injection.go` | none |
| guard reasons | prefixes, suffixes, one substring per diagnosis, whole messages for the section problems | `internal/guard` | none |
| `docs/trigger-rules.md`, `docs/usage.md` | substrings that must match the decision route and the feature document | docs | edit docs |
| capability manifest numbers | values | budget numbers shown in the routing block | edit `manifest.go` and `manifest_test.go` |

After a rewrite, run `go test ./internal/components/agentguidance ./internal/components/communitytool ./internal/components/reviewassets ./internal/oddsignal ./internal/guard ./internal/assets ./internal/cli` (or `scripts/test.sh -count=1`), then `scripts/deadcode-ratchet.sh`.

## Always-loaded size today

| Rule file | Words | Bytes |
|---|---|---|
| `lsh-orchestrator.md` | 1683 | 11346 |
| `lsh-odd.md` | 2256 | 14280 |
| `lsh-safety.md` | 253 | 1560 |
| **total of the three rules** | **4192** | **27186** |

Of these, Go literals account for all of `lsh-odd.md` and about 240 words of `lsh-orchestrator.md` (pointer sentences and the gate facts). In addition the nine skill descriptions (338 words) are always visible in the skill list, and the other managed rules add 502 words (`lsh-codegraph.md` 212, `lsh-engram.md` 262, `lsh-commits.md` 28). The on-demand skills total 8824 words.

## Recommendation for organizing a rewrite

### What must be rewritten as one unit

The routing block, `orchestrator.md` and `lsh-orchestrator-sections.md` are one document delivered as two rules and nine skills. Rewrite them together, with these files open at once: `lsh-odd-rules.md`, `generated-skills.md`, and the core specs `orchestrator.md` and `lsh-orchestrator-sections.md`. The reasons:

- The two rules divide ownership by test: the triggers, the budgets and the backstop live only in `lsh-odd.md`; the continuity rule, the gate and the "never edit" statement live only in `lsh-orchestrator.md`; each skill is pointed at exactly once across both.
- The orchestrator assets point at headings of the routing block, and three of those sentences are rewritten by string match.
- Step 7 of the protocol points at a section that only the sections asset contains, and one Go constant must equal a sentence of that asset.
- The skill descriptions (Go) and the pointer sentences (Go, with triggers taken from `orchestrator_modules.go`) describe bodies that mostly come from the assets.

Inside that unit, a workable order is: decide the heading set and which text is always loaded; write the routing rule; write the orchestrator rule against it; write the two ODD skills; then the nine descriptions and pointers last, against the routing-eval prompts.

Independent of that unit and of each other: `codegraph-guidance.md`; `review-reviewer-contract.md` (with the core `review-ledger-contract.md`); `hook-notices.md` and `guard-deny-reasons.md` (best done after the rules, because they quote the rule vocabulary: the heading `## Allowed edit surfaces`, `Risk: item N`, "Context backstop", the 400-line slice).

### The tests have to move with the text

For the routing block, the tests are a second copy of the prose. A clean-room rewrite cannot keep roughly 390 substrings, so plan the test change as part of the work: replace prose substrings by checks of facts (the seven step labels in order, the six risk items, the numbers from the manifest, the fixed tokens such as `Risk: item N`, the headings, the absence of the banned vocabulary), keep the digest as the drift alarm, and keep the cross-file ownership counts. Deciding this first tells the rewriter how free the wording really is.

### Would the Go literals be simpler as embedded markdown?

Yes for the routing block, the two ODD skills, the nine descriptions and the concurrent group. No for hook and guard messages.

Routing block as markdown (for example `internal/assets/claude/routing.md`):

- What it needs in code: a small renderer that substitutes the seven manifest numbers and the agent id (the template already has a placeholder convention, `{{LSH_...}}`, and a "no leftover placeholder" check); a decision about the receipt-driven variants, which today are `if rdd` branches and are unreachable for any registered agent (simplest: delete the non-receipt-driven variants and the `todoTools` condition, or keep one marker-delimited block per variant); the canon constants either stay in Go and are substituted by placeholder, or the tests read the sentences from the asset.
- What it needs in tests: `routing-sha256.json` keeps working unchanged in kind; the constants duplicated in `decision_routing_test.go` and `harness_continuity_test.go` need a new source; the repository-wide asset guards (retired names, runtime id after `--agent`, `launched together`, minimum size, asset inventory counts in `internal/assets`) start applying to the new file, and the literal `--agent claude-code` in the assess commands must become the runtime placeholder.
- What it buys: the text can be read and reviewed as prose; the two ODD skills can become their own files, which removes `oddBulletSkill`, the bullet-order constraint and the Go-written tracking heading.

Skill descriptions as markdown: a frontmatter file per generated skill (name, description, and an ordered list of body sources) would replace `claudeGlobalSkillDescriptions`, `fragmentSkill`, `foldedFragments` and `mergedTriggers`. It requires the split to read that manifest and the line-preservation tests to take the manifest as the source of order. This is the larger refactor; it is worth doing only if the split itself is being simplified (for example by authoring rules and skills as separate files and deleting the split, which would also delete the anchors, the fragment markers and the monolithic delivery's dependence on one combined document, at the price of maintaining the workspace-scope monolith another way).

Concurrent reviewer group: move it into `review-ledger-contract.md` behind a section marker selected for registered runtimes, or append a second asset. One test changes its source.

CodeGraph guidance: eight lines; an asset is possible but gains little. Keep it in Go unless all prompts move.

Hook notices and guard reasons: keep them in Go. They are format strings with measured values, built next to the logic that decides them, and their tests assert them together with that logic. What would help is collecting the fixed sentences as named constants in one file per package so a prose review can read them in one place.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/agents/capabilitymanifest/manifest_test.go` | deleted; covered by `internal/agents/capabilitymanifest/manifest_contract_test.go` |
| `internal/backup/manifest_test.go` | deleted; rewritten as `internal/backup/manifest_metadata_test.go` (`tests-k5.md`) |
| `internal/state/manifest_test.go` | deleted; covered by `internal/state/compat_contract_test.go`, `internal/state/state_contract_test.go` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestRenderRoutingMatchesGoldens`.
