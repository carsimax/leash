package filecoord_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/filecoord"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// contractCanonicalDir returns a temp dir with every symlink resolved: the lock
// primitive refuses symlinked path components.
func contractCanonicalDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestContractErrorTextAndIdentity(t *testing.T) {
	cause := errors.New("cause")
	for _, test := range []struct {
		name     string
		err      error
		sentinel error
		text     string
	}{
		{"busy", &filecoord.BusyError{Cause: cause}, filecoord.ErrBusy, "file coordination lock is busy"},
		{"busy without cause", &filecoord.BusyError{}, filecoord.ErrBusy, "file coordination lock is busy"},
		{"unsupported", &filecoord.UnsupportedError{}, filecoord.ErrUnsupported, "file coordination lock is unsupported"},
		{"invalid root", &filecoord.InvalidRootError{}, filecoord.ErrInvalidRoot, "file coordination lock root is invalid"},
		{"invalid target", &filecoord.InvalidTargetError{}, filecoord.ErrInvalidTarget, "file coordination target is invalid"},
		{"operational", &filecoord.OperationalError{Cause: cause}, filecoord.ErrOperational, "file coordination lock operation failed"},
		{"operational without cause", &filecoord.OperationalError{}, filecoord.ErrOperational, "file coordination lock operation failed"},
	} {
		if test.err.Error() != test.text || test.sentinel.Error() != test.text {
			t.Errorf("%s: text = %q / sentinel %q, want %q", test.name, test.err, test.sentinel, test.text)
		}
		if !errors.Is(test.err, test.sentinel) {
			t.Errorf("%s: does not match its sentinel", test.name)
		}
		for _, other := range []error{filecoord.ErrBusy, filecoord.ErrUnsupported, filecoord.ErrInvalidRoot, filecoord.ErrInvalidTarget, filecoord.ErrOperational} {
			if other != test.sentinel && errors.Is(test.err, other) {
				t.Errorf("%s: also matches %v", test.name, other)
			}
		}
	}
	// The cause never appears in the message but stays reachable.
	if !errors.Is(&filecoord.BusyError{Cause: cause}, cause) || !errors.Is(&filecoord.OperationalError{Cause: cause}, cause) {
		t.Error("cause is not reachable through errors.Is")
	}
}

func TestContractNilAndZeroLeaseRelease(t *testing.T) {
	var none *filecoord.Lease
	if err := none.Release(); err != nil {
		t.Errorf("nil lease Release = %v", err)
	}
	zero := &filecoord.Lease{}
	for i := 0; i < 2; i++ {
		if err := zero.Release(); err != nil {
			t.Errorf("zero lease Release = %v", err)
		}
	}
}

