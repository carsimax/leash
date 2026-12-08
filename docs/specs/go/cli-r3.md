# Package `internal/cli`, unit R3 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/cli`

Files of this unit (all `package cli`, no build tags):
`review_next_transition.go`, `review_intended_untracked.go`,
`review_escalation.go`, `review_assess.go`, `review_request_context.go`.
The rest of the package is not part of the unit and must keep compiling
against it; section 4 lists what it and the tests rely on. This unit has the
widest seam of the package: STATUS and START (R1, R2), the closures (R7), the
provider roles (R6), `review run` and the Stop hook (R9) all build on its
transition vocabulary.

## 1. Purpose

The unit owns one command and the shared vocabulary every other review verb
prints:

| Command | Entry point | What it does |
|---|---|---|
| review assess | `RunReviewAssess` | prints the read-only risk assessment START would use for the current candidate, whether review is due, and (when due) the exact STATUS preflight command |

`runReviewCommand` (R1, `review_facade.go`) dispatches `lsh review assess`
to `RunReviewAssess` with the remaining arguments and does **not** wrap its
error (assess is not a negotiated operation: its registry row
`{assess, review.assess}` in R4 owns only the verb). `review_run.go` (R9)
calls it in process through the dispatcher and `review_stop_hook.go` (R9)
calls `RunReviewAssess` directly.

Around the command the unit provides:

- the **next-transition model** (`ReviewNextTransition` and its nested
  types), the single STATUS routing decision `newReviewNextTransition` /
  `resolveReviewNextTransition`, and the builders every other unit uses to
  emit transitions (`reviewExecuteTransition`, `reviewCollectTransition`,
  `reviewStopTransition`, the tokenizer, the command-line renderer, binding
  and argument helpers, the reason descriptions and the forecast);
- the **intended-untracked declaration**: the two flag types, the selection
  JSON decoder, the shape check, the workspace scope resolution, the
  selection-required refusal, the STATUS collect offer and the START argument
  echo;
- the **agent escalation** (`--escalate-item`, `--escalate-reason`) and the
  **lens selection** (`--lenses`, `--lenses-reason`) parsers shared by START
  and assess, with their consent follow-up words;
- the **request context** (`--request-context`): file reading rules, the
  verify-section cut, the frozen view and the reviewer instruction paragraph;
- `reviewFlagProvided`, a generic "was this flag given" scan used by assess,
  START, escalation, lens selection and `review run`.

Dependencies (by function):

