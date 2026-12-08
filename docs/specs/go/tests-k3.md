# K3: source-scan and small text tests (internal/cli and five other packages)

Unit K3 rewrites, clean-room, 19 inherited test files listed in the "Keep and rewrite" table of `test-triage.md`
(row K3). A writer builds the new files from this document alone; then the originals are deleted in the same
commit. Every scenario, table row, assertion and failure message below has to survive. All files are internal
tests (same package as the code under test).

Note: `internal/components/agentguidance/retired_workflow_ratchet_test.go` shares a basename with the assets
ratchet but is **not** K3 (the triage row names `assets/retired_workflow_ratchet` only). Leave it alone.

**Snapshot.** Branch `feat/own-license-rewrite` at `c4aee893c`. All 30 test functions in scope pass today. Only
`TestReviewDueHasOneSourceOfTruth` (about 3.2 s, 7 real repositories), `TestCandidateDecline_UnmanagedDelivery_
ByteIdenticalToDisabled` (about 0.5 s) and `TestFreshSyncWritesNoRetiredWorkflowReferences` (about 0.5 s) are slow.

## Summary

| Original file (`_test.go` omitted) | Lines | Tests (subtests) | Proposed new file |
|---|---:|---:|---|
| cli/guard_population | 308 | 4 (6) | `internal/cli/guard_marker_scan_test.go` |
| cli/retired_workflow_text | 115 | 2 | `internal/cli/retired_workflow_cli_scan_test.go` |
| cli/retired_workflow_sync_ratchet | 81 | 1 (1 per agent; 1 today) | `internal/cli/retired_workflow_sync_output_test.go` |
| cli/review_named_continuation | 362 | 1 | `internal/cli/review_continuation_parse_test.go` |
| cli/review_stop_invariant | 328 | 4 | `internal/cli/review_stop_disposition_test.go` |
| cli/review_offer_absence_guard | 132 | 2 (2 + 4) | `internal/cli/review_offer_entrypoint_scan_test.go` |
| cli/review_pre_pr_composition_deletion | 117 | 2 | `internal/cli/review_retired_gate_calls_test.go` (with the next file's scan test) |
| cli/review_candidate_decline_downgrade | 166 | 2 | scan test into `review_retired_gate_calls_test.go`; e2e test into `internal/cli/review_decline_disabled_delivery_test.go` |
| cli/review_due_single_truth | 126 | 1 (7) | `internal/cli/review_due_agreement_test.go` |
| assets/bundled_skills | 27 | 1 (1) | `internal/assets/bundled_skill_parity_test.go` |
| assets/rdd_defect_workflow_skill | 60 | 1 | `internal/assets/defect_workflow_skill_text_test.go` |
| assets/retired_workflow_ratchet | 63 | 1 | `internal/assets/retired_workflow_asset_scan_test.go` |
| assets/skill_registry_contract | 23 | 1 | `internal/assets/skill_registry_text_test.go` |
| assets/store_branching_absence | 44 | 1 | `internal/assets/dispatcher_bypass_text_test.go` |
| components/engram/protocol_cadence | 68 | 3 | `internal/components/engram/protocol_save_cadence_test.go` |
| components/reviewassets/contract_v2 | 28 | 1 (1) | `internal/components/reviewassets/post_recovery_preflight_test.go` |
| reviewtransaction/candidate_readonly_guard | 52 | 1 (2) | `internal/reviewtransaction/candidate_files_readonly_test.go` |
| tui/screens/retired_workflow_text | 23 | 1 | `internal/tui/screens/retired_workflow_screens_test.go` |
| **total** | **2,123** | **30** | 18 new files |

None of the proposed names exists today (checked). Merging or splitting differently is fine; the two zero-caller
scans in `review_retired_gate_calls_test.go` may share one scanner taking a set of forbidden names, as long as each
keeps its own violation format (6.1, 6.2).

### Names the writer must keep

1. **Declarations other kept files use.** Found by compiling all six packages with the 19 originals emptied
   (`go test -c -gcflags=-e -overlay`). Only `internal/cli` breaks, and only on one name:

   | Name and signature | Declared in (original) | Used by |
   |---|---|---|
   | `reviewDispatchableReviewVerbs(t *testing.T) map[string]bool` | review_named_continuation | `review_integration_contract_guard_test.go:114` (K2, being rewritten now; `tests-k2.md` 3.3 calls it by this name) |

   Keep the exact name and signature. `internal/assets`, `internal/components/engram`,
   `internal/components/reviewassets`, `internal/reviewtransaction` and `internal/tui/screens` compile cleanly
   without the originals.

2. **Test function names that kept text points at** (strongly recommended: keep these exact names):
   - `TestPrePRComposition_ZeroCallers`: cited by `bench/journeys_wave1.go:1327` and `bench/journeys_wave5.go:81`.
   - `TestEveryNamedReviewContinuationIsStructurallyReal`: cited by `refusal_resolution_ratchet_test.go:7, 70` (K2;
     its rewrite may carry the citation over) and many specs.
   - `TestSourceStringsHaveNoRetiredWorkflowText`: cited by name in `cli-c3.md`, `cli-c4.md`, `cli-r1a.md` …
     `cli-r9.md`, `reviewtransaction-t5.md`.
   - `TestRDDDefectWorkflowSkillContract`, `TestProtocolFullUsesPerRequestSaveCadence`,
     `TestProtocolFullKeepsRulesAroundSaveCadence`, `TestProtocolSurfacesCarryNoEmphasisMarkers`,
     `TestRenderedV2ContractsNamePostRecoveryPreflight`: cited with line anchors in `docs/specs/prompts/**`.

   Every other test name is free, but must not collide in its package. Reusing the original names is the safe
   choice. In `internal/assets`, `TestRDDDefectWorkflowDescriptionIsNarrow` exists in another file and is **not**
   K3.

3. **Repository interface**: the marker grammar `// guard:population <family> <direction>: <claim>` (12 markers in
   production source today, listed in 1.7). It must not change.

## Shared dependencies (not part of K3; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| `reviewCommandDispatchVerbs(t) map[string]bool` | `review_integration_contract_guard_test.go` (K2, keep) | The verbs `review_facade.go`'s dispatch switches route (`tests-k2.md` 3.1). |
| `reviewStopTransitionCallRegexp` (`*regexp.Regexp`, group 1 = code) | `review_next_transition_docs_test.go` (K2, keep) | `reviewStopTransition\("([a-z_]+)"\)`. |
| `reviewStopReasonDocsSection(t, docs string) string` | same (K2, keep) | Text after the heading `### Continue after a stop reason code` up to the next heading of any depth; fatal if the heading is absent (`tests-k2.md` 4.1.4). |
| `reviewStopReasonDocsContinuations(t, section string) map[string]string` | same (K2, keep) | Table rows to code → continuation; grouped codes (`` `a`, `b` ``) each map to the same text; a code twice is fatal (`tests-k2.md` 4.1.5). Works on a whole document too. |
| `reviewModeHome(t) string`, `reviewEnabledHome(t) string`, `initReviewCLIRepo(t) string`, `runReviewCLIGit(t, repo, args...) string`, `decodeStrictReviewJSON(t, payload, target)`, `stubReviewConsole(t, interactive bool, answer string) *bytes.Buffer`, `disableReviewForClone(t, repo)`, `assertDisabledUnmanagedGate(t, runErr, payload) ReviewValidateResult`, `enableReviewStopHookRDD(t, repo)`, `stageReviewStopHookCandidate(t, repo)`, `reviewStopHookTestPayload(t, sessionID, cwd string, stopHookActive bool, extra map[string]any) string`, `reviewStopHookStateFile(home, sessionID string) string` | `testhelpers_test.go` (K0) | Specified in `tests-k0.md` (lines 370-530). Key facts: `reviewModeHome` sets HOME/USERPROFILE to a temp dir (no `t.Parallel`); `reviewEnabledHome` also writes review mode on into its state; `initReviewCLIRepo` = repo with one commit `base` holding `tracked.txt` = `base\n`; `enableReviewStopHookRDD` runs `review mode enable --cwd <repo> --scope global`; `stageReviewStopHookCandidate` writes `tracked.txt` = `changed\n` plus a new staged `service-token.ts` (high risk); the state file is `<home>/.lsh/review-stop-hook/v1/<session>.json`. |
| `writeReviewStartCandidate(t, repo, path, contents string, mode os.FileMode)`, `boundNegotiatedStartArgs(t, args []string) []string` | `review_start_contract_test.go` (K11, keep) | Writes one candidate file and `git add`s it if untracked; appends `--target <snapshot identity>` (plus `--projection workspace` when absent) to START args. |
| `runConsentRelayStart(t, args) *bytes.Buffer`, `decodeConsentQuestion(t, payload) ReviewIntegrationConsentResult`, `invocationArgs(t, invocation string) []string` | `review_consent_relay_test.go` (K11, keep) | `RunReview(args)` (fatal `negotiated START: …`), strict decode, and split of a printed `lsh review start …` line into router args (from `start` on). |
| `derivedRangeTerminalStatus(t, repo) ReviewTargetStatusResult` | `review_next_transition_terminal_test.go` (K13, keep) | `RunReview(["status","--cwd",repo,"--contract",ReviewIntegrationContractV2,"--next-transition"])`, strict decode, and validation against the published `status-v9.schema.json`. |
| `setSyncTestHome(t, home string)` | `sync_test.go` (kept; owner file, not in the triage) | Points the package seams `osUserHomeDir` and `backup.UserHomeDirFn` at `home`, makes `runCommand` a no-op and `cmdLookPath` return `/usr/local/bin/<name>`; restored at cleanup. |
| `scanShadowReadOnlySourceFile(path string) ([]string, error)` | `internal/reviewtransaction/shadow_readonly_guard_test.go` (**K4**, rewrite pending) | Specified as behavior in 17.2 so the K4 writer keeps it (or the K3 test gets an equivalent). |
| Production: `RenderDryRun`, `InstallResult`, `RunReviewStoreReset`, `RunSync`, `RunReview`, `RunReviewMode`, `runReviewStopHook`, `ReviewIntegrationContractV2` (`lsh.review-integration/v2`), `reviewNextTransitionExecute` (`"execute"`), `ReviewTargetStatusResult`, `ReviewAssessmentResult`, `ReviewFacadeStartResult`; test entrypoint `RunReviewFacadeValidate` (`review_context_entrypoints_test.go`); `reviewtransaction.GatePreCommit` (`pre-commit`); `catalog.AllAgents`, `catalog.MVPComponents`; `state.Write`, `state.Path`, `state.InstallState`; `model.Selection{SDDMode: model.SDDModeMulti}`; `assets.FS`, `assets.Read`, `assets.MustRead`; engram `protocolFull()`, `protocolSlim()`; `reviewassets.ReviewExecutionContractFor(model.AgentID) (string, error)`; screens `RenderComplete`, `RenderUninstallEngramScope`, `RenderUninstallConfirm`. | production | |

Paths are relative to the package directory of the test (the test working directory) unless they start with `../`.

---

## File 1: `internal/cli/guard_marker_scan_test.go`

Replaces `guard_population`. Theme: every `// guard:population` declaration in production source of `internal/cli`
and `internal/reviewtransaction` is well formed, sits on the line directly above an `if`, `switch` or `return`
statement, and names a family no other declaration uses. The scan checks structure only; whether a claim is true is
a review matter.

### 1.1 Vocabulary

- **Hint**: the substring `guard:population`.
- **Grammar** (Go RE2, applied to the normalized comment text, see 1.3):
  `^guard:population\s+([a-z0-9-]+)\s+(too-tight|too-loose|fail-closed):\s*(\S.*)$`. Group 1 = family, group 2 =
  direction (closed set of three), group 3 = claim (the "population"). Uppercase in the family, an unknown
  direction or an empty claim make the text malformed.
- **Production scope** (dir relative to `internal/cli` → label prefix): `.` → `internal/cli`;
  `../reviewtransaction` → `internal/reviewtransaction`.
- **Guard node**: an `*ast.IfStmt`, `*ast.SwitchStmt` or `*ast.ReturnStmt`. Nothing else (`TypeSwitchStmt`,
  `ForStmt`, assignments, declarations) counts.

### 1.2 Data model

A **declaration**: file label, line (the guard node's line), family, direction, population (the claim). An
**analysis**: a list of declarations and a list of problem strings.

### 1.3 Analyzer for one source (`analyzeSource(label, source) (analysis, error)`)

1. Parse with `go/parser.ParseFile(fset, label, source, parser.ParseComments)` in a fresh `token.FileSet`. A parse
   error is returned as the error (no analysis).
2. **Markers.** For every comment of every group in `file.Comments`: normalize by removing one leading `//`, then
   one leading `/*`, then one trailing `*/`, then trimming spaces (the three removals are each "if present", in
   that order, and the trim happens once at the end). Skip it unless the normalized text contains the hint. Its
   line is the line of the comment's **end** position. If the grammar does not match, the marker is malformed with
   the text `<label>:<line> has a malformed guard-population declaration` (format `%s:%d has a malformed
   guard-population declaration`). Otherwise store family, direction, claim. Markers live in a map keyed by line; a
   later marker on the same line replaces the earlier one.
3. **Binding.** Walk the whole file (`ast.Inspect`, every node, nested ones included). For each guard node, let `L`
   be the line of its start position (`if`, `switch` or `return` keyword). Look up the marker at **`L-1` only**
   (a trailing marker on line `L` itself does not bind; nothing at `L-2` binds). If there is one, mark it consumed;
   if it is malformed, append its text to problems; else append a declaration `{label, L, family, direction,
   claim}`. A marker is not exclusive: two guard nodes starting on the same line `L` both bind the marker at `L-1`
   (and then produce a duplicate family, 1.4).
4. **Orphans.** Every marker not consumed adds a problem: its malformed text if malformed, else `<label>:<line>
   guard-population declaration is not adjacent to an if, switch, or return guard node` (format `%s:%d
   guard-population declaration is not adjacent to an if, switch, or return guard node`, with the marker's line).
   The orphan order within one file is unspecified (map order); only the production aggregate is sorted.

### 1.4 Duplicate families (`duplicateFamilies(declarations) []string`)

In list order, remember the first declaration of each family. Each later declaration of a seen family adds
`guard-population family %q is declared twice: %s:%d and %s:%d` with (family, first file, first line, this file,
this line). Return nil for no duplicates. Pure function.

### 1.5 Production aggregate (`analyzeProduction(t) analysis`)

For each scope entry in order: `os.ReadDir(dir)` (`t.Fatal(err)`), which yields names sorted. Skip directories,
names not ending in `.go`, and names ending in `_test.go`. All other files are read (`t.Fatal(err)`) **regardless
of build tags** (so `*_darwin.go` and `*_unix.go` are included). Analyze with label `path.Join(prefix, name)` (slash
form, for example `internal/reviewtransaction/snapshot.go`); a parse error → `t.Fatalf("parse %s: %v", name, err)`
(bare file name). Concatenate declarations and problems; sort problems byte-wise.

**Label to path** (`sourcePath(t, label) string`): for each scope entry, if the label starts with `prefix + "/"`,
return `filepath.Join(dir, rest)` (so `internal/cli/sync.go` → `sync.go`, `internal/reviewtransaction/x.go` →
`../reviewtransaction/x.go`). No match → `t.Fatalf("no production directory for %s", label)`.

### 1.6 Test: the analyzer binds only adjacent guard nodes

Original `TestGuardPopulationAnalyzerBindsOnlyAdjacentGuardNodes`.

**Valid fixture** (label `synthetic/valid.go`). A `package synthetic` file whose one function `allowed(value int)
bool` holds, in order: a marker `guard:population synthetic-if too-tight: legitimate values are positive` directly
above `if value > 0 { return true }` (written over three lines); a marker `guard:population synthetic-switch
too-loose: legitimate values are small` directly above an empty `switch value { }` (two lines); a marker
`guard:population synthetic-return fail-closed: legitimate values are zero` directly above `return value == 0`. All
markers are `//` comments on their own line. The `return true` inside the `if` must not be directly below any
marker.

Expect: parse error → `t.Fatal(err)`. Exactly 0 problems and 3 declarations, else `t.Fatalf("valid declarations
were not bound: %+v", analysis)`. Declaration index 2 must have family `synthetic-return`, direction `fail-closed`,
population `legitimate values are zero`, else `t.Fatalf("declaration fields = %+v, want parsed family, direction,
and claim", got)`.

**Invalid table** (6 subtests, label `synthetic/invalid.go`). Each source is `package synthetic` plus what is
listed. Each must give 0 declarations and exactly 1 problem containing `want`; else `t.Fatalf("invalid declaration
did not fail closed with %q: %+v", want, analysis)`; parse error → `t.Fatal(err)`.

| Subtest name | Source after the package clause | want |
|---|---|---|
| `above a function` | marker `// guard:population arbitrary-if too-tight: this comment is not adjacent to a supported guard node` on the line directly above `func f() {}` | `not adjacent` |
| `separated by a blank line` | `func f(value bool) bool {` / marker `// guard:population detached too-tight: a blank line breaks adjacency` / empty line / `return value` / `}` | `not adjacent` |
| `above a non-guard statement` | `func f() int {` / marker `// guard:population assignment too-tight: an assignment is not a guard node` / `value := 1` / `return value` / `}` | `not adjacent` |
| `unknown direction` | `func f(value bool) bool {` / marker `// guard:population synthetic too-strict: the direction vocabulary is closed` / `return value` / `}` | `malformed` |
| `missing claim` | `func f(value bool) bool {` / marker `// guard:population synthetic too-tight:` (nothing after the colon) / `return value` / `}` | `malformed` |
| `malformed and orphaned` | marker `// guard:population Synthetic too-tight: family names are lowercase` on the line directly above `func f() {}` | `malformed` |

### 1.7 Test: duplicate families are rejected

Original `TestGuardPopulationDuplicateFamiliesAreRejected`. Fixture (label `synthetic/duplicate.go`): `package
synthetic`; `func f(value int) bool` with marker `guard:population shared-family too-tight: legitimate values are
positive` directly above `if value > 0 { return true }` (three lines), then marker `guard:population shared-family
too-loose: legitimate values are small` directly above `return value < 10`. Parse error → `t.Fatal(err)`.

- `duplicateFamilies(all declarations)` must have length 1 and its element must contain `"shared-family" is
  declared twice` (with the double quotes), else `t.Fatalf("duplicate family problems = %v, want one duplicate
  report", problems)`.
- `duplicateFamilies(first declaration only)` must be empty, else `t.Fatalf("single family reported as duplicate:
  %v", problems)`.

### 1.8 Test: every production declaration is adjacent and unique

Original `TestEveryGuardPopulationDeclarationIsAdjacentAndUnique`. Production aggregate; each problem →
`t.Error(problem)`; each duplicate-family problem → `t.Error(problem)`; then no declarations →
`t.Fatal("found no guard-population declarations; the production scan is not reading the scoped packages")`.

Today 12 declarations, 0 problems: `internal/cli/{restore_roots.go (workspace-restore-root),
review_asset_provenance.go (managed-asset-provenance), review_facade_exec.go (committed-correction-frozen-exclusion),
sync.go (persisted-sync-state-integrity)}` and `internal/reviewtransaction/{acknowledged_predecessor.go
(acknowledged-passive-delta), compact_store.go (authority-repair-removal), corrected_inspection.go
(corrected-inspection-handle-format), secure_open_directory_darwin.go (darwin-search-ancestor), snapshot.go
(nested-worktree-scope), snapshot_temp_base_unix.go (snapshot-temp-ancestor-shape, -owner, -write)}`.

### 1.9 Test: production markers fail closed when detached or malformed

Original `TestProductionGuardPopulationMarkersFailClosedWhenDetached`. For each production declaration: read
`sourcePath(file)` (`t.Fatal(err)`), split on `\n`. The marker is on line `line-1`, so its 0-based index is
`line-2`. Two mutations (order free):

- `detached`: insert one empty line right after the marker line (a copy; the original slice is not modified).
- `malformed`: in a copy, replace the first occurrence of `" " + direction + ":"` in the marker line with
  ` bogus:`.

Re-join with `\n` and analyze under the same label. Parse error → `t.Fatalf("parse %s mutation of %s: %v", name,
file, err)`. Zero problems → `t.Errorf("%s marker for family %q in %s was accepted", name, family, file)`.

---

## File 2: `internal/cli/retired_workflow_cli_scan_test.go`

Replaces `retired_workflow_text`. Theme: SDD and OpenSpec (retired in v4.0.0) never appear as current features in
CLI output or in string literals of the CLI and TUI packages.

### 2.1 Shared pattern

`retiredWorkflowText` (or any local name; it is also used by file 3): RE2 `(?i)sdd|openspec`, unanchored. It also
matches those letters inside longer words.

### 2.2 Test: CLI help shows no retired workflow text

Original `TestCLIHelpShowsNoRetiredWorkflowText`. Outputs:

| Name | Output |
|---|---|
| `dry-run` | `RenderDryRun(InstallResult{Selection: model.Selection{SDDMode: model.SDDModeMulti}})` |
| `review store-reset --help` | stdout of `RunReviewStoreReset([]string{"--help"}, &buf)`; an error → `t.Fatalf("%s: %v", name, err)` |

For each, the first match → `t.Errorf("%s shows retired workflow text %q:\n%s", name, match, output)`.

### 2.3 Test: source strings have no retired workflow text

Name (keep): `TestSourceStringsHaveNoRetiredWorkflowText`. A ratchet over every string literal.

- **Scanned**: root `.` (only `internal/cli/*.go`, no subdirectories: `filepath.WalkDir` returns `SkipDir` for any
  directory other than the root) and root `../tui` (recursive, every subdirectory). Files must have extension
  `.go` and not end in `_test.go`. Today 91 + 24 = 115 files.
- **Parsing**: `parser.ParseFile(token.NewFileSet(), path, nil, 0)` (comments are not read); a parse error ends the
  walk and the test with `t.Fatal(err)`; so does a walk error.
- **Key** of a file: `filepath.ToSlash(filepath.Join("internal", "cli", path))`, which cleans to
  `internal/cli/<name>.go` or `internal/tui/<sub>/<name>.go`.
- **Literals**: every `*ast.BasicLit` of kind `token.STRING` (interpreted and raw strings, import paths and struct
  tags included), unquoted with `strconv.Unquote` (an unquote error skips it). If the value matches the pattern:
  if `allowlist[key][value]` exists, record it as seen; else `t.Errorf("%s: string literal names a retired
  workflow: %q", key, value)`.
- **Allowlist** (complete, keyed by file then exact literal value, with the reason):

  | File | Literal | Reason |
  |---|---|---|
  | `internal/cli/validate.go` | `unsupported sdd-mode %q (valid: single, multi)` | unreachable validation of an install flag field nothing assigns |

- After the walk: zero files scanned → `t.Fatal("no source files scanned")`. Each allowlist entry not seen →
  `t.Errorf("%s: allowlisted literal %q no longer appears; remove the entry", file, literal)`. The list can only
  shrink.

---

## File 3: `internal/cli/retired_workflow_sync_output_test.go`

Replaces `retired_workflow_sync_ratchet`. Theme: a fresh `lsh sync` writes no byte and no path naming a retired
workflow, for every agent.

Original `TestFreshSyncWritesNoRetiredWorkflowReferences`. One subtest per `catalog.AllAgents()` ID, named by the
ID (today only `claude-code`). In each:

1. `home := t.TempDir()`; `setSyncTestHome(t, home)`.
2. `state.Write(home, state.InstallState{InstalledAgents: [id], SelectionConfigured: true, Components: <IDs of
   catalog.MVPComponents() in order>, Persona: "gentleman"})` (`t.Fatal(err)`). Today the components are engram,
   skills, persona, permission.
3. `RunSync([]string{"--agents", id})`; error → `t.Fatalf("RunSync() error = %v", err)`.
4. `filepath.WalkDir(home, …)`, every entry (the root included). A walk error is returned and ends in
   `t.Fatal(err)`. The directory `<home>/.lsh/backups` is skipped entirely (`SkipDir`, checked before anything
   else for that entry): backups copy prior bytes.
   - If the entry's base name matches the pattern (2.1) → `t.Errorf("sync wrote a path naming a retired workflow:
     %s", path)` (directories and files).
   - Directories stop there. Files are read (error returned → fatal). The file counts as scanned unless it is
     `state.Path(home)` (the seeded state proves nothing), but the state file's lines are still checked.
   - Split on `\n`; each matching line → `t.Errorf("%s:%d: sync wrote a retired workflow reference: %s", path,
     index+1, strings.TrimSpace(line))`.
5. Zero scanned files → `t.Fatal("sync wrote no files to scan")`.

---

## File 4: `internal/cli/review_continuation_parse_test.go`

Replaces `review_named_continuation`. Theme: every `lsh review <verb>` continuation the product names in its own
string literals resolves to a dispatched verb, and every `--flag` attributed to it is defined on that verb's real
FlagSet. It proves the named command **parses**, not that it resolves the block (that is proven by execution
elsewhere). The set is derived from source, never from a hand table.

### 4.1 Patterns and constants

- Invocation: `lsh review ([a-z][a-z-]*)` (group 1 = verb). The letter right after `review ` excludes placeholders
  such as `lsh review <capabilities|...>`.
- Self-reference opener: `^review ([a-z][a-z-]*)[ :]` (anchored at the start of the literal, case-sensitive).
- Flag: `--([a-z][a-z0-9-]*)` (group 1 = name). Prose ` -- ` never matches.
- Rerun triggers: `rerun with`, `re-run with` (searched in the lowercased literal).
- App pre-dispatch: `args\[1\] == "([a-z][a-z-]*)"`.
- Verb usage line: `(?m)^\s+--([a-z][a-z0-9-]*)(?: <value>)?$`.
- The mode verb: `mode`.

### 4.2 Literal analysis (pure: `continuationsInLiteral(value) (sites, unattributed int)`)

A site has verb, flags (ordered, duplicates kept), and the whole literal; file and line are filled in by the
caller.

1. `matches` = all invocation matches with indexes. `prefixEnd` = start of the first match, or `len(value)` when
   there is none.
2. **Prefix (self-reference)**: `prefixFlags` = flag names in `value[:prefixEnd]` (not narrowed to one line). If it
   is non-empty **and** the lowercased whole literal contains a rerun trigger: if the opener regex matches the
   whole literal, add a site `{verb: opener group 1, flags: prefixFlags}` first; otherwise count one unattributed.
3. **Invocations**: for match `i`, the segment runs from the end of the match (right after the verb) to the start
   of match `i+1` (or the end of the literal). Narrow it to its argv (4.3), extract flag names, and add a site
   `{verb: group 1, flags}`. A site with no flags is still a site.

### 4.3 Argv narrowing (pure)

A command line ends at its newline unless that line, with trailing spaces and tabs removed, ends in `\`. Scan the
segment for newlines from the start: at each newline, take everything from the segment start up to that newline;
if it does not end in a backslash (after the trim), return it; otherwise continue after that newline. With no
further newline, return the whole segment. So flags on later prose lines are not attributed to the command above.

### 4.4 Site collection (`collectSites(t) []site`)

For dirs `.` and `../reviewtransaction` in that order: `os.ReadDir` (`t.Fatal(err)`); keep non-directory names
ending in `.go` and not in `_test.go`; sort them; one `token.FileSet` per dir. Parse each with mode `0` (no
comments; `t.Fatalf("parse %s: %v", path, err)`, where path = `filepath.Join(dir, name)`). For every
`*ast.BasicLit` of kind STRING that unquotes cleanly, run 4.2; each site gets `file = path` (for example
`review_facade.go` or `../reviewtransaction/foo.go`) and `line` = the literal's start line. Sum unattributed counts;
if positive, `t.Logf("%d rerun-style literal(s) named a flag with no resolvable verb in the same literal; out of
scope for this guard", n)`.

### 4.5 `reviewDispatchableReviewVerbs(t) map[string]bool` (keep name and signature)

1. `verbs := reviewCommandDispatchVerbs(t)` (K2). Empty → `t.Fatal("found no dispatched review command verbs in
   review_facade.go; the extraction is stale")`.
2. Read `../app/app.go` (`t.Fatal(err)`). Block: find the first occurrence of the exact text two tabs, `case
   "review":`, newline. Absent → ``t.Fatal("internal/app/app.go has no `case \"review\":` arm; the extraction is
   stale")``. The block is the text after it, up to (not including) the next occurrence of two tabs followed by
   `case "`, or to the end of the file.
3. All pre-dispatch matches in the block; none → ``t.Fatal("found no review sub-verb pre-dispatch in
   internal/app/app.go's `case \"review\":` block; the extraction is stale")``. Add each group 1 to `verbs` (the
   returned map is the K2 map, mutated). Today the block pre-dispatches `mode` and `consent`.

### 4.6 Verb flags (`verbFlags(t, verb) map[string]bool`)

Run the real command with `--help` into a buffer: for `mode`, `RunReviewMode([]string{"status", "--help"}, &buf)`
(mode builds its FlagSet after the operation word; every operation has the same set); for any other verb,
`RunReview([]string{verb, "--help"}, &buf)`. Error → ``t.Fatalf("`lsh review %s --help` failed: %v\n%s", verb, err,
usage)``. Start the set with `help` and `h`, then add group 1 of every usage-line match. A set of size ≤ 2 →
``t.Fatalf("`lsh review %s --help` listed no flags; the usage parsing is stale:\n%s", verb, usage)``.

### 4.7 Test: every named review continuation is structurally real

Name (keep): `TestEveryNamedReviewContinuationIsStructurallyReal`.

1. Sites (4.4). Fewer than 15 → `t.Fatalf("enumerated only %d named review continuations; the survey found far
   more, so the AST walk is broken", n)`. Log `enumerated %d named review continuations across %d source files`
   (distinct `file` values).
2. `verbs := reviewDispatchableReviewVerbs(t)`. For each site in order:
   - Verb not in `verbs` → ``t.Errorf("%s:%d names the continuation `lsh review %s`, but no such verb is dispatched
     (%q)", file, line, verb, literal)`` and go to the next site.
   - No flags → next site (no FlagSet lookup; some verbs have no flags at all, for example `review schema`).
   - Otherwise get the verb's flags (cached per verb) and, for each flag name, count it; a name not in the set →
     ``t.Errorf("%s:%d names `lsh review %s --%s`, but that verb's FlagSet defines no --%s (%q)", file, line, verb,
     name, name, literal)``.
3. Zero counted flags → `t.Fatal("no named continuation carried a single --flag; the flag extraction is broken")`.
   Log `checked %d named flags against real FlagSets`.

Today: 164 sites in 44 files, 235 flags checked, 5 unattributed rerun literals; no failures.

---

## File 5: `internal/cli/review_stop_disposition_test.go`

Replaces `review_stop_invariant`. Theme: every stop reason code `review_next_transition.go` emits has exactly one
disposition (terminal or caller-continuable), and that disposition agrees with whether its row in the docs table
and in the shipped ledger contract opens with the literal `Terminal`.

### 5.1 Data

- Terminal prefix: `Terminal` (checked with `strings.HasPrefix` on the continuation cell text).
- Disposition: `Terminal bool`, `Justification string` (non-empty prose), `ToolFault *bool` (set only for terminal
  codes: true when reaching the stop proves a code defect, an invariant violation; false for a legitimate terminal
  outcome such as a data-integrity finding or a stuck lineage; nil for caller-continuable codes). Write your own
  one-sentence justifications from the gist column; only non-emptiness is asserted.
- Classification (complete; 19 codes = the 19 codes the source emits today, `tests-k2.md` 4.1.6):

  | Code | Terminal | ToolFault | Gist of the justification |
  |---|---|---|---|
  | `acknowledged_predecessor_passive_delta` | true | false | range only adds passive content to an acknowledged candidate; delivery follows ordinary policy |
  | `target_already_acknowledged` | true | false | exact target already acknowledged, authority burned; changed targets stay eligible |
  | `captured_artifacts_unverifiable` | true | false | inspection failure of a captured artifact; maintainer inspects the store (data integrity, not a code defect) |
  | `captured_result_selection_unavailable` | true | true | internal invariant violation: every lens already captured yet routed here |
  | `corrected_candidate_unavailable` | false | nil | change the candidate so it differs from the frozen original, then rerun STATUS |
  | `empty_base_diff_bootstrap_required` | true | false | selected committed base yields no paths; only external bootstrap or another history shape helps |
  | `lens_context_budget_exceeded` | true | false | frozen reviewer evidence cannot fit; a smaller candidate starts a new review |
  | `acknowledged_boundary_reaches_head` | false | nil | boundary advanced to HEAD; a new commit is offered again |
  | `correction_context_budget_exceeded` | false | nil | `review abandon` is the exit a caller can run |
  | `managed_assets_outdated` | false | nil | the stop names the `lsh sync` command; then STATUS offers START again |
  | `correction_request_unavailable` | false | nil | conditionally continuable via manual abandonment with maintainer authorization |
  | `corrupted_or_unverifiable_authority` | true | false | repair preflight classified the authority unsupported; maintainer inspects |
  | `manual_intervention_required` | true | true | default branch of the authority-state switch; unmodeled state reached |
  | `missing_authority_binding` | true | true | internal invariant violation: current target but no binding resolved |
  | `native_stop_required` | true | false | genuinely stuck escalated lineage; maintainer review |
  | `recovery_scope_unchanged` | false | nil | change the candidate's target identity, then retry the scoped recover |
  | `staged_workspace_overlay_recovery_unavailable` | true | false | fresh target with no lineage; row names `--lineage` or dropping the overlay |
  | `unachievable_lens_slot` | false | nil | `lsh review capture-unachievable … --withdraw=true` retracts it on the same lineage |
  | `review_disabled` | false | nil | `lsh review mode enable`, then rerun the STATUS command |

  Totals: 11 terminal (3 tool-fault, 8 not), 8 caller-continuable.

### 5.2 Test: reason codes are classified

Original `TestReviewStopInvariantReasonCodesAreClassified` (`t.Parallel()`). Read `review_next_transition.go`
(`t.Fatal(err)`); all matches of `reviewStopTransitionCallRegexp` (K2); none → `t.Fatal("found no
reviewStopTransition(\"...\") call sites in review_next_transition.go; the extraction regexp is stale")`; source
codes = the set of group 1.

- Each source code without a classification → `t.Errorf("reason code %q is emitted by review_next_transition.go but
  has no entry in reviewStopInvariantClassification — classify it terminal (with a justification agreeing with the
  docs table) or fix it via a routing branch", code)` (next code). With an empty justification → `t.Errorf("reason
  code %q has an empty Justification in reviewStopInvariantClassification", code)`.
- Each classified code not in the source → `t.Errorf("reviewStopInvariantClassification classifies reason code %q,
  which review_next_transition.go no longer emits — remove its entry (it was fixed by routing, not by exemption)",
  code)`.

The messages name the table variable `reviewStopInvariantClassification`; keep that text even if the variable is
renamed. The dashes are U+2014.

### 5.3 Test: terminal classification agrees with the docs

Original `TestReviewStopInvariantTerminalClassificationAgreesWithDocs` (`t.Parallel()`). Read
`../../docs/review-integration.md` (`t.Fatal(err)`); `reviewStopReasonDocsSection`; `reviewStopReasonDocsContinuations`
on the section; empty → `t.Fatal("found no codes in the \"Continue after a stop reason code\" table in
docs/review-integration.md; the table heading or row shape moved")`. For each classified code:

- No docs entry → `t.Errorf("reason code %q has no docs row to cross-check
  (TestEveryReviewStopReasonCodeHasADocsContinuation should already have caught this)", code)`.
- `Terminal` differs from "continuation has the prefix" → `t.Errorf("reason code %q classified Terminal=%v here, but
  its docs/review-integration.md row %s open with the literal %q marker — a code whose docs row names a concrete
  command must not be classified terminal, and a code whose docs row is genuinely terminal must not be classified
  caller-continuable", code, terminal, word, "Terminal")` where `word` is `does` when the row has the prefix and
  `does not` otherwise.

### 5.4 Test: terminal classification agrees with the shipped contract

Original `TestReviewStopInvariantTerminalClassificationAgreesWithShippedContract` (not parallel). Read the file
`../../internal/assets/skills/_shared/review-ledger-contract.md` from disk (`t.Fatal(err)`) and pass the **whole
document** (no section cut) to `reviewStopReasonDocsContinuations`. Empty → `t.Fatal("found no stop-reason codes in
the shipped review-ledger contract; the table shape moved")`. Today 15 rows carry the 19 codes (grouped rows).

- Each row code not classified → `t.Errorf("shipped contract row %q is not a classified emittable code; a row
  nothing emits misroutes consumers", code)`.
- Each classified code without a row → `t.Errorf("classified code %q has no row in the shipped contract; a consumer
  receiving this stop cannot route it", code)` (next code).
- Terminal and the row lacks the prefix → `t.Errorf("code %q is classified terminal but its shipped row carries no
  %q marker: %q", code, "Terminal", first80)`; continuable and the row has it → `t.Errorf("code %q is
  caller-continuable but its shipped row opens with %q: %q", code, "Terminal", first80)`, where `first80` is the
  first `min(80, len)` bytes of the row text.

### 5.5 Test: the tool-fault column is well formed

Original `TestReviewStopInvariantToolFaultColumnIsWellFormed` (`t.Parallel()`). For each classified code: terminal
with nil ToolFault → `t.Errorf("reason code %q is terminal but has no ToolFault classification (task 5.1 requires
every terminal-proof row to get one of the two values)", code)`; continuable with non-nil ToolFault →
`t.Errorf("reason code %q is caller-continuable, so ToolFault does not apply and must stay nil, got %v", code,
*toolFault)`.

---

## File 6: `internal/cli/review_offer_entrypoint_scan_test.go`

Replaces `review_offer_absence_guard`. Theme: the native review CLI entrypoints never reference the review offer or
core directly; review stays an explicit user choice.

### 6.1 Data and scanner

- Scoped files (closed list, relative to `internal/cli`): `review.go`, `review_assess.go`, `review_facade.go`,
  `review_mode.go`.
- Forbidden selectors: `OfferReviewAfterVerify`, `ReviewCore`.
- Tree scan: walk every node; for each `*ast.SelectorExpr` whose `X` is an identifier spelled exactly
  `reviewtransaction` and whose selector name is forbidden, add `<pos>: references reviewtransaction.<Name>`, where
  `<pos>` is `fset.Position(selector.Pos()).String()` (`file:line:col`). Any selector counts, not only calls (a
  type reference such as `reviewtransaction.ReviewCore` is a violation). Aliased imports are not seen.
- Source scan (`scan(filename, src)`): parse with mode 0 in a fresh FileSet; a parse error returns the single
  violation `err.Error()`.
- File scan (`scanFile(path) ([]string, error)`): parse from disk with mode 0; a parse error is returned as the
  error.

### 6.2 Test: the scanner catches known shapes (2 subtests)

Original `TestReviewOfferAbsenceGuardCatchesKnownShapesCLI`. Filename `synthetic_offer_absence_cli_test_input.go`.
"non-empty" must equal `wantViolation`, else `t.Fatalf("violations = %v (len=%d), want non-empty=%v", violations,
len, want)`.

| Subtest | Source | wantViolation |
|---|---|---|
| `clean source` | `package cli` and `func example() int { return 1 }` | false |
| `calls OfferReviewAfterVerify directly` | `package cli`; imports `context` and `github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`; `func example(ctx context.Context)` whose body calls `reviewtransaction.OfferReviewAfterVerify(ctx, "", reviewtransaction.OfferRequest{})` | true |

### 6.3 Test: the guard holds for the scoped files (4 subtests)

Original `TestReviewOfferAbsenceGuardHoldsForScopedCLIFiles`. Empty list → `t.Fatal("native review CLI entrypoint
inventory must not be empty")`. One subtest per file, named by the file name: `os.Stat` error →
`t.Fatalf("inventoried native review CLI entrypoint %q must exist: %v", file, err)`; scan error →
`t.Fatalf("scanReviewOfferAbsenceCLIFile(%s): %v", file, err)` (keep that function name in the text); any violation
→ `t.Fatalf("%s references offer/ReviewCore symbols outside the door: %v", file, violations)`.

---

## File 7: `internal/cli/review_retired_gate_calls_test.go`

Replaces the scan halves of `review_pre_pr_composition_deletion` and `review_candidate_decline_downgrade`. Theme:
deleted gate-authorization functions stay deleted: no production call names them.

### 7.1 Scan roots and walk

Roots: `<module root>/internal/cli` and `<module root>/internal/reviewtransaction`, absolute. The original derives
the module root from `runtime.Caller(0)` (the test file's directory, then `../..`, cleaned); `runtime.Caller` not ok
→ `t.Fatal("resolve pre-PR composition deletion test source")` (for the decline scan: `t.Fatal("resolve candidate
decline downgrade test source")`). Using `filepath.Abs(".")` and `filepath.Abs("../reviewtransaction")` is an
acceptable equivalent; keep absolute paths so violations stay clickable.

For each root: `os.ReadDir` error → `t.Fatalf("read %s: %v", root, err)`. Skip directories, names not ending in
`.go`, and names ending in `_test.go` (no subdirectories, no build-tag filtering). Parse each file from disk with
mode 0 in a fresh FileSet; error → `t.Fatalf("parse %s: %v", path, err)`. Walk every `*ast.CallExpr`: the callee
name is the identifier when `Fun` is an `*ast.Ident`, or the selector name when `Fun` is an `*ast.SelectorExpr`
(any receiver: package, value or method chain); any other `Fun` shape (index, paren, func literal) has no name. Pure
name match, no type resolution.

### 7.2 Test: pre-PR composition has zero callers

Name (keep): `TestPrePRComposition_ZeroCallers`. Forbidden name `EvaluateCompactPrePRChain`; each violation is the
call's position string (`file:line:col`). Non-empty → `t.Fatalf("EvaluateCompactPrePRChain is still called from
production code (must be zero after Slice 5's deletion): %v", violations)`.

### 7.3 Test: kill switch before composition is trivially preserved

Original `TestPrePRGate_KillSwitchBeforeComposition_TriviallyPreserved`. The same scan as 7.2; non-empty →
`t.Fatalf("#2239 requires composition never to run at all (not merely after the kill switch): %v", violations)`.
(It duplicates 7.2 on purpose: it is the named regression pin for issue #2239. Keep it.)

### 7.4 Test: candidate decline has zero callers

Original `TestCandidateDecline_ZeroCallers`. Forbidden names `ResolveCandidateDeclineForGate` and
`RecordCandidateDecline`; each violation is `<position>: <name>`. Non-empty → `t.Fatalf("candidate decline gate
authorization is still constructed from production code (must be zero after Slice 6's deletion): %v",
violations)`.

---

## File 8: `internal/cli/review_decline_disabled_delivery_test.go`

Replaces the e2e half of `review_candidate_decline_downgrade`. Original
`TestCandidateDecline_UnmanagedDelivery_ByteIdenticalToDisabled`. Theme: a candidate declined at START and then
gated with reviews disabled produces output byte-identical to the same candidate never declined; a decline leaves
no durable trace.

Constants: candidate path `scripts/deploy.sh`, contents `#!/bin/sh\necho deploy\n`, mode `0o644`; lineage
`review-decline-downgrade-byte-identical`.

1. **Declined repo** (built first): `reviewEnabledHome(t)`; `repo := initReviewCLIRepo(t)`; `stubReviewConsole(t,
   false, "")` (non-interactive); `writeReviewStartCandidate(t, repo, path, contents, 0o644)`. Question:
   `decodeConsentQuestion(t, runConsentRelayStart(t, boundNegotiatedStartArgs(t, ["start", "--contract",
   ReviewIntegrationContractV2, "--cwd", repo, "--lineage", lineage, "--consent", "relay"])).Bytes())`. Decline:
   `runConsentRelayStart(t, invocationArgs(t, question.Choices[1].Invocation))` (choice index 1 is the decline
   answer; index 0 grants). Strict-decode the output into `ReviewFacadeStartResult`; `Action != "declined"` →
   `t.Fatalf("decline did not record: %#v", result)`. Then `runReviewCLIGit(t, repo, "add", path)` and
   `disableReviewForClone(t, repo)`.
2. **Control repo** (built second): `reviewEnabledHome(t)` again (a new HOME; it stays current for step 3, so both
   gates below run under the control repo's HOME, as today); `initReviewCLIRepo`; `writeReviewStartCandidate` with
   the same arguments; `git add <path>`; `disableReviewForClone`.
3. For each repo, declined first: `err := RunReviewFacadeValidate([]string{"--cwd", repo, "--gate",
   string(reviewtransaction.GatePreCommit)}, &buf)`, then `assertDisabledUnmanagedGate(t, err, buf.Bytes())`.
4. Outputs differ (`bytes.Equal`) → `t.Fatalf("declined candidate's disabled-unmanaged output is not
   byte-identical to a never-declined candidate's:\ndeclined:\n%s\ncontrol:\n%s", declined, control)`.

---

## File 9: `internal/cli/review_due_agreement_test.go`

Replaces `review_due_single_truth`. Theme: for the same candidate, the STATUS-plus-assess decision and the Stop
hook agree on whether a review is due. Policy: only high risk is due; medium and passive candidates are not.

### 9.1 Local helpers (names free)

- **Offered START** (pure, `ReviewTargetStatusResult → bool`): true iff `NextTransition != nil`, its `Kind ==
  reviewNextTransitionExecute`, `Execute != nil` and `Execute.Operation == "review.start"`. Necessary, not
  sufficient.
- **Assess selectors** (pure, status → `[]string`): over `NextTransition.Execute.Arguments`, take the `Value` of the
  argument named `base-ref` and of the one named `committed-only` (last wins). If the trimmed base ref is empty or
  committed-only is not exactly `true`, return nil; else `["--base-ref", <base ref>, "--committed-only"]`.
- **Assess** (`(t, repo, status) ReviewAssessmentResult`): args `["assess", "--cwd", repo, "--json"]`, plus the
  assess selectors when STATUS offers START. `RunReview(args, &buf)`; error → `t.Fatalf("review assess: %v\n%s",
  err, out)`. Plain `json.Unmarshal` (not strict) into `ReviewAssessmentResult`; error → `t.Fatalf("decode review
  assess: %v\n%s", err, out)`.

### 9.2 Test: review due has one source of truth (7 subtests)

Original `TestReviewDueHasOneSourceOfTruth`. Rows (name, committed, stage, wantDue):

| Subtest name | Committed | Stage | wantDue |
|---|---|---|---|
| `medium workspace (#2997, stays not due)` | no | `writeReviewStartCandidate(t, repo, "tracked.txt", "changed\n", 0o644)` | false |
| `medium committed range (#4815)` | yes | same as above | false |
| `high workspace` | no | `stageReviewStopHookCandidate` | true |
| `high committed range` | yes | `stageReviewStopHookCandidate` | true |
| `passive workspace` | no | `writeReviewStartCandidate(t, repo, "docs/guide.md", "hello\n", 0o644)` | false |
| `passive committed range (fresh docs-only commit, not due)` | yes | same as above | false |
| `clean committed tree` | yes | nothing | false |

Each subtest:

1. `home := reviewModeHome(t)`; `repo := initReviewCLIRepo(t)`; `enableReviewStopHookRDD(t, repo)`.
2. If committed, before staging: `origin := <t.TempDir()>/origin.git`; via `runReviewCLIGit(t, repo, …)`: `init -q
   --bare <origin>`; `remote add origin <origin>`; `push -q origin HEAD:refs/heads/main`; `remote set-head origin
   main`.
3. Stage. If committed: `add -A`, then `commit -qm "work unit" --allow-empty`.
4. `status := derivedRangeTerminalStatus(t, repo)`. `due` = offered START **and** `assess(...).ReviewDue` (assess
   runs only when START is offered). `due != wantDue` → `t.Fatalf("due = %v, want %v: %#v", due, want,
   status.NextTransition)`.
5. Stop hook: stdin = `reviewStopHookTestPayload(t, "sess-single-truth", repo, false, nil)`;
   `runReviewStopHook([]string{"--agent", "claude-code"}, stdin, &stdout, &stderr)`; error → `t.Fatalf("Stop run:
   %v\nstderr: %s", err, stderr)`. `blocked` = trimmed stdout non-empty; `blocked != due` → `t.Fatalf("Stop blocked
   = %v but STATUS due = %v: %s", blocked, due, stdout)`.
6. The file `reviewStopHookStateFile(home, "sess-single-truth")` exists (`os.Stat` nil error) iff due; else
   `t.Fatalf("reminder recorded = %v but STATUS due = %v", exists, due)`.

Not parallel (HOME is set per test).

---

## File 10: `internal/assets/bundled_skill_parity_test.go`

Replaces `bundled_skills`. Original `TestPublicBundledSkillsMatchEmbeddedAssets`. One subtest per skill in the list
`["lsh-bench"]`, named by the skill. Read `../../skills/<skill>/SKILL.md` from disk (error → `t.Fatalf("ReadFile(public
source) error = %v", err)`) and the embedded `Read("skills/<skill>/SKILL.md")` (error → `t.Fatalf("Read(embedded
asset) error = %v", err)`). Bytes differ → `t.Fatal("public source skill and embedded distribution asset
differ")`.

## File 11: `internal/assets/defect_workflow_skill_text_test.go`

Replaces `rdd_defect_workflow_skill`. Name (keep): `TestRDDDefectWorkflowSkillContract`.

1. `content, err := Read("skills/lsh-review-defect-workflow/SKILL.md")`; error → `t.Fatalf("Read(%q) error = %v",
   path, err)`.
2. Read `../../skills/lsh-review-defect-workflow/SKILL.md` from disk (error → `t.Fatalf("ReadFile(source skill) error
   = %v", err)`); bytes differ from `content` → `t.Fatal("public source skill and embedded distribution asset
   differ")`.
3. Sections, in this order: `## Activation Contract`, `## Hard Rules`, `## Decision Gates`, `## Execution Steps`,
   `## Output Contract`, `## References`. Start with position −1; for each, its first index (`strings.Index`) must
   be strictly greater than the previous section's index (so present and in order), else `t.Fatalf("section %q
   missing or out of order", section)`.
4. `len(strings.Fields(content)) > 700` → `t.Fatalf("skill has %d words, want at most 700", words)` (frontmatter
   included; 512 today).
5. Each required substring missing → `t.Errorf("skill missing contract %q", s)`. The 20 required substrings
   (backticks are literal):
   `does not grant issue approval, label, review, exception, or merge authority`; `` `disabled/unmanaged` ``;
   `do not start receipt reviews or fabricate approval`; ``current `main` ``; `` `status:approved` ``;
   `superseded or conflicting`; `causal authority invariant`; `rollback boundary`; `every operator flow`;
   `one truthful black-box bench journey`; `actual runtime E2E proof`; `Synthetic proxy coverage`;
   `CodeGraph-first`; `dedicated worktree`; `behavior-first tests`; `source-mutating normalization`;
   `400 additions plus deletions`; `independent read-only`; `maintainer-owned`; `unresolved_authority_decisions`.
6. Each forbidden substring present → `t.Errorf("skill contains environment-specific dependency %q", s)`. Forbidden:
   `/home/`, `C:\Users\` (one backslash between and after), `local memory`.

## File 12: `internal/assets/retired_workflow_asset_scan_test.go`

Replaces `retired_workflow_ratchet` (assets). Original `TestEmbeddedAssetsHaveNoRetiredWorkflowReferences`.

- Pattern: `(?i)sdd|openspec`. Allowlist: path → reason, **empty today** (the mechanism stays: it may only shrink).
- `fs.WalkDir(FS, ".")` over every embedded entry (the trees `claude`, `engram`, `generic`, `skills`, names starting
  with `_` or `.` included). A walk error is returned → `t.Fatal(err)`.
- Each entry (directories and the root included) whose base name matches: if allowlisted, mark it seen; else
  `t.Errorf("%s: embedded path names a retired workflow", path)`.
- Files only: count it, split `MustRead(path)` on `\n`; each matching line: if the path is allowlisted mark it seen
  and continue, else `t.Errorf("%s:%d: retired workflow reference: %s", path, index+1, strings.TrimSpace(line))`.
- Zero files → `t.Fatal("no embedded assets scanned")` (59 today). Each allowlisted path never seen →
  `t.Errorf("%s is allowlisted but no longer names a retired workflow; remove the entry", path)`.

## File 13: `internal/assets/skill_registry_text_test.go`

Replaces `skill_registry_contract` (assets). Original `TestSkillRegistrySkillDelegatesGenerationToTheCLI`.
`Read("skills/skill-registry/SKILL.md")` (`t.Fatal(err)`). Missing `lsh skill-registry refresh --cwd <project>` →
``t.Fatal("skill-registry SKILL.md must generate the registry with `lsh skill-registry refresh --cwd <project>`")``.
Missing `Scan by hand only when that command is unavailable` → `t.Fatal("skill-registry SKILL.md must limit the hand
scan to when the CLI is unavailable")`. (Not the same as `internal/app/skill_registry_contract_test.go` or
`internal/components/agentguidance/skill_registry_contract_test.go`, which are other units.)

## File 14: `internal/assets/dispatcher_bypass_text_test.go`

Replaces `store_branching_absence`. Original `TestNoAssetInstructsActorsToBypassTheDispatcher` (issue #3814).
`fs.WalkDir(FS, ".")`; skip directories and paths not ending in `.md` (56 today). For each file
(`MustRead`), each forbidden phrase contained (case-sensitive) → `t.Errorf("%s instructs actors to bypass or
distrust the native dispatcher: %q", path, phrase)`. Forbidden: `do NOT invoke the dispatcher`, `do not invoke the
dispatcher`, ``always emits `artifactStore: openspec` ``, `cannot observe Engram-backed`. Walk error →
`t.Fatalf("walk assets: %v", err)`.

## File 15: `internal/components/engram/protocol_save_cadence_test.go`

Replaces `protocol_cadence`. Theme: the Engram protocol saves once per request (engram #2348), keeps the rules
around the cadence, and carries no emphasis markers. All checks are case-sensitive substring checks.

### 15.1 Test: full protocol uses per-request save cadence

Name (keep): `TestProtocolFullUsesPerRequestSaveCadence`. `got := protocolFull()`. Each required text missing →
`t.Errorf("protocolFull() missing cadence text %q", want)`:

1. ``Call `mem_save` without being asked after any of these:``
2. `When one request produces several fixes, save once when the request is done, unless a fix has a non-obvious root
   cause that deserves its own entry. A save can share a turn with other tool calls and does not need a turn of its
   own.` (one line, single spaces)
3. ``If yes, call `mem_save` before your final answer.``

Each stale text present → `t.Errorf("protocolFull() still carries per-trigger immediate-save text %q", stale)`:
``Call `mem_save` IMMEDIATELY``, `call mem_save NOW`.

### 15.2 Test: full protocol keeps the rules around the cadence

Name (keep): `TestProtocolFullKeepsRulesAroundSaveCadence`. Each missing → `t.Errorf("protocolFull() lost kept rule
%q", want)`. The 13 texts: `### Proactive save triggers`; `- A bug fix is completed, with its root cause`;
`Self-check at the end of each task`; `### Delivery guarantee — saving is not replying` (U+2014 dash);
`- **title**:`; `- **type**:`; `- **scope**:`; `- **topic_key**`; `- **content**`; `### Session close`;
`### After compaction`; `- **session_id**:`; `- **capture_prompt**:`.

### 15.3 Test: protocol surfaces carry no emphasis markers

Name (keep): `TestProtocolSurfacesCarryNoEmphasisMarkers`. Surfaces `full` = `protocolFull()`, `slim` =
`protocolSlim()`. Each banned text present → `t.Errorf("protocol %s still carries emphasis %q", name, banned)`.
Banned (10): `(mandatory`, `MANDATORY`, `MUST`, `NEVER`, `ALWAYS`, `ACTIVE`, `IMMEDIATELY`, `PROACTIVELY`,
`WITHOUT BEING ASKED`, `NOT optional`.

## File 16: `internal/components/reviewassets/post_recovery_preflight_test.go`

Replaces `contract_v2`. Name (keep): `TestRenderedV2ContractsNamePostRecoveryPreflight`. One subtest per agent in
`[model.AgentClaudeCode]`, named by the ID (`claude-code`). `contract, err := ReviewExecutionContractFor(agent)`
(`t.Fatal(err)`). The instruction is the concatenation (no extra separators) of:

1. ``After successful `review recover` into `reviewing` under the derived successor name, run the same selectorless
   v2 preflight from the same worktree: `` (ends with a space)
2. ``` `lsh review status --contract lsh.review-integration/v2 --agent ``` + agent ID + ``` --next-transition`,
   retaining target selectors but omitting START lens flags. ``` (ends with a space)
3. ``It binds the successor in that slot; follow only its returned `next_transition`.``

So for `claude-code` the middle reads `` `lsh review status --contract lsh.review-integration/v2 --agent claude-code
--next-transition` ``. Missing → `t.Errorf("rendered contract does not name the lens-free post-recovery entry and
routing rule")`. Contains `**Preflight only.**` → `t.Errorf("rendered contract still describes selectorless STATUS
as START-only")`.

## File 17: `internal/reviewtransaction/candidate_files_readonly_test.go`

Replaces `candidate_readonly_guard`. Theme: the promoted candidate resolver files never mutate review state.

### 17.1 Test

Original `TestCandidateReadOnlyGuardHoldsForPromotedFiles`. Closed file list (no glob, because the package also has
unrelated `candidate_*.go` files): `candidate_relation.go`, `candidate_identity.go`. One subtest per file, named by
the file. `violations, err := scanShadowReadOnlySourceFile(file)`; error →
`t.Fatalf("scanShadowReadOnlySourceFile(%s): %v", file, err)`; any violation → `t.Fatalf("%s references mutation
shapes: %v", file, violations)`.

### 17.2 The scanner it depends on (K4 file `shadow_readonly_guard_test.go`)

`scanShadowReadOnlySourceFile(path) ([]string, error)`: parse from disk with mode 0 (parse error returned), then
walk every node and collect, with `<pos>` = `fset.Position(node.Pos()).String()`:

- `*ast.FuncDecl` with a receiver: for each receiver field whose type is `*Ident` with the name `CompactState`,
  `Store` or `CompactStore` → `<pos>: func <name> declares a *<Type> pointer receiver`.
- `*ast.Field` (parameters, results, struct fields, receivers too) whose type is `Ident` or `*Ident` (one pointer
  level) named one of the three → `<pos>: references mutating type <Type>`.
- `*ast.ValueSpec` whose explicit type is such a type → `<pos>: declares a variable of mutating type <Type>`.
- `*ast.CallExpr` whose `Fun` is `<ident>.<Sel>` and `"<ident>.<Sel>"` is one of `os.WriteFile`, `os.Create`,
  `os.OpenFile`, `os.MkdirAll`, `os.Mkdir`, `os.Remove`, `os.RemoveAll`, `os.Rename`, `os.Symlink`, `os.Link`,
  `os.Chmod`, `os.Truncate`, `os.WriteAt`, `ioutil.WriteFile` → `<pos>: calls filesystem write primitive <name>`.

Selector types from other packages and git commands are out of scope. K3 only needs "no violation in the two files
today, and a violation when one of those shapes appears". If the K4 rewrite renames or drops this function, the K3
file must call the K4 replacement or carry an equivalent local scanner; coordinate with K4 (its spec should list
`scanShadowReadOnlySourceFile` as used by this file).

## File 18: `internal/tui/screens/retired_workflow_screens_test.go`

Replaces `screens/retired_workflow_text`. Original `TestScreensShowNoRetiredWorkflowText`. Pattern
`(?i)sdd|openspec`. Views:

| Name | View |
|---|---|
| `complete` | `RenderComplete(CompletePayload{ConfiguredAgents: 1, InstalledComponents: 1})` |
| `uninstall engram scope` | `RenderUninstallEngramScope(false, model.EngramUninstallScopeGlobal, 0)` |
| `uninstall confirm` | `RenderUninstallConfirm(model.UninstallModeFull, []model.AgentID{model.AgentClaudeCode}, []model.ComponentID{model.ComponentSkills}, model.EngramUninstallScopeGlobal, false, 0, false, 0)` |

First match in a view → `t.Errorf("%s screen shows retired workflow text %q:\n%s", name, match, view)`.

---

## Scanned inputs (must stay where they are)

| Test file | Inputs |
|---|---|
| guard_marker_scan | `internal/cli/*.go`, `internal/reviewtransaction/*.go` (non-test, every build tag), comments parsed |
| retired_workflow_cli_scan | `internal/cli/*.go` (top level only), `internal/tui/**/*.go` (non-test), string literals |
| retired_workflow_sync_output | every file and path a sync writes under a temp HOME, except `.lsh/backups` |
| review_continuation_parse | string literals of `internal/cli/*.go` and `internal/reviewtransaction/*.go` (non-test); `internal/app/app.go` (`case "review":` arm); `review_facade.go` through K2's verb extraction; `--help` output of each named verb |
| review_stop_disposition | `internal/cli/review_next_transition.go`, `docs/review-integration.md` (section), `internal/assets/skills/_shared/review-ledger-contract.md` (whole file, from disk) |
| review_offer_entrypoint_scan | `internal/cli/{review.go, review_assess.go, review_facade.go, review_mode.go}` |
| review_retired_gate_calls | `internal/cli/*.go`, `internal/reviewtransaction/*.go` (non-test) |
| assets tests | `assets.FS` (all embedded files); root `skills/lsh-bench/SKILL.md`, `skills/lsh-review-defect-workflow/SKILL.md` |
| candidate_files_readonly | `internal/reviewtransaction/candidate_relation.go`, `candidate_identity.go` |

## References elsewhere in the repository

`git grep` of the 18 basenames and the kept test names (excluding the files themselves and the triage files):

| Where | What | Action after the rewrite |
|---|---|---|
| `internal/cli/review_integration_contract_guard_test.go:114` (K2 original) | calls `reviewDispatchableReviewVerbs` | keep the helper's name and signature (K2's rewrite calls it too) |
| `internal/cli/refusal_resolution_ratchet_test.go:7, 70` (K2 original) | comments cite `TestEveryNamedReviewContinuationIsStructurallyReal` | keep the test name |
| `bench/journeys_wave1.go:1327`, `bench/journeys_wave5.go:81` | comments cite `TestPrePRComposition_ZeroCallers` | keep the test name |
| `internal/reviewtransaction/gate_write_guard_test.go:11`, `shadow_readonly_guard_test.go:159` (K4) | comments name `candidate_readonly_guard_test.go` | update the file name (comments only) |
| `docs/specs/go/cli-c2.md:944, 990`, `cli-c3.md:665, 673`, `cli-c4.md:697, 709, 711`, `cli-r1a.md:1258, 1309, 1317`, `cli-r1b.md:999, 1005`, `cli-r2.md:1106, 1113`, `cli-r3.md:1458, 1472, 1485, 1505, 1507`, `cli-r4.md:1149, 1226, 1232`, `cli-r5.md:1038, 1097, 1112`, `cli-r6.md:809`, `cli-r7.md:994`, `cli-r8.md:86, 1101, 1102, 1214, 1226, 1237`, `cli-r9.md:737, 788, 801` | guard population, retired text, named continuations, offer absence, stop invariant: file names and `TestSourceStringsHaveNoRetiredWorkflowText` | file names go stale; test names stay valid if kept |
| `docs/specs/go/reviewtransaction-t1.md:1425`, `t2.md:1285`, `t3.md:1280, 1289`, `t4.md:873, 1032, 1081, 1100`, `t5.md:534, 545`, `t6.md:1442`, `t7.md:1338, 1342-1343`, `t8.md:1331, 1335, 1340-1341`, `t9.md:1113`, `t10.md:1133`, `t11.md:676`, `t13.md:874, 879`, `t14.md:926, 933, 936-937` | same guards, plus the zero-caller scans and the candidate read-only guard | file names go stale |
| `docs/specs/go/tui-screens-s1.md:851`, `tui-screens-s2.md:858` | screens retired-text test | file name |
| `docs/specs/go/tests-k0.md:451, 495, 498, 522, 525, 528, 700-705` | K3 files listed as users of K0 helpers | informational |
| `docs/specs/go/tests-k2.md:34, 64, 71, 595, 1088` | `reviewDispatchableReviewVerbs` "K3, keep"; guard-population markers belong to K3; stop-invariant comments | consistent with this spec |
| `docs/specs/go/tests-k6.md:1038` | comment `review_named_continuation_test.go:80` | file name |
| `docs/specs/prompts/core/review-ledger-contract.md:124, 176-179, 201-224` | line anchors into `review_stop_invariant_test.go` and `contract_v2_test.go` | update file names and anchors |
| `docs/specs/prompts/core/engram-protocol.md:77-143` | line anchors into `protocol_cadence_test.go` | update file name and anchors |
| `docs/specs/prompts/core/lsh-fix.md:68`, `lsh-explore.md:47` | anchors into `rdd_defect_workflow_skill_test.go`, `retired_workflow_ratchet_test.go`, `store_branching_absence_test.go` | update |
| `docs/specs/prompts/skills/README.md:50, 54, 87, 88`, `skills/lsh-bench.md:45`, `skills/lsh-review-defect-workflow.md:44-69`, `skills/skill-registry.md:57-58` | anchors into the assets tests | update |
| `docs/research/prompt-inventory.md:176, 1896, 1897, 1901, 1902, 1924, 1935, 1939, 1940` | file names of the assets, engram and reviewassets tests | historical research; optional |
| `lsh/tasks/remove-telemetry.md:9` | mentions `retired_workflow_text_test.go` | historical task log; optional |
| `docs/specs/go/test-triage.md:69` and `test-triage.tsv` (19 rows) | K3 row | mark K3 done |

## Writer checklist

1. 30 test functions. Subtests: 6 (guard analyzer), 1 per agent (sync), 2 + 4 (offer absence), 7 (review due), 1
   (bundled skills), 1 (contract v2), 2 (candidate read-only).
2. Keep `reviewDispatchableReviewVerbs(t *testing.T) map[string]bool` and the test names in "Names the writer must
   keep". Keep calling K2's four stop-reason and dispatch helpers by name.
3. Check the counts once with `-v`: guard population 12 declarations; named continuations log `164 … across 44
   source files` and `checked 235 named flags`, plus `5 rerun-style literal(s)`. A different count means the
   extraction differs.
4. Mutation checks worth running once: move one production `guard:population` marker one line up (one "not
   adjacent" problem); add `lsh review bogus` to a string literal in `internal/cli` (one undispatched-verb error);
   add a string literal `"sdd"` to a TUI file (one retired-literal error); flip one `Terminal` in the
   classification without touching its ToolFault (two disagreement errors, docs and shipped, plus one
   tool-fault column error).
5. `go vet` and the full suites of the six packages: `./internal/cli`, `./internal/assets`,
   `./internal/components/engram`, `./internal/components/reviewassets`, `./internal/reviewtransaction`,
   `./internal/tui/screens`.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/app/skill_registry_contract_test.go` | deleted; covered by `internal/app/app_contract_test.go` |
| `internal/assets/rdd_defect_workflow_skill_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/store_branching_absence_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/cli/refusal_resolution_ratchet_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/retired_workflow_text_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_consent_relay_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_context_entrypoints_test.go` | deleted; rewritten as `internal/cli/review_entrypoint_fixtures_test.go` (`tests-k24.md`) |
| `internal/cli/review_integration_contract_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_next_transition_docs_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_next_transition_terminal_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_stop_invariant_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/components/engram/protocol_cadence_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/components/engram/delivery_guarantee_text_test.go`, `internal/components/engram/engram_contract_test.go`, `internal/components/engram/protocol_save_cadence_test.go`, `internal/components/engram/protocol_sections_test.go` and 2 more in `internal/components/engram/` |
| `internal/components/reviewassets/contract_v2_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/components/reviewassets/install_test.go`, `internal/components/reviewassets/lens_and_entry_text_test.go`, `internal/components/reviewassets/native_agent_regression_test.go`, `internal/components/reviewassets/post_recovery_preflight_test.go` and 1 more in `internal/components/reviewassets/` |
| `internal/reviewtransaction/candidate_readonly_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/reviewtransaction/candidate_files_readonly_test.go`, `internal/reviewtransaction/compact_testfixtures_test.go`, `internal/reviewtransaction/compat_causality_test.go`, `internal/reviewtransaction/compat_correction_budget_test.go` and 45 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/gate_write_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/reviewtransaction/candidate_files_readonly_test.go`, `internal/reviewtransaction/compact_testfixtures_test.go`, `internal/reviewtransaction/compat_causality_test.go`, `internal/reviewtransaction/compat_correction_budget_test.go` and 45 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/shadow_readonly_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/reviewtransaction/candidate_files_readonly_test.go`, `internal/reviewtransaction/compact_testfixtures_test.go`, `internal/reviewtransaction/compat_causality_test.go`, `internal/reviewtransaction/compat_correction_budget_test.go` and 45 more in `internal/reviewtransaction/` |
| `internal/tui/screens/retired_workflow_text_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/tui/screens/retired_workflow_screens_test.go`, `internal/tui/screens/screens_s1_contract_test.go`, `internal/tui/screens/screens_s2_contract_test.go` |
