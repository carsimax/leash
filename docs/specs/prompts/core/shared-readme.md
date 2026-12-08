# Spec: `_shared` directory index

Source asset: `internal/assets/skills/_shared/README.md`

## 1. Role

- Reader: a model (or a person) that lists `~/.claude/skills/_shared/` and wants to know what the files are. No prompt points at it.
- Installed verbatim to `~/.claude/skills/_shared/README.md` by the skills component, which copies every embedded `_shared` file except the renderer-only one (`internal/components/skills/support.go:66-85`, `:114-130`).
- Loaded only if something reads it. Claude Code does not treat `_shared` as a skill because it has no `SKILL.md`.

## 2. Required behaviors

1. States what the directory is: references shared by several skills and by the orchestrator, plain Markdown read by path; not an invokable skill; no `SKILL.md`. Reason: stops a model from trying to invoke `_shared` as a skill and stops a maintainer from adding a `SKILL.md`.
2. Lists every file in the directory with a one-line purpose: this index; the persistence contract (what organic work persists, when, how a worker uses it); the Engram convention (task document naming, mirror, readback, recovery); the skill resolver (how a delegator picks skills and injects paths); the research lifecycle (optional research and product discovery); the review ledger contract (review execution contract and stop codes); the verification method (what an independent verifier follows); the orchestrator sections file (section bodies the orchestrator template pulls in by name; renderer source, never installed).
3. Describes deployment: install and sync copy every reference into each compatible skill root; they remove only an obsolete `_shared/SKILL.md` and never delete a file the user added.

## 3. Fixed elements

| Element | Kind | Location |
|---|---|---|
| file name `README.md` in `skills/_shared` | must be embedded | `internal/assets/shared_skill_files_test.go:67-72`; `internal/assets/assets_test.go:671` |
| must not start with `---` (no frontmatter) | prefix check | `shared_skill_files_test.go:74` |
| `not an invokable skill` | substring | `shared_skill_files_test.go:77` |
| no `SKILL.md` may exist in the directory | inventory | `shared_skill_files_test.go:61` |
| no line matching `\bsdd\b\|sdd[-/]\|openspec\|spec-driven` (case-insensitive) | regex | `internal/assets/assets_test.go:58-88` |
| the seven other file names it lists must be the real names: `persistence-contract.md`, `engram-convention.md`, `skill-resolver.md`, `research-lifecycle.md`, `review-ledger-contract.md`, `verify-method.md`, `lsh-orchestrator-sections.md` | accuracy (the embedded inventory is checked at `assets_test.go:671`; the list here is not machine-checked) | |

Repository-wide guards from `lsh-explore.md` section 3 apply.

### Extracted test literals

Generated mechanically: every string literal in the Go tests of the packages that load this asset which also occurs in the asset today (8 from its home packages, 0 from `internal/cli`, `internal/app` or `e2e`). Each is a substring the tests may require, written as a JSON string (so `\n` is a newline and `\"` a quote). A leading `~` means the literal matches only after whitespace or case normalization (the test normalizes before comparing). Literals shorter than 20 characters without structure are excluded, so the table above stays authoritative for short tokens; a few entries may be coincidental matches used for another asset. When in doubt, keep the literal.

Home packages:

```text
~ "Review Execution Contract"  <- internal/assets/assets_test.go:114 (TestClaudeODDOnlyOrchestrator), internal/components/agentguidance/orchestrator_test.go:148 (TestInjectRoutingInstallsOrchestratorForEveryRuntime), internal/components/agentguidance/rdd_gating_test.go:24
"persistence-contract.md"  <- internal/assets/assets_test.go:671 (TestEmbeddedAssetCount)
"engram-convention.md"  <- internal/assets/assets_test.go:671 (TestEmbeddedAssetCount)
"lsh-orchestrator-sections.md"  <- internal/assets/assets_test.go:671 (TestEmbeddedAssetCount), internal/components/skills/support_test.go:60 (TestInjectWritesSupportFiles)
"review-ledger-contract.md"  <- internal/assets/assets_test.go:671 (TestEmbeddedAssetCount), internal/components/skills/support_test.go:91 (TestInjectDirectoryWithWriterBindsGenericRuntimeSlot)
"research-lifecycle.md"  <- internal/assets/assets_test.go:671 (TestEmbeddedAssetCount)
"not an invokable skill"  <- internal/assets/shared_skill_files_test.go:77 (TestSharedSupportDirectoryIsDocumentedButNotInvokable)
"independent verifier"  <- internal/components/agentguidance/rdd_gating_test.go:73
```

## 4. Relations

- Indexes all other `_shared` assets. `internal/components/skills/support.go:35` is the source of truth for "never installed" (`lsh-orchestrator-sections.md`) and `:40` for retired references that sync removes (`provider-defect-report.md`).

## 5. Size today

18 lines, 148 words, 1,042 bytes. Not loaded unless read.

## 6. Observations

- Its statement about the orchestrator sections file ("never installed") describes a file that is absent from the installed directory the reader is looking at; in the installed copy that line is noise, in the repository it is useful. One file serves two audiences.
- "They remove only an obsolete `_shared/SKILL.md`" is slightly inaccurate: sync also removes retired references such as `provider-defect-report.md` (`support.go:132-143`). The rewrite should describe what the code does.
- No behavior eval applies; a link check (every listed name exists, every existing file is listed) would be a useful test to add.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/assets/shared_skill_files_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |

It also names 2 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestClaudeODDOnlyOrchestrator`, `TestInjectRoutingInstallsOrchestratorForEveryRuntime`.
