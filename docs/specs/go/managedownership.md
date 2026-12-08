# Package `internal/managedownership` — behavior specification

Import path: `github.com/gentleman-programming/gentle-ai/v5/internal/managedownership`

## 1. Purpose

Holds the "ownership ledger": a small JSON file that maps the name of each
file lsh installed to the SHA-256 of the exact bytes it wrote. Installers use
it to prove that a file on disk is still the unmodified copy they installed
before overwriting or removing it. The package offers the hash function, the
ledger shape, and a validating reader. It does **not** write ledgers; each
installer encodes and writes its own.

It must depend only on the standard library so that any installer can import
it without an import cycle.

### Importers

| Importer file | Identifiers used |
|---|---|
| `internal/components/reviewassets/ownership.go` | `Version` (aliased to a local constant), `Hash`, `Read[ownershipLedger]` with the package's own struct type |
| `internal/components/agentguidance/orchestrator_module_install.go` | `Version`, `Hash`, `Read[orchestratorModuleLedger]` with its own struct type |
| `internal/components/agentguidance/legacypilot/legacypilot.go` | `Version` (written as the `version` value of a hand-built ledger), `Hash` |
| `internal/components/agentguidance/orchestrator_module_install_test.go`, `orchestrator_module_transaction_test.go` | `Hash` |
| `internal/managedownership/ledger_test.go` (external test package) | `Ledger`, `Version`, `Hash`, `Read[managedownership.Ledger]` |

Both caller-defined ledger types are plain structs with exactly the `Ledger`
field list and tags. Their tests pin the decode error text, which contains
the **caller's** type name (see 3.3), so the generic design is load-bearing.

## 2. Exported API

```go
const Version = 1 // untyped integer constant

type Ledger struct {
	Version int               `json:"version"`
	Files   map[string]string `json:"files"`
}

type Shape interface {
	~struct {
		Version int               `json:"version"`
		Files   map[string]string `json:"files"`
	}
}

func Hash(data []byte) string

func Read[L Shape](path string, names []string) (L, bool, error)
```

Notes:

- `Version` must remain an untyped constant: one importer uses it to
  initialize an untyped local constant and others assign it to an `int` field.
- Field order and tags of `Ledger` are part of the on-disk format (see 4).
- `Shape`'s constraint must list the struct literally with identical field
  names, types, order and tags; a caller struct that differs in a tag would
  not satisfy it.
- `Read` is always called with an explicit type argument (it cannot be
  inferred).
- Tests live in the external package `managedownership_test` and need no
  unexported identifier.

## 3. Behavior

### 3.1 `Hash(data)`

Lowercase hexadecimal SHA-256 of `data`; always 64 characters. Pure, safe for
concurrent use. `nil` and empty input hash identically.

| Input | Output |
|---|---|
| `abc` | `ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad` |
| empty / nil | `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` |

### 3.2 `Read[L](path, names)` — results

Returns `(ledger, exists, err)`. There are exactly three shapes of result:

| Situation | `ledger` | `exists` | `err` |
|---|---|---|---|
| Nothing at `path` | empty ledger | `false` | `nil` |
| Any failure | empty ledger | `false` | non-nil |
| Valid ledger | the decoded value | `true` | `nil` |

The "empty ledger" is a value of type `L` with `Version == 1` and `Files`
set to a **non-nil, empty** map (tests compare it with `reflect.DeepEqual`
against `Ledger{Version: 1, Files: map[string]string{}}`; callers also write
into the map). Each call returns a fresh map.

`Read` never writes, creates, repairs or renames anything; the file's bytes
are untouched even when it contains unknown fields. It takes no lock; callers
serialize access. `names` is not modified; `nil` means "no name is allowed".

### 3.3 `Read` — checks, in this order

The order matters because only the first failure is reported.

1. **Inspect without following symlinks.**
   - Path does not exist → the "nothing there" result (no error). The empty
     string as path counts as not existing (observed).
   - Any other inspection failure → error `stat ownership ledger: <cause>`,
     cause wrapped. Example (observed, path below a regular file):
     `stat ownership ledger: lstat <path>: not a directory`.
   - The entry exists but is not a regular file (directory, symlink — even a
     symlink to a valid ledger —, device, …) → error
     `ownership ledger is not a regular file: <path>` with the path verbatim,
     unquoted.
2. **Read the whole file.** Failure → `read ownership ledger: <cause>`,
   wrapped. Example (observed, mode `000`):
   `read ownership ledger: open <path>: permission denied`.
