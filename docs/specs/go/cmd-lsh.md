# Command `cmd/lsh` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/cmd/lsh`

Source file today: `main.go`. Package name `main`. It builds the `lsh`
binary (`go install ./cmd/lsh` from the clone; never the remote module path).

## 1. Purpose

The process entry point. It does three things and nothing else:

1. decide the version string the binary reports;
2. hand control to `app.Run`;
3. turn a returned error into a line on standard error and exit status 1.

Dependencies: `internal/app` (`DefaultVersion`, `ResolveVersion`, `Version`,
`Run`), standard library `fmt` and `os`.

Importers: none (a `main` package).

## 2. API

Nothing is exported. One package-level variable is part of the build
interface:

```go
var version = app.DefaultVersion // "1.0.2" today
```

- It must be a package-level **string variable named `version`** in package
  `main`, initialised from `app.DefaultVersion`, so a build can replace it
  with `-ldflags "-X main.version=<value>"`.
- The contract test reads it (`version == app.DefaultVersion`).

### Unexported identifiers tests use

| Identifier | Shape | Contract |
|---|---|---|
| `version` | `var version string` | as above |
| `main` | `func main()` | called directly by the contract test's child process after it sets `os.Args` |

### Names declared by test files

`contractProcessEnv`, `contractMain`, and the `TestContract…` functions in
`lsh_contract_test.go` (package `main`). Do not declare them in `main.go`.

`.deadcode-baseline.txt` names nothing in this package. `cmd/lsh` is the
root the dead-code check measures reachability from.

## 3. Behavior

`main()`:

1. Set `app.Version = app.ResolveVersion(version)`. With the default value
   that is `1.0.2`; a build that sets `version` to `dev` gets the module
   version from the build information, or `dev` (see `app.md` 3.13).
2. Call `app.Run()`, which reads `os.Args[1:]` and writes command output to
   standard output.
3. - `app.Run` returns nil → `main` returns; exit status 0.
   - `app.Run` returns an error → write `Error: <error text>` and a newline
     to standard error, then `os.Exit(1)`. Nothing is written to standard
     output by `main` itself.
   - `app.Run` does not return when a command asked for a specific exit
     status (a `*cli.ExitError`): it exits with that status itself and
     prints only the command's own message, so no `Error:` line appears.

Observable examples (with a home directory that holds no lsh state):

| Invocation | Standard output | Standard error | Exit |
|---|---|---|---|
| `lsh version`, `lsh --version`, `lsh -v` | `lsh 1.0.2` + newline | empty | 0 |
| `lsh help` | global help whose first line ends `(1.0.2)` | empty | 0 |
| `lsh skill-registry` | empty | `Error: usage: lsh skill-registry <refresh|list> [flags]` + newline | 1 |
| `lsh orchestrator nope` | empty | `Error: usage: lsh orchestrator mode <full-delegation|status> [--json]` + newline | 1 |
| `lsh upgrade --help` | empty | `Error: unsupported upgrade argument: "--help"` + newline | 1 |
| `lsh` with standard input not a terminal | empty | `Error: lsh requires both stdin and stdout to be terminals (TTYs); use --version, lsh update, or --help for non-interactive use` + newline | 1 |
| `lsh guard floor --bogus` | empty | one line starting `lsh guard floor: ` (written by the command) | 2 |

There are no flags, environment variables or files handled here; all of that
is `internal/app` and below.

## 4. File formats

None.

## 5. Tests and file placement

There was no test for this package. Added: `lsh_contract_test.go` (package
`main`, because the entry point is not importable; 5 test functions, one of
which is the child-process half). It re-executes the test binary with an
environment variable set, replaces `os.Args`, calls `main()`, and checks
standard output, standard error and the exit status. The child runs with a
temporary `HOME`, an empty `PATH` and its own working directory, and only
commands that return before system detection are used, so no external tool
is started.

### Not pinned by a test

- The `-ldflags -X main.version=...` override: it needs a separate build.
- A `version` of `dev` resolving through build information: covered in
  `internal/app` through its injection variable.

## 6. Defects and oddities (pinned as-is)

1. **Every plain error exits with status 1**, whatever its kind; only
   commands that return a `*cli.ExitError` choose their own status.
2. **The `Error:` prefix is added here and not by `app.Run`**, so the two
   failure paths (plain error, exit error) print differently: the second has
   no prefix.
3. **The default version is a constant in `internal/app`**, so a plain
   `go install` reports `1.0.2` regardless of the commit it was built from.
