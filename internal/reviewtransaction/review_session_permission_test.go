package reviewtransaction

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// Break: keying the permission by repo only (ignoring the session id) makes the
// "other session" assertions fail; dropping the persist call makes the granted
// assertion fail.
func TestRDDSessionPermissionIsBoundToSessionAndRepository(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	other := initSnapshotRepo(t)

	if granted, err := RDDSessionPermissionGranted(ctx, repo, "session-a"); err != nil || granted {
		t.Fatalf("fresh clone permission = %v, %v", granted, err)
	}
	if err := RecordRDDSessionPermission(ctx, repo, "session-a"); err != nil {
		t.Fatalf("record: %v", err)
	}
	if err := RecordRDDSessionPermission(ctx, repo, "session-a"); err != nil {
		t.Fatalf("repeated record must be idempotent: %v", err)
	}
	if granted, err := RDDSessionPermissionGranted(ctx, repo, "session-a"); err != nil || !granted {
		t.Fatalf("recorded session permission = %v, %v", granted, err)
	}
	if granted, err := RDDSessionPermissionGranted(ctx, repo, "session-b"); err != nil || granted {
		t.Fatalf("another session must not see it = %v, %v", granted, err)
	}
	if granted, err := RDDSessionPermissionGranted(ctx, other, "session-a"); err != nil || granted {
		t.Fatalf("another repository must not see it = %v, %v", granted, err)
	}
}

// Break: accepting an empty or unsafe session id would persist an unscoped grant.
func TestRDDSessionPermissionRefusesUnusableSessionID(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	for _, id := range []string{"", "   ", "../escape"} {
		if err := RecordRDDSessionPermission(ctx, repo, id); !errors.Is(err, ErrRDDSessionPermissionSession) {
			t.Fatalf("record(%q) error = %v, want ErrRDDSessionPermissionSession", id, err)
		}
		if granted, _ := RDDSessionPermissionGranted(ctx, repo, id); granted {
			t.Fatalf("granted(%q) = true", id)
		}
	}
}

// Break: a revoke that only removes the current session, or leaves the file,
// fails the all-sessions assertions; reporting the wrong count fails the count.
func TestRevokeRDDSessionPermissionsClearsEverySession(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	if removed, err := RevokeRDDSessionPermissions(ctx, repo); err != nil || removed != 0 {
		t.Fatalf("revoke on a clean clone = %d, %v", removed, err)
	}
	for _, id := range []string{"session-a", "session-b"} {
		if err := RecordRDDSessionPermission(ctx, repo, id); err != nil {
			t.Fatal(err)
		}
	}
	removed, err := RevokeRDDSessionPermissions(ctx, repo)
	if err != nil || removed != 2 {
		t.Fatalf("revoke = %d, %v, want 2", removed, err)
	}
	for _, id := range []string{"session-a", "session-b"} {
		if granted, err := RDDSessionPermissionGranted(ctx, repo, id); err != nil || granted {
			t.Fatalf("%s after revoke = %v, %v", id, granted, err)
		}
	}
}

// Break: sharing the override directory must not disturb the kill switch head
// or the asked latch.
func TestRDDSessionPermissionLeavesModeHeadAndLatchAlone(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	if err := RecordRDDSessionPermission(ctx, repo, "session-a"); err != nil {
		t.Fatal(err)
	}
	if asked, err := RDDConsentAsked(ctx, repo); err != nil || asked {
		t.Fatalf("asked latch = %v, %v", asked, err)
	}
	status, err := ResolveRDDMode(ctx, repo, RDDGlobalMode{Value: string(RDDModeOn)})
	if err != nil || status.Effective != RDDModeOn || status.Revision != "" {
		t.Fatalf("mode = %#v, %v", status, err)
	}
}

// Break: a damaged record must not read as granted.
func TestRDDSessionPermissionCorruptRecordIsNotGranted(t *testing.T) {
	ctx := context.Background()
	repo := initSnapshotRepo(t)
	if err := RecordRDDSessionPermission(ctx, repo, "session-a"); err != nil {
		t.Fatal(err)
	}
	dir, err := cloneLocalRDDModeRoot(ctx, repo, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, rddSessionPermissionName("session-a")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, rddSessionPermissionName("session-a")), []byte("garbage\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	granted, err := RDDSessionPermissionGranted(ctx, repo, "session-a")
	if granted || !errors.Is(err, ErrRDDSessionPermissionCorrupt) {
		t.Fatalf("corrupt record = %v, %v", granted, err)
	}
}
