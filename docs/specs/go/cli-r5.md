# Package `internal/cli`, unit R5: behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/cli`

Files of this unit (all `package cli`, no build tags):
`review_mode.go`, `review_consent_contract.go`,
`review_session_permission.go`, `review_narration.go`,
`review_kill_switch.go`, `review_start_target_evidence.go`,
`review_self_recovery_reason.go`, `review_audit_actor.go`. The rest of the
package is not part of the unit and must keep compiling against it; section
4 lists what it and the tests rely on.

## 1. Purpose

The unit owns the **user's switch over receipt-driven review** and the
**consent moment** in front of a review:

| Surface | Entry point | What it does |
|---|---|---|
| `lsh review mode <enable\|disable\|status>` | `RunReviewMode` | reads or writes the global and clone-local mode sources and prints the effective mode |
| `lsh review consent <status\|revoke>` | `RunReviewConsent` | shows or removes the per-session "review and allow this session" permission |
| kill switch | `resolveReviewMutationRoot`, `resolveReviewOperationRoot`, `authorizeReviewAuthorityMutation` | refuses authority-changing review verbs while the mode is off |
| START gate | `authorizeReviewStart` | mode gate, managed-asset gate, then the consent decision (console ceremony, relayed answer, or session permission) |
| relayed consent | `newReviewIntegrationConsentResult` | builds and validates the typed blocking consent question (English or Spanish) |
| stale target | `reviewNegotiatedStaleTargetRefusal` | explains a moved candidate using the evidence token and records a stop-hook marker |
| narration | `reviewNarrationRegistry` | the registered human-facing statements (stop reasons, consent vocabulary) that tests check |
| self-recovery | `reviewSelfRecoveryReason`, `reviewAuditActor` | the fixed recovery reasons and the derived audit actor |

`internal/app` routes `lsh review mode …` and `lsh review consent …`
directly to `cli.RunReviewMode(args[2:])` and `cli.RunReviewConsent(args[2:])`
before `RunReview`, so both stay reachable while review is switched off.
`internal/tui` stores `cli.ReviewModeStatus` and `cli.SetGlobalReviewMode` as
function values, so their signatures are fixed. Tests in
`internal/reviewtransaction` call `cli.RunReviewMode`.

Dependencies (by function):

| Package | Used for |
|---|---|
| `internal/reviewtransaction` | `WithGitIdentityMemo`; mode types and functions (`RDDMode…`, `RDDModeStatus`, `RDDGlobalMode`, `RDDModeSource…`, `RDDOperation…`, `ResolveRDDMode`, `SetCloneLocalRDDMode`, `CloneLocalRDDModeRecordPath`, `AuthorizeRDDOperation`, `RDDModeValueUnintelligible`, `ReviewRootResolutionReportsNoRepository`, `ErrRDDModeUnknown`, `ErrRDDModeCorrupt`); consent latch (`RDDConsentAsked`, `RecordRDDConsentAsked`); session permission (`RDDSessionPermissionGranted`, `RecordRDDSessionPermission`, `RevokeRDDSessionPermissions`); typed errors (`UnsafeRARPathError`, `PrivateModeIneffectiveError`, `UnsupportedAuthorityFilesystemError`, `BareRepositoryError`); `OpenRepositoryIdentityLease`; `SnapshotBuilder{Repo}.ResolveRepositoryRoot`; `Snapshot`, `RiskAssessment`, `RiskReason`, risk codes, signals and levels, `Projection…`, `TargetKind`, `IdentityForComponents`; `CompactAtomicStartRequest`; `State…`, `RecoverySelfDerivedInputs`; `EscalationAccountingReasonTemplate`; `CompactAbandonEligibility` |
| `internal/consentenvelope` | `Choice`, `OffPath`, `Core.ValidateCompleteness` |
| `internal/state` | `Read`, `Write`, `Path`, `InstallState.RDDMode`, `RDDModeRecordedAt` |
| `internal/session` | `Ledger` (`session_id`, `scratch_dir`) |
| `internal/pathquote` | `Quote` (paths in the unsafe-path refusals) |
| `internal/model` | `AgentID` (runtime capability lookup) |
| standard library | `flag`, `bufio`, `encoding/json`, `crypto/sha256`, `encoding/hex`, `os`, `os/exec`, `path/filepath`, `regexp`, `time`, `context`, `errors` |

### 1.1 Usage texts

`RunReviewMode` with no argument, or a first argument of `help`, `-h` or
`--help` (anything after it is ignored), prints these three lines on stdout
and succeeds:

```text
Usage: lsh review mode <enable|disable|status> [--cwd <repo>] [--scope <global|clone>] [--expected-revision <revision>] [--global-only] [--json]
User-owned switch. Receipt-driven development is on by default: run 'lsh review mode disable' to opt out. Any off wins: a repository may disable it for this clone but can never require it, and no other clone inherits the override. status is read-only and reports both sources plus the effective mode. Enabling applies to future candidates only.
--global-only reads or writes only the global HOME source, without repository resolution; it requires global scope and no --expected-revision. This is a global-source view, not a project override: clone-local off still wins in ordinary status and later review operations.
```

The per-operation flag set uses the shared layout of unit R8
(`newReviewFlagSet`, `docs/specs/go/cli-r8.md` §2.1): name
`review mode <operation>`, details line
`Read or set the user-controlled receipt-driven-development kill switch.`,
usage and flag errors on stdout, `-h`/`--help` anywhere prints the usage and
succeeds.

| Flag | Default | Help text |
|---|---|---|
| `--cwd` | `.` | `repository path` |
| `--expected-revision` | | `exact clone-local revision this write replaces` |
| `--global-only` | `false` | `read/write only the global HOME source; no repository resolution or project override (global scope only)` |
| `--json` | `false` | `emit the machine-readable review mode result` |
| `--scope` | `global` | `mode source to write: global or clone` |

`RunReviewConsent` with no argument or `help`/`-h`/`--help` prints:

```text
Usage: lsh review consent <status|revoke>
Flag: --cwd <repo> selects the repository (default: the current directory).
Manages the 'Review and allow this session' answer to the review consent question. status is read-only and reports whether the current Claude Code session holds the permission in this repository. revoke removes the permission for every session in this repository. 'lsh review mode disable' also clears it.
```

Its flag set: name `review consent <operation>`, details line
`Inspect or revoke the review session permission.`, one flag `--cwd`
(default `.`, help `repository path`).

The exact texts are pinned in `cli_r5_contract_test.go`
(`contractR5ModeUsageLines`, `contractR5ModeFlagUsage`, and the consent
usage strings).

### 1.2 Outputs and schemas

| Output | Schema id | Shape |
|---|---|---|
| `review mode … --json` | `lsh.review-mode/v1` (`ReviewModeSchema`) | `{schema, operation, scope, status}` encoded with two-space indentation plus `\n`; `status` is `reviewtransaction.RDDModeStatus` (`lsh.review-mode-status/v1`: `schema, global, clone_local, effective, source, revision?`) |
| relayed consent question | `lsh.review-integration.consent/v3` (`ReviewIntegrationConsentSchemaV3`); `$id` constant `https://lsh.dev/contracts/review-integration/v2/schemas/consent-v3.schema.json` | `ReviewIntegrationConsentResult` (2.7) |
| historical consent question | `lsh.review-integration.consent/v2` (`ReviewIntegrationConsentSchemaV2`); `$id` constant `https://lsh.dev/contracts/review-integration/v2/schemas/consent.schema.json` | accepted by `Validate`, never built |
| stale consent marker | `lsh.review-consent-stale-marker/v1` | `{schema, refused_target_identity, first_refused_at, last_refused_at}` (2.10) |

`ReviewModeResult.operation` is the verb; `scope` is `both` for `status`
(except under `--global-only`, where it stays `global`), otherwise the
trimmed `--scope` value.

`ReviewIntegrationConsentResult` JSON keys, in this order:
`schema, contract, operation, action, agent (omitempty), blocking,
target_identity, projection, risk_level, changed_files, changed_lines,
headline, reason, value, risk_evidence, choices, off_path`. Each choice is
`consentenvelope.Choice` (`answer, label, effect, invocation`) and the off
path `consentenvelope.OffPath` (`note, command`); the two exported names
`ReviewIntegrationConsentChoice` and `ReviewIntegrationConsentOffPath` are
**type aliases** of those. The bytes of the shipped fixtures
(`contracts/review-integration/v2/fixtures/consent.fixture.json`,
`consent-v3.fixture.json`, `internal/cli/testdata/consent-v3-session.fixture.json`)
must round-trip byte for byte (`TestReviewConsentEnvelopeSerializedBytesUnchanged`).

The literal `lsh.review-integration.consent/v3` must stay in a production
source of this unit: `docs/review-integration.md` documents it and
`TestEveryDocumentedSchemaIdentityIsImplemented` looks for it.

## 2. Behavior

### 2.1 `review mode`

Order of checks (each refusal prints nothing):

1. Help (1.1).
2. A first argument other than `enable`, `disable`, `status`:
   `unknown review mode command "<arg>"` (case-sensitive).
3. Flag parsing (R8 layout); help after flags returns success.
4. A positional argument: `unexpected review mode argument "<first>"`.
5. `--scope` is trimmed; anything but `global` or `clone`:
   `unknown review mode scope "<raw value>"` (the untrimmed value is quoted).
6. `--global-only` with scope `clone`, or with `--expected-revision`
   given at all (even empty):
   ``--global-only requires --scope global (the default) and cannot be combined with --expected-revision; run `lsh review mode help` for supported combinations``.

Then, under a Git identity memo context:

| Case | Action |
|---|---|
| `--global-only` | write the global value (unless `status`), then read and project it without resolving any repository (2.2) |
| `status` | scope `both`; `ReviewModeStatus(cwd)`; `--scope` and `--expected-revision` are otherwise ignored |
| scope `global` | `SetGlobalReviewMode(cwd, enable)`; `--expected-revision` is ignored |
| scope `clone` | `applyReviewMode` (2.2) |

