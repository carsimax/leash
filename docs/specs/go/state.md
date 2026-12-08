# Package `internal/state` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/state`

Source files today: `home.go`, `state.go`, `manifest.go`. Package name `state`.

## 1. Purpose

The package owns three files in lsh's state folder and nothing else:

| File | What it is | Used in production |
|---|---|---|
| `state.json` | The install state: which agents and components the user installed, their model choices, the review switch and a few timestamps. One JSON object. | Yes, by every command. Existing installations have this file. |
| `managed-assets.manifest.json` | A manifest of managed resources with a bundle digest. | No. Only this package's tests call the functions (they are listed in `.deadcode-baseline.txt`). |
| `managed-assets.journal` | An append-only log, one JSON object per line, capped at 1 MiB. | No, same as above. |

It also decides where the state folder is (`~/.lsh`, or the folder named by the
`LSH_HOME` environment variable).

The package never resolves the home directory. Every function takes it as a
`homeDir string` argument; callers pass the result of `os.UserHomeDir()`.

The package takes **no lock** and keeps no in-memory cache. Callers that need
read-modify-write safety wrap their calls in `internal/statecoord.WithLock`,
which locks the sibling file `state.json.lock`; that lock file is not created,
read or removed here.

`state.json` has **no schema version field**. Compatibility with files written
by older releases is by field: unknown keys are ignored, missing keys read as
zero values, and a handful of retired keys and values get the special handling
in section 3. Nothing is migrated on disk when a file is read.

Dependencies: standard library, `internal/components/filemerge`
(`WriteFileAtomic`, see `docs/specs/go/filemerge.md` sections 3.1 and 3.2),
`internal/model` (the ID types `ComponentID`, `SkillID`, `PresetID`,
`SDDModeID`, the `Selection` struct and the component constants).

### Importers and the identifiers they use

Counts include test files.

| Identifier | Uses | Importing packages |
|---|---|---|
| `Write` | 162 | `internal/agents`, `app`, `cli`, `components/uninstall`, `tui`, `update`, `update/upgrade` |
| `InstallState` (type, keyed literals, every field) | 157 | same seven |
| `Read` | 101 | `agents`, `app`, `cli`, `components/uninstall`, `tui`, `update` |
| `Path` | 72 | `agents`, `app`, `cli`, `components/uninstall`, `statecoord`, `update/upgrade` |
| `ClaudePhaseAssignmentState` | 21 | `app`, `cli`, `tui` |
| `HomeEnv` | 11 | `app`, `cli`, `components/retired` |
| `WriteReconciled` | 7 | `app`, `cli`, `update` |
| `BackupsDir` | 5 | `app`, `cli` |
| `OrchestratorModeFullDelegation` | 3 | `cli` |
| `Dir` | 2 | `cli`, `components/retired` |
| `ValidateHomeEnv` | 1 | `app` (startup) |
| `MergeAgents` | 1 | `cli` |
| `KnownComponentIDs` | 2 | this package's external parity test only |
| methods `SetSelection` | 3 | `app`, `cli` |
| methods `RestoreSelection`, `EffectiveOrchestratorMode` | 1 each | `cli` |
| methods `ListsComponent`, `DropRetiredComponents` | 2 each | `cli` |
| field `PersonaPresent` read directly | 1 | `cli` (sync validation) |
| `IsRetiredComponent`, `StateDirName`, and the whole manifest and journal family | 0 | none |

How importers depend on behavior beyond signatures:

- Several callers test the error of `Read` with `os.IsNotExist(err)` (which
  does not unwrap) and others with `errors.Is(err, os.ErrNotExist)`. `Read`
  must therefore return the file-system error itself for a missing file.
- `internal/statecoord` derives its lock path as `state.Path(home) + ".lock"`.
- `internal/app` calls `state.BackupsDir("")` when `LSH_HOME` is set, relying
  on the override ignoring the home argument.
- Callers build `InstallState` with keyed literals and compare values with
  `reflect.DeepEqual`; field names, types and order must not change.

## 2. Exported API

