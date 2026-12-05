package filemerge_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

func contractMode(t *testing.T, path string) fs.FileMode {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func contractNoStagedFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".lsh-") && strings.HasSuffix(entry.Name(), ".tmp") {
			t.Errorf("staged file left behind: %s", entry.Name())
		}
	}
}

func contractSHA(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestContractWriteFileAtomicCreatesParentsPrivately(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "a", "b", "file.txt")

	result, err := filemerge.WriteFileAtomic(path, []byte("hello\n"), 0o640)
	if err != nil {
		t.Fatal(err)
	}
	if result != (filemerge.WriteResult{Changed: true, Created: true}) {
		t.Fatalf("result = %+v", result)
	}
	if got := contractMode(t, path); got != 0o640 {
		t.Errorf("file mode = %o, want 640", got)
	}
	for _, dir := range []string{filepath.Join(root, "a"), filepath.Join(root, "a", "b")} {
		if got := contractMode(t, dir); got != 0o700 {
			t.Errorf("created parent %s mode = %o, want 700", dir, got)
		}
	}
	contractNoStagedFiles(t, filepath.Dir(path))
}

func TestContractDefaultModesForNewFiles(t *testing.T) {
	for _, test := range []struct {
		name  string
		write func(path string) error
		want  fs.FileMode
	}{
		{"WriteFileAtomic perm 0", func(path string) error {
			_, err := filemerge.WriteFileAtomic(path, []byte("x"), 0)
			return err
		}, 0o644},
		{"WriteFileAtomicMode perm 0", func(path string) error {
			_, err := filemerge.WriteFileAtomicMode(path, []byte("x"), 0)
			return err
		}, 0o600},
		{"WriteStreamAtomic perm 0", func(path string) error {
			_, err := filemerge.WriteStreamAtomic(path, strings.NewReader("x"), 0)
			return err
		}, 0o644},
		{"WriteFileAtomic perm 0755", func(path string) error {
			_, err := filemerge.WriteFileAtomic(path, []byte("x"), 0o755)
			return err
		}, 0o755},
		{"WriteFileAtomic perm 0400", func(path string) error {
			_, err := filemerge.WriteFileAtomic(path, []byte("x"), 0o400)
			return err
		}, 0o400},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "file")
			if err := test.write(path); err != nil {
				t.Fatal(err)
			}
			if got := contractMode(t, path); got != test.want {
				t.Errorf("mode = %o, want %o", got, test.want)
			}
		})
	}
}

func TestContractWriteFileAtomicEmptyContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty")
	for _, content := range [][]byte{nil, {}} {
		result, err := filemerge.WriteFileAtomic(path, content, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		info, statErr := os.Stat(path)
		if statErr != nil || info.Size() != 0 {
			t.Fatalf("stat = %v, %v; want an empty file", info, statErr)
		}
		wantFirst := content == nil
		if result.Changed != wantFirst || result.Created != wantFirst {
			t.Errorf("content %#v: result = %+v, want changed/created = %v", content, result, wantFirst)
		}
	}
}

// A changed file is published by replacing the directory entry, never by
// writing into the existing file: another hard link to the old file keeps the
// old bytes. An unchanged file is left as the same file.
func TestContractWriteFileAtomicReplacesTheDirectoryEntry(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file")
	other := filepath.Join(dir, "other-link")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path, other); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	before, _ := os.Stat(path)

	if result, err := filemerge.WriteFileAtomic(path, []byte("old"), 0o644); err != nil || result != (filemerge.WriteResult{}) {
		t.Fatalf("identical write = %+v, %v", result, err)
	}
	same, _ := os.Stat(path)
	if !os.SameFile(before, same) {
		t.Fatal("identical write replaced the file")
	}

	result, err := filemerge.WriteFileAtomic(path, []byte("new"), 0o644)
	if err != nil || result != (filemerge.WriteResult{Changed: true}) {
		t.Fatalf("changed write = %+v, %v", result, err)
	}
	after, _ := os.Stat(path)
	if os.SameFile(before, after) {
		t.Error("changed write reused the old file")
	}
	if linked, _ := os.ReadFile(other); string(linked) != "old" {
		t.Errorf("other hard link holds %q, want the old bytes", linked)
	}
	if got := contractMode(t, path); got != 0o600 {
		t.Errorf("mode = %o, want the existing 600", got)
	}
	contractNoStagedFiles(t, dir)
}

