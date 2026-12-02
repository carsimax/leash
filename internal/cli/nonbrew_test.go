package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

func stubEngramProbes(t *testing.T) {
	t.Helper()
	restoreVersion, restoreProbe := verifyEngramVersionCommand, probeEngramProtocolFlagCommand
	t.Cleanup(func() { verifyEngramVersionCommand, probeEngramProtocolFlagCommand = restoreVersion, restoreProbe })
	verifyEngramVersionCommand = func(string) (string, error) { return "engram 1.20.0", nil }
	probeEngramProtocolFlagCommand = func(context.Context, string) (string, error) { return "--protocol=full", nil }
}

func captureStderr(t *testing.T) func() string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	prev := os.Stderr
	os.Stderr = w
	return func() string {
		os.Stderr = prev
		_ = w.Close()
		data, _ := io.ReadAll(r)
		_ = r.Close()
		return string(data)
	}
}

func TestDarwinEngramInstallUsesReleaseDownloadNotBrew(t *testing.T) {
	home := t.TempDir()
	restoreHome, restoreCmd, restoreLook, restoreStat, restoreDL, restorePath := osUserHomeDir, runCommand, cmdLookPath, osStat, engramDownloadFn, addUserPath
	t.Cleanup(func() {
		osUserHomeDir, runCommand, cmdLookPath, osStat, engramDownloadFn, addUserPath = restoreHome, restoreCmd, restoreLook, restoreStat, restoreDL, restorePath
	})
	osUserHomeDir = func() (string, error) { return home, nil }
	cmdLookPath = missingBinaryLookPath
	useMissingStandardExecutablePaths(t)
	addUserPath = func(string) error { return nil }
	stubEngramProbes(t)
	downloads := 0
	engramDownloadFn = func(p system.PlatformProfile) (string, error) {
		downloads++
		if p.OS != "darwin" {
			t.Errorf("download profile OS = %q, want darwin", p.OS)
		}
		return filepath.Join(home, ".local", "bin", "engram"), nil
	}
	rec := &commandRecorder{}
	runCommand = rec.record

	if _, err := RunInstall([]string{"--agent", "claude-code", "--component", "engram"}, macOSDetectionResult()); err != nil {
		t.Fatalf("RunInstall() error = %v", err)
	}
	if downloads != 1 {
		t.Fatalf("engram release downloads = %d, want 1", downloads)
	}
	for _, c := range rec.get() {
		if strings.Contains(c, "brew") {
			t.Fatalf("RunInstall() ran a brew command: %q", c)
		}
	}
}

func TestHomebrewManagedEngramWarnsAndSkipsInstall(t *testing.T) {
	home := t.TempDir()
	restoreHome, restoreCmd, restoreLook, restoreDL := osUserHomeDir, runCommand, cmdLookPath, engramDownloadFn
	t.Cleanup(func() {
		osUserHomeDir, runCommand, cmdLookPath, engramDownloadFn = restoreHome, restoreCmd, restoreLook, restoreDL
	})
	osUserHomeDir = func() (string, error) { return home, nil }
	cmdLookPath = missingBinaryLookPath
	useStandardPathFixture(t, "/opt/homebrew/bin/engram", writeFakeExecutable(t, 0o755))
	stubEngramProbes(t)
	downloads := 0
	engramDownloadFn = func(system.PlatformProfile) (string, error) { downloads++; return "", nil }
	rec := &commandRecorder{}
	runCommand = rec.record

	stop := captureStderr(t)
	_, err := RunInstall([]string{"--agent", "claude-code", "--component", "engram"}, macOSDetectionResult())
	stderr := stop()
	if err != nil {
		t.Fatalf("RunInstall() error = %v", err)
	}
	if !strings.Contains(stderr, "brew uninstall engram") {
		t.Fatalf("stderr = %q, want the `brew uninstall engram` warning", stderr)
	}
	if downloads != 0 {
		t.Fatalf("engram was downloaded over a Homebrew-managed binary")
	}
	for _, c := range rec.get() {
		if strings.Contains(c, "brew ") && !strings.Contains(c, "setup") {
			t.Fatalf("a brew command ran: %q", c)
		}
	}
}
