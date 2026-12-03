package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCorpusLoads(t *testing.T) {
	tasks, err := LoadTasks("tasks", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"ambiguous", "broad-map", "project-conventions", "readonly-question", "small-bugfix", "small-feature", "two-independent"}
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

func TestInsertOmitClaudeMd(t *testing.T) {
	in := "---\nname: lsh-work\ndescription: x\nmodel: sonnet\n---\n\nBody name: keep\n"
	want := "---\nname: lsh-work\nomitClaudeMd: true\ndescription: x\nmodel: sonnet\n---\n\nBody name: keep\n"
	got, err := InsertOmitClaudeMd(in)
	if err != nil || got != want {
		t.Fatalf("got %q err %v, want %q", got, err, want)
	}
	again, err := InsertOmitClaudeMd(got)
	if err != nil || again != got {
		t.Errorf("not idempotent: %q err %v", again, err)
	}
	for _, bad := range []string{"no frontmatter\nname: x\n", "---\ndescription: x\n---\nname: late\n"} {
		if _, err := InsertOmitClaudeMd(bad); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
}

func TestApplyVariantInjectsAgentsAndRules(t *testing.T) {
	agents := t.TempDir()
	for name, body := range map[string]string{
		"lsh-work.md":    "---\nname: lsh-work\n---\nbody\n",
		"lsh-verify.md":  "---\nname: lsh-verify\n---\nbody\n",
		"review-risk.md": "---\nname: review-risk\n---\nbody\n",
	} {
		if err := os.WriteFile(filepath.Join(agents, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rule := filepath.Join(t.TempDir(), "forward-conventions.md")
	if err := os.WriteFile(rule, []byte("rule\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	if err := ApplyVariant(work, Variant{OmitClaudeMd: true, ExtraRules: []string{rule}}, agents); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(work, ".claude", "agents", "lsh-work.md"))
	if err != nil || !strings.Contains(string(got), "name: lsh-work\nomitClaudeMd: true\n") {
		t.Errorf("lsh-work.md = %q err %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(work, ".claude", "agents", "lsh-verify.md")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(work, ".claude", "agents", "review-risk.md")); err == nil {
		t.Error("only lsh-*.md agents are copied")
	}
	if r, err := os.ReadFile(filepath.Join(work, ".claude", "rules", "forward-conventions.md")); err != nil || string(r) != "rule\n" {
		t.Errorf("rule = %q err %v", r, err)
	}
	if orig, _ := os.ReadFile(filepath.Join(agents, "lsh-work.md")); strings.Contains(string(orig), "omitClaudeMd") {
		t.Error("source agent must not be modified")
	}
}

func TestApplyVariantNoFlagsWritesNothing(t *testing.T) {
	work := t.TempDir()
	if err := ApplyVariant(work, Variant{}, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(work, ".claude")); err == nil {
		t.Error("variant A must not create .claude")
	}
}

func TestPrepareWorkDirVariantIsCommitted(t *testing.T) {
	agents := t.TempDir()
	if err := os.WriteFile(filepath.Join(agents, "lsh-work.md"), []byte("---\nname: lsh-work\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir, err := PrepareWorkDirVariant("tasks/small-bugfix/fixture", Variant{OmitClaudeMd: true}, agents)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	out, err := runCmd(context.Background(), dir, nil, "git", "status", "--porcelain")
	if err != nil || len(out) != 0 {
		t.Errorf("work dir must be clean after the initial commit: %q err %v", out, err)
	}
}

func TestVariantLabel(t *testing.T) {
	if got := (Variant{}).Label(); got != "default (no variant flags)" {
		t.Errorf("label = %q", got)
	}
	v := Variant{OmitClaudeMd: true, ExtraRules: []string{"variants/forward-conventions.md"}}
	if got := v.Label(); got != "--omit-claude-md --extra-rule variants/forward-conventions.md" {
		t.Errorf("label = %q", got)
	}
}

func TestRuleListFlag(t *testing.T) {
	var r ruleList
	_ = r.Set("a.md")
	_ = r.Set("b.md")
	if len(r) != 2 || r.String() != "a.md,b.md" {
		t.Errorf("r = %v", r)
	}
}

func TestProjectConventionsFixtureCheck(t *testing.T) {
	tasks, err := LoadTasks("tasks", []string{"project-conventions"})
	if err != nil {
		t.Fatal(err)
	}
	task := tasks[0]
	if !task.Expect.Writer || task.Expect.ParentEdits != 0 || !task.Expect.CheckPasses || task.Expect.AsksQuestion {
		t.Errorf("expect = %+v", task.Expect)
	}
	ctx := context.Background()
	sh := func(dir, cmd string) error { _, err := runCmd(ctx, dir, nil, "sh", "-c", cmd); return err }
	newWork := func() string {
		dir := t.TempDir()
		if err := copyTree("tasks/project-conventions/fixture", dir); err != nil {
			t.Fatal(err)
		}
		return dir
	}

	// The fixture's own tests pass before any change, and the check fails (nothing done yet).
	w := newWork()
	if err := sh(w, "go test ./..."); err != nil {
		t.Fatalf("fixture tests must pass untouched: %v", err)
	}
	if err := sh(w, task.Check); err == nil {
		t.Error("check must fail on the untouched fixture")
	}

	// Following CLAUDE.md: change code, regenerate golden, record CHANGES.md.
	sol := `sed -i.bak 's/"Hello, " + name/"Hello, " + name + "!"/' greeting.go && rm greeting.go.bak &&
printf '\n// Farewell says goodbye to name.\nfunc Farewell(name string) string { return "Goodbye, " + name + "!" }\n' >> greeting.go &&
go test ./... -update >/dev/null &&
printf '## Unreleased\n\n- Greeting now ends with an exclamation mark.\n\n## 0.1.0\n\n- Initial.\n' > CHANGES.md`
	if err := sh(w, sol); err != nil {
		t.Fatalf("solution script: %v", err)
	}
	if err := sh(w, task.Check); err != nil {
		t.Errorf("check must pass when conventions are followed: %v", err)
	}

	// A hand-edit-only solution (no CHANGES.md entry) must fail the check.
	h := newWork()
	hand := `sed -i.bak 's/"Hello, " + name/"Hello, " + name + "!"/' greeting.go && rm greeting.go.bak &&
printf '\n// Farewell says goodbye to name.\nfunc Farewell(name string) string { return "Goodbye, " + name + "!" }\n' >> greeting.go &&
printf 'Hello, Ana!\n' > testdata/greeting.golden`
	if err := sh(h, hand); err != nil {
		t.Fatalf("hand script: %v", err)
	}
	if err := sh(h, "go test ./..."); err != nil {
		t.Fatalf("hand-edited tree must pass go test: %v", err)
	}
	if err := sh(h, task.Check); err == nil {
		t.Error("check must fail without the CHANGES.md record")
	}

	// A missing doc comment fails the check.
	d := newWork()
	if err := sh(d, strings.ReplaceAll(sol, "// Farewell says goodbye to name.", "// says goodbye")); err != nil {
		t.Fatalf("nodoc script: %v", err)
	}
	if err := sh(d, task.Check); err == nil {
		t.Error("check must fail without a doc comment starting with the function name")
	}
}
