// Package session gives every Claude Code session a private scratch
// directory under the system temp root. Start creates it and records it in a
// per-session ledger; End removes both. Every operation fails silently: a
// hook must never break the session it runs in.
//
// The package deletes directories, and the ledger that names them is a
// user-writable file, so a recorded directory is removed only after it is
// proven to be one this package created (see removable).
package session

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

const (
	ledgerSuffix   = ".json"
	scratchPrefix  = "lsh"
	scratchSuffix  = 6
	createAttempts = 5
	// sweepGrace protects the ledger of a session whose owner looks dead but
	// may only be restarting.
	sweepGrace = time.Hour
	alphabet   = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
)

var (
	scratchName = regexp.MustCompile(`^lsh[A-Za-z0-9]{6}$`)
	sessionName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
)

// Ledger records which scratch directory belongs to a session and which
// process owned the session when it was created.
type Ledger struct {
	SessionID  string `json:"session_id"`
	Pid        int    `json:"pid"`
	StartToken string `json:"start_token,omitempty"`
	TempRoot   string `json:"temp_root"`
	ScratchDir string `json:"scratch_dir"`
}

// Env is everything Start and End take from the outside world. The three
// function fields must be set.
type Env struct {
	Home, TempDir, EnvFile string
	Pid                    int
	Now                    func() time.Time
	Alive                  func(pid int) bool
	StartToken             func(pid int) string
}

// DefaultEnv describes the real process environment of a session hook. Pid is
// the hook's parent, which is the Claude Code process.
func DefaultEnv() Env {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	return Env{
		Home:       home,
		TempDir:    os.TempDir(),
		EnvFile:    os.Getenv("CLAUDE_ENV_FILE"),
		Pid:        os.Getppid(),
		Now:        time.Now,
		Alive:      processAlive,
		StartToken: processStartToken,
	}
}

