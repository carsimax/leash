# Module `bench`, unit B7: behavior specification

Module: `github.com/gentleman-programming/gentle-ai/bench` (its own `go.mod`
inside `bench/`), `package main`. Nothing below depends on the module path.

Files of this unit (no build constraints): `store_record.go` (the B0
survivors of the retired damaged-store axis), `journeys_issue1800.go`,
`journeys_issue2879.go`, `journeys_issue2995.go`. Data files used through
`go:embed` (data, never edited, not part of the rewrite):
`testdata/issue2879/released-v2.2.4-review-state.json`,
`testdata/issue2995/released-v2.2.0-approved-review-state.json`,
`testdata/issue2995/released-v2.2.0-escalated-review-state.json`
(`testdata/issue2995/PROVENANCE.md` is documentation, not embedded). The rest
of the package (B1 to B6, B8, see `docs/specs/go/bench-partition.md`) is not
part of the unit and must keep compiling against it; section 5 lists that
seam.

## 1. Purpose

The unit holds three issue journeys about compact review authority that the
product persists in `review-state.json`, and the helpers they share: an
ordered-JSON codec that rewrites a record byte-exactly and re-derives its
SHA-256 revision the way the product does, the store paths under the git
common directory, the abandon and disposition bindings, and the subsets of
the product's JSON envelopes the journeys read.

| Surface | Entry points | What it does |
|---|---|---|
| journey constructors | `issue1800Journeys`, `issue2879Journeys`, `issue2995Journeys` | one journey each, which B3's `Journeys()` concatenates |
| ordered JSON | `jsonMember`, `jsonObject`, `jsonArray`, `decodeOrderedJSON`, `decodeOrderedValue`, `encodeOrderedJSON`, `orderedMember`, `orderedString`, `setOrderedMember` | decode keeping key order and number literals, re-encode compactly |
| store record | `storeStatePrefix`, `storeRecord` (`path`, `root`, `state`; methods `deriveRevision`, `save`), `loadStoreRecord` | load with a fidelity check, edit, save with a fresh revision |
| store paths | `storeStatePath`, `storeLineageDir`, `reviewTransactionsBase` | where the product keeps authority |
| product reads | `storeInspection`, `storeStatus`, `proveStoreStatus`, `dispositionRepairResult`, `issue1800Authority` | JSON subsets |
| bindings | `abandonArgs`, `scratchValue`, `dispositionRepositoryBinding`, `dispositionAuthorization`, `validDispositionSHA256` | argv and authorization texts |
| checks | `inspectionAssertion`, `requireDispositionPlanEligible`, the `requireIssue…` checks | After hooks |
| composites, fixtures | the `issue1800…`, `issue2879…`, `issue2995…` functions of section 3.6 to 3.8 | multi-invocation steps |
| capabilities | 5 `*Capability` vars | the CLI surface each step declares |

Dependencies: standard library only (`bytes`, `crypto/sha256`, `embed`
(blank import), `encoding/hex`, `encoding/json`, `errors`, `fmt`, `io`, `os`,
`path/filepath`, `strconv`, `strings`). Everything else comes from B1 to B6
(5.2).

### 1.1 Constants

All are untyped string constants.

| Name | Value |
|---|---|
| `storeStatePrefix` | `lsh.review-state/v2` followed by one NUL byte (`\x00`) |
| `authorityDispositionPlanSchema` | `lsh.review-authority-disposition-plan/v1` |
| `authorityDispositionAuthorizationSchema` | `lsh.review-disposition-authorization/v1` |
| `contentMismatchedRecoveryAuthorizationClass` | `content_mismatched_recovery_authorization` |
| `dispositionRepositoryBindingDomain` | `lsh.review-repository-binding/v1` followed by `\n` |
| `scratchDispositionPlanDigest` | `damaged-store/disposition-plan-digest` |
| `scratchDispositionInventoryRevision` | `damaged-store/disposition-inventory-revision` |
| `scratchDispositionSelector` | `damaged-store/disposition-selector` |
| `scratchDispositionRemainingSelector` | `damaged-store/disposition-remaining-selector` |
| `issue1800Lineage` | `issue-1800-pre-plan-abandon` |
| `issue2879Lineage` | `review-f8708016a901b4ff` |
| `issue2879Digest` | `sha256:7adf81305d031f928d9898c03be98d5e942132bfc98d209ee99f6fe3dd008259` |
| `issue2879Class` | `retired_compact_snapshot_identity` |
| `issue2995ApprovedLineage` | `review-a39b858db5f00bbb` |
| `issue2995EscalatedLineage` | `review-a3118da0f4a4c425` |
| `issue2995ApprovedDigest` | `sha256:4aea6869248009c585d31c93647ab9feb1873e611beff4b5da26e89681c4edc1` |
| `issue2995EscalatedDigest` | `sha256:2c24d72820ddcae29676278db30fc5399e0a066db879f24bf0b57c246b5a9a5a` |
| `issue2995Class` | `retired_compact_snapshot_identity` |

None of the three digest constants is the SHA-256 of the file it guards
(7.1).

### 1.2 Embedded records

`[]byte` package variables filled by `//go:embed`:

| Var | File | Bytes | File SHA-256 |
|---|---|---|---|
| `issue2879ReleasedRecord` | `testdata/issue2879/released-v2.2.4-review-state.json` | 1997 | `1341b9112b8f0a4b605c0adf6e5acfaf2926dca5d6ca3e5c88b4b464f79f174f` |
| `issue2995ApprovedRecord` | `testdata/issue2995/released-v2.2.0-approved-review-state.json` | 2458 | `bdc0db81f30867ba11eb6179f68d8a76651d77c4b0af668dabd855c23961ccbb` |
| `issue2995EscalatedRecord` | `testdata/issue2995/released-v2.2.0-escalated-review-state.json` | 3322 | `3d9a686b5a9f43abcb8b474e44986f8b72e57631cf851619096eefaeba854b12` |

They must be variables (not constants) and keep these names: the contract
test swaps them to reach the success paths 7.1 blocks. Each file is the
two-space indentation of its compact JSON plus one final `\n`.

Record revisions (`revision` member) as stored:

| File | `revision` | Re-derives under |
|---|---|---|
| 2879 | `sha256:d86e2f1d426979a9a2a04507ae0398d42b36db7a2f62f4640e1a78ea0e794eba` | `storeStatePrefix` (it was rewritten by the rename, 7.2) |
| 2995 approved | `sha256:63295f005ab32d0ab0ddcd8c234f92cda7765f2377315d6ccbee0b6aec0344d8` | `gentle-ai.review-state/v2\x00` only; under `storeStatePrefix` it derives `sha256:d315ce79dc53a4b9b3c4b699957b2222dae48e6989a3071cfdd95640a0fd8f5c` |
| 2995 escalated | `sha256:70ca8946a21ae651926e2a91cf2431e52973d5050ebd96644f4c4b2efa79c719` | `gentle-ai.review-state/v2\x00` only; under `storeStatePrefix` it derives `sha256:4a930c5af40586a94ff1adebc9cc35dab33c64871d7c961c93708f42532e23d3` |

### 1.3 Capability declarations

Each is a `*Capability` with `Verb` and `Flags` only (`Probe` nil).

