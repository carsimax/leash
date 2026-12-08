# Package `internal/reviewtransaction`, unit T4 — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction`

Files of this unit (all `package reviewtransaction`, no build tags):
`risk.go`, `risk_dangerous_sink.go`, `correction_scope.go`,
`candidate_relation.go`, `candidate_identity.go`. The rest of the package is
not part of the unit and must keep compiling against it; section 6 lists
what it, `internal/cli` and the tests rely on. See
`docs/specs/go/large-packages-partition.md` for the unit plan.

## 1. Purpose

The unit decides how much review a frozen candidate needs, explains that
decision with reasons a human can read, and decides which paths a bounded
correction may add beyond what the reviewers saw. It is security gating:
every ambiguous case must fall toward the higher tier or toward refusal.

| Part | File | What it does |
|---|---|---|
| Tier policy | `risk.go` | risk levels, signals and reason codes; the 0/1/4 lens policy; tier classification from evidence; changed-line counting and correction budgets; the logical-path validator shared by the package |
| Path classification | `risk.go` | name-based tables: test files, configuration, shell sources, service-token names, hot-path tokens, operational markdown, passive documents, review-authority files |
| Content proof | `risk.go` | reading the frozen blobs to prove a document passive (text, MDX, images) and to detect process boundaries (spawn constructs, interpreter directives) in added lines |
| Git plumbing | `risk.go` | argv batching of literal pathspecs, tree blob sizes, `cat-file --batch` reads, the shebang probe, rename-aware line sizing |
| Dangerous sinks | `risk_dangerous_sink.go` | the closed catalog of insecure-API patterns per language, and the per-language comment-only line test |
| Correction scope | `correction_scope.go` | which companion test files a correction may add, the delivery scope of an approved candidate, and validation of the persisted added-path list |
| Candidate vocabulary | `candidate_relation.go`, `candidate_identity.go` | the closed relation vocabulary of gate verdicts and an (unused) identity struct |

Dependencies on other packages: standard library only (section 7).

## 2. Common rules

| Name | Rule |
|---|---|
| logical path | validated by `normalizeLogicalPath` (this unit, section 4.2) |
| canonical paths | `canonicalPaths` (other file): each path through `normalizeLogicalPath`, sorted, a duplicate refused with `duplicate intended-untracked path %q`; empty input gives a non-nil empty slice |
| `equalStrings` | (other file) same length and same elements in order; nil equals empty |
| generated golden | `isGeneratedGoldenPath(p)` (other file): `"/" + p` (after stripping a leading `./`) contains `/testdata/golden/` and ends with `.golden` |
| ASCII lowering | `asciiLower(s)`: only `A`–`Z` are lowered; every other rune is kept, so `ÄÖ` stays as is |
| extension | `path.Ext` of the logical path: the suffix from the last `.` of the last segment, empty when none |
| lenses | `supportedLenses` (other file) = `review-risk`, `review-resilience`, `review-readability`, `review-reliability`, in that order (`LensRisk`, `LensResilience`, `LensReadability`, `LensReliability`) |
| Git runners | `runGit`, `runGitCaptured`, `runGitIsolated`, `isolatedImmutableTreeGit`, `gitCommandContext`, `gitProcessTreeStarter`, `sanitizedGitEnvironmentForRun`, `LocalGitCommandTimeout` (120 s), `gitCommandWaitDelay` (1 s), `GitCommandError` (field `ExitCode`), `GitOutputLimitError`: all other files (unit T3) |

Sets and tables below are closed: anything not listed is outside them.
Unless a row says "case-insensitive", comparisons are byte-exact.

## 3. Formats

### 3.1 Risk vocabulary (`risk.go`)

```go
const LargeChangeLines = 400
const MaxCorrectionChangedLines = 200

type RiskLevel string
const (
	RiskLow    RiskLevel = "low"
	RiskMedium RiskLevel = "medium"
	RiskHigh   RiskLevel = "high"
)

type RiskSignal string
const (
	SignalAuth            RiskSignal = "auth"
	SignalUpdate          RiskSignal = "update"           // never derived; kept for frozen authorities
	SignalSecurity        RiskSignal = "security"
	SignalPayments        RiskSignal = "payments"
	SignalDataExposure    RiskSignal = "data_exposure"    // never derived
	SignalDataLoss        RiskSignal = "data_loss"        // never derived
	SignalPermissions     RiskSignal = "permissions"
	SignalShellProcess    RiskSignal = "shell_process"
	SignalDangerousSink   RiskSignal = "dangerous_sink"
	SignalAgentEscalation RiskSignal = "agent_escalation" // set by the CLI, never by the classifier
)

type RiskReasonCode string
const (
	RiskReasonHotPath             RiskReasonCode = "hot_path"
	RiskReasonServiceToken        RiskReasonCode = "service_token"
	RiskReasonShellSource         RiskReasonCode = "shell_source"
	RiskReasonProcessBoundary     RiskReasonCode = "process_boundary"
	RiskReasonDangerousSink       RiskReasonCode = "dangerous_sink"
	RiskReasonProcessScanLimit    RiskReasonCode = "process_scan_limit"
	RiskReasonExecutableMode      RiskReasonCode = "executable_mode"
	RiskReasonLargeChange         RiskReasonCode = "large_change"        // never derived; read back only
	RiskReasonNonExecutableOnly   RiskReasonCode = "non_executable_only"
	RiskReasonConfigurationChange RiskReasonCode = "configuration_change"
	RiskReasonExecutableChange    RiskReasonCode = "executable_change"
	RiskReasonEmptyContent        RiskReasonCode = "empty_content"
	RiskReasonAgentEscalation     RiskReasonCode = "agent_escalation"    // never derived
)

type DiffStat struct {
	Path      string
	Additions int
	Deletions int
	Binary    bool
	Generated bool
	ModeOnly  bool
	OldMode   string
	NewMode   string
}

type RiskReason struct {
	Code    RiskReasonCode `json:"code"`
	Signal  RiskSignal     `json:"signal,omitempty"`
	Path    string         `json:"path,omitempty"`
	OldMode string         `json:"old_mode,omitempty"`
	NewMode string         `json:"new_mode,omitempty"`
}

type RiskAssessment struct {
	Level        RiskLevel    `json:"level"`
	ChangedLines int          `json:"changed_lines"`
	Reasons      []RiskReason `json:"reasons"`
	DominantLens string       `json:"-"`   // never derived; frozen authorities may carry it
}

type RiskInput struct {
	Stats                     []DiffStat
	Signals                   []RiskSignal
	OnlyPassiveContentChanges bool
	TouchesConfiguration      bool
}
```

`DiffStat` and `RiskInput` have no JSON tags. `DiffStat` is filled by
`(SnapshotBuilder).DiffStats` (other file) with Git modes as six-digit octal
strings (`000000` for an absent side). Examples:

- `RiskReason{}` → `{"code":""}`;
- `{executable_mode, permissions, a.sh, 100644, 100755}` →
  `{"code":"executable_mode","signal":"permissions","path":"a.sh","old_mode":"100644","new_mode":"100755"}`;
- `RiskAssessment{Level: low, DominantLens: "x"}` →
  `{"level":"low","changed_lines":0,"reasons":null}`.

The reason codes and signals are published by the CLI in the START contract
(`contracts/review-integration/v1/schemas/start-v2.schema.json`,
`v2/schemas/start.schema.json`, `v2/schemas/start-v4.schema.json`), the
consent prompt and the review-mode text, so every string above is contract.

### 3.2 Correction-scope tables (`correction_scope.go`)

```go
var correctionTestDirectoryNames = map[string]struct{}{ /* test, tests, __tests__, spec, specs */ }

type correctionTestFileConvention struct {
	prefixes []string
	suffixes []string
}

var correctionTestFileConventions = map[string]correctionTestFileConvention{ /* table 4.13.1 */ }
```

### 3.3 Candidate vocabulary

```go
type CandidateRelation string
type ShadowRelation = CandidateRelation   // an alias, not a new type

const (
	ShadowRelationExact                 CandidateRelation = "exact"
	ShadowRelationCompatibleBaseAdvance CandidateRelation = "compatible_base_advance"
	ShadowRelationProvableContraction   CandidateRelation = "provable_contraction"
	ShadowRelationChanged               CandidateRelation = "changed"
	ShadowRelationUnrelated             CandidateRelation = "unrelated"
	ShadowRelationAmbiguous             CandidateRelation = "ambiguous"
	ShadowRelationUnknown               CandidateRelation = "unknown"
)

type CandidateIdentity struct {   // no tags, no methods
	RepositoryID            string
	BaseTree                string
	CandidateTree           string
	ChangedPathsModesDigest string
	PolicyHash              string
}
```

`CandidateRelation` is the type of the `relation` field of gate verdicts
(`gate.go`, `json:"relation,omitempty"`) and of the CLI's verdict struct
(`internal/cli/review.go`). Nothing references the seven constants or
`CandidateIdentity` outside these files except `rt_t4_contract_test.go`.

## 4. Behavior

### 4.1 Lens policy

`SelectReviewLenses(assessment, focus) ([]string, error)`:

