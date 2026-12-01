// Package testsupport holds helpers shared by test binaries only.
package testsupport

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type built struct {
	once   sync.Once
	path   string
	output []byte
	err    error
}

var (
	mu     sync.Mutex
	builds = map[string]*built{}
	dir    string
)

// Build compiles pkg (relative to root) once per test process for each distinct
// set of flags and Go build environment, and returns the binary path. Callers
// keep their own failure message: on error they get the go build output. Call
// Cleanup from TestMain after m.Run.
func Build(root, pkg string, flags ...string) (string, []byte, error) {
	key := strings.Join(append([]string{root, pkg, runtime.GOOS, runtime.GOARCH}, flags...), "\x00")
	for _, name := range []string{"GOOS", "GOARCH", "CGO_ENABLED", "GOFLAGS", "GOMODCACHE", "GOCACHE", "GOPROXY", "GOTOOLCHAIN"} {
		key += "\x00" + name + "=" + os.Getenv(name)
	}
	mu.Lock()
	b := builds[key]
	if b == nil {
		b = &built{}
		builds[key] = b
	}
	mu.Unlock()
	b.once.Do(func() {
		mu.Lock()
		if dir == "" {
			dir, b.err = os.MkdirTemp("", "gentle-ai-test-bins-*")
		}
		d := dir
		mu.Unlock()
		if b.err != nil {
			return
		}
		if d, b.err = os.MkdirTemp(d, "bin-*"); b.err != nil {
			return
		}
		b.path = filepath.Join(d, filepath.Base(pkg))
		if runtime.GOOS == "windows" {
			b.path += ".exe"
		}
		// The cap only guards against a hung toolchain, not build speed.
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "go", append(append([]string{"build"}, flags...), "-o", b.path, pkg)...)
		cmd.Dir = root
		b.output, b.err = cmd.CombinedOutput()
	})
	return b.path, b.output, b.err
}

// Cleanup removes every binary built by Build.
func Cleanup() {
	mu.Lock()
	defer mu.Unlock()
	if dir != "" {
		_ = os.RemoveAll(dir)
		dir = ""
	}
}
