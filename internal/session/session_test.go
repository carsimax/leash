package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fixture struct {
	t    *testing.T
	home string
	tmp  string
	env  Env
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	home, tmp := t.TempDir(), t.TempDir()
	tmp, _ = filepath.EvalSymlinks(tmp)
	f := &fixture{t: t, home: home, tmp: tmp}
	f.env = Env{Home: home, TempDir: tmp, Pid: 4242, Now: time.Now,
		Alive:      func(pid int) bool { return pid == 4242 },
		StartToken: func(pid int) string { return "tok" }}
	return f
}

func (f *fixture) ledgerPath(id string) string {
	return filepath.Join(f.home, ".lsh", "scratch", id+".json")
}

func TestStartCreatesPrivateScratchLedgerAndEnvLine(t *testing.T) {
	f := newFixture(t)
	f.env.EnvFile = filepath.Join(t.TempDir(), "env.sh")
	dir := Start(f.env, "sess-1")
	if dir == "" || filepath.Dir(dir) != f.tmp || !scratchName.MatchString(filepath.Base(dir)) {
		t.Fatalf("scratch dir = %q", dir)
	}
	if st, err := os.Stat(dir); err != nil || st.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode: %v %v", st, err)
	}
	if st, err := os.Stat(f.ledgerPath("sess-1")); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("ledger mode: %v %v", st, err)
	}
	got, _ := os.ReadFile(f.env.EnvFile)
	if want := "export TMPDIR='" + dir + "'\n"; string(got) != want {
		t.Fatalf("env file = %q, want %q", got, want)
	}
}

func TestStartWithoutEnvFileSkipsTmpdirLine(t *testing.T) {
	f := newFixture(t)
	if Start(f.env, "sess-1") == "" {
		t.Fatal("no scratch")
	}
}

func TestStartRejectsUnsafeSessionID(t *testing.T) {
	f := newFixture(t)
	for _, id := range []string{"", "../x", "a/b", ".hidden", strings.Repeat("a", 200)} {
		if Start(f.env, id) != "" {
			t.Fatalf("session id %q accepted", id)
		}
	}
	if entries, _ := os.ReadDir(f.tmp); len(entries) != 0 {
		t.Fatalf("scratch created for bad ids: %v", entries)
	}
}

func TestStartReusesLiveSessionScratch(t *testing.T) {
	f := newFixture(t)
	first := Start(f.env, "sess-1")
	f.env.EnvFile = filepath.Join(t.TempDir(), "env.sh")
	second := Start(f.env, "sess-1")
	if first == "" || first != second {
		t.Fatalf("reuse failed: %q vs %q", first, second)
	}
	if got, _ := os.ReadFile(f.env.EnvFile); !strings.Contains(string(got), second) {
		t.Fatalf("env file lacks reused dir: %q", got)
	}
}

func TestStartSweepsDeadStaleSessions(t *testing.T) {
	f := newFixture(t)
	old := Start(f.env, "old")
	dead := f.env
	dead.Pid = 1111
	deadDir := Start(dead, "dead-old")
	stale := time.Now().Add(-2 * time.Hour)
	for _, id := range []string{"old", "dead-old"} {
		_ = os.Chtimes(f.ledgerPath(id), stale, stale)
	}
	// "old" is owned by a live pid, "dead-old" by a dead one.
	Start(f.env, "new")
	if _, err := os.Stat(deadDir); !os.IsNotExist(err) {
		t.Fatalf("dead stale scratch kept: %v", err)
	}
	if _, err := os.Stat(f.ledgerPath("dead-old")); !os.IsNotExist(err) {
		t.Fatal("dead stale ledger kept")
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatalf("live session scratch removed: %v", err)
	}
}

func TestSweepKeepsRecentDeadAndChangedTokenIsDead(t *testing.T) {
	f := newFixture(t)
	dead := f.env
	dead.Pid = 1111
	recent := Start(dead, "recent")
	if Start(f.env, "new") == "" {
		t.Fatal("no scratch")
	}
	if _, err := os.Stat(recent); err != nil {
		t.Fatalf("recent dead scratch removed within grace: %v", err)
	}
	// pid 4242 is alive but its start token changed: pid reuse.
	reused := f.env
	reused.Pid = 4242
	dir := Start(reused, "reused")
	_ = os.Chtimes(f.ledgerPath("reused"), time.Now().Add(-2*time.Hour), time.Now().Add(-2*time.Hour))
	f.env.StartToken = func(int) string { return "other" }
	Start(f.env, "newer")
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("pid-reuse scratch kept: %v", err)
	}
}

func TestSweepRefusesUnsafeScratch(t *testing.T) {
	f := newFixture(t)
	outside := t.TempDir()
	target := filepath.Join(t.TempDir(), "precious")
	_ = os.Mkdir(target, 0o700)
	symlink := filepath.Join(f.tmp, "lshAAAAAA")
	_ = os.Symlink(target, symlink)
	badName := filepath.Join(f.tmp, "notscratch")
	_ = os.Mkdir(badName, 0o700)
	elsewhere := filepath.Join(outside, "lshBBBBBB")
	_ = os.Mkdir(elsewhere, 0o700)
	for id, dir := range map[string]string{"sym": symlink, "name": badName, "root": elsewhere} {
		writeLedger(f, id, dir, "gone")
	}
	Start(f.env, "new")
	for _, p := range []string{symlink, target, badName, elsewhere} {
		if _, err := os.Lstat(p); err != nil {
			t.Fatalf("unsafe path %s removed: %v", p, err)
		}
	}
}

func writeLedger(f *fixture, id, dir, tok string) {
	l := Ledger{SessionID: id, Pid: 999999, StartToken: tok, TempRoot: f.tmp, ScratchDir: dir}
	if err := writeLedgerFile(f.ledgerPath(id), l); err != nil {
		f.t.Fatal(err)
	}
	old := time.Now().Add(-3 * time.Hour)
	_ = os.Chtimes(f.ledgerPath(id), old, old)
}

func TestEndRemovesScratchAndLedger(t *testing.T) {
	f := newFixture(t)
	dir := Start(f.env, "sess-1")
	_ = os.WriteFile(filepath.Join(dir, "x"), []byte("x"), 0o600)
	End(f.env, "sess-1")
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("scratch kept: %v", err)
	}
	if _, err := os.Stat(f.ledgerPath("sess-1")); !os.IsNotExist(err) {
		t.Fatal("ledger kept")
	}
	End(f.env, "never-started") // no ledger: no panic, no effect
}

// A ledger may name its own temp root; only the current temp root is trusted.
func TestSweepAndEndRefuseForeignTempRoot(t *testing.T) {
	f := newFixture(t)
	foreign, _ := filepath.EvalSymlinks(t.TempDir())
	victims := map[string]string{}
	for _, id := range []string{"forged", "self"} {
		dir := filepath.Join(foreign, "lsh"+map[string]string{"forged": "VICTIM", "self": "SELFXX"}[id])
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(dir, "keep"), []byte("x"), 0o600)
		l := Ledger{SessionID: id, Pid: 999999, StartToken: "gone", TempRoot: foreign, ScratchDir: dir}
		if err := writeLedgerFile(f.ledgerPath(id), l); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-3 * time.Hour)
		_ = os.Chtimes(f.ledgerPath(id), old, old)
		victims[id] = dir
	}
	Start(f.env, "new")
	End(f.env, "self")
	for id, dir := range victims {
		if _, err := os.Stat(filepath.Join(dir, "keep")); err != nil {
			t.Fatalf("%s: scratch under a foreign temp root removed: %v", id, err)
		}
	}
}
