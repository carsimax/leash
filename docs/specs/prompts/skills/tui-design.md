# tui-design

## 1. Role

A method for designing, critiquing and polishing terminal user interfaces, with rendered screenshots as the evidence for every change. The intended feel is an IDE inside a terminal: dense, calm, built for developers, without retro styling. Loaded by the orchestrator or a writer agent working on a TUI (in this repository, the Bubbletea screens). Web interfaces are out of scope.

Should trigger:

- "Redesign my terminal UI, the sidebar and status bar look rough"
- "Critique this TUI layout and polish it with a screenshot as proof"
- "Redesign the sidebar of the terminal interface"
- "Make this screen feel like an IDE in the terminal"

Near-misses:

- "Write teatest tests for the Bubbletea model" (go-testing)
- "Write an onboarding README for the project" (cognitive-doc-design)
- "Restyle the web dashboard" (web UI)
- "Fix the crash when the list is empty" (a defect, not design)

## 2. Required behaviors

Main file:

1. **Judge rendered output.** Capture a PNG before and after each change. Reason: reading code does not reveal alignment, density or color problems.
2. **Read the craft reference first.** `references/terminal-craft.md` is read before any other reference because it defines the vocabulary the others use.
3. **Prefer familiar IDE patterns to invention.** Brand identity comes from the palette, the density and one signature move.
4. **Rows are costly.** No blank rows or nested boxes used to express hierarchy.
5. **Each fact appears once per screen.**
6. **One command, one target at a time**, and no polishing of a look that is about to be replaced.
7. **Render paths do no I/O**; caches are keyed on style, width and theme.
8. **Mockups use only what a terminal can draw**: a character grid, foreground and background colors, attributes, box-drawing glyphs.
9. **Choose a command by need.**

   | Need | Command |
   |---|---|
   | Record design intent | `document` |
   | Plan a new screen or change | `shape` |
   | Score the current UI | `critique` |
   | Reduce noise or restructure | `distill`, `layout`, `quieter` |
   | Fix type roles or color | `typeset`, `colorize`, `bolder` |
   | Edge cases and sizes | `harden`, `adapt` |
   | Final pass | `polish` |

10. **Procedure.** Write or read the project's `DESIGN.md`; capture the current screen at three sizes (180x50, 140 columns as the layout breakpoint, 80x24); run the chosen command and apply its fixes; capture again and compare, for at most three rounds; finish with `polish` and the focused tests for the code touched.
11. **Report.** Target screen and command run; paths of the before and after PNGs; fixes tagged P0 to P3; open items; checks run.
12. **References section** lists `NOTICE.md` (attribution) and the five reference files.

### `references/terminal-craft.md` (read first, for every TUI task)

Opens with a contents line. Seven topics:

- **Medium.** A terminal is a grid of cells with foreground/background colors, attributes (bold, dim, underline, reverse) and box-drawing glyphs. A mockup that needs pixels, shadows or fonts cannot ship.
- **Hierarchy.** Built from position, then weight, then color contrast, in that priority. Four type roles: title, value, label, meta. Structure comes from indentation and alignment, not boxes.
- **Density.** IDE-like: many facts, little padding; every row carries information; related facts share a row; at most one blank row between groups.
- **Color roles.** Color is assigned by meaning: text, muted, accent, success, warning, error, focus. Few hues. Checked on dark and light backgrounds. The strongest color is reserved for the item needing action.
- **IDE vocabulary.** Sidebar or rail, tabs, status bar, breadcrumb, command palette, gutter, problems list. Reason: familiar patterns cost no learning.
- **Refuse list** (eleven patterns to decline, because each spends rows or attention without informing): blank rows as separators everywhere; nested boxes as hierarchy; the same fact twice; decorative borders around single items; ASCII-art banners; rainbow color without role meaning; emoji as status indicators; spinners that move when nothing loads; truncation that hides the distinguishing part of a name; layouts usable only on a wide terminal; hardcoded colors that ignore the theme.
- **Verification checklist.** Captures at 180x50, 140 columns and 80x24; the primary fact is visible at 80x24; each color maps to one role; no fact appears twice; focus and selection are visible without relying on color alone; long names, empty lists and narrow widths do not break the layout.

### `references/commands.md` (opened when the command table names a command)

Each command has one target and one kind of change; run it, capture the result, stay within its rules. Twelve commands:

