package reviewtransaction

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Characterization tests for unit T13 (docs/specs/go/reviewtransaction-t13.md):
// store_lock.go, store_lock_unix.go, store_reset.go, secure_open.go,
// secure_open_unix.go, secure_open_directory_darwin.go,
// secure_open_leaf_darwin.go.

func contractT13Err(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func contractT13Same(t *testing.T, label, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s:\n got: %s\nwant: %s", label, got, want)
	}
}

// contractT13ShortTimeout shortens the bounded maintenance wait; serial only.
func contractT13ShortTimeout(t *testing.T, timeout time.Duration) {
	t.Helper()
	previous := maintenanceLockTimeout
	maintenanceLockTimeout = timeout
	t.Cleanup(func() { maintenanceLockTimeout = previous })
}

// contractT13SecondHandle opens another open-file description of path, so
// flock sees it as a different holder even inside this process.
func contractT13SecondHandle(t *testing.T, path string) *os.File {
	t.Helper()
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	return file
}

func contractT13ReadFile(t *testing.T, path string) string {
	t.Helper()
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}

func contractT13FDIs(t *testing.T, fd int, path string) bool {
	t.Helper()
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		t.Fatal(err)
	}
	var want unix.Stat_t
	if err := unix.Stat(path, &want); err != nil {
		t.Fatal(err)
	}
	return st.Dev == want.Dev && st.Ino == want.Ino
}

func TestContractT13Constants(t *testing.T) {
	contractT13Same(t, "storeLockSchema", storeLockSchema, "lsh.review-store-lock/v1")
	contractT13Same(t, "StoreResetReportSchema", StoreResetReportSchema, "lsh.review-store-reset/v1")
	contractT13Same(t, "StoreResetPreview", StoreResetPreview, "preview")
	contractT13Same(t, "StoreResetApplied", StoreResetApplied, "reset")
	contractT13Same(t, "storeResetStagingPrefix", storeResetStagingPrefix, ".store-reset-")
	if maintenanceLockTimeout != 2*time.Second {
		t.Errorf("maintenanceLockTimeout = %v", maintenanceLockTimeout)
	}
	if storeResetIdentitySlack != 8*time.Second || storeResetLockTimeout != 10*time.Second {
		t.Errorf("store reset timeouts = %v, %v", storeResetIdentitySlack, storeResetLockTimeout)
	}
	if maintenanceShared != false || maintenanceExclusive != true {
		t.Error("maintenance lock modes changed")
	}
	if darwinOSearch != 0x40100000 || unix.O_DIRECTORY != 0x100000 {
		t.Errorf("darwinOSearch = %#x", darwinOSearch)
	}
	if secureDirectoryOpenFlags() != 0x40000000|unix.O_DIRECTORY|unix.O_CLOEXEC {
		t.Errorf("secureDirectoryOpenFlags = %#x", secureDirectoryOpenFlags())
	}
	if secureOpenLocalStoreLockBeforeOpen != nil {
		t.Error("the pre-open hook must be nil in production")
	}
	if reflect.ValueOf(storeResetRename).Pointer() != reflect.ValueOf(os.Rename).Pointer() ||
		reflect.ValueOf(storeResetRemoveTree).Pointer() != reflect.ValueOf(os.RemoveAll).Pointer() ||
		reflect.ValueOf(storeResetAcquireLease).Pointer() != reflect.ValueOf(AcquireReviewMaintenanceExclusive).Pointer() {
		t.Error("store reset seams no longer default to production functions")
	}
}

func TestContractT13ErrorTexts(t *testing.T) {
	contractT13Same(t, "timeout sentinel", ErrAuthorityLockTimeout.Error(), "authority lock acquisition timed out")
	contractT13Same(t, "cancel sentinel", ErrAuthorityLockCancelled.Error(), "authority lock acquisition cancelled")
	contractT13Same(t, "contended sentinel", ErrStoreLockContended.Error(), "authoritative review store advisory lock is held")

	timeout := &AuthorityLockTimeoutError{Timeout: 1500 * time.Millisecond}
	contractT13Same(t, "timeout", timeout.Error(), "authority lock acquisition timed out after 1.5s")
	if !errors.Is(timeout, ErrAuthorityLockTimeout) || timeout.Unwrap() != ErrAuthorityLockTimeout {
		t.Error("timeout chain")
	}

	bare := &AuthorityLockCancelledError{}
	contractT13Same(t, "cancel bare", bare.Error(), "authority lock acquisition cancelled")
	if got := bare.Unwrap(); len(got) != 1 || got[0] != ErrAuthorityLockCancelled {
		t.Errorf("bare unwrap = %v", got)
	}
	caused := &AuthorityLockCancelledError{Cause: context.DeadlineExceeded}
	contractT13Same(t, "cancel caused", caused.Error(), "authority lock acquisition cancelled: context deadline exceeded")
	if !errors.Is(caused, ErrAuthorityLockCancelled) || !errors.Is(caused, context.DeadlineExceeded) {
		t.Error("cancel chain")
	}

	busy := error(storeLockBusyError{})
	contractT13Same(t, "busy", busy.Error(), "review transaction changed concurrently: authoritative review store advisory lock is held; persisted PID and host metadata are not current-holder proof")
	if got := (storeLockBusyError{}).Unwrap(); len(got) != 2 || got[0] != ErrStoreLockContended || got[1] != ErrConcurrentUpdate {
		t.Errorf("busy unwrap = %v", got)
	}

	var nilPre *StoreLockPreAcquisitionError
	contractT13Same(t, "nil pre", nilPre.Error(), "review store lock could not be acquired")
	if nilPre.Unwrap() != nil {
		t.Error("nil pre unwrap")
	}
	contractT13Same(t, "empty pre", (&StoreLockPreAcquisitionError{}).Error(), "review store lock could not be acquired")
	pre := &StoreLockPreAcquisitionError{Err: syscall.ENOTDIR}
	contractT13Same(t, "pre", pre.Error(), "review store lock could not be acquired: not a directory")
	if !errors.Is(pre, syscall.ENOTDIR) {
		t.Error("pre chain")
	}

	inFlight := &StoreResetInFlightError{Repository: "/r", Lineages: []StoreResetLineage{
		{LineageID: "a", State: StateReviewing}, {LineageID: "b", Unreadable: "state record does not parse"},
	}}
	contractT13Same(t, "in flight", inFlight.Error(), "review store reset refused: 2 review(s) have not reached a terminal state: a (reviewing), b (unreadable: state record does not parse); finish or abandon them, or run `lsh review store-reset --cwd /r --confirm --include-in-flight` to remove them anyway")

	contractT13Same(t, "incomplete residue only", (&StoreResetIncompleteError{Residue: "/s"}).Error(),
		"review store reset removed every category but could not delete its staging directory /s; the bytes are not reclaimed until it is removed")
	skipped := []StoreResetEntry{{Name: "x", Skipped: "boom"}, {Name: "y", Skipped: "bang"}}
	contractT13Same(t, "incomplete", (&StoreResetIncompleteError{Skipped: skipped}).Error(),
		"review store reset was incomplete: x (boom); y (bang)")
	contractT13Same(t, "incomplete parked", (&StoreResetIncompleteError{Skipped: skipped, Residue: "/s"}).Error(),
		"review store reset was incomplete: x (boom); y (bang); state this run moved aside is parked in /s")
	contractT13Same(t, "incomplete empty", (&StoreResetIncompleteError{}).Error(), "review store reset was incomplete: ")

	contractT13Same(t, "skip reason", storeResetSkipReason(errors.New("move"), nil), "move")
	contractT13Same(t, "skip reason restore", storeResetSkipReason(errors.New("move"), errors.New("back")),
		"move; and the worktree administrative directories moved aside for it could not be restored: back")
}

