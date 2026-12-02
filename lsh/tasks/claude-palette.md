# claude-palette

Objective: replace the Rose Pine TUI palette with Claude's palette for light and dark terminals, install two Claude Code custom themes built from it, and give every installed subagent a label color that those themes render with the same palette.
Branch: `feat/claude-palette`. Delivery: `ask-on-risk`. Test runner: `go build ./... && go vet ./... && go test ./...` (`scripts/test.sh -count=1` for the full run).

## Specs

- S1 (source palette, from the user's image): `#C15F3C` (193, 95, 60), `#FFFFFF`, `#F4F3EE` (244, 243, 238), `#B1ADA1` (177, 173, 161). "Usar la escala de colores de claude".
- S2 (TUI, both terminal backgrounds): "Vamos a trabajar sobre esa paleta para ambos casos de entorno, esto deberia aplicar tanto en la tui". Every color in `internal/tui/styles/styles.go` becomes a `lipgloss.AdaptiveColor{Light, Dark}` using the S5 table; the comment "Rose Pine color palette" is replaced. Existing exported names keep working for callers (rename only if every caller and test is updated in the same change). Status colors stay distinguishable (decision L5).
- S3 (Claude Code themes): "...como un tema especifico para claude". Install/sync for Claude writes `~/.claude/themes/leash-dark.json` (`"name": "Leash Dark"`, `"base": "dark"`) and `~/.claude/themes/leash-light.json` (`"name": "Leash Light"`, `"base": "light"`), schema `{name, base, overrides}` per https://code.claude.com/docs/en/terminal-config, overrides from the S5 table. Install only: lsh NEVER writes or changes the `"theme"` key in `settings.json` (decision L6). Files are managed like the native agent files: included in the same pre-install snapshot/backup (`NativeAgentFileNames` callers in `internal/cli/run.go` and `internal/cli/sync.go`), second sync is a no-op, uninstall removes them where it removes the native agents. The legacy gentleman theme cleanup stays unchanged and must not touch `leash-*.json`.
- S4 (subagent label colors): "Tambien para el los colores de las etiquetas de los subagentes, la idea es una integracion completa". Every agent in `internal/assets/claude/agents/*.md` gets a `color:` frontmatter field with the value from the S5 assignment, and both themes override the 8 `<color>_FOR_SUBAGENTS_ONLY` tokens (`red`, `blue`, `green`, `yellow`, `purple`, `orange`, `pink`, `cyan`) with the S5 values. Valid `color` values are only those 8 names (https://code.claude.com/docs/en/sub-agents).
- S5 (palette mapping, parent design decision, may be tuned by the user later):

  | Role | Dark terminal | Light terminal |
  |---|---|---|
  | accent (TUI title/selected/frame; theme `claude`, `promptBorder`, `permission`) | `#C15F3C` | `#C15F3C` |
  | heading (TUI `Mauve`, `Peach`) | `#D97757` | `#A84F31` |
  | text (TUI `Text`; theme `text`) | `#F4F3EE` | `#1F1E1D` |
  | subtext (TUI `Subtext`; theme `inactive`) | `#B1ADA1` | `#6B675E` |
  | border/overlay (TUI `Overlay`, `Surface`, `Base`; theme `subtle`) | `#6B675E` | `#B1ADA1` |
  | success (TUI `Green`, `Teal`; theme `success`) | `#8FB573` | `#4E7A3A` |
  | error (TUI `Red`; theme `error`) | `#E07A5F` | `#B23A2E` |
  | warning (TUI `Yellow`; theme `warning`) | `#E9B872` | `#9A6A12` |
  | info (TUI `Blue`, `Lavender` if still needed as non-accent; theme `suggestion`, `planMode`) | `#8FA8C8` | `#3E5F8A` |

  Subagent tokens (`<color>_FOR_SUBAGENTS_ONLY`), dark / light: `orange` `#C15F3C`/`#C15F3C`, `red` `#E07A5F`/`#B23A2E`, `yellow` `#E9B872`/`#9A6A12`, `green` `#8FB573`/`#4E7A3A`, `cyan` `#7FB7B0`/`#2F6F68`, `blue` `#8FA8C8`/`#3E5F8A`, `purple` `#A99BC4`/`#5E4E86`, `pink` `#D9A0A0`/`#9A4F5A`.

  Agent `color:` assignment: `lsh-work` orange, `lsh-explore` cyan, `lsh-verify` green, `lsh-fix` yellow, `lsh-judge-a` purple, `lsh-judge-b` pink, `review-risk` red, `review-resilience` yellow, `review-readability` blue, `review-reliability` green, `review-refuter` purple.

- S6 (statusline): "Podemos agregar en este cambio que el instalador de lsh replique mi statusline pero con la paleta de colores". Install/sync for Claude writes `~/.claude/lsh-statusline.sh`, a port of the user's `~/.claude/statusline-command.sh` (same segments and layout: model/effort, ctx bar with autocompact marker, 5h and 7d limits with reset times, repo, branch, ahead/behind, +/- diff, width-adaptive layout, `jq` guard) recolored with 24-bit escapes (`\e[38;2;R;G;Bm`) using mid tones readable on light and dark backgrounds: model bold `#C15F3C`, effort `#D97757`, dim/separators/empty bar `#8A867B`, level ok (<50) and additions `#6E9A52`, level warn (50-79) and ahead `#C8932A`, level high (>=80), autocompact marker, behind and deletions `#C8553D`, repo `#5E86A8`, branch `#8E7CB8`. Comments in English; weekday names from the system locale (`date +%a`) instead of hardcoded Spanish names. Settings: every install/sync sets `"statusLine": {"type": "command", "command": "bash ~/.claude/lsh-statusline.sh"}`, replacing any existing entry; the previous settings.json is backed up and restorable (decision L9). The user's own `statusline-command.sh` is never modified or deleted.

## Tasks

- T1 [S1, S2, S5] adaptive Claude palette in the TUI — route: lsh-work (writer trigger) — status: done — commit: 6893ddb16
- T2 [S1, S3, S4, S5] leash-dark/leash-light themes + agent `color:` frontmatter — route: lsh-work (writer trigger) — status: done — commit: see L10
- T3 [S6, S5] lsh statusline script + statusLine setting — route: lsh-work (writer trigger; after T2, shares internal/cli/run.go and sync.go) — status: done — commit: see L11

## Log

- L1 (user, original request, 2026-12-02): "Vamos a trabajar con una propuesta de cambio es ma visual para leash: - Usar la escala de colores de claude" + image with `#C15F3C`, `#FFFFFF`, `#F4F3EE`, `#B1ADA1`.
- L2 (user): "Vamos a trabajar sobre esa paleta para ambos casos de entorno, esto deberia aplicar tanto en la tui, como un tema especifico para claude"
- L3 (user): "Tambien para el los colores de las etiquetas de los subagentes, la idea es una integracion completa"
- L4 (evidence): docs https://code.claude.com/docs/en/terminal-config: custom theme `base` is one of dark/light (+daltonized/ansi), no `auto`; selection value `custom:<slug>`; subagent colors overridable via `<color>_FOR_SUBAGENTS_ONLY`. Hence two themes. TUI palette lives only in `internal/tui/styles/styles.go:6-20`; no `Background(` use in the TUI.
- L5 (decision, parent default, user did not answer): keep warm green/red/yellow status colors so success/error remain distinguishable.
- L6 (user decision): "Install only (Recommended)" — write both theme files; never touch `"theme"` in settings.json.
- L7 (evidence): T1 6893ddb16. RED (build fail: colors not AdaptiveColor) then GREEN; go build, vet tui, test tui, gofmtcheck OK; no goldens changed. Parent spot check: go test ./internal/tui/styles OK. Risk: none.
- L8 (user): "Podemos agregar en este cambio que el instalador de lsh replique mi statusline pero con la paleta de colores"
- L9 (user decision): "Always point to lsh" — set statusLine to lsh's script on every install/sync, replacing the current entry (backed up, restorable). Risk: item 1 (changes an existing key in the user's settings.json) → independent verifier at feature end.
- L10 (evidence): T2. Themes from embedded assets `internal/assets/claude/themes/`, installed by `reviewassets.InstallThemes` (journaled, idempotent) at the end of `InstallNativeAgents`; snapshot paths added in cli/run.go and sync.go; complete Claude uninstall removes only the two leash-*.json (and empty themes/). Uninstall never removed native agents (pre-existing, pinned). 11 agents got `color:`; agent hashes/digest re-pinned. RED not captured (tests written with impl). go build/vet OK; reviewassets/uninstall/assets/agentguidance OK; cli Sync|Install|Run: 3 engram-download failures identical on base copy (pre-existing: TestRunInstallForwardsForceCommunityToolsToTheInstallRuntime, TestInstallLeavesNoDanglingSharedReferences, TestInstallRefreshesSharedReferencesInCompatibilityRoot). Dry-run differential identical. Parent spot check: reviewassets + uninstall tests OK. Risk: none. Note: user edits to leash-*.json are overwritten on sync.
- L11 (evidence): T3. Script `internal/assets/claude/statusline/lsh-statusline.sh` (0755), `reviewassets.InstallStatusLine` via `MergeJSONCObjects` + `__replace__` under mutationjournal, called from `nativeReviewAgentStep.Run` (global scope only); snapshot adds script + settings.json; uninstall removes script and statusLine only when owned (RemoveJSONCMembers). RED: vet undefined InstallStatusLine; GREEN statusline tests incl. real bash run (one line, 38;2;193;95;60, no 38;5;). cli failures: 6 engram-download, all 6 confirmed failing identically on base (parent ran the 3 unlisted on a base worktree). Known limit: settings.json with comments inside statusLine or duplicate keys makes install error (journal restores). Risk: item 1 (replaces existing statusLine in user settings.json) -> independent verifier.
- L12 (evidence): independent verifier PASS S1-S6 (isolated HOME install/sync/restore/uninstall, statusline output identical to the user's except weekday locale). Advisories caused by the change, fixed: (a) sync replacing a foreign statusLine wrote 6/4 indentation, next sync re-indented; root cause shared `filemerge.indentJSONCValue`, fixed + RED/GREEN tests; (b) themes no longer installed under workspace scope (`InstallOptions.SkipThemes`). Pre-existing, not fixed: decimal percentages drop bars, permissions step drops JSONC comments, line wider than COLUMNS at 60. Fix risk: item 3 (shared filemerge helper; filemerge suite green).
- L13 (evidence): native review lineage review-7262c6b3356483f4 (granted; lenses risk, reliability; range a0fdff9ed..7c873d74c) approved and acknowledged (authority burned). Feature closed; push/PR/merge and `go install ./cmd/lsh && lsh sync` are the user's decisions.