1. `DominantLens` non-empty: unless the level is `medium` and the lens is
   `review-readability` → `unsupported dominant review lens %q for risk %q`
   (lens, level). The focus must still resolve (below) → else
   `unsupported review focus %q`. Result: `[DominantLens]` (the focus value
   is ignored).
2. `low` → a non-nil empty slice, whatever the focus.
3. `medium` → the focus resolved → one lens; else `unsupported review focus
   %q` with the raw focus.
4. `high` → a fresh copy of the four lenses in canonical order.
5. Any other level → `unsupported review risk %q`.

Focus resolution (`reviewFocusLens`): the focus trimmed of white space must
be exactly `risk`, `resilience`, `readability` or `reliability` (lower case)
→ the matching `review-…` lens. `review-risk` is not a focus.

`ReviewLensFor(name) (string, bool)`: trim; a focus word resolves as above;
otherwise an exact canonical lens name resolves to itself; else `("",
false)`. Case-sensitive.

`SelectAgentReviewLenses(assessment, lenses) ([]string, error)`:

1. Level not `medium` and not `high` → `an agent lens selection needs a
   medium or high risk review, not %q`.
2. Each name through `ReviewLensFor`: unknown → `unknown review lens %q`
   (raw name); a canonical lens seen twice → `repeated review lens %q`
   (canonical name).
3. The chosen lenses in canonical order; none → `an agent lens selection
   names no lens`.

Example: high with `reliability`, `review-risk`, ` readability ` →
`[review-risk review-readability review-reliability]`.

### 4.2 Counting, budgets and logical paths

`normalizeLogicalPath(value) (string, error)`, used throughout the package:

1. Empty, containing NUL, containing `\`, or starting with `/` →
   `invalid logical path %q`.
2. `path.Clean(value)` equal to `.` or `..`, starting with `../`, or
   different from `value` → `logical path is not canonical: %q`.
3. Otherwise the value itself.

Examples: `a/` , `./a`, `a//b`, `a/./b` → not canonical; `..a`, `.hidden`,
`dir/a b.go` → accepted.

`CountChangedLines(stats) (int, error)`: for each stat in order:
normalize the path (error returned unchanged); a path seen before →
`duplicate diff stat path %q`; negative additions or deletions →
`negative diff stat for %q`; a generated golden path, a binary stat or a
mode-only stat adds nothing; otherwise additions + deletions are added.
`Generated` does **not** exclude a stat from the count. Errors are checked
in this order per stat, stat by stat, so the first bad stat decides.

`CorrectionBudget(n) (int, error)`: negative → `original changed lines
cannot be negative`; else `min(200, ceil(n/2))`.

`CompactCorrectionBudget(n) (int, error)`: negative → the same error; else
the legacy budget, raised to 2 when `n > 0` and the legacy budget is below
2. Table (n → legacy, compact): 0→0,0; 1→1,2; 2→1,2; 3→2,2; 5→3,3;
399→200,200; 400 and above → 200,200.

### 4.3 Tier classification

`ClassifyRisk(input) (RiskLevel, error)`:

1. `CountChangedLines(input.Stats)`; its error returned (with level `""`).
   The count itself is discarded.
2. Every signal must be one of `auth`, `update`, `security`, `payments`,
   `data_exposure`, `data_loss`, `permissions`, `shell_process`,
   `dangerous_sink` → else `unknown risk signal %q`. `agent_escalation` is
   refused here.
3. Any signal, or `touchesHotPath(stats)` → `high`.
4. `OnlyPassiveContentChanges && !TouchesConfiguration` → `low`.
5. Otherwise `medium`. Volume never changes the tier.

`touchesHotPath(stats)`: any non-golden stat whose path yields at least one
hot-path signal (4.4), or `isLargeAuthorityChange(stats)`.

`isLargeAuthorityChange(stats)`: the sum of additions + deletions over the
stats that are review-authority paths and neither binary nor mode-only is
at least 400.

`riskLevelFromReasons(reasons) RiskLevel`: any reason with a non-empty
signal → `high`; exactly one reason whose code is `non_executable_only` →
`low`; otherwise `medium` (also for no reasons).

### 4.4 Path classification tables

All of these are pure functions of the logical path or stat.

**Test file** (`isTestRiskPath`): lower-case the path (ASCII); true when any
directory segment (not the file name) is `__tests__` or `testdata`, or the
lowered file name ends with `_test.go`, contains `.test.`, contains
`.spec.`, starts with `test_` and ends with `.py`, or ends with `_test.py`.
`test/`, `tests/` and `spec/` directories do not count. Examples true:
`A/TestData/x.go`, `X_TEST.GO`, `a.spec.ts`, `a.spec.`; false: `test/a.go`,
`test_a.go`, `a_spec.rb`, `a-test.js`, `x.test`.

**Configuration** (`isConfigurationReviewPath`), case-insensitive on the
base name and extension: base `.env` or starting `.env.`; base `go.mod`,
`go.sum`, `package.json`, `package-lock.json`, `pnpm-lock.yaml`,
`yarn.lock`, `dockerfile`, `makefile`; extension `.json`, `.yaml`, `.yml`,
`.toml`, `.ini`, `.env`. Not: `.envrc`, `Dockerfile.dev`, `Cargo.lock`,
`.cfg`, `.conf`, `requirements.txt`, `CMakeLists.txt`.

**Shell source** (`isShellReviewPath`): extension (ASCII-lowered) `.sh`,
`.bash`, `.zsh`; or `.yml`/`.yaml` when the path starts exactly with
`.github/workflows/` (case-sensitive prefix).

**Semantic source extensions** (`semanticSourceExtensions`): `.bash .c .cc
.cpp .cs .go .h .hpp .java .js .jsx .kt .kts .php .py .rb .rs .sh .ts .tsx
.zsh`, matched against the ASCII-lowered extension.

**Excluded segment** (`hasExcludedRiskSegment`): any segment, file name
included, equal case-insensitively to `docs`, `testdata`, `fixture`,
`fixtures`, `__fixtures__`.

**Service-token name** (`isServiceTokenReviewPath`): for each `/` segment,
strip its extension when that extension is a semantic source extension or
the segment itself is a configuration path; lower-case (ASCII); split on
`-` and `_` (empty tokens dropped); true when some token `service` is
immediately followed by `token`. `service_token.go`, `x/Service-Token/a`,
`service-token.json`, `service-token` → true; `servicetoken.go`,
`token_service.go`, `service-token.md` (the `.md` is kept so the last token
is `token.md`) → false.