Output (`emitReviewMode`):

- `--json`: the indented `ReviewModeResult` plus `\n`, always, also when the
  operation failed (it then carries whatever status was returned).
- Human, when the call failed **and** the status is not a resolution
  (`reviewModeStatusResolved` false):
  `receipt-driven development: unavailable (the review mode could not be resolved)\n`.
- Human otherwise:

```text
receipt-driven development: <effective> (decided by <source>)
  global:      <global>
  clone-local: <clone_local>
```

  where a mode value prints as `unset` when empty, else as itself, and the
  source prints raw (`default`, `global`, `clone_local`). For
  `enable --scope clone` whose result is effective `off` decided by
  `global`, a fourth line follows:
  ``  note:        a clone-local override can only disable, so this cleared the clone's off opinion and the global switch still decides; run `lsh review mode enable --scope global` to turn receipt-driven development on``.
- The command returns the operation error; an output write error is returned
  only when the operation succeeded.

Observed (pinned): clone `enable` under a global `off` prints the status with
the note and returns the `reviewtransaction` disabled error
(`errors.Is(err, ErrRDDDisabled)`).

### 2.2 Mode sources

- **Global source**: `~/.lsh/state.json` (`state.Path(home)`), fields
  `rdd_mode` and `rdd_mode_recorded_at`.
  - `readGlobalRDDMode`: home lookup failure is
    `resolve user home directory: %w`; a missing state file is the zero
    value; another read failure is `read global review mode: %w`; the
    recorded time is converted to UTC.
  - `writeGlobalRDDMode(operation)`: under `withInstallStateLock(home)`,
    reads the state (a missing file counts as empty; other failures
    `read global review mode: %w`), sets `rdd_mode` to `on` for `enable`
    and `off` for anything else, sets the recorded time to now in UTC, and
    writes it (`persist global review mode: %w`). Other state fields are
    preserved.
- **`reviewModeStatus(ctx, repo)`** (and the exported `ReviewModeStatus`):
  a global read failure returns `{schema, effective: off}` plus the error.
  Otherwise `reviewtransaction.ResolveRDDMode(repo, global)`; when that
  reports "no repository" the result is the global-only projection with no
  error; otherwise the resolved status and `reviewModeUnreadable(err)` (2.3).
  It never writes.
- **`SetGlobalReviewMode(ctx, repo, enabled)`** is `applyReviewMode` with scope
  `global` and no expected revision.
- **`applyReviewMode`**: runs the switch write; for `disable` that
  succeeded it then revokes every stored session permission of the clone
  (`RevokeRDDSessionPermissions`). A revoke failure is
  `review mode is off, but clearing the review session permission failed: %w`,
  except for a global disable where the failure says there is no repository
  (no repository, or a `BareRepositoryError`), which is ignored.
- **Switch write**: scope `global` writes the global value then returns
  `reviewModeStatus`. Scope `clone`: read the global value (failure returns
  `{schema, effective: off}`); the target value is `off` for `disable` and
  **unset** for `enable` (a clone can only disable). Without
  `--expected-revision` the compare-and-set token is the clone-local
  revision resolved with an **unset** global; a corrupt clone record
  (`ErrRDDModeCorrupt`) uses an empty token; another failure is returned
  through `reviewModeUnreadable`. Then
  `SetCloneLocalRDDMode(repo, value, token, global)` and its error through
  `reviewModeUnreadable`.
- **Global-only projection** (`globalOnlyReviewModeStatus`), value trimmed:

| Stored value | global | clone_local | effective | source |
|---|---|---|---|---|
| empty | unset | unset | on | default |
| `on` | on | unset | on | global |
| `off` | off | unset | off | global |
| anything else (case-sensitive) | unset | unset | off | default |

  `runGlobalOnlyReviewMode` additionally, for an unintelligible stored value,
  sets the source to `global` and returns a `ReviewModeUnreadableError` with
  one scope `{global, state path, GlobalOnly}` whose cause is
  `ErrRDDModeUnknown` wrapped as `<ErrRDDModeUnknown>: "<value>"` (the bare
  cause when the home directory cannot be found). A write failure returns
  `{schema, effective: off}` and the error.
- **`reviewModeStatusResolved(status)`**: source `default` requires both
  sources unset and effective `on`; source `global` requires a non-empty
  global value; source `clone_local` requires a non-empty clone value; any
  other source is false.

### 2.3 Unreadable and unsafe mode refusals

`reviewModeUnreadable(ctx, repo, global, err)`, first match wins:

1. `err == nil` → nil.
2. `errors.As` an `UnsupportedAuthorityFilesystemError` →
   `*reviewModeUnsupportedFilesystemError{Refusal, Cause: err}`, text
   `the clone-local review mode is unavailable: ` + the typed error's text.
3. `errors.As` an `UnsafeRARPathError` → when the chain also holds a
   `PrivateModeIneffectiveError`, `*reviewModePrivateModeIneffectiveError{Path, Cause}`,
   else `*reviewModeUnsafePathError{Path, Directory, Cause}`; the path is the
   `UnsafeRARPathError`'s.
4. "no repository" → `*reviewModeRepositoryRequiredError{Cause}`.
5. Collect scopes: the global scope (`state.Path(home)`, repo) when the
   global value is unintelligible and home resolves; the clone scope (its
   record path, repo) when resolving with an unset global fails and
   `CloneLocalRDDModeRecordPath` returns a non-empty path. None → `err`
   unchanged; otherwise `*ReviewModeUnreadableError{Scopes, Cause: err}`.

Every typed error unwraps to its `Cause`. Texts (`<p>` is
`pathquote.Quote(path)`; `<q>` is the POSIX single-quoted path, each `'`
written as `'"'"'`):

```text
unsafe path:      the clone-local review mode path <p> is unsafe; run `chmod 600 <q>`, then rerun the original command
                  (700 instead of 600 for a directory)
ineffective mode: the clone-local review mode path <p> cannot be made private: the filesystem hosting it does not persist POSIX permission modes (WSL DrvFS without the metadata option, exFAT, and SMB without POSIX extensions all behave this way), so chmod cannot repair it; remount the drive with POSIX metadata enabled or move the repository to a filesystem that does, then rerun the original command
repository:       clone-local review mode requires a Git repository; rerun the original command with --cwd pointing at the intended repository, or use `lsh review mode enable --scope global` or `lsh review mode disable --scope global` for machine-wide state
```

`ReviewModeUnreadableError.Error()`: each scope contributes the place
`the <label> value in <path>` (label `clone-local` for scope `clone`,
otherwise `global`) and two commands, `` `lsh review mode enable<suffix>` ``
and `` `lsh review mode disable<suffix>` ``, where the suffix is
` --scope=<scope>`, then ` --global-only` when flagged, then
` --cwd <repo>` for the clone scope. With one scope the subject is
`<place> is not a mode this product can read`; with several,
`both review mode sources hold a value this product cannot read as a mode: `
followed by the places joined by ` and `. The message is:

```text
<subject>; an unreadable switch is not a disabled switch, so receipt-driven development stays managed until the value is overwritten: run <enable commands joined by " and "> to turn reviews on, or <disable commands joined by " and "> to turn them off
```

`reviewDrivenDevelopmentDisabled(ctx, repo)` returns `!status.Enabled()`
when the status resolves; on failure it returns `false` and only the
unsafe-path refusal (any other failure becomes `(false, nil)`, see 6.1).

### 2.4 Kill switch

- `resolveReviewOperationRoot(ctx, cwd, operation)`: resolve the root with
  `SnapshotBuilder{Repo: cwd}.ResolveRepositoryRoot` (its error returned
  unchanged, before any mode check); then
  - `mutate`: `authorizeReviewAuthorityMutation(root)`;
  - `abandon`: the mode check for `abandon`, then
    `authorizeManagedReviewerAssets()`;
  - anything else (`start`, `read`): the mode check only.
  On failure the root is `""`.
- `resolveReviewMutationRoot(ctx, cwd)` is the `mutate` case.
- `authorizeReviewAuthorityMutation(ctx, repo)`: mode check for `mutate`,
  then the managed-asset gate.
- The mode check (`authorizeReviewRDDOperation`): read the global value
  (error returned as is), call `AuthorizeRDDOperation(repo, global, op)`, and
  pass its error through `reviewModeUnreadable`.

Observed while the global mode is off (pinned; wording owned by
`reviewtransaction.RDDDisabledError`):
`mutate` and `start` refuse, `abandon` and `read` pass:

```text
receipt-driven development is disabled: advancing an existing review is rejected because the global mode source keeps it off; the review is frozen, not discarded; turn reviews on with lsh review mode enable --scope=global to continue it from where it stopped
receipt-driven development is disabled: start is rejected because the global mode source keeps it off; turn reviews on with lsh review mode enable --scope=global
```

### 2.5 START authorization and the console ceremony

`authorizeReviewStart(ctx, repo, assessment, consent, negotiated, runtimeAgent, prepare)`:

1. Read the global value (error as is); `AuthorizeRDDOperation(start)`
   through `reviewModeUnreadable`.
2. When `checkManagedReviewerAssets()` is stale: a preflight refusal with
   `reviewPreflightManagedAssetsReason`, the provenance refusal and the
   continuation `managedAssetsContinuation(runtimeAgent, staleAssetIdentities)`.
3. `consent == declined`: on a low-risk assessment
   `errReviewConsentDeclineWithoutQuestion`
   (`this low-risk candidate asks no consent question, so there is nothing to decline; rerun lsh review start without --consent`);
   otherwise `<errReviewDeclinedForCandidate>: the next candidate is asked again`
   (sentinel text `review declined for this candidate`). `prepare` is not
   called.
4. `prepare()`; its error returned unchanged.
5. `authorizeReviewStartConsent`; on success the prepared request is returned
   unchanged.

`authorizeReviewStartConsent(ctx, repo, assessment, consent, negotiated)`:

