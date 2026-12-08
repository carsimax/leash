# K2: source-scan and ratchet tests in internal/cli

Unit K2 rewrites, clean-room, five inherited test files of `internal/cli` (package `cli`, internal tests) listed in
the "Keep and rewrite" table of `test-triage.md`. A writer builds the new files from this document alone; then the
originals are deleted in the same commit. Every scenario, table row, assertion and failure message below has to
survive. The refusal ratchet is a repository gate (CLAUDE.md names it), so its semantics are specified to the byte.

**Snapshot.** Branch `feat/own-license-rewrite` at `003feca09`. All 28 test functions in scope pass today (about
1.5 s for the set; `TestV2TransitionSchemasAcceptProviderPayloadsAndRejectDrift` and
`TestNativeCaptureCollectArgumentsCarryRunnableTokens` are the only slow ones).

## Summary

| Original file (`_test.go` omitted) | Lines | Tests | Proposed new file(s) |
|---|---:|---:|---|
| refusal_resolution_ratchet | 1,358 | 7 (25 subtests) | `refusal_ratchet_test.go` (tests) + `refusal_ratchet_analyzer_test.go` (analyzer) |
| review_integration_contract_guard | 623 | 8 (1 subtest) | `review_integration_doc_guard_test.go` |
| review_next_transition_docs | 378 | 7 | `review_stop_reason_table_test.go` |
| review_transition_schema_drift | 381 | 3 (4 subtests) | `review_v2_transition_schema_test.go` |
| review_collect_transition_token | 197 | 3 | `review_collect_argument_token_test.go` |
| **total** | **2,937** | **28** | 6 new files |

None of the six proposed names exists in `internal/cli` today. Splitting the ratchet into tests plus analyzer is a
suggestion; one file is fine.

### Names the writer must keep

1. **Declarations other kept files use** (found by compiling the package with the five originals emptied through
   `go test -c -gcflags=-e -overlay`; this is the complete list):

   | Name and signature | Declared in (original) | Used by (kept file) |
   |---|---|---|
   | `readReviewIntegrationDoc(t *testing.T) string` | review_integration_contract_guard | `review_capabilities_test.go:419` |
   | `reviewCommandDispatchVerbs(t *testing.T) map[string]bool` | review_integration_contract_guard | `review_named_continuation_test.go:287` (inside `reviewDispatchableReviewVerbs`, which K2 itself calls) |
   | `reviewCommandDispatchVerbsFromSource(t *testing.T, source []byte) map[string]bool` | review_integration_contract_guard | `review_assess_test.go:425` |
   | `reviewLedgerContractAsset` (untyped string const) | review_next_transition_docs | `review_acknowledged_restart_test.go:51` |
   | `reviewStopReasonDocsSection(t *testing.T, docs string) string` | review_next_transition_docs | `review_acknowledged_restart_test.go:51`, `review_stop_invariant_test.go:246` |
   | `reviewStopReasonDocsContinuations(t *testing.T, section string) map[string]string` | review_next_transition_docs | `review_acknowledged_restart_test.go:51`, `review_stop_invariant_test.go:247, 292` (line 292 passes a whole document, not a section) |
   | `reviewStopTransitionCallRegexp` (`*regexp.Regexp`, group 1 = code) | review_next_transition_docs | `review_stop_invariant_test.go:201` (`FindAllStringSubmatch`, reads `match[1]`) |
   | `reviewV2SchemaDirectory(t *testing.T) string` | review_transition_schema_drift | `review_intended_untracked_test.go:153` |
   | `readReviewV2SchemaDocument(t *testing.T, root, name string) map[string]any` | review_transition_schema_drift | `review_intended_untracked_test.go:153` |

   No other package uses any K2 declaration (they are package `cli` test files).

2. **Test function names that kept text points at** (strongly recommended: keep these exact names):
   - `TestEveryProductionRefusalNamesResolutionOrDeclaresByDesign`. The ratchet's own failure and log messages tell
     the operator to run `-run TestEveryProductionRefusalNamesResolutionOrDeclaresByDesign`, and many specs cite it
     (see "References").
   - `TestEveryReviewStopReasonCodeHasADocsContinuation`. Kept `review_stop_invariant_test.go:259` prints it in a
     failure message, and line 188 cites it in a comment.
   - `TestRefusalRatchetVocabularyMatchesBenchClassifier`, cited by `bench-b1.md:67` and `bench-partition.md:33`.

   Other test names are free, but must not collide with existing tests in the package. In particular these exist
   in other files and are **not** K2: `TestReviewIntegrationOperationRegistryOwnsPublishedAndFailurePolicy`,
   `TestReviewIntegrationFailureMapsTargetResolutionBeforeGateDenial`,
   `TestReviewIntegrationDocumentationMatchesRuntimeContract`,
   `TestReviewIntegrationDocumentationMatchesPublishedArtifactInventory`. Reusing the original K2 names is the safe
   choice.

3. **Repository interface of the ratchet**: the environment variable `LSH_REFUSAL_RATCHET_UPDATE`, the baseline path
   `.refusal-ratchet-baseline.txt` at the repository root, its line format, and the marker grammar
   `// refusal:by-design <shape>: <reason>` (485 markers in production source today). None of these may change.

`// guard:population` markers are **not** part of K2: they belong to `guard_population_test.go` (unit K3).

## Shared dependencies (not part of K2; do not recreate)

| Name | Defined in | Notes |
|---|---|---|
| `reviewEnabledHome(t) string`, `initReviewCLIRepo(t) string`, `decodeStrictReviewJSON(t, payload []byte, target any)` | `testhelpers_test.go` (K0) | Specified in `tests-k0.md`. `reviewEnabledHome` sets HOME per test with review mode enabled; `initReviewCLIRepo` builds a canonical temp repo with one commit `base` (`tracked.txt` = `base\n`); `decodeStrictReviewJSON` decodes strictly (unknown fields fail). Package TestMain (`protocol_probe_test.go`) sandboxes HOME. |
| `reviewDispatchableReviewVerbs(t) map[string]bool` | `review_named_continuation_test.go` (K3, keep) | Calls K2's `reviewCommandDispatchVerbs(t)`, fails if empty, then adds the verbs that `internal/app/app.go` pre-dispatches in its `case "review":` arm (for example `mode`). |
| `writeReviewStartCandidate(t, repo, path, contents string, mode os.FileMode)`, `boundNegotiatedStartArgs(t, args []string) []string`, `runNegotiatedReviewStart(t, repo, lineage string) ReviewIntegrationStartResult` | `review_start_contract_test.go` (K11, keep) | |
| `compileWholePublishedReviewSchema(t, version, name string) *jsonschema.Schema`, `validatePublishedReviewSchema(t, schema, payload []byte)` | `review_published_schema_conformance_test.go` (K6, keep) | Specified in `tests-k6.md`. |
| `decodeJSONObjectCopy(t, payload []byte) map[string]any`, `schemaStringArray(t, value any) []string` | `review_provider_artifact_contract_test.go` (K6, keep) | |
| `sortStrings(values []string)` | `review_status_contract_test.go` (K6, keep) | In-place ascending sort. |
| `compileWholeNativeStatusSchema(t, name string) *jsonschema.Schema`, `validateAgainstPublishedStatusNextTransitionSchema(t, version, schemaFile string, payload []byte)` | `review_next_transition_test.go` (K13, keep) | |
| `captureCleanCLIReviewerResult(t, repo string, started ReviewFacadeStartResult, order int, stdout *bytes.Buffer)` | `review_last_event_closure_test.go` (K15, keep) | Captures a clean (no findings) result for lens `order`, writing the CLI output to `stdout`. |
| `assets.MustRead(path string) string` | `internal/assets` (production) | Reads an embedded asset; panics if missing. |

All paths below are relative to the package directory `internal/cli` (the test working directory) unless they start
with `../`.

---

## File 1 and 2: `refusal_ratchet_test.go` + `refusal_ratchet_analyzer_test.go`

Replaces `refusal_resolution_ratchet`. Theme: every refusal an operator can read in the production code of
`internal/cli` and `internal/reviewtransaction` either names a runnable `lsh ...` continuation, carries a valid
by-design marker, or is frozen in a baseline that may only shrink.

### 1.1 Vocabulary

- **By-design shapes** (closed set, exactly three): `operator-knowledge`, `world-action`, `human-authority`.
- **Marker hint**: the substring `refusal:by-design`.
- **Marker grammar** (Go RE2, anchored, applied to the normalized comment text, see 1.4):
  `^refusal:by-design\s+([a-z-]+):\s*(\S.*)$`. Group 1 = shape, group 2 = reason (trimmed; stored but not
  otherwise used).
- **Named continuation**: RE2 `lsh [a-z][a-z-]*` (unanchored, `MatchString`). So `lsh review status` matches,
  `lsh` followed by an uppercase letter, digit or nothing does not.
- **Error-method origin label**: the literal string `Error() string`.
- **Field carriers** (closed allowlist of struct-field key names): `Reason`, `Message`, `message`. Lowercase
  `reason` is deliberately absent.
- **Field-carried ceiling**: `70`.
- **Resolve depth bound**: `6`.

### 1.2 Data model

A **site** has: `file` (slash path relative to the repository root, for example `internal/cli/review_facade.go`),
`line` (1-based), `constructor` (one of `errors.New`, `fmt.Errorf`, `Error() string`, or `<Key>: string` for a field
carrier, for example `Reason: string`) and `message`.

**Baseline key** of a site: `file + "\t" + strconv.Quote(message)`. Never the line number. So unrelated edits above
a site do not churn the baseline, and editing a message re-opens it.

An **analysis** accumulates:

| Field | Meaning |
|---|---|
| violations | sites (carriers 1 and 2) with a static message that name nothing and carry no marker |
| satisfiedNamed | count of carrier 1/2 sites satisfied by a named continuation |
| satisfiedAnnotated | count of carrier 1/2 sites satisfied by a valid marker |
| exemptWraps | count of `fmt.Errorf` sites whose static message contains `%w` |
| unanalyzable | carrier 1/2 sites whose message is not static |
| analyzed | set of baseline keys of **every** carrier 1/2 site with a static message, whatever its classification (wraps included) |
| fieldViolations | carrier 3 sites naming nothing, without a marker |
| fieldSatisfied | count of carrier 3 sites named or marked |
| fieldCarried | set of baseline keys of every carrier 3 site |
| problems | hard-failure strings; never baseline-able |

Merging analyses: concatenate lists, add counters, union the two sets.

### 1.3 Analyzer: per package

Input: a list of `(label, source)` files forming one package. Parse every file with `go/parser.ParseFile(fset,
label, source, parser.ParseComments)` into one shared `token.FileSet`; any parse error aborts with that error. Build
one **text resolver** (1.7) over all parsed files. Analyze each file (1.4 to 1.6) and merge. Sort `problems`
(byte-wise) at the end of each file and again for the package.