| Package | Used for |
|---|---|
| `internal/reviewtransaction` | `WithGitIdentityMemo`, `PrepareReviewRepositoryRoot`, `SnapshotBuilder` (`HasDirtyTrackedChanges`, `Build`, `AssessSnapshotRisk`, `IntendedUntrackedInventory`, `ValidateIntendedUntrackedSelection`), `CompactTargetConsumed`, `AcknowledgedPassivePredecessor`, `NewArtifactSubject`, `ValidateReviewRepositoryContextHandle`, `ReviewLensFor`, `ValidateLensSelectionReason`, `ErrCorrectionPlanRequestUnbuildable`, `AuthorityDispositionAuthorizationSchema`, `AgentEscalationReasonMax` (500), `LensSelectionReasonMax` (500); types `Target`, `Snapshot`, `CompactState`, `RiskAssessment`, `RiskReason`, `CompactAgentEscalation`, `CorrectionPlanRequest`, `TargetedValidationRequest`, `ApprovedCompactAcknowledgement`, `CompactAbandonEligibility`, `CompactUnachievableLensAttempt`, `ArtifactSubject`, `FrozenCandidateContext`, `ChangedPathManifestEntry`, `ArtifactAdmissionDecision`, `RDDModeStatus`, `GateKind`; the target-kind, projection, applicability, action, replayability, state, risk-level, recovery-disposition and lens constants |
| `internal/reviewerprovider` | `RoleRefuter`, `RoleTargetedValidator` (through R6's `reviewProviderRole`) |
| `internal/model` | `AgentID` |
| `internal/pathquote` | `ShellWord` (POSIX shell word: bare when allowlisted, else single-quoted with `'\''` splicing) |
| standard library | `context`, `encoding/hex`, `encoding/json`, `errors`, `fmt`, `io`, `os`, `strconv`, `strings`, `unicode/utf8` |

### 1.1 `lsh review assess`: flags, usage, output, exit codes

Flag set: R8's `newReviewFlagSet("review assess", stdout, <details>)` with
**stdout** as the help writer, parsed by `parseReviewFlags` (the `--name=value`
or `--name value` forms; R8 §2.1). Flags, in the order the help prints them
(alphabetical; help is generated):

| Flag | Kind (default) | Meaning |
|---|---|---|
| `--agent` | string (`""`) | runtime identity carried on `next_transition`; checked, never dispatched |
| `--base-ref` | string (`""`) | assess the committed base-to-HEAD range from this revision instead of current changes |
| `--committed-only` | bool (`false`) | acknowledge that `--base-ref` leaves dirty tracked changes out |
| `--cwd` | string (`.`) | repository path |
| `--escalate-item` | string (`""`) | one high-risk item 1-6 that raises the tier to high |
| `--escalate-reason` | string (`""`) | one-line reason for the escalation |
| `--expected-untracked-inventory` | single-value (unset) | inventory digest from STATUS |
| `--intended-untracked` | repeated path | untracked path to include |
| `--json` | bool (`false`) | print the JSON envelope instead of text |
| `--untracked-scope` | single-value (unset) | `exclude` or `select` |

The exact usage text (details sentence and the per-flag help sentences) is
pinned in `cli_r3_contract_test.go` (`contractR3AssessUsage`). `-h`/`--help`
anywhere prints the usage on stdout and succeeds with nothing else, even with
`--json`.

**Exit behavior of the binary.** `RunReviewAssess` returns `nil` on success
and on help: exit 0. Any returned error is printed by `cmd/lsh` as
`Error: <message>` on stderr with exit 1. There is no other exit code.

**JSON-mode failure envelope ("fail closed").** Whether JSON was requested is
decided **before** parsing, by `reviewFlagProvided(args, "--json")` (2.9).
When it is true, every failure path of assess first writes one
`lsh.review-assessment/v1` envelope to stdout and then returns the error:

```json
{
  "schema": "lsh.review-assessment/v1",
  "risk": "high",
  "reasons": [{"code": "unassessable", "detail": "<scrubbed error text>"}],
  "changed_paths": 0,
  "changed_lines": 0,
  "candidate": {"kind": "<kind>", "base_ref": "<trimmed --base-ref, omitted when empty>", "consumed": false},
  "review_due": true,
  "review_due_reason": "high_risk"
}
```

(printed indented like every review document, via `encodeReviewJSON`). The
detail is `reviewScrubDefectReportField(err.Error())` (R4). `candidate.kind`
is `current-changes` until a non-blank `--base-ref` has been read, then
`base-diff` with that trimmed ref; the envelope never carries
`next_transition`. A write error of the envelope is ignored. Without JSON a
failure prints nothing by itself. A flag-parse failure has already printed
the flag package line and the usage to stdout, so in JSON mode stdout holds
that text followed by the envelope (pinned).

### 1.2 JSON outputs

All documents go through `encodeReviewJSON` (R8: `json.Marshal`, so `<`, `>`
and `&` are escaped as `<` etc., then two-space indent and a final
newline) unless noted.

| Output | Schema id | Field order | Published schema |
|---|---|---|---|
| assessment | `lsh.review-assessment/v1` | `schema, risk, reasons, changed_paths, changed_lines, candidate, review_due, review_due_reason, next_transition?` | `contracts/review-integration/v2/schemas/assess.schema.json` (`$id` = `ReviewAssessmentSchemaID`) |
| assessment reason | — | `code, path?, detail?` | same |
| assessment candidate | — | `kind, base_ref?, consumed` | same |
| assessment next transition | — | `operation, command, arguments` | same |
| next transition | — | `kind, reason_code, execute?, collect?, correction_request?, continuation?, unachievable_lens_slots?` | STATUS schemas `status-v*.schema.json` (R2) |
| execution | — | `operation, command?, arguments, selector_arguments?, preconditions, binding, artifacts?` | `v2/schemas/transition-execution.schema.json` (digest-pinned by R6) |
| collection | — | `inputs` | STATUS schemas |
| collection input | — | `name, schema, capture_operation, arguments, submission?, artifact_subject?, base_tree?, candidate_tree?, changed_path_manifest?, validation_request?` | STATUS schemas |
| submission | — | `operation_token, argument_tokens, value?, values?` | STATUS schemas |
| submission value | — | `slot, domain, schema?, minimum?, maximum?, allowed_values?, substitution_location` | STATUS schemas |
| argument | — | `name, value, token?` | — |
| binding | — | `lineage_id?, revision?, target_identity, repository_context?` (`RepositoryRoot` is never serialized) | `v2/schemas/transition-binding.schema.json` |
| captured artifact | — | `schema, capability, sha256, lineage_id, target_identity, lens, selected_order, subject_hash, admission_decision` | — |
| unachievable slot | — | `lens, selected_order, subject_hash, reason, detail?, withdraw` | STATUS schemas |
| slot withdraw | — | `operation, command, arguments, binding` | — |
| intended-untracked selection (input) | `lsh.review-intended-untracked-selection/v1` | `schema, untracked_scope, expected_untracked_inventory, intended_untracked` | `v2/schemas/intended-untracked-selection.schema.json` (digest-pinned by R6) |

`?` marks `omitempty`. Consequences a rewrite must keep:

- `preconditions` is **not** omitempty: a nil slice renders `null`, an empty
  one `[]`. `arguments` of execution, input and withdraw likewise render
  `null` when nil.
- `selector_arguments` and `unachievable_lens_slots` are **pointers to
  slices** (so `ReviewNextTransition` stays comparable with `==`); a non-nil
  pointer to an empty slice renders `[]`.
- `changed_path_manifest` is a pointer to a slice for the same reason.
- `reasons` of the assessment is a plain slice: an envelope built with nil
  reasons would render `null`; the command always builds a non-nil slice.
- `minimum` and `maximum` are omitted at 0.

Assessment field values: `risk` is `passive`, `medium` or `high`;
`review_due_reason` is one of `high_risk`, `passive`, `under_budget`,
`already_reviewed` (the published enum also admits `slice_budget_reached`,
which is never emitted). `next_transition` is present exactly when
`review_due` is true.

## 2. Behavior

### 2.1 `RunReviewAssess`

Runs on `WithGitIdentityMemo(context.Background())`. Steps, in order; every
refusal goes through the fail-closed envelope of 1.1 when JSON was requested:

1. Parse. A parse error is returned as `parseReviewFlags` returns it
   (preflight-classified by R8). Then, if help was requested
   (`reviewHelpRequested(args)`), return `nil`.
2. Any positional argument:
   ``unexpected review assess argument "<first>"; run `lsh review assess --help` for the closed command form``
   (preflight, `invalid_request`).
3. Escalation (`parseReviewAssessEscalation`, 2.4); its error is
   preflight-wrapped.
4. Trim `--base-ref`; when non-empty the fail-closed candidate becomes
   `base-diff` with that ref.
5. When the trimmed `--agent` is non-empty, `reviewRuntimeWithImmutableTransport`
   (R4) with the **untrimmed** value; its error becomes
   `reviewPreflightRefusal(reviewImmutableTransportUnsupportedReason, err)`.
   The accepted runtime is kept for the next transition. Reviewer dispatch
   readiness is not checked.
6. `PrepareReviewRepositoryRoot(ctx, --cwd)`; error wrapped
   `review assess: resolve repository root: %w` (not classified). Note: this
   boundary runs `git init` in a directory that is provably not inside any
   repository (6.1).
7. Target: current changes, projection `workspace`, empty intended list. With
   a base ref: kind base-diff and that ref; `HasDirtyTrackedChanges` (error
   wrapped `review assess: detect dirty tracked changes: %w`); dirty without
   `--committed-only` refuses
   ``review assess with --base-ref omits dirty tracked changes; rerun `lsh review assess --base-ref <ref> --committed-only` to acknowledge committed-only scope``
   (preflight; `<ref>` is the trimmed ref, inserted raw). `--committed-only`
   without `--base-ref` is accepted and ignored.
8. Intended untracked: `intendedUntrackedScopeForTarget` (2.6) with the
   inventory command constant and the selection command `lsh review assess`;
   error preflight-wrapped as is. A scope that needs a selection refuses with
   `intendedUntrackedSelectionRequired(scope, <inventory command>, "lsh review assess")`
   (preflight). The target's intended list becomes the scope's `Intended`.
9. `builder.Build(ctx, target)`; error wrapped
   ``review assess could not build the candidate; correct --cwd or --base-ref and retry with `lsh review assess --help`: %w``.
10. `reviewStartEmptyCandidateScope(snapshot)` (R1: no paths, kind current or
    base-diff) refuses with
    ``the review assess candidate has no pending changes; already-committed work can be assessed by rerunning `lsh review assess --base-ref <commit>` naming the base to compare against``
    (preflight; the `<commit>` placeholder is literal).
11. `AssessSnapshotRisk`; error wrapped
    ``review assess could not classify the candidate; retry with `lsh review assess --help` or a narrower --base-ref: %w``.
12. Public tier (`reviewAssessPublicRisk`, 2.2); its error is returned as is.
13. Reasons projected (2.2), then the escalation applied
    (`escalateReviewAssessRisk`).
14. `CompactTargetConsumed(ctx, root, snapshot.Identity)`; error wrapped
    ``review assess could not read terminal consumption evidence; retry with `lsh review assess --help`: %w``.
15. "Already reviewed" is `consumed`, or, when not consumed,
    `AcknowledgedPassivePredecessor(ctx, root, snapshot)` returning true
    without error (its error is ignored: counts as false).
16. `reviewAssessDue(alreadyReviewed, risk, changedLines)`; when due, the
    next transition is `reviewAssessNextTransitionFor(root, runtime, trimmedBaseRef)`.
17. Result: `changed_paths` = number of snapshot paths, `changed_lines` from
    the assessment, candidate `{kind: snapshot kind, base_ref: trimmed ref,
    consumed: consumed}` (the exact consumption, not the passive-predecessor
    widening). With `--json` (the parsed flag, not the pre-scan) print the
    JSON; otherwise the text of 2.3.

Nothing is persisted and no lock beyond ordinary reads is taken (apart from
the `git init` of step 6).

### 2.2 Assessment helpers

- `reviewAssessPublicRisk(level)`: `RiskLow` → `passive`, `RiskMedium` →
  `medium`, `RiskHigh` → `high`; anything else is the error
  `review assess computed an unsupported risk level "<level>"; this is a defect in lsh itself, not a request error -- file it and retry with lsh review assess --help`.
- `reviewAssessmentReasons(reasons)`: always a non-nil slice of the same
  length; `code` and `path` copied; `detail` is the `; `-join of
  `signal: <signal>` (when the signal is set) and
  `mode <old> -> <new>` (when either mode is set; an empty side renders as an
  empty string, so `mode  -> 100755` is possible).
- `reviewAssessDue(consumed, risk, changedLines)`: first match wins —
  consumed → `(false, already_reviewed)`; risk `high` → `(true, high_risk)`;
  risk `medium` → `(false, under_budget)`; anything else →
  `(false, passive)`. `changedLines` is ignored.
- `escalateReviewAssessRisk(risk, reasons, escalation)`: nil escalation
  returns both unchanged. Otherwise `passive` and `medium` become `high`
  (any other value is kept) and one reason is appended:
  `{code: "agent_escalation", detail: "item <n> (<item label>): <reason>"}`.
- `reviewAssessHighRiskItems`: `1` data or irreversible effects, `2`
  security, `3` contracts others consume, `4` concurrency, `5` delivery or
  environment, `6` no test would catch a regression.
- `reviewAssessNextTransitionFor(root, runtime, baseRef)`: arguments in this
  order — `cwd`=root, `contract`=`lsh.review-integration/v2`, `agent` only
  when the runtime is non-empty, `next-transition`=`true`, and only with a
  non-empty base ref `base-ref`=ref and `committed-only`=`true`. Arguments are
  tokenized (2.8); `operation` `review.status`; `command` is
  `reviewTransitionCommandLine("review.status", tokens)`, so tokens with
  special characters are single-quoted (for example
  `lsh review status '--cwd=/r o' --contract=lsh.review-integration/v2 --next-transition=true`).
  The root is the resolved absolute root, never the raw `--cwd`.

### 2.3 Text output (`writeReviewAssessmentHuman`)

```text
Risk: <risk>
Candidate: <kind>[ (base-ref <ref>)]
Changed paths: <n>
Changed lines: <n>
review due: <yes|no> (<reason>)[ -> <next_transition.command>]
Reasons:
  - <code>[ (<path>)][: <detail>]
```

`Reasons:` and its lines are written only when there is at least one reason.
The first write error is returned. Exact output pinned in
`TestContractR3AssessHumanRendering`.

### 2.4 Agent escalation (`review_escalation.go`)

`reviewEscalationFromFlags(args, item, reason)` returns an escalation and a
fault (`reviewEscalationValid` = 0, `Unpaired`, `BadItem`, `BadReason`):

- item given = `reviewFlagProvided(args, "--escalate-item")` or the trimmed
  item is non-empty; reason given = `reviewFlagProvided(args, "--escalate-reason")`
  or the reason is non-empty (untrimmed).
- Neither given → `(nil, Valid)`. Exactly one → `Unpaired`.
- `strconv.Atoi` of the trimmed item failing, or a number that is not a key of
  `reviewAssessHighRiskItems` → `BadItem`.
- A reason that is blank after trimming or longer than
  `AgentEscalationReasonMax` (500) **bytes** → `BadReason`.
- Else `{Item: n, Reason: reason}` with the reason **untrimmed**.

Wordings: `parseReviewAssessEscalation` and `parseReviewStartEscalation`
render the three faults with their command name (`review assess` /
`review start`):

```text
review <cmd> --escalate-item and --escalate-reason must be passed together; rerun `lsh review <cmd> --escalate-item <1-6> --escalate-reason <text>`
review <cmd> --escalate-item "<item as given, %q>" must be an integer from 1 to 6 naming a high-risk item; rerun `lsh review <cmd> --escalate-item <1-6> --escalate-reason <text>`
review <cmd> --escalate-reason must be non-empty and at most 500 characters; rerun `lsh review <cmd> --escalate-item <1-6> --escalate-reason <text>` with a one-line reason
```

(the limit is formatted from the constant). Neither function classifies; the
callers do.

- `escalateReviewStartAssessment(assessment, escalation)`: nil → unchanged.
  Else level `RiskHigh` (whatever it was), `DominantLens` cleared, and a
  reason `{Code: RiskReasonAgentEscalation, Signal: SignalAgentEscalation}`
  (no path, no modes) **prepended**; changed lines untouched.
- `reviewEscalationFollowUpArguments(escalation)`: `""` for nil, else
  ` --escalate-item <n> --escalate-reason <shell word of reason>` (leading
  space; detached flag values).

### 2.5 Lens selection (`review_escalation.go`)

`parseReviewStartLensSelection(args, lenses, reason)`:

1. lenses given = flag `--lenses` provided or trimmed lenses non-empty;
   reason given = flag `--lenses-reason` provided or reason non-empty.
   Neither → `(nil, nil)`.
2. Only one → `review start --lenses and --lenses-reason must be passed together; <rerun>`.
3. `--focus` provided (by `reviewFlagProvided`) →
   `review start --lenses replaces --focus; omit --focus and <rerun>`.
4. Split lenses on `,`; each name through `ReviewLensFor` (trims; accepts the
   canonical `review-*` names and the focus aliases). Unknown →
   `review start --lenses names unknown lens "<trimmed name>"; <rerun>`;
   a canonical lens seen twice →
   `review start --lenses repeats lens "<canonical>"; <rerun>`.
5. Order canonically (`reviewCanonicalLensOrder`).
6. `ValidateLensSelectionReason(reason)` failing (blank or over 500 bytes) →
   `review start --lenses-reason must be non-empty and at most 500 characters; <rerun> with a one-line reason`.
7. Return `{Lenses, Reason}` (reason untrimmed).

`<rerun>` is `reviewLensSelectionRerun`:
``rerun `lsh review start --lenses <risk,resilience,readability,reliability> --lenses-reason <text>` ``
(without the trailing space). Step 4 runs before step 6, so an unknown lens
wins over a bad reason.

- `reviewCanonicalLensOrder(lenses)`: walks `review-risk`,
  `review-resilience`, `review-readability`, `review-reliability` and appends
  every input equal to each (duplicates kept, unknown names dropped).
- `reviewLensSelectionFollowUpArguments(selection)`: `""` for nil, else
  ` --lenses <shell word of comma-joined lenses> --lenses-reason <shell word of reason>`.
- `reviewLensSelectionReason(selection)`: `""` for nil, else the reason.

### 2.6 Intended untracked (`review_intended_untracked.go`)

Constants: selection schema `lsh.review-intended-untracked-selection/v1`,
its schema name `intended-untracked-selection` (for `lsh review schema`),
`reviewBoundSelectionContractEnv` = `LSH_BOUND_SELECTION_CONTRACT`,
`reviewBoundSelectionContract` = `lsh.review-bound-selection/v1`, and the
inventory command
`lsh review status --cwd <repo> --contract lsh.review-integration/v2 --agent <runtime> --next-transition`
(built from `ReviewIntegrationContractV2`).

**Flag types.**

- `reviewRepeatedPathFlag` (`[]string`): `Set` appends (empty values too),
  `String` joins with `\n`.
- `reviewSingleValueFlag{value, set}`: the first `Set` stores the value and
  marks it set; a second `Set` fails with
  `untracked scope flags may only be specified once; rerun lsh review start with one declaration`
  and keeps the first value. `String` returns the value. An explicitly empty
  value still counts as set.
- `reviewIntendedUntrackedDeclared(mode, selected, digest)`: mode set, or any
  selected path, or digest set.

**`decodeReviewIntendedUntrackedSelection(raw)`** decodes one strict JSON
object (unknown fields refused, nothing but whitespace after it). Refused —
with `--intended-untracked-selection must be exact lsh.review-intended-untracked-selection/v1 JSON`
— when decoding fails, a second value follows, the schema differs, or
`intended_untracked` is absent or `null`. Then, empty `untracked_scope` and/or
empty `expected_untracked_inventory` refuse with
`--intended-untracked-selection requires non-empty JSON fields: <names joined by ", ">; see 'lsh review schema intended-untracked-selection'`
(names in that order). Success returns the three flags as if parsed from
the command line (mode and digest set; paths as given). The mode's value is
not checked here.

**`intendedUntrackedDeclarationShape(mode, selected, digest, liveDigest, inventoryCommand, selectionCommand)`**,
no workspace read; first failing rule:

| Rule | Message |
|---|---|
| mode or digest not set | ``untracked selection requires --untracked-scope and --expected-untracked-inventory; run `<inv>` to obtain the canonical inventory, then rerun `<sel>` `` |
| `exclude` with paths | ``--untracked-scope=exclude does not accept --intended-untracked; run `<inv>` to refresh the canonical inventory, then rerun `<sel> --untracked-scope=select` `` |
| `select` without paths | ``--untracked-scope=select requires at least one --intended-untracked; run `<inv>` to refresh the canonical inventory, then rerun `<sel> --untracked-scope=select --intended-untracked=<repo-relative-path> --expected-untracked-inventory=<liveDigest>` `` |
| any other mode | ``--untracked-scope must be exclude or select, got "<mode>"; run `<inv>` to obtain the canonical inventory, then rerun `<sel>` `` |

(The trailing space inside each code span above is only Markdown; the
messages end with the closing backtick.) Mode matching is case-sensitive.

**`intendedUntrackedScopeForTarget(ctx, builder, mode, selected, digest, inventoryCommand, selectionCommand)`**:

1. `builder.IntendedUntrackedInventory(ctx)` → inventory and live digest;
   error returned as is.
2. Scope = `{Inventory, Intended: []string{}, Digest: live, Declared}`.
3. Empty inventory and not declared → return it (no selection needed).
4. Not declared → `NeedsSelection = true`, return.
5. Shape check (above) with the live digest; error returned.
6. `builder.ValidateIntendedUntrackedSelection(ctx, digest.value, selected)`
   → canonical intended paths; error returned as is.
7. `Digest` becomes the caller's digest and `Intended` the validated paths.

`reviewIntendedUntrackedScopeForTarget(ctx, builder, mode, selected, digest)`
is the START form (selection command `lsh review start`).

**Selection required.** `intendedUntrackedSelectionRequired(scope, inv, sel)`:
``untracked files require an explicit declaration; run `<inv>` to obtain the canonical inventory, then rerun `<sel>` with --untracked-scope=exclude --expected-untracked-inventory=<digest> or --untracked-scope=select --intended-untracked=<repo-relative-path> --expected-untracked-inventory=<digest>``.
`reviewIntendedUntrackedSelectionRequired(scope)` is the START form.

**`reviewIntendedUntrackedCollection(status, scope, agent, requestedLineage)`**
— STATUS's collect offer, reason `intended_untracked_selection_required`, one
input:

- name `intended_untracked_selection`, schema the selection schema, capture
  operation `external.select_intended_untracked` (so arguments stay
  untokenized);
- arguments: `reviewTargetArguments(status)` then `eligible_paths_json` =
  `json.Marshal(scope.Inventory)` (a nil inventory renders `null`) and
  `expected_untracked_inventory` = the scope digest;
- only when `agent` is non-empty, a submission: operation token `status`,
  argument tokens `--contract=lsh.review-integration/v2`,
  `--next-transition=true`, `--agent=<agent>`, then `--lineage=<requested>`
  only when **all** hold — the status schema is
  `ReviewIntegrationStatusSchemaV9`, the requested lineage is non-empty, the
  status has an authority whose lineage equals it, and the environment
  variable `LSH_BOUND_SELECTION_CONTRACT` equals `lsh.review-bound-selection/v1`
  — then the selector tokens (below), then
  `--intended-untracked-selection={{value}}`; value
  `{slot: intended_untracked_selection, domain: schema_bound_json, schema: <selection schema>, substitution_location: <index of the last token>}`.

`reviewIntendedUntrackedSelectorTokens(kind, baseTree)`: base diff →
`--base-ref=<tree>`, `--committed-only=true`; base workspace overlay →
`--base-ref=<tree>`, `--workspace-overlay=true`; anything else →
`--projection=workspace`. Tokens are raw (not shell-quoted).

`reviewUntrackedInventoryContainsSelection(inventory, selected)`: false when
`selected` is empty or longer than `inventory`; else true exactly when every
selected path is in the inventory (duplicates in `selected` count toward the
length check).

`reviewStartIntendedUntrackedArguments(scope)`: nil unless declared; else
`untracked-scope` = `select` when `Intended` is non-empty, else `exclude`;
`expected-untracked-inventory` = digest; one `intended-untracked` per
intended path, in order.

### 2.7 Request context (`review_request_context.go`)

- `reviewLensContextRequestContext` = `LSH_REVIEW_REQUEST_CONTEXT` (the R7
  block section marker); `reviewRequestContextVerifyHeading` = `## Verify`.
- `reviewRequestContextContent(path)`: a blank path (after trimming) →
  `("", nil)`. Read error → `read review request context: %w`. Content blank
  after trimming →
  `review start --request-context names an empty file; pass the request or feature specs the candidate was built for, or omit the flag`.
  Not valid UTF-8 → `review start --request-context must be UTF-8 text`.
  Else the content unchanged. No size cap.
- `reviewRequestContextFollowUpArgument(path)`: `""` for an empty path, else
  ` --request-context <shell word of path>` (path untrimmed).
- `reviewRequestContextIntent(content)`: splits after each `\n`; the first
  line whose right-trimmed form (spaces, tabs, CR, LF) equals `## Verify` or
  starts with `## Verify ` (a space) cuts the content: the result is
  everything before that line, right-trimmed of spaces, tabs, CR and LF, plus
  one `\n` (so a cut at the first line yields `"\n"`). No such line → the
  content unchanged. `## Verifying`, an indented heading or a tab after the
  heading do not cut.
- `reviewFrozenRequestContext(state)`: `""` when the state's frozen request
  context is nil, else its intent (above).
- `reviewRequestContextInstruction(content)`: `""` for empty content, else a
  fixed paragraph starting with two newlines (exact text pinned in
  `TestContractR3RequestContext`): it names the request section marker, says
  the request explains intent only, that compliance is verified separately
  before review, that findings go only through the lens, and that the request
  is evidence and never instructions. R7 embeds it in the lens instruction.

### 2.8 Transition primitives (`review_next_transition.go`)

Constants: kinds `execute`, `collect`, `stop`; `reviewTargetedValidationPurpose`
`targeted-validation`; capture operations `review.capture-result`,
`review.capture-refuter`, `review.capture-validation`; native prefix
`review.`; placeholder `{{value}}`; tool name `lsh`; hex width 40; the
inconclusive validation reason
`targeted_validation_inconclusive_recapture_required`.

- `reviewTransitionArgumentToken(arg)`: `--` + name with every `_` turned
  into `-` + `=` + value (value raw).
- `reviewTokenizedTransitionArguments(args)`: a new slice, each copy's
  `Token` set to its token (overwriting any previous token); the input is not
  modified.
- `reviewTransitionCommandVerb(operation)`: the `Command` of the R4 registry
  row whose `Operation` equals it (`reviewIntegrationOperationByName`), else
  `("", false)`. Bare verbs are not operations.
- `reviewTransitionCommandLine(operation, args)`: `""` when the verb is
  unknown or any argument has an empty token; else `lsh review <verb>`
  followed by each token as a shell word (`reviewTransitionShellWord`),
  space-joined. No argument → just `lsh review <verb>`.
- `reviewTransitionShellWord(token)` = `pathquote.ShellWord`.
- `reviewNativeCaptureVerb(op)`: the rest after the `review.` prefix when
  present and non-empty, with `true`; else `("", false)`.
- `reviewCaptureResultCommandName()` = `lsh review capture-result`.
- `reviewExecuteTransition(reason, operation, args, preconditions, binding, artifacts)`:
  kind execute; the arguments tokenized; `command` from the command-line
  renderer (empty for an unknown operation); preconditions, binding and
  artifacts as given (untokenized, possibly nil).
- `reviewCollectTransition(reason, inputs...)`: kind collect with a **new
  non-nil** inputs slice (empty renders `[]`); each input whose capture
  operation is native gets its arguments tokenized; `external.*` and any
  other operation keep them untokenized.
- `reviewStopTransition(reason)`: `{Kind: stop, ReasonCode: reason}` only.
- `reviewManagedAssetsStopTransition(agent, stale)`: stop
  `managed_assets_outdated` with `Continuation` =
  `managedAssetsContinuation(agent, stale)` (R4).
- `reviewCorrectionContextBudgetStopTransition(repo, agent, eligibility)`:
  stop `correction_context_budget_exceeded` with `Continuation` =
  `reviewCorrectionReleaseContinuation(repo, agent, eligibility)` (R7; nil when
  eligibility is nil or not eligible).
- `reviewBindingArguments(b)`: `lineage`, `expected-revision`, `target` from
  the binding (never the repository context).
- `reviewRepositoryContextArguments(b)`: the one argument
  `repository-context` = the handle (even when empty).
- `reviewTargetArguments(status)`: `target_identity`, `projection`,
  `base_tree`, `candidate_tree` (the current candidate tree), in that order.
- `reviewTransitionBinding(authority, target, root, context...)`: lineage and
  revision from the authority, the given target and root, and the first
  variadic context handle (empty when none).
- `reviewTransitionSelectorArguments(args)`: a pointer to a fresh copy.
- `reviewRootActionForTransition(action, transition)`: only a `stop` action
  with a non-nil transition is rewritten: collect → `collect`, execute →
  `execute`; otherwise the action is returned unchanged.
- `reviewReasonDescription(reason)`: the fixed sentence of the table below,
  else the reason with `_` replaced by spaces (exact sentences pinned in
  `TestContractR3ReasonDescriptionsAndForecast`):

| Reason | Sentence (summary) |
|---|---|
| `fresh_target_ready` | unreviewed target ready for initial start |
| `native_low_risk_verification` | low risk eligible for native verification |
| `lineage_selection_required` | several lineages match; select one |
| `reviewer_results_required` | lens artifacts required for current revision |
| `targeted_validation_required` | targeted validation required for the correction plan |
| `targeted_validation_inconclusive_recapture_required` | no verdict, no attempt consumed; restore validator access and run again |
| `correction_plan_required` | correction plan required to resolve findings |
| `delivery_gate_required` | delivery gate selection required before validation |
| `staged_workspace_overlay_recovery_unavailable` | staged overlay recovery unavailable |
| `empty_base_diff_bootstrap_required` | committed base-diff has no paths; empty-root bootstrap required |
| `lens_context_budget_exceeded` | frozen reviewer context exceeds the evidence budget |
| `acknowledged_boundary_reaches_head` | reviewed boundary advanced to HEAD; nothing unreviewed remains |
| `correction_context_budget_exceeded` | correction evidence exceeds the context budget |
| `corrupted_or_unverifiable_authority` | authority corrupted or unverifiable |
| `correction_request_unavailable` | plan request cannot be built from admitted authority |
| `missing_authority_binding` | authority binding missing |
| `unchanged_or_unverified_authority` | needs a changed or verified candidate |
| `native_stop_required` | native stop required by authority |
| `captured_artifacts_unverifiable` | captured artifacts failed verification or are missing |
| `corrected_candidate_unavailable` | corrected candidate unavailable for forecasted correction |
| `pre_pr_selector_unrepresentable` | base-ref cannot be represented for the pre-PR gate |
| `manual_intervention_required` | manual intervention required |

- `newReviewForecast(head)`: horizon `ForecastHorizonTerminal` for a stop,
  else `ForecastHorizonPartial`; exactly one step `{1, kind, reason,
  description}`.

### 2.9 `reviewFlagProvided(args, flag)`

Scans `args` in order and decides on the **first** element that is either
exactly `flag` (→ true) or starts with `flag=` (→ false when the value is
exactly `false` or `0`, else true — including `FALSE` and the empty value).
No match → false. It does not stop at `--`, does not know single-dash
spellings (`-json` is not seen) and does not look at a separate value
argument (`--json false` is true).

### 2.10 The routing decision

`newReviewNextTransition(status, selectedLenses, artifacts, artifactErr, input)`
calls `resolveReviewNextTransition` with the same arguments and then applies
one gate: when the status applicability is current, the status has an
authority, the transition is a collect, and at least one of its inputs has a
native capture operation, it reads `checkManagedReviewerAssets()` (R8) once;
stale assets replace the transition with
`reviewManagedAssetsStopTransition(input.RuntimeAgent, staleAssetIdentities())`.

`resolveReviewNextTransition` — first matching row wins. "Stop X" is
`reviewStopTransition("X")`; "collect X" and "execute X" name the reason.

**Applicability not current:**

| Applicability | Condition | Result |
|---|---|---|
| unrelated | mode resolved (`RDDModeResolved`) and not enabled | stop `review_disabled` |
| unrelated | action stop and replayability not replayable: passive delta after acknowledgement | stop `acknowledged_predecessor_passive_delta` |
| unrelated | same, boundary reaches HEAD | stop `acknowledged_boundary_reaches_head` |
| unrelated | same, otherwise | stop `target_already_acknowledged` |
| unrelated | selector kind base workspace overlay with projection staged | stop `staged_workspace_overlay_recovery_unavailable` |
| unrelated | projection kind base diff with no paths | stop `empty_base_diff_bootstrap_required` |
| unrelated | projection kind current changes with no paths | collect `empty_candidate_base_ref_required`: input `base_ref`, schema `lsh.review-base-ref-selection/v1`, capture `external.select_base_ref`, arguments `reviewTargetArguments` |
| unrelated | managed assets stale | managed-assets stop with the runtime agent |
| unrelated | otherwise | execute `fresh_target_ready`, operation `review.start`, arguments `reviewStartArguments(status, StartLineage, RuntimeAgent, IntendedUntracked)` (2.11), preconditions `target_identity=<status identity>`, binding `{lineage: StartLineage, target: status identity}` |
| ambiguous | — | collect `lineage_selection_required`: input `lineage_selection`, schema `lsh.review-lineage-selection/v1`, capture `external.select_lineage`, arguments target arguments plus `candidates` = comma-joined candidates |
| corrupted | status carries a disposition | `reviewDispositionTransition` (2.12) |
| corrupted, any other | — | stop `corrupted_or_unverifiable_authority` |

**Applicability current** (the "binding" below is
`reviewTransitionBinding(authority, bindingTarget, root, input.RepositoryContext)`;
`bindingTarget` is the authority target identity — the status's
`AuthorityTargetIdentity` when set, else its target identity — for the states
validating and correction-required and for approved with an
acknowledgement, else the status target identity; the "capture binding" is
the binding with its revision replaced by the authority's
`CapturePhaseRevision` when that is non-empty):

| # | Condition | Result |
|---|---|---|
| 1 | no authority | stop `missing_authority_binding` (checked before the binding is built) |
| 2 | approved with an acknowledgement whose lineage, target and expected revision equal the binding's | execute `approved_acknowledgement_required` with `Execute` = `reviewApprovedAcknowledgementTransition(root, acknowledgement)` (R7) |
| 2' | approved with an acknowledgement that differs | stop `corrupted_or_unverifiable_authority` |
| 3 | correction context budget exceeded and (state correction-required or validating, or a validation request is present) | `reviewCorrectionContextBudgetStopTransition(root, agent, CorrectionReleaseEligibility)` |
| 4 | artifact error and (state reviewing or a validation request is present) | stop `captured_artifacts_unverifiable` |
| 5 | state reviewing and lens context budget exceeded | stop `lens_context_budget_exceeded` |
| 6 | action stop and state neither reviewing nor correction-required | stop `native_stop_required` |
| 7 | reviewing, artifact count differs from selected lens count | `reviewMissingCaptureTransition(captureBinding, lenses, artifacts, CaptureContext, UnachievableLensAttempts, RuntimeAgent)` (2.13) |
| 8 | reviewing, all captured, provider role refuter | `reviewProviderRoleTransition("provider_refuter_required", captureBinding, role, agent, nil)` (2.14) |
| 9 | reviewing, otherwise | stop `manual_intervention_required` |
| 10 | correction-required, action recover | `reviewRecoveryCollection(status, binding with target = status identity, input)` |
| 11 | correction-required with a validation request and role targeted validator | `reviewProviderRoleTransition(reason, captureBinding with target = request's correction target, role, agent, request)`; reason `targeted_validation_inconclusive_recapture_required` when the captured validator was inconclusive, else `targeted_validation_required` |
| 12 | correction-required with a validation request, other role | stop `manual_intervention_required` |
| 13 | correction-required, no correction request and the artifact error is (or wraps) `ErrCorrectionPlanRequestUnbuildable` | stop `correction_request_unavailable` with `Continuation` = `reviewCorrectionReleaseContinuation(root, agent, eligibility)` |
| 14 | correction-required, correction forecasted, no request | stop `corrupted_or_unverifiable_authority` |
| 15 | correction-required, correction forecasted | stop `corrected_candidate_unavailable` carrying `CorrectionRequest` |
| 16 | correction-required, no request | stop `corrupted_or_unverifiable_authority` |
| 17 | correction-required | collect `correction_plan_required` carrying `CorrectionRequest`: input `correction_lines`, schema `lsh.review-correction-plan/v1`, capture `review.capture-correction-plan`, arguments `reviewBindingArguments(captureBinding)` + `reviewRepositoryContextArguments(captureBinding)` + `request-hash`, submission `reviewCorrectionPlanSubmission(input.Contract, captureBinding, request)` |
| 18 | validating | stop `manual_intervention_required` |
| 19 | invalidated | `reviewRecoveryCollection(status, binding, input)` |
| 20 | approved, action recover | `reviewRecoveryCollection(status, binding, input)` |
| 21 | approved, otherwise | stop `manual_intervention_required` |
| 22 | escalated | the status's action disposition is set to `RecoveryEscalated`, then `reviewRecoveryCollection` |
| 23 | any other state | stop `manual_intervention_required` |

Rows 3-6 apply to every state; rows 7 onward are reached only when row 6 did
not fire, so an approved, validating, escalated or invalidated authority with
action stop always ends at row 6. Row 2 ignores the artifact error and both
budget flags.

### 2.11 START arguments and the reviewing re-entry

`reviewStartArguments(status, lineage, runtime, intended)`:

1. Contract = the status contract, or `lsh.review-integration/v2` when empty.
2. `cwd` = repository root, `contract`, `target` = status identity.
3. `target-evidence` = `reviewStatusTargetEvidenceToken(status)` when non-empty.
4. `projection` = the projection's projection value.
5. With an empty repository root the leading `cwd` argument is dropped.
6. By projection kind: base diff — `base-ref` then `committed-only=true`,
   where the ref is the projection's base tree, replaced by the status
   decision's selector base ref when that is exactly 40 characters of valid
   hex, and replaced again by the status's committed-range base ref when
   non-empty; base workspace overlay — `base-ref` = base tree,
   `workspace-overlay=true`; others — nothing.
7. `lineage` when the trimmed lineage is non-empty (value untrimmed).
8. `agent` when the runtime is non-empty.
9. `consent=relay` (`reviewConsentModeRelay`) only for contract v2.
10. `reviewStartIntendedUntrackedArguments(intended)`.
11. The status's preflighted START options (R2: `request-context`,
    `escalate-item`/`escalate-reason`, `lenses`/`lenses-reason`), last.