1. Low risk → nil.
2. The current session holds the permission (2.9) → nil.
3. `granted-session` → `rememberReviewSessionPermission`.
4. `relay` → `errReviewConsentQuestionRequired`
   (`the review consent question awaits a relayed answer; rerun lsh review start with --consent granted or --consent declined for the exact frozen candidate`).
5. `granted` → nil.
6. Otherwise take `reviewConsole()`. Negotiated and not interactive → nil,
   touching neither the latch nor the notice marker and writing nothing.
7. `RDDConsentAsked` fails → print `lsh reviewed this change without asking: <err>.\n`, nil.
8. Already asked → nil.
9. Not interactive: when the notice marker is absent or unreadable, print
   the skipped notice (2.6) plus `\n` and record the marker (best effort); nil.
10. Interactive: print the prompt (with the session answer when a session
    resolves), read one answer:
    - read failure → unreadable notice line, nil, latch untouched;
    - `1` (or an empty line) → record the latch
      (`record the review question as asked: %w`);
    - `3` with a session → remember the permission; a failure prints
      `lsh reviewed this change but could not remember the answer: <err>.\n`;
      nil; the latch is untouched;
    - `3` without a session, or any other answer → unknown notice line, nil;
    - `2` → declined notice line and
      `review declined for this candidate: the next candidate is asked again`.

`readReviewConsentAnswer(input)`: a nil reader is
`review consent console has no input`; reads up to the first `\n`, trims;
an error with an empty answer is returned (`EOF` for empty input); an empty
answer is `1`; a final line without `\n` is accepted.

