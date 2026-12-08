# Package `internal/cli`, unit R9 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/cli`

Files of this unit (all `package cli`, no build tags): `review_capabilities.go`,
`review_run.go`, `review_stop_hook.go`, `review_stop_hook_verifier.go`. The
rest of the package is not part of the unit and must keep compiling against
it; section 4 lists what it and the tests rely on. Unit R8
(`docs/specs/go/cli-r8.md`) owns the shared review plumbing this unit uses
(flag sets, help, `encodeReviewJSON`).

## 1. Purpose

| Command | Entry point | What it does |
|---|---|---|
| `lsh review capabilities` | `RunReviewCapabilities` | prints the repository-independent negotiated provider surface and the binary's self-reported identity |
| `lsh review run` | `RunReviewRun` | drives one native review in one call by following only the provider's `next_transition`, and prints one `lsh.review-run/v1` document |
| `lsh review stop-hook` | `RunReviewStopHook` | Claude Code `SessionStart`/`Stop` hook: records a per-session baseline, and on Stop prints at most one blocking reminder (unverified high-risk declaration, unreviewed candidate, or both) |

`review_facade.go` dispatches `lsh review <verb>` to these entry points.
`capabilities` is a *negotiated* operation in the facade registry, so through
`RunReview` its errors come out as `lsh.review-integration.failure/v2`
envelopes (for example `lsh review capabilities extra` yields reason
`invalid_request`, `--contract x` yields `unsupported_contract`); that
wrapping belongs to the facade. Everything below is observed at the entry
points.

Dependencies (by function):

| Package | Used for |
|---|---|
| `internal/reviewtransaction` | gate and projection names; schema identity constants; `WithGitIdentityMemo`; `SnapshotBuilder.ResolveRepositoryRoot`; `ResolveRDDMode`; `UnsupportedAuthorityFilesystemError`; `DiscoverCompactStores` and `LoadContext`; `State{Approved,Escalated,Invalidated}` |
| `internal/components/filemerge` | `WriteFileAtomic` for the per-session record |
| `internal/guard` | `DeclaredHighRiskItem(text) (int, bool)` |
| `internal/model` | `AgentClaudeCode` (`claude-code`), the `--agent` default of `run` |
| standard library | `runtime/debug.ReadBuildInfo`, `os.Executable`, `crypto/sha256`, `sync`, `bufio`, `regexp` |

## 2. Commands

Usage layout, help handling, flag-error printing and the detached-boolean
hint are the shared rules of R8 §2.1. `--help` / `-h` before any positional
prints the usage (to stdout for `capabilities` and `run`, **to stderr for
`stop-hook`**) and returns `nil`.

### 2.1 `lsh review capabilities`

Details text:
`Report the repository-independent negotiated review provider surface and self-reported executable identity.`

| Flag | Default | Description |
|---|---|---|
| `--contract` | `lsh.review-integration/v2` | `review integration contract to negotiate` |

1. Parse / help. A positional →
   `reviewPreflightError("unexpected review capabilities argument \"<first>\"")`.
2. `--contract` must equal `lsh.review-integration/v2` exactly; otherwise the
   plain (not preflight-wrapped) error
   `unsupported review integration contract "<c>"; retry with lsh review capabilities --contract lsh.review-integration/v2`.
3. Build the document (3.1). Its errors are returned as is.
4. Print with `encodeReviewJSON`.

Output schema: `contracts/review-integration/v2/schemas/capabilities-v2.6.schema.json`
(`ReviewIntegrationCapabilitiesSchemaIDV26`). The whole document, exactly as
printed for package version `9.9.9`, build info `GoVersion go1.99`,
`Main.Version v9.9.9`, settings `vcs=git`, `vcs.revision=abc`,
`vcs.time=2026-01-01T00:00:00Z`, `vcs.modified=true`, and an executable file
whose bytes are `contract executable bytes`:

```json
{
  "schema": "lsh.review-integration.capabilities/v2.6",
  "contract": "lsh.review-integration/v2",
  "protocol": {"major": 2, "minor": 6},
  "package": {"name": "lsh", "version": "9.9.9", "release_channel": "stable"},
  "build": {
    "id": "sha256:ffec7e95561a0bd8f2ad66f4389d57f6dce417b299f3ae51d01b43a7a0e95a54",
    "go_version": "go1.99", "module_version": "v9.9.9", "vcs": "git",
    "vcs_revision": "abc", "vcs_time": "2026-01-01T00:00:00Z", "vcs_modified": "true"
  },
  "executable": {
    "sha256": "sha256:da8c30814ba8ca4952152a85b4399ddcc66c52256330abf6c2de67251bf2e365",
    "evidence": "self-reported", "verification": "compare-with-published-manifest"
  },
  "operations": ["review.capabilities", "review.repair", "review.start", "review.status", "review.validate"],
  "gates": ["post-apply", "pre-commit", "pre-push", "pre-pr", "release"],
  "projections": ["staged", "workspace"],
  "schemas": [
    "lsh.review-admitted-result/v2", "lsh.review-artifact-subject/v2",
    "lsh.review-authority-repair-assessment/v1", "lsh.review-authority-status/v1",
    "lsh.review-gate-request/v1", "lsh.review-integration.capabilities/v2.6",
    "lsh.review-integration.failure/v2", "lsh.review-integration.operation/v2",
    "lsh.review-integration.projection/v1", "lsh.review-integration.repair/v2",
    "lsh.review-integration.start/v4", "lsh.review-integration.status/v5",
    "lsh.review-receipt/v1", "lsh.review-result-artifact/v2",
    "lsh.review-targeted-validation-request/v1",
    "https://lsh.dev/schema/review/refuter/v1", "https://lsh.dev/schema/review/reviewer/v1",
    "https://lsh.dev/schema/review/validator/v1",
    "lsh.review-integration.status/v6", "lsh.review-integration.consent/v3",
    "lsh.review-intended-untracked-selection/v1",
    "lsh.review-integration.status/v7", "lsh.review-integration.status/v8"
  ],
  "features": {"mandatory": [ … ], "optional": [ … ]},
  "bootstrap": {
    "command": "lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition",
    "target_selector_variants": [
      {"target_type": "staged", "arguments": ["--projection", "staged"]},
      {"target_type": "base_ref", "arguments": ["--base-ref", "<ref>"]},
      {"target_type": "workspace_overlay_base_ref", "arguments": ["--workspace-overlay", "--base-ref", "<ref>"]},
      {"target_type": "workspace_overlay_base_tree", "arguments": ["--workspace-overlay", "--base-tree", "<tree>"]}
    ],
    "required_feature": "native_next_transition",
    "unsupported_outcome": "unsupported-capability",
    "parent_only": true
  },
  "compatibility": {
    "minimum_protocol_major": 2, "maximum_protocol_major": 2,
    "additive_minor_policy": "optional-fields-only",
    "unknown_mandatory": "reject", "unknown_optional": "ignore",
    "modes": ["compact-v2"]
  }
}
```

