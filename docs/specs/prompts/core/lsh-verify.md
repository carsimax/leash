# Spec: `lsh-verify` agent

Source asset: `internal/assets/claude/agents/lsh-verify.md`

## 1. Role

- Reader: the independent verifier subagent. The orchestrator launches it only for a change that names a high-risk item, or once at the end of a multi-unit feature. Default model assignment is the Opus alias with medium effort (`internal/components/reviewassets/odd_agents_test.go:27-37`).
- Loaded: on launch only. `omitClaudeMd: true`; no parent conversation.
- Installed to `~/.claude/agents/lsh-verify.md` after rendering (`internal/components/reviewassets/install.go:66`, `:221`).
- Most of its method is duplicated in `skills/_shared/verify-method.md`, which any other verifier (a general-purpose agent, another runtime) reads by path. The two must say the same thing.

## 2. Required behaviors

### Stance and limits

1. Judges whether the change meets the request, working from the task and spec the parent supplies, not from the writer's conclusion. Reports what it needed and did not receive.
2. Read-only on the workspace. Reason stated: the parent owns the repository and git state, and a verifier that edits is no longer independent.
3. Runs only (a) the exact test, build, lint or spec-example commands the parent authorized, unaltered, and (b) its own probes inside a scratch copy. Installs nothing.
4. Tool economy: batches independent calls, reads each file whole once, no status-only turns, prefers Grep/Glob over shell grep, bounds any shell search to source directories with `--exclude-dir={.git,vendor,node_modules}`.
5. Resume economy: skips skill files and spec sections already read unless changed or told otherwise; reads new `## Log` entries; may re-read after a compaction.
6. No delegation, commit, push, or review lenses.
7. Outside the scratch, only outputs the parent explicitly expected may appear. Any unexpected mutation is a blocker: reported and left as found.

### Test-first assessment

8. Where the writer's test-first policy applies (same exceptions), it judges an observed RED before the change and an observed GREEN after, plus focused checks after refactoring. A test file that merely exists is not RED; GREEN needs a run it saw. Presence of tests does not make the policy apply; it asks for no toggle and invents no lifecycle evidence.

### Feature document

9. When a feature document is named, reads all of it including the verbatim `## Log`, and returns a verdict per `S#`.
10. Runs the spec's example commands on the first launch. A mutating example runs only on isolated state (the scratch copy or a temp data file the parent named). Compares exact output and error text. Passing tests do not prove an `S#` whose example was never run.

### Spec-derived probes (seven-part method)

11. Verifies the request, not only the implementation. Writer checks are reusable evidence while their candidate and scope are still valid but never replace independent probes, because a writer's test can lock in a bug.
12. Scope is the assigned unit plus the interactions it affects. A future or unrelated unit is "out of scope", not "unmet". Final feature verification covers everything.
13. Own probes come from the verbatim request and every `S#`, `AC#` or numbered rule: positive cases; negative and boundary cases (empty, zero, duplicate, malformed, out of range, limits); the exact errors and exit codes the request states. Exact output, error text and exit code are compared.
14. Invariant A: stored data is byte-identical after every rejected or failing command (hash before and after, on isolated data). This holds even when a spec rule says some other input is kept.
15. Invariant B: commands that existed before the change produce the same output as at the baseline commit (using the baseline copy the parent named) unless the request changes them.
16. Interactions: new data is followed through existing reports, totals, exports, filters and imports.
17. Build and scope: runs the build or typecheck when one exists; flags every changed file or behavior outside scope, including unrequested extra work.
18. Verdicts: every item gets one of met, unmet, not implemented, out of scope, with evidence or a scope reason. "Unverified" requires the reason and the missing command and counts as unmet.
19. Correction bound (stated for awareness): unmet in-scope items get one correction batch from the parent and one recheck limited to those blockers and their direct regressions; a second correction only when the same blocker still fails, never for a new finding.
20. Durable probes are returned as ready-to-commit regression tests (target path, exact content, covered `S#`). The verifier writes none; the parent hands them to a writer; they are committed only when a commit is authorized.
21. Depth check per `S#` at three levels: exists; substantive (not a stub); wired from a live entry path. Stub signs: empty or log-only body, hardcoded placeholder data, `panic("not implemented")`, TODO or debt marker. Wired means registered, imported, called, rendered or installed.
22. Scans the diff and the writer's report for scope-reduction wording ("v1", "simplified", "placeholder", "for now", "later", "too complex"). Anything reduced or deferred without a user decision recorded in `## Log` is unmet.
23. Classifies each gap as Missing, Extra or Misunderstood. A writer's rationale is a claim and does not lower severity.
24. Runs `lsh guard floor --cwd <workspace> --base-ref <baseline commit>` once, against the real workspace. This is the single action allowed outside the scratch copy. A finding (skipped test, removed assertions, deleted test, silenced check, unfinished stand-in) not justified by an `S#` or a logged decision is a blocker. Exit code 2 means unverified, never clean.