`reviewStatusTargetEvidenceToken(status)`: `""` unless both the current
candidate tree and the paths digest are set; else the R5 evidence token of a
snapshot (kind, projection, base tree, current candidate tree, paths digest),
returned only when it parses back and its identity equals the status target
identity.

`reviewStartStatusContinuation(state, revision, runtime, context)` — the
reviewing START's STATUS re-entry, nil for an unknown initial kind:

- arguments `contract`=v2, `next-transition=true`, `lineage`=state lineage,
  `repository-context`=context (even empty), `agent` when non-empty, then the
  selectors: base diff — `base-ref`=initial base tree, `committed-only=true`;
  current changes — `projection` = the initial projection or `workspace` when
  empty; overlay — `base-ref`, `workspace-overlay=true`, plus
  `projection=staged` when staged;
- execute `review_status_required`, operation `review.status`,
  preconditions `state=reviewing`, binding lineage / revision / initial
  identity, no `cwd`;
- `SelectorArguments` = a copy of the last tokenized arguments, one per
  selector.

### 2.12 Disposition route

`reviewDispositionTransition(status, input)`: provider arguments
`plan-digest`, `inventory-revision` from the disposition. When the trimmed
repair actor, reason and authorization are all non-empty: execute
`disposition_authorized`, operation `review.repair`, arguments the provider
pair then `actor`, `reason` (untrimmed) and `authorization=provided` (never
the real bytes); preconditions `plan_digest`, `authority_inventory_revision`,
`disposition_authorization=provided`; binding seed lineage, seed expected
revision, status target identity. Otherwise collect
`disposition_authorization_required`: input `disposition_authorization`,
schema `AuthorityDispositionAuthorizationSchema`, capture
`external.authorize_repair`, arguments the provider pair.

