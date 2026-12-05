package storage

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
)

// stubStatfs replaces the filesystem query for one test.
func stubStatfs(t *testing.T, stub func(string, *syscall.Statfs_t) error) {
	t.Helper()
	original := statfs
	statfs = stub
	t.Cleanup(func() { statfs = original })
}

// recordQueriedDirectory lets the real query run and reports which directory
// AvailableBytes chose.
func recordQueriedDirectory(t *testing.T) *string {
	t.Helper()
	queried := new(string)
	stubStatfs(t, func(dir string, stat *syscall.Statfs_t) error {
		*queried = dir
		return syscall.Statfs(dir, stat)
	})
	return queried
}

func TestAvailableBytesChoosesTheNearestExistingDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	dangling := filepath.Join(dir, "dangling")
	if err := os.Symlink(filepath.Join(dir, "nowhere"), dangling); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	for _, tc := range []struct{ name, path, wantDir string }{
		{"existing directory", dir, dir},
		{"regular file", file, dir},
		{"missing levels", filepath.Join(dir, "a", "b", "c"), dir},
		{"empty path", "", "."},
		{"relative missing path", "rel/none", "."},
		{"dangling symlink", dangling, dir},
		{"mode 000 directory itself", locked, locked},
		{"existing directory is queried as spelled", dir + "//", dir + "//"},
		{"missing path with dot-dot", dir + "//a/../b", dir},
	} {
		t.Run(tc.name, func(t *testing.T) {
			queried := recordQueriedDirectory(t)
			got, err := AvailableBytes(tc.path)
			if err != nil || got <= 0 {
				t.Fatalf("AvailableBytes(%q) = %d, %v; want a positive count", tc.path, got, err)
			}
			if *queried != tc.wantDir {
				t.Fatalf("AvailableBytes(%q) queried %q, want %q", tc.path, *queried, tc.wantDir)
			}
		})
	}
}

func TestAvailableBytesStatErrors(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	belowFile := filepath.Join(file, "child")
	belowLocked := filepath.Join(locked, "child")
	for _, tc := range []struct {
		name, path, want string
		wraps            error
	}{
		{
			name: "child of an unreadable directory names the child",
			path: belowLocked,
			want: "permission denied checking space at " + strconv.Quote(belowLocked),
		},
		{
			name:  "path below a regular file does not climb",
			path:  belowFile,
			want:  "stat " + strconv.Quote(belowFile) + ": stat " + belowFile + ": not a directory",
			wraps: syscall.ENOTDIR,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stubStatfs(t, func(dir string, _ *syscall.Statfs_t) error {
				t.Errorf("statfs(%q) called although no directory was found", dir)
				return nil
			})
			got, err := AvailableBytes(tc.path)
			if err == nil || err.Error() != tc.want || got != 0 {
				t.Fatalf("AvailableBytes(%q) = %d, %v; want 0 and error %q", tc.path, got, err, tc.want)
			}
			if tc.wraps != nil && !errors.Is(err, tc.wraps) {
				t.Errorf("error %v does not wrap %v", err, tc.wraps)
			}
			if tc.wraps == nil && errors.Unwrap(err) != nil {
				t.Errorf("error %v wraps %v, want a plain error", err, errors.Unwrap(err))
			}
		})
	}
}

func TestAvailableBytesStatfsOutcomes(t *testing.T) {
	dir := t.TempDir()
	quoted := strconv.Quote(dir)
	for _, tc := range []struct {
		name    string
		stat    syscall.Statfs_t
		fail    error
		want    int64
		wantErr string
		wraps   error
	}{
		{name: "blocks times block size", stat: syscall.Statfs_t{Bavail: 1000, Bsize: 4096}, want: 4096000},
		{name: "no free blocks", stat: syscall.Statfs_t{Bavail: 0, Bsize: 4096}, want: 0},
		{name: "zero block size", stat: syscall.Statfs_t{Bavail: 1000, Bsize: 0}, want: 0},
		{name: "overflow saturates", stat: syscall.Statfs_t{Bavail: math.MaxUint64, Bsize: 4096}, want: math.MaxInt64},
		{name: "largest exact product", stat: syscall.Statfs_t{Bavail: math.MaxInt64, Bsize: 1}, want: math.MaxInt64},
		{name: "just past int64", stat: syscall.Statfs_t{Bavail: 1 << 62, Bsize: 2}, want: math.MaxInt64},
		{name: "permission denied", fail: syscall.EACCES, wantErr: "permission denied checking space at " + quoted},
		{name: "other failure", fail: syscall.EIO, wantErr: "statfs " + quoted + ": input/output error", wraps: syscall.EIO},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stubStatfs(t, func(_ string, stat *syscall.Statfs_t) error {
				*stat = tc.stat
				return tc.fail
			})
			got, err := AvailableBytes(dir)
			if got != tc.want {
				t.Errorf("count = %d, want %d", got, tc.want)
			}
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || err.Error() != tc.wantErr {
				t.Fatalf("error = %v, want %q", err, tc.wantErr)
			}
			if tc.wraps != nil && !errors.Is(err, tc.wraps) {
				t.Errorf("error %v does not wrap %v", err, tc.wraps)
			}
			if tc.wraps == nil && errors.Unwrap(err) != nil {
				t.Errorf("error %v wraps %v, want a plain error", err, errors.Unwrap(err))
			}
		})
	}
}

func TestFormatBytesBoundaries(t *testing.T) {
	for _, tc := range []struct {
		n    int64
		want string
	}{
		{-1, "-1 B"},
		{-2048, "-2048 B"},
		{math.MinInt64, "-9223372036854775808 B"},
		{1048575, "1024.0 KiB"},
		{1073741823, "1024.0 MiB"},
		{1 << 40, "1024.0 GiB"},
		{5 << 40, "5120.0 GiB"},
		{math.MaxInt64, "8589934592.0 GiB"},
	} {
		if got := FormatBytes(tc.n); got != tc.want {
			t.Errorf("FormatBytes(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}