// The stream writer has no "unchanged" shortcut: identical bytes still replace
// the file, and the requested mode replaces the existing one.
func TestContractWriteStreamAtomicAlwaysReplaces(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file")
	if err := os.WriteFile(path, []byte("same"), 0o600); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(path)

	result, err := filemerge.WriteStreamAtomic(path, strings.NewReader("same"), 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if result != (filemerge.StreamResult{Bytes: 4, Digest: contractSHA([]byte("same"))}) {
		t.Errorf("result = %+v", result)
	}
	after, _ := os.Stat(path)
	if os.SameFile(before, after) {
		t.Error("stream write kept the old file")
	}
	if got := contractMode(t, path); got != 0o755 {
		t.Errorf("mode = %o, want 755", got)
	}
	contractNoStagedFiles(t, dir)
}

func TestContractWriteStreamAtomicEmptySource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "empty")
	result, err := filemerge.WriteStreamAtomic(path, bytes.NewReader(nil), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	want := filemerge.StreamResult{Bytes: 0, Digest: "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"}
	if result != want {
		t.Errorf("result = %+v, want %+v", result, want)
	}
	if got := contractMode(t, filepath.Dir(path)); got != 0o700 {
		t.Errorf("created parent mode = %o, want 700", got)
	}
}

// The stream writer does not inspect the destination first, so a symlink there
// is replaced by a regular file and its target is left alone. The byte writers
// refuse the same destination.
func TestContractSymlinkDestination(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("target bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	for name, write := range map[string]func(string, []byte, fs.FileMode) (filemerge.WriteResult, error){
		"WriteFileAtomic":     filemerge.WriteFileAtomic,
		"WriteFileAtomicMode": filemerge.WriteFileAtomicMode,
	} {
		for _, content := range []string{"target bytes", "other"} {
			result, err := write(link, []byte(content), 0o644)
			want := fmt.Sprintf("read existing file %q: refusing to read symlink %q", link, link)
			if err == nil || err.Error() != want {
				t.Errorf("%s(%q) error = %v, want %s", name, content, err, want)
			}
			if result != (filemerge.WriteResult{}) {
				t.Errorf("%s result = %+v, want zero", name, result)
			}
		}
	}
	if info, _ := os.Lstat(link); info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("byte writer replaced the symlink")
	}

	if _, err := filemerge.WriteStreamAtomic(link, strings.NewReader("streamed"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Lstat(link)
	if !info.Mode().IsRegular() {
		t.Errorf("destination mode = %v, want a regular file", info.Mode())
	}
	if got, _ := os.ReadFile(target); string(got) != "target bytes" {
		t.Errorf("symlink target = %q, want it untouched", got)
	}

	dangling := filepath.Join(dir, "dangling")
	if err := os.Symlink(filepath.Join(dir, "missing"), dangling); err != nil {
		t.Fatal(err)
	}
	if _, err := filemerge.WriteFileAtomic(dangling, []byte("x"), 0o644); err == nil || !strings.Contains(err.Error(), "refusing to read symlink") {
		t.Errorf("dangling symlink error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "missing")); !os.IsNotExist(err) {
		t.Errorf("dangling symlink target was created: %v", err)
	}
}

func TestContractDestinationOrParentOfTheWrongKind(t *testing.T) {
	dir := t.TempDir()
	asDir := filepath.Join(dir, "is-a-dir")
	if err := os.Mkdir(asDir, 0o755); err != nil {
		t.Fatal(err)
	}
	result, err := filemerge.WriteFileAtomic(asDir, []byte("x"), 0o644)
	if err == nil || !strings.HasPrefix(err.Error(), fmt.Sprintf("read existing file %q: ", asDir)) {
		t.Errorf("directory destination error = %v", err)
	}
	if result != (filemerge.WriteResult{}) {
		t.Errorf("result = %+v", result)
	}
	if _, err := filemerge.WriteStreamAtomic(asDir, strings.NewReader("x"), 0o644); err == nil || !strings.HasPrefix(err.Error(), fmt.Sprintf("replace %q atomically: ", asDir)) {
		t.Errorf("stream over directory error = %v", err)
	}
	contractNoStagedFiles(t, dir)

	regular := filepath.Join(dir, "regular")
	if err := os.WriteFile(regular, []byte("r"), 0o644); err != nil {
		t.Fatal(err)
	}
	below := filepath.Join(regular, "child")
	if _, err := filemerge.WriteFileAtomic(below, []byte("x"), 0o644); err == nil || !strings.HasPrefix(err.Error(), fmt.Sprintf("read existing file %q: ", below)) {
		t.Errorf("file-as-parent error = %v", err)
	}
	_, err = filemerge.WriteStreamAtomic(below, strings.NewReader("x"), 0o644)
	if want := fmt.Sprintf("parent path %q for %q is not a directory", regular, below); err == nil || err.Error() != want {
		t.Errorf("stream file-as-parent error = %v, want %s", err, want)
	}
	if got, _ := os.ReadFile(regular); string(got) != "r" {
		t.Errorf("parent file changed to %q", got)
	}
}

func TestContractUnreadableExistingFileIsNotReplaced(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads any file")
	}
	path := filepath.Join(t.TempDir(), "locked")
	if err := os.WriteFile(path, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	for name, write := range map[string]func(string, []byte, fs.FileMode) (filemerge.WriteResult, error){
		"WriteFileAtomic":     filemerge.WriteFileAtomic,
		"WriteFileAtomicMode": filemerge.WriteFileAtomicMode,
	} {
		result, err := write(path, []byte("new"), 0o644)
		if err == nil || !strings.HasPrefix(err.Error(), fmt.Sprintf("read existing file %q: ", path)) || !errors.Is(err, fs.ErrPermission) {
			t.Errorf("%s error = %v", name, err)
		}
		if result != (filemerge.WriteResult{}) {
			t.Errorf("%s result = %+v", name, result)
		}
	}
	if got := contractMode(t, path); got != 0 {
		t.Errorf("mode = %o, want it left at 000", got)
	}
}

// Concurrent writers to one path never leave a torn file or a staged file, but
// a writer whose replacement was overwritten before it read the destination
// back reports that its replacement did not land.
func TestContractConcurrentWritersLeaveOneWholeDocument(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "shared")
	const writers = 16
	contents := make([][]byte, writers)
	for i := range contents {
		contents[i] = bytes.Repeat([]byte{byte('a' + i)}, 64<<10)
	}
	errs := make([]error, writers)
	var wg sync.WaitGroup
	for i := range contents {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = filemerge.WriteFileAtomic(path, contents[i], 0o644)
		}(i)
	}
	wg.Wait()

	final, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	whole := false
	for _, content := range contents {
		whole = whole || bytes.Equal(final, content)
	}
	if !whole {
		t.Errorf("final file (%d bytes) is not one writer's whole document", len(final))
	}
	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
			continue
		}
		if !strings.Contains(err.Error(), "the replacement did not land") {
			t.Errorf("unexpected concurrent write error: %v", err)
		}
	}
	if succeeded == 0 {
		t.Error("no concurrent writer succeeded")
	}
	contractNoStagedFiles(t, dir)
}