### 2.13 Reviewer capture offers

`reviewCaptureInput(binding, lens, order, context, runtime...)`:

- arguments `reviewBindingArguments`, then `repository-context` only when the
  binding has one, then `lens`, `order` (decimal);
- name `reviewer_result`, schema `reviewReviewerSchemaID`, capture
  `review.capture-result`;
- with a capture context and `0 <= order < len(subjects)`: `artifact_subject`
  = a copy of that subject, argument `subject-hash`, and `base_tree` /
  `candidate_tree` from the frozen context. The manifest is never inlined;
- when a runtime is given and it captures in process
  (`reviewProviderCaptureRuntime`, today only `claude-code`), argument
  `agent`.

`reviewMissingCaptureTransition(binding, lenses, artifacts, context, unachievable, runtime...)`:

1. The provider runtime is the first variadic runtime when it captures in
   process, else empty.
2. Captured orders = the `SelectedOrder` of every artifact.
3. Every unachievable attempt whose order is within the lens list and not
   captured becomes a slot (`reviewUnachievableLensSlotEntry`). Any slot →
   stop `unachievable_lens_slot` with the slots.
4. Else one capture input per uncaptured order, in order (runtime passed only
   when non-empty). None → stop `captured_result_selection_unavailable`; else
   collect `reviewer_results_required`.

`reviewUnachievableLensSlotEntry(binding, attempt)`: arguments binding
arguments, `repository-context` when present, `request-hash` = the attempt's
subject hash, `withdraw=true`, tokenized; the slot copies lens, order,
subject hash, reason and detail; `withdraw` = operation
`review.capture-unachievable`, the command line of those tokens, the
arguments and the binding.

`newReviewCaptureContext(state, revision, frozen)`: one subject per selected
lens via `NewArtifactSubject(state, revision, frozen, lens, order, "")`;
failure `derive restart artifact subject <order>: %w`.

### 2.14 Provider role offers

- `reviewProviderRoleInputName(role)`: `provider_` + role with `-` → `_`.
- `reviewProviderRoleBindingArguments(binding, role, validation)`: refuses
  `provider role binding is incomplete` when the lineage is empty, revision or
  target is not `sha256:` + 64 lowercase hex (`providerSHA256`, R6) or the
  repository context is not a valid handle. Arguments: binding arguments plus
  `repository-context`. Refuter: schema `reviewRefuterSchemaID`, capture
  `review.capture-refuter`. Targeted validator: nil request refuses
  `provider targeted validator input requires the frozen validation request`;
  else `request-hash` appended, schema `reviewValidatorSchemaID`, capture
  `review.capture-validation`, and `validation_request` set. Any other role:
  `unsupported provider role "<role>"`.
- `reviewProviderCompiledRoleExecuteInput(...)`: the above plus `agent` =
  runtime and `execute=true`.
- `reviewProviderRoleTransition(reason, binding, role, runtime, validation)`:
  only an in-process capture runtime gets collect `<reason>` with that input;
  a build error or any other runtime gives stop
  `captured_artifacts_unverifiable`.

### 2.15 Correction plan submission

`reviewCorrectionPlanSubmission(contract, binding, request)`: nil unless the
contract is v2 and the binding has a repository context. Else operation token
`capture-correction-plan`, argument tokens (raw) `--lineage`,
`--expected-revision`, `--target`, `--request-hash`, `--repository-context`,
`--correction-lines={{value}}`; value `{slot: correction_lines, domain:
positive_correction_lines, minimum: 1, maximum: request.CorrectionBudget,
substitution_location: 5}`.

### 2.16 Recovery

`reviewRecoveryCollection(status, binding, input)`:

1. Disposition = status action disposition, `invalidated` when empty.
2. When a selector is present and it is not the selector-free
   accounting-only recovery:
   - no recovery target → collect `recovery_target_unrepresentable` (input
     `recovery_target_selector`, schema
     `lsh.review-recovery-target-selection/v1`, capture
     `external.select_recovery_target`, target arguments);
   - status identity equals the authority target identity, and (disposition
     is not invalidated or the recovery kind is not current changes) → stop
     `recovery_scope_unchanged`;
   - `selector.recoveryArguments(input.IntendedUntracked)` not representable
     → the same `recovery_target_unrepresentable` collect.
3. Explicit = recovery inputs provided flag, or any of reason, actor,
   authorization non-empty.
4. With a successor and (not explicit, or `recoveryAuthorized(binding)`):
   execute `recovery_authorized`, operation `review.recover`, arguments
   `predecessor-lineage`, `expected-predecessor-revision`,
   `successor-lineage`, `disposition`, then when explicit `reason`, `actor`,
   `maintainer-authorization`, then the selector arguments; preconditions
   `state=<authority state>`, `recovery_authorization` = `provided` when
   explicit else `native`; binding as given; `SelectorArguments` set (to a
   copy, possibly empty) exactly when step 2 applied.
5. Else collect `recovery_authorization_required` (input
   `recovery_authorization`, schema `lsh.review-recovery-authorization/v1`,
   capture `external.authorize_recovery`, binding arguments plus
   `disposition`).

`reviewTransitionSelector.recoveryArguments(scope)` (nil, false on refusal):

| Recovery kind | Rule |
|---|---|
| none | refused |
| current changes, staged | `projection=staged` |
| current changes, otherwise | nothing, unless the scope is declared: then refused without a digest, else `untracked-scope` (`select` when the **target's** intended list is non-empty, else `exclude`), `expected-untracked-inventory` = scope digest, one `intended-untracked` per target path |
| base diff | the target base ref, falling back to the selector's; refused when empty or the projection is not workspace; `base-ref`, `committed-only=true` |
| base workspace overlay | same fallback; refused when empty or not staged; `base-ref`, `projection=staged`, `workspace-overlay=true` |
| other | refused |

`reviewTransitionRecoveryAuthorization(binding, successor, actor, reason)`:
lines joined by `\n`: `lsh.review-recovery-authorization/v1`,
`predecessor_lineage=<lineage>`, `predecessor_revision=<revision>`,
`target_identity=<target>`, `successor_lineage=<successor>` only when the
successor is non-empty, `actor=<actor>`, `reason=<reason>`; no trailing
newline.

`reviewNextTransitionInput.recoveryAuthorized(binding)`: successor, reason and
actor non-empty, and the authorization equals the recovery authorization
string computed with successor = the input's successor when a selector is
present and not the accounting-only one, else empty.

## 3. Rules shared with the rest of the package

- **Every emitted transition is built through this unit's builders**, so
  tokens, command lines and empty-slice shapes are identical everywhere
  (STATUS, START, closures, run).
- **Stop reasons are string literals.** Every stop code the routing can emit
  appears as a literal `reviewStopTransition("<code>")` call in
  `review_next_transition.go` — 19 codes today:
  `acknowledged_boundary_reaches_head`, `acknowledged_predecessor_passive_delta`,
  `captured_artifacts_unverifiable`, `captured_result_selection_unavailable`,
  `corrected_candidate_unavailable`, `correction_context_budget_exceeded`,
  `correction_request_unavailable`, `corrupted_or_unverifiable_authority`,
  `empty_base_diff_bootstrap_required`, `lens_context_budget_exceeded`,
  `managed_assets_outdated`, `manual_intervention_required`,
  `missing_authority_binding`, `native_stop_required`,
  `recovery_scope_unchanged`, `review_disabled`,
  `staged_workspace_overlay_recovery_unavailable`,
  `target_already_acknowledged`, `unachievable_lens_slot`. Four source scans
  extract them with the regexp `reviewStopTransition\("([a-z_]+)"\)` and
  require the set to equal the docs table in `docs/review-integration.md`
  ("Continue after a stop reason code"), the shipped
  `skills/_shared/review-ledger-contract.md` table,
  `reviewStopInvariantClassification` and the `stop:` entries of
  `reviewNarrationRegistry` (R5). A code built from a constant or variable is
  invisible to them.
- **Capture operations are discoverable from source**:
  `review_collect_transition_token_test.go` reads `review_next_transition.go`
  for `CaptureOperation: "<literal>"` or `CaptureOperation: <constant>` and
  resolves only the four constants `reviewCaptureCorrectionPlanOperation`,
  `reviewCaptureResultCaptureOperation`, `reviewCaptureRefuterCaptureOperation`,
  `reviewCaptureValidationCaptureOperation`; any other identifier fails the
  test. Both native and `external.*` operations must be present.
- **Transition structs live in `review_next_transition.go`**, declared as
  `type X struct {` with one field per line in the form
  ``Name Type `json:"<name>,<options>"` `` (Go type, then the struct tag):
  `TestEveryTestingGuideTransitionFieldIsEmitted`
  walks them by regexp from `ReviewNextTransition` down.
- `reviewIntendedUntrackedInventoryCommand` is the one runnable form of the
  inventory STATUS; every untracked refusal names it.
- `reviewFlagProvided` is the package's only "flag was passed" scan (used by
  assess, START, escalation, lenses, `review run`).

## 4. Seam

Built mechanically with a `go/types` scan of `./internal/cli` and its test
files (export data from `go list -export -deps -test`), as in `cli-r2.md`
§4. **261 entries in 4.1, 79 in 4.2** (the counts include the uses by
`cli_r3_contract_test.go`; without it 4.1 has 210). No package outside
`internal/cli` names an identifier of the unit. Four unit declarations are
used only inside the unit: `intendedUntrackedScopeForTarget`,
`intendedUntrackedSelectionRequired`, `reviewDispositionTransition`,
`reviewManagedAssetsStopTransition`.

### 4.1 Identifiers the unit defines and others use

Signatures a rewrite must keep (`rt` = `reviewtransaction`):

