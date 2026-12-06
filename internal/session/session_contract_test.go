package session_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/session"
)

var contractScratchName = regexp.MustCompile(`^lsh[A-Za-z0-9]{6}$`)

// contractWorld is one isolated home plus temp root with replaceable probes.
type contractWorld struct {
	t       *testing.T
	home    string
	tmp     string // resolved temp root
	envFile string
	now     time.Time
	alive   map[int]bool
	tokens  map[int]string
}

func newContractWorld(t *testing.T) *contractWorld {
	t.Helper()
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return &contractWorld{
		t: t, home: t.TempDir(), tmp: tmp,
		envFile: filepath.Join(t.TempDir(), "claude-env"),
		now:     time.Now(),
		alive:   map[int]bool{100: true},
		tokens:  map[int]string{100: "token-100"},
	}
}

func (w *contractWorld) env(pid int) session.Env {
	return session.Env{
		Home: w.home, TempDir: w.tmp, EnvFile: w.envFile, Pid: pid,
		Now:        func() time.Time { return w.now },
		Alive:      func(p int) bool { return w.alive[p] },
		StartToken: func(p int) string { return w.tokens[p] },
	}
}

func (w *contractWorld) ledgerDir() string { return filepath.Join(w.home, ".lsh", "scratch") }

func (w *contractWorld) ledger(id string) string { return filepath.Join(w.ledgerDir(), id+".json") }

func (w *contractWorld) readLedger(id string) session.Ledger {
	w.t.Helper()
	data, err := os.ReadFile(w.ledger(id))
	if err != nil {
		w.t.Fatal(err)
	}
	var l session.Ledger
	if err := json.Unmarshal(data, &l); err != nil {
		w.t.Fatal(err)
	}
	return l
}

// seed writes a ledger by hand, aged two hours, and returns its path.
func (w *contractWorld) seed(id string, l session.Ledger) string {
	w.t.Helper()
	data, err := json.Marshal(l)
	if err != nil {
		w.t.Fatal(err)
	}
	return w.seedRaw(id+".json", string(data))
}

func (w *contractWorld) seedRaw(name, body string) string {
	w.t.Helper()
	if err := os.MkdirAll(w.ledgerDir(), 0o700); err != nil {
		w.t.Fatal(err)
	}
	path := filepath.Join(w.ledgerDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		w.t.Fatal(err)
	}
	w.age(path, 2*time.Hour)
	return path
}

func (w *contractWorld) age(path string, d time.Duration) {
	w.t.Helper()
	at := w.now.Add(-d)
	if err := os.Chtimes(path, at, at); err != nil {
		w.t.Fatal(err)
	}
}

// scratch creates a well-formed scratch directory under root.
func (w *contractWorld) scratch(root, name string) string {
	w.t.Helper()
	dir := filepath.Join(root, name)
	if err := os.Mkdir(dir, 0o700); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "payload"), []byte("x"), 0o600); err != nil {
		w.t.Fatal(err)
	}
	return dir
}

func contractExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func contractDirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestContractStartCreatesScratchLedgerAndEnvLine(t *testing.T) {
	w := newContractWorld(t)
	dir := session.Start(w.env(100), "sess-1")
	if filepath.Dir(dir) != w.tmp || !contractScratchName.MatchString(filepath.Base(dir)) {
		t.Fatalf("Start = %q, want %s/lshXXXXXX", dir, w.tmp)
	}
	if st, err := os.Lstat(dir); err != nil || !st.IsDir() || st.Mode().Perm() != 0o700 {
		t.Fatalf("scratch = %v, %v; want a 0700 directory", st, err)
	}
	if names := contractDirNames(t, dir); len(names) != 0 {
		t.Fatalf("new scratch is not empty: %v", names)
	}
	data, err := os.ReadFile(w.ledger("sess-1"))
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("{\"session_id\":\"sess-1\",\"pid\":100,\"start_token\":\"token-100\",\"temp_root\":%q,\"scratch_dir\":%q}\n", w.tmp, dir)
	if string(data) != want {
		t.Fatalf("ledger = %q, want %q", data, want)
	}
	if st, err := os.Stat(w.ledger("sess-1")); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("ledger mode = %v, %v; want 0600", st.Mode().Perm(), err)
	}
	for _, d := range []string{w.ledgerDir(), filepath.Join(w.home, ".lsh")} {
		if st, err := os.Stat(d); err != nil || st.Mode().Perm() != 0o700 {
			t.Fatalf("%s mode = %v, %v; want 0700", d, st.Mode().Perm(), err)
		}
	}
	env, err := os.ReadFile(w.envFile)
	if err != nil || string(env) != "export TMPDIR='"+dir+"'\n" {
		t.Fatalf("env file = %q, %v", env, err)
	}
	if st, err := os.Stat(w.envFile); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("env file mode = %v, %v; want 0600", st.Mode().Perm(), err)
	}
	if names := contractDirNames(t, w.ledgerDir()); len(names) != 1 {
		t.Fatalf("ledger dir = %v, want one ledger and no leftovers", names)
	}
}