**Hot-path signals** (`hotPathRiskSignals(path) []RiskSignal`): nil for a
test file. Otherwise split the lower-cased path on `/`, `\`, `.`, `-`, `_`;
token `auth` → `auth`; `security` or `webhook` → `security`; `payments` →
`payments`; the result sorted and de-duplicated, a non-nil empty slice when
none. `authz`, `payment`, `update` are not tokens of the table.

**Executable mode change** (`executableModeChanged(old, new)`): false when
either is empty or not parseable as octal; else true when the
executable bits (`0o111`) differ. `000000`→`100755` is a change;
`100644`→`120000` is not.

**Review-authority files** (`isNativeReviewAuthorityPath`), exact path
match: `internal/reviewtransaction/compact.go`, `transaction.go`,
`compact_store.go`, `store.go`, `compact_gate.go`, `gate.go` (all under
`internal/reviewtransaction/`). `isCountedAuthorityStat` = such a path, not
binary, not mode-only.

**Stat gates**:

| Function | True when |
|---|---|
| `isInspectableStat` | additions + deletions ≠ 0, not binary, not mode-only, not `Generated`, not a generated golden path |
| `isSemanticRiskEligible` | inspectable, no excluded segment, the ASCII-lowered file name does not start with `readme`, and (semantic source extension or configuration path) |
| `isContentScanEligible` | inspectable, no excluded segment, and (semantic source extension, or extension `.txt`, or configuration path); a `README` prefix does not exclude |
| `isEmptyContentStat` | not binary, not mode-only, additions + deletions = 0 |

**Passive documents**:

- `isPassiveDocumentExtension` (extension lowered): `.md` unless the path
  is operational markdown; `.mdx`, `.rst`, `.adoc`, `.png`, `.jpg`,
  `.jpeg`, `.gif`.
- `isOperationalMarkdownPath` (whole path ASCII-lowered): base name
  `agents.md`, `claude.md` or `skill.md`; or any segment (file name
  included) equal to `.agent`, `.agents`, `.claude`, `openspec`, `runtime`;
  or the second segment is `runtime`, `assets` or `templates` while the
  first is `internal`; or any segment, with its own extension removed and
  split on every character outside `a-z0-9`, has a token among `agent`,
  `agents`, `skill`, `skills`, `prompt`, `prompts`, `instruction`,
  `instructions`, `orchestrator`, `orchestrators`, `workflow`,
  `workflows`. (`x/skill.v1/a.md` is operational: the segment's extension
  `.v1` is removed first; `x/workflow2/a.md` is not.)
- `isPassiveContentCandidatePath`: passive extension and not a
  configuration path; not starting (lowered) with `internal/assets/`;
  lowered base not `agents.md`, `claude.md`, `tools.md`, `skill.md`; the
  lowered base without its extension, split on `-`, `_`, `.`, space, has no
  token among `agent(s)`, `command(s)`, `prompt(s)`, `rule(s)`,
  `runtime(s)`, `skill(s)`, `workflow(s)`; and no lowered segment (file
  name included) equals `.github`, `.claude` or one of those fourteen
  words.
- `isPassiveImageExtension`: lowered extension `.png`, `.jpg`, `.jpeg`,
  `.gif`.
- `isRegularNonExecutableGitMode`: `""`, `000000` or `100644`.
- `isPassiveContentCandidateStat`: false when binary without an image
  extension; false when mode-only or not a passive candidate path; else
  both modes regular and non-executable.

### 4.5 Reason derivation

`deriveSnapshotRiskReasons(stats, activeContent) []RiskReason`, where
`activeContent` is the set of paths whose bytes contradicted a passive
nomination (nil allowed). For each stat in order, collect:

1. When semantic-eligible: a service-token name on a non-test path →
   `{service_token, auth, path}`; a shell source path → `{shell_source,
   shell_process, path}`.
2. An executable mode change → `{executable_mode, permissions, path,
   old_mode, new_mode}` (golden paths included).
3. For a non-golden path, one `{hot_path, <signal>, path}` per hot-path
   signal (docs paths included).
4. When the stats form a large authority change and this stat is a counted
   authority stat → `{hot_path, auth, path}`.

When nothing was collected, the single fallback reason is added
(`fallbackRiskReason`): the first non-golden stat, in stat order, that is a
configuration path → `{configuration_change, path}`; or that is in
`activeContent` or not a passive candidate stat → `{empty_content, path}`
when it is an empty-content stat, else `{executable_change, path}`; passive
stats are skipped; none → `{non_executable_only}` with no path.

The result goes through `canonicalRiskReasons`.

`canonicalRiskReasons(reasons)`: copy; sort by code, then signal, path,
old mode, new mode (byte order); keep only the first reason of each (code,
signal) pair. The output is never nil. Consequence: at most one reason per
code and signal — of three process-boundary files only the one with the
smallest path is named.

`removeFallbackRiskReasons`: drops `non_executable_only`,
`configuration_change`, `executable_change`, `empty_content`; keeps the
rest in order.

`riskSignalsFromReasons`: the non-empty signals, sorted and de-duplicated
(`canonicalRiskSignals`); never nil.

`deriveSemanticRiskSignals(stats)` (reachable only from tests): the
signals of the `service_token`, `shell_source` and `executable_mode`
reasons of `deriveSnapshotRiskReasons(stats, nil)`, canonical; hot-path
signals are not included.

### 4.6 Snapshot assessment

`(SnapshotBuilder).AssessSnapshotRisk(ctx, snapshot) (RiskAssessment, error)`;
every failure returns a zero assessment:

1. `builder.DiffStats(ctx, snapshot)` (other file; error returned).
2. `CountChangedLines(stats)` (error returned) → `ChangedLines`.
3. `activePassiveContentPaths` (4.7; error returned).
4. `reasons = deriveSnapshotRiskReasons(stats, active)`.
5. `processBoundaryRiskReasons` (4.8; error returned). When it returned
   any reason: remove the fallback reasons and canonicalize the union.
6. `onlyPassive` = every non-golden stat is a passive candidate stat not in
   `active` (true for no such stat); `touchesConfiguration` = some
   non-golden stat is a configuration path.
7. `ClassifyRisk({stats, riskSignalsFromReasons(reasons), onlyPassive,
   touchesConfiguration})` (error returned).
8. When `riskLevelFromReasons(reasons)` differs from that level →
   `review tier %q is not explained by its reasons (%q)` (level, explained).
9. `{level, changed lines, reasons}`; `DominantLens` stays empty.

`ClassifySnapshotRisk(ctx, snapshot) (RiskLevel, int, error)` returns the
assessment's level and changed lines with its error (zero values on error).

Examples (real repository, current changes, untracked files): `a/run.go`
importing `os/exec`, `b/run.go` importing `os/exec` with
`InsecureSkipVerify: true`, an extensionless `tool` starting `#!/bin/sh`,
`docs/guide.md` with prose →
`{"level":"high","changed_lines":11,"reasons":[{"code":"dangerous_sink","signal":"dangerous_sink","path":"b/run.go"},{"code":"process_boundary","signal":"shell_process","path":"a/run.go"}]}`.
A passive `docs/guide.md` plus a PNG with a valid signature →
`{"level":"low","changed_lines":1,"reasons":[{"code":"non_executable_only"}]}`.

### 4.7 Passive content proof

`activePassiveContentPaths(ctx, snapshot, stats) (map[string]struct{}, error)`:

1. Candidates: non-golden stats that are passive candidate stats. None →
   `(nil, nil)` without touching Git.
2. `builder.repositoryRoot(ctx)` (other file; error returned).
3. For the base tree, then the candidate tree: `treeBlobSizes` of the
   candidate paths (error returned); sum every listed blob size over both
   trees. Sum strictly above `processBoundaryScanByteLimit` → every
   candidate path is active (returned, no blob read).
4. For each candidate, for each side with a mode other than `""` and
   `000000` (base with `OldMode`, candidate with `NewMode`): its blob must
   be in that tree's listing → else `read immutable passive candidate %q:
   blob is absent from tree inventory`; its framed record size
   (`catFileBatchRecordBytes`) must be below `limit − bytes already
   reserved` → else every candidate path is active (returned). Reserve it
   and queue the object id.
5. `batchBlobContents` with the reserved total as output limit (error
   returned).
6. A candidate is active when any present side fails
   `isPassiveDocumentContent`.

`isPassiveDocumentContent(path, content)`:

1. Image extension → the content starts with a PNG (`89 50 4E 47 0D 0A 1A
   0A`), JPEG (`FF D8 FF`), GIF87a or GIF89a signature
   (`hasPassiveImageSignature`); nothing else is checked.
2. Any NUL byte or invalid UTF-8 → false.
3. An interpreter directive (`hasInterpreterDirective`: after dropping
   one leading UTF-8 BOM the content starts with `#!`) → false. A `#!` on a
   later line does not count here.
4. Extension `.mdx` (case-insensitive) → `isStaticMDXDocument`.
5. Otherwise true (empty content included).

`isStaticMDXDocument(content)`: scan lines (token buffer up to 1 MiB; a
longer line makes the scan fail → false). Each line: drop one leading BOM,
trim white space. Inside a fence, a line starting with the opening marker
closes it and every other line is skipped. Outside, a line starting with
```` ``` ```` or `~~~` opens a fence of that marker. Other lines: remove
code spans (`stripMarkdownCodeSpans`), then leading block comments
(`trimLeadingJavaScriptBlockComments`); false when what remains starts with
the keyword `import` or `export` (the keyword followed by end of text or a
character that is not an ASCII letter, digit, `_` or `$`), or contains
`{`, `}` or `<`. End of scan without error → true.

`stripMarkdownCodeSpans(value)`: walk the backticks. A backtick preceded
by an odd number of backslashes is literal text. Otherwise measure the run
of consecutive backticks; look in the rest for the same run length that is
not touching another backtick on either side and is not escaped; found →
drop everything from the opening run through the closing run; not found →
keep the rest verbatim and stop. The result is trimmed. Examples:
``a `b` c`` → `a  c`; ``a ``b`c`` d`` → `a  d`; ``a ``b` c`` unchanged;
`` `x `` unchanged.

`trimLeadingJavaScriptBlockComments(value)`: while the value starts with
`/*` and a later `*/` exists, drop through it and trim; an unterminated
comment stops the loop. `/* a */  /* b */x /* c */` → `x /* c */`.

### 4.8 Process boundary scan

`processBoundaryRiskReasons(ctx, snapshot, stats) ([]RiskReason, error)`:

1. `repositoryRoot` (error returned).
2. Partition stats in order: content-scan-eligible and not a test file →
   `paths`; otherwise, extension empty and `NewMode` `100644` or `100755`
   → `extensionless`. Both empty → `(nil, nil)`.
3. Blob scan, base tree then candidate tree: `treeBlobSizes(paths)` (error
   returned). Add every listed size to a running total; as soon as it
   exceeds `processBoundaryScanByteLimit`, return exactly
   `[{process_scan_limit, shell_process, <that blob's path>}]`. For the
   candidate tree only, when it listed any blob: run
   `git grep -I -l -z -i -E ^#! <candidate tree> -- <batch>` per pathspec
   batch (4.10); exit code 1 is "no match"; any other error returned. Each
   NUL-separated match, with the `<tree>:` prefix removed, adds
   `{process_boundary, shell_process, path}`. The pattern matches a line
   starting `#!` anywhere in the file, not only the first line, and
   binary files are skipped.
