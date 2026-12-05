package mutationjournal_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/mutationjournal"
)

// A dangling symlink among the ancestors is not a free name: the path below
// it would land wherever the link points once that exists. It is refused as
// unresolvable instead of being judged by its spelling, and nothing is
// written through it.
func TestValidateRefusesDanglingSymlinkAncestor(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "not-created")
	link := filepath.Join(root, "dangling")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	path := filepath.Join(link, "file")
	journal := mutationjournal.New(root)

	want := fmt.Sprintf("resolve absolute path for %q: ", path)
	if err := journal.Validate(path); err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("Validate = %v, want prefix %q", err, want)
	}
	record, err := journal.Write(path, []byte("x"))
	if err == nil || !strings.HasPrefix(err.Error(), want) || record != (mutationjournal.OwnedFile{}) {
		t.Errorf("Write = %+v, %v, want zero record and prefix %q", record, err, want)
	}
	if _, err := os.Lstat(outside); !os.IsNotExist(err) {
		t.Errorf("refused write created the link target: %v", err)
	}
	if err := journal.Restore(); err != nil {
		t.Errorf("Restore after a refused write = %v", err)
	}
}

// The first touch of a path by Write or Remove is its capture, so the record
// and the rollback use the content found at that moment.
func TestRemoveThenWriteConflictsAndRestoreRecreates(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "file")
	if err := os.WriteFile(path, []byte("old"), 0o640); err != nil {
		t.Fatal(err)
	}
	journal := mutationjournal.New(root)
	if removed, err := journal.Remove(path); !removed || err != nil {
		t.Fatalf("Remove = %v, %v", removed, err)
	}
	_, err := journal.Write(path, []byte("new"))
	want := fmt.Sprintf("mutation journal conflict for %q: read current file: ", path)
	if err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("Write after Remove = %v, want prefix %q", err, want)
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Errorf("refused write created the file: %v", err)
	}
	if err := journal.Restore(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "old" {
		t.Errorf("restored file = %q, %v", got, err)
	}
}