func TestContractStartOmitsEmptyStartTokenAndResolvesTempRoot(t *testing.T) {
	w := newContractWorld(t)
	link := filepath.Join(t.TempDir(), "tmp-link")
	if err := os.Symlink(w.tmp, link); err != nil {
		t.Fatal(err)
	}
	e := w.env(200) // pid 200 has no token
	e.TempDir = link
	e.EnvFile = ""
	dir := session.Start(e, "s")
	if filepath.Dir(dir) != w.tmp {
		t.Fatalf("Start = %q, want a directory under the resolved temp root %s", dir, w.tmp)
	}
	data, err := os.ReadFile(w.ledger("s"))
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("{\"session_id\":\"s\",\"pid\":200,\"temp_root\":%q,\"scratch_dir\":%q}\n", w.tmp, dir)
	if string(data) != want {
		t.Fatalf("ledger = %q, want %q", data, want)
	}
	if contractExists(w.envFile) {
		t.Fatal("an empty EnvFile still produced an env file")
	}
}

func TestContractSessionIDRule(t *testing.T) {
	long128 := "a" + strings.Repeat("b", 127)
	for _, id := range []string{"a", "0", "A.b_c-9", "x..y", long128} {
		w := newContractWorld(t)
		dir := session.Start(w.env(100), id)
		if dir == "" || !contractExists(w.ledger(id)) {
			t.Errorf("Start(%q) = %q; want a scratch and a ledger", id, dir)
			continue
		}
		session.End(w.env(100), id)
		if contractExists(dir) || contractExists(w.ledger(id)) {
			t.Errorf("End(%q) left state behind", id)
		}
	}
	for name, id := range map[string]string{
		"empty": "", "slash": "a/b", "traversal": "../x", "leading dot": ".a", "leading dash": "-a",
		"leading underscore": "_a", "space": "a b", "newline": "a\n", "too long": long128 + "c",
	} {
		t.Run(name, func(t *testing.T) {
			w := newContractWorld(t)
			if dir := session.Start(w.env(100), id); dir != "" {
				t.Fatalf("Start(%q) = %q, want \"\"", id, dir)
			}
			if contractExists(filepath.Join(w.home, ".lsh")) || contractExists(w.envFile) || len(contractDirNames(t, w.tmp)) != 0 {
				t.Fatalf("Start(%q) left state behind", id)
			}
			session.End(w.env(100), id) // must not panic or touch anything
		})
	}
}

func TestContractEmptyHomeDoesNothing(t *testing.T) {
	w := newContractWorld(t)
	e := w.env(100)
	e.Home = ""
	if dir := session.Start(e, "s"); dir != "" {
		t.Fatalf("Start with no home = %q", dir)
	}
	if contractExists(w.envFile) || len(contractDirNames(t, w.tmp)) != 0 {
		t.Fatal("Start with no home left state behind")
	}
	session.End(e, "s")
}

