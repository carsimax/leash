# Spec: persistence contract for organic work

Source asset: `internal/assets/skills/_shared/persistence-contract.md`

## 1. Role

- Reader: the orchestrator (or a skill acting as one) when work may need to survive a lost session, or when it hands a unit to a worker. It decides what is written, where and when; naming and location details are delegated to `engram-convention.md`.
- Installed verbatim to `~/.claude/skills/_shared/persistence-contract.md` (`internal/components/skills/support.go:114-130`).
- Loaded on demand, by path. No installed prompt other than the `_shared` README and `engram-convention.md` points at it; the default install delivers the equivalent rules through the routing block and the `lsh-odd-feature-tracking` skill (both Go text).

## 2. Required behaviors

Small versus substantial work:

1. Small work leaves no durable artifact; the reply is the record.
2. Substantial work gets a task document before the first source write, plus its mirror in Engram. The document records objective, scope, constraints, task IDs, acceptance checks, progress and the next step.
3. Read-only work creates no planning artifact.
4. The document and the mirror are recovery copies; neither one approves anything.
5. Each write is read back with the normal read tool, because the two writes are not atomic. The model does not author comparison or reconciliation scripts or gates; the readback already gives what they would.
6. After a partial or failed sync, it checks which writes already applied and continues from that state; replaying an applied write duplicates it.
7. The document is the source of truth. A mirror that differs from the document just written is refreshed from it and never blocks work.
8. Mirror cadence: refreshed once per task transition (a task starts, finishes, is blocked, reopened or dropped), on a material plan change, and at close. Notes and evidence added in between go to the document only and reach the mirror at the next refresh. Reason: cheap mirror writes and a readable history.
9. If Engram is unavailable: keep the local document, mark the mirror pending, carry on with any independent safe work.
10. If a local write looks unsafe: keep what is already there and report the problem.
11. On resume: fetch the full observation (search results are truncated), read the document, and reconcile the two before changing either. Conflicts and historical user data are kept.

Delegated work:

12. The parent hands the worker four things: the allowed edit surfaces; the document locator; the applicable test-first policy and runner from the routing block; the exact verification commands.
13. The worker reads the document first, stays inside the surfaces it was given, reports the checks it ran, and may save a significant discovery to memory.
14. The parent reconciles the document after each task transition. A ticked task box records progress; it is not review authority.
15. Skills reach the worker through the skills handoff section (pointer to `skill-resolver.md`).

Safe writes and response order:

16. Read the document, merge the change, then write the complete document; claim a write succeeded only after reading it back.
17. End each turn with a text handoff; a memory tool result is bookkeeping, not a reply.
18. A worker leaves the parent's session open; closing it belongs to the parent.
19. Research stays in the conversation unless the user asks to persist it; a failed write is reported.
20. Native review is a separate process from persistence; this contract neither starts nor replaces it.

## 3. Fixed elements

Seven sentences are required verbatim (substring) by `internal/assets/assets_test.go:773-818`:

| Pinned sentence (see extracted list for exact text) | Guards against |
|---|---|
| ``the applicable test-first policy and runner from `## Implementation Routing` `` | forwarding a "strict TDD mode" instead of the routing policy |
| the plain-readback sentence pair (behavior 5) | inviting reconciliation scripts |
| the partial-sync sentence pair (behavior 6) | replaying an applied write |
| the source-of-truth sentence pair (behavior 7) | treating a differing mirror as a blocker |
| the mirror-cadence sentence pair (behavior 8) | refreshing the mirror on every note |
| the Engram-unavailable sentence (behavior 9) | stopping when memory is down |
| the resume sentence (behavior 11, first sentence) | trusting truncated search previews |

Other elements:

- Must NOT contain `TDD mode` or `strict TDD` (`assets_test.go:797`, `:810`).
- `## Skills to load before work` and `## Implementation Routing` are heading names owned elsewhere; keep them exact when mentioned.
- Required in the shared inventory (`assets_test.go:671`; `internal/cli/sdd_retirement_collateral_test.go:30`).
- No line matching `\bsdd\b|sdd[-/]|openspec|spec-driven` (`assets_test.go:58-88`). Repository-wide guards from `lsh-explore.md` section 3 apply.
- H1 and section headings are not tested.

### Extracted test literals

Generated mechanically: every string literal in the Go tests of the packages that load this asset which also occurs in the asset today (18 from its home packages, 0 from `internal/cli`, `internal/app` or `e2e`). Each is a substring the tests may require, written as a JSON string (so `\n` is a newline and `\"` a quote). A leading `~` means the literal matches only after whitespace or case normalization (the test normalizes before comparing). Literals shorter than 20 characters without structure are excluded, so the table above stays authoritative for short tokens; a few entries may be coincidental matches used for another asset. When in doubt, keep the literal.

Home packages:

