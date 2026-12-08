# K4: source, doc and asset scan tests (ten packages)

Unit K4 rewrites, clean-room, 20 inherited test files listed in the "Keep and rewrite" table of `test-triage.md`
(row K4). A writer builds the new files from this document alone; then the originals are deleted in the same
commit. Every scenario, table row, assertion and failure message below has to survive. Unless a section says
otherwise, every file is an internal test (same package as the code under test).

**Paths.** The triage row abbreviates four paths. They do not exist as written; the real files are:

| Triage name | Written path (does not exist) | Real file |
|---|---|---|
| `engram/delivery_guarantee` | `internal/engram/delivery_guarantee_test.go` | `internal/components/engram/delivery_guarantee_test.go` |
| `engram/protocol` | `internal/engram/protocol_test.go` | `internal/components/engram/protocol_test.go` |
| `engram/startup_resolution` | `internal/engram/startup_resolution_test.go` | `internal/components/engram/startup_resolution_test.go` |
| `reviewassets/lens_selection_contract` | `internal/reviewassets/lens_selection_contract_test.go` | `internal/components/reviewassets/lens_selection_contract_test.go` |

The TSV (`test-triage.tsv`, rows 391, 399, 406, 431) names the real paths, so all 20 files are in scope; no file is
missing. Do not confuse `internal/components/engram/protocol_cadence_test.go` (K3) with `protocol_test.go` (K4).

**Snapshot.** Branch `feat/own-license-rewrite` at `b7d3ae97e`. All 48 test functions in scope pass today. None is
slow (the slowest, `TestRun` in gofmtcheck and the two engram injection tests, take under 0.1 s).

## Summary

| Original file (`_test.go` omitted) | Lines | Tests (subtests today) | Proposed new file |
|---|---:|---:|---|
| gofmtcheck/main | 119 | 2 (3) | `internal/gofmtcheck/run_test.go` |
| agents/adapter_forbidden_construction_guard | 193 | 2 (4 + 3) | `internal/agents/adapter_review_token_scan_test.go` |
| reviewerprovider/adapter_minimality_guard | 296 | 3 | `internal/reviewerprovider/adapter_boundary_scan_test.go` |
| app/docs_inventory | 173 | 3 | `internal/app/component_docs_tree_test.go` |
| app/documented_provenance | 157 | 1 (1) | `internal/app/runtime_identity_binding_test.go` |
| catalog/agents_docs | 88 | 2 | `internal/catalog/agents_doc_table_test.go` |
| assets/judgment_day_standalone | 121 | 3 | `internal/assets/judgment_skill_text_test.go` |
| assets/runtime_identity | 97 | 2 | `internal/assets/runtime_placeholder_scan_test.go` |
| assets/shared_skill_files | 121 | 4 | `internal/assets/shared_skill_inventory_test.go` |
| assets/skill_text_parity | 93 | 5 | `internal/assets/delivery_skill_text_test.go` |
| assets/skills_frontmatter | 249 | 1 (13) | `internal/assets/skill_frontmatter_lint_test.go` |
| components/delivery_guarantee_installed | 134 | 1 (2) | `internal/components/engram_installed_delivery_test.go` |
| components/engram/delivery_guarantee | 122 | 3 (1) | `internal/components/engram/delivery_guarantee_text_test.go` |
| components/engram/protocol | 163 | 5 (1 + 2) | `internal/components/engram/protocol_sections_test.go` |
| components/engram/startup_resolution | 166 | 3 (6) | `internal/components/engram/startup_project_text_test.go` |
| components/reviewassets/lens_selection_contract | 70 | 2 (1 + 1) | `internal/components/reviewassets/lens_and_entry_text_test.go` |
| reviewtransaction/compact_receipt_gate_removal_guard | 79 | 1 | `internal/reviewtransaction/retired_compact_api_scan_test.go` |
| reviewtransaction/gate_write_guard | 103 | 1 | `internal/reviewtransaction/gate_files_write_scan_test.go` |
| reviewtransaction/legacy_readonly_guard | 205 | 3 (1) | `internal/reviewtransaction/legacy_dispatch_verbs_scan_test.go` |
| reviewtransaction/shadow_readonly_guard | 249 | 1 (6) | `internal/reviewtransaction/shadow_mutation_scan_test.go` |
| **total** | **2,998** | **48** | 20 new files |

None of the proposed names exists today, and none appears in `tests-k0.md` … `tests-k7.md` (checked). Merging files
of the same package is fine. Reusing the original test names is the safe choice (several are cited by name, see
"References"); every other name is free but must not collide in its package.

### Names the writer must keep

1. **Declarations other kept files use.** Found by compiling all ten packages (`gofmtcheck`, `agents`,
   `reviewerprovider`, `app`, `catalog`, `assets`, `components`, `components/engram`, `components/reviewassets`,
   `reviewtransaction`) with the 20 originals replaced by bare package clauses (`go test -c -gcflags=-e -overlay`).
   Only `internal/reviewtransaction` breaks, on one name:

   | Name and signature | Declared in (original) | Used by |
   |---|---|---|
   | `scanShadowReadOnlySourceFile(path string) ([]string, error)` | shadow_readonly_guard | `candidate_readonly_guard_test.go:43` (K3 original); K3's rewrite `candidate_files_readonly_test.go` calls it by this name (`tests-k3.md` 17.1, 17.2) |

   Keep the exact name and signature (behavior in 20.2). The other nine packages compile cleanly without the
   originals.

2. **Test function names that kept text points at** (strongly recommended: keep these exact names):
   - `TestCompactReceiptAndGateAPIsAreAbsentFromProductionPackages`: cited in `reviewtransaction-t5.md:540`,
     `t11.md:678`, `t14.md:935`.
   - `TestAgentsDocMatchesCatalog`: cited in `catalog.md:201`.
   - Every test cited with a line anchor in `docs/specs/prompts/**` (judgment day, runtime identity, shared skill
     files, skill text parity, frontmatter, delivery guarantee, engram protocol, startup resolution, lens selection):
     `TestJudgmentDaySkillStartsWithoutReviewTransaction`, `TestJudgmentDayProtocolPoints`,
     `TestJudgmentDayJudgeResultFormat`, `TestSharedReviewLedgerContractBindsTheRuntimePlaceholder`,
     `TestSharedSupportDirectoryIsDocumentedButNotInvokable`, `TestDeliveryGuarantee_InstalledOutputs`,
     `TestProtocolSlimMatchesDecision2Block`, `TestRenderedProtocolUsesOnlyRuntimeSessionIdentity`,
     `TestExtractProtocolSectionBoundsBothMarkerPairs`, `TestProtocolAmbiguousProjectRecoveryDistinction`,
     `TestReviewContractsTellTheAgentToSelectItsLenses`, `TestReviewContractsEnterReviewOnlyWhenDue`.

   In `internal/assets`, `TestRDDDefectWorkflowDescriptionIsNarrow` **is** K4 (file 10); K3's
   `TestRDDDefectWorkflowSkillContract` is a different test.

## Shared dependencies (not part of K4; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| `claudeAdapter() agents.Adapter`, `readTestFile(t *testing.T, path string) []byte` | `internal/components/installed_golden_test.go` (K5 rewrite, package `components_test`) | `claude.NewAdapter()`; `os.ReadFile`, fatal `read %s: %v` on error. Used by file 12. |
| `claudeAdapter() agents.Adapter` | `internal/components/engram/testhelpers_test.go` (K0, package `engram`) | `claude.NewAdapter()`. Used by file 15. |
| `readRepoRootFile(t *testing.T, rel string) string` | `internal/assets/language_contract_test.go` (kept; changed on this branch, not in the triage) | Reads `filepath.Join("..", "..", rel)`; fatal `ReadFile(%q) error = %v` with that joined path. Used by file 10. |
| `documentedInvocation{source, command string}`, `extractInvocations(source, content string) []documentedInvocation` | `internal/app/documented_invocation_test.go` (kept; changed on this branch, not in the triage; package `app_test`) | Line scan. A line whose trimmed text starts with ```` ``` ```` toggles "fenced" and is skipped. Inside a fence: strip one leading `$ `; while the command ends with `\` and lines remain, drop the `\`, append a space and the next line trimmed; keep it if it starts with `lsh `. Outside a fence: every match of ``` `(lsh [^`\n]+)` ``` (group 1). `source` is `<source>:<1-based line of the first line>`. Used by file 5. |
| Production | | gofmtcheck `run(root string, stdout, stderr io.Writer) int`; `catalog.AllAgents()`; `model.AgentID`, `model.AgentClaudeCode`; `reviewerprovider.RegisteredRuntime(model.AgentID) bool`; `reviewassets.ReviewExecutionContractFor(model.AgentID) (string, error)`, `ContractFor(model.AgentID) string`; `assets.FS`, `MustRead`, `Read`, `SharedSkillDir` (`skills/_shared`), `SharedSkillFileNames() ([]string, error)`; engram `protocolFull()`, `protocolSlim()`, `protocolAssetContent()`, `extractProtocolSection(content, name string) string`, `InjectWithOptions`, `InjectOptions{Version}`, `SetLookPathForTest(t, result, errMsg string)`; `claude.RulePath(home, name)`, `claude.RuleEngram` (`lsh-engram.md`). |

Paths are relative to the package directory of the test (the test working directory) unless they start with `../`.

---

## File 1: `internal/gofmtcheck/run_test.go`

Replaces `main_test` (package `main`). Theme: the gofmt checker lists the repository's Go files through git,
reports every unformatted or unparsable one, exits 1 if any, and never rewrites a file.

### 1.1 Production behavior under test (`internal/gofmtcheck/main.go`, not rewritten)

`main` runs `os.Exit(run(".", os.Stdout, os.Stderr))`. `run(root, stdout, stderr)`:

1. **Listing.** Runs `git ls-files --cached --others --exclude-standard -z -- *.go` with `Dir = root` and takes its
   stdout. So it lists tracked files **and** untracked files that `.gitignore`/`info/exclude`/the global excludes do
   not ignore; ignored files are skipped. The pathspec `*.go` is a git glob in which `*` also matches `/`, so it
   covers every depth (`testdata/` and nested packages included). There is no other exclusion: no skip for
   `testdata`, vendor, generated files or build tags. If git fails: `list tracked Go files: <err>\n` on stderr,
   return 1.
2. **Splitting.** Strip one trailing NUL, split on NUL, skip empty names (so an empty listing checks nothing and
   returns 0).
3. **Per file**, in listing order: `gofmt -l <name>` (name converted with `filepath.FromSlash`), `Dir = root`,
   stdout to a buffer, stderr straight to `stderr`. A run error (for example a parse error, gofmt exits 2; or a
   listed file deleted from the work tree) writes `gofmt <name>: <err>\n` to stderr and marks failure. A non-empty
   buffer (the file is not gofmt-clean; gofmt prints its path) is copied to stdout and marks failure. gofmt is never
   run with `-w`, so files are not modified.
4. Return 1 if anything failed, else 0.

**Note for the caller.** Nothing in the repository runs this checker against the repository itself: no script, no
test, no hook (`git grep gofmtcheck` finds only docs). `CLAUDE.md:22` calls it "a test that enforces gofmt on
tracked files"; in fact the tests below only exercise `run` on throwaway repositories, and enforcement needs
`go run ./internal/gofmtcheck` by hand.

### 1.2 Local helper (name free)

`runCommand(t, dir, name string, args ...string)`: `t.Helper()`; run `name args…` with `Dir = dir`, capture combined
output; on error `t.Fatalf("%s failed: %v: %s", name, err, output)`.

### 1.3 Test: run (3 subtests)

Original `TestRun`. Each subtest: `root := t.TempDir()`; `git init --quiet` in root; write every fixture file (path
given in slash form, converted with `filepath.FromSlash`; parent dirs `os.MkdirAll(…, 0o700)`, file mode `0o600`;
any error `t.Fatal(err)`); `git add .` in root (so the files are tracked). Then call `run(root, &stdout, &stderr)`.

- Exit code ≠ want → `t.Fatalf("run() = %d, want %d; stdout=%q stderr=%q", got, want, stdout, stderr)`.
- `output := filepath.ToSlash(stdout + stderr)`; for each wanted fragment not contained →
  `t.Errorf("output %q does not contain %q", output, want)`.
- Every fixture file is read back (`t.Fatal(err)` on read error); content differs →
  `t.Errorf("%s was modified", name)`.

