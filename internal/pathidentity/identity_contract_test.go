package pathidentity

import (
	"os"
	"path/filepath"
	"testing"
)

// identityFixture lays out, under one resolved temporary directory:
//
//	root/            the directory under test
//	root/sub/        an existing descendant
//	root/file        a regular file
//	root/out -> /    a symlink that leaves the root
//	other/           a sibling directory
//	link -> root     a symlink pointing straight at the root
type identityFixture struct {
	base, root, sub, file, other, link string
}

func newIdentityFixture(t *testing.T) identityFixture {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := identityFixture{
		base:  base,
		root:  filepath.Join(base, "root"),
		sub:   filepath.Join(base, "root", "sub"),
		file:  filepath.Join(base, "root", "file"),
		other: filepath.Join(base, "other"),
		link:  filepath.Join(base, "link"),
	}
	for _, dir := range []string{f.sub, f.other} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(f.file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(f.root, f.link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(string(filepath.Separator), filepath.Join(f.root, "out")); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestSameDirectoryOperandMatrix(t *testing.T) {
	f := newIdentityFixture(t)
	missing := filepath.Join(f.base, "missing")
	for _, tc := range []struct {
		name        string
		left, right string
		want        bool
	}{
		{"directory and itself", f.root, f.root, true},
		{"directory and a symlink pointing at it", f.root, f.link, true},
		{"two distinct directories", f.root, f.other, false},
		{"directory and its child", f.root, f.sub, false},
		{"directory and a missing path", f.root, missing, false},
		{"directory and a regular file", f.root, f.file, false},
		{"both empty", "", "", false},
		{"directory and empty", f.root, "", false},
		{"working directory and empty", ".", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := SameDirectory(tc.left, tc.right); got != tc.want {
				t.Errorf("SameDirectory(%q, %q) = %v, want %v", tc.left, tc.right, got, tc.want)
			}
			if got := SameDirectory(tc.right, tc.left); got != tc.want {
				t.Errorf("SameDirectory(%q, %q) = %v, want %v", tc.right, tc.left, got, tc.want)
			}
		})
	}
}

func TestContainsPathMatrix(t *testing.T) {
	f := newIdentityFixture(t)
	for _, tc := range []struct {
		name       string
		root, path string
		want       bool
	}{
		{"root is a regular file, path is that file", f.file, f.file, false},
		{"root is a regular file, path is below it", f.file, filepath.Join(f.file, "x"), false},
		{"regular file inside the root", f.root, f.file, true},
		{"missing path below a regular file inside the root", f.root, filepath.Join(f.file, "a", "b"), true},
		{"dot-dot that stays inside", f.root, filepath.Join(f.sub, "..", "file"), true},
		{"dot-dot that lexically leaves the root", f.sub, f.sub + "/../file", false},
		{"dot-dot that leaves to a sibling", f.root, f.root + "/../other", false},
		{"symlink component leading outside is still lexically inside", f.root, filepath.Join(f.root, "out", "etc"), true},
		{"root addressed through a direct symlink", f.link, f.sub, true},
		{"path addressed through a direct symlink", f.root, filepath.Join(f.link, "sub", "new"), true},
		{"sibling", f.root, f.other, false},
		{"empty root", "", f.root, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Contains(tc.root, tc.path); got != tc.want {
				t.Fatalf("Contains(%q, %q) = %v, want %v", tc.root, tc.path, got, tc.want)
			}
		})
	}
}

func TestContainsResolvesRelativeOperandsAgainstTheWorkingDirectory(t *testing.T) {
	f := newIdentityFixture(t)
	t.Chdir(f.root)
	for _, tc := range []struct {
		name       string
		root, path string
		want       bool
	}{
		{"empty path is the working directory", ".", "", true},
		{"relative missing descendant", ".", "x/y", true},
		{"relative existing descendant", ".", "sub", true},
		{"relative root, absolute path", ".", f.sub, true},
		{"absolute root, relative path", f.root, "sub/new", true},
		{"relative root below the working directory", "sub", "sub/new", true},
		{"relative path that climbs out", ".", "../other", false},
		{"relative root that does not contain the working directory", "sub", "file", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Contains(tc.root, tc.path); got != tc.want {
				t.Fatalf("Contains(%q, %q) = %v, want %v", tc.root, tc.path, got, tc.want)
			}
		})
	}
}

func TestContainsSkipsUnreadableAncestors(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	f := newIdentityFixture(t)
	locked := filepath.Join(f.root, "locked")
	if err := os.MkdirAll(filepath.Join(locked, "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	// Stat of locked/inner and of anything below it fails with a permission
	// error; those levels are skipped and the climb still reaches the root.
	path := filepath.Join(locked, "inner", "deeper")
	if !Contains(f.root, path) {
		t.Errorf("Contains(%q, %q) = false, want true", f.root, path)
	}
	if Contains(f.other, path) {
		t.Errorf("Contains(%q, %q) = true, want false", f.other, path)
	}
}