```text
"engram-convention.md"  <- internal/assets/assets_test.go:671 (TestEmbeddedAssetCount)
"the applicable test-first policy and runner from `## Implementation Routing`"  <- internal/assets/assets_test.go:784 (TestDelegationSkillsDelegateForReasonAndForwardTestDiscipline), internal/components/agentguidance/claude_global_delivery_test.go:108, internal/components/agentguidance/orchestrator_parity_test.go:295 (TestInstalledOrchestratorDelegatesForReason)
"Read each write back with the normal read tool, because the two writes are not atomic. Comparison or reconciliation scripts and gates add nothing the readback does not give, so do not author them."  <- internal/assets/assets_test.go:787 (TestDelegationSkillsDelegateForReasonAndForwardTestDiscipline)
"After a partial or failed sync, check which writes already applied and continue from that state. Replaying an applied write duplicates it."  <- internal/assets/assets_test.go:789 (TestDelegationSkillsDelegateForReasonAndForwardTestDiscipline)
"The document is the source of truth. A mirror that differs from the document you just wrote is refreshed from it; it never blocks work."  <- internal/assets/assets_test.go:791 (TestDelegationSkillsDelegateForReasonAndForwardTestDiscipline)
"Refresh the mirror once per task transition (a task starts, finishes, is blocked, reopened or dropped), on a material plan change, and at close. Notes and evidence added in between go to the document only and reach the mirror at the next refresh."  <- internal/assets/assets_test.go:793 (TestDelegationSkillsDelegateForReasonAndForwardTestDiscipline)
"If Engram is unavailable, keep the local document, mark the mirror pending and carry on with any independent safe work."  <- internal/assets/assets_test.go:794 (TestDelegationSkillsDelegateForReasonAndForwardTestDiscipline)
"On resume, fetch the full observation (search results are truncated), read the document, and reconcile the two before changing either."  <- internal/assets/assets_test.go:795 (TestDelegationSkillsDelegateForReasonAndForwardTestDiscipline)
"## Skills to load before work"  <- internal/assets/assets_test.go:906 (TestSkillResolverListsEverySkillResolutionValue)
"test-first policy and runner from `## Implementation Routing`"  <- internal/components/agentguidance/claude_global_delivery_test.go:168 (TestClaudeGlobalDeliveryKeepsEveryRenderedLine)
~ "# skills\n"  <- internal/components/agentguidance/claude_global_legacy_test.go:28 (TestClaudeGlobalDeliveryRetiresLegacyModulesAndLedger)
~ "Allowed edit surfaces"  <- internal/components/agentguidance/orchestrator_parity_test.go:42
"## Implementation Routing"  <- internal/components/agentguidance/orchestrator_parity_test.go:159 (TestInstalledNativeCheckingPointsAtDeliveredClose)
"`## Skills to load before work`"  <- internal/components/agentguidance/orchestrator_t12_probe_test.go:84 (TestT12OrchestratorRenderContracts)
"Implementation Routing"  <- internal/components/agentguidance/orchestrator_test.go:115 (TestInjectRoutingInstallsOrchestratorForEveryRuntime)
~ "native review"  <- internal/components/agentguidance/rdd_gating_test.go:36
"applicable test-first policy"  <- internal/components/agentguidance/routing_small_work_probe_test.go:21 (TestRoutingSmallWorkKeepsTestFirstApplicability)
"before the first source write"  <- internal/components/agentguidance/routing_test.go:772 (TestRenderRoutingOpensWithTheODDProtocol)
```

## 4. Relations

- `engram-convention.md`: where the document and mirror live, naming, upsert semantics; this contract says when and what.
- Routing block (Go): ODD step 5 ("track before the first write") and the feature-document format; the Go-generated `lsh-odd-feature-tracking` skill holds the operational version of behaviors 2-11.
- `engram/protocol.md`: behavior 17 is the delivery guarantee restated; `capture_prompt: false` for mirrors is in the convention.
- `lsh-work`: behaviors 12-13 from the writer's side (note `lsh-work` is told not to consult memory, and saves only with a parent-validated project).
- `skill-resolver.md`: behavior 15.

## 5. Size today

37 lines, 514 words, 3,025 bytes. On demand; no default-install prompt points at it.

## 6. Observations

- Effectively orphaned: the routing block and its tracking skill deliver the same rules, with small differences (the routing block calls the artifact a "feature document" at `lsh/tasks/<feature-name>.md` with `## Specs`, `## Tasks`, `## Log`; this contract says "task document" with a different field list). A reader who loads both gets two shapes for the same file. The rewriter should align the vocabulary with the routing block or ask whether this reference should remain.
- Behavior 13 says the worker "may save a significant discovery to memory"; the `lsh-work` prompt restricts that to a parent-validated project. Not contradictory, but the contract omits the condition.
- Behavior 18 mentions "the parent's session" without saying which session concept (Engram session); context is assumed.
- Eval ideas: (a) Engram write fails mid-task: the document is still updated, the mirror is marked pending, work continues; (b) after a simulated partial sync the model checks state before re-writing; (c) no reconciliation script is created; (d) notes added between transitions do not trigger a mirror write.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written.

It also names 7 test functions that no longer exist in the tree: `TestClaudeGlobalDeliveryKeepsEveryRenderedLine`, `TestInjectRoutingInstallsOrchestratorForEveryRuntime`, `TestInstalledNativeCheckingPointsAtDeliveredClose`, `TestInstalledOrchestratorDelegatesForReason`, `TestRenderRoutingOpensWithTheODDProtocol`, `TestRoutingSmallWorkKeepsTestFirstApplicability`, `TestT12OrchestratorRenderContracts`.
