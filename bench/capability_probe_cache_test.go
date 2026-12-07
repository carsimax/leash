package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHelpReadAndProbeUseSeparateCacheEntries(t *testing.T) {
	root := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	binary := filepath.Join(root, "fake")
	sandbox, err := newSandbox(binary, root)
	if err != nil {
		t.Fatalf("newSandbox: %v", err)
	}
	if err := os.MkdirAll(sandbox.Repo, 0o755); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
case " $* " in
  *" --help "*)
    echo 'Error: flag provided but not defined: -help' >&2
    exit 1
    ;;
esac
echo 'Error: fixture requires --cwd' >&2
exit 1
`
	if err := os.WriteFile(binary, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	probe := newCapabilityProbe(sandbox)
	verb := []string{"legacy", "finish"}
	if ok, _ := probe.supported(&Capability{Verb: verb}); ok {
		t.Fatal("help read: supported = true, want false (the help flag is undefined)")
	}
	probed := &Capability{Verb: verb, Probe: []string{"legacy", "finish", "--expected-revision=probe"}}
	if ok, reason := probe.supported(probed); !ok {
		t.Errorf("probe: supported = false (%s), want true: the answer came from the help read's cache entry", reason)
	}
}