Console (`reviewConsole`, a package variable that tests replace): input
`os.Stdin`, output `os.Stderr` (never the command's stdout); interactive
only when `CI` is blank after trimming and both stdin and stderr are
character devices.

Notice marker: `<git common dir>/lsh/review-mode/non-interactive-notice-shown`
(from `OpenRepositoryIdentityLease`), directories 0755, file 0644, content
the current UTC time in RFC 3339 with nanoseconds plus `\n`.
`reviewConsentNoticeAlreadyShown` returns false with no error when the file
is missing and the stat error otherwise.

### 2.6 Consent wording sources

Constants (exact):

| Name | Text |
|---|---|
| headline | `lsh can review this change before you call it done.` |
| value | `Reviewing takes a little longer and makes the result safer.` |
| run label / not-now label / session label | `Review this change` / `Skip this time` / `Review and allow this session` |
| answers | `  1) Review this change\n  2) Skip this time\n` (session variant adds `  3) Review and allow this session\n`) |
| off-path command | `lsh review mode disable` |
| off-path note | `To turn reviews off for good, run 'lsh review mode disable'.` (the prompt line adds `\n`) |
| question / session question | `Choose 1 or 2 [1]: ` / `Choose 1, 2, or 3 [1]: ` |
| skipped notice | `lsh reviewed this change without asking, because this session has no terminal to answer on. Run 'lsh review mode disable' to turn reviews off, or 'lsh review mode status' to see the current setting.` |
| unreadable notice | `lsh could not read an answer, so it reviewed this change and will ask again next time.` |
| unknown notice | `lsh did not recognize that answer, so it reviewed this change and will ask again next time.` |
| declined notice | `Review skipped for this candidate at your request. It will be offered again on the next change.` |
| medium reason | `this change is not purely passive documentation, so it gets one consolidated review.` |

Prompt: `<headline>\nWhy: <reason>\n<value>\n<answers><off-path note>\n<question>`.

**Reason** (from structured signals only): any of `auth`, `security`,
`payments`, `data_exposure`, `data_loss`, `permissions` → security;
else `shell_process` → execution; else `update` → updates; else behavior.

| Category | English | Spanish |
|---|---|---|
| security | `Review can help identify potential security issues.` | `La revisión puede ayudar a identificar posibles problemas de seguridad.` |
| execution | `Review can help detect execution issues in these changes.` | `La revisión puede ayudar a detectar problemas de ejecución en estos cambios.` |
| updates | `Review can help detect update-related issues.` | `La revisión puede ayudar a detectar problemas relacionados con las actualizaciones.` |
| behavior | `Review can help detect regressions in these changes.` | `La revisión puede ayudar a detectar regresiones en estos cambios.` |

**Evidence phrases** (one per reason, in order, empty ones dropped; nil when
none): an `empty_content` reason with a non-blank path is
`<path>, an empty file whose type cannot be determined from its content`
(`<path>, un archivo vacío cuyo tipo no puede determinarse por su contenido`),
and nothing without a path. Other codes map to a subject, followed by
` in <path>` (` en <path>`) when the path is non-blank after trimming:

| Code | English subject | Spanish subject |
|---|---|---|
| `service_token` | `service credentials` | `credenciales de servicio` |
| `shell_source` | `shell scripting` | `scripts de shell` |
| `process_boundary`, `process_scan_limit` | `code that starts other processes` | `código que inicia otros procesos` |
| `dangerous_sink` | `a dangerous code pattern` | `un patrón de código peligroso` |
| `agent_escalation` | `the agent that made this change flagged it as high risk` | `el agente que hizo este cambio lo marcó como de alto riesgo` |
| `executable_mode` | `an executable permission change` | `un cambio de permiso ejecutable` |
| `executable_change` | `an executable change` | `un cambio ejecutable` |
| `configuration_change` | `a configuration change` | `un cambio de configuración` |
| `hot_path` | by signal: `auth` `authentication`, `security` `security`, `payments` `payments`, `data_exposure` `data exposure`, `data_loss` `data loss`, `permissions` `permissions`, `update` `the update path`, `shell_process` `shell or process execution`, other `a sensitive area` | `autenticación`, `seguridad`, `pagos`, `exposición de datos`, `pérdida de datos`, `permisos`, `la ruta de actualización`, `ejecución de shell o procesos`, other `un área sensible` |
| anything else | none | none |

**Risk evidence** (`reviewConsentRiskEvidence`): high → the phrases; medium →
the medium reason first, then the phrases (Spanish medium reason
`este cambio no es documentación puramente pasiva, por lo que recibe una revisión consolidada.`);
otherwise nil.

`normalizeReviewConsentLocale(value)`: trimmed `""` or `en` → `en`; `es` →
`es`; anything else `review consent locale must be en or es`.

### 2.7 Relayed consent question

`newReviewIntegrationConsentResult(snapshot, assessment, followUpBase, runtimeAgent, locale)`
offers the session choice exactly when a session resolves (2.9) and
delegates to `newReviewIntegrationConsentResultOffering(…, offerSession)`:

- texts from the locale (English for anything but `es`); nil evidence
  becomes `[]`;
- schema v3, contract `ReviewIntegrationContractV2`, operation
  `review.start`, action `consent_required`, blocking true, the snapshot
  identity, `facadeProjection(snapshot.Projection)` (empty → `workspace`),
  the assessment level, `len(snapshot.Paths)`, `assessment.ChangedLines`;
- choices `granted` then `declined` (then `granted-session` when offered),
  each invocation `followUpBase + " --consent " + answer`;
- off path `{note, "lsh review mode disable"}`;
- agent: `runtimeAgent` trimmed, `claude-code` when empty;
- `Validate` (`validate consent question: %w`), then every invocation must
  equal the rendered bytes (`validate consent invocations: %w`, inner
  `consent choice "<answer>" invocation does not match the provider-owned request`).

Effects (English / Spanish):

```text
granted:  Reviews only this change; later medium- or high-risk changes ask again, and delivery needs separate approval.
          Revisa solo este cambio; los cambios posteriores de riesgo medio o alto vuelven a pedir confirmación y la entrega requiere otra aprobación.
declined: Skips only this change; no review record is created, and future reviews stay enabled.
          Omite solo este cambio; no crea un registro de revisión y las revisiones futuras siguen activas.
session:  Reviews this change and skips this question for the rest of this Claude Code session in this repository; every other review gate still applies. Revoke with 'lsh review consent revoke'.
          Revisa este cambio y no vuelve a preguntar durante el resto de esta sesión de Claude Code en este repositorio; el resto de las comprobaciones de revisión siguen aplicando. Se revoca con 'lsh review consent revoke'.
```

Spanish headline, value, labels and note:
`lsh puede revisar este cambio antes de que lo des por terminado.`,
`La revisión lleva un poco más de tiempo y hace que el resultado sea considerablemente más seguro.`,
`Revisar este cambio`, `Omitir esta vez`, `Revisar y permitir esta sesión`,
`Para desactivar las revisiones de forma permanente, ejecuta 'lsh review mode disable'.`.
The full English and Spanish documents for one input are pinned in the
contract test (`contractR5EnvelopeEnglish`, `contractR5EnvelopeSpanish`).

`ReviewIntegrationConsentResult.Validate()`, first failure wins:

1. Identity: either the historical shape (schema v2, contract v2, empty
   agent) or the current one (schema v3, contract v2, an agent whose
   `reviewImmutableRuntimeCapability(...).supportsImmutableReceiptReview()`
   is true: `claude-code` today); plus operation `review.start`, action
   `consent_required`, blocking true. Else `invalid consent question identity`.
2. Target identity not `sha256:` + 64 hex (`validReviewCapabilitySHA256`):
   `consent question requires the exact frozen target identity`.
3. Projection other than `workspace`/`staged`:
   `unsupported consent question projection "<p>"`.
4. Risk level other than `medium`/`high`:
   `consent question tier "<level>" asks no question`.
5. Negative counts: `consent question change counts cannot be negative`.
6. With exactly three choices, the third must be on schema v3 with answer
   `granted-session` and non-empty label, effect, invocation, else
   `consent question allows only a complete granted-session third choice on the current schema`;
   the first two then go to the shared core.
7. `consentenvelope.Core.ValidateCompleteness("granted", "declined")`:
   `consent question must state why input is required` (empty headline,
   reason or value, or nil evidence),
   `consent question requires exactly the granted and declined choices`,
   `consent choice "<a>" is incomplete`,
   `consent choice "<a>" does not name a runnable invocation`.
8. Every choice invocation must start with `lsh review start `, contain
   ` --target <identity>` and ` --consent <answer>`, else
   `consent choice "<a>" does not name a runnable candidate-scoped invocation`.
9. Off path: empty note or command other than `lsh review mode disable`:
   `consent question must document the deliberate off path`.

### 2.8 Narration registry

`reviewNarrationRegistry` (built once at package init) maps an ID to
`reviewNarrationEmission{ID, Tier, Statement}`, 31 entries:

- `stop:<code>` (tier `C`) for each of the 19 entries of
  `reviewStopReasonNarration`;
- `consent:<name>` (tier `A`) for the 10 entries of
  `reviewConsentPromptNarration`: `headline`, `value`, `answers`,
  `off_path` (with its `\n`), `question` (two-answer form), `medium_reason`,
  `skipped_notice`, `unreadable_notice`, `unknown_notice`,
  `declined_notice`, each the constant of 2.6;
- `escalation:accounting` (tier `A`):
  `EscalationAccountingReasonTemplate` filled with `budget_exceeded`, 10, 0, 10;
- `defect_report:tool_fault` (tier `C`):
  `This is a tool-internal fault, not something you did.` +
  `reviewToolFaultDefectClause("<path>")`.

Stop statements (exact; `<your-runtime-identity>` is the value of
`reviewUndeclaredRuntimeIdentitySlot`; the
`correction_context_budget_exceeded` entry is
`reviewCorrectionContextBudgetAction(CompactAbandonEligibility{Eligible: true, Revision: "<revision>", SnapshotIdentity: "<target>"}, "<repo>", "<id>")`
from unit-external code, shown rendered). The contract test pins the
SHA-256 of `"<code>\n<statement>\n\n"` over the sorted codes:
`967a9c2fbeb376d7ae4efa1e30d6ea0a56346d059adb1c6795f3485071e3c742`.

```text
acknowledged_boundary_reaches_head
The reviewed boundary advances on acknowledgement and reaches HEAD: every commit since the boundary was empty, so nothing unreviewed remains. Continue working; any new commit re-derives a fresh candidate and `lsh review status --cwd <repo> --contract lsh.review-integration/v2 --agent <agent> --next-transition` offers it.

acknowledged_predecessor_passive_delta
This committed range only adds passive content (documentation or notes) to a candidate that was already approved and acknowledged, so there is nothing new to review. No review action is required and no review authority was created; delivery follows ordinary repository policy. Any non-passive change is offered for review again. Only when deliberately requesting a new independent review, use `lsh review start`.

captured_artifacts_unverifiable
A previously captured review result failed verification, so this review cannot continue on its own. Ask a maintainer to inspect the review record directly, or run `lsh review mode disable --scope clone --cwd <repo>` (omitting --scope disables it for every repository on the machine) to deliver under ordinary repository policy instead.

captured_result_selection_unavailable
This run reached a state that should never happen: every review result it expected was already present. This is a product defect, not something to retry. If you just want your work delivered, run `lsh review mode disable --scope clone --cwd <repo>` (omitting --scope disables it for every repository on the machine) so ordinary repository policy (hooks, tests, CI) decides instead; nothing is silently approved. To get this review itself fixed, report the defect with this run's details.

corrected_candidate_unavailable
For a committed-only review, commit the bounded correction (or amend its commit); unrelated tracked worktree edits are ignored. The accepted correction forecast cannot be captured again. Change the candidate content so it differs from the frozen original, then re-run `lsh review status --cwd <repo> --contract lsh.review-integration/v2 --agent <your-runtime-identity> --next-transition`. That is the right path when the review found real defects. If instead the reviewers were given the wrong input and their findings describe content that was never the candidate, a maintainer can quarantine those results and reopen their lenses over the same frozen content: run `lsh review reopen-results --prepare --cwd <repo> --lineage <id> --expected-revision <revision> --target <target> --reason <reason> --actor <actor> --quarantine-lens <lens>` (repeat `--quarantine-lens` per affected lens) and follow its output.

correction_context_budget_exceeded
This candidate's correction evidence plus its recorded findings cannot fit the runtime context budget, and that evidence is never truncated, so no retry of this targeted validation can succeed. Review authority DOES exist for this work, so it has to be released rather than left in place: run `lsh review abandon --cwd "<repo>" --lineage "<id>" --expected-revision "<revision>" --reason operator_disposition --actor <you> --maintainer-authorization <binding>` (run `lsh review abandon` with no flags to print the exact binding template and where every value is read; the frozen candidate it binds is "<target>"). Then review this change as smaller candidates, or run `lsh review mode disable --scope clone --cwd <repo>` (omitting --scope disables it for every repository on the machine) to deliver under ordinary repository policy instead.

correction_request_unavailable
This review's stored record is valid, but lsh cannot build a correction request from it: the frozen correction budget is invalid or an accepted finding is not actionable, so this review cannot plan its correction. If this stop includes a release continuation, it prints the binding template for an explicitly maintainer-authorized manual abandonment. Never invent authorization or abandon automatically. Without a continuation, ask a maintainer to inspect the authority. Release does not correct or approve this review. This is a product defect, not something to retry. If you just want your work delivered, run `lsh review mode disable --scope clone --cwd <repo>` (omitting --scope disables it for every repository on the machine) so ordinary repository policy (hooks, tests, CI) decides instead; nothing is silently approved. To get this review itself fixed, report the defect with this run's details.

corrupted_or_unverifiable_authority
This review's stored record cannot be trusted as-is, and it cannot be repaired automatically. Ask a maintainer to inspect it directly, or run `lsh review mode disable --scope clone --cwd <repo>` (omitting --scope disables it for every repository on the machine) to deliver under ordinary repository policy instead.

empty_base_diff_bootstrap_required
This selected committed base has no changes to review. If you are following the authorized first-publication bootstrap, a maintainer must first insert an empty root below the content commit. Then run `lsh review status --cwd <repo> --contract lsh.review-integration/v2 --agent <your-runtime-identity> --next-transition --base-ref <empty-root> --committed-only`.

lens_context_budget_exceeded
This frozen candidate cannot fit complete reviewer evidence without truncation, so this review stops before an inspection result. Reduce the candidate scope or target identity, then run `lsh review start` for that new candidate; or run `lsh review mode disable --scope clone --cwd <repo>` (omitting --scope disables it for every repository on the machine) to deliver under ordinary repository policy instead.

managed_assets_outdated
This installation's reviewer assets no longer match this version of lsh, so this operation is refused before it changes anything. The refusal names both asset versions, the one the last sync recorded and the one this binary carries; if they still differ after a sync that completed successfully (a failed or partial sync can leave the recorded one unchanged), that sync ran a different `lsh` binary than the one refusing. Run the exact sync command the refusal carries: `lsh sync` when a capture or `lsh review repair` was refused, which syncs every agent, or `lsh sync --agent <your-runtime-identity>` when STATUS or START was refused for that runtime. Then re-run `lsh review status --cwd <repo> --contract lsh.review-integration/v2 --agent <your-runtime-identity> --next-transition`.

manual_intervention_required
This review reached a state lsh does not recognize. This is a product defect. If you just want your work delivered, run `lsh review mode disable --scope clone --cwd <repo>` (omitting --scope disables it for every repository on the machine) so ordinary repository policy (hooks, tests, CI) decides instead; nothing is silently approved. To get this review itself fixed, ask a maintainer to review it and report the defect.

missing_authority_binding
This run reached a state that should never happen: it lost track of the record it needs to continue. This is a product defect, not something to retry. If you just want your work delivered, run `lsh review mode disable --scope clone --cwd <repo>` (omitting --scope disables it for every repository on the machine) so ordinary repository policy (hooks, tests, CI) decides instead; nothing is silently approved. To get this review itself fixed, report the defect with this run's details.

native_stop_required
This review is stuck at an escalated state that is not yet eligible to continue. Ask a maintainer to review it before doing anything else, or run `lsh review mode disable --scope clone --cwd <repo>` (omitting --scope disables it for every repository on the machine) to deliver under ordinary repository policy instead.

recovery_scope_unchanged
Change the candidate so it targets something different from what is already on record, then retry the recovery, or run `lsh review mode disable --scope clone --cwd <repo>` (omitting --scope disables it for every repository on the machine) to deliver under ordinary repository policy instead.

review_disabled
Review mode is disabled. Run `lsh review mode status --cwd <repo> --json` to inspect the deciding scope; STATUS renders the exact scoped enable command for this request.

staged_workspace_overlay_recovery_unavailable
Pass `--lineage <id>` to continue the review you already started, or drop `--workspace-overlay` and run `lsh review start --projection staged` to start fresh.

target_already_acknowledged
This exact target was already acknowledged and its review authority was burned. No further review action is required; delivery follows ordinary repository policy. Changed targets remain eligible for review. Only when deliberately requesting a new independent review, use `lsh review start`; do not automatically restart this consumed target.

unachievable_lens_slot
A reviewer could not be completed for this candidate under current conditions, and every selected reviewer is required, so this review cannot finish as scoped. If that failure was transient, run `lsh review capture-unachievable` again with the same binding and `--withdraw=true` so this review re-offers the same reviewer. If it is not transient, reduce the candidate scope and start a new review with `lsh review start`, or run `lsh review mode disable --scope clone --cwd <repo>` (omitting --scope disables it for every repository on the machine) to deliver under ordinary repository policy instead.
```

Shared constants: `reviewModeDisableCloneCommand` =
`lsh review mode disable --scope clone --cwd <repo>`,
`reviewModeDisableCloneCaveat` =
`(omitting --scope disables it for every repository on the machine)` (also
used by `review_correction_context.go`).

Vocabulary helpers (test use only): `reviewNarrationBannedVocabulary` =
`lineage, ordinal, cas, facade, receipt, revision, digest`;
`reviewNarrationBannedUncertaintyPhrases` =
`i'll figure, i don't know, look into, not sure, try to`;
`reviewNarrationStripCodeSpans` replaces each backtick-delimited span with
one space; `reviewNarrationContainsWord(lowered, word)` is a `\b`-bounded
regexp match of the quoted word (compiled patterns cached in a package map).

### 2.9 Session permission and `review consent`

`resolveReviewSessionID()` returns the session id or `""`:

- `TMPDIR` trimmed must be non-empty and absolute; its symlink-resolved path
  must have a base name matching `^lsh[A-Za-z0-9]{6}$`;
- the home directory must resolve; every `<home>/.lsh/scratch/<id>.json`
  that is a regular entry with `<id>` matching
  `^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$` is read as a `session.Ledger`; the
  first (directory order) whose `session_id` equals `<id>` and whose
  symlink-resolved `scratch_dir` equals the resolved `TMPDIR` wins.

`reviewSessionPermissionHeld(repo)`: false without a session or on any store
error. `rememberReviewSessionPermission(repo)`: without a session, a
preflight refusal with reason `{Code: session_permission_unavailable,
Message: "The review session permission cannot be remembered because no Claude Code session could be resolved; answer this candidate with the granted or declined choice instead.",
NextAction: review.start}` wrapping `errReviewSessionUnavailable`
(`review session permission is unavailable: no Claude Code session could be resolved`);
a store failure is `remember the review session permission: %w`.

`RunReviewConsent`:

1. Help (1.1); an operation other than `status`/`revoke`:
   ``unknown review consent command "<op>"; run `lsh review consent help` for the supported commands``.
2. Flags; help after flags succeeds; a positional:
   ``unexpected review consent argument "<arg>"; run `lsh review consent help` for usage``.
3. `revoke`: `RevokeRDDSessionPermissions(cwd)`
   (`revoke the review session permission: %w`), then
   `review session permission: nothing to revoke for this repository` or
   `review session permission: revoked for this repository (<n> removed)`.
4. `status` without a session:
   `review session permission: unavailable, no Claude Code session could be resolved`;
   otherwise (`read the review session permission: %w`)
   `review session permission: granted for this session` or
   `review session permission: not granted for this session`.

Each line ends with `\n`.

### 2.10 Target evidence and the stale-target refusal

Token: `v1:<kind>:<projection>:<base_tree>:<candidate_tree>:<paths_digest>`
with the projection normalized by `facadeProjection` (`formatReviewTargetEvidence`).

`parseReviewTargetEvidenceToken(token)`: trim, split on `:` into at most 6
fields (the digest keeps its colon). Refusals, in order:

```text
--target-evidence must be v1:kind:projection:base_tree:candidate_tree:paths_digest   (not 6 fields, or version not v1)
--target-evidence carries an empty kind or projection
--target-evidence base_tree is not a Git tree hash                                    (non-empty and not 40 or 64 lowercase hex)
--target-evidence candidate_tree is not a Git tree hash                               (not 40 or 64 lowercase hex)
--target-evidence paths_digest is not a sha256 digest                                 (not sha256: + 64 lowercase hex)
```

`reviewTargetEvidenceTreePattern` is `^[0-9a-f]{40}(?:[0-9a-f]{24})?$` (also
used by `review_status_contract.go`). `identity()` is
`reviewtransaction.IdentityForComponents(kind, projection, base, candidate, digest)`
(pinned: `sha256:86f67a42aee0473802d59691eacdd6a86646ef60a141a96539d3b6d83eb22539`
for kind and projection `workspace`, trees of forty `1`s and `2`s, digest
`sha256:` + sixty-four `3`s).

`reviewTargetEvidenceDifferences(expected, actual)` names the differing
components in the order `kind, projection, base_tree, candidate_tree,
paths_digest` (nil when equal). `reviewTargetDriftComponentNames` is that
closed set. `validReviewTargetDriftComponents` requires kind and projection,
an optional well-formed base tree, a well-formed candidate tree and digest.

`reviewNegotiatedStaleTargetRefusal(targetIdentity, token, snapshot, consentMode, repo)`
always returns a preflight refusal based on `reviewPreflightStaleTargetReason`
(code `stale_target_identity`, next action `review.status`):

| Case | Message | Reason changes |
|---|---|---|
| blank token, unparseable token, or token identity ≠ `targetIdentity` | `review start target does not match the freshly built snapshot` | none |
| every component equals the live snapshot | `the negotiated identity hash drifted while every evidence component matches the live workspace; this is a review derivation defect, do not retry the same request; report it` | next action `stop`, `RetrySafeFalse` true |
| some components differ | `the negotiated candidate moved between negotiation and answer: <names joined by ", "> changed; wait for concurrent writes to settle, then re-derive the next transition with review.status before spending another consent answer` | `Context.TargetDrift{Expected, Actual, DifferingComponents}` |

Only the last case, and only for consent mode `granted`, `granted-session`
or `declined`, records the stale marker (best effort, errors ignored).

Stale marker: path
`<home>/.lsh/review-stop-hook/v1/consent-stale/<hex sha256 of the cleaned absolute, symlink-resolved repo path>.json`
(an unresolvable path is hashed as cleaned absolute). `recordReviewConsentStaleRefusal`
writes compact JSON (no trailing newline), directories 0700, file 0600,
keeping `first_refused_at` from a readable existing marker (whatever target
it named) and setting `last_refused_at` to now. `readReviewConsentStaleMarker`
returns `ok=false` with no error for a missing file, invalid JSON or another
schema; home lookup and other read failures are errors.
`reviewConsentStaleMarkerWindow` is 15 minutes (read by
`review_stop_hook.go`).

### 2.11 Self-recovery reasons and audit actor

| Shape constant (value) | Reason |
|---|---|
| `recover_invalidated` | `self-recovery: invalidated authority, fresh successor lineage required` |
| `recover_correction_required` | `self-recovery: correction-required authority, recover action available` |
| `recover_approved` | `self-recovery: approved authority, recover action available` |
| `recover_escalated_changed_target` | `self-recovery: escalated authority, target changed` |
| `recover_escalated_accounting_only` | `self-recovery: escalated authority, accounting-only budget crossing` |
| anything else | empty |

`reviewSelfRecoveryShapeForRecover(predecessor, targetChanged)`: when
`RecoverySelfDerivedInputs(predecessor)` is empty, `("", false)`; else
invalidated, correction-required and approved map to their shapes, and
escalated maps to changed-target or accounting-only by `targetChanged`.

`reviewAuditActor(ctx, root)` never fails or returns empty: `git -C <root>
config --get user.name` / `user.email` (trimmed; any failure is empty);
`Name <email>` when both are non-empty and free of `\r`/`\n`; else the email
when safe; else trimmed `GIT_AUTHOR_EMAIL`, then `GIT_COMMITTER_EMAIL`, when
non-empty and safe; else `lsh-self-recovery@localhost`.

### 2.12 Files and environment

Reads `HOME` (`os.UserHomeDir`), `TMPDIR`, `CI`, `GIT_AUTHOR_EMAIL`,
`GIT_COMMITTER_EMAIL`, `~/.lsh/state.json`, `~/.lsh/scratch/*.json`, the
stale markers, and the clone-local mode, latch and session stores through
`reviewtransaction`. Writes: `~/.lsh/state.json` (global mode, under the
install-state lock), the stale marker, the notice marker under the Git common
directory, and the clone-local stores through `reviewtransaction`. Spawns
`git` (audit actor and repository resolution). The console question goes to
stderr; stdout carries only the command output.

## 3. Rules shared with the rest of the package

- Any off wins; a clone may only disable; an unreadable switch is not a
  disabled switch (refusals name the file and the overwriting command).
- `status` never writes; usage errors precede the kill switch; the kill
  switch runs right after root resolution.
- The relayed question, the interactive prompt and the narration registry
  share one set of wording constants (2.6).
- `reviewStartConsentMode` values: `""` (none), `relay`, `granted`,
  `declined`, `granted-session`; `review_facade.go` parses `--consent` into
  them.

## 4. Seam

Built mechanically with a `go/types` scan of `./internal/cli` and its test
package, as in `cli-r2.md` §4. **159 entries in 4.1, 41 in 4.2** (the counts
include the uses by `cli_r5_contract_test.go`; without it 4.1 has 129).
Outside `internal/cli`: `internal/app` (`RunReviewMode`, `RunReviewConsent`),
`internal/tui` (`ReviewModeStatus`, `SetGlobalReviewMode` as values), and
`internal/reviewtransaction` tests (`RunReviewMode`).

### 4.1 Identifiers the unit defines and others use

Signatures a rewrite must keep:

```go
func RunReviewMode(args []string, stdout io.Writer) error
func RunReviewConsent(args []string, stdout io.Writer) error
func ReviewModeStatus(ctx context.Context, repo string) (reviewtransaction.RDDModeStatus, error)
func SetGlobalReviewMode(ctx context.Context, repo string, enabled bool) (reviewtransaction.RDDModeStatus, error)
func reviewModeStatus(ctx context.Context, repo string) (reviewtransaction.RDDModeStatus, error)
func reviewModeStatusResolved(status reviewtransaction.RDDModeStatus) bool
func globalOnlyReviewModeStatus(global reviewtransaction.RDDGlobalMode) reviewtransaction.RDDModeStatus
func readGlobalRDDMode() (reviewtransaction.RDDGlobalMode, error)
func writeGlobalRDDMode(operation string) error
func reviewModeUnreadable(ctx context.Context, repo string, global reviewtransaction.RDDGlobalMode, err error) error
func reviewModeUnsafePathRefusal(err error) error
func reviewModeUnsupportedFilesystemRefusal(err error) error
func reviewModeRepositoryRequiredRefusal(err error) error
func quotePOSIXShellToken(path string) string
func reviewModeLabel(mode reviewtransaction.RDDMode) string
func reviewDrivenDevelopmentDisabled(ctx context.Context, repo string) (bool, error)
func authorizeReviewStart(ctx context.Context, repo string, assessment reviewtransaction.RiskAssessment, consent reviewStartConsentMode,
	negotiated bool, runtimeAgent string, prepare func() (reviewtransaction.CompactAtomicStartRequest, error)) (reviewtransaction.CompactAtomicStartRequest, error)
func authorizeReviewStartConsent(ctx context.Context, repo string, assessment reviewtransaction.RiskAssessment, consent reviewStartConsentMode, negotiated bool) error
func recordReviewConsentAsked(ctx context.Context, repo string) error
func reviewConsentNoticeAlreadyShown(ctx context.Context, repo string) (bool, error)
func readReviewConsentAnswer(input io.Reader) (string, error)
func normalizeReviewConsentLocale(value string) (reviewConsentLocale, error)
func reviewConsentPrompt(assessment reviewtransaction.RiskAssessment) string
func reviewConsentPromptWithSession(assessment reviewtransaction.RiskAssessment) string
func reviewConsentReason(assessment reviewtransaction.RiskAssessment) string
func reviewConsentRiskEvidence(assessment reviewtransaction.RiskAssessment) []string
func reviewConsentEvidencePhrases(reasons []reviewtransaction.RiskReason) []string
func reviewConsentSpanishReason(assessment reviewtransaction.RiskAssessment) string
func reviewConsentSpanishRiskEvidence(assessment reviewtransaction.RiskAssessment) []string
func reviewConsentSpanishEvidencePhrases(reasons []reviewtransaction.RiskReason) []string
var reviewConsole = defaultReviewConsole // func() reviewConsentSession; reassigned by tests
type reviewConsentSession struct { Interactive bool; Input io.Reader; Output io.Writer }
func newReviewIntegrationConsentResult(snapshot reviewtransaction.Snapshot, assessment reviewtransaction.RiskAssessment, followUpBase string, runtimeAgent string, locale reviewConsentLocale) (ReviewIntegrationConsentResult, error)
func newReviewIntegrationConsentResultOffering(snapshot reviewtransaction.Snapshot, assessment reviewtransaction.RiskAssessment, followUpBase string, runtimeAgent string, locale reviewConsentLocale, offerSession bool) (ReviewIntegrationConsentResult, error)
func validateReviewConsentInvocations(result ReviewIntegrationConsentResult, followUpBase string) error
func (result ReviewIntegrationConsentResult) Validate() error
func resolveReviewSessionID() string
func reviewSessionPermissionHeld(ctx context.Context, repo string) bool
func rememberReviewSessionPermission(ctx context.Context, repo string) error
func resolveReviewMutationRoot(ctx context.Context, cwd string) (string, error)
func resolveReviewOperationRoot(ctx context.Context, cwd string, operation reviewtransaction.RDDOperation) (string, error)
func authorizeReviewAuthorityMutation(ctx context.Context, repo string) error
func formatReviewTargetEvidence(snapshot reviewtransaction.Snapshot) string
func parseReviewTargetEvidenceToken(token string) (reviewTargetEvidence, error)
func (e reviewTargetEvidence) identity() string
func reviewTargetEvidenceDifferences(expected, actual reviewTargetEvidence) []string
func reviewConsentStaleMarkerPath(home, repo string) string
func recordReviewConsentStaleRefusal(repo, targetIdentity string) error
func readReviewConsentStaleMarker(repo string) (reviewConsentStaleMarker, bool, error)
func reviewNegotiatedStaleTargetRefusal(targetIdentity, evidenceToken string, snapshot reviewtransaction.Snapshot, consentMode reviewStartConsentMode, repo string) error
func validReviewTargetDriftComponents(components ReviewIntegrationNegotiatedComponents) bool
func reviewSelfRecoveryReason(shape reviewSelfRecoveryShape) string
func reviewSelfRecoveryShapeForRecover(predecessor reviewtransaction.State, targetChanged bool) (reviewSelfRecoveryShape, bool)
func reviewAuditActor(ctx context.Context, root string) string
func reviewGitConfigValue(ctx context.Context, root, key string) string
func reviewNarrationStripCodeSpans(text string) string
func reviewNarrationContainsWord(lowered, word string) bool
func (scope ReviewModeUnreadableScope) commands() []string
type ReviewModeResult struct { Schema, Operation, Scope string; Status reviewtransaction.RDDModeStatus } // tags schema, operation, scope, status
type ReviewModeUnreadableScope struct { Scope, Path, Repo string; GlobalOnly bool }
type ReviewModeUnreadableError struct { Scopes []ReviewModeUnreadableScope; Cause error } // pointer receiver Error, Unwrap
type reviewModeUnsafePathError struct { Path string; Directory bool; Cause error }
type reviewModePrivateModeIneffectiveError struct { Path string; Cause error }
type reviewModeUnsupportedFilesystemError struct { Refusal *reviewtransaction.UnsupportedAuthorityFilesystemError; Cause error }
type reviewModeRepositoryRequiredError struct{ Cause error }
type reviewTargetEvidence struct { Kind, Projection, BaseTree, CandidateTree, PathsDigest string }
type reviewConsentStaleMarker struct { Schema, RefusedTargetIdentity string; FirstRefusedAt, LastRefusedAt time.Time }
type reviewNarrationEmission struct { ID string; Tier reviewNarrationTier; Statement string }
type reviewStartConsentMode string
type reviewConsentLocale string
type reviewSelfRecoveryShape string
type ReviewIntegrationConsentChoice = consentenvelope.Choice
type ReviewIntegrationConsentOffPath = consentenvelope.OffPath
```

Full list (kind, name, production users, number of test files):

- const `ReviewIntegrationConsentSchemaIDV2` — 1 test file
- const `ReviewIntegrationConsentSchemaIDV3` — 2 test files
- const `ReviewIntegrationConsentSchemaV2` — 2 test files
- const `ReviewIntegrationConsentSchemaV3` — `review_capabilities.go`, `review_run.go`; 5 test files
- const `ReviewModeSchema` — 2 test files
- const `reviewConsentActionRequired` — `review_run.go`; 2 test files
- const `reviewConsentLocaleEnglish` — 1 test file
- const `reviewConsentLocaleSpanish` — 1 test file
- const `reviewConsentMediumReason` — 1 test file
- const `reviewConsentModeDeclined` — `review_facade.go`; 1 test file
- const `reviewConsentModeGrantedSession` — `review_facade.go`; 1 test file
- const `reviewConsentModeGranted` — `review_facade.go`; 2 test files
- const `reviewConsentModeNone` — `review_facade.go`; 1 test file
- const `reviewConsentModeRelay` — `review_facade.go`, `review_next_transition.go`; 1 test file
- const `reviewConsentOffPathCommand` — 3 test files
- const `reviewConsentSkippedNotice` — 3 test files
- const `reviewConsentStaleMarkerSchema` — 2 test files
- const `reviewConsentStaleMarkerWindow` — `review_stop_hook.go`; 2 test files
- const `reviewModeDisableCloneCaveat` — `review_correction_context.go`; 1 test file
- const `reviewModeDisableCloneCommand` — `review_correction_context.go`; 1 test file
- const `reviewModeScopeBoth` — 1 test file
- const `reviewModeScopeGlobal` — 1 test file
- const `reviewNarrationTierA` — 2 test files
- const `reviewNarrationTierC` — 2 test files
- const `reviewSelfRecoveryFallbackActor` — 1 test file
- const `reviewSelfRecoveryShapeRecoverApproved` — 1 test file
- const `reviewSelfRecoveryShapeRecoverCorrectionRequired` — 1 test file
- const `reviewSelfRecoveryShapeRecoverEscalatedAccountingOnly` — 1 test file
- const `reviewSelfRecoveryShapeRecoverEscalatedChangedTarget` — 1 test file
- const `reviewSelfRecoveryShapeRecoverInvalidated` — 1 test file
- field `ReviewIntegrationConsentResult.Action` — 7 test files
- field `ReviewIntegrationConsentResult.Agent` — 6 test files
- field `ReviewIntegrationConsentResult.Blocking` — 4 test files
- field `ReviewIntegrationConsentResult.ChangedFiles` — 3 test files
- field `ReviewIntegrationConsentResult.ChangedLines` — 2 test files
- field `ReviewIntegrationConsentResult.Choices` — 16 test files
- field `ReviewIntegrationConsentResult.Contract` — 3 test files
- field `ReviewIntegrationConsentResult.Headline` — 3 test files
- field `ReviewIntegrationConsentResult.OffPath` — 3 test files
- field `ReviewIntegrationConsentResult.Operation` — 2 test files
- field `ReviewIntegrationConsentResult.Projection` — 2 test files
- field `ReviewIntegrationConsentResult.Reason` — 3 test files
- field `ReviewIntegrationConsentResult.RiskEvidence` — 2 test files
- field `ReviewIntegrationConsentResult.RiskLevel` — 4 test files
- field `ReviewIntegrationConsentResult.Schema` — 6 test files
- field `ReviewIntegrationConsentResult.TargetIdentity` — 4 test files
- field `ReviewIntegrationConsentResult.Value` — 2 test files
- field `ReviewModeResult.Operation` — 2 test files
- field `ReviewModeResult.Schema` — 2 test files
- field `ReviewModeResult.Scope` — 3 test files
- field `ReviewModeResult.Status` — 8 test files
- field `ReviewModeUnreadableError.Scopes` — 3 test files
- field `ReviewModeUnreadableScope.GlobalOnly` — 1 test file
- field `ReviewModeUnreadableScope.Path` — 2 test files
- field `ReviewModeUnreadableScope.Repo` — 2 test files
- field `ReviewModeUnreadableScope.Scope` — 2 test files
- field `reviewConsentSession.Input` — 2 test files
- field `reviewConsentSession.Interactive` — 2 test files
- field `reviewConsentSession.Output` — 2 test files
- field `reviewConsentStaleMarker.FirstRefusedAt` — 2 test files
- field `reviewConsentStaleMarker.LastRefusedAt` — `review_stop_hook.go`; 3 test files
- field `reviewConsentStaleMarker.RefusedTargetIdentity` — 3 test files
- field `reviewConsentStaleMarker.Schema` — 3 test files
- field `reviewModePrivateModeIneffectiveError.Path` — 1 test file
- field `reviewModeUnsafePathError.Directory` — 1 test file
- field `reviewModeUnsafePathError.Path` — 1 test file
- field `reviewModeUnsupportedFilesystemError.Refusal` — 1 test file
- field `reviewNarrationEmission.ID` — 1 test file
- field `reviewNarrationEmission.Statement` — 3 test files
- field `reviewNarrationEmission.Tier` — 2 test files
- field `reviewTargetEvidence.BaseTree` — 2 test files
- field `reviewTargetEvidence.CandidateTree` — 2 test files
- field `reviewTargetEvidence.Kind` — 2 test files
- field `reviewTargetEvidence.PathsDigest` — 2 test files
- field `reviewTargetEvidence.Projection` — 2 test files
- func `ReviewModeStatus` — `doctor_status.go`, `guard_signal.go`; 1 test file
- func `RunReviewConsent` — 2 test files
- func `RunReviewMode` — 23 test files
- func `SetGlobalReviewMode` — 2 test files
- func `authorizeReviewAuthorityMutation` — `review_artifact.go`, `review_capture_unachievable.go`, `review_correction_plan_capture.go`, `review_provider_role_capture.go`, `review_repair.go`; 1 test file
- func `authorizeReviewStartConsent` — 1 test file
- func `authorizeReviewStart` — `review_facade.go`; 1 test file
- func `formatReviewTargetEvidence` — `review_facade.go`, `review_next_transition.go`; 2 test files
- func `globalOnlyReviewModeStatus` — 1 test file
- func `newReviewIntegrationConsentResultOffering` — 1 test file
- func `newReviewIntegrationConsentResult` — `review_facade.go`; 1 test file
- func `normalizeReviewConsentLocale` — `review_facade.go`; 1 test file
- func `parseReviewTargetEvidenceToken` — `review_facade.go`, `review_next_transition.go`; 2 test files
- func `quotePOSIXShellToken` — 2 test files
- func `readGlobalRDDMode` — `review_stop_hook.go`
- func `readReviewConsentAnswer` — 1 test file
- func `readReviewConsentStaleMarker` — `review_stop_hook.go`; 2 test files
- func `recordReviewConsentAsked` — 1 test file
- func `recordReviewConsentStaleRefusal` — 2 test files
- func `rememberReviewSessionPermission` — 1 test file
- func `resolveReviewMutationRoot` — `review_correction_plan_capture.go`, `review_facade.go`, `review_reclaim.go`, `review_reopen_results.go`; 2 test files
- func `resolveReviewOperationRoot` — `review_abandon.go`; 1 test file
- func `resolveReviewSessionID` — 1 test file
- func `reviewAuditActor` — `review_facade.go`; 2 test files
- func `reviewConsentEvidencePhrases` — 4 test files
- func `reviewConsentNoticeAlreadyShown` — 2 test files
- func `reviewConsentPromptWithSession` — 1 test file
- func `reviewConsentPrompt` — 2 test files
- func `reviewConsentReason` — 2 test files
- func `reviewConsentRiskEvidence` — `review_facade.go`; 3 test files
- func `reviewConsentSpanishEvidencePhrases` — 3 test files
- func `reviewConsentSpanishReason` — 2 test files
- func `reviewConsentSpanishRiskEvidence` — 1 test file
- func `reviewConsentStaleMarkerPath` — 2 test files
- func `reviewDrivenDevelopmentDisabled` — `review_facade.go`; 1 test file
- func `reviewGitConfigValue` — 1 test file
- func `reviewModeLabel` — 1 test file
- func `reviewModeRepositoryRequiredRefusal` — 2 test files
- func `reviewModeStatusResolved` — `guard_signal.go`; 1 test file
- func `reviewModeStatus` — `review_facade.go`
- func `reviewModeUnreadable` — 2 test files
- func `reviewModeUnsafePathRefusal` — 1 test file
- func `reviewModeUnsupportedFilesystemRefusal` — 1 test file
- func `reviewNarrationContainsWord` — 2 test files
- func `reviewNarrationStripCodeSpans` — 2 test files
- func `reviewNegotiatedStaleTargetRefusal` — `review_facade.go`; 2 test files
- func `reviewSelfRecoveryReason` — `review_facade.go`; 2 test files
- func `reviewSelfRecoveryShapeForRecover` — `review_facade.go`; 2 test files
- func `reviewSessionPermissionHeld` — 1 test file
- func `reviewTargetEvidenceDifferences` — 2 test files
- func `validReviewTargetDriftComponents` — `review_operation_contract.go`; 1 test file
- func `validateReviewConsentInvocations` — 2 test files
- func `writeGlobalRDDMode` — 1 test file
- method `ReviewIntegrationConsentResult.Validate` — 7 test files
- method `ReviewModeUnreadableScope.commands` — 3 test files
- method `reviewModeUnsupportedFilesystemError.Error` — 1 test file
- method `reviewTargetEvidence.identity` — `review_facade.go`, `review_next_transition.go`; 2 test files
- type `ReviewIntegrationConsentChoice` — 1 test file
- type `ReviewIntegrationConsentResult` — 10 test files
- type `ReviewModeResult` — 1 test file
- type `ReviewModeUnreadableError` — 3 test files
- type `ReviewModeUnreadableScope` — 1 test file
- type `reviewConsentLocale` — 1 test file
- type `reviewConsentSession` — 2 test files
- type `reviewConsentStaleMarker` — 1 test file
- type `reviewModePrivateModeIneffectiveError` — 1 test file
- type `reviewModeRepositoryRequiredError` — 1 test file
- type `reviewModeUnsafePathError` — 1 test file
- type `reviewModeUnsupportedFilesystemError` — 1 test file
- type `reviewSelfRecoveryShape` — 2 test files
- type `reviewStartConsentMode` — `review_facade.go`; 1 test file
- type `reviewTargetEvidence` — 2 test files
- var `errReviewConsentDeclineWithoutQuestion` — 1 test file
- var `errReviewConsentQuestionRequired` — `review_facade.go`; 1 test file
- var `errReviewDeclinedForCandidate` — `review_facade.go`, `review_operation_contract.go`; 3 test files
- var `errReviewSessionUnavailable` — 1 test file
- var `reviewConsentPromptNarration` — 1 test file
- var `reviewConsole` — 2 test files
- var `reviewNarrationBannedUncertaintyPhrases` — 2 test files
- var `reviewNarrationBannedVocabulary` — 2 test files
- var `reviewNarrationRegistry` — 3 test files
- var `reviewStopReasonNarration` — 4 test files
- var `reviewTargetDriftComponentNames` — `review_operation_contract.go`; 1 test file
- var `reviewTargetEvidenceTreePattern` — `review_status_contract.go`

### 4.2 Identifiers the unit uses from the rest of `internal/cli`

Do not redefine these. Defining file shown.

| Kind | Identifier | Defined in |
|---|---|---|
| const | `ReviewIntegrationContractV2` | `review_capabilities.go` |
| const | `reviewCorrectionContextBudgetCode` | `review_correction_context.go` |
| const | `reviewUndeclaredRuntimeIdentitySlot` | `review_facade.go` |
| field | `ReviewIntegrationFailureContext.TargetDrift` | `review_operation_contract.go` |
| field | `ReviewIntegrationNegotiatedComponents.BaseTree` | `review_operation_contract.go` |
| field | `ReviewIntegrationNegotiatedComponents.CandidateTree` | `review_operation_contract.go` |
| field | `ReviewIntegrationNegotiatedComponents.Kind` | `review_operation_contract.go` |
| field | `ReviewIntegrationNegotiatedComponents.PathsDigest` | `review_operation_contract.go` |
| field | `ReviewIntegrationNegotiatedComponents.Projection` | `review_operation_contract.go` |
| field | `ReviewIntegrationTargetDrift.Actual` | `review_operation_contract.go` |
| field | `ReviewIntegrationTargetDrift.DifferingComponents` | `review_operation_contract.go` |
| field | `ReviewIntegrationTargetDrift.Expected` | `review_operation_contract.go` |
| field | `reviewPreflightReason.Code` | `review_operation_contract.go` |
| field | `reviewPreflightReason.Context` | `review_operation_contract.go` |
| field | `reviewPreflightReason.Message` | `review_operation_contract.go` |
| field | `reviewPreflightReason.NextAction` | `review_operation_contract.go` |
| field | `reviewPreflightReason.RetrySafeFalse` | `review_operation_contract.go` |
| func | `authorizeManagedReviewerAssets` | `review_asset_provenance.go` |
| func | `checkManagedReviewerAssets` | `review_asset_provenance.go` |
| func | `facadeProjection` | `review_facade.go` |
| func | `managedAssetsContinuation` | `review_operation_contract.go` |
| func | `newReviewFlagSet` | `review.go` |
| func | `parseReviewFlags` | `review.go` |
| func | `reviewCorrectionContextBudgetAction` | `review_correction_context.go` |
| func | `reviewHelpRequested` | `review.go` |
| func | `reviewImmutableRuntimeCapability` | `review_transport_capability.go` |
| func | `reviewPreflightRefusalWithContinuation` | `review_operation_contract.go` |
| func | `reviewPreflightRefusal` | `review_operation_contract.go` |
| func | `reviewToolFaultDefectClause` | `review_defect_report.go` |
| func | `validReviewCapabilitySHA256` | `review_capabilities.go` |
| func | `withInstallStateLock` | `install_state_lock.go` |
| method | `managedAssetProvenance.refusal` | `review_asset_provenance.go` |
| method | `managedAssetProvenance.staleAssetIdentities` | `review_asset_provenance.go` |
| method | `managedAssetProvenance.stale` | `review_asset_provenance.go` |
| method | `reviewImmutableRuntimePolicy.supportsImmutableReceiptReview` | `review_transport_capability.go` |
| type | `ReviewIntegrationFailureContext` | `review_operation_contract.go` |
| type | `ReviewIntegrationNegotiatedComponents` | `review_operation_contract.go` |
| type | `ReviewIntegrationTargetDrift` | `review_operation_contract.go` |
| type | `reviewPreflightReason` | `review_operation_contract.go` |
| var | `reviewPreflightManagedAssetsReason` | `review_operation_contract.go` |
| var | `reviewPreflightStaleTargetReason` | `review_operation_contract.go` |

The contract test also calls `(*reviewIntegrationPreflightError).classification`
(`review_operation_contract.go`) to read the refusal reasons.

### 4.3 File names and build tags

No file of the unit has a build constraint; keep every name:

- the refusal and deadcode baselines key entries by file (4.5);
- `review_offer_absence_guard_test.go` parses `review_mode.go` and forbids
  calls to `OfferReviewAfterVerify` and `ReviewCore` in it.

### 4.4 Names declared by test files

Non-test code must not declare: every name starting with `contractR5`
(`contractR5ErrorText`, `contractR5Git`, `contractR5Home`, `contractR5Repo`,
`contractR5Mode`, `contractR5Human`, `contractR5ModeJSON`,
`contractR5ModeUsageLines`, `contractR5ModeFlagUsage`, `contractR5Drive`,
`contractR5Reasons`, `contractR5Category`, `contractR5EnvelopeEnglish`,
`contractR5EnvelopeSpanish`, `contractR5Session`, `contractR5Classify`),
every `Test…` name, the helpers of the existing tests around the unit
(section 5, for example `reviewModeHome`, `reviewEnabledHome`,
`reviewSessionScope`, `allReviewSelfRecoveryShapes`,
`reviewOfferAbsenceScopedCLIFiles`) and the package-wide list in
`docs/specs/go/cli-r8.md` §4.4. `go vet ./internal/cli` reports any collision.

### 4.5 Source-scanning tests and baselines

- **`.deadcode-baseline.txt`** lists two entries of `review_narration.go`:
  `reviewNarrationContainsWord` and `reviewNarrationStripCodeSpans` (used by
  tests only). Every other function of the unit must stay reachable from
  `main`.
- **Refusal ratchet** (`TestEveryProductionRefusalNamesResolutionOrDeclaresByDesign`).
  Frozen literals:
  - `review_mode.go` (5):

```text
review consent console has no input
review declined for this candidate
unexpected review mode argument %q
unknown review mode command %q
unknown review mode scope %q
```

  - `review_start_target_evidence.go` (8):

```text
--target-evidence base_tree is not a Git tree hash
--target-evidence candidate_tree is not a Git tree hash
--target-evidence carries an empty kind or projection
--target-evidence must be %s:kind:projection:base_tree:candidate_tree:paths_digest
--target-evidence paths_digest is not a sha256 digest
review start target does not match the freshly built snapshot
the negotiated candidate moved between negotiation and answer: %s changed; wait for concurrent writes to settle, then re-derive the next transition with review.status before spending another consent answer
the negotiated identity hash drifted while every evidence component matches the live workspace; this is a review derivation defect, do not retry the same request; report it
```

  - no frozen entries for the other six files.

  By-design markers today: `review_mode.go` 1 (`operator-knowledge`: the
  locale refusal), `review_consent_contract.go` 9 (all `world-action`: the
  invocation-binding refusal and the eight literal `Validate` refusals),
  none elsewhere. The four `Error()` methods of `review_mode.go` and the
  `errReviewSessionUnavailable` sentinel are reported as runtime-built
  (unanalyzable). Every other literal refusal names an `lsh` command or wraps
  with `%w`. **Field-carried**: `review_session_permission.go` assigns one
  `Message:` (the session-unavailable reason, 2.9) that names no exit; it
  counts against the package ceiling of 70. Do not add more.
- **Named review continuations** (`review_named_continuation_test.go`): the
  unit's literals name `lsh review mode` (with `--scope`, `--cwd`,
  `--global-only`, `--json`), `consent`, `start` (`--projection`), `status`
  (`--cwd`, `--contract`, `--agent`, `--next-transition`, `--base-ref`,
  `--committed-only`), `reopen-results`, `abandon`, `capture-unachievable`
  (`--withdraw`) and `repair`; each flag must exist on that verb.
