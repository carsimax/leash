package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// nonGitReviewModeCWD points Repo at an empty directory outside any git
// repository.
func nonGitReviewModeCWD(sandbox *Sandbox) error {
	dir := filepath.Join(sandbox.Root, "not-a-git-repo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	sandbox.Repo = dir
	return nil
}

// issue3813NoTTYInput types nothing into the pty.
func issue3813NoTTYInput(*bufio.Reader, io.WriteCloser) error { return nil }

// issue3813ModeStatus checks a global mode answer given outside git: the
// persisted global source, no clone-local value, no .git created in the cwd,
// and HOME inside the sandbox root.
func issue3813ModeStatus(operation, source, global string) func(*Sandbox, Observation) error {
	return func(sandbox *Sandbox, observation Observation) error {
		if observation.ExitCode != 0 {
			return fmt.Errorf("review mode %s outside Git exited %d: %s", operation, observation.ExitCode, firstLine(observation.Stderr, observation.Stdout))
		}
		var answer struct {
			Operation string `json:"operation"`
			Scope     string `json:"scope"`
			Status    struct {
				Effective  string `json:"effective"`
				Source     string `json:"source"`
				Global     string `json:"global"`
				CloneLocal string `json:"clone_local"`
			} `json:"status"`
		}
		if err := json.Unmarshal([]byte(strings.TrimSpace(observation.Stdout)), &answer); err != nil {
			return fmt.Errorf("parse review mode %s JSON: %w", operation, err)
		}
		got := answer.Status
		if answer.Operation != operation || got.Effective != global || got.Source != source || got.Global != global || got.CloneLocal != "" {
			return fmt.Errorf("review mode %s outside Git = operation=%q effective=%q source=%q global=%q clone=%q, want operation=%q source=%q global/effective=%q and unset clone",
				operation, answer.Operation, got.Effective, got.Source, got.Global, got.CloneLocal, operation, source, global)
		}
		if _, err := os.Lstat(filepath.Join(sandbox.Repo, ".git")); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("review mode %s created Git metadata in non-Git cwd: %v", operation, err)
		}
		home, root := filepath.Clean(sandbox.Home), filepath.Clean(sandbox.Root)
		if !strings.HasPrefix(home, root) {
			return fmt.Errorf("journey HOME %s is outside sandbox root %s", home, root)
		}
		return nil
	}
}

// issue3813RunTTY runs a review mode command on a pty in Repo and checks its
// answer with issue3813ModeStatus.
func issue3813RunTTY(operation, source, global string, args ...string) func(*journeyRun) error {
	return func(r *journeyRun) error {
		observation, err := r.runTTY(args, false, issue3813NoTTYInput)
		if err != nil {
			return err
		}
		return issue3813ModeStatus(operation, source, global)(r.sandbox, observation)
	}
}

// issue3813Journeys drives global review mode from a directory that is not a
// git repository.
func issue3813Journeys() []Journey {
	return []Journey{{
		ID:     "j122-global-review-mode-from-non-git-cwd",
		Title:  "#3813: global review mode works from a non-Git cwd",
		Source: "#3813: global scope has no repository dimension and must not fail after writing isolated HOME state",
		Review: reviewUntouched,
		Steps: []Step{
			b4FixtureStep("fixture: non-Git working directory", nonGitReviewModeCWD),
			{Name: "enable global review mode outside Git through a PTY",
				Composite: issue3813RunTTY("enable", "global", "on", "review", "mode", "enable", "--scope", "global", "--json")},
			{Name: "fresh status reports enabled global source outside Git through a PTY",
				Composite: issue3813RunTTY("status", "global", "on", "review", "mode", "status", "--json")},
			{Name: "disable global review mode outside Git through a PTY",
				Composite: issue3813RunTTY("disable", "global", "off", "review", "mode", "disable", "--scope", "global", "--json")},
		},
	}}
}
