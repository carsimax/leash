package reviewtransaction

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	rddSessionPermissionSchema = "lsh.review-session-permission/v1"
	rddSessionPermissionPrefix = "session-permission-"
	rddSessionPermissionSuffix = ".json"
)

// rddSessionPermissionPayload is the exact content of a permission file.
var rddSessionPermissionPayload = []byte(`{"schema":"` + rddSessionPermissionSchema + `"}` + "\n")

// rddSessionPermissionSafeID is the shape of a session ID a permission can
// be recorded for.
var rddSessionPermissionSafeID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

var (
	// ErrRDDSessionPermissionSession refuses a session ID that cannot name a
	// permission file.
	// refusal:by-design world-action: the runtime supplies the session id; the exit is running inside a session that has one
	ErrRDDSessionPermissionSession = errors.New("review session permission needs a usable session id")

	// ErrRDDSessionPermissionCorrupt reports a permission file whose bytes
	// are not the exact payload.
	ErrRDDSessionPermissionCorrupt = errors.New("clone-local review session permission is corrupt; run `lsh review consent revoke` to clear it")
)

func usableRDDSessionID(sessionID string) bool {
	return rddSessionPermissionSafeID.MatchString(sessionID)
}

func rddSessionPermissionName(sessionID string) string {
	sum := sha256.Sum256([]byte(sessionID))
	return rddSessionPermissionPrefix + hex.EncodeToString(sum[:]) + rddSessionPermissionSuffix
}

// RDDSessionPermissionGranted reports whether the session holds a standing
// permission in this clone. It never writes.
func RDDSessionPermissionGranted(ctx context.Context, repo, sessionID string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if !usableRDDSessionID(sessionID) {
		return false, ErrRDDSessionPermissionSession
	}
	dir, err := cloneLocalRDDModeRoot(ctx, repo, false)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	payload, err := readPrivateRARFile(filepath.Join(dir, rddSessionPermissionName(sessionID)))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("%w: %v", ErrRDDSessionPermissionCorrupt, err)
	}
	if !bytes.Equal(payload, rddSessionPermissionPayload) {
		return false, fmt.Errorf("%w: unexpected content", ErrRDDSessionPermissionCorrupt)
	}
	return true, nil
}

// RecordRDDSessionPermission records the session's standing permission.
// Recording the same session again is a no-op.
func RecordRDDSessionPermission(ctx context.Context, repo, sessionID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !usableRDDSessionID(sessionID) {
		return ErrRDDSessionPermissionSession
	}
	dir, err := cloneLocalRDDModeRoot(ctx, repo, true)
	if err != nil {
		return err
	}
	return publishPrivateRARImmutable(filepath.Join(dir, rddSessionPermissionName(sessionID)), rddSessionPermissionPayload)
}

// RevokeRDDSessionPermissions removes every session permission of this clone
// and reports how many were removed. Other mode files are left alone.
func RevokeRDDSessionPermissions(ctx context.Context, repo string) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	dir, err := cloneLocalRDDModeRoot(ctx, repo, false)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	removed := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, rddSessionPermissionPrefix) || !strings.HasSuffix(name, rddSessionPermissionSuffix) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return removed, fmt.Errorf("remove review session permission: %w", err)
		}
		removed++
	}
	if removed == 0 {
		return 0, nil
	}
	if err := SyncReviewDirectory(dir); err != nil {
		return removed, err
	}
	return removed, nil
}