- **Narration tests** (`review_narration_test.go`): the `stop:` keys must be
  in bijection with the literal `reviewStopTransition("…")` codes of
  `review_next_transition.go`; every statement passes the vocabulary and
  uncertainty bans outside code spans; any statement naming
  `lsh review mode disable` uses the clone-scoped form with its caveat; named
  commands are complete.
- **`TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`**: no
  literal `--agent <compiled agent id>` in a command string (the narration
  uses `reviewUndeclaredRuntimeIdentitySlot` or `<agent>`).
  **`TestSourceStringsHaveNoRetiredWorkflowText`** applies. Both skip
  `_test.go`.
- **`TestEveryDocumentedSchemaIdentityIsImplemented`**: this unit is the only
  production carrier of `lsh.review-integration.consent/v3` (1.2).
- **Consent fixtures**: the byte round-trip of 1.2.
- `internal/gofmtcheck` requires gofmt-clean files.

## 5. Tests

Existing tests around the unit: `review_mode_test.go`,
`review_mode_global_only_test.go`, `review_mode_global_only_unix_test.go`,
`review_mode_recovery_test.go`, `review_mode_damaged_authority_test.go`,
`review_session_permission_test.go`, `review_consent_relay_test.go`,
`review_consent_envelope_bytes_test.go`,
`review_consent_runtime_identity_test.go`, `review_audit_actor_test.go`,
`review_self_recovery_reason_test.go`, `review_start_target_evidence_test.go`,
`review_narration_test.go`, `review_disabled_reach_test.go`,
`review_stop_hook_test.go`, `review_status_rdd_mode_test.go`,
`review_negotiated_stderr_silence_test.go`,
`review_recover_self_derivation_test.go`, the two
`internal/reviewtransaction/review_mode_*_cli_unix_test.go` files, and the
source scans of 4.5.