```go
const HomeEnv = "LSH_HOME"
const StateDirName = ".lsh"
const ManifestSchema = "lsh.managed-assets/v1"
const OrchestratorModeFullDelegation = "full-delegation"

func Dir(homeDir string) string
func BackupsDir(homeDir string) string
func ValidateHomeEnv() error
func Path(homeDir string) string

type ClaudePhaseAssignmentState struct {
	Model  string `json:"model"`
	Effort string `json:"effort,omitempty"`
}

type InstallState struct {
	InstalledAgents          []string                              `json:"installed_agents"`
	InstalledBinaryVersion   string                                `json:"installed_binary_version,omitempty"`
	ManagedAssetDigest       string                                `json:"managed_asset_digest,omitempty"`
	SelectionConfigured      bool                                  `json:"selection_configured,omitempty"`
	Components               []model.ComponentID                   `json:"components,omitempty"`
	Skills                   []model.SkillID                       `json:"skills,omitempty"`
	Preset                   model.PresetID                        `json:"preset,omitempty"`
	SDDMode                  model.SDDModeID                       `json:"sdd_mode,omitempty"`
	StrictTDD                bool                                  `json:"-"`
	CommunityTools           []string                              `json:"community_tools,omitempty"`
	CommunityToolsConfigured bool                                  `json:"community_tools_configured,omitempty"`
	ClaudeModelAssignments   map[string]string                     `json:"claude_model_assignments,omitempty"`
	ClaudePhaseAssignments   map[string]ClaudePhaseAssignmentState `json:"claude_phase_assignments,omitempty"`
	Persona                  string                                `json:"persona,omitempty"`
	PersonaPresent           bool                                  `json:"-"`
	LastUpdateCheck          *time.Time                            `json:"last_update_check,omitempty"`
	PendingSync              bool                                  `json:"pending_sync,omitempty"`
	RDDMode                  string                                `json:"rdd_mode,omitempty"`
	OrchestratorMode         string                                `json:"orchestrator_mode,omitempty"`
	RDDModeRecordedAt        *time.Time                            `json:"rdd_mode_recorded_at,omitempty"`
	LastSyncedAt             *time.Time                            `json:"last_synced_at,omitempty"`
}

func (s *InstallState) UnmarshalJSON(data []byte) error
func (s *InstallState) SetSelection(selection model.Selection)
func (s InstallState) RestoreSelection(selection *model.Selection)
func (s InstallState) ListsComponent(id model.ComponentID) bool
func (s *InstallState) DropRetiredComponents()
func (s InstallState) EffectiveOrchestratorMode() string

func Read(homeDir string) (InstallState, error)
func Write(homeDir string, s InstallState) error
func WriteReconciled(homeDir string, s InstallState) error
func MergeAgents(existing InstallState, newAgents []string) InstallState
func KnownComponentIDs() []model.ComponentID
func IsRetiredComponent(id model.ComponentID) bool

// Managed-assets manifest and journal
type Producer struct {
	BinaryVersion string `json:"binary_version"`
	Commit        string `json:"commit"`
}
type BundleDigest struct {
	Algo   string `json:"algo"`
	Digest string `json:"digest"`
}
type ExtentKind string
const (
	ExtentFull        ExtentKind = "full"
	ExtentMarkerBlock ExtentKind = "marker-block"
)
type Ownership string
const (
	OwnershipManaged Ownership = "managed"
	OwnershipUser    Ownership = "user"
)
type OwnedExtent struct {
	Kind      ExtentKind `json:"kind"`
	MarkerID  string     `json:"marker_id,omitempty"`
	Start     int        `json:"start,omitempty"`
	End       int        `json:"end,omitempty"`
	Ownership Ownership  `json:"ownership"`
}
type ManifestResource struct {
	ID          string      `json:"id"`
	Adapter     string      `json:"adapter"`
	Target      string      `json:"target"`
	OwnedExtent OwnedExtent `json:"owned_extent"`
	Desired     string      `json:"desired"`
	Observed    string      `json:"observed,omitempty"`
}
type Manifest struct {
	Schema    string             `json:"schema"`
	Producer  Producer           `json:"producer"`
	Bundle    BundleDigest       `json:"bundle"`
	Resources []ManifestResource `json:"resources"`
}
type JournalEntry struct {
	TS       string `json:"ts"`
	Op       string `json:"op"`
	RunID    string `json:"run_id"`
	Resource string `json:"resource,omitempty"`
}
const (
	OpIntent    = "intent"
	OpComplete  = "complete"
	OpTruncated = "truncated"
)

func ManifestPath(homeDir string) string
func JournalPath(homeDir string) string
func ReadManifest(homeDir string) (Manifest, error)
func WriteManifestAtomic(homeDir string, m Manifest) error
func ComputeBundleDigest(m Manifest) string
func (m Manifest) WithBundleDigest() Manifest
func AppendJournal(homeDir, op, runID, resource string) error
func ReadJournal(homeDir string) ([]JournalEntry, error)
```

Constraints on shape:

- Receivers are as shown. Tests call `RestoreSelection`, `ListsComponent` and
  `EffectiveOrchestratorMode` on composite literals, so those stay value
  receivers; `WithBundleDigest` too.
- `InstallState` has a custom `UnmarshalJSON` and **no** custom `MarshalJSON`;
  `json.Marshal` of the struct must give the tagged fields only.
- `OpIntent`, `OpComplete`, `OpTruncated`, `HomeEnv`, `StateDirName`,
  `ManifestSchema`, `OrchestratorModeFullDelegation` are untyped string
  constants.
- `BundleDigest` and `JournalEntry` must stay comparable with `==`.

### Unexported identifiers the package's own tests use (must exist, same shape)

| Identifier | Shape | Used by |
|---|---|---|
| `stateDir` | untyped string constant `".lsh"` | `state_test.go` joins it to a home directory |
| `journalCapBytes` | untyped integer constant `1 << 20` (1048576) | `manifest_test.go` compares it with an `int64` size |

### Names declared by test files (do not reuse in non-test code)

In `package state` (internal tests): `fullyPopulatedInstallState`, `contains`,
`findSub`, and every `Test…` name listed in section 5.

In `package state_test` (external tests; cannot clash with production code,
listed so new test files avoid them): `legacyComponentIDs`, `assertParity`,
`parityErrors`, `updateStateGolden`, `updateStateFixtures`, `compatDir`,
`isolateHome`, `compatFixtures`, `quoteList`, `renderTime`, `renderStringMap`,
`renderPhaseMap`, `renderInstallState`, `renderDecodeError`, `indentBytes`,
`placeFixture`, `renderStateFixtures`, `renderManifest`,
`renderManifestFixtures`, `renderJournalFixtures`, `firstDifference`,
`currentStates`, `currentManifest`, `journalTimestamp`, `processUmask`,
`mustWriteFile`, `mustReadFile`, `journalLine`, `jsonEscape`.

## 3. Behavior

### 3.1 Locating the state folder

`Dir(homeDir)`:

- If the environment variable `LSH_HOME` is non-empty **and** an absolute
  path, the result is that value lexically cleaned (`filepath.Clean`:
  duplicate separators, `.` and `..` segments and a trailing separator are
  removed). `homeDir` is ignored, even when empty.
- Otherwise the result is `filepath.Join(homeDir, ".lsh")`. A relative or
  empty `homeDir` gives a relative result (`Dir("")` is `.lsh`).
- A relative `LSH_HOME` (including `.` and `~/x`; no tilde expansion) is
  silently ignored here. Rejecting it is `ValidateHomeEnv`'s job.
- The environment is read on every call. Nothing is created or checked on
  disk.

| `LSH_HOME` | `homeDir` | `Dir` |
|---|---|---|
| unset or empty | `/h/user` | `/h/user/.lsh` |
| unset | `/h/user/../other/` | `/h/other/.lsh` |
| unset | `` | `.lsh` |
| `/opt//x/../lsh-home/` | anything | `/opt/lsh-home` |
| `rel/dir`, `.`, `~/x` | `/h/user` | `/h/user/.lsh` |

Derived paths, all `filepath.Join(Dir(homeDir), name)`:

| Function | Name |
|---|---|
| `BackupsDir` | `backups` |
| `Path` | `state.json` |
| `ManifestPath` | `managed-assets.manifest.json` |
| `JournalPath` | `managed-assets.journal` |

