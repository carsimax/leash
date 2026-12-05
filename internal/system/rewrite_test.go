package system

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestNpmPrefixUnderHomeComparesWholePathElements(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "npm"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)

	var prefix string
	restore := runProbe
	t.Cleanup(func() { runProbe = restore })
	runProbe = func(*exec.Cmd) ([]byte, error) { return []byte(prefix + "\n"), nil }

	tests := []struct {
		prefix string
		want   bool
	}{
		{"/Users/al", true},
		{"/Users/al/", true},
		{"/Users/al/.npm-global", true},
		{"/Users/alice/.npm", false},
		{"/Users", false},
		{"/Users/al/../bob", false},
		{"relative/prefix", false},
		{"", false},
	}
	for _, tt := range tests {
		prefix = tt.prefix
		if got := npmPrefixUnderHome(context.Background(), "/Users/al"); got != tt.want {
			t.Errorf("npmPrefixUnderHome(prefix %q) = %v, want %v", tt.prefix, got, tt.want)
		}
	}
}

func TestProbeDoesNotRunACommandThatIsNotOnPath(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	restore := runProbe
	t.Cleanup(func() { runProbe = restore })
	runProbe = func(cmd *exec.Cmd) ([]byte, error) {
		t.Errorf("runProbe called for %v", cmd.Args)
		return nil, nil
	}

	if npmPrefixUnderHome(context.Background(), "/Users/al") {
		t.Fatal("npmPrefixUnderHome() = true without npm on PATH")
	}
}

func TestAddToUserPathRejectsAnEmptyDirectory(t *testing.T) {
	const start = "/a:/b"
	for _, dir := range []string{"", "  ", `""`} {
		t.Setenv("PATH", start)
		addition, err := AddToUserPathWithResult(dir)
		if err == nil || addition != (UserPathAddition{}) {
			t.Errorf("AddToUserPathWithResult(%q) = %+v, %v; want an error and no addition", dir, addition, err)
		}
		if err := AddToUserPath(dir); err == nil {
			t.Errorf("AddToUserPath(%q) = nil, want an error", dir)
		}
		if err := RemoveFromUserPath(dir); err != nil {
			t.Errorf("RemoveFromUserPath(%q) = %v, want nil", dir, err)
		}
		if got := os.Getenv("PATH"); got != start {
			t.Errorf("dir %q: PATH = %q, want %q", dir, got, start)
		}
	}
}

func TestAddToUserPathMatchesEntriesTheWayRemovalDoes(t *testing.T) {
	const start = `/x: "/a" :/y`
	t.Setenv("PATH", start)
	addition, err := AddToUserPathWithResult("/a")
	if err != nil || addition.ProcessAdded {
		t.Fatalf("AddToUserPathWithResult() = %+v, %v; want the quoted entry to count as present", addition, err)
	}
	if got := os.Getenv("PATH"); got != start {
		t.Fatalf("PATH = %q, want %q", got, start)
	}

	// An empty entry names no directory, so it never matches ".".
	t.Setenv("PATH", "/a::/b")
	addition, err = AddToUserPathWithResult(".")
	if err != nil || !addition.ProcessAdded {
		t.Fatalf("AddToUserPathWithResult(\".\") = %+v, %v; want an addition", addition, err)
	}
	if got := os.Getenv("PATH"); got != ".:/a::/b" {
		t.Fatalf("PATH = %q, want %q", got, ".:/a::/b")
	}
}

func TestAddToUserPathFailureReportsNoAddition(t *testing.T) {
	t.Setenv("PATH", "/a")
	addition, err := AddToUserPathWithResult("/bad\x00dir")
	if err == nil || addition.ProcessAdded {
		t.Fatalf("AddToUserPathWithResult() = %+v, %v; want an error and ProcessAdded false", addition, err)
	}
}
