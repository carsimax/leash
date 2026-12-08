# Module `bench`, unit B8: behavior specification

Module: `github.com/gentleman-programming/gentle-ai/bench` (its own `go.mod`
inside `bench/`), `package main`. Nothing below depends on the module path.

Files of this unit (no build constraints): `journeys_local_gate_advance.go`,
`journeys_provider_capture.go`, `journeys_repository_context.go`,
`journeys_reviewed_superset.go`, `journeys_staged_delivery.go`,
`journeys_issue2906.go`, `journeys_issue_2031.go`, `journeys_issue_3565.go`,
`journeys_issue3587.go`. The file names are part of the contract (5.3); note
the mixed `issue_NNNN`/`issueNNNN` spelling. The rest of the package (B1 to
B7, see `docs/specs/go/bench-partition.md`) is not part of the unit and must
keep compiling against it; section 5 lists that seam.

## 1. Purpose

The unit holds the leaf journeys about delivery after review: a reviewed
base diff that survives a disjoint parent merge through a local bare remote
(j86), reviewed supersets and a moving advertised base (j82, j83), staged
validation after the terminal burn (j89), escalated changed-scope recovery
(j94), FINALIZE without a contract (j99), skill-registry with a literal dot
cwd (j3565), the opaque repository-context handle (j104), provider capture
retry (j105) and the last-event closure (j114).

| Surface | Entry points | What it does |
|---|---|---|
| journey constructors | `localGateBaseAdvanceJourneys`, `issue2031Journeys`, `reviewedSupersetJourneys`, `stagedDeliveryJourneys`, `issue2906Journeys`, `issue3565Journeys`, `repositoryContextJourneys`, `providerCaptureRetryJourneys`, `issue3587Journeys` | the journeys B3's `Journeys()` concatenates, in this order |
| fixtures | `approvedBaseDiffLocalMergeFixture`, `advanceParentDisjointlyAndStageMerge`, `reviewedSupersetFixture`, `publishReviewedPrefix`, `advanceReviewedSupersetAdvertisedMain`, `prepareWorkspaceDeliveryBaseline`, `stageWorkspaceDeliveryCandidate`, `unstageWorkspaceDeliveryCandidate`, `stageWorkspaceDeliverySubset`, `stageDifferentWorkspaceDeliveryCandidate`, `providerCaptureRetryFixture`, `stageIssue2031RecoveryTarget`, `issue3565ProjectSkillFixture` | build and prove one repository shape each |
| argv builders | `approvedBaseDiffLocalMergeSelectors`, `approvedBaseDiffLocalMergeGateArgs`, `providerCaptureRetryArguments`, `issue3565ListDotArgs`, `issue3565RefreshDotArgs` | argument vectors |
| types | `reviewedSupersetStatus`, `repositoryContextReference`, `repositoryContextStart`, `repositoryContextStatus` | JSON subsets the drives decode |
| composites | `startApprovedBaseDiffLocalMerge`, `captureApprovedBaseDiffLocalMergeLenses`, `captureApprovedBaseDiffLocalMergeEvidence`, `proveApprovedBaseDiffLocalMergeReceipt`, `executeApprovedBaseDiffLocalMergePrePush`, `startReviewedSupersetBaseDiff`, `proveReviewedSupersetReceipt`, `executeReviewedSupersetMovingBaseTransition`, `startProviderCaptureRetry`, `retryProviderCapture`, `driveRepositoryContextFreshProcesses`, `assertIssue2906MissingContractPreflight`, `negotiateIssue2031Recovery`, `captureIssue3587LensesAndClose` | multi-invocation steps |
| checks and readers | `readReviewedSupersetStatus`, `requireReviewedSupersetPrePushAllow`, `requireReviewedSupersetPrePRAllow`, `providerCaptureRetryStatus`, `assertOpaqueRepositoryContext`, `decodeRepositoryContextObservation`, `leaksRepositoryPath`, `issue3565VerifyListDot`, `issue3565VerifyRefreshDot` | After checks and status readers |
| capabilities | 4 `*Capability` vars | the CLI surface steps declare |

Dependencies: standard library only (`bytes`, `crypto/sha256`,
`encoding/hex`, `encoding/json`, `errors`, `fmt`, `os`, `path/filepath`,
`strings`). Everything else comes from B1 to B6 (5.2). The j94 journey uses
B4's `finalizeFailedCapability` (`review finalize [--cwd --evidence --failed]`)
and `finalizeAsFailedVerification` (writes `<Root>/failed-verification.txt` =
`go build ./... ok\ngo test ./... FAIL\n2 packages failed\n`, runs
`review finalize --evidence <path> --failed=true --cwd <Repo>` and ignores
the result; `bench-b4.md` 3.4).

Two remote-ish fixtures use real git only: the bare origin is B3's
`withRemote` (`<Home>/demo-remote.git`, `init --bare -q`, `origin` added,
`push -q -u origin HEAD`), and the "moving base" is a sibling clone under the
sandbox root that pushes to that bare origin. No network is touched.

### 1.1 Constants and fixed data

| Name | Value |
|---|---|
| `approvedBaseDiffLocalMergeJourneyID` | `j86-approved-base-diff-local-parent-merge-preserves-approved-receipt` |
| `approvedBaseDiffLocalMergeLineage` | `approved-base-diff-local-merge` |
| `approvedBaseDiffLocalMergePath` | `internal/auth/session.go` |
| `approvedBaseDiffLocalMergeAdvance` | `docs/parent-advance.md` |
| `reviewedSupersetJourneyID` | `j82-reviewed-superset-pre-push-allows-unpublished-subset` |
| `reviewedSupersetMovingBaseJourneyID` | `j83-pre-pr-moving-advertised-base-binds-merge-base` |
| `reviewedSupersetLineage` | `reviewed-superset-pre-push` |
| `reviewedSupersetPathA` | `docs/reviewed-a.md` |
| `reviewedSupersetPathB` | `docs/reviewed-b.md` |
| `reviewedSupersetBaseAdvancePath` | `docs/disjoint-base-advance.md` |
| `stagedDeliveryLineage` | `staged-validation-terminal-burn` |
| `providerCaptureRetryLineage` | `compiled-provider-capture-retry` |
| `issue2031EscalatedPredecessor` | `issue-2031-escalated-predecessor` |
| `issue3587Lineage` | `issue-3587-last-event-closure` |

All are untyped string constants. `stagedDeliveryPaths` is a package `var`
`[]string{"docs/alpha.md", "docs/bravo.md"}`.

Scratch keys the unit writes (all strings in `Sandbox.Scratch`):
`approved-base-diff-local-merge-` + `b0`, `b0-tree`, `c0`, `c0-tree`, `b1`,
`m`, `patch`; `reviewed-superset-` + `base`, `base-tree`, `prefix`, `tree`,
`head-tree`, `outgoing-paths`; `provider-capture-attempts`.

### 1.2 Capability declarations

Every one is a `*Capability` with `Verb` and `Flags` only (`Probe` nil).

| Var | Verb | Flags (in order) |
|---|---|---|
| `reviewedSupersetFinalizeCapability` | `review finalize` | `--cwd --lineage` |
| `providerCaptureRetryStatusCapability` | `review status` | `--cwd --contract --agent --lineage --next-transition` |
| `providerCaptureRetryCapability` | `review capture-result` | `--agent --repository-context --expected-revision --lineage --target --lens --order` |
| `finalizeActionEligibilityPreflightCapability` | `review finalize` | `--action-eligibility --next-transition --contract --cwd` |

## 2. Formats

### 2.1 Decode types

Field order, names and tags are a contract (the `%+v` messages of 3.3 print
them). No `omitempty`. Their zero-value `encoding/json` output is pinned:

```go
// reviewedSupersetStatus
// {"authority":null,"receipt":{"status":"","identity":""},"projection":{"base_tree":"","current_candidate_tree":"","paths_digest":"","paths":null}}
type reviewedSupersetStatus struct {
	Authority *struct {
		LineageID string `json:"lineage_id"`
		State     string `json:"state"`
	} `json:"authority"`
	Receipt struct {
		Status   string `json:"status"`
		Identity string `json:"identity"`
	} `json:"receipt"`
	Projection struct {
		BaseTree             string   `json:"base_tree"`
		CurrentCandidateTree string   `json:"current_candidate_tree"`
		PathsDigest          string   `json:"paths_digest"`
		Paths                []string `json:"paths"`
	} `json:"projection"`
}

type repositoryContextReference struct {
	Capability     string `json:"capability"`
	Handle         string `json:"handle"`
	Revision       string `json:"revision"`
	TargetIdentity string `json:"target_identity"`
}

type repositoryContextStart struct {
	LineageID         string                     `json:"lineage_id"`
	RepositoryContext repositoryContextReference `json:"repository_context"`
}

type repositoryContextStatus struct {
	Authority struct {
		LineageID string `json:"lineage_id"`
		Revision  string `json:"revision"`
	} `json:"authority"`
	TargetIdentity    string                      `json:"target_identity"`
	RepositoryContext *repositoryContextReference `json:"repository_context"`
}
```

`repositoryContextReference` values are compared with `==` (all four
fields).

### 2.2 The fake Claude launcher (j105), byte-exact

`<Root>/provider-bin/claude`, mode 0755:

```sh
#!/bin/sh
set -eu
prompt="$0.prompt"
attempts="$0.attempts"
cat > "$prompt"
attempt=0
if [ -f "$attempts" ]; then attempt=$(cat "$attempts"); fi
attempt=$((attempt + 1))
printf '%s\n' "$attempt" > "$attempts"
if [ "$attempt" -eq 1 ]; then exit 1; fi
subject=$(sed -n 's/.*"subject_hash":"\([^"]*\)".*/\1/p' "$prompt" | head -n 1)
test -n "$subject"
printf '{"subject_hash":"%s","inspection":{"status":"completed","paths":["candidate.go"]},"findings":[],"evidence":["inspected the complete frozen candidate"]}\n' "$subject"
```

(the file ends with that newline). Behavior: it saves stdin beside itself
(`claude.prompt`), increments `claude.attempts` (`<n>\n`), fails the first
attempt with exit 1 and no output, and on later attempts prints the result
for the subject hash of the first prompt line that has one (within a line
the **last** occurrence wins, 7.11); no subject fails.

### 2.3 Recovery authorization (j94)

Seven lines joined by `\n`, no trailing newline:

```text
lsh.review-recovery-authorization/v1
predecessor_lineage=issue-2031-escalated-predecessor
predecessor_revision=<authority revision from STATUS>
target_identity=<target_identity from STATUS>
successor_lineage=issue-2031-escalated-successor
actor=bench-maintainer
reason=authorize corrected escalated target with expanded delivery scope
```

### 2.4 Files written

- j104: `<Root>/foreign-context-reviewer.json` = B3's
  `synthesizeReviewerResult(subject, paths)` bytes.
- j114: `<Root>/issue-3587-reviewer-<round>.json` (round from 0), same
  generator.
- j3565: `<Repo>/skills/project-local/SKILL.md` =
  `---\nname: project-local\ndescription: project skill visible from literal dot cwd\n---\n\nUse the project skill.\n`
  (left untracked).

## 3. Behavior

Common rules. Git runs through B2's `Sandbox.git` (untraced, error
`git <args>: <err>: <stderr>`) or B4's `gitOut` (stdout with trailing `\n`
removed). Files go through `Sandbox.write` (parents created, 0644). "Status
read" means B3's `readStatusFor(r, selectors...)`: one counted run of
`review status --cwd <Repo> --contract lsh.review-integration/v2 --next-transition <selectors>`,
exit code ignored, trimmed stdout decoded as `statusEnvelope` (failure
`parse review status: <err> (stderr: <firstLine>)`). "Run the printed
command" means B3's `runPrintedTransition`: the execute command's words after
`lsh`, run in `Repo`, not a model run. `firstLine` is B1's. `%+v` messages
print the value given. Every fixture returns the first error.

### 3.1 Fixtures

**`approvedBaseDiffLocalMergeFixture`** (j86): B3's `baseRepoWithRemote`;
records `b0` = `rev-parse HEAD` and `b0-tree` = `rev-parse HEAD^{tree}`;
B3's `stageAuthCode`; `commit -qm "reviewed high-risk delivery"`; records
`c0` and `c0-tree` the same way. Origin's `main` stays at B0.

**`advanceParentDisjointlyAndStageMerge`** (j86), in order:
1. `clone -q <Remote> <Root>/parent-advance` (run in `Root`);
   `checkout -q -B main origin/main` there; sets `user.email`
   `bench@example.invalid` and `user.name` `Bench` there.
2. Writes `docs/parent-advance.md` = `# parent advance\n` in the sibling,
   `add -- docs/parent-advance.md`, `commit -qm "advance parent"`;
   `b1` = its HEAD; `push -q origin HEAD:main`.
3. In `Repo`: `fetch -q origin main`. Proof: HEAD must equal Scratch `c0`,
   else `HEAD before merge = %q, want C0 %q` (this runs after the push).
4. `merge -q --no-commit --no-ff origin/main`. Proof: `MERGE_HEAD` must be
   B1, else `MERGE_HEAD = %q, want B1 %q`.
5. `m` = `write-tree`; it must equal `merge-tree --write-tree <b1> <c0>`,
   else `staged merge tree M = %q, want conflict-free merge-tree %q`.
6. For the pairs (B0, C0) then (B1, M): `diff --name-only` must be exactly
   `internal/auth/session.go`, else `reviewed path identity <a>..<b> = %q`;
   the patch `diff --binary --full-index --no-ext-diff <a> <b> --` of B0..C0
   is stored as Scratch `patch`, and B1..M must equal it, else
   `B0-to-C0 patch does not equal B1-to-M`.
7. `diff --name-only <b0> <b1>` must be `docs/parent-advance.md`, else
   `parent advance paths = %q, want %q`.
8. Stores Scratch `b1` and `m`.

Outcome: `Repo` HEAD is still C0 with the merge staged
(`A  docs/parent-advance.md`), `MERGE_HEAD` = B1, origin `main` = B1.
j86's next fixture is B3's `commitStaged("merge disjoint parent advance")`,
which commits M with parents C0 and B1.

**`reviewedSupersetFixture`** (j82, j83): `baseRepoWithRemote`;
`checkout -q -b feature`; `push -q -u origin feature`. Proof: upstream
(`rev-parse --abbrev-ref @{upstream}`) must be `origin/feature`, else
`fixture feature upstream = %q, want origin/feature`. Records `base` = HEAD
and `base-tree`. Writes `docs/reviewed-a.md` = `# reviewed A\n\nFirst reviewed path.\n`
and `docs/reviewed-b.md` = `# reviewed B\n\nSecond reviewed path.\n`;
`add -- docs/reviewed-a.md`, `commit -qm "docs: reviewed A"`, records
`prefix` = HEAD; `add -- docs/reviewed-b.md`, `commit -qm "docs: reviewed B"`.
Proof: `diff --name-only <base>..HEAD` must be the two paths (A newline B),
else `fixture candidate paths = %q, want {%s,%s}`. Records `tree` =
`write-tree`. Origin `feature` and `main` both stay at the base.

