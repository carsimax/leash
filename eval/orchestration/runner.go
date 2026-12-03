package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// LoadTasks reads tasks/<id>/task.json under dir, optionally filtered by ids.
func LoadTasks(dir string, ids []string) ([]Task, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	found := map[string]bool{}
	var tasks []Task
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name(), "task.json"))
		if err != nil {
			return nil, err
		}
		var t Task
		if err := json.Unmarshal(data, &t); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		if t.ID != e.Name() {
			return nil, fmt.Errorf("task %q: id does not match directory %q", t.ID, e.Name())
		}
		if len(want) > 0 && !want[t.ID] {
			continue
		}
		found[t.ID] = true
		tasks = append(tasks, t)
	}
	var missing []string
	for id := range want {
		if !found[id] {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, fmt.Errorf("unknown task(s): %s", strings.Join(missing, ", "))
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].ID < tasks[j].ID })
	return tasks, nil
}

// copyTree copies the directory src into dst (files and directories only).
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

func runCmd(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	}
	return cmd.CombinedOutput()
}

// PrepareWorkDir copies the fixture to a fresh temp dir outside the repo and
// makes it a git repository with one commit.
func PrepareWorkDir(fixture string) (string, error) {
	dir, err := os.MkdirTemp("", "orch-eval-*")
	if err != nil {
		return "", err
	}
	if err := copyTree(fixture, dir); err != nil {
		return dir, err
	}
	ctx := context.Background()
	steps := [][]string{
		{"init", "--quiet"},
		{"add", "-A"},
		{"-c", "user.name=eval", "-c", "user.email=eval@example.invalid", "-c", "commit.gpgsign=false", "commit", "--quiet", "-m", "initial"},
	}
	for _, s := range steps {
		if out, err := runCmd(ctx, dir, nil, "git", s...); err != nil {
			return dir, fmt.Errorf("git %s: %v: %s", s[0], err, out)
		}
	}
	return dir, nil
}

// RunOptions configures one session.
type RunOptions struct {
	ClaudeBin      string
	ConfigDir      string
	PermissionMode string
	Timeout        time.Duration
	Keep           bool
}

// RunOne runs a task once and writes <task>-<n>.jsonl, .diff and .json to out.
func RunOne(task Task, tasksDir, out string, repeat int, o RunOptions) (RunResult, error) {
	res := RunResult{Task: task.ID, Repeat: repeat}
	base := fmt.Sprintf("%s-%d", task.ID, repeat)
	work, err := PrepareWorkDir(filepath.Join(tasksDir, task.ID, "fixture"))
	res.WorkDir = work
	if err != nil {
		res.Error = err.Error()
		return res, err
	}
	if !o.Keep {
		defer os.RemoveAll(work)
	}

	args := []string{"-p", task.Prompt, "--output-format", "stream-json", "--verbose", "--permission-mode", o.PermissionMode}
	env := os.Environ()
	if o.ConfigDir != "" {
		env = append(env, "CLAUDE_CONFIG_DIR="+o.ConfigDir)
	}
	transcript := filepath.Join(out, base+".jsonl")
	res.Transcript = filepath.Base(transcript)
	f, err := os.Create(transcript)
	if err != nil {
		return res, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), o.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, o.ClaudeBin, args...)
	cmd.Dir = work
	cmd.Env = env
	cmd.Stdout = f
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.WaitDelay = 10 * time.Second
	runErr := cmd.Run()
	f.Close()
	if ctx.Err() == context.DeadlineExceeded {
		res.TimedOut = true
	}
	if runErr != nil {
		res.Error = runErr.Error()
		if ee, ok := runErr.(*exec.ExitError); ok {
			res.ExitCode = ee.ExitCode()
		} else {
			res.ExitCode = -1
		}
		if s := strings.TrimSpace(stderr.String()); s != "" {
			res.Error += ": " + s
		}
	}

	if rf, err := os.Open(transcript); err == nil {
		res.Metrics, _ = ParseTranscript(rf)
		rf.Close()
	}

	bg := context.Background()
	if _, err := runCmd(bg, work, nil, "git", "add", "-A"); err == nil {
		if diff, err := runCmd(bg, work, nil, "git", "diff", "--cached"); err == nil {
			_ = os.WriteFile(filepath.Join(out, base+".diff"), diff, 0o644)
		}
	}
	if task.Check != "" {
		cctx, ccancel := context.WithTimeout(bg, 5*time.Minute)
		_, cerr := runCmd(cctx, work, nil, "sh", "-c", task.Check)
		ccancel()
		res.CheckRan = true
		if cerr != nil {
			res.CheckExit = 1
			if ee, ok := cerr.(*exec.ExitError); ok {
				res.CheckExit = ee.ExitCode()
			}
		}
	}
	res.Expectations = Evaluate(task, res)
	data, _ := json.MarshalIndent(res, "", "  ")
	if err := os.WriteFile(filepath.Join(out, base+".json"), data, 0o644); err != nil {
		return res, err
	}
	return res, nil
}