| Var | Verb | Flags (in order) |
|---|---|---|
| `inspectAuthorityCapability` | `review inspect-authority` | `--cwd` |
| `repairPreflightCapability` | `review repair` | `--cwd --preflight` |
| `repairDispositionExecuteCapability` | `review repair` | `--cwd --plan-digest --inventory-revision --actor --reason --authorization` |
| `issue2995RepairPreflightSelectorCapability` | `review repair` | `--cwd --preflight --successor-lineage --successor-revision` |
| `issue2995RepairDispositionSelectorExecuteCapability` | `review repair` | `--cwd --plan-digest --inventory-revision --actor --reason --authorization --successor-lineage --successor-revision` |

## 2. Formats

### 2.1 Ordered JSON tree

```go
type jsonMember struct {
	Key   string
	Value any
}
type jsonObject []jsonMember
type jsonArray []any
```

A decoded value is one of: `jsonObject` (members in document order,
duplicates kept), `jsonArray`, `string`, `bool`, `nil` (JSON `null`), or
`json.Number` holding the number's literal text verbatim (`1.50`, `-0`,
`1E+3` stay as written). An empty object decodes to a non-nil empty
`jsonObject`, an empty array to a non-nil empty `jsonArray`.

**Decoding** (`decodeOrderedJSON(payload) (any, error)`) uses an
`encoding/json` token decoder with `UseNumber`. Leading and trailing
whitespace is allowed. Errors, returned unwrapped:

- the token decoder's own error (empty input: `EOF`; truncated input such as
  `{"a":` : `EOF`; a stray `}`: `invalid character '}' looking for beginning of value`;
  `{"a" 1}`: `invalid character '1' after object key`);
- anything after the first value other than whitespace (a second value or
  garbage): `more than one JSON value in the record`.

`decodeOrderedValue(decoder)` is the recursive step: a scalar token is
returned as is; `{` reads key/value pairs until the closing delimiter (a
non-string key fails with `object key is not a string`, unreachable through
`encoding/json`); `[` reads values until the closing delimiter; any other
delimiter fails with `unexpected delimiter <delim>` (unreachable).

**Encoding** (`encodeOrderedJSON(value, out *bytes.Buffer) error`) writes the
compact form the product hashes: no whitespace at all; an object as `{`,
members as `<key>:<value>` separated by `,`, then `}` (each key encoded as a
JSON string by `json.Marshal`); an array likewise with `[`/`]`; a
`json.Number` as its literal text; every other value (strings, bools, `nil`,
plain Go values such as a `map[string]any` or an `int`) by `json.Marshal`.
So strings get `encoding/json`'s escaping: `<`, `>`, `&` become `<`,
`>`, `&`; U+2028 and U+2029 become ` `, ` `; invalid
UTF-8 becomes U+FFFD (written raw, not escaped); `\n`, `"`, `\\` as usual.
A typed-nil `jsonObject` encodes `{}`, a typed-nil `jsonArray` encodes `[]`.
A value `json.Marshal` refuses returns its error unwrapped (a `func()`:
`json: unsupported type: func()`), leaving whatever was already written in
the buffer.

The released records round-trip: for each embedded record, encoding its
decoded tree gives exactly `json.Compact` of the file, and `json.Indent` of
that with prefix `""` and indent two spaces, plus `\n`, gives the file back
byte for byte.

**Member access**, all on a value that must be a `jsonObject` (anything else
answers "not found" / false):

- `orderedMember(value, key) (any, bool)`: the value of the **first** member
  with that key.
- `orderedString(value, key) (string, bool)`: the first member's value when
  it is a `string`; a missing key or a non-string answers `"", false`.
- `setOrderedMember(value, key, next) bool`: replaces the value of the first
  member with that key, in place (the change is visible through every
  reference to the same tree), and reports whether it did; it never adds a
  member.

### 2.2 Store record and revision

```go
type storeRecord struct {
	path  string // the file it was loaded from and is saved to
	root  any    // the whole decoded record
	state any    // the root's "state" member (the same subtree, not a copy)
}
```

**Revision formula.** `deriveRevision() (string, error)` encodes `state`
with `encodeOrderedJSON` and returns
`"sha256:" + lowercase hex(SHA-256(storeStatePrefix + compact state bytes))`.
An encoding error is returned as is. The state need not be an object.

**`loadStoreRecord(path) (*storeRecord, error)`** reads the file and proves
the codec still reproduces the product's bytes. In this order:

1. read error: returned unwrapped (`open <path>: no such file or directory`);
2. decode error: `decode <base name>: <decode error>` (wrapped with `%w`);
3. no `state` member in the root (including a non-object root):
   `<base name> carries no state object`;
4. no string `revision` member: `<base name> carries no revision`;
5. the derived revision differs from the recorded one:
   `this axis can no longer reproduce the product's canonical state bytes: <base name> records revision <recorded> and re-derives as <derived>. The persisted compact-v2 marshalling has moved, so every fixture in the damaged-store axis is writing bytes the product would refuse. Fix the reproduction in axis_damaged_store.go, or delete the axis; do not let it report numbers`
   (one line, exactly this text, 7.4).

On success it returns the record with `path`, the decoded `root` and the
root's `state` member.

**`save() (string, error)`** re-derives the revision over the current state,
replaces the root's first `revision` member with it (no such member:
`record carries no revision to replace`, nothing written), encodes the root
compactly, indents it with `json.Indent` (prefix `""`, two spaces), appends
`\n`, and writes it to `path` with `os.WriteFile` mode 0644 (a new file gets
0644; an existing file keeps its mode). It returns the new revision. Encoding
and write errors are returned unwrapped.

Consequences pinned by the contract test: loading the 2879 record and saving
it unchanged rewrites the identical 1997 bytes and returns
`sha256:d86e2f1d…eba`; the 2995 records fail step 5 (7.2).

### 2.3 `storeInspection` (subset of `review inspect-authority`)

Unknown fields are ignored; field names, order and tags are a contract (the
`%+v` of the whole value appears in messages, 3.7):

```go
type storeInspection struct {
	Complete bool `json:"complete"`
	Valid    bool `json:"valid"`
	Totals   struct {
		CompactEntries   int `json:"compact_entries"`
		LoadedEntries    int `json:"loaded_entries"`
		Edges            int `json:"edges"`
		ValidEdges       int `json:"valid_edges"`
		InvalidEdges     int `json:"invalid_edges"`
		EntryDiagnostics int `json:"entry_diagnostics"`
	} `json:"totals"`
	Edges []struct {
		PredecessorLineageID string   `json:"predecessor_lineage_id"`
		SuccessorLineageID   string   `json:"successor_lineage_id"`
		SuccessorRevision    string   `json:"successor_revision"`
		Valid                bool     `json:"valid"`
		AnomalyClasses       []string `json:"anomaly_classes"`
		Problems             []string `json:"problems"`
	} `json:"edges"`
	EntryDiagnostics []struct {
		LineageID string `json:"lineage_id"`
		Problem   string `json:"problem"`
	} `json:"entry_diagnostics"`
	SanctionedExits []struct {
		LineageID string `json:"successor_lineage_id"`
		Operation string `json:"operation"`
	} `json:"sanctioned_exits"`
}
```

The zero value prints (`%+v`) as
`{Complete:false Valid:false Totals:{CompactEntries:0 LoadedEntries:0 Edges:0 ValidEdges:0 InvalidEdges:0 EntryDiagnostics:0} Edges:[] EntryDiagnostics:[] SanctionedExits:[]}`.
`SanctionedExits[].LineageID` reads the JSON key `successor_lineage_id`
(7.8).

