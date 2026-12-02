# claude-model-defaults

Objective: remove Claude model presets (the per-role picker becomes the only path), make the installed defaults match the user's table, and fix upstream bugs #5358/#6085/#5653 so the picked model and effort reach every role. Branch: `feat/claude-model-defaults`. Delivery: local work-unit commits. Test runner: `scripts/test.sh -count=1`, `go vet ./...`.

## Specs

- S0 (#5653): haiku accepts the same efforts as sonnet/opus (`low`, `medium`, `high`, `xhigh`, `max`). Evidence: Claude Haiku 5.5 supports effort low..max (API skill; code.claude.com/docs/en/model-config.md).
- S1 (defaults): "Quitar los presets de los modelos de claude, la única forma es por medio del selector de modelos por agente". Defaults (user table, every effort `medium`): review-refuter opus, review-validator opus, jd-judge-a opus, jd-judge-b sonnet, jd-fix-agent sonnet, gentle-ai-explore (`odd-explorer`) haiku, gentle-ai-verify (`odd-verify`) opus, gentle-ai-worker (`odd-worker`) sonnet, review-readability sonnet, review-reliability sonnet, review-resilience sonnet, review-risk opus. Assumption: `default` row = sonnet/medium. The default table seeds `ResolveClaudeAssignment` and the picker.
- S2 (#6085): the picker opens directly on the role list; what it shows is what Confirm persists (all roles).
- S3 (#5358): installed `review-*.md` agents receive the model/effort picked for their role (`review-risk` reads key `risk`).
- S4 (#6085): the in-process reviewer (lenses, refuter, validator) falls back to the defaults/`default` row instead of running without `--model`.

## Tasks

- T0 — S0 — inline — done (commit `45b4cef2` fix(models): offer effort levels for Claude Haiku)
- T1 — S1, S2 — inline — done (commit feat(models)!: replace Claude model presets with per-role defaults)
- T2 — S3, S4 — inline — done (commit fix(models): apply picked Claude review roles everywhere)

## Log

- L1 (user, 2026-12-01): "Quitar los presets de los modelos de claude, la única forma es por medio del selector de modelos por agente, resolver el tema de los issues reportados en el upstream de que no se pasan los modelos y el nivel de pensamiento seleccionado (reivisar las issues y las prs relacionadas al problema para portear la solución). de momento solo explorar, investigar y dar la propuesta de solucion en lo que el otro agente termina su cambio"
- L2 (user): "Podemos añadir al plan que los modelos por defecto sean estos?" (table image, S1)
- L3 (user): "Investiga sobre la familia de modelos 5.5 haiku 5.5 ya acepta niveles de pensamiento, investiga primero" → confirmed (S0).
- L4 (user): "y agrega lo necesario apra que cada agente y/o componente cumpla ocn la tabla propuesta"
- L5 (user, 2026-12-02): "Ok bmoas con ese plan entonces" → steps 0-5 approved; optional omitClaudeMd/maxTurns/Explore override not included.
- L6 (evidence): upstream already merged into fork: #6194, #5360. #5358/#6085 open with no fix PR; #5653 closed not-planned.
- L7 (evidence T0): RED `ClaudeEffortsForModel("haiku") len = 1, want 6`; GREEN after unifying the effort list.
- L8 (evidence T1): `TestClaudeDefaultAssignmentsMatchRoleTable` RED (undefined) then GREEN. Picker tests were rewritten after the implementation (not observed RED). Behavior change: built-in defaults now cover every role, so General delegation and legacy `default` only fill roles outside the table; the orchestrator key is no longer seeded. Dead `NewClaudeModelPickerState` and `renderRadio` removed (deadcode ratchet).
- L9 (evidence T2): RED `review-risk.md missing "model: haiku"` (#5358) and in-process reviewer `targeted-validator = {}` (#6085); GREEN after `TrimPrefix(..., "review-")` and `savedClaudeReviewAssignment` -> `ResolveClaudeAssignment`. App tests that relied on the long `review-risk` key (the #5358 workaround) now use the picker key `risk`. Smoke: sync with no state renders the user table; with `risk: haiku/high`, `refuter: sonnet/low` the files carry them. Full suite, vet, deadcode, bench green.
- L10 (risk): item 3 (installed defaults and resolution semantics change; persisted format unchanged).
- L11 (verification): independent verifier S0-S4 PASS, no blockers; differential vs main shows only S1-S3 differences (state.json shape unchanged). Native RDD review (lineage review-70d793442d49e245, lenses risk/readability/reliability, range main..454671dd) approved and acknowledged (authority burned). Advisory, non-blocking: R2-001/R3-002 General delegation row now only fills roles outside the default table; R3-001 long `review-<role>` keys no longer honored; R2-002/003/005 leftover "custom"/"balanced" names in tests and picker identifiers; R2-004 three role lists not tied together.
- L12 (user, 2026-12-02): "Ok vamos asi" → remove the General delegation row from the picker (internal `default` stays as a safety fallback), drop the guidance sentence about it, rename leftover Custom/balanced identifiers. RED: picker still rendered "General delegation"; GREEN; full suite, vet, deadcode green.
