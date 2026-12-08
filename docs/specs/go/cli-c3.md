# Package `internal/cli`, unit C3 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/cli`

Files of this unit (all `package cli`, no build tags):
`compatibility_skills.go`, `compatibility_transaction_nonwindows.go`,
`compatibility_writer_unix.go`, `doctor.go`, `doctor_status.go`,
`doctor_tool_probe.go`, `doctor_tool_probe_unix.go`, `codegraph.go`. The rest
of the package is not part of the unit and must keep compiling against it;
section 5 lists what it and the tests rely on.

## 1. Purpose

Three independent parts:

| Part | Entry points | What it does |
|---|---|---|
| Compatibility skills refresh | the pipeline step `compatibilitySkillsRefreshStep` and its helpers, used by install (`run.go`) and sync (`sync.go`) | refreshes the shared skills directory `<home>/.agents/skills`, only if the user already has it, through a writer that cannot be redirected by symlinks |
| `lsh doctor` | `RunDoctor` | read-only health report: tools, install state, asset version, Engram, disk space, and an informational Claude status section |
| `lsh codegraph [init --cwd <project-root>]` | `RunCodeGraph` | the only CodeGraph operation lsh exposes: initialize an index in a vetted project root and keep it out of `git status` |

Dependencies (by function):

| Package | Used for |
|---|---|
| `internal/components/skills` | `DirectoryPaths`, `SharedReferencePaths`, `RetiredSharedReferencePaths`, `InjectDirectoryWithWriter`, `InjectionResult` |
| `internal/components/filemerge` | `WriteResult` |
| `internal/model` | `ComponentID`, `ComponentSkills`, `Selection`, `SkillID`, `AgentID` |
| `golang.org/x/sys/unix` | directory-relative system calls of the writer |
| `internal/doctor` | `Status`, `Result`, `Report`, `Check`, `Runner`, `CheckID` constants, `ToolCheckID`, `NewRemedy` and the `Remedy…` IDs |
| `internal/state` | `Read`, `Path`, `InstallState` (`InstalledAgents`, `InstalledBinaryVersion`) |
| `internal/storage` | `AvailableBytes` |
| `internal/agents` | `NewAdapter` and the adapter methods `SupportsSkills`, `SupportsSystemPrompt`, `SupportsMCP`, `GlobalConfigDir` |
| `internal/agents/claude` | `RulePath`, `(*Adapter).SkillsDir` |
| `internal/components/engram` | `ProbeStdio`, `ReadPersistedStdioCommands`, `StdioCommand`, `StdioProbeDeadline`, `ErrNotInstalled` |
| `internal/components/agentguidance` | `ClaudeGlobalRuleNames`, `ClaudeGlobalSkillNames` |
| `internal/components/agenthooks` | the five hook command constants |
| `internal/system` | `EnsureCommandDir` |
| standard library | `os/exec` (`git`, `codegraph`, tool probes), `net/http`, `syscall` (process groups) |

## 2. Compatibility skills refresh

### 2.1 When it runs

The compatibility directory is `<home>/.agents/skills`. It is opt-in: lsh
never creates it. It *exists* only when both `<home>/.agents` and
`<home>/.agents/skills` are real directories, examined without following
symlinks (through `lstatCompatibilityDestination`, by default `os.Lstat`). A
missing path, a file, or a symlink at either level — also a symlink to a
directory — means "not there", silently and without error. Any other
inspection failure is an error:

- `stat compatibility skills parent directory "<home>/.agents": <cause>`
- `stat compatibility skills directory "<home>/.agents/skills": <cause>`

The refresh is needed when the component list contains the `skills`
component (`needsCompatibilitySkillsRefresh`). It is *refreshable* for a
selection (`compatibilitySkillsRefreshable`) when the directory exists, the
selection's components contain `skills`, and `selectedSkillIDs(selection)`
is not empty.

### 2.2 Planned paths

`compatibilitySkillPaths(skillDir, components, selection)` lists, without
looking at the disk, the files a refresh may write or remove. With the
`skills` component: `skills.DirectoryPaths(skillDir, selectedSkillIDs(selection), "")`,
`skills.SharedReferencePaths(skillDir)` and
`skills.RetiredSharedReferencePaths(skillDir)`, de-duplicated and sorted.
Without it: an empty list. Errors:
`enumerate compatibility skills: <cause>`,
`enumerate compatibility shared references: <cause>`.

`compatibilitySkillFiles` returns the same list after validating every
destination against `skillDir` (install and sync add these paths to their
backup targets):

| Condition | Error |
|---|---|
| the destination is not strictly inside `skillDir` | `compatibility destination "<path>" escapes "<skillDir>"; remove the escaping destination, then rerun lsh install or lsh sync` |
| an existing directory component between `skillDir` and the file is a symlink or not a directory | `compatibility destination ancestor "<path>" must be a physical directory; replace it with a physical directory, then rerun lsh install or lsh sync` |
| that component cannot be inspected | `stat compatibility destination ancestor "<path>": <cause>` |
| the destination exists and is a symlink or not a regular file | `compatibility destination "<path>" must be a regular file; replace it with a regular file or remove it, then rerun lsh install or lsh sync` |
| the destination cannot be inspected | `stat compatibility destination "<path>": <cause>` |

Components are checked from `skillDir` downward and checking stops at the
first one that does not exist. Missing destinations are fine.

### 2.3 The step

`compatibilitySkillsRefreshStep` is a pipeline step (`ID`, `Run`) with a
rollback (`Rollback`). `ID()` is the `id` field, or
`compatibility-skills-refresh` when that is empty (install uses
`component:compatibility-skills-refresh`, sync
`sync:compatibility-skills-refresh`).