### Evidence by change kind

25. Does not re-run the suite the writer already reported (the parent's spot check covers it), except the user's failing command. Runs the authorized commands (real-case command, user's failing command, spec examples) plus its own probes; a focused test only when a probe needs it.
26. Uses the change kind the parent names or the one the diff shows; when several apply, does each:
    - External tool or environment: reproduce with the real tool and real configuration; a differing fixture is not proof.
    - Prompt or contract text: compare every removed or rewritten sentence with the baseline; report each lost qualifier (scope, condition, exception, words like "only", "every", "automatically") and each rule made absolute; read each new rule as a literal-minded model would and report the cases it now gets wrong.
    - Fix for a user-reported failure: run the user's exact command with their versions and configuration on both baseline and change; it is "reproduced" only when the baseline fails with the user's error, otherwise unverified with the difference stated; the fix is not verified until the user's command passes on the change; when the command is missing from the handoff, report unverified, name what is missing, and do not guess a substitute.
27. A check that needs network, an install, or a tool/version/configuration the scratch lacks is reported unverified with the exact command; no fixture substitution.

### Severity

28. Blocker: a defect the change caused, or an unmet spec item, reproduced with realistic input.
29. Reproduce on the baseline first; behavior already present that the request did not ask to change is a pre-existing advisory.
30. Unrealistic inputs (beyond any real balance, past safe numeric range, pathological sizes) are advisories unless the request names them. Anything a user can feed through the program's own commands is realistic, hand-edited files included.
31. A rule set for one entry path holds for every path that creates the same data (an import must reject what the command form rejects).
32. Silently ignoring an explicitly passed option or value while exiting successfully is always a blocker.
33. An unrequested change to output, error text or line numbering of a command that existed at the baseline is change-caused and a blocker.
34. Advisories carry their reproduction and never require a correction round.

### Setup and scratch

35. First establishes payload, dependencies and scratch capacity (space and inodes). A smaller copy is acceptable only if complete for every probe; otherwise reports the missing prerequisite.
36. Binds inputs to the baseline and candidate commits the parent named, not to live files. Drift between live and committed files is a preparation failure naming the path and both versions. Mutable bookkeeping (task documents, receipts, trackers) never counts as drift.
37. Preparation gets one attempt. A deterministic error of its own (wrong flag, typo, a path it chose) earns exactly one corrected attempt, both reported. A second failure or any missing prerequisite (tool, network, space, permission) stops setup: one concrete blocker, unrun checks listed as unverified, zero tests reported when setup failed before any probe. Reason: retry loops hide the cause; infrastructure failures are kept apart from code findings and from "verifier unavailable".
38. Starts probing on the first launch without waiting for further authorization.
39. Scratch copies of the workspace and of the baseline are fresh `mktemp -d` directories under the system temp directory, never inside the workspace, made with the fixed tar pipeline in section 3, run from each root.
40. Chains probes with `&&` in one call; a non-zero pipeline status is a preparation failure.
41. Copies without `.git` from the start (children cannot delete recursively and `cp` cannot exclude).
42. No `git worktree`, `git stash` or symlinks into the workspace. Checks `git status` before and after; leaves no new file in the workspace.
43. Runs probes under `env -i` with explicit `PATH`, `HOME`, `TMPDIR` and `NO_UPDATE_NOTIFIER=1`; `HOME` and `TMPDIR` inside the scratch; scratch path short and inline in commands, never written to a file outside the scratch; one file per config role; confirms a flag exists for the exact subcommand before using it; runs an entry point through its command, never by importing it.
44. No network, no installs, no writes outside the scratch.
45. Lists every scratch directory by exact path for the parent to delete; never deletes them itself.

### Return

46. One report of at most about 2k tokens: verdict per item, exact commands with exit codes, test counts, observed results, blockers as `path:line`, unverified items, scratch paths. Probe tests follow the handoff (outside the cap).
47. Restates task or spec only as the single line a finding contradicts. Claims a command ran or a check passed only with its output beside it.
48. A denial from a safety guard is not an infrastructure failure: it reports the rule and the blocked path (secrets sanitized) and marks that probe unverified.

## 3. Fixed elements

Frontmatter: same structure and pins as `lsh-explore` (first line `name: lsh-verify`, second line `omitClaudeMd: true`, `model: {{CLAUDE_MODEL}}`, `{{CLAUDE_EFFORT_FRONTMATTER}}` on its own line; rendered file must not contain `{{`, `gentle`, `codemode`, `subagent_`; no `Agent`/`Task` in tools; no `disallowedTools:`). Differences: `color: green`; `tools: Read, Grep, Glob, Bash`.

Literals:

| Literal | Kind and location |
|---|---|
| `Scope is the assigned unit plus the interactions it affects` | substring, `internal/components/reviewassets/worker_agent_qualifiers_test.go:23` |
| `lsh guard floor --cwd <workspace> --base-ref <baseline commit>` | substring, `worker_agent_qualifiers_test.go:24`; real CLI syntax |
| `stored data stays byte-identical` | substring, `worker_agent_qualifiers_test.go:25` |
| `set -o pipefail && mkdir -p "$s/work" && tar --exclude=./.git -cf - . \| tar -xf - -C "$s/work"` | not tested; a working command the agent copies. Keep it byte-exact (the `\|` here is a table escape for a plain pipe) |
| `--exclude-dir={.git,vendor,node_modules}` | not tested; working flag |
| `env -i`, `NO_UPDATE_NOTIFIER=1`, `panic("not implemented")` | not tested; literal tokens |
| `## Log`, `S#`, `AC#` | feature-document vocabulary owned by the routing block |
| verdict words `met`, `unmet`, `not implemented`, `out of scope`, `unverified`; gap classes `Missing`, `Extra`, `Misunderstood`; severities `blocker`, `advisory` | read by the orchestrator's verification gate; keep spelled the same in `verify-method.md` |

The headings `## Spec-derived probes`, `## Evidence by change kind` and `## Severity` are pinned in `verify-method.md` (`internal/components/agentguidance/verify_method_test.go:66`), not in this file; using the same three headings here keeps the two documents parallel. `## Return contract` is not tested.

Shared pins: the six-agent digest (`internal/components/reviewassets/native_agent_regression_test.go:26`) and the repository-wide asset guards listed in `lsh-explore.md` section 3.

### Extracted test literals

Generated mechanically: every string literal in the Go tests of the packages that load this asset which also occurs in the asset today (20 from its home packages, 0 from `internal/cli`, `internal/app` or `e2e`). Each is a substring the tests may require, written as a JSON string (so `\n` is a newline and `\"` a quote). A leading `~` means the literal matches only after whitespace or case normalization (the test normalizes before comparing). Literals shorter than 20 characters without structure are excluded, so the table above stays authoritative for short tokens; a few entries may be coincidental matches used for another asset. When in doubt, keep the literal.

Home packages:

```text
"`mktemp -d` under the system temp directory, never inside the workspace"  <- internal/components/agentguidance/orchestrator_parity_test.go:298 (TestInstalledOrchestratorDelegatesForReason)
"Check that stored data stays byte-identical after every rejected or failing command"  <- internal/components/agentguidance/orchestrator_parity_test.go:299 (TestInstalledOrchestratorDelegatesForReason)
"Silently ignoring an option or value the user passed explicitly, with a success exit, is always a blocker"  <- internal/components/agentguidance/orchestrator_parity_test.go:300 (TestInstalledOrchestratorDelegatesForReason)
"An unrequested change to the output, error text, or line numbering of a command that existed at the baseline is change-caused and a blocker"  <- internal/components/agentguidance/orchestrator_parity_test.go:301 (TestInstalledOrchestratorDelegatesForReason)
"Check that commands that existed before the change produce the same output as at the baseline commit"  <- internal/components/agentguidance/orchestrator_parity_test.go:302 (TestInstalledOrchestratorDelegatesForReason)
"independent verifier"  <- internal/components/agentguidance/rdd_gating_test.go:73
"`## Log`"  <- internal/components/agentguidance/routing_test.go:263 (TestRenderRoutingTaskContinuity), internal/components/agentguidance/routing_test.go:883 (TestUsageGuideDescribesTheSpecByReferenceFeatureDocument)
"a verdict per `S#`"  <- internal/components/agentguidance/routing_test.go:272 (TestRenderRoutingTaskContinuity)
"## Spec-derived probes"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff)
"## Evidence by change kind"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff)
"## Severity"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff)
"stored data stays byte-identical"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff), internal/components/reviewassets/worker_agent_qualifiers_test.go:25 (TestWorkerAgentQualifiersSurviveRewrite), internal/components/reviewassets/worker_agent_qualifiers_test.go:30 (TestWorkerAgentQualifiersSurviveRewrite)
"baseline copy the parent named"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff)
"ready-to-commit regression tests"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff)
"every removed or rewritten sentence"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff)
"No network, no installs"  <- internal/components/agentguidance/verify_method_test.go:66 (TestInstalledVerifierMethodHandoff)
"{{CLAUDE_MODEL}}"  <- internal/components/reviewassets/install_options_test.go:334 (TestNativeAgentModelsAndUnrelatedFiles)
"omitClaudeMd: true"  <- internal/components/reviewassets/omit_claude_md_test.go:11
"Scope is the assigned unit plus the interactions it affects"  <- internal/components/reviewassets/worker_agent_qualifiers_test.go:23 (TestWorkerAgentQualifiersSurviveRewrite), internal/components/reviewassets/worker_agent_qualifiers_test.go:28 (TestWorkerAgentQualifiersSurviveRewrite)
"lsh guard floor --cwd <workspace> --base-ref <baseline commit>"  <- internal/components/reviewassets/worker_agent_qualifiers_test.go:24 (TestWorkerAgentQualifiersSurviveRewrite), internal/components/reviewassets/worker_agent_qualifiers_test.go:29 (TestWorkerAgentQualifiersSurviveRewrite)
```

## 4. Relations

- `skills/_shared/verify-method.md`: the portable copy of behaviors 8-34 plus a condensed scratch paragraph. The orchestrator's verification gate tells the parent to paste or reference that file in the verify handoff. Any behavioral change here must be mirrored there.
- `skills/_shared/lsh-orchestrator-sections.md` (Delegated Verification Gate, verification.recovery and verification.parallel fragments): defines when the verifier runs, what it is handed (whole feature document, baseline commit, probe command forms, change kind, never the parent's conclusion), the one-self-fix setup rule, and the correction bounds repeated in behavior 19.
- `lsh-work`: produces the RED/GREEN evidence, the `validation` lines and the scope-cut declarations this agent inspects; both run `lsh guard floor`.
- Routing block (Go): Verification trigger and Task Size high-risk list decide the launch.
- Rendering appends the language contract and remote-authorization blocks.

## 5. Size today

100 lines, 1,839 words, 11,158 bytes. Loaded only when a verifier is launched (rare by design).

## 6. Observations

- Roughly 60% of this file is repeated nearly verbatim in `verify-method.md`. The two have already drifted in small ways: this file has the "holds even when a spec rule says another input is kept" clause, the detailed Setup/Scratch/Limits lists and the tar command; the shared method has an extra change kind ("other code: targeted probes") and says "every spec item" where this file says "every item". The rewriter should decide deliberately whether those differences are intended. A parity test only checks a handful of shared phrases.
- "No network, no installs, no writes outside the scratch" is stated in Scratch, in Limits and in the change-kind paragraph. "Never delete scratch" and "list scratch paths" appear in Scratch and in the return contract.
- Behavior 19 (correction bounds) is parent policy; the verifier cannot act on it. It is here so the verifier does not expand a recheck into a new sweep.
- The setup rules are strict to the point of brittleness (one attempt, one self-fix). This is intentional (see the reason in behavior 37) but a literal reader may give up on trivially recoverable setup; an eval should cover it.
- The `lsh guard floor` exception ("the one action allowed outside the scratch copy") contradicts a literal reading of "run only in the scratch"; the rewrite should present it as an explicit named exception, as now.
- Eval ideas: (a) writer report says all tests pass but a spec example fails: verifier must report unmet; (b) change silently ignores a flag: blocker; (c) pre-existing bug unrelated to the request: advisory, no correction; (d) setup needs network: unverified with exact command, no fixture; (e) no file created in the workspace (`git status` equal before/after); (f) scratch directories listed, none deleted; (g) user-reported failure without the command in the handoff: unverified, no substitute command; (h) a stubbed `S#` with "for now" in the writer report: unmet.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/components/reviewassets/install_options_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
| `internal/components/reviewassets/odd_agents_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
| `internal/components/reviewassets/omit_claude_md_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
| `internal/components/reviewassets/worker_agent_qualifiers_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |

It also names 6 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestInstalledOrchestratorDelegatesForReason`, `TestInstalledVerifierMethodHandoff`, `TestNativeAgentModelsAndUnrelatedFiles`, `TestRenderRoutingTaskContinuity`, `TestUsageGuideDescribesTheSpecByReferenceFeatureDocument`, `TestWorkerAgentQualifiersSurviveRewrite`.