### 2.4 `storeStatus` (subset of plain `review status`)

```go
type storeStatus struct {
	Complete      bool   `json:"complete"`
	Authoritative bool   `json:"authoritative"`
	Status        string `json:"status"`
	Entries       []struct {
		LineageID        string                 `json:"lineage_id"`
		State            string                 `json:"state"`
		Status           string                 `json:"status"`
		Revision         string                 `json:"revision"`
		SnapshotIdentity string                 `json:"snapshot_identity"`
		DiscardedWork    authorityDiscardedWork `json:"discarded_work"`
		Problems         []string               `json:"problems"`
	} `json:"entries"`
}
```

`authorityDiscardedWork` is B4's type (`bench-b4.md` 2.1).

### 2.5 `dispositionRepairResult` (subset of `review repair`)

```go
type dispositionRepairResult struct {
	DispositionProviderInputs *struct {
		PlanDigest                 string `json:"plan_digest"`
		AuthorityInventoryRevision string `json:"authority_inventory_revision"`
	} `json:"disposition_provider_inputs"`
	DispositionExecution *struct {
		Status                     string `json:"status"`
		LineageID                  string `json:"lineage_id"`
		PlanDigest                 string `json:"plan_digest"`
		AuthorityInventoryRevision string `json:"authority_inventory_revision"`
	} `json:"disposition_execution"`
	DispositionSelectors []struct {
		PredecessorLineageID        string `json:"predecessor_lineage_id"`
		PredecessorExpectedRevision string `json:"predecessor_expected_revision"`
		SuccessorLineageID          string `json:"successor_lineage_id"`
		SuccessorExpectedRevision   string `json:"successor_expected_revision"`
	} `json:"disposition_selectors"`
}
```

With both pointers nil and no selectors it prints
`{DispositionProviderInputs:<nil> DispositionExecution:<nil> DispositionSelectors:[]}`;
a non-nil pointer prints as an address (`0x…`).

### 2.6 `issue1800Authority` (subset of the persisted state)

```go
type issue1800Authority struct {
	CorrectionBudget        int  `json:"correction_budget"`
	ProposedCorrectionLines *int `json:"proposed_correction_lines"`
	InitialSnapshot         struct {
		Identity string `json:"identity"`
	} `json:"initial_snapshot"`
}
```

### 2.7 Disposition authorization (`dispositionAuthorization`)

`dispositionAuthorization(binding, planDigest, inventoryRevision, actor, reason string, class ...string) string`
returns eight lines joined by `\n`, no trailing newline:

```text
lsh.review-disposition-authorization/v1
schema=lsh.review-authority-disposition-plan/v1
repository=<binding>
class=<class>
plan_digest=<planDigest>
inventory_revision=<inventoryRevision>
actor=<actor>
reason=<reason>
```

`<class>` is the single extra argument when exactly one is given, otherwise
(none, or two or more) `content_mismatched_recovery_authorization`. Values
are inserted verbatim.

### 2.8 Repository binding

`dispositionRepositoryBinding(sandbox)` is
`"sha256:" + hex(SHA-256(dispositionRepositoryBindingDomain + <common dir>))`
where `<common dir>` is B4's `gitCommonDir(sandbox, sandbox.Repo)` (absolute,
resolved by git; a linked worktree gives its main repository's `.git`). A git
error is returned unwrapped (it starts
`git rev-parse --path-format=absolute --git-common-dir: exit status 128: `).

### 2.9 Abandon argv

`abandonArgs` produces (3.4):

```text
review abandon --cwd <Repo> --lineage <L> --expected-revision <V> --reason operator_disposition --actor bench --maintainer-authorization <B4 renderAbandonAuthorization(entry, "bench", "operator_disposition")>
```

where the entry carries `LineageID` L, `Revision` V, `SnapshotIdentity` S and
the status row's `DiscardedWork` (`State` empty, not rendered anyway).

### 2.10 Product JSON the 1800 composites decode

- The abandon result (anonymous struct, trimmed stdout): `operation`; `record`
  with `lineage_id`, `reason`, `actor`, `quarantine_path`, and `abandonment`
  with `schema`, `lineage_id`, `revision`, `snapshot_identity`,
  `discarded_work` (B4's `authorityDiscardedWork`).
- STATUS through B5's `waveCorrectionStatus` (read fields: `authority`
  `state`/`revision`, `receipt.status`, `projection.paths`, `next_transition`
  `kind`/`reason_code`/`execute.operation`).
- The shipped gate through B6's `requireUnmanagedShippedGate`.

## 3. Behavior

All counted invocations are non-model runs (`modelRun` false) through B2's
`journeyRun.run` in `Repo`. "Read-back" means B2's uncounted, untraced
`Sandbox.readBack` in `Repo`. `productArgsFor(r, parts…)` (B4) is `parts`
then `--cwd <Repo>`. Messages are exact; `%v`/`%+v`/`%q`/`%d`/`%s` show
where values go; "wrapped" means `%w`.

### 3.1 Store paths

- `storeLineageDir(sandbox, lineage)`:
  `<common dir>/lsh/review-transactions/v2/<lineage>`, common dir from B4's
  `gitCommonDir(sandbox, sandbox.Repo)`; its error unwrapped.
- `storeStatePath(sandbox, lineage)`: that directory joined with
  `review-state.json`.
- `reviewTransactionsBase(sandbox)`: `<common dir>/lsh/review-transactions`.

Nothing is created.

### 3.2 `scratchValue(sandbox, key) (string, error)`

Returns `sandbox.Scratch[key]` untrimmed when present and not blank after
trimming whitespace; otherwise
`the fixture published no %q, so this step has nothing to act on` with the
key.

### 3.3 `proveStoreStatus(sandbox) (storeStatus, error)`

B3's `proveJSON(sandbox, &status, "review", "status", "--cwd", sandbox.Repo)`:
one read-back of `review status --cwd <Repo>`, trimmed stdout decoded into
`storeStatus`; failure (any exit code is accepted)
`review status --cwd <Repo>: <json error> (stderr: <firstLine(stderr)>)`
(wrapped). Returns whatever was decoded with the error.

### 3.4 `abandonArgs(lineageKey, revisionKey, snapshotKey, _ string) func(*Sandbox) ([]string, error)`

The fourth parameter is ignored. The returned builder reads the three scratch
values through `scratchValue` in the order lineage, revision, snapshot (the
first failure is returned and nothing runs), then `proveStoreStatus` (error
returned). It looks for the **first** status entry whose lineage is the
scratch lineage:

- none: `review status no longer lists %q for abandonment` (lineage);
- that entry's revision or snapshot identity differs from scratch:
  `review status changed %q from %q/%q to %q/%q before abandonment`
  (lineage, scratch revision, scratch snapshot, entry revision, entry
  snapshot), even if a later entry with the same lineage would match;
- otherwise the argv of 2.9 with that entry's discarded work.

### 3.5 Checks shared by the journeys

**`inspectionAssertion(name, check)`** returns an After hook that decodes the
observation's trimmed stdout as `storeInspection` (failure
`parse inspect-authority: <json error> (stderr: <firstLine(stderr)>)`,
wrapped; the exit code is not looked at) and runs `check`; a check error is
returned as `<name>: <error>` (wrapped). The sandbox is unused.

