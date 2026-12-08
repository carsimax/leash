# Spec: shared verification method

Source asset: `internal/assets/skills/_shared/verify-method.md`

## 1. Role

- Reader: whichever agent has been handed a verification task and is not necessarily running the `lsh-verify` agent definition, for example a general-purpose subagent, or `lsh-verify` itself when the parent pastes or references the file. The orchestrator's verification gate instructs the parent to paste or reference this file in every verify handoff.
- Loaded: on demand, by path.
- Installed byte-identical to `~/.claude/skills/_shared/verify-method.md` (`internal/components/skills/support.go:114-130`; equality asserted at `internal/components/agentguidance/verify_method_test.go:40`).

## 2. Required behaviors

The method is the portable core of `lsh-verify`. Each item below names the matching behavior numbers in `lsh-verify.md`; the rewriter should produce the same rule in both documents, in whatever words.

1. Framing: the file fixes how probes are derived, what evidence each change kind needs and how severity is judged; the `lsh-verify` agent carries the same method; it runs inside the handoff the reader already has and authorizes no spawning, commands, review or delivery of its own. Reason: a reader must not treat a reference document as a grant of authority.
2. Test-first assessment (same as `lsh-verify` 8).
3. Feature document and spec examples (same as `lsh-verify` 9-10), plus the resume rule folded into the same paragraph (same as `lsh-verify` 5).
4. Verify the request, not only the implementation; reuse of writer checks; scope definition (same as `lsh-verify` 11-12).
5. Seven-part probe method (same as `lsh-verify` 13-24), with these wording-level differences that exist today:
   - Invariant A here does not carry the clause about "even when a spec rule says another input is kept".
   - The verdict rule says "every spec item"; this phrase is pinned by test.
   - The durable-probes rule is phrased from a neutral viewpoint: the parent passes the returned probes to the writer and a verifier writes none; the phrase "returned probes to the writer" is pinned.
6. Evidence by change kind (same as `lsh-verify` 25-27), with one extra kind that the agent prompt lacks: "other code" gets targeted probes of the changed behavior. The phrase "user's exact failing command" is pinned here.
7. Severity (same as `lsh-verify` 28-34, all seven rules).
8. Scratch, as one condensed paragraph covering: probe immediately without waiting for more authorization; fresh `mktemp -d` copy under the system temp directory, never inside the workspace, copied without `.git` but with the dependencies the probes need; no `git worktree`, `git stash` or symlinks into the workspace; one deterministic setup error of one's own earns one corrected attempt, a second failure or a missing prerequisite stops setup and is reported as one concrete blocker with every unrun check listed as unverified; `HOME` and `TMPDIR` inside the scratch; `git status` checked before and after so the workspace gains no file; scratch kept self-contained; no network, installs or writes outside the scratch, and a probe needing one is unverified with its command; every scratch path listed for the parent and never deleted by the verifier.

Not present here, by design or by drift (present only in `lsh-verify`): the read-only/limits list, the capacity and commit-binding setup rules, the tar copy command, `env -i` isolation details, the 2k-token return contract, the safety-guard denial rule.

## 3. Fixed elements

| Element | Kind | Location |
|---|---|---|
| headings `## Spec-derived probes`, `## Evidence by change kind`, `## Severity` | substring in the installed file | `internal/components/agentguidance/verify_method_test.go:66` |
| `stored data stays byte-identical`, `baseline copy the parent named`, `every spec item`, `ready-to-commit regression tests`, `every removed or rewritten sentence`, `user's exact failing command`, `mktemp -d`, `No network, no installs`, `never delete it yourself` | substring in the installed file | `verify_method_test.go:66` |
| `Scope is the assigned unit plus the interactions it affects`, `lsh guard floor --cwd <workspace> --base-ref <baseline commit>`, `stored data stays byte-identical` | substring in the embedded asset | `internal/components/reviewassets/worker_agent_qualifiers_test.go:28-30` |
| file name `verify-method.md` under `skills/_shared`; referenced as `_shared/verify-method.md` | substring in the verification gate and in the delivered prompt | `internal/assets/assets_test.go:880`; `verify_method_test.go:60` |
| installed copy equals the embedded bytes | byte equality | `verify_method_test.go:40` |
| no line matching `\bsdd\b\|sdd[-/]\|openspec\|spec-driven` (case-insensitive) | regex | `internal/assets/assets_test.go:58-88` |

Additional substring pins on five sentences shared with `lsh-verify` come from `internal/components/agentguidance/orchestrator_parity_test.go:298-302`; they are in the extracted list below. Literal tokens to keep: `S#`, `AC#`, `## Log`, `panic("not implemented")`, exit code 2 meaning for `lsh guard floor`, verdict words (met, unmet, not implemented, out of scope, unverified), gap classes (Missing, Extra, Misunderstood).

Shared guards: the repository-wide asset guards listed in `lsh-explore.md` section 3.

### Extracted test literals

Generated mechanically: every string literal in the Go tests of the packages that load this asset which also occurs in the asset today (22 from its home packages, 0 from `internal/cli`, `internal/app` or `e2e`). Each is a substring the tests may require, written as a JSON string (so `\n` is a newline and `\"` a quote). A leading `~` means the literal matches only after whitespace or case normalization (the test normalizes before comparing). Literals shorter than 20 characters without structure are excluded, so the table above stays authoritative for short tokens; a few entries may be coincidental matches used for another asset. When in doubt, keep the literal.

