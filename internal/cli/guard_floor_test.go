package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func floorTestGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func floorWrite(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func floorRepo(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("runs git")
	}
	dir := t.TempDir()
	floorTestGit(t, dir, "init", "-q")
	floorWrite(t, dir, "a_test.go", "package a\n\nfunc TestA(t *testing.T) {\n\tif x {\n\t\tt.Fatalf(\"bad\")\n\t}\n}\n")
	floorWrite(t, dir, "gone_test.go", "package a\n")
	floorWrite(t, dir, "a.go", "package a\n")
	floorTestGit(t, dir, "add", ".")
	floorTestGit(t, dir, "commit", "-q", "-m", "base")
	return dir
}

func runFloor(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errb bytes.Buffer
	err := runGuard(append([]string{"floor"}, args...), strings.NewReader(""), &out, &errb)
	code = 0
	if err != nil {
		var ee *ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("error without exit code: %v", err)
		}
		code = ee.Code
	}
	return out.String(), errb.String(), code
}

func TestFloorCleanExitsZero(t *testing.T) {
	// Break: reporting findings (or failing) on an unchanged tree.
	dir := floorRepo(t)
	out, errs, code := runFloor(t, "--cwd", dir)
	if code != 0 || out != "floor guard: clean\n" || errs != "" {
		t.Fatalf("code=%d out=%q err=%q", code, out, errs)
	}
}

func TestFloorFindingsExitOne(t *testing.T) {
	// Break: tracked edits, deletions or untracked files missing from the diff, or wrong exit code.
	dir := floorRepo(t)
	floorWrite(t, dir, "a_test.go", "package a\n\nfunc TestA(t *testing.T) {\n\tt.Skip(\"later\")\n}\n")
	if err := os.Remove(filepath.Join(dir, "gone_test.go")); err != nil {
		t.Fatal(err)
	}
	floorWrite(t, dir, "web/x.test.ts", "a\nit.skip('x')\n")
	out, errs, code := runFloor(t, "--cwd", dir)
	want := "a_test.go:4 test-skipped: t.Skip(\"later\")\n" +
		"a_test.go:5 assertion-removed: net 1 assertions removed (removed 1, added 0): t.Fatalf(\"bad\")\n" +
		"gone_test.go test-deleted: test file deleted\n" +
		"web/x.test.ts:2 test-skipped: it.skip('x')\n" +
		"floor guard: 4 findings\n"
	if code != 1 || out != want || errs != "" {
		t.Fatalf("code=%d\nout=%q\nwant=%q\nerr=%q", code, out, want, errs)
	}
}

func TestFloorBaseRefLimitsTheDiff(t *testing.T) {
	// Break: ignoring --base-ref (the committed skip would be hidden or always compared to HEAD).
	dir := floorRepo(t)
	floorWrite(t, dir, "a_test.go", "package a\n\nfunc TestA(t *testing.T) {\n\tt.Skip(\"later\")\n}\n")
	floorTestGit(t, dir, "commit", "-qam", "weaken")
	if out, _, code := runFloor(t, "--cwd", dir); code != 0 || out != "floor guard: clean\n" {
		t.Fatalf("HEAD base: code=%d out=%q", code, out)
	}
	out, _, code := runFloor(t, "--cwd", dir, "--base-ref", "HEAD~1")
	if code != 1 || !strings.HasPrefix(out, "a_test.go:4 test-skipped:") {
		t.Fatalf("HEAD~1 base: code=%d out=%q", code, out)
	}
}

func TestFloorJSON(t *testing.T) {
	// Break: unstable schema or status.
	dir := floorRepo(t)
	floorWrite(t, dir, "a.go", "package a\n// TODO: x\n")
	out, _, code := runFloor(t, "--cwd", dir, "--json")
	want := `{"schema":"lsh.floor-guard/v1","status":"findings","findings":[{"path":"a.go","line":2,"rule":"unfinished-stand-in","text":"// TODO: x"}]}` + "\n"
	if code != 1 || out != want {
		t.Fatalf("code=%d out=%q want=%q", code, out, want)
	}
	clean := floorRepo(t)
	out, _, code = runFloor(t, "--cwd", clean, "--json")
	if code != 0 || out != `{"schema":"lsh.floor-guard/v1","status":"clean","findings":[]}`+"\n" {
		t.Fatalf("clean: code=%d out=%q", code, out)
	}
}

func TestFloorCouldNotRunExitsTwo(t *testing.T) {
	// Break: reporting clean (0) when git or the ref fails.
	dir := floorRepo(t)
	notRepo := t.TempDir()
	for name, args := range map[string][]string{
		"bad ref":      {"--cwd", dir, "--base-ref", "nope"},
		"flag as ref":  {"--cwd", dir, "--base-ref", "--stat"},
		"not a repo":   {"--cwd", notRepo},
		"unknown flag": {"--cwd", dir, "--bogus"},
	} {
		out, errs, code := runFloor(t, args...)
		if code != 2 || out != "" || !strings.HasPrefix(errs, "lsh guard floor: ") {
			t.Errorf("%s: code=%d out=%q err=%q", name, code, out, errs)
		}
	}
	var out, errb bytes.Buffer
	err := runGuard([]string{"floor", "--cwd", dir, "--base-ref", "nope", "--json"}, strings.NewReader(""), &out, &errb)
	var ee *ExitError
	var parsed struct{ Status string }
	if !errors.As(err, &ee) || ee.Code != 2 || json.Unmarshal(out.Bytes(), &parsed) != nil || parsed.Status != "error" {
		t.Fatalf("json failure: err=%v out=%q", err, out.String())
	}
}

func TestFloorLeavesRepositoryUntouched(t *testing.T) {
	// Break: the command writing or staging anything.
	dir := floorRepo(t)
	floorWrite(t, dir, "new_test.go", "package a\n")
	before, _ := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	runFloor(t, "--cwd", dir)
	after, _ := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	if string(before) != string(after) || string(after) != "?? new_test.go\n" {
		t.Fatalf("before=%q after=%q", before, after)
	}
}

func TestGuardUsageStillRejectsUnknownSubcommand(t *testing.T) {
	// PRESERVE: the existing usage error keeps its shape and gains floor.
	_, _, err := runGuardTest(t, []string{"bogus"}, "")
	if err == nil || err.Error() != "usage: lsh guard pre-tool|post-tool|prompt|floor" {
		t.Fatalf("err=%v", err)
	}
}