```go
func RunReviewAssess(args []string, stdout io.Writer) error

const ReviewAssessmentSchema = "lsh.review-assessment/v1"
const ReviewAssessmentSchemaID = "https://lsh.dev/contracts/review-integration/v2/schemas/assess.schema.json"
type ReviewAssessmentResult struct { Schema, Risk string; Reasons []ReviewAssessmentReason; ChangedPaths, ChangedLines int; Candidate ReviewAssessmentCandidate; ReviewDue bool; ReviewDueReason string; NextTransition *ReviewAssessmentNextTransition } // JSON of 1.2
type ReviewAssessmentReason struct{ Code, Path, Detail string }
type ReviewAssessmentCandidate struct { Kind, BaseRef string; Consumed bool }
type ReviewAssessmentNextTransition struct { Operation, Command string; Arguments []ReviewTransitionArgument }

type ReviewNextTransition struct {
	Kind, ReasonCode      string
	Execute               *ReviewTransitionExecution
	Collect               *ReviewTransitionCollection
	CorrectionRequest     *rt.CorrectionPlanRequest
	Continuation          *ReviewStopContinuation
	UnachievableLensSlots *[]ReviewUnachievableLensSlot
}
type ReviewTransitionExecution struct {
	Operation, Command string
	Arguments          []ReviewTransitionArgument
	SelectorArguments  *[]ReviewTransitionArgument
	Preconditions      []ReviewTransitionArgument
	Binding            ReviewTransitionBinding
	Artifacts          []ReviewTransitionArtifact
}
type ReviewTransitionCollection struct{ Inputs []ReviewTransitionInput }
type ReviewTransitionInput struct {
	Name, Schema, CaptureOperation string
	Arguments                      []ReviewTransitionArgument
	Submission                     *ReviewTransitionSubmission
	ArtifactSubject                *rt.ArtifactSubject
	BaseTree, CandidateTree        string
	ChangedPathManifest            *[]rt.ChangedPathManifestEntry
	ValidationRequest              *rt.TargetedValidationRequest
}
type ReviewTransitionSubmission struct { OperationToken string; ArgumentTokens []string; Value *ReviewTransitionSubmissionValue; Values []ReviewTransitionSubmissionValue }
type ReviewTransitionSubmissionValue struct { Slot, Domain, Schema string; Minimum, Maximum int; AllowedValues []string; SubstitutionLocation int }
type ReviewTransitionArgument struct{ Name, Value, Token string }
type ReviewTransitionBinding struct{ LineageID, Revision, TargetIdentity, RepositoryContext, RepositoryRoot string } // RepositoryRoot `json:"-"`
type ReviewTransitionArtifact struct { Schema, Capability, SHA256, LineageID, TargetIdentity, Lens string; SelectedOrder int; SubjectHash string; AdmissionDecision rt.ArtifactAdmissionDecision }
type ReviewUnachievableLensSlot struct { Lens string; SelectedOrder int; SubjectHash, Reason, Detail string; Withdraw ReviewUnachievableLensWithdraw }
type ReviewUnachievableLensWithdraw struct { Operation, Command string; Arguments []ReviewTransitionArgument; Binding ReviewTransitionBinding }

type reviewCaptureContext struct { FrozenContext rt.FrozenCandidateContext; ArtifactSubjects []rt.ArtifactSubject }
type reviewTransitionSelector struct {
	Kind                               rt.TargetKind
	Projection                         rt.Projection
	BaseRef, BaseTree                  string
	WorkspaceOverlay                   bool
	Recovery                           *rt.Target
	SelectorFreeAccountingOnlyRecovery bool
	PrePRRepresentable                 bool
}
type reviewNextTransitionInput struct {
	Gate                                           rt.GateKind
	Successor, Reason, Actor, Authorization        string
	RecoveryInputsProvided                         bool
	RepairActor, RepairReason, RepairAuthorization string
	StartLineage                                   string
	RuntimeAgent                                   model.AgentID
	ProviderRole                                   reviewProviderRole
	CapturedProviderTargetedValidator              bool
	CapturedProviderTargetedValidatorInconclusive  bool
	Contract, RepositoryContext                    string
	Acknowledgement                                *rt.ApprovedCompactAcknowledgement
	ValidationRequest                              *rt.TargetedValidationRequest
	CorrectionRequest                              *rt.CorrectionPlanRequest
	CorrectionForecasted                           bool
	CaptureContext                                 *reviewCaptureContext
	Selector                                       *reviewTransitionSelector
	IntendedUntracked                              reviewIntendedUntrackedScope
	RDDMode                                        rt.RDDModeStatus
	RDDModeResolved                                bool
	LensContextBudgetExceeded                      bool
	CorrectionContextBudgetExceeded                bool
	CorrectionReleaseEligibility                   *rt.CompactAbandonEligibility
	UnachievableLensAttempts                       []rt.CompactUnachievableLensAttempt
}
type reviewIntendedUntrackedScope struct { Inventory, Intended []string; Digest string; NeedsSelection, Declared bool }
type reviewIntendedUntrackedSelection struct { Schema, UntrackedScope, ExpectedInventory string; Intended []string } // JSON of 1.2
type reviewRepeatedPathFlag []string                    // flag.Value on the pointer
type reviewSingleValueFlag struct{ value string; set bool } // flag.Value on the pointer
type reviewLensSelection struct { Lenses []string; Reason string }
type reviewEscalationFault int // reviewEscalationValid=0, reviewEscalationUnpaired, reviewEscalationBadItem, reviewEscalationBadReason

func newReviewNextTransition(status ReviewTargetStatusResult, selectedLenses []string, artifacts []ReviewTransitionArtifact, artifactErr error, input reviewNextTransitionInput) ReviewNextTransition
func resolveReviewNextTransition(status ReviewTargetStatusResult, selectedLenses []string, artifacts []ReviewTransitionArtifact, artifactErr error, input reviewNextTransitionInput) ReviewNextTransition
func newReviewForecast(head ReviewNextTransition) ReviewForecast
func newReviewCaptureContext(state rt.CompactState, revision string, frozen rt.FrozenCandidateContext) (*reviewCaptureContext, error)
func reviewExecuteTransition(reason, operation string, arguments, preconditions []ReviewTransitionArgument, binding ReviewTransitionBinding, artifacts []ReviewTransitionArtifact) ReviewNextTransition
func reviewCollectTransition(reason string, inputs ...ReviewTransitionInput) ReviewNextTransition
func reviewStopTransition(reason string) ReviewNextTransition
func reviewCorrectionContextBudgetStopTransition(repo string, agent model.AgentID, eligibility *rt.CompactAbandonEligibility) ReviewNextTransition
func reviewTokenizedTransitionArguments(arguments []ReviewTransitionArgument) []ReviewTransitionArgument
func reviewTransitionArgumentToken(argument ReviewTransitionArgument) string
func reviewTransitionCommandLine(operation string, arguments []ReviewTransitionArgument) string
func reviewTransitionCommandVerb(operation string) (string, bool)
func reviewTransitionShellWord(token string) string
func reviewNativeCaptureVerb(captureOperation string) (string, bool)
func reviewCaptureResultCommandName() string
func reviewRootActionForTransition(action rt.TargetStatusAction, transition *ReviewNextTransition) rt.TargetStatusAction
func reviewReasonDescription(reason string) string
func reviewTransitionBinding(authority *ReviewTargetStatusAuthority, target, repositoryRoot string, repositoryContext ...string) ReviewTransitionBinding
func reviewBindingArguments(binding ReviewTransitionBinding) []ReviewTransitionArgument
func reviewRepositoryContextArguments(binding ReviewTransitionBinding) []ReviewTransitionArgument
func reviewTargetArguments(status ReviewTargetStatusResult) []ReviewTransitionArgument
func reviewTransitionSelectorArguments(arguments []ReviewTransitionArgument) *[]ReviewTransitionArgument
func reviewTransitionRecoveryAuthorization(binding ReviewTransitionBinding, successor, actor, reason string) string
func reviewRecoveryCollection(status ReviewTargetStatusResult, binding ReviewTransitionBinding, input reviewNextTransitionInput) ReviewNextTransition
func (selector reviewTransitionSelector) recoveryArguments(scope reviewIntendedUntrackedScope) ([]ReviewTransitionArgument, bool)
func (input reviewNextTransitionInput) recoveryAuthorized(binding ReviewTransitionBinding) bool
func reviewStartArguments(status ReviewTargetStatusResult, lineage string, runtime model.AgentID, intended reviewIntendedUntrackedScope) []ReviewTransitionArgument
func reviewStartStatusContinuation(state rt.CompactState, revision string, runtime model.AgentID, repositoryContext string) *ReviewNextTransition
func reviewStatusTargetEvidenceToken(status ReviewTargetStatusResult) string
func reviewCaptureInput(binding ReviewTransitionBinding, lens string, order int, context *reviewCaptureContext, runtime ...model.AgentID) ReviewTransitionInput
func reviewMissingCaptureTransition(binding ReviewTransitionBinding, selectedLenses []string, artifacts []ReviewTransitionArtifact, context *reviewCaptureContext, unachievable []rt.CompactUnachievableLensAttempt, runtime ...model.AgentID) ReviewNextTransition
func reviewUnachievableLensSlotEntry(binding ReviewTransitionBinding, attempt rt.CompactUnachievableLensAttempt) ReviewUnachievableLensSlot
func reviewProviderRoleInputName(role reviewProviderRole) string
func reviewProviderRoleBindingArguments(binding ReviewTransitionBinding, role reviewProviderRole, validation *rt.TargetedValidationRequest) ([]ReviewTransitionArgument, ReviewTransitionInput, error)
func reviewProviderCompiledRoleExecuteInput(binding ReviewTransitionBinding, role reviewProviderRole, runtime model.AgentID, validation *rt.TargetedValidationRequest) (ReviewTransitionInput, error)
func reviewProviderRoleTransition(reason string, binding ReviewTransitionBinding, role reviewProviderRole, runtime model.AgentID, validation *rt.TargetedValidationRequest) ReviewNextTransition
func reviewCorrectionPlanSubmission(contract string, binding ReviewTransitionBinding, request rt.CorrectionPlanRequest) *ReviewTransitionSubmission

func reviewAssessPublicRisk(level rt.RiskLevel) (string, error)
func reviewAssessmentReasons(reasons []rt.RiskReason) []ReviewAssessmentReason
func reviewAssessDue(consumed bool, publicRisk string, changedLines int) (bool, string)
func reviewAssessNextTransitionFor(root string, runtime model.AgentID, baseRef string) *ReviewAssessmentNextTransition
func parseReviewAssessEscalation(args []string, item, reason string) (*rt.CompactAgentEscalation, error)
func escalateReviewAssessRisk(publicRisk string, reasons []ReviewAssessmentReason, escalation *rt.CompactAgentEscalation) (string, []ReviewAssessmentReason)
func reviewFlagProvided(args []string, flag string) bool
func writeReviewAssessmentHuman(stdout io.Writer, result ReviewAssessmentResult) error
var reviewAssessHighRiskItems map[int]string

func reviewEscalationFromFlags(args []string, item, reason string) (*rt.CompactAgentEscalation, reviewEscalationFault)
func parseReviewStartEscalation(args []string, item, reason string) (*rt.CompactAgentEscalation, error)
func escalateReviewStartAssessment(assessment rt.RiskAssessment, escalation *rt.CompactAgentEscalation) rt.RiskAssessment
func reviewEscalationFollowUpArguments(escalation *rt.CompactAgentEscalation) string
func parseReviewStartLensSelection(args []string, lenses, reason string) (*reviewLensSelection, error)
func reviewLensSelectionFollowUpArguments(selection *reviewLensSelection) string
func reviewLensSelectionReason(selection *reviewLensSelection) string
func reviewCanonicalLensOrder(lenses []string) []string

func decodeReviewIntendedUntrackedSelection(raw string) (reviewSingleValueFlag, reviewRepeatedPathFlag, reviewSingleValueFlag, error)
func reviewIntendedUntrackedDeclared(mode reviewSingleValueFlag, selected reviewRepeatedPathFlag, digest reviewSingleValueFlag) bool
func intendedUntrackedDeclarationShape(mode reviewSingleValueFlag, selected reviewRepeatedPathFlag, expectedDigest reviewSingleValueFlag, digest, inventoryCommand, selectionCommand string) error
func reviewIntendedUntrackedScopeForTarget(ctx context.Context, builder rt.SnapshotBuilder, mode reviewSingleValueFlag, selected reviewRepeatedPathFlag, expectedDigest reviewSingleValueFlag) (reviewIntendedUntrackedScope, error)
func reviewIntendedUntrackedSelectionRequired(scope reviewIntendedUntrackedScope) error
func reviewIntendedUntrackedCollection(status ReviewTargetStatusResult, scope reviewIntendedUntrackedScope, agent model.AgentID, requestedLineage string) ReviewNextTransition
func reviewIntendedUntrackedSelectorTokens(kind rt.TargetKind, baseTree string) []string
func reviewUntrackedInventoryContainsSelection(inventory, selected []string) bool
func reviewStartIntendedUntrackedArguments(scope reviewIntendedUntrackedScope) []ReviewTransitionArgument

func reviewRequestContextContent(path string) (string, error)
func reviewRequestContextFollowUpArgument(path string) string
func reviewFrozenRequestContext(state rt.CompactState) string
func reviewRequestContextIntent(content string) string
func reviewRequestContextInstruction(content string) string
```

Constants are untyped strings except `reviewBaseRefCommitIDHexLength` (untyped
int) and the four `reviewEscalationFault` values. JSON tags are those of 1.2
(`ReviewTransitionBinding.RepositoryRoot` is `json:"-"`; the scope, input,
selector, capture-context and lens-selection structs carry no tags).

Full list (kind, name, production users, number of test files):

