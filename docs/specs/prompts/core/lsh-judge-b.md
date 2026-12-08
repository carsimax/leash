# Spec: `lsh-judge-b` agent

Source asset: `internal/assets/claude/agents/lsh-judge-b.md`

## 1. Role

The second blind judge of the `lsh-judgment` dual review. Same reader, load time and install route as `lsh-judge-a`; installed to `~/.claude/agents/lsh-judge-b.md`.

## 2. Required behaviors

All 14 behaviors of `lsh-judge-a.md` section 2 apply unchanged, with the letter A replaced by B wherever it identifies the judge:

1. It introduces itself as judge B.
2. Its row IDs follow `JD-B-NNN`, counting from 001 (template ID `JD-B-001`).
3. Its re-judgment example uses `JD-B-001`.

Reason for two separate agents instead of one launched twice: the parent needs two named subagent types so the two launches are independent and their rows carry distinguishable ID prefixes when merged into one ledger.

## 3. Fixed elements

Today the file differs from `lsh-judge-a.md` in exactly six lines:

| Where | judge-a | judge-b |
|---|---|---|
| frontmatter `name:` | `lsh-judge-a` | `lsh-judge-b` |
| frontmatter `description:` | "…judge A…" | "…judge B…" |
| frontmatter `color:` | `purple` | `pink` |
| opening identity sentence | judge A | judge B |
| re-judgment example ID | `JD-A-001` | `JD-B-001` |
| discovery example ID and ID pattern | `JD-A-001`, `JD-A-NNN` | `JD-B-001`, `JD-B-NNN` |

Pins: identical to `lsh-judge-a.md` section 3 with `JD-B-001` in place of `JD-A-001` (`internal/assets/judgment_day_standalone_test.go:95-97`, map entry `"B"`). Same frontmatter rules, same forbidden strings, same six-agent digest.

### Extracted test literals

Generated mechanically: every string literal in the Go tests of the packages that load this asset which also occurs in the asset today (15 from its home packages, 0 from `internal/cli`, `internal/app` or `e2e`). Each is a substring the tests may require, written as a JSON string (so `\n` is a newline and `\"` a quote). A leading `~` means the literal matches only after whitespace or case normalization (the test normalizes before comparing). Literals shorter than 20 characters without structure are excluded, so the table above stays authoritative for short tokens; a few entries may be coincidental matches used for another asset. When in doubt, keep the literal.

Home packages:

```text
"issues no receipt"  <- internal/assets/judgment_day_standalone_test.go:34 (TestJudgmentDaySkillStartsWithoutReviewTransaction)
"sweep budget"  <- internal/assets/judgment_day_standalone_test.go:46 (TestJudgmentDayProtocolPoints)
"BLOCKER, CRITICAL, WARNING, or SUGGESTION"  <- internal/assets/judgment_day_standalone_test.go:47 (TestJudgmentDayProtocolPoints), internal/assets/judgment_day_standalone_test.go:66 (TestJudgmentDayProtocolPoints)
"HIGH and MAJOR are unsupported"  <- internal/assets/judgment_day_standalone_test.go:48 (TestJudgmentDayProtocolPoints)
"verified | corroborated | regression"  <- internal/assets/judgment_day_standalone_test.go:53 (TestJudgmentDayProtocolPoints), internal/assets/judgment_day_standalone_test.go:75 (TestJudgmentDayProtocolPoints)
"initial discovery"  <- internal/assets/judgment_day_standalone_test.go:75 (TestJudgmentDayProtocolPoints)
"scoped re-judgment"  <- internal/assets/judgment_day_standalone_test.go:75 (TestJudgmentDayProtocolPoints)
"{\"rows\":["  <- internal/assets/judgment_day_standalone_test.go:97 (TestJudgmentDayJudgeResultFormat)
"{\"rows\":[]}"  <- internal/assets/judgment_day_standalone_test.go:97 (TestJudgmentDayJudgeResultFormat)
"\"lens\":\"lsh-judgment\""  <- internal/assets/judgment_day_standalone_test.go:97 (TestJudgmentDayJudgeResultFormat), internal/assets/judgment_day_standalone_test.go:114 (TestJudgmentDayJudgeResultFormat)
"no `skill_resolution`"  <- internal/assets/judgment_day_standalone_test.go:97 (TestJudgmentDayJudgeResultFormat)
"{{CLAUDE_MODEL}}"  <- internal/components/reviewassets/install_options_test.go:334 (TestNativeAgentModelsAndUnrelatedFiles)
"omitClaudeMd: true"  <- internal/components/reviewassets/omit_claude_md_test.go:11
"only with the project name the parent passes"  <- internal/components/reviewassets/omit_claude_md_test.go:80 (TestMemoryAgentsUseParentProject), internal/components/reviewassets/worker_agent_qualifiers_test.go:20 (TestWorkerAgentQualifiersSurviveRewrite)
"## Rules"  <- internal/components/uninstall/cleaners_test.go:67 (TestRemoveManagedPersonaPreamble_PreservesManagedSuffix), internal/components/uninstall/cleaners_test.go:118 (TestRemoveMarkdownSections_RemovesSlimResidualPersonaViaMarkerNotFingerprint)
```

## 4. Relations

Same as `lsh-judge-a`.

## 5. Size today

40 lines, 406 words, 2,845 bytes. Loaded only when launched.

## 6. Observations

- Keep A and B textually parallel after the rewrite: write one, derive the other by substitution, and diff them to confirm only the six lines differ. A divergence in wording would make the two judges behave differently for no declared reason.
- Blindness is a property of how the parent launches them (separate contexts, no cross-talk); the prompt only names it. If the rewriter wants the judges to behave differently on purpose (for example different emphasis), that is a design change and out of scope.
- Eval idea: run both on the same target and check the ID prefixes never collide.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/assets/judgment_day_standalone_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/components/reviewassets/install_options_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
| `internal/components/reviewassets/omit_claude_md_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
| `internal/components/reviewassets/worker_agent_qualifiers_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
| `internal/components/uninstall/cleaners_test.go` | deleted; covered by `internal/components/uninstall/uninstall_contract_test.go` |

It also names 5 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestMemoryAgentsUseParentProject`, `TestNativeAgentModelsAndUnrelatedFiles`, `TestRemoveManagedPersonaPreamble_PreservesManagedSuffix`, `TestRemoveMarkdownSections_RemovesSlimResidualPersonaViaMarkerNotFingerprint`, `TestWorkerAgentQualifiersSurviveRewrite`.
