package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/pipeline"
)

// executeRollbackAfterOverwrite snapshots targets, overwrites every target in
// a later apply step that then fails, and returns the pipeline result, driving
// the same rollbackRestoreStep a failed install or sync runs.
func executeRollbackAfterOverwrite(t *testing.T, home, workspace string, targets []string) pipeline.ExecutionResult {
	t.Helper()
	state := &runtimeState{}
	cause := errors.New("injected failure after the managed writes")
	plan := pipeline.StagePlan{
		Prepare: []pipeline.Step{prepareBackupStep{id: "prepare:backup-snapshot", snapshotter: backup.NewSnapshotter(), snapshotDir: filepath.Join(t.TempDir(), "snapshot"), targets: targets, state: state}},
		Apply: []pipeline.Step{
			rollbackRestoreStep{id: "apply:rollback-restore", state: state, homeDir: home, workspaceDir: workspace},
			overwriteAllThenFailStep{paths: targets, cause: cause},
		},
	}
	result := pipeline.NewOrchestrator(pipeline.DefaultRollbackPolicy()).Execute(plan)
	if !errors.Is(result.Err, cause) {
		t.Fatalf("pipeline error = %v, want the injected failure", result.Err)
	}
	return result
}

// errorNamesPath reports whether err names path as the restore formats it: %q
// doubles Windows backslashes, and the guard may report the canonical spelling
// (8.3 short names such as RUNNER~1 expanded), so either form is accepted.
func errorNamesPath(t *testing.T, err error, path string) bool {
	t.Helper()
	forms := []string{path}
	if canonical, evalErr := filepath.EvalSymlinks(path); evalErr == nil {
		forms = append(forms, canonical)
	}
	for _, form := range forms {
		if strings.Contains(err.Error(), strings.Trim(strconv.Quote(form), `"`)) {
			return true
		}
	}
	return false
}

const overwrittenContent = "managed content\n"

type overwriteAllThenFailStep struct {
	paths []string
	cause error
}

func (s overwriteAllThenFailStep) ID() string { return "test:overwrite-all-then-fail" }
func (s overwriteAllThenFailStep) Run() error {
	for _, path := range s.paths {
		if err := os.WriteFile(path, []byte(overwrittenContent), 0o644); err != nil {
			return err
		}
	}
	return s.cause
}
func (s overwriteAllThenFailStep) Rollback() error { return nil }

// TestRollbackRootsAreHomeAndWorkspace pins the derived roots: the historical
// home and workspace pair, whatever the targets.
func TestRollbackRootsAreHomeAndWorkspace(t *testing.T) {
	home, _ := redirectedAppDataCLIHome(t)
	workspace := t.TempDir()
	want := []string{home, workspace}
	if got := rollbackRoots(home, workspace); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("rollbackRoots() = %v, want %v", got, want)
	}
	if got := rollbackRoots(home, ""); strings.Join(got, "|") != home {
		t.Fatalf("rollbackRoots(no workspace) = %v, want [%s]", got, home)
	}
}