- `shape`: plan before building. Ask two or three questions (who uses the screen, what decision it supports, what must be visible at 80x24). Output is a design brief, no code.
- `distill`: remove what does not earn its row: repeated facts, decorative borders, labels the data already implies. Keep each fact where the reader looks first.
- `layout`: structure and spacing. Align columns, one rail width, spacing on the scale in `DESIGN.md`; check the 140-column breakpoint and the 80x24 floor.
- `typeset`: assign the four type roles. Roles differ by weight or color, never decoration. Prose wraps at 60 to 80 columns.
- `quieter`: for loud screens. Demote color and bold that mark routine states; strongest color only for the one thing needing action.
- `bolder`: where the key signal is lost. Strengthen the focus row, active item or error, and nothing else.
- `colorize`: color by role. Map each color to a palette meaning, consistent across screens; check contrast on dark and light.
- `clarify`: rewrite labels, empty states and error text to say what happened and what to do next in plain words.
- `harden`: edge cases: long names, empty lists, missing data, unicode width, narrow terminals, slow loads.
- `adapt`: hold across sizes. Define what collapses or hides at each breakpoint; the primary fact stays visible at 80x24.
- `polish`: final pass. Classify each remaining difference as drift (departure from `DESIGN.md`), defect, or taste. Fix drift and defects; list taste items as open.
- `document`: write or update `DESIGN.md` from the shipped UI, per `design-doc.md`.

`clarify` exists in this file but not in the command table of `SKILL.md`.

### `references/critique.md` (opened when `critique` runs)

Scoring is done from the captured PNGs, not from code.

- **Ten heuristics**, each 0 (absent) to 4 (excellent), total out of 40: clear hierarchy; each fact shown once; density suited to the task; consistent color roles; familiar IDE vocabulary; state visibility (focus, selection, loading, error); discoverable keyboard path; behavior at 80x24 and the 140 breakpoint; readable text (contrast, wrapping, alignment); calm at rest (no noise when nothing needs attention).
- **Bands.** 36-40 ship; 28-35 good with minor fixes; 20-27 needs a focused round; 12-19 needs rework; below 12 redesign.
- **Cognitive-load check.** Count the distinct things a reader must track on the screen and must remember between screens; more than a handful without grouping is a finding.
- **Personas.** A developer glancing mid-task; a first-time user; a keyboard-only power user.
- **Severity.** P0 blocks use or hides data; P1 causes wrong decisions or confusion; P2 hurts clarity or consistency; P3 taste or polish. Tie-breaker between P1 and P2: would a user report it? If yes, P1.
- **Report in eight parts, in order.** Target and captures; total score and band; heuristic table; cognitive-load findings; persona notes; issues; what works and should be kept; next command.
- **Issue format.** `[P?] what / why it matters / fix / command`, illustrated by one example about a status bar repeating a fact, resolved with `distill`.

### `references/design-doc.md` (opened for `document`, or when the project's design tokens are needed)

`DESIGN.md` records intent so later rounds can measure drift.

- **Frontmatter tokens** (YAML at the top of `DESIGN.md`): `colors` (named palette entries); `roles` (which color serves text, muted, accent, success, warning, error, focus); `glyphs` (`✓ ● ○ ▾ ▸`); `spacing` (allowed gaps); `widths` (rail 50 columns, breakpoint 140 columns).
- **Eight sections in fixed order**, each with its rule named in bold: overview and feel; colors and roles; type roles; layout and widths; components (rows, rails, status bar, panels); states (focus, selection, loading, error, empty); motion and refresh; do and do not. Rules get citable names, for example a "One Fact Rule" stating that a fact appears once per screen.
- **Writing rule.** If `DESIGN.md` exists, propose a diff and leave the file unchanged until the user accepts; reason: overwriting loses decisions made by others. If it does not exist, derive it from the current UI and the captures.

### `references/visual-loop.md` (opened when capturing a screen)

- **Capture.** Use the repository's capture harness, which serves the app through ttyd and screenshots it with headless Chrome. If the harness is unavailable, fall back to `tmux capture-pane -p` and attach the text. Send no keystrokes beyond the scripted ones; reason: extra input changes the state being judged. Scratch files live in a temporary directory outside the worktree.
- **Loop.** Capture at the three sizes; critique and list issues P0 to P3; apply the fixes for one command; capture again and compare with the first captures; stop after three rounds, or sooner when no P0, P1 or P2 issue remains.
- Mockups are optional and made only when they clarify a choice the captures cannot show.

### `NOTICE.md`

Attribution; see the README for what it must keep.

## 3. Fixed elements