**`requireDispositionPlanEligible(sandbox, observation)`** decodes through
B5's `decodeWaveObservation` with label
`review repair --preflight disposition plan` (nonzero exit:
`review repair --preflight disposition plan exited <code>: <firstLine(stderr)>`;
bad JSON: `parse review repair --preflight disposition plan: <err> (stderr: <firstLine(stderr)>)`).
It then needs `disposition_provider_inputs` present with both `plan_digest`
and `authority_inventory_revision` passing `validDispositionSHA256`; else
`review repair --preflight did not surface an eligible leaf authority disposition plan: %+v`
of the whole result. On success it stores the two values under
`scratchDispositionPlanDigest` and `scratchDispositionInventoryRevision`;
on failure Scratch is untouched.

**`validDispositionSHA256(value)`**: true when `value` starts with `sha256:`
and its byte length is exactly 71; the 64 characters are not checked to be
hex (7.6).

### 3.6 Issue 1800 (`journeys_issue1800.go`)

**`issue1800State(r) ([]byte, issue1800Authority, error)`** asks git
(`gitOut` of `rev-parse --path-format=absolute --git-common-dir` in `Repo`,
trimmed of surrounding whitespace) for the common directory, reads
`<common>/lsh/review-transactions/v2/issue-1800-pre-plan-abandon/review-state.json`
and decodes its `state` member into `issue1800Authority`. It returns the raw
bytes, the decoded authority and the first error: a git error (nil bytes), a
read error (nil bytes, `open <path>: …`), or a JSON error (the bytes are
still returned).

**`issue1800Entry(r) (authorityEntry, error)`** runs `proveStoreStatus` (one
read-back; error returned) and returns the first entry whose lineage is
`issue1800Lineage` as B4's `authorityEntry` with lineage, state, revision,
snapshot identity and discarded work copied; none:
`native inventory omits "issue-1800-pre-plan-abandon"`.

**`prepareIssue1800Authority(r)`** reads, in this order and without stopping
at the first error: B5's
`readCorrectionStatusForContract(r, issue1800Lineage, reviewContractV2)`
(when Scratch holds `last-event-correction-plan-status:issue-1800-pre-plan-abandon`
it decodes that carried payload and runs nothing; otherwise it runs, counted,
`review status --contract lsh.review-integration/v2 --next-transition --lineage issue-1800-pre-plan-abandon --cwd <Repo>`),
then `issue1800State`, then `issue1800Entry` (one read-back). It passes only
when there is no error from any of the three, the status authority is
present with state `correction_required`, the next transition is present
with kind `collect` and reason code `correction_plan_required`, the
correction budget is positive, `proposed_correction_lines` is absent or
null, the projection paths are exactly `["candidate.go"]`, the entry's
revision equals the status authority's revision, and the entry's snapshot
identity equals the state's initial snapshot identity. Otherwise:
`pre-plan authority = status:%+v state:%+v errors:%v/%v/%v` (status, state,
then the three errors in read order) and Scratch is untouched. On success it
stores `issue1800-budget` (decimal budget), `issue1800-state` (the raw state
file bytes), `issue1800-lineage`, `issue1800-revision`, `issue1800-snapshot`
(from the entry).

**`applyIssue1800PrePlanEdit(sandbox)`** (a fixture) parses
`Scratch["issue1800-budget"]` as a decimal int; a parse error or a value
below 1 fails with `correction budget = %q, %v` (raw value, parse error or
`<nil>`). It writes `Repo/candidate.go` =
`package candidate\n\n` + (budget − 1) copies of `// pre-plan correction detail\n`
+ `func value() int { return 2 }\n` (B2's `write`), then reads
`git diff --numstat` (B4's `gitOut`, worktree against index). The output
split on whitespace must be exactly three fields naming `candidate.go`;
otherwise `pre-plan correction numstat = %q, %v` (output, git error). The
added plus removed counts must equal budget + 1; otherwise
`pre-plan correction lines = %d+%d, want %d: %v/%v` (added, removed,
budget + 1, the two parse errors). With B5's `stageWaveCandidate` staged
first, the edit yields `budget` added and 1 removed.

**`proveIssue1800PrePlanStatus(r)`** runs, counted,
`review status --contract lsh.review-integration/v2 --next-transition --lineage issue-1800-pre-plan-abandon --cwd <Repo>`
(not through B5's helper), then reads `issue1800State`, `issue1800Entry`
(read-back), B6's `frozenAuthorityInventory(r)` (a byte snapshot of every
file under `<common>/lsh/review-transactions/v2` except `LOCK` files, each
as `<relative path>\n<length>\n<bytes>`) and `Repo/candidate.go`. It passes
only when the run exited nonzero, its stdout contains `operation_failed`, all
four reads succeeded, `proposed_correction_lines` is still null, the state
bytes equal `Scratch["issue1800-state"]` and the entry revision equals
`Scratch["issue1800-revision"]`. Otherwise:
`pre-plan drift response = exit=%d stdout=%q state=%+v errors=%v/%v/%v/%v`
(exit code, stdout, state, then the state, entry, inventory and candidate
errors). On success it stores `issue1800-store` (the inventory snapshot) and
`issue1800-candidate` (the candidate bytes).

**`issue1800Unchanged(r)`** compares, in this order, the state bytes
(`issue1800State`), the inventory snapshot and the candidate bytes with
`Scratch` keys `issue1800-state`, `issue1800-store`, `issue1800-candidate`.
The first read error or difference fails with
`<name> changed after abandoned authorization: %v` (the read error or
`<nil>`), names `authority`, `active authority inventory`,
`candidate source`. No product run.

**`rejectIssue1800AbandonDecoys(r)`** reads `issue1800Entry` (read-back) and
then builds the exact argv with
`abandonArgs("issue1800-lineage", "issue1800-revision", "issue1800-snapshot", "")`
(another read-back); either error fails with
`assemble native abandon authorization: %v %v` (entry error, argv error) and
nothing runs. Two decoys follow, in this order, each a counted run:

- **forged**: the exact argv with the first `actor=bench` in the
  authorization (the last argument) replaced by `actor=forged`;
- **stale**: the exact argv with the expected revision (argv index 7)
  replaced by the entry revision with its last character changed to `0`, or
  to `1` when it already ends in `0`, and the authorization re-rendered by
  B4's `renderAbandonAuthorization` for that stale revision (lineage,
  snapshot, discarded work from the entry; actor `bench`, reason
  `operator_disposition`).

A decoy that exits 0 or whose stdout contains `quarantine_path` fails with
`<forged|stale> abandon authorization succeeded`; after each decoy
`issue1800Unchanged` must pass, else `<forged|stale> decoy: <error>`
(wrapped).

**`abandonIssue1800Authority(r)`** assembles the entry and exact argv as
above (two read-backs; failure
`assemble exact abandon authorization: %v %v`), runs it counted, and decodes
the trimmed stdout (2.10). It requires exit 0, valid JSON, operation
`review/abandon`, record lineage equal to the entry's, reason
`operator_disposition`, actor `bench`, a non-empty `quarantine_path`,
abandonment schema `lsh.review-abandon-authorization/v2`, abandonment
lineage, revision and snapshot identity equal to the entry's, and discarded
work equal to the entry's (lens results compared joined by NUL, both
booleans); else `exact abandon result = exit %d record=%+v` (exit code,
`record`). It then reads `<quarantine_path>/residue/review-state.json` and
`Repo/candidate.go`; any read error or a difference from
`Scratch["issue1800-state"]` / `Scratch["issue1800-candidate"]` fails with
`abandon did not preserve quarantined authority or candidate bytes: %v/%v`.
A final `proveStoreStatus` (read-back; its error returned unwrapped) must not
list `issue1800Lineage`, else `abandoned authority remains active`.