`Run()` when `anchored` is false (always, on this platform):

1. The directory does not exist (2.1) → `nil`, nothing touched.
2. The directory writer is opened (2.4); it is closed when `Run` returns.
3. The planned paths are validated (2.2); an error stops the run before any
   write.
4. With the `skills` component and at least one selected skill,
   `skills.InjectDirectoryWithWriter(skillDir, skillIDs, <writer>.Write)`
   runs. Its error is returned as `refresh compatibility skills: <cause>`.
   When it reports a change, its file list is appended to `*changedFiles`
   (when that pointer is not nil).
5. `nil`.

Observable results: the files of the selected skills and the shared
references are brought up to date, stale content is replaced, the retired
shared reference is removed, other files in the directory (the user's own
skills) are untouched, no temporary file is left behind, and a second run
changes nothing and reports nothing.

`Rollback()` when `anchored` is false → `nil`, nothing happens. Backups of
these files are taken by the caller from the planned paths.

When `anchored` is true: `Run()` returns `transaction.Run()` and `Rollback()`
returns `transaction.Rollback()`; a nil transaction makes both a no-op. The
step itself writes nothing in that mode.

On this platform `usesAnchoredCompatibilityTransaction()` is `false` and
`newCompatibilityRefreshTransaction(homeDir, components, selection)` returns
`nil, nil`. The interface and the two functions exist so the callers'
code path is uniform.

### 2.4 The directory writer

`newCompatibilityDirectoryWriter(homeDir, skillDir)` opens `homeDir`, then
`.agents` inside it, then `skills` inside that, each as a directory and the
last two without following a symlink, and keeps a handle on the last one.
All later work is relative to that handle, so replacing a path component
with a symlink after the check cannot redirect a write. Errors:

- `open compatibility home directory "<homeDir>": <cause>`
- `open physical compatibility directory ".agents": <cause>` (also for
  `"skills"`): missing, not a directory, or a symlink.

`Write(path, content, perm)`:

1. `path` must be strictly inside `skillDir` (lexically), else
   `compatibility destination "<path>" escapes "<skillDir>"`.
2. Each directory between the root and the file is opened without following
   symlinks; a missing one is created with mode `0700` and opened. A symlink
   or a non-directory there →
   `open physical compatibility directory "<name>": <cause>`; a failed create
   → `create physical compatibility directory "<name>": <cause>`. Only the
   component name appears in these messages.
3. The current file is read without following a symlink:
   - a symlink → `open physical compatibility destination "<name>": <cause>`
     (on macOS the cause reads `too many levels of symbolic links`);
   - not a regular file → `compatibility destination "<name>" must be a regular file`;
   - larger than 16 MiB (16,777,216 bytes) →
     `compatibility destination "<name>" exceeds max atomic compare size 16777216 bytes`;
   - other failures → `stat compatibility destination "<name>": <cause>`,
     `read compatibility destination "<name>": <cause>`.
4. Identical content → the zero `filemerge.WriteResult` and no write at all
   (the existing mode is kept even if `perm` differs).
5. Otherwise the content is written to a new file in the same directory named
   `.lsh-<24 hex digits>.tmp` (random; created exclusively, up to 10
   attempts), its mode is set to exactly `perm` (independent of the umask),
   it is synced and closed, and it is renamed over the destination. Then the
   destination is read back and must equal the content, and the directory is
   synced. The temporary file is removed on every failure before the rename.
   Errors: `generate compatibility temp file name: <cause>`,
   `create compatibility temp file: <cause>`,
   `create compatibility temp file: exhausted unique names`,
   `write compatibility temp file "<path>": <cause>`,
   `set compatibility temp file permissions for "<path>": <cause>`,
   `sync compatibility temp file "<path>": <cause>`,
   `close compatibility temp file "<path>": <cause>`,
   `replace compatibility destination "<path>": <cause>`,
   `replace compatibility destination "<path>": the replacement did not land`,
   `sync compatibility parent directory for "<path>": <cause>`.
6. Result: `{Changed: true, Created: <the file did not exist before>}`. The
   three errors after the rename (read-back, mismatch, directory sync) are
   returned together with that non-zero result.

`Close()` releases the root handle. Every other handle is released before
`Write` returns.

## 3. `lsh doctor`

`RunDoctor(ctx, w)` takes no arguments. It resolves the home directory
(`resolve home directory: <cause>`, nothing printed), runs the checks in
order through `doctor.Runner`, prints the report (3.6) and then the status
section (3.7), and returns `nil` whatever the checks found. It never writes
or repairs anything.

The installed agents are read with `state.Read(home)`; a read failure counts
as "no agents" here (the state check reports it).

Checks, in order: one `tool:<name>` check per required tool, then
`state:json`, `installed:asset_version`, `engram:reachable`, `disk:space`.
Each result's name is set by the runner to the check's ID.

Report statuses: `pass`, `warn`, `fail` (`doctor.Status…`, re-exported as
`CheckStatusPass`, `CheckStatusWarn`, `CheckStatusFail`). Every remedy is
`doctor.NewRemedy(<id>, <text>)`; the tables give `<id>: <text>`.

### 3.1 Tool checks

Required tools: `lsh`, `engram`, then for every installed agent ID with a
known binary (`claude-code` → `claude`) that binary, each once, in state
order. Unknown agent IDs add nothing.

For a tool, in this order:

| Condition | Status | Detail | Remedy |
|---|---|---|---|
| PATH lookup fails | fail | `<tool> not found in PATH` | `install-tool`: `Install <tool> or add its directory to PATH` |
| more than one copy on PATH | warn | `<tool> resolved to <path> but <n> copies found in PATH: <copies, comma+space>` | `remove-duplicate-tools`: `Remove duplicate binaries; keep only one copy of <tool> in PATH` |
| version probe fails | warn | `<tool> found at <path>; version probe failed: <error>` | `install-tool`: `Repair or reinstall <tool> at <path>, then run 'lsh doctor' again` |
| otherwise | pass | `<tool> found at <path>` | — |

- The lookup is `lookPathFn(tool)`.
- Copies: for each directory of `pathDirsFn()` in order, `<dir>/<tool>`
  counts when it is a regular file (after following symlinks) with at least
  one execute bit. Two candidates that resolve to the same file count once;
  the first spelling is the one listed.
- The version probe (3.2) runs only when there is at most one copy.
- For `lsh`, every detail above gets a clause appended (before the
  `; version probe failed…` part): `; invoked executable: <path> (version <version>)`,
  where `<path>` is `osExecutableDoctor()` and `<version>` the first result
  of `reviewLshVersionAndCommit()`. When a PATH copy was resolved and it is
  not the same file as the running executable (compared after resolving
  symlinks; an unresolvable path is compared cleaned), the clause continues
  ` -- this differs from the PATH-resolved copy above; the PATH copy's health does not describe the build actually running`.
  When the running executable cannot be determined the clause is omitted.

### 3.2 Version probe

`probeDoctorTool(ctx, tool, path)` runs `<path> --version`, or
`<path> version` for the tool `engram`, with no stdin and its output
discarded, bounded by 5 seconds (`doctorToolProbeTimeout`).

- The process is started in its own process group; when it ends (or the
  deadline kills it) the whole group is killed, so a child it left behind
  cannot outlive the probe. A group that is already gone is not an error.
  Pipes held open by descendants are abandoned 100 ms after the process ends.
- Result: `nil` on exit status 0; the process error otherwise (for example
  `exit status 3`, or `fork/exec <path>: no such file or directory`).
- If the caller's context is done, its error is returned as is
  (`context canceled`) and, when it was done beforehand, nothing is started.
- If the 5 seconds elapse:
  `did not complete within 5s: context deadline exceeded` (wrapping the
  deadline error).

### 3.3 `state:json`

`<state>` is `state.Path(home)`. The state is read through
`doctorReadStateFn` (by default `state.Read`).

| Condition | Status | Detail | Remedy |
|---|---|---|---|
| the file does not exist | warn | `state file not found at <state> (expected for first-time install)` | `install`: `Run 'lsh install' to create initial state` |
| a permission error | fail | `failed to read <state>: <error>` | `inspect-state-access`: `Inspect permissions and ownership of <state> and its parent directory, then re-run 'lsh doctor'; keep the existing state file` |
| another path (I/O) error | fail | `failed to read <state>: <error>` | `inspect-state-access`: `Inspect the file and parent directory for access or filesystem problems at <state>, then re-run 'lsh doctor'; keep the existing state file` |
| any other error (malformed content) | fail | `failed to parse <state>: <error>` | `repair-state`: `Restore a valid backup or repair <state> while preserving your installation settings, then re-run 'lsh doctor'` |
| no installed agent this version knows | warn | `state file found at <state> with no installed agents` | `install`: `Run 'lsh install' to configure agents` |
| a config path cannot be inspected | warn | `managed config path <dir> could not be inspected: <cause>; inspect or repair it manually, then re-run 'lsh doctor'` | — |
| a config symlink's target cannot be inspected | warn | `managed config symlink target <dir> could not be inspected: <cause>; inspect or repair it manually, then re-run 'lsh doctor'` | — |
| dangling paths | warn | `state lists <n> agent(s) whose managed config paths are dangling symlinks: <items, comma+space>; inspect or repair these paths manually, then re-run 'lsh doctor'`, plus `; genuinely absent config dirs: <agent IDs>` when there are also missing ones | — |
| missing config directories | warn | `state lists <n> agent(s) whose config dirs are missing: <agent IDs, comma+space>` | `sync`: `Run 'lsh sync' to restore missing config files` |
| otherwise | pass | `state file OK — <n> agent(s) installed: <agent IDs, comma+space>` | — |

- An agent ID counts only when `agents.NewAdapter` knows it; others are
  ignored everywhere in this check. The config directory of an agent is its
  adapter's `GlobalConfigDir(home)`; an adapter that supports neither skills,
  system prompt nor MCP has none and is not inspected.
- A config path that does not exist is *missing*, unless its nearest existing
  ancestor strictly below the home directory is a symlink whose target is
  gone: then it is *dangling* and listed as
  `<dir> (dangling ancestor symlink <ancestor>)`. If that nearest ancestor is
  neither a directory nor a symlink, the path "cannot be inspected" with the
  cause `ancestor <ancestor> is not a directory`. Ancestors at or above the
  home directory are not examined.
- A config path that is itself a symlink whose target is gone is *dangling*
  and listed as `<dir>`.
- The two "cannot be inspected" rows end the check at the first such agent.

### 3.4 `installed:asset_version`

Read with `state.Read(home)` directly.

| Condition | Status | Detail |
|---|---|---|
| the state cannot be read | pass | `no state file found — asset version check skipped` |
| no binary version recorded | pass | `no installed binary version recorded in state file — check skipped` |
| recorded version equals `AppVersion` | pass | `installed assets match running binary version (<AppVersion>)` |
| otherwise | warn | `installed assets were configured by lsh <recorded>, but running binary is <AppVersion> — <remediation>` |

No remedy object. `<remediation>`:

- when `osExecutableDoctor()` fails or its path is not an absolute single-line
  path (`managedAssetsArgvZeroIdentity`):
  `cannot determine the absolute invoked executable path; run sync using the absolute path of this running build to update installed assets`;
- otherwise ``run `<token> sync` to update installed assets``, with
  `<token>` = `managedAssetsExecutableToken(<path>)` (the path, single-quoted
  when it needs quoting); and, when `lsh` resolves on PATH to a different
  file,
  `; lsh on PATH resolves to <path>, which differs from the running executable; use the invoked path above`.

### 3.5 `engram:reachable` and `disk:space`

**Engram.** When `ENGRAM_BASE_URL` (trimmed) is not empty, only HTTP is
probed: `httpGetFn(<base without trailing slashes> + "/health", 3 seconds)`.

| Condition | Status | Detail | Remedy |
|---|---|---|---|
| request error | fail | `engram health endpoint unreachable at <url> (from ENGRAM_BASE_URL): <error>` | `start-engram`: `Start 'engram serve' or fix ENGRAM_BASE_URL` |
| status outside 200–299 | warn | `engram health endpoint <url> returned HTTP <code>` | `inspect-engram`: `Check engram logs for errors` |
| otherwise | pass | `engram health endpoint OK at <url> (HTTP <code>)` | — |

The default `httpGetFn` does a GET with that timeout, closes the body and
returns the status code.

Otherwise the persisted stdio commands are read with
`engram.ReadPersistedStdioCommands(home, installedAgents)` and each is probed
in order with `engramProbeStdioFn(ctx, command.Timeout, command.Command, command.Args...)`;
the first non-pass ends the check. `<src>` is the command's `Source`.

| Condition | Status | Detail | Remedy |
|---|---|---|---|
| reading fails | fail | `engram MCP persisted configuration is invalid: <error>` | `inspect-engram`: `Repair the persisted Engram MCP configuration, then run 'lsh sync'` |
| no command | warn | `engram MCP not probed: no persisted MCP configuration found for installed agents` | `sync`: `Run 'lsh sync' to restore the Engram MCP configuration` |
| probe error is `engram.ErrNotInstalled` | warn | `engram MCP not probed: persisted command in <src> is not found on PATH (see the tool:engram check)` | — |
| probe error is a deadline | fail | `engram MCP (stdio) did not answer within <engram.StdioProbeDeadline(timeout)> for persisted configuration <src>` | `inspect-engram`: `Raise the Engram MCP server's timeout in <src> if the store is simply slow to start, or check whether the process is hanging` |
| other probe error | fail | `engram MCP (stdio) initialize handshake failed for persisted configuration <src>: <error>` | `inspect-engram`: `Check the Engram MCP command and arguments in <src>` |
| all answered | pass | `engram MCP (stdio) answered the initialize handshake for persisted configuration: <sources, comma+space>` | — |

**Disk.** `availableBytesFn(<home>/.lsh)`; `<mb>` is the byte count divided
by 1,048,576, rounded down; `<dir>` is `<home>/.lsh`.

| Condition | Status | Detail | Remedy |
|---|---|---|---|
| error | warn | `could not determine free disk space for <dir>: <error>` | — |
| below 10 MiB | fail | `critically low disk space: <mb> MB free on <dir> filesystem` | `free-disk-space`: `Free up disk space before running install or sync operations` |
| below 100 MiB | warn | `low disk space: <mb> MB free on <dir> filesystem` | `free-disk-space`: `Consider freeing disk space` |
| otherwise | pass | `<mb> MB free on <dir> filesystem` | — |

### 3.6 Report format

```text
lsh doctor — system health check
=======================================

  [ok]  tool:lsh                       lsh found at /usr/local/bin/lsh; invoked executable: /usr/local/bin/lsh (version dev)
  [!!]  state:json                     state file not found at /home/u/.lsh/state.json (expected for first-time install)
       Remedy: Run 'lsh install' to create initial state
  [xx]  tool:engram                    engram not found in PATH
       Remedy: Install engram or add its directory to PATH

Summary: 4 passed, 1 failed, 2 warnings
Status:  degraded
```

- Header, a line of 39 `=`, an empty line.
- One row per check: two spaces, the icon (`[ok]` pass, `[!!]` warn, `[xx]`
  fail, `[??]` anything else), two spaces, the check name left-aligned and
  padded to 30 characters (a longer name is not cut), one space, the detail.
  A check with a remedy gets a second line: seven spaces, `Remedy: `, the
  remedy description.
- An empty line, `Summary: <p> passed, <f> failed, <w> warnings`, then
  `Status:  ` (two spaces) + `unhealthy` when anything failed, else
  `degraded` when anything warned, else `healthy`.

### 3.7 Claude status section

Printed after the report, informational only:

```text

Claude status (informational)
-----------------------------
  settings.json: not found at <home>/.claude/settings.json
  hooks PreToolUse: 2 managed
  missing hook: lsh guard prompt (UserPromptSubmit)
  orchestrator layout: present, 3/3 rule(s), 9/9 skill(s) installed
  agent lsh-explore: present
  agent lsh-work: present
  agent lsh-verify: present
  receipt-driven development: on (source: default)
  session scratch ledgers: 0
```

Lines, in this order:

1. `settings.json: not found at <path>` when `<home>/.claude/settings.json`
   does not exist; `settings.json: unreadable (<error>)` when it cannot be
   read or is not valid JSON; nothing otherwise.