| Element | Value | Kind and location |
|---|---|---|
| Files | `internal/assets/skills/tui-design/SKILL.md`, `NOTICE.md`, `references/commands.md`, `references/critique.md`, `references/design-doc.md`, `references/terminal-craft.md`, `references/visual-loop.md`; each must exist and be non-empty after install | structural; `internal/components/skills/inject_test.go:71-84` |
| `name` | `tui-design` | frontmatter test; `internal/model/types.go:75`; `internal/catalog/skills_test.go:50` |
| `NOTICE.md` | must remain, at least 50 bytes; credit content per README | structural (`inject_test.go:80`, `internal/assets/assets_test.go:426`) plus licence courtesy |
| Description | free wording within the frontmatter rules | `internal/assets/skills_frontmatter_test.go:27-89` |
| Positive routing prompts | "Redesign my terminal UI, the sidebar and status bar look rough"; "Critique this TUI layout and polish it with a screenshot as proof" | routing; `internal/components/agentguidance/testdata/routing/tui-design.json` |
| Negative routing prompts | "Write teatest tests for the Bubbletea model" (owner `go-testing`); "Write an onboarding README for the project" (owner `cognitive-doc-design`) | routing; same file |
| Owner in other fixtures | top 3 for "Redesign the sidebar of the terminal interface" (cognitive-doc-design) | routing |
| Command names | `document`, `shape`, `critique`, `distill`, `layout`, `quieter`, `typeset`, `colorize`, `bolder`, `clarify`, `harden`, `adapt`, `polish` | convention; they must match between `SKILL.md`, `commands.md` and `critique.md` |
| Numbers | capture sizes 180x50, 140 columns, 80x24; rail 50 columns; three rounds; ten heuristics scored 0-4; the five score bands; severities P0-P3 | convention; they must match across the files that repeat them |

No substring test targets any of the seven files. Global checks from the README apply to each of them, including the 50-byte minimum.

Description tokens the routing prompts rely on: terminal, UI, TUI, redesign, sidebar, status bar, polish, critique. The current description says "PNGs" while the prompt says "screenshot"; no token overlap there. Keep "Bubbletea", "teatest" and "tests" out of the description.

## 4. Relations

- Self-contained: refers only to its own `NOTICE.md` and references.
- Its methodology is credited to the impeccable project (Apache-2.0); the notice states that no files from it are redistributed.
- Conceptually adjacent to `go-testing` (Bubbletea model tests) and to the repository's `internal/tui`; neither is named.

## 5. Size today

| File | Lines | Words |
|---|---|---|
| `SKILL.md` | 62 | 403 |
| `NOTICE.md` | 7 | 66 |
| `references/commands.md` | 80 | 344 |
| `references/critique.md` | 64 | 322 |
| `references/design-doc.md` | 33 | 195 |
| `references/terminal-craft.md` | 48 | 340 |
| `references/visual-loop.md` | 20 | 160 |

## 6. Observations for the rewriter

- **Clean-room care.** The command names, P0-P3 scale and the idea of a design-context file are credited as taken from impeccable. Write every description from this specification alone and do not consult that project. Keep `NOTICE.md` and update its list of borrowed ideas only if the rewrite stops using one.
- The notice mentions "operate-mode guidance" and "product and design context files"; the current skill has `DESIGN.md` as the design context file and no separate product file or clearly named operate mode. The notice may credit more than the skill uses; that is harmless, and removing a credit is the riskier direction.
- Inconsistencies to resolve: `clarify` is missing from the command table in `SKILL.md`; the "repository's capture harness" is not named or located (in a project without one, only the tmux text fallback applies, which contradicts the "PNG before and after" rule, so say that text captures are the accepted substitute when no harness exists); the stop condition is stated as "three rounds" in the skill and "three rounds or no P0-P2 left" in the loop reference.
- Repeated across files: the three capture sizes (four places), "each fact once" (four places), strongest color reserved for the action item (three places), color roles list (two places), the four type roles (three places). The craft reference is the natural single home; other files can refer to it.
- "One signature move" is not explained anywhere. Either define it (a single distinctive visual element that identifies the product) or drop it.
- The rule about render paths and caches is an implementation constraint specific to Bubbletea-style renderers, sitting among design rules without a reason. The reason is that render functions run on every frame, so I/O there causes stutter and stale captures; state it.
- "More than a handful" in the cognitive-load check is vague; a number or range would make critiques comparable.
- Glyph tokens include characters whose width varies by terminal font; the hardening command already mentions unicode width, so a cross-reference is enough.
- Behavior evals: before any edit, a capture command runs and a "before" image path is recorded; after the edit an "after" path exists; the first reference read is the craft file; a critique report has ten heuristic scores, a total out of 40, a band and issues in the bracketed format; an existing `DESIGN.md` is not overwritten without acceptance; no more than three capture rounds occur; the final report tags fixes with P-levels.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/assets/skills_frontmatter_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/catalog/skills_test.go` | deleted; covered by `internal/catalog/catalog_contract_test.go` |
| `internal/components/skills/inject_test.go` | deleted; covered by `internal/components/skills/skills_contract_test.go` |
