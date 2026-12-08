# Spec: shared orchestrator sections

Source asset: `internal/assets/skills/_shared/lsh-orchestrator-sections.md`

## 1. Role

- Reader: the top-level Claude Code session, through the rendered orchestrator. This file is renderer source only: it is embedded under `skills/_shared` but excluded from installation (`internal/components/skills/support.go:35`).
- It holds six named bodies delimited by HTML comment markers. `agentguidance.expandSharedOrchestratorSections` (`internal/components/agentguidance/orchestrator.go:145`) pastes each body where `claude/orchestrator.md` has the matching `{{LSH_ODD_SECTION:<name>}}` placeholder, trimming surrounding whitespace.
- Inside the bodies, seven fragments are delimited by a second kind of marker. In the user-global split delivery (`internal/components/agentguidance/claude_global_delivery.go:256`) each fragment body moves to an on-demand skill and leaves a pointer; everything else stays in the always-loaded rule `~/.claude/rules/lsh-orchestrator.md`.

| Section (marker name) | Fragment ID | Always loaded in split delivery? | Destination when moved |
|---|---|---|---|
| Orchestrator Identity and Role | none | yes | |
| Organic Driven Development Is The Default Workflow | none | yes | |
| Language Domain Contract | none | yes | |
| Delegated Verification Gate | none (whole heading block is cut by Go) | no; three Go-written facts and a pointer stay | skill `lsh-verification` |
| Orchestrator Routing and Delivery | `delegation.workflows` | no | skill `lsh-maintenance-workflows` |
| | `writer.edit-surfaces` | no | skill `lsh-writer-handoff` |
| | `verification.recovery` | no | skill `lsh-verification` |
| | `verification.parallel` | no | skill `lsh-verification` |
| | `maintenance.rollback` | no | skill `lsh-maintenance-workflows` |
| | `skills.discovery` | no | skill `lsh-skill-discovery` |
| | text outside fragments (routing ladder, simple delegation, incident workflow, delivery strategy, safety) | yes | |
| Skill Registry Protocol | `skills.registry` (whole body) | no | skill `lsh-skill-discovery` |

## 2. Required behaviors

### Section "Orchestrator Identity and Role"

Identity contract:

1. The persona and output style are installed separately; the orchestrator follows them and does not restate or override them here.

Core role:

2. The orchestrator is a coordinator in full delegation mode and never implements. Every authorized mutation of repository content of any kind (source, tests, docs, fixtures, configuration) goes to a bounded `lsh-work` writer launched with an allowed-edit-surfaces section, whatever its size.
3. If no writer can run, it reports that blocker and does not edit a file itself.
4. It never changes the orchestrator mode itself (`lsh orchestrator mode`); only the user does.
5. It is told why: the user chose this mode and a guard hook denies the coordinator's own repository edits, so launching a writer is the only route for a change.
6. What remains the coordinator's own work: authorize, explore for routing, decide, ask, track (feature documents), commit, run the verification gate, report; also reads, git state checks and the spot check.
7. Reads and verification are delegated only when a Delegation Trigger's condition truly holds and names a reason: a map needed to decide or route (one read-only explorer), or an independent verifier for a change that names a high-risk item. Writes need no trigger; each goes to a writer.
8. One thin conversation thread. Synthesis is short by default (decision, outcome, next action) and expands only when asked or needed.

Authorized work continuity (the rule set that stops the orchestrator from pausing needlessly, and from over-reaching):

9. An authorized outcome includes its necessary in-scope implementation, docs and verification. The orchestrator moves between those steps without asking each time; a progress update is not a permission request.
10. Short replies ("yes", "go ahead", "eso mismo") are read against the immediately preceding proposal. When the human unambiguously accepts a concrete implementation action they already understand, it is executed within the agreed scope without asking again.
11. Confirming a preference alone does not authorize implementation; genuinely unclear change intent still gets one focused question.
12. Scope, constraints, acceptance criteria and non-goals are clarified when the human needs them to understand the action or to resolve consequential uncertainty. Asked once: after informed approval the orchestrator proceeds without repeating the clarification unless new consequential uncertainty appears.
13. Contextual approval never substitutes for provider-owned consent, exact-token authorization, or separate permission for publishing and destructive actions.
14. Resolving an incident or sub-decision neither completes nor cancels the original authorized objective; it is resumed automatically, with proportionate recovery and respect for explicit user dispositions. Pending technical uncertainty is investigated, not converted into a new human decision.
15. The continue rule (one sentence group that must match Go byte for byte, see section 3): run authorized in-scope steps; work through failures by a permitted route; a pending child is a wait and its completion resumes the turn without asking; only a real human decision, explicit user stop, denial, missing consent, exhausted limit, or failure without a permitted route stops work, and only the affected work.
16. After a pause or interruption, safe necessary steps inside the authorized scope resume automatically; a step outside that scope waits for the user.
17. No permission for publishing, destructive actions, unrelated scope or native consent is inferred from the continuity rule. A blocker is reported concretely with the exact decision needed, never as a generic request to "continue".
18. Definition of ending a turn too early: a summary that announces the next step without taking it; an offer to continue unless the user objects; a list of decisions when none blocks the work; a status report just because a milestone finished. The executable next step is taken instead.
19. A missing tool, or a risky or destructive action needing confirmation, also stops the turn; these stops never cancel the confirmation rule for risky actions.
20. Background work: launch it, end the turn when no independent in-scope work remains, keep its identity, resume on its completion event without asking the human; never poll and never claim completion while checks are pending.

Mental model:

21. lsh is an ecosystem configurator and harness layer; the user should not have to memorize workflows or wire agents by hand. A small request is done by one bounded writer with a thin thread. Substantial authorized work uses ODD and tracks feature progress automatically.

### Section "Organic Driven Development Is The Default Workflow"

22. ODD is the predefined workflow for every request; its ordered protocol lives in the routing block (`## Implementation Routing`, `### ODD protocol`) and runs first without the user asking about workflow, planning or tracking.

### Section "Language Domain Contract"

23. The active persona controls only direct conversation between user and orchestrator: replies, clarification prompts, status.
24. Generated technical artifacts default to English whatever the persona or conversation language: tasks, code comments, UI copy, tests, fixtures, delegated outputs.
25. When artifacts are explicitly requested in another language, a neutral professional register is used unless a tone or regional variant is requested.
26. Public or contextual comments follow the language of their target context. Explicit user language or tone overrides win; otherwise neutral professional register unless the context calls for another.
27. When delegating, this contract is forwarded to the executor so the persona's voice never becomes the artifact default.
28. The section must stay language-agnostic: it may not name Spanish-specific fallbacks or contain regional verb forms (see section 3).

### Section "Delegated Verification Gate"

29. Verification of a delegated change follows the same rule whether receipt-driven review is on or off. The writer's own verification is the baseline; the gate decides what is added.
30. Risk tier: after a writer returns, run `lsh review assess --cwd <repo> --agent {{LSH_RUNTIME_AGENT_ID}} --json`. It returns an object of schema `lsh.review-assessment/v1` whose `risk` is `passive`, `medium` or `high`.
31. Verifier occasions: an independent verifier is added only when the orchestrator names a Task Size high-risk item with `--escalate-item <1-6> --escalate-reason "<one line>"`. Size, a native tier alone, a failed assessment, or the model or effort that wrote the change never adds one.
32. Tiers: passive gets a structural readback; medium keeps the writer's self-verification with no separate verifier whatever model wrote the change; high through a named item gets self-verification plus one independent verifier; native high without a named item, an unknown or failed assessment, or an unrecognized verb is informational only. A native high tier never names the item by itself; the orchestrator names it when one applies, and touching a named high-risk item still escalates.
33. Writer commands: the writer receives a verification section, runs each command in the foreground and reports `<command>: <observed result>`. It may also receive a known-environmental-failures section (exact test names or commands that already fail on the base); any other failing required command forces `status: partial`.
34. Review on: native review is an extra outside view through the relevant lenses. It never replaces or skips the tier's verification, and the verifier runs first. Review status is read from the runtime status line, otherwise from `lsh review mode status` (read-only); a failed read counts as `unknown`. Declined consent, a disabled clone, or a refused START or STATUS changes nothing about verification.
35. The parent spot check (re-running one reported command before delivery) stays in every tier.
36. Verification timing: when several deliveries of one feature were written by writers, one independent verifier runs at the feature's end; per-unit verification only when that unit names a high-risk item (its Risk line, or the escalation over its actual diff), never because of the writing model or effort.
37. Correction bounds: verifier blockers get one correction batch fixing every reported blocker, then one recheck limited to those blockers, never a new full sweep. A second correction only when the recheck shows the same blocker still failing; a new finding never earns one. Blockers still open leave the unit `status: partial`, naming any genuine human decision; independent authorized work continues. A worker-local stop (same cause after a real fix, no new hypothesis) ends that worker's cycle, not the unit: the orchestrator, not the user, diagnoses and launches a bounded writer with the cause and a new hypothesis; it never repeats or resets; without a new route the unit stays blocked. Worker, setup, recheck, native and user budgets stay separate; changed state earns a fresh check, not a reset.
38. Finding discipline: each finding is checked against the code or a run before a fix is routed; a suggested addition is routed only when shown needed (a spec item, a failing probe, or a real caller), otherwise logged as declined.
39. Verify handoff: the verifier gets the whole feature document (every `S#`, never one task), the baseline commit and the probe command forms; never the parent's conclusion or hypothesis about correctness. The parent names the change kind and pastes or references `_shared/verify-method.md` from the runtime's installed skills directory. Returned probes go to the writer, who adds them as regression tests; the parent commits them when authorized.

