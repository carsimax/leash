package mutationjournal_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/mutationjournal"
)

const emptySHA = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

func contractRoot(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

func contractWriteFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func contractRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func contractPerm(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func contractErrText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestContractOwnedFileJSONShape(t *testing.T) {
	before := "old"
	for _, test := range []struct {
		name  string
		value mutationjournal.OwnedFile
		want  string
	}{
		{"zero", mutationjournal.OwnedFile{}, `{"after":"","afterHash":"","overlay":false}`},
		{"created", mutationjournal.OwnedFile{After: "x", AfterHash: "h", Mode: 0o600}, `{"after":"x","afterHash":"h","overlay":false,"mode":384}`},
		{"full", mutationjournal.OwnedFile{Before: &before, After: "new", AfterHash: "h", Overlay: true, Adopted: true, Mode: 0o644}, `{"before":"old","after":"new","afterHash":"h","overlay":true,"adopted":true,"mode":420}`},
	} {
		encoded, err := json.Marshal(test.value)
		if err != nil {
			t.Fatal(err)
		}
		if string(encoded) != test.want {
			t.Errorf("%s: %s, want %s", test.name, encoded, test.want)
		}
		var decoded mutationjournal.OwnedFile
		if err := json.Unmarshal(encoded, &decoded); err != nil {
			t.Fatal(err)
		}
		again, _ := json.Marshal(decoded)
		if string(again) != test.want {
			t.Errorf("%s: round trip gave %s", test.name, again)
		}
	}
}

func TestContractOwnedFileRecord(t *testing.T) {
	root := contractRoot(t)
	existing := filepath.Join(root, "existing")
	empty := filepath.Join(root, "empty")
	absent := filepath.Join(root, "absent")
	contractWriteFile(t, existing, "before", 0o640)
	contractWriteFile(t, empty, "", 0o604)

	journal := mutationjournal.New(root)
	for _, path := range []string{existing, empty, absent} {
		if err := journal.Capture(path); err != nil {
			t.Fatal(err)
		}
	}

	record := journal.OwnedFile(existing, "after", true, true)
	if record.Before == nil || *record.Before != "before" || record.After != "after" || !record.Overlay || !record.Adopted || record.Mode != 0o640 {
		t.Errorf("existing record = %+v", record)
	}
	sum := sha256.Sum256([]byte("after"))
	if want := hex.EncodeToString(sum[:]); record.AfterHash != want {
		t.Errorf("after hash = %q, want %q", record.AfterHash, want)
	}

	record = journal.OwnedFile(empty, "", false, false)
	if record.Before == nil || *record.Before != "" || record.Mode != 0o604 || record.AfterHash != emptySHA {
		t.Errorf("empty-file record = %+v, want a non-nil empty before-image", record)
	}

	for _, path := range []string{absent, filepath.Join(root, "never-captured"), "/outside/any/root", ""} {
		record = journal.OwnedFile(path, "", false, false)
		if record.Before != nil || record.Mode != 0o600 || record.AfterHash != emptySHA {
			t.Errorf("%q: record = %+v, want no before-image and mode 600", path, record)
		}
	}
}

func TestContractCaptureKeepsTheFirstImage(t *testing.T) {
	root := contractRoot(t)
	path := filepath.Join(root, "file")
	contractWriteFile(t, path, "first", 0o644)
	journal := mutationjournal.New(root)
	if err := journal.Capture(path); err != nil {
		t.Fatal(err)
	}
	contractWriteFile(t, path, "second", 0o600)
	if err := journal.Capture(path); err != nil {
		t.Fatal(err)
	}
	record := journal.OwnedFile(path, "", false, false)
	if record.Before == nil || *record.Before != "first" || record.Mode != 0o644 {
		t.Errorf("record after second capture = %+v, want the first image", record)
	}

	if err := journal.Capture(root); err == nil || !strings.HasPrefix(err.Error(), fmt.Sprintf("read before-image %q: ", root)) {
		t.Errorf("capturing a directory = %v", err)
	}
	// Capture alone never causes Restore to touch a file.
	if err := journal.Restore(); err != nil {
		t.Fatal(err)
	}
	if got := contractRead(t, path); got != "second" {
		t.Errorf("Restore after capture only rewrote the file to %q", got)
	}
}

func TestContractValidateContainment(t *testing.T) {
	base := contractRoot(t)
	root := filepath.Join(base, "root")
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	contractWriteFile(t, filepath.Join(root, "file"), "x", 0o644)
	alias := filepath.Join(base, "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	fileLink := filepath.Join(root, "file-link")
	if err := os.Symlink(filepath.Join(root, "file"), fileLink); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(base, "outside")

	journal := mutationjournal.New(root, filepath.Join(base, "not-created-yet"))
	for _, test := range []struct{ path, want string }{
		{root, ""},
		{filepath.Join(root, "file"), ""},
		{filepath.Join(root, "sub", "deep", "new"), ""},
		{filepath.Join(root, "..dotted"), ""},
		{filepath.Join(root, "sub", "..", "file"), ""},
		{filepath.Join(alias, "file"), ""},
		{filepath.Join(base, "not-created-yet", "x"), ""},
		{"", "empty mutation journal path"},
		{fileLink, fmt.Sprintf("refuse symlink mutation journal path %q", fileLink)},
		{alias, fmt.Sprintf("refuse symlink mutation journal path %q", alias)},
		{outside, fmt.Sprintf("path %q is outside mutation journal roots", outside)},
		{base, fmt.Sprintf("path %q is outside mutation journal roots", base)},
		{root + "-sibling", fmt.Sprintf("path %q is outside mutation journal roots", root+"-sibling")},
		{filepath.Join(root, "..", "outside"), fmt.Sprintf("path %q is outside mutation journal roots", filepath.Join(root, "..", "outside"))},
	} {
		if got := contractErrText(journal.Validate(test.path)); got != test.want {
			t.Errorf("Validate(%q) = %q, want %q", test.path, got, test.want)
		}
	}

	// A root given through a symlink accepts the real spelling of its files.
	viaAlias := mutationjournal.New(alias)
	if err := viaAlias.Validate(filepath.Join(root, "file")); err != nil {
		t.Errorf("symlinked root rejected the resolved path: %v", err)
	}
	// Validation never creates anything.
	if _, err := os.Lstat(filepath.Join(root, "sub", "deep")); !os.IsNotExist(err) {
		t.Errorf("Validate created a directory: %v", err)
	}
}

func TestContractNewCopiesRoots(t *testing.T) {
	root := contractRoot(t)
	roots := []string{root}
	journal := mutationjournal.New(roots...)
	roots[0] = "/elsewhere"
	if err := journal.Validate(filepath.Join(root, "x")); err != nil {
		t.Errorf("journal followed a later change to the caller's slice: %v", err)
	}
}

func TestContractWriteModes(t *testing.T) {
	root := contractRoot(t)
	journal := mutationjournal.New(root)

	created := filepath.Join(root, "new", "dir", "created")
	record, err := journal.Write(created, []byte("data"))
	if err != nil {
		t.Fatal(err)
	}
	if record.Before != nil || record.After != "data" || record.Mode != 0o600 || record.Overlay || record.Adopted {
		t.Errorf("created record = %+v", record)
	}
	if got := contractPerm(t, created); got != 0o600 {
		t.Errorf("Write created mode %o, want 600", got)
	}

	executable := filepath.Join(root, "script")
	record, err = journal.WriteWithMode(executable, []byte("#!/bin/sh\n"), 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if got := contractPerm(t, executable); got != 0o755 {
		t.Errorf("WriteWithMode created mode %o, want 755", got)
	}
	// The record reports 600 for a file that did not exist before, whatever
	// mode was requested.
	if record.Mode != 0o600 {
		t.Errorf("created record mode = %o, want 600", record.Mode)
	}

	existing := filepath.Join(root, "existing")
	contractWriteFile(t, existing, "old", 0o640)
	record, err = journal.WriteWithMode(existing, []byte("new"), 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if got := contractPerm(t, existing); got != 0o640 {
		t.Errorf("rewrite mode %o, want the existing 640", got)
	}
	if record.Before == nil || *record.Before != "old" || record.Mode != 0o640 {
		t.Errorf("rewrite record = %+v", record)
	}
}

// A second write to a path through the same journal is refused unless the
// file still equals its before-image: the journal compares with the image it
// captured, not with what it last wrote.
func TestContractSecondWriteThroughSameJournalConflicts(t *testing.T) {
	root := contractRoot(t)
	journal := mutationjournal.New(root)

	existing := filepath.Join(root, "existing")
	contractWriteFile(t, existing, "old", 0o644)
	if _, err := journal.Write(existing, []byte("one")); err != nil {
		t.Fatal(err)
	}
	_, err := journal.Write(existing, []byte("two"))
	if want := fmt.Sprintf("mutation journal conflict for %q: file changed after capture", existing); contractErrText(err) != want {
		t.Errorf("second write error = %v, want %s", err, want)
	}

	created := filepath.Join(root, "created")
	if _, err := journal.Write(created, []byte("one")); err != nil {
		t.Fatal(err)
	}
	_, err = journal.Write(created, []byte("two"))
	if want := fmt.Sprintf("mutation journal conflict for %q: expected path to be absent", created); contractErrText(err) != want {
		t.Errorf("second write to created file error = %v, want %s", err, want)
	}
	if _, err := journal.Remove(created); contractErrText(err) != "" {
		t.Errorf("Remove of a path that was absent at capture = %v, want no error", err)
	}
	if got := contractRead(t, created); got != "one" {
		t.Errorf("created file = %q, want it left alone", got)
	}

	unchanged := filepath.Join(root, "unchanged")
	contractWriteFile(t, unchanged, "same", 0o644)
	for i := 0; i < 2; i++ {
		if _, err := journal.Write(unchanged, []byte("same")); err != nil {
			t.Errorf("identical write %d = %v", i, err)
		}
	}

	if err := journal.Restore(); err != nil {
		t.Fatal(err)
	}
	if got := contractRead(t, existing); got != "old" {
		t.Errorf("restored existing = %q", got)
	}
	if _, err := os.Lstat(created); !os.IsNotExist(err) {
		t.Errorf("restored created file still present: %v", err)
	}
}

// A write that changes nothing is not journaled as a change: Restore neither
// rewrites that file nor reports a conflict when someone else edits it later.
func TestContractIdenticalWriteIsNotRestored(t *testing.T) {
	root := contractRoot(t)
	path := filepath.Join(root, "file")
	contractWriteFile(t, path, "same", 0o644)
	journal := mutationjournal.New(root)
	if _, err := journal.Write(path, []byte("same")); err != nil {
		t.Fatal(err)
	}
	contractWriteFile(t, path, "edited by someone else", 0o644)
	if err := journal.Restore(); err != nil {
		t.Fatalf("Restore = %v", err)
	}
	if got := contractRead(t, path); got != "edited by someone else" {
		t.Errorf("file = %q, want the later edit kept", got)
	}
}

func TestContractRemove(t *testing.T) {
	root := contractRoot(t)
	journal := mutationjournal.New(root)

	absent := filepath.Join(root, "absent")
	if removed, err := journal.Remove(absent); removed || err != nil {
		t.Errorf("Remove(absent) = %v, %v", removed, err)
	}

	path := filepath.Join(root, "file")
	contractWriteFile(t, path, "content", 0o640)
	removed, err := journal.Remove(path)
	if !removed || err != nil {
		t.Fatalf("Remove = %v, %v", removed, err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("file still present: %v", err)
	}

	edited := filepath.Join(root, "edited")
	contractWriteFile(t, edited, "captured", 0o644)
	if err := journal.Capture(edited); err != nil {
		t.Fatal(err)
	}
	contractWriteFile(t, edited, "changed", 0o644)
	removed, err = journal.Remove(edited)
	if want := fmt.Sprintf("mutation journal conflict for %q: file changed after capture", edited); removed || contractErrText(err) != want {
		t.Errorf("Remove(edited) = %v, %v", removed, err)
	}
	if got := contractRead(t, edited); got != "changed" {
		t.Errorf("edited file = %q, want it kept", got)
	}

	outside := filepath.Join(filepath.Dir(root), "outside")
	if removed, err := journal.Remove(outside); removed || err == nil || !strings.Contains(err.Error(), "outside mutation journal roots") {
		t.Errorf("Remove(outside) = %v, %v", removed, err)
	}

	if err := journal.Restore(); err != nil {
		t.Fatal(err)
	}
	if got := contractRead(t, path); got != "content" {
		t.Errorf("restored content = %q", got)
	}
	if got := contractPerm(t, path); got != 0o640 {
		t.Errorf("restored mode = %o, want 640", got)
	}
	if _, err := os.Lstat(absent); !os.IsNotExist(err) {
		t.Errorf("Restore created the never-present file: %v", err)
	}
}

func TestContractRestoreConflicts(t *testing.T) {
	root := contractRoot(t)
	journal := mutationjournal.New(root)

	rewritten := filepath.Join(root, "a-rewritten")
	contractWriteFile(t, rewritten, "old", 0o644)
	if _, err := journal.Write(rewritten, []byte("managed")); err != nil {
		t.Fatal(err)
	}
	contractWriteFile(t, rewritten, "user edit", 0o644)

	created := filepath.Join(root, "b-created")
	if _, err := journal.Write(created, []byte("managed")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(created); err != nil {
		t.Fatal(err)
	}

	removed := filepath.Join(root, "c-removed")
	contractWriteFile(t, removed, "old", 0o644)
	if _, err := journal.Remove(removed); err != nil {
		t.Fatal(err)
	}
	contractWriteFile(t, removed, "recreated by someone else", 0o644)

	clean := filepath.Join(root, "d-clean")
	contractWriteFile(t, clean, "old", 0o600)
	if _, err := journal.Write(clean, []byte("managed")); err != nil {
		t.Fatal(err)
	}

	err := journal.Restore()
	if err == nil {
		t.Fatal("Restore reported success despite conflicts")
	}
	lines := strings.Split(err.Error(), "\n")
	if len(lines) != 3 {
		t.Fatalf("Restore error has %d lines, want 3:\n%v", len(lines), err)
	}
	if want := fmt.Sprintf("mutation journal conflict for %q: file changed after capture", rewritten); lines[0] != want {
		t.Errorf("line 1 = %q, want %q", lines[0], want)
	}
	if want := fmt.Sprintf("mutation journal conflict for %q: read current file: ", created); !strings.HasPrefix(lines[1], want) {
		t.Errorf("line 2 = %q, want prefix %q", lines[1], want)
	}
	if want := fmt.Sprintf("mutation journal conflict for %q: expected path to be absent", removed); lines[2] != want {
		t.Errorf("line 3 = %q, want %q", lines[2], want)
	}
	if got := contractRead(t, rewritten); got != "user edit" {
		t.Errorf("conflicting file = %q, want the user's edit kept", got)
	}
	if got := contractRead(t, removed); got != "recreated by someone else" {
		t.Errorf("recreated file = %q, want it kept", got)
	}
	if got := contractRead(t, clean); got != "old" {
		t.Errorf("non-conflicting file = %q, want it restored despite the other failures", got)
	}
	if got := contractPerm(t, clean); got != 0o600 {
		t.Errorf("restored mode = %o", got)
	}
}

// Restore is single-use: a second call finds every restored path different
// from what the journal last wrote and reports conflicts, changing nothing.
func TestContractRestoreIsNotRepeatable(t *testing.T) {
	root := contractRoot(t)
	journal := mutationjournal.New(root)
	rewritten := filepath.Join(root, "rewritten")
	contractWriteFile(t, rewritten, "old", 0o644)
	if _, err := journal.Write(rewritten, []byte("managed")); err != nil {
		t.Fatal(err)
	}
	removed := filepath.Join(root, "removed")
	contractWriteFile(t, removed, "old", 0o644)
	if _, err := journal.Remove(removed); err != nil {
		t.Fatal(err)
	}
	if err := journal.Restore(); err != nil {
		t.Fatal(err)
	}
	err := journal.Restore()
	if err == nil || strings.Count(err.Error(), "mutation journal conflict") != 2 {
		t.Errorf("second Restore = %v, want two conflicts", err)
	}
	if contractRead(t, rewritten) != "old" || contractRead(t, removed) != "old" {
		t.Error("second Restore changed restored files")
	}
}

func TestContractRestoreRecreatesEmptyFileAndMissingParents(t *testing.T) {
	root := contractRoot(t)
	path := filepath.Join(root, "dir", "empty")
	contractWriteFile(t, path, "", 0o644)
	journal := mutationjournal.New(root)
	if removed, err := journal.Remove(path); !removed || err != nil {
		t.Fatalf("Remove = %v, %v", removed, err)
	}
	if err := os.Remove(filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
	if err := journal.Restore(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() != 0 || info.Mode().Perm() != 0o644 {
		t.Errorf("restored empty file = %v, %v", info, err)
	}
}

func TestContractWriteCopiesData(t *testing.T) {
	root := contractRoot(t)
	path := filepath.Join(root, "file")
	journal := mutationjournal.New(root)
	data := []byte("managed")
	if _, err := journal.Write(path, data); err != nil {
		t.Fatal(err)
	}
	copy(data, "XXXXXXX")
	if err := journal.Restore(); err != nil {
		t.Fatalf("Restore compared against the caller's mutated slice: %v", err)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("created file not removed: %v", err)
	}
}

func TestContractWriteRefusals(t *testing.T) {
	root := contractRoot(t)
	journal := mutationjournal.New(root)
	for _, test := range []struct{ path, want string }{
		{"", "empty mutation journal path"},
		{filepath.Join(filepath.Dir(root), "elsewhere"), "outside mutation journal roots"},
	} {
		record, err := journal.Write(test.path, []byte("x"))
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("Write(%q) error = %v", test.path, err)
		}
		if record != (mutationjournal.OwnedFile{}) {
			t.Errorf("Write(%q) record = %+v, want zero", test.path, record)
		}
	}
	if _, err := os.Lstat(filepath.Join(filepath.Dir(root), "elsewhere")); !os.IsNotExist(err) {
		t.Errorf("refused write created a file: %v", err)
	}
	if err := journal.Restore(); err != nil {
		t.Errorf("Restore of an empty journal = %v", err)
	}
}
