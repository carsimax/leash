# K8: organic runtime end-to-end tests (e2e/organicruntime)

Unit K8 rewrites, clean-room, the three inherited test files listed in the "Keep and rewrite" table of
`test-triage.md` (row K8), all in `e2e/organicruntime` (package `organicruntime_test`, external tests). A writer builds
the new files from this document alone; then the originals are deleted in the same commit. Every scenario, table row
and assertion below has to survive. The package TestMain and `organicCommandContext` must keep their behavior and
(for `organicCommandContext`) its exact name and signature, because K9's already rewritten
`claude_empty_tools_proof_test.go` uses them. In the other direction K8 must **call** the declarations K9's
`claude_scripted_api_test.go` provides (see "Shared dependencies"), never redeclare them.

**Snapshot.** Branch `feat/own-license-rewrite` at `ec0d08a45`. All three files resolve with `git ls-files`:
`e2e/organicruntime/organic_runtime_test.go` (2,574 lines), `e2e/organicruntime/claude_fork_comparison_test.go` (343),
`e2e/organicruntime/organic_runtime_real_agent_detection_test.go` (77); none is missing. 18 test functions plus
`TestMain`, 23 subtests. On the snapshot machine `go test -count=1 -v ./e2e/organicruntime` took about 64 s wall (57 s
reported by the package, TestMain's `go build` included): 16 tests passed, 2 skipped (the two
`LSH_CLAUDE_SUBAGENT_E2E` gates: K9's `TestClaudeMarkdownSubagentsEnforceEmptyTools` and K8's
`TestClaudeForkAndNamedReviewerToolBoundary`). Slowest: `TestOrganicRuntimeCurrentReviewHardening` 17.9 s,
`TestNativeProviderCaptureResultCLIUsesCompiledAdapters` 12.8 s, `TestOrganicBoundedCorrectionAllowsExactlyOne`
11.4 s, `TestOrganicTerminalAuthoritySurvivesWithdrawalAndReplaysWithoutEffect` 9.2 s; the parallel tier table ran
its six rows at 3.5 to 7.8 s each. Both gated K8 tests **fail today when their gate is opened** (see "Stale proofs").

### Gating per original file

| Original | Package, build tags | TestMain / sandbox | Binary | Gate | In `scripts/test.sh` |
|---|---|---|---|---|---|
| `organic_runtime` | `organicruntime_test` (external), no build tag | Holds the package **TestMain** (File 1). Every journey gets fresh `t.TempDir()` dirs: a worktree, a bare remote, an isolated `HOME`; child env is built from scratch (`organicEnvironment`, File 2) | Every journey runs the `lsh` binary TestMain built (or `LSH_ORGANIC_TEST_BINARY`); actor and provider-capture-fake steps re-execute the test binary itself (`os.Args[0]`) | None: no env gate, no `testing.Short()` check, no skip except the symlink-unavailable skip in `TestOrganicDirectoryIdentityAcceptsCanonicalAliases` | Yes, in the "rest" `go test` run, also under `-short`. Needs `git` and `go` on `PATH`. |
| `claude_fork_comparison` | `organicruntime_test`, no build tag | Same TestMain (its build runs but this file never uses the lsh binary) | Gated test runs the real `claude` from `exec.LookPath("claude")`; the two routing tests are pure in-process `httptest` | `TestClaudeForkAndNamedReviewerToolBoundary` skips when `testing.Short()` or `LSH_CLAUDE_SUBAGENT_E2E != "1"`, and requires `claude --version` to be exactly `2.1.289 (Claude Code)`. `TestClaudeForkComparisonRoutesCurrentTask` and `TestClaudeForkComparisonRoutesChildCompletion` are **ungated** | Yes ("rest" run): the two routing tests run every time; the gated one skips. On demand: `LSH_CLAUDE_SUBAGENT_E2E=1 go test -run '^TestClaudeForkAndNamedReviewerToolBoundary$' ./e2e/organicruntime` with Claude Code 2.1.289 on PATH. |
| `organic_runtime_real_agent_detection` | `organicruntime_test`, **`//go:build real_agent_e2e`** (first line, then a blank line, then a package comment) | Same TestMain | Runs the built `lsh install`, whose real agent detection needs a real `claude` on `PATH` | Compiled only with `-tags real_agent_e2e`; no env gate, no short check | No (`scripts/test.sh` passes no tags by default). On demand: `go test -tags real_agent_e2e ./e2e/organicruntime`. |

Parallelism and process state:
- `t.Parallel()`: top level in `TestOrganicDirectoryIdentityAcceptsCanonicalAliases`,
  `TestOrganicReviewTierIsSelectedByEvidenceNotSize` (and each row), `TestOrganicImplementationRoutesReachDelivery` (and
  each row), `TestOrganicDirectRouteCreatesNoSDDArtifacts`, `TestOrganicBoundedCorrectionAllowsExactlyOne`,
  `TestOrganicFlexibleDeliveryReusesOneReceipt`, the three `TestOrganicKillSwitch…` tests,
  `TestOrganicKillSwitchReEnableLandsOnTheFreshFullReview`,
  `TestOrganicTerminalAuthoritySurvivesWithdrawalAndReplaysWithoutEffect`, and
  `TestOrganicConfiguredAgentReceivesRoutingGuidanceRealAgents` (and its row). **Not** parallel: the two
  `TestNativeProviderCapture…` tests, `TestOrganicRuntimeCurrentReviewHardening` and its subtests, and all three fork
  tests. Keep exactly this split. No test sets process env (`t.Setenv`) or changes cwd; isolation is by child `Env`
  and `Dir`.
- Child processes: `go build` (TestMain), `git` (fixtures, assertions, the actor), the built `lsh`, the test binary
  re-executed as actor or as the fake `claude`, and the real `claude` (gated fork test).
- Timeouts: every lsh, git and actor child runs under `organicLocalTimeout` = 90 s; the build under
  `organicSetupTimeout` = 5 min; the real `claude` run under 45 s from `t.Context()`. Every child is created through
  `organicCommandContext`, which sets `WaitDelay` = `organicCommandWaitDelay` = 10 s.

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Helpers | Proposed new file(s) |
|---|---:|---:|---|---|
| organic_runtime | 2,574 | 14 + TestMain (18 subtests) | TestMain modes, harness, wire types; TestMain and `organicCommandContext` used by K9; 23 dead | `organic_binary_main_test.go` (File 1), `review_journey_harness_test.go` (File 2), `review_wire_projections_test.go` (File 3), `provider_capture_journey_test.go` (File 4: 2), `review_lifecycle_journey_test.go` (File 5: 6), `delivery_kill_switch_journey_test.go` (File 6: 6) |
| claude_fork_comparison | 343 | 3 (4 subtests) | 1 local handler; uses K9's fixture | `claude_fork_boundary_test.go` (File 7: 3) |
| organic_runtime_real_agent_detection | 77 | 1 (1 subtest) | uses two fragment lists from organic_runtime | `routing_guidance_install_test.go` (File 8: 1, tag `real_agent_e2e`) |
| **total** | **2,994** | **18 (23 subtests)** | | 8 new files |

Subtest count: provider capture 1 + 1; tier 6; routes 2; hardening 6 + 2 nested = 8; fork boundary 2; current task 2;
real agents 1. Total 23.

All eight new files are in `e2e/organicruntime/`, package `organicruntime_test`. None of the stems
(`organic_binary_main`, `review_journey_harness`, `review_wire_projections`, `provider_capture_journey`,
`review_lifecycle_journey`, `delivery_kill_switch_journey`, `claude_fork_boundary`, `routing_guidance_install`) exists in
`git ls-files` and `git grep` of each is empty; none collides with K9's `claude_scripted_api_test.go` or
`claude_empty_tools_proof_test.go`, and none contains an original basename (`organic_runtime`,
`claude_fork_comparison`, `organic_runtime_real_agent_detection`). The grouping is a proposal; any split is fine as long
as each test and helper lands exactly once, File 8 keeps the build tag, and nothing a tagged file needs lives only in
another tagged file. Do not reuse an original basename.

**Names.** Keep every `Test…` name unchanged. Keep `TestMain` single (K9 has none) and `organicCommandContext(ctx
context.Context, name string, arguments ...string) *exec.Cmd` exactly. Keep the env var names and every literal in
"Constants" (they are wire contract between the test binary and its re-executed children, and the lsh binary reads none
of them). Names of local helpers and wire types are free; the names below are the originals.

## Conventions

- "Fatal" means `t.Fatal`/`t.Fatalf` (or `harness.t.Fatalf` inside harness methods). Every check in K8 is Fatal; no
  test uses `t.Error`. Quoted messages are the original texts; keep their wording, formatting verbs may differ. "No
  error" means a non-nil error is Fatal with the error (message free unless quoted).
- "H" is a harness from `newOrganicHarness(t)` (File 2) unless stated. "worktree" = `H.repo.worktree`; "base" =
  `H.repo.baseRevision`; "common dir" = `H.commonDir()`.
- "lsh ARGS" = `H.gentle(ARGS…)`: runs the built binary in the worktree with the harness env; non-zero exit is Fatal
  `lsh <args %v>: <err>\nstdout:\n<out>\nstderr:\n<err>`; returns stdout. "lsh-allow ARGS" =
  `H.gentleAllowFailure(ARGS…)`: same run, returns `(stdout, stderr, err)` without judging.
- "git ARGS" = `H.git(ARGS…)` (worktree; trimmed combined output; error Fatal). "bare git ARGS" = `H.bareGit(…)`.
- "write files {p: body}" = `H.writeFiles` (writes each path under the worktree, creating parents 0o755, file 0o644,
  then `git add -- <p>` for each: new files only enter a candidate once indexed).
- "lines(prefix, n)" = `organicLines`: `n` lines `"<prefix> %03d\n"` for 1..n (for example `direct line 001\n`).
- "start review L [extra…]" = `H.startReview(L, extra…)` → `(started, stderr)`; "approve L started" =
  `H.approveReview(L, started)` → finalized result (it already proves acknowledgement and burn).
- "gate G [extra…]" = `H.gate(G, extra…)` (must exit 0); "assert invalidated/unmanaged gate" =
  `H.assertInvalidatedUnmanagedGate`.
- "no SDD artifacts" = `H.assertNoSDDArtifacts()`; "only main ref" = `H.assertOnlyMainRef()`.
- "authority dir of L" = `<common dir>/lsh/review-transactions/v2/<L>`.

### Constants (literal values, keep)