Added: `internal/cli/cli_r5_contract_test.go` (14 tests, `TestContractR5…`):
the exact mode and consent usage texts and every parser refusal (no state
written); human and JSON mode outputs across default, clone and global
writes, the clone-enable note, the outside-repository cases and
`--global-only`; an unreadable global value (error text, fail-closed JSON,
the `--global-only` repair); every mode refusal text and the refusal
classification order; the status projections; the kill switch per operation
while off; the console ceremony step by step (prompt, notices, latch, notice
marker mode and content, silent negotiated run); START authorization order;
every English and Spanish wording source; the exact consent documents and
every `Validate` refusal; `review consent` outputs and session resolution
under a temporary `HOME`/`TMPDIR`; the evidence token, its refusals, the
three stale-target branches with their reasons and context JSON, and the
stale marker path, modes and content; the narration registry (sizes, tiers,
the stop-statement digest); the self-recovery reasons and the audit-actor
environment fallbacks. All under a temporary `HOME` and temporary Git
repositories.

### Not pinned by a test

- The managed-asset gate inside `authorizeReviewStart` and the `abandon`
  branch of `resolveReviewOperationRoot` with stale assets (need a recorded
  asset digest that differs; the asset-provenance tests cover the gate).
- Clone-local unsafe-path, private-mode and unsupported-filesystem refusals
  produced by real stores (platform dependent; only constructed values are
  pinned here, the unix tests in `internal/reviewtransaction` cover the rest).
