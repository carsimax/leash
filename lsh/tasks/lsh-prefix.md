# lsh-prefix

Objective: rename the `gentle-ai`, ODD, RDD and judgment-day (`jd-`) prefixes to the single prefix `lsh`, and migrate the existing on-disk state.
Branch: `refactor/lsh-prefix` · Delivery: ask-on-risk, local work-unit commits · Runner: `scripts/test.sh -count=1`, `go vet ./...`

## Specs

- S1: Use one prefix for everything: "Renombrar gentle-ai,odd,rdd,jd a un solo prefijo". The prefix is `lsh`. The binary is `lsh`, built from `cmd/lsh`. Env vars `GENTLE_AI_*` become `LSH_*`. The display name "Gentle AI" becomes "lsh".
- S2: The Go module path `github.com/gentleman-programming/gentle-ai/v5` stays unchanged. Upstream GitHub links stay unchanged.
- S3: Rename the ODD worker classes `odd-explorer`, `odd-worker` and `odd-verify` to `lsh-explore`, `lsh-work` and `lsh-verify`. The feature documents move from `odd/tasks/` to `lsh/tasks/`.
- S4: Rename the RDD skill `rdd-defect-workflow` to `lsh-review-defect-workflow`. In prose, "RDD" becomes "review".
- S5: Rename the judgment-day assets: `jd-judge-a/b` becomes `lsh-judge-a/b`, `jd-fix-agent` becomes `lsh-fix`, and `judgment-day` becomes `lsh-judgment`.
- S6 (option "A+"): Rename the review protocol identifiers as well: contract IDs, schema IDs and hash domains (`gentle-ai.review-*` becomes `lsh.review-*`). Existing review history becomes unreadable. Each repo's old `.git/gentle-ai/` store is removed the first time the new store opens in that repo.
- S7: Migration on `sync`/startup:
  - Move `~/.gentle-ai` to `~/.lsh` once.
  - Rewrite markdown markers `<!-- gentle-ai:ID -->` to `<!-- lsh:ID -->` instead of duplicating the blocks.
  - Replace the old `gentle-ai ...` hook commands in `~/.claude/settings.json`.
  - Remove the installed `jd-*` agents and the `judgment-day` and `rdd-defect-workflow` skills.
  - Keep the ownership ledgers.
- S8: Historical feature documents under `odd/tasks/` keep their text. They only move.
- S9 (L5): The README describes leash, not Gentle AI. It is simpler and uses mermaid diagrams for the flows. Remove the Gentle AI references in "about" and in the contributions.

## Tasks

- T1 [S1-S6, S8] Mechanical rename: literals, paths, env vars, asset and skill names, goldens. Route: inline (script). Status: done (commit below).
- T2 [S7] Legacy migration: state dir, markers, hooks, retired assets, review store cleanup, with tests. Route: inline. Status: done.
- T3 [S4] Prose pass over ODD/RDD acronyms in assets and docs. Route: inline. Status: done.
- T4 Install the `lsh` binary, run a real `sync`, and remove `~/go/bin/gentle-ai`. Route: inline. Status: done.
- T5 [S9] Rewrite the README with mermaid diagrams, and clean up about and contributions. Route: inline. Status: done.

## Log

- L1 (2026-12-02): "Renombrar gentle-ai,odd,rdd,jd a un solo prefijo, es un refactor grande."
- L2: User: "que recominedas para cada caso, no es necesario leash". Proposed `lsh` together with the per-case table. User: "ok vamos asi". The Go module stays.
- L3: Explorer map: there is no single binary-name constant. State lives under `internal/state` (`StateDirName`, `GENTLE_AI_HOME`). Markers live in `filemerge/section.go`. Retired cleanup lives in `internal/cli/retired_cleanup.go` and `internal/components/retired/`. Ten repos have a `.git/gentle-ai` review store.
- L4: Asked A (rename the protocol IDs too) vs B (freeze them). User: "A+".
- L5 (2026-12-02): User: "aprovecha para el tema del readme ya no deberia hablar de genltle ai si no de leash y sigue apareceindo tambien en el about y las contribuciones de gentle ai. para el readme algo mas simple usndo diagramas de mermaid para representar los flujos,"
- L6 T1 evidence:
  - `go vet ./...`, `scripts/test.sh -count=1` and the bench module all pass. The deadcode ratchet reports no new unreachable functions.
  - The renamed schema IDs feed the hash domains, which changed every pinned digest. I re-pinned the digests and regenerated the contract fixtures: subject hashes, manifest digests and consent fixtures.
  - I removed the 11 tests that required upstream v2.2.x records to be classified as historical, including the `authority_disposition_issue2995_test.go` file. Under S6 those records are unreadable by design.
  - The upstream historical fixtures keep their original bytes as provenance.
  - Follow-up candidate: the historical v2.2.x compat code (`forensicHistoricalCompactRecord` and related) is now unreachable for real data.
  - The README is deferred to T5.
