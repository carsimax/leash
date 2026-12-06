# Package `internal/components/engram` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/components/engram`

Source files today: `caller_binary.go`, `download.go`, `healthprobe.go`,
`healthprobe_process_unix.go`, `inject.go`, `protocol.go`, `setup.go`,
`verify.go`. Package name `engram`.

## 1. Purpose

Wires the Engram persistent-memory tool (an external binary named `engram`
that serves MCP over stdio) into an agent. Five areas:

1. **Caller binary** — an environment override naming the exact binary.
2. **Injection** — register the `engram` MCP server in the agent's
   configuration and deliver the memory protocol text (for Claude Code at user
   scope: an entry in `~/.claude.json` plus the rule file
   `~/.claude/rules/lsh-engram.md`).
3. **Setup and verification helpers** — small parsers and probes around
   `engram setup`, `engram version`.
4. **Health probe** — start a persisted MCP command and check that it answers
   an `initialize` request; read the persisted commands from disk.
5. **Download** — install the latest release binary with a mandatory checksum,
   or build the development version with `go install`.

Dependencies:

| Package | Used for |
|---|---|
| `internal/agents` | `Adapter` (paths, strategies, `SupportsMCP`, `SupportsSystemPrompt`), `NewAdapter` |
| `internal/agents/claude` | `MergeUserConfig`, `UserConfigPath`, `WriteRule`, `RemoveRule`, `RulePath`, `RuleEngram` (`"lsh-engram.md"`), `RemovePromptSections` |
| `internal/assets` | `MustRead("engram/protocol.md")` |
| `internal/components/filemerge` | `ExtractHTMLCommentSection`, `InjectMarkdownSection`, `MergeJSONObjects`, `UnmarshalJSONObject`, `WriteFileAtomic`, `WriteStreamAtomic` |
| `internal/model` | `AgentID`, `AgentClaudeCode`, strategy constants |
| `internal/system` | `EngramBinEnv` (`"LSH_ENGRAM_BIN"`), `PlatformProfile` (`OS` field) |

### Importers and the identifiers they use

| Importer | Identifiers |
|---|---|
| `internal/app/isolation_env.go` | `ValidateCallerBinary` |
| `internal/update/upgrade/strategy.go` | `DownloadLatestBinary` |
| `internal/cli/run.go` | `CallerBinary`, `ValidateCallerBinary`, `DownloadLatestBinary`, `Inject`, `InjectOptions`, `InjectWithOptions`, `InjectWorkspaceWithOptions`, `IsVerifiedSlimAdapter`, `ParseSetupMode`, `ParseSetupStrict`, `ProbeProtocolFlag`, `ProbeProtocolFlagCommand`, `SetupAgentSlug`, `SetupModeEnvVar`, `SetupStrictEnvVar`, `ShouldAttemptSetup`, `VerifyInstalled`, `VerifyVersion`, `VerifyVersionCommand` |
| `internal/cli/sync.go` | `InjectionResult`, `InjectOptions`, `InjectWithOptions`, `InjectWorkspaceWithOptions` |
| `internal/cli/retired_cleanup.go` | `ClaudeEngramConfigured` |
| `internal/cli/doctor.go` | `ErrNotInstalled`, `ProbeStdio`, `ReadPersistedStdioCommands`, `StdioProbeDeadline`, `StdioCommand` |
| tests in other packages | `SetLookPathForTest`, `SetVersionForTest`, `CountVersionCallsForTest`, `EngramLookPath` |

Several of these are stored by `internal/cli` in function-typed variables, so
signatures must not change.

## 2. Exported API

