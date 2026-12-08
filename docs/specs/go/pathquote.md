# Package `internal/pathquote` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/pathquote`

## 1. Purpose

Two pure string helpers for rendering dynamic values inside text that a user
or agent may copy into a shell:

- `Quote` renders a filesystem path between double quotes without altering
  its bytes (Go's `%q` verb is unsuitable because it doubles backslashes, so a
  Windows-style path would no longer equal the real path and
  `strings.Contains(message, path)` would fail).
- `ShellWord` renders any value as one safe POSIX shell word.

The package depends only on the standard library (`strings`). It must not
import any other package of this module.

### Importers

| Importer file | Identifiers used |
|---|---|
| `internal/reviewtransaction/compact_reclaim.go` | `Quote` |
| `internal/reviewtransaction/compact_reconcile.go` | `Quote` |
| `internal/reviewtransaction/rar_unsupported_filesystem.go` | `Quote` |
| `internal/reviewtransaction/authority_disposition_execute.go` | `Quote` |
| `internal/reviewtransaction/status.go` | `Quote` |
| `internal/cli/review_mode.go` | `Quote` |
| `internal/cli/review_next_transition.go` | `Quote`, `ShellWord` |

All 13 `Quote` call sites embed the result in printed command suggestions
(typically after `--cwd `). Many tests in those packages compare whole
messages byte for byte, so the output of both functions is a frozen contract.

## 2. Exported API

```go
func Quote(path string) string
func ShellWord(value string) string
```

No exported types, constants or variables. The package's test file
(`quote_test.go`, `package pathquote`) references only these two functions; no
unexported identifier is required by tests.

## 3. Behavior

Both functions are pure, total (never panic, never fail), deterministic,
allocation-only, and safe for concurrent use. Neither touches the filesystem
or the environment; `Quote` does not check that the path exists and does not
clean or normalize it.

### 3.1 `Quote`

Result = `"` + input with every `"` byte replaced by the two bytes `\"` + `"`.
Nothing else is changed: backslashes, spaces, tabs, newlines, `$`, backticks,
non-ASCII bytes and invalid UTF-8 all pass through untouched.

| Input | Output |
|---|---|
| `/home/dev/repo` | `"/home/dev/repo"` |
| `C:\Users\dev\repo` | `"C:\Users\dev\repo"` (single backslashes kept) |
| `C:\Users\dev name\repo` | `"C:\Users\dev name\repo"` |
| `/home/dev/"odd"/repo` | `"/home/dev/\"odd\"/repo"` |
| (empty) | `""` (two quote characters) |
| `日本` | `"日本"` |
| `a` TAB `b` | `"a` TAB `b"` (raw tab) |

Invariant: for any path without a `"` byte,
`strings.Contains(Quote(p), p)` is true and `len(Quote(p)) == len(p)+2`.

Note that this is a display quoting, not a full shell quoting: `$`, backtick
and `\` are still interpreted by a POSIX shell inside double quotes. That is
the current, relied-upon behavior; do not "strengthen" it.

### 3.2 `ShellWord`

Allowlist rule. A value is returned unchanged when it is non-empty and every
rune is one of:

- ASCII letters `a`–`z`, `A`–`Z`
- ASCII digits `0`–`9`
- the nine punctuation characters `-` `_` `=` `.` `/` `:` `,` `+` `@`

Otherwise (empty string, or any other rune, including all non-ASCII runes,
whitespace, `~`, `%`, `*`, `\`, `"`, `$`) the result is the value wrapped in
single quotes, with every embedded single quote replaced by the four-byte
sequence `'\''` (close quote, escaped quote, reopen quote).

| Input | Output |
|---|---|
| `sha256:abc-123` | `sha256:abc-123` |
| `-_=./:,+@` | `-_=./:,+@` |
| `two words` | `'two words'` |
| `o'brien` | `'o'\''brien'` |
| `$(touch marker)` | `'$(touch marker)'` |
| (empty) | `''` |
| `é` | `'é'` |
| `~` | `'~'` |
| `a\b` | `'a\b'` |
| `a"b` | `'a"b'` |
| `%` | `'%'` |
| `'` | `''\'''` |

(The non-table rows above the last five are pinned by tests; the rest were
observed with a throwaway probe against the current implementation.)

## 4. Data formats

None beyond the string forms above.

## 5. Test inventory

`quote_test.go` (internal test package):

- `TestQuote`: Windows path keeps single backslashes; POSIX path wrapped
  unchanged; path with spaces; embedded double quote escaped; empty path.
- `TestShellWord`: safe value unquoted; spaces quoted; single-quote splice;
  command substitution quoted; empty value quoted.

Behaviors with no test:

1. `Quote` leaves `$`, backtick, tab, newline and non-ASCII bytes untouched.
2. `Quote` with several double quotes (every occurrence escaped, not only the first).
3. `ShellWord` passes each of the nine allowed punctuation characters and all
   three alphanumeric classes; a string made only of them is unchanged.
4. `ShellWord` quotes non-ASCII letters and digits (the allowlist is ASCII only).
5. `ShellWord` quotes `~`, `%`, `*`, `\`, `"`, tab and newline.
6. `ShellWord` with several single quotes, and with a value that is only a single quote.
7. The `strings.Contains(Quote(p), p)` invariant.

## 6. Improvement notes

- When the input needs no rewriting, build the result with a single
  allocation (known final length); avoid a replace pass when the special
  character is absent.
- Decide the `ShellWord` allowlist with a constant-time per-byte check (a
  lookup table or range tests) rather than a substring search per rune; any
  byte >= 0x80 is unsafe, so the scan can work on bytes.
- Keep the two functions free of dependencies and of any platform switch.
- Hazard to preserve, not fix: `Quote` is not injection-safe for a shell.
  Callers that need safety use `ShellWord`. Changing `Quote` would break
  byte-exact message tests in `internal/cli` and `internal/reviewtransaction`.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/pathquote/quote_test.go` | deleted; covered by `internal/pathquote/quote_contract_test.go` |