func TestContractStartFailsQuietlyWhenTempRootUnusable(t *testing.T) {
	w := newContractWorld(t)
	e := w.env(100)
	e.TempDir = filepath.Join(w.tmp, "does-not-exist")
	if dir := session.Start(e, "s"); dir != "" {
		t.Fatalf("Start with a missing temp root = %q", dir)
	}
	if contractExists(w.ledger("s")) || contractExists(w.envFile) {
		t.Fatal("a failed Start wrote a ledger or an env line")
	}

	// A temp root that is a regular file cannot hold a scratch either.
	file := filepath.Join(w.tmp, "plain")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e.TempDir = file
	if dir := session.Start(e, "s"); dir != "" {
		t.Fatalf("Start with a file as temp root = %q", dir)
	}
	if contractExists(w.ledger("s")) || contractExists(w.envFile) {
		t.Fatal("a failed Start wrote a ledger or an env line")
	}
}

func TestContractStartRemovesScratchWhenLedgerCannotBeWritten(t *testing.T) {
	w := newContractWorld(t)
	blocker := filepath.Join(w.home, ".lsh")
	if err := os.WriteFile(blocker, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	if dir := session.Start(w.env(100), "s"); dir != "" {
		t.Fatalf("Start = %q, want \"\" when the ledger cannot be written", dir)
	}
	if names := contractDirNames(t, w.tmp); len(names) != 0 {
		t.Fatalf("scratch left behind after a ledger failure: %v", names)
	}
	if contractExists(w.envFile) {
		t.Fatal("env line written after a ledger failure")
	}
	if data, _ := os.ReadFile(blocker); string(data) != "file" {
		t.Fatalf("blocker changed: %q", data)
	}
}

func TestContractStartReusesLiveScratchAndAppendsEnvLineAgain(t *testing.T) {
	w := newContractWorld(t)
	first := session.Start(w.env(100), "s")
	if err := os.WriteFile(filepath.Join(first, "keep"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(w.ledger("s"))
	w.age(w.ledger("s"), 3*time.Hour)
	stamp, _ := os.Stat(w.ledger("s"))

	// A different caller pid does not matter: liveness is judged on the recorded pid.
	second := session.Start(w.env(999), "s")
	if second != first {
		t.Fatalf("second Start = %q, want the live scratch %q", second, first)
	}
	if !contractExists(filepath.Join(first, "keep")) {
		t.Fatal("reused scratch lost its content")
	}
	after, _ := os.ReadFile(w.ledger("s"))
	now, _ := os.Stat(w.ledger("s"))
	if string(after) != string(before) || !now.ModTime().Equal(stamp.ModTime()) {
		t.Fatal("reuse rewrote the ledger")
	}
	env, _ := os.ReadFile(w.envFile)
	line := "export TMPDIR='" + first + "'\n"
	if string(env) != line+line {
		t.Fatalf("env file = %q, want the line twice", env)
	}
	if names := contractDirNames(t, w.tmp); len(names) != 1 {
		t.Fatalf("temp root = %v, want only the reused scratch", names)
	}
}

func TestContractStartReplacesScratchOfDeadOrRestartedOwner(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(w *contractWorld)
		reuse  bool
	}{
		{"owner gone", func(w *contractWorld) { w.alive[100] = false }, false},
		{"pid reused by another process", func(w *contractWorld) { w.tokens[100] = "other" }, false},
		{"token unreadable now", func(w *contractWorld) { w.tokens[100] = "" }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newContractWorld(t)
			first := session.Start(w.env(100), "s")
			tc.mutate(w)
			w.alive[300], w.tokens[300] = true, "token-300"
			second := session.Start(w.env(300), "s")
			if tc.reuse {
				if second != first {
					t.Fatalf("Start = %q, want reuse of %q", second, first)
				}
				return
			}
			if second == "" || second == first {
				t.Fatalf("Start = %q, want a fresh scratch (old %q)", second, first)
			}
			if contractExists(first) {
				t.Fatal("the dead owner's scratch was kept")
			}
			if l := w.readLedger("s"); l.Pid != 300 || l.StartToken != "token-300" || l.ScratchDir != second || l.TempRoot != w.tmp || l.SessionID != "s" {
				t.Fatalf("ledger not rewritten for the new owner: %+v", l)
			}
		})
	}
}

func TestContractRecordedEmptyTokenCountsAsLive(t *testing.T) {
	w := newContractWorld(t)
	dir := w.scratch(w.tmp, "lshAAAAAA")
	w.seed("s", session.Ledger{SessionID: "s", Pid: 100, TempRoot: w.tmp, ScratchDir: dir})
	if got := session.Start(w.env(100), "s"); got != dir {
		t.Fatalf("Start = %q, want reuse of %q", got, dir)
	}
}

func TestContractStartDoesNotReuseOrRemoveRefusedScratch(t *testing.T) {
	w := newContractWorld(t)
	foreignRoot, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	foreign := w.scratch(foreignRoot, "lshBBBBBB")
	w.seed("s", session.Ledger{SessionID: "s", Pid: 100, StartToken: "token-100", TempRoot: foreignRoot, ScratchDir: foreign})
	got := session.Start(w.env(100), "s")
	if got == "" || got == foreign || filepath.Dir(got) != w.tmp {
		t.Fatalf("Start = %q, want a fresh scratch under %s", got, w.tmp)
	}
	if !contractExists(filepath.Join(foreign, "payload")) {
		t.Fatal("a scratch outside the current temp root was removed")
	}
	if l := w.readLedger("s"); l.ScratchDir != got {
		t.Fatalf("ledger still names %q", l.ScratchDir)
	}
}

func TestContractStartReplacesUnreadableLedger(t *testing.T) {
	w := newContractWorld(t)
	w.seedRaw("s.json", "{not json")
	got := session.Start(w.env(100), "s")
	if got == "" {
		t.Fatal("Start gave up on an unreadable ledger")
	}
	if l := w.readLedger("s"); l.ScratchDir != got {
		t.Fatalf("ledger = %+v", l)
	}
}

func TestContractEnvLineQuotesSingleQuotes(t *testing.T) {
	w := newContractWorld(t)
	odd := filepath.Join(w.tmp, "it's here")
	if err := os.Mkdir(odd, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(w.envFile, []byte("export KEEP=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	e := w.env(100)
	e.TempDir = odd
	dir := session.Start(e, "s")
	if filepath.Dir(dir) != odd {
		t.Fatalf("Start = %q", dir)
	}
	want := "export KEEP=1\nexport TMPDIR='" + strings.ReplaceAll(dir, "'", `'\''`) + "'\n"
	got, _ := os.ReadFile(w.envFile)
	if string(got) != want {
		t.Fatalf("env file = %q, want %q", got, want)
	}
	if !strings.Contains(string(got), `it'\''s here`) {
		t.Fatalf("single quote not escaped: %q", got)
	}
	if st, _ := os.Stat(w.envFile); st.Mode().Perm() != 0o644 {
		t.Fatalf("existing env file mode changed to %v", st.Mode().Perm())
	}
}

func TestContractUnwritableEnvFileIsIgnored(t *testing.T) {
	w := newContractWorld(t)
	e := w.env(100)
	e.EnvFile = filepath.Join(w.home, "missing-dir", "env")
	dir := session.Start(e, "s")
	if dir == "" || !contractExists(dir) || !contractExists(w.ledger("s")) {
		t.Fatalf("Start = %q; an env file failure must not undo the scratch", dir)
	}
	if contractExists(filepath.Dir(e.EnvFile)) {
		t.Fatal("Start created the env file's parent directory")
	}
}

func TestContractSweepRemovesOnlyDeadStaleSessions(t *testing.T) {
	w := newContractWorld(t)
	w.alive[7] = true
	mk := func(id, name string, pid int, token string, age time.Duration) string {
		dir := w.scratch(w.tmp, name)
		path := w.seed(id, session.Ledger{SessionID: id, Pid: pid, StartToken: token, TempRoot: w.tmp, ScratchDir: dir})
		w.age(path, age)
		return dir
	}
	deadOld := mk("dead-old", "lshDEAD01", 55, "", 2*time.Hour)
	deadAtGrace := mk("dead-at-grace", "lshDEAD02", 55, "", time.Hour)
	deadRecent := mk("dead-recent", "lshDEAD03", 55, "", time.Hour-time.Second)
	liveOld := mk("live-old", "lshLIVE01", 7, "", 48*time.Hour)
	w.tokens[7] = "now-token"
	restarted := mk("restarted", "lshDEAD04", 7, "old-token", 2*time.Hour)

	self := session.Start(w.env(100), "self")
	if self == "" {
		t.Fatal("Start failed")
	}
	for id, dir := range map[string]string{"dead-old": deadOld, "dead-at-grace": deadAtGrace, "restarted": restarted} {
		if contractExists(dir) || contractExists(w.ledger(id)) {
			t.Errorf("%s: scratch or ledger survived the sweep", id)
		}
	}
	// live-old recorded no token, so the running pid 7 still counts as its owner.
	for id, dir := range map[string]string{"dead-recent": deadRecent, "live-old": liveOld, "self": self} {
		if !contractExists(dir) || !contractExists(w.ledger(id)) {
			t.Errorf("%s: scratch or ledger was swept", id)
		}
	}
}

func TestContractSweepSkipsNonLedgerEntries(t *testing.T) {
	w := newContractWorld(t)
	dir := w.scratch(w.tmp, "lshKEEP01")
	body, _ := json.Marshal(session.Ledger{SessionID: "x", Pid: 55, TempRoot: w.tmp, ScratchDir: dir})
	kept := []string{
		w.seedRaw("no-suffix", string(body)),
		w.seedRaw("notes.txt", string(body)),
		w.seedRaw(".hidden.json", string(body)),
		w.seedRaw("bad id.json", string(body)),
		w.seedRaw("broken.json", "{not json"),
		w.seedRaw("empty.json", ""),
	}
	sub := filepath.Join(w.ledgerDir(), "adir.json")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	w.age(sub, 2*time.Hour)
	kept = append(kept, sub)

	if session.Start(w.env(100), "self") == "" {
		t.Fatal("Start failed")
	}
	for _, path := range kept {
		if !contractExists(path) {
			t.Errorf("sweep removed %s", filepath.Base(path))
		}
	}
	if !contractExists(dir) {
		t.Error("sweep removed a scratch named only by skipped files")
	}
}

func TestContractSweepDropsLedgerButKeepsRefusedScratch(t *testing.T) {
	w := newContractWorld(t)
	foreignRoot, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	foreign := w.scratch(foreignRoot, "lshFORE01")
	badName := w.scratch(w.tmp, "important")
	nested := filepath.Join(w.tmp, "sub")
	if err := os.Mkdir(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	deep := w.scratch(nested, "lshDEEP01")
	target := w.scratch(w.tmp, "lshREAL01")
	link := filepath.Join(w.tmp, "lshLINK01")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(w.tmp, "lshFILE01")
	if err := os.WriteFile(plain, []byte("file"), 0o600); err != nil {
		t.Fatal(err)
	}
	unresolved := w.scratch(w.tmp, "lshUNRE01")
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(w.tmp, alias); err != nil {
		t.Fatal(err)
	}

	cases := map[string]session.Ledger{
		"foreign-root":  {Pid: 55, TempRoot: foreignRoot, ScratchDir: foreign},
		"bad-name":      {Pid: 55, TempRoot: w.tmp, ScratchDir: badName},
		"relative":      {Pid: 55, TempRoot: w.tmp, ScratchDir: "lshRELA01"},
		"empty-dir":     {Pid: 55, TempRoot: w.tmp, ScratchDir: ""},
		"empty-root":    {Pid: 55, TempRoot: "", ScratchDir: unresolved},
		"nested":        {Pid: 55, TempRoot: w.tmp, ScratchDir: deep},
		"symlink":       {Pid: 55, TempRoot: w.tmp, ScratchDir: link},
		"regular-file":  {Pid: 55, TempRoot: w.tmp, ScratchDir: plain},
		"aliased-root":  {Pid: 55, TempRoot: alias, ScratchDir: filepath.Join(alias, "lshUNRE01")},
		"already-gone":  {Pid: 55, TempRoot: w.tmp, ScratchDir: filepath.Join(w.tmp, "lshGONE01")},
		"sibling-clean": {Pid: 55, TempRoot: w.tmp, ScratchDir: w.scratch(w.tmp, "lshGOOD01")},
	}
	for id, l := range cases {
		l.SessionID = id
		w.seed(id, l)
	}
	if session.Start(w.env(100), "self") == "" {
		t.Fatal("Start failed")
	}
	for id := range cases {
		if contractExists(w.ledger(id)) {
			t.Errorf("%s: ledger survived the sweep", id)
		}
	}
	for _, path := range []string{foreign, badName, deep, target, link, plain, unresolved} {
		if !contractExists(path) {
			t.Errorf("sweep removed %s, which is not provably its own scratch", path)
		}
	}
	if contractExists(filepath.Join(w.tmp, "lshGOOD01")) {
		t.Error("the one removable scratch was kept")
	}
}

func TestContractEndRemovesScratchAndLedgerWithoutLivenessCheck(t *testing.T) {
	w := newContractWorld(t)
	dir := session.Start(w.env(100), "s")
	other := session.Start(w.env(100), "other")
	if err := os.MkdirAll(filepath.Join(dir, "deep", "tree"), 0o700); err != nil {
		t.Fatal(err)
	}
	session.End(w.env(100), "s") // the owner is still alive
	if contractExists(dir) || contractExists(w.ledger("s")) {
		t.Fatal("End left the scratch or the ledger")
	}
	if !contractExists(other) || !contractExists(w.ledger("other")) {
		t.Fatal("End touched another session")
	}
	session.End(w.env(100), "s") // idempotent
	session.End(w.env(100), "never-started")
}

func TestContractEndDropsLedgerButKeepsRefusedScratch(t *testing.T) {
	w := newContractWorld(t)
	foreignRoot, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	foreign := w.scratch(foreignRoot, "lshFORE02")
	w.seed("foreign", session.Ledger{SessionID: "foreign", Pid: 100, TempRoot: foreignRoot, ScratchDir: foreign})
	badName := w.scratch(w.tmp, "lsh12345") // five characters after the prefix
	w.seed("short", session.Ledger{SessionID: "short", Pid: 100, TempRoot: w.tmp, ScratchDir: badName})
	w.seedRaw("broken.json", "{not json")

	for _, id := range []string{"foreign", "short", "broken"} {
		session.End(w.env(100), id)
		if contractExists(w.ledger(id)) {
			t.Errorf("End(%s) kept the ledger", id)
		}
	}
	for _, dir := range []string{foreign, badName} {
		if !contractExists(filepath.Join(dir, "payload")) {
			t.Errorf("End removed %s", dir)
		}
	}
}

func TestContractEndUsesCurrentTempRoot(t *testing.T) {
	w := newContractWorld(t)
	dir := session.Start(w.env(100), "s")
	moved := w.env(100)
	elsewhere, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	moved.TempDir = elsewhere
	session.End(moved, "s")
	if !contractExists(dir) {
		t.Fatal("End removed a scratch recorded under a temp root that is no longer current")
	}
	if contractExists(w.ledger("s")) {
		t.Fatal("End kept the ledger")
	}
}

func TestContractDefaultEnv(t *testing.T) {
	home := t.TempDir()
	tmp := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TMPDIR", tmp)
	t.Setenv("CLAUDE_ENV_FILE", "/some/env/file")
	e := session.DefaultEnv()
	if e.Home != home || e.TempDir != filepath.Clean(tmp) || e.EnvFile != "/some/env/file" || e.Pid != os.Getppid() {
		t.Fatalf("DefaultEnv = %+v", e)
	}
	if e.Now == nil || e.Alive == nil || e.StartToken == nil {
		t.Fatal("DefaultEnv left a probe nil")
	}
	if d := time.Since(e.Now()); d < 0 || d > time.Minute {
		t.Fatalf("Now is not the wall clock: %v", d)
	}
	if !e.Alive(os.Getpid()) {
		t.Fatal("Alive(own pid) = false")
	}
	if e.Alive(0) || e.Alive(-1) {
		t.Fatal("Alive accepted a non-positive pid")
	}
	t.Setenv("CLAUDE_ENV_FILE", "")
	t.Setenv("HOME", "")
	if e := session.DefaultEnv(); e.EnvFile != "" || e.Home != "" {
		t.Fatalf("DefaultEnv without HOME/CLAUDE_ENV_FILE = %+v", e)
	}
}
