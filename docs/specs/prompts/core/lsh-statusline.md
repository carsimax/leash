# Spec: Claude Code status line script (behavior only)

Source asset: `internal/assets/claude/statusline/lsh-statusline.sh`

## 1. Role

- Not a prompt. A bash script Claude Code runs after each turn to draw the status line; no model reads it. It is in this set because it is an installed asset with behavior other parts depend on.
- Installed with mode 0755 to `~/.claude/lsh-statusline.sh`; settings get a `statusLine` entry whose command is `bash ~/.claude/lsh-statusline.sh` (`internal/components/reviewassets/statusline.go:17`, `:20`).
- Input: the status-line JSON document Claude Code writes on stdin. Output: one line on stdout.

## 2. Required behaviors

1. Requires `jq`. Without it, prints the one-line notice `statusline: jq is required` and exits 0, so the status line degrades instead of erroring.
2. Context bridge: when `lsh` is on `PATH`, the same stdin JSON is piped to `lsh statusline --segment` in the background. The script never waits for it and discards its output, so a slow or missing `lsh` cannot delay or change the line. Reason: this is how the context-backstop hook learns the parent's context usage.
3. Prints exactly one line ending in a newline. Segments are separated by a vertical box-drawing bar.
4. Segment order: model; context; 5-hour limit; 7-day limit; repository and git.
5. Model segment: display name in bold in the fixed brand color, then a middle dot and the effort level when one is present.
6. Context segment: label `ctx`, a bar and the used percentage. The bar carries a marker at the auto-compact threshold: taken from the environment variable `CLAUDE_AUTOCOMPACT_PCT_OVERRIDE`, else the same key in the `env` object of the user's settings file, else 95.
7. Rate-limit segments: labels `5h` and `7d`, each with a bar, a percentage and a reset time (a circular-arrow glyph and `HH:MM`; the 7-day one adds weekday and day/month). A segment appears only when its data is in the input.
8. Repository segment: repository name (from the input, else the base name of the working directory); branch after a branch glyph; commits ahead and behind upstream with up and down arrows, computed locally with no network call; added and deleted line counts against `HEAD`. Git is called with optional locks disabled so the script never contends with a running git command.
9. Colors: 24-bit escape sequences only (no 256-color codes). Usage colors by threshold: green below 50, amber from 50, red from 80.
10. Layout: bars stretch to fill the terminal width (`COLUMNS` minus a 4-column margin, default width 120), each between 3 and 25 cells; reset times are dropped when bars would fall below 5 cells; gaps between segments are at least 3 columns.
11. Missing input fields are tolerated: the corresponding segment or part is omitted.
12. macOS only: time formatting uses the BSD form of `date`.

Input fields read: `.model.display_name`, `.effort` (or its `.level`), `.context_window.used_percentage`, `.workspace.current_dir` (or `.cwd`), `.workspace.repo.name`, `.rate_limits.five_hour` and `.rate_limits.seven_day` (`.used_percentage`, `.resets_at`).

## 3. Fixed elements

| Element | Kind | Location |
|---|---|---|
| file name `lsh-statusline.sh`, embedded at `claude/statusline/lsh-statusline.sh` | path | `internal/components/reviewassets/statusline.go:17` |
| settings command `bash ~/.claude/lsh-statusline.sh` | exact | `statusline.go:20`; install tests `internal/components/reviewassets/statusline_test.go:26-96` |
| parses under `bash -n` | syntax check | `statusline_test.go:107` |
| exactly one output line ending in a newline | behavior | `statusline_test.go:120-131` |
| output contains `38;2;193;95;60` and never `38;5;` | substring and negative | `statusline_test.go:132` |
| output contains `Opus`, `high`, `ctx`, `5h`, `7d`, `main` for the fixture input | substrings | `statusline_test.go:135` |
| `lsh` receives the stdin JSON with arguments `statusline --segment` | behavior | `statusline_test.go:199` |
| does not wait for `lsh` (under 2 s with a 3 s fake), leaks nothing from it, output identical with and without `lsh` | behavior | `statusline_test.go:209-252` |
| at least 50 bytes | size | `internal/assets/assets_test.go:426` |

Line numbers in this table are approximate to within a few lines; search by the quoted literal.

### Extracted test literals

Generated mechanically: every string literal in the Go tests of the packages that load this asset which also occurs in the asset today (2 from its home packages, 0 from `internal/cli`, `internal/app` or `e2e`). Each is a substring the tests may require, written as a JSON string (so `\n` is a newline and `\"` a quote). A leading `~` means the literal matches only after whitespace or case normalization (the test normalizes before comparing). Literals shorter than 20 characters without structure are excluded, so the table above stays authoritative for short tokens; a few entries may be coincidental matches used for another asset. When in doubt, keep the literal.

Home packages:

```text
"statusline --segment"  <- internal/components/reviewassets/statusline_test.go:199 (TestStatusLineScriptFeedsBridgeInBackgroundWithoutChangingOutput)
"#!/bin/bash\n"  <- internal/components/uninstall/service_test.go:730 (TestCompleteUninstallRemovesLeashStatusLine)
```

## 4. Relations

- `lsh statusline --segment` (Go, `internal/cli`): receives the JSON and records context usage; the routing block's "Long-session backstop" depends on that record.
- Settings merge (`reviewassets/statusline.go`): owns the `statusLine` entry. A user's own status line is a settings concern, not a script concern.
- No prompt refers to the script.

## 5. Size today

90 lines, 730 words. Never loaded by a model.

## 6. Observations

- A rewrite is a reimplementation, not prompt work: the tests above are behavioral and none compares bytes, so any script that satisfies them is acceptable.
- The script is dense (long single-line functions); layout arithmetic is the hard part to reproduce and is covered by no test beyond "one line".
- Untested behaviors worth a test before rewriting: the auto-compact marker source order, the reset-time hiding at narrow widths, the ahead/behind counts, and the missing-`jq` path.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/statusline_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/components/reviewassets/statusline_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
| `internal/components/uninstall/service_test.go` | deleted; covered by `internal/components/uninstall/uninstall_contract_test.go` |

It also names 2 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestCompleteUninstallRemovesLeashStatusLine`, `TestStatusLineScriptFeedsBridgeInBackgroundWithoutChangingOutput`.
