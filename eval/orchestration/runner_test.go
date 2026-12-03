package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCorpusLoads(t *testing.T) {
	tasks, err := LoadTasks("tasks", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"ambiguous", "broad-map", "readonly-question", "small-bugfix", "small-feature", "two-independent"}
	if len(tasks) != len(want) {
		t.Fatalf("got %d tasks, want %d", len(tasks), len(want))
	}
	for i, task := range tasks {
		if task.ID != want[i] {
			t.Errorf("task %d = %q, want %q", i, task.ID, want[i])
		}
		if task.Prompt == "" {
			t.Errorf("%s: empty prompt", task.ID)
		}
		if _, err := os.Stat(filepath.Join("tasks", task.ID, "fixture", "go.mod")); err != nil {
			t.Errorf("%s: fixture is not a Go module: %v", task.ID, err)
		}
	}
}

func TestLoadTasksFilter(t *testing.T) {
	tasks, err := LoadTasks("tasks", []string{"small-bugfix"})
	if err != nil || len(tasks) != 1 || tasks[0].ID != "small-bugfix" {
		t.Fatalf("tasks=%v err=%v", tasks, err)
	}
	if _, err := LoadTasks("tasks", []string{"nope"}); err == nil {
		t.Error("unknown id must fail")
	}
}