The package, not the file, is the unit, because a message can be composed from a helper declared in a sibling file.

The single-file entry point treats one source as a one-file package. Synthetic tests use the label
`synthetic/synthetic.go`; the test helper that runs it fails with `parse synthetic source: <err>` on a parse error.

### 1.4 Markers in one file

For every comment in `file.Comments` (every group, every comment, doc comments included):

1. Normalize: strip a leading `//` (if present), then a leading `/*` (if present), trim spaces; then strip a
   trailing `*/` (if present) and trim spaces again.
2. If the normalized text does not contain `refusal:by-design`, ignore the comment. Otherwise it is a **marker
   attempt**: any comment mentioning the hint, even in prose, must be a valid marker attached to a site.
3. The marker's line is the line of the comment's **end** position (`fset.Position(comment.End()).Line`).
4. If the grammar regex does not match the whole normalized text, store a malformed marker whose problem text is
   built with this format (file label, marker line, normalized text):

   ```
   %s:%d has a malformed refusal:by-design marker (%q); the grammar is `refusal:by-design <shape>: <reason>`
   ```

   Otherwise store shape and reason.
5. Markers are kept in a map keyed by line; a later comment on the same line replaces an earlier one.

**Attachment (adjacency rule).** A site on line `L` takes the marker at line `L`; if there is none, the marker at
line `L-1`. Nothing else: not `L-2`, not `L+1`. Taking a marker sets its `consumed` flag. A marker is not exclusive:
a marker on line `L` can be taken by a site on `L` and by another site on `L+1`, and both count.

The site line is: for a constructor call, the line where the call expression **starts** (`errors` in `errors.New`);
for an Error-method return, the line of the `return` keyword; for a field carrier, the line where the key starts. So
a marker belongs either at the end of that line (trailing) or alone on the line directly above.

**Orphans.** After all three carriers have run, every marker not consumed yields a problem: its malformed text if it
was malformed, else `<file>:<line> has a refusal:by-design marker adjacent to no refusal-origin site; a marker
attached to nothing exempts nothing` (format `%s:%d has a refusal:by-design marker adjacent to no refusal-origin
site; a marker attached to nothing exempts nothing`).

### 1.5 Carrier 1: `errors.New` / `fmt.Errorf` calls

Walk the whole file (`ast.Inspect`) for every `*ast.CallExpr`, in source order, function bodies, closures and
package-level `var` initializers included.

- **Constructor name**: the call's `Fun` must be a selector whose receiver is an identifier spelled exactly
  `errors` with selector `New` (name `errors.New`) or spelled exactly `fmt` with selector `Errorf` (name
  `fmt.Errorf`). Anything else (aliased imports, other packages, method calls) is not a site. A constructor call
  with zero arguments is ignored entirely.
- Take the marker for the site line (1.4).
- **Static message**: the first argument resolves statically only if it is a string literal (interpreted or raw;
  `strconv.Unquote`), a parenthesized static message, or a `+` concatenation whose both sides are static messages.
  A named constant, a variable, a call or any other operator is **not** static.
- **Not static** → unanalyzable: if a marker was taken and it is not malformed, add the problem `<file>:<line>
  carries a refusal:by-design marker on a runtime-built message; the marker exempts nothing it cannot see` (format
  `%s:%d carries a refusal:by-design marker on a runtime-built message; the marker exempts nothing it cannot see`);
  append the site (message empty) to `unanalyzable`; done. A malformed marker taken here is consumed and reported
  nowhere (current behavior; reproduce it).
- **Static**: set the site's message; add its baseline key to `analyzed`.
- **Wrap**: if the constructor is `fmt.Errorf` and the static message contains `%w`: if a marker was taken, add a
  problem: its malformed text if malformed, else `<file>:<line> carries a refusal:by-design marker on a propagation
  site (%w wrap); wraps are exempt plumbing and the marker exempts nothing` (the `%w` is literal text). Count one
  exempt wrap either way; done. (`errors.New` with `%w` in its text is not a wrap.)
- Otherwise **classify** (1.8) with authored text = the static message and operator text = the resolver's rendering
  of **all** call arguments, each rendered at depth 0, empty renderings dropped, joined with `\n`.

### 1.6 Carriers 2 and 3

**Carrier 2: a string returned from an `Error() string` method.** For each top-level function declaration that has
a receiver, a body, the name `Error`, no parameters (nil or empty parameter list) and exactly one result field whose
type is the identifier `string`: walk its body (`ast.Inspect`, nested function literals included) for every
`return` with exactly one result.

- If that result is a call that is itself a carrier 1 constructor (`errors.New`/`fmt.Errorf`), skip it (carrier 1
  already counts it).
- Site: line of the `return`, constructor `Error() string`. Take the marker.
- Static message (same rule as 1.5) absent → the same runtime-built problem rule as 1.5, append to `unanalyzable`.
  This includes `return fmt.Sprintf(...)` and returning a named constant.
- Static → set message, add to `analyzed`, classify (1.8) with authored = the message and operator = the resolver's
  rendering of the result expression at depth 0. No wrap rule here.

A string-returning function or method with any other name (for example a `lensLabel() string` helper) is never a
refusal.

**Carrier 3: a refusal-explanation struct field.** Walk the whole file for every `*ast.KeyValueExpr` (any composite
literal) whose key is an identifier in the field-carrier allowlist.

- Operator text = the **static field text** of the value: a string literal or identifier renders through the
  resolver at depth 0 (an identifier resolves as a package constant/variable, 1.7); a parenthesized value recurses;
  a `+` concatenation renders both sides and concatenates them (a side that renders nothing contributes nothing);
  everything else, calls included, renders nothing.
- If the operator text is empty, the field is not a site at all (not counted).
- Message = the static message of the value if it has one (1.5 rule), else the operator text.
- Site: line of the key-value expression, constructor `<Key>: string` (for example `Reason: string`). Add its
  baseline key to `fieldCarried`. Never to `analyzed`, never to `violations`.
- Take the marker. If **any** marker was taken (valid, malformed or with an unknown shape alike, and without any
  problem being raised) or the operator text matches the named-continuation regex → `fieldSatisfied++`. Otherwise
  append to `fieldViolations`.

Order inside one file: carrier 1 walk, then carrier 2, then carrier 3, then the orphan check.

### 1.7 Text resolver (package-wide)

Built from every parsed file of the package:

- **Constants table**: every top-level `const` **or** `var` value spec with exactly one name and exactly one value,
  name → value expression.
- **Functions table**: every top-level function **without receiver**, with a body, with exactly one result field
  whose type is the identifier `string`, name → declaration.

`text(expr, depth, visiting)` renders the compile-time-visible text of an expression; runtime holes render as empty:

- nil expression or `depth > 6` → empty.
- String literal → its unquoted value (non-string literal or unquote failure → empty).
- Parenthesized → the inner text, same depth.
- Binary `+` → left text + right text, same depth, no separator (so `"run " + cmdConst` can spell a command across
  the seam). Any other operator → empty.
- Identifier → if in the constants table and not currently being visited: mark visiting, render its value at
  `depth+1`, unmark. Otherwise empty.
- Call → (a) callee is a plain identifier in the functions table and not being visited: mark visiting, render the
  function at `depth+1`, unmark. (b) callee is a selector whose receiver identifier is spelled `fmt` or `strings`
  (any function in those two packages): render each argument at `depth+1`, drop empties, join with `\n`. (c)
  anything else (method calls, other packages, unknown functions) → empty.
- Anything else → empty.

Rendering a function: walk its body (`ast.Inspect`, closures included) for every `return` with exactly one result;
render each at the depth given; drop empties; join with `\n`.

Constants and functions share one `visiting` set keyed by name (cycle guard). The `\n` joins guarantee that no
`lsh <verb>` is spelled by accident across two unrelated values.

### 1.8 Classification of a carrier 1/2 site with a static message

`namedAtSite` = named-continuation regex matches the authored text. `namedToOperator` = `namedAtSite` or the regex
matches the operator text. First matching rule wins:

1. A malformed marker → add its malformed text to problems.
2. A marker whose shape is not in the closed set → problem `<file>:<line> declares by-design shape "<shape>", which is
   not in the closed vocabulary (operator-knowledge, world-action, human-authority); an unrecognized shape is a
   corpus error, never a pass` (format `%s:%d declares by-design shape %q, which is not in the closed vocabulary
   (operator-knowledge, world-action, human-authority); an unrecognized shape is a corpus error, never a pass`).
3. A marker and `namedAtSite` → problem with this format (file, line, shape):

   ```
   %s:%d is contradictory: the message names a `lsh` continuation AND the site declares by-design %q; a refusal either has a runnable exit or it does not -- the two claims are mutually exclusive
   ```

   Judged on the **authored** text only: a marker plus a command that only a helper or constant composes in is
   **not** contradictory.
4. A (valid) marker → `satisfiedAnnotated++`.
5. `namedToOperator` → `satisfiedNamed++`.
6. Otherwise → append to `violations`.

### 1.9 Production scope

Two package directories, each analyzed as its own package:

| Directory (from `internal/cli`) | Label prefix |
|---|---|
| `.` | `internal/cli` |
| `../reviewtransaction` | `internal/reviewtransaction` |

Files: every directory entry that is not a directory, ends in `.go` and does not end in `_test.go`; sorted by name;
labelled `path.Join(prefix, name)`. Build tags are ignored (every such file is parsed, `_unix.go` included). Fatal on
`ReadDir`/`ReadFile` errors (plain `t.Fatal(err)`); on a parse error fatal `parse <prefix>: <err>`. The analyses of
the two packages are merged in that order (problems are then cli's sorted list followed by reviewtransaction's).

Measured today: 1,751 sites = 630 violations + 96 named + 485 annotated + 433 exempt wraps + 107 unanalyzable; 0
problems; field carriers 23 violations, 4 satisfied.

### 1.10 Baseline file `.refusal-ratchet-baseline.txt`

- Location: repository root; opened from the test as `filepath.Join("..", "..", ".refusal-ratchet-baseline.txt")`
  (that path string appears in the missing-baseline message).
- Format: one baseline key per line, `<file label>` TAB `<Go strconv.Quote of the message>`, for example
  `internal/cli/restore.go	"no backups available to restore"`. No comments, no blank lines, no header. Sorted
  byte-wise (`sort.Strings`, C collation by construction). Exactly one `\n` after the last line.
- Today: 602 lines, 234 under `internal/cli/`, 368 under `internal/reviewtransaction/`.
- Reading: take the bytes, strip **all** trailing `\n` characters, split on `\n`. The set of entries is every
  non-empty line. No other trimming (a stray space or `\r` makes the line a different key).