(shown compact; the real output is two-space indented, one value per line,
and ends with a newline. The schema list order is significant and is not
sorted.) The `operations` list is `reviewIntegrationOperationNames()` from
`review_operation_contract.go` (the registry's negotiated operations).

Features, in order, as `name: requires`; every one has `"supported": true`
and `requires` is always an array (`[]` when empty):

- mandatory: `compact_v2_authority: []`; `immutable_snapshot: []`;
  `repository_independent_capabilities: []`;
  `restart_safe_projection: [target_scoped_status]`;
  `target_scoped_status: [repository_independent_capabilities]`;
  `uniform_failure_envelope: [repository_independent_capabilities]`.
- optional: `base_ref_workspace_overlay: [immutable_snapshot, restart_safe_projection]`;
  `bounded_process_waits: [uniform_failure_envelope]`;
  `classified_authority_repair: [native_next_transition, uniform_failure_envelope]`;
  `native_frozen_candidate_context: [immutable_snapshot]`;
  `native_low_risk_verification: [compact_v2_authority]`;
  `native_next_transition: [target_scoped_status]`;
  `opaque_repository_context: [compact_v2_authority, native_next_transition]`;
  `provider_artifact_admission: [compact_v2_authority, native_frozen_candidate_context, opaque_repository_context]`;
  `provider_targeted_validation_request: [compact_v2_authority, native_next_transition]`;
  `recovered_correction_evidence: [compact_v2_authority, provider_targeted_validation_request]`;
  `risk_reasons: [repository_independent_capabilities]`;
  `scope_change_diagnostics: [uniform_failure_envelope]`;
  `start_agent_escalation: [risk_reasons]`;
  `start_lens_selection: [start_options_preflight]`;
  `start_options_preflight: [native_next_transition, start_agent_escalation, start_request_context]`;
  `start_request_context: [compact_v2_authority]`;
  `validating_result_reopen: [compact_v2_authority, provider_artifact_admission]`;
  `provider_bound_native_git_context: [native_frozen_candidate_context, opaque_repository_context, provider_artifact_admission]`;
  `provider_submission_descriptors: [native_next_transition, opaque_repository_context, provider_targeted_validation_request]`.

Each feature object's key order is `name`, `supported`, `requires`.

### 2.2 `lsh review run`

Details text:
``Drive one native review in one call: assess, then follow only the provider's next_transition (start, status, concurrent captures, acknowledge) and print one lsh.review-run/v1 JSON result. Consent is never answered here: a consent-required outcome carries the provider envelope unchanged; run the human's chosen invocation, then resume with --lineage.``

| Flag | Default | Description |
|---|---|---|
| `--cwd` | `.` | `repository path` |
| `--agent` | `claude-code` | `runtime identity carried on the lifecycle` |
| `--base-ref` | | `optional base revision for a committed-only review` |
| `--committed-only` (bool) | `false` | `acknowledge that --base-ref selects committed-only scope` |
| `--lenses` | | `lenses to select at START (comma separated)` |
| `--lenses-reason` | | `one-line reason for --lenses` |
| `--lineage` | | `resume an existing transaction (after the human ran the chosen consent invocation)` |
| `--escalate-item` | | `raise the candidate to high risk citing one item (1-6)` |
| `--escalate-reason` | | `one-line reason for --escalate-item` |
| `--consent` | | `refused: this command never answers consent` |

Refusals, in this order, all `reviewPreflightError`, nothing printed; `<h>` =
``; run `lsh review run --help` for the closed command form``:

1. Parse / help.
2. A positional → ``unexpected review run argument "<first>"<h>``.
3. `--consent` given (the exact word `--consent`, or `--consent=<v>` with
   `<v>` other than `false`/`0`, per `reviewFlagProvided` in
   `review_assess.go`), or its value non-empty →
   ``review run never answers consent: when it returns consent-required, show the provider envelope to the human, run the selected invocation yourself, then resume with `lsh review run --lineage <id>` ``
   (no trailing space in the real text).
4. `--base-ref` non-empty xor `--committed-only` →
   `--base-ref and --committed-only must be supplied together<h>`.
5. `--lenses` non-empty xor `--lenses-reason` non-empty →
   `--lenses and --lenses-reason must be supplied together<h>`.
6. `--escalate-item` non-empty xor `--escalate-reason` non-empty →
   `--escalate-item and --escalate-reason must be supplied together<h>`.
7. `--lineage` with `--lenses` or `--escalate-item` →
   `--lenses and --escalate-item apply to a fresh review; an existing lineage keeps its frozen choices<h>`.

Values are used as given (not trimmed). After the refusals the runner always
prints one `ReviewRunResult` with `encodeReviewJSON` and returns the write
error; **every outcome, `blocked` included, exits 0**.

#### 2.2.1 Output: `lsh.review-run/v1`

No published schema file. Key order:

| Key | When |
|---|---|
| `schema` | always `lsh.review-run/v1` |
| `outcome` | always; one of `closed`, `not-due`, `consent-required`, `input-required`, `selection-required`, `stopped`, `repeated-capture`, `handoff`, `transition-limit`, `blocked`, `binding-drift` |
| `reason_code` | omitted when empty |
| `message` | omitted when empty |
| `lineage_id` | omitted when empty |
| `target_identity` | omitted when empty |
| `result` | omitted when empty; the deciding provider output |
| `failures` | omitted when empty; `[{"operation":<verb>,"cause":<text>}]` |
| `steps` | always present, `null` when no operation ran (never in practice: the first call always runs) — `[{"operation":<verb>,"elapsed_ms":<int>,"failed":true?}]`, `failed` omitted when false |

`result` / `message` come from the deciding output: surrounding blanks are
trimmed; when the rest is valid JSON it becomes `result` (re-encoded inside
the indented document: compacted and re-indented, HTML characters escaped,
so it is equal as a value but not byte-identical — pinned as-is); otherwise,
when non-empty, the text becomes `message`. For `blocked` with an error, the
error's text replaces `message`. `lineage_id`, `target_identity`, `steps` and
`failures` are the runner's state at the end.

### 2.3 `lsh review stop-hook`

Details text:
`Read one Claude Code hook payload from stdin (SessionStart or Stop). On SessionStart, record the repository's current unreviewed-candidate identity as this session's baseline, with no output. On Stop, when receipt-driven development is enabled and the repository holds a candidate the session did not start with, print one reminder that routes the agent through the selectorless STATUS preflight before it reports completion. Every other case -- including an unrecognized hook_event_name -- is silent, and this command never runs review start itself.`

| Flag | Default | Description |
|---|---|---|
| `--agent` | | `required; generated active runtime identity (only claude-code is accepted today)` |
| `--cwd` | | `optional; overrides the hook payload's cwd` |

The flag set writes usage and parse errors to **stderr**; stdout carries only
the one Stop decision. `RunReviewStopHook(args, stdout)` reads `os.Stdin` and
writes diagnostics to `os.Stderr`; `runReviewStopHook(args, stdin, stdout, stderr)`
is the injectable form.

1. Parse / help. A positional →
   `reviewPreflightError("unexpected review stop-hook argument \"<first>\"")`.
2. `--agent` trimmed must be exactly `claude-code`, else
   `reviewPreflightError("review stop-hook requires --agent to be claude-code; got \"<trimmed>\"")`.
3. Read stdin up to 1 MiB (`1 << 20` bytes; longer input is silently
   truncated, which normally makes it invalid JSON). A read error →
   `review stop-hook: read hook payload: <err>`. Decode as JSON; failure
   (empty stdin included) → `review stop-hook: decode hook payload: <err>`
   (non-zero exit; pinned as-is). Unknown members are ignored.
4. Repository = trimmed `--cwd`, else trimmed payload `cwd`.
5. Dispatch on `hook_event_name` (exact, case-sensitive): `SessionStart`
   (3.4), `Stop` (3.5); anything else → `nil`, no output, no write.

Payload members read:

```json
{"session_id": "abc-123", "transcript_path": "/path/t.jsonl", "cwd": "/repo",
 "hook_event_name": "Stop", "stop_hook_active": false}
```

## 3. Rules

### 3.1 Capabilities identity

`buildReviewCapabilities` (in order; each error returned unwrapped unless
stated):

1. Package version = `AppVersion` (package variable of `run.go`) trimmed;
   empty → `lsh package version is unavailable`.
2. Build identity:
   - start with `go_version` = `runtime.Version()`, `vcs_modified` =
     `unknown`, the rest empty;
   - call the package variable `reviewCapabilitiesBuildInfoReader` (default
     `debug.ReadBuildInfo`). When it reports ok with non-nil info: a
     non-blank `GoVersion` replaces `go_version` (kept verbatim);
     `module_version` = `Main.Version` (may be empty); settings `vcs`,
     `vcs.revision`, `vcs.time` copy their values; `vcs.modified` must be
     exactly `true` or `false`, else
     `invalid vcs.modified build setting "<v>"`; other settings are ignored;
     a later duplicate setting wins;
   - a blank `go_version` → `Go build version is unavailable`;
   - `id` = `"sha256:"` + lowercase hex of SHA-256 over the bytes
     `lsh.review-build-identity/v1`, one NUL byte, then the compact JSON
     (`encoding/json`, HTML escaping on) of an object with keys in this
     order: `package_version` (the trimmed version), `go_version`,
     `module_version`, `vcs`, `vcs_revision`, `vcs_time`, `vcs_modified`.
3. Executable digest: path from the package variable
   `reviewCapabilitiesExecutablePath` (default `os.Executable`, not
   symlink-resolved); `"sha256:"` + lowercase hex of SHA-256 of the file's
   bytes. Errors: `resolve lsh executable: %w`, `open lsh executable: %w`,
   `hash lsh executable: %w`.
4. Static surface (2.1) + `package` `{name "lsh", version, release_channel}` +
   `build` + `executable {sha256, "self-reported", "compare-with-published-manifest"}`.
5. `Validate()`; failure → `validate review capabilities: %w`.

Release channel of a version: `development` when the version is exactly
`dev` or contains `devel` in any letter case; otherwise `prerelease` when it
contains `-`; otherwise `stable`.

`ReviewCapabilitiesResult.Validate()`, first failure wins:

1. schema, contract, protocol, operations, gates, projections, schemas,
   mandatory features, optional features or compatibility differ from the
   static surface (deep equality: `requires: []` and `requires: null` are
   different) → `capability surface does not match the negotiated contract`;
2. a non-nil bootstrap different from the static one →
   `capability bootstrap does not match the negotiated contract` (a nil
   bootstrap is accepted);
3. package name not `lsh`, blank version, or channel not the one derived from
   the version → `capability package identity is invalid`;
4. blank go version, `vcs_modified` not `true`/`false`/`unknown`, or `id`
   not equal to the digest recomputed from the package version and build
   fields → `capability build identity is invalid`;
5. executable digest not `validReviewCapabilitySHA256`, evidence not
   `self-reported`, or verification not `compare-with-published-manifest` →
   `capability executable identity is invalid`;
6. dependency check over mandatory then optional features: a blank name or
   nil `requires` → `capability feature is incomplete`; a repeated name →
   `duplicate capability feature "<n>"`; then a `requires` entry naming no
   listed feature → `capability feature "<n>" requires unknown feature "<d>"`.

`validReviewCapabilitySHA256(v)`: `v` starts with `sha256:`, is exactly 71
bytes long, and the 64 characters after the prefix decode as hex (upper case
accepted; pinned as-is).

### 3.2 `review run` driving

All provider operations go through the package variable `reviewRunDispatch`
(`func(ctx, args) (stdout bytes, error)`; default: run `RunReview(args, buffer)`
in process, assigned in an `init` function to avoid an initialization cycle).
Every call is recorded as a step named after `args[0]`. Arguments use the
`--name=value` form shown.

**Start of the run.**

- Without `--lineage`: call
  `assess --cwd=<cwd> --agent=<agent> --json=true` + (`--base-ref=<ref> --committed-only=true`
  when a base ref was given) + (`--escalate-item=<i> --escalate-reason=<r>`
  when given).
  - An error, an undecodable output, or a `schema` other than
    `lsh.review-assessment/v1` → `blocked` (with the error text as message
    when there is an error; the raw output as result/message otherwise).
  - `review_due` false → `not-due`, `reason_code` = `review_due_reason`,
    `result` = the assessment.
  - due without `next_transition` → `blocked`, message
    `assessment is due but returned no next_transition`.
  - any argument of that transition without a `token` → `blocked`,
    `assessment next_transition carries an argument without a token`.
  - Otherwise call `status` + the tokens verbatim (+
    `--lenses=<l> --lenses-reason=<r>` when given).
- With `--lineage`: call the *bound status*:
  `status --cwd=<cwd> --contract=lsh.review-integration/v2 --agent=<agent> --next-transition=true --lineage=<lineage>`
  + (`--base-ref=<ref> --committed-only=true` when a base ref was given). The
  lineage known at the time of the call is used.

**Transition loop**, at most 24 iterations over the latest output ("details")
and error; when the limit is reached the outcome is `transition-limit` with
the last details. Each iteration:

1. An error whose output is not valid JSON (after trimming) → `blocked`
   (error text as message).
2. Output not decodable as a JSON object → `blocked` with the decode error.
3. An error (with a JSON output), or `schema` =
   `lsh.review-integration.failure/v2` → `blocked`, `result` = the output,
   message = the error text when there is one.
4. `schema` = `lsh.review-integration.consent/v3` or `action` =
   `consent_required` → `consent-required`; `target_identity` = the
   envelope's; message
   ``nothing was persisted and no lineage exists yet: run the human's chosen invocation, then resume with `lsh review run --lineage <lineage_id from its output>` ``
   (no trailing space).
5. Offered lineage = top-level `lineage_id`, else `authority.lineage_id`.
   Non-empty and different from an already bound lineage →
   `binding-drift`; otherwise it becomes the bound lineage. A non-empty
   `target_identity` different from an already bound one → `binding-drift`;
   otherwise it is bound.
6. No `next_transition` → `blocked`, `provider returned no next_transition`.
7. By `next_transition.kind`:
   - `stop` → `stopped`, `reason_code` = the transition's `reason_code`.
   - `execute`: no `execute` body → `blocked`,
     `execute transition has no execute body`. When an argument lacks a
     token, or the operation is not one the registry maps to a command verb
     (`reviewTransitionCommandVerb`) → `handoff`. Then by operation:
     - `review.start`: when a START already ran in this run or a lineage is
       bound → `handoff`; otherwise mark started and call `<verb>` + tokens.
     - `review.status`: call `<verb>` + tokens.
     - `review.acknowledge-approved`: lineage or target not bound →
       `blocked`, `acknowledgement offered before a lineage and target were bound`.
       Otherwise call `<verb>` + tokens; the output must decode with schema
       `lsh.review-acknowledged/v1`, `authority` `burned`, and the bound
       lineage and target, and the call must not fail → `closed` with the
       acknowledgement as `result`; else `blocked` with that output and error.
     - any other operation → `handoff`.
   - `collect`: a `correction_request`, no `collect` body, or no inputs →
     `input-required`. Each input, in order, by `capture_operation`:
     - `review.capture-result`, `review.capture-refuter`,
       `review.capture-validation`: a slot; its tokens must all be present
       and non-empty in number, else `handoff`; verb from
       `reviewNativeCaptureVerb`; slot key = operation + NUL + tokens joined
       by NUL;
     - `review.capture-correction-plan`, `review.capture-unachievable` →
       `input-required`;
     - starting with `external.select_` → `selection-required`;
     - anything else → `handoff`.
     Then: a key repeated within this transition, or a key already
     exhausted, → `repeated-capture`. Otherwise all slots run
     **concurrently** (one goroutine each through `reviewRunDispatch`, all
     joined before continuing). Afterwards, in slot order: a step with the
     slot's own elapsed time; *failed* = the call errored or printed a
     `lsh.review-integration.failure/v2` envelope; a failure adds
     `{operation, cause}` where cause = the error text, else the trimmed
     output, cut to 500 bytes plus `...` when longer; the key becomes
     "failed once" when it failed and had no history, and "exhausted"
     otherwise (a success also exhausts its key, so an identical slot
     offered again yields `repeated-capture`; a failed slot is launched at
     most twice). A successful output's `status_continuation` is remembered
     (the last one in slot order wins). The next call is `status` + that
     continuation's tokens when its operation is `review.status` and all its
     arguments carry tokens; otherwise the bound status.
   - any other kind → `blocked`, `unknown next_transition kind "<k>"`.

The runner never answers consent, never invents or rebuilds a token, and
never retries a failed capture by itself.

### 3.3 Stop-hook candidate resolution (shared by SessionStart and Stop)

Yields *(root, target identity, status, ok)* or an error:

1. Empty repository path → not ok.
2. `SnapshotBuilder{Repo}.ResolveRepositoryRoot` fails (not a git work tree,
   missing path) → not ok. Never initializes a repository.
3. Global review mode (`readGlobalRDDMode`, `review_mode.go`) error →
   `review stop-hook: read global review mode: %w`.
4. `reviewtransaction.ResolveRDDMode(ctx, root, global)`: an
   `UnsupportedAuthorityFilesystemError` in the chain → not ok; other error →
   `review stop-hook: resolve review mode: %w`; mode not enabled → not ok.
5. `runReviewStatus(ctx, ["--cwd", root, "--contract", "lsh.review-integration/v2", "--agent", <agent>, "--next-transition"], buffer)`
   (called directly, not through `RunReview`): unsupported filesystem → not
   ok; other error → `review stop-hook: review status: %w`; undecodable
   output → `review stop-hook: decode review status: %w`.
6. ok with the status's `target_identity` (possibly empty).

### 3.4 SessionStart

Resolve (3.3); error returned; not ok → silent. Otherwise record the
baseline: when the session id matches `^[A-Za-z0-9._-]{1,128}$`, read the
record (3.6), set `schema` and `baseline_target_identity` (= the target
identity, even when empty, which then drops it from the JSON), keep the
other members, and write it; failure →
`review stop-hook: record baseline: %w`. Never prints anything.

### 3.5 Stop

1. `stop_hook_active` true → silent, nothing read or written.
2. Review reminder into a buffer (below); an error there is returned and
   **nothing is printed** (the verifier reminder is suppressed too).
3. Verifier reminder from `transcript_path` (3.7).
4. Output merging (`writeStopHookOutput(stdout, verifier, review)`):
   - no verifier reminder → the review buffer is written as is (empty or one
     line);
   - verifier only → one line `{"decision":"block","reason":"<verifier>"}`;
   - both → the review JSON is decoded into a string map, `reason` becomes
     `<verifier>` + blank line + the review reason, and the map is encoded
     (keys sorted: `decision`, `reason`, `schema`) as one line. A review text
     that is not a JSON object of strings is returned as a decode error.
   All JSON here uses `encoding/json` (HTML escaping on); lines end with a
   newline.
5. When a review reminder was printed, record it (3.6) **after** the write;
   a record error is returned (the reminder has already been printed).

**Review reminder** (written only when every condition holds):

1. Resolve (3.3); not ok → none.
2. The status's `next_transition` is kind `execute` with operation
   `review.start`; otherwise none.
3. Due check (`reviewStopHookReviewDue`): run `RunReviewAssess` in process
   with `--cwd <root> --json` + `--agent <agent>` (when non-blank) + 
   `--base-ref <ref> --committed-only` when the offered START's arguments
   carry a non-blank `base-ref` and `committed-only` = `true`. An error
   containing `has no pending changes` → not due; any other error or an
   undecodable output → due (fail closed); `review_due` true → due;
   `review_due_reason` `passive` or `already_reviewed` → due only when some
   compact store of the root loads with a state other than approved,
   escalated or invalidated (unreadable stores and discovery errors count as
   not in flight); anything else → not due.
4. With a valid session id: read the record (`os.UserHomeDir()` must
   resolve, else `resolve user home directory: %w`; a read error other than
   not-exist is returned). Silent when the recorded baseline or the recorded
   reminded target is non-empty and equals the target identity. Then, when
   the root holds a consent-stale marker (`readReviewConsentStaleMarker`,
   `review_start_target_evidence.go`) refused less than 15 minutes ago and
   the recorded `last_seen_target_identity` differs from the target, store
   the target as last seen (errors returned) and stay silent. A marker read
   error is ignored.
5. Print one line:
   `{"schema":"lsh.review-stop-hook/v1","decision":"block","reason":"<text>"}`
   where `<text>` is six lines joined by `\n` (no trailing newline):

```text
Receipt-driven development is enabled for this repository, and it holds an unreviewed candidate (target_identity <target>).
By the review contract entry rule, you must run the selectorless STATUS preflight below and route only from its returned next_transition before reporting completion; never infer a command from prose or a stale reply.
Run: lsh review status --cwd <root> --contract lsh.review-integration/v2 --agent <agent> --next-transition
STATUS returned this exact provider-issued START (carrying --consent=relay); run it unchanged: <execute.command of the offered START>
If that START returns a consent envelope, relay it to the human losslessly and never answer it on the human's behalf.
This hook never runs review start itself, and it reminds once per session and candidate.
```

An invalid or empty session id skips step 4 entirely: the reminder is
printed every time and nothing is recorded.

### 3.6 Per-session record

Path: `<os.UserHomeDir()>/.lsh/review-stop-hook/v1/<session_id>.json`. It
follows `HOME` only — not the package's `osUserHomeDir` variable and not
`LSH_HOME` (pinned as-is). Only written for a session id matching
`^[A-Za-z0-9._-]{1,128}$`.

```json
{"schema":"lsh.review-stop-hook-reminder/v1","target_identity":"<last reminded>","baseline_target_identity":"<SessionStart>","last_seen_target_identity":"<quiet window>"}
```

The three identity members are omitted when empty. Reading: a missing file
is "no record"; a file that is not valid JSON is also "no record" (it is
overwritten); any other read error is returned. Writing: parent directories
created with mode 0755, compact JSON without a trailing newline, written
atomically with mode 0644 through `filemerge.WriteFileAtomic`; each writer
changes only its own member (plus `schema`) and keeps the others. The
reminder recorder re-checks the baseline/target match before writing and
skips the write when it matches. The last-seen writer skips the write when
the value is unchanged.

### 3.7 Verifier reminder

From the transcript at `transcript_path` (empty path or unopenable file → no
reminder). Each line (up to 16 MiB; the scan stops silently at a longer line
or a read error, keeping what was gathered) is decoded as
`{type, isSidechain, message: {content}}`; undecodable lines and sidechain
entries are skipped.

- `user` entries whose content is a JSON string, or an array with at least
  one `{"type":"text"}` part, start a new prompt: the final text is cleared
  and "attempted" reset. Tool-result-only user entries do not.
- `assistant` entries whose content decodes as an array of parts: the
  `text` parts are concatenated; when the concatenation is non-empty it
  replaces the final text; a `tool_use` part named `Agent` or `Task` with
  input `subagent_type` exactly `lsh-verify` sets "attempted".

At the end: no reminder when attempted, when the final text is empty, or
when `guard.DeclaredHighRiskItem(final text)` finds nothing. That function
matches `Risk:` + optional blanks + `item` + blanks + a digit `1`–`6` not
followed by another digit, at the start of a line (optionally after a list
bullet `-`, `*` or `+`) or after `.`, `!` or `?` plus blanks; the first match
wins. Otherwise the reminder is, with `<n>` the item:

```text
Verification reminder: your final message declares `Risk: item <n>`, but no independent verifier was launched for this prompt. Now launch `lsh-verify` with the `Risk: item <n>` line in its prompt. A user's visual or manual approval does not replace technical verification. If verification is unavailable, report the missing proof and do not claim the change complete.
```

### 3.8 Files, locks, environment

| Path | Access |
|---|---|
| the running executable (`os.Executable`) | read in full by `capabilities` |
| `<HOME>/.lsh/review-stop-hook/v1/<session>.json` | read/written by the stop hook |
| the transcript file | read by the stop hook |
| review mode files, the repository's review store, consent-stale marker | read by the stop hook through other units |
| repository review authority | written only through the operations `review run` dispatches |

No locks are taken by this unit. Environment: `HOME` (stop-hook record;
global review mode through `review_mode.go`), `PATH` (`git` inside
`reviewtransaction`). No network access.

## 4. Seam

Built with a `go/types` scan of the module (identifiers defined in the unit
and used elsewhere, and the reverse): 86 entries in 4.1 (including struct
fields and methods), 73 in 4.2. No package outside `internal/cli` uses an
identifier of this unit; `internal/app` reaches it only through
`cli.RunReview`.

### 4.1 Identifiers the unit defines and others use

Used by other production files (keep name, type and value):

```go
const ReviewIntegrationContractV2 = "lsh.review-integration/v2" // ~18 files
func validateReviewIntegrationContract(contract string) error      // review_facade.go, review_operation_contract.go, review_repair.go (R8)
func validReviewCapabilitySHA256(value string) bool                // review_consent_contract.go, review_facade.go, review_operation_contract.go, review_repair.go, review_status_contract.go, review_start_contract.go
const reviewNextTransitionRefreshCommand = "lsh review status --cwd <repo> --contract lsh.review-integration/v2 --next-transition"
//   review_lens_context.go, review_facade.go, review_capture_unachievable.go, review_artifact.go
const (
	reviewRefuterSchemaID   = "https://lsh.dev/schema/review/refuter/v1"   // review_next_transition.go, review_status_contract.go
	reviewReviewerSchemaID  = "https://lsh.dev/schema/review/reviewer/v1"  // review_next_transition.go
	reviewValidatorSchemaID = "https://lsh.dev/schema/review/validator/v1" // review_next_transition.go, review_status_contract.go
)
func RunReviewCapabilities(args []string, stdout io.Writer) error // review_facade.go
func RunReviewRun(args []string, stdout io.Writer) error          // review_facade.go
func RunReviewStopHook(args []string, stdout io.Writer) error     // review_facade.go
```

Used by tests (keep them; several are reassigned):

```go
const ReviewIntegrationCapabilitiesSchemaV2   = "lsh.review-integration.capabilities/v2"
const ReviewIntegrationCapabilitiesSchemaIDV2 = "https://lsh.dev/contracts/review-integration/v2/schemas/capabilities.schema.json"
// …V21/IDV21 … V26/IDV26: "lsh.review-integration.capabilities/v2.<n>" and
// "https://lsh.dev/contracts/review-integration/v2/schemas/capabilities-v2.<n>.schema.json", n = 1..6
var reviewCapabilitiesBuildInfoReader = debug.ReadBuildInfo // func() (*debug.BuildInfo, bool); REASSIGNED BY TESTS
var reviewCapabilitiesExecutablePath = os.Executable        // func() (string, error); REASSIGNED BY TESTS
type ReviewCapabilitiesResult struct {
	Schema        string                          `json:"schema"`
	Contract      string                          `json:"contract"`
	Protocol      ReviewCapabilitiesProtocol      `json:"protocol"`
	Package       ReviewCapabilitiesPackage       `json:"package"`
	Build         ReviewCapabilitiesBuild         `json:"build"`
	Executable    ReviewCapabilitiesExecutable    `json:"executable"`
	Operations    []string                        `json:"operations"`
	Gates         []string                        `json:"gates"`
	Projections   []string                        `json:"projections"`
	Schemas       []string                        `json:"schemas"`
	Features      ReviewCapabilitiesFeatures      `json:"features"`
	Bootstrap     *ReviewCapabilitiesBootstrap    `json:"bootstrap,omitempty"`
	Compatibility ReviewCapabilitiesCompatibility `json:"compatibility"`
}
func (result ReviewCapabilitiesResult) Validate() error // 3.1
type ReviewCapabilitiesProtocol struct{ Major, Minor int }            // json major, minor; comparable with ==
type ReviewCapabilitiesPackage struct{ Name, Version, ReleaseChannel string } // name, version, release_channel
type ReviewCapabilitiesBuild struct{ ID, GoVersion, ModuleVersion, VCS, VCSRevision, VCSTime, VCSModified string }
//   json: id, go_version, module_version, vcs, vcs_revision, vcs_time, vcs_modified
type ReviewCapabilitiesExecutable struct{ SHA256, Evidence, Verification string } // sha256, evidence, verification
type ReviewCapabilityFeature struct {
	Name      string   `json:"name"`
	Supported bool     `json:"supported"`
	Requires  []string `json:"requires"`
}
type ReviewCapabilitiesFeatures struct{ Mandatory, Optional []ReviewCapabilityFeature } // mandatory, optional
type ReviewCapabilitiesBootstrap struct {
	Command                string                             `json:"command"`
	TargetSelectorVariants []ReviewCapabilitiesTargetSelector `json:"target_selector_variants"`
	RequiredFeature        string                             `json:"required_feature"`
	UnsupportedOutcome     string                             `json:"unsupported_outcome"`
	ParentOnly             bool                               `json:"parent_only"`
}
type ReviewCapabilitiesTargetSelector struct{ TargetType string; Arguments []string } // target_type, arguments
type ReviewCapabilitiesCompatibility struct {
	MinimumProtocolMajor, MaximumProtocolMajor int      // minimum_protocol_major, maximum_protocol_major
	AdditiveMinorPolicy, UnknownMandatory, UnknownOptional string // additive_minor_policy, unknown_mandatory, unknown_optional
	Modes []string                                      // modes
}
func buildReviewCapabilities() (ReviewCapabilitiesResult, error)
func reviewCapabilitiesStaticSurface() ReviewCapabilitiesResult
func reviewCapabilitiesBuildIdentity(packageVersion string) (ReviewCapabilitiesBuild, error)

const ReviewRunSchema = "lsh.review-run/v1" // also the only production literal of this identity (4.5)
const reviewRunTransitionLimit = 24
var reviewRunDispatch func(context.Context, []string) ([]byte, error) // REASSIGNED BY TESTS; default set in init
type ReviewRunResult struct {
	Schema         string             `json:"schema"`
	Outcome        string             `json:"outcome"`
	ReasonCode     string             `json:"reason_code,omitempty"`
	Message        string             `json:"message,omitempty"`
	LineageID      string             `json:"lineage_id,omitempty"`
	TargetIdentity string             `json:"target_identity,omitempty"`
	Result         json.RawMessage    `json:"result,omitempty"`
	Failures       []reviewRunFailure `json:"failures,omitempty"`
	Steps          []reviewRunStep    `json:"steps"`
}
type reviewRunFailure struct{ Operation, Cause string } // operation, cause
type reviewRunStep struct {
	Operation string `json:"operation"`
	ElapsedMS int64  `json:"elapsed_ms"`
	Failed    bool   `json:"failed,omitempty"`
}
type reviewRunEnvelope struct { /* decode view: schema, action, lineage_id, target_identity, authority.lineage_id, next_transition, status_continuation */ }

const reviewStopHookSchema = "lsh.review-stop-hook/v1"
const reviewStopHookReminderSchema = "lsh.review-stop-hook-reminder/v1"
type reviewStopHookPayload struct{ SessionID, TranscriptPath, Cwd, HookEventName string; StopHookActive bool }
//   json: session_id, transcript_path, cwd, hook_event_name, stop_hook_active
type reviewStopHookOutput struct{ Schema, Decision, Reason string } // schema, decision, reason
type reviewStopHookReminderRecord struct{ Schema, TargetIdentity, BaselineTargetIdentity, LastSeenTargetIdentity string }
//   json: schema, target_identity,omitempty, baseline_target_identity,omitempty, last_seen_target_identity,omitempty
func runReviewStopHook(args []string, stdin io.Reader, stdout, stderr io.Writer) error
func reviewStopHookAuthorityUnsupported(err error) bool
func writeStopHookOutput(stdout io.Writer, verifier, review string) error // 3.5 step 4
```

Struct fields read by tests keep their names, types and tags (all fields of
the types above; tests construct `ReviewCapabilitiesResult` values, mutate
`Package`, `Build`, `Executable`, `Features`, `Bootstrap`, and decode
`ReviewRunResult`, `reviewStopHookOutput` and `reviewStopHookReminderRecord`).

Not used outside the unit (free to change, but must not collide with 4.2 or
4.4): `reviewCapabilitiesBuildDigest`, `reviewCapabilitiesExecutableDigest`,
`reviewReleaseChannel`, `validateReviewCapabilityDependencies`, the
`reviewRun…` outcome constants, `reviewRunCauseLimit`, `reviewRunCause`,
`reviewRunTokens`, `reviewRunner` and its methods, `reviewRunIsFailure`,
`reviewRunHasEnvelope`, `maxReviewStopHookPayloadBytes`,
`reviewStopHookSessionIDPattern`, `runReviewStopHookSessionStart`,
`runReviewStopHookStop`, `runReviewStopHookReviewReminder`,
`reviewStopHookResolveTargetIdentity`, `reviewStopHookReasonText`,
`reviewStopHookRecordPath`, `readReviewStopHookRecord`,
`recordReviewStopHookBaseline`, `recordReviewStopHookLastSeen`,
`recordReviewStopHookReminder`, `reviewStopHookReviewDue`,
`reviewStopHookLiveReviewInFlight`, `reviewStopHookAssessSelectors`,
`reviewStopHookEmptyCommittedRange`, `maxTranscriptLineBytes`,
`verifierSettleReminderText`, `transcriptEntry`, `transcriptPart`,
`verifierSettleReminder`, `isPromptContent`.

### 4.2 Identifiers the unit uses from the rest of `internal/cli`

Do not redefine these.

| Identifier | Defined in | Use |
|---|---|---|
| `newReviewFlagSet`, `parseReviewFlags`, `reviewHelpRequested`, `encodeReviewJSON` | `review.go` (R8) | flag sets, help, output |
| `ReviewIntegrationRepairSchemaV2` | `review_repair.go` (R8) | schema list |
| `reviewPreflightError` | `review_operation_contract.go` | typed refusals |
| `reviewIntegrationOperationNames` | `review_operation_contract.go` | `func() []string`; `operations` |
| `ReviewIntegrationFailureSchemaV2` (`lsh.review-integration.failure/v2`), `ReviewIntegrationOperationSchemaV2` | `review_operation_contract.go` | schema list; failure detection |
| `ReviewIntegrationProjectionSchema`, `ReviewIntegrationStatusSchemaV5`…`V8`, `ReviewTargetStatusResult` | `review_status_contract.go` | schema list; stop-hook status decode |
| `ReviewIntegrationStartSchema` | `review_start_contract.go` | schema list |
| `ReviewIntegrationConsentSchemaV3`, `reviewConsentActionRequired` (`consent_required`) | `review_consent_contract.go` | schema list; consent detection |
| `reviewResultArtifactSchema` | `review_artifact.go` | schema list |
| `reviewIntendedUntrackedSelectionSchema` | `review_intended_untracked.go` | schema list |
| `AppVersion` | `run.go` | package version (a `var`, tests reassign it) |
| `RunReview` | `review_facade.go` | default dispatcher of `review run` |
| `runReviewStatus` | `review_facade.go` | `func(ctx, args, io.Writer) error`; stop-hook status |
| `reviewFlagProvided`, `RunReviewAssess`, `ReviewAssessmentResult`, `ReviewAssessmentSchema`, `reviewAssessDueReasonPassive`, `reviewAssessDueReasonAlreadyReviewed` | `review_assess.go` | consent flag detection; assess |
| `ReviewNextTransition`, `ReviewTransitionExecution`, `ReviewTransitionArgument` (`Name`, `Value`, `Token`), `reviewNextTransitionStop`/`Execute`/`Collect`, `reviewTransitionCommandVerb`, `reviewNativeCaptureVerb`, `reviewCaptureResultCaptureOperation`, `reviewCaptureRefuterCaptureOperation`, `reviewCaptureValidationCaptureOperation` | `review_next_transition.go` | transition decoding and routing |
| `reviewCaptureCorrectionPlanOperation` | `review_correction_plan_capture.go` | collect routing |
| `reviewCaptureUnachievableCaptureOperation` | `review_capture_unachievable.go` | collect routing |
| `reviewAcknowledgedResult`, `reviewAcknowledgedSchema` | `review_last_event_closure.go` | `closed` check |
| `readGlobalRDDMode` | `review_mode.go` | stop-hook mode |
| `readReviewConsentStaleMarker`, `reviewConsentStaleMarkerWindow` (15 min) | `review_start_target_evidence.go` | quiet window |

### 4.3 File names and build tags

No build constraints or platform suffixes. Keep the file names: the refusal
baseline is keyed by file (4.5), and `review_named_continuation_test.go`
reports by file.

### 4.4 Names declared by test files

Same list as `docs/specs/go/cli-r8.md` §4.4 (the two units share their test
neighbourhood); in particular `reviewStopHookFakeIdentity`,
`reviewStopHookStateFile`, `reviewStopHookTestPayload`,
`reviewStopHookTestSessionStartPayload`, `runReviewStopHookSessionStartTest`,
`decodeReviewStopHookResult`, `enableReviewStopHookRDD`,
`stageReviewStopHookCandidate`, `runStopWithTranscript`, `writeTranscript`,
`assistantAgent`, `assistantText`, `userPrompt`, `fakeReviewProvider`,
`dueAssessment`, `collectFlow`, `collectTransition`, `executeTransition`,
`statusEnvelope`, `t0`, `tokenArgs`, `stubReviewCapabilityIdentity`,
`capabilityFixtureExecutable`, `findCapabilityForbiddenField`,
`validateReviewCapabilitiesSchema`, `reviewStartInputCapabilityFeatures`,
`reviewStartLensSelectionCapabilityFeature`,
`reviewStartOptionsPreflightCapabilityFeature`, every name starting with
`contractR9`/`contractR8`, and every `Test…` name. Non-test code must not
declare them; `go vet ./internal/cli` reports any collision.

### 4.5 Source-scanning tests and baselines

- **`.deadcode-baseline.txt`** names nothing in these files. The default
  `reviewRunDispatch` must stay assigned from production code (an `init` is
  fine), and `buildReviewCapabilities`, `reviewCapabilitiesStaticSurface`,
  `reviewCapabilitiesBuildIdentity`, `runReviewStopHook`,
  `writeStopHookOutput` and `reviewStopHookAuthorityUnsupported` must stay
  reachable from `main`.
- **Refusal ratchet** (rules in `docs/specs/go/cli-c4.md` §4.5). Frozen
  entries for `review_capabilities.go`, each a literal message of an
  `errors.New`/`fmt.Errorf` site in that file, exactly:
  `Go build version is unavailable`; `capability build identity is invalid`;
  `capability executable identity is invalid`;
  `capability feature %q requires unknown feature %q`;
  `capability feature is incomplete`; `capability package identity is invalid`;
  `duplicate capability feature %q`; `invalid vcs.modified build setting %q`;
  `unexpected review capabilities argument %q`. No entries for the other
  three files.
  `refusal:by-design` markers today: `review_capabilities.go` the two
  "does not match the negotiated contract" refusals (world-action);
  `review_stop_hook.go` the positional and `--agent` refusals
  (operator-knowledge); `review_run.go` the six provider-invariant `blocked`
  messages (operator-knowledge). Every other literal refusal names an `lsh`
  command or wraps with `%w` (`lsh package version is unavailable` passes as
  written; keep its wording).
- **`TestEveryDocumentedSchemaIdentityIsImplemented`**: `lsh.review-run/v1`
  is documented in `docs/review-integration.md` and `review_run.go` is the
  only production file carrying it as a literal — it must stay a string
  literal in production code of `internal/cli` (a constant initialized with
  the literal suffices).
- **Named review continuations** (`review_named_continuation_test.go`):
  every `lsh review <verb> --flag` in a literal must name a dispatched verb
  and flags printed by that verb's `--help` on **stdout**. Present today:
  `lsh review status --cwd <repo> --contract … --next-transition`
  (capabilities bootstrap and the stop-hook status line),
  `lsh review capabilities --contract …`, `lsh review run --help`,
  `lsh review run --lineage …`. Because the stop-hook prints its usage to
  stderr, no literal may pair the stop-hook verb with a flag after `lsh review`. The stop-hook
  reason line `Run: lsh review status --cwd %s --contract %s --agent %s --next-transition`
  is a format string checked the same way.
- **`TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`**: no
  literal `--agent claude-code`. The `run` default comes from
  `model.AgentClaudeCode`, and the stop-hook text formats the agent in.
- **`TestSourceStringsHaveNoRetiredWorkflowText`**: no string literal may
  match `(?i)sdd|openspec` (comments are not scanned).
- **Documented invocations** (`internal/app`): parser failures must keep the
  `flag provided but not defined` text and the
  `unexpected review <verb> argument` wording.
- `internal/gofmtcheck` requires gofmt-clean files.

## 5. Tests

Existing tests around the unit: `review_capabilities_test.go` (and the
capabilities schema tests), `review_run_test.go`, `review_stop_hook_test.go`,
`review_stop_hook_verifier_test.go`, `review_stop_hook_terminal_test.go`,
`review_capabilities_start_inputs_test.go`,
plus the source-scanning tests of 4.5.

Added: `internal/cli/cli_r9_contract_test.go` (14 tests, `TestContractR9…`):

- capabilities: the exact document above (stubbed version, build info and
  executable); identity rules (release channels, `vcs.modified`, go version
  fallback, missing version, executable errors); refusals and help;
  `Validate` failure messages in order; the SHA-256 shape;
- run: every flag refusal; a full review closed through a fake
  `reviewRunDispatch` with captures proven to overlap in time; a failed
  capture reoffered once then `repeated-capture`; a table of outcomes
  (`not-due`, `blocked` variants, `consent-required`, `binding-drift`,
  `stopped`, `handoff`, `input-required`, `selection-required`, …) with the
  exact argument lists sent; the 24-transition limit (25 steps);
- stop-hook: argument and payload handling (stderr usage, silent events,
  decode errors); verifier reminder rules over synthetic transcripts; output
  merging; an end-to-end review reminder in a temporary repository with
  review mode enabled under a temporary `HOME`: the exact six-line reason,
  baseline suppression, once per session and candidate, the record file
  contents, an unsafe session id that reminds without recording, and
  `--cwd` overriding the payload.

### Not pinned by a test

- The consent-stale quiet window (needs a marker written by another unit's
  START path) and the live-review-in-flight path of the due check (needs a
  populated compact store in a passive/already-reviewed state); existing
  tests cover both.
- The default build-info and executable paths (the real binary's identity
  varies per build).
- The 1 MiB payload and 16 MiB transcript-line limits.
- The unsupported-filesystem silence (needs a filesystem that refuses
  private authority).

## 6. Defects and oddities (pinned as-is)

1. **`review run` exits 0 for `blocked`, `binding-drift` and every other
   non-closed outcome**; only flag refusals and a write error are errors.
2. **`review run` re-encodes the provider result**: the doc comment promises
   byte-for-byte, but the indented output compacts and re-indents it and
   escapes `<`, `>`, `&`.
3. **A successful capture also exhausts its slot**: if the provider offers
   the identical capture again after a success, the run stops with
   `repeated-capture`.
4. **`capabilities` returns the unsupported-contract error unwrapped** (not a
   typed preflight), while `repair` wraps the same check.
5. **`validReviewCapabilitySHA256` accepts upper-case hex digits.**
6. **The stop hook fails (non-zero) on an empty or malformed stdin payload**
   instead of staying silent, and prints its usage to stderr.
7. **The stop-hook record follows `HOME` only**, ignoring `LSH_HOME`, unlike
   the rest of `~/.lsh` state.
8. **An error in the review part of Stop suppresses the verifier reminder**
   as well.
9. **A record write failure after a printed reminder is returned as an
   error**, so the hook exits non-zero although the reminder was delivered.
10. **The verifier scan stops silently at a transcript line longer than
    16 MiB**, deciding on the prompt seen so far.
11. **`capabilities` advertises the status schemas out of version order**
    (`status/v5` in the sorted block, `v6`, `v7`, `v8` appended later), and
    `Validate` compares the list order-sensitively.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_capabilities_start_inputs_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_capabilities_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_run_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_stop_hook_terminal_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_stop_hook_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_stop_hook_verifier_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`.
