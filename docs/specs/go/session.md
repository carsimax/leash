# Package `internal/session` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/session`

Source files today: `session.go`. Package name `session`.

## 1. Purpose

Gives every Claude Code session a private scratch directory:

- **Start** (SessionStart hook): create the directory under the system temp
  root, record it in a per-session ledger, append an `export TMPDIR=...` line
  to the hook's env file, and clean up after sessions that ended without
  saying so.
- **End** (SessionEnd hook): remove the session's directory and ledger.

Every operation **fails silently**: no function returns an error, nothing is
logged, nothing panics on bad input. A failed `Start` returns `""`.

```text
<Env.Home>/.lsh/scratch/              created on demand, mode 0700
  <session id>.json                   ledger, mode 0600
<resolved temp root>/lshXXXXXX        scratch directory, mode 0700
```

The package removes directories, so most of its rules are about proving a
directory is its own before deleting it (3.4). The ledger is a user-writable
file and is treated as untrusted input.

Dependencies: standard library and `internal/components/filemerge`
(`WriteFileAtomic`). External command: `ps` (3.1), only through the default
start-token probe.

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/cli/session_hook.go` | `DefaultEnv`, `Start` (result discarded), `End`; reads `Env.Home` afterwards |
| `internal/cli/review_session_permission.go` | `Ledger` (decodes a ledger file into it and reads its fields) |

## 2. Exported API

```go
type Ledger struct {
	SessionID  string `json:"session_id"`
	Pid        int    `json:"pid"`
	StartToken string `json:"start_token,omitempty"`
	TempRoot   string `json:"temp_root"`
	ScratchDir string `json:"scratch_dir"`
}

type Env struct {
	Home, TempDir, EnvFile string
	Pid                    int
	Now                    func() time.Time
	Alive                  func(pid int) bool
	StartToken             func(pid int) string
}

func DefaultEnv() Env
func Start(e Env, id string) string
func End(e Env, id string)
```

`Start` and `End` take `Env` by value. Tests build `Env` with keyed literals
and replace the three function fields; the implementation must call
`e.Now`, `e.Alive` and `e.StartToken` and never the defaults directly. All
three must be non-nil when `Start` or `End` is called (a nil probe panics;
callers always go through `DefaultEnv` or set them).

No exported constants, variables or error values.

### Unexported identifiers the package's own tests use (must exist, same shape)

| Identifier | Shape | Contract |
|---|---|---|
| `scratchName` | `var scratchName *regexp.Regexp` (tests call `scratchName.MatchString`) | Matches exactly the scratch directory base names: `^lsh[A-Za-z0-9]{6}$`. |
| `writeLedgerFile` | `func writeLedgerFile(path string, l Ledger) error` | Creates the parent directory (`MkdirAll`, `0700`), writes the ledger in the format of section 4 atomically, leaves the file at mode `0600` (forced even when the file existed with another mode). Returns the first error. |

### Names declared by test files (do not reuse in non-test code)

`session_test.go` (package `session`): type `fixture` with method
`ledgerPath`, `newFixture`, `writeLedger`, and the tests `TestStart*`,
`TestSweep*`, `TestEnd*`. Note that `ledgerPath` there is a method on the
test's `fixture` type; a method of the same name on `Env` does not collide,
but a package-level function `ledgerPath` or `writeLedger` would be confusing
and `writeLedger`/`newFixture`/`fixture` at package level would collide.
`session_contract_test.go` is in the external package.

`.deadcode-baseline.txt` names nothing in this package.

## 3. Behavior

### 3.1 `DefaultEnv()`

| Field | Value |
|---|---|
| `Home` | `os.UserHomeDir()`; `""` when it fails |
| `TempDir` | `os.TempDir()` (honors `TMPDIR`) |
| `EnvFile` | `$CLAUDE_ENV_FILE` (may be empty) |
| `Pid` | `os.Getppid()` — the hook's parent, which is the Claude Code process |
| `Now` | `time.Now` |
| `Alive` | pid `<= 0` → false. Otherwise send signal 0 to the pid: no error, or "operation not permitted", → true; anything else → false. |
| `StartToken` | run `ps -o lstart= -p <pid>` with the current environment plus `LC_ALL=C` and `TZ=UTC`; return the trimmed standard output, or `""` when the command fails. The value is only ever compared for equality. |

### 3.2 Session id rule

Valid: 1 to 128 characters; the first is an ASCII letter or digit; the rest
are ASCII letters, digits, `.`, `_` or `-`
(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`). So `x..y` is valid; `.a`, `-a`, `_a`,
`a/b`, `../x`, `a b`, the empty string and anything longer than 128 are not.

`Start` and `End` do nothing at all (no file created, read or removed) when
the id is invalid or `e.Home` is empty; `Start` then returns `""`.

### 3.3 Liveness of a ledger's owner

A ledger's owner is **live** when `e.Alive(ledger.Pid)` is true **and** the
start token does not prove a different process: with `now = e.StartToken(ledger.Pid)`,
the owner is dead only if the recorded token and `now` are both non-empty and
differ. An empty recorded token, or an unreadable current token, counts as
live. The pid judged is the one in the ledger, not `e.Pid`.

### 3.4 When a recorded scratch may be removed

Given a ledger, the scratch is removed (recursively) only if **every** check
passes. The checks, in order; the first that fails keeps the directory:

1. `scratch_dir` is non-empty, absolute, and its base name matches
   `^lsh[A-Za-z0-9]{6}$`.
2. `e.TempDir` resolves (`filepath.EvalSymlinks`); `temp_root` is non-empty
   and equals that resolved path exactly; and the parent of `scratch_dir`
   equals `temp_root` exactly. A ledger recorded under another temp root, an
   aliased (unresolved) root, or a nested directory fails here.