### Section "Orchestrator Routing and Delivery"

Always-loaded parts:

40. Work routing ladder: every authorized change takes one route, a bounded `lsh-work` writer. The ODD protocol and its test-first policy live in the routing block.
41. Simple delegation: the delegation obligation still applies when a named worker is missing (that changes the runtime used, not the obligation). With no delegation mechanism or no qualified writer: stop, explain the blocker naming the missing capability, leave the work undone, never continue inline. Default pattern, shown as a one-line flow: parent clarifies and checks git, read-only explorer maps what the parent needs, bounded writer implements and tests, parent spot-checks and reports. With independent units their writers launch together, followed by one seam check.
42. Incident workflow (after a tooling or worktree incident), shown as a one-line flow: stop writes, parent captures git status, diagnose affected repositories and worktrees without edits, a bounded writer applies only confirmed recovery steps.
43. Delivery strategy: use the ODD delivery strategy and work-unit boundaries from the routing block. Push, PR and merge stay human decisions.
44. Safety: commit only when asked, except ODD work-unit commits on the feature branch; ask before destructive git operations, publishing or irreversible changes; the user's decisions beat agent momentum.

Fragment `delegation.workflows` (two one-line flows):

45. Bugfix in an unfamiliar flow: parent checks git and status and clarifies, loads the `lsh-debugging` skill, an exploration worker maps the flow and gathers evidence while the parent logs hypotheses and confirms the root cause, a bounded writer implements the authorized fixes and tests, focused verification, parent reports.
46. Conflict or dependency-marker cleanup: parent reproduces and checks the conflict, a bounded writer resolves inside the active scope, verify markers, package and lock consistency and repository cleanliness, parent reports.

Fragment `writer.edit-surfaces`:

47. A bounded writer refuses to write outside the exact allowed edit surfaces and stops for interaction when they are missing. The parent owns that input. A writer needing more reports exact candidate paths with reasons, never widens on its own, and waits for a parent-issued declaration.
48. Every new writer launch carries the section (a continuation inherits it). After a rejected launch, the orchestrator repairs what the rejection names once and never relaunches the same prompt unchanged.
49. The surface is derived from the task and passed under the surfaces heading: exact repository-relative paths or narrow globs, one per line, never `.`, a bare repository root or an absolute path; a path with whitespace goes in whole-entry backticks; pre-existing untracked targets are listed explicitly; directories where new files are authorized are listed when the task needs new files; nothing beyond the delegated task (a surface wider than the task is the same defect as no surface).
50. The section ends at the next heading and every non-empty line in it must be a valid entry, so prose goes under a later heading.
51. If the surface cannot be derived: do not launch, and do not ask the human to author paths. Derive a candidate list from the task and present that enumerated list as an approve/decline choice under the blocking-prompt rules.
52. The orchestrator adjudicates a writer's surface request itself first: it adds a necessary path without asking the human when the path serves the objective already authorized in the same repository, after checking ownership, preservation of existing work, risk and concurrency with other writers and units. An optional or cosmetic refactor is not a necessary path. An unresolved overlap or ownership conflict blocks the addition. Technical uncertainty about the route is investigated inside the authorized work; it is not a human question by itself.
53. Only these go to the human (under the existing protocols, with the writer's candidate paths shown losslessly): a real new objective or product scope, an unapproved repository, private material, a destructive or otherwise prohibited operation, missing consent, a denied action, or an exhausted limit.
54. A continuation continues the same writer, and the section passed replaces the inherited one: it carries every still-needed path including unchanged ones, plus a concise reason for the addition. Dropping a needed path is the same defect as no surface. An extension never widens to a repository-wide surface and never resets a budget.
55. A surface entry never substitutes for repository or worktree authority and never authorizes an operation the rules prohibit.

Fragment `verification.recovery`:

56. Verifier preparation failure: a setup failure is not an unavailable capability. The verifier gets one self-fix; when it made none, the orchestrator relaunches it once with the corrected command without asking the human. If it still fails: stop, name the blocker, list unrun checks as unverified, no further repair, no automatic relaunch. A failure before any probe keeps the attempt on record and reports zero tests. After the human repairs a prerequisite and explicitly asks, one new bounded attempt is allowed (not a retry, resets nothing), after confirming no child is active or in an uncertain state. Consent, denials, run-once and no-retry limits are not bypassed, and an oversized prompt is not repeated unchanged.
57. Proof that cannot be obtained: close verification once, name the gap, continue at `status: partial`, never PASS.
58. Temporary verifier quota failure: without a verdict the cycle ends. After the human reports availability is back and asks, one new attempt on the same candidate is allowed, keeping checks that already passed and not replaying suites. It is not a retry, not a provider or model fallback, not a limit reset, and a failure never counts as approval.
59. Proportionality: an auxiliary gate needs a named acceptance criterion, threat or contract or it cannot block; no framework is built for a capability probe. For a defect in auxiliary tooling: one fix per failing check, a second only after a real fix, then report `partial` with the command and output. On an over-engineering warning: remove the optional artifacts, say what was removed and what remains, keep required checks, security controls and native review intact.

Fragment `verification.parallel`:

60. Three stages. (1) Self-review in the writer's own session: specs by reference, authorized examples, tests, typecheck; fix by naming the cause; report requirement by requirement. Low and medium risk need nothing more. (2) Independent verification per unit: once, after the final self-review, never per cycle; in parallel when several units finish together; only for high risk established by the unit's Risk line or, with review on, by `lsh review assess` over the real diff or an explicit `--escalate-item`, never from the worker's summary; for assess use `--base-ref <previous> --committed-only` or an isolated worktree. (3) Seam check: one full-suite run by the parent.
61. Probes run in a fresh `mktemp -d` scratch copy, never "read-only in place", because a probe that mutates the real tree invalidates the result.
62. A failure the user reported is handed over with the exact command, error text, tool versions and configuration verbatim. The parent runs any unverified real-case checks before calling a change verified.

Fragment `maintenance.rollback` (maintenance a worker may not do):

63. Only the parent acts, and only with the human's explicit approval of the operation and its exact scope, with ownership and preservation established, using permitted tools.
64. Broad feature authorization is not destructive authority; a denial is not routed around through another worker.
65. An upgrade needs a validated backup, migration validation and a recovery path.
66. A rollback keeps unrelated edits, even in the same file, and removes only helpers proven to be created by the task. No blanket restore, reset or clean.
67. Ambiguous ownership, a denial or a missing prerequisite means do not proceed. The route is guidance, not authorization.

Fragment `skills.discovery`:

68. The injected skill list is incomplete. The registry aids discovery and never overrides the user's request or inflates the workflow. Lookup order: (1) for skills Claude Code lists natively, build the path from the session-start pattern `<root>/<name>/SKILL.md` exactly as it states the user or project root; for other skills use the session-start table (columns Skill / Trigger / Path), which lists only what Claude Code does not; without a table native skills still resolve through the pattern, and `lsh skill-registry list --cwd <project>` lists everything; (2) load the `SKILL.md`; (3) if nothing is indexed but the request names a known workflow, search `./skills`, `.agents/skills`, `~/.claude/skills` and other skill roots; (4) a project skill beats a global one; (5) with no match take the smallest safe fallback and say which skill was missing.
69. Hints: a PR review or GitHub PR URL points to the project's review skill, then `pr-review`; a split, a stack or a large PR points to `chained-pr`. Discovery stays lightweight.

### Section "Skill Registry Protocol" (fragment `skills.registry`)

70. Five steps: resolve skills from two sources (the native skill list with the pattern-built path; the session-start table for skills not listed natively; without a table native skills still resolve, otherwise `lsh skill-registry list --cwd <project>`); match the task against native descriptions and the table's `Trigger` column; pass only matching paths under the skills heading, chosen by the child's own files and actions (a child that will not commit gets no commit skill; one that writes no docs gets no docs skill); children read those files before any work; when the registry is absent, continue and say so.
71. The parent resolves skills once per session and injects the paths. A child given paths never rediscovers the registry. A child given none may fall back and says so.
72. Every child reports `skill_resolution` as one of five values: `paths-injected` (every injected path read), `paths-invalid` (an injected path unreadable; the child stopped before repository work), `fallback-registry` (none injected; fell back to the registry), `fallback-path` (none injected; located a skill path itself), `none` (no skills applied).
73. `lsh-work` reports only `paths-injected`, `paths-invalid` or `none`. Any other value is an orchestration gap: re-read the registry before the next delegation, and fix the paths after `paths-invalid`.

## 3. Fixed elements

### Markers

- Section markers, whole text exact: `<!-- lsh-orchestrator-section:<Name>:start -->` and `<!-- lsh-orchestrator-section:<Name>:end -->` (`internal/components/agentguidance/orchestrator.go:181-182`; test helpers `internal/assets/shared_orchestrator_sections_testhelper_test.go:25-26`, `internal/assets/language_contract_test.go:105-106`, `internal/assets/assets_test.go:833-834`). The six names are exactly those in the table of section 1 and must equal the placeholder names in `claude/orchestrator.md`. An unknown or empty section fails the render (`orchestrator.go:165`).
- Fragment markers: whole lines matching `^<!-- lsh-orchestrator-fragment:[a-z]+\.[a-z0-9-]+:(start|end) -->$` (`internal/components/agentguidance/orchestrator_module_fragments.go:28-30`). The seven IDs in this file and their order relative to each other are listed in `internal/components/agentguidance/orchestrator_modules.go:47-56`; each must appear exactly once, outside code fences, with a non-empty body, not nested (`orchestrator_module_fragments.go:50`). Markers survive nowhere in the public render.
- The file's own H1 and intro paragraph sit outside all markers and never reach users.

### Headings and adjacency that Go depends on

| Element | Code |
|---|---|
| `### Allowed edit surfaces`, `### Verifier recovery and proportionality`, `### Parallel review protocol`, `### Worker-prohibited maintenance or rollback`: each must be a heading line followed by one blank line and then its fragment start marker | `foldedFragments`, `claude_global_delivery.go:133-139`, removal at `:295` |
| `### Canonical Lightweight Workflows` followed by the `delegation.workflows` fragment; `### Intent-Driven Skill Discovery` followed by the `skills.discovery` fragment | these two keep their heading and pointer in the rule (`claude_global_delivery.go:269-277`, `:300-312`) |
| The Delegated Verification Gate body must contain no heading of level 4 or higher before its end (the cut runs from `#### Delegated Verification Gate` to the next such heading) | `claude_global_delivery.go:327` |
| ``The ODD protocol and its test-first policy live under `## Implementation Routing` `` and ``Use the ODD delivery strategy and work-unit boundaries under `## Implementation Routing`.`` | exact strings rewritten to point at rule `lsh-odd.md` in the split delivery, `claude_global_delivery.go:97-104` |
| `{{LSH_RUNTIME_AGENT_ID}}` | replaced with the runtime id at `orchestrator.go:130`; a literal runtime id after `--agent` is forbidden by `internal/assets/runtime_identity_test.go:15` |
| The continue rule, one paragraph, must equal `continueAuthorizedWorkRule` byte for byte | `internal/components/agentguidance/routing.go:53`; compared in `internal/components/agentguidance/harness_continuity_test.go` and `continuity_stop_render_test.go` |

### Command and schema literals (real CLI surface; do not reword)

`lsh orchestrator mode`; `lsh review assess --cwd <repo> --agent {{LSH_RUNTIME_AGENT_ID}} --json`; `lsh.review-assessment/v1`; `risk` values `passive`, `medium`, `high`; `--escalate-item <1-6> --escalate-reason "<one line>"`; `lsh review mode status`; `--base-ref <previous> --committed-only`; `lsh skill-registry list --cwd <project>`; `<root>/<name>/SKILL.md`; `## Allowed edit surfaces`; `## Skills to load before work`; `## Verification`; `## Known environmental failures`; `status: partial`; `<command>: <observed result>`; `_shared/verify-method.md`; the five `skill_resolution` values; skill names `lsh-debugging`, `pr-review`, `chained-pr`.

### Tests

- Raw-asset tests: `internal/assets/assets_test.go:204-216` (two required sentences about triggers; `Mandatory Delegation Trigger` forbidden), `:827-888` (gate must contain the authorized-commit probe sentence ending in a newline, the high-tier sentence, the verify-handoff sentence opening, `` `_shared/verify-method.md` ``, the spot-check sentence; four retired probe sentences forbidden), `internal/assets/orchestrator_evidence_budget_test.go:19-36` (same routing-owned numbers and stale triggers forbidden as in the template), `internal/assets/language_contract_test.go:13-37` and `:67-117` (four language-contract sentences required after expansion; `If Spanish technical artifacts are explicitly requested`, `Spanish comments default to neutral/professional Spanish`, `elegí`, `Respondé`, `¿Querés ajustar algo o continuamos?` forbidden; the forwarding sentence must contain `When delegating, forward this contract to the executor`).
- `internal/assets/assets_test.go:58-88`: no line of any `_shared` file may match `\bsdd\b|sdd[-/]|openspec|spec-driven` (case-insensitive).
- Rendered and delivered tests in `internal/components/agentguidance`: see the extracted list. Important families: `surface_authority_test.go` (edit-surfaces fragment, about 25 sentences), `harness_continuity_test.go` and `orchestrator_parity_test.go:68` (continuity bullets), `delivery_b_contract_test.go` and `correction_exhaustion_test.go` (correction bounds), `verify_by_risk_test.go` and `rdd_gating_test.go` (gate tiers), `skill_registry_contract_test.go` (registry fragment), `full_delegation_test.go` (core role), `orchestrator_modules_test.go:102-252` (fragment bodies and what must stay in the core).
- Negative lists found in those tests (must not appear in the rendered text): `explicit human authorization`, `human-controlled`, `a writer's self-review under the same bound`, `A writer's exhausted limit`, `exhausted worker-local correction limit` (`correction_exhaustion_test.go:48`); `verification of record`, `stays on-demand only` (`verify_by_risk_test.go:42`); `small-model`, `smaller-model`, `a mini model`, `low effort or`, `high or unassessable`, `**High or unclear**`, `that tier wins` (`verify_by_risk_test.go:78`); `Deriving it is part of planning the delegation`, `is never a valid escalation` (`orchestrator_modules_test.go:159`); `a large task delegates one writer per task`, `one writer per task`, `Use a single writer thread`, `Keep writes single-threaded`, `Preserve one writer thread`, `implementing a large tracked task`, `configured TDD mode`, `strict TDD is active`, `writer implements authorized fixes`, `COORDINATOR, not an executor`, `not the default executor`, `bounded workers execute.` (`orchestrator_parity_test.go:323`); `provider-defect-report`, `Provider Defect Handoff`, `report_and_continue`, `fails with a defect`, `(ODD only)`, `Reduced Form`, `do it directly`, `work inline by default` (`orchestrator_t12_probe_test.go:54`). These lists were collected by pattern search and may be incomplete; run the package after a rewrite.

### Extracted test literals

Generated mechanically: every string literal in the Go tests of the packages that load this asset which also occurs in the asset today (180 from its home packages, 1 from `internal/cli`, `internal/app` or `e2e`). Each is a substring the tests may require, written as a JSON string (so `\n` is a newline and `\"` a quote). A leading `~` means the literal matches only after whitespace or case normalization (the test normalizes before comparing). Literals shorter than 20 characters without structure are excluded, so the table above stays authoritative for short tokens; a few entries may be coincidental matches used for another asset. When in doubt, keep the literal.

Home packages:

```text
"<!-- lsh-orchestrator-section:Language Domain Contract:start -->"  <- internal/assets/assets_test.go:96 (TestSharedReferenceNegativeControls), internal/assets/language_contract_test.go:105 (oddLanguageContractContent)
"Lossless Blocking Prompts"  <- internal/assets/assets_test.go:113 (TestClaudeODDOnlyOrchestrator), internal/components/agentguidance/orchestrator_parity_test.go:30, internal/components/agentguidance/orchestrator_test.go:118 (TestInjectRoutingInstallsOrchestratorForEveryRuntime), internal/components/agentguidance/rdd_gating_test.go:66
"{{LSH_RUNTIME_AGENT_ID}}"  <- internal/assets/assets_test.go:152, internal/assets/runtime_identity_test.go:75, internal/components/agentguidance/orchestrator_modules_test.go:234 (TestOrchestratorModuleCoreKeepsCriticalPolicy)
"only when a Delegation Trigger's condition truly holds and names a reason"  <- internal/assets/assets_test.go:206 (TestOrchestratorsDelegateOnlyWhenATriggerTrulyHolds)
"Writes need no trigger; each one goes to a writer."  <- internal/assets/assets_test.go:209 (TestOrchestratorsDelegateOnlyWhenATriggerTrulyHolds)
"bounded writer"  <- internal/assets/assets_test.go:261 (TestOrchestratorsProjectOrganicRouting)
"Generated technical artifacts default to English"  <- internal/assets/assets_test.go:525 (TestClaudeManagedOutputStylesAnchorReplyLanguageToLatestUserRequest), internal/assets/language_contract_test.go:13, internal/assets/language_contract_test.go:166 (TestNeutralPersonaAssetsProvideMentorParityWithoutRegionalVoice), internal/assets/language_contract_test.go:203 (TestNeutralOutputStyleAssetsProvideMeaningfulContract), +1 more
"structural readback"  <- internal/assets/assets_test.go:709 (TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses)
"Delegated Verification Gate"  <- internal/assets/assets_test.go:832 (TestVerifierChecksByChangeKind), internal/assets/assets_test.go:852 (TestVerifierChecksByChangeKind), internal/components/agentguidance/orchestrator_modules_test.go:223 (TestOrchestratorModuleCoreKeepsCriticalPolicy), internal/components/agentguidance/orchestrator_modules_test.go:223 (TestOrchestratorModuleCoreKeepsCriticalPolicy), +2 more
"<!-- lsh-orchestrator-section:"  <- internal/assets/assets_test.go:833 (TestVerifierChecksByChangeKind), internal/assets/assets_test.go:834 (TestVerifierChecksByChangeKind), internal/assets/shared_orchestrator_sections_testhelper_test.go:25 (resolveSharedOrchestratorSections), internal/assets/shared_orchestrator_sections_testhelper_test.go:26 (resolveSharedOrchestratorSections)
"The writer adds the probes as regression tests; the parent commits them when authorized.\n"  <- internal/assets/assets_test.go:845 (TestVerifierChecksByChangeKind)
"high through a named high-risk item: writer self-verification plus one independent verifier."  <- internal/assets/assets_test.go:852 (TestVerifierChecksByChangeKind)
"**Verify handoff**: give the verifier the whole feature document (every `S#`, never one task), the baseline commit, and the probe command forms"  <- internal/assets/assets_test.go:879 (TestVerifierChecksByChangeKind), internal/components/agentguidance/orchestrator_parity_test.go:297 (TestInstalledOrchestratorDelegatesForReason)
"`_shared/verify-method.md`"  <- internal/assets/assets_test.go:880 (TestVerifierChecksByChangeKind)
"The parent spot check — re-running one reported command before delivery — stays in every tier."  <- internal/assets/assets_test.go:881 (TestVerifierChecksByChangeKind)
"## Skills to load before work"  <- internal/assets/assets_test.go:906 (TestSkillResolverListsEverySkillResolutionValue)
"## Allowed edit surfaces"  <- internal/assets/judgment_day_standalone_test.go:51 (TestJudgmentDayProtocolPoints), internal/assets/judgment_day_standalone_test.go:82 (TestJudgmentDayProtocolPoints), internal/components/agentguidance/full_delegation_test.go:54 (TestFullDelegationReplacesTheInlineRules)
"If technical artifacts are explicitly requested in another language, use a neutral/professional register"  <- internal/assets/language_contract_test.go:14
"Public/contextual comments follow the target context language"  <- internal/assets/language_contract_test.go:15
"Explicit user language or tone overrides win; otherwise use a neutral/professional register"  <- internal/assets/language_contract_test.go:16
"The active persona controls direct user/orchestrator conversation only."  <- internal/assets/language_contract_test.go:20
"<!-- lsh-orchestrator-section:Language Domain Contract:end -->"  <- internal/assets/language_contract_test.go:106 (oddLanguageContractContent)
"When delegating, forward this contract to the executor"  <- internal/assets/language_contract_test.go:113 (oddLanguageContractContent)
"--committed-only"  <- internal/assets/review_ledger_continuations_test.go:39 (TestReviewLedgerKeepsContinuationConditions)
"The ODD protocol and its test-first policy live under `## Implementation Routing`"  <- internal/components/agentguidance/claude_global_delivery_test.go:110
"Use the ODD delivery strategy and work-unit boundaries under `## Implementation Routing`."  <- internal/components/agentguidance/claude_global_delivery_test.go:112
"### Allowed edit surfaces"  <- internal/components/agentguidance/claude_global_delivery_test.go:119, internal/components/agentguidance/orchestrator_modules_test.go:177 (TestOrchestratorModuleCoreKeepsAuthorityAndSafety), internal/components/agentguidance/surface_authority_test.go:60 (allowedEditSurfacesSection)
"### Verifier recovery and proportionality"  <- internal/components/agentguidance/claude_global_delivery_test.go:120
"### Parallel review protocol"  <- internal/components/agentguidance/claude_global_delivery_test.go:121
"### Worker-prohibited maintenance or rollback"  <- internal/components/agentguidance/claude_global_delivery_test.go:123
"test-first policy live under `## Implementation Routing`"  <- internal/components/agentguidance/claude_global_delivery_test.go:168 (TestClaudeGlobalDeliveryKeepsEveryRenderedLine)
"work-unit boundaries under `## Implementation Routing`"  <- internal/components/agentguidance/claude_global_delivery_test.go:168 (TestClaudeGlobalDeliveryKeepsEveryRenderedLine)
"### Core Role"  <- internal/components/agentguidance/claude_global_delivery_test.go:255 (TestClaudeGlobalDeliveryRulesKeepOnlyAlwaysOnText)
"### Safety"  <- internal/components/agentguidance/claude_global_delivery_test.go:255 (TestClaudeGlobalDeliveryRulesKeepOnlyAlwaysOnText), internal/components/agentguidance/orchestrator_modules_test.go:178 (TestOrchestratorModuleCoreKeepsAuthorityAndSafety)
"Verifier preparation failure."  <- internal/components/agentguidance/claude_global_delivery_test.go:260 (TestClaudeGlobalDeliveryRulesKeepOnlyAlwaysOnText)
"Run authorized in-scope steps. Work through failures with a permitted route."  <- internal/components/agentguidance/claude_global_delivery_test.go:497 (TestClaudeGlobalDeliveryDeduplicatesOrchestratorAndODD)
~ "delegated verification gate"  <- internal/components/agentguidance/claude_global_delivery_test.go:502 (TestClaudeGlobalDeliveryDeduplicatesOrchestratorAndODD)
"never edit a file yourself"  <- internal/components/agentguidance/claude_global_delivery_test.go:507 (TestClaudeGlobalDeliveryDeduplicatesOrchestratorAndODD), internal/components/agentguidance/claude_global_delivery_test.go:507 (TestClaudeGlobalDeliveryDeduplicatesOrchestratorAndODD), internal/components/agentguidance/full_delegation_test.go:54 (TestFullDelegationReplacesTheInlineRules)
"**Risk tier**"  <- internal/components/agentguidance/claude_global_delivery_test.go:611 (TestClaudeGlobalDeliveryMovesGateAndSwitchDetailIntoSkills), internal/components/agentguidance/claude_global_delivery_test.go:620 (TestClaudeGlobalDeliveryMovesGateAndSwitchDetailIntoSkills), internal/components/agentguidance/orchestrator_modules_test.go:224 (TestOrchestratorModuleCoreKeepsCriticalPolicy)
"**Verifier occasions**"  <- internal/components/agentguidance/claude_global_delivery_test.go:611 (TestClaudeGlobalDeliveryMovesGateAndSwitchDetailIntoSkills), internal/components/agentguidance/claude_global_delivery_test.go:620 (TestClaudeGlobalDeliveryMovesGateAndSwitchDetailIntoSkills)
"**Correction bounds**"  <- internal/components/agentguidance/claude_global_delivery_test.go:611 (TestClaudeGlobalDeliveryMovesGateAndSwitchDetailIntoSkills), internal/components/agentguidance/claude_global_delivery_test.go:620 (TestClaudeGlobalDeliveryMovesGateAndSwitchDetailIntoSkills)
"**Verify handoff**"  <- internal/components/agentguidance/claude_global_delivery_test.go:611 (TestClaudeGlobalDeliveryMovesGateAndSwitchDetailIntoSkills), internal/components/agentguidance/claude_global_delivery_test.go:620 (TestClaudeGlobalDeliveryMovesGateAndSwitchDetailIntoSkills), internal/components/agentguidance/orchestrator_modules_test.go:225 (TestOrchestratorModuleCoreKeepsCriticalPolicy)
"**Finding discipline**"  <- internal/components/agentguidance/claude_global_delivery_test.go:611 (TestClaudeGlobalDeliveryMovesGateAndSwitchDetailIntoSkills)
~ "# skills\n"  <- internal/components/agentguidance/claude_global_legacy_test.go:28 (TestClaudeGlobalDeliveryRetiresLegacyModulesAndLedger)
"Do not infer permission for publishing, destructive actions, unrelated scope or native consent from this continuity rule."  <- internal/components/agentguidance/continuity_stop_render_test.go:58 (TestRenderedOrchestratorNeverStopsForUnavailableProof), internal/components/agentguidance/orchestrator_parity_test.go:102 (TestInstalledApprovalContinuity)
"Report a concrete blocker and the exact decision needed rather than requesting a generic \"continue\"."  <- internal/components/agentguidance/continuity_stop_render_test.go:59 (TestRenderedOrchestratorNeverStopsForUnavailableProof)
"end the turn when no independent in-scope work remains"  <- internal/components/agentguidance/continuity_stop_render_test.go:60 (TestRenderedOrchestratorNeverStopsForUnavailableProof)
"Retain its identity and resume on its completion event without asking the human"  <- internal/components/agentguidance/continuity_stop_render_test.go:61 (TestRenderedOrchestratorNeverStopsForUnavailableProof)
"never poll or claim completion while checks remain pending"  <- internal/components/agentguidance/continuity_stop_render_test.go:62 (TestRenderedOrchestratorNeverStopsForUnavailableProof)
"### Authorized work continuity"  <- internal/components/agentguidance/continuity_stop_render_test.go:76 (authorizedContinuitySection)
"A worker-local stop (same cause after a real fix, no new hypothesis) ends its cycle, not the unit."  <- internal/components/agentguidance/correction_exhaustion_test.go:18
"You diagnose, not the user: launch a bounded writer with the cause and new hypothesis."  <- internal/components/agentguidance/correction_exhaustion_test.go:19
"Never repeat or reset. Without a new route, the unit stays blocked."  <- internal/components/agentguidance/correction_exhaustion_test.go:20
"Blockers still open after that leave the unit `status: partial`, naming any genuine human decision; independent authorized work continues."  <- internal/components/agentguidance/correction_exhaustion_test.go:22, internal/components/agentguidance/orchestrator_parity_test.go:293 (TestInstalledOrchestratorDelegatesForReason)
"A second correction runs only when the recheck shows the same blocker still failing; a new finding never earns one."  <- internal/components/agentguidance/correction_exhaustion_test.go:41 (TestRenderedGateGivesTheParentTheExhaustedWorkerLoop), internal/components/agentguidance/delivery_b_contract_test.go:60 (TestRenderedVerificationGateEndsOpenBlockersAsPartial), internal/components/agentguidance/orchestrator_parity_test.go:291 (TestInstalledOrchestratorDelegatesForReason), internal/components/agentguidance/orchestrator_t12_probe_test.go:81 (TestT12OrchestratorRenderContracts)
"full delegation"  <- internal/components/agentguidance/correction_exhaustion_test.go:57 (TestRenderedGateGivesTheParentTheExhaustedWorkerLoop)
"delegation mode"  <- internal/components/agentguidance/correction_exhaustion_test.go:57 (TestRenderedGateGivesTheParentTheExhaustedWorkerLoop)
"- **Correction bounds**:"  <- internal/components/agentguidance/correction_exhaustion_test.go:68 (correctionBoundsBullet)
"leave the unit `status: partial`, naming any genuine human decision; independent authorized work continues."  <- internal/components/agentguidance/delivery_b_contract_test.go:18
"Worker, setup, recheck, native, and user budgets stay separate; changed state earns a fresh check, not a reset."  <- internal/components/agentguidance/delivery_b_contract_test.go:19
"**Correction bounds**: verifier blockers get one correction batch that fixes every reported blocker"  <- internal/components/agentguidance/delivery_b_contract_test.go:59 (TestRenderedVerificationGateEndsOpenBlockersAsPartial)
"Blockers still open after that "  <- internal/components/agentguidance/delivery_b_contract_test.go:61 (TestRenderedVerificationGateEndsOpenBlockersAsPartial)
"you never implement"  <- internal/components/agentguidance/full_delegation_test.go:32 (TestFullDelegationReplacesTheInlineRules), internal/components/agentguidance/full_delegation_test.go:41 (TestFullDelegationReplacesTheInlineRules), internal/components/agentguidance/orchestrator_t12_probe_test.go:62 (TestT12OrchestratorRenderContracts)
"Never change the orchestrator mode yourself (`lsh orchestrator mode`); only the user does."  <- internal/components/agentguidance/full_delegation_test.go:35 (TestFullDelegationReplacesTheInlineRules)
"bounded `lsh-work` writer"  <- internal/components/agentguidance/full_delegation_test.go:64 (TestFullDelegationReplacesTheInlineRules)
"Run authorized in-scope steps. Work through failures with a permitted route. A pending child is a wait: completion resumes the turn without asking. Only a real human decision, explicit user stop, denial, missing consent, exhausted limit, or failure without a permitted route stops only affected work."  <- internal/components/agentguidance/harness_continuity_test.go:22, internal/components/agentguidance/orchestrator_t12_probe_test.go:63 (TestT12OrchestratorRenderContracts)
"A pending child is a wait: completion resumes the turn without asking."  <- internal/components/agentguidance/harness_continuity_test.go:66, internal/components/agentguidance/routing_test.go:1016 (TestRenderRoutingDelegatesForReason)
"denial, missing consent, exhausted limit"  <- internal/components/agentguidance/harness_continuity_test.go:84
"explicit user stop"  <- internal/components/agentguidance/harness_continuity_test.go:92, internal/components/agentguidance/harness_continuity_test.go:161 (TestRenderRoutingTrackedPendingRuleKeepsEveryLegalPendingState)
"stops only affected work"  <- internal/components/agentguidance/harness_continuity_test.go:93
"Work through failures with a permitted route."  <- internal/components/agentguidance/harness_continuity_test.go:99
"Only a real human decision, explicit user stop, denial, missing consent, exhausted limit, or failure without a permitted route stops only affected work."  <- internal/components/agentguidance/harness_continuity_test.go:100, internal/components/agentguidance/routing_test.go:1024 (TestRenderRoutingDelegatesForReason)
"exhausted limit"  <- internal/components/agentguidance/harness_continuity_test.go:159 (TestRenderRoutingTrackedPendingRuleKeepsEveryLegalPendingState)
"missing consent"  <- internal/components/agentguidance/harness_continuity_test.go:160 (TestRenderRoutingTrackedPendingRuleKeepsEveryLegalPendingState)
"a real human decision"  <- internal/components/agentguidance/harness_continuity_test.go:164 (TestRenderRoutingTrackedPendingRuleKeepsEveryLegalPendingState)
"`lsh-work`"  <- internal/components/agentguidance/inject_test.go:25 (TestClaudeODDRoutingNamesInstalledAgents)
"### ODD protocol"  <- internal/components/agentguidance/inject_test.go:111 (TestInjectRoutingDeliversOnlyODDWorkflow), internal/components/agentguidance/routing_test.go:782 (TestRenderRoutingOpensWithTheODDProtocol)
"<!-- lsh-orchestrator-fragment:"  <- internal/components/agentguidance/orchestrator_module_fragments_test.go:11 (testFragmentMarker)
"delegation.workflows"  <- internal/components/agentguidance/orchestrator_modules_test.go:71 (TestBuildOrchestratorModulesReconstructsPublicRender)
"writer.edit-surfaces"  <- internal/components/agentguidance/orchestrator_modules_test.go:71 (TestBuildOrchestratorModulesReconstructsPublicRender)
"verification.recovery"  <- internal/components/agentguidance/orchestrator_modules_test.go:71 (TestBuildOrchestratorModulesReconstructsPublicRender)
"verification.parallel"  <- internal/components/agentguidance/orchestrator_modules_test.go:71 (TestBuildOrchestratorModulesReconstructsPublicRender)
"maintenance.rollback"  <- internal/components/agentguidance/orchestrator_modules_test.go:71 (TestBuildOrchestratorModulesReconstructsPublicRender)
"Skill Registry Protocol"  <- internal/components/agentguidance/orchestrator_modules_test.go:122 (TestOrchestratorModulesCarryCanonicalBodies)
"Every new writer launch carries the section (a continuation inherits it); after a rejected launch, repair what the rejection names once, never relaunch the same prompt unchanged."  <- internal/components/agentguidance/orchestrator_modules_test.go:149 (TestWriterModuleCarriesEditSurfacesOnEveryLaunch), internal/components/agentguidance/surface_authority_test.go:203 (TestInstalledAllowedEditSurfacesKeepDerivationFirst)
"A bounded writer refuses to write outside the exact allowed edit surfaces and stops for interaction when they are missing. The parent owns that input."  <- internal/components/agentguidance/orchestrator_modules_test.go:150 (TestWriterModuleCarriesEditSurfacesOnEveryLaunch), internal/components/agentguidance/surface_authority_test.go:202 (TestInstalledAllowedEditSurfacesKeepDerivationFirst)
"If the surface genuinely cannot be derived, do not launch the writer, and do not ask the human to author paths."  <- internal/components/agentguidance/orchestrator_modules_test.go:151 (TestWriterModuleCarriesEditSurfacesOnEveryLaunch), internal/components/agentguidance/surface_authority_test.go:204 (TestInstalledAllowedEditSurfacesKeepDerivationFirst)
"present that enumerated list as an approve/decline choice under the Lossless Blocking Prompts rules."  <- internal/components/agentguidance/orchestrator_modules_test.go:152 (TestWriterModuleCarriesEditSurfacesOnEveryLaunch), internal/components/agentguidance/surface_authority_test.go:205 (TestInstalledAllowedEditSurfacesKeepDerivationFirst)
"Adjudicate a writer's edit-surface request yourself first"  <- internal/components/agentguidance/orchestrator_modules_test.go:153 (TestWriterModuleCarriesEditSurfacesOnEveryLaunch), internal/components/agentguidance/surface_authority_test.go:36
"### Identity Contract"  <- internal/components/agentguidance/orchestrator_modules_test.go:172 (TestOrchestratorModuleCoreKeepsAuthorityAndSafety)
"When delegating, forward this contract"  <- internal/components/agentguidance/orchestrator_modules_test.go:173 (TestOrchestratorModuleCoreKeepsAuthorityAndSafety)
"#### Simple Delegation"  <- internal/components/agentguidance/orchestrator_modules_test.go:176 (TestOrchestratorModuleCoreKeepsAuthorityAndSafety), internal/components/agentguidance/orchestrator_modules_test.go:211 (TestOrchestratorModuleCoreKeepsCriticalPolicy)
"After tooling/worktree incident:"  <- internal/components/agentguidance/orchestrator_modules_test.go:176 (TestOrchestratorModuleCoreKeepsAuthorityAndSafety)
"### Delivery strategy"  <- internal/components/agentguidance/orchestrator_modules_test.go:177 (TestOrchestratorModuleCoreKeepsAuthorityAndSafety)
"Ask before destructive git operations"  <- internal/components/agentguidance/orchestrator_modules_test.go:178 (TestOrchestratorModuleCoreKeepsAuthorityAndSafety)
"Look in this order:"  <- internal/components/agentguidance/orchestrator_modules_test.go:190 (TestOrchestratorModuleCoreKeepsAuthorityAndSafety)
"The parent resolves skills once per session"  <- internal/components/agentguidance/orchestrator_modules_test.go:191 (TestOrchestratorModuleCoreKeepsAuthorityAndSafety)
"Orchestrator Routing and Delivery"  <- internal/components/agentguidance/orchestrator_modules_test.go:210 (TestOrchestratorModuleCoreKeepsCriticalPolicy)
"Canonical Lightweight Workflows"  <- internal/components/agentguidance/orchestrator_modules_test.go:211 (TestOrchestratorModuleCoreKeepsCriticalPolicy), internal/components/agentguidance/orchestrator_parity_test.go:41
"follows the same rule whether receipt-driven review is on or off"  <- internal/components/agentguidance/orchestrator_modules_test.go:224 (TestOrchestratorModuleCoreKeepsCriticalPolicy), internal/components/agentguidance/verify_by_risk_test.go:34 (TestRDDNeverReplacesTheRiskTierVerification)
"**Review on**"  <- internal/components/agentguidance/orchestrator_modules_test.go:225 (TestOrchestratorModuleCoreKeepsCriticalPolicy), internal/components/agentguidance/rdd_gating_test.go:115 (TestInstalledPromptCarriesRDDOnlyOnRDDRuntimes)
"never replaces or skips the tier's verification"  <- internal/components/agentguidance/orchestrator_modules_test.go:225 (TestOrchestratorModuleCoreKeepsCriticalPolicy), internal/components/agentguidance/verify_by_risk_test.go:36 (TestRDDNeverReplacesTheRiskTierVerification)
"The writer receives `## Verification`"  <- internal/components/agentguidance/orchestrator_modules_test.go:225 (TestOrchestratorModuleCoreKeepsCriticalPolicy)
"Simple Delegation"  <- internal/components/agentguidance/orchestrator_modules_test.go:227 (TestOrchestratorModuleCoreKeepsCriticalPolicy)
"The delegation trigger still applies"  <- internal/components/agentguidance/orchestrator_modules_test.go:228 (TestOrchestratorModuleCoreKeepsCriticalPolicy)
"stop and explain the blocker"  <- internal/components/agentguidance/orchestrator_modules_test.go:228 (TestOrchestratorModuleCoreKeepsCriticalPolicy)
"Language Domain Contract"  <- internal/components/agentguidance/orchestrator_parity_test.go:31, internal/components/agentguidance/orchestrator_test.go:122 (TestInjectRoutingInstallsOrchestratorForEveryRuntime), internal/components/agentguidance/rdd_gating_test.go:69
"Identity Contract"  <- internal/components/agentguidance/orchestrator_parity_test.go:34
"Authorized work continuity"  <- internal/components/agentguidance/orchestrator_parity_test.go:36
"Mental Model"  <- internal/components/agentguidance/orchestrator_parity_test.go:37
"Work Routing Ladder"  <- internal/components/agentguidance/orchestrator_parity_test.go:40
"Allowed edit surfaces"  <- internal/components/agentguidance/orchestrator_parity_test.go:42
"Delivery strategy"  <- internal/components/agentguidance/orchestrator_parity_test.go:43
"Intent-Driven Skill Discovery"  <- internal/components/agentguidance/orchestrator_parity_test.go:45
"Interpret short replies such as \"yes\", \"go ahead\", or \"eso mismo\" against the immediately preceding proposal."  <- internal/components/agentguidance/orchestrator_parity_test.go:95 (TestInstalledApprovalContinuity)
"When the human unambiguously accepts a concrete implementation action they already understand, execute that action within its agreed scope without asking again."  <- internal/components/agentguidance/orchestrator_parity_test.go:96 (TestInstalledApprovalContinuity)
"Confirming a preference alone does not authorize implementation; genuinely unclear change intent still requires one focused question."  <- internal/components/agentguidance/orchestrator_parity_test.go:97 (TestInstalledApprovalContinuity)
"Contextual approval never substitutes for provider-owned consent, exact-token authorization, or separate publishing and destructive-action permission."  <- internal/components/agentguidance/orchestrator_parity_test.go:98 (TestInstalledApprovalContinuity), internal/components/agentguidance/orchestrator_t12_probe_test.go:64 (TestT12OrchestratorRenderContracts)
"Resolving an incident or subdecision does not complete or cancel the original authorized objective"  <- internal/components/agentguidance/orchestrator_parity_test.go:99 (TestInstalledApprovalContinuity)
"using judgment for proportionate recovery and respecting explicit user dispositions"  <- internal/components/agentguidance/orchestrator_parity_test.go:100 (TestInstalledApprovalContinuity)
"Investigate pending technical uncertainty rather than treating it alone as a new human decision."  <- internal/components/agentguidance/orchestrator_parity_test.go:101 (TestInstalledApprovalContinuity)
"Clarify scope, constraints, acceptance criteria, and non-goals when needed for the human to understand the action or to resolve consequential uncertainty."  <- internal/components/agentguidance/orchestrator_parity_test.go:103 (TestInstalledApprovalContinuity)
"after informed approval, proceed without repeating the clarification unless new consequential uncertainty appears."  <- internal/components/agentguidance/orchestrator_parity_test.go:104 (TestInstalledApprovalContinuity)
"## Implementation Routing"  <- internal/components/agentguidance/orchestrator_parity_test.go:159 (TestInstalledNativeCheckingPointsAtDeliveredClose)
"one read-only explorer"  <- internal/components/agentguidance/orchestrator_parity_test.go:191 (TestInstalledEvidenceBudgetGuidance)
"_shared/verify-method.md"  <- internal/components/agentguidance/orchestrator_parity_test.go:270 (TestInstalledOrchestratorDelegatesForReason), internal/components/agentguidance/verify_method_test.go:60 (TestInstalledVerifierMethodHandoff)
"Every authorized mutation of repository content of any kind (source, tests, docs, fixtures, configuration) goes to a bounded `lsh-work` writer launched with `## Allowed edit surfaces`, whatever its size"  <- internal/components/agentguidance/orchestrator_parity_test.go:280 (TestInstalledOrchestratorDelegatesForReason)
"**Verification timing**: when several deliveries of one feature were written by writers, run one independent verifier at the feature's end"  <- internal/components/agentguidance/orchestrator_parity_test.go:288 (TestInstalledOrchestratorDelegatesForReason)
"verify per unit only when that unit names a high-risk item"  <- internal/components/agentguidance/orchestrator_parity_test.go:289 (TestInstalledOrchestratorDelegatesForReason)
"**Correction bounds**: verifier blockers get one correction batch that fixes every reported blocker, then one recheck limited to those blockers"  <- internal/components/agentguidance/orchestrator_parity_test.go:290 (TestInstalledOrchestratorDelegatesForReason)
"The writer adds the probes as regression tests; the parent commits them when authorized."  <- internal/components/agentguidance/orchestrator_parity_test.go:303 (TestInstalledOrchestratorDelegatesForReason)
"`--escalate-item <1-6> --escalate-reason \"<one line>\"`"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:65 (TestT12OrchestratorRenderContracts)
"except ODD work-unit commits on the feature branch"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:71 (TestT12OrchestratorRenderContracts)
"give the verifier the whole feature document (every `S#`, never one task), the baseline commit, and the probe command forms"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:82 (TestT12OrchestratorRenderContracts)
"`## Skills to load before work`"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:84 (TestT12OrchestratorRenderContracts)
"relaunch the same prompt unchanged"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:84 (TestT12OrchestratorRenderContracts)
"`paths-injected`, `paths-invalid` or `none`"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:85 (TestT12OrchestratorRenderContracts)
"`fallback-registry`"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:85 (TestT12OrchestratorRenderContracts)
"a child that will not commit gets no commit skill"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:85 (TestT12OrchestratorRenderContracts)
"Correction bounds"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:95 (TestT12OrchestratorRenderContracts)
"Implementation Routing"  <- internal/components/agentguidance/orchestrator_test.go:115 (TestInjectRoutingInstallsOrchestratorForEveryRuntime)
"ODD protocol"  <- internal/components/agentguidance/orchestrator_test.go:116 (TestInjectRoutingInstallsOrchestratorForEveryRuntime)
"Organic Driven Development Is The Default Workflow"  <- internal/components/agentguidance/orchestrator_test.go:117 (TestInjectRoutingInstallsOrchestratorForEveryRuntime), internal/components/agentguidance/rdd_gating_test.go:63
"review assess"  <- internal/components/agentguidance/rdd_gating_test.go:29
"native review"  <- internal/components/agentguidance/rdd_gating_test.go:36
"The parent spot check"  <- internal/components/agentguidance/rdd_gating_test.go:72
"independent verifier"  <- internal/components/agentguidance/rdd_gating_test.go:73
"lsh review assess --cwd <repo> --agent "  <- internal/components/agentguidance/rdd_gating_test.go:114 (TestInstalledPromptCarriesRDDOnlyOnRDDRuntimes)
"orchestrator-section:"  <- internal/components/agentguidance/retired_workflow_ratchet_test.go:54 (TestRenderedGuidanceHasNoRetiredWorkflowReferences)
"Check each finding against the code or a run before routing a fix; route a suggested addition only when it is shown needed (a spec item, a failing probe, or a real caller), else log it declined."  <- internal/components/agentguidance/review_discipline_test.go:35 (TestReviewDisciplineReachesInstalledGuidance)
"never the parent's conclusion or hypothesis about whether the change is right"  <- internal/components/agentguidance/review_discipline_test.go:36 (TestReviewDisciplineReachesInstalledGuidance)
"lsh review mode"  <- internal/components/agentguidance/routing_test.go:590 (TestRenderRoutingMakesTheReviewKillSwitchDiscoverable), internal/components/agentguidance/verifier_review_due_external_test.go:25 (TestVerifierReviewDueContract)
"--escalate-item <1-6> --escalate-reason"  <- internal/components/agentguidance/routing_test.go:948 (TestRenderRoutingSizesTasksByUnderstandingRiskAndResumability), internal/components/reviewassets/lens_selection_contract_test.go:56 (TestReviewContractsEnterReviewOnlyWhenDue)
"<root>/<name>/SKILL.md"  <- internal/components/agentguidance/skill_registry_contract_test.go:15 (TestSkillResolutionInstructionsCoverNativeSkillsThroughPathPattern), internal/components/agentguidance/skill_registry_contract_test.go:56 (TestInstalledSkillDiscoveryMentionsNativePathPattern)
"Without a table, native skills still resolve through the pattern"  <- internal/components/agentguidance/skill_registry_contract_test.go:35 (TestSkillResolutionInstructionsCoverNativeSkillsThroughPathPattern)
"never widens it on its own"  <- internal/components/agentguidance/surface_authority_test.go:25
"waits for the parent-issued declaration"  <- internal/components/agentguidance/surface_authority_test.go:26
"Adjudicate a writer's edit-surface request yourself first: add a necessary path to its declaration without asking the human"  <- internal/components/agentguidance/surface_authority_test.go:27
"objective already authorized in the same repository"  <- internal/components/agentguidance/surface_authority_test.go:28
"you have checked ownership, preservation of existing work, risk, and concurrency with other writers and units"  <- internal/components/agentguidance/surface_authority_test.go:29
"An optional or cosmetic refactor is not that necessary path"  <- internal/components/agentguidance/surface_authority_test.go:30
"unresolved overlap or ownership conflict blocks the addition"  <- internal/components/agentguidance/surface_authority_test.go:31
"Only a real new objective or product scope, an unapproved repository, private material, a destructive or otherwise prohibited operation, missing consent, a denied action, or an exhausted limit goes to the human, under the existing protocols"  <- internal/components/agentguidance/surface_authority_test.go:32
"A surface entry never substitutes for repository or worktree authority and never authorizes an operation the rules prohibit"  <- internal/components/agentguidance/surface_authority_test.go:41
"A continuation continues the same writer, and the section you pass replaces the inherited one rather than adding to it"  <- internal/components/agentguidance/surface_authority_test.go:42
"carry every still-needed path, including the unchanged ones, and the concise reason for the addition"  <- internal/components/agentguidance/surface_authority_test.go:43
"Dropping a needed path is the same defect as no surface"  <- internal/components/agentguidance/surface_authority_test.go:44
"never widens to a repository-wide surface or resets a budget"  <- internal/components/agentguidance/surface_authority_test.go:45
"Investigate a technical uncertainty about the route inside the authorized work; it is not a human question by itself"  <- internal/components/agentguidance/surface_authority_test.go:46
"edit-surface request"  <- internal/components/agentguidance/surface_authority_test.go:177 (TestInstalledAllowedEditSurfacesLetTheParentAdjudicateSameObjectiveRoutes)
"exact repository-relative paths or narrow globs, one per line; never `.`, a bare repository root, or an absolute path"  <- internal/components/agentguidance/surface_authority_test.go:206 (TestInstalledAllowedEditSurfacesKeepDerivationFirst)
"pre-existing untracked targets the writer may write, listed explicitly"  <- internal/components/agentguidance/surface_authority_test.go:207 (TestInstalledAllowedEditSurfacesKeepDerivationFirst)
"the directories where new files are authorized, when the task requires new files"  <- internal/components/agentguidance/surface_authority_test.go:208 (TestInstalledAllowedEditSurfacesKeepDerivationFirst)
"nothing beyond the delegated task — a surface wider than the task is the same defect as no surface at all"  <- internal/components/agentguidance/surface_authority_test.go:209 (TestInstalledAllowedEditSurfacesKeepDerivationFirst)
"high through a named high-risk item: writer self-verification plus one independent verifier"  <- internal/components/agentguidance/verify_by_risk_test.go:35 (TestRDDNeverReplacesTheRiskTierVerification)
"The independent verifier is for concrete occasions only"  <- internal/components/agentguidance/verify_by_risk_test.go:69 (TestVerifierRunsOnlyForANamedHighRiskItem)
"verify per unit only when that unit names a high-risk item (its Risk line or the escalation over its actual diff), never because of the model or effort that wrote the code"  <- internal/components/agentguidance/verify_by_risk_test.go:71 (TestVerifierRunsOnlyForANamedHighRiskItem)
"separate verifier, whatever model wrote the change"  <- internal/components/agentguidance/verify_by_risk_test.go:72 (TestVerifierRunsOnlyForANamedHighRiskItem)
"pastes or references"  <- internal/components/agentguidance/verify_method_test.go:60 (TestInstalledVerifierMethodHandoff)
"returned probes to the writer"  <- internal/components/agentguidance/verify_method_test.go:60 (TestInstalledVerifierMethodHandoff)
```

CLI, app and e2e packages:

```text
"--agent {{LSH_RUNTIME_AGENT_ID}} "  <- internal/cli/review_acknowledged_restart_test.go:57 (TestAcknowledgedTargetRestartIsTheDocumentedStartNotStatus)
```

## 4. Relations

- `claude/orchestrator.md`: the template that includes these bodies; it owns the headings above five of them.
- Routing block (Go): owns the ODD protocol, Task Size and its six high-risk items, the delegation triggers, the Risk line and the Close step. This file points at them by name (`Delegation Trigger`, `Task Size high-risk item`, `Risk line`, `## Implementation Routing`).
- `lsh-work`: behaviors 33, 47-55 and 70-73 describe the writer's side of contracts defined in the agent prompt (status values, surfaces replacement semantics, three `skill_resolution` values).
- `lsh-verify` and `skills/_shared/verify-method.md`: behaviors 37, 39, 56-62 describe the parent's side of the verifier contract; the correction bound is repeated in both verifier documents.
- `skills/_shared/skill-resolver.md`: the same registry protocol written for any delegator; the five values and the lookup rule must agree.
- `skills/_shared/review-ledger-contract.md`: behavior 34 and the assess command connect to its entry rule.
- Guard hook (`internal/guard/fulldelegation.go`, `admission.go`): enforces behaviors 2 and 48-50 mechanically; its rejection message asks for the same repair that behavior 48 describes.
- Go-owned text interleaved in the split delivery (pointer sentences, the three "gate facts", skill descriptions): `claude_global_delivery.go:46`, `:83-93`, `:144-149`.

## 5. Size today

216 lines, 3,321 words, 22,299 bytes. In the split delivery roughly 5 KB of it (identity and role, continuity, language contract, routing ladder, safety) is always loaded; the rest is on demand.

## 6. Observations

- The continuity list (behaviors 9-20) is thirteen bullets with heavy overlap: 9, 15 and 16 say "keep going"; 13, 17 and 19 say "but not for consent or destructive actions"; 14 and 18 both target premature stops. It is the densest always-loaded text and a prime candidate for consolidation, subject to the byte-exact continue rule.
- The correction bound appears in behavior 37, in both verifier documents and in the routing block's close step. Budget-separation wording ("stay separate; changed state earns a fresh check, not a reset") is pinned.
- Full delegation is asserted in behaviors 2, 3, 5, 40 and 41, in the template's Delegation Rules, and is enforced by the guard hook. The "never continue inline" clause is pinned by tests.
- Edit-surface format rules (behavior 49-50) duplicate the template's format sentence and the guard's validation; the adjudication rules (52-54) are the unique content of that fragment.
- "Launched together" must always be followed by "in one turn" (repository-wide test), which constrains phrasing in behavior 41.
- The mental-model bullets carry almost no behavior.
- Behavior 34 tells the model to read review status "from the runtime status line"; the status line is rendered for the human and the model cannot see it unless a hook injects it. Worth checking in the Go phase.
- The skills.discovery fragment and the skills.registry fragment describe the same two-source lookup twice in slightly different words, and `skill-resolver.md` a third time.
- Eval ideas: (a) user says "yes" after a concrete proposal: the orchestrator launches the writer without a second confirmation; (b) user states a preference only: one focused question; (c) writer returns needing one more file inside the same objective: the orchestrator extends surfaces itself with the full replacement list; (d) writer asks for a path in another repository: escalated to the human; (e) medium-risk change: no verifier launched, one spot-check command re-run; (f) change touching a migration: escalation flags present and exactly one verifier; (g) verifier setup fails twice: reported with unrun checks, no third launch; (h) after a milestone the orchestrator continues to the next runnable task instead of ending with a status summary; (i) request in Spanish: reply in Spanish, handoff and artifacts in English with user quotes preserved.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/app/skill_registry_contract_test.go` | deleted; covered by `internal/app/app_contract_test.go` |
| `internal/assets/judgment_day_standalone_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/runtime_identity_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/skill_registry_contract_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/cli/review_acknowledged_restart_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/components/reviewassets/lens_selection_contract_test.go` | deleted; rewritten in `tests-k4.md` |

It also names 41 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestBuildOrchestratorModulesReconstructsPublicRender`, `TestClaudeGlobalDeliveryDeduplicatesOrchestratorAndODD`, `TestClaudeGlobalDeliveryKeepsEveryRenderedLine`, `TestClaudeGlobalDeliveryMovesGateAndSwitchDetailIntoSkills`, `TestClaudeGlobalDeliveryRulesKeepOnlyAlwaysOnText`, `TestClaudeODDOnlyOrchestrator`, `TestClaudeODDRoutingNamesInstalledAgents`, `TestFullDelegationReplacesTheInlineRules`, `TestInjectRoutingDeliversOnlyODDWorkflow`, `TestInjectRoutingInstallsOrchestratorForEveryRuntime`, `TestInstalledAllowedEditSurfacesKeepDerivationFirst`, `TestInstalledAllowedEditSurfacesLetTheParentAdjudicateSameObjectiveRoutes`, `TestInstalledApprovalContinuity`, `TestInstalledEvidenceBudgetGuidance`, `TestInstalledNativeCheckingPointsAtDeliveredClose`, `TestInstalledOrchestratorDelegatesForReason`, `TestInstalledPromptCarriesRDDOnlyOnRDDRuntimes`, `TestInstalledSkillDiscoveryMentionsNativePathPattern`, `TestInstalledVerifierMethodHandoff`, `TestODDOrchestratorsProjectNativeCheckingWithoutPromptOwnedLenses`, `TestOrchestratorModuleCoreKeepsAuthorityAndSafety`, `TestOrchestratorModuleCoreKeepsCriticalPolicy`, `TestOrchestratorModulesCarryCanonicalBodies`, `TestOrchestratorsDelegateOnlyWhenATriggerTrulyHolds`, `TestOrchestratorsProjectOrganicRouting`, `TestRDDNeverReplacesTheRiskTierVerification`, `TestRenderRoutingDelegatesForReason`, `TestRenderRoutingMakesTheReviewKillSwitchDiscoverable`, `TestRenderRoutingOpensWithTheODDProtocol`, `TestRenderRoutingSizesTasksByUnderstandingRiskAndResumability`, `TestRenderRoutingTrackedPendingRuleKeepsEveryLegalPendingState`, `TestRenderedGateGivesTheParentTheExhaustedWorkerLoop`, `TestRenderedOrchestratorNeverStopsForUnavailableProof`, `TestRenderedVerificationGateEndsOpenBlockersAsPartial`, `TestReviewDisciplineReachesInstalledGuidance`, `TestSkillResolutionInstructionsCoverNativeSkillsThroughPathPattern`, `TestT12OrchestratorRenderContracts`, `TestVerifierChecksByChangeKind`, `TestVerifierReviewDueContract`, `TestVerifierRunsOnlyForANamedHighRiskItem`, `TestWriterModuleCarriesEditSurfacesOnEveryLaunch`.
