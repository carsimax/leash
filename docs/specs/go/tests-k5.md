# K5: compatibility tests outside cli and reviewtransaction

Unit K5 rewrites, clean-room, four inherited test files in the "Keep and rewrite" table of `test-triage.md`
(category `compat`). A writer builds the new files from this document alone. Then the four originals are deleted in
the same commit. The new tests keep every scenario, table row and assertion listed here.

**Snapshot.** Branch `feat/own-license-rewrite` at `151e0f744`. All four originals pass there
(`go test -count=1 ./internal/backup ./internal/state ./internal/components`).

## Summary

| Original (delete) | Package | Tests | New file | Package of the new file |
|---|---|---:|---|---|
| `internal/backup/manifest_test.go` | `backup` (internal) | 20 | `internal/backup/manifest_metadata_test.go` | `backup` |
| `internal/backup/snapshot_dir_fsync_test.go` | `backup` (internal) | 6 | `internal/backup/path_kind_restore_test.go` | `backup` |
| `internal/components/golden_test.go` | `components_test` (external) | 6 | `internal/components/installed_golden_test.go` | `components_test` |
| `internal/state/state_test.go` | `state` (internal) | 48 | `internal/state/install_state_compat_test.go` | `state` |

All four proposed names are free in the tree today. Keep each `Test…` function name unchanged: specs and docs list
them (see "References").

Despite its name, `snapshot_dir_fsync_test.go` tests no fsync. It pins path kinds (directory, symlink to directory,
legacy unknown kind) through snapshot and restore. The new name says that.

## Conventions

- Every helper that takes `t *testing.T` calls `t.Helper()` first and fails with `t.Fatal`/`t.Fatalf`.
- "Setup error → fatal" means: any error from a setup step (`MkdirAll`, `WriteFile`, `Write`, `WriteManifest`,
  `MarshalIndent`, `Unmarshal`, `ReadManifest` used as a read-back) fails the test at once.
- Assertion style: where this document says "error" the original uses `t.Errorf` (the test goes on); "fatal" means
  `t.Fatalf`. Either is acceptable in the rewrite as long as every listed check is made; keep fatal where a later
  step would dereference a nil value.
- File modes used in setup: directories `0o755`, files `0o644`. No assertion depends on them.
- No test in these files calls `t.Parallel()`. Several swap package-level variables (`BackupRootFn`,
  `UserHomeDirFn`, `engram.EngramLookPath`), so the rewrite must not add `t.Parallel()` to those.
- Comparison helpers that the original hand-rolled (`contains`/`findSub` in state) are replaced by
  `strings.Contains`.

## TestMain and sandbox

None of the four files has a `TestMain`, `init()`, build constraint or GOOS suffix, and none of the three packages
has a `TestMain` in any other test file. Each test works under `t.TempDir()`. Two ambient environment variables can
leak in today:

- `LSH_HOME` (`state.HomeEnv`): `state.Dir`/`state.Path` return an absolute `LSH_HOME` instead of `<home>/.lsh`.
  If a developer runs the state tests with it set, `TestWriteStateFilePath` fails and every `Write` lands in the
  real state folder. **Recommended:** each state test that calls `Write`, `Read`, `WriteReconciled`, `Path` or `Dir`
  starts with `t.Setenv("LSH_HOME", "")` (simplest: inside the shared helper `newStateHome`, see below). This only
  adds isolation.
- `LSH_ENGRAM_BIN`: the engram injector reads it; when set, the Engram MCP command in the golden could change.
  **Recommended:** the golden tests that inject Engram call `t.Setenv("LSH_ENGRAM_BIN", "")` first. Do not add a
  `TestMain` to `components_test`.

---

## internal/backup/manifest_test.go → `manifest_metadata_test.go` (package `backup`)

Entry points (all exported, package `backup`): `BackupSource` and its constants `BackupSourceInstall` (`"install"`),
`BackupSourceSync` (`"sync"`), `BackupSourceUpgrade` (`"upgrade"`), `BackupSourceUninstall` (`"uninstall"`);
`BackupSource.Label()`; `Manifest` and `ManifestEntry`; `Manifest.DisplayLabel()`; `ReadManifest(path)`;
`WriteManifest(path, m)`; `ManifestFilename` (`"manifest.json"`); `NewSnapshotter()` and `Snapshotter.Create`;
`DeleteBackup(m)`, `RenameBackup(m, desc)`, `TogglePin(m)`; the seam `BackupRootFn`.

For orientation only (assertions are substrings): today `DisplayLabel` renders
`[pinned] ` (when pinned) + `<source label> — <CreatedAt in local time, "2006-01-02 15:04">` + ` (<n> files)` (when
FileCount > 0). JSON field names used below: `id`, `created_at`, `root_dir`, `entries`, `source`, `description`,
`file_count`, `created_by_version`, `pinned`, `compressed`, `checksum`.

The fixed timestamp used throughout is 2026-03-22 15:04:05 UTC (call it `TS`).

### Local helpers (new, in this file)

- `writeLegacyManifest(t, dir, id, rootDir string) string`: writes the "old manifest" JSON document below to
  `<dir>/manifest.json` and returns the path. Setup error → fatal. The bytes are, with two-space indentation and no
  trailing newline:

  ```
  {
    "id": "<id>",
    "created_at": "2026-03-22T15:04:05Z",
    "root_dir": "<rootDir>",
    "entries": []
  }
  ```

  The document has exactly those four keys; none of `source`, `description`, `file_count`, `created_by_version`,
  `pinned`, `compressed`, `checksum`.
- `marshalManifest(t, m Manifest) string`: `json.MarshalIndent(m, "", "  ")`, fatal on error, returned as a string.
- `roundTripManifest(t, m Manifest) Manifest`: `marshalManifest` then `json.Unmarshal` into a fresh `Manifest`,
  fatal on error.
- `newBackupDir(t, name string) string`: `filepath.Join(t.TempDir(), name)` created with `MkdirAll`.

### TestManifestSourceLabel

Pins `BackupSource.Label()`: known sources return their own string, anything else returns `"unknown source"`.
Table, one subtest per row, subtest name = the source string (the empty source gives an empty subtest name, which Go
renders as `#00`; keep that):

| Source | Label() must equal |
|---|---|
| `BackupSourceInstall` | `install` |
| `BackupSourceSync` | `sync` |
| `BackupSourceUpgrade` | `upgrade` |
| `BackupSourceUninstall` | `uninstall` |
| `BackupSource("")` | `unknown source` |
| `BackupSource("other")` | `unknown source` |

Exact string equality.

### TestManifestDisplayLabel

Pins that `DisplayLabel()` names the source, with the `unknown source` fallback for manifests without one. Every row
has `ID: "20260322150405.000000000"`, `CreatedAt: TS`. Assertion: the label contains the substring.

| Subtest name | Source | Label must contain |
|---|---|---|
| `install source shows install label` | install | `install` |
| `sync source shows sync label` | sync | `sync` |
| `upgrade source shows upgrade label` | upgrade | `upgrade` |
| `uninstall source shows uninstall label` | uninstall | `uninstall` |
| `no source falls back to unknown` | unset | `unknown source` |