`ValidateHomeEnv()` returns nil when `LSH_HOME` is empty or absolute, and
otherwise the error `LSH_HOME must be an absolute path, got "<value>"` (the
value quoted as Go's `%q` does; the variable name comes from `HomeEnv`). No
trimming: a value with a leading space is relative and is rejected.

### 3.2 `Read(homeDir)`

1. Read the whole file at `Path(homeDir)`. On failure return the zero
   `InstallState` and the error from the file system **unwrapped** (a
   `*fs.PathError`; for a missing file `os.IsNotExist(err)` and
   `errors.Is(err, fs.ErrNotExist)` are both true). Nothing is created.
2. Decode the bytes as described in 3.3. On failure return the zero state and
   the decode error unchanged.
3. Filter `Components` to the known set (3.4).
4. Return the state. The file is never rewritten, touched or locked by a
   read; all upgrade handling is in memory.

Defined outcomes for file content (each has a fixture, see section 5):

| Content | Result |
|---|---|
| missing file | file-system "not exist" error |
| a directory at the path | error |
| zero bytes, truncated JSON, text that is not JSON, a UTF-8 byte-order mark before `{` | JSON syntax error |
| a second JSON value after the object (`{} {}`, `{…} null`) | JSON syntax error |
| top-level array, string or number | JSON type error |
| top-level `null`, with or without surrounding whitespace | the null error in 3.3 |
| `{}` | zero state, `PersonaPresent` false, nil slices and maps |
| object with unknown keys | unknown keys ignored, at any depth |
| a known key with the wrong JSON type | JSON type error (nothing is partially returned) |
| a known key with value `null` | that field keeps its zero value (nil slice, nil map, nil pointer, empty string, false) |
| leading or trailing whitespace, CRLF line ends, no trailing newline | accepted |

### 3.3 Decoding an install state (`UnmarshalJSON`)

The decoder accepts one JSON document and applies these rules. Where the text
says "standard rules" it means what Go's `encoding/json` does for a struct
with the tags in section 2, which the compatibility fixtures pin:

- **Key matching is case-insensitive for tagged fields** (`"RDD_MODE"` fills
  `RDDMode`), with exact matches preferred. JSON string escapes in keys are
  resolved first.
- **Duplicate keys: the last one wins.**
- Unknown keys are ignored.
- Times are RFC 3339 strings, with optional fractional seconds and any UTC
  offset; the offset is kept in the decoded value. Anything else is an error.
- An empty JSON array decodes to an empty non-nil slice, `null` to nil; an
  empty object to an empty non-nil map.

On top of the standard rules:

1. **`null` document.** If the document is the JSON value `null`, fail with
   exactly:
   `state file must contain a JSON object, not null; restore a valid state file from a backup that keeps your intended persona and installation settings, then retry`
   The message must not suggest replacing the file with `{}`.
2. **Persona key guard** (top-level keys only, in document order, after
   resolving escapes). For each key that equals `persona` under Unicode
   case folding (`strings.EqualFold`; this includes `Persona`, `PERSONA` and
   the spelling with U+017F LATIN SMALL LETTER LONG S in place of `s`):
   - if the key is not exactly `persona`, fail with
     `state file key "<key>" must be spelled "persona"; rename it and retry`
     (`<key>` is the decoded key, quoted with `%q`);
   - if it is exactly `persona` and one was already seen, fail with
     `state file has duplicate "persona" keys; keep exactly one and retry`.
   The first offending key decides the message. `persona` keys nested inside
   other values are not looked at.
3. **Order of checks.** A syntax or type error from the standard decode is
   reported before rule 1 and rule 2 (`{"persona":1,"persona":2}` is a type
   error, not a duplicate error). Rules 1 and 2 run before the receiver is
   changed.
4. **`PersonaPresent`** is set to true when the top-level key `persona` exists,
   whatever its value (`"persona": null` and `"persona": ""` both give
   `Persona == ""`, `PersonaPresent == true`), and to false otherwise.
5. **`StrictTDD`** is filled from the top-level key spelled exactly
   `strict_tdd` (case-sensitive after resolving escapes; with duplicates the
   last wins). `true` and `false` are taken as is, `null` leaves false, any
   other type is an error. `Strict_TDD` and `StrictTDD` are unknown keys.
6. **The receiver is replaced, not merged**: every field absent from the
   document is reset to its zero value, including `StrictTDD` and
   `PersonaPresent`.
7. On an error from the standard decode or from rules 1 and 2, the receiver is
   left unchanged. After an error in rule 5 the receiver's content is
   unspecified (today it has already been replaced); callers discard it.

No value is validated or normalized: `Persona` values `gentleman` and
`custom`, `OrchestratorMode` values `organic` or anything else, unknown agent
names, unknown skills, any `rdd_mode` string and any preset are stored as
read. Interpreting them is the callers' job.

### 3.4 Known and retired components

`KnownComponentIDs()` returns a new slice on every call, in this order:
`engram`, `sdd`, `skills`, `persona`, `permissions`, `gga`, `context7`
(`model.ComponentEngram`, `ComponentSDD`, `ComponentSkills`,
`ComponentPersona`, `ComponentPermission`, `ComponentGGA`,
`ComponentContext7`). It must be a literal list: importing `internal/catalog`
here would create an import cycle through catalog's tests. A parity test
checks that it is exactly the catalog's components plus the three legacy IDs
`sdd`, `gga`, `context7`.

`Read` (and only `Read`, not `UnmarshalJSON`) filters `Components`:

- nil stays nil;
- otherwise the result is a new non-nil slice holding the entries that are in
  the known set, in their original order, duplicates kept. It can be empty.
- Matching is exact (`ENGRAM` and ` engram` are dropped).

`IsRetiredComponent(id)` is true for exactly `gga` and `context7`.

Three groups result:

| Component IDs | Kept by `Read` | Passed on by `SetSelection` / `RestoreSelection` |
|---|---|---|
| `engram`, `skills`, `persona`, `permissions` | yes | yes |
| `sdd` (legacy) | yes | no |
| `gga`, `context7` (retired; kept so a one-time cleanup can see them) | yes | no |
| anything else (`theme`, `claude-theme`, `opencode-gentle-logo`, …) | no | yes, if it reaches the method (they do not filter unknown IDs) |

### 3.5 Selection helpers

`(*InstallState).SetSelection(selection)` changes exactly five things and
leaves every other field alone:

- `SelectionConfigured = true`;
- `Components` = the selection's components without `sdd`, `gga` and
  `context7`, order and duplicates kept; **nil** when none remain;
- `Skills` = a copy of the selection's skills (nil when the selection has
  none, including an empty non-nil slice);
