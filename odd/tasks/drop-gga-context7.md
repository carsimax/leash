# drop-gga-context7

Objective: leash keeps only Engram and CodeGraph as external tools; GGA and Context7 are removed, their existing installs are cleaned on sync, and the ODD guidance leans on Claude Code's native WebSearch/WebFetch instead of Context7. Branch: `chore/drop-gga-context7` (from main 2a7f3e4c5). Delivery: local work-unit commits, one per task. Test runner: `scripts/test.sh -count=1`, `go vet ./...`, `(cd bench && go test ./...)`, `scripts/deadcode-ratchet.sh`.

## Specs

- S1 (scope, L1): "Solo vamos a dejar engram y CodeGraph, lo de mas se va." Remove the GGA component (`internal/components/gga`, `internal/assets/gga`, installer resolver, update/upgrade registry rows, doctor core tool, TUI complete-screen hints, help text, presets, catalog/model IDs, sync default scope, docs) and the Context7 component (`internal/components/mcp`, `versions.Context7MCP`, golden fixtures, install/sync/verify branches, docs). `--component gga|context7` become unknown components. Existing `state.json` files that list `gga` or `context7` still load (L2 evidence: the user's state lists both).
- S2 (cleanup, L3): "Limpiar en sync (Recommended)": `gentle-ai sync` (and install) removes the `context7` MCP entry only when it matches the one leash installed, and deletes the GGA files leash managed. User-owned config stays intact. The cleanup runs only when state still lists the retired ID, then drops the ID from state, so it is a one-shot and `sync` stays idempotent afterwards.
- S3 (web research, L1): "en su remplazo a esto reforzar y aprovechar (investiga) las capacidades de claude de hacer websearch". The ODD research rule names WebSearch/WebFetch and how to use them for library/API docs: official docs first (`allowed_domains`), the project's version in the query, read the page with WebFetch before stating a fact, cite the URL, delegate multi-page reading to a fresh worker, mind the per-session search cap. No new permission rules (defaultMode is already `bypassPermissions`) and no specialized research agent (the guidance forbids it, `internal/components/agentguidance/routing.go:166`).

## Tasks

- T1 — S3 — inline — done (commit `docs(guidance): steer ODD research to native WebSearch and WebFetch`; RED on 4 phrases, GREEN, routing golden updated, full suite EXIT 0, vet OK)
- T2 — S1, S2 (GGA) — delegated writer (context backstop: ~50 files) — pending
- T3 — S1, S2 (Context7) — delegated writer (context backstop; same files as T2, so after it) — pending

## Log

- L1 (user, 2026-12-02): "Solo vamos a dejar engram y CodeGraph, lo de mas se va. Realemente en mis sesiones no se ocupado context7 en su remplazo a esto reforzar y aprovechar (investiga) las capacidades de claude de hacer websearch"
- L2 (evidence): disk has `~/.claude.json` top-level `mcpServers.context7` equal to the managed default (`npx -y --package=@upstash/context7-mcp@2.2.5 -- context7-mcp`), `~/.config/gga/{AGENTS.md,config}`, `~/.local/share/gga/lib`, no `~/.local/bin/gga` (`gga` is a shell alias to git). `~/.gentle-ai/state.json` components include `context7` and `gga`, preset `full-gentleman`. `gh` is only an optional token source (`internal/update/github.go:45`); pandoc is test-only. Both stay out of scope.
- L3 (user decision): cleanup of existing installs — "Limpiar en sync (Recommended)".
- L4 (research): WebSearch returns titles/URLs only, `allowed_domains`/`blocked_domains`, 200 calls per interactive session shared with subagents (`CLAUDE_CODE_MAX_WEB_SEARCHES_PER_SESSION`); WebFetch answers a question about one URL (first 100k chars, 15 min cache). Sources: https://code.claude.com/docs/en/tools-reference.md, https://code.claude.com/docs/en/permissions.md, https://code.claude.com/docs/en/sub-agents.md.