**`proveIssue1800FreshReviewRequired(r)`** runs, counted and in this order,
B5's `readCorrectionStatusForContract(r, "", reviewContractV2)`
(`review status --contract lsh.review-integration/v2 --next-transition --cwd <Repo>`)
and `review validate --cwd <Repo> --gate post-apply` (`--cwd` before
`--gate`, built by hand). Then the status must have no error, receipt status
`not_applicable`, no authority, and a next transition of kind `execute`
whose execute operation is `review.start`; else
`post-abandon fresh selectorless status=%+v` (the status). Then B6's
`requireUnmanagedShippedGate(gate, "post-apply")` must pass, else
`post-abandon ordinary delivery: <error>` (wrapped).

### 3.7 Issue 2879 (`journeys_issue2879.go`)

The released record is `issue2879ReleasedRecord`; its comment names the
asset `lsh_2.2.4_linux_amd64.tar.gz` with SHA-256
`a6de9f21999fad2b22fed87e267bbb222782505b7316457bcb9af5e5a2217809` (7.2).

**`issue2879HistoricalFixture(sandbox)`**: when the SHA-256 of the embedded
record (as `sha256:<hex>`) differs from `issue2879Digest`, fails with
`released fixture digest drifted` and writes nothing (today it always does,
7.1). Otherwise creates the lineage directory of
`storeStatePath(sandbox, issue2879Lineage)` (mode 0755) and writes the
record there (mode 0644). Path and write errors are returned unwrapped.

**`issue2879Plan(r)`**: resolves the historical path and the path of lineage
`z-unrelated`, creates the latter's directory and writes `{\n` there; any
failure is `prepare unrelated malformed authority` (nothing runs). It runs,
counted, `review inspect-authority --cwd <Repo>` and
`review repair --preflight --cwd <Repo>`, decodes both stdouts (untrimmed)
as `storeInspection` and `dispositionRepairResult`, and re-reads both files.
It passes only when the inspection exits 0 with exactly two diagnostics,
first `review-f8708016a901b4ff` / `outdated_compact_state`, second
`z-unrelated` / `malformed_compact_state`; the preflight exits 0 with no
`disposition_provider_inputs`; the historical file still equals the
embedded record and the unrelated file is still `{\n`. Otherwise
`unrelated malformed authority produced a historical disposition plan`, and
the unrelated lineage directory is left in place. On success it removes the
whole `z-unrelated` lineage directory (error returned).

**`requireIssue2879HistoricalInspection(report)`** passes only with exactly
one diagnostic (`review-f8708016a901b4ff`, `outdated_compact_state`) and
exactly one sanctioned exit (`review-f8708016a901b4ff`, operation
`review repair`); else `historical inspection = %+v` (the whole report).

**`issue2879Args(sandbox, plan, inventory, reason, authorization)`** returns
`review repair --cwd <Repo> --plan-digest <plan> --inventory-revision <inventory> --actor bench --reason <reason> --authorization <authorization>`.

**`issue2879Refuse(r)`** reads the historical path, its current bytes,
`reviewTransactionsBase` and `dispositionRepositoryBinding`; any error is
`prepare repair refusals` (nothing runs). The plan and inventory come from
`Scratch[scratchDispositionPlanDigest]` and
`Scratch[scratchDispositionInventoryRevision]` without validation; the
reason is `quarantine released historical record`. Three counted runs, in
this order, each `issue2879Args(plan, I, reason, A)` where A is
`dispositionAuthorization(binding, plan, I, "bench", R, issue2879Class)`:

| # | I | R (authorization reason only) |
|---|---|---|
| 1 | inventory | `forged authorization` |
| 2 | inventory + `0` | `quarantine released historical record` |
| 3 | inventory | `stale authorization` |

After each run: an exit 0, a read error, or changed bytes fail with
`refused repair %q changed active authority` (R); then if
`<base>/quarantine` is anything but not-existing, it fails with
`refused repair %q created quarantine residue` (R).

**`issue2879Execute(r)`** builds the argv
`issue2879Args(plan, inventory, "quarantine released historical record", dispositionAuthorization(binding, plan, inventory, "bench", "quarantine released historical record", issue2879Class))`
(binding error returned unwrapped) and runs it twice, counted. Each run must
exit 0, decode, and carry a `disposition_execution` with status
`committed`; else `historical repair replay %d = %s` (attempt 0 or 1,
stdout). Then, in order: the historical path must not exist
(`historical authority remains active`); `<base>/quarantine` must hold
exactly one entry (`historical quarantine missing`, also for a read error);
`<base>/quarantine/<entry>/residue/review-state.json` must equal the
embedded record (`historical quarantine did not preserve original bytes`);
`…/residue/review-receipt.json` must not exist
(`historical repair created a receipt`); a counted
`review status --cwd <Repo>` must exit 0 with stdout not containing
`review-f8708016a901b4ff` (`status after historical repair = %s`, stdout).
Path errors are returned unwrapped.

**`issue2879Decoy(r)`** writes the embedded record to the historical path
(directory 0755, file 0644; failure `write checksum-valid historical decoy`),
loads it with `loadStoreRecord` (error returned unwrapped), sets the
`identity` of the state's `initial_snapshot` and `current_snapshot` objects
to `sha256:` + 64 `0` (a missing object or member:
`cannot forge impossible snapshot identity`), and saves (error returned).
With today's record the saved file is 1997 bytes, SHA-256
`854ff47fa14081b7bc4630a212a6a3c04021e29cbeaa07fcf6da61df5d4082b8`, revision
`sha256:47d96a3666a088f09d570d15c2bc44647a310cb7d74f7f5a13283d27c3ea0e9e`.
It re-reads the file, runs counted `review inspect-authority --cwd <Repo>`
then `review repair --preflight --cwd <Repo>`, and re-reads the file again.
It passes only when the inspection exits 0 with exactly one diagnostic
(`review-f8708016a901b4ff`, `malformed_compact_state`) and no sanctioned
exit, the preflight exits 0 with no provider inputs, and the bytes did not
change; else
`checksum-valid impossible identity received historical treatment`.

### 3.8 Issue 2995 (`journeys_issue2995.go`)

**`issue2995HistoricalFixtures(sandbox)`** handles, in order, the approved
record (lineage `issue2995ApprovedLineage`, digest
`issue2995ApprovedDigest`) then the escalated record. For each: when the
record's `sha256:<hex>` differs from its digest, fail with
`released fixture for <lineage> digest drifted from its PROVENANCE pin`;
otherwise create the lineage directory (0755) and write the record (0644).
A failure on the second record leaves the first written. Today the first
check fails (7.1).

**`requireIssue2995Inspection(report)`**: exactly two diagnostics, escalated
lineage first then approved, both `outdated_compact_state`; else
`two-historical inspection diagnostics = %+v` (the diagnostics slice).
Then exactly two sanctioned exits in the same lineage order, both operation
`review repair`; else `two-historical inspection sanctioned exits = %+v`
(the exits slice).