- `Preset` = the selection's preset;
- `SDDMode = ""` and `StrictTDD = false`, whatever the selection says.

The selection's agents, persona, model assignments and community tools are
not read.

`(InstallState).RestoreSelection(selection *model.Selection)`:

- does nothing when `SelectionConfigured` is false;
- otherwise sets, on the pointed-to selection, `Components` (same filter and
  nil rule as above), `Skills` (copy, nil when empty), `Preset`,
  `SDDMode = ""`, `StrictTDD = false`, and leaves its other fields alone.

`(InstallState).ListsComponent(id)` reports whether `Components` contains
`id` exactly.

`(*InstallState).DropRetiredComponents()` replaces `Components` with a copy
that lacks `gga` and `context7`. The slice it had before is not modified. Nil
stays nil; a list that held only retired IDs becomes an empty non-nil slice.

`(InstallState).EffectiveOrchestratorMode()` always returns
`"full-delegation"`, whatever `OrchestratorMode` holds.

### 3.6 `MergeAgents(existing, newAgents)`

Returns a new state:

- `InstalledAgents`: the existing agents followed by the new ones, each name
  once, first occurrence wins (duplicates inside either input are removed
  too). Comparison is exact. The result is always a **new non-nil slice**
  (empty when both inputs are empty), so it serializes as `[]`, never `null`.
- Copied from `existing` unchanged (slices, maps and time pointers are shared,
  not deep-copied): `InstalledBinaryVersion`, `ManagedAssetDigest`,
  `SelectionConfigured`, `Components`, `Skills`, `Preset`, `SDDMode`,
  `CommunityTools`, `CommunityToolsConfigured`, `ClaudeModelAssignments`,
  `ClaudePhaseAssignments`, `Persona`, `PersonaPresent`, `LastUpdateCheck`,
  `PendingSync`, `RDDMode`, `RDDModeRecordedAt`, `LastSyncedAt`.
- `StrictTDD` is false in the result.
- `OrchestratorMode` is **not** carried over; it is empty in the result (see
  section 6, pinned hazard 3).

Inputs are not modified.

### 3.7 `Write(homeDir, s)` and the serialized form

1. Create `Dir(homeDir)` with all missing parents, mode `0755` before umask.
   Failure (for example the folder path is a regular file) is returned as is.
2. Serialize `s` (format in section 4.1): two-space indentation and one
   trailing newline.
3. Replace `Path(homeDir)` through `filemerge.WriteFileAtomic(path, data, 0644)`
   and return its error unchanged, discarding its result value. That gives,
   and the tests pin:
   - a new file is created with mode exactly `0644` (not subject to umask);
   - an existing regular file keeps its permission bits (a `0600` file stays
     `0600`);
   - the file is replaced by rename of a staged sibling (`.lsh-*.tmp` in the
     same folder), never truncated in place; another hard link to the old
     file keeps the old bytes; no staged file remains afterwards;
   - when the bytes on disk already equal the new bytes nothing is touched:
     same inode, same modification time;
   - a `state.json` that is a symlink (dangling or not) is refused with
     `read existing file "<path>": refusing to read symlink "<path>"` and
     neither the link nor its target changes;
   - a failed write leaves the previous file intact and readable.

No lock is taken. Two concurrent writers each publish a whole document; the
last rename wins.

`WriteReconciled(homeDir, s)` calls `Write`. If that fails, it serializes `s`
again and reads the file at `Path(homeDir)` (following symlinks); when the
file can be read and holds exactly those bytes it logs one line through the
standard `log` package
(`state: write returned <error> but requested state is visible; treating persistence as successful`)
and returns nil. In every other case it returns the original `Write` error.
Its purpose is a write that reported failure after the bytes became visible
(for example a failed directory sync), or a symlinked state file that already
holds the wanted content.

### 3.8 Managed-assets manifest

`ReadManifest(homeDir)` reads `ManifestPath(homeDir)` and decodes it with the
standard rules only. A missing file gives the zero `Manifest` and the
unwrapped file-system error (`os.IsNotExist` true). **Nothing is validated**:
the `schema` string is not compared with `ManifestSchema` (a file saying
`lsh.managed-assets/v2` loads), the bundle digest is not recomputed or
checked, unknown extent kinds and ownership values are kept, duplicate
resource IDs are kept in order, and a document that is `null` loads as the
zero manifest without error. Decode failures return the zero manifest and the
decode error unchanged.

`WriteManifestAtomic(homeDir, m)` creates `Dir(homeDir)` (`0755` before
umask), serializes `m` exactly as given (section 4.2; the bundle is written
as passed in, never recomputed) with two-space indentation and a trailing
newline, and replaces the file through `filemerge.WriteFileAtomic(…, 0644)`
with the same properties as 3.7, including the symlink refusal.

`ComputeBundleDigest(m)` returns the lowercase hex SHA-256 of a canonical
byte string built as follows:

- compact JSON (no whitespace), produced with the standard encoder's default
  escaping (`<`, `>`, `&`, U+2028 and U+2029 are written as six-character
  unicode escapes);
- an object with two members in this order: `producer` (object with
  `binary_version`, `commit`) and `resources` (array);
- one array element per resource, **sorted by `id`** in ascending byte order,
  each an object with three members in this order: `id`, `owned_extent`
  (`kind`, then `marker_id`, `start`, `end` only when non-zero, then
  `ownership`) and `desired`;
- no resources gives an empty array `[]`, not `null`.

Not part of the digest: `schema`, `bundle`, and each resource's `adapter`,
`target` and `observed`. The caller's resource slice is not reordered. With
duplicate IDs the relative order of the duplicates in the canonical form is
unspecified (the sort is not stable), so the digest is only well defined for
unique IDs.

Worked example: producer `{"1.0.0","abc"}` and resources `b` (full, user,
desired `<d&2>`) and `a` (marker-block `m`, 3 to 9, managed, desired `d1`)
hash the single line

