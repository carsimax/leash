package statecoord_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/statecoord"
)

func contractHome(t *testing.T) string {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return home
}

func TestContractLockPath(t *testing.T) {
	home := contractHome(t)
	got, err := statecoord.LockPath(home)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".lsh", "state.json.lock"); got != want || got != state.Path(home)+".lock" {
		t.Errorf("LockPath = %q, want %q", got, want)
	}
	if _, err := os.Lstat(filepath.Join(home, ".lsh")); !os.IsNotExist(err) {
		t.Errorf("LockPath created the state directory: %v", err)
	}
	if trailing, err := statecoord.LockPath(home + string(filepath.Separator)); err != nil || trailing != got {
		t.Errorf("trailing separator: %q, %v", trailing, err)
	}

	missing := filepath.Join(home, "missing")
	got, err = statecoord.LockPath(missing)
	if got != "" || err == nil || !strings.HasPrefix(err.Error(), "resolve install state home: ") || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("LockPath(missing) = %q, %v", got, err)
	}
}

func TestContractWithLockRunsOperationAndReturnsItsError(t *testing.T) {
	home := contractHome(t)
	lockPath, _ := statecoord.LockPath(home)
	sentinel := errors.New("operation failed")

	calls := 0
	err := statecoord.WithLock(home, func() error {
		calls++
		info, statErr := os.Lstat(lockPath)
		if statErr != nil {
			t.Errorf("lock file missing while held: %v", statErr)
			return sentinel
		}
		if !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 || info.Size() == 0 {
			t.Errorf("held lock file = mode %v size %d, want a non-empty regular 0600 file", info.Mode(), info.Size())
		}
		return sentinel
	})
	if err != sentinel {
		t.Errorf("WithLock error = %v, want the operation's own error value", err)
	}
	if calls != 1 {
		t.Errorf("operation ran %d times", calls)
	}
	info, statErr := os.Lstat(lockPath)
	if statErr != nil || info.Size() != 0 {
		t.Errorf("lock file after release = %v, %v; want it kept and empty", info, statErr)
	}
	if _, err := os.Lstat(state.Path(home)); !os.IsNotExist(err) {
		t.Errorf("WithLock created the state file: %v", err)
	}
	if err := statecoord.WithLock(home, func() error { return nil }); err != nil {
		t.Errorf("second sequential WithLock = %v", err)
	}
}

func TestContractWithLockMissingHome(t *testing.T) {
	missing := filepath.Join(contractHome(t), "missing")
	ran := false
	err := statecoord.WithLock(missing, func() error { ran = true; return nil })
	if ran {
		t.Error("operation ran without a lock")
	}
	if err == nil || !strings.HasPrefix(err.Error(), "acquire install state lock: resolve install state home: ") || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("WithLock(missing) = %v", err)
	}
	if _, statErr := os.Lstat(missing); !os.IsNotExist(statErr) {
		t.Errorf("WithLock created the home: %v", statErr)
	}
}

// The lock is not reentrant and is not waited for: a second holder, even in
// the same process, is refused immediately and its operation never runs.
func TestContractWithLockIsNotReentrant(t *testing.T) {
	home := contractHome(t)
	link := filepath.Join(contractHome(t), "home-link")
	if err := os.Symlink(home, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	other := contractHome(t)

	innerRan, otherRan := false, false
	err := statecoord.WithLock(home, func() error {
		for _, spelling := range []string{home, link} {
			inner := statecoord.WithLock(spelling, func() error { innerRan = true; return nil })
			if inner == nil || !strings.HasPrefix(inner.Error(), "acquire install state lock: ") || !errors.Is(inner, reviewtransaction.ErrStoreLockContended) {
				t.Errorf("nested WithLock(%s) = %v, want a contention error", spelling, inner)
			}
		}
		return statecoord.WithLock(other, func() error { otherRan = true; return nil })
	})
	if err != nil {
		t.Errorf("outer WithLock = %v", err)
	}
	if innerRan {
		t.Error("nested operation ran while the lock was held")
	}
	if !otherRan {
		t.Error("a different home was blocked")
	}
}

func TestContractWithLockReleasesAfterPanic(t *testing.T) {
	home := contractHome(t)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("panic did not propagate")
			}
		}()
		_ = statecoord.WithLock(home, func() error { panic("boom") })
	}()
	if err := statecoord.WithLock(home, func() error { return nil }); err != nil {
		t.Errorf("lock still held after a panicking operation: %v", err)
	}
}

func TestContractWithLockExcludesConcurrentHolders(t *testing.T) {
	home := contractHome(t)
	var inside, maxInside, completed, refused atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for attempt := 0; attempt < 2000; attempt++ {
				err := statecoord.WithLock(home, func() error {
					now := inside.Add(1)
					for {
						seen := maxInside.Load()
						if now <= seen || maxInside.CompareAndSwap(seen, now) {
							break
						}
					}
					inside.Add(-1)
					return nil
				})
				if err == nil {
					completed.Add(1)
					return
				}
				if !errors.Is(err, reviewtransaction.ErrStoreLockContended) {
					t.Errorf("unexpected error: %v", err)
					return
				}
				refused.Add(1)
			}
		}()
	}
	wg.Wait()
	if maxInside.Load() != 1 {
		t.Errorf("%d operations ran at once", maxInside.Load())
	}
	if completed.Load() != 8 {
		t.Errorf("%d of 8 goroutines completed (refusals: %d)", completed.Load(), refused.Load())
	}
}

func TestContractWithLockRefusesUnsafeLockPath(t *testing.T) {
	home := contractHome(t)
	lockPath, _ := statecoord.LockPath(home)
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o755); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(home, "victim")
	if err := os.WriteFile(victim, []byte("victim"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, lockPath); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	ran := false
	err := statecoord.WithLock(home, func() error { ran = true; return nil })
	if ran || err == nil || !strings.HasPrefix(err.Error(), "acquire install state lock: ") {
		t.Errorf("symlinked lock path: ran=%v err=%v", ran, err)
	}
	if got, _ := os.ReadFile(victim); string(got) != "victim" {
		t.Errorf("symlink target changed to %q", got)
	}
}
