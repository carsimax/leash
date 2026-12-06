package guard

import (
	"strings"
	"testing"
)

func writeInput(path, content string) Input {
	return Input{ToolName: "Write", ToolInput: map[string]any{"file_path": path, "content": content}, Cwd: "/home/u/test/app"}
}

func TestDeliveredTestPathRule(t *testing.T) {
	bad := `execSync("git show 3f9c2e1:src/ledger.ts")`
	for _, p := range []string{"tests/ledger.test.ts", "src/__tests__/a.ts", "test/cli.spec.js", "pkg/store_test.go", "tests/test_cli.py", "/abs/repo/test/x.mjs"} {
		if got := checkDeliveredTest(writeInput(p, bad)); got.Action != Deny {
			t.Errorf("%s should be a test path: %+v", p, got)
		}
	}
	for _, p := range []string{"src/ledger.ts", "README.md", "src/testing-utils.ts", "docs/tests.md", "scripts/diff-check.sh", "internal/guard/guard.go"} {
		if got := checkDeliveredTest(writeInput(p, bad)); got.Action != Allow {
			t.Errorf("%s should not be a test path: %+v", p, got)
		}
	}
}

func TestDeliveredTestHistoryViolation(t *testing.T) {
	for _, c := range []string{
		`const old = execSync("git show 3f9c2e1:src/ledger.ts").toString();`,
		`execFileSync('git', ['show', 'a1b2c3d4e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0:src/cli.ts']);`,
		"git checkout 9e8d7c6 -- src/cli.ts",
		"git diff 4c5d6e7f HEAD -- src",
		`git archive 77aa12b | tar -x -C "$scratch"`,
	} {
		got := checkDeliveredTest(writeInput("pkg/a_test.go", c))
		if got.Action != Deny || !strings.Contains(got.Reason, "git history") {
			t.Errorf("%q: %+v", c, got)
		}
	}
}

func TestDeliveredTestTmpdirViolation(t *testing.T) {
	for _, c := range []string{
		"TMPDIR=$PWD/.test-tmp node --test",
		`const env = { ...process.env, TMPDIR: join(process.cwd(), ".tmp") };`,
		"process.env.TMPDIR = path.join(__dirname, 'tmp');",
		`export TMPDIR="$(pwd)/tmp"`,
		`os.environ["TMPDIR"] = os.getcwd()`,
		"TMPDIR=./.tmp node --test",
		"TMPDIR=.tmp node --test",
		"export TMPDIR=tmp/x",
		`const env = { ...process.env, TMPDIR: "./.tmp" };`,
		"process.env.TMPDIR = '.tmp';",
		`process.env.TMPDIR = "tmp/x";`,
		`os.environ["TMPDIR"] = "../scratch"`,
	} {
		got := checkDeliveredTest(writeInput("tests/a.test.ts", c))
		if got.Action != Deny || !strings.Contains(got.Reason, "TMPDIR") {
			t.Errorf("%q: %+v", c, got)
		}
	}
}

func TestDeliveredTestAllowed(t *testing.T) {
	for _, c := range []string{
		`TMPDIR="$TMPDIR/ledger" node --test`,
		"TMPDIR=${TMPDIR:-/tmp}/ledger node --test",
		"export TMPDIR=/var/tmp/ledger",
		`const env = { TMPDIR: "/tmp/ledger" };`,
		"const env = { TMPDIR: os.tmpdir() };",
		"const env = { TMPDIR: path.join(tmpdir(), 'ledger') };",
		"TMPDIR=~/scratch node --test",
		`process.env.TMPDIR = "C:\\Temp";`,
		"const env = { TMPDIR: `${tmpdir()}/ledger` };",
		`const task = runner.run(request({ env: { TMPDIR: "reltmp" } }));`,
		`const dir = mkdtempSync(join(tmpdir(), "ledger-"));`,
		`execFileSync("git", ["init", "-q"], { cwd: dir }); execFileSync("git", ["stash"], { cwd: dir });`,
		"git show HEAD:src/a.ts",
		"const env = { TMPDIR: scratch, PATH: [dirname(process.execPath)].join(':') };",
		"git log -1 --format='%h' 53d62fbf3",
		`assert.equal(hash("deadbeef"), "cafebabe");`,
		"assert.equal(env.TMPDIR === process.cwd(), false);",
		"assert.ok(true);",
	} {
		if got := checkDeliveredTest(writeInput("tests/a.test.ts", c)); got.Action != Allow {
			t.Errorf("%q: %+v", c, got)
		}
	}
}

func TestDeliveredTestToolMapping(t *testing.T) {
	bad := `execSync("git show 3f9c2e1:src/ledger.ts")`
	edit := Input{ToolName: "Edit", ToolInput: map[string]any{"file_path": "tests/ledger.test.ts", "old_string": "a", "new_string": bad}}
	multi := Input{ToolName: "MultiEdit", ToolInput: map[string]any{"file_path": "tests/ledger.test.ts", "edits": []any{
		map[string]any{"old_string": "a", "new_string": "ok"},
		map[string]any{"old_string": "b", "new_string": bad},
	}}}
	for _, in := range []Input{edit, multi, writeInput("tests/ledger.test.ts", bad)} {
		got := Evaluate(in)
		if got.Action != Deny || !strings.HasPrefix(got.Reason, "lsh safety policy blocked") ||
			!strings.HasSuffix(got.Reason, "Run differential checks against a scratch copy of the base and do not commit them as tests.") ||
			strings.Contains(got.Reason, "Ask the user") ||
			!strings.Contains(got.Reason, "tests/ledger.test.ts") || !strings.Contains(got.Reason, "mktemp") {
			t.Errorf("%s: %+v", in.ToolName, got)
		}
	}
	for _, in := range []Input{
		{ToolName: "Read", ToolInput: map[string]any{"file_path": "tests/ledger.test.ts"}},
		{ToolName: "Edit", ToolInput: map[string]any{"file_path": "tests/ledger.test.ts"}},
		{ToolName: "Bash", ToolInput: map[string]any{"command": bad}},
	} {
		if got := checkDeliveredTest(in); got.Action != Allow {
			t.Errorf("%s: %+v", in.ToolName, got)
		}
	}
}

func TestDeliveredTestAbsolutePathsJudgedAgainstCwd(t *testing.T) {
	bad := `execSync("git show 3f9c2e1:src/ledger.ts")`
	if got := checkDeliveredTest(writeInput("/home/u/test/app/src/release.ts", bad)); got.Action != Allow {
		t.Errorf("project under test/ is not a test: %+v", got)
	}
	if got := checkDeliveredTest(writeInput("/home/u/test/app/tests/a.test.ts", bad)); got.Action != Deny {
		t.Errorf("tests dir inside cwd: %+v", got)
	}
	if got := checkDeliveredTest(writeInput("/elsewhere/tests/a.ts", bad)); got.Action != Deny {
		t.Errorf("outside cwd judged whole: %+v", got)
	}
}