```text
{"producer":{"binary_version":"1.0.0","commit":"abc"},"resources":[{"id":"a","owned_extent":{"kind":"marker-block","marker_id":"m","start":3,"end":9,"ownership":"managed"},"desired":"d1"},{"id":"b","owned_extent":{"kind":"full","ownership":"user"},"desired":"<escaped <>d<escaped &>2<escaped >>"}]}
```

where each `<escaped X>` stands for the six-character JSON unicode escape of
that character (lowercase hex digits). The zero manifest hashes
`{"producer":{"binary_version":"","commit":""},"resources":[]}`, which is
`955fb3b2bec075902a1d51fe5666c4e40cbb315700c6d7add1100784cdf82129`.

`(Manifest).WithBundleDigest()` returns a copy whose `Bundle` is
`{Algo: "sha256", Digest: ComputeBundleDigest(m)}`. The receiver is not
changed and nothing is written.

### 3.9 Managed-assets journal

`AppendJournal(homeDir, op, runID, resource)`:

1. Create `Dir(homeDir)` (`0755` before umask).
2. Build one record: `ts` = the current wall-clock time in UTC formatted as
   RFC 3339 with nanoseconds (`time.RFC3339Nano`: trailing zeros of the
   fraction are dropped, so the length varies), `op`, `run_id`, and `resource`
   only when non-empty. Arguments are not validated; an empty `op` is written.
3. Append the record as one compact JSON line plus `\n` to
   `JournalPath(homeDir)`, opened for append and created with mode `0644`
   before umask when missing. The bytes go directly after whatever the file
   already holds (no newline is inserted if the previous content lacks one).
   The file is synced to stable storage and closed. An existing file keeps
   its mode. This is a plain append, not an atomic replace, and a symlinked
   journal is followed.
4. **Cap.** If the file is now larger than 1048576 bytes (strictly greater),
   overwrite the whole file, in place and without changing its mode, with
   exactly one line: `{"ts":"<now, same format>","op":"truncated"}` plus `\n`.
   The marker has no `run_id` member. Everything older is gone, **including
   the record appended in step 3**. A file of exactly 1048576 bytes is kept.

Errors from creating the folder, opening, writing, syncing, closing, or
inspecting the file are returned unwrapped. A directory at the journal path
is an error.

`ReadJournal(homeDir)`:

- Missing file → `(nil, nil)`; the folder is not created. Any other open
  error is returned.
- The file is read line by line (`\n` or `\r\n`). For each line:
  - an empty line is skipped (a line of only spaces is not empty and falls
    under the next rule);
  - a line that does not decode into a `JournalEntry` with the standard rules
    is **skipped silently** (not JSON, truncated JSON, an array, a number, a
    string, or a member of the wrong type); leading and trailing whitespace
    around a valid object is fine;
  - a line holding the JSON value `null` or `{}` decodes to an all-empty
    entry, which is kept;
  - unknown members are ignored and key matching is case-insensitive;
  - an entry whose `op` is exactly `truncated` **discards every entry read so
    far** and becomes the first entry of the result (its other fields are
    kept as read);
  - any other entry, whatever its `op`, is appended.
- A final line without a newline is read normally.
- A line longer than 1048576 bytes is an error: the result is nil and the
  error satisfies `errors.Is(err, bufio.ErrTooLong)`. A line just under that
  size is read.
- A file with no kept entries returns `(nil, nil)`.

### 3.10 Concurrency, time and logging

- No function takes a lock. `Write` and `WriteManifestAtomic` are safe against
  torn files because of the rename; `AppendJournal` relies on append-mode
  writes and is not safe against the cap step racing another appender.
- The only clock reads are in `AppendJournal` (record and marker timestamps).
  There is no seam for the clock.
- The only log output is the one line in `WriteReconciled`.

## 4. Data formats

### 4.1 `state.json`

One JSON object, UTF-8, two-space indentation, `\n` line ends, one trailing
newline, written by the standard encoder: object members in the order below,
map keys sorted by byte order, `<`, `>`, `&`, U+2028 and U+2029 escaped as
six-character unicode escapes, other non-ASCII text written as is.

| # | Key | JSON type | Written when |
|---|---|---|---|
| 1 | `installed_agents` | array of strings, or `null` | **always** (`null` for a nil slice, `[]` for an empty one) |
| 2 | `installed_binary_version` | string | non-empty |
| 3 | `managed_asset_digest` | string | non-empty |
| 4 | `selection_configured` | boolean | true |
| 5 | `components` | array of strings | at least one element |
| 6 | `skills` | array of strings | at least one element |
| 7 | `preset` | string | non-empty |
| 8 | `sdd_mode` | string | non-empty |
| 9 | `community_tools` | array of strings | at least one element |
| 10 | `community_tools_configured` | boolean | true |
| 11 | `claude_model_assignments` | object, string values | at least one member |
| 12 | `claude_phase_assignments` | object; each value an object `model` (string, always), `effort` (string, when non-empty) | at least one member |
| 13 | `persona` | string | non-empty |
| 14 | `last_update_check` | RFC 3339 string | pointer non-nil (a non-nil zero time is written as `0001-01-01T00:00:00Z`) |
| 15 | `pending_sync` | boolean | true |
| 16 | `rdd_mode` | string | non-empty |
| 17 | `orchestrator_mode` | string | non-empty |
| 18 | `rdd_mode_recorded_at` | RFC 3339 string | pointer non-nil |
| 19 | `last_synced_at` | RFC 3339 string | pointer non-nil |

Times keep their location's offset and up to nine fractional digits with
trailing zeros removed (`2026-08-12T09:00:00.123456789Z`,
`2026-08-13T18:45:10-03:00`).

Never written: `strict_tdd` (read-only legacy key), anything for
`PersonaPresent`, and any key this version does not know. **Unknown keys in an
existing file are therefore lost the next time the state is written.**

Values that do not survive a write followed by a read (pinned by
`TestContractLossyRoundTrips`): empty non-nil `Components`, `Skills`,
`CommunityTools` and both maps come back nil; `PersonaPresent == true` with an
empty `Persona` comes back false; `StrictTDD` comes back false.

Current form, every field set (`testdata/compat/state/current_full.json`):

