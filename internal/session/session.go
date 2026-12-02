// Package session keeps a private per-session scratch directory for Claude Code
// sessions: created at SessionStart, exported as TMPDIR, removed at SessionEnd
// or swept once its owner process is gone. Every operation fails silent.
package session

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

const grace = time.Hour

var (
	scratchName = regexp.MustCompile(`^lsh[A-Za-z0-9]{6}$`)
	safeID      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
)

// Ledger records one session's scratch so a later session can sweep it.
type Ledger struct {
	SessionID  string `json:"session_id"`
	Pid        int    `json:"pid"`
	StartToken string `json:"start_token,omitempty"`
	TempRoot   string `json:"temp_root"`
	ScratchDir string `json:"scratch_dir"`
}

// Env carries the process facts; tests replace the probes.
type Env struct {
	Home, TempDir, EnvFile string
	Pid                    int
	Now                    func() time.Time
	Alive                  func(pid int) bool
	StartToken             func(pid int) string
}

// DefaultEnv reads the hook process environment; Pid is the hook's parent (the Claude Code process).
func DefaultEnv() Env {
	home, _ := os.UserHomeDir()
	return Env{Home: home, TempDir: os.TempDir(), EnvFile: os.Getenv("CLAUDE_ENV_FILE"), Pid: os.Getppid(),
		Now: time.Now, Alive: processAlive, StartToken: processStartToken}
}

func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// processStartToken is compared for equality only; empty when unreadable.
func processStartToken(pid int) string {
	cmd := exec.Command("ps", "-o", "lstart=", "-p", fmt.Sprint(pid))
	cmd.Env = append(os.Environ(), "LC_ALL=C", "TZ=UTC")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (e Env) ledgerDir() string { return filepath.Join(e.Home, ".lsh", "scratch") }

func (e Env) ledgerPath(id string) string { return filepath.Join(e.ledgerDir(), id+".json") }

func writeLedgerFile(path string, l Ledger) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(l)
	if err != nil {
		return err
	}
	_, err = filemerge.WriteFileAtomic(path, append(data, '\n'), 0o600)
	if err == nil {
		err = os.Chmod(path, 0o600)
	}
	return err
}

func readLedger(path string) (Ledger, bool) {
	var l Ledger
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &l) != nil {
		return Ledger{}, false
	}
	return l, true
}

// live: the owner still runs and is the same process that started the session.
func (e Env) live(l Ledger) bool {
	if !e.Alive(l.Pid) {
		return false
	}
	if now := e.StartToken(l.Pid); l.StartToken != "" && now != "" && now != l.StartToken {
		return false
	}
	return true
}

// refusal says why a ledger's scratch is not ours to remove; "absent" when gone, "" when removable.
// The ledger is user-writable, so its recorded temp root must also be the current one.
func (e Env) refusal(l Ledger) string {
	dir, root := l.ScratchDir, l.TempRoot
	if dir == "" || !filepath.IsAbs(dir) || !scratchName.MatchString(filepath.Base(dir)) {
		return "name"
	}
	current, err := filepath.EvalSymlinks(e.TempDir)
	if err != nil || root == "" || root != current || filepath.Dir(dir) != root {
		return "root"
	}
	st, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return "absent"
	}
	if err != nil || st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return "type"
	}
	if real, err := filepath.EvalSymlinks(dir); err != nil || real != dir {
		return "moved"
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); ok && int(sys.Uid) != os.Getuid() {
		return "owner"
	}
	return ""
}

// removeScratch removes the scratch only when no refusal applies.
func (e Env) removeScratch(l Ledger) {
	if e.refusal(l) == "" {
		_ = os.RemoveAll(l.ScratchDir)
	}
}

func randomName() (string, error) {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return "lsh" + string(b), nil
}

func createScratch(base string) (path, real string) {
	if !filepath.IsAbs(base) {
		return "", ""
	}
	for i := 0; i < 5; i++ {
		name, err := randomName()
		if err != nil {
			return "", ""
		}
		path = filepath.Join(base, name)
		if err := os.Mkdir(path, 0o700); err != nil {
			if os.IsExist(err) {
				continue
			}
			return "", ""
		}
		real, err = filepath.EvalSymlinks(path)
		if err != nil {
			_ = os.Remove(path)
			return "", ""
		}
		return path, real
	}
	return "", ""
}

// Start creates (or reuses) the session scratch, exports TMPDIR through the env
// file, records the ledger and sweeps ended sessions. It returns the scratch
// path, or "" when nothing was set up.
func Start(e Env, id string) string {
	if !safeID.MatchString(id) || e.Home == "" {
		return ""
	}
	prev, hadPrev := readLedger(e.ledgerPath(id))
	dir := ""
	if hadPrev && e.live(prev) && e.refusal(prev) == "" {
		dir = prev.ScratchDir
	} else {
		if hadPrev {
			e.removeScratch(prev)
		}
		root, err := filepath.EvalSymlinks(e.TempDir)
		if err != nil {
			return ""
		}
		path, real := createScratch(root)
		if path == "" {
			return ""
		}
		l := Ledger{SessionID: id, Pid: e.Pid, StartToken: e.StartToken(e.Pid), TempRoot: root, ScratchDir: real}
		if writeLedgerFile(e.ledgerPath(id), l) != nil {
			_ = os.RemoveAll(path)
			return ""
		}
		dir = path
	}
	if e.EnvFile != "" {
		appendEnv(e.EnvFile, dir)
	}
	e.sweep(id)
	return dir
}

func appendEnv(file, dir string) {
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "export TMPDIR='%s'\n", strings.ReplaceAll(dir, "'", `'\''`))
}

// sweep removes the scratch and ledger of other sessions whose owner is gone
// and whose ledger is older than the grace period.
func (e Env) sweep(self string) {
	entries, err := os.ReadDir(e.ledgerDir())
	if err != nil {
		return
	}
	for _, ent := range entries {
		id := strings.TrimSuffix(ent.Name(), ".json")
		if id == self || id == ent.Name() || !safeID.MatchString(id) {
			continue
		}
		path := e.ledgerPath(id)
		l, ok := readLedger(path)
		st, err := os.Lstat(path)
		if !ok || err != nil || e.live(l) || e.Now().Sub(st.ModTime()) < grace {
			continue
		}
		e.removeScratch(l)
		_ = os.Remove(path)
	}
}

// End removes this session's scratch and ledger.
func End(e Env, id string) {
	if !safeID.MatchString(id) || e.Home == "" {
		return
	}
	if l, ok := readLedger(e.ledgerPath(id)); ok {
		e.removeScratch(l)
	}
	_ = os.Remove(e.ledgerPath(id))
}