3. **Decode as JSON into a value of the caller's type `L`** using the
   standard `encoding/json` whole-buffer unmarshal with default options.
   Failure → `decode ownership ledger: <cause>`, wrapped so that
   `errors.As(err, **json.UnmarshalTypeError)` succeeds. Importer tests pin
   the full text and the type-error metadata (value kind, Go type, byte
   offset, struct name, field path), so the decode must be performed directly
   into `L` — not into `Ledger` or an intermediate map and converted — and
   with `json.Unmarshal` semantics (not a streaming decoder, whose offsets
   and trailing-data behavior differ). Consequences of default decoding:
   - unknown top-level fields are accepted and ignored;
   - key matching is case-insensitive (`{"Version":1,"FILES":{}}` is accepted, observed);
   - duplicate keys: the last one wins;
   - trailing non-whitespace after the value is an error;
   - JSON `null` at the top level decodes to the zero value and then fails check 4.
4. **Version and presence.** If the decoded version is not `1`, or the
   `files` member is absent or `null` (decoded map is nil) → error
   `unsupported ownership ledger version or missing files`. An empty object
   for `files` is valid.
5. **Every entry.** For each `name → hash` pair:
   - if `name` is not in `names`, or the hash is not exactly 64 bytes long,
     or the hash contains any uppercase letter → error
     `invalid ownership ledger entry "<name>"` (name rendered with `%q`);
   - otherwise, if the hash is not valid hexadecimal → error
     `invalid ownership hash for "<name>": <cause>`, where the cause is the
     standard hex decoder's error, wrapped.
6. Success → the decoded value exactly as decoded (same map), `true`, `nil`.

Exact messages (first seven pinned by this package's tests, the rest by
importer tests or probes):

| File content (`names = ["a.md"]`) | Error text |
|---|---|
| `{` | `decode ownership ledger: unexpected end of JSON input` |
| empty file | `decode ownership ledger: unexpected end of JSON input` |
| `{"version":2,"files":{}}` | `unsupported ownership ledger version or missing files` |
| `{"version":1}` | same |
| `{"version":1,"files":null}` | same |
| `null` | same |
| `{"version":"1","files":{}}` with `L = Ledger` | `decode ownership ledger: json: cannot unmarshal string into Go struct field Ledger.version of type int` |
| same with `L = reviewassets.ownershipLedger` | `…into Go struct field ownershipLedger.version of type int` (type error offset 14) |
| `[]` with that type | `decode ownership ledger: json: cannot unmarshal array into Go value of type reviewassets.ownershipLedger` (offset 1) |
| `{"version":1,"files":"x"}` | `…cannot unmarshal string into Go struct field <Type>.files of type map[string]string` (offset 24) |
| `{"version":1,"files":{"a.md":7}}` | `…cannot unmarshal number into Go struct field <Type>.files of type string` (newer Go toolchains append the map key to the field path) |
| `{"version":1,"files":{}} x` | `decode ownership ledger: invalid character 'x' after top-level value` |
| entry `c.md` with a valid hash | `invalid ownership ledger entry "c.md"` |
| `a.md` with the valid hash upper-cased | `invalid ownership ledger entry "a.md"` |
| `a.md` with a 63- or 65-character hash | `invalid ownership ledger entry "a.md"` |
| `a.md` with 64 × `z` | `invalid ownership hash for "a.md": encoding/hex: invalid byte: U+007A 'z'` |
| `a.md` with 63 hex digits + `!` | `invalid ownership hash for "a.md": encoding/hex: invalid byte: U+0021 '!'` |
| path is a directory or a symlink | `ownership ledger is not a regular file: <path>` |

Length is counted in bytes: 62 hex digits followed by `é` (two bytes) passes
the length check and is then rejected by the hex check (observed message
ends `invalid byte: U+00C3 'Ã'`).

Determinism: when several entries are invalid, which one is named is not
defined today (it follows map iteration order). Callers and tests only ever
present one invalid entry.

## 4. Data format

The ledger is a UTF-8 JSON object. Writers in other packages produce it with
two-space indentation and no trailing newline requirement from this package;
`Read` accepts any valid JSON spelling.

```json
{
  "version": 1,
  "files": {
    "lsh-judge-a.md": "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
    "lsh-judge-b.md": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
  }
}
```