```go
// caller binary
func CallerBinary() (string, bool)
func ValidateCallerBinary() error

// injection
type InjectionResult struct {
	Changed bool
	Files   []string
}
type InjectOptions struct{ Version string }
var EngramLookPath = exec.LookPath // func(string) (string, error)
func SetLookPathForTest(t interface{ Helper(); Cleanup(func()) }, result string, errMsg string)
func Inject(homeDir string, adapter agents.Adapter) (InjectionResult, error)
func InjectWithOptions(homeDir string, adapter agents.Adapter, opts InjectOptions) (InjectionResult, error)
func InjectWorkspaceWithOptions(workspaceDir string, adapter agents.Adapter, opts InjectOptions) (InjectionResult, error)
func ClaudeEngramConfigured(homeDir string) bool

// protocol
func IsVerifiedSlimAdapter(agent model.AgentID, version string) bool

// setup
const (
	SetupModeEnvVar   = "LSH_ENGRAM_SETUP_MODE"
	SetupStrictEnvVar = "LSH_ENGRAM_SETUP_STRICT"
)
type SetupMode string
const (
	SetupModeOff       SetupMode = "off"
	SetupModeSupported SetupMode = "supported"
)
func ParseSetupMode(value string) SetupMode
func ParseSetupStrict(value string) bool
func SetupAgentSlug(agent model.AgentID) (string, bool)
func ShouldAttemptSetup(mode SetupMode, agent model.AgentID) bool
func ProbeProtocolFlag(ctx context.Context) (string, error)
func ProbeProtocolFlagCommand(ctx context.Context, command string) (string, error)

// verification
func VerifyInstalled() error
func VerifyVersion() (string, error)
func VerifyVersionCommand(command string) (string, error)
func SetVersionForTest(t interface{ Helper(); Cleanup(func()) }, version string)
func CountVersionCallsForTest(t interface{ Helper(); Cleanup(func()) }, version string) *int

// health probe
var ErrNotInstalled = errors.New("engram binary not found on PATH")
type StdioCommand struct {
	Command string
	Args    []string
	Source  string
	Timeout time.Duration
}
func StdioProbeDeadline(configured time.Duration) time.Duration
func ProbeStdio(ctx context.Context, timeout time.Duration, command string, args ...string) error
func ReadPersistedStdioCommands(homeDir string, installedAgentIDs []string) ([]StdioCommand, error)

// download
func DownloadLatestBinary(profile system.PlatformProfile, isBeta bool) (string, error)
```

### Unexported identifiers the package's own tests use (must exist, same shape)

Package-level variables that tests **reassign** (each must stay a `var` of
this type and be the only route to the effect it names):

| Variable | Type | Default |
|---|---|---|
| `lookPath` | `func(string) (string, error)` | `exec.LookPath` — used by `VerifyInstalled` |
| `execCommand` | `func(string, ...string) *exec.Cmd` | `exec.Command` — used to start the probed MCP process |
| `execCommandContext` | `func(context.Context, string, ...string) *exec.Cmd` | `exec.CommandContext` — used by the two 5-second probes |
| `runProtocolProbeCommand` | `func(ctx context.Context, command string) ([]byte, error)` | runs `<command> setup --help` (blank command → `engram`), no stdin, returns stdout |
| `runVersionCommand` | `func(ctx context.Context, command string) ([]byte, error)` | runs `<command> version` likewise |
| `engramCommandResolves` | `func(cmd string) bool` | whether a command name or path can be started (4.2) |
| `osReadFile` | `func(path string) ([]byte, error)` | file reads of the injector |
| `stdioProbeTimeout` | `time.Duration` | `15 * time.Second` |
| `stdioHandshakeFn` | `func(ctx context.Context, timeout time.Duration, name string, args ...string) error` | `stdioHandshake` — what `ProbeStdio` calls |
| `writeStdioInitializeRequest` | `func(w io.Writer, s string) (int, error)` | `io.WriteString` |
| `engramHTTPClient` | `*http.Client` | timeout 5 minutes |
| `engramGitHubBaseURL` | `string` | `"https://github.com"` |
| `engramInstallDirFn` | `func(goos string) string` | `engramInstallDir` |
| `engramChecksumURLFn` | `func(baseURL, version string) string` | `<base>/Gentleman-Programming/engram/releases/download/v<version>/checksums.txt` |
| `engramGoInstallFn` | `func(pkg string) (string, error)` | `engramGoInstallFromMain` |
| `engramGoInstallCmdFn` | `func(pkg string) error` | runs `go install <pkg>` (4.7) |
| `engramGoEnvFn` | `func(keys ...string) (map[string]string, error)` | runs `go env <keys…>`, one output line per key |