func TestContractLockPathIsLexical(t *testing.T) {
	base := contractCanonicalDir(t)
	root := filepath.Join(base, "locks")
	real := filepath.Join(base, "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(base, "alias")
	if err := os.Symlink(real, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	path := func(root, target string) string {
		t.Helper()
		got, err := filecoord.LockPath(root, target)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	direct := path(root, filepath.Join(real, "f"))
	if !regexp.MustCompile(`^[0-9a-f]{64}\.lock$`).MatchString(filepath.Base(direct)) || filepath.Dir(direct) != root {
		t.Errorf("lock path = %q", direct)
	}
	if path(root, filepath.Join(real, "f")+string(filepath.Separator)) != direct {
		t.Error("a trailing separator changed the lock identity")
	}
	if path(root+string(filepath.Separator), filepath.Join(real, "f")) != direct {
		t.Error("a trailing separator on the root changed the lock path")
	}
	if path(root, filepath.Join(alias, "f")) == direct {
		t.Error("a symlinked spelling of the target resolved to the same lock; identity is expected to be lexical")
	}
	if path(root, filepath.Join(real, "F")) == direct {
		t.Error("lock identity is expected to be case-sensitive")
	}
	if filepath.Base(path(filepath.Join(base, "other-root"), filepath.Join(real, "f"))) != filepath.Base(direct) {
		t.Error("the lock file name depends on the root")
	}
	// The root is validated before the target.
	if _, err := filecoord.LockPath("relative", ""); !errors.Is(err, filecoord.ErrInvalidRoot) {
		t.Errorf("both invalid: %v, want the root error", err)
	}
	if got, err := filecoord.LockPath("relative", "/t"); got != "" || !errors.Is(err, filecoord.ErrInvalidRoot) {
		t.Errorf("relative root = %q, %v", got, err)
	}
	if got, err := filecoord.LockPath(root, "a\x00b"); got != "" || !errors.Is(err, filecoord.ErrInvalidTarget) {
		t.Errorf("NUL target = %q, %v", got, err)
	}
}

func TestContractAcquireValidatesBeforeContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	lease, err := filecoord.Acquire(ctx, "/t", "relative-root")
	if lease != nil || !errors.Is(err, filecoord.ErrInvalidRoot) || errors.Is(err, filecoord.ErrOperational) {
		t.Errorf("invalid root with cancelled context = %v, %v", lease, err)
	}
	lease, err = filecoord.Acquire(ctx, "", contractCanonicalDir(t))
	if lease != nil || !errors.Is(err, filecoord.ErrInvalidTarget) {
		t.Errorf("invalid target with cancelled context = %v, %v", lease, err)
	}
	expired, cancelExpired := context.WithDeadline(context.Background(), time.Unix(0, 0))
	defer cancelExpired()
	_, err = filecoord.Acquire(expired, "/t", contractCanonicalDir(t))
	if !errors.Is(err, filecoord.ErrOperational) || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expired context = %v", err)
	}
}

// The lock file is created on first acquisition, holds a one-line owner record
// while the lease is held, and is emptied but not deleted on release. The
// target itself is never created or read.
func TestContractLockFileLifetime(t *testing.T) {
	base := contractCanonicalDir(t)
	root := filepath.Join(base, "nested", "locks")
	target := filepath.Join(base, "missing-dir", "target.json")
	lockPath, err := filecoord.LockPath(root, target)
	if err != nil {
		t.Fatal(err)
	}

	lease, err := filecoord.Acquire(context.Background(), target, root)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
		t.Errorf("lock file mode = %v, want a regular 0600 file", info.Mode())
	}
	held, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(held), "\n") || strings.Count(string(held), "\n") != 1 {
		t.Errorf("owner record = %q, want exactly one line", held)
	}
	var owner struct {
		Schema     string    `json:"schema"`
		OwnerID    string    `json:"owner_id"`
		PID        int       `json:"pid"`
		Host       string    `json:"host"`
		AcquiredAt time.Time `json:"acquired_at"`
	}
	if err := json.Unmarshal(held, &owner); err != nil {
		t.Fatalf("owner record %q: %v", held, err)
	}
	if owner.Schema != "lsh.review-store-lock/v1" || owner.PID != os.Getpid() || owner.Host == "" || owner.AcquiredAt.IsZero() ||
		!regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString(owner.OwnerID) {
		t.Errorf("owner record = %+v", owner)
	}
	if _, err := os.Lstat(filepath.Dir(target)); !os.IsNotExist(err) {
		t.Errorf("Acquire touched the target's directory: %v", err)
	}

	_, busy := filecoord.Acquire(context.Background(), target, root)
	var typed *filecoord.BusyError
	if !errors.As(busy, &typed) || typed.Cause == nil || !errors.Is(busy, reviewtransaction.ErrStoreLockContended) {
		t.Errorf("contended Acquire = %v, want a BusyError carrying the lock primitive's contention error", busy)
	}
	if stillHeld, _ := os.ReadFile(lockPath); string(stillHeld) != string(held) {
		t.Errorf("a refused acquisition rewrote the owner record: %q", stillHeld)
	}

	if err := lease.Release(); err != nil {
		t.Fatal(err)
	}
	info, err = os.Lstat(lockPath)
	if err != nil {
		t.Fatalf("lock file removed on release: %v", err)
	}
	if info.Size() != 0 {
		t.Errorf("released lock file holds %d bytes, want 0", info.Size())
	}
	entries, _ := os.ReadDir(root)
	if len(entries) != 1 {
		t.Errorf("lock root holds %d entries, want only the lock file", len(entries))
	}
}

func TestContractAcquireOperationalFailures(t *testing.T) {
	base := contractCanonicalDir(t)
	asFile := filepath.Join(base, "root-is-a-file")
	if err := os.WriteFile(asFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	lease, err := filecoord.Acquire(context.Background(), filepath.Join(base, "t"), asFile)
	var typed *filecoord.OperationalError
	if lease != nil || !errors.As(err, &typed) || typed.Cause == nil || errors.Is(err, filecoord.ErrBusy) {
		t.Errorf("file as lock root = %v, %v", lease, err)
	}
	if got, _ := os.ReadFile(asFile); string(got) != "x" {
		t.Errorf("file used as lock root changed to %q", got)
	}

	// A directory already sitting at the lock path is refused, not replaced.
	root := filepath.Join(base, "locks")
	target := filepath.Join(base, "t")
	lockPath, _ := filecoord.LockPath(root, target)
	if err := os.MkdirAll(lockPath, 0o755); err != nil {
		t.Fatal(err)
	}
	lease, err = filecoord.Acquire(context.Background(), target, root)
	if lease != nil || !errors.Is(err, filecoord.ErrOperational) {
		t.Errorf("directory at lock path = %v, %v", lease, err)
	}
}

// Leftover content in a lock file is not ownership: an unlocked file with an
// old owner record is acquired and overwritten.
func TestContractStaleLockFileIsNotOwnership(t *testing.T) {
	base := contractCanonicalDir(t)
	root := filepath.Join(base, "locks")
	target := filepath.Join(base, "t")
	lockPath, _ := filecoord.LockPath(root, target)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	stale := `{"schema":"lsh.review-store-lock/v1","owner_id":"dead","pid":1,"host":"gone"}` + "\n" + strings.Repeat("padding", 100)
	if err := os.WriteFile(lockPath, []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}
	lease, err := filecoord.Acquire(context.Background(), target, root)
	if err != nil {
		t.Fatalf("stale lock file blocked acquisition: %v", err)
	}
	held, _ := os.ReadFile(lockPath)
	if strings.Contains(string(held), "dead") || strings.Contains(string(held), "padding") {
		t.Errorf("stale owner record survived: %q", held)
	}
	if err := lease.Release(); err != nil {
		t.Fatal(err)
	}
}