**`requireIssue2995SelectorsSurfaced(sandbox, observation)`** decodes through
B5's `decodeWaveObservation` with label
`review repair --preflight two-historical shape`. It needs no provider inputs
and exactly two selectors, else
`review repair --preflight did not surface two per-entry historical selectors: %+v`
(the result). Selector i (escalated first, then approved) must have empty
predecessor lineage and revision
(`historical selector %d carries predecessor identity: %+v`) and successor
lineage and expected revision equal to the lineage and digest constant
(`historical selector %d = %+v, want %s bound to %s`). Selectors are checked
in order, predecessor first. On success Scratch gets
`scratchDispositionSelector` = `\n\n<escalated lineage>\n<escalated digest>`
and `scratchDispositionRemainingSelector` =
`\n\n<approved lineage>\n<approved digest>` (four fields joined by `\n`, the
first two empty).

**`issue2995SelectedSelector(sandbox) ([]string, error)`** reads
`scratchDispositionSelector` through `scratchValue` (its error returned) and
splits it on `\n`; it needs exactly four fields, the first two empty and the
last two non-empty, else `j2995 retained an incomplete historical selector`.

**`issue2995SelectorPreflight(r)`** takes the selected fields (error
returned, nothing runs) and runs, counted,
`review repair --preflight --successor-lineage <F2> --successor-revision <F3> --cwd <Repo>`.
It needs exit 0, valid JSON, provider inputs present and zero selectors, else
`selector-scoped preflight did not mint exactly one entry's plan: %d / %s / %s`
(exit, stdout, stderr). It stores the plan digest and inventory revision
under the two scratch keys (unvalidated), then runs, counted, the same
preflight with `--successor-revision` = 64 `0` characters (no `sha256:`
prefix); that run must exit nonzero with stderr containing
`no longer matches`, else `stale historical selector = %d / %s` (exit,
stderr).

**`issue2995Execute(r)`** takes the selected fields (error returned), splits
`Scratch[scratchDispositionRemainingSelector]` on `\n` without validation
(7.9), reads plan and inventory from Scratch, and the binding (error
returned). The argv, run twice counted:

```text
review repair --cwd <Repo> --plan-digest <plan> --inventory-revision <inventory> --actor bench --reason "quarantine released historical entry" --authorization <dispositionAuthorization(binding, plan, inventory, "bench", "quarantine released historical entry", issue2995Class)> --successor-lineage <F2> --successor-revision <F3>
```

Each run must exit 0, decode, and carry a `disposition_execution` with
status `committed` and lineage F2, else
`selector-scoped historical repair attempt %d = %d / %s / %s` (attempt,
exit, stdout, stderr). Then, in order: F2's state path must not exist
(`selected historical entry remains active: %v`, the stat error); the state
file of the remaining selector's lineage must read back equal to
`issue2995ApprovedRecord` (`selector-scoped repair changed the sibling historical entry`,
also for a read error); `<base>/quarantine` must hold exactly one entry
(`selector-scoped repair quarantine inventory = %v (%v), want exactly one entry after replay`,
entries and error); its `residue/review-state.json` must equal
`issue2995EscalatedRecord`
(`quarantine did not preserve the selected entry's exact released bytes`).
Path errors are returned unwrapped.

**`requireIssue2995SiblingInspection(report)`**: exactly one diagnostic,
approved lineage, `outdated_compact_state`
(`post-repair inspection diagnostics = %+v`), and exactly one sanctioned
exit for the approved lineage with operation `review repair`
(`post-repair inspection sanctioned exits = %+v`).

### 3.9 Journeys

Notation as in `bench-b4.md` 3.5: one line per step,
`name | Requires | Args (Repo /R) | marker`, markers naming the function the
field references directly, `closure` for a builder call or inline function.
No step sets `Skip`, `DeadEnd`, `ModelRun`, `AbortOnBlock`, `ByDesign` or
`Stdin`. Every `Args` is B3's `productArgs(...)` (parts then `--cwd <Repo>`).
Capabilities by flags: B3's `modeCapability` `review mode [--cwd --json]`,
`captureResultCapability`
`review capture-result [--lineage --target --expected-revision --lens --order --input]`,
`statusCapability` `review status [--next-transition --contract --cwd]`,
`abandonCapability`
`review abandon [--lineage --expected-revision --reason --actor --maintainer-authorization]`,
`validateCapability` `review validate [--cwd --gate]`; B5's
`startNamedCapability` `review start [--cwd --lineage]`; and 1.3. Each
constructor returns exactly one journey, `Review` = `reviewOptedIn`.