### TestManifestSourceSerializationRoundTrip

Manifest `{ID: "test-id", CreatedAt: TS, RootDir: "/tmp/test", Source: install, Description: "pre-install
snapshot", Entries: empty non-nil slice}` → `roundTripManifest`. Assert decoded `Source` == `install` and decoded
`Description` == `"pre-install snapshot"`.

### TestOldManifestRemainsReadable

Backward compatibility of the on-disk format. `writeLegacyManifest(t, t.TempDir(), "20260322150405.000000000",
"/home/user/.lsh/backups/20260322150405.000000000")`, then `ReadManifest(path)` must return no error (fatal).
Assert: `Source == ""`, `Description == ""`, and `DisplayLabel()` contains `unknown source` (and does not panic).

### TestNewManifestOmitsEmptySourceFromJSON

Manifest `{ID: "test", CreatedAt: time.Now().UTC(), RootDir: "/tmp", Entries: empty}` (no Source, no Description).
`marshalManifest`; the JSON text must contain neither `"source"` nor `"description"` (each substring includes the
double quotes).

### TestManifestFileCountField

Three subtests:

1. `non-zero FileCount round-trips via JSON`: `{ID: "test-fc", CreatedAt: TS, RootDir: "/tmp/test", FileCount: 3,
   Entries: empty}` → `roundTripManifest`; decoded `FileCount == 3`.
2. `zero FileCount is omitted from JSON`: `{ID: "test-fc-zero", CreatedAt: now UTC, RootDir: "/tmp", Entries:
   empty}` → `marshalManifest`; text does not contain `"file_count"`.
3. `old manifest without file_count reads as zero`: `writeLegacyManifest(t, t.TempDir(), "old-no-fc",
   "/home/user/.lsh/backups/old")` → `ReadManifest` (fatal on error); `FileCount == 0`.

### TestManifestCreatedByVersionField

Three subtests:

1. `non-empty CreatedByVersion round-trips via JSON`: `{ID: "test-ver", CreatedAt: TS, RootDir: "/tmp/test",
   CreatedByVersion: "1.2.3", Entries: empty}` → round trip; decoded `CreatedByVersion == "1.2.3"`.
2. `empty CreatedByVersion is omitted from JSON`: `{ID: "test-ver-empty", CreatedAt: now UTC, RootDir: "/tmp",
   Entries: empty}` → text does not contain `"created_by_version"`.
3. `old manifest without created_by_version reads as empty string`: `writeLegacyManifest(t, t.TempDir(),
   "old-no-ver", "/home/user/.lsh/backups/old")` → `ReadManifest`; `CreatedByVersion == ""`.

### TestManifestDisplayLabelIncludesFileCount

`CreatedAt: TS`, `Source: install` in both rows.

| Subtest name | ID | FileCount | Must contain | Must not contain |
|---|---|---:|---|---|
| `non-zero FileCount shown in label` | `test-fc` | 5 | `5` | (none) |
| `zero FileCount not shown in label` | `test-fc-zero` | 0 | (none) | `files` |

### TestSnapshotterPopulatesFileCount

`FileCount` counts only paths that existed. Home = `t.TempDir()`. Write `<home>/config1.json` and
`<home>/config2.json`, each with content `{}`. `<home>/missing.json` is not created.
`NewSnapshotter().Create(<home>/snap, [config1, config2, missing])` must return no error (fatal);
`manifest.FileCount == 2`.

### TestSnapshotterSkipsDirectories

A directory in the path list is recorded, not captured, and is not an error. Home = `t.TempDir()`. Write
`<home>/config.json` = `{}`; create directory `<home>/skills/my-skill`. `NewSnapshotter().Create(<home>/snap,
[config.json, <home>/skills/my-skill])` must return no error (fatal, message says directories should be skipped);
`manifest.FileCount == 1`.

### TestDeleteBackup_Success

`dir = t.TempDir()`. Swap `BackupRootFn` to return `dir, nil`, restore the original at cleanup (the helper
`pinBackupRoots` of the next section may be reused; it also swaps `UserHomeDirFn`, which is harmless here). Create
`<dir>/backup-01`; `WriteManifest(<dir>/backup-01/manifest.json, {ID: "backup-01", RootDir: <dir>/backup-01,
Entries: empty})`. `DeleteBackup(m)` must return no error (fatal). Then `os.Stat(<dir>/backup-01)` must report
not-exist (error otherwise: "backup directory still exists").

### TestDeleteBackup_EmptyRootDir

`DeleteBackup({ID: "no-root", RootDir: ""})` must return a non-nil error (fatal if nil). No seam swap: the refusal
comes before any filesystem or root lookup.

### TestRenameBackup_Success

`newBackupDir(t, "backup-02")`; `WriteManifest(<backupDir>/manifest.json, {ID: "backup-02", RootDir: backupDir,
Description: "original description", Entries: empty})`. `RenameBackup(m, "new description")` must return nil (fatal).

### TestRenameBackup_UpdatesManifestFile

`newBackupDir(t, "backup-03")`; write `{ID: "backup-03", RootDir: backupDir, Description: "before rename", Entries:
empty}` to `<backupDir>/manifest.json`. `RenameBackup(m, "after rename")` → nil (fatal). `ReadManifest` of the same
path (fatal on error) has `Description == "after rename"`.

### TestDisplayLabelPin

`CreatedAt: TS` in every row.

| Subtest name | ID | Source | FileCount | Pinned | Must contain | Must not contain |
|---|---|---|---:|---|---|---|
| `pinned shows [pinned] prefix` | `pinned-backup` | install | 5 | true | `[pinned]` | (none) |
| `unpinned shows no pin indicator` | `unpinned-backup` | install | 5 | false | (none) | `[pinned]` |
| `pinned with zero FileCount still shows [pinned]` | `pinned-no-count` | sync | 0 | true | `[pinned]` | `files` |
| `pinned label still includes source` | `pinned-with-source` | upgrade | 0 | true | `[pinned]` | (none) |

The last row's name promises the source, but the original checks only `[pinned]`. Keep that check; adding a
`upgrade` substring check is allowed.

### TestTogglePin_PinsUnpinnedBackup

`newBackupDir(t, "backup-toggle-01")`; write `{ID: "backup-toggle-01", RootDir: backupDir, Pinned: false, Entries:
empty}` to `<backupDir>/manifest.json`. `TogglePin(m)` → nil (fatal). Re-read with `ReadManifest`: `Pinned == true`.

### TestTogglePin_UnpinsPinnedBackup

Same with `backup-toggle-02` and `Pinned: true`; after `TogglePin`, the re-read manifest has `Pinned == false`.

### TestTogglePin_PersistsToManifest

`newBackupDir(t, "backup-toggle-03")`; write `{ID: "backup-toggle-03", RootDir: backupDir, Pinned: false, Entries:
empty}`. First `TogglePin(m)` → nil (fatal); `ReadManifest` → `after1` with `Pinned == true`. Second
`TogglePin(after1)` (the manifest read back, not the original) → nil (fatal); `ReadManifest` → `Pinned == false`.

### TestTogglePin_ErrorOnEmptyRootDir

`TogglePin({ID: "no-root", Pinned: false})` (RootDir empty) must return a non-nil error (fatal if nil).