- The damaged-latch line (`lsh reviewed this change without asking: …`) and
  the "could not remember the answer" line.
- `defaultReviewConsole` and `reviewConsoleInteractive` (need a terminal).
- Write failures of `writeGlobalRDDMode`, the notice marker and the stale
  marker.
- The `--expected-revision` compare-and-set mismatch on a clone write.

## 6. Defects and oddities (pinned as-is)

1. **`reviewDrivenDevelopmentDisabled` drops errors.** Any resolution failure
   other than an unsafe path returns `(false, nil)`: an unreadable switch
   counts as enabled, which is the intended fail-closed direction, but the
   error itself is discarded.
2. **The scope refusal quotes the raw value** (`" x "`) while the check uses
   the trimmed one.
3. **Clone enable under a global off reports `start is rejected`.** The
   error comes from `reviewtransaction` and names the START operation although
   the user ran `enable`; the human output still prints the status and note.
4. **`--expected-revision` and `--scope` are silently ignored** for global
   writes and for `status`.
5. **Two marker permission policies**: the notice marker is 0644 under 0755
   directories, the stale marker 0600 under 0700.
6. **The stale marker keeps `first_refused_at` across targets**: an existing
   marker for a different refused target still donates its first time.
7. **Answer `3` without a session prints the unknown-answer notice**, and only
   the first line of input is read; a partial last line without `\n` counts.