**`publishReviewedPrefix`** (j82): `push -q origin <prefix>:feature`;
`fetch -q origin feature`; then reads HEAD, HEAD's tree, `@{upstream}`,
`diff --name-only @{upstream}..HEAD`, `rev-list --count @{upstream}..HEAD`
and `status --porcelain`. It requires HEAD != prefix, head tree = Scratch
`tree`, upstream = prefix, outgoing paths = `docs/reviewed-b.md`, count
`1` and a clean status, else
`reviewed-prefix publication proof failed: head=%s prefix=%s head_tree=%s receipt_tree=%s upstream=%s outgoing_paths=%q unpublished=%s status=%q`.
Then stores `head-tree` and `outgoing-paths`.

**`advanceReviewedSupersetAdvertisedMain`** (j83): `clone -q --no-checkout
<Remote> <Root>/main-advance`; `checkout -q -B main origin/main`; config
`user.email bench@example.invalid`, `user.name Bench`; writes
`docs/disjoint-base-advance.md` = `# Disjoint base advance\n`; `add --`,
`commit -qm "docs: advance main"`, `push -q origin main`; in `Repo`
`fetch -q origin main`. Proof: `diff --name-only <base>..origin/main` must
be `docs/disjoint-base-advance.md`, else `advertised main paths = %q, want %q`.
The feature checkout is not touched.

**Staged delivery** (j89), after `baseRepo`:
- `prepareWorkspaceDeliveryBaseline`: `docs/alpha.md` = `baseline alpha\n`,
  `docs/bravo.md` = `baseline bravo\n`, `add -- <both>`,
  `commit -qm "fixture: add tracked delivery baseline"`.
- `stageWorkspaceDeliveryCandidate`: writes `# Alpha\n` and `# Bravo\n`,
  `add -- <both>`. Proof: `diff --cached --name-only` must be
  `docs/alpha.md\ndocs/bravo.md`, else
  `staged workspace candidate paths = %q, %v` (paths, git error).
- `unstageWorkspaceDeliveryCandidate`: `reset -- <both>` (index back to the
  baseline, worktree keeps the candidate).
- `stageWorkspaceDeliverySubset`: `add -- docs/alpha.md`.
- `stageDifferentWorkspaceDeliveryCandidate`: `add -- docs/bravo.md`;
  writes `docs/alpha.md` = `# different index\n`, `add -- docs/alpha.md`,
  then writes `# Alpha\n` back (status `MM docs/alpha.md`, `M  docs/bravo.md`).

**`providerCaptureRetryFixture`** (j105): `baseRepo`; creates
`<Root>/provider-bin` (0755) and the launcher of 2.2; sets
`PathOverride = <Root>/provider-bin` (B2 puts it first on `PATH`) and
Scratch `provider-capture-attempts` = `<launcher>.attempts`. j105's second
fixture is B5's `stageWaveCandidate`.

**`stageIssue2031RecoveryTarget`** (j94): writes
`internal/auth/session.go` = `package auth\n\nfunc CheckToken(token string) bool {\n\treturn len(token) >= 16\n}\n`
and `docs/recovery.md` = `# Recovery scope\n`; `add internal/auth/session.go docs/recovery.md`.

**`issue3565ProjectSkillFixture`**: `baseRepo` and the SKILL.md of 2.4.

### 3.2 Argument builders

- `approvedBaseDiffLocalMergeSelectors(run, extra...)`: `--lineage
  approved-base-diff-local-merge --base-ref <Scratch b0>` then `extra`.
- `approvedBaseDiffLocalMergeGateArgs(gate)`: a builder returning
  `review validate --gate <gate> --lineage approved-base-diff-local-merge --base-ref <Scratch b1> --cwd <Repo>`,
  reading Scratch when called (empty `--base-ref` value when absent); never
  errs.
- `issue3565ListDotArgs` / `issue3565RefreshDotArgs`: ignore the sandbox and
  return `skill-registry list --json --cwd .` / `skill-registry refresh --cwd .`.
- `providerCaptureRetryArguments(status)`: requires a `collect` transition
  with exactly one input named `reviewer_result` and non-empty first-input
  arguments `repository-context`, `expected-revision`, `target`, `lens`,
  `order`, with `lineage` = `compiled-provider-capture-retry`; else
  `provider capture binding = %+v` (the NextTransition). Returns
  `review capture-result --agent claude-code --repository-context <v> --expected-revision <v> --lineage <v> --target <v> --lens <v> --order <v>`
  (no `--cwd`, no `--input`).

### 3.3 Composites and checks

**`startApprovedBaseDiffLocalMerge`** (j86): status read with the
selectors of 3.2. It must be `execute` of `review.start`, else
`committed base-diff START transition = %+v`. Runs the printed command;
nonzero exit: `committed base-diff START exited %d: <firstLine stderr>`.
B3's `rememberLineage` then copies lineage/target/revision; the lineage must
be the constant, else `START lineage = %q, want %q`.

**`captureApprovedBaseDiffLocalMergeLenses` / `...Evidence`**: B3's
`captureAllLensesFor` / `captureFinalEvidenceFor` with the 3.2 selectors.