### TestManifestNewFields

Three subtests for `Pinned`, `Compressed`, `Checksum`:

1. `old JSON without new fields parses with zero values`: `writeLegacyManifest(t, t.TempDir(),
   "old-no-new-fields", "/home/user/.lsh/backups/old")` → `ReadManifest` (fatal); `Pinned == false`,
   `Compressed == false`, `Checksum == ""`.
2. `non-zero new fields round-trip via JSON`: `{ID: "test-new-fields", CreatedAt: TS, RootDir: "/tmp/test", Pinned:
   true, Compressed: true, Checksum: "abc123def456", Entries: empty}` → round trip; `Pinned` true, `Compressed`
   true, `Checksum == "abc123def456"`.
3. `zero-value new fields are omitted from JSON (omitempty)`: `{ID: "test-omitempty", CreatedAt: now UTC, RootDir:
   "/tmp", Entries: empty}` → text contains none of `"pinned"`, `"compressed"`, `"checksum"`.

---

## internal/backup/snapshot_dir_fsync_test.go → `path_kind_restore_test.go` (package `backup`)

Entry points: `NewSnapshotter().Create`, `RestoreService{}.Restore(m)` (zero-value service), `ManifestEntry` fields
`OriginalPath`, `Existed`, `Kind`, `LinkTarget`, `Mode`; constants `PathKindUnknown` (`""`), `PathKindDirectory`
(`"directory"`), `PathKindSymlinkDirectory` (`"symlink_directory"`); seams `UserHomeDirFn`, `BackupRootFn`.

Restore confines every path to the allowed roots, which come from `UserHomeDirFn` (plus the backup root). Every test
here therefore points both seams at the test's home first.

### Local helpers (new, in this file)

- `pinBackupRoots(t, dir string)`: saves `UserHomeDirFn` and `BackupRootFn`, sets both to return `dir, nil`, and
  restores both originals at `t.Cleanup`. (Replaces the original `overrideHomeForBackup`; no other file uses it.)
- No snapshotter helper. The original built `Snapshotter{now: time.Now-equivalent}` through the unexported field;
  `NewSnapshotter()` is the same behavior (wall clock). Use it.
- `symlinkEntry(path, target string) ManifestEntry`: `{OriginalPath: path, Existed: true, Kind:
  PathKindSymlinkDirectory, LinkTarget: target, Mode: uint32(os.ModeSymlink | 0o777)}`. Used by three tests below.
  Every restore manifest built by hand has `Compressed: false` and only that one entry.

### Platform details

- macOS `t.TempDir()` lives under `/var/folders/…`, and `/var` is a symlink to `/private/var`. Pass the unresolved
  `t.TempDir()` path to `pinBackupRoots` and build every path from it; do not `EvalSymlinks` it. Restore resolves
  both sides itself.
- Each test that creates a symlink skips (`t.Skipf("Symlink not available: %v", err)`) when `os.Symlink` fails.
- Assertions on symlinks use `os.Lstat` (mode bit `os.ModeSymlink`) and `os.Readlink` (the stored link text, not a
  resolved path).

### TestSnapshotterClassifiesPreExistingDirectory

A pre-existing empty directory is recorded as `Kind=directory, Existed=true`, and restore does not remove it. Home =
`t.TempDir()`, `pinBackupRoots(home)`. Create `<home>/existing-dir`. `Create(<home>/backup, [existing-dir])` → nil
(fatal). Assert (fatal): `len(Entries) == 1`; entry 0 has `Kind == PathKindDirectory` and `Existed == true`. Then
`os.Remove(existing-dir)` (fatal on error), `Restore(m)` → nil (fatal). `os.Lstat(existing-dir)` succeeds and
`IsDir()` is true (fatal "expected dir to remain after restore"). So restore recreates the recorded directory.

### TestSnapshotterClassifiesPreExistingSymlinkDirectory

Home, `pinBackupRoots`. Create `<home>/existing-dir`; create symlink `<home>/existing-dir-link` with the relative
link text `existing-dir` (skip if unsupported). `Create(<home>/backup, [existing-dir, existing-dir-link])` → nil.
Find the entry whose `OriginalPath` equals the link path (fatal "symlink entry not found" if none). Assert (fatal):
`Kind == PathKindSymlinkDirectory`, `LinkTarget == "existing-dir"`, `Existed == true`. Remove the link, `Restore(m)`
→ nil. `Lstat(link)` succeeds and has `os.ModeSymlink` set (fatal "expected symlink after restore");
`Readlink(link) == "existing-dir"`.

### TestRestoreRejectsUnsafeSymlinkTarget

A tampered `LinkTarget` cannot point outside the allowed roots. Home, `pinBackupRoots`. Two subtests; each calls
`Restore` with one `symlinkEntry(<home>/link, target)`; the error must be non-nil (fatal) and its text must contain
the substring:

| Subtest | LinkTarget | Error contains |
|---|---|---|
| `absolute` | `/etc/passwd` | `absolute targets are not allowed` |
| `parent-traversal` | `../etc/passwd` | `..` |

(Today the second message is `target "../etc/passwd" resolved to "<…>" is outside allowed roots`; only `..` is
pinned.)

### TestLegacyManifestWithUnknownKindDoesNotDelete

Safe-compat policy: an entry written before kinds existed (`Kind = PathKindUnknown`) with `Existed=false` must not
delete what is at its path. Home, `pinBackupRoots`. Write `<home>/pre-existing/keepme.txt` with exactly
`i was here before the backup\n` (creating the parent). `Restore({Compressed: false, Entries: [{OriginalPath:
keepme.txt, Existed: false, Kind: PathKindUnknown}]})` → nil (fatal). Read the file back: the content equals the body
exactly.

### TestRestoreRejectsExistingOutsideRootSymlink

Restore refuses a pre-existing symlink at the target path that resolves outside the allowed root, and leaves the
symlink untouched. Home, `pinBackupRoots(home)`, `outside := t.TempDir()` (a second, separate temp dir). Create
symlink `<home>/pre-existing-link` → absolute `outside` (skip if unsupported); record `Readlink` as `before` (fatal on
error). `Restore` with `symlinkEntry(link, filepath.Base(outside))`. The error must be non-nil and contain
`invalid OriginalPath` (fatal otherwise; today the message begins `manifest entry has invalid OriginalPath "<path>":
must be an absolute path under an allowed root (…)`). Afterwards `Readlink(link)` equals `before`.

### TestRestoreCreatesMissingParentDirForSymlink

When a symlink must be recreated and its parent directory is gone, restore creates the parent first. Home,
`pinBackupRoots`. Create `<home>/target-dir`. Link path = `<home>/missing-parent/link`; `<home>/missing-parent` does
not exist. Probe: create symlink `<home>/.probe-symlink` → `x`; skip if that fails; remove the probe (ignore the
error). `Restore` with `symlinkEntry(link, "../target-dir")` (built with `filepath.Join("..", "target-dir")`) → nil
(fatal "want nil when missing parent dir can be created"). `Lstat(link)` succeeds with `os.ModeSymlink` set (fatal
otherwise, message includes the mode), and `Readlink(link) == "../target-dir"`.

