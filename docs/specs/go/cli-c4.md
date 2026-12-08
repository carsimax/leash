# Package `internal/cli`, unit C4 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/cli`

Files of this unit (all `package cli`, no build tags): `restore.go`,
`restore_roots.go`, `help_request.go`, `uninstall.go`, `guard.go`,
`guard_floor.go`, `guard_signal.go`, `session_hook.go`,
`session_features.go`, `statusline.go`. The rest of the package is not part
of the unit and must keep compiling against it; section 4 lists what it and
the tests rely on.

## 1. Purpose

The unit implements the commands below of the `lsh` binary. `internal/app`
dispatches to the exported entry points; the entry points read the process
stdin where a command takes input.

| Command | Entry point | What it does |
|---|---|---|
| `lsh restore [--list \| latest \| <id>] [--yes]` | `RunRestore` | lists backup snapshots or restores one |
| `lsh uninstall …` | `RunUninstall` (+ `RenderUninstallReport`) | removes managed configuration through `internal/components/uninstall` |
| `lsh guard pre-tool` | `RunGuard` | Claude Code `PreToolUse` hook: allow, ask or deny a tool call |
| `lsh guard post-tool` | `RunGuard` | `PostToolUse` hook: advisory notices |
| `lsh guard prompt` | `RunGuard` | `UserPromptSubmit` hook: new turn, review-mode status line |
| `lsh guard floor [--cwd <repo>] [--base-ref <ref>] [--json]` | `RunGuard` | reports weakened checks in the working tree |
| `lsh session start\|end` | `RunSession` | `SessionStart` / `SessionEnd` hooks |
| `lsh statusline --segment` | `RunStatusline` | one status-line segment for Claude Code |

Shared by the unit and nothing else: the help-request mechanism of 3.1.

Hooks never block the agent: for a recognized hook subcommand every failure
(unreadable input, panic, unwritable state) ends with a `nil` error, which is
exit code 0. Only usage errors and the floor guard return errors.

Dependencies (by function):

| Package | Used for |
|---|---|
| `internal/backup` | `Manifest` (`ID`, `CreatedAt`, `CreatedByVersion`, `Entries[].OriginalPath`, `DisplayLabel()`), `ReadManifest`, `ManifestFilename`, `UserHomeDirFn`, `RestoreService{Roots}.Restore` |
| `internal/state` | `HomeEnv` (`LSH_HOME`), `BackupsDir` |
| `internal/components/uninstall` | `Result`, `PartialUninstall`, `PartialUninstallWithEngramScopeSelection`, `CompleteUninstall` |
| `internal/catalog` | `AllAgents()` (agent display names) |
| `internal/model` | `AgentID`, `ComponentID`, `EngramUninstallScope` |
| `internal/guard` | `Input`, `Decision`, `Allow`, `Evaluate`, `InjectionAdvisory`, `FloorFinding`, `ParseFloorDiff`, `UntrackedFloorFile`, `FloorFindings` |
| `internal/oddsignal` | `Input`, `State` (`ResetTurn`, `Compacted`, `Phase`), `DefaultStore`, `Store.Load/Save/Prune`, `PostTool`, `Deps`, `RDDStatusLine` |
| `internal/reviewtransaction` | `WithGitIdentityMemo`; the `RDDModeStatus` fields `Effective` and `Source` |
| `internal/session` | `DefaultEnv`, `Start`, `End` |
| `internal/skillregistry` | `RefreshSkip`, `SkipNone`, `List`, `SkillEntry` |
| `internal/contextbridge` | `Write` |
| standard library | `flag`, `encoding/json`, `os/exec` (`git`), `bufio`, `regexp` |

## 2. Commands

### 2.1 `lsh restore`

Flags (both boolean, default `false`): `-list` "list available backups
without restoring (--list=false disables listing)", `-yes` "skip
confirmation prompt (--yes=false requires confirmation)". `-y` is an
undocumented alias of `--yes`. Help (`-h`, `-help`, `--help`) prints, followed
by a newline, exactly:

```text
Usage of restore:
  lsh restore [--list | latest | <id>] [--yes]
  -- ends flag parsing; at most one backup target is accepted
  -list
    	list available backups without restoring (--list=false disables listing)
  -yes
    	skip confirmation prompt (--yes=false requires confirmation)
```

(the two description lines start with four spaces and a tab, as the `flag`
package prints them) and returns `nil`.

Argument handling, in order of the arguments:

- a word that does not start with `-` is a positional;
- `--` ends flag parsing; every later word is a positional, also one that
  starts with `-`;
- any other word is parsed on its own as one flag of the flag set above, so
  flags may come before or after the target, a flag may be repeated (the last
  value wins) and `--yes=false` / `--list=false` are honored. Help anywhere
  before `--` answers immediately and returns `nil`, even when earlier
  arguments would be rejected later. A word the flag set rejects returns
  `parse restore flags: <flag error> — run `lsh restore --help` for the supported flags:` + newline + the usage block above
  (for example `flag provided but not defined: -bogus`,
  `invalid boolean value "maybe" for -list: parse error`).

