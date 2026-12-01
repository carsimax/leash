package cli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeFakeExecutable(t *testing.T, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fake-executable")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), mode); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", path, err)
	}
	return path
}

func useStandardPathFixture(t *testing.T, standardPath, fixturePath string) {
	t.Helper()
	restoreStat := osStat
	osStat = func(name string) (os.FileInfo, error) {
		if name == standardPath {
			return os.Stat(fixturePath)
		}
		return nil, os.ErrNotExist
	}
	t.Cleanup(func() { osStat = restoreStat })
}

func useMissingStandardExecutablePaths(t *testing.T) {
	t.Helper()
	restoreStat := osStat
	osStat = func(string) (os.FileInfo, error) { return nil, os.ErrNotExist }
	t.Cleanup(func() { osStat = restoreStat })
}

func TestIsExecutableFile(t *testing.T) {
	executable := writeFakeExecutable(t, 0o755)
	plainFile := writeFakeExecutable(t, 0o644)
	directory := t.TempDir()

	tests := []struct {
		name string
		path string
		want bool
	}{
		{name: "executable regular file", path: executable, want: true},
		// Windows has no POSIX executable permission bit, so isExecutableFile
		// treats any regular file there as usable; the mode distinction this
		// case exercises only applies on POSIX platforms.
		{name: "non-executable regular file", path: plainFile, want: runtime.GOOS == "windows"},
		{name: "directory", path: directory, want: false},
		{name: "missing file", path: filepath.Join(t.TempDir(), "missing"), want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isExecutableFile(tt.path); got != tt.want {
				t.Fatalf("isExecutableFile(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

func TestResolveEngramInstalledPathUsesExecutableHomebrewFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Homebrew's standard install prefixes are macOS/Linux-only; this fallback never runs on Windows")
	}
	restoreLookPath := cmdLookPath
	cmdLookPath = missingBinaryLookPath
	t.Cleanup(func() { cmdLookPath = restoreLookPath })

	fixture := writeFakeExecutable(t, 0o755)
	useStandardPathFixture(t, "/opt/homebrew/bin/engram", fixture)

	path, found := resolveEngramInstalledPath(macOSDetectionResult().System.Profile)
	if !found || path != "/opt/homebrew/bin/engram" {
		t.Fatalf("resolveEngramInstalledPath() = (%q, %v), want (%q, true)", path, found, "/opt/homebrew/bin/engram")
	}
}

func TestResolveEngramInstalledPathRejectsNonExecutableFile(t *testing.T) {
	restoreLookPath := cmdLookPath
	cmdLookPath = missingBinaryLookPath
	t.Cleanup(func() { cmdLookPath = restoreLookPath })

	fixture := writeFakeExecutable(t, 0o644)
	useStandardPathFixture(t, "/opt/homebrew/bin/engram", fixture)

	if path, found := resolveEngramInstalledPath(macOSDetectionResult().System.Profile); found {
		t.Fatalf("resolveEngramInstalledPath() = (%q, true), want not found for a non-executable file", path)
	}
}

func TestRepro4020RunInstallUsesOffPathEngram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Homebrew's standard install prefixes are macOS/Linux-only; this fallback never runs on Windows")
	}
	home := t.TempDir()
	restoreHome := osUserHomeDir
	restoreCommand := runCommand
	restoreLookPath := cmdLookPath
	restoreVersionCommand := verifyEngramVersionCommand
	restoreProbeCommand := probeEngramProtocolFlagCommand
	t.Cleanup(func() {
		osUserHomeDir = restoreHome
		runCommand = restoreCommand
		cmdLookPath = restoreLookPath
		verifyEngramVersionCommand = restoreVersionCommand
		probeEngramProtocolFlagCommand = restoreProbeCommand
	})

	osUserHomeDir = func() (string, error) { return home, nil }
	cmdLookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	fixture := writeFakeExecutable(t, 0o755)
	useStandardPathFixture(t, "/opt/homebrew/bin/engram", fixture)

	recorder := &commandRecorder{}
	runCommand = recorder.record
	var versionCommand, probeCommand string
	verifyEngramVersionCommand = func(command string) (string, error) {
		versionCommand = command
		return "engram 1.20.0", nil
	}
	probeEngramProtocolFlagCommand = func(_ context.Context, command string) (string, error) {
		probeCommand = command
		return "Usage: engram setup <slug> --protocol=full", nil
	}

	if _, err := RunInstall([]string{"--agent", "claude-code", "--component", "engram"}, macOSDetectionResult()); err != nil {
		t.Fatalf("RunInstall() error = %v", err)
	}

	const wantEngram = "/opt/homebrew/bin/engram"
	if versionCommand != wantEngram || probeCommand != wantEngram {
		t.Fatalf("Engram probes used version=%q probe=%q, want %q", versionCommand, probeCommand, wantEngram)
	}
	foundSetup := false
	for _, command := range recorder.get() {
		fields := strings.Fields(command)
		if len(fields) > 0 && filepath.Base(fields[0]) == "brew" {
			t.Fatalf("RunInstall() invoked brew for an existing off-PATH Engram: %v", recorder.get())
		}
		if strings.HasPrefix(command, wantEngram+" setup ") {
			foundSetup = true
		}
	}
	if !foundSetup {
		t.Fatalf("RunInstall() commands = %v, want setup through %s", recorder.get(), wantEngram)
	}
}
