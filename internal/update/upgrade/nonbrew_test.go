package upgrade

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
)

func TestRunStrategyDarwinNeverSelectsBrew(t *testing.T) {
	origDL, origExec := engramDownloadFn, execCommand
	t.Cleanup(func() { engramDownloadFn, execCommand = origDL, origExec })
	origLook := toolLookPath
	t.Cleanup(func() { toolLookPath = origLook })
	toolLookPath = func(string) (string, error) { return "/Users/me/.local/bin/tool", nil }
	downloads := 0
	engramDownloadFn = func(system.PlatformProfile) (string, error) { downloads++; return "/tmp/engram", nil }
	execCommand = func(name string, args ...string) *exec.Cmd {
		if name == "brew" {
			t.Errorf("brew was invoked: %v", args)
		}
		return mockCmd("echo", "ok")
	}
	profile := system.PlatformProfile{OS: "darwin", Supported: true}

	engramTool := update.Tools[0]
	if _, err := runStrategy(context.Background(), update.UpdateResult{Tool: engramTool, LatestVersion: "1.0.0"}, profile); err != nil {
		t.Fatalf("engram upgrade error = %v", err)
	}
	if downloads != 1 {
		t.Fatalf("engram release downloads = %d, want 1", downloads)
	}
	ggaTool := update.Tools[1]
	if _, err := runStrategy(context.Background(), update.UpdateResult{Tool: ggaTool, LatestVersion: "1.0.0"}, profile); err != nil {
		t.Fatalf("gga upgrade error = %v", err)
	}
}

func TestRunStrategyHomebrewManagedToolWarnsAndDoesNotInstall(t *testing.T) {
	origDL, origExec, origLook := engramDownloadFn, execCommand, toolLookPath
	t.Cleanup(func() { engramDownloadFn, execCommand, toolLookPath = origDL, origExec, origLook })
	toolLookPath = func(name string) (string, error) { return "/opt/homebrew/bin/" + name, nil }
	engramDownloadFn = func(system.PlatformProfile) (string, error) { t.Error("download ran"); return "", nil }
	execCommand = func(name string, args ...string) *exec.Cmd {
		t.Errorf("command ran: %s %v", name, args)
		return mockCmd("echo")
	}
	for _, tool := range update.Tools {
		_, err := runStrategy(context.Background(), update.UpdateResult{Tool: tool, LatestVersion: "1.0.0"}, system.PlatformProfile{OS: "darwin", Supported: true})
		hint, ok := AsManualFallback(err)
		if !ok || !strings.Contains(hint, "brew uninstall "+tool.Name) {
			t.Fatalf("%s: err = %v, want a manual fallback with `brew uninstall %s`", tool.Name, err, tool.Name)
		}
	}
}

func TestRunStrategyHomebrewSymlinkIntoCellarWarnsAndDoesNotInstall(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "Cellar", "engram", "1", "bin", "engram")
	link := filepath.Join(root, "opt", "homebrew", "bin", "engram")
	for _, p := range []string{real, link} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(real, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	origDL, origExec, origLook := engramDownloadFn, execCommand, toolLookPath
	t.Cleanup(func() { engramDownloadFn, execCommand, toolLookPath = origDL, origExec, origLook })
	toolLookPath = func(string) (string, error) { return link, nil }
	engramDownloadFn = func(system.PlatformProfile) (string, error) { t.Error("download ran"); return "", nil }
	execCommand = func(name string, args ...string) *exec.Cmd {
		t.Errorf("command ran: %s %v", name, args)
		return mockCmd("echo")
	}

	_, err := runStrategy(context.Background(), update.UpdateResult{Tool: update.Tools[0], LatestVersion: "1.0.0"}, system.PlatformProfile{OS: "darwin", Supported: true})
	hint, ok := AsManualFallback(err)
	if !ok || !strings.Contains(hint, "brew uninstall engram") {
		t.Fatalf("err = %v, want a manual fallback with `brew uninstall engram`", err)
	}
}