4. Diff scan, per pathspec batch of `paths`:
   `git -c core.quotePath=false diff --text --no-color --no-ext-diff
   --no-textconv --src-prefix=a/ --dst-prefix=b/ --unified=0 <base>
   <candidate> -- <batch>` through `runGitCaptured` with output limit
   `processBoundaryScanByteLimit`, config not isolated, stderr rejected. A
   `*GitOutputLimitError` → return `[{process_scan_limit, shell_process,
   <first path of the batch>}]`; another error → `inspect process boundary
   diff: %w`. Parse the output by lines:
   - `diff --git ` line: the path is the text after its last ` b/`; no
     ` b/`, or a path not in the batch → return `[{process_scan_limit,
     shell_process, <first path of the batch>}]`. Reset hunk, process and
     sink flags.
   - a line starting `@@` enters the hunk.
   - inside a hunk, a line starting `+`: the added text (without `+`).
     Unless already seen for this file: not a comment-only line and
     matching `processSpawnLine` → `{process_boundary, shell_process,
     path}`; `dangerousSinkLine(path, text)` → `{dangerous_sink,
     dangerous_sink, path}`.
5. Shebang probe: `treeBlobSizes(candidate tree, extensionless)` (error
   returned); for each listed blob of size ≥ 2, `probeShebang` (error →
   `probe interpreter directive for %q: %w`); true → `{process_boundary,
   shell_process, path}`.
6. Return `canonicalRiskReasons(reasons)` (non-nil, possibly empty).

`processBoundaryPattern` (exact, applied case-insensitively as
`processSpawnLine = (?i)` + pattern with Go `regexp`):

```text
((^|[^[:alnum:]_.])(subprocess|child_process|execute_process|exec)([^[:alnum:]_]|$))|(execSync\(|getRuntime\(\)\.exec\(|ProcessBuilder|os\.system\(|os\.exec[lv]p?e?\(|posix_spawn|proc_open\(|shell_exec\(|passthru\(|popen\(|Process\.Start\()
```

Matches: `import "os/exec"`, `exec "$@"`, `EXEC(x)`, `x.execSync(cmd)`,
`Runtime.getRuntime().exec(cmd)`, `os.execvpe(f)`, `shell_exec($c)`.
Does not match: `db.Exec(query)`, `/re/.exec(input)`, `exec_command()`,
`my_exec(x)`, `subprocessing`, `execs`, `os.systemd`, `spawn(x)`.

`probeShebang(ctx, repo, blob) (bool, error)`: under a
`LocalGitCommandTimeout` child context, starts `git --no-replace-objects -C
<repo> cat-file blob <oid>` through `gitCommandContext`, with no cancel
hook, environment `sanitizedGitEnvironmentForRun(environ,
["GIT_NO_LAZY_FETCH=1"], true)`, wait delay `gitCommandWaitDelay`, stdout
piped, started by `gitProcessTreeStarter` (on start failure the process is
killed and waited, error returned). When the context ends, the process tree
is released. It reads exactly `min(256, size)` bytes, then cancels, waits
for the release and the process. A read error → `errors.Join(readErr,
ctx.Err())`. Result: the first line (up to LF) starts with `#!` and what
follows is not blank after trimming. A BOM is not skipped here. `#!` alone
is false.

### 4.9 Dangerous sinks (`risk_dangerous_sink.go`)

```go
type dangerousSinkPattern struct {
	name       string
	extensions string         // space-separated lower-case extensions
	expression *regexp.Regexp
}
var dangerousSinkCatalog []dangerousSinkPattern   // 45 entries, this order
```

| # | Name | Extensions | Expression (Go `regexp`, exact) |
|---|---|---|---|
| 1 | `TLS Go` | `.go` | `\bInsecureSkipVerify\s*:\s*true\b` |
| 2 | `TLS JS` | `.js .jsx .ts .tsx` | `\brejectUnauthorized\s*:\s*false\b\|\bNODE_TLS_REJECT_UNAUTHORIZED\s*=\s*['"]?0\b` |
| 3 | `TLS Python` | `.py` | `\bverify\s*=\s*False\b\|\bCERT_NONE\b\|\bcheck_hostname\s*=\s*False\b` |
| 4 | `TLS Rust` | `.rs` | `\.danger_accept_invalid_certs\s*\(\s*true\s*\)` |
| 5 | `TLS Ruby` | `.rb` | `OpenSSL::SSL::VERIFY_NONE\b` |
| 6 | `TLS PHP` | `.php` | `\bCURLOPT_SSL_VERIFYPEER\s*=>\s*(?:false\|0)\b` |
| 7 | `TLS C sharp` | `.cs` | `ServerCertificateValidationCallback\s*\+=?\s*(?:\([^)]*\)\|\w+)\s*=>\s*true\b` |
| 8 | `TLS shell` | `.sh .bash .zsh` | `\bcurl\s+(?:[^;\|]*\s)?(?:--insecure\|-k)(?:\s\|$)` |
| 9 | `TLS Java trust all` | `.java .kt .kts` | `\bcheckServerTrusted\s*\([^)]*\)\s*\{\s*\}\|\bHostnameVerifier\b[^;\n]*\([^)]*\)\s*->\s*true\b` |
| 10 | `pickle` | `.py` | `\bpickle\.loads?\s*\(` |
| 11 | `unsafe YAML Python` | `.py` | `\byaml\.(?:unsafe_load\|load)\s*\(` |
| 12 | `marshal Python` | `.py` | `\bmarshal\.loads?\s*\(` |
| 13 | `Java object stream` | `.java .kt .kts` | `\bObjectInputStream\s*\(` |
| 14 | `C sharp formatter` | `.cs` | `\bBinaryFormatter\s*\(` |
| 15 | `PHP unserialize` | `.php` | `(?:^\|[^\w.])unserialize\s*\(` |
| 16 | `Ruby marshal` | `.rb` | `\bMarshal\.load\s*\(` |
| 17 | `Ruby YAML` | `.rb` | `\bYAML\.load\s*\(` |
| 18 | `C sharp type names` | `.cs` | `\bTypeNameHandling\s*(?:=\|:)\s*TypeNameHandling\.(?:All\|Auto)\b` |
| 19 | `node serialize` | `.js .jsx .ts .tsx` | `\b(?:serialize\|nodeSerialize)\.unserialize\s*\(` |
| 20 | `eval` | `.js .jsx .ts .tsx .py .php .rb` | `(?:^\|[^\w.])eval\s*\(` |
| 21 | `Function constructor` | `.js .jsx .ts .tsx` | `\bnew\s+Function\s*\(` |
| 22 | `node VM` | `.js .jsx .ts .tsx` | `\bvm\.runInNewContext\s*\(` |
| 23 | `PHP create_function` | `.php` | `\bcreate_function\s*\(` |
| 24 | `Ruby string eval` | `.rb` | block E24 below |
| 25 | `Python shell` | `.py` | `\bsubprocess\.(?:run\|Popen\|call\|check_call\|check_output)\s*\(\s*(?:[A-Za-z_]\w*\|f["']\|["'][^"']*["']\s*\+)[^;\n]*\bshell\s*=\s*True\b` |
| 26 | `Python system composition` | `.py` | `\bos\.system\s*\(\s*(?:f["']\|[^)\n]*(?:\+\s*[A-Za-z_]\w*\|[A-Za-z_]\w*\s*\+\|%\s*[A-Za-z_]\w*\|\.format\s*\(\s*[A-Za-z_]\w*))` |
| 27 | `PHP shell variable` | `.php` | block E27 below |
| 28 | `Ruby interpolated shell` | `.rb` | block E28 below |
| 29 | `composed sh -c` | `.go .java .kt .kts .js .jsx .ts .tsx .py .rb .rs .cs` | block E29 below |
| 30 | `weak credential hash` | `.go .java .kt .kts .js .jsx .ts .tsx .py .php .rb .rs .cs` | `(?i)\b(?:hashlib\.)?(?:md5\|sha1)(?:\.Sum)?\s*\(\s*\$?\w*(?:password\|passwd\|secret\|token)\w*\b\|\bcreateHash\s*\(\s*['"](?:md5\|sha1)['"]\s*\)\s*\.update\s*\(\s*\w*(?:password\|passwd\|secret\|token)\w*\b\|\bMessageDigest\.getInstance\s*\(\s*['"](?:MD5\|SHA-1)['"]\s*\)\.digest\s*\(\s*\w*(?:password\|passwd\|secret\|token)\w*\b` |
| 31 | `credentialed wildcard CORS` | same as 30 | `(?i)Access-Control-Allow-Origin[^;\n]*\*[^;\n]*;[^\n]*Access-Control-Allow-Credentials[^\n]*true` |
| 32 | `world writable API` | `.go .js .jsx .ts .tsx .py .php .rb .rs .cs` | `(?i)\b(?:chmod\|Chmod\|mkdir\|WriteFile)\s*\([^\n]*\b(?:0o777\|0777\|0666)\b\|\bumask\s*\(\s*0\s*\)` |
| 33 | `world writable shell` | `.sh .bash .zsh` | `\bchmod\s+(?:-R\s+)?(?:777\b\|o\+w\b)` |
| 34 | `JWT Python bypass` | `.py` | `\bjwt\.decode\s*\([^\n]*(?:\bverify\s*=\s*False\b\|["']verify_signature["']\s*:\s*False\b\|\balgorithms\s*=\s*\[\s*["']none["']\s*\])` |
| 35 | `JWT Go unverified` | `.go` | `\b(?:jwt\|\w+)\.ParseUnverified\s*\(` |
| 36 | `JWT Java unsecured` | `.java .kt .kts` | `\.parseUnsecuredClaims\s*\(` |
| 37 | `CSRF Python` | `.py` | `@csrf_exempt\b\|\bWTF_CSRF_ENABLED\s*=\s*False\b` |
| 38 | `CSRF Spring` | `.java .kt .kts` | `\.csrf\s*\(\s*\)\.disable\s*\(` |
| 39 | `CSRF Rails` | `.rb` | `\bskip_before_action\s+:verify_authenticity_token\b` |
| 40 | `CSRF config` | `.js .jsx .ts .tsx .php .rb` | `\bcsrf\s*:\s*false\b\|\bcsrf\s*=>\s*false\b` |
| 41 | `CSRF C sharp` | `.cs` | `\[IgnoreAntiforgeryToken\]` |
| 42 | `XXE Python` | `.py` | `\bresolve_entities\s*=\s*True\b` |
| 43 | `XXE Java` | `.java .kt .kts` | `\bXMLInputFactory\.IS_SUPPORTING_EXTERNAL_ENTITIES\s*,\s*true\b\|\.setExpandEntityReferences\s*\(\s*true\s*\)` |
| 44 | `XXE PHP` | `.php` | `\bLIBXML_NOENT\b` |
| 45 | `XXE C sharp` | `.cs` | `\bDtdProcessing\.Parse\b` |