func TestContractT13LockFileOwnerPayload(t *testing.T) {
	dir := canonicalTempDir(t)
	path := filepath.Join(dir, "LOCK")
	if err := os.WriteFile(path, []byte(strings.Repeat("stale-owner ", 64)), 0o640); err != nil {
		t.Fatal(err)
	}
	lock, err := acquireLocalStoreLock(path)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.release()
	payload := contractT13ReadFile(t, path)
	pattern := regexp.MustCompile(`^\{"schema":"lsh\.review-store-lock/v1","owner_id":"[0-9a-f]{32}","pid":[0-9]+,"host":"[^"]*","acquired_at":"[0-9T:.\-]+Z"\}\n$`)
	if !pattern.MatchString(payload) {
		t.Fatalf("lock payload = %q", payload)
	}
	var decoded storeLockOwner
	if err := json.Unmarshal([]byte(payload), &decoded); err != nil {
		t.Fatal(err)
	}
	host, hostErr := os.Hostname()
	if hostErr != nil {
		host = "unknown"
	}
	if decoded.PID != os.Getpid() || decoded.Host != host || decoded.Schema != storeLockSchema ||
		decoded.OwnerID != lock.owner.OwnerID || !decoded.AcquiredAt.Equal(lock.owner.AcquiredAt) ||
		decoded.AcquiredAt.Location() != time.UTC || time.Since(decoded.AcquiredAt) > time.Minute {
		t.Fatalf("decoded owner = %#v, held owner = %#v", decoded, lock.owner)
	}
	if lock.maintenance != nil {
		t.Fatal("a local lock must not take a maintenance lease")
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("existing lock mode changed: %v %v", info.Mode(), err)
	}

	again, err := newStoreLockOwner()
	if err != nil || again.OwnerID == decoded.OwnerID {
		t.Fatalf("owner ids must be fresh per acquisition: %v", err)
	}
	if got, _ := json.Marshal(storeLockOwner{Schema: "s", OwnerID: "o", PID: 1, Host: "h", AcquiredAt: time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC)}); string(got) !=
		`{"schema":"s","owner_id":"o","pid":1,"host":"h","acquired_at":"2026-01-02T03:04:05.000000006Z"}` {
		t.Fatalf("owner JSON = %s", got)
	}
}

func TestContractT13LocalLockContentionAndRelease(t *testing.T) {
	dir := canonicalTempDir(t)
	path := filepath.Join(dir, "nested", "store", "LOCK")
	first, err := acquireLocalStoreLock(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600&^contractT13Umask() {
		t.Fatalf("created lock mode = %v %v", info.Mode(), err)
	}
	held := contractT13ReadFile(t, path)

	_, err = acquireLocalStoreLock(path)
	var busy storeLockBusyError
	var pre *StoreLockPreAcquisitionError
	if !errors.As(err, &busy) || errors.As(err, &pre) || !errors.Is(err, ErrStoreLockContended) || !errors.Is(err, ErrConcurrentUpdate) {
		t.Fatalf("contended = %T %v", err, err)
	}
	if got := contractT13ReadFile(t, path); got != held {
		t.Fatal("a refused contender rewrote the owner payload")
	}

	other := contractT13SecondHandle(t, path)
	if locked, err := tryLockFileMode(other, false); locked || err != nil {
		t.Fatalf("shared probe while exclusive = %v %v", locked, err)
	}
	if err := first.release(); err != nil {
		t.Fatal(err)
	}
	if first.file != nil {
		t.Fatal("release must drop the file")
	}
	if got := contractT13ReadFile(t, path); got != "" {
		t.Fatalf("released payload = %q", got)
	}
	if err := first.release(); err != nil {
		t.Fatalf("second release = %v", err)
	}
	var nilLock *storeLock
	if err := nilLock.release(); err != nil {
		t.Fatal(err)
	}
	if locked, err := tryLockFile(other); !locked || err != nil {
		t.Fatalf("exclusive after release = %v %v", locked, err)
	}
	if err := unlockFile(other); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("release must not delete the lock file")
	}
}

func contractT13Umask() os.FileMode {
	mask := syscall.Umask(0)
	syscall.Umask(mask)
	return os.FileMode(mask)
}

func TestContractT13FlockPrimitives(t *testing.T) {
	path := filepath.Join(canonicalTempDir(t), "probe")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	a, b := contractT13SecondHandle(t, path), contractT13SecondHandle(t, path)
	if ok, err := tryLockFileMode(a, false); !ok || err != nil {
		t.Fatal("first shared", ok, err)
	}
	if ok, err := tryLockFileMode(b, false); !ok || err != nil {
		t.Fatal("second shared", ok, err)
	}
	if ok, err := tryLockFile(contractT13SecondHandle(t, path)); ok || err != nil {
		t.Fatal("exclusive while shared must be busy without error", ok, err)
	}
	if err := unlockFile(a); err != nil {
		t.Fatal(err)
	}
	if err := unlockFile(b); err != nil {
		t.Fatal(err)
	}
	if err := unlockFile(b); err != nil {
		t.Fatalf("unlocking an unlocked handle = %v", err)
	}
	if ok, err := tryLockFile(a); !ok || err != nil {
		t.Fatal("exclusive after unlock", ok, err)
	}
	if ok, err := tryLockFile(a); !ok || err != nil {
		t.Fatal("relocking the same handle is not contention", ok, err)
	}
	closed := contractT13SecondHandle(t, path)
	_ = closed.Close()
	if ok, err := tryLockFile(closed); ok || !errors.Is(err, syscall.EBADF) {
		t.Fatalf("closed handle = %v %v, want EBADF", ok, err)
	}
	if err := unlockFile(closed); !errors.Is(err, syscall.EBADF) {
		t.Fatalf("unlock closed = %v", err)
	}
}