Then, in this order:

1. More than one positional → error
   `usage: lsh restore [--list | latest | <id>] [--yes]`.
2. The home directory is resolved (only now, so help and the two errors above
   work without one). Failure → `resolve home directory: <cause>`.
3. Backups are loaded (3.2).
4. `--list` → the listing is printed and the command returns `nil`; a target
   and `--yes` are ignored. No backups: `no backups found`. Otherwise
   `Available backups (<n>):` and one line per backup, newest first:
   `  [<index from 1>] <id>  <DisplayLabel()>` followed by `  [v<version>]`
   when the manifest records the creating version.
5. No positional → the usage error of step 1.
6. Target resolution: `latest` is the newest backup
   (`no backups available to restore` when there is none); anything else must
   equal a manifest ID exactly, else
   ``backup "<target>" not found — use `lsh restore --list` to see available backups``.
7. Without `--yes`, the prompt
   `Restore backup <id> (<label>)?` + newline +
   `This will overwrite your current configuration. Type 'yes' to confirm: `
   (no trailing newline) is written to stdout and one line is read from
   stdin. The answer is accepted when, with surrounding blanks trimmed, it
   equals `yes` in any letter case. Any other line prints `restore cancelled`
   and returns `nil` without restoring. End of input without a line →
   `confirmation: no confirmation provided (use --yes to skip prompt)`; a read
   error → `confirmation: read confirmation input: <cause>`.
8. The restore function is called with the manifest. Failure →
   `restore failed: <cause>`; success prints
   `restore complete — restored backup <id> (<label>)`.

All messages go to stdout; nothing is written to stderr.

### 2.2 `lsh uninstall`

Flags: `-agent`, `-agents`, `-component`, `-components` (each "comma-separated
list"; the two agent flags fill one list and the two component flags another,
in command-line order, items trimmed, empty items dropped), `-all` "remove
managed configuration for all supported agents", `-yes` and `-y` "skip
confirmation prompt". Help prints, followed by a newline:

```text
Usage of uninstall:
  -agent value
    	comma-separated list
  -agents value
    	comma-separated list
  -all
    	remove managed configuration for all supported agents
  -component value
    	comma-separated list
  -components value
    	comma-separated list
  -y	skip confirmation prompt
  -yes
    	skip confirmation prompt
```

`ParseUninstallFlags(args)` returns the zero `UninstallFlags` with one of
these errors, checked in this order:

1. a help request: an error whose `Error()` is the usage block above (3.1);
2. a flag error:
   `<flag error> — run `lsh uninstall --help` for the supported flags:` +
   newline + the usage block;
3. a positional argument: `unexpected uninstall argument "<first one>"`;
4. `--all` with any agent or component:
   `--all cannot be combined with --agent/--agents or --component/--components`;
5. neither `--all` nor an agent:
   `partial uninstall requires at least one --agent/--agents or use --all`.

`RunUninstall(args, stdout)`:

1. Parses. A help request prints the usage and returns the zero result and
   `nil`; any other parse error is returned unchanged and nothing is printed.
2. Resolves the home directory (`resolve home directory: <cause>`) and the
   working directory (`resolve workspace directory: <cause>`).
3. Without `--yes`, prompts on stdout and reads one line from the process
   stdin:

   ```text
   This will remove lsh managed configuration from: <names, comma+space separated>
   Components: <the component words as given, comma+space separated>
   A backup snapshot will be created before any file is modified.
   Type 'yes' to confirm: 
   ```

   With `--all` the first line is
   `This will remove lsh managed configuration from all supported agents.`;
   with no component the second line is
   `Components: all managed uninstallable components`. An agent is named by
   its catalog display name (`claude-code` → `Claude Code`); an unknown ID is
   printed as given. The last line has no trailing newline. Acceptance is as
   in 2.1. A refusal prints `uninstall cancelled` and returns the zero result
   and `nil`. End of input → `no confirmation provided (use --yes to skip prompt)`;
   a read error → `read uninstall confirmation: <cause>`. In none of these
   cases is the disk touched (no backup directory either).
4. Calls `componentuninstall.CompleteUninstall(home, workspace, AppVersion)`
   for `--all`, else
   `componentuninstall.PartialUninstall(home, workspace, AppVersion, agents, components)`,
   and returns its result and error unchanged. It prints nothing more; the
   caller renders the report.

`RunUninstallWithSelection` and `RunUninstallWithSelectionAndEngramScope`
convert the typed IDs to strings and call `PartialUninstall` /
`PartialUninstallWithEngramScopeSelection` with `AppVersion`; no prompt, no
output.

`RenderUninstallReport(result)` returns this text without a trailing newline:

```text
Managed uninstall complete
Backup: <manifest id> (<label>)
Backup path: <BackupPath>
Changed files: <n>
Removed files: <n>
Removed directories: <n>
Updated state.json: removed <names>

Rewritten files:
  - <path>

Deleted files:
  - <path>

Deleted directories:
  - <path>

Manual cleanup required:
  - <action>
```