2. When the settings were read: for each of the five expected hooks, in the
   order `PreToolUse`, `PostToolUse`, `UserPromptSubmit`, `SessionStart`,
   `SessionEnd`, a line `hooks <event>: <n> managed` when `n > 0`. A hook
   entry (`hooks.<event>[].hooks[].command`) is *managed* when its command
   starts with `lsh ` or contains `lsh skill-registry refresh`.
3. For each expected hook with no managed entry (all five when the settings
   were not read): `missing hook: <command> (<event>)`, with the commands
   `agenthooks.GuardPreToolCommand`, `GuardPostToolCommand`,
   `GuardPromptCommand`, `SessionStartCommand`, `SessionEndCommand`.
4. The layout line. `r` counts the names of
   `agentguidance.ClaudeGlobalRuleNames()` whose `claude.RulePath(home, name)`
   exists, `s` the names of `ClaudeGlobalSkillNames()` whose
   `<skills dir>/<name>/SKILL.md` exists:
   `orchestrator layout: missing (no lsh rules or skills)` when both are 0;
   otherwise
   `orchestrator layout: <present|incomplete>, <r>/<R> rule(s), <s>/<S> skill(s) installed`,
   `present` only when both are complete.
5. `agent <name>: present|missing` for `lsh-explore`, `lsh-work`,
   `lsh-verify`, by the existence of `<home>/.claude/agents/<name>.md`.
6. `receipt-driven development: <effective> (source: <source>)` from
   `ReviewModeStatus(ctx, <process working directory>)`, or
   `receipt-driven development: unknown (<error>)`.
7. `session scratch ledgers: <n>`, the number of `<home>/.lsh/scratch/*.json`.

Every line is indented by two spaces.

## 4. `lsh codegraph`

`RunCodeGraph(args, stdout)` accepts no raw CodeGraph arguments.

- No argument, or exactly `init`, `--help`, `-h`, `init --help`, `init -h`:
  prints the help below and returns `nil`.
- Exactly `init --cwd <dir>` with a non-blank `<dir>`: initializes (below).
- Anything else: error `usage: lsh codegraph init --cwd <project-root>`,
  nothing printed.

```text
lsh codegraph — Initialize a project's CodeGraph index

USAGE
  lsh codegraph init --cwd <project-root>

OPTIONS
  --cwd <project-root>  Existing Git project directory (required for initialization)
  --help, -h            Show this help without initializing an index

Running 'lsh codegraph' or 'lsh codegraph init' without arguments shows this help.
Only 'init --cwd <project-root>' is supported; other CodeGraph commands are not forwarded.
Initialization adds .codegraph/ to the worktree's local Git exclude file (never .gitignore)
so the index stays out of git status; a failure there is reported and initialization continues.
```

(the help ends with one newline).

Initialization, in order:

1. **Root vetting.** `<dir>` is resolved through symlinks and made absolute;
   that is the *candidate*. Messages quote `<dir>` as typed.
   - It cannot be resolved → `resolve CodeGraph root "<dir>": <cause>`.
   - It is unsafe → `unsafe CodeGraph root "<dir>"`. Unsafe means: a
     filesystem root; the user's home directory itself
     (`codeGraphUserHomeDir`); or the temporary directory (`codeGraphTempDir`)
     or anything below it. Both reference directories are compared after
     resolving symlinks (unresolvable: as given); an unknown home or an empty
     temp directory restricts nothing.
   - `codeGraphGitTopLevel(candidate)` fails →
     `CodeGraph root "<dir>" is not a recognized project: <cause>`.
   - The reported top level (trimmed), resolved the same way, cannot be
     resolved → `resolve project root "<top level as reported>": <cause>`.
   - It differs from the candidate, or is unsafe →
     `unsafe CodeGraph root "<dir>"`. So only the root of a git work tree is
     accepted, never a subdirectory.
2. **Index.** `codeGraphInit("codegraph", "init", <root>)`. Failure →
   `initialize CodeGraph at "<root>": <cause>`; nothing else happens.
3. **Local exclude** (3 below); a failure is only a warning on
   `codeGraphWarnings`:
   `WARNING: could not exclude .codegraph/ from git locally: <cause>`.
4. Prints `CodeGraph initialized: <root>` and returns `nil`.

Default functions: `codeGraphGitTopLevel` runs
`git -C <path> rev-parse --show-toplevel` and returns its trimmed output;
`codeGraphInit` runs the named command with those arguments, with no stdio
attached, after `system.EnsureCommandDir` (so it works from a deleted working
directory), and returns its run error.

**Local exclude.** Only the work tree's local exclude file changes; tracked
files and `.gitignore` never do.

- `git -C <root> rev-parse --is-inside-work-tree --show-toplevel --git-path info/exclude`
  must succeed (`resolve git exclude file: <cause>`) and answer exactly three
  lines.
- The first must be `true`, and there must be three:
  else `"<root>" is not a git work tree`.
- The second, resolved through symlinks, must equal `<root>`:
  else `"<root>" is not the git work tree root` (an enclosing repository's
  exclude file is never touched).
- The third is the exclude file; a relative path is relative to `<root>`.
- If a line of the file, trimmed, is one of `.codegraph`, `.codegraph/`,
  `/.codegraph`, `/.codegraph/`, nothing is written.
- Otherwise `.codegraph/` and a newline are appended (preceded by a newline
  when the file is not empty and does not end with one). Missing parent
  directories are created with mode `0755`, a missing file with `0644`; an
  existing file keeps its mode. A missing file is not an error; other read,
  create and write errors are the warning's cause, unwrapped.

## 5. Seam

### 5.1 Identifiers the unit defines and others use

Used by `internal/app`:

```go
func RunDoctor(ctx context.Context, w io.Writer) error
func RunCodeGraph(args []string, stdout io.Writer) error
```