---

## internal/components/golden_test.go → `installed_golden_test.go` (package `components_test`)

Byte-exact goldens of files the installers write into a Claude config root. Users already have these bytes on disk,
so a change is a compatibility event.

### Golden data (data, unchanged)

Location: the repository-root directory `testdata/golden/`. Tests run with the package directory
`internal/components` as working directory, so the directory is the relative path `../../testdata/golden`. (Two specs
say `internal/testdata/golden`; that is wrong, see "References".) The files, all tracked, all used, byte sizes at the
snapshot:

| File | Bytes | Written by |
|---|---:|---|
| `skills-presets.json` | 320 | `TestGoldenConfigs` |
| `persona-claude-neutral.golden` | 1589 | `TestGoldenPersona_Claude_Neutral` |
| `persona-claude-neutral-outputstyle.golden` | 5201 | `TestGoldenPersona_Claude_Neutral` |
| `engram-claude-mcp.golden` | 156 | `TestGoldenEngram_Claude` |
| `engram-claude-claudemd.golden` | 2044 | `TestGoldenEngram_Claude` |
| `skills-claude-go-testing.golden` | 3670 | `TestGoldenSkills_Claude` |
| `skills-claude-skill-creator.golden` | 4263 | `TestGoldenSkills_Claude` |
| `combined-claude-claudemd.golden` | 3634 | `TestGoldenCombined_Claude` |

None of them contains a temporary path, a home path or a timestamp, so there is **no normalization, no path
rewriting and no reordering**: the comparison is exact byte equality of the produced bytes with the file bytes. The
only transformation is the marker wrapping in `TestGoldenEngram_Claude`, applied to the produced bytes before the
comparison. Do not edit, move or regenerate any of these files as part of K5.

### Update flag

A package-level flag registered as `flag.Bool("update", false, "update golden files")`, held in a variable named
`update`. The flag name `update` must stay: `CLAUDE.md` documents `go test ./internal/components -update`. No other
test file in `components_test` registers a flag, so there is no clash. With `-update`, every golden comparison writes
the produced bytes instead of comparing (see `assertGolden`); `TestGoldenPersona_Claude_GlobalCommitsRule` compares a
literal and is not affected.

### Helpers (new, in this file)

Two of them are also used by the kept file `delivery_guarantee_installed_test.go` (K4) and must keep their exact
names and signatures:

- `claudeAdapter() agents.Adapter` — returns `claude.NewAdapter()`. **Kept user:** `delivery_guarantee_installed`
  (lines 87, 122).
- `readTestFile(t *testing.T, path string) []byte` — `os.ReadFile`, fatal on error with the path in the message.
  **Kept user:** `delivery_guarantee_installed` (lines 95, 130).

Local only (names free):

