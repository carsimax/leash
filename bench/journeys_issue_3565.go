package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Journey j3565: skill-registry list and refresh must resolve a literal "."
// cwd to the project instead of skipping it as the filesystem root.

func issue3565Journeys() []Journey {
	return []Journey{{
		ID:     "j3565-skill-registry-dot-cwd",
		Title:  "#3565: skill-registry list and refresh honor literal dot cwd",
		Source: "https://github.com/Gentleman-Programming/gentle-ai/issues/3565",
		Review: reviewUntouched,
		Steps: []Step{
			{Name: "fixture: git project with a project-local skill", Fixture: issue3565ProjectSkillFixture},
			{Name: "list --json --cwd . reports the project skill as project-scoped", Args: issue3565ListDotArgs, After: issue3565VerifyListDot},
			{Name: "refresh --cwd . writes the project registry instead of filesystem-root skip", Args: issue3565RefreshDotArgs, After: issue3565VerifyRefreshDot},
		},
	}}
}

// b8Issue3565SkillPath is where the fixture puts the project-local skill.
func b8Issue3565SkillPath(sandbox *Sandbox) string {
	return filepath.Join(sandbox.Repo, "skills", "project-local", "SKILL.md")
}

// issue3565ProjectSkillFixture leaves an untracked project-local skill in a
// fresh repository.
func issue3565ProjectSkillFixture(sandbox *Sandbox) error {
	if err := baseRepo(sandbox); err != nil {
		return err
	}
	return sandbox.write(b8Issue3565SkillPath(sandbox),
		"---\nname: project-local\ndescription: project skill visible from literal dot cwd\n---\n\nUse the project skill.\n")
}

func issue3565ListDotArgs(*Sandbox) ([]string, error) {
	return []string{"skill-registry", "list", "--json", "--cwd", "."}, nil
}

func issue3565RefreshDotArgs(*Sandbox) ([]string, error) {
	return []string{"skill-registry", "refresh", "--cwd", "."}, nil
}

// issue3565VerifyListDot requires exactly the project skill, project-scoped,
// at an absolute path naming the fixture's file.
func issue3565VerifyListDot(sandbox *Sandbox, observation Observation) error {
	if observation.ExitCode != 0 {
		return fmt.Errorf("list --json --cwd . exited %d: %s", observation.ExitCode, firstLine(observation.Stderr))
	}
	var rows []struct {
		Name  string `json:"name"`
		Scope string `json:"scope"`
		Path  string `json:"path"`
	}
	if err := json.Unmarshal([]byte(observation.Stdout), &rows); err != nil {
		return fmt.Errorf("parse list --json --cwd . output: %w (stdout: %s)", err, firstLine(observation.Stdout))
	}
	if len(rows) != 1 {
		return fmt.Errorf("list --json --cwd . returned %#v, want exactly the project skill", rows)
	}
	want := b8Issue3565SkillPath(sandbox)
	row := rows[0]
	if row.Name != "project-local" || row.Scope != "project" {
		return fmt.Errorf("list --json --cwd . row = %#v, want project-local/project/%s", row, want)
	}
	if !filepath.IsAbs(row.Path) {
		return fmt.Errorf("list --json --cwd . path = %q, want an absolute project skill path", row.Path)
	}
	listed, err := os.Stat(row.Path)
	if err != nil {
		return fmt.Errorf("stat listed skill path %q: %w", row.Path, err)
	}
	expected, err := os.Stat(want)
	if err != nil {
		return fmt.Errorf("stat expected skill path %q: %w", want, err)
	}
	if !os.SameFile(listed, expected) {
		return fmt.Errorf("list --json --cwd . path = %q, want same file as %s", row.Path, want)
	}
	return nil
}

// issue3565VerifyRefreshDot requires a reported refresh that wrote the
// project registry rather than a filesystem-root skip.
func issue3565VerifyRefreshDot(sandbox *Sandbox, observation Observation) error {
	if observation.ExitCode != 0 {
		return fmt.Errorf("refresh --cwd . exited %d: %s", observation.ExitCode, firstLine(observation.Stderr))
	}
	if strings.Contains(observation.Stdout, "filesystem-root") || strings.Contains(observation.Stdout, "skipped") {
		return fmt.Errorf("refresh --cwd . skipped instead of refreshing project registry: %s", firstLine(observation.Stdout))
	}
	if !strings.Contains(observation.Stdout, "Skill registry refreshed") {
		return fmt.Errorf("refresh --cwd . did not report a refreshed project registry: %s", firstLine(observation.Stdout))
	}
	if _, err := os.Stat(filepath.Join(sandbox.Repo, ".atl", "skill-registry.md")); err != nil {
		return fmt.Errorf("refresh --cwd . did not write the project registry: %w", err)
	}
	return nil
}