- Writing (update mode): the sorted, de-duplicated keys of the current violations joined with `\n`, plus one `\n`,
  mode `0o644`. With zero keys the file is a single `\n`.

### 1.11 Baseline drift classification

Inputs: the baseline lines (the raw split list, empties included), the `analyzed` set and the current violation map
(key → site). For each line in order: skip it if empty; skip it if it is a current violation key; else it is
**resolved** if its key is in `analyzed` (the site still exists with a static message but now names an exit, is
annotated or is a wrap), otherwise **absent** (matches no analyzed site at all: removed, reworded, or moved into a
shape the analyzer cannot see). Both output lists are sorted byte-wise. Duplicated baseline lines are not
de-duplicated here.

### 1.12 Test: vocabulary matches the bench classifier

Name (keep): `TestRefusalRatchetVocabularyMatchesBenchClassifier`.

`bench` is a separate Go module (`github.com/gentleman-programming/gentle-ai/bench`, package `main`), so it cannot
be imported; its source is parsed.

1. Read `filepath.Join("..", "..", "bench", "classify.go")`; `t.Fatal(err)` on error. Parse with `go/parser` (file
   name `classify.go`, mode 0); `t.Fatal(err)` on error.
2. Walk every node; for each `const` declaration (`*ast.GenDecl` with token `CONST`, anywhere in the file, inside
   functions too), look at each value spec with exactly one name and one value: keep it when the name starts with
   `ByDesign`, the value is a string `*ast.BasicLit` and it unquotes; its unquoted value is a bench shape. Specs with
   several names or values, typed conversions, identifiers or iota are skipped. (Today: `ByDesignOperatorKnowledge
   = "operator-knowledge"`, `ByDesignWorldAction = "world-action"`, `ByDesignHumanAuthority = "human-authority"`;
   `BlockByDesign = "by_design"` is skipped by the prefix rule.)
3. No shape found → `t.Fatal("extracted no ByDesign* string constants from bench/classify.go; the extraction is
   stale")`.
4. Each bench shape not in the ratchet set → `t.Errorf("bench vocabulary has shape %q; the ratchet vocabulary does not
   -- the taxonomy has forked", shape)`.
5. Each ratchet shape not in the bench set → `t.Errorf("ratchet vocabulary has shape %q; bench/classify.go does not --
   the taxonomy has forked", shape)`.

### 1.13 Test: the analyzer classifies synthetic sites (12 subtests)

Original name `TestRefusalRatchetClassifiesSyntheticSites`. Every subtest analyzes `H1 + body` as a one-file package
labelled `synthetic/synthetic.go`, where

`H1` = `package synthetic\n\nimport (\n\t"errors"\n\t"fmt"\n)\n\nfunc use(err error) error { return err }\n\n`

(`\n` and `\t` are newline and tab). Failure messages may print the analysis with `%+v`.

| # | Subtest name | Body | Assertions (failure text) |
|---|---|---|---|
| 1 | `bare refusal is a violation naming its exact site` | `func f() error {` / `return errors.New("stuck with no exit named")` / `}` | no problems (`unexpected problems: %v`); exactly 1 violation (`want 1 violation, got %d`); its message is `stuck with no exit named`, line ≠ 0, file ≠ "" (`violation does not name its site: %+v`) |
| 2 | `naming a lsh continuation satisfies` | `func f(l string) error {` / ``return fmt.Errorf("blocked: run `lsh review reopen-results --lineage %s`", l)`` / `}` | 0 violations and `satisfiedNamed == 1` (`want 1 named satisfaction and no violations, got %+v`) |
| 3 | `valid by-design marker satisfies, above or trailing` | `func f() error {` / `// refusal:by-design operator-knowledge: only the operator knows where the checkout is` / `return errors.New("no checkout path given")` / `}` / `func g() error {` / `return errors.New("edit the conflicted file first") // refusal:by-design world-action: the exit is an edit, not a command` / `}` | no problems; 0 violations and `satisfiedAnnotated == 2` (`want 2 annotated satisfactions and no violations, got %+v`) |
| 4 | `unknown shape is a vocabulary error, never a pass` | `func f() error {` / `// refusal:by-design because-reasons: trust me` / `return errors.New("stuck")` / `}` | exactly 1 problem containing `because-reasons` and `operator-knowledge` (`want one vocabulary error naming the bogus shape and the closed vocabulary, got %+v`); `satisfiedAnnotated == 0` (fatal `a bogus shape must never satisfy the ratchet`) |
| 5 | `marker plus named continuation is contradictory` | `func f() error {` / `// refusal:by-design human-authority: a maintainer must decide` / `return errors.New("blocked: run lsh review status --next-transition")` / `}` | exactly 1 problem containing `contradictory` (`want one contradictory-claims error, got %+v`) |
| 6 | `malformed marker attempt is an error, never silence` | `func f() error {` / `// refusal:by-design somebody said this is fine` / `return errors.New("stuck")` / `}` | exactly 1 problem containing `malformed` (`want one malformed-marker error, got %+v`) |
| 7 | `orphaned marker attempt is an error` | `// refusal:by-design world-action: attached to nothing` / (blank line) / `func f() error {` / `return nil` / `}` | exactly 1 problem containing `no refusal-origin site` (`want one orphaned-marker error, got %+v`) |
| 8 | `wrap sites are exempt propagation, not origins` | `func f(p string, err error) error {` / `return fmt.Errorf("open %s: %w", p, err)` / `}` | 0 violations and `exemptWraps == 1` (`want 1 exempt wrap and no violations, got %+v`) |
| 9 | `marker on a wrap site is an error: it exempts nothing` | `func f(err error) error {` / `// refusal:by-design world-action: this site is plumbing` / `return fmt.Errorf("load: %w", err)` / `}` | exactly 1 problem containing `propagation` (`want one marker-on-propagation error, got %+v`) |
| 10 | `dynamic message is counted unanalyzable, not judged` | `func f(msg string) error {` / `return errors.New(msg)` / `}` | 0 violations and exactly 1 unanalyzable (`want 1 unanalyzable site and no violations, got %+v`) |
| 11 | `concatenated literals are analyzed as one message` | `func f() error {` / `return errors.New("blocked: run " + "lsh review status")` / `}` | `satisfiedNamed == 1` and 0 violations (`want the concatenated name to satisfy, got %+v`) |
| 12 | `sentinel var declarations are origins too` | `var errStuck = errors.New("sentinel with no exit named")` (no function) | exactly 1 violation (`want the sentinel to be a violation, got %+v`) |

Each `/` is a newline; statements inside a function are indented with one tab; every body ends with a
newline. In row 7 the marker is followed by one empty line, so the function starts two lines below it.

### 1.14 Test: refusals returned as strings from `Error()` (5 subtests)

Original name `TestRefusalRatchetAnalyzesRefusalsReturnedAsStrings`. Header

`H2` = `package synthetic\n\nimport "fmt"\n\nvar _ = fmt.Sprintf\n\ntype fetchRequired struct{ remote string }\n\n`

| Subtest | Body | Assertions |
|---|---|---|
| `a returned refusal with no exit is a violation naming its site` | `func (err *fetchRequired) Error() string {` / `return "advertised base commit is not available locally; fetch before validation"` / `}` | no problems (`unexpected problems: %v`); exactly 1 violation (`want the returned refusal to be a violation, got %+v`); message equals that sentence (`violation message = %q`); constructor is `Error() string` and line ≠ 0 (`violation does not name the shape that produced it: %+v`) |
| `a returned refusal that names its continuation satisfies` | same method returning ``"blocked: run `lsh review status` first"`` | 0 violations, `satisfiedNamed == 1` (`want 1 named satisfaction and no violations, got %+v`) |
| `a returned refusal accepts the by-design marker` | same method; line above the return: `// refusal:by-design world-action: the exit is a fetch, not a command this product owns`; returns `"advertised base commit is not available locally"` | no problems; 0 violations, `satisfiedAnnotated == 1` (`want 1 annotated satisfaction and no violations, got %+v`) |
| `a runtime-built returned message is unanalyzable, not judged` | same method returning `fmt.Sprintf("fetch %s first", err.remote)` | 0 violations, exactly 1 unanalyzable (`want 1 unanalyzable site and no violations, got %+v`) |
| `an ordinary string-returning helper is not a refusal` | `func lensLabel() string {` / `return "Review CAPTURE-RESULT"` / `}` | 0 violations and 0 unanalyzable (`a plain label must not be classified as a refusal, got %+v`) |

### 1.15 Test: guidance composed from helpers (4 subtests)

Original name `TestRefusalRatchetAnalyzesGuidanceComposedFromHelpers`. Header

`H3` = `package synthetic\n\nimport (\n\t"errors"\n\t"fmt"\n)\n\nvar _ = errors.New\n\n` +
`func exitGuidance() string {\n\treturn "; exit receipt-driven review with ` + "`lsh review mode disable --scope clone`" + `"\n}\n\n`

| Subtest | Body | Assertions |
|---|---|---|
| `guidance behind a helper still names the continuation` | `func f() error {` / `return fmt.Errorf("the active runtime is not eligible for immutable receipt review%s", exitGuidance())` / `}` | no problems; 0 violations, `satisfiedNamed == 1` (`want the helper-supplied command to satisfy, got %+v`) |
| `a named string constant is composed in too` | ``const freshReview = "start a new one with `lsh review start`"`` / (blank) / `func f() error {` / `return fmt.Errorf("review scope changed: %s", freshReview)` / `}` | 0 violations, `satisfiedNamed == 1` (`want the constant-supplied command to satisfy, got %+v`) |
| `a by-design marker plus helper-supplied guidance is not contradictory` | `func f() error {` / `// refusal:by-design world-action: runtimes outside the fixed policy cannot receive immutable review authority` / `return fmt.Errorf("the active runtime is not eligible for immutable receipt review%s", exitGuidance())` / `}` | no problems (`a shared exit appended by a helper is not the site's own claim: %v`); 0 violations, `satisfiedAnnotated == 1` (`want 1 annotated satisfaction and no violations, got %+v`) |
| `a by-design marker plus a command the author wrote is still contradictory` | `func f() error {` / `// refusal:by-design human-authority: a maintainer must decide` / `return errors.New("blocked: run lsh review status --next-transition")` / `}` | exactly 1 problem containing `contradictory` (`want one contradictory-claims error, got %+v`) |

### 1.16 Test: field-carried refusals (4 subtests)

Original name `TestRefusalRatchetReportsFieldCarriedRefusals`. Header

`H4` = `package synthetic\n\ntype bridge struct {\n\tRelevant bool\n\tReason   string\n\tLabel    string\n}\n\n`