| Subtest | Files (path → exact content) | want code | wanted output fragments |
|---|---|---:|---|
| `clean` | `clean.go` → `package clean\n` | 0 | none |
| `lists every malformed path` | `first.go` → `package first\n\nvar x=1\n`; `nested/second.go` → `package second\n\nvar y=2\n` | 1 | `first.go`, `nested/second.go` |
| `parse error is nonzero and reported` | `broken.go` → `package broken\nfunc nope(\n` | 1 | `broken.go`, `expected` |

### 1.4 Test: untracked Go files are checked

Original `TestRunChecksUntrackedGoFiles`. `root := t.TempDir()`; `git init --quiet`; write
`new_unformatted.go` = `package untracked\n\nvar value=1\n` (mode `0o600`, `t.Fatal` on error); **no** `git add`.

- `run(root, …) != 1` → `t.Fatalf("run() = %d, want 1; stdout=%q stderr=%q", got, stdout, stderr)`.
- `stdout + stderr` (no slash conversion) lacks `new_unformatted.go` → `t.Fatalf("output %q does not contain %q",
  output, name)`.
- Read back (`t.Fatal(err)`); differs → `t.Fatalf("untracked file was modified: %q", got)`.

---

## File 2: `internal/agents/adapter_review_token_scan_test.go`

Replaces `adapter_forbidden_construction_guard` (package `agents`). Theme: the Go adapter packages never construct
the review subprocess protocol themselves: no review CLI flag literals, no revision or lineage identity names, no
binding JSON shapes. It is a plain substring scan of the whole file text (comments and strings included), not an
AST walk.

### 2.1 Data

**Forbidden tokens** (category → token), in this order (order sets violation order):

| # | Category | Token |
|---:|---|---|
| 1 | `CLI flag literal` | `--result-artifact` |
| 2 | `CLI flag literal` | `--expected-revision` |
| 3 | `CLI flag literal` | `--consent` |
| 4 | `CLI flag literal` | `--repository-context` |
| 5 | `CLI flag literal` | `--captured-results` |
| 6 | `revision identity` | `ExpectedRevision` |
| 7 | `revision identity` | `expected_revision` |
| 8 | `revision identity` | `expected-revision` |
| 9 | `target/lineage identity` | `LineageID` |
| 10 | `target/lineage identity` | `lineage_id` |
| 11 | `target/lineage identity` | `TargetIdentity` |
| 12 | `target/lineage identity` | `target_identity` |
| 13 | `binding JSON` | `ReviewBinding` |
| 14 | `binding JSON` | `binding.json` |
| 15 | `binding JSON` | `lsh.sdd-review-binding` |

**Scanned directories** (relative to `internal/agents`): `pi`, `claude`. `pi` does not exist today; its glob is
simply empty (no error). Keep it in the list so a future `pi` adapter is covered.

### 2.2 Scanner

`scan(filename string, src []byte) []string`: for each token in table order, if the source text contains it (case
sensitive, anywhere), add `<filename>: forbidden construction (<category>) <token>`. One entry per token, not per
occurrence. A file holding `--expected-revision` yields two entries (tokens 2 and 8).

`scanFile(path) ([]string, error)`: `os.ReadFile` (error returned), then `scan(path, src)`.

Production file list: for each scanned dir, `filepath.Glob(filepath.Join(dir, "*.go"))` (error returned), drop names
ending in `_test.go`, sort all paths together (`sort.Strings`). Not recursive (`claude/testdata` is not read).

### 2.3 Test: the scanner catches known shapes (4 subtests)

Original `TestAdapterForbiddenConstructionGuardCatchesKnownShapes`. Each subtest scans its source with filename
`synthetic_adapter_test_input.go`; `(len(violations) > 0) != wantViolation` →
`t.Fatalf("violations = %v (len=%d), want non-empty=%v", violations, len(violations), wantViolation)`.

| Subtest | Source | want violation |
|---|---|---|
| `clean adapter source` | `package opencode`, blank line, a method `func (a *Adapter) Detect() (bool, error) { return true, nil }` | no |
| `constructs a review CLI flag literal` | `package opencode`, blank line, `func dispatch() []string { return []string{"review", "--expected-revision", "abc"} }` | yes |
| `declares a lineage identity field` | `package pi`, blank line, `type dispatchRequest struct {` / field `LineageID string` / `}` | yes |
| `declares a ReviewBinding shape` | `package claude`, blank line, `type ReviewBinding struct {` / field `Lineage string` / `}` | yes |

### 2.4 Test: the guard holds for production files (1 subtest per file; 3 today)

Original `TestAdapterForbiddenConstructionGuardHoldsForProductionFiles`. List error →
`t.Fatalf("productionAdapterFiles: %v", err)`. Empty list → `t.Fatal("no production adapter .go files found —
guard has nothing to prove")` (U+2014 dash). One subtest per path, named by the path (today `claude/adapter.go`,
`claude/paths.go`, `claude/rules.go`). Scan error → `t.Fatalf("scanAdapterForbiddenConstructionsFile(%s): %v",
file, err)`; any violation → `t.Fatalf("%s references forbidden constructions: %v", file, violations)`.

---

## File 3: `internal/reviewerprovider/adapter_boundary_scan_test.go`

Replaces `adapter_minimality_guard`. Theme: a reviewer adapter may only hand `Invocation.Prompt` to a host and
return raw bytes or a transport error. Binding, prompt construction, schema, budgets, parsing, admission, capture,
retry and correction stay out of adapter files. Every adapter file must be explicitly classified.

### 3.1 Data

**Classified adapters** (closed map, file → type): `claude_adapter.go` → `ClaudeAdapter`. Nothing else.

**Production sources**: `os.ReadDir(".")` (`t.Fatal(err)`); skip directories, names not ending in `.go`, names
ending in `_test.go`; read each (`t.Fatal(err)`) into a map name → bytes. Today: `claude_adapter.go`, `contract.go`,
`instructions.go`, `invocation.go`, `runtimes.go`, `schemas.go`, `transport_failure.go`.

### 3.2 Is a file an adapter implementation? (`isAdapter(file, source) bool`)

True when the name ends in `_adapter.go`; or the source fails to parse (`go/parser.ParseFile`, mode 0, fresh file
set, filename = file); or any top-level `*ast.FuncDecl` has a receiver and is named `Review`. Else false.

### 3.3 Receiver type name

For a receiver field list: exactly one field, else `""`. Unwrap one `*ast.StarExpr`; the result must be an
`*ast.Ident`, whose name is returned; anything else (generic receivers, selectors) → `""`.

### 3.4 Classification check (`classificationValid(source, typeName) error`)

Parse (mode 0, filename `adapter.go`); error → `does not parse: <err>` (wrapped with `%w`). Over top-level
declarations: a `GenDecl` with a `TypeSpec` named `typeName` sets "declared"; a `FuncDecl` with a receiver, named
`Review`, whose receiver type name (3.3) is `typeName` sets "review method". Not declared →
`does not declare classified type <T>`; else no review method → `does not implement Review on classified type <T>`;
else nil.

### 3.5 Inventory violations (`inventoryViolations(sources map[string][]byte) []string`)

- For each source that is an adapter (3.2) but not a key of the classified map:
  `unclassified adapter implementation <file>`.
- For each classified file: absent from sources → `classified adapter implementation is missing <file>`;
  else classification error → `<file> <error text>` (single space).
- Sort the result (`sort.Strings`).

### 3.6 Source violations (`sourceViolations(file string, source []byte) []string`)

Parse (mode 0, filename = file); error → return exactly `["parse <file>: <err>"]`. Otherwise collect a **set** of
messages (duplicates collapse), returned sorted:

1. **Raw substrings** (on the whole source text): any of `os.Getwd(`, `os.Chdir(`, `filepath.Abs(`,
   `filepath.EvalSymlinks(`, `--cwd`, `repository_context` → `resolves lifecycle root material`.
2. **Imports**: an import path (quotes trimmed) containing `json`, `parser`, `/internal/cli` or
   `/internal/reviewtransaction` → `imports provider-owned review semantics`.
3. **Prompt aliases** (first full `ast.Inspect` pass): an `*ast.AssignStmt` with exactly one LHS and one RHS, whose
   RHS is a **prompt call** (an `*ast.CallExpr` whose `Fun` is an `*ast.SelectorExpr` with `Sel.Name == "Prompt"`,
   any receiver), and whose LHS is an `*ast.Ident`: remember that name. Both `:=` and `=` count.
4. **Second full pass** (`ast.Inspect`, every node):
   - `*ast.Ident` whose name is in the forbidden-identifier set → `uses provider-owned identifier <Name>`. The set
     (22): `AdmitArtifact`, `ArtifactAdmission`, `ArtifactAdmissionRequest`, `ArtifactSubject`,
     `CaptureAdmittedReviewerResult`, `CanonicalizeReviewerResult`, `CorrectionPlan`,
     `DiscoverReviewerContextLevel`, `ExtractBoundedSingleJSONObject`, `FrozenCandidateContext`,
     `LensContextEmission`, `MaxEvidenceEntries`, `MaxFrozenCandidateDiffBytes`, `NewInvocation`,
     `PublishLensContextEmission`, `ReviewerContextLevel`, `ReviewerResult`, `ReviewerResultSchema`,
     `TargetedValidationRequest`, `ValidateReviewerResult`, `reviewLensContextBinding`, `reviewResultArtifactLimit`.
     (Selector names count too: in `reviewtransaction.ReviewerResultSchema` the `Sel` is an `Ident`.)
   - `*ast.Field` with a tag: `strconv.Unquote` the tag literal (skip on error), take
     `reflect.StructTag(tag).Get("json")` up to the first comma; if it is one of `lineage`, `target`, `lens`, `order`,
     `revision`, `repository_context`, `subject_hash` → `declares reviewer binding field <name>`.
   - `*ast.BasicLit` of kind `token.STRING`: `strconv.Unquote` (skip on error); contains `LSH_REVIEW_` or
     `subject_hash` → `contains provider prompt text`. (A struct tag is itself such a literal.)
   - `*ast.CallExpr` whose `Fun` is the `*ast.Ident` `len`, with exactly one argument that is a prompt call (step 3)
     or an `*ast.Ident` remembered as a prompt alias → `measures adapter bytes`.
   - `*ast.ForStmt` or `*ast.RangeStmt` → `contains a loop`.

### 3.7 Test: the adapter boundary holds today

Original `TestAdapterMinimalityGuard`. Read production sources (3.1). Every inventory violation (3.5) →
`t.Error(violation)` (the bare string). Then for each classified file, every source violation (3.6) of
`sources[file]` → `t.Error(violation)`. (A missing classified file yields the inventory violation and then a parse
of empty bytes, which reports `parse claude_adapter.go: …`.)

### 3.8 Test: the scanner detects semantic ownership

Original `TestReviewerAdapterGuardDetectsSemanticOwnership`. Scan file `bad_adapter.go` whose source is, line by line:

1. `package reviewerprovider`
2. (empty)
3. `import (`
4. `  "encoding/json"`
5. `  "github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"`
6. `)`
7. ``type binding struct { SubjectHash string `json:"subject_hash"` }``
8. `func (adapter *BadAdapter) Review(ctx context.Context, invocation Invocation) ([]byte, error) {`
9. `  _ = json.Valid(nil)`
10. `  _ = reviewtransaction.ReviewerResultSchema`
11. `  _ = AdmitArtifact`
12. `  _ = CaptureAdmittedReviewerResult`
13. `  _ = CorrectionPlan`
14. `  _ = NewInvocation([]byte("LSH_REVIEW_CONTEXT"))`
15. `  prompt := invocation.Prompt()`
16. `  if len(prompt) > 0 { return nil, nil }`
17. `  for retry := 0; retry < 1; retry++ {}`
18. `  return nil, nil`
19. `}`

(final newline after `}`). The result must contain each of these 10 exact strings (set membership, other entries
allowed); the first missing one → `t.Fatalf("violations = %v, missing %q", violations, want)`:
`imports provider-owned review semantics`, `uses provider-owned identifier ReviewerResultSchema`,
`uses provider-owned identifier AdmitArtifact`, `uses provider-owned identifier CaptureAdmittedReviewerResult`,
`uses provider-owned identifier CorrectionPlan`, `uses provider-owned identifier NewInvocation`,
`contains provider prompt text`, `declares reviewer binding field subject_hash`, `measures adapter bytes`,
`contains a loop`.

### 3.9 Test: every adapter must be classified

Original `TestReviewerAdapterGuardRequiresExplicitClassification`. Sources:

- `claude_adapter.go` → `package reviewerprovider\ntype ClaudeAdapter struct{}\nfunc (adapter *ClaudeAdapter)
  Review() {}\n` (the method on one line);
- `future.go` → `package reviewerprovider`, newline, `func (adapter *FutureAdapter) Review() {}`, newline.

