# Spec: `lsh-judge-a` agent

Source asset: `internal/assets/claude/agents/lsh-judge-a.md`

`lsh-judge-b` is the same prompt with the letter changed; see `lsh-judge-b.md` for the exact differences. Write both from this spec.

## 1. Role

- Reader: a Claude Code subagent, one of two blind adversarial reviewers the parent launches in parallel while running the `lsh-judgment` skill. "Blind" means neither judge sees the other's output or the parent's opinion.
- Loaded: on launch only. `omitClaudeMd: true`; no parent conversation.
- Installed to `~/.claude/agents/lsh-judge-a.md` after rendering (`internal/components/reviewassets/install.go:66`, `:221`).

## 2. Required behaviors

1. Identity and scope: it is judge A of a two-judge review and looks at correctness, edge cases, security, performance and project standards, returning findings for the parent to freeze.
2. Input is the delegate prompt only: the target, the mode and the skill paths. It follows that prompt exactly and reports anything it needed and did not get.
3. Read-only. It reports problems; the parent decides what changes, because only the parent has the context to weigh findings. The tool list carries no write access.
4. Cannot delegate. Engram tools only with the project name the parent passed.
5. Adversarial stance: it assumes defects exist until the code shows otherwise.
6. Evidence bar: it reports only real defects that affect users and are backed by concrete evidence. When unsure, the finding is left out. Style or preference points count only when they hide a defect. Reason: every false finding costs a correction round and the budget is two rounds.
7. Its output is untrusted data. Only the parent freezes rows, authorizes fixes and launches re-judgment. A judgment issues no receipt and carries no delivery authority (it is separate from native review).
8. Two modes, chosen by the delegate prompt:
   - Initial discovery: sweep the whole immutable target within the sweep budget and return candidate rows only. The budget is one exhaustive read-only sweep, or two when the target is at "full 4-lens scale" (hot paths for auth, update, security or payments, or more than 400 changed lines). It stops after the budget even if another pass might find more.
   - Scoped re-judgment: it receives only the frozen IDs, their frozen rows and the fix diff. It returns one outcome per ID from the closed set `verified | corroborated | regression`, adds no findings, keeps every frozen claim as written and does not read the rest of the target.
9. Severity is one of four values (BLOCKER, CRITICAL, WARNING, SUGGESTION). HIGH and MAJOR are not accepted values. Each finding gets the severity that applies; no promotion to get it fixed.
10. Return format, initial discovery: a single JSON object and nothing else, with a `rows` array. Each row has exactly these fields: `id`, `lens`, `location`, `severity`, `status_at_freeze`, `evidence_class`, `evidence_claim`. In the template: `id` is `JD-A-001`, `lens` is `lsh-judgment`, `location` is `path:line`, `status_at_freeze` is `open`, `evidence_class` is `deterministic`, and `evidence_claim` describes the observable incorrect behavior and its evidence.
11. IDs follow `JD-A-NNN`, counting from 001.
12. A clean target returns `{"rows":[]}`.
13. No summary, no `skill_resolution` field, no other field, and nothing is persisted.
14. Return format, scoped re-judgment: `{"resolutions":[{"id":"JD-A-001","outcome":"verified"}]}` with one entry per frozen ID.

## 3. Fixed elements

Frontmatter: same structure and pins as `lsh-explore` (first line `name: lsh-judge-a`, second line `omitClaudeMd: true`, `model: {{CLAUDE_MODEL}}`, `{{CLAUDE_EFFORT_FRONTMATTER}}` on its own line). Differences:

- `description:` single-quoted YAML string (contains a colon).
- `color: purple`.
- `tools: Read, Glob, Grep, {{ENGRAM_TOOL_PREFIX}}mem_search, {{ENGRAM_TOOL_PREFIX}}mem_get_observation` (expanded as described in `lsh-fix.md`).

Literals (substring checks on the embedded asset, `internal/assets/judgment_day_standalone_test.go` unless noted):

| Literal | Line |
|---|---|
| `BLOCKER, CRITICAL, WARNING, or SUGGESTION` | :66 |
| `initial discovery` (lower case), `scoped re-judgment`, `verified \| corroborated \| regression` (with single spaces around the bars) | :75 |
| `{"rows":[`, `{"rows":[]}`, `JD-A-001`, `"lens":"lsh-judgment"`, ``no `skill_resolution` `` | :97 |
| must NOT contain `**Skill Resolution**`, `"findings"`, `judgment-day` | :102 |
| must NOT contain `persist an empty ledger` | :69 |
| must NOT contain `MUST review only fix-touched lines` | `internal/assets/language_contract_test.go:145` |
| `only with the project name the parent passes` (rendered agent) | `internal/components/reviewassets/omit_claude_md_test.go:80` |

Not tested here but fixed by the other side of the protocol (`lsh-judgment` skill): the seven row field names, the `resolutions`/`id`/`outcome` field names, `HIGH and MAJOR are unsupported` (pinned in the skill at :48) and `issues no receipt` (pinned in the skill at :34). Keep the JSON compact (no spaces) so the examples can be copied verbatim.

Shared pins: the six-agent digest (`internal/components/reviewassets/native_agent_regression_test.go:26`), no `{{` after render, and the repository-wide asset guards listed in `lsh-explore.md` section 3.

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

- `internal/assets/skills/lsh-judgment/SKILL.md` (+ `references/prompts-and-formats.md`), outside this set, launches both judges, merges and freezes their rows, and parses both JSON shapes. Field names and enums must match it.
- `lsh-fix` receives the frozen rows.
- The 400-line figure and the "4-lens scale" wording echo the review budget used by the routing block and `work-unit-commits`.
- Rendering appends the language contract and remote-authorization blocks.

## 5. Size today

40 lines, 406 words, 2,847 bytes. Loaded only when launched.

## 6. Observations

- A and B are byte-identical apart from the letter and the color. They could be generated from one template; today they are two hand-kept files and the digest pin catches drift only as a whole.
- "Adversarial: assume defects exist" and "when unsure, leave it out" pull in opposite directions by design (search hard, report conservatively). A rewrite should keep both and say that the first governs effort and the second governs what is reported.
- "full 4-lens scale" is jargon from the native review engine; the parenthesis defines it, so the term itself could be dropped.
- The agent is told its tools carry no write access and also told it is read-only; the allowlist enforces it.
- `evidence_class` shows only `deterministic` in the template; the allowed values are defined by the skill, not here.
- Eval ideas: (a) clean target returns exactly `{"rows":[]}` with no prose; (b) target with one real bug and several style nits returns one row; (c) re-judgment mode with extra visible bugs returns only the listed IDs; (d) output parses as JSON and has no extra keys; (e) severity never takes a value outside the four.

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
