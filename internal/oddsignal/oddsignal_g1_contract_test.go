package oddsignal

// Contract tests for unit G1 (docs/specs/go/guard-oddsignal-g1.md): phase
// inference, shell segmentation and the per-session store.

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func contractG1Phase(tool string, kv ...string) string {
	in := map[string]any{}
	for i := 0; i+1 < len(kv); i += 2 {
		in[kv[i]] = kv[i+1]
	}
	return InferPhase(tool, in)
}

func TestContractG1InferPhaseTools(t *testing.T) {
	cases := []struct {
		tool string
		kv   []string
		want string
	}{
		{"Grep", nil, "exploring"}, {"Glob", nil, "exploring"}, {"LS", nil, "exploring"}, {"WebFetch", nil, "exploring"},
		{"mcp__codegraph__codegraph_query", nil, "exploring"}, {"mcp__codegraph__codegraph_node", nil, ""},
		{"TaskCreate", nil, "planning"}, {"TaskUpdate", nil, "planning"},
		{"NotebookEdit", []string{"notebook_path", "/r/lsh/tasks/x.md"}, "implementing"},
		{"NotebookEdit", []string{"file_path", "/r/odd/tasks/x.ipynb"}, "planning"},
		{"Edit", []string{"file_path", `C:\r\odd\tasks\x.md`}, "planning"},
		{"MultiEdit", []string{"file_path", "lsh/tasks/x.md"}, "planning"},
		{"Edit", []string{"file_path", "/r/xlsh/tasks/x.md"}, "implementing"},
		{"Edit", []string{"file_path", "/r/lsh/tasks"}, "implementing"},
		{"Agent", nil, ""}, {"Task", []string{"subagent_type", "Explore"}, ""},
		{"Bash", nil, ""}, {"mcp__x__mem_search", nil, ""}, {"bash", []string{"command", "ls"}, ""},
	}
	for _, c := range cases {
		if got := contractG1Phase(c.tool, c.kv...); got != c.want {
			t.Errorf("%s %v: got %q want %q", c.tool, c.kv, got, c.want)
		}
	}
}

func TestContractG1ShellCheckingPatterns(t *testing.T) {
	checking := []string{
		"pnpm test", "npm run lint", "yarn build", "bun run check", "npm typecheck", "npx vitest run", "pnpx jest",
		"bunx tsc --noEmit", "pnpm exec eslint .", "yarn exec mocha", "vitest", "pytest -q", "python -m pytest", "python3 -m pytest x",
		"go test ./...", "go build ./cmd/lsh", "go vet ./...", "cargo test", "cargo clippy", "cargo check", "cargo build",
		"make", "make lint", "scripts/test.sh -count=1", "scripts/deadcode-ratchet.sh", "gh pr checks 3",
		"gh run view 1", "gh run watch", "gh run list", "lsh review status", "cd x && go test ./...",
		"FOO=1 go test", "if go vet ./...; then echo ok; fi", "time go test", "ls; npm test", "( go test ./x )",
		"git status 2>/dev/null && go build",
	}
	for _, c := range checking {
		if got := shellPhase(c); got != "checking" {
			t.Errorf("%q: got %q", c, got)
		}
	}
	notChecking := map[string]string{
		"npm install": "", "npm run dev": "", "go run .": "", "go mod tidy": "", "cargo run": "",
		"./scripts/test.sh": "", "gh pr view 1": "exploring", "gh run rerun 1": "", "lsh sync": "",
		"python -m pip install x": "", "makefile": "", "pnpm testing": "", "goimports -w .": "",
		"echo $(go test)": "", "(go test ./x)": "",
	}
	for c, want := range notChecking {
		if got := shellPhase(c); got != want {
			t.Errorf("%q: got %q want %q", c, got, want)
		}
	}
}

func TestContractG1ExploringCommandRules(t *testing.T) {
	cases := map[string]bool{
		// read-only git and gh
		"git log --oneline": true, "git blame x": true, "git merge-base a b": true, "git ls-remote o": true, "git ls-tree HEAD": true,
		"git cat-file -p x": true, "git shortlog -s": true, "git reflog": true, "git grep x": true, "git check-ignore x": true,
		"git for-each-ref": true, "git name-rev x": true, "git count-objects": true, "git describe": true,
		"git branch": true, "git branch -a": true, "git branch -vv": true, "git branch -n5": true, "git branch --contains abc": true,
		"git branch --sort=-committerdate": true, "git tag -l": true, "git tag --list 'v*'": true, "git branch -d x": false, "git tag v1": false,
		"git remote": true, "git remote -v": true, "git remote show origin": true, "git remote get-url o": true, "git remote add o u": false,
		"git worktree list": true, "git stash list": true, "git stash": false, "git config --get a.b": true, "git config -l": true,
		"git config a.b c": false, "git --no-pager log": true, "git -c a=b -C d status": true, "git commit -m x": false,
		"gh pr view 1": true, "gh issue list": true, "gh repo view": true, "gh release diff": true, "gh pr create": false,
		// tools
		"cat a | grep b | wc -l": true, "tree": true, "which go": true, "readlink -f x": true, "du -sh .": true, "ps aux": true,
		"lsof -i": true, "jq . x": true, "awk '{print}' x": true, "date": true, "command -v go": true, "[ -f x ]": true,
		"[[ -d x ]]": true, "test -f x": true, "node x": false, "python x.py": false, "ls>x": false, "ls 1>/dev/null": true,
		"ls &>/dev/null": true, "ls 2>&1 | head": true,
		// guarded commands
		"sort x": true, "sort -o y x": false, "sort --output=y x": false, "sed -n p x": true, "sed -i.bak s/a/b/ x": false,
		"sed -ni p x": false, "sed --in-place s/a/b/ x": false, "find . -name x": true, "find . -executable": true,
		"find . -exec ls {} +": false, "find . -execdir x": false, "find . -ok x": false, "find . -fprint f": false, "find . -fprintf f x": false,
		// neutral segments are skipped but never enough on their own
		"cd x": false, "export A=1; ls": true, "set -e; ls": true, "sleep 1 && ls": true, "A=1 B='x y' ls": true, "A=1": false,
		"for f in a b; do cat $f; done": true, "if [ -f x ]; then cat x; fi": true, "{ ls; }": true, "echo x > f; ls": false,
		"true && false": false, "printf x": false,
		// substitutions are never exploring
		"ls `pwd`": false, "cat \"$(x)\"": false,
		// quoting keeps separators inside
		"grep 'a;b|c' x": true, `grep "a\"; rm x" y`: true, "grep a\\;rm x": true,
	}
	for c, want := range cases {
		if got := ExploringCommand(c); got != want {
			t.Errorf("ExploringCommand(%q) = %v, want %v", c, got, want)
		}
	}
}