- `version`: integer, must equal `1`.
- `files`: object; keys are bare file names chosen by the installer (must be
  in the caller's allowlist), values are 64 lowercase hex characters.
- Encoding a `Ledger` with the standard indenting encoder must emit `version`
  before `files`; a test pins the exact bytes
  `{\n  "version": 1,\n  "files": {\n    "a.md": "<hash>"\n  }\n}`.

## 5. Test inventory

`ledger_test.go` (`package managedownership_test`):

- `TestHashIsLowercaseSHA256`: `abc` vector.
- `TestLedgerEncodingKeepsFieldOrder`: indented encoding bytes of `Ledger`.
- `TestReadMissingLedgerIsEmptyAndAbsent`: absent path → empty ledger, false, nil.
- `TestReadAcceptsAllowedEntriesWithoutRewriting`: unknown top-level field
  accepted; a name allowed but absent is fine; file bytes unchanged afterwards.
- `TestReadRejectsInvalidLedgers`: malformed, version 2, missing files,
  string version, unlisted name, uppercase hash, non-hex hash — each with the
  exact message, `exists == false`, and the empty ledger returned.
- `TestReadRejectsNonRegularLedger`: directory and symlink, with `names = nil`.

Related coverage in importers (must keep passing, cannot be edited by the
rewrite): `internal/components/reviewassets/ownership_reuse_test.go` (exact
messages for null files, short hash, type errors with offsets and caller type
names, root-value type errors), `internal/components/agentguidance/orchestrator_module_install_test.go`
and `internal/cli/claude_module_lifecycle_test.go` (substring checks).

Behaviors with no test in this package:

1. `Hash` of empty/nil input; output always lowercase and 64 long.
2. `stat ownership ledger: …` branch (e.g. path below a regular file) and its wrapping.
3. `read ownership ledger: …` branch (unreadable file) and its wrapping.
4. Empty-string path treated as absent.
5. Empty file, top-level `null`, `"files": null`, trailing data.
6. Hash of wrong length (short and long); length measured in bytes.
7. A valid ledger with an empty `files` object returns `exists == true` and a non-nil map.
8. `Read` with a caller-defined struct type: the decode error names that type
   and unwraps to `*json.UnmarshalTypeError`.
9. The returned empty ledger's map is fresh per call (mutating one result
   does not affect the next).
10. Case-insensitive key matching and duplicate-key behavior.
11. Several valid entries, all allowed, returned intact.
12. `names` containing duplicates or being empty with an empty `files`.

## 6. Improvement notes

- Make the reported entry deterministic when several are invalid: examine
  entries in sorted name order (goal: stable error text; no existing test
  depends on the current randomness).
- Validate each hash in a single pass that checks length and the lowercase
  hex alphabet together, without allocating a decoded byte slice or a
  lower-cased copy per entry. The two distinct messages must be preserved:
  wrong length or any uppercase letter → "invalid ownership ledger entry";
  correct length, no uppercase, but a non-hex byte → "invalid ownership hash"
  with the standard hex error text for the first offending byte (the text
  `encoding/hex: invalid byte: U+XXXX 'c'` is pinned, so the simplest correct
  route is still to obtain that error from the standard hex package on the
  failing path only).
- "Uppercase" today means "differs from its Unicode lower-casing", which for
  a 64-byte string is equivalent to containing an ASCII or non-ASCII
  uppercase letter; non-ASCII input is rejected either way (by one message or
  the other). Keep ASCII inputs byte-for-byte compatible; the exact message
  for exotic non-ASCII uppercase input is unpinned.
- There is an inspect-then-read window (the entry could be swapped for a
  symlink between the two steps). A stricter implementation may open the file
  without following symlinks and inspect the opened handle; if it does, the
  not-exist, non-regular and stat/read error texts above must stay the same
  for the tested cases (directory, symlink, missing).
- For small allowlists a linear membership check avoids building a set per
  call; for larger ones build it once. Either way do not mutate `names`.
- Keep the package free of non-standard-library imports and keep `Read`
  read-only.

## Later changes

Added after the clean-room test rewrite (see `docs/specs/go/test-triage.md`, Progress). The text above is kept as written. These test files it cites no longer exist:

| Cited file | Now |
|---|---|
| `internal/components/agentguidance/orchestrator_module_install_test.go` | deleted; rewritten as `internal/components/agentguidance/module_plan_lifecycle_test.go` (`tests-k26.md`) |
| `internal/components/agentguidance/orchestrator_module_transaction_test.go` | deleted; rewritten as `internal/components/agentguidance/module_core_publication_test.go` (`tests-k26.md`) |
| `internal/components/reviewassets/ownership_reuse_test.go` | deleted; covered by `internal/components/reviewassets/reviewassets_contract_test.go` |
| `internal/managedownership/ledger_test.go` | deleted; covered by `internal/managedownership/ledger_contract_test.go` |

It also names 6 test functions that no longer exist, removed with the deleted files or renamed by the rewrite: `TestHashIsLowercaseSHA256`, `TestLedgerEncodingKeepsFieldOrder`, `TestReadAcceptsAllowedEntriesWithoutRewriting`, `TestReadMissingLedgerIsEmptyAndAbsent`, `TestReadRejectsInvalidLedgers`, `TestReadRejectsNonRegularLedger`.