Functions:

| Function | Contract |
|---|---|
| `protocolAssetContent() string` | the embedded `engram/protocol.md` |
| `extractProtocolSection(content, name string) string` | body of `<!-- section:NAME -->` … `<!-- /section:NAME -->` |
| `protocolFull() string`, `protocolSlim() string` | sections `full` and `slim` of the asset |
| `protocolFor(agent model.AgentID, opts InjectOptions) string` | slim when `IsVerifiedSlimAdapter(agent, opts.Version)`, else full |
| `engramVersionMeetsFloor(version string) bool` | 4.3 |
| `deliverClaudeEngramRule(homeDir, protocol string) (bool, []string, error)` | 4.2 step 2; returns changed flag and `[rule path]` |
| `preferredStableEngramCommand() string` | 4.2, command choice without an existing entry |
| `stdioProbeDeadline(configured time.Duration) time.Duration` | same as the exported one |
| `stdioHandshake(ctx context.Context, timeout time.Duration, name string, args ...string) error` | 4.5 |
| `stdioCommandFromServer(server map[string]any) (StdioCommand, error)` | 4.6 |
| `canonicalEngramGoInstallPackage(pkg string) string` | a package path that starts, case-insensitively, with `github.com/gentleman-programming/engram/cmd/engram` gets that prefix replaced by the canonical casing `github.com/Gentleman-Programming/engram/cmd/engram` (suffix such as `@main` kept); anything else unchanged |
| `engramGoInstallFromMain(pkg string) (string, error)` | 4.7, beta |
| `fetchLatestEngramVersionWithAssets(token string) (string, int, error)` | 4.7, release scan; returns version without `v`, last HTTP status, error |
| `normalizeArch(goarch string) string` | `386` → `amd64`, `arm` → `arm64`, others unchanged |
| `engramArchiveName(version, goos, goarch string) string` | `engram_<version>_<goos>_<normalized arch>.tar.gz` |
| `engramAssetURL(baseURL, version, goos, goarch string) string` | `<base>/Gentleman-Programming/engram/releases/download/v<version>/<archive name>` |
| `engramDownloadToFile(ctx context.Context, url string, outPath string) (hexDigest string, err error)` | GET to a file; returns the lower-case hex SHA-256 of what is on disk |
| `engramExpectedChecksumFor(content, filename string) (string, error)` | the first field of the line whose two whitespace-separated fields end with exactly `filename`; none → `"<filename>" not listed in checksums.txt` |
| `engramInstallDir(goos string) string` | `/usr/local/bin` when it is a writable directory, else `<home>/.local/bin`; the argument is ignored |
| `writeExecutable(r io.Reader, outPath string) error` | creates the parent directory (`create parent dir: <cause>`), writes atomically with mode `0755` (`write <path>: <cause>`) |
| `downloadAndExtractTarGz(url, binaryName, outPath string) error` | unused by production code, listed in `.deadcode-baseline.txt`; GET and extract in one stream, errors `download <url>: HTTP <n>` |

### Names already declared by test files (do not reuse in non-test code)

