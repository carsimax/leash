# Package `internal/cli`, unit R8 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/cli`

Files of this unit (all `package cli`, no build tags): `review.go`,
`review_abandon.go`, `review_reclaim.go`, `review_reopen_results.go`,
`review_inspect_authority.go`, `review_inspect_candidate.go`,
`review_store_reset.go`, `review_repair.go`, `review_schema.go`,
`review_asset_provenance.go`. The rest of the package is not part of the unit
and must keep compiling against it; section 4 lists what it and the tests rely
on. Unit R9 (`docs/specs/go/cli-r9.md`) is the sibling review unit; the two
use each other's identifiers (4.1, 4.2).

## 1. Purpose

The unit has two halves.

**Shared review plumbing** used by almost every `lsh review` verb in the
package: the flag-set factory with its usage layout, the flag parser with its
detached-boolean hint, the help-token test, the JSON encoder every review
verb prints with, the gate-denial error type and its human message, the
dotted-operation-to-command translation, and the managed-asset digest gate.

**Eight `lsh review` verbs**:

| Command | Entry point | What it does |
|---|---|---|
| `lsh review abandon` | `RunReviewAbandon` | quarantines one lineage (and its recovery successors) bound to a maintainer authorization |
| `lsh review reclaim` | `RunReviewReclaim` | quarantines one incomplete compact-v2 store entry |
| `lsh review reopen-results` | `RunReviewReopenResults` | prepares or applies a maintainer-authorized quarantine of unusable reviewer results |
| `lsh review inspect-authority` | `RunReviewInspectAuthority` | read-only report of every compact-v2 recovery edge |
| `lsh review inspect-candidate` | `RunReviewInspectCandidate` | provider-bound read of a frozen candidate |
| `lsh review store-reset` | `RunReviewStoreReset` | previews or removes this clone's review lineage state |
| `lsh review repair` | `runReviewRepair` | assesses the authority inventory; executes a leaf authority disposition plan |
| `lsh review schema <name>` | `RunReviewSchema` | prints one input JSON schema |

`review_facade.go` (unit R1) dispatches `lsh review <verb>` to these entry
points with the remaining arguments; `RunReview` may wrap their errors or
output (failure envelopes for negotiated verbs, defect-report clauses for
mutating verbs). That wrapping is not part of this unit. Everything below is
observed at the entry points.

Dependencies (by function):

| Package | Used for |
|---|---|
| `internal/reviewtransaction` | `WithGitIdentityMemo`; `SnapshotBuilder{Repo}.ResolveRepositoryRoot`; abandon (`AbandonCompactStore`, `CompactAbandonRequest`, `RenderCompactAbandonAuthorization`, `CompactDiscardedWorkSummary`, `CompactAbandonReasonOperatorDisposition`, `CompactAbandonReasonRetiredSchema`, `RDDOperationAbandon`); reclaim (`ReclaimIncompleteCompactStore`, `CompactReclaimRequest`, `CompactReclaimRecord`, `CompactReclaimCommitted`); reopen (`PrepareCompactResultReopen`, `ReopenCompactReviewerResults`, `CompactResultReopenRequest`, `CompactResultReopenPlan`, `CompactResultReopenRecord`, `CompactResultReopenOperation`); inspect-authority (`InspectCompactRecoveryEdges`, `SanctionedCompactRecoveryExits` and the `CompactRecovery…` report types); inspect-candidate (`ResolveCorrectedCandidateInspectionBinding`, `CorrectedCandidateInspectionRepositoryContextError`, `SnapshotBuilder.InspectCandidate`, `ReviewRepositoryContextBinding`, `StateReviewing`, `CompactStore`, `CompactRecord`, `Snapshot`); store reset (`SurveyReviewStore`, `ResetReviewStore`, `StoreResetRequest`, `StoreResetReport` and entry types, `StoreResetInFlightError`); repair (`AssessAuthorityRepairAtRepositoryRoot`, `AuthorityRepairAssessment` and its `Validate`, `DeriveAuthorityDispositionPlanAtRepo`, `AdmitAuthorityDispositionClosure`, `ListAuthorityDispositionSelectorsAtRepo`, `RepairAuthorityDisposition`, `AuthorityDispositionSelector`, `AuthorityDispositionProofSchema`, `AuthorityDispositionAuthorizationSchema`, `AuthorityDispositionPlanSchema`, `RejectedValidatorDispositionClass`, `AuthorityRepair{Unsupported,Truncated}`); gate types (`GateResult` and its constants, `GateContext`, `GateScopeChangeDiagnostics`, `GateDenial`, `GateBaseMismatchDiagnostics`, `RecoveryScopeCommittedBaseDiff`, `RDDDelivery`, `CandidateRelation`, `GateNextStep`); `ReviewerResultSchema` |
| `internal/reviewerprovider` | `RefuterResultSchema`, `TargetedValidatorResultSchema` (schema text) |
| `contracts/review-integration/v2/schemas` (`reviewschemas`) | `IntendedUntrackedSelection()` |
| `internal/assets` | `ManagedDigest()` |
| `internal/state` | `Read(home)` and the `ManagedAssetDigest` field of `InstallState` |
| standard library | `flag`, `encoding/json`, `bytes`, `context`, `time`, `sort` |

## 2. Commands

### 2.1 Flag sets, usage and help (shared)

Every verb of this unit except `schema` builds its flag set with
`newReviewFlagSet(name, out, details)` (4.1) where `name` is `review <verb>`
and `out` is the verb's stdout (R9's stop hook passes stderr). The usage it
prints is, exactly:

```text
Usage: lsh <name> [flags]

<details>

Flags:
  --<flag> <value>
      <description> (default "<default>")
  --<boolean flag>
      <description> (default "false")
  -h, --help
      show this help
```

- Flags are listed in the `flag` package's order (sorted by name).
- ` <value>` follows the name unless the flag's value reports itself as a
  boolean flag (`IsBoolFlag() == true`).
- ` (default "<default>")` (Go `%q` quoting) is appended whenever the flag's
  default text is not empty, so booleans show `(default "false")` and integers
  `(default "-1")`; a string flag with an empty default and a repeatable
  `Var` flag show none.
- The last line is followed by a newline.

`internal/cli/review_named_continuation_test.go` and the documented-invocation
tests in `internal/app` parse this layout: a flag line is two spaces, `--`,
the name, an optional ` <value>`, end of line.

Help: `parseReviewFlags` returns `nil` when the `flag` package reports a help
request (it has already printed the usage). Every verb then returns `nil`
when `reviewHelpRequested(args)` is true. Observable consequences (pinned):

- `--help` or `-h` anywhere *before* a positional prints usage, exit 0.
- `--help` after a positional (`lsh review reclaim extra --help`) prints
  nothing and returns `nil` (parsing stopped at `extra`; the token test still
  sees `--help`).
- `-help`, `--help=true`, `-h=1` print usage (the `flag` package treats them
  as help) but are not help tokens, so the verb continues and refuses or runs
  as if no help had been asked.

Parse errors: the `flag` package writes `<error>` + newline and then the usage
to the flag set's output, and `parseReviewFlags` returns
`reviewPreflightError(<the flag error>)` (message unchanged, e.g.
`flag provided but not defined: -bogus`,
`invalid boolean value "maybe" for -confirm: parse error`).

Detached boolean value: after a successful parse, when the first leftover
argument is exactly `true` or `false` and the argument right before it is a
`-`/`--` flag word without `=` that names a boolean flag of the set, the
result is `reviewPreflightError` with message
`boolean flag --<name> takes --<name> or --<name>=<v>, not a separate value; got "<v>"`
(`<v>` is the leftover word); nothing is printed. Any other leftover (a
non-boolean flag before it, `--` before it, `--x=true true`, another word) is
left for the verb's positional check.

### 2.2 `lsh review abandon`

Details text (usage):
`Declare one review lineage lost and move it to the audited quarantine, bound to the maintainer's exact authorization of what moves. Accepts every state: terminal (approved, escalated, invalidated) and unreadable or missing review-state.json. Recovery successors of the lineage are abandoned with it, deepest first, so no orphan recovery edge remains; ancestors and unrelated lineages are never touched. Nothing is deleted. The authorization binding names the lineage and every successor that moves with it. The v2 store lock is taken without waiting: a live holder fails the command with the lock-busy error and nothing moves. An exact replay of a committed abandonment converges idempotently. On partial failure the prepared audit record JSON is still emitted to stdout and the command exits non-zero.`

| Flag | Default | Description |
|---|---|---|
| `--cwd` | `.` | `repository path` |
| `--lineage` | | `compact store lineage to abandon` |
| `--expected-revision` | | `exact current authority revision` |
| `--reason` | | `abandonment reason: operator_disposition or retired_schema` |
| `--actor` | | `abandonment actor` |
| `--maintainer-authorization` | | `exact LF-only v2 binding (eight lines, plus one line per extra entry that moves); run review abandon with no flags to print the template and where every value is read` |

In order:

1. Parse / help (2.1). A positional →
   `unexpected review abandon argument "<first>"` (plain error).
2. Any of the five value flags empty after trimming blanks → the inputs
   refusal below (plain error, nothing printed).
3. Root and policy: `resolveReviewOperationRoot(ctx, cwd, RDDOperationAbandon)`
   (kill-switch policy for abandonment, then the managed-asset gate of 3.4).
   Failure → `withPlainReviewContinuation(fmt.Errorf("resolve review repository root: %w", err))`:
   the message is `resolve review repository root: <cause>`, followed by
   `; continue with: <command>` when the chain holds a typed preflight
   refusal with a continuation command (the stale-asset refusal does).
4. `reviewtransaction.AbandonCompactStore(ctx, root, CompactAbandonRequest{LineageID, ExpectedRevision, Reason, Actor, MaintainerAuthorization})`
   with the flag values as given (untrimmed).
5. Success → prints `ReviewAbandonResult{Operation: "review/abandon", Record: <the result's CompactReclaimRecord>, Cascaded: <result.Cascaded>}`
   with `encodeReviewJSON`, returns `nil`.
