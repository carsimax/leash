package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const featuresHeader = "Open ODD features in this project (resume with mem_search on `lsh/<feature>/tasks`, then read the document):"

func writeFeatureDoc(t *testing.T, project, name, body string) {
	t.Helper()
	dir := filepath.Join(project, "lsh", "tasks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Break: changing the open/done/dropped rule, the first-open-task choice, the ID/link/status extraction or the name fallback fails a row.
func TestParseOpenFeature(t *testing.T) {
	tests := []struct {
		name     string
		doc      string
		wantOpen bool
		want     openFeature
	}{
		{"first open task wins over later ones", "# Alpha\n\n## Tasks\n\n- T1 [S1] a — route: lsh-work — status: done — commit: abc\n- T2 [S2] b — route: lsh-work — status: pending\n- T3 [S3] c — status: in progress\n", true,
			openFeature{Path: "lsh/tasks/f.md", Name: "Alpha", TaskID: "T2", Links: "[S2]", Status: "pending"}},
		{"done variants and dropped are closed", "# A\n## Tasks\n- T1 [S1] x — status: done, commit abc\n- T2 [S2] y — status: Done (variant B, see L9)\n- T3 [S3] z — status: DROPPED\n", false, openFeature{}},
		{"letter suffix id and multiple links", "# B\n## Tasks\n- T3a [S2, S4, organic] x — route: lsh-work — status: partial, see L13 — commit: pending\n", true,
			openFeature{Path: "lsh/tasks/f.md", Name: "B", TaskID: "T3a", Links: "[S2, S4, organic]", Status: "partial, see L13"}},
		{"missing Tasks heading", "# C\n\n- T1 [S1] x — status: pending\n", false, openFeature{}},
		{"lines without status are ignored", "# D\n## Tasks\n- T1 [S1] x — route: lsh-work\n", false, openFeature{}},
		{"tasks after the next heading are ignored", "# E\n## Tasks\n- T1 [S1] x — status: done\n## Log\n- T2 [S2] y — status: pending\n", false, openFeature{}},
		{"name falls back to the filename stem", "## Tasks\n- T1 [S1] x — status: pending\n", true,
			openFeature{Path: "lsh/tasks/f.md", Name: "f", TaskID: "T1", Links: "[S1]", Status: "pending"}},
		{"task without links", "# G\n## Tasks\n- T9 x — status: todo\n", true,
			openFeature{Path: "lsh/tasks/f.md", Name: "G", TaskID: "T9", Links: "", Status: "todo"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseOpenFeature("lsh/tasks/f.md", tt.doc)
			if ok != tt.wantOpen || got != tt.want {
				t.Fatalf("got (%+v, %v), want (%+v, %v)", got, ok, tt.want, tt.wantOpen)
			}
		})
	}
}

// Break: dropping the 5-feature cap or the omitted count, unsorted output, or listing closed features fails.
func TestOpenFeaturesContext(t *testing.T) {
	t.Run("empty cwd and missing directory are silent", func(t *testing.T) {
		if got := openFeaturesContext(""); got != "" {
			t.Fatalf("empty cwd: %q", got)
		}
		if got := openFeaturesContext(t.TempDir()); got != "" {
			t.Fatalf("no lsh/tasks: %q", got)
		}
	})
	t.Run("only closed features is silent", func(t *testing.T) {
		p := t.TempDir()
		writeFeatureDoc(t, p, "a.md", "# A\n## Tasks\n- T1 [S1] x — status: done\n")
		if got := openFeaturesContext(p); got != "" {
			t.Fatalf("got %q", got)
		}
	})
	t.Run("lists open features sorted by path with the first open task", func(t *testing.T) {
		p := t.TempDir()
		writeFeatureDoc(t, p, "b.md", "# Bee\n## Tasks\n- T1 [S1, S2] x — status: pending\n")
		writeFeatureDoc(t, p, "a.md", "# Ay\n## Tasks\n- T1 [S1] x — status: done\n- T2 [S3] y — status: in progress\n")
		writeFeatureDoc(t, p, "c.md", "# Closed\n## Tasks\n- T1 [S1] x — status: done\n")
		writeFeatureDoc(t, p, "notes.txt", "# Not markdown\n## Tasks\n- T1 [S1] x — status: pending\n")
		want := featuresHeader + "\n" +
			"- `lsh/tasks/a.md` Ay — next: T2 [S3] — status: in progress\n" +
			"- `lsh/tasks/b.md` Bee — next: T1 [S1, S2] — status: pending"
		if got := openFeaturesContext(p); got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
	})
	t.Run("more than five features are capped with an omitted count", func(t *testing.T) {
		p := t.TempDir()
		for i := 1; i <= 7; i++ {
			writeFeatureDoc(t, p, fmt.Sprintf("f%d.md", i), fmt.Sprintf("# F%d\n## Tasks\n- T1 [S1] x — status: pending\n", i))
		}
		got := openFeaturesContext(p)
		if strings.Count(got, "- `lsh/tasks/") != 5 || strings.Contains(got, "f6.md") || !strings.HasSuffix(got, "(2 more open features omitted)") {
			t.Fatalf("got:\n%s", got)
		}
	})
	t.Run("long lines are truncated and oversized files skipped", func(t *testing.T) {
		p := t.TempDir()
		writeFeatureDoc(t, p, "a.md", "# "+strings.Repeat("N", 500)+"\n## Tasks\n- T1 [S1] x — status: pending\n")
		writeFeatureDoc(t, p, "b.md", "# Big\n## Tasks\n- T1 [S1] x — status: pending\n"+strings.Repeat("x", 300<<10))
		got := openFeaturesContext(p)
		if strings.Contains(got, "b.md") {
			t.Fatalf("oversized file listed: %q", got)
		}
		for _, line := range strings.Split(got, "\n")[1:] {
			if n := len([]rune(line)); n > 240 {
				t.Fatalf("line of %d runes not truncated", n)
			}
		}
	})
}

// Break: appending the features block before the registry, changing the registry text, or emitting a separate JSON object fails.
func TestSessionStartAppendsOpenFeaturesAfterRegistry(t *testing.T) {
	sessionHookEnv(t)
	project := t.TempDir()
	_ = os.MkdirAll(filepath.Join(project, ".git"), 0o755)
	skill := filepath.Join(project, ".claude", "skills", "demo")
	_ = os.MkdirAll(skill, 0o755)
	_ = os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nname: demo\ndescription: \"Trigger: demo things\"\n---\nbody\n"), 0o644)
	writeFeatureDoc(t, project, "alpha.md", "# Alpha\n## Tasks\n- T1 [S1] x — status: done\n- T2 [S2, S3] y — status: pending\n")

	run := func() string {
		in, _ := json.Marshal(map[string]string{"session_id": "s1", "cwd": project})
		var out bytes.Buffer
		if err := runSession([]string{"start"}, bytes.NewReader(in), &out, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		var got struct {
			H struct {
				Event string `json:"hookEventName"`
				Ctx   string `json:"additionalContext"`
			} `json:"hookSpecificOutput"`
		}
		if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.H.Event != "SessionStart" {
			t.Fatalf("output %q: %v", out.String(), err)
		}
		return got.H.Ctx
	}
	ctx := run()
	feat := featuresHeader + "\n- `lsh/tasks/alpha.md` Alpha — next: T2 [S2, S3] — status: pending"
	if !strings.HasSuffix(ctx, "\n"+feat) || !strings.HasPrefix(ctx, "Pass the exact SKILL.md paths to subagents") ||
		!strings.Contains(ctx, "/.claude/skills/<name>/SKILL.md") {
		t.Fatalf("context = %q", ctx)
	}
	if strings.Count(ctx, featuresHeader) != 1 {
		t.Fatalf("header repeated: %q", ctx)
	}
	if _, err := os.Stat(filepath.Join(project, "lsh", "tasks", "alpha.md")); err != nil {
		t.Fatal(err)
	}
}

// Break: requiring a registry for the features block, or emitting for a project without open features.
func TestSessionStartFeaturesWithoutRegistry(t *testing.T) {
	sessionHookEnv(t)
	project := t.TempDir()
	writeFeatureDoc(t, project, "alpha.md", "# Alpha\n## Tasks\n- T1 [S1] y — status: pending\n")
	in, _ := json.Marshal(map[string]string{"session_id": "s1", "cwd": project})
	var out bytes.Buffer
	if err := runSession([]string{"start"}, bytes.NewReader(in), &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "lsh/tasks/alpha.md") || strings.Contains(out.String(), "skill registry") {
		t.Fatalf("output %q", out.String())
	}
}