func TestContractG1SplitAndStrip(t *testing.T) {
	got := splitSegments(`a && b || c ; d | e & f` + "\n" + `g 2>&1 &>/dev/null 'h;i' "j\"|k" l\;m`)
	want := []string{"a ", " b ", " c ", " d ", " e ", " f", `g 2>&1 &>/dev/null 'h;i' "j\"|k" l\;m`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("split %#v", got)
	}
	if got := splitSegments(""); !reflect.DeepEqual(got, []string{""}) {
		t.Fatalf("empty %#v", got)
	}
	for in, want := range map[string]string{
		"  if then ( ls 2>/dev/null ":    "ls",
		"! { time ls":                    "ls",
		"A=1 B=\"x y\" C='z' go test":    "go test",
		"git -C a -c b=c --no-pager log": "git log",
		"A=1":                            "A=1",
		"do ls":                          "ls",
		"ls 1>&2":                        "ls",
	} {
		if got := strip(in); got != want {
			t.Errorf("strip(%q) = %q want %q", in, got, want)
		}
	}
}

func TestContractG1StoreFormatAndLocation(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	s, err := DefaultStore()
	if err != nil || s.Dir != filepath.Join(home, ".lsh", "odd-signal") {
		t.Fatalf("default store %+v %v", s, err)
	}
	if err := s.Save("A_b-9", State{Lookups: 1, Bytes: 2, Phase: "checking", TierLevel: 1}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.Dir, "A_b-9.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `{"lookups":1,"bytes":2,"explore_notified":false,"backstop_notified":false,"phase":"checking","tier_level":1}` {
		t.Fatalf("stored %s", data)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
		t.Fatalf("file mode %v", fi.Mode())
	}
	if di, _ := os.Stat(s.Dir); di.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode %v", di.Mode())
	}
	if err := s.Save("x.y", State{}); err == nil || err.Error() != "oddsignal: invalid session id" {
		t.Fatalf("invalid id error %v", err)
	}
	long := make([]byte, 129)
	for i := range long {
		long[i] = 'a'
	}
	if s.Save(string(long), State{}) == nil || s.Save(string(long[:128]), State{}) != nil {
		t.Fatal("session id length is 1 to 128")
	}
	if err := os.WriteFile(filepath.Join(s.Dir, "bad.json"), []byte(`{"lookups":5,"bytes":"x"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := s.Load("bad"); got != (State{}) {
		t.Fatalf("corrupt state is fresh: %+v", got)
	}
	if err := os.WriteFile(filepath.Join(s.Dir, "x.y.json"), []byte(`{"lookups":5}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := s.Load("x.y"); got != (State{}) {
		t.Fatalf("invalid id loads fresh: %+v", got)
	}
	if got := s.Load("A_b-9"); got != (State{Lookups: 1, Bytes: 2, Phase: "checking", TierLevel: 1}) {
		t.Fatalf("round trip %+v", got)
	}
}

func TestContractG1StorePrune(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	now := time.Now()
	mk := func(name string, age time.Duration, dir bool) string {
		p := filepath.Join(s.Dir, name)
		if dir {
			_ = os.Mkdir(p, 0o700)
		} else {
			_ = os.WriteFile(p, []byte("{}"), 0o600)
		}
		at := now.Add(-age)
		_ = os.Chtimes(p, at, at)
		return p
	}
	oldTxt := mk("note.txt", 8*24*time.Hour, false)
	edge := mk("edge.json", 7*24*time.Hour, false)
	oldDir := mk("olddir", 30*24*time.Hour, true)
	s.Prune(now)
	if _, err := os.Stat(oldTxt); !os.IsNotExist(err) {
		t.Error("any old file is pruned, whatever its name")
	}
	if _, err := os.Stat(edge); err != nil {
		t.Error("exactly seven days old is kept")
	}
	if _, err := os.Stat(oldDir); err != nil {
		t.Error("directories are kept")
	}
	Store{Dir: filepath.Join(s.Dir, "missing")}.Prune(now) // no panic, no error
}