6. Failure → when the result carries a quarantine path or a non-empty
   cascade, that same JSON is printed first (an encoding failure is ignored);
   the error is returned unchanged.

Inputs refusal (exact; `<cwd>` is the `--cwd` value as given, not quoted; the
last eight lines are `RenderCompactAbandonAuthorization` of placeholder
values, with the three discarded-work lines replaced as shown; no trailing
newline):

```text
review abandon requires --lineage, --expected-revision, --reason, --actor, and --maintainer-authorization.
Read every value you cannot invent from the persisted authority, in the entries[] row for the lineage you are abandoning, with:
lsh review status --cwd <cwd>
--lineage = entries[].lineage_id
--expected-revision = entries[].revision
snapshot_identity = entries[].snapshot_identity
discarded_work = entries[].discarded_work; use captured_lens_results comma-joined with "," in listed order
--reason = "operator_disposition" or "retired_schema"
You choose --actor; the binding uses it with surrounding whitespace trimmed.
For an entry whose record cannot be read (unreadable or missing review-state.json) revision and snapshot_identity are "unavailable".
If abandoning the lineage also moves recovery successors, or its discarded work cannot be verified, the binding gains extra lines after actor= (discarded_work=unverifiable, one cascade=<lineage>@<revision> ... line per successor); a refusal for a wrong binding prints the exact one, so the human reads and approves exactly what moves.
--maintainer-authorization is exactly these final eight lines, joined by LF, with no trailing newline:
lsh.review-abandon-authorization/v2
lineage=<--lineage>
revision=<--expected-revision>
snapshot_identity=<entries[].snapshot_identity>
reason=<--reason>
captured_lens_results=<entries[].discarded_work.captured_lens_results comma-joined with "," in listed order>
findings_present=<entries[].discarded_work.findings_present>
actor=<--actor>
```

The two quoted reason values are the `reviewtransaction` constants, printed
with `%q`. The template comes from `reviewtransaction` so the shape follows
that package; this unit only substitutes placeholders.

`ReviewAbandonResult` JSON: `operation`, `record` (a
`reviewtransaction.CompactReclaimRecord`), `cascaded` (array of the same,
omitted when empty). No published schema.

### 2.3 `lsh review reclaim`

Details text:
`Quarantine one explicit incomplete compact-v2 store entry with a persisted audit record; entries holding any authoritative artifact are refused, and the refusal names the operation that admits that entry's shape when one exists — review abandon for a pristine entry — or the exact diagnosis to capture when none does. On partial failure the prepared audit record JSON is still emitted to stdout and the command exits non-zero.`

Flags: `--cwd` (`.`, `repository path`), `--lineage` (`explicit incomplete compact store lineage`),
`--reason` (`non-empty reclaim reason`), `--actor` (`reclaim actor`).

1. Parse / help. Positional → `unexpected review reclaim argument "<first>"`.
2. `--lineage`, `--reason` or `--actor` blank after trimming →
   `review reclaim requires --lineage, --reason, and --actor`.
3. `resolveReviewMutationRoot(ctx, cwd)` (kill switch for mutation, then the
   asset gate) → failure `resolve review repository root: %w` (no
   continuation suffix here).
4. `ReclaimIncompleteCompactStore(ctx, root, CompactReclaimRequest{LineageID, Reason, Actor})`.
5. Success → `{"operation":"review/reclaim","record":<CompactReclaimRecord>}`
   via `encodeReviewJSON`. Failure → the same JSON first when the returned
   record has a quarantine path; the error unchanged.

### 2.4 `lsh review reopen-results`

Details text:
`Prepare or apply an exact-revision, maintainer-authorized same-lineage quarantine of unusable reviewer results. Frozen scope, lenses, risk, and correction budget are preserved; provider-admitted usable slots are retained unless a maintainer names them with --quarantine-lens because the reviewer's input, not the candidate, was wrong.`

| Flag | Default | Description |
|---|---|---|
| `--cwd` | `.` | `repository path` |
| `--lineage` | | `exact review lineage identifier` |
| `--expected-revision` | | `exact uncorrected validating or correction-required authority revision` |
| `--target` | | `exact frozen target identity` |
| `--reason` | | `maintainer reason for reopening reviewer results` |
| `--actor` | | `maintainer actor authorizing the operation` |
| `--maintainer-authorization` | | `exact authorization emitted by --prepare` |
| `--quarantine-lens` (repeatable) | | `selected lens whose admitted result the maintainer overrides into quarantine; repeatable, bound verbatim into the emitted authorization` |
| `--prepare` (bool) | `false` | `derive the immutable quarantine plan and required authorization without mutation` |

1. Parse / help. Positional → `unexpected review reopen-results argument "<first>"`.
2. Any of lineage, expected revision, target, reason, actor blank →
   `review reopen-results requires --cwd, --lineage, --expected-revision, --target, --reason, and --actor`.
3. `--prepare` with a non-blank authorization →
   `review reopen-results --prepare derives maintainer authorization and does not accept --maintainer-authorization`.
4. `resolveReviewMutationRoot(ctx, cwd)`; its error is returned **unwrapped**.
   (The kill switch and asset gate therefore apply to `--prepare` too.)
5. The request carries the flag values as given and the quarantine lenses in
   command-line order (repeats kept; `nil` when none). It is passed with the
   **`--cwd` value**, not the resolved root.
6. `--prepare` → `PrepareCompactResultReopen(ctx, cwd, request)`; error
   `prepare reviewer result reopen: %w`; success prints
   `{"schema":"lsh.review-result-reopen-result/v1","operation":"review/reopen-results","prepared":true,"plan":<plan>}`.
   Otherwise `ReopenCompactReviewerResults(ctx, cwd, request)`; error
   `reopen reviewer results: %w`; success prints the same envelope with
   `"prepared":false` and `"record":<record>` instead of `plan`.

`ReviewResultReopenResult` field order: `schema`, `operation`, `prepared`,
`plan` (omitted when nil), `record` (omitted when nil). `operation` is
`reviewtransaction.CompactResultReopenOperation` (`review/reopen-results`).

### 2.5 `lsh review inspect-authority`

Details text:
`Inspect every compact-v2 recovery edge and entry diagnostic without acquiring locks or mutating review authority.`
Flag: `--cwd` (`.`, `repository path`).

1. Parse / help. Positional → `unexpected review inspect-authority argument "<first>"`.
2. Root: `SnapshotBuilder{Repo: cwd}.ResolveRepositoryRoot` (no kill switch,
   no asset gate, never initializes a repository) → `resolve review repository root: %w`.
3. `inspectCompactRecoveryEdges(ctx, root)` (package variable, 4.1) →
   `inspect review authority: %w`.
4. `SanctionedCompactRecoveryExits(ctx, root, report)` →
   `resolve review authority exits: %w`.
5. Prints, via `encodeReviewJSON`:

```json
{
  "schema": "lsh.review-authority-inspection/v1",
  "operation": "review/inspect-authority",
  "repository_root": "/abs/root",
  "complete": true,
  "valid": true,
  "totals": {"compact_entries": 0, "loaded_entries": 0, "edges": 0, "valid_edges": 0, "invalid_edges": 0, "entry_diagnostics": 0},
  "edges": [],
  "entry_diagnostics": [],
  "sanctioned_exits": []
}
```

(shown compact; the real output is indented). `edges` and
`entry_diagnostics` are always arrays (copied into non-nil slices);
`sanctioned_exits` is what `SanctionedCompactRecoveryExits` returned.
`RunReviewInspectAuthority` uses a background context with a git identity
memo; `runReviewInspectAuthority(ctx, …)` takes the context. Read-only: no
file of the repository changes. No published schema.

### 2.6 `lsh review inspect-candidate`

Details text (three lines after the first paragraph):

```text
Inspect a provider-bound frozen candidate without reading mutable repository state.

Global form: --operation name-status|numstat
Path form: --operation stat|patch --path-index <n>
Object form: --operation object --path-index <n> --side base|candidate
```

| Flag | Default | Description |
|---|---|---|
| `--cwd` | `.` | `repository path the provider-issued context is verified against` |
| `--repository-context` | | `opaque provider-issued repository context` |
| `--expected-revision` | | `exact reviewing authority revision` |
| `--lineage` | | `exact review lineage identifier` |
| `--target` | | `exact frozen target identity` |
| `--purpose` | `reviewing-lens` | `reviewing-lens or targeted-validation` |
| `--request-hash` | | `exact targeted-validation request hash` |
| `--lens` | | `exact selected lens` |
| `--order` (int) | `-1` | `zero-based selected lens order` |
| `--operation` | | `name-status, numstat, stat, patch, or object` |
| `--path-index` (int) | `-1` | `zero-based canonical changed-path manifest index` |
| `--side` | | `object side: base or candidate` |

The operational phase runs under a context with a 25-second deadline
(`reviewInspectCandidateTimeout`), created before parsing. On success
`RunReviewInspectCandidate` writes the payload bytes to stdout **after** that
phase (the write is outside the deadline) and returns the write error. On
any refusal nothing is written. "Provided" below means the flag appeared on
the command line (any value).

Checks, in this order. All messages below are typed preflight refusals
(`reviewPreflightError`) and the suffix `; run `lsh review inspect-candidate --help` for the closed command forms`
is written `<forms>`:

1. Parse / help: help returns `nil` with no payload.
2. Purpose not `targeted-validation`:
   - not `reviewing-lens` →
     `review inspect-candidate purpose must be reviewing-lens or targeted-validation`;
   - `--request-hash` provided →
     `review inspect-candidate request hash is valid only for targeted validation`;
   - a positional, or a blank repository context, revision, lineage, target
     or lens, or a negative order →
     `review inspect-candidate requires the exact provider-issued repository context, revision, lineage, target, lens, and order<forms>`.
3. Operation:
   - `name-status`, `numstat`: path index or side provided →
     `global candidate inspection does not accept a path index or side<forms>`;
   - `stat`, `patch`: path index not provided, negative, or side provided →
     `path candidate inspection requires only a non-negative --path-index<forms>`;
   - `object`: path index not provided or negative, or side not provided or
     not `base`/`candidate` →
     `object candidate inspection requires --path-index and --side base|candidate<forms>`;
   - anything else (empty included) →
     `unknown candidate inspection operation "<op>"<forms>`.