Shared opening steps: `fixture: repository` (fixture=B3's `baseRepo`);
`clear any clone-local review override (a clone may only ever assert off) | modeCapability | review mode enable --scope clone --json --cwd /R`.

**`issue1800Journeys()`**: `j91-audited-abandon-preplan-over-budget-correction`;
Title `#3587: an exact active-lineage pre-plan correction abandons audibly and requires a fresh review`;
Source `issue #1800 D1800 under #3587: exact audited abandon is the supported pre-plan exit for an active lineage`.

1. shared opening (two steps);
2. `fixture: stage candidate` (fixture=B5's `stageWaveCandidate`);
3. `start product-created compact review with an exact active lineage | startNamedCapability | review start --lineage issue-1800-pre-plan-abandon --cwd /R`;
4. `capture candidate finding and the full selected lens set for the exact active lineage | captureResultCapability | composite=closure`:
   B5's `captureExactSelectedReviewerSlots(r, issue1800Lineage, true)`;
5. `freeze the pre-plan correction authority | statusCapability | composite=prepareIssue1800Authority`;
6. `fixture: edit the frozen path to budget plus one` (fixture=applyIssue1800PrePlanEdit);
7. `STATUS remains correction-plan-required | statusCapability | composite=proveIssue1800PrePlanStatus`;
8. `forged and stale bindings refuse without mutation | abandonCapability | composite=rejectIssue1800AbandonDecoys`;
9. `exact native abandon preserves audited provenance | abandonCapability | composite=abandonIssue1800Authority`;
10. `fresh selectorless review is required while delivery returns unmanaged ordinary policy | validateCapability | composite=proveIssue1800FreshReviewRequired`.

**`issue2879Journeys()`**: `j92-released-compact-history-quarantines-without-compatibility`;
Title `Released compact history is quarantined through the bound repair plan`;
Source `issue #2879 D-2879`.

1. shared opening;
2. `fixture: stage unrelated current target` (closure: B4's
   `stageProse("", "issue2879-current")`, writing
   `docs/issue2879-current.md` and running `add -A`);
3. `fixture: replay exact released v2.2.4 authority bytes` (fixture=issue2879HistoricalFixture);
4. `unrelated malformed entry blocks historical preflight | repairPreflightCapability | composite=issue2879Plan`;
5. `inspect historical authority offers repair | inspectAuthorityCapability | review inspect-authority --cwd /R | after=closure`
   (`inspectionAssertion("historical inspection", requireIssue2879HistoricalInspection)`);
6. `preflight binds historical repair | repairPreflightCapability | review repair --preflight --cwd /R | after=requireDispositionPlanEligible`;
7. `forged and stale repair bindings refuse unchanged | repairDispositionExecuteCapability | composite=issue2879Refuse`;
8. `authorized repair quarantines exactly once | repairDispositionExecuteCapability | composite=issue2879Execute`;
9. `unrelated current target remains routable | startNamedCapability | review start --lineage issue2879-current --cwd /R`;
10. `decoy impossible identity remains ineligible | repairPreflightCapability | composite=issue2879Decoy`.

**`issue2995Journeys()`**: `j2995-selector-scoped-historical-disposition-quarantine`;
Title `Two historical authority entries expose per-entry selector-scoped repair exits`;
Source `issue #2995`.

1. shared opening;
2. `fixture: stage unrelated current target` (closure:
   `stageProse("", "issue2995-current")`);
3. `fixture: replay exact released v2.2.0 authority bytes` (fixture=issue2995HistoricalFixtures);
4. `inspect-authority offers one per-entry exit per historical entry | inspectAuthorityCapability | review inspect-authority --cwd /R | after=closure`
   (`inspectionAssertion("two-historical inspection", requireIssue2995Inspection)`);
5. `selectorless preflight mints no plan but surfaces both selectors | repairPreflightCapability | review repair --preflight --cwd /R | after=requireIssue2995SelectorsSurfaced`;
6. `selector-scoped preflight mints exactly one entry's plan | issue2995RepairPreflightSelectorCapability | composite=issue2995SelectorPreflight`;
7. `authorized selector-scoped repair quarantines exactly once | issue2995RepairDispositionSelectorExecuteCapability | composite=issue2995Execute`;
8. `sibling historical entry remains inspectable after the scoped repair | inspectAuthorityCapability | review inspect-authority --cwd /R | after=closure`
   (`inspectionAssertion("post-repair inspection", requireIssue2995SiblingInspection)`).

Liveness: B6's retirement map replaces j91 by
`j111-approved-transaction-burns-and-shipped-gates-are-unmanaged`, so only
j92 and j2995 reach `Journeys()` (B3's manifest pins their positions).
B3's review-mode map declares all three `opted-in`.

## 4. Invariants

- Every journey passes B2's `validateCorpus`; IDs are unique across the
  corpus (`journeys_id_collision_test.go`).
- A rewritten record is byte-exact: decode, edit in place, re-derive the
  revision with `storeStatePrefix`, encode compactly, indent two spaces,
  final newline. `loadStoreRecord` refuses a record whose recorded revision
  the codec cannot reproduce, by name, before any edit.
- The embedded records are data: the unit never edits them; drift is
  detected by hashing, never repaired.
- Every disposition and abandon binding is rendered by this module (it
  cannot import `internal/…`) and proven only by the product accepting it.
- Refused operations are proven to leave state bytes and the quarantine
  untouched; status read-backs are uncounted.
- No invocation of the unit is a model run.

## 5. Seam

Built mechanically with `go/types` (`golang.org/x/tools/go/packages`,
`Tests: true`, run inside `bench/`; scratch program under
`/private/tmp/claude-501/s/834082834942/b7-spec/`), counting identifiers
declared in the four unit files and used in other files of the module (tests
included, `bench_b7_contract_test.go` not yet present). **3 identifiers flow
out, 72 flow in.** Fields count separately, nested anonymous fields by path.

### 5.1 Identifiers the unit defines and others use (3)

```go
func issue1800Journeys() []Journey // journeys.go (Journeys), journeys_id_collision_test.go
func issue2879Journeys() []Journey // same
func issue2995Journeys() []Journey // same
```

Nothing else leaves the unit: every `store_record.go` helper is used only by
the three journey files or by `store_record.go` itself (the partition's B0
note listed them as shared; they are not). `journeys_id_collision_test.go`
maps each constructor to its **file name** (`journeys_issue1800.go`,
`journeys_issue2879.go`, `journeys_issue2995.go`), so keep the
file-to-constructor mapping or update that test with it.

Declared but used only inside their own file: `decodeOrderedValue`,
`orderedString`, `storeLineageDir`, `storeStatePrefix`, `storeRecord`'s
`deriveRevision`, `storeStatus`, `validDispositionSHA256`,
`authorityDispositionPlanSchema`, `authorityDispositionAuthorizationSchema`,
`contentMismatchedRecoveryAuthorizationClass`,
`dispositionRepositoryBindingDomain`. **`bench_b7_contract_test.go` refers to
every name of sections 1 to 3** (constants, embedded vars, capabilities,
types and their fields, functions and the two methods) except
`decodeOrderedValue` (reached through `decodeOrderedJSON`) and the type name
`jsonMember` (its `Key`/`Value` fields are used through `jsonObject`
literals): keep names and signatures or update that test in the same change.

### 5.2 Identifiers the unit uses from the rest of the module (72)

- **B1** (5; `classify.go`, `metrics.go`): `Observation` (`ExitCode`,
  `Stdout`, `Stderr`), `firstLine`.
- **B2** (24; `runner.go`): `Sandbox` (`Repo`, `Scratch`; method `write`),
  `journeyRun` (`sandbox`; method `run`), `Journey` (`ID`, `Title`,
  `Source`, `Review`, `Steps`), `Step` (`Name`, `Fixture`, `Requires`,
  `Args`, `Composite`, `After`), `Capability` (`Verb`, `Flags`),
  `reviewOptedIn`. `readBack` is reached only through B3's `proveJSON`.
- **B3** (8; `journeys.go`, `journeys_review_helpers.go`):
  `abandonCapability`, `captureResultCapability`, `modeCapability`,
  `statusCapability`, `validateCapability`, `baseRepo`, `productArgs`,
  `proveJSON` (its only user is `store_record.go`).
- **B4** (15; `journeys_edge.go`): `authorityEntry` with all five fields,
  `authorityDiscardedWork` with all three fields, `renderAbandonAuthorization`,
  `gitCommonDir` (its only user), `gitOut`, `productArgsFor`, `stageProse`.
- **B5** (18; `journeys_wave1.go`, `journeys_wave3.go`): `reviewContractV2`,
  `startNamedCapability`, `decodeWaveObservation`,
  `readCorrectionStatusForContract`, `stageWaveCandidate`,
  `captureExactSelectedReviewerSlots`, and `waveCorrectionStatus` fields
  `Authority`, `Authority.State`, `Authority.Revision`, `Receipt`,
  `Receipt.Status`, `Projection`, `Projection.Paths`, `NextTransition`,
  `NextTransition.Kind`, `NextTransition.ReasonCode`,
  `NextTransition.Execute`, `NextTransition.Execute.Operation`.
- **B6** (2; `journeys_frozen_lineage_resume.go`, `journeys_atomic_review.go`):
  `frozenAuthorityInventory`, `requireUnmanagedShippedGate`.

The B7 tables of `bench-partition.md` said only "uses B4's authority types";
the row now lists this seam.

### 5.3 Names declared by test files

Non-test code must not declare names starting with `contractB7`, nor the
names of `bench-b1.md` to `bench-b4.md` 5.4.

### 5.4 Documents and other modules

- `testdata/issue2995/PROVENANCE.md` documents the 2995 records (asset
  `gentle-ai_2.2.0_linux_amd64.tar.gz`, record SHA-256s that match today's
  files, not the code's constants, 7.1).
- `internal/reviewtransaction/testdata/issue2995/` holds byte-identical
  copies used by the product's own tests (`tests-k7.md`); nothing links the
  two copies.

## 6. Tests

Existing tests that cover B7:

| Test file | What of B7 | Superseded by the contract test? |
|---|---|---|
| `journeys_id_collision_test.go` | IDs of the three constructors unique across files | No: corpus-wide. |
| `journeys_manifest_test.go` | j92 and j2995 among the live IDs | No: corpus-wide. |
| `bench_b3_contract_test.go` | the three IDs in the review-mode declarations and the live corpus | No: B3's pin. |

No inherited test exercises the unit's code; nothing is superseded and all
of the above stay.

Added: `bench/bench_b7_contract_test.go`, 42 tests (`TestContractB7…`). A
scripted shell stand-in replaces the binary: it answers the n-th process
start (counted or read-back) with a scripted stdout, stderr and exit code,
records its argv NUL-separated, and can run a shell snippet first (to model
the product touching the store), so counted argv, read-back argv and order
are observed; git runs for real in a B2 sandbox with a resolved root.
Coverage: constants, capabilities, the three embedded records (bytes, size,
SHA-256, and what each digest constant pins instead); the codec byte for
byte (key order, duplicates, number literals, escaping, nil containers,
errors) and its round trip against every released record; the revision
formula, every `loadStoreRecord` message, `save` bytes, mode and errors, the
2879 record's identical re-save and the 2995 records' gentle-ai revisions;
store paths and the repository binding (also from a linked worktree and
outside a repository); `scratchValue`; the JSON shapes and tags of
`storeInspection`, `storeStatus`, `dispositionRepairResult`,
`issue1800Authority`; the disposition authorization text and class rule;
`validDispositionSHA256`; `inspectionAssertion`,
`requireDispositionPlanEligible`, `proveStoreStatus`, `abandonArgs`; every
journey field by field with the function each step references, liveness and
j91's retirement; the stage and capture closures; every composite, fixture
and check of 3.6 to 3.8 with argv, scratch effects and each failure message,
including the success paths of both historical fixtures with the embedded
vars swapped for the bytes the digests pin.

### Not pinned by a test

- Real journeys against a built `lsh` (the partition's per-unit driven run,
  `lsh-bench run --binary <lsh> --only j92-released-compact-history-quarantines-without-compatibility,j2995-selector-scoped-historical-disposition-quarantine`);
  today both stop at their historical fixture step (7.1).
- `%+v` messages that print a non-nil pointer (an address): the eligible-plan
  failure with inputs present, the two-selector failure with inputs present,
  and the full texts of `pre-plan authority = …` and `exact abandon result = …`
  (only their prefixes are pinned).
- What `captureExactSelectedReviewerSlots` does with its `true` argument (B5's
  behavior; only that it reads STATUS for `issue1800Lineage` is observed).
- Directory-creation and write failures in the fixtures and in `save`, a
  `json.Indent` failure (unreachable), `decodeOrderedValue`'s non-string-key
  and unexpected-delimiter branches (unreachable), and a quarantine `Stat`
  that fails with something other than not-exist.
- B5's and B6's helpers themselves (`readCorrectionStatusForContract`,
  `frozenAuthorityInventory`, `requireUnmanagedShippedGate`): exercised, but
  specified by their own units.

## 7. Defects and oddities (pinned as-is)

1. **The digest constants do not match the embedded files, so both live
   journeys fail at their fixture step.** `issue2879Digest` is the SHA-256
   of the v2.2.4 record before the rename rewrote it (its two `schema`
   values back to `gentle-ai.…` and its revision back to
   `sha256:a3a11e21759e3c36b32f17ccb1d15995029226661e38b2ca9ba9bf79e676ceab`);
   `issue2995ApprovedDigest` and `issue2995EscalatedDigest` are the SHA-256
   of the 2995 files with every `gentle-ai` replaced by `lsh`, text that was
   never written to disk. `issue2879HistoricalFixture` therefore always
   fails with `released fixture digest drifted`, and
   `issue2995HistoricalFixtures` with
   `released fixture for review-a39b858db5f00bbb digest drifted from its PROVENANCE pin`.
   The selector checks of 3.8 compare against the same drifted constants.
2. **The "released" records are not all released bytes.** The 2879 file was
   edited by the rename (schemas `lsh.…`, revision re-derived under
   `storeStatePrefix`), while its comment still claims the exact bytes of an
   asset it now names `lsh_2.2.4_linux_amd64.tar.gz`. The 2995 files are
   untouched (`gentle-ai` schemas, a `gentle-ai.review-result-disposition-authorization/v1`
   text, revisions under `gentle-ai.review-state/v2\x00`), so
   `loadStoreRecord` refuses them; no code path loads them.
3. **`issue2879Decoy` only works on the edited 2879 bytes**: on the true
   released bytes `loadStoreRecord` refuses with the fidelity message before
   anything runs.
4. **Messages and keys still name the retired damaged-store axis**:
   `loadStoreRecord`'s refusal points at `axis_damaged_store.go` (the code
   is now in `store_record.go`), and the scratch keys start with
   `damaged-store/`.
5. **`dispositionAuthorization`'s comment says "seven-line"; it renders
   eight.** The class falls back to
   `content_mismatched_recovery_authorization` unless exactly one class is
   passed; every caller passes one, so the default never runs.
6. **`validDispositionSHA256` checks only the prefix and the byte length**,
   not that the 64 characters are hex.
7. **`abandonArgs` ignores its fourth parameter**; both calls pass `""`.
8. **`storeInspection.SanctionedExits[].LineageID` is tagged
   `successor_lineage_id`.** Several decoded fields are never read
   (`storeInspection` `Complete`, `Valid`, `Totals`, `Edges`; `storeStatus`
   `Complete`, `Authoritative`, `Status`, entry `Status` and `Problems`;
   `DispositionExecution.PlanDigest` and `AuthorityInventoryRevision`).
9. **`issue2995Execute` reads the remaining selector without validation**
   (a missing value panics with an index out of range) and compares the
   sibling with `issue2995ApprovedRecord` whatever lineage the selector
   names.
10. **`issue1800State` derives the store path itself** (its own `gitOut`
    call, trimmed) instead of `storeStatePath`.
11. **`issue1800Unchanged` says "after abandoned authorization"** although it
    runs after refused decoys, before any abandonment.
12. **`rejectIssue1800AbandonDecoys` patches argv by position** (index 7 for
    the revision, the last element for the authorization) and replaces the
    first `actor=bench` only.
13. **`issue2879Plan` leaves `z-unrelated` behind when it fails**, and its
    refusal message is the same for every failed condition.
14. **`issue2879Refuse` names its second case by the real reason**
    (`refused repair "quarantine released historical record" …`), and treats
    any quarantine `Stat` result other than not-exist as residue.
15. **The stale selector revision is 64 zeros without the `sha256:`
    prefix**, so the product may refuse it for its shape rather than for
    drift; the check accepts any stderr containing `no longer matches`.
16. **`proveIssue1800FreshReviewRequired` runs the gate before judging the
    status**, and builds the gate argv with `--cwd` before `--gate`.
17. **Capability declarations do not match the argv.** The mode step
    declares `[--cwd --json]` but passes `--scope`; the abandon steps declare
    no `--cwd` but pass it; j91's last step and the 2879 plan and decoy
    steps also run `review status` / `review inspect-authority`, which their
    capability does not name.
18. **j91 is dead data**: B6's retirement map drops it, so all of
    `journeys_issue1800.go`, `abandonArgs` and `proveStoreStatus` run only in
    tests.
19. **`save` is not atomic** (`os.WriteFile` over the record) and keeps an
    existing file's mode.
20. **The partition sized the unit at about 1,800 lines**; it is 1,294
    (582 + 250 + 196 + 266).

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `bench/journeys_id_collision_test.go` | deleted; rewritten as `bench/corpus_integrity_test.go` (`bench-tests-t1.md`) |
| `bench/journeys_manifest_test.go` | deleted; rewritten as `bench/corpus_manifest_test.go` (`bench-tests-t1.md`) |