```json
{
  "installed_agents": [
    "claude-code"
  ],
  "installed_binary_version": "5.1.0",
  "managed_asset_digest": "sha256:0123456789abcdef",
  "selection_configured": true,
  "components": [
    "engram",
    "skills",
    "permissions",
    "persona"
  ],
  "skills": [
    "work-unit-commits"
  ],
  "preset": "custom",
  "sdd_mode": "multi",
  "community_tools": [
    "codegraph"
  ],
  "community_tools_configured": true,
  "claude_model_assignments": {
    "default": "opus",
    "sdd-explore": "sonnet"
  },
  "claude_phase_assignments": {
    "lsh-explore": {
      "model": "haiku"
    },
    "lsh-work": {
      "model": "opus",
      "effort": "max"
    }
  },
  "persona": "neutral",
  "last_update_check": "2026-08-12T09:30:00Z",
  "pending_sync": true,
  "rdd_mode": "off",
  "orchestrator_mode": "full-delegation",
  "rdd_mode_recorded_at": "2026-08-12T09:00:00.123456789Z",
  "last_synced_at": "2026-08-13T18:45:10-03:00"
}
```

Smallest forms the writer emits: the zero state is
`{`, `  "installed_agents": null`, `}` on three lines; an empty agent list is
the single member `"installed_agents": []`.

#### Older shapes that must keep loading

There is no version number, so these are identified by content. Each has a
fixture under `testdata/compat/state/`; the first column names it.

| Fixture | What the old file contains | Required reading |
|---|---|---|
| `legacy_agents_only.json` | only `installed_agents` | every other field zero, `PersonaPresent` false |
| `legacy_retired_agents.json` | agent names of removed integrations (`antigravity`, `cursor`, `windsurf`, …) and their per-agent keys (`antigravity_model_assignments`, `kiro_model_assignments`) | agent list kept verbatim and in order; the per-agent keys ignored; `claude_model_assignments` kept |
| `legacy_model_assignments.json` | `model_assignments` with `provider_id` / `model_id` objects | ignored |
| `legacy_pi_opencode.json` | `pi_background_subagents`, `opencode_background_subagents`, `model_assignments` | ignored; agents kept |
| `legacy_codex.json` | camel-case keys `codexModelAssignments`, `codexOrchestratorAssignment`, `codexServiceTier`, `codexCarrilModelAssignments`, `codexPhaseModelAssignments` | ignored; agents kept |
| `legacy_sdd_strict_tdd.json` | `components` containing `sdd`, `sdd_mode`, `strict_tdd: true`, `persona: "gentleman"`, an old preset name | `sdd` stays in `Components`, `SDDMode` and `Preset` kept as strings, `StrictTDD` true in memory, persona kept as `gentleman`; a write drops only `strict_tdd` |
| `legacy_retired_components.json`, `legacy_only_unknown_components.json` | `components` naming removed components | unknown IDs dropped, `sdd`, `gga`, `context7` kept; all unknown gives an empty non-nil list, which a write then omits |
| `legacy_persona_and_modes.json` | `persona: "custom"`, `orchestrator_mode: "organic"`, `pending_sync: true`, a timestamp with fraction and offset, phase assignments with and without `effort` | all kept verbatim; effective orchestrator mode is still full delegation |
| `unknown_fields.json` | keys from a hypothetical newer version, including a `schema_version` | ignored |
| `key_case_variants.json`, `escaped_keys.json`, `duplicate_keys.json` | keys in other letter case, keys written with unicode escapes, repeated keys | case-insensitive match (except `strict_tdd`), escapes resolved, last duplicate wins |
| `persona_null.json`, `persona_empty_string.json` | explicit empty persona | `Persona` empty, `PersonaPresent` true |
| `components_null.json`, `components_empty.json`, `explicit_zero_values.json`, `strict_tdd_null.json`, `minimal_empty_object.json`, `minimal_whitespace_crlf.json` | explicit nulls, empty collections, zero values, odd whitespace | as in 3.2 and 3.3 |

Examples, exactly as old files look:

```json
{"installed_agents":["claude-code"]}
```

```json
{"installed_agents":["opencode"],"model_assignments":{"sdd-apply":{"provider_id":"anthropic","model_id":"claude-opus-4"}}}
```

```json
{
  "installed_agents": [
    "claude-code"
  ],
  "selection_configured": true,
  "components": [
    "sdd",
    "engram",
    "skills"
  ],
  "skills": [
    "sdd-init",
    "work-unit-commits"
  ],
  "preset": "full-gentleman",
  "sdd_mode": "multi",
  "strict_tdd": true,
  "persona": "gentleman"
}
```

Malformed files with a defined error are the `bad_*.json` fixtures; their
required outcomes are in `testdata/compat.golden`.

No git tag carries a different state format that the code reads: the older
shapes above were collected from the package's tests and from field history.
The package reads only `Dir(homeDir)`; it contains no code for any other
folder name.

### 4.2 `managed-assets.manifest.json`

One JSON object, two-space indentation, trailing newline, members in this
order; every member is always written except those marked optional. The
example shows the shape with one resource; its digest value is illustrative
(`testdata/compat/manifest/current_full.json` is a real three-resource file
whose digest matches its content).

```json
{
  "schema": "lsh.managed-assets/v1",
  "producer": {
    "binary_version": "5.1.0",
    "commit": "fec106184"
  },
  "bundle": {
    "algo": "sha256",
    "digest": "d567aeda24ed6a3923676b9c8bf6e5039caaa54c75ba8047c31eb8e58baf864b"
  },
  "resources": [
    {
      "id": "claude:CLAUDE.md#engram",
      "adapter": "claude-code",
      "target": "~/.claude/CLAUDE.md",
      "owned_extent": {
        "kind": "marker-block",
        "marker_id": "engram-protocol",
        "start": 12,
        "end": 480,
        "ownership": "managed"
      },
      "desired": "sha256:bbbb",
      "observed": "sha256:dddd"
    }
  ]
}
```

- `resources` is `null` for a nil slice and `[]` for an empty one.
- Optional members (omitted when zero): `marker_id`, `start`, `end` inside
  `owned_extent`, and `observed`.
- `start` and `end` are JSON integers; `kind` is `full` or `marker-block` and
  `ownership` is `managed` or `user` when this code writes them, but any
  string is read and written back.