4. Purpose `targeted-validation`:
   - a positional or a blank repository context, revision, lineage, target or
     request hash →
     `review inspect-candidate targeted validation requires the exact provider-issued repository context, revision, lineage, target, and request hash<forms>`;
   - `--lens` or `--order` provided →
     `review inspect-candidate targeted validation does not accept --lens or --order`;
   - `resolveCorrected(ctx, cwd, repositoryContext, {LineageID, TargetIdentity, Revision}, requestHash)`
     yields the builder and snapshot. On error: a
     `*reviewtransaction.CorrectedCandidateInspectionRepositoryContextError`
     in the chain is first converted by
     `reviewRepositoryContextResolutionFailure`; then the deadline mapping
     below applies.
5. Purpose `reviewing-lens`:
   - `resolve(ctx, cwd, repositoryContext, {LineageID, TargetIdentity, Revision})`
     gives the root; error → deadline mapping;
   - `discover(ctx, root, lineage, false)`; an error that is (or wraps)
     context cancellation or deadline → deadline mapping; any other error →
     `reviewPreflightError(&reviewInspectCandidateAuthorityError{cause})`,
     whose message is
     ``repository_context_authority_unavailable: provider-issued review repository context operation failed; refresh the exact native next_transition before retrying `lsh review inspect-candidate` ``
     and which unwraps to the cause;
   - the record's state must be `reviewing`, its initial snapshot identity
     must equal `--target`, its capture-phase revision must equal
     `--expected-revision`, `--order` must be below the number of selected
     lenses and the lens at that order must equal `--lens`; otherwise
     ``candidate inspection binding does not match the current reviewing authority; refresh the exact native next_transition before retrying `lsh review inspect-candidate` ``;
   - builder `SnapshotBuilder{Repo: root}`, snapshot = the initial snapshot.
6. `inspect(builder, ctx, snapshot, operation, pathIndex, side)` (path index
   `-1` and side `""` when not given); error →
   `reviewPreflightError(fmt.Errorf("inspect frozen candidate: %w", err))`,
   then the deadline mapping.
7. A context that has expired by now → deadline mapping of `ctx.Err()`.

Deadline mapping (`reviewInspectCandidateError`): an error that is (or wraps)
`context.DeadlineExceeded` becomes
`reviewPreflightError("review inspect-candidate operation deadline exceeded: context deadline exceeded")`
wrapping `context.DeadlineExceeded`; one that is (or wraps)
`context.Canceled` becomes
`review inspect-candidate operation canceled: context canceled` likewise;
anything else is returned unchanged.

### 2.7 `lsh review store-reset`

Details text:
`Remove this clone's accumulated review lineage state so reviews start from nothing. Previews by default and reports what it would remove per category; --confirm applies it. Removal is irreversible: nothing is copied aside. The receipt-driven-development kill switch, legacy attempt state, defect reports, the adapter-written reviews/ graph store, and any path this command does not recognize are preserved and reported. Reviews that have not reached a terminal state are refused unless --include-in-flight is given.`

| Flag | Default | Description |
|---|---|---|
| `--cwd` | `.` | `repository path` |
| `--confirm` | `false` | `apply the removal instead of previewing it` |
| `--include-in-flight` | `false` | `also remove reviews that have not reached a terminal state` |
| `--include-adapter-reviews` | `false` | `also remove the adapter-written reviews/ graph store, which this command's maintenance lease and in-flight refusal do not cover` |
| `--json` | `false` | `emit the machine-readable review store reset report` |

1. Parse / help. Positional → `unexpected review store-reset argument "<first>"`.
2. One request `{IncludeInFlight, IncludeAdapterReviews}`; with `--confirm`
   `ResetReviewStore(ctx, cwd, request)`, else `SurveyReviewStore(ctx, cwd, request)`
   (both take the `--cwd` value; the kill switch is not consulted).
3. *attempted* = `--confirm` and the error is not a
   `*reviewtransaction.StoreResetInFlightError`.
4. The report is printed whenever its `Schema` is non-empty, **also on
   failure and before the error is returned**. A print failure is returned
   only when the operation itself succeeded; otherwise the operation error
   wins.
5. `--json`: `json.MarshalIndent` (two spaces) of
   `{"schema":"lsh.review-store-reset-result/v1","operation":"review/store-reset","report":<StoreResetReport>}`
   plus a newline. Text otherwise (2.7.1).

Note: `--confirm` takes the store's maintenance lease, so even on an empty
store the report lists `REVIEW-MAINTENANCE.lock` as preserved afterwards
(that is `reviewtransaction` behavior, pinned by the contract test).

#### 2.7.1 Text report

Built as one string and written once:

```text
review store: <StoreRoot>

would remove:                         ← "removed:" when attempted
  <name, left-aligned in 34> <files, right-aligned in 6> file(s)  <size, right-aligned in 10><status>

preserved:
  <name, 34> <size, 10>  <reason>

left in place, not recognized by this command:
  <name, 34> <size, 10>

<Settled> settled review(s)[, <n> still open: <lineages>]
<closing lines>
```

- The removal block lists only `Removable` entries with `Present`. When none
  is present the block is replaced by
  `nothing to remove: this clone holds no review lineage state.`
- `<status>`: `  SKIPPED: <Skipped>` when the entry has a skip reason; else
  `  SKIPPED` when attempted and the entry was not removed; else empty.
- The preserved block lists only present `Preserved` entries and is omitted
  when none is present. The unrecognized block lists every `Unrecognized`
  entry (present or not) and is omitted when the list is empty. Each block is
  preceded by an empty line.
- The settled line is preceded by an empty line. With in-flight lineages it
  continues `, <n> still open: ` (`removed while still open` when attempted)
  and the lineages, each `<id> (<state>)` or `<id> (unreadable)` when
  unreadable, sorted as strings, joined by `, `.
- Closing lines:
  - attempted: `freed <size of RemovedBytes> across <RemovedFiles> file(s).`;
    then `staging directory <Residue> still exists; the bytes it holds are not reclaimed.`
    when a residue is reported; then, when unrestored admin directories are
    reported: `this reset was incomplete, and it did not leave everything it skipped untouched.`,
    `these worktree administrative directories were moved aside for a SKIPPED category and could not be put back:`,
    per directory `  <Original>` and `    now at <Staged>`, and
    `move each one back to its original path before using those candidate views again.`;
    otherwise, when `Complete` is false,
    `this reset was incomplete; nothing above marked SKIPPED was removed.`;
  - not attempted but `--confirm` (a refused confirm): `nothing was removed.`;
  - preview with at least one present removable entry:
    `nothing was removed. Re-run with --confirm to apply this. Removal is irreversible: nothing is copied aside.`;
  - otherwise nothing.
- Every line ends with a newline.
- Sizes: below 1024 → `<n> B`; else divide by 1024 up to three more times
  while the value is at least 1024, and print one decimal with `KB`, `MB`,
  `GB` or `TB` (`1023` → `1023 B`, `1024` → `1.0 KB`, `1048575` →
  `1024.0 KB`, `2^50` → `1024.0 TB`).

### 2.8 `lsh review repair`

Details text (exact; the `<…>` values below are substituted from constants):

```text
Assess the review authority inventory and execute only an admitted leaf authority disposition plan. Preflight is read-only and never supplies maintainer authorization. For content-mismatched leaves or historical entries, repeat preflight with one exact selector when offered.

To release an isolated canonical rejected-validator terminal:
1. Run lsh review repair --preflight --contract lsh.review-integration/v2 --cwd <repo>.
2. Repeat with --successor-lineage <successor_lineage_id> and --successor-revision <successor_expected_revision> from the selected successor-only disposition_selectors entry. Copy the three values from disposition_provider_inputs, not assessment.authorization_schema (legacy classified repair). If repository_binding is absent, this recipe does not apply.
3. If you authorize release, re-run the same exact selection without --preflight. Pass --plan-digest and --inventory-revision from those inputs, plus --actor, --reason, and the binding as a single --authorization argument. Use the same single-line actor and reason in the binding, with surrounding whitespace trimmed.

--authorization is exactly eight LF-separated lines with no trailing newline:

lsh.review-disposition-authorization/v1
schema=lsh.review-authority-disposition-plan/v1
repository=<repository_binding>
class=rejected_targeted_validator_terminal
plan_digest=<plan_digest>
inventory_revision=<authority_inventory_revision>
actor=<actor>
reason=<reason>

This releases active authority without approving the candidate, changing the rejected verdict, restoring the consumed correction, or starting another review. It does not authorize delivery.
```

(`lsh.review-integration/v2` = `ReviewIntegrationContractV2`; the first,
second and fourth binding lines are `AuthorityDispositionAuthorizationSchema`,
`AuthorityDispositionPlanSchema` and `RejectedValidatorDispositionClass`.)

| Flag | Default | Description |
|---|---|---|
| `--cwd` | `.` | `repository path` |
| `--contract` | `lsh.review-integration/v2` | `review integration contract` |
| `--preflight` | `false` | `perform deterministic read-only classification without authority mutation` |
| `--lineage` | | `optional preflight selector or exact provider-owned lineage` |
| `--actor` | | `maintainer actor; never emitted in public output` |
| `--reason` | | `maintainer reason; never emitted in public output` |
| `--plan-digest` | | `exact provider-owned leaf authority disposition plan digest` |
| `--inventory-revision` | | `exact provider-owned authority inventory revision the plan is bound to` |
| `--authorization` | | `exact maintainer authorization binding for an eligible leaf authority disposition plan; never emitted in public output` |
| `--predecessor-lineage` | | `exact predecessor lineage for a selected content-mismatched edge` |
| `--predecessor-revision` | | `exact predecessor revision for a selected content-mismatched edge` |
| `--successor-lineage` | | `exact successor or standalone authority lineage from a preflight selector` |
| `--successor-revision` | | `exact authority revision from the selected preflight entry` |

