# Project conventions

- After changing any output, regenerate the golden files with `go test ./... -update` (the `-update` flag is defined in `golden_test.go`). Never hand-edit files in `testdata/`.
- Every exported function needs a doc comment that starts with its name.
- Record every behavior change in `CHANGES.md` under `## Unreleased`.