- The first line is `Managed uninstall partially complete: <names> failed`
  when `FailedAgents` is not empty (names as in the prompt).
- The two `Backup` lines appear only when the manifest has an ID; the
  `Updated state.json` line only when agents were removed from the state.
- Each of the four sections appears only when its list is not empty, preceded
  by an empty line. Its items are sorted; an item that is a path inside the
  current working directory is printed relative to it, any other item as
  given.

### 2.3 `lsh guard`

`runGuard` usage error for anything else than the forms below:
`usage: lsh guard pre-tool|post-tool|prompt|floor` (a plain error, exit 1 at
the process level). `pre-tool`, `post-tool` and `prompt` take no further
argument; `floor` takes its own (2.4).

All three hooks read at most 8 MiB of stdin and decode the first JSON value
in it; unknown members and anything after that value are ignored.

**`pre-tool`** — input (the members read; see `guard.Input`):

```json
{"tool_name":"Bash","tool_input":{"command":"ls"},"cwd":"/work","transcript_path":"/t.jsonl","agent_id":"sub-1"}
```

- Undecodable input, including empty stdin: stderr
  `lsh guard: ignoring unreadable hook payload: <decode error>`, no stdout,
  `nil`.
- Otherwise the input is completed with `Home` = the user's home directory
  (empty when it cannot be resolved) and `FullDelegation` = `true` — always,
  whatever the payload or any state file says — and passed to the rule engine
  (`guardEvaluate`, by default `guard.Evaluate`).
- An `Allow` decision (the empty action) prints nothing. Any other decision
  prints one line:

  ```json
  {"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"<reason>"}}
  ```

  with `permissionDecision` the action string (`deny`, `ask`). Members are in
  this (alphabetical) order and `<`, `>`, `&` in the reason are written as
  `\u003c`, `\u003e`, `\u0026` (the default escaping of Go's JSON encoder; it
  applies to every hook output line of this unit).
- A panic in the rule engine: stderr
  `lsh guard: rule panicked, no decision: <panic value>`, no stdout, `nil`.

**`post-tool`** — input is `oddsignal.Input` (`session_id`, `cwd`,
`tool_name`, `tool_input`, `tool_response`, `agent_id`, …).

- Empty stdin: silent `nil`. Other undecodable input: the same stderr line as
  `pre-tool`, `nil`.
- Notice 1, for every caller including subagents:
  `guard.InjectionAdvisory(tool_name, tool_input, text)` where `text` is every
  string found in `tool_response` (a string, or strings nested in arrays and
  objects; object members visited in key order, array items in order) joined
  by newlines. An empty advisory adds nothing.
- Notices 2…, only when `agent_id` is empty and the signal store can be
  resolved: the session state is loaded, `oddsignal.PostTool(input, &state, oddsignal.Deps{})`
  is applied and the state is saved. Only when the save succeeds are old
  state files pruned (`Store.Prune(now)`) and the returned notices added;
  with an invalid session id or an unwritable store they are dropped.
- With at least one notice, one line is printed:

  ```json
  {"hookSpecificOutput":{"additionalContext":"<notices joined by \n>","hookEventName":"PostToolUse"}}
  ```

  With none, nothing is printed.
- A panic anywhere: stderr `lsh guard: post-tool panicked, no notice: <value>`,
  `nil`.

**`prompt`** — input members `session_id`, `cwd`, `agent_id`.

- Empty or undecodable input: as `post-tool`.
- A non-empty `agent_id`: nothing happens at all.
- Otherwise the session state is loaded, its turn counters reset
  (`State.ResetTurn`), and saved (a failed save is ignored). Then the review
  mode is resolved for `cwd` (the process working directory when the payload
  has none) through `guardRDDStatus`, and exactly one line is printed:

  ```json
  {"hookSpecificOutput":{"additionalContext":"Receipt-driven development: on (decided by global)","hookEventName":"UserPromptSubmit"}}
  ```

  The context is `oddsignal.RDDStatusLine(effective, source)`.
- A panic: stderr `lsh guard: prompt panicked, no notice: <value>`, `nil`.

**Default status reader** (the initial value of `guardRDDStatus`). It returns
the effective mode and its source as strings, or two empty strings when the
mode is unknown. It asks `ReviewModeStatus` with a context that carries a git
identity memo (`reviewtransaction.WithGitIdentityMemo`) and a 2-second
deadline, on a separate goroutine, and waits for whichever comes first.
Observable contract:

- it returns within about 2 seconds whatever the lookup does, and does not
  wait for a lookup that is still running (the abandoned lookup must not
  block or leak a blocked goroutine once it finishes; its late result is
  discarded);
- an error, a status that `reviewModeStatusResolved` rejects, a panic inside
  the lookup, and the deadline all yield `"", ""`;
- with no `git` on `PATH` it yields `"", ""`.

### 2.4 `lsh guard floor`

Read-only. Arguments, processed left to right: `--json`; `--cwd <dir>` or
`--cwd=<dir>` (default `.`); `--base-ref <ref>` or `--base-ref=<ref>`
(default `HEAD`). Later occurrences override earlier ones.