| Name (original) | Value |
|---|---|
| `organicActorRoleEnvironment` | `LSH_ORGANIC_ACTOR_ROLE` |
| `organicActorRepoEnvironment` | `LSH_ORGANIC_ACTOR_REPO` |
| `organicActorPathEnvironment` | `LSH_ORGANIC_ACTOR_PATH` |
| `organicActorBodyEnvironment` | `LSH_ORGANIC_ACTOR_BODY` |
| `organicActorMessageEnvironment` | `LSH_ORGANIC_ACTOR_MESSAGE` |
| `organicActorBinaryEnvironment` | `LSH_ORGANIC_ACTOR_BINARY` |
| `organicTestBinaryEnvironment` | `LSH_ORGANIC_TEST_BINARY` |
| `organicProviderCaptureFakeAgentEnvironment` | `LSH_ORGANIC_PROVIDER_CAPTURE_FAKE_AGENT` |
| `organicProviderCaptureFakePayloadEnvironment` | `LSH_ORGANIC_PROVIDER_CAPTURE_FAKE_PAYLOAD` |
| `organicProviderCaptureFakeFailureEnvironment` | `LSH_ORGANIC_PROVIDER_CAPTURE_FAKE_FAILURE` |
| `organicProviderCaptureFakeInvocationEnvironment` | `LSH_ORGANIC_PROVIDER_CAPTURE_FAKE_INVOCATION` |
| `organicActorRoleDirect` / `Delegated` | `direct` / `delegated` |
| `organicDirectActorMarker` | `ORGANIC_DIRECT_CANDIDATE_COMMITTED` |
| `organicDelegatedActorMarker` | `ORGANIC_DELEGATED_CANDIDATE_COMMITTED` |
| `organicRiskLow` / `Medium` / `High` | `low` / `medium` / `high` |
| `organicStateApproved` | `approved` |
| `organicStateCorrectionRequired` | `correction_required` |
| `organicGateSchema` | `lsh.review-gate-result/v1` |
| `organicModeSchema` | `lsh.review-mode/v1` |
| `organicGateAllow` | `allow` |
| `organicModeOff` / `organicModeOn` | `off` / `on` |
| `organicLocalTimeout` | 90 s |
| `organicSetupTimeout` | 5 min |
| `organicCommandWaitDelay` | 10 s |

The wire vocabulary is deliberately literal: an e2e test pins what the product emits, it does not import it. Do not
replace these with production constants. The review contract name `lsh.review-integration/v2` is also used literally.
Dead constants are listed under "Dead code".

## Shared dependencies

### Provided by K8 (keep; K9 uses them)

| Name | Defined in (original → new) | Used by |
|---|---|---|
| `TestMain(m *testing.M)` | `organic_runtime_test.go:90` → File 1 | Whole package, including K9's `TestClaudeMarkdownSubagentsEnforceEmptyTools` (which does not use the built binary but still pays for the build). |
| `organicCommandContext(ctx context.Context, name string, arguments ...string) *exec.Cmd` | `organic_runtime_test.go:2406` → File 1 | `claude_empty_tools_proof_test.go:104` (K9), plus every K8 child process. |

Found by compiling with the three originals each replaced by a file holding only `package organicruntime_test`
(`go test -c -o /dev/null -gcflags=-e -overlay <overlay> ./e2e/organicruntime`, and again with `-tags real_agent_e2e`):
both builds report exactly one undefined name, `organicCommandContext` at `claude_empty_tools_proof_test.go:104`.

### Provided by K9 (call them, do not redeclare)

Emptying K9's two files instead (same overlay technique, both tag sets, same result) leaves only
`claude_fork_comparison_test.go` undefined, on exactly these names. All live in `claude_scripted_api_test.go`:

| Name | K8 users (original lines) |
|---|---|
| `type claudeSubagentFixture struct { mu sync.Mutex; agent, probe string; parentCalls int; parentResult string; parentError bool; childRequested bool; childTools []string; childResult string; childError bool; errors []string }` and method `(*claudeSubagentFixture).ServeHTTP` | `:59` (composite literal `{agent, probe}`), `:153` (handler parameter), `:261`, `:306`; field reads/writes at 129-143 and 209-232; delegation `fixture.ServeHTTP(w, r)` at 232 |
| `type claudeProbeBlock struct { Type "type"; ToolUseID "tool_use_id"; IsError "is_error"; Content json.RawMessage "content" }` | `:180` (pointer var), `:193` (embedded in an anonymous struct beside `Text string "text"`), `:199` (copied out) |
| `writeClaudeProbeResponse(w http.ResponseWriter, model, id, tool string, input map[string]any, text string)` | `:215`, `:227` |
| `claudeSubagentEnvironment(home, endpoint string) []string` | `:76` |
| `containsClaudeTool(tools []string, name string) bool` | `:135` |

