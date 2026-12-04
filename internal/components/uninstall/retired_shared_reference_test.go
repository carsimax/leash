package uninstall

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Break: dropping the retired provider-defect-report.md path from the skills
// component's shared reference list leaves it in every existing install, so
// uninstall neither targets nor removes it.
func TestUninstallRemovesRetiredProviderDefectReference(t *testing.T) {
	skillDir := filepath.Join(t.TempDir(), "skills")
	retired := filepath.Join(skillDir, "_shared", "provider-defect-report.md")
	user := filepath.Join(skillDir, "_shared", "my-notes.md")
	writeBatchFile(t, retired, "stale")
	writeBatchFile(t, user, "mine")

	ops, targets, err := skillDirOperations(skillDir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(targets, retired) {
		t.Fatalf("targets %v do not list the retired reference", targets)
	}
	for _, op := range ops {
		if op.path == retired {
			if _, _, err := op.apply(op.path); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := os.Lstat(retired); !os.IsNotExist(err) {
		t.Fatalf("retired reference still exists: %v", err)
	}
	if _, err := os.Stat(user); err != nil {
		t.Fatalf("user-authored shared note was touched: %v", err)
	}
}