Used by `run.go` and `sync.go` (non-test code outside the unit):

```go
type compatibilitySkillsRefreshStep struct {
	id           string
	homeDir      string
	components   []model.ComponentID
	selection    model.Selection
	changedFiles *[]string
	transaction  compatibilityRefreshTransaction
	anchored     bool
}
func (s compatibilitySkillsRefreshStep) ID() string
func (s compatibilitySkillsRefreshStep) Run() error
func (s compatibilitySkillsRefreshStep) Rollback() error

type compatibilityRefreshTransaction interface {
	Run() error
	Rollback() error
	ChangedFiles() []string
	Close() error
}

func needsCompatibilitySkillsRefresh(components []model.ComponentID) bool
func compatibilitySkillsDir(homeDir string) (string, bool, error)
func compatibilitySkillsRefreshable(homeDir string, selection model.Selection) (bool, error)
func compatibilitySkillFiles(skillDir string, components []model.ComponentID, selection model.Selection) ([]string, error)
func usesAnchoredCompatibilityTransaction() bool
func newCompatibilityRefreshTransaction(string, []model.ComponentID, model.Selection) (compatibilityRefreshTransaction, error)
```

- The callers build the step as a keyed struct literal with value (not
  pointer) receivers, append it to a `[]pipeline.Step`, and rely on it also
  satisfying the pipeline's rollback interface. All seven fields are named in
  those literals or in test literals.
- `run.go` stores a `compatibilityRefreshTransaction` in its runtime state
  and calls `ChangedFiles()` and `Close()` on it when it is not nil.
- `compatibilitySkillsDir` always returns `<home>/.agents/skills` as its
  first result, also with `false` or an error.

Unexported identifiers that test files use (same name, same shape):

| Identifier | Shape | Contract |
|---|---|---|
| `lstatCompatibilityDestination` | `var lstatCompatibilityDestination = os.Lstat` | every inspection of 2.1 and 2.2 goes through it; **reassigned by tests** |
| `compatibilitySkillPaths` | `func(skillDir string, components []model.ComponentID, selection model.Selection) ([]string, error)` | 2.2, no disk access |
| `compatibilityDirectoryWriter` | `interface { Write(string, []byte, fs.FileMode) (filemerge.WriteResult, error); Close() error }` | 2.4 |
| `newCompatibilityDirectoryWriter` | `func(homeDir, skillDir string) (compatibilityDirectoryWriter, error)` | 2.4 |
| `CheckStatus`, `CheckResult`, `DoctorReport` | aliases (`=`) of `doctor.Status`, `doctor.Result`, `doctor.Report` | tests build keyed `CheckResult` and `DoctorReport` literals |
| `CheckStatusPass`, `CheckStatusWarn`, `CheckStatusFail` | constants equal to `doctor.StatusPass/Warn/Fail` | |
| `engramHealthEnvVar` | constant `"ENGRAM_BASE_URL"` | |
| `diskWarnThreshold`, `diskFailThreshold` | `int64` constants, 100 MiB and 10 MiB | |
| `doctorToolProbeTimeout` | constant `5 * time.Second` | |
| `doctorReadStateFn` | `var … = state.Read` (`func(string) (state.InstallState, error)`) | state read of 3.3 only; **reassigned** |
| `doctorToolProbeFn` | `var … = probeDoctorTool` (`func(ctx context.Context, tool, path string) error`) | 3.1; **reassigned** |
| `lookPathFn` | `var … = exec.LookPath` | **reassigned** |
| `availableBytesFn` | `var … = storage.AvailableBytes` (`func(string) (int64, error)`) | **reassigned** |
| `osUserHomeDirDoctor` | `var … = os.UserHomeDir` | **reassigned** |
| `pathDirsFn` | `var … func() []string` (default: `PATH` split by the list separator) | **reassigned** |
| `osExecutableDoctor` | `var … = os.Executable` | **reassigned** |
| `engramProbeStdioFn` | `var … = engram.ProbeStdio` (`func(ctx context.Context, timeout time.Duration, command string, args ...string) error`) | **reassigned** |
| `httpGetFn` | `var … func(url string, timeout time.Duration) (int, error)` | **reassigned** |
| `probeDoctorTool` | `func(parent context.Context, tool, path string) error` | 3.2 |
| `requiredDoctorTools` | `func(installedAgents []string) []string` | 3.1 |
| `checkOneToolContext` | `func(ctx context.Context, tool string, pathDirs []string) CheckResult` | one row of 3.1, with `Name` set to `doctor.ToolCheckID(tool)` |
| `doctorInvokedLshClause` | `func(pathResolved string) string` | the `lsh` clause of 3.1; `""` skips the comparison |
| `doctorToolCopies` | `func(tool string, pathDirs []string) []string` | the copies rule of 3.1 |
| `checkStateJSON` | `func(homeDir string) CheckResult` | 3.3, `Name` set |
| `checkInstalledAssetVersion` | `func(homeDir string) CheckResult` | 3.4, `Name` left empty |
| `checkEngramReachable` | `func(ctx context.Context, homeDir string, installedAgents []string) CheckResult` | 3.5, `Name` set |
| `checkDiskSpace` | `func(homeDir string) CheckResult` | 3.5, `Name` set |
| `renderDoctorReport` | `func(w io.Writer, report DoctorReport)` | 3.6 |
| `writeDoctorStatus` | `func(ctx context.Context, w io.Writer, homeDir string) error` | 3.7; always `nil` |
| `codeGraphGitTopLevel` | `var … func(path string) (string, error)` | 4; **reassigned** |
| `codeGraphInit` | `var … func(name string, args ...string) error` | 4; **reassigned**, and its default is called directly by a test from a deleted working directory |
| `codeGraphUserHomeDir` | `var … = os.UserHomeDir` | **reassigned** |
| `codeGraphTempDir` | `var … = os.TempDir` | **reassigned** |
| `codeGraphWarnings` | `var … = io.Writer(os.Stderr)` | **reassigned** (to a `*bytes.Buffer` and to an `io.Writer`) |

