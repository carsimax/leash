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

// Variant describes how the work dir overrides the loaded configuration, so a
// guidance experiment can run without touching ~/.claude. Project-level
// .claude/agents override user-level agents of the same name.
type Variant struct {
	// OmitClaudeMd copies every lsh-*.md user agent into the work dir with
	// `omitClaudeMd: true` added to its frontmatter.
	OmitClaudeMd bool `json:"omit_claude_md,omitempty"`
	// ExtraRules are files copied into <workdir>/.claude/rules/.
	ExtraRules []string `json:"extra_rules,omitempty"`
}

// IsZero reports whether no variant flag is set (variant A).
func (v Variant) IsZero() bool { return !v.OmitClaudeMd && len(v.ExtraRules) == 0 }

// Label renders the variant flags for report headers.
func (v Variant) Label() string {
	if v.IsZero() {
		return "default (no variant flags)"
	}
	var parts []string
	if v.OmitClaudeMd {
		parts = append(parts, "--omit-claude-md")
	}
	for _, r := range v.ExtraRules {
		parts = append(parts, "--extra-rule "+r)
	}
	return strings.Join(parts, " ")
}

// ruleList is a repeatable string flag (--extra-rule).
type ruleList []string

func (r *ruleList) String() string     { return strings.Join(*r, ",") }
func (r *ruleList) Set(v string) error { *r = append(*r, v); return nil }

// InsertOmitClaudeMd adds `omitClaudeMd: true` after the `name:` line of the
// YAML frontmatter. It is idempotent and fails when there is no frontmatter
// or no name line inside it.
func InsertOmitClaudeMd(content string) (string, error) {
	lines := strings.SplitAfter(content, "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], "\r\n") != "---" {
		return "", fmt.Errorf("no YAML frontmatter")
	}
	nameAt := -1
	for i := 1; i < len(lines); i++ {
		l := strings.TrimRight(lines[i], "\r\n")
		if l == "---" {
			break
		}
		if strings.HasPrefix(l, "omitClaudeMd:") {
			return content, nil
		}
		if nameAt < 0 && strings.HasPrefix(l, "name:") {
			nameAt = i
		}
	}
	if nameAt < 0 {
		return "", fmt.Errorf("no name: line in frontmatter")
	}
	out := append([]string{}, lines[:nameAt+1]...)
	out = append(out, "omitClaudeMd: true\n")
	out = append(out, lines[nameAt+1:]...)
	return strings.Join(out, ""), nil
}

// ApplyVariant writes the variant's files into work. agentsDir is the user
// agents directory (~/.claude/agents); it is only read.
func ApplyVariant(work string, v Variant, agentsDir string) error {
	if v.OmitClaudeMd {
		files, err := filepath.Glob(filepath.Join(agentsDir, "lsh-*.md"))
		if err != nil {
			return err
		}
		if len(files) == 0 {
			return fmt.Errorf("no lsh-*.md agents in %s", agentsDir)
		}
		dst := filepath.Join(work, ".claude", "agents")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			return err
		}
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				return err
			}
			patched, err := InsertOmitClaudeMd(string(data))
			if err != nil {
				return fmt.Errorf("%s: %w", filepath.Base(f), err)
			}
			if err := os.WriteFile(filepath.Join(dst, filepath.Base(f)), []byte(patched), 0o644); err != nil {
				return err
			}
		}
	}
	if len(v.ExtraRules) > 0 {
		dst := filepath.Join(work, ".claude", "rules")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			return err
		}
		for _, r := range v.ExtraRules {
			data, err := os.ReadFile(r)
			if err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dst, filepath.Base(r)), data, 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}

// UserAgentsDir resolves ~/.claude/agents from $HOME at runtime.
func UserAgentsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude", "agents"), nil
}

// PrepareWorkDir copies the fixture to a fresh temp dir outside the repo and
// makes it a git repository with one commit.
func PrepareWorkDir(fixture string) (string, error) {
	return PrepareWorkDirVariant(fixture, Variant{}, "")
}

// PrepareWorkDirVariant is PrepareWorkDir plus the variant files, applied
// before the initial commit so read-only checks see a clean tree.
func PrepareWorkDirVariant(fixture string, v Variant, agentsDir string) (string, error) {
	dir, err := os.MkdirTemp("", "orch-eval-*")
	if err != nil {
		return "", err
	}
	if err := copyTree(fixture, dir); err != nil {
		return dir, err
	}
	if err := ApplyVariant(dir, v, agentsDir); err != nil {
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
	Variant        Variant
	// AgentsDir is the user agents directory read by Variant.OmitClaudeMd.
	AgentsDir string
}

// RunOne runs a task once and writes <task>-<n>.jsonl, .diff and .json to out.
func RunOne(task Task, tasksDir, out string, repeat int, o RunOptions) (RunResult, error) {
	res := RunResult{Task: task.ID, Repeat: repeat, Variant: o.Variant}
	base := fmt.Sprintf("%s-%d", task.ID, repeat)
	work, err := PrepareWorkDirVariant(filepath.Join(tasksDir, task.ID, "fixture"), o.Variant, o.AgentsDir)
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
	if wc, err := WorkdirChangesOf(work); err == nil {
		res.WorkdirChangedFiles = wc
	}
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