Exit behavior: `nil` when clean; `*ExitError{Code: 1}` (empty message) when
there are findings; `*ExitError{Code: 2}` (empty message) when the guard could
not run — never "clean" on a failure.

A failure prints `lsh guard floor: <message>` on stderr and, when `--json`
was already seen at that point, also this line on stdout:

```json
{"schema":"lsh.floor-guard/v1","status":"error","error":"<message>","findings":[]}
```

Failure messages:

| Cause | Message |
|---|---|
| `--cwd` / `--base-ref` as the last word | `<flag> needs a value; usage: lsh guard floor [--cwd <repo>] [--base-ref <ref>] [--json]` |
| any other word | `unknown argument "<word>"; usage: lsh guard floor [--cwd <repo>] [--base-ref <ref>] [--json]` |
| empty base ref, or one starting with `-` | ``invalid --base-ref "<ref>"; pass a commit, for example `lsh guard floor --base-ref HEAD` `` (no git runs) |
| a git command fails | ``git <subcommand>: <git's stderr, trimmed; or the process error when it is empty>; run `lsh guard floor` inside a git repository`` |
| the base ref does not name a commit | ``base ref "<ref>" does not resolve to a commit; pass an existing one, for example `lsh guard floor --base-ref HEAD` `` |
| an untracked regular file cannot be read | `read untracked <relative path>: <cause>` |

Git commands, in order, each as
`git -C <dir> -c core.quotepath=false <args…>`:

1. `-C <cwd>`: `rev-parse --show-toplevel` — its trimmed output is `<top>`;
2. `-C <top>`: `rev-parse --verify --quiet <ref>^{commit}`;
3. `-C <top>`: `diff --no-color --unified=0 --no-renames <ref> --` — parsed
   with `guard.ParseFloorDiff`;
4. `-C <top>`: `ls-files --others --exclude-standard -z` — each NUL-separated
   name is an untracked file. One that is missing, is not a regular file
   (symlinks included), is larger than 1 MiB (1,048,576 bytes; exactly that
   size is still read) or contains a NUL byte is skipped silently. The others
   are added as `guard.UntrackedFloorFile(<slash path>, <content>)`.

The findings are `guard.FloorFindings(files)`, in its order.

Text output (stdout): no findings → `floor guard: clean`. Otherwise one line
per finding, `<path>:<line> <rule>: <text>` (just `<path>` when the finding
has no line), then `floor guard: <n> findings` (`1 finding` in the singular).

JSON output (stdout, one line):

```json
{"schema":"lsh.floor-guard/v1","status":"clean","findings":[]}
{"schema":"lsh.floor-guard/v1","status":"findings","findings":[{"path":"pkg/new_test.go","line":4,"rule":"test-skipped","text":"t.Skip(\"later\")"}]}
```

`findings` is always an array. If writing the JSON fails, the error is
`*ExitError{Code: 2, Message: "lsh guard floor: <cause>"}`.

### 2.5 `lsh session start|end`

Anything else → `usage: lsh session start|end`. Input members: `session_id`,
`cwd`, `source`; at most 8 MiB. Undecodable or empty input: silent `nil`. A
panic: stderr `lsh guard: session start panicked, no notice: <value>` (or
`session end`), `nil`.

`end`: `session.End(session.DefaultEnv(), session_id)`; no output.

`start`, in order:

1. `session.Start(session.DefaultEnv(), session_id)` (its result is not
   used).
2. When `source` is exactly `compact`: the signal state of the session is
   loaded, `State.Compacted(now)` applied and saved; failures are ignored.
   Other sources leave the state alone.
3. Two optional context blocks are built — skills (3.4), then open features
   (3.5) — and, when at least one is non-empty, one line is printed:

   ```json
   {"hookSpecificOutput":{"additionalContext":"<blocks joined by one newline>","hookEventName":"SessionStart"}}
   ```

### 2.6 `lsh statusline --segment`

Any other argument list →
`usage: lsh statusline --segment (reads Claude Code statusLine JSON on stdin)`.

Input (members read):

```json
{"session_id":"s1","cwd":"/repo","cost":{"total_cost_usd":1.236},
 "context_window":{"used_percentage":42.5,"remaining_percentage":50,"context_window_size":200000}}
```

- Undecodable or empty input prints nothing and returns `nil`; so does a
  panic (nothing on stderr either).
- When `context_window` is present,
  `contextbridge.Write(session_id, used, remaining, size, now)` is called and
  its error ignored.
- The segment has up to three parts joined by ` · ` (space, U+00B7, space):
  1. `ODD <phase>` when the signal state of the session records a phase;
  2. `RDD on` or `RDD off` when `guardRDDStatus(cwd)` (process working
     directory when `cwd` is empty) reports exactly `on` or `off`;
  3. the cost as `$` + two decimals, when `total_cost_usd` is present.
- One line is printed when there is at least one part; otherwise nothing.
- The command never writes the signal state and never edits settings.

