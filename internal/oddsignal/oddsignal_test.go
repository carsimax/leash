package oddsignal

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExploringCommand(t *testing.T) {
	for cmd, want := range map[string]bool{
		"pwd": true, "cd src && rg needle .": true, "git status": true, "git -C x diff": true,
		"ls -la 2>&1": true, "git branch --list": true, "sed -n 1,5p a.go": true,
		"node --test example.test.ts": false, "pnpm build": false, "cat src/a > out": false,
		"unknown-script arg": false, "go test ./...": false, "sed -i s/a/b/ f": false,
		"find . -delete": false, "git branch newname": false, "sort -o out in": false,
		"echo hi": false, "cat $(pwd)/x": false, "git status && rm x": false, "": false,
	} {
		if got := ExploringCommand(cmd); got != want {
			t.Errorf("ExploringCommand(%q) = %v, want %v", cmd, got, want)
		}
	}
}

func TestIsDiscovery(t *testing.T) {
	bash := func(c string) map[string]any { return map[string]any{"command": c} }
	for _, c := range []struct {
		tool  string
		input map[string]any
		want  bool
	}{
		{"Read", nil, true}, {"Grep", nil, true}, {"Glob", nil, true}, {"LS", nil, true},
		{"mcp__engram__mem_search", nil, true}, {"mcp__plugin_engram_engram__mem_context", nil, true},
		{"mcp__engram__mem_get_observation", nil, true}, {"mcp__codegraph__codegraph_explore", nil, true},
		{"mcp__codegraph__codegraph_query", nil, true},
		{"mcp__engram__mem_save", nil, false}, {"mcp__engram__mem_current_project", nil, false},
		{"Write", nil, false}, {"Edit", nil, false}, {"Agent", nil, false},
		{"Bash", bash("git status"), true}, {"Bash", bash("go test ./..."), false}, {"Bash", nil, false},
	} {
		if got := IsDiscovery(c.tool, c.input); got != c.want {
			t.Errorf("IsDiscovery(%s, %v) = %v, want %v", c.tool, c.input, got, c.want)
		}
	}
}

func post(tool string, resp string) Input {
	return Input{SessionID: "s", ToolName: tool, ToolResponse: []byte(resp)}
}

func TestExplorationBudgetCrossesAtFourAndNotifiesOnce(t *testing.T) {
	st := &State{}
	for i := 1; i <= 3; i++ {
		if n := PostTool(post("Read", `"x"`), st, Deps{}); len(n) != 0 {
			t.Fatalf("lookup %d notified: %v", i, n)
		}
	}
	n := PostTool(post("Grep", `"x"`), st, Deps{})
	if len(n) != 1 || !strings.Contains(n[0], "Exploration budget: 4 tracked lookups and 4 UTF-8") || !strings.Contains(n[0], "lsh-explore") ||
		!strings.Contains(n[0], "Reading to compose the handoff of an understood, authorized change is not discovery.") || !strings.Contains(n[0], "no mutation or guard bypass authority") {
		t.Fatalf("notice = %v", n)
	}
	if n := PostTool(post("Read", `"x"`), st, Deps{}); len(n) != 0 {
		t.Fatalf("second notice: %v", n)
	}
}

func TestExplorationBudgetBytesCrossStrictlyAbove40000(t *testing.T) {
	st := &State{}
	if n := PostTool(post("Grep", `"`+strings.Repeat("é", 20000)+`"`), st, Deps{}); len(n) != 0 {
		t.Fatal(n)
	}
	n := PostTool(post("Read", `{"file":{"content":"x"}}`), st, Deps{})
	if len(n) != 1 || !strings.Contains(n[0], "40,001 UTF-8") {
		t.Fatalf("notice = %v", n)
	}
}

func TestExplorationBudgetIgnoresNonDiscoveryAndSubagent(t *testing.T) {
	st := &State{}
	big := `"` + strings.Repeat("x", 50000) + `"`
	for _, tool := range []string{"Write", "mcp__engram__mem_save", "Agent"} {
		if n := PostTool(post(tool, big), st, Deps{}); len(n) != 0 {
			t.Fatalf("%s notified", tool)
		}
	}
	sub := post("Read", big)
	sub.AgentID = "agent-1"
	if n := PostTool(sub, st, Deps{}); len(n) != 0 || st.Lookups != 0 {
		t.Fatalf("subagent counted: %v %+v", n, st)
	}
}

func TestResetTurnKeepsBackstopLatch(t *testing.T) {
	st := &State{Lookups: 9, Bytes: 9, ExploreNotified: true, BackstopNotified: true}
	st.ResetTurn()
	if st.Lookups != 0 || st.Bytes != 0 || st.ExploreNotified || !st.BackstopNotified {
		t.Fatalf("%+v", st)
	}
}