3. `scratch_dir` exists (`Lstat`). When it does not, there is nothing to
   remove.
4. It is a real directory, not a symlink and not a file.
5. Resolving symlinks on `scratch_dir` returns the same path.
6. It is owned by the current user id.

A kept directory is not an error and is never retried.

### 3.5 `Start(e, id) string`

1. Reject per 3.2.
2. Read `<Home>/.lsh/scratch/<id>.json`. A missing or undecodable file counts
   as "no previous ledger".
3. **Reuse**: if there is a previous ledger, its owner is live (3.3) and its
   scratch passes every check of 3.4 (so it exists), use `scratch_dir` as the
   result. The ledger is not rewritten (content and modification time stay).
4. **Otherwise create**:
   1. If there was a previous ledger, remove its scratch under the rules of
      3.4 (kept when a check fails).
   2. Resolve `e.TempDir`; on failure return `""`.
   3. Create a directory `<resolved root>/lsh` + six characters drawn from a
      cryptographic random source over `A-Z`, `a-z`, `0-9`, with mode `0700`.
      The root must be absolute. On a name collision try again, at most five
      attempts in all; any other error, or five collisions, → return `""`.
      Resolve the new path; if that fails remove the directory and return `""`.
   4. Write the ledger (section 4) with `session_id = id`, `pid = e.Pid`,
      `start_token = e.StartToken(e.Pid)`, `temp_root` = the resolved root,
      `scratch_dir` = the resolved new directory. If the write fails, remove
      the new directory and return `""` (no env line, no sweep).
   5. The result is the new directory path (root joined with the name; equal
      to the resolved path in practice).
5. If `e.EnvFile` is non-empty, append one line to it:
   `export TMPDIR='<dir>'` + newline, where every `'` inside the path is
   written as `'\''`. The file is opened for append and created with mode
   `0600` when missing; an existing file keeps its mode and content. Parent
   directories are not created. Any failure here is ignored and does not
   undo the scratch. The line is appended on **every** successful `Start`,
   including a reuse, so a resumed session gets a repeated line.
6. Sweep (3.6), then return the directory.

A failed `Start` (steps 4.2–4.4) writes no env line and does not sweep.

### 3.6 Sweep

For each entry of `<Home>/.lsh/scratch` (an unreadable directory ends the
sweep quietly):

- Skip it when its name does not end in `.json`, when the name without the
  suffix is the current session id, or when that name is not a valid session
  id (3.2).
- Read the ledger and `Lstat` the file. Skip (keep everything) when the
  ledger cannot be decoded (this includes a directory named `x.json`), when
  the stat fails, when the owner is live (3.3), or when
  `e.Now() - file modification time` is **less than one hour**. A ledger
  exactly one hour old is swept.
- Otherwise remove the scratch under the rules of 3.4, then remove the
  ledger file **whether or not the scratch was removed**.

Undecodable ledgers are therefore never cleaned up.

### 3.7 `End(e, id)`

1. Reject per 3.2.
2. If the ledger decodes, remove its scratch under the rules of 3.4. The
   owner's liveness is **not** checked.
3. Remove the ledger file in every case (decodable or not, scratch removed
   or kept). A missing ledger is fine. `End` is idempotent and never touches
   other sessions.

## 4. Ledger format

`<Home>/.lsh/scratch/<id>.json`: one JSON object on one line followed by one
newline, members in this order, `start_token` omitted when empty:

```json
{"session_id":"sess-1","pid":4242,"start_token":"Mon Mar  2 10:11:12 2026","temp_root":"/private/var/folders/ab/T","scratch_dir":"/private/var/folders/ab/T/lshQ3xZp9"}
```

File mode `0600`, directory mode `0700`. Written atomically; no temporary
file remains.

## 5. Tests and file placement

Existing: `session_test.go` (internal package, nine tests).

Added: `session_contract_test.go` (external package `session_test`, 20
tests). Homes and temp roots are `t.TempDir()`; probes are replaced through
`Env`. `TestContractDefaultEnv` sets `HOME`, `TMPDIR` and `CLAUDE_ENV_FILE`.

### Not pinned by a test

- The default `StartToken` probe (it runs the real `ps`); only "non-nil" is
  checked.
- The ownership check (3.4 step 6): needs a directory owned by another user.
- The "resolves to a different path" check (3.4 step 5): unreachable once
  steps 2 and 4 pass, short of a race.
- The five-attempt collision loop and a failing random source.
- A relative temp root (needs a process-wide working directory change).
- `Alive` for a pid that exists but belongs to another user (the "not
  permitted" case).

## 6. Defects and oddities (pinned as-is)

1. **The env line is appended on every `Start`**, so the env file grows by
   one identical line per resume.
2. **Undecodable ledgers are never swept**; they stay in the ledger
   directory until a matching `End` or `Start` replaces them.
3. **A refused scratch still loses its ledger** in `End` and in the sweep,
   after which nothing tracks the directory.
4. **`End` ignores liveness**: any caller that knows a session id can end it.
5. **A missing recorded start token counts as live**, so a ledger written
   when `ps` failed is trusted on the pid alone, and a reused pid keeps a
   dead session's scratch alive.
6. **`Start` after a temp-root change keeps the old scratch** on disk (the
   recorded root no longer equals the current one) and creates a new one.
7. **The random name has a small modulo bias** (256 values over 62
   characters). Harmless; keep or fix.
8. **The default `StartToken` shells out to `ps`** once for each ledger whose
   owner is alive (the previous ledger, every swept candidate) and once for
   a new ledger, so a `Start` with many live sessions runs `ps` many times.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written.

It also names 2 test functions that no longer exist in the tree: `TestEnd`, `TestSweep`.