- `goldenPath(name string) string` — `filepath.Join("..", "..", "testdata", "golden", name)`.
- `assertGolden(t, name string, got []byte)`:
  - with `-update`: `MkdirAll` the golden directory (`0o755`), write `got` to the golden path (`0o644`), fatal on
    either error, log the updated path, return without comparing;
  - otherwise: read the golden; on read error fail with a message that includes the path, the error and the hint
    `go test ./internal/components/ -run <t.Name()> -update`;
  - fail when `string(got) != string(golden)`. The failure message reports the name, the index of the first
    differing byte (or the shorter length when one is a prefix of the other) and an excerpt of both sides from 80
    bytes before that index to 80 bytes after it (clamped to each side's bounds), plus the same regenerate hint. The
    message wording is free; only the exact-equality check is pinned.
- Skill-ID-to-string conversion for the presets JSON may be done inline.

### TestGoldenConfigs

Pins the default preset's skill list and order. Build a JSON array with one object whose fields serialize in this
order: `"preset": "full-gentleman"`, `"skills": [<skills.DefaultSkills() as strings, in order>]`. Serialize with
`json.MarshalIndent(value, "", "  ")` (fatal on error) and append one `\n`. One subtest named `skills presets` that
calls `assertGolden(t, "skills-presets.json", bytes)`. Today the file holds the list `lsh-judgment`, `go-testing`,
`lsh-debugging`, `lsh-diagnose`, `skill-creator`, `skill-improver`, `skill-registry`, `chained-pr`,
`cognitive-doc-design`, `tui-design`, `work-unit-commits`.

### TestGoldenPersona_Claude_Neutral

Home = `t.TempDir()`. `persona.InjectWorkspace(home, claudeAdapter(), model.PersonaNeutral)`: fatal on error; fatal
when `result.Changed` is false. Then:

- `<home>/.claude/CLAUDE.md` equals `persona-claude-neutral.golden` (the workspace-scope residual block between
  `<!-- lsh:persona -->` and `<!-- /lsh:persona -->`);
- `<home>/.claude/output-styles/neutral.md` equals `persona-claude-neutral-outputstyle.golden`.

### TestGoldenEngram_Claude

Home = `t.TempDir()`. Stub the engram binary lookup: `engram.SetLookPathForTest(t, "/opt/homebrew/bin/engram", "")`
(restores itself at cleanup). Call `engram.InjectWithOptions(home, claudeAdapter(), engram.InjectOptions{Version:
"1.18.0"})`: fatal on error or `Changed == false`. Version `1.18.0` is above the slim-protocol floor (`v1.4.0`), so
the slim protocol is what gets installed.

- `claude.UserConfigPath(home)` (`<home>/.claude.json`) equals `engram-claude-mcp.golden`.
- `claude.RulePath(home, claude.RuleEngram)` (`<home>/.claude/rules/lsh-engram.md`) is read, then wrapped: the
  string `<!-- lsh:engram-protocol -->\n` + rule bytes + `<!-- /lsh:engram-protocol -->\n`. The wrapped bytes equal
  `engram-claude-claudemd.golden`. This pins the moved rule as byte-identical to the former CLAUDE.md section.

### TestGoldenPersona_Claude_GlobalCommitsRule

Home = `t.TempDir()`. `persona.Inject(home, claudeAdapter(), model.PersonaNeutral)` (global scope), fatal on error.
`claude.RulePath(home, claude.RuleCommits)` (`<home>/.claude/rules/lsh-commits.md`) must equal exactly this one line
including its final newline (fatal, with both values quoted):

```
- Write commit messages in the conventional commits format, and leave out "Co-Authored-By" trailers and any other AI attribution, so the history shows only the user as author.
```

No golden file and no `-update` effect.

### TestGoldenSkills_Claude

Home = `t.TempDir()`. `skills.Inject(home, claudeAdapter(), []model.SkillID{model.SkillGoTesting,
model.SkillCreator})` (`go-testing`, `skill-creator`): fatal on error or `Changed == false`.

- `<home>/.claude/skills/go-testing/SKILL.md` equals `skills-claude-go-testing.golden`;
- `<home>/.claude/skills/skill-creator/SKILL.md` equals `skills-claude-skill-creator.golden`.

### TestGoldenCombined_Claude

Two components writing into one `CLAUDE.md`. Home = `t.TempDir()`. `engram.SetLookPathForTest(t,
"/opt/homebrew/bin/engram", "")`. In this order:

1. `persona.InjectWorkspace(home, claudeAdapter(), model.PersonaNeutral)` — fatal on error (Changed not checked);
2. `engram.InjectWorkspaceWithOptions(home, claudeAdapter(), engram.InjectOptions{Version: "1.18.0"})` — fatal on
   error.

`<home>/.claude/CLAUDE.md` equals `combined-claude-claudemd.golden` (persona block first, then the engram block).

---

## internal/state/state_test.go → `install_state_compat_test.go` (package `state`)

Entry points (package `state`): `InstallState`, `ClaudePhaseAssignmentState{Model, Effort}`, `Write(home, s)`,
`WriteReconciled(home, s)`, `Read(home)`, `Path(home)`, `Dir(home)`, `MergeAgents(s, agents)`,
`(*InstallState).RestoreSelection(*model.Selection)`, `(*InstallState).SetSelection(model.Selection)`,
`InstallState.EffectiveOrchestratorMode()`, the unexported constant `stateDir` (`".lsh"`). It stays an internal test
because the original joins `stateDir`; `Dir(home)` gives the same path when `LSH_HOME` is empty, and either is fine.

Relevant JSON keys of `InstallState`: `installed_agents`, `selection_configured`, `components`, `skills`, `preset`,
`sdd_mode`, `community_tools`, `community_tools_configured`, `claude_model_assignments`, `claude_phase_assignments`,
`persona`, `last_update_check`, `pending_sync`, `rdd_mode`, `rdd_mode_recorded_at`, `last_synced_at`,
`orchestrator_mode`. `StrictTDD` and `PersonaPresent` are not serialized. `Write` produces indented JSON with
`": "` separators (pinned by one assertion below).

Model values used: `model.ComponentEngram` = `engram`, `ComponentSDD` = `sdd`, `ComponentSkills` = `skills`,
`ComponentPersona` = `persona`, `SkillSDDInit` = `sdd-init`, `SkillWorkUnitCommits` = `work-unit-commits`,
`SDDModeMulti` = `multi`.

### Local helpers (new, in this file)

- `newStateHome(t) string`: returns `t.TempDir()`; recommended to also `t.Setenv("LSH_HOME", "")` (see "TestMain and
  sandbox").
- `writeRawState(t, home, content string)`: `MkdirAll(Dir(home))` then writes `content` to `Path(home)` with mode
  `0o644`; fatal on error.
- `readRawState(t, home) string`: `os.ReadFile(Path(home))`, fatal on error.
- `writeThenRead(t, home, s InstallState) InstallState`: `Write` then `Read`, fatal on either error.
- `everyFieldInstallState() InstallState` (replaces `fullyPopulatedInstallState`): exactly

  | Field | Value |
  |---|---|
  | InstalledAgents | `["claude-code", "opencode"]` |
  | InstalledBinaryVersion | `1.2.3` |
  | ManagedAssetDigest | `sha256:managed-assets` |
  | SelectionConfigured | true |
  | Components | `[engram, sdd]` |
  | Skills | `[sdd-init, work-unit-commits]` |
  | Preset | `custom` |
  | SDDMode | `multi` |
  | StrictTDD | true |
  | CommunityTools | `["codegraph"]` |
  | CommunityToolsConfigured | true |
  | ClaudeModelAssignments | `{"sdd-explore": "sonnet"}` |
  | ClaudePhaseAssignments | `{"sdd-apply": {Model: "opus", Effort: "max"}}` |
  | Persona | `neutral` |
  | PersonaPresent | true |
  | LastUpdateCheck | pointer to 2026-08-12 09:30:00 UTC |
  | PendingSync | true |
  | RDDMode | `off` |
  | RDDModeRecordedAt | pointer to 2026-08-12 09:00:00 UTC |

  Every other field (`LastSyncedAt`, `OrchestratorMode`) stays zero.
- The legacy one-line document `{"installed_agents":["claude-code"]}` followed by `\n` is used by four tests; a
  constant for it is fine.

### TestWriteReconciledAcceptsDesiredStateVisibleAfterWriteError

A write that fails is reconciled against what is visible on disk. Home; `desired = {InstalledAgents: ["opencode"]}`.
`Write(home, desired)` (fatal); read `Path(home)` bytes as `data`. Rename `Path(home)` to
`<home>/.lsh/persisted-state.json` (`target`), then create a symlink at `Path(home)` pointing at the absolute
`target` (skip with "state symlink unavailable" if that fails). `WriteReconciled(home, desired)` must return nil
(fatal). The bytes of `target` still equal `data` exactly.

### TestLegacyStateWithRetiredAgentsLoads

Write raw (no trailing newline):

```
{"installed_agents":["claude-code","antigravity","gemini-cli","cursor","kiro-ide","kimi","qwen-code","windsurf","kilocode","vscode-copilot","github-copilot-cli","openclaw","trae-ide","hermes","conductor"],"antigravity_model_assignments":{"lsh-judge-a":"pro"},"kiro_model_assignments":{"default":"auto"},"claude_model_assignments":{"default":"sonnet"}}
```

`Read` → no error (fatal). `ClaudeModelAssignments["default"] == "sonnet"` (fatal). `InstalledAgents` is non-empty
and its first element is `claude-code` (fatal; the recorded list is kept verbatim).

### TestInstallStatePreservesEveryField

Two subtests, each starting from a fresh `everyFieldInstallState()` as input. Expected result = the same value with
`StrictTDD = false` (the retired toggle is never persisted or propagated). Compare the whole struct with
`reflect.DeepEqual` (fatal, both printed with `%#v`).

1. `JSON round-trip`: `writeThenRead` on a fresh temp home. Expected as above.
2. `MergeAgents`: `MergeAgents(input, ["opencode", "codex"])`. Expected as above with `InstalledAgents =
   ["claude-code", "opencode", "codex"]` (dedup, append order).

Note the round trip must restore `PersonaPresent = true` (persona key present) and keep time pointers equal under
`DeepEqual` (UTC, no monotonic reading).

### TestMergeAgents

`MergeAgents` appends new agents in order, drops duplicates, and keeps other fields. Shared values:
`claudeAssignments = {"sdd-explore": "sonnet", "sdd-archive": "haiku"}`, `communityTools = ["codegraph"]`.

| Subtest name | Existing state | New agents | Want InstalledAgents |
|---|---|---|---|
| `empty existing state gets new agent` | `{}` | `["pi"]` | `["pi"]` |
| `existing single agent plus new agent appended` | agents `["claude-code"]` | `["opencode"]` | `["claude-code", "opencode"]` |
| `duplicate agent is deduped` | agents `["opencode", "vscode-copilot", "codex"]` | `["opencode"]` | `["opencode", "vscode-copilot", "codex"]` |
| `existing multiple agents plus new agent appended` | agents `["opencode", "vscode-copilot", "codex"]` | `["pi"]` | `["opencode", "vscode-copilot", "codex", "pi"]` |
| `model_assignments preserved across merge` | agents `["opencode"]`, CommunityTools `communityTools`, CommunityToolsConfigured true, ClaudeModelAssignments `claudeAssignments`, Persona `gentleman` | `["pi"]` | `["opencode", "pi"]` |

Per row (errors, not fatal): `InstalledAgents` deep-equals the want; `ClaudeModelAssignments` deep-equals the
existing value (nil stays nil); `Persona` equals the existing value; `CommunityTools` deep-equals the existing value
and `CommunityToolsConfigured` equals the existing value.

### TestCommunityToolsRoundTrip

`writeThenRead({InstalledAgents: ["opencode"], CommunityTools: ["codegraph"], CommunityToolsConfigured: true})`:
`CommunityTools` deep-equals `["codegraph"]` and `CommunityToolsConfigured` is true (fatal).

### TestLegacySDDDecodesButNeverRestoresActiveSelection

1. `json.Unmarshal` of `{"selection_configured":true,"components":["sdd","engram"],"sdd_mode":"multi","strict_tdd":true}`
   into an `InstallState` (fatal on error). `Components` contains `sdd` and `SDDMode == multi` (fatal).
2. `RestoreSelection` into an empty `model.Selection`. The selection must not have component `sdd`
   (`HasComponent`), must have `SDDMode == ""`, must have component `engram`, and `StrictTDD` false (fatal).
3. A fresh `InstallState`; `SetSelection(model.Selection{Components: [engram, sdd], SDDMode: multi, StrictTDD:
   true})`. Its `Components` must not contain `sdd`, `SDDMode == ""`, `StrictTDD` false (fatal).

### TestSelectionRoundTripPreservesPresenceAndExplicitEmpty

Three cases in a loop (no subtests; each gets its own temp home); `writeThenRead` may not be used because a read
error is part of the combined check — `Write` fatal on error, then `Read`. The case fails (error, with the index)
when `Read` returns an error or any of these differ: `SelectionConfigured`; `Components` and `Skills` by
`slices.Equal` (so nil and empty are equal); `Preset`; `SDDMode`; or `got.StrictTDD` is true.

| # | Input |
|---|---|
| 0 | SelectionConfigured true, Components `[sdd]`, Skills `[sdd-init]`, Preset `custom`, SDDMode `multi`, StrictTDD true |
| 1 | SelectionConfigured true, Components empty non-nil, Skills empty non-nil, Preset `custom` |
| 2 | InstalledAgents `["opencode"]` only |

### TestLegacyStrictTDDValuesDecodeButNeverWriteOrRestore

Subtests `true` and `false` (the JSON literal `v`):

1. `json.Unmarshal` of `{"selection_configured":true,"strict_tdd":<v>,"persona":"neutral"}` (fatal on error).
2. `selection := model.Selection{StrictTDD: true}`; `RestoreSelection(&selection)`; then `selection.StrictTDD` is
   false and `selection.Persona == ""` (fatal).
3. `Write(home, legacy)` (fatal). The raw file must not contain `"strict_tdd"` and must contain `"persona": "neutral"`
   (with one space after the colon); a read error also fails (fatal).

### TestWriteAndRead

`writeThenRead({InstalledAgents: ["claude-code", "opencode"]})`; `InstalledAgents` deep-equals that list.

### TestPersonaRoundTrip

Subtests `gentleman`, `neutral`, `custom`: `writeThenRead({InstalledAgents: ["claude-code"], Persona: <name>})`;
`Persona == <name>`.

### TestPersonaBackwardCompat

`writeThenRead({InstalledAgents: ["claude-code"]})`; `Persona == ""`.

### TestPersonaPresenceDistinguishesOmittedAndExplicitEmpty

Raw file, then `Read` (fatal on error); `PersonaPresent` must equal the want (fatal).

| Subtest | Raw state | PersonaPresent |
|---|---|---|
| `omitted` | `{"installed_agents":["pi"]}` | false |
| `explicit empty` | `{"installed_agents":["pi"],"persona":""}` | true |

### TestReadRejectsAmbiguousPersistedPersona

Raw file, then `Read` must fail (fatal "want error containing …" if nil) and the error text must contain the
substring (fatal). The raw strings are the exact bytes on disk; `o` and `ſ` are literal six-character JSON
escapes in the file, not decoded characters.

| Subtest | Raw state | Error contains |
|---|---|---|
| `null document` | `null` | `must contain a JSON object` |
| `padded null document` | space, newline, space, `null`, space, newline (` \n null \n`) | `must contain a JSON object` |
| `duplicate unknown then neutral` | `{"persona":"unknown","persona":"neutral"}` | `duplicate "persona" keys` |
| `duplicate neutral then unknown` | `{"persona":"neutral","persona":"unknown"}` | `duplicate "persona" keys` |
| `duplicate valid values` | `{"persona":"neutral","persona":"gentleman"}` | `duplicate "persona" keys` |
| `duplicate via unicode escape` | `{"persona":"unknown","persona":"neutral"}` | `duplicate "persona" keys` |
| `case variant alone` | `{"installed_agents":["pi"],"Persona":""}` | `"Persona" must be spelled "persona"` |
| `case variant before canonical` | `{"PERSONA":"unknown","persona":"neutral"}` | `"PERSONA" must be spelled "persona"` |
| `case variant after canonical` | `{"persona":"unknown","Persona":"neutral"}` | `"Persona" must be spelled "persona"` |
| `unicode fold variant` | `{"persona":"unknown","perſona":"neutral"}` | `must be spelled` |

### TestReadNullStateAdvisesRestoreNotReset

Raw `null`; `Read` must fail (fatal). The message must not contain `{}` and must contain
`restore a valid state file from a backup that keeps your intended persona and installation settings` (fatal).

### TestReadAcceptsUnambiguousPersistedPersona

Raw file, then `Read` (fatal on error); `Persona` and `PersonaPresent` must both match (fatal). `o` is a literal
escape in the file.

| Subtest | Raw state | Persona | PersonaPresent |
|---|---|---|---|
| `canonical` | `{"installed_agents":["pi"],"persona":"neutral"}` | `neutral` | true |
| `canonical escaped` | `{"persona":"custom"}` | `custom` | true |
| `missing legacy field` | `{"installed_agents":["pi"]}` | `` (empty) | false |
| `empty object` | `{}` | `` | false |
| `explicit null value` | `{"persona":null}` | `` | true |
| `nested persona keys` | `{"claude_model_assignments":{"persona":"a","Persona":"b"},"persona":"gentleman"}` | `gentleman` | true |

### TestReadKeepsRejectingNonObjectAndTrailingDocuments

Loop (no subtests, fresh temp home each). Each raw document must make `Read` fail (fatal, quoting the input):
`[]`, `"persona"` (a JSON string, quotes included), `1`, `{} {}`, `{"persona":"neutral"} null`, `{"persona":`.

### TestWriteCreatesStateDir

`Write(home, {InstalledAgents: ["opencode"]})` (fatal); `os.Stat(<home>/.lsh)` succeeds (error otherwise).

### TestWriteStateFilePath

`Path(home) == filepath.Join(home, ".lsh", "state.json")` (requires `LSH_HOME` empty).

### TestReadMissing

No file written. `Read(home)` must return a non-nil error (fatal). The original only logs (does not fail) when the
error is not an `os.IsNotExist` error; that log line is optional.

### TestReadCorrupt

Raw `not valid json {{{{`; `Read` must fail (fatal).

### TestWriteOverwrite

`Write {InstalledAgents: ["claude-code"]}`, then `Write {InstalledAgents: ["opencode", "gemini-cli"]}` (fatal each);
`Read` → `InstalledAgents` deep-equals `["opencode", "gemini-cli"]`.

### TestWriteFailurePreservesExistingState

`original = {InstalledAgents: ["opencode"], Persona: "neutral", PersonaPresent: true}`; `Write` it (fatal). Rename
`Path(home)` to `<home>/.lsh/persisted-state.json` and symlink `Path(home)` to that absolute path (skip "state symlink
unavailable" on failure). `Write(home, {InstalledAgents: ["claude-code"]})` must return an error (fatal "want atomic
replacement refusal" when nil). `Read(home)` (fatal on error, reading through the symlink) deep-equals `original`.

### TestWriteEmptyAgents

`writeThenRead({InstalledAgents: []string{}})`; `len(InstalledAgents) == 0`.

### TestModelAssignmentsRoundTrip

`writeThenRead({InstalledAgents: ["claude-code"], ClaudeModelAssignments: {"orchestrator": "opus", "sdd-explore":
"sonnet", "sdd-propose": "fable", "sdd-archive": "haiku"}})`; the map deep-equals the input.

### TestClaudePhaseAssignmentsRoundTrip

`writeThenRead({InstalledAgents: ["claude-code"], ClaudePhaseAssignments: {"sdd-apply": {Model: "sonnet", Effort:
"max"}, "sdd-archive": {Model: "haiku"}}})`; the map deep-equals the input (empty `Effort` stays empty).

### TestLegacyModelAssignmentsFieldIsIgnored

Raw (with trailing `\n`):
`{"installed_agents":["opencode"],"model_assignments":{"sdd-apply":{"provider_id":"anthropic","model_id":"claude-opus-4"}}}`.
`Read` (fatal on error); `InstalledAgents` deep-equals `["opencode"]`.

### TestBackwardCompatNoAssignments

Raw legacy one-liner `{"installed_agents":["claude-code"]}\n`. `Read` (fatal); `InstalledAgents` deep-equals
`["claude-code"]`; `ClaudeModelAssignments` is nil.

### LastUpdateCheck group

- **TestLastUpdateCheck_RoundTrip**: `ts` = 2026-06-14 12:00:00 UTC. `writeThenRead({InstalledAgents:
  ["claude-code"], LastUpdateCheck: &ts})`: the pointer is non-nil and `.Equal(ts)`. The raw file contains
  `last_update_check`.
- **TestLastUpdateCheck_OmitWhenZero**: `Write {InstalledAgents: ["claude-code"]}`; raw file does not contain
  `last_update_check`.
- **TestLastUpdateCheck_BackwardCompat**: raw legacy one-liner; `Read` (fatal); `LastUpdateCheck` is nil.
- **TestMergeAgents_PreservesLastUpdateCheck**: `ts` = 2026-06-14 10:00:00 UTC; `MergeAgents({InstalledAgents:
  ["claude-code"], LastUpdateCheck: &ts}, ["opencode"])`; result pointer non-nil and `.Equal(ts)`.

### PendingSync group

- **TestPendingSync_RoundTrip**: `writeThenRead({InstalledAgents: ["claude-code"], PendingSync: true})`:
  `PendingSync` true; raw file contains `pending_sync`.
- **TestPendingSync_OmitWhenFalse**: `Write {InstalledAgents: ["claude-code"]}`; raw does not contain
  `pending_sync`.
- **TestPendingSync_BackwardCompat**: raw legacy one-liner; `Read`; `PendingSync` false.
- **TestMergeAgents_PreservesPendingSync**: `MergeAgents({InstalledAgents: ["claude-code"], PendingSync: true},
  ["opencode"])`; `PendingSync` true.

### RDDMode group

- **TestRDDMode_RoundTrip**: `recorded = time.Now().UTC().Truncate(time.Second)`. `writeThenRead({InstalledAgents:
  ["claude-code"], RDDMode: "off", RDDModeRecordedAt: &recorded})`: `RDDMode == "off"`; `RDDModeRecordedAt`
  non-nil and `.Equal(recorded)`; raw file contains both `rdd_mode` and `rdd_mode_recorded_at`.
- **TestRDDMode_BackwardCompat**: raw legacy one-liner; `Read` (fatal); `RDDMode == ""` and `RDDModeRecordedAt` nil;
  then the raw file still does not contain `rdd_mode` (reading must not rewrite the file).
- **TestMergeAgents_PreservesRDDMode**: `recorded = time.Now().UTC()` (not truncated);
  `MergeAgents({InstalledAgents: ["claude-code"], RDDMode: "off", RDDModeRecordedAt: &recorded}, ["opencode"])`:
  `RDDMode == "off"`, pointer non-nil and `.Equal(recorded)`.

### LastSyncedAt group

- **TestLastSyncedAt_RoundTrip**: `ts` = 2026-08-30 12:00:00 UTC. `writeThenRead({InstalledAgents: ["codex"],
  LastSyncedAt: &ts})`: pointer non-nil and `.Equal(ts)`; raw contains `last_synced_at`.
- **TestLastSyncedAt_OmitWhenZero**: `Write {InstalledAgents: ["codex"]}`; raw does not contain `last_synced_at`.
- **TestLastSyncedAt_BackwardCompat**: raw `{"installed_agents":["codex"]}\n`; `Read` (fatal); `LastSyncedAt` nil.
- **TestMergeAgents_PreservesLastSyncedAt**: `ts` = 2026-08-30 10:00:00 UTC; `MergeAgents({InstalledAgents:
  ["codex"], LastSyncedAt: &ts}, ["opencode"])`; pointer non-nil and `.Equal(ts)`.

### TestLegacyStateWithPiAndOpenCodeFieldsLoadsAndDropsThem

Raw (no newline):
`{"installed_agents":["pi","claude-code"],"pi_background_subagents":"on","opencode_background_subagents":"off"}`.
`Read` (fatal); `InstalledAgents` contains `claude-code` (fatal). `Write(home, got)` (fatal); the rewritten raw file
contains neither `pi_background_subagents` nor `opencode_background_subagents` (fatal, naming the field).

### TestLegacyStateWithOpenCodeFieldsLoads

Raw:
`{"installed_agents":["opencode","claude-code"],"opencode_background_subagents":"on","model_assignments":{"gentle-orchestrator":{"provider_id":"anthropic","model_id":"claude-opus-4"}}}`.
`Read` (fatal); `InstalledAgents` contains `claude-code` (fatal).

### TestLegacyStateWithCodexFieldsLoads

Raw:
`{"installed_agents":["codex","claude-code"],"codexModelAssignments":{"sdd-apply":"high"},"codexOrchestratorAssignment":{"model":"gpt-5.6","effort":"high"},"codexServiceTier":"priority","codexCarrilModelAssignments":{"sdd-strong":"gpt-5.6-sol"},"codexPhaseModelAssignments":{"sdd-init":"gpt-5.6-luna"}}`.
`Read` (fatal); `InstalledAgents` contains `claude-code` (fatal). `Write(home, got)` (fatal); the rewritten raw file
contains none of `codexModelAssignments`, `codexOrchestratorAssignment`, `codexServiceTier`,
`codexCarrilModelAssignments`, `codexPhaseModelAssignments` (error per key found).

### TestReadDropsRetiredComponentIDs

Raw `{"installed_agents":["claude-code"],"components":["persona","opencode-gentle-logo","sdd","skills"]}`. `Read`
(fatal); `Components` deep-equals `[persona, sdd, skills]` (order kept, `opencode-gentle-logo` dropped; `sdd` is
kept on read).

### TestReadDropsRetiredThemeComponentIDs

Raw `{"installed_agents":["claude-code"],"components":["persona","theme","claude-theme","skills"]}`. `Read`;
`Components` deep-equals `[persona, skills]`.

### TestEffectiveOrchestratorMode

Full delegation is the only mode. For each stored `OrchestratorMode` value, `InstallState{OrchestratorMode:
v}.EffectiveOrchestratorMode()` must equal `full-delegation` (error per row, naming the stored value): `""`,
`organic`, `full-delegation`, `bogus`, `Organic`.

---

## Cross-file dependencies

Checked by compiling each package with the four originals replaced by bare package clauses (`go test -overlay … -run
'^$'`):

- **`internal/components`**: the kept file `delivery_guarantee_installed_test.go` (K4, package `components_test`)
  uses `claudeAdapter` (lines 87, 122) and `readTestFile` (lines 95, 130) from `golden_test.go`. The new
  `installed_golden_test.go` must define both with the same names and signatures, or K4 must land first with its own
  copies. Nothing else in the package uses `update`, `assertGolden`, `goldenDir`, `toStringSlice` or
  `firstDiffIndex`.
- **`internal/backup`**: nothing. `overrideHomeForBackup` and `newSnapshotter` are used only inside
  `snapshot_dir_fsync_test.go`; `restore_test.go` (K1, package `backup`) builds its own snapshotter inline. The
  external contract tests (`backup_contract_test.go`, `compat_contract_test.go`, `confinement_test.go`) are package
  `backup_test` and cannot see internal test helpers.
- **`internal/state`**: nothing. `fullyPopulatedInstallState`, `contains` and `findSub` are local.
- **Name clashes to avoid.** In package `backup`, only `restore_test.go` shares the namespace today (it declares only
  `Test…` functions); K1 may add helpers, so keep the proposed helper names (`pinBackupRoots`,
  `writeLegacyManifest`, `marshalManifest`, `roundTripManifest`, `newBackupDir`, `symlinkEntry`). In package
  `components_test`, `delivery_guarantee_installed_test.go` declares `installedDeliveryGuaranteeInvariant`,
  `deliveryGuaranteePhrases`, `installedFullFailureContract`, `fullPositiveFailureContract`,
  `fullOppositeFailureContract`, `normalizeInstalledDeliveryGuarantee`, `missingInstalledDeliveryGuarantees`,
  `assertDeliveryGuarantee`, `assertRejectsOppositeFailureContract`; none conflicts. In package `state` no other
  internal test file exists.

## Testdata that is not K5's

`internal/backup/testdata/compat.golden`, `internal/backup/testdata/compat/**` (32 files),
`internal/state/testdata/compat.golden` and `internal/state/testdata/compat/**` (61 files) belong to the kept
`compat_contract_test.go` files (flags `-update-backup-golden`, `-update-state-golden`). None of the four K5 files
reads them. Leave them alone.

## References (git grep of the basenames)

Update these in the same commit (rename the file, keep the test names):

- `docs/specs/go/backup.md:876-884` lists `manifest_test.go` and its 20 tests; `:899-901` lists
  `snapshot_dir_fsync_test.go` and its 6 tests; `:182` names `snapshot_dir_fsync_test.go` as a user of the unexported
  `Snapshotter.now` field (after the rewrite only `restore_test.go` uses it).
- `docs/specs/go/state.md:817-839` lists `state_test.go` "(uses `stateDir`)" and its tests; `:208` says
  `state_test.go` joins `stateDir`. (`:814` and `:209` name `manifest_test.go` in `internal/state`, which is already
  deleted; not K5.)
- `docs/specs/go/components-persona.md:46` and `docs/specs/go/components-skills.md:47` name
  `internal/components/golden_test.go` and give the golden directory as `internal/testdata/golden` (wrong: it is the
  repository-root `testdata/golden`).
- `docs/specs/prompts/core/README.md:68`, `core/engram-protocol.md:87`, `core/output-style-neutral.md:65`,
  `core/persona-neutral-residual.md:38-39,59`, `core/persona-neutral.md:91`, `core/rule-commits.md:21,32`,
  `skills/README.md:62`: point at `golden_test.go` by line number (`:74`, `:79`, `:113`, `:122`, `:134-149`,
  `:150`). `rule-commits.md:21` and the `:59`/`:91`/`:32` lines also name `internal/components/persona/rules_test.go:14`
  as a second copy of the commits literal; that file no longer exists.
- `docs/research/prompt-inventory.md:1877`: golden table naming `golden_test.go`.
- `docs/specs/go/test-triage.md:71` (K5 row) and `docs/specs/go/test-triage.tsv:84, 87, 416, 613` (the four rows).
- Not about this repo's file: `eval/orchestration/tasks/project-conventions/fixture/CLAUDE.md:3` mentions a
  `golden_test.go` of the eval fixture.
- Docs that cite the `-update` command (must keep working): `CLAUDE.md:17`, `docs/research/prompt-style-guide.md:270`,
  `docs/research/prompt-inventory.md:477`, `docs/specs/prompts/skills/go-testing.md:58`, and the prompt specs above.

## Verification for the writer

1. `go vet ./internal/backup ./internal/state ./internal/components`.
2. `go test -count=1 ./internal/backup ./internal/state ./internal/components` with the originals deleted; test
   counts 26, 48 and 6 (plus the kept tests).
3. `go test ./internal/components -update`, then `git status --porcelain testdata/golden` must be empty (the update
   path writes identical bytes).
4. `go test ./internal/gofmtcheck` (gofmt on tracked files).

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/backup/manifest_test.go` | deleted; rewritten as `internal/backup/manifest_metadata_test.go` (this unit) |
| `internal/backup/restore_test.go` | deleted; rewritten as `internal/backup/restore_regression_test.go` (`tests-k1.md`) |
| `internal/backup/snapshot_dir_fsync_test.go` | deleted; rewritten as `internal/backup/path_kind_restore_test.go` (this unit) |
| `internal/components/delivery_guarantee_installed_test.go` | deleted; it only scanned source or asset text; current tests in its directory: `internal/components/engram_installed_delivery_test.go`, `internal/components/installed_golden_test.go` |
| `internal/components/golden_test.go` | deleted; rewritten as `internal/components/installed_golden_test.go` (this unit) |
| `internal/components/persona/rules_test.go` | deleted; covered by `internal/components/persona/persona_contract_test.go` |
| `internal/state/manifest_test.go` | deleted; covered by `internal/state/compat_contract_test.go`, `internal/state/state_contract_test.go` |
| `internal/state/state_test.go` | deleted; rewritten as `internal/state/install_state_compat_test.go` (this unit) |