Entry point `runReviewRepair(ctx, args, stdout)` (dispatched from
`runReviewCommandContext` with the facade's context). In order; "preflight
refusal" = `reviewPreflightError(errors.New(msg))`; `<pf>` =
``run `lsh review repair --preflight` ``:

1. Parse / help. A positional →
   preflight refusal `review repair received an unexpected positional argument`.
2. `validateReviewIntegrationContract(contract)` failure → preflight-wrapped
   (`unsupported review integration contract "<c>"; retry with lsh review capabilities --contract lsh.review-integration/v2`).
3. A non-empty `--lineage` that is not a valid lineage (non-empty, at most
   128 bytes, only `a-z`, `0-9`, single `-`, not starting or ending with `-`)
   → `review repair lineage is invalid`. The lineage flag has **no other
   effect** (pinned as-is).
4. Selector: present when any of the four selector flags is non-empty (as
   given, untrimmed).
   - With `--predecessor-lineage` or `--predecessor-revision` non-empty, all
     four must be non-blank after trimming, else
     `review repair exact selector requires --predecessor-lineage --predecessor-revision --successor-lineage --successor-revision; <pf> to obtain one`.
   - Otherwise (historical selector) both successor flags must be non-blank,
     else
     `review repair historical selector requires --successor-lineage --successor-revision; <pf> to obtain one`.
   - The selector list is empty, or holds one
     `AuthorityDispositionSelector{PredecessorLineageID, PredecessorExpectedRevision, SuccessorLineageID, SuccessorExpectedRevision}`
     with the untrimmed values.
5. Root: `SnapshotBuilder{Repo: cwd}.ResolveRepositoryRoot` → on error
   `*reviewRepairOperationError{message: "review repair could not resolve repository authority", cause}`
   whose text is `review repair could not resolve repository authority: <cause>`.
6. Without `--preflight`: `authorizeReviewAuthorityMutation(ctx, root)` (kill
   switch, then the asset gate of 3.4); its error is returned unchanged.
   Preflight is never gated.
7. `AssessAuthorityRepairAtRepositoryRoot(ctx, root)` → on error
   `review repair assessment failed safely: <cause>` (same error type).
8. Preflight:
   - any of actor, reason, plan digest, inventory revision or authorization
     non-empty → `review repair --preflight does not accept execution inputs`
     (checked only now, after the root and the assessment);
   - result = `newReviewRepairPreflightResult(assessment)` (4.1);
   - `DeriveAuthorityDispositionPlanAtRepo(ctx, root, "", "", selectors…)`:
     - success and `AdmitAuthorityDispositionClosure(plan) == nil` →
       `disposition_provider_inputs = {plan_digest, authority_inventory_revision}`
       from the plan; additionally `repository_binding` = the plan's
       repository binding when a selector was given, the assessment status is
       `unsupported` and the plan's anomaly class is
       `rejected_targeted_validator_terminal`. The seed fields are never set
       here;
     - success but not admitted → nothing added;
     - failure with a selector → `reviewPreflightError(<that error>)`;
     - failure without a selector → `ListAuthorityDispositionSelectorsAtRepo`;
       when it succeeds with more than one selector they become
       `disposition_selectors`; with exactly one, it is published only when
       deriving a plan for that one selector succeeds with the
       rejected-validator class; otherwise nothing;
   - `result.Validate()` failure → `validate review repair preflight: %w`;
   - prints the result with `encodeReviewJSON`.
9. Execution with any of plan digest, inventory revision or authorization
   non-empty: all of plan digest, inventory revision, actor, reason and
   authorization must be non-blank, else
   `review repair leaf authority disposition execution requires --plan-digest --inventory-revision --actor --reason --authorization; <pf> first to obtain --plan-digest and --inventory-revision`.
   Then `RepairAuthorityDisposition(ctx, root, planDigest, inventoryRevision, actor, reason, authorization, selectors…)`:
   - error with a record whose lineage id is empty (nothing mutated) →
     `reviewPreflightError(<that error>)`, message unchanged;
   - error after something was committed →
     `review repair leaf authority disposition execution did not complete: <cause>`
     (`*reviewRepairOperationError`);
   - success → `newReviewRepairDispositionExecutionResult` (below); its
     error → `review repair leaf authority disposition execution produced an invalid audit record: <cause>`;
     `Validate()` error →
     `validate review repair leaf authority disposition execution: %w`; else
     the result is printed.
10. Execution without those inputs: with a selector →
    `review repair exact selector requires --plan-digest --inventory-revision --actor --reason --authorization; <pf> with the selector first`;
    otherwise
    `review repair executes only a leaf authority disposition plan; <pf> and re-run with the --plan-digest and --inventory-revision it returns`.
    Both are preflight refusals and are reached after the kill switch, the
    asset gate and the assessment.

Execution result: `ReviewRepairResult{schema, contract, operation "review.repair", mode "execute", assessment, required_inputs: [], disposition_execution}`
where `disposition_execution` = `{schema: proof.Schema, status: record.Status, lineage_id, plan_digest, authority_inventory_revision, anomaly_class, authorization_sha256}`
from the record's `AuthorityDisposition` proof. It never carries source or
quarantine paths, actor or reason. The constructor refuses a record whose
status is not `committed`, whose proof is nil, or whose lineage id is blank:
`review repair leaf authority disposition audit record is invalid`.

Output schema: `contracts/review-integration/v2/schemas/repair.schema.json`
(schema id `ReviewIntegrationRepairSchemaIDV2`). Field order of
`ReviewRepairResult`: `schema`, `contract`, `operation`, `mode`, `assessment`,
`continuation` (omitempty), `provider_inputs` (omitempty), `required_inputs`
(always present, `[]` in every result this command builds),
`disposition_provider_inputs` (omitempty), `disposition_selectors`
(omitempty), `disposition_execution` (omitempty). `provider_inputs`
(`ReviewRepairProviderInputs`: `class`, `lineage_id`, `expected_revision`,
`cause`, `disposition`, `repository_binding`, `authorization_schema`) is
never populated by this command. `ReviewRepairDispositionProviderInputs`
order: `plan_digest`, `authority_inventory_revision`, `seed_lineage_id`
(omitempty), `seed_expected_revision` (omitempty), `repository_binding`
(omitempty); the seed fields are filled only by the STATUS route in
`review_facade.go`.

Example (empty repository, `--preflight`):

```json
{
  "schema": "lsh.review-integration.repair/v2",
  "contract": "lsh.review-integration/v2",
  "operation": "review.repair",
  "mode": "preflight",
  "assessment": {
    "schema": "lsh.review-authority-repair-assessment/v1",
    "status": "unsupported",
    "counts": {"lineages": 0, "compact_lineages": 0, "legacy_lineages": 0, "events": 0, "bytes": 0, "eligible_candidates": 0, "unsupported_lineages": 0, "conflicts": 0},
    "supported_operations": ["review/complete-fix", "review/validate-fix"],
    "authorization_schema": "lsh.review-repair-authorization/v1"
  },
  "required_inputs": []
}
```

(the assessment object belongs to `reviewtransaction`; shown compact.)

### 2.9 `lsh review schema <name>`

No flag set. Exactly one argument is required; otherwise
`review schema requires exactly one of: <names>`. `--help` or `-h` as that
one argument prints

```text
Usage: lsh review schema <name>

Emit one input schema, with a working example where the schema carries one.

Accepted names: <names>
```

(plus newline) and returns the write error. An unknown name →
`unknown review schema "<name>"; accepted names are: <names>`.

`<names>` is the sorted list of served names joined by `, `, today
`capture-result-dry-run, intended-untracked-selection, refuter, reviewer, validator`.
It is derived from the served set, so the two cannot drift.

| Name | Document served |
|---|---|
| `reviewer` | `reviewtransaction.ReviewerResultSchema` |
| `capture-result-dry-run` | a JSON document equal (as a value) to `contracts/review-integration/v2/schemas/capture-result-dry-run.schema.json` |
| `intended-untracked-selection` (`reviewIntendedUntrackedSelectionSchemaName`) | `reviewschemas.IntendedUntrackedSelection()` (the published file) |
| `refuter` | `reviewerprovider.RefuterResultSchema` |
| `validator` | `reviewerprovider.TargetedValidatorResultSchema` |

The document is decoded into a generic value and re-encoded with
`encodeReviewJSON`, so the output has **object keys sorted**, two-space
indentation, `<`, `>`, `&` escaped, numbers re-rendered, and a trailing
newline. A decode error is returned as is.

## 3. Rules

### 3.1 `encodeReviewJSON(stdout, value)`

1. `json.Marshal(value)` (an error is returned and nothing is written; Go's
   default HTML escaping applies: `<` `>` `&` become `<` `>`
   `&`).
2. Indent with prefix `""` and two spaces (byte-identical to an encoder with
   `SetIndent("", "  ")`).
3. Compact changed-path manifests: every occurrence of the exact text
   `"changed_path_manifest": [` that starts a line (only spaces between it
   and the preceding newline, which proves it is an object key and not text
   inside a string) and opens a balanced JSON array is rewritten so that each
   element is on one line, compacted (`json.Compact`, no spaces), indented by
   the key's indent plus two spaces, elements separated by `,` + newline, and
   the closing `]` on its own line at the key's indent. An empty array stays
   `[]`. An array that cannot be balanced or decoded is copied unchanged.
   Other keys, including other `*_manifest` arrays, keep the per-field
   layout. The result decodes to the same value.
4. Append one newline and write once; the write error is returned.

Example:

```text
{
  "changed_path_manifest": [
    {"lines":[1,2],"path":"a]b.go","status":"M"},
    {"path":"c.go","status":"A"}
  ],
  "nested": {
    "changed_path_manifest": []
  }
}
```

`reviewJSONArrayEnd(text, open)` (4.1) returns the index of the `]` that
closes the array opening at `open`, honoring strings and escapes and nesting
of `[`/`{`; it returns `-1` when `open` is out of range or not `[`, when the
input ends first, or when the bracket that brings the depth back to zero is
`}`.

### 3.2 Gate denial message (`ReviewGateDeniedError.Error`)

`<m>` = `review lifecycle gate denied: <Result>`. Rules in order, first match
wins; "trimmed" = surrounding blanks removed:

1. `Result == escalated` → `<m>: <statement>; this lineage is terminal, so change the candidate and review the fix as a successor…`:
   - `<statement>` = trimmed `Reason`, or `this authority is terminally escalated` when blank;
   - with trimmed `Context.LineageID` and `Context.StoreRevision` both
     non-empty: `<m>: <statement>; this lineage is terminal, so change the candidate and review the fix as a successor: lsh review recover --predecessor-lineage <lineage> --expected-predecessor-revision <revision> --successor-lineage <new-lineage-name> --disposition escalated`;
   - otherwise: `<m>: <statement>; this lineage is terminal, so change the candidate and review the fix as a successor, reading the predecessor lineage and revision from lsh review status: lsh review recover --predecessor-lineage <lineage-id> --expected-predecessor-revision <store-revision> --successor-lineage <new-lineage-name> --disposition escalated`
     (the `<…>` here are literal).
2. `Result == scope-changed` with `Context.ScopeChange` non-nil and a
   non-empty `RecoveryOperation`:
   - `<op>` = `reviewRunnableCommand(RecoveryOperation)`;
   - when `DifferingPathCount > 0`, `<m>` becomes
     `<m>: <n> path(s) in this candidate that no terminal receipt covers`
     (`path` when 1, `paths` otherwise);
   - when `RecoveryScope == "committed-base-diff"` and `RecoveryBaseRef` is
     non-empty, `<op>` gains ` --base-ref <ref> --committed-only`;
   - demanded inputs = `RecoveryRequiredInputs` minus `RecoveryDerivedInputs`
     (order kept; all required inputs when nothing is derived);
   - `<m>: recover via <op> (requires: <inputs joined by ", ">)`, or
     `<m>: recover via <op>` when nothing is demanded.
3. `Context.Denial` non-nil with stage `receipt-discovery` and code
   `receipt_missing` or `receipt_unrelated` →
   `<m>: no terminal review receipt governs this candidate; review it with lsh review start`.
4. `Result == allow` → `<m>` alone.
5. `Context.BaseMismatch` non-nil and a non-blank reason →
   `<m>: <trimmed reason>: the reviewed base is <Expected>, but this target was derived from <Actual>`.
6. Non-blank reason → `<m>: <trimmed reason>`.
7. Otherwise `<m>: requires explicit maintainer action`.

`Unwrap()` returns `Cause`. The message never contains a dotted operation
identifier: every command passes through `reviewRunnableCommand`.

`reviewRunnableCommand(op)`: trim; when the result starts with `review.`,
return `lsh review ` + the rest with every `_` replaced by `-`; otherwise
return the trimmed text unchanged (`sync` stays `sync`).

`reviewGateAction(result)`: `allow` → `continue`; `escalated` →
`review.status`; `scope-changed` and anything else →
`explicit-maintainer-action`.

### 3.3 Validation of a repair result (`ReviewRepairResult.Validate`)

Checked in order:

1. schema `lsh.review-integration.repair/v2`, contract
   `lsh.review-integration/v2`, operation `review.repair` → else
   `review repair result identity is invalid`.
2. `Assessment.Validate()` → `review repair assessment: %w`.
3. The continuation must be exactly the truncated continuation when the mode
   is preflight and the assessment status is `truncated`, and empty in every
   other case → else
   `review repair result continuation does not match its assessment status`.
4. Mode `preflight`:
   - an execution block → `review repair preflight contains execution output`;
   - disposition provider inputs whose plan digest or inventory revision is
     not a `sha256:` + 64 hex value →
     `review repair preflight disposition provider inputs are incomplete`;
     a non-empty `repository_binding` is allowed only with status
     `unsupported`, a lowercase valid `sha256:` value and no seed fields →
     else `review repair preflight disposition repository binding is invalid`;
   - disposition selectors (when any) require status `unsupported`, no
     provider inputs, no disposition provider inputs and no required inputs;
     each selector is either historical (both predecessor fields empty; the
     successor lineage valid and its revision a lowercase `sha256:` value) or
     an edge (distinct valid lineages, both revisions lowercase `sha256:`
     values); selectors must be strictly increasing by (predecessor lineage,
     successor lineage); one lineage may not appear with two different
     revisions → any violation:
     `review repair preflight disposition selectors are invalid`;
   - provider inputs or required inputs present →
     `stopped review repair preflight contains executable inputs`.
5. Mode `execute`: provider inputs, required inputs, disposition provider
   inputs or selectors present → `review repair execution shape is invalid`;
   no execution block → same message; an execution block whose schema is not
   `lsh.review-authority-disposition-proof/v1`, status not `committed`, blank
   lineage or anomaly class, or a plan digest, inventory revision or
   authorization hash that is not a `sha256:` + 64 hex value →
   `review repair disposition execution output is invalid`.
6. Any other mode → `review repair mode is invalid`.

"`sha256:` + 64 hex" is R9's `validReviewCapabilitySHA256` (accepts upper
case); "valid lineage" is `validReviewIntegrationLineage` (2.8 step 3).