func TestContractRefuseLockedSettingsFile(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.json")
	regular := filepath.Join(dir, "settings.json")
	readOnly := filepath.Join(dir, "readonly.json")
	locked := filepath.Join(dir, "locked.json")
	link := filepath.Join(dir, "link.json")
	for path, mode := range map[string]fs.FileMode{regular: 0o644, readOnly: 0o400, locked: 0o600} {
		if err := os.WriteFile(path, []byte("{}"), mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(regular, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	for _, test := range []struct{ path, want string }{
		{missing, ""},
		{regular, ""},
		{readOnly, ""},
		{locked, fmt.Sprintf("refuse to rewrite locked settings %q (mode 0000); restore read/write permissions explicitly before retrying", locked)},
		{link, fmt.Sprintf("refuse to rewrite settings %q: selected path is a symlink; select a regular settings file before retrying", link)},
		{dir, fmt.Sprintf("refuse to rewrite settings %q: selected path is not a regular file; select a regular settings file before retrying", dir)},
	} {
		err := filemerge.RefuseLockedSettingsFile(test.path)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != test.want {
			t.Errorf("%s: error = %q, want %q", filepath.Base(test.path), got, test.want)
		}
	}
	below := filepath.Join(regular, "child")
	if err := filemerge.RefuseLockedSettingsFile(below); err == nil || !strings.HasPrefix(err.Error(), fmt.Sprintf("inspect settings mode %q: ", below)) {
		t.Errorf("uninspectable path error = %v", err)
	}
}

func TestContractExistingFileModeOnNonRegularPaths(t *testing.T) {
	dir := t.TempDir()
	regular := filepath.Join(dir, "regular")
	if err := os.WriteFile(regular, nil, 0o640); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(regular, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	for _, test := range []struct {
		path     string
		fallback fs.FileMode
		want     fs.FileMode
	}{
		{regular, 0o644, 0o640},
		{regular, 0, 0o640},
		{link, 0o604, 0o604},
		{dir, 0o604, 0o604},
		{filepath.Join(dir, "missing"), 0o604, 0o604},
		{filepath.Join(dir, "missing"), 0, 0},
		{"", 0o611, 0o611},
		{regular, fs.ModeDir | 0o755, 0o640},
		{dir, fs.ModeDir | 0o755, fs.ModeDir | 0o755},
	} {
		if got := filemerge.ExistingFileMode(test.path, test.fallback); got != test.want {
			t.Errorf("ExistingFileMode(%q, %v) = %v, want %v", filepath.Base(test.path), test.fallback, got, test.want)
		}
	}
}

func TestContractSyncDir(t *testing.T) {
	dir := t.TempDir()
	if err := filemerge.SyncDir(dir); err != nil {
		t.Errorf("SyncDir(existing) = %v", err)
	}
	missing := filepath.Join(dir, "missing")
	err := filemerge.SyncDir(missing)
	if err == nil || !strings.HasPrefix(err.Error(), fmt.Sprintf("open parent directory %q: ", missing)) || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("SyncDir(missing) = %v", err)
	}
}

func TestContractCommentsNotPreservedWarning(t *testing.T) {
	got := filemerge.CommentsNotPreservedWarning("/home/u/settings.jsonc", errors.New("nested comments"))
	want := "comments in /home/u/settings.jsonc could not be preserved (nested comments); the file was normalized to strict JSON"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := filemerge.CommentsNotPreservedWarning("", nil); got != "comments in  could not be preserved (<nil>); the file was normalized to strict JSON" {
		t.Errorf("nil cause rendering = %q", got)
	}
}

// With identical bytes the forced-mode writer changes the mode of the existing
// file in place; it does not stage a replacement.
func TestContractWriteFileAtomicModeRepairsModeOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "script")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(path)
	result, err := filemerge.WriteFileAtomicMode(path, []byte("#!/bin/sh\n"), 0o755)
	if err != nil || result != (filemerge.WriteResult{Changed: true}) {
		t.Fatalf("mode repair = %+v, %v", result, err)
	}
	after, _ := os.Stat(path)
	if !os.SameFile(before, after) {
		t.Error("mode-only repair replaced the file instead of changing its mode in place")
	}
	if got := contractMode(t, path); got != 0o755 {
		t.Errorf("mode = %o, want 755", got)
	}
}