Internal test package `engram`: `TestMain` (acts as a fake `go` when
`LSH_FAKE_GO` is set; does not isolate the environment), `sha256Hex`,
`makeChecksumsTxt`, `makeServerWithFakeTarGz`, `buildFakeTarGz`,
`useTestClient`, `failingReader`, `quietLogger`, `assertDirIsEmpty`,
`assertOnlyEntry`, `assertTestProcessExited`, `setStdioHelperProcess`,
`waitForHelperPID`, `waitForHelperPIDWithTimeout`,
`waitForHelperPIDWithReadFile`, `terminateTestProcess`, `readTestdata`,
`normalizeForSemanticMatch`, `deliveryGuaranteeInvariant`,
`deliveryGuaranteeInvariants`, `fullFailureContract`,
`missingDeliveryGuaranteeInvariants`, `fullStartupResolutionContract`,
`slimStartupResolutionContract`, `missingStartupResolution`, `assertInOrder`,
`injectedPrompt`, `containsPath`, `writeTestFile`,
`assumeEngramCommandsResolveForTest`, `claudeAdapter`,
`assertArgsHaveToolsAgent`, `writeClaudeEngramPluginEnabled`,
`mockEngramLookPath`, `writeFile`, `readJSONFile`, `nestedValue`,
`assertNestedString`, `assertNestedStrings`, `assertNestedMissing`,
`unmarshalObjectForTest`, `objectAtForTest`, `aboveFloorVersion`,
`withFakeProtocolProbe`, every `Test…` name, and — from the contract tests —
names starting with `contract` or `TestContract`.

## 3. Embedded asset

`internal/assets/engram/protocol.md` holds two sections:

```
<!-- section:full -->
…full protocol…
<!-- /section:full -->

<!-- section:slim -->
…slim protocol…
<!-- /section:slim -->
```

The wording belongs to the prompt rewrite. Structural requirements: both
sections exist, are non-empty and differ, and the slim one is the shorter.
Existing tests additionally check for particular phrases (delivery guarantees,
start-up project resolution); those tests travel with the asset, not with
this package.

## 4. Behavior

### 4.1 Caller binary

- `CallerBinary()`: reads `LSH_ENGRAM_BIN`. Unset, empty or relative →
  `("", false)`. Absolute → `(filepath.Clean(value), true)`. The file is not
  inspected.
- `ValidateCallerBinary()`: unset/empty → `nil`. Otherwise, with `<v>` the raw
  value:

  | Condition | Error |
  |---|---|
  | relative | `LSH_ENGRAM_BIN must be an absolute path, got "<v>"` |
  | does not exist | `LSH_ENGRAM_BIN=<v>: file is missing` |
  | other stat failure | `LSH_ENGRAM_BIN=<v>: <cause>` (wrapped) |
  | not a regular file (a directory) | `LSH_ENGRAM_BIN=<v>: not a regular file` |
  | no execute bit at all | `LSH_ENGRAM_BIN=<v>: file is not executable` |

  Symlinks are followed.

### 4.2 Injection

`Inject(home, adapter)` = `InjectWithOptions(home, adapter, InjectOptions{})`.
`InjectWithOptions` works at **user scope** (configuration and prompt under
`home`); `InjectWorkspaceWithOptions(workspace, …)` works at **workspace
scope** (both under the workspace directory).

An adapter that does not support MCP → zero result, nothing written.

**Server command.** The value written as the server's `command`:

1. the command already recorded for the server (a string, or the first
   element of a string array), whatever it is — including a command that is
   not Engram, and in preference to `LSH_ENGRAM_BIN`;
   exception: a recorded path that contains `/Cellar/engram/` and whose base
   name is `engram` (a versioned Homebrew path that breaks on upgrade) is
   replaced by rule 2–4;
2. else the caller binary (4.1) when set;
3. else the result of `EngramLookPath("engram")` when it is exactly
   `/opt/homebrew/bin/engram` or `/usr/local/bin/engram`;
4. else the bare name `engram`.

The arguments are always `["mcp", "--tools=agent"]`.

**User scope, Claude Code**, in this order:

1. *Registry.* Skipped entirely when the Engram plugin is enabled —
   `<home>/.claude/settings.json` is strict JSON with
   `enabledPlugins["engram@engram"] == true`. Otherwise merge
   `{"mcpServers":{"engram":{"command":<cmd>,"args":["mcp","--tools=agent"]}}}`
   into `<home>/.claude.json` with `claude.MergeUserConfig` (file created with
   mode `0600`; other top-level members, other servers and other members of
   the `engram` entry are kept; `args` is replaced). Errors are those of
   `MergeUserConfig`, e.g. `refusing to modify "<path>": …` for a document
   that is not a JSON object — the file is left unchanged and nothing else is
   written.