**`proveApprovedBaseDiffLocalMergeReceipt`**: one counted run of
`review status --contract <v2> --next-transition --lineage approved-base-diff-local-merge --base-ref <b0> --cwd <Repo>`
(B4's `productArgsFor` puts `--cwd` last); decodes trimmed stdout as
`reviewedSupersetStatus`. Passes only with exit 0, valid JSON, a non-nil
authority with the constant lineage and state `approved`, receipt status
`present` with a non-empty identity, projection base tree = Scratch
`b0-tree`, candidate tree = Scratch `c0-tree`, and paths exactly
`[internal/auth/session.go]`. Otherwise
`approved B0/C0/P receipt was not proven: exit=%d status=%+v stderr=<firstLine>`.

**`executeApprovedBaseDiffLocalMergePrePush`**: status read with
`--lineage approved-base-diff-local-merge --gate pre-push --base-ref <b1>`;
must be `execute` of `review.validate` whose execute argument `gate` is
`pre-push`, else `post-merge STATUS transition = %+v, want approved pre-push validation`.
Runs the printed command and applies `requireReviewedSupersetPrePushAllow`.

**`startReviewedSupersetBaseDiff`** (j82, j83): as the j86 start with
selectors `--lineage reviewed-superset-pre-push --base-ref <Scratch base>`
and messages `committed reviewed-superset start transition = %+v`,
`committed reviewed-superset start exited %d: <firstLine>`,
`committed reviewed-superset start lineage = %q, want %q`.

**`readReviewedSupersetStatus`**: counted run of
`review status --contract <v2> --next-transition --lineage reviewed-superset-pre-push --base-ref <base> --cwd <Repo>`;
nonzero exit: `reviewed-superset receipt status exited %d: <firstLine>`;
bad JSON: `parse reviewed-superset receipt status: <err> (stderr: <firstLine>)`.

**`proveReviewedSupersetReceipt`**: requires a non-nil authority whose
lineage equals the **remembered** `Sandbox.Lineage` (not the constant), state
`approved`, receipt `present` with identity, base tree = Scratch
`base-tree`, candidate tree = Scratch `tree`, a non-empty paths digest and
paths exactly `[docs/reviewed-a.md, docs/reviewed-b.md]`; else
`approved full receipt was not proven: %+v`.

**`requireReviewedSupersetPrePushAllow(sandbox, observation)`**: decodes
trimmed stdout as B5's `waveGateResult`. Undecodable: with a nonzero exit
`reviewed supersets pre-push exited %d: <firstLine stderr>`, else
`parse reviewed-superset pre-push result: <err> (stderr: <firstLine>)`.
Passes when `allowed` is true, `result` is `allow` and `context.lineage_id`
equals `Sandbox.Lineage` (the exit code is not checked). Otherwise:

```text
reviewed supersets pre-push rejected: exit=%d result=%q allowed=%t receipt_tree=<Scratch reviewed-superset-tree> local_head_tree=<Scratch reviewed-superset-head-tree> receipt_paths={docs/reviewed-a.md,docs/reviewed-b.md} outgoing_paths={<Scratch reviewed-superset-outgoing-paths>} denial_stage=%q denial_code=%q gate=%+v; want allow for the monotonic unpublished subset
```

with stage and code from `context.denial` (empty when absent).

**`requireReviewedSupersetPrePRAllow`**: same decision; messages
`moving-base pre-PR exited %d: <firstLine>`,
`parse moving-base pre-PR result: <err> (stderr: <firstLine>)`, and
`moving advertised base pre-PR rejected: exit=%d result=%q allowed=%t denial_stage=%q denial_code=%q gate=%+v`.

**`executeReviewedSupersetMovingBaseTransition`** (j83): status read with
`--gate pre-pr --base-ref origin/main` (no lineage); must be `execute` of
`review.validate` with execute arguments `gate` = `pre-pr` and `base-ref` =
`origin/main`, else
`moving-base pre-PR transition = %+v, want review.validate --gate pre-pr --base-ref origin/main`.
Runs the printed command and applies `requireReviewedSupersetPrePRAllow`.

**`providerCaptureRetryStatus(r)`** (j105) returns the envelope and the raw
bytes of the single collect input: one counted run of
`review status --cwd <Repo> --contract <v2> --agent claude-code --lineage compiled-provider-capture-retry --next-transition`.
Nonzero exit: `provider STATUS exited %d: <firstLine>`. Untrimmed stdout is
decoded twice: as `statusEnvelope` (`decode provider STATUS: <err>`) and as
`next_transition.collect.inputs` raw messages (`decode exact provider STATUS binding: <err>`).
The raw input is returned only when there is exactly one, else nil.

**`startProviderCaptureRetry`**: the status must be `execute` of
`review.start`, else `provider START transition = %+v`. Splits the printed
command (B3's `printedCommandArguments`); every word exactly
`--consent=relay` becomes `--consent=granted`, and some word must be exactly
`--agent=claude-code`; both are required, else
`provider START did not carry the negotiated Claude binding: %v` (the
rewritten argv). Runs that argv plus `--focus reliability`; nonzero exit:
`provider START failed: <firstLine>`.

**`retryProviderCapture`**, in order:
1. Status (before); `providerCaptureRetryArguments` (its error returned);
   a missing raw input fails `provider capture has no pending binding: %+v`
   (unreachable, 7.6).
2. Runs the capture argv as a model run; exit 0 fails
   `first provider capture unexpectedly succeeded: <stdout>`.
3. The attempts file (Scratch path) must read exactly `1\n`, else
   `failed provider capture attempts = %q, %v; want first invocation`.
4. Status (after): no raw input fails `provider retry has no pending binding: %+v`;
   raw bytes not byte-identical to step 1's fail
   `failed provider capture changed the pending binding:\nbefore=<raw>\nafter=<raw>`.
5. Reruns the same argv (model run); nonzero exit:
   `valid provider result bound to the exact pending subject failed: <firstLine>`.
6. Attempts must read `2\n`, else
   `provider retry attempts = %q, %v; want two adapter invocations`.
7. Status: needs no error, authority lineage = the constant, state
   `approved`, an `execute` of `review.acknowledge-approved` with reason
   `approved_acknowledgement_required`; else
   `provider retry did not expose pending acknowledgement after its final capture: authority=%+v transition=%+v err=%v`.

The real product invokes the fake launcher inside capture-result; the bench
only reads its attempts file.

**`assertOpaqueRepositoryContext(handle, secrets...)`**, checks in order:
prefix `rctx2_` (`repository context is not an rctx2 handle: %q`); the rest
hex-decodes to exactly 32 bytes (`rctx2 handle is not a bare sha256 digest: %q`);
the rest is lowercase (`rctx2 handle is not canonical lowercase hex: %q`);
the decoded bytes are not valid JSON (`rctx2 handle decodes to structured data: %q`);
no non-empty secret is a substring of the whole handle
(`rctx2 handle is not opaque: %q leaks %q`).

**`leaksRepositoryPath(output, repo)`**: true when output contains `repo`,
or `repo` with every `\` doubled.

**`decodeRepositoryContextObservation(r, observation, value, label)`**:
nonzero exit `<label> exited %d: <firstLine>`; trimmed stdout into value,
else `parse <label>: <err>`. `r` is unused.

**`driveRepositoryContextFreshProcesses`** (j104):
1. `readStatusForContract(r, v2)` (no selectors); must be `execute` of
   `review.start`, else `repository-context START transition = %+v`.
2. Splits the printed command, rewrites every `--consent=relay` to
   `--consent=granted` (nothing required), runs it; decodes as
   `repositoryContextStart` (label `START`).
3. Requires a non-empty lineage, capability
   `review.opaque_repository_context`, handle prefix `rctx2_`, non-empty
   revision and target, else
   `START repository context = %+v, lineage=%q`. Then
   `assertOpaqueRepositoryContext(handle, Repo, Home)`. A START stdout that
   leaks `Repo` fails `START leaked repository path in its public envelope`.
4. Twice (attempt 1, 2): counted run of
   `review status --contract <v2> --lineage <lineage> --next-transition --cwd <Repo>`,
   decoded as `repositoryContextStatus` (label `STATUS retry <n>`); the
   context must be present and equal to START's, the authority lineage the
   START lineage with a non-empty revision, and the target the context's,
   else `STATUS retry %d changed repository context: authority=%+v context=%+v`;
   a leak fails `STATUS retry %d leaked repository path in its public envelope`;
   the same stdout is decoded into a `statusEnvelope` kept from the last
   attempt (`parse STATUS capture binding: <err>`).
5. The kept envelope must be `collect` with exactly one input, authority
   lineage = START lineage, top-level target = the context's, and first-input
   arguments `lineage`, `target`, `expected-revision` (= the context's
   revision), `repository-context` (= the handle) matching, with a non-empty
   subject hash; else
   `STATUS did not preserve target, repository/worktree context, and subject binding: %+v`.
6. Writes `foreign-context-reviewer.json` (2.4) with the envelope's
   `paths()` and runs
   `review capture-result --lineage <a> --target <a> --expected-revision <a> --lens <a> --order <a> --repository-context rctx2_AAAA…A (64 A) --input <file>`
   (no `--cwd`; B1 counts it as a model run). It must exit nonzero with
   stderr containing `repository context`, else
   `foreign repository context was not rejected: exit=%d stderr=%q` (firstLine).
7. One more status read as in step 4 (label `STATUS after foreign handle`);
   its context must still equal START's, else
   `foreign-handle refusal changed repository context: %+v`.

**`assertIssue2906MissingContractPreflight`** (j99): three cases in order,
`action eligibility only` (`--action-eligibility`), `next transition only`
(`--next-transition`), `both outputs` (both flags). Each case:
`os.MkdirTemp(<Root>, "issue2906-missing-contract-")` (removed when the
composite returns, so all three exist until then); a fresh B2 `newSandbox`
with the journey's binary rooted there; `baseRepo` in it (repo
`<caseRoot>/home/demo`); records `status --porcelain=v1` and HEAD; a
`journeyRun` sharing the journey's accumulator and step name with a fresh
probe runs `review finalize <flags> --cwd <caseRepo>` (not a model run).
Failures, in order, prefixed with the case name: exit 0
`<name> accepted missing --contract`; stderr lacking
`Error: --action-eligibility and --next-transition require --contract lsh.review-integration/v2`
→ `<name> diagnostic = %q, want %q` (trimmed stderr); stdout+stderr with
`operation_outcome_unknown` or `defect report` →
`<name> emitted generic fault or defect-report text`; changed status or
HEAD → `<name> mutated repository: status %q -> %q, HEAD %q -> %q`; an
existing `<caseRepo>/.git/lsh` → `<name> created authority state: %v` (the
stat error, `<nil>`); then a `defect-reports` check under it (unreachable,
7.5). Setup errors are wrapped as `<name> create isolated sandbox: …`,
`<name> create isolated repository: …`,
`<name> inspect repository [head] before|after invocation: …`.

**`negotiateIssue2031Recovery`** (j94):
1. `write-tree` in `Repo` (`derive staged issue #2031 recovery tree: %w`).
2. Status read `--lineage issue-2031-escalated-predecessor`; tree, authority
   revision and target must be non-empty, else
   `escalated changed-scope recovery anchors = tree=%q revision=%q target=%q, want non-empty`.
3. Requires authority lineage = predecessor, state `escalated`, candidate
   tree = the written tree, paths exactly
   `[docs/recovery.md, internal/auth/session.go]`, a `collect` with reason
   `recovery_authorization_required` and one input; else
   `escalated changed-scope status = %+v`. The input's capture operation
   must be `external.authorize_recovery` and its arguments `lineage`,
   `expected-revision`, `target`, `disposition` = predecessor, revision,
   target, `escalated`; else `escalated recovery collection = %+v`.
4. Status read with `--lineage <pred> --recovery-successor-lineage issue-2031-escalated-successor --recovery-reason "authorize corrected escalated target with expanded delivery scope" --recovery-actor bench-maintainer --recovery-authorization <2.3>`;
   it must decode and be `execute` of `review.recover`, else
   `authorized escalated recovery continuation = %+v, %v`. Its authority
   revision and target must be unchanged and its execute arguments
   `predecessor-lineage`, `expected-predecessor-revision`,
   `successor-lineage`, `disposition` (`escalated`) and
   `maintainer-authorization` (= 2.3 exactly) must match, else
   `authorized escalated recovery binding = %+v` (the Execute).
5. Runs the printed command; B5's `decodeWaveOperation(obs, "escalated changed-scope recovery")`
   (accepts the operation at top level or under `result`); it must name the
   successor, state `reviewing` and the target, else
   `escalated recovery successor = %+v, %v`.
6. Status read `--lineage issue-2031-escalated-successor`: authority
   successor, `reviewing`, same target, else
   `escalated recovery successor status = %+v, %v`.

**`issue3565VerifyListDot(sandbox, obs)`**: nonzero exit
`list --json --cwd . exited %d: <firstLine>`; untrimmed stdout decoded as an
array of `{name, scope, path}`
(`parse list --json --cwd . output: %w (stdout: <firstLine stdout>)`);
exactly one row (`list --json --cwd . returned %#v, want exactly the project skill`);
name `project-local` and scope `project`
(`list --json --cwd . row = %#v, want project-local/project/<want>`); an
absolute path (`list --json --cwd . path = %q, want an absolute project skill path`);
both paths stat (`stat listed skill path %q: %w`,
`stat expected skill path %q: %w`) and are the same file by
`os.SameFile` (`list --json --cwd . path = %q, want same file as <want>`).
`<want>` is `<Repo>/skills/project-local/SKILL.md`.

**`issue3565VerifyRefreshDot`**: nonzero exit `refresh --cwd . exited %d: <firstLine>`;
stdout containing `filesystem-root` or `skipped` →
`refresh --cwd . skipped instead of refreshing project registry: <firstLine stdout>`;
missing `Skill registry refreshed` →
`refresh --cwd . did not report a refreshed project registry: <firstLine stdout>`;
missing `<Repo>/.atl/skill-registry.md` →
`refresh --cwd . did not write the project registry: %w`.

**`captureIssue3587LensesAndClose`** (j114): up to 8 rounds. Each: status
read `--lineage issue-3587-last-event-closure`; it must be `collect` with at
least one input whose first is `reviewer_result`, else
`reviewer capture round %d offered %+v`; writes
`issue-3587-reviewer-<round>.json`; runs (model run)
`review capture-result --cwd <Repo> --lineage <a> --target <a> --expected-revision <a> --lens <a> --order <a> --input <file>`;
nonzero exit `capture reviewer round %d: <firstLine>`; untrimmed stdout
decoded as `{schema, operation, lineage_id, state}`
(`decode reviewer capture round %d: %w`). A schema other than
`lsh.review-last-event-closure/v1` continues; the terminal one must have
operation `review/capture-result`, the constant lineage and state
`approved`, else `terminal reviewer capture = %+v`, and ends the composite.
After 8 rounds: `reviewer captures never produced terminal last-event closure`.

**Inline closures**: j89's acknowledgement step, j105's last step and
j114's last step call B5's `requireAtomicLineageAcknowledged(r, <lineage>)`
with no selectors, `--agent claude-code`, and none respectively (its first
read is `review status --contract <v2> --next-transition --cwd <Repo> --lineage <l> [selectors]`).
j89's three validation Afters call B6's
`requireUnmanagedShippedGate(observation, "pre-commit")`.

### 3.4 Journeys

Notation: `name | Requires | Args (Repo /R, Scratch b1=B1) | marker`. Every
`Args` is B3's `productArgs(...)` (parts then `--cwd /R`) unless stated.
Requires names B3's `statusCapability` (`review status [--next-transition --contract --cwd]`),
`captureResultCapability`, `captureEvidenceCapability`,
`finalizeCapability` `[--cwd]`, `finalizeResultsCapability`,
`finalizeEvidenceCapability`, `validateCapability` `[--cwd --gate]`; B5's
`startNamedCapability` `[--cwd --lineage]`; B6's
`frozenLineageStatusCapability`; B4's `finalizeFailedCapability`; or 1.2.
No step sets `Skip`, `DeadEnd`, `ModelRun`, `AbortOnBlock`, `ByDesign` or
`Stdin`. Each constructor returns a fresh slice. The exact table is
`contractB8Declarations` in the contract test.

1. `localGateBaseAdvanceJourneys` → **j86**
   `j86-approved-base-diff-local-parent-merge-preserves-approved-receipt`,
   opted-in, Title `An approved base-diff receipt survives a disjoint local parent merge`,
   Source `issue #2388: explicit base-ref preserves the approved B0-to-C0 receipt when a disjoint B0-to-B1 parent advance is merged into C0`:
   `fixture: local bare origin, B0, and committed high-risk child C0 on P` (approvedBaseDiffLocalMergeFixture);
   `negotiate and execute committed base-diff START against B0 | statusCapability | composite=startApprovedBaseDiffLocalMerge`;
   `capture every selected high-risk lens | captureResultCapability | composite=captureApprovedBaseDiffLocalMergeLenses`;
   `finalize captured lens results | finalizeResultsCapability | review finalize --lineage approved-base-diff-local-merge --captured-results=true`;
   `finalize requests evidence | finalizeCapability | review finalize --lineage approved-base-diff-local-merge`;
   `capture final evidence | captureEvidenceCapability | composite=captureApprovedBaseDiffLocalMergeEvidence`;
   `finalize the approved receipt | finalizeEvidenceCapability | review finalize --lineage approved-base-diff-local-merge --captured-evidence=true`;
   `prove the approved receipt is bound to B0, C0, and P | statusCapability | composite=proveApprovedBaseDiffLocalMergeReceipt`;
   `fixture: sibling advances origin/main to B1 and local no-commit merge proves B1-to-M` (advanceParentDisjointlyAndStageMerge);
   `pre-commit allows the explicit B1 staged target | validateCapability | approvedBaseDiffLocalMergeGateArgs("pre-commit") | after=requireReviewedSupersetPrePushAllow`;
   `fixture: commit the proven merge tree M` (commitStaged("merge disjoint parent advance"));
   `STATUS keeps the approved receipt and prints pre-push validation | statusCapability | composite=executeApprovedBaseDiffLocalMergePrePush`.
2. `issue2031Journeys` → **j94** `j94-escalated-changed-scope-negotiates-recovery`,
   opted-in, `Escalated changed target: expanded scope negotiates recovery authorization`,
   `issue #2031: changed-target recovery must precede delivery-scope matching`:
   `fixture: repository` (baseRepo); `fixture: stage high-risk candidate` (stageAuthCode);
   `start high-risk review | startNamedCapability | review start --lineage issue-2031-escalated-predecessor`;
   `capture every review lens | captureResultCapability | composite=captureAllLenses`;
   `finalize captured review results | finalizeResultsCapability | review finalize --lineage issue-2031-escalated-predecessor --captured-results=true`;
   `finalize failed verification | finalizeFailedCapability | composite=finalizeAsFailedVerification`;
   `fixture: change candidate bytes and delivery scope` (stageIssue2031RecoveryTarget);
   `negotiate and execute escalated recovery authorization | statusCapability | composite=negotiateIssue2031Recovery`.
3. `reviewedSupersetJourneys` → **j82** then **j83**, both opted-in.
   j82 `Approved full receipt: pre-push allows the unpublished reviewed subset`,
   `#2127 ratified content-addressed authorization: an outgoing subset of the exact approved candidate remains authorized`:
   `fixture: feature tracks origin and commits reviewed paths A and B` (reviewedSupersetFixture);
   `negotiate and execute review start for the full candidate against main | statusCapability | composite=startReviewedSupersetBaseDiff`;
   `review finalize the full candidate | reviewedSupersetFinalizeCapability | review finalize --lineage reviewed-superset-pre-push`;
   `native status proves the approved receipt covers the exact full candidate and paths A and B | statusCapability | composite=proveReviewedSupersetReceipt`;
   `fixture: publish only reviewed prefix A and prove B remains unpublished` (publishReviewedPrefix);
   `pre-push allows the one-path unpublished subset B | validateCapability | review validate --gate pre-push | after=requireReviewedSupersetPrePushAllow`.
   j83 `Approved feature receipt: pre-PR binds the merge-base after advertised main advances`,
   `#2127 R2 ratified content proof: an advertised ref is a publication boundary, while the unique merge-base binds candidate comparison`:
   the same fixture; `negotiate and execute review start for the full feature candidate` (as j82's start);
   `review finalize the full feature candidate` (as j82's finalize);
   `fixture: sibling clone advances advertised main on a disjoint path and feature fetches it` (advanceReviewedSupersetAdvertisedMain);
   `negotiated pre-PR STATUS executes its exact printed validation for origin/main | statusCapability | composite=executeReviewedSupersetMovingBaseTransition`;
   `unqualified pre-PR validation against origin/main allows the approved feature candidate | validateCapability | review validate --gate pre-pr --base-ref origin/main | after=requireReviewedSupersetPrePRAllow`.
4. `stagedDeliveryJourneys` → **j89** `j89-staged-validation-is-informational-and-unmanaged`,
   opted-in, `#3587: staged validation is informational and unmanaged after the terminal burn`,
   `#3587 replaces staged receipt reuse with a terminal event; no staged validation authorizes delivery`:
   `fixture: repository` (baseRepo); `fixture: add a second tracked delivery path` (prepareWorkspaceDeliveryBaseline);
   `fixture: two-path workspace candidate staged` (stageWorkspaceDeliveryCandidate);
   `review the staged workspace candidate; zero lenses expose acknowledgement at START before burn | startNamedCapability | review start --lineage staged-validation-terminal-burn`;
   `the zero-lens terminal event leaves no staged authority | statusCapability | closure (3.3)`;
   `fixture: empty index after the terminal burn` (unstageWorkspaceDeliveryCandidate);
   `empty index pre-commit validation remains informational and unmanaged | validateCapability | review validate --gate pre-commit | after closure`;
   `fixture: only one formerly reviewed path staged` (stageWorkspaceDeliverySubset);
   `partial index pre-commit validation remains informational and unmanaged` (same gate step);
   `fixture: a different two-path index` (stageDifferentWorkspaceDeliveryCandidate);
   `different index pre-commit validation remains informational and unmanaged` (same gate step).
5. `issue2906Journeys` → **j99** `j99-issue-2906-finalize-missing-contract`,
   opted-in, `FINALIZE action outputs without a contract are preflight refusals`,
   `#2906: missing FINALIZE --contract is input validation, not an unknown outcome`:
   `fixture: repo` (baseRepo);
   `action eligibility and next transition require a contract | finalizeActionEligibilityPreflightCapability | composite=assertIssue2906MissingContractPreflight`.
6. `issue3565Journeys` → **j3565** `j3565-skill-registry-dot-cwd`,
   **untouched**, `#3565: skill-registry list and refresh honor literal dot cwd`,
   Source `https://github.com/Gentleman-Programming/gentle-ai/issues/3565`:
   `fixture: git project with a project-local skill` (issue3565ProjectSkillFixture);
   `list --json --cwd . reports the project skill as project-scoped | - | skill-registry list --json --cwd . | after=issue3565VerifyListDot`;
   `refresh --cwd . writes the project registry instead of filesystem-root skip | - | skill-registry refresh --cwd . | after=issue3565VerifyRefreshDot`
   (no `--cwd <Repo>` is appended; the run's working directory is `Repo`).
7. `repositoryContextJourneys` → **j104** `j104-repository-context-survives-fresh-process`,
   opted-in, `#3797: opaque rctx2 digest preserves target, repository/worktree, and subject integrity across fresh START and STATUS processes`,
   `issue #3797: active rctx2 is an opaque authority-derived digest across fresh processes, carrying no filesystem path; rctx1 locators remain historical read-only only`:
   `fixture: repository` (baseRepo); `fixture: staged ordinary-code candidate` (stageOrdinaryCode);
   `drive fresh START, exact active-lineage STATUS retries, and foreign-handle refusal | frozenLineageStatusCapability | composite=driveRepositoryContextFreshProcesses`.
8. `providerCaptureRetryJourneys` → **j105** `j105-compiled-provider-capture-retries-same-binding`,
   opted-in, `Compiled provider capture retries the same pending binding after a transport failure`,
   `issue #3138: Go owns provider capture binding and retry lifecycle`:
   `fixture: isolated Claude provider fake` (providerCaptureRetryFixture);
   `fixture: stage candidate` (stageWaveCandidate);
   `negotiate and start the Claude provider review | providerCaptureRetryStatusCapability | composite=startProviderCaptureRetry`;
   `failed provider capture preserves the exact pending binding and its retry closes | providerCaptureRetryCapability | composite=retryProviderCapture`;
   `the final provider capture awaits exact acknowledgement before it burns the completed lineage | statusCapability | closure (3.3)`.
9. `issue3587Journeys` → **j114** `j114-last-reviewer-capture-closes-and-burns`,
   opted-in, `The last admitted reviewer capture closes a clean 4R review with pending acknowledgement`,
   `issue #3797: FINALIZE is not a public phase; exact acknowledgement is the only approved terminal continuation`:
   `fixture: repository` (baseRepo); `fixture: staged high-risk candidate` (stageAuthCode);
   `start exact high-risk lineage | startNamedCapability | review start --lineage issue-3587-last-event-closure`;
   `capture every lens; the final capture reduces and emits acknowledgement | captureResultCapability | composite=captureIssue3587LensesAndClose`;
   `no review authority survives the exact acknowledgement | statusCapability | closure (3.3)`.

Live: B6's retirement map removes j82, j83, j86, j94 and j99, so
`Journeys()` keeps, in this order, j89, j3565, j104, j105, j114 (B3's map
then sets their review modes; the inline values above already match).
The journey phrases that B6's `journeys_atomic_review_test.go` searches for
(`#3587`, `staged`, `informational`, `unmanaged`, `#3797`,
`last admitted reviewer capture`, `acknowledgement`) come from these titles,
sources and step names.

### 3.5 Driven baseline

`lsh-bench run --binary <go build ./cmd/lsh> --only j89…,j3565…,j104…,j105…,j114…`
at commit 895e9e6a6: all five `completed`. j89's steps classify as
`out_of_band` blocks (`Error: approved acknowledgement names no live compact authority…`
and `invalidated: review enforcement is enabled but no review authority governs this candidate, so delivery follows ordinary repository policy`).
The retired five cannot be selected with `--only`.

## 4. Invariants

- Every journey passes B2's `validateCorpus`; IDs are unique across files
  (`journeys_id_collision_test.go`).
- Every fixture proves its repository shape from git's own answer
  (upstream, outgoing paths, merge heads, patch identity, staged paths)
  before the journey trusts it.
- Remote work is local only: a bare repository under the sandbox home and
  sibling clones under the sandbox root.
- Bindings sent back to the product (lineage, target, revision, lens, order,
  repository context, recovery arguments) are read from the product's
  latest output, never invented; the only invented values are the foreign
  `rctx2_` handle and the fixed recovery actor/reason.
- The opaque handle is checked against the repository path and HOME both as
  a handle and in every public envelope START/STATUS print.

## 5. Seam

Built mechanically with `go/types` (`golang.org/x/tools/go/packages`,
`Tests: true`, run inside `bench/`; scratch program under
`/private/tmp/claude-501/s/834082834942/b8-spec/`), counting identifiers
declared in the nine unit files and used in other files of the module (tests
included, `bench_b8_contract_test.go` not yet present). **12 identifiers flow
out, 110 flow in.** Fields of anonymous structs count separately.

### 5.1 Identifiers the unit defines and others use

```go
func localGateBaseAdvanceJourneys() []Journey  // journeys_local_gate_advance.go
func issue2031Journeys() []Journey             // journeys_issue_2031.go
func reviewedSupersetJourneys() []Journey      // journeys_reviewed_superset.go
func stagedDeliveryJourneys() []Journey        // journeys_staged_delivery.go
func issue2906Journeys() []Journey             // journeys_issue2906.go
func issue3565Journeys() []Journey             // journeys_issue_3565.go
func repositoryContextJourneys() []Journey     // journeys_repository_context.go
func providerCaptureRetryJourneys() []Journey  // journeys_provider_capture.go
func issue3587Journeys() []Journey             // journeys_issue3587.go
// journeys_reviewed_superset.go
const reviewedSupersetLineage, reviewedSupersetPathB  // untyped string
func requireReviewedSupersetPrePushAllow(sandbox *Sandbox, observation Observation) error
```

Users: B3's `journeys.go` (`Journeys()`, the nine constructors);
`journeys_id_collision_test.go` (the nine constructors, mapped to their
**file names**); `journeys_issue_3565_test.go` (`issue3565Journeys`);
`journeys_reviewed_superset_test.go` (`reviewedSupersetLineage`,
`reviewedSupersetPathB`, `requireReviewedSupersetPrePushAllow`). No other
unit's non-test code uses anything of B8. **`bench_b8_contract_test.go`
refers to every name of 1, 1.1, 1.2, 2.1 and 3** (and to
`retiredAtomicJourneyReplacements`, `runJourney`, `newAccumulator`): keep the
names and signatures or update that test in the same change.

### 5.2 Identifiers the unit uses from the rest of the module (110)

- **B1** (5; `classify.go`, `metrics.go`): `Observation` (`ExitCode`,
  `Stdout`, `Stderr`), `firstLine`.
- **B2** (37; `runner.go`): `Sandbox` (`Binary`, `Home`, `Lineage`,
  `PathOverride`, `Remote`, `Repo`, `Root`, `Scratch`; methods `git`,
  `write`), `newSandbox`, `journeyRun` (`sandbox`, `probe`, `accumulator`,
  `step`; method `run`), `newCapabilityProbe`, `Journey` (`ID`, `Title`,
  `Source`, `Review`, `Steps`), `Step` (`Name`, `Fixture`, `Requires`,
  `Args`, `Composite`, `After`), `Capability` (`Verb`, `Flags`),
  `reviewOptedIn`, `reviewUntouched`.
- **B3** (47; `journeys.go`, `journeys_review_helpers.go`): `statusEnvelope`
  (`Authority`, `TargetIdentity`, `Projection`, `NextTransition`; methods
  `argument`, `executeArgument`, `paths`) and 16 anonymous-struct fields
  (`LineageID`, `State`, `Revision`, `CurrentCandidateTree`, `Paths`,
  `Kind`, `ReasonCode`, `Collect`, `Inputs`, `Name`, `CaptureOperation`,
  `ArtifactSubject`, `SubjectHash`, `Execute`, `Operation`, `Command`); the
  capability vars `statusCapability`, `captureResultCapability`,
  `captureEvidenceCapability`, `finalizeCapability`,
  `finalizeResultsCapability`, `finalizeEvidenceCapability`,
  `validateCapability`; `baseRepo`, `baseRepoWithRemote`, `stageAuthCode`,
  `stageOrdinaryCode`, `commitStaged`, `productArgs`, `rememberLineage`,
  `readStatusFor`, `readStatusForContract`, `runPrintedTransition`,
  `printedCommandArguments`, `captureAllLenses`, `captureAllLensesFor`,
  `captureFinalEvidenceFor`, `synthesizeReviewerResult`, `writeScratch`.
- **B4** (4; `journeys_edge.go`): `gitOut`, `productArgsFor`,
  `finalizeAsFailedVerification`, `finalizeFailedCapability`.
- **B5** (15; `journeys_wave1.go`, `journeys_wave3.go`): `reviewContractV2`,
  `startNamedCapability`, `stageWaveCandidate`, `decodeWaveOperation`,
  `waveGateResult` (`Result`, `Allowed`, `Context`; anonymous `Denial`,
  `Stage`, `Code`), `waveOperationResult` (`LineageID`, `State`,
  `TargetIdentity`), `requireAtomicLineageAcknowledged`.
- **B6** (2): `frozenLineageStatusCapability`
  (`journeys_frozen_lineage_resume.go`), `requireUnmanagedShippedGate`
  (`journeys_atomic_review.go`).

### 5.3 File names and build tags

No file carries a build constraint. `journeys_id_collision_test.go` maps
each constructor to its file name (`journeys_local_gate_advance.go`,
`journeys_issue_2031.go`, `journeys_reviewed_superset.go`,
`journeys_staged_delivery.go`, `journeys_issue2906.go`,
`journeys_issue_3565.go`, `journeys_repository_context.go`,
`journeys_provider_capture.go`, `journeys_issue3587.go`) for its messages,
and `TestJourneySourcesCoverTheWholeCorpus` requires every constructor to be
listed: keep the file-to-constructor mapping or update that test with it.

### 5.4 Names declared by test files

Non-test code must not declare names starting with `contractB8`, nor the
lists of `bench-b1.md` to `bench-b5.md` 5.4.

### 5.5 Documents and other modules

The partition (`bench-partition.md`) lists the unit; its B8 row reflects 5.1.
Nothing outside `bench/` refers to this unit.

## 6. Tests

| Test file | What of B8 | Superseded by the contract test? |
|---|---|---|
| `journeys_reviewed_superset_test.go` | `requireReviewedSupersetPrePushAllow` failure messages (typed denial, malformed and empty stdout, parse failure) | Yes: `TestContractB8RequireReviewedSupersetGates` covers every case. Delete it with the rewrite. |
| `journeys_issue_3565_test.go` | j3565's refresh step through `runJourney` with and without the registry | Yes: `TestContractB8Issue3565JourneyRuns` and `TestContractB8Issue3565Checks`. Delete it with the rewrite. |
| `journeys_id_collision_test.go` | ID uniqueness and the constructor-to-file map | No: corpus-wide. |
| `journeys_manifest_test.go` | the five live IDs | No: corpus-wide. |
| `journeys_atomic_review_test.go` | phrases in j89, j105, j114 declarations; j105/j114 acknowledgement | No: B6's pins (the contract test pins the same strings in full). |
| `bench_b3_contract_test.go` | review modes of all ten journeys | No: B3's table. |

Added: `bench/bench_b8_contract_test.go`, 30 tests (`TestContractB8…`). A
scripted shell stand-in replaces the binary: it answers the n-th process
start with a scripted stdout, stderr and exit code, can first run a shell
snippet in its working directory (to write the attempts file, stray files,
`.git/lsh`, the skill registry, or print `$PWD`), and records that
directory, so argv, order, cwd and model-run marks are observed through the
accumulator. Coverage: constants, `stagedDeliveryPaths`, the four
capabilities and the decode types' JSON; which journeys are live and that
the other five stay retired; every journey field by field with each `Args`
evaluated and the function each Fixture, Composite and After references;
every fixture against real git with a bare origin and sibling clones (topology,
Scratch keys and values, commit subjects and parents, index state, file
contents, the patch identity, and the HEAD, publication, advertised-main
and staged-path proof messages); the launcher bytes, mode and behavior; every
composite and check of 3.3 with its argv and messages; the dot-cwd journey run
end to end through `runJourney`.

### Not pinned by a test

- Real journeys against a built `lsh` (3.5 records one run).
- Proof failures that need a misbehaving git: the upstream proof of
  `reviewedSupersetFixture`, the candidate-path proof, `MERGE_HEAD`, merge
  tree, path-identity, patch and parent-advance proofs of
  `advanceParentDisjointlyAndStageMerge`; write and git failures generally.
- Messages that print a non-nil pointer with `%+v` (7.9): the full text of
  receipt failures with an authority present and of gate rejections with a
  denial present. Prefixes and the nil-pointer forms are pinned.
- The full `%+v` text of `statusEnvelope` and transition structs (only
  prefixes are pinned; they include B3's unexported `rawJSON`).
- `decode exact provider STATUS binding` (the first decode fails first for
  any input the second rejects), the 2906 setup-error wrappers, and the
  2906 defect-report branch (unreachable, 7.5).
- What `requireAtomicLineageAcknowledged` and `requireUnmanagedShippedGate`
  do beyond their first read and decision (B5's and B6's specs).

## 7. Defects and oddities (pinned as-is)

1. **Half the unit is dead data.** j82, j83, j86, j94 and j99 are removed
   by B6's retirement map (j99's listed replacement is j114, which tests
   something else), so their fixtures, composites and checks run only in
   tests.
2. **j86's pre-commit gate uses the pre-push superset check.**
   `requireReviewedSupersetPrePushAllow` says `reviewed supersets pre-push`,
   and prints reviewed-superset Scratch keys and paths A/B, which j86 never
   sets (empty values).
3. **Capability declarations do not match the argv.** j86's finalize steps
   declare `[--cwd]`/`[--cwd --captured-*]` but pass `--lineage`; j86's
   pre-commit and j83's last step pass `--lineage`/`--base-ref` under
   `validateCapability`; composite steps declare `statusCapability` but also
   run start, validate, recover and capture-result; j104 declares B6's
   eight-flag status capability for a drive that runs start and capture;
   j3565's product steps declare nothing.
4. **Several product runs carry no `--cwd`**: the provider capture argv,
   j104's foreign capture, and every printed command; they rely on the run's
   working directory being `Repo`.
5. **j99's defect-report check is unreachable**, because any `.git/lsh`
   already fails the authority-state check, whose message prints the nil
   stat error (`created authority state: <nil>`).
6. **`provider capture has no pending binding` is unreachable**: the
   argument check already demands exactly one input, which is when the raw
   binding is returned.
7. **The foreign handle is malformed**: `rctx2_` plus 64 uppercase `A` is
   not canonical, so the product may refuse it for shape rather than for
   belonging elsewhere; the check accepts any nonzero exit whose stderr
   contains the case-sensitive `repository context`.
8. **The opacity checks are weak by construction**: a hex handle can only
   contain hex-like secrets (a path never matches, while the secret `rctx2_`
   always would); 32 digest bytes are almost never valid JSON; and
   `leaksRepositoryPath` also flags sibling paths that start with `Repo`
   and doubles backslashes for a Windows path the macOS-only fork never has.
9. **`%+v` of a pointer prints its address**: `reviewedSupersetStatus.Authority`
   and `waveGateResult.Context.Denial`, so those failure texts are not
   reproducible.
10. **The two receipt proofs disagree on lineage**: j82's compares the
    authority with the remembered `Sandbox.Lineage`, j86's with the constant.
    j82 and j83 share the lineage name `reviewed-superset-pre-push` though
    j83 is a pre-PR journey.
11. **The launcher's subject extraction is greedy**: on a line with two
    `subject_hash` keys it takes the last one.
12. **Every capture-result is a model run**, whatever the caller passes
    (B1's `isCaptureResult`), so j104's foreign capture counts as one.
13. **j99's three case sandboxes all live until the composite returns**
    (deferred removal inside the loop), and the journey's own `baseRepo`
    fixture repository is never used by its composite.
14. **`decodeRepositoryContextObservation` takes an unused `*journeyRun`.**
15. **`approvedBaseDiffLocalMergeFixture` reads refs by ranging over maps**,
    so the order of its `rev-parse` runs varies (harmless).
16. **File and issue names are crossed**: j89 (#3587) lives in
    `journeys_staged_delivery.go` while `journeys_issue3587.go` holds j114
    (#3797); `issue_NNNN` and `issueNNNN` spellings are mixed; j3565's Source
    is the upstream gentle-ai issue URL.
17. **The bare origin's HEAD names no branch that exists** (git's built-in
    default), so the sibling clones check out `main` explicitly; j83 clones
    with `--no-checkout`, j86 without.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `bench/journeys_id_collision_test.go` | deleted; rewritten as `bench/corpus_integrity_test.go` (`bench-tests-t1.md`) |
| `bench/journeys_issue_3565_test.go` | deleted; covered by `bench/bench_b1_contract_test.go`, `bench/bench_b2_contract_test.go`, `bench/bench_b3_contract_test.go`, `bench/bench_b4_contract_test.go` and 4 more in `bench/` |
| `bench/journeys_manifest_test.go` | deleted; rewritten as `bench/corpus_manifest_test.go` (`bench-tests-t1.md`) |
| `bench/journeys_reviewed_superset_test.go` | deleted; covered by `bench/bench_b1_contract_test.go`, `bench/bench_b2_contract_test.go`, `bench/bench_b3_contract_test.go`, `bench/bench_b4_contract_test.go` and 4 more in `bench/` |