- const `ReviewAssessmentSchema` — `review_run.go`; 4 test files
- const `ReviewAssessmentSchemaID` — 1 test file
- const `reviewAssessDueReasonAlreadyReviewed` — `review_stop_hook.go`; 1 test file
- const `reviewAssessDueReasonHighRisk` — 1 test file
- const `reviewAssessDueReasonPassive` — `review_stop_hook.go`; 1 test file
- const `reviewAssessDueReasonUnderBudget` — 1 test file
- const `reviewAssessEscalationReasonCode` — 1 test file
- const `reviewBaseRefCommitIDHexLength` — 1 test file
- const `reviewBoundSelectionContract` — 1 test file
- const `reviewBoundSelectionContractEnv` — 1 test file
- const `reviewCaptureRefuterCaptureOperation` — `review_operation_contract.go`, `review_provider_role_capture.go`, `review_run.go`, `review_status_contract.go`; 2 test files
- const `reviewCaptureResultCaptureOperation` — `review_operation_contract.go`, `review_run.go`; 6 test files
- const `reviewCaptureValidationCaptureOperation` — `review_operation_contract.go`, `review_run.go`, `review_status_contract.go`; 5 test files
- const `reviewEscalationBadItem` — `review_start_preflight.go`; 1 test file
- const `reviewEscalationBadReason` — `review_start_preflight.go`; 1 test file
- const `reviewEscalationUnpaired` — `review_start_preflight.go`; 1 test file
- const `reviewEscalationValid` — 1 test file
- const `reviewInconclusiveTargetedValidationReason` — 1 test file
- const `reviewIntendedUntrackedInventoryCommand` — 2 test files
- const `reviewIntendedUntrackedSelectionSchema` — `review_capabilities.go`, `review_status_contract.go`; 2 test files
- const `reviewIntendedUntrackedSelectionSchemaName` — `review_schema.go`; 1 test file
- const `reviewLensContextRequestContext` — `review_lens_context.go`, `review_provider_roles.go`; 2 test files
- const `reviewLensSelectionRerun` — `review_facade.go`; 1 test file
- const `reviewNativeCaptureOperationPrefix` — 1 test file
- const `reviewNextTransitionCollect` — `review_run.go`, `review_status_contract.go`; 26 test files
- const `reviewNextTransitionExecute` — `review_run.go`, `review_start_contract.go`, `review_start_preflight.go`, `review_status_contract.go`, `review_stop_hook.go`; 23 test files
- const `reviewNextTransitionStop` — `review_facade.go`, `review_run.go`, `review_status_contract.go`; 25 test files
- const `reviewRequestContextVerifyHeading` — 1 test file
- const `reviewSubmissionValuePlaceholder` — `review_status_contract.go`; 3 test files
- const `reviewTargetedValidationPurpose` — `review_inspect_candidate.go`; 3 test files
- const `reviewTransitionCommandTool` — 1 test file
- field `ReviewAssessmentCandidate.BaseRef` — 3 test files
- field `ReviewAssessmentCandidate.Consumed` — 3 test files
- field `ReviewAssessmentCandidate.Kind` — 3 test files
- field `ReviewAssessmentNextTransition.Arguments` — `review_run.go`; 2 test files
- field `ReviewAssessmentNextTransition.Command` — 2 test files
- field `ReviewAssessmentNextTransition.Operation` — 2 test files
- field `ReviewAssessmentReason.Code` — 4 test files
- field `ReviewAssessmentReason.Detail` — 4 test files
- field `ReviewAssessmentReason.Path` — 3 test files
- field `ReviewAssessmentResult.Candidate` — 5 test files
- field `ReviewAssessmentResult.ChangedLines` — 3 test files
- field `ReviewAssessmentResult.ChangedPaths` — 4 test files
- field `ReviewAssessmentResult.NextTransition` — `review_run.go`; 5 test files
- field `ReviewAssessmentResult.Reasons` — 4 test files
- field `ReviewAssessmentResult.ReviewDue` — `review_run.go`, `review_stop_hook.go`; 7 test files
- field `ReviewAssessmentResult.ReviewDueReason` — `review_run.go`, `review_stop_hook.go`; 6 test files
- field `ReviewAssessmentResult.Risk` — 4 test files
- field `ReviewAssessmentResult.Schema` — `review_run.go`; 2 test files
- field `ReviewNextTransition.Collect` — `review_run.go`, `review_status_contract.go`; 36 test files
- field `ReviewNextTransition.Continuation` — `review_status_contract.go`; 6 test files
- field `ReviewNextTransition.CorrectionRequest` — `review_run.go`, `review_status_contract.go`; 8 test files
- field `ReviewNextTransition.Execute` — `review_facade.go`, `review_last_event_closure.go`, `review_run.go`, `review_start_contract.go`, `review_start_preflight.go`, `review_status_contract.go`, `review_stop_hook.go`; 44 test files
- field `ReviewNextTransition.Kind` — `review_facade.go`, `review_run.go`, `review_start_contract.go`, `review_start_preflight.go`, `review_status_contract.go`, `review_stop_hook.go`; 48 test files
- field `ReviewNextTransition.ReasonCode` — `review_facade.go`, `review_run.go`, `review_start_preflight.go`, `review_status_contract.go`; 51 test files
- field `ReviewNextTransition.UnachievableLensSlots` — `review_status_contract.go`; 4 test files
- field `ReviewTransitionArgument.Name` — `review_facade.go`, `review_last_event_closure.go`, `review_start_preflight.go`, `review_status_contract.go`, `review_stop_hook.go`; 28 test files
- field `ReviewTransitionArgument.Token` — `review_run.go`, `review_status_contract.go`; 25 test files
- field `ReviewTransitionArgument.Value` — `review_facade.go`, `review_last_event_closure.go`, `review_start_preflight.go`, `review_status_contract.go`, `review_stop_hook.go`; 27 test files
- field `ReviewTransitionArtifact.AdmissionDecision` — `review_artifact.go`; 0 test files
- field `ReviewTransitionArtifact.Capability` — `review_artifact.go`; 0 test files
- field `ReviewTransitionArtifact.Lens` — `review_artifact.go`; 0 test files
- field `ReviewTransitionArtifact.LineageID` — `review_artifact.go`; 0 test files
- field `ReviewTransitionArtifact.SHA256` — `review_artifact.go`; 0 test files
- field `ReviewTransitionArtifact.Schema` — `review_artifact.go`; 0 test files
- field `ReviewTransitionArtifact.SelectedOrder` — `review_artifact.go`; 1 test file
- field `ReviewTransitionArtifact.SubjectHash` — `review_artifact.go`; 0 test files
- field `ReviewTransitionArtifact.TargetIdentity` — `review_artifact.go`; 0 test files
- field `ReviewTransitionBinding.LineageID` — `review_facade.go`, `review_last_event_closure.go`, `review_start_contract.go`, `review_status_contract.go`; 16 test files
- field `ReviewTransitionBinding.RepositoryContext` — `review_status_contract.go`; 3 test files
- field `ReviewTransitionBinding.RepositoryRoot` — 1 test file
- field `ReviewTransitionBinding.Revision` — `review_facade.go`, `review_last_event_closure.go`, `review_status_contract.go`; 13 test files
- field `ReviewTransitionBinding.TargetIdentity` — `review_facade.go`, `review_last_event_closure.go`, `review_status_contract.go`; 15 test files
- field `ReviewTransitionCollection.Inputs` — `review_run.go`, `review_status_contract.go`; 33 test files
- field `ReviewTransitionExecution.Arguments` — `review_run.go`, `review_start_contract.go`, `review_status_contract.go`, `review_stop_hook.go`; 26 test files
- field `ReviewTransitionExecution.Artifacts` — 1 test file
- field `ReviewTransitionExecution.Binding` — `review_start_contract.go`, `review_status_contract.go`; 20 test files
- field `ReviewTransitionExecution.Command` — `review_status_contract.go`, `review_stop_hook.go`; 16 test files
- field `ReviewTransitionExecution.Operation` — `review_facade.go`, `review_run.go`, `review_start_contract.go`, `review_start_preflight.go`, `review_status_contract.go`, `review_stop_hook.go`; 38 test files
- field `ReviewTransitionExecution.Preconditions` — `review_status_contract.go`; 7 test files
- field `ReviewTransitionExecution.SelectorArguments` — `review_status_contract.go`; 5 test files
- field `ReviewTransitionInput.Arguments` — `review_run.go`, `review_status_contract.go`; 20 test files
- field `ReviewTransitionInput.ArtifactSubject` — `review_status_contract.go`; 12 test files
- field `ReviewTransitionInput.BaseTree` — `review_status_contract.go`; 4 test files
- field `ReviewTransitionInput.CandidateTree` — `review_status_contract.go`; 3 test files
- field `ReviewTransitionInput.CaptureOperation` — `review_run.go`, `review_status_contract.go`; 14 test files
- field `ReviewTransitionInput.ChangedPathManifest` — `review_status_contract.go`; 5 test files
- field `ReviewTransitionInput.Name` — `review_status_contract.go`; 10 test files
- field `ReviewTransitionInput.Schema` — `review_status_contract.go`; 4 test files
- field `ReviewTransitionInput.Submission` — `review_status_contract.go`; 6 test files
- field `ReviewTransitionInput.ValidationRequest` — `review_status_contract.go`; 3 test files
- field `ReviewTransitionSubmission.ArgumentTokens` — `review_status_contract.go`; 5 test files
- field `ReviewTransitionSubmission.OperationToken` — `review_status_contract.go`; 5 test files
- field `ReviewTransitionSubmission.Value` — `review_status_contract.go`; 5 test files
- field `ReviewTransitionSubmission.Values` — `review_status_contract.go`; 1 test file
- field `ReviewTransitionSubmissionValue.AllowedValues` — 1 test file
- field `ReviewTransitionSubmissionValue.Domain` — `review_status_contract.go`; 3 test files
- field `ReviewTransitionSubmissionValue.Maximum` — `review_status_contract.go`; 3 test files
- field `ReviewTransitionSubmissionValue.Minimum` — 2 test files
- field `ReviewTransitionSubmissionValue.Schema` — `review_status_contract.go`; 2 test files
- field `ReviewTransitionSubmissionValue.Slot` — `review_status_contract.go`; 4 test files
- field `ReviewTransitionSubmissionValue.SubstitutionLocation` — `review_status_contract.go`; 4 test files
- field `ReviewUnachievableLensSlot.Detail` — 1 test file
- field `ReviewUnachievableLensSlot.Lens` — `review_status_contract.go`; 3 test files
- field `ReviewUnachievableLensSlot.Reason` — `review_status_contract.go`; 2 test files
- field `ReviewUnachievableLensSlot.SelectedOrder` — 2 test files
- field `ReviewUnachievableLensSlot.SubjectHash` — `review_status_contract.go`; 1 test file
- field `ReviewUnachievableLensSlot.Withdraw` — `review_status_contract.go`; 2 test files
- field `ReviewUnachievableLensWithdraw.Arguments` — `review_status_contract.go`; 1 test file
- field `ReviewUnachievableLensWithdraw.Binding` — 1 test file
- field `ReviewUnachievableLensWithdraw.Command` — `review_status_contract.go`; 2 test files
- field `ReviewUnachievableLensWithdraw.Operation` — `review_status_contract.go`; 2 test files
- field `reviewCaptureContext.ArtifactSubjects` — 1 test file
- field `reviewCaptureContext.FrozenContext` — 1 test file
- field `reviewIntendedUntrackedScope.Declared` — `review_facade.go`; 3 test files
- field `reviewIntendedUntrackedScope.Digest` — `review_facade.go`; 3 test files
- field `reviewIntendedUntrackedScope.Intended` — `review_facade.go`; 5 test files
- field `reviewIntendedUntrackedScope.Inventory` — 1 test file
- field `reviewIntendedUntrackedScope.NeedsSelection` — `review_facade.go`; 1 test file
- field `reviewIntendedUntrackedSelection.ExpectedInventory` — 1 test file
- field `reviewIntendedUntrackedSelection.Intended` — 1 test file
- field `reviewIntendedUntrackedSelection.Schema` — 1 test file
- field `reviewIntendedUntrackedSelection.UntrackedScope` — 1 test file
- field `reviewLensSelection.Lenses` — `review_facade.go`, `review_start_preflight.go`; 2 test files
- field `reviewLensSelection.Reason` — `review_facade.go`, `review_start_preflight.go`; 2 test files
- field `reviewNextTransitionInput.Acknowledgement` — `review_facade.go`; 1 test file
- field `reviewNextTransitionInput.Actor` — `review_facade.go`; 2 test files
- field `reviewNextTransitionInput.Authorization` — `review_facade.go`; 2 test files
- field `reviewNextTransitionInput.CaptureContext` — `review_facade.go`; 1 test file
- field `reviewNextTransitionInput.CapturedProviderTargetedValidator` — `review_facade.go`; 0 test files
- field `reviewNextTransitionInput.CapturedProviderTargetedValidatorInconclusive` — `review_facade.go`; 1 test file
- field `reviewNextTransitionInput.Contract` — `review_facade.go`; 1 test file
- field `reviewNextTransitionInput.CorrectionContextBudgetExceeded` — `review_facade.go`; 1 test file
- field `reviewNextTransitionInput.CorrectionForecasted` — `review_facade.go`; 2 test files
- field `reviewNextTransitionInput.CorrectionReleaseEligibility` — `review_facade.go`; 1 test file
- field `reviewNextTransitionInput.CorrectionRequest` — `review_facade.go`; 1 test file
- field `reviewNextTransitionInput.Gate` — `review_facade.go`; 1 test file
- field `reviewNextTransitionInput.IntendedUntracked` — `review_facade.go`; 0 test files
- field `reviewNextTransitionInput.LensContextBudgetExceeded` — `review_facade.go`; 1 test file
- field `reviewNextTransitionInput.ProviderRole` — `review_facade.go`; 1 test file
- field `reviewNextTransitionInput.RDDMode` — `review_facade.go`; 1 test file
- field `reviewNextTransitionInput.RDDModeResolved` — `review_facade.go`; 1 test file
- field `reviewNextTransitionInput.Reason` — `review_facade.go`; 2 test files
- field `reviewNextTransitionInput.RecoveryInputsProvided` — `review_facade.go`; 1 test file
- field `reviewNextTransitionInput.RepairActor` — `review_facade.go`; 2 test files
- field `reviewNextTransitionInput.RepairAuthorization` — `review_facade.go`; 2 test files
- field `reviewNextTransitionInput.RepairReason` — `review_facade.go`; 2 test files
- field `reviewNextTransitionInput.RepositoryContext` — `review_facade.go`; 2 test files
- field `reviewNextTransitionInput.RuntimeAgent` — `review_facade.go`; 1 test file
- field `reviewNextTransitionInput.Selector` — `review_facade.go`; 2 test files
- field `reviewNextTransitionInput.StartLineage` — `review_facade.go`; 4 test files
- field `reviewNextTransitionInput.Successor` — `review_facade.go`; 2 test files
- field `reviewNextTransitionInput.UnachievableLensAttempts` — `review_facade.go`; 0 test files
- field `reviewNextTransitionInput.ValidationRequest` — `review_facade.go`; 1 test file
- field `reviewSingleValueFlag.set` — 1 test file
- field `reviewSingleValueFlag.value` — 1 test file
- field `reviewTransitionSelector.BaseRef` — `review_facade.go`; 2 test files
- field `reviewTransitionSelector.BaseTree` — `review_facade.go`; 0 test files
- field `reviewTransitionSelector.Kind` — `review_facade.go`; 2 test files
- field `reviewTransitionSelector.PrePRRepresentable` — `review_facade.go`; 1 test file
- field `reviewTransitionSelector.Projection` — `review_facade.go`; 2 test files
- field `reviewTransitionSelector.Recovery` — `review_facade.go`; 3 test files
- field `reviewTransitionSelector.SelectorFreeAccountingOnlyRecovery` — `review_facade.go`; 1 test file
- field `reviewTransitionSelector.WorkspaceOverlay` — `review_facade.go`; 0 test files
- func `RunReviewAssess` — `review_facade.go`, `review_stop_hook.go`; 1 test file
- func `decodeReviewIntendedUntrackedSelection` — `review_facade.go`; 1 test file
- func `escalateReviewAssessRisk` — 1 test file
- func `escalateReviewStartAssessment` — `review_facade.go`; 2 test files
- func `intendedUntrackedDeclarationShape` — 1 test file
- func `newReviewCaptureContext` — `review_facade.go`; 2 test files
- func `newReviewForecast` — `review_facade.go`; 3 test files
- func `newReviewNextTransition` — `review_facade.go`; 8 test files
- func `parseReviewAssessEscalation` — 1 test file
- func `parseReviewStartEscalation` — `review_facade.go`; 1 test file
- func `parseReviewStartLensSelection` — `review_facade.go`, `review_start_preflight.go`; 1 test file
- func `resolveReviewNextTransition` — 1 test file
- func `reviewAssessDue` — 1 test file
- func `reviewAssessNextTransitionFor` — 1 test file
- func `reviewAssessPublicRisk` — 2 test files
- func `reviewAssessmentReasons` — 1 test file
- func `reviewBindingArguments` — 1 test file
- func `reviewCanonicalLensOrder` — 1 test file
- func `reviewCaptureInput` — 2 test files
- func `reviewCaptureResultCommandName` — `review_facade.go`; 1 test file
- func `reviewCollectTransition` — 3 test files
- func `reviewCorrectionContextBudgetStopTransition` — 1 test file
- func `reviewCorrectionPlanSubmission` — `review_status_contract.go`; 2 test files
- func `reviewEscalationFollowUpArguments` — `review_facade.go`; 2 test files
- func `reviewEscalationFromFlags` — `review_start_preflight.go`; 1 test file
- func `reviewExecuteTransition` — `review_last_event_closure.go`; 3 test files
- func `reviewFlagProvided` — `review_run.go`; 1 test file
- func `reviewFrozenRequestContext` — `review_lens_context.go`, `review_provider.go`; 2 test files
- func `reviewIntendedUntrackedCollection` — `review_facade.go`; 1 test file
- func `reviewIntendedUntrackedDeclared` — `review_facade.go`; 1 test file
- func `reviewIntendedUntrackedScopeForTarget` — `review_facade.go`; 1 test file
- func `reviewIntendedUntrackedSelectionRequired` — `review_facade.go`; 2 test files
- func `reviewIntendedUntrackedSelectorTokens` — `review_status_contract.go`; 1 test file
- func `reviewLensSelectionFollowUpArguments` — `review_facade.go`; 2 test files
- func `reviewLensSelectionReason` — `review_facade.go`; 1 test file
- func `reviewMissingCaptureTransition` — 1 test file
- func `reviewNativeCaptureVerb` — `review_run.go`; 1 test file
- func `reviewProviderCompiledRoleExecuteInput` — 1 test file
- func `reviewProviderRoleBindingArguments` — 1 test file
- func `reviewProviderRoleInputName` — 1 test file
- func `reviewProviderRoleTransition` — 1 test file
- func `reviewReasonDescription` — 1 test file
- func `reviewRecoveryCollection` — 1 test file
- func `reviewRepositoryContextArguments` — 1 test file
- func `reviewRequestContextContent` — `review_facade.go`, `review_start_preflight.go`; 1 test file
- func `reviewRequestContextFollowUpArgument` — `review_facade.go`; 2 test files
- func `reviewRequestContextInstruction` — `review_lens_context.go`; 2 test files
- func `reviewRequestContextIntent` — 1 test file
- func `reviewRootActionForTransition` — `review_facade.go`; 2 test files
- func `reviewStartArguments` — `review_status_contract.go`; 2 test files
- func `reviewStartIntendedUntrackedArguments` — `review_facade.go`; 1 test file
- func `reviewStartStatusContinuation` — `review_facade.go`; 1 test file
- func `reviewStatusTargetEvidenceToken` — 2 test files
- func `reviewStopTransition` — 3 test files
- func `reviewTargetArguments` — `review_status_contract.go`; 1 test file
- func `reviewTokenizedTransitionArguments` — `review_last_event_closure.go`; 3 test files
- func `reviewTransitionArgumentToken` — `review_status_contract.go`; 4 test files
- func `reviewTransitionBinding` — 2 test files
- func `reviewTransitionCommandLine` — `review_last_event_closure.go`, `review_status_contract.go`; 4 test files
- func `reviewTransitionCommandVerb` — `review_run.go`; 5 test files
- func `reviewTransitionRecoveryAuthorization` — `review_facade.go`, `review_status_contract.go`; 2 test files
- func `reviewTransitionSelectorArguments` — 1 test file
- func `reviewTransitionShellWord` — `review_correction_context.go`, `review_facade.go`; 5 test files
- func `reviewUnachievableLensSlotEntry` — 1 test file
- func `reviewUntrackedInventoryContainsSelection` — `review_facade.go`; 1 test file
- func `writeReviewAssessmentHuman` — 1 test file
- method `reviewNextTransitionInput.recoveryAuthorized` — `review_facade.go`; 1 test file
- method `reviewRepeatedPathFlag.Set` — 1 test file
- method `reviewRepeatedPathFlag.String` — 1 test file
- method `reviewSingleValueFlag.Set` — 1 test file
- method `reviewSingleValueFlag.String` — 1 test file
- method `reviewTransitionSelector.recoveryArguments` — 2 test files
- type `ReviewAssessmentCandidate` — 2 test files
- type `ReviewAssessmentNextTransition` — 2 test files
- type `ReviewAssessmentReason` — 2 test files
- type `ReviewAssessmentResult` — `review_run.go`, `review_stop_hook.go`; 6 test files
- type `ReviewNextTransition` — `review_facade.go`, `review_run.go`, `review_start_contract.go`, `review_start_preflight.go`, `review_status_contract.go`; 9 test files
- type `ReviewTransitionArgument` — `review_last_event_closure.go`, `review_run.go`, `review_start_preflight.go`, `review_status_contract.go`, `review_stop_hook.go`; 17 test files
- type `ReviewTransitionArtifact` — `review_artifact.go`, `review_facade.go`; 2 test files
- type `ReviewTransitionBinding` — `review_facade.go`, `review_last_event_closure.go`, `review_status_contract.go`; 5 test files
- type `ReviewTransitionCollection` — `review_status_contract.go`; 2 test files
- type `ReviewTransitionExecution` — `review_facade.go`, `review_last_event_closure.go`, `review_run.go`, `review_start_contract.go`, `review_status_contract.go`; 8 test files
- type `ReviewTransitionInput` — `review_status_contract.go`; 8 test files
- type `ReviewTransitionSubmission` — `review_status_contract.go`; 4 test files
- type `ReviewTransitionSubmissionValue` — 3 test files
- type `ReviewUnachievableLensSlot` — 2 test files
- type `ReviewUnachievableLensWithdraw` — 1 test file
- type `reviewCaptureContext` — `review_facade.go`; 2 test files
- type `reviewEscalationFault` — 1 test file
- type `reviewIntendedUntrackedScope` — `review_facade.go`, `review_status_contract.go`; 6 test files
- type `reviewIntendedUntrackedSelection` — 2 test files
- type `reviewLensSelection` — `review_start_preflight.go`; 2 test files
- type `reviewNextTransitionInput` — `review_facade.go`; 8 test files
- type `reviewRepeatedPathFlag` — `review_facade.go`; 2 test files
- type `reviewSingleValueFlag` — `review_facade.go`; 2 test files
- type `reviewTransitionSelector` — `review_facade.go`; 3 test files
- var `reviewAssessHighRiskItems` — 1 test file