| Subtest | Body | Assertions |
|---|---|---|
| `a reason field with no exit is collected` | `func f() bridge {` / `return bridge{Relevant: true, Reason: "no eligible path-bound compact authority found"}` / `}` | exactly 1 field violation (`want the reason field collected, got %+v`), whose message is that sentence (`field site does not carry its sentence: %+v`) |
| `a reason field that names its exit is satisfied, constant included` | ``const freshReview = "run `lsh review start`"`` / (blank) / `func f() bridge {` / `return bridge{Reason: "scope changed; " + freshReview}` / `}` | 0 field violations, `fieldSatisfied == 1` (`want 1 satisfied field and no violations, got %+v`) |
| `fields outside the closed carrier set are never refusals` | `func f() bridge {` / `return bridge{Label: "Review CAPTURE-RESULT"}` / `}` | 0 field violations and `fieldSatisfied == 0` (`a label field must not be classified as a refusal, got %+v`) |
| `a reason field is never mistaken for an enforced baseline site` | `func f() bridge {` / `return bridge{Reason: "no eligible path-bound compact authority found"}` / `}` | 0 violations **and** the `analyzed` set is empty (`field carriers must stay out of the enforced set, got %+v`) |

### 1.17 Test: stale baseline entries are classified (no subtests)

Original name `TestRefusalRatchetReportsStaleBaselineEntries`. Pure function test of 1.11.

Data (TAB between file and quoted message):

- `fixed` = `internal/reviewtransaction/gate.go` TAB `"a refusal that now names its exit"`
- `gone` = `internal/reviewtransaction/gate.go` TAB `"advertised base commit is not available locally; fetch before validation"`
- `live` = `internal/reviewtransaction/gate.go` TAB `"a refusal still frozen"`
- analyzed = {fixed, live}; current violations = {live → site with file `internal/reviewtransaction/gate.go`,
  message `a refusal still frozen`}.
- baseline list = `[fixed, gone, live, ""]` (the empty entry must be skipped).

Assertions: absent is exactly `[gone]` (`an entry matching no analyzed site must be reported as absent, got %+v`);
resolved is exactly `[fixed]` (`an entry whose site is analyzed and fixed must be reported as resolved, got %+v`);
`len(absent) + len(resolved) == 2` (`a still-violating entry must not drift at all: %+v`).

### 1.18 Test: the production ratchet

Name (keep): `TestEveryProductionRefusalNamesResolutionOrDeclaresByDesign`. Steps, in this order:

1. Analyze the production scope (1.9).
2. `total` = violations + satisfiedNamed + satisfiedAnnotated + exemptWraps + unanalyzable (field carriers not
   counted). If `total < 1000`: `t.Fatalf("enumerated only %d error-constructor sites; the survey found ~2,500, so the
   walk is broken", total)`.
3. Log `sites: %d total = %d violations + %d named + %d annotated + %d exempt wraps + %d unanalyzable`; then for each
   unanalyzable site log `unanalyzable (runtime-built message, out of scope by construction): %s:%d %s` (file, line,
   constructor).
4. **Defer** the field-carried report (1.19). It runs on every exit path below, update mode included.
5. Each problem → `t.Error(problem)`. If the test has failed so far, return (before any baseline work).
6. Current map: violation baseline key → site (later sites with the same key overwrite earlier ones, so a key is
   reported once with the line of its last site in walk order).
7. **Update mode**: if `os.Getenv("LSH_REFUSAL_RATCHET_UPDATE") == "1"` (exactly `1`), write the baseline (1.10),
   `t.Fatal(err)` on write error, log `baseline updated: %d entries`, return. No comparison happens in update mode.
8. Read the baseline. Missing or unreadable → `t.Fatalf("missing baseline %s -- run:
   LSH_REFUSAL_RATCHET_UPDATE=1 go test ./internal/cli -run
   TestEveryProductionRefusalNamesResolutionOrDeclaresByDesign -count=1 (%v)", baselinePath, err)` (one line; the
   path is `../../.refusal-ratchet-baseline.txt`).
9. **New literals**: every current violation key that is not in the baseline set, sorted, each →

   ```
   t.Errorf("NEW refusal with no named resolution: %s:%d %s(%q)\n"+
            "  Either name the runnable continuation in the message (`lsh ...`),\n"+
            "  or, if no command can honestly exist here, annotate the site:\n"+
            "    // refusal:by-design <operator-knowledge|world-action|human-authority>: <why>",
            file, line, constructor, message)
   ```

   (Message text given here as data, exactly; for example `internal/cli/x.go:12 errors.New("stuck")`.) So a "new
   literal" is any carrier 1/2 violation whose (file, quoted message) key is absent from the baseline: a new
   refusal, an edited message of a frozen refusal, or a frozen refusal moved to another file.
10. **Drift** (1.11) over the raw baseline lines. Each **absent** key fails:

    ```
    STALE baseline entry matches no analyzed refusal site: <key><moved>
      A frozen entry that matches nothing has exactly two causes and they are opposites.
      If the refusal was removed, reworded, or now names its exit, shrink the baseline:
        LSH_REFUSAL_RATCHET_UPDATE=1 go test ./internal/cli -run TestEveryProductionRefusalNamesResolutionOrDeclaresByDesign -count=1
      If instead it moved into a shape this analyzer cannot see -- a runtime-built
      message, a stream write, a carrier outside the covered set -- then it left
      coverage without anyone deciding to stop governing it (#3471). Put it back in an
      analyzable shape rather than deleting the entry.
    ```

    (lines separated by `\n`, indentation as shown: two spaces, four spaces for the command). `<moved>` is empty,
    unless the key is in `fieldCarried`, in which case it is `\n  This exact sentence is now carried by a
    refusal-explanation STRUCT FIELD in the\n  same file. It did not get fixed; it changed carrier.`
11. Each **resolved** key is only logged: `baselined refusal now names a resolution or is annotated: %s`. If at least
    one was resolved, also log `      Tighten the baseline with: LSH_REFUSAL_RATCHET_UPDATE=1 go test ./internal/cli
    -run TestEveryProductionRefusalNamesResolutionOrDeclaresByDesign -count=1` (six leading spaces, one line).
    Resolved entries never fail.

Today one entry is resolved and logged (`internal/cli/review_status_contract.go` TAB `"negotiated status validation
request is invalid"`); the test passes.

### 1.19 Field-carried report (deferred by 1.18)

Sort field violations by file, then line. Log `field-carried refusals (#2416): %d name no exit, %d satisfied; ceiling
%d` (violations, satisfied, 70); then each violation `field-carried refusal names no exit: %s:%d %s = %q` (file,
line, constructor, message). If the violation count is **greater than** 70:

```
t.Errorf("field-carried refusals with no named exit grew from %d to %d.\n"+
         "  Every offender is listed above. Name the runnable continuation in the new one\n"+
         "  (`lsh ...`), or annotate it:\n"+
         "    // refusal:by-design <operator-knowledge|world-action|human-authority>: <why>\n"+
         "  Raising refusalRatchetFieldCarriedCeiling is not one of the exits.",
         70, count)
```

(The message names the constant `refusalRatchetFieldCarriedCeiling`; keep that constant name or keep the message
text verbatim. Equal to 70 passes.)

### 1.20 Local helpers (names free)

All of 1.1 to 1.11 and 1.19 are local behavior: vocabulary, site/analysis types, baseline key, analyzer, resolver,
drift classifier, production walker, synthetic-analysis helper. Nothing from other files.

---

## File 3: `review_integration_doc_guard_test.go`

Replaces `review_integration_contract_guard`. Theme: `docs/review-integration.md` and the testing guide promise only
names, commands and payload paths that production code really backs; dual-mode commands are classified from source.

### 3.1 Helpers (keep the three marked names)

1. **`readReviewIntegrationDoc(t) string`** (keep): reads `../../docs/review-integration.md`, `t.Fatal(err)` on
   error, returns the text.
2. **Production sources** `(t) []string`: for directories `.` and `../reviewtransaction`, every non-directory entry
   ending in `.go` and not in `_test.go`; read `dir + "/" + name` (`t.Fatal(err)` on error); return the texts.
3. **`reviewCommandDispatchVerbs(t) map[string]bool`** (keep): reads `review_facade.go` (`t.Fatal(err)`), returns
   `reviewCommandDispatchVerbsFromSource(t, source)`.
4. **`reviewCommandDispatchVerbsFromSource(t, source []byte) map[string]bool`** (keep): runs the owners extraction
   (5); `t.Fatal(err)` on error; returns the set of verbs.
5. **Owners extraction** `(source []byte) (map[string]string, error)`, verb → owning function:
   - Parse with `go/parser` (file name `review_facade.go`, mode 0); return a parse error as-is.
   - For each top-level function declaration with a body named `runReviewCommandContext` or `runReviewCommand`:
     a second declaration of the same name → error `review facade declares %s more than once`.
   - Find its dispatch switch: among the function body's **top-level** statements only, the `switch` statements
     whose tag is exactly `args[0]` (index expression, base identifier `args`, index an integer literal spelled `0`).
     More than one → `%s has more than one top-level review command dispatch switch`; none → ``%s has no
     top-level `switch args[0]` dispatch``.
   - For each clause of that switch: a non-case clause → `%s dispatch switch contains %T instead of a case clause`.
     For each expression of the case list (a `default` clause has none): must be a string literal, else `%s dispatch
     case expression = %T, want string literal`; unquote (failure → `unquote %s dispatch case: %w`); a verb already
     owned, even by the same function → `review command %q dispatched by both %s and %s` (existing owner first,
     then this function); else record
     verb → function name. Nested switches inside case bodies are never read.
   - Afterwards, for `runReviewCommandContext` then `runReviewCommand`, a missing one → `review_facade.go has no %s
     function`.
6. **Negotiation call sites** `(t) []string`: for every non-directory `.go`, non-`_test.go` entry of `.` (read by
   name, `t.Fatal(err)`), scan lines with `currentFunc = ""`:
   - a line matching `^func (\(\w+ \*?\w+\) )?(\w+)\(` sets `currentFunc` to group 2 and the line is not checked
     further;
   - else a line matching `negotiated,\s*err\s*:?=\s*reviewIntegrationNegotiation\(` while `currentFunc != ""`
     appends `currentFunc` and resets it to `""` (so one site per function; a second call in the same function is
     not counted).
   Return the list sorted. Today: `[runReviewFacadeStart, runReviewFacadeValidateNonDeciding]` (both in
   `review_facade.go`).
7. **Mode-completeness classification** (data): `runReviewFacadeStart` → `hinted`;
   `runReviewFacadeValidateNonDeciding` → `vacuous`. Vocabulary: `vacuous` (unnegotiated and negotiated results are
   the same value), `explicit-refusal` (negotiated-only data is opt-in and refused without `--contract`), `hinted`
   (the unnegotiated result carries an additive hint naming the negotiated rerun).