## 3. Rules

### 3.1 Help requests

A command's flag set is parsed through `parseCommandFlags(fs, args)`:

- the flag set's own output is captured instead of being printed;
- success → `nil`;
- the usage text is the captured output from the first `Usage of ` onward
  (this drops the error line the `flag` package repeats above it), without
  trailing newlines;
- `flag.ErrHelp` → `*helpRequestError` whose `Error()` is the usage text;
- another error with an empty usage text → that error unchanged;
- another error →
  `<error> — run `lsh <flag set name> --help` for the supported flags:` +
  newline + usage text, wrapping the original error.

`writeHelpRequest(err, stdout)` prints the usage and a newline and returns
`nil` when `err` is (or wraps) a help request; any other value, `nil`
included, is returned unchanged and nothing is printed.

A flag set with a custom usage function must print a block that starts with
`Usage of ` for the trimming rule to keep it whole (restore does).

### 3.2 Backups on disk (restore)

- Backup root: `<home>/.lsh/backups`; when `LSH_HOME` is set (non-empty),
  `state.BackupsDir(home)` instead.
- Every directory directly below the root whose
  `<dir>/manifest.json` (`backup.ManifestFilename`) is readable by
  `backup.ReadManifest` is a backup. Files, directories without a manifest
  and unreadable manifests are skipped silently; a missing or unreadable root
  is an empty list.
- Backups are ordered by `CreatedAt`, newest first.
- The default restore function is `RestoreManagedBackup`.

### 3.3 Restore roots

`StandaloneRestoreRoots(manifest)` returns the directories a standalone
restore may write under:

1. the home directory from `backup.UserHomeDirFn()` (its error is returned as
   is);
2. the absolute process working directory, only when it differs from the home
   directory (compared cleaned) and at least one manifest entry's
   `OriginalPath` is an absolute path lexically strictly inside it (not the
   directory itself, not a sibling sharing a name prefix, not a path whose
   cleaned form leaves it).

The working directory comes from the process, never from the manifest. A
working directory that cannot be resolved just contributes nothing.

`RestoreManagedBackup(manifest)` is
`backup.RestoreService{Roots: <those roots>}.Restore(manifest)`.

### 3.4 Skills block (session start)

Empty when `cwd` or the home directory is empty, when
`skillregistry.RefreshSkip(cwd, home)` gives a reason to skip (filesystem
root, the home directory, no project marker), or when
`skillregistry.List(cwd, home)` is empty. Otherwise:

```text
Pass the exact SKILL.md paths to subagents under `## Skills to load before work`. Skills Claude Code lists are at `<home>/.claude/skills/<name>/SKILL.md` (user) or `<cwd>/.claude/skills/<name>/SKILL.md` (project).

Skills Claude Code does not list; match the task against Trigger:

| Skill | Trigger | Path |
| --- | --- | --- |
| `<name>` | <description> | `<path of its SKILL.md>` |
```

`<name>` in the first paragraph is literal. The second part (from the empty
line) appears only when some listed skill lies outside those two
directories, i.e. the directory two levels above its `SKILL.md` is neither
`<home>/.claude/skills` nor `<cwd>/.claude/skills`; it has one row per such
skill in the order `List` returns them. In a cell, `|` is written `\|` and a
newline becomes a space. The block has no trailing newline. Nothing is
written to the project.

### 3.5 Open features block (session start)

Read-only and never an error. Source: the regular files `*.md` directly in
`<cwd>/lsh/tasks`, in directory order (by name), each at most 256 KiB
(larger ones are skipped). Empty `cwd`, a missing directory or no open
feature → empty block.

A document is *open* when its task list holds an unfinished task:

- the feature name is the text of the first line starting with `# `,
  trimmed; without one, the file name without extension;
- the task list is the lines starting with `- ` between a line that is
  exactly `## Tasks` (trailing blanks allowed) and the next line starting
  with `## `; a trailing carriage return is ignored;
- a task line counts only when it contains `status:`; its status is the text
  after that, cut at the first ` — ` (space, em dash, space) and trimmed;
- a status that is empty or starts, in any letter case, with `done` or
  `dropped` is finished;
- the first unfinished task describes the feature: its ID is the first word
  after `- `, and its links are a leading `[…]` group directly after the ID,
  if any.

Output:

```text
Open ODD features in this project (resume with mem_search on `lsh/<feature>/tasks`, then read the document):
- `lsh/tasks/<file>` <feature name> — next: <task id> <links> — status: <status>
```

(`<task id> <links>` trimmed, so without links there is one space before the
dash). A line longer than 200 characters (code points) is cut to 199 and gets
`…`. At most 5 features are listed; when there are more, a last line
`(<n> more open features omitted)` follows.

### 3.6 Files and state