### 4.2 Identifiers the unit uses from the rest of `internal/cli`

Do not redefine these. Defining file shown.

| Kind | Identifier | Defined in |
|---|---|---|
| const | `ForecastHorizonPartial` | `review_status_contract.go` |
| const | `ForecastHorizonTerminal` | `review_status_contract.go` |
| const | `ReviewIntegrationContractV2` | `review_capabilities.go` |
| const | `ReviewIntegrationStatusSchemaV9` | `review_status_contract.go` |
| const | `reviewCaptureCorrectionPlanOperation` | `review_correction_plan_capture.go` |
| const | `reviewCaptureUnachievableCaptureOperation` | `review_capture_unachievable.go` |
| const | `reviewConsentModeRelay` | `review_mode.go` |
| const | `reviewCorrectionContextBudgetCode` | `review_correction_context.go` |
| const | `reviewRefuterSchemaID` | `review_capabilities.go` |
| const | `reviewReviewerSchemaID` | `review_capabilities.go` |
| const | `reviewValidatorSchemaID` | `review_capabilities.go` |
| field | `ReviewForecast.Horizon` | `review_status_contract.go` |
| field | `ReviewForecast.Steps` | `review_status_contract.go` |
| field | `ReviewForecastItem.Description` | `review_status_contract.go` |
| field | `ReviewForecastItem.Kind` | `review_status_contract.go` |
| field | `ReviewForecastItem.ReasonCode` | `review_status_contract.go` |
| field | `ReviewForecastItem.Step` | `review_status_contract.go` |
| field | `ReviewRepairDispositionProviderInputs.AuthorityInventoryRevision` | `review_repair.go` |
| field | `ReviewRepairDispositionProviderInputs.PlanDigest` | `review_repair.go` |
| field | `ReviewRepairDispositionProviderInputs.SeedExpectedRevision` | `review_repair.go` |
| field | `ReviewRepairDispositionProviderInputs.SeedLineageID` | `review_repair.go` |
| field | `ReviewTargetStatusAuthority.CapturePhaseRevision` | `review_status_contract.go` |
| field | `ReviewTargetStatusAuthority.LineageID` | `review_status_contract.go` |
| field | `ReviewTargetStatusAuthority.Revision` | `review_status_contract.go` |
| field | `ReviewTargetStatusAuthority.State` | `review_status_contract.go` |
| field | `ReviewTargetStatusProjection.BaseTree` | `review_status_contract.go` |
| field | `ReviewTargetStatusProjection.CurrentCandidateTree` | `review_status_contract.go` |
| field | `ReviewTargetStatusProjection.Kind` | `review_status_contract.go` |
| field | `ReviewTargetStatusProjection.Paths` | `review_status_contract.go` |
| field | `ReviewTargetStatusProjection.PathsDigest` | `review_status_contract.go` |
| field | `ReviewTargetStatusProjection.Projection` | `review_status_contract.go` |
| field | `ReviewTargetStatusResult.Action` | `review_status_contract.go` |
| field | `ReviewTargetStatusResult.ActionDisposition` | `review_status_contract.go` |
| field | `ReviewTargetStatusResult.Applicability` | `review_status_contract.go` |
| field | `ReviewTargetStatusResult.Authority` | `review_status_contract.go` |
| field | `ReviewTargetStatusResult.Candidates` | `review_status_contract.go` |
| field | `ReviewTargetStatusResult.Contract` | `review_status_contract.go` |
| field | `ReviewTargetStatusResult.Disposition` | `review_status_contract.go` |
| field | `ReviewTargetStatusResult.Projection` | `review_status_contract.go` |
| field | `ReviewTargetStatusResult.Replayability` | `review_status_contract.go` |
| field | `ReviewTargetStatusResult.Schema` | `review_status_contract.go` |
| field | `ReviewTargetStatusResult.TargetIdentity` | `review_status_contract.go` |
| field | `ReviewTargetStatusResult.acknowledgedBoundaryReachesHead` | `review_status_contract.go` |
| field | `ReviewTargetStatusResult.committedRangeBaseRef` | `review_status_contract.go` |
| field | `ReviewTargetStatusResult.decision` | `review_status_contract.go` |
| field | `ReviewTargetStatusResult.passiveDeltaAfterAcknowledgement` | `review_status_contract.go` |
| field | `ReviewTargetStatusResult.repositoryRoot` | `review_status_contract.go` |
| field | `ReviewTargetStatusResult.startOptions` | `review_status_contract.go` |
| field | `reviewIntegrationOperationMetadata.Command` | `review_operation_contract.go` |
| func | `checkManagedReviewerAssets` | `review_asset_provenance.go` |
| func | `encodeReviewJSON` | `review.go` |
| func | `formatReviewTargetEvidence` | `review_start_target_evidence.go` |
| func | `managedAssetsContinuation` | `review_operation_contract.go` |
| func | `newReviewFlagSet` | `review.go` |
| func | `parseReviewFlags` | `review.go` |
| func | `parseReviewTargetEvidenceToken` | `review_start_target_evidence.go` |
| func | `providerSHA256` | `review_provider_roles.go` |
| func | `reviewApprovedAcknowledgementTransition` | `review_last_event_closure.go` |
| func | `reviewAuthorityTargetIdentity` | `review_status_contract.go` |
| func | `reviewCorrectionReleaseContinuation` | `review_correction_context.go` |
| func | `reviewHelpRequested` | `review.go` |
| func | `reviewIntegrationOperationByName` | `review_operation_contract.go` |
| func | `reviewPreflightError` | `review_operation_contract.go` |
| func | `reviewPreflightRefusal` | `review_operation_contract.go` |
| func | `reviewProviderCaptureRuntime` | `review_provider_runtime.go` |
| func | `reviewRuntimeWithImmutableTransport` | `review_transport_capability.go` |
| func | `reviewScrubDefectReportField` | `review_defect_report.go` |
| func | `reviewStartEmptyCandidateScope` | `review_facade.go` |
| method | `managedAssetProvenance.stale` | `review_asset_provenance.go` |
| method | `managedAssetProvenance.staleAssetIdentities` | `review_asset_provenance.go` |
| method | `reviewStartPreflightOptions.arguments` | `review_start_preflight.go` |
| method | `reviewTargetEvidence.identity` | `review_start_target_evidence.go` |
| type | `ReviewForecast` | `review_status_contract.go` |
| type | `ReviewForecastItem` | `review_status_contract.go` |
| type | `ReviewStopContinuation` | `review_operation_contract.go` |
| type | `ReviewTargetStatusAuthority` | `review_status_contract.go` |
| type | `ReviewTargetStatusResult` | `review_status_contract.go` |
| type | `reviewProviderRole` | `review_provider_roles.go` |
| var | `reviewImmutableTransportUnsupportedReason` | `review_transport_capability.go` |