- Only one schema string exists (`lsh.managed-assets/v1`). The reader does not
  look at it.

### 4.3 `managed-assets.journal`

UTF-8 text, one compact JSON object per `\n`-terminated line, members in the
order `ts`, `op`, `run_id`, `resource` (optional, omitted when empty):

```text
{"ts":"2026-08-12T09:30:00.123456789Z","op":"intent","run_id":"run-1","resource":"claude:rules/lsh-odd.md"}
{"ts":"2026-08-12T09:30:00.123456789Z","op":"complete","run_id":"run-1","resource":"claude:rules/lsh-odd.md"}
{"ts":"2026-08-12T09:30:00.123456789Z","op":"intent","run_id":"run-2"}
```

The cap marker is the only line without `run_id`:

```text
{"ts":"2026-08-12T09:30:00.123456789Z","op":"truncated"}
```

String values use the standard encoder's escaping (see 4.1).

## 5. Test inventory and file placement

All tests run against a home under `t.TempDir()`. The new files also set
`HOME` to that directory and clear `LSH_HOME` (`isolateHome`), and
`TestContractAllFilesStayUnderGivenHome` asserts that the three files land
under `<home>/.lsh` and nothing else is created.

Existing internal tests (`package state`):

- `home_test.go`: `TestDirDefaultsToDotLshUnderHome`,
  `TestHomeEnvRoutesStateAndManifestFiles`,
  `TestValidateHomeEnvRejectsRelativePath`.
- `manifest_test.go`: `TestManifestRoundTrip`,
  `TestBundleDigestExcludesObserved`, `TestJournalAppendAndRead`,
  `TestJournalCapTruncates` (uses `journalCapBytes`).
- `state_test.go` (uses `stateDir`): `TestWriteReconciledAcceptsDesiredStateVisibleAfterWriteError`,
  `TestLegacyStateWithRetiredAgentsLoads`, `TestInstallStatePreservesEveryField`,
  `TestMergeAgents`, `TestCommunityToolsRoundTrip`,
  `TestLegacySDDDecodesButNeverRestoresActiveSelection`,
  `TestSelectionRoundTripPreservesPresenceAndExplicitEmpty`,
  `TestLegacyStrictTDDValuesDecodeButNeverWriteOrRestore`, `TestWriteAndRead`,
  `TestPersonaRoundTrip`, `TestPersonaBackwardCompat`,
  `TestPersonaPresenceDistinguishesOmittedAndExplicitEmpty`,
  `TestReadRejectsAmbiguousPersistedPersona`,
  `TestReadNullStateAdvisesRestoreNotReset`,
  `TestReadAcceptsUnambiguousPersistedPersona`,
  `TestReadKeepsRejectingNonObjectAndTrailingDocuments`,
  `TestWriteCreatesStateDir`, `TestWriteStateFilePath`, `TestReadMissing`,
  `TestReadCorrupt`, `TestWriteOverwrite`,
  `TestWriteFailurePreservesExistingState`, `TestWriteEmptyAgents`,
  `TestModelAssignmentsRoundTrip`, `TestClaudePhaseAssignmentsRoundTrip`,
  `TestLegacyModelAssignmentsFieldIsIgnored`, `TestBackwardCompatNoAssignments`,
  the `TestLastUpdateCheck_*`, `TestPendingSync_*`, `TestRDDMode_*`,
  `TestLastSyncedAt_*` groups and their `TestMergeAgents_Preserves…`
  companions, `TestLegacyStateWithPiAndOpenCodeFieldsLoadsAndDropsThem`,
  `TestLegacyStateWithOpenCodeFieldsLoads`, `TestLegacyStateWithCodexFieldsLoads`,
  `TestReadDropsRetiredComponentIDs`, `TestReadDropsRetiredThemeComponentIDs`,
  `TestEffectiveOrchestratorMode`.

Existing external test (`package state_test`):

- `known_components_parity_test.go`: `TestKnownComponentIDsMatchCatalogPlusLegacy`,
  `TestKnownComponentParityCheckDetectsDrift` (imports `internal/catalog`).

Added, both `package state_test`, public API only:

- `state_contract_test.go`, 18 tests: constant values; path resolution table;
  `ValidateHomeEnv` messages; all files stay under the given home; read
  errors (missing file is the raw file-system error, exact package-owned
  messages, type error before persona checks, failed read leaves the file);
  read never rewrites the file; component filter (nil, empty, order,
  duplicates, exact match, not applied by the decoder); known and retired
  sets; decoder details (`strict_tdd` forms, receiver replaced, receiver
  unchanged on error, marshal omits in-memory fields); on-disk effects of
  `Write` and `WriteReconciled` (exact bytes, folder and file modes, mode
  kept, replace by rename, no-op on identical bytes, symlink refusal with
  exact message, folder path that is a file); lossy round trips;
  `MergeAgents` (dedup, non-nil result, `OrchestratorMode` dropped, inputs
  untouched); selection helpers; manifest file (missing, exact bytes, modes,
  no validation, symlink refusal); bundle digest (canonical form, what does
  and does not change it, receiver untouched); journal append (line shape,
  current UTC time, mode, append after foreign bytes); journal cap (above and
  exactly at the limit); journal read (long line error, noise, directory).
- `compat_contract_test.go`, 2 tests:
  - `TestCompatGolden` loads every fixture through `Read`, `ReadManifest` or
    `ReadJournal`, renders each decoded field (nil and empty kept apart),
    `EffectiveOrchestratorMode`, the effect of `RestoreSelection`, the exact
    bytes `Write` / `WriteManifestAtomic` produce from the decoded value, and
    whether a second read-and-write is byte-identical, into
    `testdata/compat.golden`. Standard-library decode errors are rendered by
    kind (syntax, type with field and JSON kind, time) so the golden does not
    pin library wording; package-owned messages are rendered verbatim.
    Update flag: `-update-state-golden`.
  - `TestCompatCurrentFixturesMatchWriter` checks that the writers produce,
    byte for byte, the frozen `current_*` fixtures from fixed values (journal
    timestamps replaced by a fixed value before comparing). Regeneration
    flag: `-update-state-compat-fixtures`.
  Neither flag may be used while rewriting the package: the committed files
  are the reference.

