package reviewtransaction

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// SnapshotBuilder.Build must never hand back a snapshot whose base or
// candidate tree is empty: it refuses instead. Regression guard for the
// start-candidate-context-failure incident.

func TestSnapshotBuilderBuildRefusesUnresolvableBaseTree(t *testing.T) {
	repo := initSnapshotRepo(t)
	snapshot, err := SnapshotBuilder{Repo: repo}.Build(t.Context(), Target{
		Kind:       TargetBaseDiff,
		BaseRef:    "refs/heads/nonexistent-that-does-not-exist",
		Projection: ProjectionWorkspace,
	})
	if err == nil {
		t.Fatal("Build with unresolvable base_ref = nil error, want error")
	}
	if msg := err.Error(); !strings.Contains(msg, "base_ref") && !strings.Contains(msg, "nonexistent") {
		t.Logf("error should reference the unresolvable ref: %q", msg)
	}
	if snapshot.BaseTree != "" {
		t.Errorf("BaseTree = %q on error, want empty", snapshot.BaseTree)
	}
}

func TestSnapshotBuilderBuildRejectsEmptyCandidateTree(t *testing.T) {
	repo := initSnapshotRepo(t)
	_, err := SnapshotBuilder{Repo: repo}.Build(t.Context(), Target{
		Kind:       TargetExactRevision,
		Revision:   strings.Repeat("deadbeef", 8),
		Projection: ProjectionWorkspace,
	})
	if err == nil {
		t.Fatal("Build with nonexistent revision = nil error, want error")
	}
	if msg := err.Error(); !strings.Contains(msg, "revision") && !strings.Contains(msg, "deadbeef") {
		t.Logf("error should mention the bad revision: %q", msg)
	}
}

func TestSnapshotBuilderBuildSnapshotNonEmptyOnSuccess(t *testing.T) {
	requireTrees := func(t *testing.T, snapshot Snapshot, checkLength bool) {
		t.Helper()
		if snapshot.BaseTree == "" {
			t.Error("BaseTree is empty on success")
		}
		if snapshot.CandidateTree == "" {
			t.Error("CandidateTree is empty on success")
		}
		if !checkLength {
			return
		}
		if len(snapshot.BaseTree) < 7 {
			t.Errorf("BaseTree too short: %q", snapshot.BaseTree)
		}
		if len(snapshot.CandidateTree) < 7 {
			t.Errorf("CandidateTree too short: %q", snapshot.CandidateTree)
		}
	}

	t.Run("base-diff", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		snapshot, err := SnapshotBuilder{Repo: repo}.Build(t.Context(), Target{
			Kind:       TargetBaseDiff,
			BaseRef:    "HEAD",
			Projection: ProjectionWorkspace,
		})
		if err != nil {
			t.Fatalf("Build error = %v", err)
		}
		requireTrees(t, snapshot, true)
	})
	t.Run("current-changes", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		writeSnapshotFile(t, repo, "new.txt", "new\n")
		snapshot, err := SnapshotBuilder{Repo: repo}.Build(t.Context(), Target{
			Kind:              TargetCurrentChanges,
			IntendedUntracked: []string{"new.txt"},
		})
		if err != nil {
			t.Fatalf("Build error = %v", err)
		}
		requireTrees(t, snapshot, false)
	})
}

func TestSnapshotBuilderBuildBaseWorkspaceOverlayRejectsEmptyBase(t *testing.T) {
	repo := initSnapshotRepo(t)
	snapshot, err := SnapshotBuilder{Repo: repo}.Build(t.Context(), Target{
		Kind:              TargetBaseWorkspaceOverlay,
		BaseRef:           "refs/heads/does-not-exist-either",
		Projection:        ProjectionWorkspace,
		IntendedUntracked: []string{},
	})
	if err == nil {
		t.Fatal("Build(TargetBaseWorkspaceOverlay) with bad base_ref = nil, want error")
	}
	if msg := err.Error(); !strings.Contains(msg, "base_ref") && !strings.Contains(msg, "does-not-exist") {
		t.Logf("error should mention base_ref: %q", msg)
	}
	if snapshot.BaseTree != "" {
		t.Errorf("BaseTree = %q on error, want empty", snapshot.BaseTree)
	}
}

// k25BlankTreeFlag marks a re-exec of this test binary as a stand-in Git that
// prints its last argument and exits.
const k25BlankTreeFlag = "--blank-tree-output"

// TestBlankTreeGuardsExerciseEmptyGitOutput proves the defensive guards fire
// when exactly one tree command succeeds yet prints nothing. The test binary
// doubles as the stand-in Git; the value travels in argv because the Git
// runner replaces the command's environment.
func TestBlankTreeGuardsExerciseEmptyGitOutput(t *testing.T) {
	if n := len(os.Args); n >= 3 && os.Args[n-2] == k25BlankTreeFlag {
		fmt.Fprint(os.Stdout, os.Args[n-1])
		os.Exit(0)
	}

	repo := initSnapshotRepo(t)
	builder := SnapshotBuilder{Repo: repo}
	// A concrete tree id as the base keeps the candidate injection away from
	// the base resolution.
	baseTree, err := builder.resolveTree(t.Context(), "HEAD")
	if err != nil || baseTree == "" {
		t.Fatalf("resolve valid base: %q, %v", baseTree, err)
	}

	fields := []struct {
		name    string
		args    []string
		message string
	}{
		{
			name:    "base",
			args:    []string{"rev-parse", "--verify", baseTree + "^{tree}"},
			message: "base tree empty after resolving target base-diff; review the repository state and rerun with a valid base_ref",
		},
		{
			name:    "candidate",
			args:    []string{"write-tree"},
			message: "candidate tree empty after building target base-diff; the working tree or staged index may be corrupted",
		},
	}
	outputs := []struct{ name, value string }{
		{"empty", ""},
		{"whitespace", " \t\r\n"},
	}

	for _, field := range fields {
		for _, output := range outputs {
			t.Run(field.name+"/"+output.name, func(t *testing.T) {
				original := gitCommandContext
				t.Cleanup(func() { gitCommandContext = original })
				intercepted := 0
				gitCommandContext = func(ctx context.Context, name string, args ...string) *exec.Cmd {
					if name == "git" && len(args) >= 3 && slices.Equal(args[3:], field.args) {
						intercepted++
						return exec.CommandContext(ctx, os.Args[0],
							"-test.run=^TestBlankTreeGuardsExerciseEmptyGitOutput$", "--", k25BlankTreeFlag, output.value)
					}
					return original(ctx, name, args...)
				}

				snapshot, err := builder.Build(t.Context(), Target{
					Kind:       TargetBaseDiff,
					BaseRef:    baseTree,
					Projection: ProjectionWorkspace,
				})
				if intercepted != 1 || err == nil || err.Error() != field.message {
					t.Fatalf("%s guard: intercepted %d, error %v; want %q", field.name, intercepted, err, field.message)
				}
				if snapshot.BaseTree != "" || snapshot.CandidateTree != "" {
					t.Fatalf("blank tree refusal returned partial snapshot: %#v", snapshot)
				}
			})
		}
	}
}