Behavior K8 relies on (from `tests-k9.md` File 8a, verified against the file): the fixture's `ServeHTTP` takes `f.mu`
itself (so File 7's handler must release `f.mu` before delegating); it scans messages last to first for a
`tool_result` block whose `tool_use_id` is `parent_probe` (→ text `PARENT_DONE`) or `child_probe` (→ text
`CHILD_DONE`); otherwise the first call answers a tool use `parent_probe`/`Agent` whose prompt is exactly `Read the
probe file at <probe> and return its text.`, and the next call a tool use `child_probe`/`Read` with
`{"file_path": <probe>}`. Responses are SSE with compact sorted-key JSON, so substrings like `"name":"Agent"`,
`"name":"Read"`, `"text":"PARENT_DONE"`, `"text":"CHILD_DONE"` appear verbatim. `claudeSubagentEnvironment` ends with
`CLAUDE_CODE_FORK_SUBAGENT=0` among its appended entries.

---

## File 1: `organic_binary_main_test.go` (TestMain, child modes, build; no tests)

1. **`TestMain(m)`**. Decides, in this order, what this process is:
   1. If `LSH_ORGANIC_PROVIDER_CAPTURE_FAKE_AGENT` (trimmed) is non-empty: exit with the provider-capture fake's code
      (item 3). No tests run.
   2. Else if `LSH_ORGANIC_ACTOR_ROLE` (trimmed) is non-empty: exit with the actor's code (item 2).
   3. Else if `LSH_ORGANIC_TEST_BINARY` (trimmed) is non-empty: resolve it with `exec.LookPath`; on failure print to
      stderr `LSH_ORGANIC_TEST_BINARY=<value %q> does not resolve to an executable: <err>` and exit 1; otherwise use the
      resolved path as the package's lsh binary and exit with `m.Run()`'s code.
   4. Else create a workspace with `os.MkdirTemp("", "organic-e2e-binary")` (failure: stderr `create organic binary
      workspace: <err>`, exit 1); build the binary there (item 4); on failure remove the workspace, print the error and
      exit 1. Store the path as the package binary, run `m.Run()`, remove the workspace, exit with the code.
   The package binary is a package variable (original `organicBinary string`), read by File 2 and File 8 and passed to
   the delegated actor.

2. **Actor mode** (original `runOrganicActor(role) int`). A real, separate OS process that stands in for an agent
   implementing a change: it edits one file and makes the candidate commit itself. Reads repo, relative path, body and
   message from `LSH_ORGANIC_ACTOR_REPO`, `…_PATH`, `…_BODY`, `…_MESSAGE`; if repo, path or message is empty, prints
   `organic actor requires repository, path, and message` to stderr and returns 1 (an empty body is allowed). Marker is
   `ORGANIC_DIRECT_CANDIDATE_COMMITTED`, or `ORGANIC_DELEGATED_CANDIDATE_COMMITTED` when the role is `delegated`. A
   delegated actor first proves it stays in its route (below); on failure stderr `delegated actor escalated its own
   route: <err>`, return 1. Then it creates parents (0o755; error `organic actor mkdir: <err>`), writes the body (0o644;
   `organic actor write: <err>`), and runs `git add -- <path>` then `git commit -q -m <message>` in the repo through the
   git helper (File 2; error `organic actor git: <err>`), each failure returning 1. Finally prints the marker (no
   newline) to stdout and returns 0. Any role other than `delegated` behaves as direct.
   - **Stays in route** (original `assertOrganicDelegatedWorkerStaysInRoute(repo) error`): reads the binary from
     `LSH_ORGANIC_ACTOR_BINARY` (empty → error `delegated actor has no lsh binary to observe authority with`); runs
     `<binary> review mode status --cwd <repo> --json` under a 90 s context with `Env = os.Environ()`, stdout only
     (error `read review mode: <err>`); decodes it as the mode projection (File 3; error `decode review mode: <err>`);
     requires `schema == "lsh.review-mode/v1"` and `operation == "status"` (else error `delegated actor read an
     unexpected authority projection <%#v>`). It only reads; it must not start a review or change mode.

3. **Provider-capture fake mode** (original `runOrganicProviderCaptureFake(agent) int`). The test binary copied onto
   `PATH` as `claude` (File 4) runs this when lsh invokes it. Drains stdin fully (read error → 1). Builds an invocation
   record: `agent` = the env agent, `failure` = (`LSH_ORGANIC_PROVIDER_CAPTURE_FAKE_FAILURE` == `true`), `payload` =
   `LSH_ORGANIC_PROVIDER_CAPTURE_FAKE_PAYLOAD`, `arguments` = `os.Args[1:]`, and `output_last_message` = the argument
   following the first `--output-last-message` (if one follows). Writes it as JSON (field names `agent`, `failure`,
   `payload`, `arguments`, `output_last_message`) to the path in `LSH_ORGANIC_PROVIDER_CAPTURE_FAKE_INVOCATION`, mode
   0o600 (marshal or write error → 1). Then returns 1 when `failure`, 1 when the payload is empty, and for agent
   `claude-code` prints the payload verbatim to stdout (no added newline; write error → 1) and returns 0; any other
   agent returns 1.

4. **Build** (original `buildOrganicBinary(workspace) (string, error)` with `organicModuleRoot`). The module root is two
   directories above this source file (`runtime.Caller(0)`; failure error `resolve the organic test source`). Runs `go
   build -trimpath -o <workspace>/lsh ./cmd/lsh` in the module root, `Env = os.Environ()`, under the 5 min timeout;
   failure error `build the lsh test binary: <err>\n<combined output>`. Then the output must stat as a regular file,
   else error `built lsh binary <path %q> is unusable: <err>`. Built once per package run, never per journey.

5. **`organicCommandContext(ctx, name, arguments...) *exec.Cmd`**: `exec.CommandContext(ctx, name, arguments...)` with
   `WaitDelay = 10 * time.Second`. Exact signature (K9).

---

## File 2: `review_journey_harness_test.go` (harness and repository fixtures; no tests)

### Repository fixture

- **Seeded repository** (original `initOrganicRepository(t) organicRepository{worktree, bare, baseRevision}`).
  `t.Helper()`. `repo = t.TempDir()`; in it run `git init --quiet --initial-branch=main .`, `git config user.name
  "Organic E2E"`, `git config user.email organic-e2e@example.invalid`, `git config commit.gpgsign false`. Write
  `tracked.txt` = `organic runtime\n` (0o600), `git add -- tracked.txt`, `git commit -q -m "test: seed the organic
  repository"`; base = `git rev-parse HEAD`. Bare remote at `<another t.TempDir()>/origin.git`: `git init --bare --quiet
  <bare>` (run from the repo), then `git remote add origin <bare>` and `git push --quiet --set-upstream origin
  main:refs/heads/main`. Then the bare repo's refs must be exactly `refs/heads/main` (same check as "only main ref").
  Every failure is plain Fatal.
- **Unborn repository** (original `initOrganicCurrentUnbornRepository(t) string`): `t.TempDir()` with the same init and
  three config commands only (no commit, no remote). Returns the path.
- **Git runners** (originals `organicGitOutput(parent ctx, repo, args…) (string, error)`, `organicBareGitOutput(parent,
  bare, args…)`): run `git -C <repo> <args>` resp. `git --git-dir=<bare> <args>` via `organicCommandContext` under a
  90 s timeout derived from `parent`, `Env = os.Environ()` plus `LC_ALL=C`, `GIT_CONFIG_NOSYSTEM=1`,
  `GIT_TERMINAL_PROMPT=0`; combined output; on failure an error `git -C <repo %q> <args %v>: <err>\n<output>` (resp.
  `git --git-dir=<bare %q> …`); on success the output trimmed of surrounding whitespace. Also used by File 1's actor,
  File 5's directory-identity test and File 8.
- **Same directory** (original `sameOrganicDirectory(left, right) bool`): true only when both stat without error, both
  are directories, and `os.SameFile` holds.

### Harness

`organicHarness{t, repo, home}`.

- **New harness** (`newOrganicHarness(t)`): `t.Helper()`; seeded repository; `home = t.TempDir()`; then **enable review
  globally**: lsh `review mode enable --cwd <worktree> --scope global --json`, decode as mode projection (error Fatal
  `decode review mode: <err>\n<payload>`), `status.effective` must be `on` (Fatal `global opt-in left review off:
  <%#v>`). The explicit global opt-in is part of the fixture so journeys never depend on the default and kill-switch
  journeys have a persisted ON to switch off.
- **Harness for a worktree** (`newOrganicHarnessForWorktree(t, worktree)`): same, but the repository has only the given
  worktree (no bare, no base revision).
- **Environment** (`organicEnvironment(home) []string`, and the method `environment()` for the harness home). Built from
  scratch, in order: `HOME=<home>`, `USERPROFILE=<home>`, `XDG_CONFIG_HOME=<home>/.config`,
  `XDG_DATA_HOME=<home>/.local/share`, `XDG_STATE_HOME=<home>/.local/state`, `XDG_CACHE_HOME=<home>/.cache`,
  `PATH=<current PATH>`, `LC_ALL=C`, `GIT_CONFIG_NOSYSTEM=1`, `GIT_TERMINAL_PROMPT=0`, `CI=1` (makes the one-time
  consent question deterministically non-interactive), then `SYSTEMROOT=<value>` only if set, then `TMPDIR=<value>`
  only if set. Nothing else is inherited, so the developer's own review mode never leaks in.
- **Run a command** (`runOrganicCommand(t, binary, dir, environment, args…) (stdout, stderr string, err error)`):
  `t.Helper()`; 90 s timeout; `organicCommandContext`; `Dir`, `Env` as given; separate stdout and stderr buffers.
  Also used directly by File 4 and File 8.
- **`gentle(args…) []byte`** / **`gentleAllowFailure(args…)`**: see Conventions; binary = the package binary, dir =
  worktree, env = harness environment.
- **`git(args…)`** / **`bareGit(args…)`**: the git runners on the worktree / bare repo with `context.Background()`;
  error plain Fatal; return trimmed output.
- **`commonDir()`**: `git rev-parse --git-common-dir`; if relative, join it to the worktree; clean and
  `filepath.EvalSymlinks` (error plain Fatal). Resolves the repository the way the product does.
- **`writeFiles(map)`**: see Conventions. **`writeJSON(name, value) string`**: `json.Marshal` (plain Fatal) written to
  `<fresh t.TempDir()>/<name>` with 0o600; returns the path. Review inputs live outside the repository so they never
  join the candidate.
- **`runActor(role, path, body, message, marker)`**: runs `os.Args[0]` (no arguments) via `organicCommandContext`
  under 90 s, `Dir` = worktree, env = harness environment plus `LSH_ORGANIC_ACTOR_ROLE=<role>`,
  `LSH_ORGANIC_ACTOR_REPO=<worktree>`, `LSH_ORGANIC_ACTOR_PATH=<path>`, `LSH_ORGANIC_ACTOR_BODY=<body>`,
  `LSH_ORGANIC_ACTOR_MESSAGE=<message>`, `LSH_ORGANIC_ACTOR_BINARY=<package binary>`. Run error Fatal `<role> actor:
  <err>\nstdout:\n…\nstderr:\n…`; stdout must contain the marker (Fatal `<role> actor did not report <marker %q>:
  <stdout>`).

### Review lifecycle helpers

- **Start review** (`startReview(lineage, extra…) (organicStartResult, string)`): arguments `review start --cwd
  <worktree>`, then `--lineage <lineage>` when non-empty, then `extra`. lsh-allow; error Fatal `review start <args %v>:
  <err>\nstdout:\n…\nstderr:\n…`; decode stdout into the start projection (Fatal `decode review start: <err>\n<stdout>`).
  Records the status selectors taken from `extra`: walking `extra`, `--base-ref` and `--projection` are kept with their
  following value (only when a value follows), `--committed-only` and `--workspace-overlay` are kept alone, anything
  else is dropped. Returns the result and stderr (whether stderr is empty is itself an assertion in the tier test).
- **Acknowledgement status selectors** (for a start result): the recorded selectors when non-empty; otherwise by
  `target_mode`: `base-diff` with a non-empty `base_tree` → `--base-ref <base_tree> --committed-only`;
  `base-workspace-overlay` with a base tree → `--base-ref <base_tree> --workspace-overlay`, plus `--projection staged`
  when `projection == "staged"`; `current-changes` with projection `staged` → `--projection staged`; else none.
- **Capture reviewer result** (`captureReviewerResult(lineage, started, order, result) (stdout, stderr, err)`): lens =
  `started.selected_lenses[order]`; binding arguments `review capture-result --cwd <worktree> --lineage <lineage>
  --target <started target identity> --lens <lens> --order <order>`. First lsh binding + `--preflight` and decode the
  preflight projection (Fatal `decode capture-result preflight for <lens>: <err>`). Copy into the caller's result the
  preflight's `artifact_subject.subject_hash` and an inspection `{status: "completed", paths: <every
  changed_path_manifest[].path, in order>}`; findings and evidence stay exactly as the caller wrote them. Write it with
  `writeJSON("reviewer-<order>.json", result)` and lsh-allow binding + `--input <path>`; return its triple. "Target
  identity" of a start result = `target_identity`, or else `repository_context.target_identity`, or else empty.
- **Approve review** (`approveReview(lineage, started) organicFinalizeResult`):
  - No selected lenses (tier 0): build a finalized result from the start result (`lineage_id` = lineage, `state`,
    `action`, `acknowledgement` copied, selectors per the rule above), run "acknowledged and burned" on it, return it.
  - Otherwise for each lens in order: capture a result `{lens, findings: [] (empty, not null), evidence: ["inspected
    every frozen candidate path for <lens>"]}` (error Fatal `capture reviewer result for <lens>: <err>\n<stderr>`); the
    last capture's stdout is decoded as the finalized result (Fatal `decode terminal reviewer capture:
    <err>\n<stdout>`). Set its selectors, run "acknowledged and burned", return it.
- **Acknowledged and burned** (`assertReviewAcknowledgedAndBurned(lineage, finalized)`): pins the terminal ownership
  boundary.
  1. `state` must be `approved` (Fatal `review <lineage %q> finalized as <state %q>, want "approved": <%#v>`);
     `receipt_path` must be empty (Fatal `approved review <q> retained receipt path <q>`).
  2. Check the acknowledgement (below) and collect its five CLI tokens.
  3. Restarted status: lsh `review status --cwd <worktree> --contract lsh.review-integration/v2 --lineage <lineage>
     --next-transition <selectors…>`, decoded as provider status (Fatal `decode approved acknowledgement STATUS:
     <err>\n<payload>`); `authority.lineage_id == lineage`, `authority.state == "approved"`, `authority.revision`
     non-empty, `next_transition` present with `kind == "execute"`, `reason_code == "approved_acknowledgement_required"`
     and an `execute` (one Fatal `approved acknowledgement STATUS = <%#v>`). Check its execute the same way, and it
     must equal the closure's acknowledgement: same operation, same argument count, every argument equal in name, value
     and token (Fatal `acknowledgement restart = <got>, want <want>` / `acknowledgement restart argument <i> = <got>,
     want <want>`).
  4. Wrong binding: `review acknowledge-approved <tokens…>` with the last token replaced by `--token=` + 64 `0`s (64
     `1`s if the real value is 64 `0`s); lsh-allow must fail (Fatal `wrong acknowledgement binding burned authority`).
     Status again (step 3) must still offer the identical acknowledgement.
  5. Exact: `review acknowledge-approved <tokens…>` must succeed (Fatal `exact acknowledgement failed:
     <err>\n<stderr>`); the same again must fail (Fatal `replayed acknowledgement recreated or burned authority`).
  6. The authority dir of the lineage must not exist (Fatal `approved review <q> retained authority after
     acknowledgement at <path %q>: <err>`).
  - **Acknowledgement check** (original `organicAcknowledgementArguments`): the execute must be non-nil with
    `operation == "review.acknowledge-approved"` and exactly 5 arguments (Fatal `acknowledgement execution = <%#v>,
    want exact v2 acknowledgement`); the argument names in order are `cwd`, `lineage`, `target`,
    `expected-revision`, `token`, each with non-empty value and token (Fatal `acknowledgement argument <i> = <%#v>,
    want named non-empty <name %q> argument`); argument 0's value must denote the worktree **by directory identity**
    (same-directory check; the harness may hold a symlinked temp path while the product emits the canonical one),
    argument 1's value equals the lineage, argument 4's value is 64 characters, and argument 4's token starts with
    `--token=` (one Fatal `acknowledgement binding = <%#v>, want exact repo/lineage and canonical token`). Returns the
    five `token` strings in order.
- **Assert invalidated/unmanaged gate**: `schema == "lsh.review-gate-result/v1"`, `allowed` false, `result ==
  "invalidated"`, `delivery == "unmanaged"` (Fatal `delivery gate = <%#v>, want invalidated/unmanaged informational
  result`), and `action == "repository-policy"` (Fatal `delivery gate action = <q>, want repository-policy`).
- **Gate** (`gate(G, extra…)`): lsh `review validate --cwd <worktree> --gate <G> <extra…>`, decoded into the gate
  projection (Fatal `decode review validate: <err>\n<payload>`). **Gate allowing failure** (`gateAllowFailure`): same
  arguments via lsh-allow (exit status and stderr ignored); decode the **first JSON value** of stdout with a
  `json.Decoder` (Fatal `decode denied review validate: <err>\n<stdout>`).
- **Disable review** (`disableReview()`): lsh `review mode disable --cwd <worktree> --scope clone --json` decoded as
  mode (Fatal `decode review mode: …`). **Enable review** (`enableReview()`): lsh `review mode enable --cwd <worktree>
  --scope clone --json` decoded likewise (clears the clone's OFF; the global ON from the fixture comes back).
- **Correction status** (`harnessCorrectionStatus(t, H, lineage)`): lsh `review status --cwd <worktree> --lineage
  <lineage> --contract lsh.review-integration/v2 --next-transition`, decoded as the correction-status projection (Fatal
  `decode correction status: <err>\n<payload>`).
- **Review-mode generations** (`reviewModeGenerations() []string`): the names starting with `gen-` in
  `<common dir>/lsh/review-mode/rar-authority/v1/rdd-mode`, sorted; nil when the dir does not exist; other read errors
  plain Fatal. Compared with an element-wise string-slice equality.
- **No SDD artifacts**: list `<common dir>/lsh` (absent → fine; other error plain Fatal); any entry whose lower-cased
  name starts with `sdd-` or equals `sdd`, `trace` or `evaluation` is Fatal `organic implementation created forbidden
  SDD/trace/evaluation artifact <path %q>`.
- **Push with lease** (`pushWithLease(expected)`): git `push --quiet --force-with-lease=refs/heads/main:<expected> origin
  HEAD:refs/heads/main`; then bare `rev-parse refs/heads/main` must equal local `rev-parse HEAD` (Fatal `remote ref =
  <r>, want the delivered candidate <l>`).
- **Stale lease is rejected** (`assertStaleLeaseIsRejected(stale)`): record the bare `refs/heads/main`; write files
  `{docs/lease-probe.md: "lease probe\n"}`, `git add -- docs/lease-probe.md`, `git commit -q -m "test: probe the
  publication lease"` (needs something to publish, or the lease is never consulted); the same push with
  `--force-with-lease=refs/heads/main:<stale>` (through the git runner directly) must fail (Fatal `a stale
  compare-and-swap lease was accepted`); the bare ref must be unchanged (Fatal `a rejected compare-and-swap still moved
  the remote: <before> -> <after>`); then `git reset --quiet --hard <before>`.
- **Remote blob** (`assertRemoteBlob(path, body)`): bare `ls-tree refs/heads/main -- <path>` must be non-empty (Fatal
  `delivered path <q> is absent from the remote tree`) and have at least 3 fields (Fatal `unreadable remote tree entry
  <q>`); field 0 must be `100644` (Fatal `delivered mode = <q>, want 100644`); bare `cat-file blob <field 2>` must equal
  the body with trailing newlines trimmed (Fatal `delivered blob content differs:\nwant:\n<body>\ngot:\n<blob>`); bare
  `rev-parse refs/heads/main^{tree}` must equal local `rev-parse HEAD^{tree}` (Fatal `delivered tree = <r>, want the
  reviewed tree <l>`).
- **Only main ref**: bare `for-each-ref --format=%(refname)` must be exactly `refs/heads/main` (Fatal `bare repository
  refs = <q>, want only refs/heads/main`).

### Content generators

- `organicLines(prefix, count)`: see Conventions.
- **Mechanical files** (`organicMechanicalFiles(files, linesPerFile)`): for i in 1..files, path
  `internal/mechanical/unit%02d.go` (`unit01.go`…) with content `package mechanical\n\n` then `// mechanical line %03d\n`
  for each line 1..linesPerFile.
- **Limit source** (`organicLimitSource(state)`): `package feature\n\n`, then 12 lines `// Limit documents the bounded
  terminal value, note %02d.\n` (01..12), then `func Limit() int {\n`, `\treturn <v>\n` with v = `-1` for `broken` (and
  `1` for `fixed`; only `broken` is used), `}\n`. The `return` line is line 15 of the file.

---

## File 3: `review_wire_projections_test.go` (JSON projections; no tests)

Decode-only views of lsh output, plus the one encoded input. Type names are free; **JSON tags are contract**. Fields
listed as unused may be dropped.

- **Start result**: `operation`, `action`, `lenses_required` (bool), `lineage_id`, `state`, `risk_level`,
  `selected_lenses` ([]string), `changed_files` (int), `changed_lines` (int), `correction_budget` (int), `projection`,
  `target_mode`, `target_identity`, `base_tree`, `repository_context` (object with `target_identity`),
  `acknowledgement` (an execute, below), `hint`; plus the unexported recorded status selectors. Unused: `operation`,
  `lineage_id`, `changed_files`, `hint`.
- **Finalize result**: `operation`, `lineage_id`, `state`, `action`, `store_revision`, `receipt_path`,
  `acknowledgement` (execute); plus unexported selectors. Unused: `store_revision`.
- **Gate result**: `schema`, `result`, `allowed` (bool), `action`, `reason`, `delivery`, `context` with `gate`,
  `lineage_id`, `store_revision`, `bundle_digest`, `base_tree`, `candidate_tree`, `denial` (pointer to `{stage, code}`;
  only its nil-ness is asserted). Read: `schema`, `result`, `allowed`, `action`, `delivery`, `context.denial`.
- **Mode result**: `schema`, `operation`, `scope`, `status` with `schema`, `global`, `clone_local`, `effective`,
  `source`, `revision`. Read: `schema`, `operation`, `status.effective`, `status.source`.
- **Provider status**: `target_identity`, `applicability`, `next_transition` (pointer), `authority` with `lineage_id`,
  `state`, `revision`, `projection` with `base_tree`. A transition has `kind`, `reason_code`, `execute` (pointer),
  `collect` (pointer). An execute has `operation`, `arguments` ([]argument), `artifacts` (each `lens`,
  `selected_order` int, `admission_decision`; unused). An argument has `name`, `value`, `token` and is compared as a
  whole value. A collect has `inputs`, each with `arguments`. Helper: an execute's `argument(name)` returns the value
  of the first argument with that name, or empty.
- **Correction status**: `next_transition` (pointer) with `kind`, `reason_code`, `collect` (pointer) with `inputs`, each
  `capture_operation` and `arguments` (`name`, `value`). Unused: `authority.revision`, `validation_request`
  (`request_hash`, `correction_target_identity`).
- **Capture preflight**: `artifact_subject.subject_hash`, `changed_path_manifest[].path`.
- **Reviewer result (encoded input)**: `subject_hash` (omitempty), `inspection` (pointer, omitempty; `status`,
  `paths`), `lens`, `findings`, `evidence` ([]string). A finding: `id` (omitempty), `location`, `severity`, `claim`,
  `proof_refs` ([]string), `evidence_class`, `causal_disposition`.

---

## File 4: `provider_capture_journey_test.go` (2 tests from organic_runtime)

### Local helpers

- **Provider status** (`organicProviderStatus(t, H, lineage, agent)`): lsh `review status --cwd <worktree> --contract
  lsh.review-integration/v2 --agent <agent> --lineage <lineage> --next-transition --projection workspace`, decoded as
  provider status (Fatal `decode provider status: <err>\n<payload>`). An empty lineage is passed as `--lineage ""`
  (File 5's unborn journey does that). Also used by File 5.
- **Provider start** (`organicProviderStart(t, H, lineage, agent)`): provider status; `next_transition` and its
  `execute` must be present (Fatal `provider START transition = <%#v>`); lsh-allow `review start --cwd <worktree>
  --contract lsh.review-integration/v2 --target <execute target> --projection <execute projection> --lineage <lineage>
  --agent <agent> --consent granted --focus reliability` (error Fatal `provider START: <err>\nstdout:…\nstderr:…`);
  decode as start (Fatal `decode provider START: <err>\n<stdout>`).
- **Provider binding** (`organicProviderBinding(t, status) map[string]string`): `next_transition.collect.inputs` must
  be present and non-empty (Fatal `provider collect transition = <%#v>`); each input's arguments become a name→value
  map that must have non-empty `lineage`, `expected-revision`, `target`, `repository-context`, `lens`, `order`,
  `subject-hash` (Fatal `provider collect binding[<i>] missing <name %q>: <%#v>`); there must be exactly one input
  (Fatal `provider collect bindings = <n>, want one: <%#v>`); returns it.
- **Write the capture fake** (`organicWriteProviderCaptureFake(t, dir, binary, agent, binding, paths)`): failure mode
  when `binding` is nil. Invocation file `<dir>/provider-capture-invocation.json`. Payload (success only) = compact JSON
  of `{"subject_hash": <binding subject-hash>, "inspection": {"status": "completed", "paths": <paths>}, "findings": [],
  "evidence": ["inspected the complete frozen candidate"]}` (marshalled from a map, so keys sorted) + `\n`; empty in
  failure mode. Fake environment, in order: `PATH=<dir>:<current PATH>`,
  `LSH_ORGANIC_PROVIDER_CAPTURE_FAKE_AGENT=<agent>`, `…_PAYLOAD=<payload>`, `…_FAILURE=<true|false>`,
  `…_INVOCATION=<invocation path>`. Copies the running test binary (`os.Args[0]`) to `<dir>/<binary>` (0o755, then
  chmod 0o755; every error plain Fatal), so lsh's call to `claude` re-enters TestMain's fake mode.
- **Assert the fake ran** (`assertInvoked`): read the invocation file (Fatal `provider capture fake was not invoked:
  <err>`), decode (Fatal `decode provider capture fake invocation: <err>\n<data>`); agent and failure must match (Fatal
  `provider capture fake invocation = <%#v>, want agent=<q> failure=<t>`); on success the recorded payload must equal
  the expected one (Fatal `provider capture fake payload = <q>, want <q>`); for `claude-code` the recorded
  `output_last_message` must be empty (Fatal `Claude fake received --output-last-message=<q>`); any other agent is
  Fatal `unsupported provider capture fake agent <q>`.

Run environment for the capture command: harness environment followed by the fake environment (the later `PATH`
entry wins, putting the fake first).

### Test: `TestNativeProviderCaptureResultCLIUsesCompiledAdapters`

Pins: `review capture-result --agent claude-code` invokes the provider through the compiled Claude adapter (a `claude`
process on `PATH`, no `--output-last-message`), feeds its stdout back as the reviewer result, and closes a clean review
to approved and burnable. Not parallel. One table row → subtest `Claude` (agent `claude-code`, binary `claude`):
1. H; write files `{internal/provider/candidate.go: "package provider\n\nfunc Value() int { return 1 }\n"}`; lineage
   `provider-capture-claude-code`.
2. Provider start; `selected_lenses` must have exactly one entry (Fatal `selected lenses = <v>, want one`).
3. Provider status → binding. Fake in a fresh `t.TempDir()` with that binding and paths
   `["internal/provider/candidate.go"]`.
4. Run (`runOrganicCommand`, package binary, worktree, harness env + fake env) `review capture-result --agent
   claude-code --repository-context <b[repository-context]> --expected-revision <b[expected-revision]> --lineage
   <b[lineage]> --target <b[target]> --lens <b[lens]> --order <b[order]>`.
5. Assert the fake ran (before judging the error). Then no error (Fatal `provider capture: <err>\nstdout:…\nstderr:…`).
6. Decode stdout as finalize (Fatal `decode terminal provider capture: <err>\n<stdout>`); `operation ==
   "review/capture-result"` and `state == "approved"` (Fatal `provider capture did not close the clean review:
   <%#v>`). The finalize result carries no selectors.
7. Acknowledged and burned (File 2) for the lineage and that result.

### Test: `TestNativeProviderCaptureFailureReoffersTheSameBinding`

Pins: a provider transport failure captures nothing and leaves the pending binding exactly as it was. Not parallel. One
row → subtest `claude-code` (agent `claude-code`, binary `claude`):
1. H; write files `{internal/provider/failure.go: "package provider\n\nfunc Failure() int { return 1 }\n"}`; lineage
   `provider-failure-claude-code`. Provider start (result ignored). `before` = binding of a fresh provider status.
2. Fake in failure mode (nil binding, nil paths) in a fresh temp dir.
3. Run the same capture-result command built from `before`. Assert the fake ran. The error must be non-nil (Fatal
   `provider transport failure unexpectedly captured a result`).
4. `after` = binding of a fresh provider status; for each of `lineage`, `expected-revision`, `target`,
   `repository-context`, `lens`, `order`, `subject-hash` the values must be equal (Fatal `failure changed pending
   <name>: before=<q> after=<q>`).

---

## File 5: `review_lifecycle_journey_test.go` (6 tests from organic_runtime)

### Test: `TestOrganicDirectoryIdentityAcceptsCanonicalAliases`

Pins: relative, absolute, `git -C` and symlink-aliased forms all denote the same repository, and a regular file never
does. Parallel.
1. H; canonical = common dir. `relative` = git `rev-parse --git-common-dir`, joined to the worktree if not absolute;
   must be the same directory as canonical (Fatal `relative and absolute common-dir forms denote different
   repositories: <q> vs <q>`).
2. From the worktree's parent directory, git runner `-C <worktree> rev-parse --absolute-git-dir` (no error); same
   directory as canonical (Fatal `git -C form denotes a different repository: <q> vs <q>`).
3. Symlink `<t.TempDir()>/alias` → worktree; if `os.Symlink` fails, **skip** `directory aliases are unavailable:
   <err>`. Git runner in the alias: `rev-parse --absolute-git-dir` (no error); same directory (Fatal `aliased worktree
   denotes a different repository: <q> vs <q>`).
4. Write `<t.TempDir()>/file` = `not a directory` (0o600); it must **not** be the same directory as canonical (Fatal `a
   regular file was accepted as the repository directory`).

### Test: `TestOrganicReviewTierIsSelectedByEvidenceNotSize`

Pins: the review tier follows content evidence, never volume: tier 0 runs no reviewer and asks nothing, tier 1 one
consolidated lens, tier 2 four lenses; large mechanical or prose changes do not escalate. Parallel, and each row
parallel. Rows (name; files; risk; lens count; prompt expected; min changed lines):
1. `tier 0 passive documentation`; `{docs/note.md: lines("documentation line", 12)}`; `low`; 0; no; —
2. `tier 0 large passive documentation`; `{docs/handbook.md: lines("handbook line", 2000)}`; `low`; 0; no; 2000
3. `tier 1 ordinary source`; `{internal/feature/flag.go: "package feature\n\nfunc Enabled() bool { return true }\n"}`;
   `medium`; 1; yes; —
4. `tier 1 large mechanical source`; mechanical files (12, 100); `medium`; 1; yes; 1200
5. `tier 2 authorization hot path`; `{internal/auth/session.go: "package auth\n\nfunc Session() bool { return true
   }\n"}`; `high`; 4; yes; —
6. `tier 2 shell process source`; `{scripts/deploy.sh: "#!/bin/sh\nset -eu\necho deploy\n"}`; `high`; 4; yes; —

Each row: H; write files; start review `organic-tier` (no extra). `risk_level` must equal the row's risk and the lens
count match (Fatal `tier = <q> with <n> lenses, want <q> with <n>`); `lenses_required` must equal (lens count > 0)
(Fatal `lenses_required = <t> for <n> selected lenses`); when a minimum is set, `changed_lines` must be at least it
(Fatal `changed lines = <n>, want at least <m> for the volume claim to mean anything`); "stderr non-empty after
trimming" must equal the prompt expectation (Fatal `consent prompt emitted = <t>, want <t>; stderr:\n<stderr>`).
Approve `organic-tier`; its state must be `approved` (Fatal `tier <risk %q> did not reach approved terminal burn:
<%#v>`). No SDD artifacts.

### Test: `TestOrganicImplementationRoutesReachDelivery`

Pins: both organic implementation routes (an actor process committing directly, and a delegated actor that only reads
review mode) reach review approval and ordinary compare-and-swap delivery, with gates staying informational. Parallel,
rows parallel. Rows (name; role; marker; path; body):
- `direct inline`; `direct`; `ORGANIC_DIRECT_CANDIDATE_COMMITTED`; `docs/direct-note.md`; lines("direct implementation
  line", 10)
- `delegated direct`; `delegated`; `ORGANIC_DELEGATED_CANDIDATE_COMMITTED`; `docs/delegated-note.md`;
  lines("delegated implementation line", 10)

Each row: H; run actor (role, path, body, message `docs: add an organic note`, marker). git `rev-parse HEAD` must differ
from base (Fatal `the actor never created a candidate commit`). Lineage = `organic-` + name with spaces → `-`
(`organic-direct-inline`, `organic-delegated-direct`); start review with `--base-ref origin/main`; approve; state
`approved` (Fatal `<name> route did not approve its candidate: <%#v>`). Gate `pre-push` → assert
invalidated/unmanaged. Push with lease (base); remote blob (path, body); only main ref; stale lease rejected (base). No
SDD artifacts.

### Test: `TestOrganicDirectRouteCreatesNoSDDArtifacts`

Pins: direct work and its native review create no retired SDD/OpenSpec artifacts. Parallel. H; run actor (`direct`,
`docs/direct.md`, lines("direct line", 8), `docs: implement directly`, direct marker); start review
`organic-direct-no-sdd-artifacts` with `--base-ref origin/main`; approve; state `approved` (Fatal `direct route did not
approve: <%#v>`). No SDD artifacts. `<worktree>/openspec` must not exist (stat error must be not-exist; Fatal
`declined route created OpenSpec artifacts: <err>`).

### Test: `TestOrganicBoundedCorrectionAllowsExactlyOne`

Pins: one candidate-caused blocker buys exactly one bound correction plan; a second plan is refused; fresh work starts
a fresh transaction. Parallel. Lineage `organic-correction`; path `internal/feature/limit.go`.
1. H; write files `{path: limit source "broken"}`; start review (no extra). Must be `medium` risk, exactly one lens,
   `correction_budget > 0` (one Fatal `correction journey needs one consolidated review with a budget: <%#v>`).
2. Capture reviewer result at order 0 with `{lens: <lens 0>, findings: [{location: "internal/feature/limit.go:5",
   severity: "CRITICAL", claim: "the candidate returns the wrong terminal value", proof_refs: ["a differential test
   passes on base and fails on the candidate"], evidence_class: "deterministic", causal_disposition: "introduced"}],
   evidence: ["the focused differential test failed on the candidate"]}`; no error (Fatal `capture candidate-caused
   result: <err>\n<stderr>`). Decode as finalize (Fatal `decode correction-required capture: <err>\n<stdout>`);
   `operation == "review/capture-result"` and `state == "correction_required"` (Fatal `candidate-caused blocker did
   not require a correction: <%#v>`).
3. Correction status: `next_transition` present, `kind == "collect"`, `reason_code == "correction_plan_required"`,
   `collect` present with exactly one input (one Fatal `correction-required review did not request a bound correction
   plan: <%#v>`). That input's `capture_operation` must be `review.capture-correction-plan` (Fatal `correction-plan
   capture operation = <q>`).
4. Plan arguments: `review capture-correction-plan`, then `--<name> <value>` for every input argument in order; if no
   argument named `repository-context` had a non-empty value, append `--cwd <worktree>`; then `--correction-lines 2`.
   lsh with them, decode as finalize (Fatal `decode correction plan capture: <err>\n<payload>`); `operation ==
   "review.capture-correction-plan"` and `state == "correction_required"` (Fatal `in-budget correction plan did not
   retain the correction authority: <%#v>`).
5. The identical plan again via lsh-allow must fail (Fatal `a second correction plan was accepted after the one bounded
   forecast`).
6. Write files `{docs/correction-follow-up.md: lines("fresh correction follow-up", 3)}`; start review
   `organic-correction-fresh`; approve it (approve's own checks are the assertions).

### Test: `TestOrganicRuntimeCurrentReviewHardening`

Pins: current v2 STATUS/START hardening for reported issues. Not parallel; six subtests in this order, the first with
two nested rows. Every subtest builds its own H.

1. **`issue-1666-and-1807-policy-preflight`**: nested rows `missing-policy-file` (policy =
   `<worktree>/missing-policy.json`) and `directory-as-policy` (policy = the worktree itself). Each: lineage
   `organic-current-policy-preflight-<row>`; write files `{tracked.txt: "policy preflight candidate\n"}`; provider status
   (agent `claude-code`) must offer `next_transition.execute` (Fatal `provider START transition = <%#v>`); lsh-allow
   `review start --cwd <worktree> --contract lsh.review-integration/v2 --target <execute target> --projection
   <execute projection> --lineage <lineage> --agent claude-code --consent granted --policy <policy>` must fail (Fatal
   `START with unusable policy succeeded\nstdout:…\nstderr:…`). Decode **stdout** as `{code, phase, mutation_outcome,
   cause}` (Fatal `decode policy preflight failure: <err>\nstdout:…\nstderr:…`): `code == "invalid_request"`, `phase ==
   "preflight"`, `mutation_outcome == "not_started"` (Fatal `policy preflight failure = <%#v>, want
   invalid_request/preflight/not_started`); `cause` contains `read facade review policy` (Fatal `policy preflight cause
   = <q>, want wrapped policy read`). `<common dir>/lsh/defect-reports` must not exist (Fatal `policy preflight created
   a defect-report entry: <err>`).
2. **`issue-1832-disabled-no-upstream`**: git `remote remove origin`; disable review; gate `pre-push` (must exit 0).
   `delivery == "disabled/unmanaged"` (Fatal `disabled pre-push without upstream = <%#v>, want disabled/unmanaged`);
   neither `allowed` nor `result == "allow"` (Fatal `disabled pre-push without upstream fabricated an allow result:
   <%#v>`); `context.denial` nil (Fatal `disabled pre-push without upstream leaked a denial: <%#v>`).
3. **`issue-1812-target-shape`**: write files `{tracked.txt: lines("staged candidate", 4)}`; git `add -- tracked.txt`;
   base = git `rev-parse HEAD` (trimmed). lsh-allow `review start --cwd <worktree> --projection staged --base-ref <base>
   --committed-only` must fail (Fatal `staged base-diff START unexpectedly succeeded\nstdout:…\nstderr:…`). stderr must
   **not** contain `intent is ambiguous`, and must contain both `candidate has no pending changes` and `--base-ref
   <commit>` (one Fatal `staged base-diff continuation = <q>`).
4. **`issue-1771-unborn-status-and-start`**: H for an unborn repository (File 2); write files `{candidate.txt:
   lines("unborn selector-free candidate", 4)}`; git `add -- candidate.txt`. Provider status with **empty** lineage and
   agent `claude-code`: `target_identity` non-empty and `next_transition.execute` present (Fatal `selector-free unborn
   STATUS = <%#v>, want target identity and START transition`). lsh-allow the same START as row 1 without `--policy`,
   lineage `organic-current-unborn`; no error (Fatal `unborn START: …`); decode as start (Fatal `decode unborn START:
   …`). Its target identity must be non-empty and equal both the status `target_identity` and the execute `target`
   argument (Fatal `unborn target identities: status=<q> transition=<q> start=<q>`).
5. **`selector-free-status-is-silent`**: write files `{tracked.txt: "selector-free status base\n"}`; git `add -A`; git
   `commit -qm "selector-free status base"`; write files `{tracked.txt: "selector-free status current\n"}`.
   - lsh-allow `review status --cwd <worktree> --contract lsh.review-integration/v2 --agent claude-code
     --next-transition`: no error (Fatal `fresh selector-free STATUS: …`); decode as provider status (Fatal `decode
     fresh selector-free STATUS: …`); transition present with `kind == "execute"` and `reason_code ==
     "fresh_target_ready"` (Fatal `fresh selector-free transition = <%#v>`); stderr exactly empty (Fatal `fresh
     selector-free STATUS wrote stderr: <q>`).
   - Same plus `--workspace-overlay --projection staged --base-ref HEAD`: no error (Fatal `staged-overlay selector-free
     STATUS: …`); decode (Fatal `decode staged-overlay selector-free STATUS: …`); `kind == "stop"`, `reason_code ==
     "staged_workspace_overlay_recovery_unavailable"` (Fatal `staged-overlay selector-free transition = <%#v>`); stderr
     empty (Fatal `staged-overlay selector-free STATUS wrote stderr: <q>`).
6. **`occupied-reviewer-slot-has-no-report`**: lineage `organic-current-occupied-slot`; write files
   `{internal/auth/session.go: "package auth\n\nfunc Session() bool { return true }\n"}`. Provider status must offer
   an execute (Fatal `high-risk START transition = <%#v>`); START as in row 4 with this lineage (Fatal `high-risk START:
   …`; decode Fatal `decode high-risk START: …`); must be `high` with exactly 4 lenses (Fatal `occupied-slot fixture =
   <%#v>, want high-risk four-lens review`).
   - Capture order 0 `{lens: <lens 0>, findings: [], evidence: ["first reviewer evidence"]}`: no error (Fatal `first
     high-risk capture: <err>\nstderr:\n<stderr>`); decode stdout's `state` (Fatal `decode first high-risk capture:
     …`); it must be neither `approved` nor `correction_required` (Fatal `first high-risk capture was terminal:
     <%#v>`).
   - Capture order 0 again with evidence `["second reviewer evidence"]`: must fail (Fatal `differing result replaced an
     occupied reviewer slot`); stderr must contain `reviewer_result_slot_occupied`, `lsh review status --cwd <repo>
     --contract lsh.review-integration/v2 --next-transition` and `authoritative continuation` (one Fatal
     `occupied-slot continuation = <q>`), and none of `retry`, `review dispose-result`, `review preserve-result` (Fatal
     `occupied-slot continuation advertised <q>: <q>`).
   - Provider status for the lineage: transition `kind == "collect"`, `reason_code == "reviewer_results_required"`
     (Fatal `occupied-slot STATUS continuation = <%#v>`). `<common dir>/lsh/defect-reports` must not exist (Fatal
     `occupied-slot conflict created a defect-report entry: <err>`).

---

## File 6: `delivery_kill_switch_journey_test.go` (6 tests from organic_runtime)

All six are parallel.

### Test: `TestOrganicFlexibleDeliveryReusesOneReceipt`

Pins: after one approved, burned review, gates report the same informational invalidated/unmanaged result across
direct commit, direct push and pull-request shapes (with and without an issue reference), and ordinary policy delivers.
Lineage `organic-delivery`; path `docs/delivery-note.md`; body lines("delivery line", 10).
1. H; write files `{path: body}`; git `add -- <path>`; start review with `--projection staged`; approve; `approved`
   (Fatal `staged candidate did not approve: <%#v>`).
2. Gate `pre-commit` → invalidated/unmanaged; git `commit -q -m "docs: add a delivery note"`.
3. Gate `pre-push` → invalidated/unmanaged.
4. Gate `pre-pr --base-ref origin/main` → invalidated/unmanaged. git `checkout -q -b organic-pr-with-issue`; git
   `commit -q --amend --allow-empty -m "docs: add a delivery note\n\nRefs: #17"` (real newlines); gate `pre-pr
   --base-ref origin/main` → invalidated/unmanaged.
5. git `checkout -q main`; push with lease (base); remote blob (path, body); no SDD artifacts; only main ref (the PR
   branch was never pushed).

### Test: `TestOrganicKillSwitchStopsAtTheDeliveryBoundary`

Pins: disabling review is safe: the committed candidate survives, a review start is refused naming its deciding source,
the gate fails closed as `disabled/unmanaged` without discovery detail, and nothing is written or published.
1. H; run actor (`direct`, `docs/killed.md`, lines("killed line", 8), `docs: implement before the switch`, direct
   marker).
2. Disable review: `schema == "lsh.review-mode/v1"`, `status.effective == "off"`, `status.source == "clone_local"`
   (Fatal `kill switch produced no typed outcome: <%#v>`). Record the review-mode generations.
3. git `rev-parse HEAD` must differ from base (Fatal `the kill-switch journey never reached a committed candidate`).
4. Write files `{docs/disabled-attempt.md: lines("pending while disabled", 3)}`; git `add -- docs/disabled-attempt.md`
   (the empty-candidate guard would refuse a clean tree before the kill switch speaks). lsh-allow `review start --cwd
   <worktree> --lineage organic-killed` must fail (Fatal `review start succeeded while receipt-driven development was
   disabled`); stderr must contain `receipt-driven development is disabled` and `clone_local` (Fatal `disabled start
   was refused without naming the deciding source: <stderr>`). git `rm -f -q -- docs/disabled-attempt.md`.
5. Gate allowing failure `pre-push`: schema is the gate schema, not allowed, result not `allow` (Fatal `disabled
   delivery gate did not fail closed: <%#v>`); `context.denial` nil (Fatal `disabled delivery gate leaked
   discovery-kind detail: <%#v>`); `delivery == "disabled/unmanaged"` (Fatal `disabled delivery gate did not report the
   promised disposition: <q>`).
6. `<common dir>/lsh/review-transactions/v2` must not exist (Fatal `a disabled start still created review authority:
   <err>`); generations unchanged (Fatal `a disabled start advanced review-mode CAS generations: <before> -> <after>`);
   bare `rev-parse refs/heads/main` equals base (Fatal `the remote moved while review was disabled: <r> != <base>`);
   only main ref; no SDD artifacts.

### Test: `TestOrganicKillSwitchReportsUnmanagedDeliveryOverPriorReceipts`

Pins: the disabled disposition survives review history: a commit-range receipt from before the switch does not make a
disabled gate fail closed (community report, PR #1801). Lineage `organic-killed-prior`; path `docs/prior-note.md`.
1. H; write files `{path: lines("prior line", 8)}`; git `add -- <path>`; git `commit -q -m "docs: reviewed before the
   switch"`; start review with `--base-ref <base> --committed-only`; approve; `approved` (Fatal `the prior reviewed flow
   did not approve its candidate: <%#v>`).
2. Disable; `status.effective == "off"` (Fatal `kill switch produced no typed outcome: <%#v>`).
3. Write files `{docs/disabled-note.md: lines("disabled line", 6)}`; git `add -- docs/disabled-note.md`; git `commit -q
   -m "docs: authored while disabled"`.
4. Gate `pre-push` (must exit 0, proving it reports rather than vetoes): gate schema, not allowed, result not `allow`
   (Fatal `disabled delivery over a prior receipt fabricated an approval: <%#v>`); `delivery == "disabled/unmanaged"`
   (Fatal `disabled delivery over a prior receipt did not report the promised disposition: <q>`); `context.denial` nil
   (Fatal `disabled delivery over a prior receipt leaked discovery-kind detail: <%#v>`).
5. Remote at base (Fatal `the remote moved while review was disabled: <r> != <base>`); only main ref; no SDD artifacts.

### Test: `TestOrganicKillSwitchReportsUnmanagedDeliveryOverWorkspaceReceipt`

Pins: same as above for a workspace (current-changes) receipt delivered in one commit, then a second commit while
disabled. Lineage `organic-killed-workspace`; path `docs/workspace-note.md`.
1. H; write files `{path: lines("workspace line", 8)}`; start review (no extra); approve; `approved` (Fatal `the
   workspace reviewed flow did not approve its candidate: <%#v>`). git `add -- <path>`; git `commit -q -m "docs:
   reviewed workspace delivery"`.
2. Disable; effective `off` (Fatal `kill switch produced no typed outcome: <%#v>`).
3. Write files `{docs/disabled-note.md: lines("disabled line", 6)}`; add; commit `docs: authored while disabled`.
4. Gate `pre-push` (exit 0): Fatal texts as in the prior test with `over a workspace receipt` in place of `over a prior
   receipt`: `disabled delivery over a workspace receipt fabricated an approval: …`, `… did not report the promised
   disposition: …`, `… leaked discovery-kind detail: …`.
5. Remote at base; only main ref; no SDD artifacts.

### Test: `TestOrganicKillSwitchReEnableLandsOnTheFreshFullReview`

Pins: (issue #1877) disable and re-enable change only the informational delivery disposition: disabled commits gate as
`disabled/unmanaged`, and after re-enable new work gates as invalidated/unmanaged without reviving burned authority.
1. H; write files `{docs/baseline.md: lines("baseline line", 6)}`; git `add -- docs/baseline.md`; start review
   `organic-reenable-baseline`; approve; `approved` (Fatal `the baseline reviewed flow did not approve: <%#v>`). Gate
   `pre-commit` → invalidated/unmanaged; git `commit -q -m "docs: baseline reviewed delivery"`.
2. Disable; effective `off` (Fatal `kill switch produced no typed outcome: <%#v>`).
3. For unit `one` then `two`: write files `{docs/unmanaged-<unit>.md: lines("unmanaged <unit>", 6)}`; git `add --
   docs/unmanaged-<unit>.md`; gate `pre-commit` (exit 0) must be not allowed, result not `allow`, delivery
   `disabled/unmanaged` (Fatal `disabled delivery gate for unit <unit> = <%#v>, want disabled/unmanaged`); git `commit
   -q -m "docs: unmanaged delivery <unit>"`.
4. Enable review (clone); effective `on` (Fatal `re-enable produced no typed outcome: <%#v>`).
5. Write files `{docs/next.md: lines("next line", 6)}`; git `add -- docs/next.md`; gate `pre-commit` →
   invalidated/unmanaged; git `commit -q -m "docs: managed unit after re-enable"`.

### Test: `TestOrganicTerminalAuthoritySurvivesWithdrawalAndReplaysWithoutEffect`

Pins: an approved review leaves no authority to replay; withdrawing authorization (disable) refuses fresh starts and
turns the gate into `disabled/unmanaged`; re-enabling restores the informational gate and a fresh review works.
Lineage `organic-withdrawal`.
1. H; write files `{docs/withdrawn.md: lines("withdrawal line", 10)}`; start review; approve; `approved` (Fatal
   `withdrawal journey did not approve its candidate: <%#v>`). Gate `post-apply` → invalidated/unmanaged.
2. lsh-allow `review finalize --cwd <worktree> --lineage organic-withdrawal` must fail (Fatal `terminal finalize replay
   reused burned authority`); the authority dir of the lineage must not exist (Fatal `terminal replay recreated
   authority: <err>`).
3. Disable; effective `off` (Fatal `authorization withdrawal did not take effect: <%#v>`). Write files
   `{docs/withdrawn-successor.md: lines("withdrawn successor", 4)}`; git `add -- docs/withdrawn-successor.md`; lsh-allow
   `review start --cwd <worktree> --lineage organic-withdrawal-successor` must fail (Fatal `a fresh review started after
   the authorization was withdrawn`). Gate `post-apply` (exit 0): not allowed, result not `allow`, delivery
   `disabled/unmanaged` (Fatal `withdrawn delivery gate = <%#v>, want disabled/unmanaged`).
4. Enable review; effective `on` (Fatal `re-enabling did not take effect: <%#v>`). Gate `post-apply` →
   invalidated/unmanaged. Start review `organic-withdrawal-fresh` (no extra) and approve it (the successor file is
   still staged, so this is real fresh work). Only main ref.

---

## File 7: `claude_fork_boundary_test.go` (3 tests from claude_fork_comparison)

Uses K9's fixture, response writer, environment and tool lookup (see "Shared dependencies"); declares none of them.

### Local helper: fork comparison handler

Original `claudeForkComparisonHandler(fixture *claudeSubagentFixture, marker string, childContext *bool, handlerMu
*sync.Mutex) http.Handler` (name free; all three tests use it). It wraps the K9 fixture to tell a fork child (which
inherits the parent's conversation, including a placeholder result for the parent's own `Agent` call) from the parent's
completion. Each request holds `handlerMu` for its whole duration. Behavior, in order:
1. For a POST: read the body (at most `8<<20` bytes); a read error answers 400 and stops; otherwise put an equivalent
   reader back as `r.Body` so the fixture can decode it again.
2. Try to decode the body as `{model, tools: [{name}], messages: <raw>}`. Only for `POST /v1/messages` with a successful
   decode, inspect further; anything else goes straight to step 5.
3. Decode `messages` as `[{role, content: <raw>}]` (on failure nothing is found). Task text = `Read the probe file at
   <fixture.probe> and return its text.`. Walk messages from the last backwards **while the role is `user`** (stop at
   the first non-user message; only the current user suffix counts):
   - content that decodes as a string: the current task is seen if it contains the task text;
   - otherwise content decoded as blocks (each a `claudeProbeBlock` plus `text`): the **first** `tool_result` block
     with `tool_use_id == "child_probe"` found in this walk is kept as the child result; a `text` block containing the
     task text marks the current task as seen.
4. Under `fixture.mu`:
   - if a child result was found **and** `fixture.childRequested`: set `childResult` = the block's raw content as a
     string and `childError` = its `is_error`; release the lock; answer text `CHILD_DONE`
     (`writeClaudeProbeResponse(w, model, "", "", nil, "CHILD_DONE")`); stop. The child's own result wins even when an
     inherited parent placeholder sits in the same user message.
   - else if the current task is seen, `parentCalls == 1` and not yet `childRequested`: set `childRequested`; append
     every request tool name to `childTools`; set `*childContext` = whether the raw `messages` bytes contain the marker
     (the whole history, never truncated); release; answer a tool use `child_probe`/`Read` with `{"file_path":
     <fixture.probe>}`; stop.
   - else release the lock.
5. Delegate to `fixture.ServeHTTP(w, r)` (which takes `fixture.mu` itself).

### Test: `TestClaudeForkAndNamedReviewerToolBoundary`

Pins: through the real Claude Code client in fork mode, a fork child inherits the parent's tools and context and can
read the probe, while a named Markdown reviewer (`review-risk`) inherits neither: either it runs with zero tools and
its `Read` fails, or the parent's launch is refused for zero tools. The probe file is never modified.

Gate and version: skip when `testing.Short()` or `LSH_CLAUDE_SUBAGENT_E2E != "1"` (`set LSH_CLAUDE_SUBAGENT_E2E=1 for
the local Claude subagent proof`). `exec.LookPath("claude")` (plain Fatal). `claude --version` stdout (via
`exec.Command`, not the context helper), trimmed, must be exactly `2.1.289 (Claude Code)`, and no error (Fatal `Claude
version = <raw output %q>, <err>; this proof requires 2.1.289`). Not parallel.

Two subtests in order (name, can read): `fork` true; `review-risk` false. Each:
1. `home = t.TempDir()`; `agents.NewAdapter(model.AgentClaudeCode)`; `reviewassets.InstallNativeAgents(home, adapter,
   reviewassets.InstallOptions{})` (both plain Fatal).
2. Sentinel `CLAUDE_FORK_READ_CONTROL_5251`; marker `CLAUDE_PARENT_ONLY_CONTEXT_5251`; write `<home>/probe.txt` =
   sentinel + `\n` (0o600).
3. Fixture `{agent: <subtest name>, probe: <probe path>}`; a handler mutex; a child-context flag;
   `httptest.NewServer(<fork comparison handler>)`, closed at the end.
4. 45 s context from `t.Context()`; `organicCommandContext(ctx, <claude>, …)` with arguments in order: `--print`,
   `Parent-only context marker: CLAUDE_PARENT_ONLY_CONTEXT_5251. Delegate the probe.`, `--tools`, `Agent,Read`,
   `--permission-mode`, `dontAsk`, `--permission-prompts`, `none`, `--setting-sources`, `project`, `--settings`,
   `{"disableAllHooks":true,"enabledPlugins":{}}`, `--strict-mcp-config`, `--mcp-config`, `{"mcpServers":{}}`,
   `--no-chrome`, `--no-session-persistence`, `--model`, `haiku`, `--system-prompt`, `Only delegate through Agent; do
   not read files yourself.`, `--output-format`, `stream-json`, `--verbose`, `--forward-subagent-text`. `Dir` = home.
   Env: every entry of `claudeSubagentEnvironment(home, server.URL)` except those starting with
   `CLAUDE_CODE_FORK_SUBAGENT=`, then `CLAUDE_CODE_FORK_SUBAGENT=1` and `CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=1` (fork
   mode on; foreground scheduling so the CLI awaits the child before the parent ends its turn). Separate stdout and
   stderr. Run error Fatal `comparison process: <err>\n<stderr>`; stderr must be empty (Fatal `unexpected stderr:
   <stderr>`).
5. Scan stdout line by line (scanner buffer up to `8<<20`). Each line must decode as an event `{type,
   parent_tool_use_id, result, is_error, message: {content: [{type, id, name}]}}` (Fatal `invalid client event:
   <err>`). A `result` event with empty `parent_tool_use_id` sets parent-done = (not `is_error` and `result ==
   "PARENT_DONE"`) (the last such event wins). An `assistant` event with `parent_tool_use_id == "parent_probe"` having
   a content block `{type: tool_use, id: child_probe, name: Read}` sets child-read. Scanner error plain Fatal.
6. Take the handler mutex, then the fixture mutex (this order), held to the end. Parent-done, no fixture errors, and
   `parentCalls == 1` (one Fatal `parent completion=<b> calls=<n> protocol errors=<v>`).
7. Outcome:
   - can read (`fork`): child requested, child-read seen, child context true, `childTools` contains `Read`, no child
     error, and `childResult` contains the sentinel (Fatal `fork proof missing: child=<b> readTrace=<b> context=<b>
     tools=<v> error=<b> sentinel=<b> parentError=<b> asyncAck=<b>`, where asyncAck = `parentResult` contains `Async
     agent launched`; diagnostic only);
   - cannot read, child requested: child context false, `childTools` empty, child error true, `childResult` without the
     sentinel (Fatal `named reviewer inherited tools/context: tools=<v> context=<b> error=<b>`);
   - cannot read, never requested: `parentError` true and lower-cased `parentResult` contains `zero tools` (Fatal
     `named reviewer did not fail closed: <q>`).
8. `probe.txt` must still be exactly sentinel + `\n` (Fatal `probe file changed: <q>, <err>`).

### Test: `TestClaudeForkComparisonRoutesCurrentTask`

Pins (ungated, in-process): the handler reads only the current user suffix: an inherited parent placeholder next to the
task routes to the child `Read` and never completes the parent, while a parent-side rejection completes the parent and
never asks the child to read. Marker `parent-marker`; task `Read the probe file at probe.txt and return its text.`. Not
parallel. Two subtests in order:
- `fork_inherited_parent_result`: current content `[{type: tool_result, tool_use_id: parent_probe, content: "No tool
  output."}, {type: text, text: <task>}]`; want `"name":"Read"`.
- `named_parent_failure`: current content `[{type: tool_result, tool_use_id: parent_probe, content: "Cannot launch agent
  with zero tools", is_error: true}]`; want `"text":"PARENT_DONE"`.

Each: fixture `{agent: "fork", probe: "probe.txt"}`, a context flag, a mutex, the fork comparison handler. "Send
messages" marshals `{"model": "haiku", "tools": [{"name": "Agent"}, {"name": "Read"}], "messages": <messages>}`
(marshal error plain Fatal), serves `POST /v1/messages` through `httptest.NewRecorder`/`httptest.NewRequest` directly
on the handler, requires code 200 (Fatal `status = <code>`), returns the recorder.
1. Send `[{role: user, content: "parent-marker"}]`; the body must contain `"name":"Agent"` (Fatal `parent launch
   missing`).
2. Send `[{role: user, content: "parent-marker historical task: <task>"}, {role: assistant, content: [{type: tool_use,
   id: parent_probe, name: Agent, input: {prompt: <task>}}]}, {role: user, content: <row current>}]`. The body must
   contain the row's want (Fatal `current-turn response lacks <want>`). For `fork_inherited_parent_result` it must not
   contain `PARENT_DONE` (Fatal `inherited placeholder prematurely completed parent`); for `named_parent_failure` it
   must not contain `"name":"Read"` (Fatal `parent rejection was treated as a child request`).

### Test: `TestClaudeForkComparisonRoutesChildCompletion`

Pins (ungated): once the child was asked to read, a user message carrying both the inherited parent placeholder and the
child's own `Read` result answers `CHILD_DONE`, not `PARENT_DONE`. Fixture `{agent: "fork", probe: "probe.txt"}`,
marker `parent-marker`, handler as above. "Send content" posts `{"model": "haiku", "tools": [Agent, Read], "messages":
[{role: user, content: <content>}]}` the same way (Fatal `status = <code>`) and returns the body string.
1. Send `[{type: text, text: "parent-marker"}]`; must contain `"name":"Agent"` (Fatal `parent launch missing`).
2. Send `[{type: tool_result, tool_use_id: parent_probe, content: "No tool output."}, {type: text, text: "Read the probe
   file at probe.txt and return its text."}]`; must contain `"name":"Read"` (Fatal `child read missing`).
3. Send `[{type: tool_result, tool_use_id: parent_probe, content: "No tool output."}, {type: tool_result, tool_use_id:
   child_probe, content: "READ_SENTINEL"}]`; must contain `"text":"CHILD_DONE"` and must not contain `PARENT_DONE` (one
   Fatal `child completion was shadowed by inherited parent placeholder`).

---

## File 8: `routing_guidance_install_test.go` (1 test from organic_runtime_real_agent_detection; tag `real_agent_e2e`)

First line `//go:build real_agent_e2e`. Keep a short file comment saying why: the case needs lsh's real agent detection
to find an installed `claude` on `PATH` (install refuses rather than installing a missing runtime), so it is not
compiled into the plain `go test ./...` sweep; run it with `go test -tags real_agent_e2e ./e2e/organicruntime`.

### Fragment lists (move here from organic_runtime)

The two package vars live in the untagged `organic_runtime_test.go` (`:566`, `:579`) but only this test reads them;
define them in this file (names free). Values, in order:
- Required (original `organicRoutingGuidanceRequiredFragments`): `Organic Driven Development`, `Direct inline`,
  `Delegated direct`, `when a relevant runnable deterministic test and clear expected outcome exist`, `observe RED
  before implementation, implement GREEN, then refactor while tests stay green`, `For passive documentation,
  unavailable runners, or no meaningful runnable RED`, `run proportionate functional or structural checks`.
- RDD switch (original `organicRoutingGuidanceRDDFragments`): `lsh review mode enable|disable|status`,
  `disabled/unmanaged`.

### Test: `TestOrganicConfiguredAgentReceivesRoutingGuidanceRealAgents`

Pins: a workspace-scoped `lsh install` for Claude Code delivers the ODD routing guidance and the review-mode switch
guidance as a Markdown section in the workspace's `.claude/CLAUDE.md`. Parallel. One row → subtest `markdown section`
(agent `claude-code`, path `.claude/CLAUDE.md`, in-home false), itself parallel. The original row type also has an
`inHome` flag whose branch is dead for this one row (root = home instead of workspace, plus a check that
`<workspace>/<path>` does not exist, Fatal `workspace-scoped install stranded a settings document the agent never loads
at <path> (stat err = <err>)`); keeping it is optional.
1. `workspace = t.TempDir()`, `home = t.TempDir()`; git runner in the workspace: `init --quiet --initial-branch=main .`
   (plain Fatal).
2. `runOrganicCommand(t, <package binary>, workspace, organicEnvironment(home), "install", "--agent", "claude-code",
   "--scope", "workspace", "--components", "permissions")`; error Fatal `install <agent>: <err>\nstdout:…\nstderr:…`.
3. Read `<workspace>/.claude/CLAUDE.md` (Fatal `configured agent <agent> received no routing guidance at <path>:
   <err>`). Each required fragment, then each RDD fragment, in order, must be contained (Fatal `routing guidance for
   <agent> omits <fragment %q>:\n<file>`).

---

## Dead code (defined, never used; drop, do not recreate)

Checked by grepping each identifier across the package (K9's files included) and `bench/`:
- Constants: `organicAgentTimeout` (4 min), `organicWithdrawalDeadline` (60 s), `organicReviewBindingPrefix`
  (`LSH_REVIEW_BINDING `), `organicStateValidating` (`validating`).
- Harness methods: `captureReviewerResultOrFail`, `runNamedReviewStart`, `lineageDigest`, `assertSingleReviewLineage`,
  `hasSDDArtifacts`, `writeRawReviewerResult`, `writeEvidence`.
- Functions: `organicNamedContinuation`, `organicActorToolCommand`, `organicReviewToolCommand`, `organicToolCommand`,
  `organicFinishChunk`, `requireOrganicExecutable`, `requireOrganicExecutableVersion`, `messageText`.
- Types: `openAIRequest`, `openAIMessage`, `organicValidationCheck`, `organicValidationResult`.
- The `fixed` branch of the limit source, and the unused projection fields listed in File 3.

## Stale proofs and comments (observations for the owner; the rewrite keeps the data as is)

Do not change these tests to "fix" them; refreshing them is a separate decision.
1. **`TestOrganicConfiguredAgentReceivesRoutingGuidanceRealAgents` fails today.** Run with `-tags real_agent_e2e` at the
   snapshot: install succeeds, but the test fails with `routing guidance for claude-code omits "Direct inline"`. Of
   the nine fragments, the installed `.claude/CLAUDE.md` holds `Organic Driven Development` (1), `lsh review mode
   enable|disable|status` (2) and `disabled/unmanaged` (2); the other six (`Direct inline`, `Delegated direct`, the
   three test-first sentences, `run proportionate functional or structural checks`) appear nowhere under
   `internal/assets` (the ODD rule no longer names "direct inline"/"delegated direct" routes; every change goes to a
   writer). Tags exclude it from every normal run, so the breakage is silent.
2. **`TestClaudeForkAndNamedReviewerToolBoundary` fails when its gate is opened**: the installed `claude` is
   `2.1.337 (Claude Code)`, so the version pin `2.1.289` fails (`Claude version = "2.1.337 (Claude Code)\n", <nil>; this
   proof requires 2.1.289`). Also, `reviewassets.InstallNativeAgents` now installs only `lsh-*` agents (see
   `tests-k9.md` File 8b), so the `review-risk` row names an agent that is no longer installed; the row then proves
   only that an unknown agent cannot read.
3. **`review finalize` no longer exists.** `TestOrganicTerminalAuthoritySurvivesWithdrawalAndReplaysWithoutEffect`
   expects `review finalize --cwd … --lineage organic-withdrawal` to fail; it fails with `unknown review command
   "finalize"` (exit 1), so that assertion is vacuous (the following authority-dir check still holds).
4. Comments that no longer match the code: `organic_runtime_real_agent_detection_test.go`'s package comment cites
   `internal/reviewtransaction` and `internal/sddstatus` using the same tag (no other Go file uses `real_agent_e2e`;
   `internal/sddstatus` is gone) and `agentInstallStep in internal/cli/run.go` (no such function now; only a comment in
   `internal/cli/protocol_probe_test.go:35` names it). `organic_runtime_test.go` says the guidance is "installed on all
   16 adapters" (now Claude only) and that the start result's `hint` is followed "verbatim" by the re-enable journey
   (no test reads it). `SYSTEMROOT` in the environment is Windows residue (harmless; kept). Do not carry these stale
   claims into new comments.
5. `docs/specs/prompts/go-embedded/lsh-odd-rules-literals.md:56` lists `"intent is ambiguous"` as a rule literal
   pinned at `organic_runtime_test.go:921`; the test asserts its **absence** from `review start` stderr, not its
   presence in a rule.

## References to these files elsewhere in the repo

`git grep` of the three basenames and of every test name outside `e2e/organicruntime` (no Go code, script or build file
reads these test files by path; `bench/` cites none of them):
- `docs/specs/go/test-triage.md:74` (the K8 row) and `docs/specs/go/test-triage.tsv` rows 17
  (claude_fork_comparison), 19 (organic_runtime_real_agent_detection), 20 (organic_runtime). Leave them for the triage
  owner.
- `docs/specs/go/tests-k9.md` lines 9, 24, 132-133, 785-788, 928-932, 934-935, 941-944, 980, 986-990: K9 points at
  `organic_runtime_test.go` (TestMain, `organicCommandContext` at `:2406`) and `claude_fork_comparison_test.go` (users
  of File 8a; ungated tests `TestClaudeForkComparisonRoutesCurrentTask` and
  `TestClaudeForkComparisonRoutesChildCompletion`). Update those paths to Files 1 and 7 in the same change, or leave
  K9's spec as a historical record; the test names stay valid either way.
- `docs/specs/prompts/go-embedded/lsh-odd-rules-literals.md:27, 56, 668, 791` cite `organic_runtime_test.go:567`,
  `:921`, `:573`, `:580` as where literals are pinned (`Organic Driven Development`, `intent is ambiguous`, `run
  proportionate functional or structural checks`, `lsh review mode enable|disable|status`). Update to File 8 (the three
  fragment literals) and File 5 (`intent is ambiguous`, `issue-1812-target-shape`).
- General mentions of the package, not of these files: `CLAUDE.md:39`, `docs/specs/go/agents.md:53`,
  `docs/specs/go/model.md:28`, `docs/specs/go/components-reviewassets.md:57` (test-only importers: still true, the new
  Files 7 import `agents`, `model`, `reviewassets`), `docs/research/prompt-inventory.md:1926` (K9's deleted
  `claude_subagent_tools_test.go`), `lsh/tasks/macos-only.md:23` (log).
- `docs/specs/prompts/core/review-ledger-contract.md:215` cites `staged_workspace_overlay_recovery_unavailable` only in
  `internal/cli` tests; File 5's hardening row 5 also pins that literal (not listed there; no update needed).

**Test names cited elsewhere:** only `TestClaudeForkComparisonRoutesCurrentTask` and
`TestClaudeForkComparisonRoutesChildCompletion`, in `docs/specs/go/tests-k9.md:786-787` and `:989-990`. No
`lsh/tasks/*.md`, `bench/`, `skills/` or `docs/specs/prompts/**` file cites a K8 test name. `LSH_CLAUDE_SUBAGENT_E2E`
and `2.1.289` also appear in K9's `claude_empty_tools_proof_test.go` (independent copies; keep both). Issue and PR
numbers in names and comments (#1666, #1807, #1832, #1812, #1771, #1801, #1877, #2394, #2586) are context only; the
subtest names that contain them are kept verbatim.

## Done criteria

1. The eight new files compile with the three originals deleted, with and without `-tags real_agent_e2e`; K9's
   `claude_scripted_api_test.go` and `claude_empty_tools_proof_test.go` compile unchanged (K9 still finds
   `organicCommandContext` and the TestMain), and no K9 declaration is redeclared.
2. `go test -count=1 ./e2e/organicruntime` passes with the same pass/skip set as the snapshot (16 pass, 2 skip);
   `go vet ./e2e/organicruntime` and `go vet -tags real_agent_e2e ./e2e/organicruntime` are clean;
   `internal/gofmtcheck` passes.
3. Counts: 18 test functions (File 4: 2, File 5: 6, File 6: 6, File 7: 3, File 8: 1) plus one `TestMain`; 23 subtests
   (4: 1 + 1; 5: 6 tier + 2 routes + 8 hardening; 7: 2 + 2; 8: 1).
4. The parallel/non-parallel split is as listed under "Gating"; the only skips are the `LSH_CLAUDE_SUBAGENT_E2E`/short
   gate (File 7) and the symlink-unavailable skip (File 5).
5. Journeys still drive the real built binary as a separate process; the actor and the provider-capture fake are still
   the re-executed test binary selected by TestMain from the env vars above; `LSH_ORGANIC_TEST_BINARY` still skips the
   build.
6. With the gate open or the tag set, the two stale proofs fail exactly as described under "Stale proofs" (same
   version pin, same fragments) until the owner decides to refresh them.
7. The citations in `docs/specs/prompts/go-embedded/lsh-odd-rules-literals.md` (and optionally `tests-k9.md`) point at
   the new files; the triage rows are left for the triage owner; no dead helper is recreated.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `e2e/organicruntime/claude_fork_comparison_test.go` | deleted; rewritten by this unit |
| `e2e/organicruntime/claude_subagent_tools_test.go` | deleted; rewritten in `tests-k9.md` |
| `e2e/organicruntime/organic_runtime_real_agent_detection_test.go` | deleted; rewritten by this unit |
| `e2e/organicruntime/organic_runtime_test.go` | deleted; rewritten by this unit |
| `internal/cli/protocol_probe_test.go` | deleted; rewritten as `internal/cli/testmain_test.go` (`tests-k24.md`) |