Every other name in these files is internal to the unit and free to change,
as long as it does not collide with a name in 5.2 or 5.4.

### 5.2 Identifiers the unit uses from the rest of `internal/cli`

Do not redefine these.

| Identifier | Defined in | Shape and use |
|---|---|---|
| `selectedSkillIDs` | `run.go` | `func(model.Selection) []model.SkillID`: the selection's skills that the catalog still knows, or the default skills when it names none |
| `AppVersion` | `run.go` | `var AppVersion string` (default `"dev"`) |
| `ReviewModeStatus` | `review_mode.go` | `func(ctx context.Context, repo string) (reviewtransaction.RDDModeStatus, error)`; the status section prints its `Effective` and `Source` |
| `reviewLshVersionAndCommit` | `review_defect_report.go` | `func() (version, commit string)` |
| `managedAssetsArgvZeroIdentity` | `review_operation_contract.go` | `func(path string) bool`: non-empty, single-line, absolute |
| `managedAssetsExecutableToken` | `review_operation_contract.go` | `func(path string) string`: the path as one shell word |

### 5.3 File names and build tags

No file of the unit has a `//go:build` line. `_nonwindows` and `_unix` are
not suffixes the Go tool interprets, so all eight files compile on every
platform the module is built for (macOS only); they use
`golang.org/x/sys/unix` and POSIX process groups directly. Keep the file
names and add no build constraint: `doctor_tool_probe_unix_test.go` has none
either and expects these functions to exist, and the refusal baseline keys
`codegraph.go` by name (5.5).

### 5.4 Names declared by test files

Non-test code must not declare any of these: `temporaryUserHome`,
`writeStale`, `failingCompatibilityStep`, `stubCodeGraphIndexWriter`,
`commitCodeGraphFixture`, `runCodeGraphTestGit`,
`codeGraphTestExcludePath`, `readCodeGraphTestFile`,
`withCodeGraphExcludeLine`, `assertCodeGraphTestStatusClean`,
`canonicalCodeGraphTestPath`, `assertSameFile`, `helperGetwdArgv`,
`chdirIntoDeletedDir`, `setupDanglingClaudeFixture`, `setStdioProbeForTest`,
`writeDoctorEngramConfig`, `doctorStdioConfig`, `assertLauncherShadowed`,
`runDoctorAgentConfigFixture`, `errStdioProbeTest`, `errProbeAnsweredWrong`,
`writeDoctorStatusFile`, `doctorStatusOutput`, `checkToolBinaries`,
`checkOneTool`, `stubDoctorToolProbe`, `assertDoctorProbeProcessExited`,
every name starting with `contractC3` or `contractC4`, and every `Test…`
name. `go vet ./internal/cli` reports any other collision.

### 5.5 Source-scanning tests and baselines

- **`.deadcode-baseline.txt`** names no function of these files. The ratchet
  (`scripts/deadcode-ratchet.sh`) fails on a *new* function unreachable from
  `main`, so every function in these files must be reached from the commands
  (helpers that only tests call are not allowed).
- **Refusal ratchet**
  (`TestEveryProductionRefusalNamesResolutionOrDeclaresByDesign`, baseline
  `.refusal-ratchet-baseline.txt`). Every `errors.New(…)` / `fmt.Errorf(…)`
  in non-test source whose first argument is a string literal and that does
  not contain `%w` must either contain `lsh <lowercase word>` in its text, or
  carry a comment
  `// refusal:by-design <operator-knowledge|world-action|human-authority>: <reason>`
  on the same line or the line directly above, or be frozen in the baseline
  under its file and exact message. For this unit:
  - frozen, must stay this literal in `codegraph.go`:
    `unsafe CodeGraph root %q` (a frozen entry that matches no site fails);
  - name an `lsh` command and must keep doing so: the three
    `…then rerun lsh install or lsh sync` messages of 2.2 and
    `usage: lsh codegraph init --cwd <project-root>`;
  - need a by-design marker (they have one today, shape in parentheses):
    in the writer, `compatibility destination %q escapes %q`
    (operator-knowledge), `…the replacement did not land`,
    `compatibility destination %q must be a regular file`, both
    `…exceeds max atomic compare size %d bytes` sites and
    `create compatibility temp file: exhausted unique names` (world-action);
    in codegraph, `%q is not a git work tree` and
    `%q is not the git work tree root` (world-action); in doctor,
    `ancestor %s is not a directory` (world-action).

  A marker may not be combined with a message that names an `lsh` command,
  may not sit on a `%w` wrap or on a message that is not a literal, and must
  be adjacent to a site. Messages that wrap a cause with `%w` need nothing.
  The same test caps struct fields named `Reason`, `Message` or `message`
  assigned a literal without an `lsh` command; this unit assigns none
  (`Detail` and remedy descriptions are not covered).
- **Guard-population markers** (`guard_population_test.go`): a comment
  containing `guard:population` must follow the grammar
  `guard:population <family> <too-tight|too-loose|fail-closed>: <claim>` and
  sit directly above an `if`, `switch` or `return`. This unit has none.