- L7 T2 evidence:
  - The migration runs once at startup in `retired.MigrateLegacyPrefix`, gated on `~/.gentle-ai` existing and `~/.lsh` not existing:
    - rewrites the markers in CLAUDE.md and the hook commands in settings.json
    - renames the agent ledger and drops its `jd-*` entries
    - rewrites the absolute paths in the backup manifests
    - removes the `jd-*` agents and the `judgment-day`, `rdd-defect-workflow` and `odd-orchestrator-sections` assets
    - moves the state folder last
  - The legacy `.git/gentle-ai` store is removed when the store root resolves.
  - E2E on a copy of the real home: migration plus `lsh sync` OK, 0 `gentle-ai` left in CLAUDE.md/settings, no duplicate blocks or hooks, and the second sync reported "No files changed".
  - The full suite, vet and the deadcode ratchet pass.
- L8 Incident:
  - `go test ./internal/app` ran `RunArgs` against the real HOME and migrated `~/.gentle-ai` to `~/.lsh` before T4. The result matches the e2e run.
  - Mitigation: `go install ./cmd/lsh` right away, then a real `lsh sync` (35 files; the second sync reported "No files changed"). `~/go/bin/gentle-ai` is removed.
  - Fix: `internal/app/main_test.go` gives the tests a throwaway HOME.
- L9 T3 evidence:
  - "RDD" in prose and visible strings became "review". `rdd_disabled` became `review_disabled`, and `lsh.rdd-*` became `lsh.review-*`.
  - Renamed `docs/testing/organic-review-testing-guide.md` and `docs/assets/diagrams/review-flow.svg`.
  - The Go identifiers `RDD*` stay because they are internal, as does the persisted `rdd_mode` field in state.json.
  - "ODD" stays as the name of the workflow.
  - Full suite, bench, vet and deadcode all pass.
- L10 T5:
  - The README is rewritten around leash and `lsh`, with 3 mermaid diagrams (sync, ODD, review).
  - The help banner says "leash: a managed Claude Code setup".
  - `docs/assets/brand` is deleted.
  - The welcome test bans "Gentle-AI" and "Gentle AI" again; the T1 sed had changed that entry to "lsh".
  - Still open: the GitHub About (upstream description and homepage) and the Contributors list, which comes from the 5,290 upstream commits in the history.
- L11 (2026-12-02): GitHub question answered "About only (Recommended)".
  - `gh repo edit` set leash's description and cleared the homepage.
  - The history is kept, so the upstream contributors stay listed.
- Next: the branch `refactor/lsh-prefix` is local and not pushed. Merge and push are the user's decision.
- L12 Review:
  - The review of the whole branch stopped with `lens_context_budget_exceeded`.
  - I reviewed T2 (f5f35b566) on its own from a temporary worktree, escalated as item 1. The user granted consent. Lenses: risk, resilience, reliability.
  - Result: approved and acknowledged (authority burned), lineage review-9d93ac0b510f0e6c.
  - 10 non-blocking findings:
    - A migration error is fatal for every command.
    - The ledger rewrite is not retry-safe after a partial failure.
    - RemoveAll on the fixed legacy assets does not check ownership.
    - A failure to remove `.git/gentle-ai` blocks review in that repo.
    - The settings files are written with a fixed 0o644 mode.
    - The failure paths have no tests.
  - The migration already ran on the real home, so only the review-store finding still applies to the user.
  - The other commits were not reviewed: T1 and T3 are too large for the budget, and the rest are passive or medium risk.
- L13 (2026-12-02): User: "Si corrige". The failed removal of `.git/gentle-ai` now only warns on stderr and review keeps working (RED→GREEN `TestRemoveLegacyReviewStoreWarnsInsteadOfFailing`). The full suite and deadcode pass.
- L14 (user decision, 2026-12-02): the L12 advisories still open (ledger rewrite not retry-safe, fatal migration error, RemoveAll without ownership check, fixed 0o644 settings mode, untested failure paths) are closed as won't-fix. The one-time gentle-ai to lsh migration already ran on the only user's home (L12) and leash is a single-user personal fork, so they cannot recur.
