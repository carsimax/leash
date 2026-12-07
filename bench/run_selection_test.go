package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// t1WriteStub writes an executable shell script and returns its path.
func t1WriteStub(t *testing.T, dir, name, script string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatalf("write stub: %v", err)
	}
	return path
}

func TestBlankOnlySelectorRunsTheDefaultCorpus(t *testing.T) {
	cases := []struct {
		name string
		only []string
	}{
		{"only omitted", nil},
		{"only commas and blanks", []string{"--only", " , "}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			log := filepath.Join(dir, "argv.log")
			stub := t1WriteStub(t, dir, "lsh-stub", `echo "$*" >> '`+log+`'
if [ "$1" = "--version" ]; then
  echo test
  exit 0
fi
echo 'unknown review command "review"' >&2
exit 1
`)
			corpus := func() []Journey {
				return []Journey{{
					ID:     "known",
					Review: reviewUntouched,
					Steps: []Step{{
						Name:    "invoke test binary",
						Fixture: func(s *Sandbox) error { return os.MkdirAll(s.Repo, 0o755) },
						Args:    func(*Sandbox) ([]string, error) { return []string{"review"}, nil },
					}},
				}}
			}
			out := filepath.Join(dir, "results.json")
			args := append([]string{"--binary", stub, "--out", out}, c.only...)
			if code := commandRunWith(args, func(string) bool { return true }, corpus); code != 0 {
				t.Fatalf("commandRunWith exit = %d, want 0", code)
			}
			results, err := readResults(out)
			if err != nil {
				t.Fatalf("read results: %v", err)
			}
			if len(results.Journeys) != 1 || results.Journeys[0].ID != "known" {
				t.Errorf("results journeys = %+v, want exactly [known]", results.Journeys)
			}
			logged, err := os.ReadFile(log)
			if err != nil {
				t.Fatalf("read stub log: %v", err)
			}
			if !strings.Contains(string(logged), "review\n") {
				t.Errorf("stub log %q shows the journey step never ran", logged)
			}
		})
	}
}

func TestExecutableNeedsAnExecuteBit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "binary")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if executable(path) {
		t.Error("a 0o644 file counts as executable")
	}
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if !executable(path) {
		t.Error("a 0o755 file does not count as executable")
	}
}