- **`TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`**: no
  string literal may spell `--agent <a compiled agent ID>`. Note that
  `"claude-code"` appears here only as a map key for the tool binary, never
  after `--agent`.
- **`TestSourceStringsHaveNoRetiredWorkflowText`**: no string literal may
  match `(?i)sdd|openspec`.
- **Named review continuations**: a literal containing `lsh review <verb>`
  must name a real verb and its flags. This unit names none.
- `internal/gofmtcheck` requires gofmt-clean tracked files.

## 6. Tests

Existing tests around the unit: `compatibility_skills_test.go`,
`doctor_boundary_test.go`, `cli_c3_contract_test.go`, `doctor_agent_configs_test.go`,
`doctor_asset_remediation_test.go`, `doctor_engram_timeout_test.go`,
`doctor_invoked_binary_test.go`, `doctor_state_errors_test.go`,
`doctor_status_test.go`, `doctor_tool_execution_test.go`,
`doctor_tool_probe_test.go`, `doctor_tool_probe_unix_test.go`,
`codegraph_test.go`, `child_cwd_test.go`,
`review_version_consistency_test.go`, and the install and sync tests that run
the step.

Added: `internal/cli/cli_c3_contract_test.go` (24 tests,
`TestContractC3…`). It drives `RunDoctor` and `RunCodeGraph` with every
injection point replaced, the step through `Run`/`Rollback`, and the writer
through `newCompatibilityDirectoryWriter`. `git` and the probed tools are
stand-in scripts; `PATH` never reaches a real `git` or `codegraph`.

### Not pinned by a test

- The 5-second probe deadline and the killing of a probe's descendants
  (slow; `doctor_tool_execution_test.go` and
  `doctor_tool_probe_unix_test.go` cover them).
- The writer's failure branches after the temporary file exists (write,
  chmod, sync, rename, read-back mismatch, directory sync, name exhaustion):
  they need a failing filesystem.
- The "dangling ancestor symlink" and "ancestor is not a directory" rows of
  3.3: the only managed agent keeps its config directly below the home
  directory, where no ancestor is examined. Likewise an adapter without a
  config directory, and several Engram commands.
- The default `httpGetFn` (network) and the default `codeGraphInit` /
  `codeGraphGitTopLevel` (real `codegraph` and `git`).
- The `receipt-driven development` line beyond its prefix (it needs a real
  repository); the contract test runs with no `git` on `PATH`, where the line
  starts with `receipt-driven development: unknown (`.
- A permission error on the state file through the real reader (it does not
  fail for root); it is pinned through `doctorReadStateFn`.

## 7. Defects and oddities (pinned as-is)

1. **A symlinked `~/.agents` or `~/.agents/skills` is treated as absent**:
   the refresh silently does nothing, also when the link points at a real
   directory.
2. **The unanchored step ignores its `transaction` field** and has no
   rollback of its own; undoing a partial refresh depends on the caller's
   snapshot.
3. **The writer is opened before the destinations are validated**, so with a
   skills directory that vanishes between the two checks the error is the
   writer's, not the validator's.
4. **Directories the writer creates get mode `0700`** while everything else
   lsh installs uses `0755`; an unchanged file keeps its old mode even when a
   different one is requested.
5. **`RunDoctor` returns `nil` on failed checks**: the exit code is 0 for an
   unhealthy report.
6. **`doctorReadStateFn` only feeds the `state:json` check**; the list of
   installed agents and the asset-version check read the state directly, so a
   test double for the reader does not affect them.
7. **`state:json` counts repeated agent IDs twice**
   (`2 agent(s) installed: claude-code, claude-code`), while the tool list
   de-duplicates.
8. **A config path that exists as a plain file passes `state:json`**; only
   missing and dangling paths are reported.
9. **No version probe runs for a tool with duplicates on PATH**, and the
   duplicate check uses `pathDirsFn` while the resolved path comes from
   `lookPathFn`, so the resolved path need not be among the listed copies.
10. **The asset-version result carries no name of its own** (the runner adds
    it) and never a remedy object: its remediation is part of the detail.
11. **"missing hook" is decided per event, not per command**: any managed
    command under the event satisfies it, a command with leading blanks or
    the bare word `lsh` is not managed, and managed hooks under other events
    (`Stop`) are not shown.
12. **`settings.json` is parsed as strict JSON** here, although other parts
    of lsh accept comments in it: a commented settings file is "unreadable".
13. **`lsh codegraph` treats every unexpected argument list the same**,
    including `init --cwd=<dir>` and `help`: a usage error.
14. **The temp-directory rule is lexical after resolving only the temp
    directory**, and "at or below" includes the temp directory itself; the
    home rule matches the home directory only, not its parents.
15. **`resolve project root` quotes git's answer untrimmed**, while the
    comparison uses the trimmed value.
16. **A git answer with other than three lines is reported as "not a git
    work tree"**, whatever the first line says.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/child_cwd_test.go` | deleted; rewritten as `internal/cli/cli_regression_test.go` (`tests-k1.md`) |
| `internal/cli/codegraph_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/doctor_agent_configs_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/doctor_asset_remediation_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/doctor_engram_timeout_test.go` | deleted; rewritten in `tests-k1.md` |
| `internal/cli/doctor_invoked_binary_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/doctor_state_errors_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/doctor_status_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/doctor_tool_execution_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/doctor_tool_probe_test.go` | deleted; rewritten as `internal/cli/doctor_boundary_test.go` (`tests-k24.md`) |
| `internal/cli/doctor_tool_probe_unix_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/guard_population_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_version_consistency_test.go` | deleted; rewritten as `internal/cli/review_version_stamp_test.go` (`tests-k24.md`) |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`.