2. *Rule.* When Engram is configured (`ClaudeEngramConfigured(home)`), write
   `<home>/.claude/rules/lsh-engram.md` with the protocol text (slim or full,
   4.3) through `claude.WriteRule` (content plus one newline, mode `0644` on
   creation). When it is not configured, remove the rule instead.
3. *Prompt.* Remove the `<!-- lsh:engram-protocol -->` block from
   `<home>/.claude/CLAUDE.md` if present (`claude.RemovePromptSections`). The
   file is never created. Read failure → `read file "<path>": <cause>`.

`Files` lists, in order: the registry path (omitted when the plugin is
enabled), the rule path, and the prompt path only when a block was stripped.
`Changed` is true when any step changed a file. A second identical call
reports `Changed == false`.

There is no rollback: a failure in step 2 or 3 leaves step 1 applied.

**Workspace scope, and any other adapter**:

1. *Server file* at `adapter.MCPConfigPath(dir, "engram")` — for Claude
   `<dir>/.claude/mcp/engram.json`:

   ```json
   {
     "args": [
       "mcp",
       "--tools=agent"
     ],
     "command": "engram"
   }
   ```

   (two-space indent, keys sorted, trailing newline; mode `0644` on creation,
   an existing file keeps its mode.) An existing file whose command is an
   Engram command (base name `engram`) keeps that command and loses every
   other member; a file with a foreign command or malformed content is
   replaced with the default.
2. *Prompt block*: for an adapter with a system prompt, the protocol text is
   written into the prompt file as the block
   `<!-- lsh:engram-protocol -->` … `<!-- /lsh:engram-protocol -->`
   (`filemerge.InjectMarkdownSection`), creating the file if needed.

`ClaudeEngramConfigured(home)`: true when the plugin is enabled (above), or
`<home>/.claude.json` is strict JSON with a member `mcpServers.engram` of any
value. A missing, unreadable or non-JSON file → false.

`SetLookPathForTest(t, result, errMsg)` replaces `EngramLookPath` for the
test with a function returning `(result, nil)`, or `("", errors.New(errMsg))`
when `errMsg` is not empty, and restores it in `t.Cleanup`.

### 4.3 Protocol selection

`IsVerifiedSlimAdapter(agent, version)`: true only for `claude-code` with a
version at or above `1.4.0`. A version is accepted when, after trimming, it
matches `^(?:engram\s+)?v?(\d+)\.(\d+)\.(\d+)$`; anything else (empty, `dev`,
`1.4`, `1.4.0-beta`, `engram version 1.4.0`) is below the floor.

| Version | Result |
|---|---|
| `1.4.0`, `v1.4.0`, `engram 1.4.0`, `engram v2.0.0`, `1.10.0` | true |
| `1.3.9`, `0.99.99`, ``, `dev`, `1.4`, `1.4.0-rc1` | false |

### 4.4 Setup and verification helpers

- `ParseSetupMode`: trimmed, case-insensitive `off` → `SetupModeOff`;
  everything else (empty, `supported`, unknown words) → `SetupModeSupported`.
- `ParseSetupStrict`: true for trimmed, case-insensitive `1`, `true`, `yes`,
  `on`; false otherwise.
- `SetupAgentSlug`: `claude-code` → `("claude-code", true)`; others
  `("", false)`.
- `ShouldAttemptSetup(mode, agent)`: true only for a known agent and
  `SetupModeSupported`; an unknown mode value → false.
- `ProbeProtocolFlagCommand(ctx, command)`: calls `runProtocolProbeCommand`
  with a context limited to 5 seconds and returns its output as a string,
  untrimmed; failure → `probe engram setup --help: <cause>` (wrapped).
  `ProbeProtocolFlag(ctx)` uses the command `engram`.
