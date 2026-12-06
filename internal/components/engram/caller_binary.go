// Package engram wires the Engram persistent-memory tool into an agent: it
// registers the `engram` MCP server, delivers the memory protocol text,
// probes and verifies the binary, and installs it.
package engram

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

const engramBinaryName = "engram"

// CallerBinary returns the Engram binary the caller named through
// LSH_ENGRAM_BIN, cleaned. Only an absolute path counts; the file is not
// inspected.
func CallerBinary() (string, bool) {
	value := os.Getenv(system.EngramBinEnv)
	if value == "" || !filepath.IsAbs(value) {
		return "", false
	}
	return filepath.Clean(value), true
}

// ValidateCallerBinary checks that LSH_ENGRAM_BIN, when set, names an
// executable regular file by absolute path.
func ValidateCallerBinary() error {
	value := os.Getenv(system.EngramBinEnv)
	if value == "" {
		return nil
	}
	if !filepath.IsAbs(value) {
		return fmt.Errorf("%s must be an absolute path, got %q", system.EngramBinEnv, value)
	}
	info, err := os.Stat(value)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%s=%s: file is missing", system.EngramBinEnv, value)
	case err != nil:
		return fmt.Errorf("%s=%s: %w", system.EngramBinEnv, value, err)
	case !info.Mode().IsRegular():
		return fmt.Errorf("%s=%s: not a regular file", system.EngramBinEnv, value)
	case info.Mode().Perm()&0o111 == 0:
		return fmt.Errorf("%s=%s: file is not executable", system.EngramBinEnv, value)
	}
	return nil
}