8. **Struct field type** `(t, source, structName, jsonName string) (string, bool)`: find the first match of
   `(?m)^type <QuoteMeta(structName)> struct \{$`; none → `t.Fatalf("struct %s not found in
   review_next_transition.go", structName)`. Split the text after the match on `\n`; stop at the first line starting
   with `}`; for each line match ``^\s*\w+\s+([\[\]\*\w.]+)\s+`json:"([a-z0-9_]+)`` (Go type, JSON name); on the
   first line whose JSON name equals `jsonName`, return the type with every leading `*`, `[`, `]` stripped, and
   true. Not found → `"", false`. (Embedded fields and multi-name fields are not matched.)
9. **Function body** `(t, source, name string) string`: first match of `(?m)^func (\(\w+ \*?\w+\) )?<QuoteMeta(name)>\(`
   (none → `t.Fatalf("function %s not found", name)`); from the match start, find the first `{` (none →
   `t.Fatalf("function %s has no body", name)`); count `{`/`}` byte by byte (strings and comments are not special)
   and return the text from `func` through the brace that brings the depth back to 0; never closes →
   `t.Fatalf("function %s body never closes", name)`.

### 3.2 Test: Guard A, every documented schema identity is implemented

Original `TestEveryDocumentedSchemaIdentityIsImplemented`.

- Extract from the doc, regex ``\x60(lsh\.[a-z0-9.\-]+/v[0-9]+(?:\.[0-9]+)?)\x60`` (`\x60` = backtick; the id must
  be the whole backtick span), all matches, de-duplicated. None → `t.Fatal("found no lsh.*/vN schema identifiers in
  docs/review-integration.md; the extraction regexp is stale")`. Today: `lsh.review-acknowledged/v1`,
  `lsh.review-assessment/v1`, `lsh.review-integration.consent/v3`, `lsh.review-integration/v2`, `lsh.review-run/v1`.
- Each id must occur as a substring of at least one production source (3.1 helper 2), else
  `t.Errorf("docs/review-integration.md documents schema identity %q, but no production Go source under
  internal/cli or internal/reviewtransaction emits that literal", id)`.

### 3.3 Test: Guard B, every documented review command is real

Original `TestEveryDocumentedReviewCommandIsReal`.

- Extract from the doc every match of `lsh review ([a-z][a-z-]*)` (anywhere, fenced or inline, no backticks
  required), de-duplicated. None → ``t.Fatal("found no `lsh review <verb>` commands in docs/review-integration.md;
  the extraction regexp is stale")``. Today 16 verbs: abandon, assess, capabilities, capture-refuter,
  capture-unachievable, capture-validation, consent, inspect-candidate, invalidate, mode, recover, run, start, status,
  stop-hook, validate.
- `dispatched := reviewDispatchableReviewVerbs(t)` (K3 helper: facade switches plus app pre-dispatch). Each
  documented verb not in it → ``t.Errorf("docs/review-integration.md requires `lsh review %s`, but no dispatch reaches
  it from the facade switches or the app pre-dispatch", verb)``.

### 3.4 Test: Guard D, every testing-guide next_transition field is emitted

Original `TestEveryTestingGuideTransitionFieldIsEmitted`.

- Read `../../docs/testing/organic-review-testing-guide.md` (`t.Fatal(err)`). Extract every match of
  ``\x60(next_transition(?:\.[a-z_]+)+)\x60`` (not de-duplicated). None → `t.Fatal("found no backtick-quoted
  next_transition field paths in the testing guide; the extraction regexp is stale")`. Today: `next_transition.kind`.
- Read `review_next_transition.go` (`t.Fatal(err)`). For each path: split on `.`; start at struct
  `ReviewNextTransition`; for each segment after the first, look up the JSON field (3.1 helper 8); found → continue
  with the returned type name; not found → `t.Errorf("the testing guide points a tester at %q, but %s carries no %q
  JSON field", path, structName, segment)` and stop walking this path.

### 3.5 Test: dispatch extraction reads multiline grouped cases

Original `TestReviewCommandDispatchVerbsReadsMultilineGroupedCases`. Source (data, tabs as indentation):

```
package cli

func runReviewCommandContext(args []string) {
	switch args[0] {
	case "context-first",
		"context-second":
		switch ignored {
		case "nested":
		}
	}
}

func runReviewCommand(args []string) {
	switch args[0] {
	case "command-first",
		"command-second":
	}
}

func unrelated(args []string) {
	switch args[0] {
	case "unrelated":
	}
}
```

`verbs := reviewCommandDispatchVerbsFromSource(t, source)`. Each of `context-first`, `context-second`,
`command-first`, `command-second` present, else `t.Errorf("multiline grouped dispatch omitted %q: %v", verb, verbs)`.
Then the set has exactly 4 entries and contains neither `nested` nor `unrelated`, else `t.Fatalf("multiline dispatch
extraction escaped its two facade switches: %v", verbs)`.

### 3.6 Test: dispatch extraction rejects a verb owned by both switches

Original `TestReviewCommandDispatchVerbsRejectsDuplicateFacadeVerb`. Source: `package cli`, then
`runReviewCommandContext(args []string)` and `runReviewCommand(args []string)`, each with `switch args[0] { case
"duplicate": }`. The owners extraction must return an error whose text contains `review command "duplicate"
dispatched by both runReviewCommandContext and runReviewCommand`, else `t.Fatalf("duplicate dispatch error = %v",
err)`.

### 3.7 Test: Guard C enumeration, dual-mode commands are classified

Original `TestReviewIntegrationDualModeCommandsAreClassified`.

- Sites (3.1 helper 6). Empty → `t.Fatal("found no reviewIntegrationNegotiation(...) call sites under internal/cli;
  the extraction is stale")`.
- Each site without a classification → `t.Errorf("%s calls reviewIntegrationNegotiation but has no
  mode-completeness classification; classify it in reviewIntegrationModeCompletenessClassification", site)`. (The
  message names the original map; keep the text verbatim.)
- Each classified name that is not a site → `t.Errorf("reviewIntegrationModeCompletenessClassification names %s,
  but it no longer calls reviewIntegrationNegotiation", name)`.

### 3.8 Test: Guard C evidence, "vacuous" is proven by source

Original `TestReviewIntegrationVacuousModeClassificationIsProvenBySource`.

- Operation → function table (data): `ReviewIntegrationOperationValidate` → `runReviewFacadeValidateNonDeciding`.
- Read `review_facade.go` only (`t.Fatal(err)`). Every match of
  ``encodeReviewIntegrationOperation\(stdout, (?:negotiated|true), (ReviewIntegrationOperation\w+), (\w+), (\w+)(?:, (?:\*?\w+|""))?\)``
  gives (operation, legacy, public); `same = legacy == public`. Record the operation as seen. If the operation was
  already recorded with a different `same` → `t.Fatalf("%s has inconsistent encodeReviewIntegrationOperation call
  sites: one passes identical legacy/public arguments and another does not", operation)`. Today: one match,
  `(ReviewIntegrationOperationValidate, result, result)`.
- No match at all → `t.Fatal("found no encodeReviewIntegrationOperation(...) call sites; the extraction regexp is
  stale")`.
- For each table row: operation not seen → `t.Fatalf("expected %s to be emitted via
  encodeReviewIntegrationOperation, but no call site was found", operation)`. Then by the function's classification:
  `vacuous` but not same → `t.Errorf("%s is classified %q, but its encodeReviewIntegrationOperation call passes
  different legacy/public arguments; the negotiated form now carries data the unnegotiated form lacks, so the
  classification is stale", fn, classification)`; `explicit-refusal` or `hinted` but same → `t.Errorf("%s is
  classified %q, but its encodeReviewIntegrationOperation call passes the identical legacy/public argument; there is
  no longer a data gap to refuse or hint about, so the classification is stale", fn, classification)`; any other
  value: no check.

### 3.9 Test: Guard C evidence, non-vacuous classifications are evidenced (1 subtest)

Original `TestReviewIntegrationNonVacuousModeClassificationsAreEvidenced`. Table, one row, subtest named by `fn`:

| fn | file | evidence |
|---|---|---|
| `runReviewFacadeStart` | `review_facade.go` | `runReviewFacadeCompactAtomicStart(ctx, root, request)` |

Per row:

1. If the function is classified `vacuous` → `t.Fatalf("test case %s is stale: it is now classified vacuous, drop it
   from this table", fn)`.
2. Read the file (`t.Fatal(err)`); body = function body (3.1 helper 9). Body lacks the evidence →
   `t.Errorf("%s no longer references %q; its mode-completeness classification is unproven", fn, evidence)`.
3. Only when `fn == "runReviewFacadeStart"`: read `review_facade_new_lineage.go` (`t.Fatal(err)`); atomic body = body
   of `runReviewFacadeCompactAtomicStart`. It must contain `store.CreateOrReplayAtomicStart(ctx, request)`, else
   `t.Error("compact atomic START boundary no longer calls CreateOrReplayAtomicStart")`. Neither body may contain
   `reviewtransaction.AuthoritativeStore(` nor `reviewtransaction.NewLineageAuthorityStore(`; each hit →
   `t.Errorf("shipped START can reach retired authority creator %q", creator)`.

---

## File 4: `review_stop_reason_table_test.go`

Replaces `review_next_transition_docs`. Theme: every stop reason code the transition source can emit has exactly one
continuation row in the docs table and in the shipped ledger contract, and every command those documents print is
complete enough to run.

### 4.1 Helpers and data (keep the four marked names)

1. **`reviewStopTransitionCallRegexp`** (keep, `*regexp.Regexp`): `reviewStopTransition\("([a-z_]+)"\)`. Only
   literal codes match; a call with a variable is invisible by design.
2. **Heading** (data): `### Continue after a stop reason code`.
3. **`reviewLedgerContractAsset`** (keep, untyped string const): `skills/_shared/review-ledger-contract.md` (read via
   `assets.MustRead`; it is `internal/assets/skills/_shared/review-ledger-contract.md` on disk).
4. **`reviewStopReasonDocsSection(t, docs string) string`** (keep): find the first index of the heading; absent →
   `t.Fatalf("document is missing the %q heading", heading)`. Take the text right after the heading text; cut it at
   the first match of `(?m)^#{1,6} ` (a heading line of any depth 1 to 6); return what precedes the cut (or all of it
   if no later heading).
5. **`reviewStopReasonDocsContinuations(t, section string) map[string]string`** (keep): every match of the row regex
   ``(?m)^\| ((?:\x60[a-z_]+\x60(?:, )?)+) \| (.+) \|$`` (first cell: one or more backticked codes separated by `, `;
   second cell: greedy up to the last ` |` of the line). For each row, the codes are the matches of
   ``\x60([a-z_]+)\x60`` in cell 1; none → `t.Fatalf("stop-reason table entry names no code: %q", row)`. Each code
   maps to cell 2 (the continuation); a code seen twice (in any rows) → `t.Fatalf("stop-reason table names code %q
   more than once", code)`.
6. Source codes (shared by the first two tests): read `review_next_transition.go` (`t.Fatal(err)`); all matches of
   helper 1; none → `t.Fatal("found no reviewStopTransition(\"...\") call sites in review_next_transition.go; the
   extraction regexp is stale")`; the set of group 1. Today 19 codes: acknowledged_boundary_reaches_head,
   acknowledged_predecessor_passive_delta, captured_artifacts_unverifiable, captured_result_selection_unavailable,
   corrected_candidate_unavailable, correction_context_budget_exceeded, correction_request_unavailable,
   corrupted_or_unverifiable_authority, empty_base_diff_bootstrap_required, lens_context_budget_exceeded,
   managed_assets_outdated, manual_intervention_required, missing_authority_binding, native_stop_required,
   recovery_scope_unchanged, review_disabled, staged_workspace_overlay_recovery_unavailable,
   target_already_acknowledged, unachievable_lens_slot.
7. Complete documents `(t) map[string]string`: label `shipped asset (skills/_shared/review-ledger-contract.md)` →
   the asset text; label `docs/review-integration.md` → `../../docs/review-integration.md` (`t.Fatal(err)`).
8. The original also declares a lookup "continuation for one code, fatal `no table entry found for reason code %q`"
   that **nothing calls**. Drop it.

### 4.2 Test: every stop code has a docs continuation

Name (keep): `TestEveryReviewStopReasonCodeHasADocsContinuation`. Source codes (4.1.6). Read
`../../docs/review-integration.md` (`t.Fatal(err)`); section; continuations. Empty → `t.Fatal("found no codes in the
\"Continue after a stop reason code\" table in docs/review-integration.md; the table heading or row shape moved")`.
Each source code missing from the table → `t.Errorf("reason code %q is emitted by review_next_transition.go but has
no entry in the docs/review-integration.md stop-reason-code table", code)`. Each table code not emitted →
`t.Errorf("docs/review-integration.md documents reason code %q, which review_next_transition.go no longer emits",
code)`.

### 4.3 Test: every stop code has a shipped continuation

Original `TestEveryReviewStopReasonCodeHasAShippedContinuation`.

1. Source codes; contract = `assets.MustRead(reviewLedgerContractAsset)`; section; continuations. Empty →
   `t.Fatalf("found no codes in the %q table in the shipped %s asset; the contract never embeds the stop-reason
   continuation table an orchestrator can read", heading, asset)`.
2. Missing code → `t.Errorf("reason code %q is emitted by review_next_transition.go but has no entry in the shipped %s
   stop-reason table", code, asset)`; extra code → `t.Errorf("shipped %s documents reason code %q, which
   review_next_transition.go no longer emits", asset, code)`.
3. Alias definitions must appear verbatim in the **section**:
   - `D`: ``\x60D\x60 means \x60lsh review mode disable --scope clone --cwd <B>\x60``
   - `S`: ``\x60S\x60 means re-query the exact captured target-root STATUS command with lineage and target.``
   A missing one → `t.Fatalf("shipped %s does not define grouped %s as its exact continuation", asset, alias)`
   (alias `D` or `S`; either may be checked first).
4. Each continuation passes if it contains ``\x60D\x60`` or ``\x60S\x60``, or matches
   ``\x60lsh [a-z][a-z-]*|\x60--[a-z][a-z-]*`` (a backticked `lsh` command or backticked flag). Otherwise
   ``t.Errorf("shipped %s entry for %q names no runnable `lsh` command, no `--flag` to pass on the same invocation,
   and no D/S continuation alias, so this stop reads as a dead end", asset, code)``.
5. The `review_disabled` continuation (empty if absent) must contain ``\x60lsh review mode enable --scope
   global\x60``, else ``t.Errorf("shipped %s entry for review_disabled does not name the command that enables (`lsh
   review mode enable --scope global`): %q", asset, continuation)``.

### 4.4 Test: the section stops at the next heading of any level

Original `TestReviewStopReasonDocsSectionStopsAtTheNextHeadingOfAnyLevel`. Document (data):

```
### Continue after a stop reason code

section body

| `real_code` | continuation |

#### A deeper heading no exact "## " or "### " substring check ever matches

| `leaked_code` | this row must never be captured |

## A later top-level heading

| `also_leaked_code` | this row must never be captured either |
```

(ends with a newline). The section must contain `real_code` (`t.Fatalf("section lost its own real row: %q",
section)`) and must contain neither `leaked_code` nor `also_leaked_code` (`t.Fatalf("section swallowed content past
the next heading (%q leaked): %q", leaked, section)`).

### 4.5 Test: named `review status --next-transition` invocations are complete

Original `TestNamedReviewStatusNextTransitionIsAlwaysComplete`. For both complete documents, every match of
``\x60lsh review status[^\x60]*--next-transition\x60`` must contain `--contract lsh.review-integration/v2` and match
``--agent [^ \x60]+`` (any bound value, placeholder included), else ``t.Errorf("%s: %s is incomplete -- the real CLI
refuses --next-transition without --contract lsh.review-integration/v2 and a bound --agent (verified by
execution)", label, invocation)``. Today: 1 match in the asset, 3 in the doc.

### 4.6 Test: named `review reopen-results` invocations are complete

Original `TestNamedReviewReopenResultsIsAlwaysComplete`. For both complete documents, every match of
``\x60lsh review reopen-results[^\x60]*\x60``, except the bare span ``\x60lsh review reopen-results\x60`` (skipped),
must contain each of `--cwd`, `--lineage`, `--expected-revision`, `--target`, `--reason`, `--actor`; each missing flag
→ `t.Errorf("%s: %s is missing required %s -- the real CLI refuses reopen-results without it (verified by
execution)", label, invocation, flag)`. Today there are 0 matches (the test passes vacuously; keep it).

### 4.7 Test: named `review mode disable` invocations are clone-scoped

Original `TestNamedReviewModeDisableIsAlwaysCloneScoped`. Asset only. Matches of
``\x60lsh review mode disable[^\x60]*\x60``; none → ``t.Fatal("found no `lsh review mode disable` invocations in the
shipped asset; the extraction is stale")``. Each must contain `--scope clone` and `--cwd <B>`, else
`t.Errorf("shipped asset: %s defaults to global scope if run as printed (verified by execution: omitting --scope
writes ~/.lsh/state.json machine-wide) -- name --scope clone --cwd <B> instead", invocation)`. Today: 1 match.

### 4.8 Test: authority-first procedure rows 02 and 06

Original `TestAuthorityFirstProcedureRowsMatchLineageAndStopBehavior`. Asset text. `start` = index of `<!--
authority-first-terminal-procedure:start -->`, `end` = index of `<!-- authority-first-terminal-procedure:end -->`;
`start < 0` or `end < start` → `t.Fatal("authority-first-terminal-procedure markers moved")`. In the text between
them, split into lines; a line starting with `| 02 |` is row 02, `| 06 |` row 06 (last one wins). Either missing →
`t.Fatalf("rows 02 and 06 not found: %v", rows)` (a map `02`/`06` → line). Row 02 must not contain `One lineage per
target` and must contain `lineage selection`, else `t.Fatalf("row 02 must not claim one lineage per target and must
name the lineage selection: %s", row02)`. Row 06 must not contain `no executable transition.` and must contain
`continuation`, else `t.Fatalf("row 06 must not claim a stop has no continuation: %s", row06)`.

---

## File 5: `review_v2_transition_schema_test.go`

Replaces `review_transition_schema_drift`. Theme: the v2 transition-binding and transition-execution schemas are
local, shared by every schema that embeds a transition, packaged offline, and accept real provider payloads while
rejecting drift.

### 5.1 Data and helpers

Constants (data): binding schema `transition-binding.schema.json`; execution schema
`transition-execution.schema.json`; acknowledgement ref
`transition-execution.schema.json#/$defs/approved_acknowledgement_execution`; execution ref
`transition-execution.schema.json`; last-event execution ref
`transition-execution.schema.json#/$defs/last_event_status_execution`; START status execution ref
`transition-execution.schema.json#/$defs/start_status_execution`.

1. **`reviewV2SchemaDirectory(t) string`** (keep): `filepath.Join("..", "..", "contracts", "review-integration", "v2",
   "schemas")`.
2. **`readReviewV2SchemaDocument(t, root, name string) map[string]any`** (keep): read `filepath.Join(root, name)`
   (`t.Fatal(err)`); `json.Unmarshal` into `map[string]any`, failure → `t.Fatalf("decode %s: %v", name, err)`.
3. **Object** `(t, value any, label string) map[string]any`: type-assert to `map[string]any`, else `t.Fatalf("%s =
   %#v, want object", label, value)`.
4. **Ref** `(t, value any, label string) string`: object (3) then its `$ref` as a string, else `t.Fatalf("%s has no
   string $ref: %#v", label, value)`.
5. **All refs** `(value any) []string`: depth-first walk of maps and arrays; every map with a string `$ref` adds it.
6. **Execution document** `(t, execution *ReviewTransitionExecution) map[string]any`: `json.Marshal` then
   `json.Unmarshal` into a map; `t.Fatal(err)` on either error.
7. **Validate execution** `(t, schema *jsonschema.Schema, execution *ReviewTransitionExecution)`: document (6);
   `schema.Validate(document)` error → `t.Fatalf("transition execution schema rejected provider payload: %v\n%#v",
   err, document)`.

### 5.2 Test: schemas stay local, shared and packaged

Original `TestV2TransitionSchemasStayLocalSharedAndPackaged`. Root = 5.1.1. Load 8 documents (5.1.2):
`transition-binding.schema.json`, `transition-execution.schema.json`, `start.schema.json`, `start-v4.schema.json`,
`status.schema.json`, `status-v4.schema.json`, `status-v5.schema.json`, `last-event-closure.schema.json`.

Assertions, in order (every "ref" lookup uses 5.1.4 with the label given; every object lookup 5.1.3):

1. `$id` of binding = `https://lsh.dev/contracts/review-integration/v2/schemas/transition-binding.schema.json`, of
   execution = `https://lsh.dev/contracts/review-integration/v2/schemas/transition-execution.schema.json`, else
   `t.Fatalf("%s id = %#v, want %q", name, got, want)`.
2. execution `$defs.standard_execution.properties.binding` ref = `transition-binding.schema.json` (labels
   `transition-execution.schema.json $defs`, `standard execution`, `standard execution properties`, `standard
   execution binding`), else `t.Fatalf("standard execution binding ref = %q, want %q", ...)`.
3. `start.schema.json` `properties.acknowledgement` ref = acknowledgement ref (labels `START properties`, `START
   acknowledgement`), else `t.Fatalf("START acknowledgement ref = %q, want %q", ...)`.
4. `start-v4.schema.json` `properties.acknowledgement` ref = acknowledgement ref (labels `START v4 properties`, `START
   v4 acknowledgement`), else `t.Fatalf("START v4 acknowledgement ref = %q, want %q", ...)`.
5. `start-v4.schema.json` `properties.next_transition.properties.execute` ref = START status execution ref (labels
   `START v4 next_transition`, `START v4 next_transition properties`, `START v4 execute`), else `t.Fatalf("START v4
   execute ref = %q, want %q", ...)`.
6. For `status.schema.json`, `status-v4.schema.json`, `status-v5.schema.json`: `$defs.next_transition.properties.execute`
   ref = `transition-execution.schema.json` (labels `<name> $defs`, `<name> next_transition`, `<name> next_transition
   properties`, `<name> execute`), else `t.Fatalf("%s execute ref = %q, want %q", name, got, want)`.
7. `last-event-closure.schema.json` `properties` (label `last-event closure properties`):
   - `status_continuation` ref = last-event execution ref (label `last-event status continuation`), else
     `t.Fatalf("last-event status continuation ref = %q, want %q", ...)`.
   - `operation.enum` (label `last-event closure operation`, read with `schemaStringArray`) deep-equals exactly
     `[review/capture-result, review.capture-correction-plan, review.capture-refuter, review/capture-validation]` in
     that order, else `t.Fatalf("last-event closure operation vocabulary = %v, want the exact production operation
     spellings", operations)`.
   - `acknowledgement` ref = acknowledgement ref (label `last-event acknowledgement`), else `t.Fatalf("last-event
     acknowledgement ref = %q, want %q", ...)`.
   - `reviewer_results` (label `last-event reviewer results`) has `type` = `array` and `minItems` = `float64(0)`, else
     `t.Fatalf("last-event reviewer_results = %#v, want an empty-capable canonical array", reviewerResults)`.
   - its `items` (label `last-event reviewer result items`) has `additionalProperties` = `false` and `required`
     deep-equal `[lens, findings, evidence, result_hash]`, else `t.Fatalf("last-event reviewer result item = %#v, want
     the strict canonical shape", items)`.
   - `items.properties.findings.items.properties.causal_disposition.enum` (labels `last-event reviewer result
     properties`, `last-event reviewer findings`, `last-event reviewer finding items`, `last-event reviewer finding
     properties`, `last-event causal disposition`) deep-equals `[introduced, behavior-activated, worsened,
     pre-existing, base-only, unknown]`, else `t.Fatalf("last-event causal dispositions = %v, want canonical wire
     spellings", dispositions)`.
8. For `start.schema.json`, `start-v4.schema.json`, `status-v5.schema.json`: `$defs` (label `<name> $defs`) has no key
   `acknowledgement_execution`, else `t.Fatalf("%s retains a divergent acknowledgement definition", name)`.
9. For each of the 8 documents and each of its refs (5.1.5):
   - starting with `http://` or `https://` → `t.Fatalf("%s has an external ref %q", name, ref)`;
   - path = the part before the first `#`; empty → next ref;
   - target = `filepath.Clean(filepath.Join(root, filepath.Dir(name), path))` must exist (`os.Stat`), else
     `t.Fatalf("%s local ref %q does not resolve offline: %v", name, ref, err)`;
   - only when path starts with `transition-`: `filepath.Rel(root, target)` must succeed and must be neither `..`
     nor start with `..` + separator, else `t.Fatalf("%s shared transition ref %q escapes the packaged v2 schema
     directory", name, ref)`.
10. `compileWholePublishedReviewSchema(t, "v2", name)` for the binding and the execution schema must be non-nil, else
    `t.Fatalf("compiled %s is nil", name)`.

### 5.3 Test: schemas accept provider payloads and reject drift (4 subtests)

Original `TestV2TransitionSchemasAcceptProviderPayloadsAndRejectDrift`. `executionSchema :=
compileWholePublishedReviewSchema(t, "v2", "transition-execution.schema.json")`; then `reviewEnabledHome(t)` once
(all three repositories below share that HOME).

**Preflight.** `initReviewCLIRepo`; `writeReviewStartCandidate(repo, "docs/preflight.md", "# Candidate\n", 0o644)`;
`RunReview(["status", "--cwd", repo, "--contract", ReviewIntegrationContractV2 (= lsh.review-integration/v2),
"--next-transition"])`, error → `t.Fatalf("preflight STATUS: %v\n%s", err, output)`. Strict-decode into
`ReviewTargetStatusResult`. `NextTransition`, its `Execute` non-nil and `Execute.Operation == "review.start"`, else
`t.Fatalf("preflight transition = %#v, want executable START", next)`. Validate that execution (5.1.7).

**Approved START.** New repo; candidate `docs/approved.md` = `# Approved\n` (0644); `RunReview(boundNegotiatedStartArgs(t,
["start", "--cwd", repo, "--contract", V2, "--lineage", "transition-schema-start"]))`, error → `t.Fatalf("approved
START: %v\n%s", ...)`. Validate the bytes against `compileWholePublishedReviewSchema(t, "v2",
"start-v4.schema.json")` with `validatePublishedReviewSchema`. Strict-decode into `ReviewIntegrationStartResult`:
`Acknowledgement` non-nil, `State == reviewtransaction.StateApproved`, `Action == "closed"`, else
`t.Fatalf("approved START = %#v, want pending acknowledgement", started)`. Validate the acknowledgement (5.1.7).

**Approved STATUS.** `RunReview(["status", "--cwd", repo, "--lineage", started.LineageID, "--contract", V2,
"--next-transition"])`, error → `t.Fatalf("approved STATUS: %v\n%s", ...)`. Validate the bytes against
`compileWholeNativeStatusSchema(t, "status-v9.schema.json")`. Take `decodeJSONObjectCopy` of the bytes, set
`escalation` = `{"cause": "unresolved_severe_findings", "finding_ids": []}`; the status-v9 schema must **reject** it,
else `t.Fatal("status-v9 schema accepted escalation on approved authority")`. Strict-decode into
`ReviewTargetStatusResult`: `NextTransition` and `Execute` non-nil and `ReasonCode ==
"approved_acknowledgement_required"`, else `t.Fatalf("approved STATUS transition = %#v", next)`. START's
acknowledgement must deep-equal STATUS's `Execute`, else `t.Fatalf("START acknowledgement = %#v, STATUS
acknowledgement = %#v", ...)`. Validate STATUS's execute (5.1.7). Then, for `status.schema.json`,
`status-v4.schema.json`, `status-v5.schema.json`: `json.Marshal(status.NextTransition)` (`t.Fatal(err)`) and
`validateAgainstPublishedStatusNextTransitionSchema(t, "v2", name, payload)`.

**Last-event closure.** New repo; candidate `candidate.go` = `package candidate\n\nfunc value() int { return 1 }\n`
(0644); `closureStart := runNegotiatedReviewStart(t, repo, "transition-schema-closure")`. For each lens order `0 ..
len(SelectedLenses)-1`, `captureCleanCLIReviewerResult(t, repo, ReviewFacadeStartResult{LineageID, TargetIdentity:
closureStart.RepositoryContext.TargetIdentity, SelectedLenses}, order, buffer)`, where the buffer is a throwaway one
except for the last order, whose output is kept. Validate the kept bytes against `compileWholePublishedReviewSchema(t,
"v2", "last-event-closure.schema.json")`. Strict-decode into `reviewLastEventClosureResult`: `Acknowledgement`
non-nil and `State == StateApproved`, else `t.Fatalf("last-event closure = %#v, want pending acknowledgement",
closure)`. Validate its acknowledgement (5.1.7). `RunReview(["status", "--cwd", repo, "--lineage", lineage,
"--contract", V2, "--next-transition"])`, error → `t.Fatalf("last-event STATUS: %v\n%s", ...)`; strict-decode;
`NextTransition` non-nil and the closure acknowledgement deep-equals its `Execute`, else `t.Fatalf("last-event
acknowledgement = %#v, STATUS acknowledgement = %#v", closure.Acknowledgement, next)`.

**Drift subtests.** Each starts from a fresh execution document (5.1.6) of the **closure** acknowledgement, applies
one mutation, and the execution schema must reject it, else `t.Fatalf("transition execution schema accepted %s: %#v",
name, document)`:

| Subtest | Mutation |
|---|---|
| `malformed binding` | `binding.target_identity` = `sha256:invalid` |
| `wrong acknowledgement token` | `arguments[4].value` = `invalid` |
| `wrong approved precondition` | `preconditions[0].value` = `reviewing` |
| `unknown acknowledgement field` | top-level `unexpected` = `true` |

### 5.4 Test: last-event status continuation has its own strict execution shape

Original `TestV2LastEventStatusContinuationHasItsOwnStrictExecutionShape`. Schema =
`compileWholePublishedReviewSchema(t, "v2", "last-event-closure.schema.json")`. Revision = `sha256:` + 64 `a`.

`continuation := reviewCorrectionStatusContinuation("/frozen/repository", CompactState{LineageID:
"last-event-status", InitialSnapshot: Snapshot{Kind: reviewtransaction.TargetCurrentChanges, Identity: revision}},
revision, "")` (last argument is the empty `model.AgentID`). Nil → `t.Fatal("last-event correction continuation was
not constructed")`.

Document (map): `schema` = `reviewLastEventClosureSchema` (`lsh.review-last-event-closure/v1`), `operation` =
`review/capture-result`, `lineage_id` = `last-event-status`, `state` = `string(StateCorrectionRequired)`, `action` =
`candidate-caused severe findings require one bounded correction`, `status_continuation` = execution document (5.1.6)
of the continuation, `store_revision` = revision.

Must validate, else `t.Fatalf("strict last-event closure rejected the production status continuation: %v\n%#v",
err, document)`. Then set `status_continuation.operation` = `review.start`: must be rejected, else
`t.Fatalf("last-event closure accepted a non-status continuation: %#v", document)`.

---

## File 6: `review_collect_argument_token_test.go`

Replaces `review_collect_transition_token`. Theme: a collect input whose capture operation is a native `review.*`
operation carries runnable `--name=value` tokens for real flags; an `external.*` one carries none.

### 6.1 Helpers (names free)

1. **Capture operations from source** `(t) []string`: read `review_next_transition.go` (`t.Fatal(err)`). Every match
   of `CaptureOperation(?:\s*:\s*|\s*=\s*)(?:"([^"]*)"|([A-Za-z_][A-Za-z0-9_.]*))` gives either a quoted literal
   (group 1) or an identifier (group 2). An identifier resolves through a fixed table bound to the production
   constants (by Go identifier, not by copied value): `reviewCaptureCorrectionPlanOperation`,
   `reviewCaptureResultCaptureOperation`, `reviewCaptureRefuterCaptureOperation`,
   `reviewCaptureValidationCaptureOperation`. An unknown identifier → `t.Fatalf("capture operation constant %q is not
   resolvable by this test", ident)`. De-duplicate keeping first-seen order. (When group 1 is the empty string the
   match is treated as an identifier; that cannot occur today.) Today 12 matches, 9 distinct: review.capture-result,
   review.capture-refuter, review.capture-validation, external.select_lineage, external.select_base_ref,
   review.capture-correction-plan, external.authorize_repair, external.authorize_recovery,
   external.select_recovery_target.
2. **Flag names of a verb** `(t, verb string) map[string]struct{}`: `RunReview([verb, "--help"], &buf)`; error →
   `t.Fatalf("review %s --help: %v\n%s", verb, err, buf)`. For each output line, trimmed: match
   `^--([a-z][a-z0-9-]*)( <value>)?$`; collect group 1. (Help lists flags as `  --cwd <value>` or `  --flag`.)
3. **Sorted flag names** `(names) []string`: keys sorted with `sortStrings` (K6 helper) or any equivalent ascending
   sort.

### 6.2 Test: native capture collect arguments carry runnable tokens

Original `TestNativeCaptureCollectArgumentsCarryRunnableTokens`. `reviewEnabledHome(t)`; `initReviewCLIRepo`;
candidate `candidate.go` = `package candidate\n\nfunc collect() {}\n` (0644); `started := runNegotiatedReviewStart(t,
repo, "collect-token-binding")`. `RunReview(["status", "--cwd", repo, "--contract", ReviewIntegrationContractV2,
"--lineage", started.LineageID, "--next-transition"])`, error → `t.Fatal(err)`. Strict-decode into
`ReviewTargetStatusResult`.

- `NextTransition`, `Collect` non-nil and at least one input, else `t.Fatalf("next transition = %#v", next)`.
- Input 0's `CaptureOperation` = `reviewCaptureResultCaptureOperation` (`review.capture-result`), else
  `t.Fatalf("capture operation = %q, want %q", got, want)`.
- Accepted = flag names of `capture-result`. For each argument of input 0: `Token` = `"--" + Name + "=" + Value`,
  else `t.Errorf("collect argument %q token = %q, want %q", name, token, want)`; `Name` is an accepted flag, else
  ``t.Errorf("collect argument %q is not a flag `lsh review capture-result` accepts: %v", name, sortedNames)``.

### 6.3 Test: external capture collect arguments stay untokenized

Original `TestExternalCaptureCollectArgumentsStayUntokenized`. Pure; no repository.

`status := ReviewTargetStatusResult{Applicability: reviewtransaction.TargetApplicabilityAmbiguous, TargetIdentity:
"sha256:" + 64 "a", Candidates: ["review-one", "review-two"]}`; `transition := newReviewNextTransition(status, nil,
nil, nil, reviewNextTransitionInput{})`.

- `Kind == reviewNextTransitionCollect` (`collect`), `Collect` non-nil, exactly 1 input, else
  `t.Fatalf("ambiguous transition = %#v", transition)`.
- Input's `CaptureOperation` starts with `external.`, else `t.Fatalf("capture operation = %q, want an external one",
  op)`.
- Every argument's `Token` is empty, else `t.Errorf("external collect argument %q carries token %q; it is a value to
  hand elsewhere, not argv", name, token)`.
- `json.Marshal(transition)` (`t.Fatal(err)`) contains no `"token"` substring, else `t.Fatalf("external collect
  payload = %s, want no token field", payload)`.

### 6.4 Test: capture operation kinds are classified from source

Original `TestCollectCaptureOperationKindsAreClassifiedFromSource`. Operations (6.1.1); empty → `t.Fatal("found no
capture operations in the transition source")`. For each operation build `reviewCollectTransition(
"capture_operation_kind_probe", ReviewTransitionInput{Name: "probe", Schema: "lsh.review-capture-operation-probe/v1",
CaptureOperation: op, Arguments: [{Name: "lineage", Value: "review-probe"}]})` and read the token of input 0,
argument 0:

- prefix `review.` → native count +1; token must be `--lineage=review-probe` (`t.Errorf("native capture operation %q
  argument token = %q, want %q", op, got, "--lineage=review-probe")`); verb = operation minus `review.`; the flag set
  of that verb (6.1.2, which fails fatally if `--help` errors) must be non-empty, else ``t.Errorf("native capture
  operation %q names no runnable `lsh review %s` command", op, verb)``.
- prefix `external.` → external count +1; token must be empty (`t.Errorf("external capture operation %q argument
  token = %q, want none", op, got)`).
- otherwise → `t.Errorf("capture operation %q belongs to no classified kind", op)`.

Finally both counts must be non-zero, else `t.Fatalf("capture operation kinds found: %d native, %d external; want
both represented", native, external)`.

---

## References elsewhere in the repository

`git grep` of the five basenames (excluding the files themselves), and of the ratchet's interface names:

| Where | What | Action after the rewrite |
|---|---|---|
| `CLAUDE.md:22` | `internal/cli/refusal_resolution_ratchet_test.go` ratchets against `.refusal-ratchet-baseline.txt` | update the file name |
| `internal/app/documented_invocation_test.go:189` | comment: extracts verbs "the same way review_integration_contract_guard_test.go" does | update the comment (kept file) |
| `internal/cli/review_stop_invariant_test.go:188, 190, 259` | comment cites `TestEveryReviewStopReasonCodeHasADocsContinuation` and `review_next_transition_docs_test.go`; line 259 prints the test name in a failure message | keep the test name; update the file name in the comment |
| `internal/cli/review_integration_contract_guard_test.go:17` | self-reference to review_next_transition_docs_test.go | gone with the original |
| `lsh/tasks/personal-trim.md:14` | `review_integration_contract_guard_test.go:125` reads the testing guide | historical task log; optional |
| `docs/research/prompt-inventory.md:1916, 1940` | `review_next_transition_docs_test.go` | update file name |
| `docs/specs/prompts/core/review-ledger-contract.md:118-125, 205-211, 224` | `review_next_transition_docs_test.go:<line>` anchors and test names | update file name and line anchors |
| `docs/specs/go/test-triage.md:68, 169` and `test-triage.tsv` (5 rows, e.g. line 134) | K2 row; bench note | mark K2 done |
| `docs/specs/go/bench-b1.md:66-67, 772`, `bench-partition.md:33` | ratchet file and `TestRefusalRatchetVocabularyMatchesBenchClassifier` parse `bench/classify.go` | update file name; keep test name |
| `docs/specs/go/cli-c2.md:943, 967`, `cli-c3.md:636-641`, `cli-c4.md:671-676`, `cli-r1a.md:1231, 1265, 1333`, `cli-r2.md:952, 982, 1115, 1137`, `cli-r3.md:841, 850, 1442-1506`, `cli-r4.md:68, 1178, 1233, 1253`, `cli-r5.md:118, 1061, 1114`, `cli-r6.md:811`, `cli-r7.md:995`, `cli-r8.md:1160-1162, 1228`, `cli-r9.md:783` | ratchet, Guard A/D test names, file names | file names go stale; test names stay valid if kept |
| `docs/specs/go/reviewtransaction-t1.md` … `t14.md`, `guard-oddsignal-g1.md:1165`, `tests-k6.md:1026`, `tests-k7.md:918` | `.refusal-ratchet-baseline.txt` keyed by file; ratchet file name in t5/t11/t14 | unchanged semantics; file name stale in t5, t11, t14 |
| `docs/specs/go/tests-k0.md:701-704` | K2 files listed as users of `reviewEnabledHome`, `decodeStrictReviewJSON`, `initReviewCLIRepo` | informational |
| `docs/specs/go/tests-k6.md:304, 356, 1000-1005` | `readReviewIntegrationDoc` is "kept, review_integration_contract_guard_test.go"; `review_transition_schema_drift` and `review_collect_transition_token` call `schemaStringArray`, `compileWholePublishedReviewSchema`, `validatePublishedReviewSchema`, `decodeJSONObjectCopy`, `sortStrings` | keep those calls (or equivalents); update the file name at 304 |

Inputs the tests read (must stay where they are): `.refusal-ratchet-baseline.txt`, `bench/classify.go`,
`docs/review-integration.md`, `docs/testing/organic-review-testing-guide.md`,
`internal/assets/skills/_shared/review-ledger-contract.md` (embedded), `contracts/review-integration/v2/schemas/*.json`,
and the production sources `internal/cli/{review_facade.go, review_facade_new_lineage.go, review_next_transition.go,
*.go}` and `internal/reviewtransaction/*.go`.

## Writer checklist

1. 28 test functions; subtests: 12 + 5 + 4 + 4 in the ratchet, 1 in Guard C evidence, 4 drift rows in the schema
   test.
2. Keep the nine shared declarations with their exact signatures, and the three test names in "Names the writer must
   keep".
3. Run `go test -count=1 -run 'TestEveryProductionRefusalNamesResolutionOrDeclaresByDesign' -v ./internal/cli` and
   compare the `sites:` log line with 1.9 (1,751 = 630 + 96 + 485 + 433 + 107) and the field line (23 / 4 / 70); a
   different count means the analyzer differs. The baseline file must not change (`LSH_REFUSAL_RATCHET_UPDATE=1`
   then `git diff --exit-code .refusal-ratchet-baseline.txt` is a good equivalence check).
4. Mutation checks worth running once: add `errors.New("k2 probe")` to a production file → one NEW failure; reword a
   baselined message → one NEW plus one STALE failure; put a malformed marker above a literal site → one problem.
5. `go vet ./internal/cli` and the full package suite (the kept users of the shared helpers compile against the new
   files).

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/guard_population_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/protocol_probe_test.go` | deleted; rewritten as `internal/cli/testmain_test.go` (`tests-k24.md`) |
| `internal/cli/refusal_resolution_ratchet_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_acknowledged_restart_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_assess_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_capabilities_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_integration_contract_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_intended_untracked_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_last_event_closure_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_named_continuation_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_next_transition_docs_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |
| `internal/cli/review_next_transition_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_provider_artifact_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_published_schema_conformance_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_start_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_status_contract_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_stop_invariant_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/cli/claude_global_guidance_helpers_test.go`, `internal/cli/claude_module_lifecycle_test.go`, `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go` and 137 more in `internal/cli/` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestReviewIntegrationOperationRegistryOwnsPublishedAndFailurePolicy`.