`inventoryViolations` must contain `unclassified adapter implementation future.go`, else
`t.Fatalf("inventory violations = %v, want unclassified adapter", violations)`.

---

## File 4: `internal/app/component_docs_tree_test.go`

Replaces `docs_inventory` (package **`app_test`**, external). Theme: the component trees in the docs name exactly
the packages under `internal/components`; invented names of any spelling are reported, not skipped.

### 4.1 Helpers (names free)

- **Actual packages** (`componentPackages(t) map[string]bool`): `os.ReadDir("../components")` (error →
  `t.Fatalf("read %s: %v", root, err)` with root `../components` built by `filepath.Join`). For each directory entry,
  `filepath.Glob(<root>/<name>/*.go)` (`t.Fatal(err)`); at least one match (test files count) → the name is a
  package. Not recursive. Today: `agentguidance`, `agenthooks`, `communitytool`, `engram`, `filemerge`,
  `mutationjournal`, `permissions`, `persona`, `retired`, `reviewassets`, `skills`, `uninstall`.
- **Architecture tree** (`architectureTree(t, content string) []string`), line scan over `\n`-split lines:
  1. Before the tree: a line becomes the tree start when it has the prefix `  components/` (two spaces); that line
     itself is not parsed. Lines before it are ignored.
  2. In the tree: skip lines that are blank after `TrimSpace`. Stop at the first nonblank line that does not start
     with four spaces.
  3. For a tree line, split into fields (`strings.Fields`). If the first field does not end in `/` →
     `t.Errorf("docs/architecture.md components tree: unrecognized entry %q", strings.TrimSpace(line))` and continue.
     Otherwise take fields from the start while each ends in `/`, stopping at the first that does not; append each
     with the trailing `/` removed (any spelling, dots and capitals kept).
  4. No start line found → `t.Fatal("docs/architecture.md: `  components/` tree entry not found")` (the message
     holds a backtick-quoted two-space prefix: `` `  components/` ``).