// processAlive probes pid with signal 0. A process owned by someone else
// answers "not permitted", which still proves that it exists.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// processStartToken returns the start time of pid as ps prints it. Locale and
// zone are fixed so two readings of the same process compare equal.
func processStartToken(pid int) string {
	cmd := exec.Command("ps", "-o", "lstart=", "-p", strconv.Itoa(pid))
	cmd.Env = append(os.Environ(), "LC_ALL=C", "TZ=UTC")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Start returns the scratch directory of session id, creating it unless a
// live owner already has one, exports it as TMPDIR through the env file, and
// sweeps the scratch of dead sessions. It returns "" on any failure.
func Start(e Env, id string) string {
	if !e.accepts(id) {
		return ""
	}
	previous, known := readLedger(e.ledgerFile(id))
	dir := ""
	if known && e.ownerLive(previous) && e.removable(previous) {
		dir = previous.ScratchDir
	} else {
		if known {
			e.removeScratch(previous)
		}
		dir = e.create(id)
	}
	if dir == "" {
		return ""
	}
	e.exportTempDir(dir)
	e.sweep(id)
	return dir
}

// End removes the scratch directory and the ledger of session id. It does
// not check who owns the session.
func End(e Env, id string) {
	if !e.accepts(id) {
		return
	}
	path := e.ledgerFile(id)
	if ledger, ok := readLedger(path); ok {
		e.removeScratch(ledger)
	}
	_ = os.Remove(path)
}

func (e Env) accepts(id string) bool {
	return e.Home != "" && sessionName.MatchString(id)
}

func (e Env) ledgerDir() string {
	return filepath.Join(e.Home, ".lsh", "scratch")
}

func (e Env) ledgerFile(id string) string {
	return filepath.Join(e.ledgerDir(), id+ledgerSuffix)
}

// ownerLive reports whether the process recorded in the ledger still runs.
// A live pid with a different start token is another process that got the
// same pid; a token missing on either side proves nothing and counts as live.
func (e Env) ownerLive(l Ledger) bool {
	if !e.Alive(l.Pid) {
		return false
	}
	current := e.StartToken(l.Pid)
	return l.StartToken == "" || current == "" || l.StartToken == current
}

// removable reports whether the scratch recorded in l exists and is provably
// a directory this package created under the current temp root: right name,
// directly under the resolved root the ledger also names, a real directory
// reached through no symlink, and owned by the current user.
func (e Env) removable(l Ledger) bool {
	dir := l.ScratchDir
	if dir == "" || !filepath.IsAbs(dir) || !scratchName.MatchString(filepath.Base(dir)) {
		return false
	}
	root, err := filepath.EvalSymlinks(e.TempDir)
	if err != nil || l.TempRoot == "" || l.TempRoot != root || filepath.Dir(dir) != l.TempRoot {
		return false
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		// Lstat does not follow links, so a symlink is not a directory here.
		return false
	}
	if resolved, err := filepath.EvalSymlinks(dir); err != nil || resolved != dir {
		return false
	}
	return ownedByCurrentUser(info)
}

func ownedByCurrentUser(info fs.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int(stat.Uid) == os.Getuid()
}

// removeScratch deletes the recorded scratch when removable allows it. A
// refused directory is simply kept.
func (e Env) removeScratch(l Ledger) {
	if e.removable(l) {
		_ = os.RemoveAll(l.ScratchDir)
	}
}

// create makes a new scratch directory and its ledger. The directory does not
// outlive a failure to record it, because nothing would ever remove it.
func (e Env) create(id string) string {
	root, err := filepath.EvalSymlinks(e.TempDir)
	if err != nil || !filepath.IsAbs(root) {
		return ""
	}
	dir := makeScratchDir(root)
	if dir == "" {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		_ = os.Remove(dir)
		return ""
	}
	ledger := Ledger{
		SessionID:  id,
		Pid:        e.Pid,
		StartToken: e.StartToken(e.Pid),
		TempRoot:   root,
		ScratchDir: resolved,
	}
	if err := writeLedgerFile(e.ledgerFile(id), ledger); err != nil {
		_ = os.Remove(dir)
		return ""
	}
	return dir
}

// makeScratchDir creates root/lshXXXXXX with a random suffix, trying again
// only when the name is taken.
func makeScratchDir(root string) string {
	for attempt := 0; attempt < createAttempts; attempt++ {
		suffix, err := randomSuffix()
		if err != nil {
			return ""
		}
		dir := filepath.Join(root, scratchPrefix+suffix)
		err = os.Mkdir(dir, 0o700)
		if err == nil {
			return dir
		}
		if !errors.Is(err, fs.ErrExist) {
			return ""
		}
	}
	return ""
}

func randomSuffix() (string, error) {
	raw := make([]byte, scratchSuffix)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	for i, b := range raw {
		raw[i] = alphabet[int(b)%len(alphabet)]
	}
	return string(raw), nil
}

// exportTempDir appends the TMPDIR export to the hook's env file. Failing to
// do so costs the session its private TMPDIR but not its scratch.
func (e Env) exportTempDir(dir string) {
	if e.EnvFile == "" {
		return
	}
	file, err := os.OpenFile(e.EnvFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer file.Close()
	quoted := strings.ReplaceAll(dir, "'", `'\''`)
	_, _ = file.WriteString("export TMPDIR='" + quoted + "'\n")
}

// sweep cleans up after sessions other than current that ended without
// calling End: their owner is dead and their ledger is at least an hour old.
func (e Env) sweep(current string) {
	entries, err := os.ReadDir(e.ledgerDir())
	if err != nil {
		return
	}
	for _, entry := range entries {
		id, isLedger := strings.CutSuffix(entry.Name(), ledgerSuffix)
		if !isLedger || id == current || !sessionName.MatchString(id) {
			continue
		}
		e.sweepLedger(filepath.Join(e.ledgerDir(), entry.Name()))
	}
}

func (e Env) sweepLedger(path string) {
	ledger, ok := readLedger(path)
	if !ok {
		return
	}
	info, err := os.Lstat(path)
	if err != nil || e.ownerLive(ledger) || e.Now().Sub(info.ModTime()) < sweepGrace {
		return
	}
	e.removeScratch(ledger)
	_ = os.Remove(path)
}

func readLedger(path string) (Ledger, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Ledger{}, false
	}
	var ledger Ledger
	if err := json.Unmarshal(data, &ledger); err != nil {
		return Ledger{}, false
	}
	return ledger, true
}

// writeLedgerFile stores l at path as one JSON line, creating the private
// parent directory when needed and leaving the file at mode 0600.
func writeLedgerFile(path string, l Ledger) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	var encoded bytes.Buffer
	if err := json.NewEncoder(&encoded).Encode(l); err != nil {
		return err
	}
	if _, err := filemerge.WriteFileAtomic(path, encoded.Bytes(), 0o600); err != nil {
		return err
	}
	// The atomic write keeps the mode of a file that already existed.
	return os.Chmod(path, 0o600)
}