In the table `\|` stands for a plain `|` inside the expression (escaped
only for Markdown). The four expressions that contain backticks, one per
line:

```text
E24  \b(?:instance_eval|class_eval)\s*\(\s*["'`]
E27  \b(?:system|exec|shell_exec|passthru)\s*\(\s*\$\w+|`[^`]*\$\w+[^`]*`
E28  `[^`]*#\{[^}]+\}[^`]*`|%x[({][^)}]*#\{[^}]+\}
E29  (?:["'](?:sh|bash)["']\s*,\s*["']-c["']\s*,\s*(?:\w+|["'][^"']*["']\s*\+|f["']|`))
```

(the expression starts after the two spaces). The authoritative strings
are the ones `TestContractT4DangerousSinkCatalog` pins.

`dangerousSinkLine(path, line) bool`:

1. A test file (`isTestRiskPath`) or a comment-only line → false.
2. Lower-case the extension. For each catalog entry in order whose
   extension list contains it as a whole word and whose expression matches
   the line: entry 11 returns true only when the line contains the literal
   `yaml.unsafe_load(` or `hasUnsafeYAMLLoad(line)`, otherwise the scan
   continues with the next entry; any other entry returns true.
3. No entry → false. A path without extension never matches.

`hasUnsafeYAMLLoad(line)`: for every match of `yamlLoadCall`
(`\byaml\.load\s*\(`), take the argument text from just after the `(` to
its balancing `)` (parentheses counted; unbalanced → to end of line); when
that text does not match `safeYAMLLoaderArg`
(`\bLoader\s*=\s*(?:yaml\.)?C?SafeLoader\b`) → true. No unsafe call →
false.

Examples true: `cfg := tls.Config{InsecureSkipVerify: true}` (`.go`),
`curl -fsS -k https://…` (`.sh`), `obj = yaml.load(data)` (`.py`),
`a = yaml.load(x, Loader=yaml.SafeLoader); b = yaml.load(y)`,
`os.system("rm " + path)`, `exec.Command("sh", "-c", cmd)`,
`md5.Sum(password)`, `$x->unserialize($d)` (`.php`), `md5(password)`
(`.rs`), `A.GO` with the TLS Go line, `x/test/a.go` (a `test/` directory is
not a test file). Examples false: the TLS Go line in `a.js`, `a`,
`a_test.go`, `__tests__/a.go`, or behind `//`; `yaml.load(data,
Loader=CSafeLoader)`; `yaml.unsafe_load (data)` (space before the
parenthesis); `model.eval()`; `subprocess.run(['ls'], shell=True)`;
`os.system("ls")`; `os.Chmod(path, 0755)`; `exec.Command("sh", "-c",
"ls")`.

### 4.10 Comment-only lines (`risk_dangerous_sink.go`)

```go
type commentSyntax int
const (
	unknownComments commentSyntax = iota
	hashComments
	dashComments
	slashComments
)
```

`commentSyntaxFor(path)`, on the ASCII-lowered base name first: `dockerfile`,
`makefile`, `cmakelists.txt`, `.env`, a name starting `.env.`, or a name
starting `requirements` and ending `.txt` → hash. Then the lowered
extension:

| Syntax | Extensions |
|---|---|
| hash | `.sh .bash .zsh .py .rb .pl .pm .r .ps1 .psm1 .yaml .yml .toml .ini .conf .cfg .cmake .mk .tf .nix` |
| dash | `.sql .lua .hs .adb .ads` |
| slash | `.c .cc .cpp .h .hpp .cs .go .java .js .jsx .kt .kts .php .rs .swift .ts .tsx .scala .dart` |
| unknown | everything else (`.txt`, `.json`, `.md`, `.mjs`, a `.env` extension on another base) |

`isCommentOnlySourceLine(path, line)`, on the trimmed line: hash → starts
with `#`; dash → starts with `--`; slash → starts with `//`; or starts with
`/*` and either has no later `*/` or nothing but white space after the first
`*/`; or starts with `*/` followed only by white space; or is exactly `*`
or starts with `* ` or `*<TAB>`; unknown → never. `*cmd = exec`,
`/* a */ exec()`, `#include` in C are code.

### 4.11 Git plumbing

`gitPathspecArgvBudget` (package variable, 26000) bounds the combined
length of literal pathspec arguments per Git call.

`gitArgvPrefixLength(repo, fixed...)`: `len("--no-replace-objects") + 1 +
len("-C") + 1 + len(repo) + 1`, plus `len(arg) + 1` per fixed argument
(25 for an empty repo and no arguments).

`batchLiteralPathspecs(paths, prefixLength) [][]string`: empty input → nil.
Budget = `gitPathspecArgvBudget − prefixLength`, at least 1. Each path
becomes `:(literal)<path>` (`literalPathspec`, other file) costing its
length + 1. Paths are appended in order; before appending to a non-empty
batch, if current cost + this cost exceeds the budget the batch is closed.
A single over-budget path still gets its own batch; every path appears
exactly once, in order.

`treeBlobSizes(ctx, repo, tree, paths) ([]treeBlob, error)` with
`treeBlob{path, oid string; size int64}`: empty paths → `(nil, nil)`; per
batch, `runGit` of `ls-tree -r -l -z <tree> -- <batch>` (prefix length
computed from those fixed arguments; error returned unchanged); each NUL
record with a tab and exactly four space-separated fields before it gives
`{text after the tab, field 3, field 4 parsed}`; other records are skipped;
an unparsable size → `parse source blob size: %w`. Paths missing from the
tree are simply absent.

`catFileBatchRecordBytes(oid, size)`: `len(oid) + len(" blob ") +
len(decimal size) + 2 + size`.

`batchBlobContents(ctx, repo, oids, outputLimit) (map[string][]byte, error)`:
no oids → an empty non-nil map without Git. Otherwise stdin is each oid +
LF; `runGitCaptured(ctx, repo, nil, stdin, outputLimit, false, true,
"cat-file", "--batch")`; error → `read immutable passive candidate blobs:
%w`. Parse, oid by oid: no LF left → `read immutable passive candidate blob
%s: truncated cat-file batch header`; header fields not `<oid> blob <size>`
→ `… blob %s: unexpected cat-file batch header %q` (the fields printed
as a byte-slice list, e.g. a missing object's `<oid> missing`); size not a
non-negative integer, not shorter than the rest, or not followed by LF →
`… blob %s: invalid cat-file batch content`; trailing bytes after the last
record → `read immutable passive candidate blobs: unexpected trailing
cat-file batch output`. A repeated oid simply overwrites its map entry.

### 4.12 Rename-aware changed lines

`(SnapshotBuilder).ChangedLines(ctx, snapshot) (int, error)`: `DiffStats`
and `CountChangedLines` errors returned; then `renameAwareSavings` is
subtracted only when it returns without error. Risk classification never
uses this credit (`ClassifySnapshotRisk` counts the plain total).

`renameAwareSavings(ctx, snapshot, stats) (int, error)`: `repositoryRoot`
and `isolatedImmutableTreeGit` errors returned (cleanup deferred, its error
ignored); `frozenRenamePairs` degraded → `(0, nil)`. For each pair (each
pair visited once): both endpoints must have stats; one must be a pure
deletion (additions 0, deletions > 0) and the other a pure addition; none
binary, mode-only or generated golden; then `overcounted = deletions of
the old + additions of the new`, `actual = pair additions + deletions`,
and `overcounted − actual` is added when positive.

`renamePairInfo{partner string; additions, deletions int}`.

`frozenRenamePairs(ctx, repo, isolation, base, candidate) (map[string]renamePairInfo, bool)`:
`detectRenamePairs`; any error → `(nil, true)`; else `(pairs, false)`.
It is shared with `frozen_candidate_context.go`, which reads only
`partner`.

`detectRenamePairs`: `runGitIsolated(ctx, repo, isolation, nil, "diff",
"--numstat", "-M", "-z", "--no-ext-diff", "--no-textconv",
"--ignore-submodules=none", base, candidate, "--")` (error returned).
NUL-separated records; empty ones skipped; a record that does not split
into three tab fields → `unexpected rename-aware diff stat %q`; a
non-empty third field is an ordinary entry (skipped); an empty third field
starts a rename whose next two records are the old and new paths (missing
→ `truncated rename-aware diff stat %q`; each through
`normalizeLogicalPath`, error returned). Counts `-` (binary) give 0/0;
otherwise integers (`parse rename additions for %q: %w`, `parse rename
deletions for %q: %w`). The pair is stored under both paths.

Example: a 20-line file moved from `old/name.txt` to `new/name.txt` with
one line appended → pairs `{old→new 1/0, new→old 1/0}`; plain count 41;
`ChangedLines` 1; `ClassifySnapshotRisk` medium, 41.

### 4.13 Correction scope (`correction_scope.go`)

#### 4.13.1 Test-file conventions

Directory names (`correctionTestDirectoryName`, case-insensitive): `test`,
`tests`, `__tests__`, `spec`, `specs`.

| Extension (exact case) | Stem prefixes | Stem suffixes |
|---|---|---|
| `.go` | — | `_test` |
| `.py` | `test_` | `_test` |
| `.rb` | — | `_test`, `_spec` |
| `.exs` | — | `_test` |
| `.js .jsx .mjs .cjs .ts .tsx .mts .cts` | — | `.test`, `.spec` |

`correctionTestFileName(base)`: the extension (from the last dot) must be
a key of the table; the stem is the name without it; true when the stem
is strictly longer than a listed prefix and starts with it, or strictly
longer than a listed suffix and ends with it. Case-sensitive. True:
`a_test.go`, `test_a.py`, `a_spec.rb`, `x.y.test.ts`, `test__.py`. False:
`_test.go`, `test_.py`, `test_helper.go`, `a_Test.go`, `a_test.GO`,
`a-test.js`, `a.Test.js`, `test_a.rb`, `FooTest.java`, `widget_test.rs`,
`a_test.cs`, `a_test.kt`.

`correctionCompanionDirectory(addedDir, genesisDir)`: equal → true; else
the base of `addedDir` must be a test directory name and its parent must be
`genesisDir` or the parent of `genesisDir` (`path.Dir`, so a root-level
file's directory is `.` and its parent is `.` too).

`correctionAddedPathAdmissible(added, genesis)`: a test file name and
companion of the directory of at least one genesis path.

#### 4.13.2 Admission

`admitCorrectionScope(paths, genesis) ([]string, error)`:

1. `canonicalPaths(paths)` fails or differs from `paths` → `snapshot paths
   must be canonical`.
2. The same for genesis → `genesis snapshot paths must be canonical`.
3. Each path in order that is not a genesis path must be admissible → else
   `correction path %q is outside immutable genesis scope` (first offender).
4. Returns the added paths in input order; nil (not empty) when none. A
   refusal returns nil.

`correctionScopeRefused(paths, genesis)` = admission returned an error.

#### 4.13.3 Delivery scope

`(CompactState).CorrectionScopePaths() []string`: no
`CorrectionAddedPaths` → `GenesisPaths` itself (same backing array, nil when
nil); else `canonicalPaths(genesis ++ added)`, falling back to
`GenesisPaths` when that fails (for example an added path restating a
genesis path).

`compactCorrectionCandidateScope(state) ([]string, error)`: the delivery
scope; with correction attempts, each attempt's `Snapshot.Paths` is
re-admitted against `GenesisPaths` (first error returned unchanged) and
every added path not yet known is collected; none → the delivery scope
unchanged; else `canonicalPaths(scope ++ additions)`.

`validateCompactCorrectionAddedPaths(state) error`, first failure wins:

| Check | Error |
|---|---|
| no added paths | nil |
| canonical (sorted, unique, valid) | `compact correction added paths must be canonical` |
| at least one correction attempt or a non-nil `ActualCorrectionLines` | `compact correction added paths require a completed correction` |
| each path: not a genesis path | `compact correction added path %q is already inside the frozen genesis scope` |
| each path: admissible | `compact correction added path %q is not an admissible companion test path` |

All four functions are pure; none modifies its arguments.

### 4.14 Failure and cancellation

The whole unit is read-only: it never writes to the repository, the
authority store or a `CompactState`. A cancelled context or a failing Git
call aborts the pass and returns zero values (`RiskAssessment{}`, `("",
0)`, `0`) with an error; nothing is cached across calls, the worktree and
index are untouched, and a later pass recomputes from scratch. The shebang
probe kills and reaps its child on failure. Rename sizing failures never
fail `ChangedLines`; they only withdraw the credit. Correction-scope
refusals leave their inputs unchanged.

`candidate_relation.go` and `candidate_identity.go` must stay free of
mutation shapes: `candidate_readonly_guard_test.go` parses both files and
refuses a pointer receiver on, a field or variable of, or a parameter
typed `CompactState`, `Store` or `CompactStore`, and any call to an
`os`/`ioutil` write primitive.

## 5. Package variables and constants

| Name | Value |
|---|---|
| `LargeChangeLines`, `MaxCorrectionChangedLines` | 400, 200 |
| `processBoundaryScanByteLimit` (int64 var) | `8 << 20`; tests reassign it |
| `gitPathspecArgvBudget` (int var) | 26000; tests reassign it |
| `semanticSourceExtensions` | 4.4 |
| `processBoundaryPattern`, `processSpawnLine` | 4.8 |
| `dangerousSinkCatalog`, `yamlLoadCall`, `safeYAMLLoaderArg` | 4.9 |
| `correctionTestDirectoryNames`, `correctionJavaScriptTestConvention`, `correctionTestFileConventions` | 4.13.1 |

## 6. Seam

Lists built mechanically by type-checking the module (all packages, test
files included) and recording every identifier declared in a unit file and
used from a file outside the unit (105 before `rt_t4_contract_test.go`,
fields and methods counted individually; 68 of them have a production
user), and the reverse (35).

### 6.1 Identifiers the unit defines and others use

**Used by production code outside the unit**:

| Identifier | Used in |
|---|---|
| `RiskLow`, `RiskMedium`, `RiskHigh`, type `RiskLevel` | `internal/cli` (`review_assess.go`, `review_consent_contract.go`, `review_escalation.go`, `review_mode.go`, `review_start_contract.go`, `review_status_contract.go`, `review_facade.go`); `compact.go`, `compact_store.go`, `transaction.go`, `acknowledged_predecessor.go`, `receipt.go`, `target_status.go` |
| every `RiskReason…` code, every `Signal…` constant, types `RiskReasonCode`, `RiskSignal`, `RiskReason` (fields `Code`, `Signal`, `Path`, `OldMode`, `NewMode`) | `internal/cli/review_start_contract.go`, `review_consent_contract.go`, `review_mode.go`, `review_assess.go`, `review_escalation.go` (`RiskReasonLargeChange` and `RiskReasonNonExecutableOnly` only in `review_start_contract.go`; `SignalDangerousSink` only there; `SignalAgentEscalation`, `RiskReasonAgentEscalation` also `review_escalation.go`) |
| type `RiskAssessment` (fields `Level`, `ChangedLines`, `Reasons`, `DominantLens`) | `internal/cli` (`review_assess.go`, `review_consent_contract.go`, `review_escalation.go`, `review_facade.go`, `review_facade_new_lineage.go`, `review_mode.go`, `review_start_contract.go`); `acknowledged_predecessor.go` (`Level`) |
| `MaxCorrectionChangedLines` | `correction_plan_request.go` |
| type `DiffStat` and every field | `snapshot.go` (builds the stats) |
| `CorrectionBudget(originalChangedLines int) (int, error)` | `internal/cli/review_facade.go`, `review_start_contract.go`; `compact.go` |
| `CompactCorrectionBudget(originalChangedLines int) (int, error)` | `internal/cli/review_start_contract.go`; `compact.go` |
| `ReviewLensFor(name string) (string, bool)` | `internal/cli/review_escalation.go` |
| `SelectReviewLenses(assessment RiskAssessment, focus string) ([]string, error)`, `SelectAgentReviewLenses(assessment RiskAssessment, lenses []string) ([]string, error)` | `internal/cli/review_facade.go` |
| `(SnapshotBuilder).AssessSnapshotRisk(ctx context.Context, snapshot Snapshot) (RiskAssessment, error)` | `internal/cli/review_assess.go`, `review_facade.go`; `acknowledged_predecessor.go` |
| `(SnapshotBuilder).ChangedLines(ctx context.Context, snapshot Snapshot) (int, error)` | `internal/cli/review_last_event_closure.go`, `review_provider_roles.go`; `compact_recovered_evidence.go`, `compact_store.go`, `snapshot.go` |
| `(SnapshotBuilder).ClassifySnapshotRisk(ctx context.Context, snapshot Snapshot) (RiskLevel, int, error)` | `compact_store.go` |
| `normalizeLogicalPath(value string) (string, error)` | `artifact_admission.go`, `compact.go`, `snapshot.go`, `targeted_validation_request.go` |
| `frozenRenamePairs(ctx context.Context, repo string, isolation []string, baseTree, candidateTree string) (pairs map[string]renamePairInfo, degraded bool)`, type `renamePairInfo` (field `partner`) | `frozen_candidate_context.go` |
| `admitCorrectionScope(paths, genesis []string) ([]string, error)` | `compact.go`, `snapshot.go`, `targeted_validation_request.go` |
| `correctionScopeRefused(paths, genesis []string) bool` | `compact_store.go`, `target_status.go`, `targeted_validation_request.go` |
| `compactCorrectionCandidateScope(state CompactState) ([]string, error)`, `validateCompactCorrectionAddedPaths(state CompactState) error` | `compact.go` |
| `(CompactState).CorrectionScopePaths() []string` | `target_status.go` |
| type `CandidateRelation` | `internal/cli/review.go`; `gate.go` |

**Package variables tests reassign**: `processBoundaryScanByteLimit`
(`risk_spawn_signal_test.go`, `risk_test.go`, the T4 contract test),
`gitPathspecArgvBudget` (`risk_argv_batching_test.go`, the T4 contract
test). Both must stay assignable package variables of those types.

**Used only by existing tests**: `LargeChangeLines`, type `RiskInput` and
its fields, `ClassifyRisk(input RiskInput) (RiskLevel, error)`,
`CountChangedLines(stats []DiffStat) (int, error)`, `renamePairInfo`
fields `additions`, `deletions`, `treeBlob` and its fields `path`, `oid`,
`size`, and:

```go
func (builder SnapshotBuilder) activePassiveContentPaths(ctx context.Context, snapshot Snapshot, stats []DiffStat) (map[string]struct{}, error)
func batchBlobContents(ctx context.Context, repo string, oids []string, outputLimit int) (map[string][]byte, error)
func batchLiteralPathspecs(logicalPaths []string, prefixLength int) [][]string
func catFileBatchRecordBytes(oid string, size int64) int64
func correctionAddedPathAdmissible(added string, genesis []string) bool
func correctionTestFileName(base string) bool
func dangerousSinkLine(logicalPath, line string) bool
func deriveSemanticRiskSignals(stats []DiffStat) []RiskSignal
func deriveSnapshotRiskReasons(stats []DiffStat, activeContent map[string]struct{}) []RiskReason
func hotPathRiskSignals(logicalPath string) []RiskSignal
func isCommentOnlySourceLine(logicalPath, line string) bool
func isConfigurationReviewPath(logicalPath string) bool
func isNativeReviewAuthorityPath(logicalPath string) bool
func isPassiveContentCandidatePath(logicalPath string) bool
func isPassiveContentCandidateStat(stat DiffStat) bool
func isPassiveDocumentContent(logicalPath string, content []byte) bool
func isStaticMDXDocument(content []byte) bool
func isTestRiskPath(logicalPath string) bool
func riskLevelFromReasons(reasons []RiskReason) RiskLevel
func riskSignalsFromReasons(reasons []RiskReason) []RiskSignal
func treeBlobSizes(ctx context.Context, repo, tree string, paths []string) ([]treeBlob, error)
```

**Additionally used by `rt_t4_contract_test.go`**: the seven
`ShadowRelation…` constants, type `ShadowRelation` (alias), type
`CandidateIdentity` (field names, types and empty tags read by
reflection), `processBoundaryPattern`, `processSpawnLine`,
`semanticSourceExtensions`, `dangerousSinkCatalog` (fields `name`,
`extensions`, `expression`), `yamlLoadCall`, `safeYAMLLoaderArg`,
`correctionTestDirectoryNames`, `correctionTestFileConventions` (fields
`prefixes`, `suffixes`), type `commentSyntax` and its four constants,
and:

```go
func asciiLower(value string) string
func canonicalRiskReasons(reasons []RiskReason) []RiskReason
func commentSyntaxFor(logicalPath string) commentSyntax
func correctionCompanionDirectory(addedDir, genesisDir string) bool
func executableModeChanged(oldMode, newMode string) bool
func gitArgvPrefixLength(repo string, fixedArgs ...string) int
func hasExcludedRiskSegment(logicalPath string) bool
func hasInterpreterDirective(content []byte) bool
func hasPassiveImageSignature(content []byte) bool
func hasUnsafeYAMLLoad(line string) bool
func isContentScanEligible(stat DiffStat) bool
func isEmptyContentStat(stat DiffStat) bool
func isInspectableStat(stat DiffStat) bool
func isOperationalMarkdownPath(logicalPath string) bool
func isPassiveDocumentExtension(logicalPath string) bool
func isPassiveImageExtension(logicalPath string) bool
func isRegularNonExecutableGitMode(mode string) bool
func isSemanticRiskEligible(stat DiffStat) bool
func isServiceTokenReviewPath(logicalPath string) bool
func isShellReviewPath(logicalPath string) bool
func removeFallbackRiskReasons(reasons []RiskReason) []RiskReason
func stripMarkdownCodeSpans(value string) string
func trimLeadingJavaScriptBlockComments(value string) string
```

The test compares `dangerousSinkCatalog` entries by `expression.String()`,
so every expression must be compiled from exactly the source string of
4.9, and `processSpawnLine.String()` must equal `"(?i)" +
processBoundaryPattern`.

Every other name declared in the unit (`reviewFocusLens`, `touchesHotPath`,
`isLargeAuthorityChange`, `isCountedAuthorityStat`, `hasHighSignal`,
`validRiskSignal`, `fallbackRiskReason`, `canonicalRiskSignals`,
`stripSemanticPathExtension`, `hasAdjacentServiceTokenTokens`,
`processBoundaryRiskReasons`, `probeShebang`, `renameAwareSavings`,
`detectRenamePairs`, `startsJavaScriptKeyword`, `exactBacktickRunIndex`,
`escapedBacktick`, `sink`, `correctionTestDirectoryName`,
`correctionJavaScriptTestConvention`, type `correctionTestFileConvention`,
type `dangerousSinkPattern`) is internal to the unit, subject to the
deadcode rule.

### 6.2 Identifiers the unit uses from the rest of the package (35)

Types and fields: `CompactState` (`GenesisPaths`, `CorrectionAddedPaths`,
`CorrectionAttempts`, `ActualCorrectionLines`), `CompactCorrectionAttempt`
(`Snapshot`), `Snapshot` (`BaseTree`, `CandidateTree`, `Paths`),
`SnapshotBuilder` (methods `DiffStats`, `repositoryRoot`),
`GitCommandError` (`ExitCode`), `GitOutputLimitError`.

Constants and variables: `LensRisk`, `LensResilience`, `LensReadability`,
`LensReliability`, `supportedLenses`, `LocalGitCommandTimeout`,
`gitCommandContext`, `gitCommandWaitDelay`, `gitProcessTreeStarter`.

Functions: `canonicalPaths`, `equalStrings`, `stringIndex`,
`isGeneratedGoldenPath`, `isolatedImmutableTreeGit`, `literalPathspec`,
`runGit`, `runGitCaptured`, `runGitIsolated`,
`sanitizedGitEnvironmentForRun`.

### 6.3 File names

Keep the five names: `.refusal-ratchet-baseline.txt` and
`.deadcode-baseline.txt` key entries by file path,
`candidate_readonly_guard_test.go` opens `candidate_relation.go` and
`candidate_identity.go` by name, and the partition plan names all five. No
build tags.

### 6.4 Names declared by test files

The same list as section 6.4 of `docs/specs/go/reviewtransaction-t14.md`
(one package, one list): every `Test…` name, every name starting with
`contractT` (now including `contractT4…`), and the helper names listed
there. Non-test code must not declare any of them. The tests in this
unit's area declare `sortTreeBlobsForTest`, `buildIssue1438Wrapper`,
`paddedPolicyModule`, `assertProcessBoundaryMedium`,
`assertProcessBoundaryHigh`, `reviewAuthorityPaths`,
`assertNameOnlyMedium`, `coverageCorrectionFixture`, `buildCoverageFix`,
`passingCoverageValidation`, `validCompactSnapshot`,
`pureMoveSnapshotForAgreement`, type `candidateFile`,
`assessUntrackedCandidate`, `promotedCandidateFiles`; the T4 contract test
reuses `initSnapshotRepo`, `writeSnapshotFile`, `gitSnapshot` and
`requireSnapshotGit`.

### 6.5 Source-scanning tests and baselines

- **Deadcode ratchet** (`.deadcode-baseline.txt`): one entry,
  `internal/reviewtransaction/risk.go	deriveSemanticRiskSignals` (only
  tests call it). Keep that function in `risk.go` under that name; every
  other function must stay reachable from `cmd/lsh` as the tool sees it.
- **Refusal ratchet** (`.refusal-ratchet-baseline.txt`). Frozen today in
  `risk.go` (each needs a site with exactly this literal in this file):
  `duplicate diff stat path %q`, `invalid logical path %q`, `logical path
  is not canonical: %q`, `negative diff stat for %q`, `original changed
  lines cannot be negative`, `review tier %q is not explained by its
  reasons (%q)`, `unknown risk signal %q`, `unsupported dominant review
  lens %q for risk %q`, `unsupported review focus %q`, `unsupported review
  risk %q`. No frozen entry for the other four files.

  By-design markers today (`// refusal:by-design <shape>: <reason>`):
  - `risk.go`, world-action, trailing on the line: the four
    `SelectAgentReviewLenses` refusals; `read immutable passive candidate
    %q: blob is absent from tree inventory`; the four `cat-file` parse
    refusals (`truncated … header`, `unexpected … header`, `invalid …
    content`, `unexpected trailing …`); `unexpected rename-aware diff
    stat %q`, `truncated rename-aware diff stat %q`;
  - `correction_scope.go`, on the line above: world-action for `snapshot
    paths must be canonical`, `genesis snapshot paths must be canonical`
    and the four `validateCompactCorrectionAddedPaths` refusals;
    operator-knowledge for `correction path %q is outside immutable
    genesis scope`.

  Messages built with `%w` are outside the ratchet.
- **Read-only guard**: `candidate_readonly_guard_test.go` (section 4.14).
  `shadow_readonly_guard_test.go`, which provides the scanner, is one of
  the compatibility tests that stay untouched.
- **Named continuations and retired-name scans**: the unit's literals name
  no `lsh` command and none of the forbidden names; keep it so.
- `internal/gofmtcheck` requires gofmt-clean files.

## 7. Dependencies on other packages

| Package | Used for |
|---|---|
| standard library | `bufio`, `bytes`, `context`, `errors`, `fmt`, `io`, `path`, `regexp`, `sort`, `strconv`, `strings`, `unicode/utf8` |

## 8. Tests

Existing tests around the unit: `risk_test.go`, `risk_gated_test.go`,
`risk_dangerous_sink_test.go`, `risk_empty_content_test.go`,
`risk_argv_batching_test.go`, `risk_spawn_signal_test.go`,
`compact_correction_added_path_test.go`, `compact_floor_two_budget_test.go`,
`candidate_readonly_guard_test.go`, `frozen_candidate_context_test.go`
(rename agreement), and in `internal/cli` the assess, START-contract,
consent, escalation, process-boundary and correction tests (including
`review_committed_correction_pinned_base_test.go` and
`review_committed_base_diff_correction_test.go`, which add a companion
`candidate_test.go`).

Added: `internal/reviewtransaction/rt_t4_contract_test.go` (22 tests,
`TestContractT4…`). It pins every constant and vocabulary string, the
alias and the identity struct shape, the source extension set, the spawn
pattern, the correction directory and convention tables, the full sink
catalog (names, extensions, expression strings) and the YAML helper
expressions; the reason and assessment JSON; every lens-selection outcome
and error; `ClassifyRisk` outcomes and error order; `riskLevelFromReasons`;
counting, both budget formulas and their errors; `normalizeLogicalPath`;
every path predicate of 4.4 with positive and negative examples; the stat
gates; reason derivation including fallback order, golden handling,
dedupe by code and signal, fallback removal and signal canonicalization;
passive content proof, MDX rules, code spans and comment trimming; spawn
line matches and non-matches; a positive line for every sink, gating by
extension, test path and comment, and the YAML loader rule; the comment
syntax table; argv batching and record framing; the correction-scope
conventions, companion directories, admission, delivery scope, candidate
scope and added-path validation; six end-to-end assessments on a real
repository (multi-reason dedupe, whole-file shebang grep, a blank
interpreter, a deletion, a low tier, the scan-limit short-circuit);
cancelled and failed passes leaving the worktree unchanged; rename pairs,
degradation and the rename credit; and `batchBlobContents` /
`treeBlobSizes` results and errors.

### Not pinned by a test

- The `review tier … is not explained by its reasons` refusal: the two
  derivations agree for every input the classifier can build.
- `read immutable passive candidate %q: blob is absent from tree
  inventory`, the truncated and invalid `cat-file` content refusals, the
  trailing-output refusal and `parse source blob size`: they need
  contradictory Git output.
- `detectRenamePairs` protocol refusals and number-parse errors (they are
  swallowed into a degraded result anyway).
- The diff-scan fail-closed branches for an unattributable `diff --git`
  header (a path containing ` b/`) — `risk_spawn_signal_test.go`
  covers only the output-limit branch.
- `probeShebang` start, read and timeout failures, and the 256-byte cap.
- The exact argv `git grep` and `git diff` receive (presentation-pinning
  flags are covered behaviorally by `TestProcessBoundaryDiffScanIgnoresUserDiffPresentation`).
- `CandidateRelation` values' use in gate verdicts (owned by `gate.go`).

## 9. Defects and oddities (pinned as-is)

1. **One reason per code and signal**: `canonicalRiskReasons` keeps only
   the reason with the smallest path for each (code, signal), so a
   multi-file finding names one file only.
2. **The shebang grep matches any line**: in content-scan-eligible files
   the candidate-tree `git grep ^#!` flags a `#!` at the start of any line
   (`notes.txt` with `#!` on line 2 is high), while the passive-document
   check and the extensionless probe look only at the first line.
3. **The scan limit discards everything**: crossing
   `processBoundaryScanByteLimit` returns a single `process_scan_limit`
   reason and drops process, sink and shebang reasons found so far.
4. **`Generated` counts as changed lines** and only removes the stat from
   the inspectable gates (name and content scans); it still takes part in
   hot-path, executable-mode, passive and fallback decisions.
5. **Extensionless files are probed only by first-line shebang**, and
   only when the new mode is `100644`/`100755`; a test-path or excluded
   extensionless file is probed too (the probe ignores both gates), while
   `Makefile`/`Dockerfile` are content-scanned instead.
6. **Hot-path tokens apply to documentation**: `docs/auth.md` is high,
   although names are otherwise kept out of docs.
7. **`executable_mode` ignores golden exclusion** and is emitted for
   generated golden files.
8. **`unsafe YAML Python` misses `yaml.unsafe_load (`** with white space
   before the parenthesis, and an unbalanced `yaml.load(` whose remaining
   text names a safe loader counts as safe, despite the intent that
   unbalanced calls stay unsafe.
9. **`$x->unserialize(…)` and `md5(password)` in Rust are sinks**: the
   PHP rule excludes only `.` and word characters before the call, and the
   weak-hash rule is language-blind inside its extension list.
10. **A `test/` directory is not a test file** for risk (`x/test/a.go`
    still reports sinks), while it is a valid companion directory for
    correction scope.
11. **Lower-casing differs by table**: some tables use ASCII-only lowering,
    others `strings.ToLower`; correction conventions are case-sensitive
    while their directory names are not.
12. **`CorrectionScopePaths` aliases `GenesisPaths`** when nothing was
    added, and silently falls back to genesis when the union cannot be
    canonicalized.
13. **`admitCorrectionScope` returns nil, not an empty slice**, when
    nothing was added; `canonicalRiskReasons` and the signal helpers return
    empty non-nil slices.
14. **Unused vocabulary**: `SignalUpdate`, `SignalDataExposure`,
    `SignalDataLoss`, `RiskReasonLargeChange`, `RiskReasonAgentEscalation`
    and `DominantLens` are never derived; the seven `ShadowRelation…`
    constants and `CandidateIdentity` have no user outside tests;
    `deriveSemanticRiskSignals` is reachable only from tests.
15. **`ClassifyRisk` refuses `agent_escalation`** although it is a declared
    signal; the CLI adds that reason after classification.
16. **`ClassifySnapshotRisk` and `ChangedLines` can disagree**: the first
    counts a pure move as delete plus add, the second credits the rename.
17. **Absent-side mode `""` and `000000` are treated alike** for passive
    proof, but `executableModeChanged` treats `""` as unknown and
    `000000` as a real mode.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/cli/review_committed_base_diff_correction_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/cli/review_committed_correction_pinned_base_test.go` | deleted; covered by `internal/cli/cli_c1_contract_test.go`, `internal/cli/cli_c2_contract_test.go`, `internal/cli/cli_c3_contract_test.go`, `internal/cli/cli_c4_contract_test.go` and 11 more in `internal/cli/` |
| `internal/reviewtransaction/candidate_readonly_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/reviewtransaction/candidate_files_readonly_test.go`, `internal/reviewtransaction/compact_testfixtures_test.go`, `internal/reviewtransaction/compat_causality_test.go`, `internal/reviewtransaction/compat_correction_budget_test.go` and 45 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_correction_added_path_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/compact_floor_two_budget_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/frozen_candidate_context_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/risk_argv_batching_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/risk_dangerous_sink_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/risk_empty_content_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/risk_gated_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/risk_test.go` | deleted; covered by `internal/reviewtransaction/rt_t10_contract_test.go`, `internal/reviewtransaction/rt_t11_contract_test.go`, `internal/reviewtransaction/rt_t12_contract_test.go`, `internal/reviewtransaction/rt_t13_contract_test.go` and 10 more in `internal/reviewtransaction/` |
| `internal/reviewtransaction/shadow_readonly_guard_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/reviewtransaction/candidate_files_readonly_test.go`, `internal/reviewtransaction/compact_testfixtures_test.go`, `internal/reviewtransaction/compat_causality_test.go`, `internal/reviewtransaction/compat_correction_budget_test.go` and 45 more in `internal/reviewtransaction/` |

It also names 1 test function that no longer exists, removed with the deleted files or renamed by the rewrite: `TestData`.