func TestBackstopThreshold(t *testing.T) {
	for _, c := range []struct{ window, want int }{{0, 150000}, {-1, 150000}, {200000, 30000}, {272000, 40800}, {2000000, 150000}, {3, 1}} {
		if got := BackstopThreshold(c.window); got != c.want {
			t.Errorf("BackstopThreshold(%d) = %d, want %d", c.window, got, c.want)
		}
	}
}

func TestBackstopNoticeOncePerCrossingAndRearms(t *testing.T) {
	st := &State{}
	tokens := 0
	known := true
	d := Deps{Tokens: func(string) (int, bool) { return tokens, known }}
	in := post("Write", `"ok"`)
	in.TranscriptPath = "t"
	tokens = 149999
	if n := PostTool(in, st, d); len(n) != 0 {
		t.Fatal(n)
	}
	tokens = 150000
	n := PostTool(in, st, d)
	if len(n) != 1 || !strings.Contains(n[0], "Context backstop: the parent context measures 150,000 tokens") || !strings.Contains(n[0], "150,000-token backstop. Past this point the parent session keeps its remaining context for orchestration") || !strings.HasSuffix(n[0], "This is runtime context, not a new user request.") {
		t.Fatalf("notice = %v", n)
	}
	// Break: the notice tells a full-delegation parent that small edits stay inline.
	if strings.Contains(n[0], "inline") || !strings.Contains(n[0], "delegate the next multi-step unit") || !strings.Contains(n[0], "to `lsh-work`") || !strings.Contains(n[0], "state checks stay with you") {
		t.Fatalf("backstop wording = %q", n[0])
	}
	tokens = 170000
	if n := PostTool(in, st, d); len(n) != 0 {
		t.Fatal("second notice", n)
	}
	known = false
	if n := PostTool(in, st, d); len(n) != 0 || !st.BackstopNotified {
		t.Fatal("unknown must change nothing")
	}
	known, tokens = true, 10
	PostTool(in, st, d)
	tokens = 160000
	if n := PostTool(in, st, d); len(n) != 1 {
		t.Fatal("must re-arm after compaction", n)
	}
	sub := in
	sub.AgentID = "a"
	st.BackstopNotified = false
	if n := PostTool(sub, st, d); len(n) != 0 {
		t.Fatal("subagent notified")
	}
}

