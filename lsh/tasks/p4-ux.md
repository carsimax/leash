# p4-ux

Objective: Phase 4 of `lsh/roadmap/gentle-shell-parity.md`, reduced scope (L2): a statusline segment the user adds to their own script, and a status summary in `lsh doctor`. Notifications, named model profiles, `lsh stats`/`changes` and `lsh verify prepare` are out of scope.
Branch: `feat/p4-ux` (from main 43f36bc8e). Delivery: local work-unit commits, one per task. Test runner: `scripts/test.sh -count=1`, `go vet ./...`, `scripts/deadcode-ratchet.sh`. Risk: none expected (new read-only commands; the PostToolUse state gains one optional field).

## Specs

- S1 (ODD phase fact, port gentle-shell `lib/odd-phase-inference.ts:14-90`): the existing `lsh guard post-tool` hook infers the ODD phase from each primary-session tool call (gentle-shell's tool and agent-name mapping, adapted to Claude Code tool names and `lsh-explore`/`lsh-work`/`lsh-verify`/`lsh-fix`) and records it as an optional field in the per-session odd-signal state (`~/.lsh/odd-signal/<session>.json`). Old state files without it still load.
- S2 (statusline segment, L2 "Fragmento de statusline"): `lsh statusline --segment` reads Claude Code's statusLine JSON on stdin (https://code.claude.com/docs/en/statusline: `session_id`, `cost.total_cost_usd`, ...) and prints one short line with the ODD phase for that session (omitted when unknown), the receipt-driven development mode (on/off) and the session cost (omitted when absent). It never installs or changes `statusLine` in `settings.json`; it exits 0 and prints nothing on bad input. Docs show how to append it to an existing statusline script.
- S3 (doctor summary, L2 "Resumen en lsh doctor"): `lsh doctor` adds a read-only status section: lsh-managed Claude hooks by event in `~/.claude/settings.json`, orchestrator modules (layout present, module count), installed named agents (`lsh-explore`, `lsh-work`, `lsh-verify`), receipt-driven development mode and its deciding source, and the number of session scratch ledgers in `~/.lsh/scratch`. Missing pieces are reported, never repaired.

## Tasks

- T1 — S1, S2 — delegated writer (parallel unit A) — done
- T2 — S3 — delegated writer (parallel unit B) — done
- T3 — seam check, roadmap status, review assess — parent — done

## Log

- L1 (user, 2026-12-02): "Ok" — to: "Sigue P4: la línea de estado, las notificaciones de macOS y los perfiles de modelo."
- L2 (user decision): "Resumen en lsh doctor, Fragmento de statusline" — to: "P4: ¿qué piezas incluyo?" (options also offered: Notificaciones macOS, lsh verify prepare). Evidence: the user's `statusLine` runs `bash ~/.claude/statusline-command.sh` (`~/.claude/settings.json:167-170`), so leash must not replace it.
- L3 (route): two writers in parallel with disjoint surfaces; parent context past the 150k backstop.
- L4 (evidence): writer A ported `InferPhase` with gentle-shell's phase names (exploring, planning, deciding, checking, implementing; no `verifying`/`committing` in the reference) and stored it as optional `State.Phase`; tests written after the code, so no RED was observed (reported). Writer B: RED `undefined: writeDoctorStatus`, then GREEN; existing exact doctor output test relaxed to an unchanged-prefix check. Parent: docs/usage.md (doctor section, statusline segment snippet). Seam check `scripts/test.sh -count=1`: only the 6 pre-existing engram-download failures; vet, deadcode, gofmt OK. Probe with a built binary: segment `RDD on · $1.23` for an unknown session, nothing on garbage (exit 0); doctor status section lists the installed hooks, 5 modules, 3 agents, RDD on (global).
- L5 (review): user consent "Revisar este cambio"; lens review-reliability on 43f36bc8e..f9e888db0 approved; acknowledged, authority burned. Merged to main, installed and synced.
