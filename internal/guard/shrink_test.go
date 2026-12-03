package guard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// shrinkDoc is a 12-line feature document with all three tracked headings.
var shrinkDoc = strings.Join([]string{
	"# feat", "", "## Specs", "- S1 a", "- S2 b", "", "## Tasks", "- T1 x", "- T2 y", "", "## Log", "- L1 z",
}, "\n") + "\n"

// shrinkFixture writes content at rel under a fresh cwd and returns the cwd.
func shrinkFixture(t *testing.T, rel, content string) string {
	t.Helper()
	cwd := t.TempDir()
	full := filepath.Join(cwd, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return cwd
}

func shrinkInput(tool, cwd, path string, ti map[string]any) Input {
	ti["file_path"] = path
	return Input{ToolName: tool, ToolInput: ti, Cwd: cwd}
}

func TestShrinkGuardAsks(t *testing.T) {
	keepHeadings := "## Specs\n## Tasks\n## Log\n"
	cases := []struct {
		name      string
		tool      string
		doc       string
		ti        map[string]any
		wantParts []string
	}{
		// Break: dropping the line-ratio branch (a).
		{"write keeps under half of 12 lines", "Write", shrinkDoc, map[string]any{"content": keepHeadings},
			[]string{"12 lines", "3 lines"}},
		// Break: dropping the heading-loss branch (b); line count is unchanged.
		{"write loses heading without shrinking", "Write", shrinkDoc,
			map[string]any{"content": strings.Replace(shrinkDoc, "## Log", "## Notes", 1)},
			[]string{"## Log", "12 lines"}},
		// Break: Edit not applying old_string/new_string to the file text.
		{"edit removes the log section", "Edit", shrinkDoc,
			map[string]any{"old_string": "## Log\n- L1 z\n", "new_string": ""},
			[]string{"## Log", "10 lines"}},
		// Break: MultiEdit ignored or edits not applied in sequence.
		{"multiedit removes tasks then specs", "MultiEdit", shrinkDoc,
			map[string]any{"edits": []any{
				map[string]any{"old_string": "## Tasks\n", "new_string": ""},
				map[string]any{"old_string": "## Specs\n", "new_string": ""},
			}},
			[]string{"## Tasks", "## Specs"}},
		// Break: replace_all ignored (only the first occurrence replaced).
		{"edit replace_all removes every repeated heading line", "Edit", "## Specs\n## Tasks\n## Log\na\na\na\na\na\na\na\n",
			map[string]any{"old_string": "a\n", "new_string": "", "replace_all": true},
			[]string{"10 lines", "3 lines"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cwd := shrinkFixture(t, "lsh/tasks/feat.md", tc.doc)
			d := Evaluate(shrinkInput(tc.tool, cwd, "lsh/tasks/feat.md", tc.ti))
			if d.Action != Ask {
				t.Fatalf("got %+v, want Ask", d)
			}
			for _, part := range append(tc.wantParts, "feat.md", "Approve it if the rewrite is intended", "edit only the affected lines") {
				if !strings.Contains(d.Reason, part) {
					t.Errorf("reason %q lacks %q", d.Reason, part)
				}
			}
		})
	}
}

func TestShrinkGuardAllows(t *testing.T) {
	small := "# s\n## Specs\n## Tasks\n## Log\n- a\n- b\n- c\n- d\n" // 8 lines
	cases := []struct {
		name string
		rel  string // file written by the fixture
		doc  string
		tool string
		ti   map[string]any
	}{
		// Break: the 10-line minimum dropped.
		{"small file under half with headings kept", "lsh/tasks/s.md", small, "Write",
			map[string]any{"content": "## Specs\n## Tasks\n## Log\n"}},
		// Break: boundary flipped (<= instead of <): exactly 50% must pass.
		{"exactly half the lines with headings kept", "lsh/tasks/s.md", shrinkDoc, "Write",
			map[string]any{"content": "## Specs\n## Tasks\n## Log\n1\n2\n3\n"}},
		// Break: directory test widened to any .md.
		{"docs dir is out of scope", "docs/x.md", shrinkDoc, "Write", map[string]any{"content": "x\n"}},
		{"nested tasks dir is out of scope", "lsh/tasks/sub/x.md", shrinkDoc, "Write", map[string]any{"content": "x\n"}},
		// Break: the .md suffix test dropped.
		{"non-markdown file", "lsh/tasks/x.txt", shrinkDoc, "Write", map[string]any{"content": "x\n"}},
		// Break: old_string miss treated as a shrink.
		{"edit old_string not found", "lsh/tasks/feat.md", shrinkDoc, "Edit",
			map[string]any{"old_string": "absent text", "new_string": ""}},
		// Break: a harmless edit flagged.
		{"edit keeping structure", "lsh/tasks/feat.md", shrinkDoc, "Edit",
			map[string]any{"old_string": "- S1 a", "new_string": "- S1 changed"}},
		// Break: MultiEdit miss in a later edit treated as a shrink.
		{"multiedit with a missing old_string", "lsh/tasks/feat.md", shrinkDoc, "MultiEdit",
			map[string]any{"edits": []any{
				map[string]any{"old_string": "## Log\n- L1 z\n", "new_string": ""},
				map[string]any{"old_string": "absent text", "new_string": ""},
			}}},
		// Break: unparsable edits input crashing or flagged.
		{"multiedit with malformed edits", "lsh/tasks/feat.md", shrinkDoc, "MultiEdit",
			map[string]any{"edits": "not-an-array"}},
		{"write without content", "lsh/tasks/feat.md", shrinkDoc, "Write", map[string]any{}},
		// Break: other tools evaluated.
		{"read tool", "lsh/tasks/feat.md", shrinkDoc, "Read", map[string]any{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cwd := shrinkFixture(t, tc.rel, tc.doc)
			if d := Evaluate(shrinkInput(tc.tool, cwd, tc.rel, tc.ti)); d != (Decision{}) {
				t.Fatalf("got %+v, want no opinion", d)
			}
		})
	}
}

// Break: a missing file or a new file being checked instead of failing open.
func TestShrinkGuardNewOrUnreadableFileIsSilent(t *testing.T) {
	cwd := t.TempDir()
	in := shrinkInput("Write", cwd, "lsh/tasks/new.md", map[string]any{"content": "x\n"})
	if d := Evaluate(in); d != (Decision{}) {
		t.Fatalf("new file: got %+v", d)
	}
	if err := os.MkdirAll(filepath.Join(cwd, "lsh/tasks/dir.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	in = shrinkInput("Write", cwd, "lsh/tasks/dir.md", map[string]any{"content": "x\n"})
	if d := Evaluate(in); d != (Decision{}) {
		t.Fatalf("unreadable file: got %+v", d)
	}
}

// Break: odd/tasks dropped from the scope, or an absolute path not resolved.
func TestShrinkGuardCoversOddTasksAndAbsolutePaths(t *testing.T) {
	cwd := shrinkFixture(t, "odd/tasks/feat.md", shrinkDoc)
	abs := filepath.Join(cwd, "odd/tasks/feat.md")
	d := Evaluate(shrinkInput("Write", cwd, abs, map[string]any{"content": "x\n"}))
	if d.Action != Ask {
		t.Fatalf("got %+v, want Ask", d)
	}
}

// Break: Ask upgraded to Deny, or the shrink Ask hiding a later Deny.
func TestShrinkGuardNeverDenies(t *testing.T) {
	cwd := shrinkFixture(t, "lsh/tasks/feat.md", shrinkDoc)
	in := shrinkInput("Write", cwd, "lsh/tasks/feat.md", map[string]any{"content": ""})
	if d := Evaluate(in); d.Action != Ask {
		t.Fatalf("got %+v, want Ask (empty rewrite)", d)
	}
}
