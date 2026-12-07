package cli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// k24GitDubiousOwnership is git 2.55.0's refusal, byte for byte, for a
// repository owned by another account (rev-parse exits 128). Both verbs take
// the repository path.
const k24GitDubiousOwnership = "fatal: detected dubious ownership in repository at '%s'\n" +
	"To add an exception for this directory, call:\n" +
	"\n" +
	"\tgit config --global --add safe.directory %s"

// k24GitNotARepository is an unrelated setup failure that also exits 128.
const k24GitNotARepository = "fatal: not a git repository (or any of the parent directories): .git"

// k24GitShimScript fails only the repository-directory resolution of the
// opaque repository context (the rev-parse that asks for --git-common-dir)
// and hands every other invocation to the real git.
const k24GitShimScript = `#!/bin/sh
for arg in "$@"; do
	if [ "$arg" = "--git-common-dir" ]; then
		printf '%s\n' "$LSH_TEST_GIT_STDERR" >&2
		exit 128
	fi
done
exec "$LSH_TEST_REAL_GIT" "$@"
`

// k24InstallGitShim puts a git in front of PATH that answers the repository
// resolution with stderr and exit 128.
func k24InstallGitShim(t *testing.T, stderr string) {
	t.Helper()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is unavailable")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(k24GitShimScript), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LSH_TEST_REAL_GIT", realGit)
	t.Setenv("LSH_TEST_GIT_STDERR", stderr)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// startedOpaqueCaptureBinding starts a lens-selecting review through the
// negotiated START and returns the capture-result binding that addresses it
// by its opaque repository context, the path of an empty reviewer result,
// and the repository. The working directory is moved out of the repository.
func startedOpaqueCaptureBinding(t *testing.T, lineage string) ([]string, string, string) {
	t.Helper()
	reviewEnabledHome(t)
	repo := initReviewCLIRepo(t)
	// An auth path makes START select lenses.
	writeReviewStartCandidate(t, repo, "internal/auth/session.go", "package auth\n\nfunc Trust() {}\n", 0o644)
	started := runNegotiatedReviewStart(t, repo, lineage)
	if started.RepositoryContext == nil || len(started.SelectedLenses) == 0 {
		t.Fatalf("START result = %#v", started)
	}
	input := filepath.Join(t.TempDir(), "reviewer.json")
	if err := os.WriteFile(input, []byte(`{"findings":[],"evidence":[]}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	reference := started.RepositoryContext
	binding := []string{
		"--cwd", repo,
		"--repository-context", reference.Handle,
		"--lineage", started.LineageID,
		"--target", reference.TargetIdentity,
		"--expected-revision", reference.Revision,
		"--lens", started.SelectedLenses[0],
		"--order", "0",
	}
	return binding, input, repo
}

func k24WithArgs(binding []string, extra ...string) []string {
	return append(append([]string{}, binding...), extra...)
}

func TestOpaqueRepositoryContextSurfacesGitTrustRefusal(t *testing.T) {
	reviewEnabledHome(t)
	rows := []struct {
		name string
		run  func(binding []string) error
	}{
		{
			name: "capture-result-preflight",
			run: func(binding []string) error {
				return RunReviewCaptureResult(k24WithArgs(binding, "--preflight"), io.Discard)
			},
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			binding, _, repo := startedOpaqueCaptureBinding(t, "git-trust-"+row.name)
			k24InstallGitShim(t, fmt.Sprintf(k24GitDubiousOwnership, repo, repo))

			err := row.run(binding)
			if err == nil {
				t.Fatal("operation succeeded despite a Git ownership refusal")
			}
			message := err.Error()
			if !strings.Contains(message, "git_repository_untrusted") {
				t.Fatalf("failure does not carry the typed Git trust code: %s", message)
			}
			if strings.Contains(message, "next_transition") {
				t.Fatalf("failure still advises refreshing the transition, which cannot change Git trust: %s", message)
			}
			if !strings.Contains(message, "Restart the host process") {
				t.Fatalf("failure carries no instruction the caller can carry out: %s", message)
			}
			if strings.Contains(message, repo) || strings.Contains(message, os.Getenv("HOME")) {
				t.Fatalf("failure leaked a private path: %s", message)
			}
			if scrubbed := reviewScrubDefectReportField(message); scrubbed != message {
				t.Fatalf("failure is not path-safe; privacy gate rewrote it to %q", scrubbed)
			}
		})
	}
}

func TestUnrelatedRepositoryContextFailureIsNotLabelledUntrusted(t *testing.T) {
	reviewEnabledHome(t)
	binding, _, repo := startedOpaqueCaptureBinding(t, "git-trust-unrelated")
	k24InstallGitShim(t, k24GitNotARepository)

	err := RunReviewCaptureResult(k24WithArgs(binding, "--preflight"), io.Discard)
	if err == nil {
		t.Fatal("preflight succeeded despite an unresolvable repository")
	}
	message := err.Error()
	if strings.Contains(message, "git_repository_untrusted") {
		t.Fatalf("an unrelated git failure was mislabelled as a Git trust refusal: %s", message)
	}
	if !strings.Contains(message, "rctx2_resolution_failed") {
		t.Fatalf("unrelated Git failure lost its V2 resolution code: %s", message)
	}
	if strings.Contains(message, repo) {
		t.Fatalf("failure leaked a private path: %s", message)
	}
}
