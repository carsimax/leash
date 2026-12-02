package guard

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Markers are assembled at runtime so no line of this file starts with one.
var (
	cmOpen     = strings.Repeat("<", 7)
	cmMid      = strings.Repeat("=", 7)
	cmClose    = strings.Repeat(">", 7)
	cmConflict = strings.Join([]string{"base", cmOpen + " ours", "left", cmMid, "right", cmClose + " theirs", ""}, "\n")
)

type cmRepo struct {
	t    *testing.T
	root string
}

func cmEnv(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

func (r cmRepo) git(args ...string) string {
	r.t.Helper()
	full := append([]string{"-c", "user.name=Fixture", "-c", "user.email=fixture@example.com", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.Command("git", full...)
	cmd.Dir = r.root
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (r cmRepo) write(path, content string) {
	r.t.Helper()
	full := filepath.Join(r.root, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func cmNewRepo(t *testing.T, scratch, name string) cmRepo {
	t.Helper()
	root := filepath.Join(scratch, name)
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	r := cmRepo{t: t, root: root}
	r.git("init", "-q", "-b", "main")
	r.write("app.txt", "base\n")
	r.git("add", ".")
	r.git("commit", "-qm", "base")
	return r
}

func cmFixture(t *testing.T) (string, cmRepo) {
	t.Helper()
	cmEnv(t)
	scratch := t.TempDir()
	return scratch, cmNewRepo(t, scratch, "repo")
}

func cmRun(cwd, command string) Decision {
	return Evaluate(Input{ToolName: "Bash", ToolInput: map[string]any{"command": command}, Cwd: cwd})
}

func cmWantDeny(t *testing.T, cwd, command, at string) {
	t.Helper()
	d := cmRun(cwd, command)
	if d.Action != Deny {
		t.Fatalf("%q: want Deny, got %+v", command, d)
	}
	if at != "" && !strings.Contains(d.Reason, " at "+at+". ") {
		t.Fatalf("%q: reason lacks %q: %s", command, at, d.Reason)
	}
}

func cmWantNone(t *testing.T, cwd, command string) {
	t.Helper()
	if d := cmRun(cwd, command); d.Action != Allow {
		t.Fatalf("%q: want no opinion, got %+v", command, d)
	}
}

func TestConflictMarkerStagedDenies(t *testing.T) {
	_, r := cmFixture(t)
	r.write("conflict.txt", cmConflict)
	r.git("add", "conflict.txt")
	d := cmRun(r.root, "git commit -m resolve")
	if d.Action != Deny {
		t.Fatalf("want Deny, got %+v", d)
	}
	if !strings.HasPrefix(d.Reason, "lsh safety policy blocked") || !strings.HasSuffix(d.Reason, "Ask the user for an explicit safer plan.") {
		t.Fatalf("reason framing: %s", d.Reason)
	}
	want := "Conflict markers: this commit would add unresolved conflict markers (<<<<<<< ... >>>>>>>) at conflict.txt:2. This command was not run. Resolve the markers and stage the result, then retry. A file that holds markers on purpose is exempted by a `conflict-marker-size` attribute in `.gitattributes`."
	if !strings.Contains(d.Reason, want) {
		t.Fatalf("reason lacks gentle-shell text: %s", d.Reason)
	}
	cmWantDeny(t, r.root, "git commit -F - <<'EOF'\nresolve\nEOF", "conflict.txt:2")
	cmWantDeny(t, r.root, "git merge --continue", "conflict.txt:2")
	// Only Bash is checked.
	if d := Evaluate(Input{ToolName: "Read", ToolInput: map[string]any{"command": "git commit -m x"}, Cwd: r.root}); d.Action != Allow {
		t.Fatalf("non-Bash: %+v", d)
	}
}

func TestConflictMarkerCleanCommitNoOpinion(t *testing.T) {
	_, r := cmFixture(t)
	r.write("app.txt", "changed\n")
	r.git("add", ".")
	cmWantNone(t, r.root, "git commit -m clean")
	cmWantNone(t, r.root, "git status && echo 'git commit'")
}

func TestConflictMarkerWorktreeOnly(t *testing.T) {
	_, r := cmFixture(t)
	r.write("app.txt", cmConflict)
	cmWantNone(t, r.root, "git commit -m nothing-staged")
	for _, c := range []string{"git commit -am resolve", "git commit -a -m resolve", "git commit --all -m resolve"} {
		cmWantDeny(t, r.root, c, "app.txt:2")
	}
	r.git("add", "app.txt")
	cmWantDeny(t, r.root, "git commit -m staged", "")
}

func TestConflictMarkerNotConflicts(t *testing.T) {
	_, r := cmFixture(t)
	r.write("README.md", "Title\n"+cmMid+"\n\nBody\n")
	r.write("blob.bin", "\x00\x01\x02\x00\n"+cmConflict)
	r.write("half.txt", cmMid+"\n"+cmClose+" theirs\n")
	r.git("add", ".")
	cmWantNone(t, r.root, "git commit -m docs")
}

func TestConflictMarkerRemovedLinesOnly(t *testing.T) {
	_, r := cmFixture(t)
	r.write("fixture.txt", cmConflict)
	r.git("add", "fixture.txt")
	r.git("commit", "-qm", "pre-existing")
	r.write("fixture.txt", "base\n") // removes the markers
	r.git("add", "fixture.txt")
	cmWantNone(t, r.root, "git commit -m 'remove markers'")
	r.write("fixture.txt", "base\n"+cmOpen+" ours\nleft\n"+cmMid+"\nright\n"+cmClose+" theirs\ntail\n")
	r.git("add", "fixture.txt")
	r.git("commit", "-qm", "re-add")
	r.write("fixture.txt", "base\n"+cmOpen+" ours\nleft\n"+cmMid+"\nright\n"+cmClose+" theirs\ntail\nmore\n")
	r.git("add", "fixture.txt")
	cmWantNone(t, r.root, "git commit -m 'edit around existing markers'")
}

func TestConflictMarkerSizeAttribute(t *testing.T) {
	_, r := cmFixture(t)
	r.write("docs-conflict.md", "# Example\n\n"+cmConflict)
	r.git("add", ".")
	cmWantDeny(t, r.root, "git commit -m x", "docs-conflict.md:4")
	r.write(".gitattributes", "docs-conflict.md conflict-marker-size=32\n")
	r.git("add", ".")
	cmWantNone(t, r.root, "git commit -m x")
}

func TestConflictMarkerNotARepoAndDirectories(t *testing.T) {
	scratch, dirty := cmFixture(t)
	plain := filepath.Join(scratch, "plain")
	if err := os.Mkdir(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	cmWantNone(t, plain, "git commit -m x")
	cmWantNone(t, "", "git commit -m x")
	clean := cmNewRepo(t, scratch, "clean")
	dirty.write("conflict.txt", cmConflict)
	dirty.git("add", ".")
	for _, c := range []string{
		"git -C " + dirty.root + " commit -m x",
		"cd " + dirty.root + " && git commit -m x",
		"cd " + dirty.root + " && git add . && git commit -m x",
		"builtin cd " + dirty.root + " && git commit -m x",
	} {
		cmWantDeny(t, plain, c, "conflict.txt:2")
	}
	for _, c := range []string{
		"git -C " + clean.root + " commit -m x",
		"cd " + clean.root + " && git commit -m x",
		"builtin cd " + clean.root + " && git commit -m x",
		"command cd " + clean.root + " && git commit -m x",
		"command -p cd " + clean.root + " && git commit -m x",
	} {
		cmWantNone(t, dirty.root, c)
	}
}

func TestConflictMarkerOddPaths(t *testing.T) {
	_, r := cmFixture(t)
	r.write("tests/a b.fixture", cmConflict)
	r.git("add", ".")
	cmWantDeny(t, r.root, "git commit -m x", "tests/a b.fixture:2")
	r.write(".gitattributes", "*.fixture conflict-marker-size=32\n")
	r.git("add", ".")
	cmWantNone(t, r.root, "git commit -m x")
	for _, name := range []string{"tests/café.txt", "tests/say \"hi\".txt"} {
		r.write(name, cmConflict)
		r.git("add", "--", name)
		cmWantDeny(t, r.root, "git commit -m x", name+":2")
		r.git("rm", "-q", "--cached", "--", name)
	}
}

func TestConflictMarkerAddBeforeCommit(t *testing.T) {
	_, r := cmFixture(t)
	r.write("app.txt", cmConflict)
	for _, c := range []string{
		"git add app.txt && git commit -m y", "git add -A && git commit -m fix", "git add .; git commit -m y",
		"git add --all\ngit commit -m y", "git stage app.txt && git commit -m y",
		"git -C " + r.root + " add -u && git -C " + r.root + " commit -m y",
		"cd " + r.root + " && git add app.txt && git commit -m y",
	} {
		cmWantDeny(t, r.root, c, "app.txt:2")
	}
	r.write("clean.txt", "fine\n")
	cmWantNone(t, r.root, "git add clean.txt && git commit -m y")
	cmWantNone(t, r.root, "git add -p && git commit -m y")
}

func TestConflictMarkerUntracked(t *testing.T) {
	_, r := cmFixture(t)
	r.write("new.txt", cmConflict)
	cmWantDeny(t, r.root, "git add new.txt && git commit -m y", "new.txt:2")
	cmWantDeny(t, r.root, "git add -A && git commit -m y", "new.txt:2")
	cmWantNone(t, r.root, "git add -u && git commit -m y")
	r.write(".gitignore", "new.txt\n")
	r.git("add", ".gitignore")
	r.git("commit", "-qm", "ignore")
	cmWantNone(t, r.root, "git add -A && git commit -m y")
	r.write("app.txt", cmConflict)
	r.git("add", "app.txt")
	r.write("app.txt", "base\nfixed\n")
	cmWantNone(t, r.root, "git add app.txt && git commit -m y")
}

func TestConflictMarkerMergeCountsBothParents(t *testing.T) {
	_, r := cmFixture(t)
	r.git("switch", "-q", "-c", "other")
	r.write("example.md", "# Example\n\n"+cmConflict)
	r.write("app.txt", "theirs\n")
	r.git("add", ".")
	r.git("commit", "-qm", "intentional example")
	r.git("switch", "-q", "main")
	r.write("app.txt", "ours\n")
	r.git("commit", "-qam", "ours")
	exec.Command("git", "-C", r.root, "merge", "-q", "other").Run() // conflicts on app.txt
	r.write("app.txt", "resolved\n")
	r.git("add", "app.txt")
	cmWantNone(t, r.root, "git commit -m merge")
	cmWantNone(t, r.root, "git merge --continue")
	r.write("app.txt", cmConflict)
	r.git("add", "app.txt")
	d := cmRun(r.root, "git commit -m merge")
	if d.Action != Deny || !strings.Contains(d.Reason, " at app.txt:2. ") || strings.Contains(d.Reason, "example.md") {
		t.Fatalf("merge: %+v", d)
	}
	cmWantDeny(t, r.root, "git merge --continue", "app.txt:2")
}

func TestConflictMarkerRebaseContinue(t *testing.T) {
	_, r := cmFixture(t)
	r.git("switch", "-q", "-c", "side")
	r.write("fx.txt", cmConflict)
	r.write("app.txt", "side\n")
	r.git("add", ".")
	r.git("commit", "-qm", "side with fixture")
	r.git("switch", "-q", "main")
	r.write("app.txt", "main\n")
	r.git("commit", "-qam", "main change")
	r.git("switch", "-q", "side")
	exec.Command("git", "-C", r.root, "rebase", "main").Run() // stops on app.txt
	r.git("rev-parse", "-q", "--verify", "REBASE_HEAD")
	r.write("app.txt", "resolved\n")
	r.git("add", "app.txt")
	cmWantNone(t, r.root, "git rebase --continue")
	r.write("app.txt", cmConflict)
	r.git("add", "app.txt")
	d := cmRun(r.root, "git rebase --continue")
	if d.Action != Deny || !strings.Contains(d.Reason, " at app.txt:2. ") || strings.Contains(d.Reason, "fx.txt") {
		t.Fatalf("rebase: %+v", d)
	}
}

func TestConflictMarkerPushNotChecked(t *testing.T) {
	scratch, r := cmFixture(t)
	remote := filepath.Join(scratch, "remote.git")
	if out, err := exec.Command("git", "init", "-q", "--bare", remote).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	r.git("remote", "add", "origin", remote)
	r.git("push", "-q", "-u", "origin", "main")
	r.write("conflict.txt", cmConflict)
	r.git("add", ".")
	r.git("commit", "-qm", "bad resolution")
	for _, c := range []string{"git push", "git push origin main", "git push origin HEAD", "git push -u origin main"} {
		cmWantNone(t, r.root, c)
	}
}

func TestConflictMarkerRedirections(t *testing.T) {
	scratch, dirty := cmFixture(t)
	plain := filepath.Join(scratch, "plain")
	if err := os.Mkdir(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	clean := cmNewRepo(t, scratch, "clean")
	dirty.write("conflict.txt", cmConflict)
	dirty.git("add", ".")
	forms := func(root string) []string {
		return []string{"cd " + root + " && git commit -m x 2>&1", "git -C " + root + " commit -am x > /dev/null 2>&1",
			"cd " + root + " && git commit -m x >&2", "cd " + root + " && git commit -m x &>" + filepath.Join(scratch, "out.log"),
			"cd " + root + " && git commit -m x 2>/dev/null </dev/null"}
	}
	for _, c := range forms(dirty.root) {
		cmWantDeny(t, plain, c, "conflict.txt:2")
	}
	for _, c := range forms(clean.root) {
		cmWantNone(t, plain, c)
	}
	cmWantNone(t, plain, "cd "+dirty.root+" && git commit -m x &")
}

func TestConflictMarkerLineContinuations(t *testing.T) {
	_, r := cmFixture(t)
	r.write("app.txt", cmConflict)
	for _, c := range []string{"git commit \\\n-a -m x", "git commit -m \"fix \\\n\" -a", "git add \\\napp.txt && git commit -m x", "git add app.txt \\\n&& git commit -m x"} {
		cmWantDeny(t, r.root, c, "app.txt:2")
	}
	cmWantNone(t, r.root, "git commit -m 'a \\\n' -m y")
}

func TestConflictMarkerQuotedWords(t *testing.T) {
	scratch, r := cmFixture(t)
	r.write("app.txt", cmConflict)
	for _, c := range []string{`git commit -m "<type>: msg" -a`, `git commit -a -m ">= 2 fixes"`, `git commit -m 'x > y' -a`, `git commit -m ">" -a`, `git commit -m \> -a`} {
		cmWantDeny(t, r.root, c, "app.txt:2")
	}
	named := cmNewRepo(t, scratch, "named")
	named.write("<name>.txt", cmConflict)
	cmWantDeny(t, named.root, `git add "<name>.txt" && git commit -m x`, "<name>.txt:2")
	target := filepath.Join(scratch, "out file.txt")
	cmWantDeny(t, r.root, `git commit -m x > "`+target+`" -a`, "app.txt:2")
	cmWantNone(t, r.root, `git commit -m x > "`+target+`"`)
}

func TestConflictMarkerHelpers(t *testing.T) {
	diff := "diff --git a/f b/f\n--- a/f\n+++ b/f\n@@ -1,0 +2,3 @@\n+" + cmOpen + " a\n+plain\n+" + cmClose + " b\r\n-" + cmOpen + " gone\n"
	got := addedMarkerLines(diff)
	want := []cmLine{{2, cmOpen + " a"}, {4, cmClose + " b"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("addedMarkerLines: %+v", got)
	}
	f := conflictMarkerFindings([]cmFile{{"f", got}, {"half", []cmLine{{1, cmOpen + " a"}}}}, nil)
	if !reflect.DeepEqual(f, []string{"f:2"}) {
		t.Fatalf("findings: %v", f)
	}
	if f := conflictMarkerFindings([]cmFile{{"f", got}}, map[string]int{"f": 32}); len(f) != 0 {
		t.Fatalf("size attribute: %v", f)
	}
	checks := conflictMarkerChecks("cd sub && git add a.txt && git commit -am x | cat; git commit --dry-run", "/r")
	if len(checks) != 0 { // a pipe ends cd scoping, so the directory is unknown for everything
		t.Fatalf("pipe scoping: %+v", checks)
	}
	checks = conflictMarkerChecks("git commit -m 'a b' -a\ngit commit -m y", "/r")
	if len(checks) != 2 || checks[0].directory != "/r" || !checks[0].sources[0].worktree || checks[1].sources[0].worktree {
		t.Fatalf("checks: %+v", checks)
	}
}

// gentle-shell runs the conflict-marker preflight for primary tool calls only.
func TestConflictMarkersSkipSubagents(t *testing.T) {
	_, r := cmFixture(t)
	r.write("conflict.txt", cmConflict)
	r.git("add", "conflict.txt")
	in := Input{ToolName: "Bash", ToolInput: map[string]any{"command": "git commit -m resolve"}, Cwd: r.root, AgentID: "agent-1"}
	if d := checkConflictMarkers(in); d.Action != Allow {
		t.Fatalf("subagent call must be skipped, got %+v", d)
	}
}
