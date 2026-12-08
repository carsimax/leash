# Spec: review contract assembly and the concurrent reviewer group

Source: `internal/components/reviewassets/contract.go` (37 lines). The Go text is one section, `concurrentGroup`; the rest of the contract is the markdown asset `skills/_shared/review-ledger-contract.md`, specified in `docs/specs/prompts/core/review-ledger-contract.md`.

## 1. Role

- Reader: the parent session while it drives a native review by hand (the driver `lsh review run` does the same steps in-process).
- Loaded on demand: the section is the tail of the review contract, which the user-global delivery places in the skill `~/.claude/skills/lsh-review-lifecycle/SKILL.md`, after the delivery-policy section and before the receipt-driven section. In the monolithic delivery it sits inside the orchestrator section of `CLAUDE.md` under `#### Review Execution Contract`, always loaded.
- Present only for a runtime registered as a reviewer provider (`reviewerprovider.RegisteredRuntime`), which today is Claude Code.

## 2. Required behaviors

1. Recognize that one fresh set of collected inputs can return several distinct, independent reviewer capture slots. Why: the provider issues one slot per lens.
2. Launch every returned capture operation concurrently and in the order the provider returned them: start all of them without waiting between launches, then wait for all results. Why: lenses are independent; serial launches waste time and invite acting on a partial set.
3. For the canonical four-lens review the provider order is risk, resilience, readability, reliability (lens ids `review-risk`, `review-resilience`, `review-readability`, `review-reliability`).
4. Each launch runs only its own provider-issued capture argument tokens, exactly as returned. Why: tokens bind a capture to its slot; edited or shared tokens are rejected.
5. The order in which results finish means nothing. Admission and election in the Go engine own reduction and semantics, and the last admitted capture owns reduction and closure. Why: the agent must not rank or merge results itself.
6. When the outcome is approved, authority is already consumed: do not finalize and do not issue a trailing status call.
7. When the outcome requires correction, continue only through the exact bound status transition and the provider-issued correction-plan binding.
8. After a malformed or non-terminal capture, reconcile through the exact bound status transition and retry only a slot that the provider offers again identically.

## 3. Fixed elements

| Element | Constraint | Location |
|---|---|---|
| `concurrentGroup` | one constant: heading, blank line, two paragraphs separated by a blank line; no trailing newline | `contract.go:16-18` |
| heading `### Concurrent Reviewer Group` | the test locates the section by it; level 3 keeps it inside the lifecycle skill when the splitter cuts the stop-code block by heading level | `concurrent_group_test.go:16` |
| `ContractFor(agent)` | trimmed asset, then `"\n\n"`, then `concurrentGroup`, only for a registered runtime | `contract.go:30-37` |
| `identityPlaceholder` = `{{LSH_RUNTIME_AGENT_ID}}` | every occurrence in the assembled contract is replaced by the agent id in `ReviewExecutionContractFor`; the Go section contains none today | `contract.go:14, 26` |
| `ReviewExecutionContractFor` fails for a runtime that does not advertise `ContractReviewTransportV1` | error text is not model-facing | `contract.go:21-27` |
| the four lens ids in backticks, in provider order | order check | `concurrent_group_test.go:22-29` |
| backticked identifiers `collect.inputs`, `review.capture-result`, `review.capture-correction-plan`, outcome names `approved`, `correction_required`, and the words FINALIZE and STATUS in capitals | substring | `concurrent_group_test.go:30-45` |

Substrings required by `TestContractForAppendsTheConcurrentReviewerGroup` (`internal/components/reviewassets/concurrent_group_test.go:30-45`):

```text
`collect.inputs`
`review.capture-result`
Launch every returned capture operation concurrently, in provider order
start all of them without waiting between launches, then wait for every result
exactly as returned
The order in which results complete carries no authority
the final admitted capture owns reduction and closure
On `approved`, authority is already burned, so do not FINALIZE and do not issue a trailing STATUS
On `correction_required`, continue only through the exact bound STATUS and the provider-issued `review.capture-correction-plan` binding
retry only an identically reoffered slot
```

No golden and no regeneration command. The section also passes through the orchestrator render and the split, so it is subject to the size ceilings of `orchestrator_module_budget_test.go` and to the line-preservation tests of `claude_global_delivery_test.go:133-244` (each of its lines must reappear unchanged in a rule or skill). Tests were read, not run; the asset this section is appended to currently holds a placeholder.

## 4. Relations

- Appended to `review-ledger-contract.md` (core spec). That asset defines the lifecycle, the transition names and the stop codes this section refers to; vocabulary must match (`STATUS`, `FINALIZE`, `collect.inputs`, capture tokens).
- `docs/review-integration.md` describes the same concurrency for `lsh review run` (captures run concurrently in provider order; after a failed capture, one status re-query and one relaunch of an identically reoffered slot).
- Consumed by `agentguidance` through `RoutingOptions.ReviewContract` (`internal/cli/run.go:928`), which injects the whole contract under `#### Review Execution Contract`; `generated-skills.md` describes where the pieces land.
- The description of `lsh-review-lifecycle` advertises "concurrent reviewers", which is this section.
- The copy of the contract under `~/.claude/skills/_shared/` is made by the skills component from the asset; whether it includes this Go section was not checked.

## 5. Size today

138 words. On demand in the global delivery (part of a 2085-word skill); always loaded in the monolithic delivery.

## 6. Observations for the rewriter

- This is the only part of the review contract that lives in Go, for no structural reason: it is constant text appended unconditionally for the one registered runtime. It could be a section of the markdown asset behind a marker, or stay in Go behind the same condition.
- The second paragraph packs five rules into four sentences and relies on capitalized transition names; a short list keyed by outcome (approved, correction required, malformed) would say the same with less parsing.
- "Authority is already burned" is engine jargon; the behavior is "nothing more to call after approval".
- The driver `lsh review run` already implements every rule here. The text matters only when the parent drives a review manually, which the lifecycle skill presents as the non-preferred path.
- No guard hook enforces launch order or token integrity; the provider rejects wrong tokens, which is the real enforcement.
- Behavior evals: none (the harness denies subagent launches and does not exercise native review). A candidate would need a fake provider returning four capture slots and would check that four launches appear in one turn in provider order.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/components/reviewassets/concurrent_group_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestContractForAppendsTheConcurrentReviewerGroup`.