Fixture corpus, `internal/state/testdata/compat/` (60 files):

- `state/` (45): 4 writer-produced `current_*` (full, zero, empty agents,
  escaping), the legacy and tolerance cases of section 4.1, and 20 `bad_*`.
- `manifest/` (10): `current_full.json`, `current_zero.json` (writer-produced),
  `minimal_empty_object.json`, `null_document.json`, `empty_resources.json`,
  `unknown_fields_and_future_schema.json`, four `bad_*`.
- `journal/` (5): `current.journal` (writer-produced), `empty.journal`,
  `truncated_marker_only.journal`, `truncated_marker_midway.journal`,
  `tolerated_noise.journal`.

File placement constraints:

- `.deadcode-baseline.txt` lists, all under `internal/state/manifest.go`:
  `AppendJournal`, `ComputeBundleDigest`, `JournalPath`,
  `Manifest.WithBundleDigest`, `ManifestPath`, `ReadJournal`, `ReadManifest`,
  `WriteManifestAtomic`, `capJournal`. The ratchet compares file and symbol
  names, so keep these functions in `manifest.go`, keep an unexported
  function named `capJournal` there, and add no other unreachable function
  (or regenerate the baseline deliberately).
- `docs/codebase/reference-map.md` names `internal/state/state.go`; keep the
  install-state code in a file of that name.
- No test opens a source file of this package by name.

### Untestable today

- The `WriteReconciled` branch where the atomic write fails *after* the bytes
  landed (directory sync failure): this package has no seam over the writer;
  only the symlink variant is reachable.
- Error paths of `AppendJournal` after a successful open (write, sync, close)
  and of the cap rewrite: they need an injected failing file.
- Journal timestamps: no clock seam; tests check a time window and a pattern,
  and the fixture comparison replaces the value.
- The log line of `WriteReconciled` is not asserted (it goes to the global
  logger).
- Serialization failure in `Write` / `WriteManifestAtomic` / the digest:
  unreachable with these types.
- Behavior under concurrent `AppendJournal` calls around the cap.

## 6. Improvement notes

Goals, not instructions. Each one changes observable behavior, so it needs
its own decision and a matching change to the contract tests.

1. **Unknown keys are dropped on write.** A state written by a newer release
   and then rewritten by this one loses the newer fields. Goal: preserve
   members the code does not know.
2. **No schema version.** Goal: an explicit version so a future incompatible
   change can be detected instead of guessed from content.
3. **Lossy presence.** `PersonaPresent` with an empty persona, and the
   difference between an absent and an empty selection list, do not survive a
   write. Goal: presence that round-trips, or no presence flag at all.
4. **`Read` filters components, the decoder does not**, and the two selection
   helpers do not filter unknown IDs. Goal: one place that decides which
   component IDs are live.
5. **The journal cap discards the record that triggered it** and rewrites the
   file in place without atomicity. Goal: keep at least the newest record and
   replace the file atomically.
6. **The manifest reader validates nothing** (schema string, digest, `null`
   document). Goal: reject a schema it does not know and a digest that does
   not match, once something in production uses the file.
7. **The bundle digest depends on encoder escaping and an unstable sort.**
   Goal: a canonical form defined without reference to a JSON library, with a
   total order.
8. **`Dir` silently ignores a relative `LSH_HOME`** when `ValidateHomeEnv` was
   not called first. Goal: one behavior.
9. **`WriteReconciled` serializes twice and logs to the global logger.** Goal:
   a result the caller can inspect.
10. **The manifest and journal are unused in production.** Goal: either wire
    them in or delete them together with their baseline entries.

### Hazards to pin as they are

Changing any of these silently alters files that existing installations
already have, or what callers observe:

1. **Serialized bytes of `state.json`**: member order, `installed_agents`
   always present and `null` for nil, omission rules, two-space indentation,
   trailing newline, the encoder's escaping. `Write` skips the write when the
   bytes are equal, so any drift makes every sync rewrite the file and breaks
   the "sync is a no-op when current" invariant.
2. **Legacy tolerance in `Read`**: unknown keys ignored, retired agent names
   kept, `sdd` / `gga` / `context7` kept in `Components`, unknown component
   IDs dropped, `strict_tdd` decoded but never written, any persona and
   orchestrator value stored verbatim, case-insensitive key matching and
   last-duplicate-wins for every key except the persona guard.
3. **`MergeAgents` does not carry `OrchestratorMode`.** Harmless today because
   the effective mode ignores the stored value, but fixing it changes the
   bytes written after an incremental install. Pinned by
   `TestContractMergeAgents`; change it only on purpose.
4. **The three persona and null error messages**, which users see and other
   tests match by substring.
5. **`Read` returns the unwrapped file-system error** for a missing file
   (callers use `os.IsNotExist`).
6. **File modes**: folder `0755` before umask, new `state.json` exactly
   `0644`, existing mode kept, symlinked state file refused.
7. **`LSH_HOME` semantics**: absolute value replaces the folder and ignores
   the home argument; relative value ignored by `Dir`.
8. **Journal reader leniency** (skip undecodable lines, keep `null` and `{}`
   lines as empty entries, truncated marker clears history, 1 MiB line
   limit) and the exact marker line.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/state/home_test.go` | deleted; covered by `internal/state/compat_contract_test.go`, `internal/state/state_contract_test.go` |
| `internal/state/known_components_parity_test.go` | deleted; covered by `internal/state/compat_contract_test.go`, `internal/state/state_contract_test.go` |
| `internal/state/manifest_test.go` | deleted; covered by `internal/state/compat_contract_test.go`, `internal/state/state_contract_test.go` |
| `internal/state/state_test.go` | deleted; rewritten as `internal/state/install_state_compat_test.go` (`tests-k5.md`) |

It also names 9 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestBundleDigestExcludesObserved`, `TestDirDefaultsToDotLshUnderHome`, `TestHomeEnvRoutesStateAndManifestFiles`, `TestJournalAppendAndRead`, `TestJournalCapTruncates`, `TestKnownComponentIDsMatchCatalogPlusLegacy`, `TestKnownComponentParityCheckDetectsDrift`, `TestManifestRoundTrip`, `TestValidateHomeEnvRejectsRelativePath`.
