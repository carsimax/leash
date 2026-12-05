package system

import (
	"context"
	"os"
	"os/exec"
)

// Test seams. Production code reads both at call time; runProbe may be called
// from several goroutines at once.
var (
	getwd    = os.Getwd
	runProbe = func(cmd *exec.Cmd) ([]byte, error) { return cmd.Output() }
)

// EnsureCommandDir keeps a child process from inheriting a deleted working
// directory: when cmd.Dir is empty and the current directory is gone, it
// points cmd.Dir at the home directory, or else the temporary directory.
// Nothing changes when the current directory is healthy, so relative paths
// keep working.
func EnsureCommandDir(cmd *exec.Cmd) {
	if cmd == nil || cmd.Dir != "" {
		return
	}
	if wd, err := getwd(); err == nil && isExistingDir(wd) {
		return
	}
	if home, err := os.UserHomeDir(); err == nil && isExistingDir(home) {
		cmd.Dir = home
		return
	}
	if tmp := os.TempDir(); isExistingDir(tmp) {
		cmd.Dir = tmp
	}
}

func isExistingDir(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// probe is the one way the package runs a command: bound to ctx, safe to
// start from a deleted working directory, and executed through runProbe. It
// returns the command's standard output.
func probe(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	if cmd.Err != nil {
		return nil, cmd.Err
	}
	EnsureCommandDir(cmd)
	return runProbe(cmd)
}
