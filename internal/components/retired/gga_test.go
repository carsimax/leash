package retired

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveGGAKeepsSymlinkedConfigDir(t *testing.T) {
	home := t.TempDir()
	target := filepath.Join(home, "dotfiles", "gga")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"config", "AGENTS.md", "mine.txt"} {
		if err := os.WriteFile(filepath.Join(target, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(home, ".config", "gga")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	if _, err := RemoveGGA(home); err != nil {
		t.Fatalf("RemoveGGA: %v", err)
	}

	info, err := os.Lstat(link)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlinked ~/.config/gga was removed or replaced: info=%v err=%v", info, err)
	}
	for _, name := range []string{"config", "AGENTS.md", "mine.txt"} {
		if _, err := os.Stat(filepath.Join(target, name)); err != nil {
			t.Fatalf("file %s behind the symlink was removed: %v", name, err)
		}
	}
}

func TestRemoveGGADeletesManagedFilesAndEmptyDirs(t *testing.T) {
	home := t.TempDir()
	for _, path := range GGAPaths(home) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	removed, err := RemoveGGA(home)
	if err != nil {
		t.Fatalf("RemoveGGA: %v", err)
	}
	if len(removed) != len(GGAPaths(home)) {
		t.Fatalf("removed %v, want all of %v", removed, GGAPaths(home))
	}
	for _, dir := range []string{".config/gga", ".local/share/gga"} {
		if _, err := os.Lstat(filepath.Join(home, dir)); !os.IsNotExist(err) {
			t.Fatalf("empty dir %s still exists: %v", dir, err)
		}
	}
}