- **Repository map references** (`mapReferences(content) []string`): every match, in order, of the Go regexp
  ``internal/components/([^\s/`'"()\[\]|,;:*<>]+)`` (the class excludes whitespace, `/`, backtick, `'`, `"`, `(`,
  `)`, `[`, `]`, `|`, `,`, `;`, `:`, `*`, `<`, `>`). Group 1 with trailing dots removed (`TrimRight(".")`); skip it
  if empty. Duplicates are kept.
- **Diff** (`diffPackages(listed []string, actual map[string]bool, checkMissing bool) (missing, invented []string)`):
  each listed name not in `actual` is invented (once per occurrence); when `checkMissing`, each actual name never
  listed is missing. Both sorted. Pure.

### 4.2 Test: component trees match packages

Original `TestComponentTreesMatchPackages`. Docs are read from `../../<name>`; error →
`t.Fatalf("read %s: %v", name, err)` with the repo-relative name.

1. `docs/architecture.md`: diff with `checkMissing = true`; any missing or invented →
   `t.Errorf("docs/architecture.md components tree drifted from internal/components\nmissing: %v\ninvented: %v",
   missing, invented)`.
2. `docs/codebase/repository-map.md`: references empty →
   `t.Fatal("docs/codebase/repository-map.md: no internal/components/<package>/ references found; update the parser
   if the format changed")`. Diff with `checkMissing = false`; invented →
   `t.Errorf("docs/codebase/repository-map.md names packages missing from internal/components\ninvented: %v",
   invented)`.

### 4.3 Test: parsers report invented names of any shape

Original `TestComponentParsersReportInventedNamesOfAnyShape`. Actual = `{communitytool, engram}`.

- Tree content (lines joined by `\n`, trailing `\n`): `  components/              Per-component logic`;
  `    engram/  ghost-pkg/`; `    Ghost.Pkg/             Invented`; (empty line); `    ghost/                 After a
  blank line`; `  skillregistry/`. Diff (`checkMissing = true`): invented joined with `,` must be
  `Ghost.Pkg,ghost,ghost-pkg`, else `t.Fatalf("architecture tree invented = %q, want %q", got,
  "Ghost.Pkg,ghost,ghost-pkg")`.
- Map content (lines joined by `\n`, trailing `\n`): ``| `internal/components/communitytool/` | ok |``;
  ``| `internal/components/ghost-pkg/` | x |``; ``| `internal/components/ghost` | x |``;
  `See internal/components/engram/README.md and internal/components/Ghost.`;
  ``| `internal/components/` | root |``. References joined with `,` must be
  `communitytool,ghost-pkg,ghost,engram,Ghost`, else `t.Fatalf("repositoryMapReferences = %q, want %q", got,
  "communitytool,ghost-pkg,ghost,engram,Ghost")`. Diff (`checkMissing = false`): invented joined must be
  `Ghost,ghost,ghost-pkg`, else `t.Fatalf("repository map invented = %q, want %q", got, "Ghost,ghost,ghost-pkg")`.

### 4.4 Test: the architecture tree parses only components

Original `TestArchitectureComponentTreeParsesOnlyComponents`. Content (lines joined by `\n`, trailing `\n`):
`internal/`; `  catalog/                 Registry (agents, skills/)`; `  components/              Per-component logic`;
`    engram/  skills/`; `    filemerge/             Marker-based install/inject merging`;
`    ghost_pkg/             Invented`; `  skillregistry/           Refresh`; `    nested/`.

- Listed joined with `,` must be `engram,skills,filemerge,ghost_pkg`, else
  `t.Fatalf("architectureComponentTree = %q, want %q", got, "engram,skills,filemerge,ghost_pkg")`.
- Diff with actual `{engram, skills, uninstall}`, `checkMissing = true`: missing joined must be `uninstall` and
  invented joined `filemerge,ghost_pkg`, else `t.Fatalf("diffPackages missing=%v invented=%v, want [uninstall]
  [filemerge ghost_pkg]", missing, invented)`.

---

## File 5: `internal/app/runtime_identity_binding_test.go`

Replaces `documented_provenance` (package `app_test`). Theme (#2524, #2440): a runtime's rendered surface never
tells it to identify as another runtime. Checks the retained goldens and the rendered review contract of every
registered review runtime.

### 5.1 Helpers (names free)

- **Raw binding regexp**: ``--agent[= ]+[A-Za-z0-9._{}-]+`` (counts every `--agent` binding in a text).
- **Agent flag values** (`agentFlagValues(command) []string`): split into fields. A field equal to `--agent` yields
  the next field, or `""` when it is the last field (and is not itself re-read as a value). A field starting with
  `--agent=` yields the rest. Order kept.
- **Golden owners** (`goldenOwners(name string, slugs map[string]model.AgentID) []model.AgentID`): drop a `.golden`
  suffix, split on `-` and `.`, keep tokens that are slugs, each agent once, first-seen order.

### 5.2 Test: rendered surface names only its own runtime

Original `TestRenderedSurfaceNamesOnlyItsOwnRuntime`.

1. **Slugs.** For each `catalog.AllAgents()` agent, slug = its ID up to the first `-` (`claude-code` → `claude`). A
   slug seen twice → `t.Fatalf("agents %s and %s project the same filename slug %q; the derivation is ambiguous and
   must be repaired before this rule can decide ownership", other, agent.ID, slug)`.
2. **Goldens.** `os.ReadDir("../../testdata/golden")` (`t.Fatal(err)`). For each non-directory entry ending in
   `.golden` (read, `t.Fatal`): owners = golden owners. For each invocation of
   `extractInvocations("golden:"+name, content)` and each of its agent flag values (count each as `found`):
   - value `""` → `t.Errorf("%s documents a bare --agent with no value\n  command: %s", source, command)`;
   - else owners count ≠ 1 → `t.Errorf("%s binds --agent %s but its filename derives %d owning runtimes instead of
     exactly one; provenance cannot be decided", source, value, len(owners))`;
   - else value ≠ the owner ID → `t.Errorf("%s binds --agent %s inside %s's rendered surface; a runtime's surface
     must name its own identity\n  command: %s", source, value, expected, command)`;
   - else `verified++`.

   Then if the raw regexp's match count on the whole content ≠ `found` → `t.Errorf("golden:%s carries %d --agent
   bindings but only %d sit inside extractable lsh invocations; the difference is invisible to this rule and must
   be moved into a documented invocation or removed", name, raw, found)`. (Today the 7 goldens hold no `--agent`.)
3. **Review contracts.** For each catalog agent with `reviewerprovider.RegisteredRuntime(id)`: subtest named by the ID
   (today one: `claude-code`). `content, err := reviewassets.ReviewExecutionContractFor(id)` (`t.Fatal(err)`).
   Contains `{{LSH_RUNTIME_AGENT_ID}}` → `t.Fatal("rendered review contract has an unbound runtime identity")`. For
   each invocation of `extractInvocations("review-contract:"+id, content)` and each flag value (`found++`): value ≠
   ID → `t.Errorf("%s binds --agent %q instead of %q: %s", source, value, id, command)`. Raw count ≠ found →
   `t.Errorf("review contract carries %d --agent bindings but only %d are extractable invocations", raw, found)`.
   `found == 0` → `t.Fatal("rendered review contract contains no bound --agent invocation")`. Then
   `verified += found` (subtests run sequentially; the outer counter sees it).
4. `verified == 0` → `t.Fatal("verified no runtime identity binding in current review contracts or rendered
   goldens")`.

---

## File 6: `internal/catalog/agents_doc_table_test.go`

Replaces `agents_docs` (package `catalog`). Theme: the agent table in `docs/agents.md` lists exactly the catalog
agents, once each.

### 6.1 Helpers (names free)

- **Read repo doc** (`readRepoDoc(t, name) string`): `os.ReadFile("../../" + name)` via `filepath.Join`; error →
  `t.Fatalf("read %s: %v", name, err)`.
- **Separator cell** regexp: `^:?-{3,}:?$`.
- **Documented IDs** (`documentedAgentIDs(t, content) []string`): for each line, trimmed (`TrimSpace`):
  1. Before the table: the table starts at a line with the prefix `| Agent | ID |`; that header is not a row.
  2. In the table: a line not starting with `|` ends it. Split on `|`; fewer than 3 cells, or cell 1 trimmed matches
     the separator regexp → skip. Otherwise append cell 2 trimmed with surrounding backticks removed
     (`strings.Trim(…, "`")`).
  3. No IDs → `t.Fatal("docs/agents.md: agent table with header `| Agent | ID |` not found or empty")` (the message
     contains `` `| Agent | ID |` ``).

### 6.2 Test: agents doc matches the catalog

Name (keep): `TestAgentsDocMatchesCatalog`. IDs from `docs/agents.md` into a set; an ID seen twice →
`t.Errorf("docs/agents.md lists agent %q more than once", id)`. Then, in `AllAgents()` order, each catalog ID absent
from the set is "missing"; delete every catalog ID from the set; what remains, sorted, is "extra". Either non-empty →
`t.Errorf("docs/agents.md agent table drifted from catalog allAgents\nmissing from docs: %v\nnot in catalog: %v",
missing, extra)`. Today the table holds one row, `claude-code`.

### 6.3 Test: only the agent table is parsed

Original `TestDocumentedAgentIDsParsesOnlyTheAgentTable`. Content (lines joined by `\n`, trailing `\n`):
`intro | not a table`; (empty); `| Agent | ID | Integration notes |`; `| :--- | :---: | --- |`;
``| <a id="pi"></a>Pi | `pi` | Notes with `code` |``; ``| Codex | `codex` | Notes |``; (empty); `| Other | ID |`;
``| x | `ghost` |``. IDs joined with `,` must be `pi,codex`, else
`t.Fatalf("documentedAgentIDs = %q, want %q", got, "pi,codex")`.

---

## Files 7 to 11: `internal/assets` (package `assets`)

All read embedded assets through `MustRead(path)` (panics if absent) or `FS`. All checks are case-sensitive
substring checks unless a lowercase copy is named.

## File 7: `internal/assets/judgment_skill_text_test.go`

Replaces `judgment_day_standalone`. Theme (#2487): Judgment Day is a developer tool, separate from the review receipt
machinery; its skill and agents pin modes, the closed severity vocabulary, the dispatch headings and one judge result
format.

### 7.1 Test: the skill starts without a review transaction

Name (keep): `TestJudgmentDaySkillStartsWithoutReviewTransaction`. `body = MustRead("skills/lsh-judgment/SKILL.md")`,
`lower` = its lowercase.

- Each of these present in `lower` → `t.Errorf("skills/lsh-judgment/SKILL.md routes the tool into delivery-receipt
  machinery via %q", phrase)`: `review/start`, `mode=judgment_day`, `persist the transaction`,
  `terminal transaction states`, `terminal receipt`.
- `lower` lacks `issues no receipt` → `t.Error("skills/lsh-judgment/SKILL.md must state that a judgment issues no
  receipt and carries no delivery authority")`.

### 7.2 Test: protocol points

Name (keep): `TestJudgmentDayProtocolPoints`.

1. Skill (`skills/lsh-judgment/SKILL.md`, raw case) must contain each; missing →
   `t.Errorf("skills/lsh-judgment/SKILL.md missing protocol point %q", phrase)`:
   `Initial discovery and scoped re-judgment are separate modes`; `sweep budget`;
   `BLOCKER, CRITICAL, WARNING, or SUGGESTION`; `HIGH and MAJOR are unsupported`;
   `## Judgment Day correction batch`; `## Exact frozen finding rows`; `## Allowed edit surfaces`;
   `Frozen ledger SHA-256`; `verified | corroborated | regression`.
2. For each of `claude/agents/lsh-judge-a.md`, `claude/agents/lsh-judge-b.md`, `claude/agents/lsh-fix.md`: lacks
   `BLOCKER, CRITICAL, WARNING, or SUGGESTION` → `t.Errorf("%s missing closed severity vocabulary", path)`; contains
   `persist an empty ledger` → `t.Errorf("%s still tells the agent to persist state", path)`.
3. For each judge (`lsh-judge-a.md`, `lsh-judge-b.md`), each missing of `initial discovery`, `scoped re-judgment`,
   `verified | corroborated | regression` → `t.Errorf("%s missing %q", path, phrase)`.
4. `claude/agents/lsh-fix.md` missing `## Allowed edit surfaces` or `## Exact frozen finding rows` →
   `t.Errorf("claude/agents/lsh-fix.md missing dispatch heading %q", phrase)`.

### 7.3 Test: judge result format

Name (keep): `TestJudgmentDayJudgeResultFormat`. Judges: letter `A` → `claude/agents/lsh-judge-a.md`, `B` →
`claude/agents/lsh-judge-b.md`.

1. Each judge must contain `{"rows":[`, `{"rows":[]}`, `JD-<letter>-001`, `"lens":"lsh-judgment"` and
   ``no `skill_resolution` ``; missing → `t.Errorf("%s missing %q", path, phrase)`. It must not contain
   `**Skill Resolution**`, `"findings"` (with the quotes) or `judgment-day`; present →
   `t.Errorf("%s still contains %q", path, phrase)`.
2. `claude/agents/lsh-fix.md` lacks `**Skill Resolution**` → `t.Error("claude/agents/lsh-fix.md must keep its Skill
   Resolution line")`.
3. For `skills/lsh-judgment/SKILL.md` and `skills/lsh-judgment/references/prompts-and-formats.md`: contains neither
   `"lens":"lsh-judgment"` nor `` `lsh-judgment` `` (with backticks) → `t.Errorf("%s does not use the lens name
   lsh-judgment", path)`; contains `"judgment-day"` (with the double quotes) → `t.Errorf("%s uses the retired lens
   name judgment-day", path)`.

## File 8: `internal/assets/runtime_placeholder_scan_test.go`

Replaces `runtime_identity`. Theme (#2440): an embedded asset never binds a literal runtime identity; the only
admissible binding is the placeholder the renderer fills.

**Data.** Binding regexp: `(?:--agent|agent:) +([A-Za-z0-9._{}-]+)` (group 1 = the bound name). Placeholder constant:
`{{LSH_RUNTIME_AGENT_ID}}` (mirrors the renderer's unexported placeholder; name free, nothing else uses it).

### 8.1 Test: embedded assets bind no literal runtime identity

Original `TestEmbeddedAssetsBindNoLiteralRuntimeIdentity`; calls `t.Parallel()`.

1. Identities = the set of `catalog.AllAgents()` IDs. Empty → `t.Fatal("catalog.AllAgents() enumerated no runtime
   identities; this guard would pass vacuously")`.
2. `fs.WalkDir(FS, ".")`: every non-directory file of every type (not only `.md`) is read (`fs.ReadFile`, errors end
   the walk) and counted. Each regexp match whose group 1 is an identity →
   `t.Errorf("%s binds the literal runtime identity %q; assets render verbatim into every runtime's generated
   instructions, so a runtime that is not %q would follow this text and pass a false identity to the review
   transport gate. Use the %s placeholder instead.", path, named, named, placeholder)`. Other names (sub-agent names
   and so on) are ignored.
3. Walk error → `t.Fatal(err)`. Zero files read → `t.Fatal("walked the embedded asset tree and read no files; this
   guard would pass vacuously")`.

### 8.2 Test: the shared review ledger contract binds the placeholder

Name (keep): `TestSharedReviewLedgerContractBindsTheRuntimePlaceholder`; calls `t.Parallel()`. Contract =
`MustRead("skills/_shared/review-ledger-contract.md")`.

- No regexp match → `t.Fatal("the shared review ledger contract binds no runtime identity at all; the negotiated
  STATUS route is unusable")`.
- Each match whose group 1 ≠ placeholder → `t.Errorf("shared review ledger contract binds %q, want the %s
  placeholder", got, placeholder)`.
- Lacks `--agent {{LSH_RUNTIME_AGENT_ID}} --next-transition` → `t.Error("shared review ledger contract never binds
  the runtime placeholder on the negotiated STATUS route")`.

## File 9: `internal/assets/shared_skill_inventory_test.go`

Replaces `shared_skill_files`. Theme: `SharedSkillFileNames()` derives the `skills/_shared` inventory exactly, sorted
and readable; the directory is support-only; the ledger contract names the real capture flag (#2941).

### 9.1 Local helper (name free)

**Independent listing** (`listByReadDir(t, dir, prefix string) []string`): `fs.ReadDir(FS, dir)`; error →
`t.Fatalf("ReadDir(FS, %q) error = %v", dir, err)`. For each entry in order: a directory recurses with
`dir + "/" + name` and `prefix + name + "/"`; a file appends `prefix + name`. It must be written as manual recursion
over `fs.ReadDir`, not with `fs.WalkDir`, so the production helper is compared with a separate traversal.

### 9.2 Tests

1. `TestSharedSkillFileNamesMatchesEmbeddedListing`: want = listing of `SharedSkillDir` with prefix `""`, sorted.
   `got, err := SharedSkillFileNames()`; error → `t.Fatalf("SharedSkillFileNames() error = %v", err)`. Length
   differs → `t.Fatalf("SharedSkillFileNames() = %v (%d files), want %v (%d files)", got, len(got), want,
   len(want))`. First differing index → `t.Fatalf("SharedSkillFileNames()[%d] = %q, want %q (full: %v)", i, got[i],
   want[i], got)`. (Today 7 files: `README.md`, `engram-convention.md`, `persistence-contract.md`,
   `research-lifecycle.md`, `review-ledger-contract.md`, `skill-resolver.md`, `verify-method.md`.)
2. Name (keep) `TestSharedSupportDirectoryIsDocumentedButNotInvokable`: names (error → same `t.Fatalf` as above). A
   name equal to `SKILL.md` → `t.Fatal("shared support directory must not embed an invokable SKILL.md")`. No name
   equal to `README.md` → `t.Fatal("shared support directory must embed README.md")`. `readme =
   MustRead(SharedSkillDir + "/README.md")`: has the prefix `---` → `t.Fatal("shared README.md must not contain
   skill frontmatter")`; lacks `not an invokable skill` → `t.Fatal("shared README.md must explain that the directory
   is support-only")`.
3. `TestSharedSkillFileNamesIsSortedAndReadable`: names (error → same `t.Fatalf`). Empty →
   `t.Fatal("SharedSkillFileNames() returned no files; the shared inventory cannot be empty")`. Not sorted
   (`sort.StringsAreSorted`) → `t.Fatalf("SharedSkillFileNames() = %v, want sorted order", got)`. For each name,
   `Read(SharedSkillDir + "/" + name)`: error → `t.Errorf("SharedSkillFileNames() reported %q but it is not
   readable: %v", name, err)` (continue); empty → `t.Errorf("SharedSkillFileNames() reported %q but the embedded
   asset is empty", name)`.
4. `TestSharedReviewLedgerContractNamesTheRealCaptureInputFlag`: contract =
   `MustRead("skills/_shared/review-ledger-contract.md")`. Contains `--result-artifact` →
   `t.Fatalf("shared review ledger contract still prescribes a --result-artifact flag the CLI does not accept")`.
   Lacks `--input` → `t.Fatalf("shared review ledger contract never names the --input capture flag")`.

## File 10: `internal/assets/delivery_skill_text_test.go`

Replaces `skill_text_parity`. Theme: the delivery skills (`work-unit-commits`, `chained-pr`) and the narrow
`lsh-review-defect-workflow` description. Uses the kept helper `readRepoRootFile` (shared dependencies).

1. `TestWorkUnitCommitsBudgetNamesNoSessionSetting`: skill = `MustRead("skills/work-unit-commits/SKILL.md")`. Lacks
   `to fit the review budget (about 400 authored changed lines)` → `t.Error("work-unit-commits does not state the
   review budget as about 400 authored changed lines")`. Contains `review_budget_lines` →
   `t.Error("work-unit-commits still names the nonexistent review_budget_lines setting")`.
2. `TestWorkUnitCommitsTriggerOmitsBareImplementation`: want = the line
   `description: "Plan commits as reviewable work units. Trigger: commit splitting, chained PRs, or keeping tests and
   docs with code."` (one line; the value is double-quoted). For `embedded` = `MustRead("skills/work-unit-commits/
   SKILL.md")` and `root` = `readRepoRootFile(t, "skills/work-unit-commits/SKILL.md")` (the repo-root copy): lacks
   want + `\n` → `t.Errorf("%s work-unit-commits description is not %s", name, want)`; contains
   `Trigger: implementation` → `t.Errorf("%s work-unit-commits still triggers on bare implementation", name)`.
3. `TestRDDDefectWorkflowDescriptionIsNarrow`: skill = `MustRead("skills/lsh-review-defect-workflow/SKILL.md")`. Must
   contain, as one block, `name: lsh-review-defect-workflow\n` immediately followed by
   `description: "Trigger: fixing review defects (review authority, receipts/lineage, correction/recovery, delivery
   gate). Not for using or toggling review."\n` (one line); else `t.Error("lsh-review-defect-workflow lacks the
   narrow fixing-review-defects description under its own name")`. Each of `Trigger: review, receipt-driven
   development` and `Guide work.` present → `t.Errorf("lsh-review-defect-workflow still contains %q", old)`.
4. `TestChainedPRDeliveryMenuAndDefaultBranch`: skill = `MustRead("skills/chained-pr/SKILL.md")`, details =
   `MustRead("skills/chained-pr/references/chaining-details.md")`. Skill missing any of `## Oversized Delivery Menu`,
   `` `delivery_strategy=single-pr` ``, `` `chain_strategy=feature-branch-chain` ``,
   `` `chain_strategy=stacked-to-main` `` (each with its backticks), `verify the target repository's default branch`,
   `not a universal label requirement`, `A selected single PR may contain multiple coherent work-unit commits.` →
   `t.Errorf("chained-pr skill missing %q", want)`. Details missing `<default branch>` or `One single PR` →
   `t.Errorf("chained-pr chaining-details missing %q", want)`. Skill contains
   `Split PRs over **400 changed lines** unless` → `t.Error("chained-pr still treats size:exception as a universal
   gate")`.
5. `TestWorkUnitCommitsDeliveryAndBudget`: skill = work-unit-commits. Missing any of `## Delivery And Budget`,
   `Delivery workload guard`, `` `ask-on-risk` ``, `` `auto-chain` ``, `` `single-pr` ``, `` `exception-ok` `` (with
   backticks) → `t.Errorf("work-unit-commits skill missing %q", want)`.

## File 11: `internal/assets/skill_frontmatter_lint_test.go`

Replaces `skills_frontmatter`. Theme: every embedded `SKILL.md` has lint-clean frontmatter, checked with a tiny line
parser (no YAML dependency).

### 11.1 Skill paths

`fs.WalkDir(FS, "skills")`: collect non-directory paths ending in `/SKILL.md`; walk error →
`t.Fatalf("walk embedded skills: %v", err)`; none → `t.Fatal("no embedded SKILL.md files found")`; sort. Today 13:
`skills/{chained-pr, cognitive-doc-design, go-testing, lsh-bench, lsh-debugging, lsh-diagnose, lsh-judgment,
lsh-review-defect-workflow, skill-creator, skill-improver, skill-registry, tui-design, work-unit-commits}/SKILL.md`.
(`skills/_shared` has no `SKILL.md`.)

### 11.2 Parser (`parseFrontmatter(content) (fm, error)`)

Result fields: `name`, `description` (logical value), `descriptionRaw` (trimmed text after `description:` on its
line), `keys` (top-level keys in order). Errors carry exact texts (any error type is fine; only `Error()` is used):

1. **Leading model comments.** Repeat: if `TrimSpace(content)` starts with `<!-- section:model-`, find the first
   `-->` in `content`; none → stop repeating; else cut everything up to and including it, then trim leading `\r`
   and `\n` characters, and repeat. Otherwise stop.
2. Content must start with `---\n` or `---\r\n`, else error ``file does not start with `---` ``.
3. Remove one leading `---\n`, then one leading `---\r\n`. The block ends at the first `\n---` in the rest (so any
   line starting with `---` closes it); none → error ``missing closing `---` ``. Block = the text before it.
4. For each line of the block split on `\n`: skip it if empty or if it starts with a space or tab (children and
   continuations). Otherwise: no `:` → error `malformed line (no colon): <line>`. Key = text before the first `:`
   (not trimmed); value = text after it, trimmed. Append the key to `keys`.
   - `name`: `name = unquote(value)`.
   - `description`: `descriptionRaw = value`. If the value starts with `>` or `|` (block scalar): collect the
     following lines while each is empty or starts with space or tab, each trimmed; `description` = the pieces
     joined with single spaces, then trimmed. Else `description = unquote(value)`.
5. `name == ""` → error ``missing required `name:` field``. `descriptionRaw == ""` and `description == ""` → error
   ``missing required `description:` field``.

`unquote(s)`: if `len(s) >= 2` and it starts and ends with `"`, or starts and ends with `'`, drop both ends; else
unchanged. `isQuoted(s)`: `len(s) >= 2`, first byte `'` or `"`, last byte equal to the first.

### 11.3 Test: skill frontmatter is lint clean (1 subtest per skill)

Name (keep): `TestSkillFrontmatterIsLintClean`. Subtest named by the path. `content = MustRead(path)`; parse error →
`t.Fatalf("extract frontmatter: %v", err)`. Then, all as `t.Errorf`:

1. Expected name = the path segment before `SKILL.md` (second-to-last `/` segment; `""` if fewer than 2 segments).
   `name` differs → `t.Errorf("name = %q, want %q (must match directory basename)", name, expected)`.
2. `descriptionRaw` starts with `>` or `|` → `t.Errorf("description uses block scalar (`%s`); must be a quoted
   single-line scalar", <its first byte as a string>)` (the format holds a backtick-quoted `%s`).
3. Not `isQuoted(descriptionRaw)` → `t.Errorf("description must be quoted to stay YAML-safe; got raw value: %q",
   descriptionRaw)`.
4. `description` contains `\n` → `t.Errorf("description spans multiple lines; must be a single line. got: %q",
   description)`.
5. Budget 160 runes, except `skills/lsh-bench/SKILL.md` = 194 (a byte-for-byte copy of an external source). Rune
   count above budget → `t.Errorf("description length = %d chars, want <=%d for Claude Code budget: %q", n, budget,
   description)`.
6. Lacks `Trigger:` → `t.Errorf("description must contain `Trigger:` substring; got: %q", description)` (the format
   holds a backtick-quoted `Trigger:`).
7. Each key outside the allowed set → `t.Errorf("non-standard top-level frontmatter key %q (allowed: name,
   description, license, metadata, version, user-invocable, disable-model-invocation)", key)`. Allowed (7): `name`,
   `description`, `license`, `metadata`, `version`, `user-invocable`, `disable-model-invocation`.

---

## File 12: `internal/components/engram_installed_delivery_test.go`

Replaces `delivery_guarantee_installed` (package **`components_test`**). Theme (#1042): a real engram injection into
a temp home writes the Claude rule `lsh-engram.md`; the slim section (engram at or above the version floor) leaves
the delivery guarantee to the MCP server instructions, the full section (below the floor) states it, and the
detector rejects the opposite failure wording. Uses `claudeAdapter` and `readTestFile` from K5's
`installed_golden_test.go` (shared dependencies); do not redeclare them.

### 12.1 Data and helpers (names free; must not collide with `installed_golden_test.go`)

- **Normalize**: lowercase of the fields joined by single spaces (`strings.Fields` collapses every whitespace run,
  line wraps included).
- **Common invariants** (name → phrase): `memory-is-bookkeeping` → `bookkeeping`;
  `saving-never-counts-as-answering` → `never counts as answering`; `turn-ends-with-answer-as-final-message` →
  `final message`; `save-before-composing-the-reply` → `before composing`.
- **Full failure contract**: `failure-delivers-complete-answer` → `fails or times out, deliver the complete answer
  anyway and note the failure briefly`; `failure-never-blocks-truncates-or-replaces` → `failed or slow memory
  operation never blocks, truncates, or replaces the reply`.
- **Positive sentence**: ``If a memory call (`mem_save`, `mem_judge`, `mem_session_summary`) fails or times out,
  deliver the complete answer anyway and note the failure briefly — a failed or slow memory operation never blocks,
  truncates, or replaces the reply.`` (U+2014 dash).
- **Opposite sentence**: ``If a memory call (`mem_save`, `mem_judge`, `mem_session_summary`) fails or times out, do
  not deliver the complete answer anyway; a failed or slow memory operation may block, truncate, or replace the
  reply.``
- **Missing** (`missing(content []byte, failure []invariant) []string`): normalize content; for common invariants then
  the failure contract, in order, return the names whose phrase (raw, already lowercase) is not contained. Returns an
  empty non-nil slice when nothing is missing.
- **Assert guarantee** (`t.Helper()`): each missing name → `t.Errorf("installed output %q violates
  delivery-guarantee invariant %q", surface, name)`.
- **Assert opposite rejected** (`t.Helper()`): normalize content; replace the first occurrence of the normalized
  positive sentence with the normalized opposite sentence. Unchanged → `t.Fatalf("positive failure contract was not
  found in installed output %q", surface)`. If `missing(mutated, failure)` is empty → `t.Fatalf("installed output %q
  accepted opposite failure wording that retained weak fragments", surface)`.

### 12.2 Test: installed outputs (2 subtests)

Name (keep): `TestDeliveryGuarantee_InstalledOutputs`. Each subtest: `home := t.TempDir()`;
`engram.SetLookPathForTest(t, "/opt/homebrew/bin/engram", "")`; `engram.InjectWithOptions(home, claudeAdapter(),
engram.InjectOptions{Version: v})`; read `claude.RulePath(home, claude.RuleEngram)` with `readTestFile`.

- `claude-slim`, `v = "1.18.0"`: error → `t.Fatalf("engram.InjectWithOptions(claude) error = %v", err)`; not
  `Changed` → `t.Fatal("engram.InjectWithOptions(claude) changed = false")`. On the normalized rule: each of
  `never counts as answering`, `before composing`, `memory failures never block` present →
  `t.Errorf("installed slim rule restates MCP-injected rule %q", restated)`; each of
  ``call `mem_current_project` and wait for it``, ``(4) otherwise pass the exact returned `project` as `project` ``,
  `project_choice_reason=user_selected_after_ambiguous_project`, `` `recovery_token` `` absent →
  `t.Errorf("installed slim rule lost %q", kept)`.
- `claude-full`, `v = "1.3.0"` (below the floor): error → `t.Fatalf("engram.InjectWithOptions(claude, below floor)
  error = %v", err)`; not `Changed` → `t.Fatal("engram.InjectWithOptions(claude, below floor) changed = false")`.
  Assert guarantee with surface `claude CLAUDE.md (full)` and the full failure contract; then assert opposite rejected
  with the same surface, contract, positive and opposite sentences.

---

## Files 13 to 15: `internal/components/engram` (package `engram`)

The three files share the semantic-match vocabulary below. The writer declares it once, in any one of the three new
files (originally in `delivery_guarantee_test.go`; `startup_resolution_test.go` used it from there). Nothing outside
these files uses it.

- **Normalize** (`normalize(s) string`): lowercase of the fields joined by single spaces.
- **Invariant**: a name and a phrase.
- **Common invariants** and **full failure contract**: the same six name → phrase pairs as 12.1.

## File 13: `internal/components/engram/delivery_guarantee_text_test.go`

Replaces `delivery_guarantee`. Theme (#1042): the full protocol states the delivery guarantee; the detector rejects
the opposite failure wording; the slim protocol does not restate rules the MCP server instructions inject.

**Missing** (`missingDelivery(content string, failure []invariant) []string`): normalize content; common invariants
then the failure contract; phrases compared raw (all lowercase); names of the absent ones; empty non-nil slice when
none.

1. `TestDeliveryGuaranteeSemantics_RenderedSurfaces`: one surface `full` = `protocolFull()` with the full failure
   contract (no subtest). Each missing name → `t.Errorf("surface %q violates delivery-guarantee invariant %q",
   "full", name)`.
2. `TestDeliveryGuaranteeSemantics_RejectsOppositeFailureContract`: one subtest `full`. Content `protocolFull()`;
   positive and opposite sentences as in 12.1. Replace the first occurrence of the normalized positive inside the
   normalized content with the normalized opposite. Unchanged → `t.Fatalf("positive failure contract was not found in
   %s surface", "full")`. `missingDelivery(mutated, full)` empty → `t.Fatalf("opposite failure contract retained
   weak fragments and was incorrectly accepted")`.
3. `TestDeliveryGuaranteeSemantics_SlimDefersToMCPInstructions`: normalized `protocolSlim()` must contain none of
   (raw phrases): `never counts as answering`; `final message`; `before composing`; `memory failures never block`;
   ``mem_session_summary` for a significant`` (starts mid-code-span: the text is `mem_session_summary`, a backtick,
   ` for a significant`); ``call `mem_save` proactively``. Each present → `t.Errorf("slim protocol restates
   MCP-injected rule %q", phrase)`.

## File 14: `internal/components/engram/protocol_sections_test.go`

Replaces `protocol`. Theme: the canonical asset's two marked sections render byte-exact to the fixtures, carry the
session-identity rules and the ambiguous-project recovery split.

**Fixtures (inputs, keep):** `internal/components/engram/testdata/protocol-full.md`, `testdata/protocol-slim.md`.
**Fixture reader** (name free): `os.ReadFile("testdata/" + name)`; error → `t.Fatalf("ReadFile(testdata/%s) error =
%v", name, err)`.

1. `TestProtocolFullByteEqualsPreConsolidationClaudeAsset`: want = fixture `protocol-full.md`, got =
   `protocolFull()`; differ → `t.Fatalf("protocolFull() not byte-identical to pre-consolidation
   claude/engram-protocol.md\nwant (%d bytes):\n%s\ngot (%d bytes):\n%s", len(want), want, len(got), got)`.
2. Name (keep) `TestProtocolSlimMatchesDecision2Block`: want = fixture `protocol-slim.md`, got = `protocolSlim()`;
   differ → `t.Fatalf("protocolSlim() mismatch\nwant:\n%s\ngot:\n%s", want, got)`. Then got lacks
   `MCP server instructions and the SessionStart hook` → `t.Fatal("protocolSlim() missing pointer to the full
   protocol location")`.
3. Name (keep) `TestRenderedProtocolUsesOnlyRuntimeSessionIdentity`: one subtest `full` on `protocolFull()`. Each
   missing (case-sensitive) → `t.Errorf("rendered protocol missing required session-identity contract %q", phrase)`:
   `workspace directory supplied by the runtime`; `authoritative session ID that the top-level runtime already
   registered`; `Do not invent, derive, generate or register a session ID`; ``do not call `mem_session_start` to
   create one``; ``The only time you call `mem_session_start` is the retry under Recovery below``; `Reuse that exact
   identity across compaction`; ``omit `session_id` entirely``. Contains ``Call `mem_session_start` `` (capital C)
   → `t.Error("rendered protocol must not direct the model to register a session")`.
4. Name (keep) `TestExtractProtocolSectionBoundsBothMarkerPairs`: content = `protocolAssetContent()`. Rows, in order
   (no subtests): `full` with prefix `## Engram Persistent Memory — Protocol` (U+2014), `slim` with prefix
   `## Engram Persistent Memory`. For each: content lacks `<!-- section:<name> -->` →
   `t.Fatalf("canonical asset missing open marker %q", open)`; lacks `<!-- /section:<name> -->` →
   `t.Fatalf("canonical asset missing close marker %q", close)`; `section := extractProtocolSection(content, name)`
   equals the whole content → `t.Fatalf("extractProtocolSection(%q) fell back to full content — markers not bounded
   correctly", name)` (U+2014); lacks the prefix → `t.Fatalf("extractProtocolSection(%q) = %q, want prefix %q",
   name, <first min(40, len) bytes of section>, prefix)`.
5. Name (keep) `TestProtocolAmbiguousProjectRecoveryDistinction`: subtests `full` (`protocolFull()`) and `slim`
   (`protocolSlim()`). In each:
   - Raw, case-sensitive; each missing → `t.Errorf("surface %q missing required phrase %q (%s)", surface, phrase,
     name)`. Name → phrase (10): `ambiguous-project-error-code` → `ambiguous_project`; `session-start-target` →
     `mem_session_start`; `session-start-directory-retry` → `directory`; `session-start-unregistered-id` →
     `unregistered`; `write-tools-target-mem-save` → `mem_save`; `write-tools-target-mem-save-prompt` →
     `mem_save_prompt`; `write-tools-target-mem-session-summary` → `mem_session_summary`;
     `write-tools-available-projects` → `available_projects`; `write-tools-project-choice-reason` →
     `project_choice_reason=user_selected_after_ambiguous_project`; `write-tools-recovery-token` → `recovery_token`.
   - On the normalized content (phrases raw): lacks ``` `mem_session_start` fails with `ambiguous_project` ``` or
     ``retry `mem_session_start` with that root as `directory` `` → `t.Errorf("surface %q does not connect
     mem_session_start ambiguous_project to directory retry", surface)`.
   - Full exclusion = contains `` `mem_session_start` `` and contains ``does not accept `project`,
     `project_choice_reason`, or `recovery_token` ``. Slim exclusion = contains ``do not pass `project`,
     `project_choice_reason`, or `recovery_token` to `mem_session_start` ``. Neither →
     `t.Errorf("surface %q does not enforce exclusion of project, project_choice_reason, and recovery_token from
     mem_session_start", surface)`.
   - Lacks ``choose exactly one value from `available_projects` `` or ``` `project`,
     `project_choice_reason=user_selected_after_ambiguous_project`, and the returned `recovery_token` ``` →
     `t.Errorf("surface %q does not connect write-tool recovery parameters to available_projects selection",
     surface)`.

## File 15: `internal/components/engram/startup_project_text_test.go`

Replaces `startup_resolution`. Theme (#1903): every rendered and injected protocol surface tells the model to resolve
the project with `mem_current_project` before its first project-scoped read, takes the first matching branch, never
guesses from `available_projects`, and keeps session identity out of that step. Uses `claudeAdapter` from K0's
`testhelpers_test.go`.

### 15.1 Data

All phrases are compared **normalized on both sides** (the phrase is normalized too, so capitals in a phrase do not
matter). Write them exactly as listed.

**Full contract** (name → phrase, 13):

| Name | Phrase |
|---|---|
| `resolve-before-initial-reads` | ``Make `mem_current_project` the first memory call: call it and wait for its result, and do not run it in parallel with `mem_context`, `mem_search` or `mem_review` `` |
| `cwd-only-when-schema-supports` | ``as `cwd` (or `directory`) only when the tool schema has that parameter; otherwise call it with no arguments`` |
| `first-match-stops` | `take the first branch below that matches and stop there` |
| `workspace-check-terminal` | ``the workspace directory is unknown, the returned `cwd` is missing or differs from it, or the call fails. skip the initial project-scoped reads, trust neither `project` nor `available_projects` from that result`` |
| `ambiguity-before-placeholder` | ``` `available_projects` is non-empty or `project_source` is `ambiguous`, whether `project` is empty or not. do not guess and do not read memory yet``` |
| `ambiguous-exact-choice-not-key` | ``ask the user to choose exactly one value from `available_projects`. that value names a workspace alternative, not a project key, so it is never passed as `project` `` |
| `ambiguous-reresolve-or-unresolved` | ``accept only a unique result whose `cwd` matches it. otherwise the project stays unresolved: skip the initial reads`` |
| `unique-only-after-verified` | ``the workspace check passed, nothing is ambiguous, and `project` is non-empty`` |
| `unique-exact-key` | ``pass that exact returned value as `project`, unchanged`` |
| `no-project-skips` | ``` `project` is empty and `available_projects` is empty. skip the initial reads``` |
| `no-invented-or-broad-fallback` | ``do not invent a name, drop `project` as a workaround, or search `all_projects` `` |
| `explicit-cross-project-recall-only` | `**cross-project recall exception** (it applies whatever step 1 returned): search outside the resolved project, or when none resolved, only when the user explicitly asks to recall memory across projects or from a named other project. the requested scope does not become the current project, and a request to work on another project is not a request to recall from it` |
| `searches-use-resolved-project` | `searches in this section use the project resolved at session start` |

**Slim contract** (name → phrase, 8):

| Name | Phrase |
|---|---|
| `resolve-before-initial-reads` | ``before the first `mem_context`, `mem_search`, or `mem_review`, call `mem_current_project` and wait for it`` |
| `cwd-only-when-schema-supports` | ``pass the runtime workspace as `cwd` only if the tool schema accepts it`` |
| `workspace-guard-terminal` | ``apply the first matching rule and stop: (1) runtime workspace unknown, returned `cwd` missing or different, or the call fails: skip those initial reads`` |
| `ambiguity-exact-choice-not-key` | ``(2) `available_projects` non-empty or `project_source` `ambiguous`: ask the user to choose exactly one value, do not pass it as `project` `` |
| `ambiguous-reresolve-or-skip` | ``re-resolve only via `cwd` with that repository's directory, else skip those reads`` |
| `empty-project-skips` | ``(3) empty `project`: skip those reads`` |
| `unique-after-guards` | ``(4) otherwise pass the exact returned `project` as `project` `` |
| `no-invented-or-broad-fallback` | `do not invent a name, and do not fall back to all projects unless the user explicitly asks to recall across projects or from a named other project` |

(In the tables, a phrase ending in a code span is written with a trailing space inside the double backticks for
Markdown reasons; the phrase itself ends at the closing backtick of that span, with no trailing space.)

### 15.2 Helpers (names free)

- **Missing** (`missingStartup(content string, contract []invariant) []string`): names, in order, whose normalized
  phrase is not in the normalized content; empty non-nil slice when none.
- **In order** (`assertInOrder(t, surface, content string, phrases ...string)`, `t.Helper()`): walk the phrases with
  `last = -1`; `idx` = index of the normalized phrase in the normalized content (first occurrence); `idx <= last` →
  `t.Errorf("surface %q: %q missing or out of order (index %d, previous %d)", surface, phrase, idx, last)` and
  return (report only the first problem); else `last = idx`.
- **Injected prompt** (`injectedPrompt(t, path string, inject func(home string) error) string`, `t.Helper()`):
  `home := t.TempDir()`; inject error → `t.Fatalf("inject error = %v", err)`; read `filepath.Join(home, path)`;
  error → `t.Fatalf("ReadFile(%s) error = %v", path, err)`.
- **Inject Claude** (`version → func(home) error`): `InjectWithOptions(home, claudeAdapter(),
  InjectOptions{Version: version})`, error only. No look-path stub is installed (unlike file 12).

### 15.3 Test: rendered and injected surfaces

Original `TestStartupProjectResolution_RenderedAndInjectedSurfaces`. Surfaces (no subtests; the injections run while
the list is built):

| Surface | Content | Contract |
|---|---|---|
| `full` | `protocolFull()` | full |
| `slim` | `protocolSlim()` | slim |
| `injected claude slim` | injected prompt `.claude/rules/lsh-engram.md` with version `1.18.0` | slim |
| `injected claude below floor` | injected prompt `.claude/rules/lsh-engram.md` with version `""` | full |

Each missing name → `t.Errorf("surface %q violates startup project-resolution invariant %q", surface, name)`.

### 15.4 Test: ordering and session authority

Original `TestStartupProjectResolution_OrderingAndSessionAuthority`.

1. In order on `full` (surface `full`): `1. **Resolve the project before reading memory.**`;
   `**Workspace check (terminal)**`; `**Ambiguous**`; `**Unique**`; `**No project**`;
   `2. **Use the runtime's session identity.**`; `3. **Persist state.**`;
   `**Cross-project recall exception** (it applies whatever step 1 returned)`; `### When to search memory`;
   `Searches in this section use the project resolved at session start`.
2. In order on `protocolSlim()` (surface `slim`): ``call `mem_current_project` and wait for it``;
   `(1) runtime workspace unknown`; ``(2) `available_projects` non-empty``; ``(3) empty `project` `` (ends at the
   backtick); ``(4) otherwise pass the exact returned `project` `` (ends at the backtick).
3. On normalized full: `start` = index of normalized `1. **Resolve the project before reading memory.**`, `end` =
   index of normalized `2. **Use the runtime's session identity.**`. `start < 0 || end < start` →
   `t.Fatal("full protocol missing bounded startup resolution step")`. The slice `[start:end]` contains
   `mem_session_start` or `session_id` → `t.Error("startup project resolution must not touch session registration or
   identity")`.
4. Normalized full lacks ``do not call `mem_session_start` to create one`` → `t.Error("full protocol lost the
   top-level runtime session authority rule")`.

### 15.5 Test: the detector rejects weakened branches (6 subtests)

Original `TestStartupProjectResolution_DetectorRejectsWeakenedBranches`. For each row: normalize content; replace the
first occurrence of the normalized positive with the normalized weakened text. Unchanged →
`t.Fatalf("positive branch %q not found", positive)` (raw positive). `missingStartup(mutated, contract)` empty →
`t.Fatal("weakened startup branch was incorrectly accepted")`.

| Subtest | Content | Positive | Weakened | Contract |
|---|---|---|---|---|
| `full ambiguous guess` | full | ``ask the user to choose exactly one value from `available_projects`. that value names a workspace alternative, not a project key, so it is never passed as `project` `` | ``pick the most likely value from `available_projects` and pass it as `project` `` | full |
| `full broad fallback` | full | ``or search `all_projects` `` | ``or fall back to an `all_projects` search`` | full |
| `full workspace mismatch accepted` | full | ``skip the initial project-scoped reads, trust neither `project` nor `available_projects` from that result`` | ``continue with the returned `project` `` | full |
| `full work request as recall consent` | full | `asks to recall memory across projects or from a named other project` | `asks for another project` | full |
| `slim ambiguous guess` | slim | ``ask the user to choose exactly one value, do not pass it as `project` `` | ``pick the most likely value and pass it as `project` `` | slim |
| `slim workspace mismatch falls through` | slim | `or the call fails: skip those initial reads` | `or the call fails: continue to the next rule` | slim |

(Same trailing-space note as 15.1.)

---

## File 16: `internal/components/reviewassets/lens_and_entry_text_test.go`

Replaces `lens_selection_contract` (package `reviewassets`). Theme: the rendered review contract tells the agent to
pick its 4R lenses by consequence and shows where the selection travels; it enters review only for a `review_due`
candidate or an explicit user request. Both tests loop over agents `[model.AgentClaudeCode]` with one subtest per
agent named by the ID (`claude-code`), content `ContractFor(agent)` (not `ReviewExecutionContractFor`). All checks
case-sensitive; the first failure is fatal.

1. Name (keep) `TestReviewContractsTellTheAgentToSelectItsLenses`. Required, in this order; missing →
   `t.Fatalf("%s review contract omits %q", agent, want)`: `## Lens selection`; `Pick every lens pertinent to what you
   touched and how you touched it, and only those`; `` `risk` when a mistake could expose, lose, or irreversibly
   change something ``; `` `resilience` when it changes behavior under failure ``; `` `readability` when it changes
   what others read or depend on ``; `` `reliability` when it changes logic or observable behavior ``;
   `Requirement compliance is verify's job before review`; `--next-transition --lenses <r,...> --lenses-reason
   "<what you touched and how>"`; `` `start_lens_selection` `` (with backticks). Contains `A deterministic blocker
   needs no refuter; inferential blockers share one read-only refuter batch.` → `t.Fatalf("%s review contract still
   says every deterministic blocker skips the refuter", agent)`.
2. Name (keep) `TestReviewContractsEnterReviewOnlyWhenDue`. Each missing → `t.Fatalf("%s entry rule omits %q", agent,
   want)`: `Review is an extra outside view for high-risk work, never a per-candidate ritual.`; `or the user
   explicitly asks for a review of this candidate; otherwise do not start one, because the risk tier already routed
   it.`; `A verifier never replaces this review for a high or escalated candidate: it runs in addition.`. Lacks
   `--escalate-item <1-6> --escalate-reason` → `t.Fatalf("%s entry rule does not carry the agent's escalation on
   assess (%q)", agent, escalation)`. Contains `because verify already covered it` → `t.Fatalf("%s entry rule still
   says verify covers a high or escalated candidate", agent)`. Then, on the contract with every `Never skip` replaced
   by `never skip`, each present of `Enter this lifecycle once per candidate`, `Do this once per candidate`, `never
   skip the preflight because the user did not ask for a review` → `t.Fatalf("%s entry rule still reviews every
   candidate (%q)", agent, banned)`.

---

## Files 17 to 20: `internal/reviewtransaction` (package `reviewtransaction`)

All four parse Go source with `go/parser.ParseFile(fset, path, nil, 0)` (from disk, no comments, fresh
`token.NewFileSet()`) and walk with `ast.Inspect` (every node, nested ones included). A position `<pos>` is
`fset.Position(node.Pos()).String()`, that is `path:line:col` with the path as passed in.

## File 17: `internal/reviewtransaction/retired_compact_api_scan_test.go`

Replaces `compact_receipt_gate_removal_guard`. Theme: the retired compact-v2 receipt publication, replay and gate API
names never come back in production code of reviewtransaction, cli or sddstatus.

- **Directories** (relative to `internal/reviewtransaction`), in order: `.`, `../cli`, `../sddstatus`.
  `../sddstatus` does not exist today; its glob is empty and that is fine (keep it).
- **Files** per directory: `filepath.Glob(filepath.Join(dir, "*.go"))` (`t.Fatal(err)`), drop paths ending in
  `_test.go`, sort. All build tags included; not recursive.
- **Retired names** (12): `AssessCompactGateTarget`, `CompactGateTargetApplicability`, `CompactGateTargetAssessment`,
  `CompactReceipt`, `CompactReceiptEqual`, `CompactReceiptSchema`, `CompactReceiptSchemaOf`, `EvaluateCompactGate`,
  `ParseCompactReceipt`, `SDDReceiptRef`, `ValidateSDDReceiptRef`, `WriteCompactReceiptAtomic`.
- **Scanner** (`retiredAPIViolations(path) ([]string, error)`): parse (error returned); every `*ast.Ident` whose name
  is retired (declarations, uses, selector names, field names; not strings or comments) → `<pos>: <Name>`. Returns an
  empty non-nil slice when clean.

Test (keep name) `TestCompactReceiptAndGateAPIsAreAbsentFromProductionPackages`: for each directory and file: scan
error → `t.Fatalf("scan %s: %v", path, err)`; violations → `t.Errorf("%s retains retired compact-v2 receipt/gate
APIs: %v", path, violations)` (continue to the next file).

## File 18: `internal/reviewtransaction/gate_files_write_scan_test.go`

Replaces `gate_write_guard`. Theme: the files a `review validate` call reaches to decide a verdict never call the
write primitives that once let a gate mutate authority.

- **Files** (closed list, relative to the package dir), in order: `gate.go`, `compact_gate.go`,
  `compact_gate_discovery_baseline.go`, `legacy_projection.go`, `native_request.go`,
  `compact_approved_invalidation.go`. Today only `gate.go`, `compact_gate.go` and `native_request.go` exist. Keep all
  six: a **missing file counts as zero violations, not an error** (the parse error satisfies `os.IsNotExist`), so a
  file that comes back under one of those names is scanned again.
- **Forbidden callees** (3): `acquireStoreLock`, `writeAtomic` (bare same-package calls) and `os.Remove`.
- **Callee name** of a call: `Fun` is an `*ast.Ident` → its name; `Fun` is an `*ast.SelectorExpr` whose `X` is an
  `*ast.Ident` → `X.Sel`; anything else → `""`. So `store.writeAtomic(…)` is `store.writeAtomic` and does not match.
- **Scanner** (`scanGateFile(path) ([]string, error)`): parse; not-exist → `(nil, nil)`; other parse error returned.
  Each `*ast.CallExpr` with a forbidden callee → `<pos of the call>: <callee>`.

Test `TestNoGateWritesAuthority_CallAbsenceGuard`: scan every file, concatenating violations; scan error →
`t.Fatalf("scan %s: %v", name, err)`; any violation → `t.Fatalf("gate evaluation code calls a write primitive (must
be zero after Slice 7's deletion): %v", violations)`.

## File 19: `internal/reviewtransaction/legacy_dispatch_verbs_scan_test.go`

Replaces `legacy_readonly_guard`. Theme (design decision D5: delete legacy mutation, keep legacy read): the retained
read symbols are still declared; the six retired mutation verbs are not dispatched by `internal/cli/review_facade.go`;
the five compact-v2 compatibility verbs still are.

### 19.1 Data

- **Retained read symbols** (file → names): `candidate_decline.go` → `parseCandidateDeclineAuthorization`.
- **Retired verbs** (6): `reconcile-authority`, `reconcile-authority-batch`, `quarantine-legacy`,
  `quarantine-legacy-fix-scope`, `repair-legacy-alias`, `dispose-result`.
- **Live compact-v2 verbs** (5): `invalidate`, `abandon`, `recover`, `reclaim`, `reopen-results`.
- **Dispatch functions** (2): `runReviewCommand`, `runReviewCommandContext`, in `../cli/review_facade.go`.

### 19.2 Helpers (names free)

- **Declared identifiers** (`declaredIdentifiers(path) (map[string]bool, error)`): parse (error returned); over every
  node: `*ast.FuncDecl` name (methods included), `*ast.TypeSpec` name, every name of every `*ast.ValueSpec` (at any
  depth, local `var`/`const` included). A coarse set; it is enough for "still declared".
- **Case literals** (`caseLiterals(path, funcName) ([]string, error)`): `os.Stat(path)` first (error returned); parse
  (error returned). For every `*ast.FuncDecl` named `funcName` with a body (methods count too): walk the whole body and,
  for every `*ast.CaseClause` (nested switches included; `select` clauses are a different node and do not count), take
  each list expression that is an `*ast.BasicLit` of kind `token.STRING`, with `"` stripped from both ends
  (`strings.Trim(value, "\"")`). Return them in walk order.
- **Reachable verbs** (`reachableVerbs(t) map[string]bool`, `t.Helper()`): union of case literals of both dispatch
  functions; error → `t.Fatalf("scan dispatch function %s: %v", fn, err)`.

### 19.3 Tests

1. `TestLegacyReadOnlyGuardRetainedSymbolsDeclared`: one subtest per retained file, named by the file
   (`candidate_decline.go`). Parse error → `t.Fatalf("parse %s: %v", file, err)`. First symbol not declared →
   `t.Fatalf("%s no longer declares retained read symbol %q (D5 requires it to survive every legacy-mutation deletion
   slice)", file, symbol)`.
2. `TestLegacyReadOnlyGuardMutationVerbsUnreachable`: retired verbs that are reachable, in list order; any →
   `t.Fatalf("retired verbs still reachable from review_facade.go dispatch: %v (each one this wave retired must stay
   unreachable)", stillReachable)`.
3. `TestLegacyReadOnlyGuardLiveCompactV2VerbsRemainReachable`: live verbs that are not reachable, in list order; any
   → `t.Fatalf("compact-v2 mutation verbs still live after G2a3 retired dispose-result are no longer reachable from
   review_facade.go dispatch: %v (either this was an unintentional deletion, or the verb genuinely retired -- move it
   to legacyRetiredMutationVerbs with the written reason in the same slice)", missing)`. The message names the list
   `legacyRetiredMutationVerbs`; keep that word in the message even if the new file names the list differently.

## File 20: `internal/reviewtransaction/shadow_mutation_scan_test.go`

Replaces `shadow_readonly_guard`. Theme: a reusable read-only scanner. No production `shadow_*.go` file is left (the
glob-and-scan test was retired with them), so this file holds the scanner, its unit test, and the entry point K3's
candidate guard calls.

### 20.1 Data

- **Mutating types** (3): `CompactState`, `Store`, `CompactStore`.
- **Write primitives** (14, `pkg.Func` form): `os.WriteFile`, `os.Create`, `os.OpenFile`, `os.MkdirAll`, `os.Mkdir`,
  `os.Remove`, `os.RemoveAll`, `os.Rename`, `os.Symlink`, `os.Link`, `os.Chmod`, `os.Truncate`, `os.WriteAt`,
  `ioutil.WriteFile`.

### 20.2 Scanner (must keep `scanShadowReadOnlySourceFile`)

- **`scanShadowReadOnlySourceFile(path string) ([]string, error)`** (name and signature fixed; K3 calls it): parse the
  file from disk (mode 0; parse error returned), then scan the tree.
- **From bytes** (`scanShadowReadOnlySource(filename string, src []byte) ([]string, error)`, name free): parse `src`
  with that filename, then scan the tree.
- **Named type** of a type expression: `*X` with `X` an `*ast.Ident` → (`X`, pointer); `*` of anything else → (`""`,
  pointer); an `*ast.Ident` → (name, not pointer); anything else (selectors from other packages, generics, arrays) →
  (`""`, not pointer). Exactly one pointer level is unwrapped.
- **Callee name**: `Fun` is an `*ast.SelectorExpr` whose `X` is an `*ast.Ident` → `X.Sel`; else `""` (local calls and
  method calls on expressions do not count).
- **Tree scan** (every node, in `ast.Inspect` order; one entry per offending node):
  - `*ast.FuncDecl` with a receiver: for each receiver field whose named type is a pointer to a mutating type →
    `<pos of the FuncDecl>: func <Name> declares a *<Type> pointer receiver`. (A `FuncDecl` without a receiver adds
    nothing; its children are still walked.)
  - `*ast.Field` (receivers, parameters, results, struct fields) whose named type, pointer or not, is a mutating type
    → `<pos>: references mutating type <Type>`. So a `*CompactState` receiver yields two entries.
  - `*ast.ValueSpec` whose explicit type is a mutating type (pointer or not) → `<pos>: declares a variable of
    mutating type <Type>`.
  - `*ast.CallExpr` whose callee name is a write primitive → `<pos>: calls filesystem write primitive <name>`.
  - Git commands are deliberately not checked (read commands and `merge-tree --write-tree` are read-only for
    authority).

### 20.3 Test: the scanner catches mutation shapes (6 subtests)

Original `TestShadowReadOnlyGuardCatchesMutationShapes`. Each source is scanned from bytes with filename
`synthetic_shadow_test_input.go`; parse error → `t.Fatalf("scanShadowReadOnlySource: %v", err)`;
`(len > 0) != want` → `t.Fatalf("violations = %v (len=%d), want non-empty=%v", violations, len(violations), want)`.
Every source starts with `package reviewtransaction` and a blank line.

| Subtest | Rest of the source | want violation |
|---|---|---|
| `clean read-only source` | `import "context"`; blank; `func shadowExampleReadOnly(ctx context.Context, repo string) (string, error) {` / `output, err := runGit(ctx, repo, nil, nil, "rev-parse", "HEAD")` / `return string(output), err` / `}` | no |
| `declares a *CompactState pointer receiver` | `func (state *CompactState) shadowMutates() error { return nil }` | yes |
| `references the Store type in a parameter` | `func shadowTouchesStore(store Store) error { return nil }` | yes |
| `references the CompactStore type in a variable declaration` | `func shadowTouchesCompactStore() {` / `var store CompactStore` / `_ = store` / `}` | yes |
| `calls a filesystem write primitive` | `import "os"`; blank; `func shadowWritesAFile() error {` / `return os.WriteFile("path", nil, 0o644)` / `}` | yes |
| `calls merge-tree --write-tree via runGit, which is allowed` | `import "context"`; blank; `func shadowMergeTree(ctx context.Context, repo, left, right string) ([]byte, error) {` / `return runGit(ctx, repo, nil, nil, "merge-tree", "--write-tree", left, right)` / `}` | no |

Sources are only parsed, never type-checked, so `runGit` and the types need not resolve.

---

## Scanned inputs (must stay where they are)

| Test file | Inputs and method |
|---|---|
| gofmtcheck run | throwaway git repos in temp dirs; production lists files with `git ls-files --cached --others --exclude-standard -z -- *.go` |
| agents adapter scan | `internal/agents/{pi,claude}/*.go` (non-test, not recursive); raw substring scan |
| reviewerprovider boundary | `internal/reviewerprovider/*.go` (non-test); go/ast plus raw substrings |
| app component docs | `docs/architecture.md` (the `  components/` tree, line scan), `docs/codebase/repository-map.md` (regexp), dir listing of `internal/components/*/` |
| app runtime identity | `testdata/golden/*.golden`; `reviewassets.ReviewExecutionContractFor(id)` output; line scan via `extractInvocations` plus regexp |
| catalog agents doc | `docs/agents.md` (the `| Agent | ID |` table, line scan) |
| assets judgment | embedded `skills/lsh-judgment/SKILL.md`, `skills/lsh-judgment/references/prompts-and-formats.md`, `claude/agents/lsh-{judge-a,judge-b,fix}.md` |
| assets runtime placeholder | every embedded file (`assets.FS`, all types); regexp; `skills/_shared/review-ledger-contract.md` |
| assets shared inventory | embedded `skills/_shared/**` |
| assets delivery text | embedded `skills/work-unit-commits/SKILL.md`, `skills/chained-pr/SKILL.md`, `skills/chained-pr/references/chaining-details.md`, `skills/lsh-review-defect-workflow/SKILL.md`; root `skills/work-unit-commits/SKILL.md` |
| assets frontmatter | every embedded `skills/**/SKILL.md`; line parser |
| components installed delivery | the `lsh-engram.md` rule a real injection writes under a temp home |
| engram files | `protocolFull()`, `protocolSlim()`, `protocolAssetContent()` (embedded `internal/assets/engram/protocol.md`); fixtures `internal/components/engram/testdata/protocol-{full,slim}.md`; the injected `.claude/rules/lsh-engram.md` |
| reviewassets | `ContractFor(model.AgentClaudeCode)` |
| retired compact API | `internal/reviewtransaction/*.go`, `internal/cli/*.go`, `internal/sddstatus/*.go` (non-test; the last is absent); go/ast identifiers |
| gate files | `internal/reviewtransaction/{gate,compact_gate,compact_gate_discovery_baseline,legacy_projection,native_request,compact_approved_invalidation}.go` (three absent) |
| legacy dispatch | `internal/reviewtransaction/candidate_decline.go`; `internal/cli/review_facade.go` (`runReviewCommand`, `runReviewCommandContext`) |
| shadow scanner | synthetic sources only (production callers: K3's candidate guard on `candidate_relation.go`, `candidate_identity.go`) |

No allowlist or baseline file is read by any K4 test. The closed lists in 2.1, 3.1, 3.6, 17, 18, 19.1 and 20.1 are the
only allow/deny data, and they are given in full above.

## References elsewhere in the repository

`git grep` of the 20 basenames and the kept test names (excluding the files themselves and the triage files):

| Where | What | Action after the rewrite |
|---|---|---|
| `internal/reviewtransaction/candidate_readonly_guard_test.go:16, 43` (K3 original) | comment names `shadow_readonly_guard_test.go`; calls `scanShadowReadOnlySourceFile` | keep the function (K3's rewrite calls it too) |
| `docs/specs/go/tests-k3.md:86, 777-798, 838` | `scanShadowReadOnlySourceFile` "K4, rewrite pending"; comments in `gate_write_guard_test.go:11` and `shadow_readonly_guard_test.go:159` | consistent with this spec; the comments disappear with the originals |
| `docs/specs/go/tests-k5.md:383-389, 813, 826` | `claudeAdapter`/`readTestFile` kept for `delivery_guarantee_installed`; its declared names listed for clash checks | the new file 12 uses both; its own helper names are free |
| `docs/specs/go/tests-k0.md:617` | engram `claudeAdapter` user `startup_resolution` | file name goes stale |
| `CLAUDE.md:22` | "`internal/gofmtcheck` is a test that enforces gofmt on tracked files" | inaccurate today (see 1.1); package stays, so no rename |
| `docs/specs/go/bench-b1.md:774`, `bench-b2.md:1004`, `cli-c1.md:854`, `cli-c2.md:998`, `cli-c3.md:677`, `cli-c4.md:714`, `cli-r1a.md:1318`, `cli-r1b.md:1005`, `cli-r2.md:1119`, `cli-r3.md:1491`, `cli-r4.md:1239`, `cli-r5.md:1117`, `cli-r6.md:814`, `cli-r7.md:1002`, `cli-r8.md:1240`, `cli-r9.md:806`, `components-permissions.md:353`, `components-persona.md:327`, `components-skills.md:333`, `filemerge.md:806`, `guard-oddsignal-g1.md:1170`, `pipeline.md:357`, `reviewtransaction-t1.md:1431`, `t10.md:1140` | name the `internal/gofmtcheck` package | none (package, not file) |
| `docs/specs/go/agents.md:456`, `agents-claude.md:518` | `adapter_forbidden_construction_guard_test.go` | file name goes stale |
| `docs/specs/go/reviewerprovider.md:499` | `adapter_minimality_guard_test.go` | file name |
| `docs/specs/go/app.md:626-627` | `docs_inventory_test.go`, `documented_provenance_test.go` | file names |
| `docs/specs/go/catalog.md:200-201` | `agents_docs_test.go`, `TestAgentsDocMatchesCatalog` | file name; test name stays if kept |
| `docs/specs/go/assets.md:178` | `shared_skill_files_test.go` | file name |
| `docs/specs/go/reviewtransaction-t1.md:45, 1275, 1428`, `t2.md:13`, `t4.md:1082`, `t5.md:540-541`, `t6.md:871, 1345, 1358, 1439, 1461`, `t11.md:678`, `t14.md:935`, `cli-r1a.md:1246`, `large-packages-partition.md:58-59` | gate write guard, legacy read-only guard, shadow scanner, compact removal guard (file names; `t6.md:1358` the `gateWriteGuard…` helper names; three test names) | file names go stale; test names stay if kept |
| `docs/specs/prompts/core/lsh-fix.md:42-67`, `lsh-judge-a.md:40-73`, `lsh-judge-b.md:32-51`, `skills/lsh-judgment.md:76-90`, `core/skill-resolver.md:65`, `core/orchestrator.md:242-243`, `core/lsh-orchestrator-sections.md:203`, `core/lsh-work.md:149` | line anchors into `judgment_day_standalone_test.go` | update file names and anchors |
| `docs/specs/prompts/core/review-ledger-contract.md:126-127, 138, 148, 161, 173, 180-191`, `core/lsh-orchestrator-sections.md:166, 189, 339`, `core/lsh-explore.md:47`, `skills/README.md:53` | anchors into `runtime_identity_test.go`, `shared_skill_files_test.go`, `lens_selection_contract_test.go` | update |
| `docs/specs/prompts/core/shared-readme.md:21-24, 43` | anchors into `shared_skill_files_test.go` | update |
| `docs/specs/prompts/skills/README.md:31, 89`, `chained-pr.md:82, 89-90, 94`, `lsh-review-defect-workflow.md:45-46`, `work-unit-commits.md:56-62`, `lsh-bench.md:47`, `cognitive-doc-design.md:49`, `go-testing.md:67`, `lsh-debugging.md:61`, `lsh-diagnose.md:67`, `skill-creator.md:83-84`, `skill-improver.md:57`, `skill-registry.md:60`, `tui-design.md:117` | anchors into `skill_text_parity_test.go`, `skills_frontmatter_test.go` | update |
| `docs/specs/prompts/core/engram-protocol.md:74-97, 116-202, 219` | anchors into `delivery_guarantee_installed_test.go`, `engram/delivery_guarantee_test.go`, `protocol_test.go`, `startup_resolution_test.go` | update |
| `docs/research/prompt-inventory.md:174, 185, 191, 1878, 1894-1900, 1924-1925, 1933-1940` | file names of the assets, engram, reviewassets, app and components tests | historical research; optional |
| `lsh/tasks/gentle-shell-parity-p0.md:10`, `lsh/tasks/prompt-rewrite.md:64` | mention the delivery-skill and judge-format literals | historical task logs; optional |
| `docs/specs/go/test-triage.md:70` and `test-triage.tsv` (20 rows) | K4 row | mark K4 done |

## Writer checklist

1. 48 test functions (2 + 2 + 3 + 3 + 1 + 2 + 3 + 2 + 4 + 5 + 1 + 1 + 3 + 5 + 3 + 2 + 1 + 1 + 3 + 1). Subtests today:
   3 (gofmtcheck), 4 + 3 (agents), 1 (provenance, per review runtime), 13 (frontmatter, per skill), 2 (installed
   delivery), 1 (opposite contract), 1 + 2 (protocol), 6 (weakened branches), 1 + 1 (reviewassets), 1 (retained
   symbols), 6 (shadow shapes).
2. Keep `scanShadowReadOnlySourceFile(path string) ([]string, error)` and the test names in "Names the writer must
   keep". Use, do not redeclare: `claudeAdapter`/`readTestFile` (components), `claudeAdapter` (engram),
   `readRepoRootFile` (assets), `extractInvocations` (app). Declare the engram semantic-match vocabulary once.
3. Compile with `go vet` and `go test -run '^$'` per package after deleting the originals; a duplicate helper name is
   the likely error (the engram vocabulary, `unquote` in assets).
4. Mutation checks worth running once: add `"--consent"` to `internal/agents/claude/paths.go` (one agents subtest
   fails); add a `for` loop to `claude_adapter.go` (`contains a loop`); add a line `    ghost/` to
   the architecture tree (invented `ghost`); put `--agent claude-code` in a fenced `lsh` line of an embedded skill
   (runtime placeholder scan fails); drop `"reclaim"` from `review_facade.go`'s dispatch (live-verb test fails); add an
   `os.Remove` call to `gate.go` (gate scan fails).
5. Full suites of the ten packages: `./internal/gofmtcheck`, `./internal/agents`, `./internal/reviewerprovider`,
   `./internal/app`, `./internal/catalog`, `./internal/assets`, `./internal/components`,
   `./internal/components/engram`, `./internal/components/reviewassets`, `./internal/reviewtransaction`; plus
   `go run ./internal/gofmtcheck` from the repo root for the new files.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/agents/adapter_forbidden_construction_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/agents/adapter_review_token_scan_test.go`, `internal/agents/agents_contract_test.go` |
| `internal/app/docs_inventory_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/app/app_contract_test.go`, `internal/app/app_regression_test.go`, `internal/app/backup_restore_dispatch_test.go`, `internal/app/command_dispatch_test.go` and 13 more in `internal/app/` |
| `internal/app/documented_provenance_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/app/app_contract_test.go`, `internal/app/app_regression_test.go`, `internal/app/backup_restore_dispatch_test.go`, `internal/app/command_dispatch_test.go` and 13 more in `internal/app/` |
| `internal/assets/judgment_day_standalone_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/runtime_identity_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/shared_skill_files_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/skill_text_parity_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/assets/skills_frontmatter_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/assets/assets_contract_test.go`, `internal/assets/assets_test.go`, `internal/assets/bundled_skill_parity_test.go`, `internal/assets/defect_workflow_skill_text_test.go` and 11 more in `internal/assets/` |
| `internal/catalog/agents_docs_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/catalog/agents_doc_table_test.go`, `internal/catalog/catalog_contract_test.go` |
| `internal/components/delivery_guarantee_installed_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/components/engram_installed_delivery_test.go`, `internal/components/installed_golden_test.go` |
| `internal/components/engram/delivery_guarantee_test.go` | deleted; rewritten by this unit |
| `internal/components/engram/protocol_cadence_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/components/engram/delivery_guarantee_text_test.go`, `internal/components/engram/engram_contract_test.go`, `internal/components/engram/protocol_save_cadence_test.go`, `internal/components/engram/protocol_sections_test.go` and 2 more in `internal/components/engram/` |
| `internal/components/engram/protocol_test.go` | deleted; rewritten by this unit |
| `internal/components/engram/startup_resolution_test.go` | deleted; rewritten by this unit |
| `internal/components/reviewassets/lens_selection_contract_test.go` | deleted; rewritten by this unit |
| `internal/reviewerprovider/adapter_minimality_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/reviewerprovider/adapter_boundary_scan_test.go`, `internal/reviewerprovider/reviewerprovider_contract_test.go` |
| `internal/reviewtransaction/candidate_readonly_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/reviewtransaction/candidate_files_readonly_test.go`, `internal/reviewtransaction/compact_testfixtures_test.go`, `internal/reviewtransaction/compat_causality_test.go`, `internal/reviewtransaction/compat_correction_budget_test.go` and 45 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/gate_write_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/reviewtransaction/candidate_files_readonly_test.go`, `internal/reviewtransaction/compact_testfixtures_test.go`, `internal/reviewtransaction/compat_causality_test.go`, `internal/reviewtransaction/compat_correction_budget_test.go` and 45 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/shadow_readonly_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/reviewtransaction/candidate_files_readonly_test.go`, `internal/reviewtransaction/compact_testfixtures_test.go`, `internal/reviewtransaction/compat_causality_test.go`, `internal/reviewtransaction/compat_correction_budget_test.go` and 45 more in `internal/reviewtransaction/` |
