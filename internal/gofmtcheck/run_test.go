package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runCommand executes name with args inside dir and fails the test when the
// command exits with an error.
func runCommand(t *testing.T, dir, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s failed: %v: %s", name, err, output)
	}
}

type fixtureFile struct {
	name    string
	content string
}

func TestRun(t *testing.T) {
	cases := []struct {
		name  string
		files []fixtureFile
		want  int
		frags []string
	}{
		{
			name:  "clean",
			files: []fixtureFile{{"clean.go", "package clean\n"}},
			want:  0,
		},
		{
			name: "lists every malformed path",
			files: []fixtureFile{
				{"first.go", "package first\n\nvar x=1\n"},
				{"nested/second.go", "package second\n\nvar y=2\n"},
			},
			want:  1,
			frags: []string{"first.go", "nested/second.go"},
		},
		{
			name:  "parse error is nonzero and reported",
			files: []fixtureFile{{"broken.go", "package broken\nfunc nope(\n"}},
			want:  1,
			frags: []string{"broken.go", "expected"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			runCommand(t, root, "git", "init", "--quiet")
			for _, f := range tc.files {
				path := filepath.Join(root, filepath.FromSlash(f.name))
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(f.content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			runCommand(t, root, "git", "add", ".")

			var stdout, stderr bytes.Buffer
			got := run(root, &stdout, &stderr)
			if got != tc.want {
				t.Fatalf("run() = %d, want %d; stdout=%q stderr=%q", got, tc.want, stdout.String(), stderr.String())
			}

			output := filepath.ToSlash(stdout.String() + stderr.String())
			for _, want := range tc.frags {
				if !strings.Contains(output, want) {
					t.Errorf("output %q does not contain %q", output, want)
				}
			}

			for _, f := range tc.files {
				data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f.name)))
				if err != nil {
					t.Fatal(err)
				}
				if string(data) != f.content {
					t.Errorf("%s was modified", f.name)
				}
			}
		})
	}
}

func TestRunChecksUntrackedGoFiles(t *testing.T) {
	root := t.TempDir()
	runCommand(t, root, "git", "init", "--quiet")

	const name = "new_unformatted.go"
	const content = "package untracked\n\nvar value=1\n"
	path := filepath.Join(root, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if got := run(root, &stdout, &stderr); got != 1 {
		t.Fatalf("run() = %d, want 1; stdout=%q stderr=%q", got, stdout.String(), stderr.String())
	}
	output := stdout.String() + stderr.String()
	if !strings.Contains(output, name) {
		t.Fatalf("output %q does not contain %q", output, name)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != content {
		t.Fatalf("untracked file was modified: %q", got)
	}
}