8. **The Spanish value sentence is stronger** than the English one
   ("considerablemente más seguro" against "safer").
9. **A blank-only reason path renders the bare subject**, and a non-blank path
   is printed untrimmed.
10. **`Validate` accepts upper-case hex** in the target identity
    (`hex.DecodeString`), and still accepts the historical v2 shape that the
    builder never emits.
11. **`ReviewModeUnreadableScope.label`** calls every scope other than `clone`
    `global`.
12. **`reviewNarrationWordRegexpCache` is an unlocked package map**, safe only
    because the helper is used by sequential tests.
13. **The session ledger owner is not verified**: a forged ledger can make a
    process look like a session, which at most skips the question.
14. **Two deadcode-baseline entries** (`reviewNarrationContainsWord`,
    `reviewNarrationStripCodeSpans`) are production code reachable only from
    tests.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_audit_actor_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_consent_envelope_bytes_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_consent_relay_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_consent_runtime_identity_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_disabled_reach_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_mode_damaged_authority_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_mode_global_only_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_mode_global_only_unix_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_mode_recovery_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_mode_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_narration_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_negotiated_stderr_silence_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_offer_absence_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_recover_self_derivation_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_self_recovery_reason_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_session_permission_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_target_evidence_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_status_rdd_mode_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_stop_hook_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/reviewtransaction/review_session_permission_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/tui/review_mode_test.go` | deleted; covered by `internal/tui/tui_model_contract_test.go` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`.
