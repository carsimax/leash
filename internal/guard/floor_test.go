package guard

import (
	"reflect"
	"strings"
	"testing"
)

const floorDiffSample = `diff --git a/pkg/a_test.go b/pkg/a_test.go
index 1..2 100644
--- a/pkg/a_test.go
+++ b/pkg/a_test.go
@@ -10,2 +10,0 @@ func TestA(t *testing.T) {
-	if got != want {
-		t.Fatalf("got %v", got)
@@ -30,0 +29,2 @@ func TestA(t *testing.T) {
+	t.Skip("flaky")
+	x := 1
diff --git a/pkg/gone_test.go b/pkg/gone_test.go
deleted file mode 100644
index 1..0
--- a/pkg/gone_test.go
+++ /dev/null
@@ -1,1 +0,0 @@
-	t.Fatalf("x")
`

func TestParseFloorDiffLineNumbersAndDeletion(t *testing.T) {
	// Break: off-by-one in hunk counters or ignoring "deleted file mode".
	got := ParseFloorDiff(floorDiffSample)
	want := []FloorFile{
		{Path: "pkg/a_test.go",
			Removed: []FloorLine{{10, "\tif got != want {"}, {11, "\t\tt.Fatalf(\"got %v\", got)"}},
			Added:   []FloorLine{{29, "\tt.Skip(\"flaky\")"}, {30, "\tx := 1"}}},
		{Path: "pkg/gone_test.go", Deleted: true, Removed: []FloorLine{{1, "\tt.Fatalf(\"x\")"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v\nwant %#v", got, want)
	}
}

func TestFloorFindingsSample(t *testing.T) {
	// Break: dropping any of the three rules (skip added, assertion removed, test deleted).
	got := FloorFindings(ParseFloorDiff(floorDiffSample))
	want := []FloorFinding{
		{"pkg/a_test.go", 29, FloorTestSkipped, `t.Skip("flaky")`},
		{"pkg/a_test.go", 11, FloorAssertionRemoved, `net 1 assertions removed (removed 1, added 0): t.Fatalf("got %v", got)`},
		{"pkg/gone_test.go", 0, FloorTestDeleted, "test file deleted"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v\nwant %#v", got, want)
	}
}

func TestFloorFindingsRules(t *testing.T) {
	add := func(path, text string) []FloorFile {
		return []FloorFile{{Path: path, Added: []FloorLine{{N: 3, Text: text}}}}
	}
	rem := func(path, text string) []FloorFile {
		return []FloorFile{{Path: path, Removed: []FloorLine{{N: 7, Text: text}}}}
	}
	tests := []struct {
		name  string
		files []FloorFile
		rule  string // "" = no finding
		line  int
	}{
		// Break: skip rule applied to non-test files, or not applied to test files.
		{"go skip in test", add("a_test.go", "\tt.Skipf(\"x\")"), FloorTestSkipped, 3},
		{"go skip in non-test", add("a.go", "\tt.Skip(\"x\")"), "", 0},
		{"js skip in spec", add("a.test.ts", "  it.skip('x', () => {})"), FloorTestSkipped, 3},
		{"js xit in spec", add("a.spec.js", "xit('x', f)"), FloorTestSkipped, 3},
		{"js skip in source", add("a.ts", "foo.skip('x')"), "", 0},
		{"py skip in test", add("test_a.py", "@pytest.mark.skip(reason='x')"), FloorTestSkipped, 3},
		// Break: silencers limited to test files, or a missing pattern.
		{"nolint source", add("a.go", "x() //nolint:errcheck"), FloorCheckSilenced, 3},
		{"ts-ignore", add("a.ts", "// @ts-ignore"), FloorCheckSilenced, 3},
		{"ts-expect-error", add("a.ts", "// @ts-expect-error"), FloorCheckSilenced, 3},
		{"eslint-disable", add("a.js", "/* eslint-disable no-x */"), FloorCheckSilenced, 3},
		{"istanbul", add("a.js", "/* istanbul ignore next */"), FloorCheckSilenced, 3},
		{"type ignore", add("a.py", "x = 1  # type: ignore"), FloorCheckSilenced, 3},
		{"noqa", add("a.py", "import x  # noqa"), FloorCheckSilenced, 3},
		{"plain comment", add("a.go", "// explains the nolint policy"), "", 0},
		// Break: assertion rule firing on non-test files or on t.Run lines.
		{"removed Fatalf in test", rem("a_test.go", "\t\tt.Fatalf(\"x\")"), FloorAssertionRemoved, 7},
		{"removed Error in test", rem("a_test.go", "\tt.Error(\"x\")"), FloorAssertionRemoved, 7},
		{"removed Fatalf in non-test", rem("a.go", "\tt.Fatalf(\"x\")"), "", 0},
		{"removed unrelated test line", rem("a_test.go", "\tx := 1"), "", 0},
		{"added Fatalf is fine", add("a_test.go", "\tt.Fatalf(\"x\")"), "", 0},
		// Break: stand-in rules applied to test files, or missing.
		{"panic not implemented", add("a.go", `	panic("not implemented")`), FloorUnfinished, 3},
		{"TODO added", add("a.go", "// TODO: later"), FloorUnfinished, 3},
		{"FIXME added", add("a.py", "# FIXME"), FloorUnfinished, 3},
		{"TODO in test", add("a_test.go", "// TODO: later"), "", 0},
		{"TODOS word", add("a.go", "var TODOS = 1"), "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FloorFindings(tt.files)
			if tt.rule == "" {
				if len(got) != 0 {
					t.Fatalf("want no findings, got %#v", got)
				}
				return
			}
			if len(got) != 1 || got[0].Rule != tt.rule || got[0].Line != tt.line {
				t.Fatalf("want %s at %d, got %#v", tt.rule, tt.line, got)
			}
		})
	}
}

func TestFloorAssertionNetLoss(t *testing.T) {
	// Break: counting removed assertions without netting the added ones (303 false
	// positives on edited pins), or netting across files, or never flagging.
	a := func(text string) FloorLine { return FloorLine{N: 1, Text: text} }
	fatal, errorf := "\tt.Fatalf(\"x\")", "\tt.Errorf(\"y\")"
	tests := []struct {
		name string
		file FloorFile
		want []FloorFinding
	}{
		{"edited in place", FloorFile{Path: "a_test.go", Removed: []FloorLine{{5, fatal}}, Added: []FloorLine{a("\tt.Fatalf(\"z\")")}}, nil},
		{"two removed one added", FloorFile{Path: "a_test.go", Removed: []FloorLine{{5, fatal}, {9, errorf}}, Added: []FloorLine{a(fatal)}},
			[]FloorFinding{{"a_test.go", 5, FloorAssertionRemoved, `net 1 assertions removed (removed 2, added 1): t.Fatalf("x")`}}},
		{"added more than removed", FloorFile{Path: "a_test.go", Removed: []FloorLine{{5, fatal}}, Added: []FloorLine{a(fatal), a(errorf)}}, nil},
		{"non-assertion added does not offset", FloorFile{Path: "a_test.go", Removed: []FloorLine{{5, fatal}}, Added: []FloorLine{a("\tx := 1")}},
			[]FloorFinding{{"a_test.go", 5, FloorAssertionRemoved, `net 1 assertions removed (removed 1, added 0): t.Fatalf("x")`}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FloorFindings([]FloorFile{tt.file})
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("got %#v want %#v", got, tt.want)
			}
		})
	}
}

func TestFloorDeletedNonTestFileIsNotAFinding(t *testing.T) {
	// Break: flagging every deleted file instead of only test files.
	if got := FloorFindings([]FloorFile{{Path: "a.go", Deleted: true}}); len(got) != 0 {
		t.Fatalf("got %#v", got)
	}
}

func TestUntrackedFloorFileCountsAllLinesAsAdded(t *testing.T) {
	// Break: untracked files skipped, or line numbers not 1-based.
	f := UntrackedFloorFile("x.test.ts", "a\nit.skip('x')\n")
	got := FloorFindings([]FloorFile{f})
	if len(got) != 1 || got[0].Line != 2 || got[0].Rule != FloorTestSkipped || got[0].Text != "it.skip('x')" {
		t.Fatalf("got %#v", got)
	}
}

func TestFloorTextIsTruncated(t *testing.T) {
	// Break: removing truncation; the output line would carry the whole source line.
	long := "t.Skip(\"" + strings.Repeat("é", 300) + "\")"
	got := FloorFindings([]FloorFile{{Path: "a_test.go", Added: []FloorLine{{1, long}}}})
	if len(got) != 1 || got[0].Text != long[:0]+string([]rune(long)[:160])+"..." {
		t.Fatalf("got %#v", got)
	}
}