| Path | Access |
|---|---|
| `<home>/.lsh/backups/*/manifest.json` (or under `LSH_HOME`) | read by restore |
| `<home>/.lsh/odd-signal/<session>.json` | read and written through `oddsignal.Store` (mode `0600`, directory `0700`) by `post-tool`, `prompt`, `session start` after a compaction; read by `statusline` |
| `<home>/.lsh/context/<session>.json` | written through `contextbridge.Write` by `statusline` |
| `<home>/.lsh/scratch/…` | through `session.Start` / `session.End` |
| `<cwd>/lsh/tasks/*.md`, skill directories | read by `session start` |
| the repository at `--cwd` | read by `guard floor` through `git` and direct reads of untracked files |

No lock is taken by this unit. Environment: `HOME` (through
`os.UserHomeDir`), `LSH_HOME` (restore), `CLAUDE_ENV_FILE` and `TMPDIR`
(inside `session.DefaultEnv`), `PATH` (`git`).

## 4. Seam

### 4.1 Identifiers the unit defines and others use

Used by `internal/app`:

```go
func RunRestore(args []string, stdout io.Writer) error
func StandaloneRestoreRoots(manifest backup.Manifest) ([]string, error)
func RunUninstall(args []string, stdout io.Writer) (componentuninstall.Result, error)
func RunUninstallWithSelection(homeDir, workspaceDir string, agentIDs []model.AgentID, componentIDs []model.ComponentID) (componentuninstall.Result, error)
func RunUninstallWithSelectionAndEngramScope(homeDir, workspaceDir string, agentIDs []model.AgentID, componentIDs []model.ComponentID, engramScope model.EngramUninstallScope) (componentuninstall.Result, error)
func RenderUninstallReport(result componentuninstall.Result) string
func RunGuard(args []string, stdout io.Writer) error       // stdin: os.Stdin, stderr: os.Stderr
func RunSession(args []string, stdout io.Writer) error     // same
func RunStatusline(args []string, stdout io.Writer) error  // stdin: os.Stdin

type ExitError struct {
	Code    int
	Message string
}
func (e *ExitError) Error() string // returns Message
```

`app.Run` finds an `*ExitError` with `errors.As`, prints `Message` on stderr
when it is not empty and exits with `Code`.

Exported and used by tests only (keep; the dead-code baseline names the
first two as known-unreachable):

```go
type RestoreFunc func(manifest backup.Manifest) error
func RunRestoreWithFn(args []string, restorer RestoreFunc, stdout io.Writer) error                             // stdin: os.Stdin
func RunRestoreWithFnAndInput(args []string, restorer RestoreFunc, stdout io.Writer, stdin io.Reader) error
func RestoreManagedBackup(manifest backup.Manifest) error

type UninstallFlags struct {
	Agents     []string
	Components []string
	All        bool
	Yes        bool
}
func ParseUninstallFlags(args []string) (UninstallFlags, error)
```

All three `RunRestore…` functions resolve the home directory through the
package variable `osUserHomeDir` (4.2), which tests reassign.

Unexported identifiers that test files use (same name, same shape):

| Identifier | Shape | Contract |
|---|---|---|
| `guardEvaluate` | `var guardEvaluate = guard.Evaluate` (`func(guard.Input) guard.Decision`) | the rule engine of `pre-tool`; **reassigned by tests** |
| `guardRDDStatus` | `var guardRDDStatus func(cwd string) (effective, source string)` | status reader of `prompt` and `statusline`; initial value is the default reader of 2.3; **reassigned by tests** |
| `runGuard` | `func(args []string, stdin io.Reader, stdout, stderr io.Writer) error` | 2.3, 2.4 |
| `runGuardPostTool` | `func(stdin io.Reader, stdout, stderr io.Writer) error` | 2.3 |
| `runGuardPrompt` | `func(stdin io.Reader, stdout, stderr io.Writer) error` | 2.3 |
| `runSession` | `func(args []string, stdin io.Reader, stdout, stderr io.Writer) error` | 2.5 |
| `runStatusline` | `func(args []string, stdin io.Reader, stdout io.Writer) error` | 2.6 |
| `backupRootDir` | `func(homeDir string) string` | 3.2, first bullet |
| `openFeature` | `struct{ Path, Name, TaskID, Links, Status string }` | one open feature (3.5); tests build keyed literals and compare values |
| `parseOpenFeature` | `func(path, doc string) (openFeature, bool)` | 3.5 for one document; `Path` is the `path` argument; `false` and the zero value when no task is open |
| `openFeaturesContext` | `func(cwd string) string` | the block of 3.5 |

No other file of `internal/cli` outside the unit refers to an identifier of
the unit today. `parseCommandFlags`, `writeHelpRequest` and
`helpRequestError` are used only inside the unit (restore, uninstall); they
are described in 3.1 because the usage text they produce is visible.

Every other name in these files is internal to the unit and free to change,
as long as it does not collide with a name in 4.2 or 4.4.

### 4.2 Identifiers the unit uses from the rest of `internal/cli`

Do not redefine these.