func TestContractT13LocalLockPreAcquisitionFailures(t *testing.T) {
	dir := canonicalTempDir(t)
	blocker := filepath.Join(dir, "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := acquireLocalStoreLock(filepath.Join(blocker, "sub", "LOCK"))
	var pre *StoreLockPreAcquisitionError
	var pathErr *fs.PathError
	if !errors.As(err, &pre) || !errors.As(err, &pathErr) || !errors.Is(err, syscall.ENOTDIR) {
		t.Fatalf("mkdir failure = %T %v", err, err)
	}

	leafDir := filepath.Join(dir, "dirleaf")
	if err := os.Mkdir(leafDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = acquireLocalStoreLock(leafDir)
	if !errors.As(err, &pre) || !errors.Is(err, syscall.EISDIR) {
		t.Fatalf("directory leaf = %v", err)
	}
	if err != nil && errors.As(err, &pathErr) {
		t.Fatalf("secure open errors are bare errno values, got %T", errors.Unwrap(err))
	}

	fifo := filepath.Join(dir, "fifo")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = acquireLocalStoreLock(fifo)
	if !errors.As(err, &pre) || pre.Err.Error() != fmt.Sprintf("review store lock %q is not a regular file", fifo) {
		t.Fatalf("fifo = %v", err)
	}

	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "linklock")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	_, err = acquireLocalStoreLock(link)
	if !errors.As(err, &pre) || !errors.Is(err, syscall.ELOOP) {
		t.Fatalf("symlink leaf = %v", err)
	}

	realDir := filepath.Join(dir, "real")
	if err := os.Mkdir(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realDir, filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	_, err = acquireLocalStoreLock(filepath.Join(dir, "alias", "LOCK"))
	if !errors.As(err, &pre) || !errors.Is(err, syscall.ENOTDIR) {
		t.Fatalf("symlinked component = %v", err)
	}
	if _, statErr := os.Lstat(filepath.Join(realDir, "LOCK")); !os.IsNotExist(statErr) {
		t.Fatal("a refused walk created the lock behind the symlink")
	}
	if contractT13ReadFile(t, target) != "keep" {
		t.Fatal("symlink target changed")
	}
}

func TestContractT13SecureOpenLockParent(t *testing.T) {
	dir := canonicalTempDir(t)
	deep := filepath.Join(dir, "a", "b")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}

	fd, err := secureOpenLockParent("/", deep)
	if err != nil {
		t.Fatal(err)
	}
	if !contractT13FDIs(t, fd, deep) {
		t.Fatal("root-anchored walk must return the named directory itself")
	}
	if flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0); err != nil || flags&unix.FD_CLOEXEC == 0 {
		t.Fatalf("walk descriptor not close-on-exec: %v %v", flags, err)
	}
	_ = unix.Close(fd)

	fd, err = secureOpenLockParent(deep, deep)
	if err != nil || !contractT13FDIs(t, fd, deep) {
		t.Fatalf("path equal to root = %v", err)
	}
	_ = unix.Close(fd)

	// The anchor itself is opened without O_NOFOLLOW, so a symlinked root is followed.
	anchorLink := filepath.Join(dir, "anchor-link")
	if err := os.Symlink(filepath.Join(dir, "a"), anchorLink); err != nil {
		t.Fatal(err)
	}
	fd, err = secureOpenLockParent(anchorLink, filepath.Join(anchorLink, "b"))
	if err != nil || !contractT13FDIs(t, fd, deep) {
		t.Fatalf("symlinked anchor = %v", err)
	}
	_ = unix.Close(fd)

	// A path that is not under root is walked from "/" exactly as spelled.
	fd, err = secureOpenLockParent(filepath.Join(dir, "a", "b"), filepath.Join(dir, "a"))
	if err != nil || !contractT13FDIs(t, fd, filepath.Join(dir, "a")) {
		t.Fatalf("fallback walk = %v", err)
	}
	_ = unix.Close(fd)
	relative := strings.TrimPrefix(deep, "/")
	fd, err = secureOpenLockParent(dir, relative)
	if err != nil || !contractT13FDIs(t, fd, deep) {
		t.Fatalf("relative path walked from / = %v", err)
	}
	_ = unix.Close(fd)

	if fd, err := secureOpenLockParent(dir, filepath.Join(dir, "missing", "x")); fd != -1 || !errors.Is(err, syscall.ENOENT) {
		t.Fatalf("missing component = %d %v", fd, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plain"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if fd, err := secureOpenLockParent(dir, filepath.Join(dir, "plain")); fd != -1 || !errors.Is(err, syscall.ENOTDIR) {
		t.Fatalf("file component = %d %v", fd, err)
	}
	if fd, err := secureOpenLockParent(dir, anchorLink); fd != -1 || !errors.Is(err, syscall.ENOTDIR) {
		t.Fatalf("symlinked component = %d %v", fd, err)
	}
	if fd, err := secureOpenLockParent(filepath.Join(dir, "nope"), filepath.Join(dir, "nope")); fd != -1 || !errors.Is(err, syscall.ENOENT) {
		t.Fatalf("missing anchor = %d %v", fd, err)
	}
}

func TestContractT13SecureOpenLocalStoreLock(t *testing.T) {
	dir := canonicalTempDir(t)
	spelled := dir + "/./LOCK"
	var hooked []string
	secureOpenLocalStoreLockBeforeOpen = func(path string) { hooked = append(hooked, path) }
	t.Cleanup(func() { secureOpenLocalStoreLockBeforeOpen = nil })
	file, err := secureOpenLocalStoreLock(spelled)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if file.Name() != spelled || !reflect.DeepEqual(hooked, []string{spelled}) {
		t.Fatalf("name = %q hook = %v", file.Name(), hooked)
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != 0 {
		t.Fatalf("opened lock = %v %v", info, err)
	}
	if !contractT13FDIs(t, int(file.Fd()), filepath.Join(dir, "LOCK")) {
		t.Fatal("wrong file opened")
	}
	if flags, err := unix.FcntlInt(file.Fd(), unix.F_GETFL, 0); err != nil || flags&unix.O_ACCMODE != unix.O_RDWR {
		t.Fatalf("access mode = %#x %v", flags, err)
	}
}

func TestContractT13LockRootDerivation(t *testing.T) {
	cases := []struct {
		path, maintenance, root string
		ok                      bool
		err                     string
	}{
		{path: "/c/lsh/review-transactions/v2/x/LOCK", maintenance: "/c/lsh/REVIEW-MAINTENANCE.lock", root: "/c", ok: true},
		{path: "/c/lsh/review-transactions/LOCK", maintenance: "/c/lsh/REVIEW-MAINTENANCE.lock", root: "/c", ok: true},
		{path: "/c/lsh/review-transactions/../review-transactions/a/LOCK", maintenance: "/c/lsh/REVIEW-MAINTENANCE.lock", root: "/c", ok: true},
		{path: "/c/lsh/review-transactions", maintenance: "", ok: false},
		{path: "/c/other/review-transactions/LOCK", maintenance: "", ok: false},
		{path: "/state/LOCK", maintenance: "", ok: false},
		{path: "/c/lsh/review-transactions/x/lsh/review-transactions/LOCK", err: "review store lock path has ambiguous authority roots", ok: false},
		{path: "lsh/review-transactions/x/LOCK", maintenance: "lsh/REVIEW-MAINTENANCE.lock", root: ".", ok: true},
	}
	for _, c := range cases {
		got, err := maintenanceLockPathForStoreLock(c.path)
		if got != c.maintenance || contractT13Err(err) != map[bool]string{true: c.err, false: "<nil>"}[c.err != ""] {
			t.Errorf("maintenanceLockPathForStoreLock(%q) = %q, %v", c.path, got, err)
		}
		root, ok := secureLockRoot(c.path)
		if root != c.root || ok != c.ok {
			t.Errorf("secureLockRoot(%q) = %q, %v", c.path, root, ok)
		}
	}
}

func TestContractT13StoreLockTakesSharedMaintenance(t *testing.T) {
	contractT13ShortTimeout(t, 150*time.Millisecond)
	common := canonicalTempDir(t)
	path := filepath.Join(common, "lsh", "review-transactions", "v2", "line", "LOCK")
	maintenance := filepath.Join(common, "lsh", "REVIEW-MAINTENANCE.lock")

	lock, err := acquireStoreLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if lock.maintenance == nil || lock.maintenance.lock.file == nil {
		t.Fatal("store lock under an authority root must hold the maintenance lease")
	}
	if got := contractT13ReadFile(t, maintenance); got != "" {
		t.Fatalf("maintenance lease wrote a payload: %q", got)
	}
	_, err = acquireMaintenanceLock(context.Background(), maintenance, maintenanceExclusive)
	var timeout *AuthorityLockTimeoutError
	if !errors.As(err, &timeout) || timeout.Timeout != 150*time.Millisecond {
		t.Fatalf("exclusive while store lock held = %v", err)
	}
	contractT13Same(t, "timeout text", err.Error(), "authority lock acquisition timed out after 150ms")
	// A local-lock refusal releases the lease it took first.
	if _, err := acquireStoreLock(path); !errors.Is(err, ErrStoreLockContended) {
		t.Fatalf("second store lock = %v", err)
	}
	if err := lock.release(); err != nil {
		t.Fatal(err)
	}
	if lock.maintenance != nil {
		t.Fatal("release must drop the maintenance lease")
	}
	exclusive, err := acquireMaintenanceLock(context.Background(), maintenance, maintenanceExclusive)
	if err != nil {
		t.Fatalf("exclusive after release = %v", err)
	}

	other := filepath.Join(common, "lsh", "review-transactions", "v2", "other", "LOCK")
	_, err = acquireStoreLock(other)
	var pre *StoreLockPreAcquisitionError
	if !errors.As(err, &timeout) || errors.As(err, &pre) {
		t.Fatalf("store lock under exclusive maintenance = %T %v", err, err)
	}
	if _, statErr := os.Lstat(filepath.Dir(other)); !os.IsNotExist(statErr) {
		t.Fatal("a store lock blocked on maintenance created its directory")
	}
	if err := exclusive.Release(); err != nil {
		t.Fatal(err)
	}

	// The shared lease is the canonical name, so a prepared batch refuses every store lock.
	marker := filepath.Join(common, "lsh", "review-transactions", "batch-reconcile-journal.json")
	if err := os.WriteFile(marker, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = acquireStoreLock(other)
	if !errors.Is(err, ErrCompactBatchReconcilePrepared) || errors.As(err, &pre) {
		t.Fatalf("store lock with a prepared batch = %v", err)
	}
	if _, statErr := os.Lstat(filepath.Dir(other)); !os.IsNotExist(statErr) {
		t.Fatal("a store lock refused by the batch guard created its directory")
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}

	_, err = acquireStoreLock(filepath.Join(common, "lsh", "review-transactions", "a", "lsh", "review-transactions", "LOCK"))
	if contractT13Err(err) != "review store lock path has ambiguous authority roots" || errors.As(err, &pre) {
		t.Fatalf("ambiguous = %v", err)
	}
}

func TestContractT13MaintenanceLockPath(t *testing.T) {
	contractT13Same(t, "relative", contractT13Err(ensureMaintenanceLockPath("x/M.lock")), `maintenance lock path "x/M.lock" must be absolute`)
	dir := canonicalTempDir(t)
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	contractT13Same(t, "file parent", contractT13Err(ensureMaintenanceLockPath(filepath.Join(file, "M.lock"))),
		fmt.Sprintf("maintenance authority component %q is not a directory", file))
	// Below a file, Lstat fails with ENOTDIR (not "not exist") and is returned raw.
	err := ensureMaintenanceLockPath(filepath.Join(file, "a", "M.lock"))
	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) || pathErr.Op != "lstat" || pathErr.Path != filepath.Join(file, "a") || !errors.Is(err, syscall.ENOTDIR) {
		t.Errorf("file ancestor = %v", err)
	}
	real := filepath.Join(dir, "real")
	if err := os.MkdirAll(filepath.Join(real, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "alias")
	if err := os.Symlink(real, alias); err != nil {
		t.Fatal(err)
	}
	contractT13Same(t, "symlink nearest", contractT13Err(ensureMaintenanceLockPath(filepath.Join(alias, "new", "M.lock"))),
		fmt.Sprintf("maintenance authority component %q is not a directory", alias))
	contractT13Same(t, "symlink higher up", contractT13Err(ensureMaintenanceLockPath(filepath.Join(alias, "sub", "new", "M.lock"))),
		fmt.Sprintf("maintenance authority component %q is unsafe", alias))
	if _, err := os.Stat(filepath.Join(real, "sub", "new")); err != nil {
		t.Fatal("the directories are created before the full-chain check refuses")
	}
	created := filepath.Join(dir, "x", "y")
	if err := ensureMaintenanceLockPath(filepath.Join(created, "M.lock")); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(created)
	if err != nil || info.Mode().Perm() != 0o755&^contractT13Umask() {
		t.Fatalf("created mode = %v %v", info, err)
	}
	if _, err := os.Lstat(filepath.Join(created, "M.lock")); !os.IsNotExist(err) {
		t.Fatal("the path check must not create the lock file")
	}
}

func TestContractT13MaintenanceLockAcquisition(t *testing.T) {
	contractT13ShortTimeout(t, 100*time.Millisecond)
	dir := canonicalTempDir(t)

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	path := filepath.Join(dir, "m", "MAINT.lock")
	_, err := acquireMaintenanceLock(cancelled, path, maintenanceShared)
	var cancelErr *AuthorityLockCancelledError
	if !errors.As(err, &cancelErr) || cancelErr.Cause != context.Canceled || err.Error() != "authority lock acquisition cancelled: context canceled" {
		t.Fatalf("cancelled = %v", err)
	}
	if _, err := os.Stat(filepath.Dir(path)); err != nil {
		t.Fatal("the directory chain is prepared before the context check")
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("a cancelled acquisition created the lock file")
	}

	lock, err := acquireMaintenanceLock(context.Background(), path, maintenanceExclusive)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() != 0 || info.Mode().Perm() != 0o600&^contractT13Umask() {
		t.Fatalf("maintenance file = %v %v", info, err)
	}
	if err := lock.Release(); err != nil {
		t.Fatal(err)
	}
	if err := lock.Release(); err != nil {
		t.Fatalf("second release = %v", err)
	}
	var nilLease *MaintenanceLock
	if nilLease.Release() != nil || (&MaintenanceLock{}).Release() != nil {
		t.Fatal("nil leases release cleanly")
	}

	if err := os.WriteFile(path, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	lock, err = acquireMaintenanceLock(context.Background(), path, maintenanceShared)
	if err != nil {
		t.Fatal(err)
	}
	if contractT13ReadFile(t, path) != "stale" {
		t.Fatal("acquisition must not touch existing bytes")
	}
	_ = lock.Release()
	if contractT13ReadFile(t, path) != "" {
		t.Fatal("release truncates the maintenance file")
	}

	dirLock := filepath.Join(dir, "m", "DIR.lock")
	if err := os.Mkdir(dirLock, 0o700); err != nil {
		t.Fatal(err)
	}
	contractT13Same(t, "directory lock", contractT13Err(func() error {
		_, err := acquireMaintenanceLock(context.Background(), dirLock, maintenanceShared)
		return err
	}()),
		"maintenance lock is not a regular file")
	fifo := filepath.Join(dir, "m", "FIFO.lock")
	if err := unix.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	contractT13Same(t, "fifo lock", contractT13Err(func() error {
		_, err := acquireMaintenanceLock(context.Background(), fifo, maintenanceShared)
		return err
	}()),
		"maintenance lock is not a regular file")

	// The prepared batch guard applies only to the canonical lease name.
	marker := filepath.Join(dir, "m", "review-transactions", "batch-reconcile-journal.json")
	if err := os.MkdirAll(filepath.Dir(marker), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	canonical := filepath.Join(dir, "m", "REVIEW-MAINTENANCE.lock")
	if err := os.WriteFile(canonical, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := acquireMaintenanceLock(context.Background(), canonical, maintenanceShared); !errors.Is(err, ErrCompactBatchReconcilePrepared) {
		t.Fatalf("prepared batch = %v", err)
	}
	if contractT13ReadFile(t, canonical) != "" {
		t.Fatal("the refused lease is released, which truncates the file")
	}
	probe := contractT13SecondHandle(t, canonical)
	if ok, err := tryLockFile(probe); !ok || err != nil {
		t.Fatal("refused lease still held", ok, err)
	}
	_ = unlockFile(probe)
	lock, err = acquireMaintenanceLock(context.Background(), path, maintenanceExclusive)
	if err != nil {
		t.Fatalf("non-canonical name ignores the marker: %v", err)
	}
	_ = lock.Release()
}

func TestContractT13ReviewMaintenanceExclusive(t *testing.T) {
	repo := initSnapshotRepo(t)
	_, err := AcquireReviewMaintenanceExclusive(context.Background(), repo)
	contractT13Same(t, "no deadline", contractT13Err(err), "maintenance lock requires a context deadline")
	lshRoot := filepath.Join(repo, ".git", "lsh")
	if _, statErr := os.Lstat(lshRoot); !os.IsNotExist(statErr) {
		t.Fatal("a refused request created storage")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	lock, err := AcquireReviewMaintenanceExclusive(ctx, filepath.Join(repo))
	if err != nil {
		t.Fatal(err)
	}
	probe := contractT13SecondHandle(t, filepath.Join(lshRoot, "REVIEW-MAINTENANCE.lock"))
	if ok, err := tryLockFileMode(probe, false); ok || err != nil {
		t.Fatal("exclusive lease must refuse a shared probe", ok, err)
	}
	if _, err := os.Lstat(filepath.Join(lshRoot, "review-transactions")); !os.IsNotExist(err) {
		t.Fatal("the lease must not create review-transactions")
	}
	_ = lock.Release()
}

func TestContractT13AuthorityFileLock(t *testing.T) {
	dir := canonicalTempDir(t)
	path := filepath.Join(dir, "lsh", "review-transactions", "x", "STATE.lock")
	lock, err := AcquireAuthorityFileLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if lock.lock.maintenance != nil {
		t.Fatal("the authority file lock never takes a maintenance lease")
	}
	if _, err := os.Lstat(filepath.Join(dir, "lsh", "REVIEW-MAINTENANCE.lock")); !os.IsNotExist(err) {
		t.Fatal("the authority file lock created a maintenance file")
	}
	if _, err := AcquireAuthorityFileLock(path); !errors.Is(err, ErrStoreLockContended) {
		t.Fatalf("contended authority lock = %v", err)
	}
	if err := lock.Release(); err != nil || lock.lock != nil {
		t.Fatalf("release = %v", err)
	}
	if err := lock.Release(); err != nil {
		t.Fatal(err)
	}
	var nilLock *AuthorityFileLock
	if nilLock.Release() != nil {
		t.Fatal("nil release")
	}
	if _, err := AcquireAuthorityFileLock(filepath.Join(dir, "lsh")); !errors.Is(err, syscall.EISDIR) {
		t.Fatalf("directory = %v", err)
	}
}

func TestContractT13StoreResetSurveyLayout(t *testing.T) {
	repo := initSnapshotRepo(t)
	root := storeResetLshRoot(t, repo)
	writeStoreResetFile(t, filepath.Join(root, "review-transactions", "v1"), "12345")
	writeStoreResetFile(t, filepath.Join(root, "review-transactions", "zz-new", "f"), "ab")
	writeStoreResetFile(t, filepath.Join(root, ".store-reset-old", "x"), "abc")
	writeStoreResetFile(t, filepath.Join(root, "aa-future", "f"), "a")
	writeStoreResetFile(t, filepath.Join(root, "reviews", "g"), "1")
	if err := os.Symlink("/nonexistent", filepath.Join(root, "candidate-views")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/nonexistent", filepath.Join(root, "review-artifacts")); err != nil {
		t.Fatal(err)
	}
	writeStoreResetFile(t, filepath.Join(root, "defect-reports", "d", "r.json"), "1234")
	if err := os.Symlink("r.json", filepath.Join(root, "defect-reports", "d", "link")); err != nil {
		t.Fatal(err)
	}

	report, err := SurveyReviewStore(context.Background(), repo, StoreResetRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Schema != StoreResetReportSchema || report.Operation != StoreResetPreview || report.Repository != repo ||
		report.StoreRoot != root || !report.Complete || report.Settled != 0 || len(report.InFlight) != 0 {
		t.Fatalf("report header = %#v", report)
	}
	type row struct {
		name, path string
		present    bool
		files      int
		bytes      int64
	}
	rows := func(entries []StoreResetEntry) []row {
		out := []row{}
		for _, e := range entries {
			out = append(out, row{e.Name, e.Path, e.Present, e.Files, e.Bytes})
		}
		return out
	}
	linkSize := func(path string) int64 {
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		return info.Size()
	}
	wantRemovable := []row{
		{"candidate-views", "candidate-views", true, 1, linkSize(filepath.Join(root, "candidate-views"))},
		{"review-transactions/v1", "review-transactions/v1", true, 1, 5},
		{"review-transactions/v2", "review-transactions/v2", false, 0, 0},
		{"review-transactions/quarantine", "review-transactions/quarantine", false, 0, 0},
		{"review-transactions/effect-markers", "review-transactions/effect-markers", false, 0, 0},
	}
	if got := rows(report.Removable); !reflect.DeepEqual(got, wantRemovable) {
		t.Errorf("removable = %#v", got)
	}
	wantPreserved := []row{
		{"review-mode", "review-mode", false, 0, 0},
		{"review-transactions/rar-authority", "review-transactions/rar-authority", false, 0, 0},
		{"sdd-runtime", "sdd-runtime", false, 0, 0},
		{"defect-reports", "defect-reports", true, 2, 4},
		{"review-artifacts", "review-artifacts", true, 1, linkSize(filepath.Join(root, "review-artifacts"))},
		{"REVIEW-MAINTENANCE.lock", "REVIEW-MAINTENANCE.lock", false, 0, 0},
		{"reviews", "reviews", true, 1, 1},
	}
	if got := rows(report.Preserved); !reflect.DeepEqual(got, wantPreserved) {
		t.Errorf("preserved = %#v", got)
	}
	wantUnrecognized := []StoreResetEntry{
		{Name: ".store-reset-old", Path: ".store-reset-old", Reason: "staging residue from an interrupted review store reset", Present: true, Files: 1, Bytes: 3},
		{Name: "aa-future", Path: "aa-future", Reason: "not covered by this command's inclusion or exclusion list", Present: true, Files: 1, Bytes: 1},
		{Name: "review-transactions/zz-new", Path: "review-transactions/zz-new", Reason: "not covered by this command's inclusion or exclusion list", Present: true, Files: 1, Bytes: 2},
	}
	if !reflect.DeepEqual(report.Unrecognized, wantUnrecognized) {
		t.Errorf("unrecognized = %#v", report.Unrecognized)
	}

	reasons := map[string]string{
		"candidate-views":                    "per-candidate repository checkouts materialized for reviewer inspection; regenerated on demand and the largest consumer of disk",
		"review-transactions/v1":             "legacy per-lineage authority event chains; read-only in current builds",
		"review-transactions/v2":             "compact per-lineage authority records, receipts, and captured reviewer results",
		"review-transactions/quarantine":     "audited residue of lineages already discarded by reclaim or abandon",
		"review-transactions/effect-markers": "per-lineage delivery idempotence markers; meaningless once their lineage is gone",
		"review-mode":                        "the receipt-driven-development kill switch and its consent latch: a user preference, not lineage state",
		"review-transactions/rar-authority":  "holds the pre-#2882 copy of that same kill switch; no longer read or written, kept because it records a user decision",
		"sdd-runtime":                        "legacy attempt state keyed by change name rather than by review lineage; removing it would lose in-flight attempts",
		"defect-reports":                     "diagnostic reports that may not have been filed upstream yet; evidence this command cannot regenerate",
		"review-artifacts":                   "no lsh code writes or reads this path, so its contents were placed by hand; a reset never removes what the product did not create",
		"REVIEW-MAINTENANCE.lock":            "the advisory maintenance lease this operation itself holds; it carries no lineage state and is recreated on demand",
		"reviews":                            "review graph store a host adapter writes and this command cannot vouch for: REVIEW-MAINTENANCE.lock does not cover it and the in-flight refusal never reads it, so a default run cannot tell a dead graph from a live review; pass --include-adapter-reviews to remove it anyway",
	}
	for _, entry := range append(append([]StoreResetEntry{}, report.Removable...), report.Preserved...) {
		contractT13Same(t, "reason "+entry.Name, entry.Reason, reasons[entry.Name])
	}

	opted, err := SurveyReviewStore(context.Background(), repo, StoreResetRequest{IncludeAdapterReviews: true})
	if err != nil {
		t.Fatal(err)
	}
	last := opted.Removable[len(opted.Removable)-1]
	if len(opted.Removable) != 6 || len(opted.Preserved) != 6 || last.Name != "reviews" ||
		last.Reason != "review graph store written by a host adapter, outside this command's lease and in-flight coverage; removed only because --include-adapter-reviews was given" {
		t.Fatalf("opted-in reviews = %#v", last)
	}

	payload, err := json.Marshal(StoreResetReport{Removable: []StoreResetEntry{{Name: "n"}}, InFlight: []StoreResetLineage{{LineageID: "l"}}})
	if err != nil {
		t.Fatal(err)
	}
	contractT13Same(t, "report JSON", string(payload),
		`{"schema":"","operation":"","repository":"","store_root":"","removable":[{"name":"n","path":"","reason":"","present":false,"files":0,"bytes":0,"removed":false}],"preserved":null,"unrecognized":null,"in_flight":[{"lineage_id":"l"}],"settled_lineages":0,"removed_files":0,"removed_bytes":0,"complete":false}`)
	payload, _ = json.Marshal(StoreResetReport{Residue: "/s", UnrestoredAdminDirs: []StoreResetUnrestoredAdminDir{{Original: "o", Staged: "s"}}})
	if !strings.Contains(string(payload), `"residue":"/s","unrestored_admin_dirs":[{"original":"o","staged":"s"}],"complete":false}`) {
		t.Fatalf("report JSON optional fields = %s", payload)
	}
	payload, _ = json.Marshal(StoreResetLineage{LineageID: "l", State: StateFixing, Unreadable: "u"})
	contractT13Same(t, "lineage JSON", string(payload), `{"lineage_id":"l","state":"fixing","unreadable":"u"}`)
	payload, _ = json.Marshal(StoreResetEntry{Skipped: "k"})
	if !strings.HasSuffix(string(payload), `"removed":false,"skipped":"k"}`) {
		t.Fatalf("entry JSON = %s", payload)
	}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := SurveyReviewStore(cancelled, repo, StoreResetRequest{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled survey = %v", err)
	}
}

func TestContractT13StoreResetLineageClassification(t *testing.T) {
	root := canonicalTempDir(t)
	v2 := filepath.Join(root, "review-transactions", "v2")
	for _, state := range []State{StateApproved, StateEscalated, StateInvalidated} {
		seedStoreResetLineageAt(t, root, "t-"+string(state), state)
	}
	seedStoreResetLineageAt(t, root, "open-fixing", StateFixing)
	seedStoreResetLineageAt(t, root, "open-unknown", State("mystery"))
	if err := os.MkdirAll(filepath.Join(v2, "no-record"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeStoreResetFile(t, filepath.Join(v2, "bad-json", "review-state.json"), "{")
	writeStoreResetFile(t, filepath.Join(v2, "no-state", "review-state.json"), `{"state":{"lineage_id":"x"}}`)
	if err := os.MkdirAll(filepath.Join(v2, "dir-record", "review-state.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeStoreResetFile(t, filepath.Join(v2, "LOCK"), "")

	inFlight, settled, err := storeResetLineages(root)
	if err != nil {
		t.Fatal(err)
	}
	if settled != 4 {
		t.Errorf("settled = %d, want 4 (three terminal states and one lineage without a record)", settled)
	}
	want := []StoreResetLineage{
		{LineageID: "bad-json", Unreadable: "state record does not parse"},
		{LineageID: "dir-record", Unreadable: "read " + filepath.Join(v2, "dir-record", "review-state.json") + ": is a directory"},
		{LineageID: "no-state", Unreadable: "state record names no state"},
		{LineageID: "open-fixing", State: StateFixing},
		{LineageID: "open-unknown", State: State("mystery")},
	}
	if !reflect.DeepEqual(inFlight, want) {
		t.Errorf("in flight = %#v", inFlight)
	}

	empty := canonicalTempDir(t)
	if got, n, err := storeResetLineages(empty); err != nil || n != 0 || got == nil || len(got) != 0 {
		t.Fatalf("missing v2 = %#v %d %v", got, n, err)
	}
	writeStoreResetFile(t, filepath.Join(empty, "review-transactions", "v2"), "x")
	if _, _, err := storeResetLineages(empty); !strings.HasPrefix(contractT13Err(err), "read compact review authority: ") || !errors.Is(err, syscall.ENOTDIR) {
		t.Fatalf("v2 as a file = %v", err)
	}
}

func TestContractT13StoreResetRunFailures(t *testing.T) {
	repo := initSnapshotRepo(t)
	stubStoreResetAcquireLease(t, func(context.Context, string) (*MaintenanceLock, error) {
		return nil, errors.New("held elsewhere")
	})
	report, err := ResetReviewStore(context.Background(), repo, StoreResetRequest{})
	if contractT13Err(err) != "acquire review maintenance lease: held elsewhere" || !reflect.DeepEqual(report, StoreResetReport{}) {
		t.Fatalf("lease failure = %#v %v", report, err)
	}

	// The survey accepts any directory inside the worktree; the real lease
	// needs the worktree root itself.
	stubStoreResetAcquireLease(t, AcquireReviewMaintenanceExclusive)
	nested := filepath.Join(repo, "nested-dir")
	if err := os.Mkdir(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if survey, err := SurveyReviewStore(context.Background(), nested, StoreResetRequest{}); err != nil || survey.Repository != repo {
		t.Fatalf("nested survey = %v %v", survey.Repository, err)
	}
	if _, err := ResetReviewStore(context.Background(), nested, StoreResetRequest{}); !strings.HasPrefix(contractT13Err(err), "acquire review maintenance lease: resolve authoritative review repository: ") {
		t.Fatalf("nested reset = %v", err)
	}

	var deadline time.Time
	stubStoreResetAcquireLease(t, func(ctx context.Context, repo string) (*MaintenanceLock, error) {
		deadline, _ = ctx.Deadline()
		return AcquireReviewMaintenanceExclusive(ctx, repo)
	})
	root := storeResetLshRoot(t, repo)
	writeStoreResetFile(t, filepath.Join(root, "review-transactions", "v2"), "not a directory")
	start := time.Now()
	report, err = ResetReviewStore(context.Background(), repo, StoreResetRequest{})
	if !strings.HasPrefix(contractT13Err(err), "read compact review authority: ") || report.Operation != StoreResetPreview || !report.Complete {
		t.Fatalf("survey failure = %#v %v", report, err)
	}
	if d := deadline.Sub(start); d < 9*time.Second || d > 11*time.Second {
		t.Fatalf("lease context deadline = %v from start", d)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 2 {
		t.Fatalf("a survey failure must create no staging directory: %v", entries)
	}
	if err := os.Remove(filepath.Join(root, "review-transactions", "v2")); err != nil {
		t.Fatal(err)
	}

	// Cancellation between categories leaves staging and its moved content behind.
	seedStoreResetLineage(t, repo, "done", StateApproved)
	writeStoreResetFile(t, filepath.Join(root, "review-transactions", "quarantine", "q"), "qq")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var moves []string
	stubStoreResetRename(t, func(oldpath, newpath string) error {
		moves = append(moves, filepath.Base(newpath))
		err := os.Rename(oldpath, newpath)
		cancel()
		return err
	})
	report, err = ResetReviewStore(ctx, repo, StoreResetRequest{})
	if !errors.Is(err, context.Canceled) || report.Complete || report.Operation != StoreResetApplied || report.Residue != "" || report.RemovedBytes != 0 {
		t.Fatalf("cancelled reset = %#v %v", report, err)
	}
	if !reflect.DeepEqual(moves, []string{"review-transactions-v2"}) || !storeResetEntryByName(t, report.Removable, "review-transactions/v2").Removed {
		t.Fatalf("moves = %v", moves)
	}
	staging, _ := filepath.Glob(filepath.Join(root, storeResetStagingPrefix+"*"))
	if len(staging) != 1 {
		t.Fatalf("staging = %v", staging)
	}
	info, err := os.Stat(staging[0])
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Fatalf("staging mode = %v %v", info, err)
	}
	if _, err := os.Stat(filepath.Join(staging[0], "review-transactions-v2", "done", "review-state.json")); err != nil {
		t.Fatalf("moved category is parked in staging: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "review-transactions", "quarantine", "q")); err != nil {
		t.Fatal("categories after the cancellation are untouched")
	}
}

func TestContractT13StoreResetHelpers(t *testing.T) {
	dir := canonicalTempDir(t)

	if storeResetOptedIn(storeResetTarget{name: "reviews", optIn: true}, StoreResetRequest{IncludeInFlight: true}) ||
		!storeResetOptedIn(storeResetTarget{name: "reviews"}, StoreResetRequest{IncludeAdapterReviews: true}) ||
		storeResetOptedIn(storeResetTarget{name: "other", optIn: true}, StoreResetRequest{IncludeAdapterReviews: true, IncludeInFlight: true}) {
		t.Error("opt-in switch table")
	}

	writeStoreResetFile(t, filepath.Join(dir, "u", "a"), "12345")
	writeStoreResetFile(t, filepath.Join(dir, "u", "d", "b"), "12")
	if err := os.Symlink("a", filepath.Join(dir, "u", "l")); err != nil {
		t.Fatal(err)
	}
	if files, bytes := storeResetUsage(filepath.Join(dir, "u")); files != 3 || bytes != 7 {
		t.Errorf("usage = %d %d", files, bytes)
	}
	if files, bytes := storeResetUsage(filepath.Join(dir, "missing")); files != 0 || bytes != 0 {
		t.Errorf("missing usage = %d %d", files, bytes)
	}

	view := filepath.Join(dir, "views", "v")
	admin := filepath.Join(dir, "admin")
	writeStoreResetFile(t, filepath.Join(admin, "gitdir"), "  "+view+"/./.git\n")
	if !storeResetAdminDirBelongsTo(admin, view) {
		t.Error("gitdir is trimmed and cleaned before comparison")
	}
	writeStoreResetFile(t, filepath.Join(admin, "gitdir"), view+"\n")
	if storeResetAdminDirBelongsTo(admin, view) || storeResetAdminDirBelongsTo(filepath.Join(dir, "none"), view) {
		t.Error("gitdir must name <view>/.git")
	}

	locked := filepath.Join(dir, "ro")
	if err := os.MkdirAll(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	restore := storeResetRelaxForRename(locked)
	if info, _ := os.Stat(locked); info.Mode().Perm() != 0o700 {
		t.Errorf("relaxed = %v", info.Mode())
	}
	restore()
	if info, _ := os.Stat(locked); info.Mode().Perm() != 0o500 {
		t.Errorf("restored = %v", info.Mode())
	}
	writable := filepath.Join(dir, "rw")
	if err := os.Mkdir(writable, 0o750); err != nil {
		t.Fatal(err)
	}
	storeResetRelaxForRename(writable)()
	if info, _ := os.Stat(writable); info.Mode().Perm() != 0o750 {
		t.Errorf("writable dir changed = %v", info.Mode())
	}

	tree := filepath.Join(dir, "tree")
	writeStoreResetFile(t, filepath.Join(tree, "sub", "f"), "x")
	for _, p := range []string{filepath.Join(tree, "sub"), tree} {
		if err := os.Chmod(p, 0o555); err != nil {
			t.Fatal(err)
		}
	}
	if err := storeResetMakeWritable(tree); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{tree, filepath.Join(tree, "sub")} {
		if info, _ := os.Stat(p); info.Mode().Perm() != 0o755 {
			t.Errorf("made writable %s = %v", p, info.Mode())
		}
	}

	calls := 0
	stubStoreResetRemoveTree(t, func(path string) error {
		calls++
		if calls == 1 {
			return &fs.PathError{Op: "unlinkat", Path: path, Err: syscall.EACCES}
		}
		return nil
	})
	if err := storeResetRemoveAll(tree); err != nil || calls != 2 {
		t.Errorf("permission retry = %v after %d calls", err, calls)
	}
	calls = 0
	stubStoreResetRemoveTree(t, func(string) error { calls++; return syscall.EIO })
	if err := storeResetRemoveAll(tree); !errors.Is(err, syscall.EIO) || calls != 1 {
		t.Errorf("non-permission failure = %v after %d calls", err, calls)
	}
	calls = 0
	stubStoreResetRemoveTree(t, func(string) error { calls++; return os.ErrPermission })
	if err := storeResetRemoveAll(filepath.Join(dir, "missing-tree")); !errors.Is(err, os.ErrPermission) || calls != 1 {
		t.Errorf("unwalkable tree keeps the first error = %v after %d calls", err, calls)
	}

	if storeResetFreedBytes(10, 3) != 7 || storeResetFreedBytes(3, 10) != 0 || storeResetFreedBytes(5, 5) != 0 {
		t.Error("freed bytes")
	}
	stranded := storeResetUnrestoredAdminDirs([]storeResetStagedAdminDir{{original: "/b", staged: "/s/b"}, {original: "/a", staged: "/s/a"}})
	if !reflect.DeepEqual(stranded, []StoreResetUnrestoredAdminDir{{Original: "/a", Staged: "/s/a"}, {Original: "/b", Staged: "/s/b"}}) ||
		storeResetUnrestoredAdminDirs(nil) != nil {
		t.Errorf("unrestored projection = %#v", stranded)
	}

	staging := filepath.Join(dir, "staging")
	writeStoreResetFile(t, filepath.Join(staging, "keep", "k"), "kkk")
	writeStoreResetFile(t, filepath.Join(staging, "drop", "d"), "dd")
	keep := []storeResetStagedAdminDir{{original: "/o", staged: filepath.Join(staging, "keep")}}
	if got := storeResetResidualBytes(staging, keep); got != 2 {
		t.Errorf("residual = %d", got)
	}
	stubStoreResetRemoveTree(t, os.RemoveAll)
	if err := storeResetRemoveStaging(staging, keep); err != nil {
		t.Fatal(err)
	}
	if names, _ := os.ReadDir(staging); len(names) != 1 || names[0].Name() != "keep" {
		t.Errorf("staging after keep = %v", names)
	}
	if !bytes.Equal([]byte(contractT13ReadFile(t, filepath.Join(staging, "keep", "k"))), []byte("kkk")) {
		t.Error("kept bytes changed")
	}
}