### 3.4 Managed-asset digest gate (security check)

Purpose: refuse authority-mutating review work when the managed assets
installed on this machine were written from a different set of embedded
assets than the running binary carries.

- **Expected digest** — `managedAssetDigest()` = `assets.ManagedDigest()`:
  SHA-256 over every embedded file of `internal/assets`, paths sorted in byte
  order, feeding for each file its path bytes, one NUL byte, its content, one
  NUL byte; rendered `sha256:` + 64 lowercase hex
  (`docs/specs/go/assets.md` §3.3). It is the content of the embedded assets
  only, never build metadata. An error is wrapped
  `derive managed asset digest: %w`.
- **Recorded digest** — the `managed_asset_digest` member of
  `state.json` read by `state.Read(home)` (`<home>/.lsh/state.json`, or
  `$LSH_HOME/state.json` when `LSH_HOME` is an absolute path), where `home`
  comes from the package variable `osUserHomeDir`. Install and sync record it
  (`run.go`, through `deriveManagedAssetWriter = managedAssetDigest`).
- **Diagnosis** (`checkManagedReviewerAssets()` → `managedAssetProvenance`):
  not diagnosed (nothing to refuse) when the home directory cannot be
  resolved, `state.json` is missing, unreadable or not valid JSON, or the
  recorded digest is empty. Otherwise diagnosed with the recorded digest and
  the expected digest (empty when it could not be derived).
- **Stale** iff diagnosed and (expected digest empty or recorded ≠ expected,
  compared byte for byte — a different letter case is stale).
- **Refusal** (`authorizeManagedReviewerAssets()`): when stale, returns
  `reviewPreflightRefusalWithContinuation(reviewPreflightManagedAssetsReason, provenance.refusal(), managedAssetsContinuation("", [recorded digest]))`:
  - message
    ``managed reviewer assets are outdated; run `lsh sync` (recorded digest <recorded>, this binary embeds <expected>)``
    with `unknown` for an empty recorded digest and
    `an underivable digest` for an empty expected digest;
  - classification code `managed_assets_outdated`;
  - continuation: operation `sync`, command `<executable> sync` (no
    `--agent`; the executable token is resolved by
    `managedAssetsContinuationExecutable` in `review_operation_contract.go`),
    stale assets `[<recorded digest>]` (empty when the recorded digest is
    unknown).
  Otherwise `nil`. The gate reads only; it never writes state or authority.
- **Where it applies**: `authorizeReviewAuthorityMutation` (unit R5,
  `review_kill_switch.go`) calls it after the kill switch for every mutating
  verb (reclaim, reopen-results, repair execution, capture verbs, …) and
  `resolveReviewOperationRoot` calls it for abandon; START (`review_mode.go`)
  and the STATUS stop transition (`review_next_transition.go`) use
  `checkManagedReviewerAssets` with `stale`, `staleAssetIdentities` and
  `refusal` directly. Inspect-authority, inspect-candidate, store-reset,
  schema and repair preflight are not gated.

`staleAssetIdentities()` is `[installed digest]` when stale and the installed
digest is known, else `nil`.

`withPlainReviewContinuation(err)`: when `err`'s chain holds a
`*reviewIntegrationPreflightError` with a continuation whose command is
non-empty, returns `fmt.Errorf("%w; continue with: <command>", err)` (still
unwrappable to the typed refusal); otherwise returns `err` itself.

### 3.5 Files, locks, environment

| Path | Access |
|---|---|
| `<home>/.lsh/state.json` or `$LSH_HOME/state.json` | read by the asset gate |
| `<git common dir>/lsh/…` (review store) | through `reviewtransaction` only: abandon, reclaim, reopen and repair execution write; store-reset `--confirm` removes and takes the `REVIEW-MAINTENANCE.lock` lease; preflights, inspections and previews read |