func writeTranscript(t *testing.T, lines ...string) string {
	p := filepath.Join(t.TempDir(), "t.jsonl")
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTranscriptTokens(t *testing.T) {
	asst := func(side bool, in, cc, cr int) string {
		return fmt.Sprintf(`{"type":"assistant","isSidechain":%v,"message":{"usage":{"input_tokens":%d,"cache_creation_input_tokens":%d,"cache_read_input_tokens":%d,"output_tokens":9}}}`, side, in, cc, cr)
	}
	p := writeTranscript(t, asst(false, 1, 2, 3), `{"type":"user"}`, asst(false, 2, 1802, 180406), asst(true, 9, 9, 999999), `not json`)
	if n, ok := TranscriptTokens(p); !ok || n != 2+1802+180406 {
		t.Fatalf("got %d %v", n, ok)
	}
	if _, ok := TranscriptTokens(writeTranscript(t, `{"type":"user"}`)); ok {
		t.Fatal("no usage must be unknown")
	}
	if _, ok := TranscriptTokens(filepath.Join(t.TempDir(), "missing")); ok {
		t.Fatal("missing file must be unknown")
	}
}

func TestIsGitCommitCommand(t *testing.T) {
	for _, c := range []string{"git commit -m 'feat: x'", "git add -A && git commit -qm x", "cd pkg && git -C . commit --amend --no-edit", "git -c user.name=a commit -m x",
		"echo 'staging git files' && git commit -m x", "GIT_AUTHOR_DATE=now git commit -m x", "(cd pkg && git commit -m x)", "git add -A\ngit commit -m x"} {
		if !IsGitCommitCommand(c) {
			t.Errorf("want commit: %q", c)
		}
	}
	for _, c := range []string{"git status", "git log --grep commit", "echo git commit", "npm test", "git commit-tree abc", "printf 'run git commit now'", "grep -rn 'git commit' docs"} {
		if IsGitCommitCommand(c) {
			t.Errorf("want not commit: %q", c)
		}
	}
}

func TestCommitTargetDirectory(t *testing.T) {
	for _, c := range []struct{ cmd, want string }{
		{"git commit -m x", "/work/repo"}, {"git -C ../other commit -m x", "/work/other"}, {"cd /tmp/x && git commit -m x", "/tmp/x"},
		{"cd /tmp/x; git commit -m x", "/tmp/x"}, {"git add -A && cd pkg && git commit -m x", "/work/repo/pkg"},
		{`git -C "a b" commit -m x`, "/work/repo/a b"},
	} {
		if got := CommitTargetDirectory(c.cmd, "/work/repo"); got != c.want {
			t.Errorf("%q = %q, want %q", c.cmd, got, c.want)
		}
	}
}

// fakeGit answers by the first git subcommand.
func fakeGit(answers map[string]string) GitFunc {
	return func(cwd string, args ...string) (string, bool) {
		key := args[0]
		if args[0] == "rev-parse" || args[0] == "symbolic-ref" {
			key = args[0] + " " + args[len(args)-1]
		}
		v, ok := answers[key]
		return v, ok
	}
}

func TestCommitSliceReport(t *testing.T) {
	numstat := func(rows ...string) string { return strings.Join(rows, "\x00") }
	base := map[string]string{"symbolic-ref HEAD": "feat/x", "rev-parse refs/heads/main": "abc", "merge-base": "base", "rev-list": "2"}
	with := func(extra map[string]string) GitFunc {
		m := map[string]string{}
		for k, v := range base {
			m[k] = v
		}
		for k, v := range extra {
			m[k] = v
		}
		return fakeGit(m)
	}
	if got := CommitSliceReport("/r", with(map[string]string{"diff": numstat("10\t5\ta.go", "100\t100\tgo.sum", "-\t-\timg.png", "3\t0\tpnpm-lock.yaml")})); got !=
		"Commit slice: 15 authored changed lines in 2 commits on feat/x since main (lock files excluded). 385 lines left before the ~400-line slice." {
		t.Fatal(got)
	}
	if got := CommitSliceReport("/r", with(map[string]string{"diff": numstat("300\t101\ta.go"), "rev-list": "1"})); !strings.Contains(got, "401 authored changed lines in 1 commit on") || !strings.Contains(got, "Past the ~400-line slice: note the slice boundary in the feature document and apply the delivery strategy when publishing.") {
		t.Fatal(got)
	}
	// rename: empty inline path followed by old and new
	if got := CommitSliceReport("/r", with(map[string]string{"diff": "1\t1\t\x00old.go\x00new.go\x00"})); !strings.Contains(got, "2 authored changed lines") {
		t.Fatal(got)
	}
	for name, g := range map[string]GitFunc{
		"on default branch": with(map[string]string{"symbolic-ref HEAD": "main"}),
		"detached":          func(string, ...string) (string, bool) { return "", false },
		"no commits":        with(map[string]string{"rev-list": "0"}),
		"diff failed":       with(nil),
	} {
		if got := CommitSliceReport("/r", g); got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestPostToolCommitSlice(t *testing.T) {
	d := Deps{Git: fakeGit(map[string]string{"symbolic-ref HEAD": "feat/x", "rev-parse refs/heads/main": "a", "merge-base": "b", "rev-list": "1", "diff": "1\t1\ta.go"})}
	in := Input{ToolName: "Bash", Cwd: "/r", ToolInput: map[string]any{"command": "git commit -m x"}, ToolResponse: []byte(`{"stdout":"[feat/x 1] x","interrupted":false}`)}
	if n := PostTool(in, &State{}, d); len(n) != 1 || !strings.HasPrefix(n[0], "Commit slice: 2 authored") {
		t.Fatal(n)
	}
	in.ToolResponse = []byte(`{"interrupted":true}`)
	if n := PostTool(in, &State{}, d); len(n) != 0 {
		t.Fatal("interrupted", n)
	}
	in.ToolResponse = []byte(`"error text"`)
	if n := PostTool(in, &State{}, d); len(n) != 0 {
		t.Fatal("string response", n)
	}
	in.ToolResponse = []byte(`{"interrupted":false}`)
	in.AgentID = "a"
	if n := PostTool(in, &State{}, d); len(n) != 0 {
		t.Fatal("subagent", n)
	}
}

func TestRDDStatusLine(t *testing.T) {
	for _, c := range []struct{ eff, src, want string }{
		{"on", "default", "Receipt-driven development: on (decided by default)"},
		{"off", "global", "Receipt-driven development: off (decided by global)"},
		{"", "", "Receipt-driven development: unknown (native status unavailable)"},
		{"maybe", "global", "Receipt-driven development: unknown (native status unavailable)"},
		{"on", "", "Receipt-driven development: unknown (native status unavailable)"},
	} {
		if got := RDDStatusLine(c.eff, c.src); got != c.want {
			t.Errorf("%v: %q", c, got)
		}
	}
}

func TestStoreRoundTripPruneAndSessionValidation(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "odd-signal")}
	if err := s.Save("abc", State{Lookups: 2, ExploreNotified: true}); err != nil {
		t.Fatal(err)
	}
	if got := s.Load("abc"); got.Lookups != 2 || !got.ExploreNotified {
		t.Fatalf("%+v", got)
	}
	if got := s.Load("missing"); got != (State{}) {
		t.Fatal(got)
	}
	for _, bad := range []string{"", "../x", "a/b", "a b"} {
		if s.Save(bad, State{}) == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	old := filepath.Join(s.Dir, "old.json")
	_ = os.WriteFile(old, []byte("{}"), 0o600)
	past := time.Now().Add(-8 * 24 * time.Hour)
	_ = os.Chtimes(old, past, past)
	s.Prune(time.Now())
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("old state not pruned")
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "abc.json")); err != nil {
		t.Fatal("fresh state pruned")
	}
}