- `VerifyInstalled()`: with a caller binary set, the result of
  `ValidateCallerBinary()`; otherwise `lookPath("engram")`, failure →
  `engram binary not found in PATH: <cause>` (wrapped).
- `VerifyVersionCommand(command)`: calls `runVersionCommand` with a 5-second
  context; failure → `engram version command failed: <cause>` (wrapped);
  output that trims to empty → `engram version returned empty output`;
  otherwise the trimmed output. `VerifyVersion()` uses the caller binary when
  set, else `engram`.
- `SetVersionForTest(t, version)` replaces `runVersionCommand` with one
  returning `version` and restores it in cleanup;
  `CountVersionCallsForTest` does the same and returns a pointer to the
  number of calls.

### 4.5 Stdio probe

`StdioProbeDeadline(d)`: `d` when positive, else `stdioProbeTimeout` (15 s).

`ProbeStdio(ctx, timeout, command, args...)` calls
`stdioHandshakeFn(ctx, timeout, command, args...)`. When that fails with an
error matching `exec.ErrNotFound` and the command is the bare name `engram`
(trimmed; no path separator), the result is `ErrNotInstalled`; every other
result is passed through.

Handshake:

1. Deadline = `StdioProbeDeadline(timeout)`, applied on top of `ctx`.
2. Start `name args…` through `execCommand`, in its own process group so the
   whole tree can be killed, with pipes on stdin and stdout.
   Failures: `open engram mcp stdin: …`, `open engram mcp stdout: …`,
   `start <name>: <cause>` (wrapped).
3. Write exactly one line to stdin through `writeStdioInitializeRequest`, then
   close stdin:

   ```
   {"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"lsh-doctor","version":"0"}}}
   ```

   Failures: `write engram mcp initialize request: …`,
   `close engram mcp stdin: …`.
4. Read stdout line by line. The first frame must be a JSON-RPC response,
   checked in this order (first failure wins):

   | Check | Error |
   |---|---|
   | frame is blank | `invalid MCP stdout: empty frame` |
   | not a JSON object | `invalid MCP stdout: malformed JSON-RPC frame: <cause>` |
   | `jsonrpc` is not `"2.0"` | `invalid MCP stdout: jsonrpc must be "2.0"` |
   | `id` is not the number `1` | `invalid MCP stdout: unexpected response id` |
   | a `method` member is present | `invalid MCP stdout: initialize response must not include method` |
   | `error` is `null` | `invalid MCP stdout: error must be absent or a JSON-RPC error object` |
   | `error` is present | `engram mcp initialize returned error: <raw error JSON>` |
   | `result` absent | `engram mcp initialize returned invalid result: result is required` |
   | `result` not an object | `… invalid result: result must be an object` |
   | `protocolVersion` not a non-blank string | `… invalid result: protocolVersion must be a non-empty string` |
   | `capabilities` not an object | `… invalid result: capabilities must be an object` |
   | `serverInfo` absent | `… invalid result: serverInfo is required` |
   | `serverInfo` not an object | `… invalid result: serverInfo must be an object` |
   | `serverInfo.name` or `.version` not a non-blank string | `… invalid result: serverInfo.name and serverInfo.version must be non-empty strings` |
5. After a valid response the process must not write a further frame: one →
   `engram mcp wrote an unexpected stdout frame after initialize response`.
   Stdout closing without any response →
   `engram mcp exited without answering initialize`. Read failure →
   `read engram mcp output: …`.
6. On success the process tree is killed and reaped; termination caused by
   that kill is not an error. Other wait failures →
   `wait for engram mcp process: …`.
7. When the deadline passes or `ctx` is cancelled, the tree is killed and the
   context's cause is returned (`context.DeadlineExceeded`, `context.Canceled`).

No child process survives the call in any outcome.

### 4.6 Persisted commands

`ReadPersistedStdioCommands(home, installedAgentIDs)`:

- For each ID that is a known agent with MCP support (others are skipped), read the file
  where that agent persists the server — for Claude Code only
  `<home>/.claude.json`. A missing file contributes nothing.