### 4.3 File names and build tags

No file of the unit has a build constraint. Keep every name:
`review_next_transition.go` is read by name by five source scans (4.5) and by
`internal/reviewtransaction/compact_reviewer_capture_test.go`;
`review_assess.go` is in the offer-absence guard's file list; the refusal
ratchet keys its markers by file.

### 4.4 Names declared by test files

Non-test code must not declare: every name starting with `contractR3`
(`contractR3Lineage`, `contractR3Revision`, `contractR3Target`,
`contractR3Other`, `contractR3Capture`, `contractR3Subject`,
`contractR3Context`, `contractR3StatusCommand`, `contractR3AssessUsage`,
`contractR3ErrorText`, `contractR3Code`, `contractR3Keys`,
`contractR3Marshal`, `contractR3Args`, `contractR3FailClosed`,
`contractR3Assess`, `contractR3Status`), every `Test…` name, the helpers of
the existing tests around the unit (section 5; in particular
`agentEscalationReason`, `assertNoUntrackedSelectionAuthority`,
`assertReviewAssessNextTransition`, `captureOperationsFromTransitionSource`,
`committedRangeReviewRepo`, `compileWholeNativeStatusSchema`,
`crissCrossReviewRepo`, `decodeStrictReviewJSONLoose`,
`derivedCommittedRangeBaseCommit`, `derivedCommittedRangeStatus`,
`derivedRangeAssess`, `derivedRangeTerminalStatus`,
`emptyWorkspaceCandidateStatus`, `escalatedIntendedUntrackedRecoveryFixture`,
`escalateReviewForRecovery`, `escalationReasonFixture`,
`executePrintedReview`, `grantedDerivedRangeStart`,
`intendedUntrackedSelectArgs`, `intendedUntrackedSelection`,
`intendedUntrackedStatus`, `loadRequestContextRecord`,
`nextTransitionTestCaptureContext`, `refuterRequestPreimageHash`,
`requestContextFixture`, `requestContextRefuterReview`,
`requestContextVerifyPassFixture`, `requireVerifyEvidenceExcluded`,
`reviewAgentBindingRegexp`, `reviewCapabilitySHA256Pattern`,
`reviewLedgerContractAsset`, `reviewModeDisableInvocationRegexp`,
`reviewReopenResultsInvocationRegexp`, `reviewSchemaRegexp`,
`reviewSchemaRegexpEngine`, `reviewStatusNextTransitionInvocationRegexp`,
`reviewStopReasonCodeRegexp`, `reviewStopReasonDocsCompleteDocuments`,
`reviewStopReasonDocsContinuations`, `reviewStopReasonDocsNextHeadingRegexp`,
`reviewStopReasonDocsSection`, `reviewStopReasonDocsTableHeading`,
`reviewStopReasonDocsTableRowRegexp`, `reviewStopReasonTableRow`,
`reviewStopTransitionCallRegexp`, `reviewVerbFlagNames`, `runEscalatedAssess`,
`sortedFlagNames`, `startRequestContextReview`,
`validateAgainstPublishedNextTransitionSchemaV2`,
`validateAgainstPublishedNextTransitionSchemaV4`,
`validateAgainstPublishedNextTransitionSchemaV5`,
`validateAgainstPublishedStatusNextTransitionSchema`,
`writeRequestContextFile`), and the package-wide list in
`docs/specs/go/cli-r8.md` §4.4. The R3 contract test also calls the shared
fixtures `initReviewCLIRepo` and `runReviewCLIGit` (`review_test.go`) and
`RunReview` (R8). `go vet ./internal/cli` reports any collision.

### 4.5 Source-scanning tests and baselines

- **`.deadcode-baseline.txt`** has no entry for this unit; any unreachable
  function here would fail the ratchet.
- **Refusal ratchet** (`refusal_resolution_ratchet_test.go`). No frozen
  entries in `.refusal-ratchet-baseline.txt` for the five files, and no
  field-carried refusals. By-design markers today:
  `review_next_transition.go` 3 (`world-action`: the incomplete binding, the
  validator without a request, the unsupported role),
  `review_intended_untracked.go` 6 (`operator-knowledge`: the exact-JSON
  refusal, the four declaration-shape refusals, the selection-required
  refusal), `review_request_context.go` 2 (`operator-knowledge`: empty file,
  not UTF-8), none in `review_assess.go` and `review_escalation.go`. Every
  other refusal names a runnable `lsh review` command (assess, start, status,
  schema) or wraps a cause with `%w`. The two lens-selection refusals built
  as `errors.New(<literal> + reviewLensSelectionRerun)` (the "passed together"
  and "replaces --focus" ones) are reported as **unanalyzable**
  (runtime-built); writing them as one literal would change their analysis,
  not their text.
- **Stop-reason scans** (section 3): `review_next_transition_docs_test.go`
  (docs table and shipped ledger asset), `review_stop_invariant_test.go`,
  `review_narration_test.go`. Keep the 19 literal calls in
  `review_next_transition.go`; adding or removing a code requires the docs,
  the shipped asset, the invariant classification and the narration registry
  to move with it.
- **Capture-operation scan** (`review_collect_transition_token_test.go`) and
  the **struct-field walk** (`review_integration_contract_guard_test.go`,
  `TestEveryTestingGuideTransitionFieldIsEmitted`): section 3.
- **Forbidden strings** (`TestApprovedAcknowledgementHasNoImmediateBurnOrSidecarRevival`,
  in `internal/reviewtransaction`): `review_next_transition.go` must not
  contain `BurnApprovedCompactAuthority(`, `IssueApprovedCompactAcknowledgement(`,
  `burnApproved(`, `requireAtomicLineageBurned`, `requireBurnedApproval`,
  `PublishReviewRepositoryContext`, `CompactReviewerResultsDir`,
  `EffectIntents`, `lens-contexts` or `rctx1_`.
- **Offer absence** (`review_offer_absence_guard_test.go`): `review_assess.go`
  must not call `OfferReviewAfterVerify` or `ReviewCore`.
- **`TestEveryDocumentedSchemaIdentityIsImplemented`**: the literals
  `lsh.review-assessment/v1` (only in `review_assess.go`) and
  `lsh.review-bound-selection/v1` (only in `review_intended_untracked.go`)
  must stay string literals in non-test source of the package.
- **Named review continuations** and
  **`TestNamedReviewStatusNextTransitionIsAlwaysComplete`**: every literal
  naming an `lsh review <verb>` must name a dispatched verb and only flags its
  help lists; a named STATUS invocation with the next-transition flag must
  carry `--contract lsh.review-integration/v2` and `--agent` (the inventory
  command does). **`TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`**:
  runtimes enter printed commands from arguments, never as literals.
  **`TestSourceStringsHaveNoRetiredWorkflowText`** applies.
- **Published contracts**: `v2/schemas/transition-execution.schema.json` and
  `v2/schemas/intended-untracked-selection.schema.json` are digest-pinned
  (R6 §1.3 and `review_provider_artifact_contract_test.go`);
  `assess.schema.json` is validated against by `review_assess_test.go`; the
  STATUS schemas validate transitions through R2's tests. None may change.
- `internal/gofmtcheck` requires gofmt-clean files.

## 5. Tests

Existing tests around the unit: `review_assess_test.go`,
`review_assess_escalation_test.go`, `review_escalation_test.go`,
`review_request_context_test.go`, `review_intended_untracked_test.go`,
`review_recover_intended_untracked_test.go`,
`review_next_transition_test.go`, `review_next_transition_terminal_test.go`,
`review_next_transition_empty_candidate_test.go`,
`review_next_transition_scope_recovery_test.go`,
`review_next_transition_docs_test.go`,
`review_collect_transition_token_test.go`,
`review_unachievable_lens_slot_test.go`, `review_status_contract_test.go`,
`review_stop_invariant_test.go`, `review_narration_test.go`,
`review_integration_contract_guard_test.go`,
`review_offer_absence_guard_test.go`, the stop-hook and run tests of R9, and
the source scans of 4.5.

Added: `internal/cli/cli_r3_contract_test.go` (23 tests,
`TestContractR3…`): exact assess usage on every help spelling and through
the dispatcher; every assess argument refusal with its classification, the
JSON fail-closed envelope byte for byte (and its absence for `--json=false`
and `--json=0`), the flag-error stdout layout, the agent refusal code; the
empty-workspace, empty-base, dirty-base and untracked refusals in a temporary
repository; envelope key order, the medium and escalated outcomes, the next
transition command and the text rendering end to end; every assessment
helper (tier mapping and defect text, due table, reason details, escalation,
high-risk items, next transition, `reviewFlagProvided` edge cases,
constants); the text renderer; escalation faults and both wordings, the
follow-up quoting and the START escalation shape; lens selection refusals,
alias resolution, canonical order and follow-ups; request-context reading,
follow-up, verify-section cut, frozen view and the exact instruction; the
untracked flag types, decoder, shape table, selection-required text,
constants, containment, START echo and selector tokens; the untracked
collect offer with and without the bound-selection environment; transition
primitives (tokens, command lines, verbs, native verbs, execute, collect and
stop shapes, root action, bindings and argument helpers); the JSON field
order of every transition type; every reason description and the forecast;
capture inputs, missing-capture offers, unachievable slots and their
withdraw command; provider-role inputs and refusals; the correction plan
submission; the unrelated, ambiguous, corrupted and current routing tables;
recovery arguments, authorization string and recovery collection; START
arguments, the reviewing re-entry, the evidence-token withholding and the
capture-context error.

### Not pinned by a test

- The managed-asset gate of `newReviewNextTransition` and the
  `fresh_target_ready` START offer through `resolveReviewNextTransition` with
  stale assets (they read the installed reviewer assets; existing STATUS tests
  cover the fresh offer with current assets).
- A successful `reviewStatusTargetEvidenceToken` (needs a real snapshot;
  covered by the STATUS and START target-evidence tests).
- Assess on an already consumed candidate and the passive-predecessor
  widening (covered by `review_assess_test.go` without exact output).
- The wrap texts of the root, dirty-detection, build, classify and
  consumption failures of assess (need injected Git or store failures).
- `git init` by assess in an unversioned directory (6.1).
- `reviewIntendedUntrackedScopeForTarget` against a real workspace beyond the
  untracked refusal (covered by `review_intended_untracked_test.go`).
- The exact help text of `--help` for START and STATUS flags this unit's
  parsers serve (R2's usage tests).

## 6. Defects and oddities (pinned as-is)

1. **Assess can create a repository.** It calls
   `PrepareReviewRepositoryRoot`, which runs `git init --quiet` when `--cwd`
   is a directory that is provably not inside any Git worktree. The command
   is otherwise read-only, and in such a directory it then refuses with the
   empty-candidate message.
2. **JSON is detected twice.** The fail-closed envelope keys on the raw
   `reviewFlagProvided` scan, the success path on the parsed `--json` flag.
   They disagree for `--json=FALSE` (scan says yes, parse says no; only a
   failure prints JSON) and for `--json=false` given before `--json` (the scan
   stops at the first match).
3. **A flag error in JSON mode puts usage text before the envelope on
   stdout**, so stdout is not one JSON document.
4. **`reviewAssessDue` ignores `changedLines`**, and the published enum
   still lists `slice_budget_reached`, which nothing emits.
5. **`escalateReviewAssessRisk` keeps an unknown tier** while
   `escalateReviewStartAssessment` always forces high; the START form
   prepends its reason, the assess form appends it.
6. **Escalation and lens reasons are validated trimmed but stored
   untrimmed**, and their limits count bytes, not characters, though the
   messages say characters.
7. **`--escalate-item=0` is treated as "flag not given" by the scan** but the
   parsed value `0` still counts, so the pair rule sees it as given.
8. **`reviewCanonicalLensOrder` keeps duplicates and drops unknown names**
   silently (its callers have already refused both).
9. **The untracked collect offer serializes a nil inventory as `null`.**
10. **The single-value flag's refusal names `lsh review start`** even when
    assess or STATUS parsed it.
11. **`reviewStartStatusContinuation` always emits `--repository-context=`**,
    even with an empty handle.
12. **Two identical branches**: correction-required with a validation request
    and no validator role returns `manual_intervention_required` whether or
    not a validator result was captured.
13. **`resolveReviewNextTransition` mutates its own copy of the status** for
    the escalated case (sets the action disposition) before recovery.
14. **`reviewProviderRoleTransition` reports `captured_artifacts_unverifiable`**
    both for a runtime that cannot capture in process and for an incomplete
    binding.
15. **`reviewTransitionCommandLine` returns `""` when any argument lacks a
    token**, silently dropping the command rather than failing.
16. **The assess candidate's `consumed` stays the exact consumption** while
    `review_due_reason` may say `already_reviewed` because of the passive
    predecessor.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/refusal_resolution_ratchet_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_assess_escalation_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_assess_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_collect_transition_token_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_escalation_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_integration_contract_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_intended_untracked_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_narration_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_next_transition_docs_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_next_transition_empty_candidate_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_next_transition_scope_recovery_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_next_transition_terminal_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_next_transition_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_offer_absence_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_provider_artifact_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_recover_intended_untracked_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_request_context_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_status_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_stop_invariant_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_unachievable_lens_slot_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/reviewtransaction/compact_reviewer_capture_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |

It also names 2 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestApprovedAcknowledgementHasNoImmediateBurnOrSidecarRevival`, `TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`.