| Identifier | Defined in | Shape and use |
|---|---|---|
| `osUserHomeDir` | `run.go` | `var osUserHomeDir = os.UserHomeDir`; home directory of restore and uninstall |
| `AppVersion` | `run.go` | `var AppVersion string` (default `"dev"`); passed to the uninstall service |
| `registerListFlag` | `install.go` | `func(fs *flag.FlagSet, name string, values *[]string)`; registers a comma-separated list flag with the description `comma-separated list` that appends trimmed, non-empty items |
| `ReviewModeStatus` | `review_mode.go` | `func(ctx context.Context, repo string) (reviewtransaction.RDDModeStatus, error)` |
| `reviewModeStatusResolved` | `review_mode.go` | `func(reviewtransaction.RDDModeStatus) bool` |

### 4.3 File names and build tags

No file of the unit has a build constraint and none has a platform file-name
suffix; keep it that way. Keep the file names: the dead-code baseline and the
refusal baseline key entries by file (4.5).

### 4.4 Names declared by test files

Non-test code must not declare any of these (they are declared at package
level by the tests around this unit): `stubGuardEvaluate`, `runGuardTest`,
`guardTestPayload`, `floorTestGit`, `floorWrite`, `floorRepo`, `runFloor`,
`signalOut`, `runSignal`, `postTool`, `prompt`, `readEvent`,
`readInjectionEvent`, `writeBridge`, `segment`, `featuresHeader`,
`writeFeatureDoc`, `sessionHookEnv`, `tierState`, `setupRestoreHome`,
`restoreHomeDir`, `isolatedCLIHome`, `redirectedAppDataCLIHome`,
`writeCLIRestoreFile`, `readCLIRestoreFile`, `standaloneRestoreHome`,
`canonicalDir`, `writeFakeEngram`, every name starting with `contractC4` or
`contractC3`, and every `Test…` name. The package has about 290 test files;
`go vet ./internal/cli` reports any other collision.

The package's `TestMain` (in `protocol_probe_test.go`) moves `HOME` to a
temporary directory for the whole test binary.

### 4.5 Source-scanning tests and baselines

- **`.deadcode-baseline.txt`** lists `internal/cli/restore.go` →
  `RunRestoreWithFn` and `RunRestoreWithFnAndInput` as unreachable from
  `main`. The ratchet (`scripts/deadcode-ratchet.sh`) fails on any *new*
  unreachable function: a helper that only tests call must not be added to
  these files, and the two names stay in `restore.go`.
- **Refusal ratchet**
  (`TestEveryProductionRefusalNamesResolutionOrDeclaresByDesign`, baseline
  `.refusal-ratchet-baseline.txt`). Every `errors.New(…)` / `fmt.Errorf(…)`
  in non-test source whose first argument is a string literal (or a
  concatenation of literals) and that does not contain `%w` must either
  contain `lsh <lowercase word>` in its text, or carry a comment
  `// refusal:by-design <operator-knowledge|world-action|human-authority>: <reason>`
  on the same line or the line directly above, or be frozen in the baseline
  under its file and exact message. A frozen entry that no longer matches a
  site in that file fails the test. Therefore these must stay exactly these
  literals, built with `fmt.Errorf` or `errors.New`, in these files:
  - `restore.go`: `no backups available to restore`;
    `no confirmation provided (use --yes to skip prompt)`;
  - `uninstall.go`: `unexpected uninstall argument %q`;
    `--all cannot be combined with --agent/--agents or --component/--components`;
    `partial uninstall requires at least one --agent/--agents or use --all`;
    `no confirmation provided (use --yes to skip prompt)`.

  Every other message of this unit already names an `lsh …` command (the
  usage errors, the floor messages, the "not found" message of restore) and
  must keep doing so, or the test reports a new refusal. A marker comment may
  not be combined with a message that names an `lsh` command, may not sit on
  a `%w` wrap or a non-literal message, and must be adjacent to a site.
  The same test caps struct fields named `Reason`, `Message` or `message`
  that are assigned a literal without an `lsh …` command: the `ExitError`
  message of the floor guard starts with the literal `lsh guard floor: `,
  which satisfies it.
- **Guard-population markers** (`guard_population_test.go`). A comment
  `// guard:population <family> <too-tight|too-loose|fail-closed>: <claim>`
  must sit on the line directly above an `if`, `switch` or `return`
  statement, with a lowercase family name unique across `internal/cli` and
  `internal/reviewtransaction`. `restore_roots.go` carries one today (family
  `workspace-restore-root`, direction `too-loose`, above the statement that
  adds the working directory to the roots). The marker is optional; if it is
  kept or a new one is written, it must obey that grammar and placement.
- **`TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`**: no
  string literal in non-test source may spell `--agent <a compiled agent ID>`
  (for example `--agent claude-code`), and no `--agent %…` format slot may be
  filled from a compiled agent constant. This unit prints no `--agent` text.
- **`TestSourceStringsHaveNoRetiredWorkflowText`**: no string literal may
  match `(?i)sdd|openspec`.
- **Named review continuations** (`review_named_continuation_test.go`): a
  literal containing `lsh review <verb>` must name a verb the CLI dispatches
  and only flags that verb defines. This unit names none.
- `internal/gofmtcheck` requires gofmt-clean tracked files.