- The server object is `mcpServers.engram` (or the adapter's equivalent key);
  a document with a top-level `command` member is itself taken as the server.
- From the server object:

  | Input | Result / error detail |
  |---|---|
  | `command` absent | `command is required` |
  | `command` a non-empty string | `Command`; `Args` from `args` |
  | `command` an empty/blank string | `command must be a non-empty string` |
  | `command` an array of strings | first element is `Command`, the rest `Args` |
  | `command` an array **and** `args` present | `command array must not also define args` |
  | `command` any other type, or an empty/mixed array | `command must be a non-empty string or string array` |
  | `args` not an array of strings | `args: must be a string array` |
  | `timeout` a positive number | that many seconds |
  | `timeout` a string | a Go duration (`"2s"`); invalid or non-positive → 0 |

  `Source` is the file path.
- Errors: `read persisted engram MCP configuration "<path>": <cause>` and
  `parse persisted engram MCP configuration "<path>": <detail>` (also for
  malformed JSON).
- Results are de-duplicated by source path and by command-plus-arguments, in
  input order. With nothing found the result is an empty, non-nil slice.

### 4.7 Download

`DownloadLatestBinary(profile, isBeta)` returns the path of the installed
binary.

**Beta** (`isBeta`): `engramGoInstallFn("github.com/Gentleman-Programming/engram/cmd/engram@main")`
and return its result. The default implementation canonicalizes the package
path, runs `go install <pkg>` with the caller's environment plus `GONOSUMDB`,
`GOPRIVATE` and `GONOPROXY` each extended (comma-joined, no duplicate) with
`github.com/Gentleman-Programming/engram` (failure →
`go install <pkg>: <cause> (output: <trimmed combined output>)`), then asks
`go env GOBIN GOPATH` (failure → `resolve go install bin dir: <cause>`) and
returns `<GOBIN>/engram`, else `<GOPATH>/bin/engram`, else
`<home>/go/bin/engram`. No network request is made by the package itself.

**Stable:**

1. *Version.* API base: `https://api.github.com`, or `engramGitHubBaseURL`
   itself when that contains `127.0.0.1` or `localhost`. GET
   `<api>/repos/Gentleman-Programming/engram/releases/latest` with header
   `Accept: application/vnd.github+json` and, when `GITHUB_TOKEN` (else
   `GH_TOKEN`) is set, `Authorization: Bearer <token>`. A `401`/`403` answer
   to a request that carried a token is retried once without it. The token is
   never sent to download URLs.
   - Non-200 → `fetch latest engram version: GitHub API returned HTTP <n>`.
   - Body not JSON → `fetch latest engram version: decode release JSON: <cause>`.
   - The tag is used (without its `v`) when it matches
     `^v[0-9]+\.[0-9]+\.[0-9]+$` and — if the answer has an `assets` member —
     one asset's name starts with `engram_`.
   - Otherwise scan `<api>/repos/Gentleman-Programming/engram/releases?per_page=20&page=<n>`,
     pages 1 to 5, stopping at the first empty page, and take the first
     release that is not a draft, not a prerelease, has such an asset and a
     tag of that form. Non-200 →
     `fetch latest engram version: GitHub releases API returned HTTP <n>`;
     none found →
     `fetch latest engram version: no engram release with downloadable binary assets found`.
2. *Install directory* = `engramInstallDirFn(profile.OS)`, created with mode
   `0755` (failure → `create engram install dir "<dir>": <cause>`).
3. *Archive.* Download
   `<base>/Gentleman-Programming/engram/releases/download/v<version>/engram_<version>_<profile.OS>_<normalized GOARCH of the running binary>.tar.gz`
   into a fresh temporary directory (removed afterwards; failure to create it
   → `create temp dir: <cause>`). Non-200 →
   `download engram archive: download <url>: HTTP <n>`.
4. *Checksum* — mandatory. GET `engramChecksumURLFn(base, version)`.
   - unavailable →
     `checksum verification failed: checksums.txt unavailable: checksums.txt: HTTP <n>`;
   - archive not listed →
     `checksum verification failed: "<archive name>" not listed in checksums.txt`;
   - digest differs (exact string comparison with the lower-case hex digest) →

     ```
     checksum mismatch for <archive name>:
       expected: <listed>
       got:      <computed>
     ```

   The digest is computed from the bytes read back from disk.
5. *Extract.* Open the archive (`open archive: <cause>`), read it as gzip+tar,
   take the first regular entry whose base name is `engram`, and write it to
   `<install dir>/engram` with mode `0755` by atomic replace. Errors:
   `extract engram tar.gz: open gzip: <cause>`,
   `extract engram tar.gz: read tar: <cause>`,
   `extract engram tar.gz: binary "engram" not found in archive`.
6. Return `<install dir>/engram`.

Any failure before step 5 completes leaves an already installed binary
byte-for-byte unchanged and no temporary files in the install directory.

## 5. Tests and file placement

Existing internal tests: the `*_test.go` files of the package (download,
health probe, injection, protocol, setup, verification, caller binary) and
`testdata/`.

Added: `engram_contract_test.go` (**internal** package `engram`, 41 tests
plus `TestContractHelperProcess`, a fake MCP server the tests re-execute; it
does nothing unless `LSH_CONTRACT_ENGRAM_HELPER` is set). It is internal
because the network, the process launcher and the install directory can only
be redirected through the unexported variables of section 2.

`.deadcode-baseline.txt` lists `downloadAndExtractTarGz`, `Inject`,
`SetLookPathForTest`, `SetVersionForTest` and `CountVersionCallsForTest` for
this package: keep each in its current file or update the baseline with the
ratchet script.

### Not pinned by a test

- The default bodies of `engramGoInstallCmdFn` and `engramGoEnvFn` (they run
  the real `go`), and the default `engramInstallDir` (`/usr/local/bin`).
- Requests to the real `api.github.com` / `github.com`; the token retry is
  pinned only against a local server.
- The 5-second and 5-minute timeouts, and the default probe bodies that start
  a real `engram`.
- Write-failure branches (`write engram mcp initialize request`,
  `close engram mcp stdin`, `create temp dir`, `create engram install dir`,
  `create parent dir`).
- Non-Claude adapters (none registered) beyond what the workspace-scope path
  shares with them.

## 6. Defects and oddities (pinned as-is)

1. **An existing server command always wins**, even when it is not an Engram
   binary and even over `LSH_ENGRAM_BIN`; only the versioned Homebrew path is
   corrected.
2. **No rollback in user-scope injection**: a later failure leaves the
   registry entry written.
3. **`Files` omits the prompt file unless a block was stripped**, and omits
   the registry when the plugin is enabled.
4. **Workspace scope still writes the protocol into the prompt file** as a
   marker block, while user scope uses a rule file and removes that block.
5. **The workspace server file drops every member other than `command` and
   `args`** on rewrite.
6. **Plugin and registry detection is strict JSON**: a commented
   `settings.json` or `~/.claude.json` reads as "not enabled / not
   configured", and then the rule file is removed.
7. **`ClaudeEngramConfigured` accepts any value** for `mcpServers.engram`
   (`null`, a string).
8. **A top-level `command` member makes the whole document the server
   entry** in `ReadPersistedStdioCommands`.
9. **Invalid `timeout` values are silently treated as 0** (default deadline).
10. **`ParseSetupMode` maps unknown words to `supported`.**
11. **`engramInstallDir` ignores its argument**, and the archive architecture
    comes from the running binary, not from the profile.
12. **A version with any suffix (`1.4.0-rc1`) is below the slim floor.**
13. **The beta module path is the upstream one**
    (`github.com/Gentleman-Programming/engram`), as are the release URLs.
14. **Test hooks (`SetLookPathForTest`, `SetVersionForTest`,
    `CountVersionCallsForTest`) are exported from non-test code.**
