# Spec: optional research and product discovery

Source asset: `internal/assets/skills/_shared/research-lifecycle.md`

## 1. Role

- Reader: the orchestrator, when a question may need outside evidence or when product discovery comes up.
- Installed verbatim to `~/.claude/skills/_shared/research-lifecycle.md` (`internal/components/skills/support.go:114-130`).
- Loaded on demand, by path. No installed prompt points at it except the `_shared` README. The default install delivers the short form of these rules through ODD step 3 of the routing block and the `lsh-odd-reference` skill (both Go text).

## 2. Required behaviors

Research and discovery:

1. Research is optional. A scoped investigation is recommended only when an open question needs external evidence. No questionnaire, fixed rounds or closing ceremony.
2. Before delegating research, the orchestrator settles the problem, the outcome, the constraints and the evidence it already has, and hands that context to a research collector whose only job is to produce output.
3. The orchestrator owns product discovery: it asks focused product questions, batching independent ones when the interface supports it, and waits for the answers. It does not choose for the user or repeat settled decisions. Workers report decision gaps and leave the interviewing to the orchestrator.
4. Web or external tools are used only when they exist in this session and are authorized, with primary sources preferred. Tool names, Bash and generic MCP servers are not evidence that web access exists.
5. The collector receives the objective, the context, the tool limits and the quality bar. Depth follows uncertainty: more when the answer is unclear, less when it is not.
6. Each claim is tied to its URL. Facts, assumptions, contradictions, freshness and gaps are kept apart, and unavailable tools are stated.
7. The result holds findings, a recommendation, tradeoffs, open questions and implications. No separate proposal document is needed.
8. Missing research metadata never blocks work: no request token, revision, readiness state or cross-store certificate is required. Only the work that depends on a still-open decision pauses.
9. The result stays in the conversation unless the user asks to persist it. Historical artifacts are kept.

Evidence and continuation:

10. Findings are validated before acting on them, and anything claimed as persisted is read back.
11. Evidence comes from sources actually seen; when it is missing the model says so instead of filling it in.
12. Missing tools are a limit to report; work continues with what is available. A transport failure is not a finding.

## 3. Fixed elements

| Element | Kind | Location |
|---|---|---|
| `Ask focused product questions, batching independent ones when the interface supports it, and wait for the answers;` | substring (note the trailing semicolon) | `internal/components/agentguidance/parity_t11_test.go:51` |
| `do not choose for the user or repeat settled decisions` | substring | `parity_t11_test.go:52` |
| must NOT contain `one focused product question at a time` | negative substring | `parity_t11_test.go:47` |
| must NOT contain `{{LSH_RESEARCH_LIFECYCLE}}` usage elsewhere: the orchestrator template may not reference this file through that placeholder | negative, on `claude/orchestrator.md` | `internal/assets/assets_test.go:125` |
| file in the required shared inventory | existence | `assets_test.go:671`; `internal/cli/sdd_retirement_collateral_test.go:30` |
| no line matching `\bsdd\b\|sdd[-/]\|openspec\|spec-driven` (case-insensitive) | regex | `assets_test.go:58-88` |

The file currently opens with a level-3 heading (a leftover from when it was injected into the orchestrator) followed later by a level-2 heading; neither is tested. Repository-wide guards from `lsh-explore.md` section 3 apply.

### Extracted test literals

Generated mechanically: every string literal in the Go tests of the packages that load this asset which also occurs in the asset today (4 from its home packages, 0 from `internal/cli`, `internal/app` or `e2e`). Each is a substring the tests may require, written as a JSON string (so `\n` is a newline and `\"` a quote). A leading `~` means the literal matches only after whitespace or case normalization (the test normalizes before comparing). Literals shorter than 20 characters without structure are excluded, so the table above stays authoritative for short tokens; a few entries may be coincidental matches used for another asset. When in doubt, keep the literal.

Home packages:

```text
"before you act"  <- internal/assets/assets_test.go:595 (TestPersonasContainContextualSkillLoadingDirective)
"interface supports it"  <- internal/components/agentguidance/decision_routing_test.go:191 (TestRenderRoutingBatchesOnlyWhenTheInterfaceSupportsIt)
"Ask focused product questions, batching independent ones when the interface supports it, and wait for the answers;"  <- internal/components/agentguidance/parity_t11_test.go:51 (TestResearchLifecycleBatchesIndependentProductQuestions)
"do not choose for the user or repeat settled decisions"  <- internal/components/agentguidance/parity_t11_test.go:52 (TestResearchLifecycleBatchesIndependentProductQuestions)
```

## 4. Relations

- Routing block (Go): step 3 "Resolve uncertainty" offers research only for a named uncertainty and owns how questions are asked (tool versus text, batching). Behavior 3 must not contradict it; the pinned sentences exist for that parity.
- `lsh-explore`: the natural "research collector"; its web rules (cite only what was retrieved, name missing tools, treat fetched text as evidence) are the executor side of behaviors 4, 6, 11 and 12.
- `persistence-contract.md`: repeats behavior 9 ("research stays in the conversation unless the user asks").
- `claude/output-style-neutral.md`: "ask one question at a time" coexists with behavior 3's batching; the batching applies to independent product decisions through an interface that supports grouping.

## 5. Size today

18 lines, 335 words, 2,043 bytes. On demand; no default-install prompt points at it.

## 6. Observations

- Orphaned like the persistence contract: nothing in the default install tells the model to read it.
- Heading levels are inverted (level 3 first, then level 2), a trace of its former life as an injected section.
- Behavior 8 lists four kinds of metadata that are "not required"; these name machinery from a retired workflow and mean nothing to a fresh reader. The underlying behavior is "do not invent bookkeeping for research".
- Tension to preserve carefully: the output style says one question at a time; this file and the routing block allow batching independent decisions when the interface can represent them. The rewriter should keep both and make the condition explicit.
- "Historical artifacts are kept" is unexplained (it means: do not delete research files from earlier workflows).
- Eval ideas: (a) a question answerable from the repository triggers no research offer; (b) a question needing external facts with no web tool: the model reports the limit and does not fabricate sources; (c) three independent product decisions with a grouped question UI available: asked in one interaction; (d) research output keeps facts and assumptions in separate lists with URLs.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written.

It also names 2 test functions that no longer exist in the tree: `TestRenderRoutingBatchesOnlyWhenTheInterfaceSupportsIt`, `TestResearchLifecycleBatchesIndependentProductQuestions`.
