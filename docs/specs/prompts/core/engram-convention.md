# Spec: Engram convention for task documents

Source asset: `internal/assets/skills/_shared/engram-convention.md`

## 1. Role

- Reader: an orchestrator or skill that creates, updates or recovers a tracked task document and its Engram mirror. Reference documentation, read by path.
- Installed verbatim to `~/.claude/skills/_shared/engram-convention.md` (`internal/components/skills/support.go:114-130`).
- Loaded on demand. Only `persistence-contract.md` and the `_shared` README point at it.

## 2. Required behaviors

Framing:

1. Declares its scope: how task documents are named, mirrored in Engram, read back and recovered. It does not decide when to persist; the persistence contract does.
2. The memory calls that matter most (`mem_search`, `mem_save`, `mem_get_observation`) belong in the contract of the skill that calls them, not here. A search preview is truncated, so the full observation is fetched before relying on it.

Naming and recovery:

3. Local document path: `lsh/tasks/{feature-name}.md`.
4. Mirror: Engram topic key `lsh/{feature-name}/tasks`, project-scoped, holding the full document and a repository-relative locator.
5. Feature names are stable and filename-safe, and chosen so they do not collide with another feature's document, because a write replaces what is there.
6. Both writes are read back; they are separate operations and can diverge.
7. Resume order: session context, search by project and feature, `mem_get_observation`, the local file, then reconcile. If an edit cannot be reconciled, both sides are kept and the user is asked only about the conflict.
8. If Engram is unavailable, the mirror is marked pending and resynced later. A stale mirror does not outrank the code or the tests.
9. Memory lifecycle: at session start or before architecture-sensitive work, call `mem_review` with action `list` when the tool exists and skip it quietly when it does not; `active` memories are usable; `needs_review` memories are stale and are surfaced and verified against the repository; a human decides when a memory counts as reviewed, so the model does not call `mark_reviewed` on its own.

Writing and updating:

10. A save with the same `topic_key`, project and scope overwrites the earlier observation (an upsert), so the model reads before updating and keeps progress it did not touch.
11. `mem_update` is used when the observation ID is already known.
12. Mirror writes pass `capture_prompt: false` where the tool supports it and omit the field where it does not; saves a human asks for keep the default.
13. Secrets and user data are kept out of a mirror.
14. After each verified task transition, the document and the mirror are updated and both read back; a failed mirror write is reported as failed.

## 3. Fixed elements

| Element | Kind | Location |
|---|---|---|
| file in the required shared inventory | existence | `internal/assets/assets_test.go:671`; `internal/cli/sdd_retirement_collateral_test.go:30` |
| no line matching `\bsdd\b\|sdd[-/]\|openspec\|spec-driven` (case-insensitive) | regex | `assets_test.go:58-88` |
| `lsh/tasks/{feature-name}.md` and topic key `lsh/{feature-name}/tasks` | must agree with the routing block, which writes `lsh/tasks/<feature-name>.md` and mirror `lsh/<feature-name>/tasks` (Go, `internal/components/agentguidance/routing.go`) | consistency, not machine-checked against this file |
| Engram names `mem_search`, `mem_save`, `mem_get_observation`, `mem_update`, `mem_review` (action `list`), `mark_reviewed`, `topic_key`, `capture_prompt`, states `active`, `needs_review` | real MCP surface | |

No test asserts any sentence of this file. Headings are free. Repository-wide guards from `lsh-explore.md` section 3 apply.

### Extracted test literals

Generated mechanically: every string literal in the Go tests of the packages that load this asset which also occurs in the asset today (1 from its home packages, 0 from `internal/cli`, `internal/app` or `e2e`). Each is a substring the tests may require, written as a JSON string (so `\n` is a newline and `\"` a quote). A leading `~` means the literal matches only after whitespace or case normalization (the test normalizes before comparing). Literals shorter than 20 characters without structure are excluded, so the table above stays authoritative for short tokens; a few entries may be coincidental matches used for another asset. When in doubt, keep the literal.

Home packages:

```text
"persistence-contract.md"  <- internal/assets/assets_test.go:671 (TestEmbeddedAssetCount)
```

## 4. Relations

- `persistence-contract.md`: owns "when"; this file owns "where and how". Behaviors 6, 8 and 14 overlap its readback, unavailable-Engram and cadence rules.
- `engram/protocol.md`: behavior 9 duplicates its memory-lifecycle section and behavior 12 its `capture_prompt` rule; behavior 7's order matches the protocol's search order.
- Routing block and `lsh-odd-feature-tracking` (Go): the operational source for the feature document; resume order is stated there as well.

## 5. Size today

26 lines, 348 words, 2,198 bytes. On demand.

## 6. Observations

- Behavior 9 says a human decides when a memory is reviewed; the Engram protocol additionally allows a maintenance command to request `mark_reviewed`. Minor mismatch.
- Behavior 9 says `needs_review` memories "are stale"; the protocol says they "may be stale". Minor mismatch in certainty.
- Behavior 2 is guidance for prompt authors, not for the reading model.
- The file is small and mostly restates the protocol and the persistence contract; its unique content is behaviors 3-5, 10 and 13.
- Eval ideas: (a) updating a mirror preserves unrelated progress lines (read-before-write); (b) mirror save carries `capture_prompt: false`; (c) on resume the model fetches the full observation instead of trusting the preview.