Home packages:

```text
"`lsh-verify`"  <- internal/components/agentguidance/inject_test.go:25 (TestClaudeODDRoutingNamesInstalledAgents)
"`mktemp -d` under the system temp directory, never inside the workspace"  <- internal/components/agentguidance/orchestrator_parity_test.go:298 (TestInstalledOrchestratorDelegatesForReason)
"Check that stored data stays byte-identical after every rejected or failing command"  <- internal/components/agentguidance/orchestrator_parity_test.go:299 (TestInstalledOrchestratorDelegatesForReason)
"Silently ignoring an option or value the user passed explicitly, with a success exit, is always a blocker"  <- internal/components/agentguidance/orchestrator_parity_test.go:300 (TestInstalledOrchestratorDelegatesForReason)
"An unrequested change to the output, error text, or line numbering of a command that existed at the baseline is change-caused and a blocker"  <- internal/components/agentguidance/orchestrator_parity_test.go:301 (TestInstalledOrchestratorDelegatesForReason)
"Check that commands that existed before the change produce the same output as at the baseline commit"  <- internal/components/agentguidance/orchestrator_parity_test.go:302 (TestInstalledOrchestratorDelegatesForReason)
"`## Log`"  <- internal/components/agentguidance/routing_test.go:263 (TestRenderRoutingTaskContinuity), internal/components/agentguidance/routing_test.go:883 (TestUsageGuideDescribesTheSpecByReferenceFeatureDocument)
"a verdict per `S#`"  <- internal/components/agentguidance/routing_test.go:272 (TestRenderRoutingTaskContinuity)
"returned probes to the writer"  <- internal/components/agentguidance/verify_method_test.go:60 (TestInstalledVerifierMethodHandoff)
"## Spec-derived probes"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff)
"## Evidence by change kind"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff)
"## Severity"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff)
"stored data stays byte-identical"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff), internal/components/reviewassets/worker_agent_qualifiers_test.go:25 (TestWorkerAgentQualifiersSurviveRewrite), internal/components/reviewassets/worker_agent_qualifiers_test.go:30 (TestWorkerAgentQualifiersSurviveRewrite)
"baseline copy the parent named"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff)
"every spec item"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff)
"ready-to-commit regression tests"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff)
"every removed or rewritten sentence"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff)
"user's exact failing command"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff)
"No network, no installs"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff)
"never delete it yourself"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff)
"Scope is the assigned unit plus the interactions it affects"  <- internal/components/reviewassets/worker_agent_qualifiers_test.go:23 (TestWorkerAgentQualifiersSurviveRewrite), internal/components/reviewassets/worker_agent_qualifiers_test.go:28 (TestWorkerAgentQualifiersSurviveRewrite)
"lsh guard floor --cwd <workspace> --base-ref <baseline commit>"  <- internal/components/reviewassets/worker_agent_qualifiers_test.go:24 (TestWorkerAgentQualifiersSurviveRewrite), internal/components/reviewassets/worker_agent_qualifiers_test.go:29 (TestWorkerAgentQualifiersSurviveRewrite)
```

## 4. Relations

- `claude/agents/lsh-verify.md`: the agent-bound copy. Parity is checked only through the phrases above, so the two can drift silently.
- `lsh-orchestrator-sections.md`, Delegated Verification Gate: tells the parent to name the change kind and paste or reference this file; relies on the verdict vocabulary and on probes being returned as ready-to-commit tests.
- `lsh-work`: the writer whose RED/GREEN evidence, `lsh guard floor` run and scope-cut wording this method inspects.
- `skills/_shared/README.md` lists this file (its description there must stay accurate).

## 5. Size today

64 lines, 1,299 words, 7,872 bytes. On demand.

## 6. Observations

- Two documents carry one method. Options for the rewrite, in order of safety: keep both and write them from the same behavior list (current design); or shrink the agent prompt to role, limits, setup and return, and have it read this file. The second changes behavior delivery (the agent would need the path) and the six-agent digest, so it is a design decision, not a rewording.
- The scratch paragraph is a single dense block of nine rules; the agent prompt lists the same rules as bullets. A list would be easier to follow here too.
- The correction-bound sentence inside the verdict rule is parent policy (see `lsh-verify` observation).
- "Do not ask for a TUI or chat toggle" refers to a removed feature.
- Eval ideas: hand this file to a general-purpose subagent with a small CLI change and check (a) it works in a scratch copy, (b) it returns a verdict per spec item with commands and exit codes, (c) it classifies a pre-existing defect as advisory, (d) it does not edit the workspace or delete its scratch.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/components/reviewassets/worker_agent_qualifiers_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |

It also names 6 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestClaudeODDRoutingNamesInstalledAgents`, `TestInstalledOrchestratorDelegatesForReason`, `TestInstalledVerifierMethodHandoff`, `TestRenderRoutingTaskContinuity`, `TestUsageGuideDescribesTheSpecByReferenceFeatureDocument`, `TestWorkerAgentQualifiersSurviveRewrite`.