No lock is taken by this unit directly (abandon's non-waiting v2 store lock
and store-reset's lease belong to `reviewtransaction`). Environment: `HOME`
(through `osUserHomeDir`), `LSH_HOME` (through `state`), `PATH` (`git`,
inside `reviewtransaction`).

## 4. Seam

Built mechanically with a `go/types` scan of every package and test package
of the module: an identifier counts when its definition is in a unit file and
a use is outside the unit (4.1), or the reverse (4.2). 100 entries in 4.1
(types, functions, methods, struct fields, constants, variables), 24 in 4.2.

### 4.1 Identifiers the unit defines and others use

Shared helpers (exact contracts; used by about twenty other files):

```go
// review.go
func newReviewFlagSet(name string, stdout io.Writer, details string) *flag.FlagSet
//   flag.NewFlagSet(name, flag.ContinueOnError), output = stdout, Usage = the layout of 2.1.
func parseReviewFlags(flags *flag.FlagSet, args []string) error
//   nil on success or help; reviewPreflightError(flag error) on a parse error;
//   reviewPreflightError(errors.New(hint)) for the detached boolean value (2.1).
func reviewHelpRequested(args []string) bool
//   true when any argument is exactly "-h" or "--help".
func encodeReviewJSON(stdout io.Writer, value any) error   // 3.1
func reviewJSONArrayEnd(indented []byte, open int) int     // 3.1 (tests)
func reviewRunnableCommand(operation string) string        // 3.2 (review_facade.go)
func reviewGateAction(result reviewtransaction.GateResult) string // 3.2 (review_operation_contract.go, tests)
const reviewManifestArrayKey = `"changed_path_manifest": [`        // tests
const reviewDeliveryPolicyAction = "repository-policy"             // review_facade.go, tests
const ReviewValidateSchema = "lsh.review-gate-result/v1"           // review_facade.go, review_operation_contract.go

// review_asset_provenance.go
func managedAssetDigest() (string, error)          // run.go (deriveManagedAssetWriter), tests
func checkManagedReviewerAssets() managedAssetProvenance // review_mode.go, review_next_transition.go
func authorizeManagedReviewerAssets() error        // review_kill_switch.go, tests
func withPlainReviewContinuation(err error) error  // tests (and abandon)
type managedAssetProvenance struct {
	installedDigest string
	expectedDigest  string
	diagnosed       bool
}
func (p managedAssetProvenance) stale() bool
func (p managedAssetProvenance) staleAssetIdentities() []string
func (p managedAssetProvenance) refusal() error
const managedAssetProvenanceRefusal = "managed reviewer assets are outdated; run `lsh sync`" // tests
```

The three `managedAssetProvenance` fields are read by tests in this package;
keep the names and types.

Gate types:

```go
type ReviewGateDeniedError struct {
	Result  reviewtransaction.GateResult
	Reason  string
	Context reviewtransaction.GateContext
	Cause   error
}
func (err ReviewGateDeniedError) Error() string // 3.2; value receiver
func (err ReviewGateDeniedError) Unwrap() error // Cause; value receiver

type ReviewValidateResult struct {
	Schema   string                              `json:"schema"`
	Result   reviewtransaction.GateResult        `json:"result"`
	Allowed  bool                                `json:"allowed"`
	Action   string                              `json:"action"`
	Reason   string                              `json:"reason"`
	Context  reviewtransaction.GateContext       `json:"context"`
	Delivery reviewtransaction.RDDDelivery       `json:"delivery,omitempty"`
	Relation reviewtransaction.CandidateRelation `json:"relation,omitempty"`
	Next     *reviewtransaction.GateNextStep     `json:"next,omitempty"`
}
```

`ReviewValidateResult` is built by `review_facade.go` and
`review_operation_contract.go` (published as
`contracts/review-integration/v2/schemas/gate-result.schema.json`); this unit
only defines it. `ReviewGateDeniedError` is built and type-asserted (by value)
in `review_operation_contract.go` and tests.

Verb entry points and their types:

```go
func RunReviewAbandon(args []string, stdout io.Writer) error           // review_facade.go, tests
type ReviewAbandonResult struct {
	Operation string                                   `json:"operation"`
	Record    reviewtransaction.CompactReclaimRecord   `json:"record"`
	Cascaded  []reviewtransaction.CompactReclaimRecord `json:"cascaded,omitempty"`
}
func RunReviewReclaim(args []string, stdout io.Writer) error           // review_facade.go
type ReviewReclaimResult struct {
	Operation string                                 `json:"operation"`
	Record    reviewtransaction.CompactReclaimRecord `json:"record"`
}
func RunReviewReopenResults(args []string, stdout io.Writer) error     // review_facade.go
const ReviewResultReopenSchema = "lsh.review-result-reopen-result/v1"
type ReviewResultReopenResult struct {
	Schema    string                                       `json:"schema"`
	Operation string                                       `json:"operation"`
	Prepared  bool                                         `json:"prepared"`
	Plan      *reviewtransaction.CompactResultReopenPlan   `json:"plan,omitempty"`
	Record    *reviewtransaction.CompactResultReopenRecord `json:"record,omitempty"`
}
func RunReviewInspectAuthority(args []string, stdout io.Writer) error  // review_facade.go, tests
func runReviewInspectAuthority(ctx context.Context, args []string, stdout io.Writer) error // tests
var inspectCompactRecoveryEdges = reviewtransaction.InspectCompactRecoveryEdges
//   func(context.Context, string) (reviewtransaction.CompactRecoveryInspectionReport, error); REASSIGNED BY TESTS
const ReviewInspectAuthoritySchema = "lsh.review-authority-inspection/v1"
type ReviewInspectAuthorityResult struct {
	Schema           string                                             `json:"schema"`
	Operation        string                                             `json:"operation"`
	RepositoryRoot   string                                             `json:"repository_root"`
	Complete         bool                                               `json:"complete"`
	Valid            bool                                               `json:"valid"`
	Totals           reviewtransaction.CompactRecoveryInspectionTotals  `json:"totals"`
	Edges            []reviewtransaction.CompactRecoveryEdgeInspection  `json:"edges"`
	EntryDiagnostics []reviewtransaction.CompactRecoveryEntryDiagnostic `json:"entry_diagnostics"`
	SanctionedExits  []reviewtransaction.CompactRecoverySanctionedExit  `json:"sanctioned_exits"`
}
func RunReviewInspectCandidate(args []string, stdout io.Writer) error  // review_facade.go, tests
func runReviewInspectCandidate(args []string, help io.Writer, deps reviewInspectCandidateDeps) ([]byte, error) // tests
func reviewInspectCandidateDependencies() reviewInspectCandidateDeps  // tests
type reviewInspectCandidateDeps struct {
	timeout          time.Duration
	operationContext func(context.Context, time.Duration) (context.Context, context.CancelFunc)
	resolve          func(context.Context, string, string, reviewtransaction.ReviewRepositoryContextBinding) (string, error)
	resolveCorrected func(context.Context, string, string, reviewtransaction.ReviewRepositoryContextBinding, string) (reviewtransaction.SnapshotBuilder, reviewtransaction.Snapshot, error)
	discover         func(context.Context, string, string, bool) (reviewtransaction.CompactStore, reviewtransaction.CompactRecord, error)
	inspect          func(reviewtransaction.SnapshotBuilder, context.Context, reviewtransaction.Snapshot, string, int, string) ([]byte, error)
}
//   defaults: 25s, context.WithTimeout, resolveOpaqueReviewRepositoryRoot,
//   reviewtransaction.ResolveCorrectedCandidateInspectionBinding,
//   discoverCompactFacadeReview, reviewtransaction.SnapshotBuilder.InspectCandidate.
func RunReviewStoreReset(args []string, stdout io.Writer) error        // review_facade.go, tests
const ReviewStoreResetSchema = "lsh.review-store-reset-result/v1"
type ReviewStoreResetResult struct {
	Schema    string                             `json:"schema"`
	Operation string                             `json:"operation"`
	Report    reviewtransaction.StoreResetReport `json:"report"`
}
func renderReviewStoreReset(stdout io.Writer, report reviewtransaction.StoreResetReport, attempted, confirmed bool) error // 2.7.1; tests
func RunReviewSchema(args []string, stdout io.Writer) error            // review_facade.go, tests
```

Repair:

```go
func runReviewRepair(ctx context.Context, args []string, stdout io.Writer) error // review_facade.go, tests
const ReviewIntegrationRepairSchemaV2 = "lsh.review-integration.repair/v2"      // review_capabilities.go (R9), tests
const ReviewIntegrationRepairSchemaIDV2 = "https://lsh.dev/contracts/review-integration/v2/schemas/repair.schema.json" // tests
type ReviewRepairMode string
const (
	ReviewRepairModePreflight ReviewRepairMode = "preflight"
	ReviewRepairModeExecute   ReviewRepairMode = "execute"
)
type ReviewRepairProviderInputs struct { /* 2.8: Class, LineageID, ExpectedRevision, Cause, Disposition, RepositoryBinding, AuthorizationSchema */ }
type ReviewRepairDispositionProviderInputs struct {
	PlanDigest                 string `json:"plan_digest"`
	AuthorityInventoryRevision string `json:"authority_inventory_revision"`
	SeedLineageID              string `json:"seed_lineage_id,omitempty"`
	SeedExpectedRevision       string `json:"seed_expected_revision,omitempty"`
	RepositoryBinding          string `json:"repository_binding,omitempty"`
}
//   built by review_facade.go and review_next_transition.go; field types used by review_status_contract.go
type ReviewRepairDispositionExecution struct {
	Schema, Status, LineageID, PlanDigest, AuthorityInventoryRevision, AnomalyClass, AuthorizationSHA256 string
	// json: schema, status, lineage_id, plan_digest, authority_inventory_revision, anomaly_class, authorization_sha256
}
type ReviewRepairResult struct {
	Schema                    string                                           `json:"schema"`
	Contract                  string                                           `json:"contract"`
	Operation                 string                                           `json:"operation"`
	Mode                      ReviewRepairMode                                 `json:"mode"`
	Assessment                reviewtransaction.AuthorityRepairAssessment      `json:"assessment"`
	Continuation              string                                           `json:"continuation,omitempty"`
	ProviderInputs            *ReviewRepairProviderInputs                      `json:"provider_inputs,omitempty"`
	RequiredInputs            []string                                         `json:"required_inputs"`
	DispositionProviderInputs *ReviewRepairDispositionProviderInputs           `json:"disposition_provider_inputs,omitempty"`
	DispositionSelectors      []reviewtransaction.AuthorityDispositionSelector `json:"disposition_selectors,omitempty"`
	DispositionExecution      *ReviewRepairDispositionExecution                `json:"disposition_execution,omitempty"`
}
func (result ReviewRepairResult) Validate() error // 3.3; tests
func newReviewRepairPreflightResult(assessment reviewtransaction.AuthorityRepairAssessment) ReviewRepairResult
//   schema/contract/operation/mode preflight, the assessment, RequiredInputs = []string{} (non-nil),
//   Continuation = reviewRepairTruncatedContinuation when the status is "truncated"; tests
const reviewRepairTruncatedContinuation = "this authority store exceeds the bounded repair assessment, so nothing was classified here; classify every entry with `lsh review inspect-authority`" // tests
```

Fields used outside the unit (all keep name, type and JSON tag):
`ReviewAbandonResult.{Operation,Record}`, `ReviewReclaimResult.{Operation,Record}`,
`ReviewResultReopenResult.{Schema,Prepared,Plan,Record}`,
`ReviewInspectAuthorityResult.{Complete,Valid,Totals,Edges,EntryDiagnostics,SanctionedExits}`,
`ReviewStoreResetResult.{Operation,Report}`,
`ReviewRepairResult.{Assessment,Continuation,Mode,ProviderInputs,RequiredInputs,DispositionProviderInputs,DispositionSelectors,DispositionExecution}`,
`ReviewRepairDispositionProviderInputs.{PlanDigest,AuthorityInventoryRevision,SeedLineageID,SeedExpectedRevision}`,
`ReviewRepairDispositionExecution.{LineageID,Status,PlanDigest,AuthorityInventoryRevision,AnomalyClass}`,
`ReviewValidateResult.{Schema,Result,Allowed,Action,Reason,Context,Delivery}`,
`ReviewGateDeniedError.{Result,Reason,Context,Cause}`,
`reviewInspectCandidateDeps.{timeout,operationContext,resolve,discover,inspect}`
(and `resolveCorrected`, set by the default constructor).

Not used outside the unit (free to change, but must not collide with 4.2 or
4.4): `repeatedString`, `reviewBooleanFlagSpacedValueHint`,
`reviewEscalatedContinuation`, `reviewEscalatedSuccessorPlaceholder`,
`reviewDiscoveryDenialContinuation`, `reviewRecoveryDemandedInputs`,
`compactReviewChangedPathManifests`, `compactReviewManifestEntries`,
`indexReviewManifestArrayKey`, `reviewJSONLineStart`, `reviewJSONLineIndent`,
`reviewAbandonInputsRefusal`, `reviewInspectCandidateTimeout`,
`reviewInspectCandidateAuthorityError`, `reviewInspectCandidateError`,
`emitReviewStoreReset`, `reviewStoreResetPresent`,
`reviewStoreResetLineages`, `reviewStoreResetBytes`,
`errInvalidReviewRepairDispositionSelectors`, `reviewRepairOperationError`,
`newReviewRepairDispositionExecutionResult`, `repairExecutionInputPresent`,
`reviewReviewerSchema`, `reviewResultDryRunResponseSchema`,
`reviewInputSchemas`, `reviewSchemaNames`.

### 4.2 Identifiers the unit uses from the rest of `internal/cli`

Do not redefine these.

| Identifier | Defined in | Use |
|---|---|---|
| `ReviewIntegrationContractV2` | `review_capabilities.go` (R9) | contract default and identity |
| `validateReviewIntegrationContract` | `review_capabilities.go` (R9) | `func(string) error`; repair contract check |
| `validReviewCapabilitySHA256` | `review_capabilities.go` (R9) | `func(string) bool`; repair validation |
| `osUserHomeDir` | `run.go` | `var osUserHomeDir = os.UserHomeDir`; asset gate home |
| `reviewPreflightError` | `review_operation_contract.go` | `func(error) error`; typed "correct the request" refusal; `nil` stays `nil`; `Error()` = cause text |
| `reviewPreflightRefusalWithContinuation` | `review_operation_contract.go` | `func(reviewPreflightReason, error, *ReviewStopContinuation) error` |
| `reviewIntegrationPreflightError` | `review_operation_contract.go` | the typed refusal; fields `cause`, `reason *reviewPreflightReason`, `continuation *ReviewStopContinuation` |
| `ReviewStopContinuation` (fields `Command`, `Operation`, `Agent`, `StaleAssets`) | `review_operation_contract.go` | continuation |
| `reviewPreflightManagedAssetsReason` | `review_operation_contract.go` | classification `managed_assets_outdated` |
| `managedAssetsContinuation` | `review_operation_contract.go` | `func(agent string, staleAssets []string) *ReviewStopContinuation` |
| `validReviewIntegrationLineage` | `review_operation_contract.go` | `func(string) bool` |
| `reviewFlagWasProvided` | `review_operation_contract.go` | `func(*flag.FlagSet, string) bool` (flag set on the command line) |
| `resolveReviewOperationRoot` | `review_kill_switch.go` | `func(ctx, cwd string, op reviewtransaction.RDDOperation) (string, error)` |
| `resolveReviewMutationRoot` | `review_kill_switch.go` | `func(ctx, cwd string) (string, error)` |
| `authorizeReviewAuthorityMutation` | `review_kill_switch.go` | `func(ctx, repo string) error` |
| `resolveOpaqueReviewRepositoryRoot` | `review_incident.go` | default `resolve` of inspect-candidate |
| `reviewRepositoryContextResolutionFailure` | `review_incident.go` | `func(error) error` |
| `discoverCompactFacadeReview` | `review_facade.go` | default `discover` |
| `ReviewReceiptDiscoveryKind`, `ReviewReceiptMissing` (`receipt_missing`), `ReviewReceiptUnrelated` (`receipt_unrelated`) | `review_facade.go` | 3.2 rule 3 |
| `reviewTargetedValidationPurpose` | `review_next_transition.go` | `"targeted-validation"` |
| `reviewIntendedUntrackedSelectionSchemaName` | `review_intended_untracked.go` | `"intended-untracked-selection"` |

### 4.3 File names and build tags

No file of the unit has a build constraint or a platform suffix; keep it that
way and keep the file names: the refusal baseline keys entries by file
(4.5), `review_offer_absence_guard_test.go` requires `review.go` to exist,
and `review_named_continuation_test.go` reports by file.

### 4.4 Names declared by test files

Non-test code must not declare any of these (declared at package level by
the tests around this unit and R9): `abandonBindingFromInventory`,
`abandonCLIArgs`, `abandonCLIBinding`, `assembleReviewAuthorization`,
`assertNamesNoDottedOperation`, `assistantAgent`, `assistantText`,
`authorityDispositionAuthorization`, `breakForeignCompactSnapshotIdentity`,
`canceledInspectionContext`, `capabilityFixtureExecutable`, `captureInput`,
`cloneReviewJSONDocument`, `collectFlow`, `collectTransition`,
`containsInspectCLIString`, `containsString`, `corruptedDispositionStatus`,
`decodeReviewStopHookResult`, `dispositionForgedAuthorization`,
`dottedReviewOperation`, `dueAssessment`, `enableReviewStopHookRDD`,
`executeTransition`, `failingInspectionDeps`, `fakeReviewProvider`,
`findCapabilityForbiddenField`, `incompleteCompactResidueDir`,
`inspectAuthorityTestResult`, `inspectCLIAuthorityTree`, `inspectionCase`,
`inspectionContextError`, `managedAssetsTestContinuationCommand`,
`manifestEntryLineCost`, `newCandidateInspectionReview`,
`newInspectCLIState`, `newTargetedCandidateInspectionReview`,
`pristineInvalidatedCLIFixture`, `pristineReviewingCLIFixture`,
`recordManagedAssetDigest`, `rejectedValidatorPrintedPreflight`,
`removeInspectionArg`, `replaceInspectionArg`,
`requiredReviewTransitionArguments`, `requireManagedAssetProvenanceError`,
`requireManagedAssetProvenanceNoError`,
`retireCompactAuthorityForReviewRepairTest`,
`retiredReviewSnapshotIdentityForRepairTest`,
`reviewAbandonAuthorizationLines`, `reviewLookupValues`,
`reviewManifestLineBudget`, `reviewStartInputCapabilityFeatures`,
`reviewStartLensSelectionCapabilityFeature`,
`reviewStartOptionsPreflightCapabilityFeature`, `reviewStopHookFakeIdentity`,
`reviewStopHookStateFile`, `reviewStopHookTestPayload`,
`reviewStopHookTestSessionStartPayload`, `runJSON`, `runReview`,
`runReviewCommandNamedBy`, `runReviewStopHookSessionStartTest`,
`runStopWithTranscript`, `sameJSON`, `splitContinuationCommand`,
`stageIssue2995HistoricalCLIStore`, `stageReviewStopHookCandidate`,
`staleManagedReviewerAssets`, `staleReviewingAbandonArgs`,
`staleReviewingAbandonBinding`, `statusEnvelope`, `storeResetSeedLineage`,
`storeResetStoreRoot`, `stubReviewCapabilityIdentity`, `t0`,
`testRejectedValidatorDispositionCompiledCLI`, `tokenArgs`, `userPrompt`,
`validateReviewCapabilitiesSchema`, `writeInspectCLIRecoveryPair`,
`writeNonPristineDispositionRepairFixture`, `writeTranscript`, the
`review_test_helpers_test.go` helpers (`initReviewCLIRepo`,
`runReviewCLIGit`, `reviewModeHome`, …), every name starting with
`contractR8`, `contractR9`, `contractC1`…`contractC4`, and every `Test…`
name. The package has about 300 test files; `go vet ./internal/cli` reports
any other collision.

### 4.5 Source-scanning tests and baselines

- **`.deadcode-baseline.txt`** names no function of these files. The ratchet
  fails on any *new* function unreachable from `main`; several identifiers
  of 4.1 are used by tests but must stay reachable from production code too
  (`reviewJSONArrayEnd`, `renderReviewStoreReset`,
  `newReviewRepairPreflightResult`, `reviewInspectCandidateDependencies`,
  `runReviewInspectAuthority`, `runReviewInspectCandidate`,
  `withPlainReviewContinuation`, `ReviewRepairResult.Validate`, the
  provenance methods). Do not add test-only helpers to these files.
- **Refusal ratchet** (`TestEveryProductionRefusalNamesResolutionOrDeclaresByDesign`,
  rules as in `docs/specs/go/cli-c4.md` §4.5). Frozen entries for these files
  in `.refusal-ratchet-baseline.txt` — each must remain a literal message of
  an `errors.New`/`fmt.Errorf` site in that file, exactly:
  - `review_abandon.go`: `unexpected review abandon argument %q`;
  - `review_inspect_authority.go`: `unexpected review inspect-authority argument %q`;
  - `review_reclaim.go`: `review reclaim requires --lineage, --reason, and --actor`;
    `unexpected review reclaim argument %q`;
  - `review_reopen_results.go`:
    `review reopen-results --prepare derives maintainer authorization and does not accept --maintainer-authorization`;
    `review reopen-results requires --cwd, --lineage, --expected-revision, --target, --reason, and --actor`;
    `unexpected review reopen-results argument %q`;
  - `review_repair.go`: `review repair --preflight does not accept execution inputs`;
    `review repair execution shape is invalid`; `review repair lineage is invalid`;
    `review repair mode is invalid`; `review repair preflight contains execution output`;
    `review repair received an unexpected positional argument`;
    `review repair result identity is invalid`;
    `stopped review repair preflight contains executable inputs`;
  - `review_schema.go`: `review schema requires exactly one of: %s`;
    `unknown review schema %q; accepted names are: %s`.

  Sites carrying a `// refusal:by-design <class>: <reason>` marker today
  (same line or the line above; the rewrite must keep a marker or make the
  message name an `lsh` command): `review_store_reset.go`
  `unexpected review store-reset argument %q` (operator-knowledge);
  `review_inspect_candidate.go` the purpose, request-hash and
  "does not accept --lens or --order" refusals (operator-knowledge);
  `review_repair.go` `review repair preflight disposition selectors are invalid`
  (human-authority, on the package variable),
  `review repair result continuation does not match its assessment status`
  (world-action), `review repair preflight disposition provider inputs are incomplete`
  (human-authority), `review repair preflight disposition repository binding is invalid`
  (world-action), `review repair disposition execution output is invalid`
  (human-authority), `review repair leaf authority disposition audit record is invalid`
  (human-authority). Every other literal refusal of the unit names an
  `lsh …` command or wraps with `%w`. The asset refusal is built by
  `fmt.Errorf("%s (…)", managedAssetProvenanceRefusal, …)`: its constant
  contains ``run `lsh sync` `` and must keep doing so.
  The detached-boolean hint and the gate-denial `Error()` are runtime-built
  and outside the ratchet ("unanalyzable").
  **Field-carried refusals**: `review_repair.go` assigns four literals to the
  `message` field of `reviewRepairOperationError` without an `lsh` command
  (`review repair could not resolve repository authority`,
  `review repair assessment failed safely`,
  `review repair leaf authority disposition execution did not complete`,
  `review repair leaf authority disposition execution produced an invalid audit record`);
  they count against the package-wide ceiling of 70 (26 today). A rewrite
  may keep them but must not add new field literals named `Reason`,
  `Message` or `message` without an `lsh` command.
- **Guard-population marker**: `review_asset_provenance.go` carries
  `// guard:population managed-asset-provenance fail-closed: …` directly
  above the `if` that tests staleness in `authorizeManagedReviewerAssets`.
  Optional; if kept it must sit directly above an `if`/`switch`/`return`,
  with that unique family name.
- **Named review continuations** (`review_named_continuation_test.go`):
  every string literal containing `lsh review <verb>` must name a dispatched
  verb, and every `--flag` after it on the same line must be listed by that
  verb's `--help` (2.1 layout). Today: `lsh review status --cwd`
  (abandon refusal; the following lines are not argv because the command
  line ends at the newline), `lsh review inspect-candidate --help`,
  `lsh review repair --preflight [--contract]`, `lsh review inspect-authority`,
  `lsh review start` (gate denial), and in the repair details text the
  segment `1. Run lsh review repair --preflight --contract `. A literal that
  starts with `review <verb> ` and contains `rerun with` / `re-run with` has
  its leading flags checked against that verb (store-reset's
  `Re-run with --confirm` has no such opener and is not checked).
- **Offer-absence guard** (`review_offer_absence_guard_test.go`): `review.go`
  must not reference `OfferReviewAfterVerify` or `ReviewCore`.
- **`TestEveryDocumentedSchemaIdentityIsImplemented`**: every `lsh.*/vN`
  identity quoted in `docs/review-integration.md` must appear as a literal in
  some production file of `internal/cli` or `internal/reviewtransaction`; this
  unit is not the only source of any of them today.
- **Documented invocations** (`internal/app/documented_invocation_test.go`)
  run the documented review commands and treat an error containing
  `flag provided but not defined`, `unknown review command` or
  `unexpected review` as a parser refusal: keep those substrings for parser
  failures and the `unexpected review <verb> argument` wording.
- **`TestSourceStringsHaveNoRetiredWorkflowText`**: no string literal may
  match `(?i)sdd|openspec`. **`TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`**:
  no literal `--agent <compiled agent id>`.
- `internal/gofmtcheck` requires gofmt-clean files.

## 5. Tests

Existing tests around the unit: `review_test.go`,
`review_manifest_line_budget_test.go`, `review_gate_denied_message_test.go`,
`review_base_mismatch_message_test.go`, `review_scope_change_situation_test.go`,
`review_validate_nondeciding_test.go`, `review_abandon_test.go`,
`review_abandon_message_test.go`, `review_abandon_disabled_test.go`,
`review_reclaim_test.go`, `review_reopen_results_test.go`,
`review_inspect_authority_test.go`, `review_inspect_candidate_test.go`,
`review_store_reset_test.go`, `review_repair_test.go`,
`review_repair_issue2995_test.go`, `review_repair_transition_test.go`,
`review_repair_flag_surface_test.go`, `review_rejected_disposition_test.go`,
`review_schema_test.go`, `review_asset_provenance_test.go`, and the
source-scanning tests of 4.5.

Added: `internal/cli/cli_r8_contract_test.go` (27 tests, `TestContractR8…`).
It drives `newReviewFlagSet`, `parseReviewFlags`, `reviewHelpRequested`,
`encodeReviewJSON`, `reviewJSONArrayEnd`, `ReviewGateDeniedError`,
`reviewGateAction`, `reviewRunnableCommand`, `RunReviewAbandon`,
`RunReviewReclaim`, `RunReviewReopenResults`, `RunReviewInspectAuthority`,
`runReviewInspectAuthority` (reassigning `inspectCompactRecoveryEdges`),
`runReviewInspectCandidate` with fake `reviewInspectCandidateDeps`,
`RunReviewStoreReset`, `renderReviewStoreReset`, `runReviewRepair`,
`ReviewRepairResult.Validate`, `newReviewRepairPreflightResult`,
`RunReviewSchema`, `managedAssetDigest`, `checkManagedReviewerAssets`,
`authorizeManagedReviewerAssets`, `withPlainReviewContinuation`, reassigning
`osUserHomeDir`, against temporary git repositories and a temporary `HOME`.
It pins exact refusals, usage text, JSON documents for empty repositories,
the text store-reset report, the full digest gate (including `LSH_HOME`, case
sensitivity and the continuation), and that refused verbs leave the
repository unchanged.

### Not pinned by a test

- Successful abandon, reclaim, reopen-results and repair execution, partial
  failure JSON, and repair preflight with disposition inputs or selectors:
  each needs a populated compact-v2 store that only `reviewtransaction`
  fixtures can build; the existing tests listed above cover them.
- The inspect-candidate success path through `RunReviewInspectCandidate`
  (only the injectable `runReviewInspectCandidate` is pinned) and the
  `CorrectedCandidateInspectionRepositoryContextError` conversion.
- The 25-second deadline firing in real time.
- `managedAssetDigest` failing (the embedded file system cannot fail in a
  test); only the refusal wording for that shape is pinned.
- The kill-switch refusals (unit R5) in front of these verbs.

## 6. Defects and oddities (pinned as-is)

1. **Help after a positional prints nothing and succeeds**
   (`lsh review reclaim x --help`), and **`-help` / `--help=true` print usage
   and then run the verb**, because help detection is a separate exact-token
   scan.
2. **Flag errors print the usage on stdout** (the flag set writes to the
   verb's stdout), ahead of any JSON a caller might parse.
3. **`repair --lineage` is validated but otherwise ignored.**
4. **`repair --preflight` rejects execution inputs only after resolving the
   root and running the assessment**, so a bad `--cwd` wins over that
   refusal.
5. **`reopen-results` passes the `--cwd` value, not the resolved root**, to
   `reviewtransaction`, and returns the root resolver's error unwrapped,
   while abandon and reclaim wrap it as `resolve review repository root: …`;
   only abandon appends the `; continue with:` suffix.
6. **`reopen-results --prepare` is gated by the kill switch and the asset
   digest** although it does not mutate.
7. **Abandon's inputs refusal prints `--cwd` unquoted** in a command line, so
   a path with spaces yields a command that does not run as printed.
8. **The abandon template replacer has a dead substitution** for an
   `evidence_records_present=false` line the binding no longer contains.
9. **`schema` re-encodes the served document**: keys come out sorted and the
   original byte layout is lost; `--help` is recognized only as the single
   argument.
10. **`validReviewCapabilitySHA256` accepts upper-case hex**, so repair
    validation adds explicit lower-case checks only for some fields (plan
    digests and inventory revisions are not lower-case checked).
11. **The gate denial for `allow` still reads "gate denied: allow"**.
12. **`store-reset --confirm` on an empty store reports the maintenance lock
    it just created as preserved state.**
13. **The asset gate treats an unreadable or corrupt `state.json` as "nothing
    installed"** and lets mutating verbs through.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/app/review_validate_nondeciding_test.go` | deleted; covered by `internal/app/app_contract_test.go` |
| `internal/cli/review_abandon_disabled_test.go` | deleted; rewritten in `tests-k1.md` |
| `internal/cli/review_abandon_message_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_abandon_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_asset_provenance_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_base_mismatch_message_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_gate_denied_message_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_inspect_authority_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_inspect_candidate_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_manifest_line_budget_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_offer_absence_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_reclaim_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_rejected_disposition_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_reopen_results_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_repair_flag_surface_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_repair_issue2995_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_repair_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_repair_transition_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_schema_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_scope_change_situation_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_store_reset_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_test_helpers_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go`, `internal/cli/review_provider_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_validate_nondeciding_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestNoGoSourceBindsALiteralRuntimeIdentityIntoPrintedCommands`.