## 5. Tests

Existing tests around the unit: `restore_test.go`, `restore_roots_test.go`,
`standalone_restore_test.go`, `help_request_test.go`, `uninstall_test.go`,
`uninstall_report_header_test.go`, `command_output_test.go`,
`isolation_env_test.go`, `guard_test.go`, `guard_floor_test.go`,
`guard_signal_test.go`, `session_hook_test.go`, `session_features_test.go`,
`statusline_test.go`, and in `internal/app` the dispatch tests.

Added: `internal/cli/cli_c4_contract_test.go` (38 tests,
`TestContractC4…`). It drives `RunRestore`, `RunRestoreWithFn`,
`RunRestoreWithFnAndInput`, `RestoreManagedBackup`,
`StandaloneRestoreRoots`, `ParseUninstallFlags`, `RunUninstall`,
`RunUninstallWithSelection`, `RunUninstallWithSelectionAndEngramScope`,
`RenderUninstallReport`, `RunGuard`, `RunSession`, `RunStatusline`,
`runGuard`, `runSession`, `runStatusline`, `backupRootDir`, and reassigns
`guardEvaluate`, `guardRDDStatus` and `osUserHomeDir`. The floor guard runs
against a stand-in `git` script on `PATH`, which also pins the four git
command lines.

### Not pinned by a test

- The default status reader's 2-second deadline and its behavior with a
  slow or panicking lookup (needs a real repository and a slow `git`); only
  the "no git on PATH" case is pinned.
- `session.Start` / `session.End` with a session id they accept: creating a
  scratch directory runs `ps`, a real external tool. The contract tests use
  ids those functions refuse; the existing `session_hook_test.go` covers the
  accepted case.
- Notices of `oddsignal.PostTool` other than the exploration budget
  (backstop, context tiers, commit report): they belong to `internal/oddsignal`.
- The 8 MiB input limit, the read-error branches of the two prompts, a JSON
  encoding failure of the floor report, and `os.Getwd` failures.
- The order of backups with equal `CreatedAt`.

## 6. Defects and oddities (pinned as-is)

1. **`guard floor --json` is position-dependent on errors**: an argument
   error is reported as JSON only when `--json` came before the failing
   argument. `--help` is an unknown argument (exit 2).
2. **A lone `-` argument of `restore` is silently dropped**; it is neither a
   flag nor a target.
3. **`restore --list` ignores a target and `--yes`**, and wins
   over "missing target"; but two targets are rejected even with `--list`.
4. **`restore` help wins over earlier invalid arguments**, because arguments
   are examined one at a time (`restore a b --help` prints usage, exit 0).
5. **The restore confirmation error is wrapped (`confirmation: …`), the
   uninstall one is not**, and the two prompts differ in wording.
6. **`pre-tool` reports empty stdin on stderr**, while `post-tool` and
   `prompt` treat it as silent.
7. **`session start` joins the skills block and the features block with a
   single newline**, so the features heading follows the last table row
   without an empty line.
8. **The skills block compares directories as written**: with a `cwd` that is
   not in the form `skillregistry.List` reports (relative, or through a
   symlink), project skills under `.claude/skills` are tabled as "not
   listed".
9. **A feature status is cut at the first ` — `**, and a task line is
   recognized by the first `status:` anywhere in it, also inside free text.
10. **The uninstall report runs manual actions through the path rule**
    (sorted, made relative to the working directory when they happen to be a
    path inside it), and a path whose relative form merely *starts with*
    `..` (a directory named `..x`) is printed absolute.
11. **The backup manifest path is built with `/`** and the default backup
    root by string concatenation (`<home>` + `/.lsh/backups`).
12. **`LSH_HOME` moves the restore backup root, while the uninstall service
    writes its snapshot under `<home>/.lsh/backups`** regardless
    (`docs/specs/go/components-uninstall.md`, defect 2): a snapshot taken by
    `uninstall` with `LSH_HOME` set is not listed by `restore`.
13. **`statusline` swallows panics without a trace**, unlike the hooks, which
    name the panic on stderr.
14. **`prompt` and `statusline` do not validate `cwd`**; it is passed to the
    status reader as given.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/app/isolation_env_test.go` | deleted; covered by `internal/app/app_contract_test.go` |
| `internal/backup/restore_test.go` | deleted; rewritten as `internal/backup/restore_regression_test.go` (`tests-k1.md`) |
| `internal/cli/command_output_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/guard_floor_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/guard_population_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/guard_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/help_request_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/isolation_env_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/protocol_probe_test.go` | deleted; rewritten as `internal/cli/testmain_test.go` (`tests-k24.md`) |
| `internal/cli/restore_roots_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/restore_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/session_features_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/standalone_restore_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/statusline_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/uninstall_report_header_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/uninstall_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/components/uninstall/restore_roots_test.go` | deleted; covered by `internal/components/uninstall/uninstall_contract_test.go` |
| `internal/skillregistry/guard_test.go` | deleted; covered by `internal/skillregistry/skillregistry_contract_test.go` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`.
