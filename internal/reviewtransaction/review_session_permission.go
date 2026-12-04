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
	// rddSessionPermissionSchema identifies the standing permission recording
	// that the human chose "Review and allow this session" for one Claude Code
	// session in this repository.
	rddSessionPermissionSchema = "lsh.review-session-permission/v1"
	rddSessionPermissionPrefix = "session-permission-"
	rddSessionPermissionSuffix = ".json"
)

var (
	// ErrRDDSessionPermissionSession reports a session id that cannot scope a
	// permission. Nothing is persisted for it.
	//
	// refusal:by-design world-action: a sentinel the caller guards against by never offering the answer without a resolved session; no command can supply a session id.
	ErrRDDSessionPermissionSession = errors.New("review session permission needs a usable session id")

	// ErrRDDSessionPermissionCorrupt reports an unreadable permission record.
	// Callers must treat it as not granted and ask again.
	ErrRDDSessionPermissionCorrupt = errors.New("clone-local review session permission is corrupt; run `lsh review consent revoke` to clear it")

	rddSessionPermissionPayload = []byte(`{"schema":"` + rddSessionPermissionSchema + `"}` + "\n")
	rddSessionPermissionSafeID  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
)

// rddSessionPermissionName never matches the gen-%010d.json generation pattern,
// so the override head scan ignores it. The session id is hashed, so the file
// name cannot carry path structure.
func rddSessionPermissionName(sessionID string) string {
	digest := sha256.Sum256([]byte(sessionID))
	return rddSessionPermissionPrefix + hex.EncodeToString(digest[:]) + rddSessionPermissionSuffix
}

func usableRDDSessionID(sessionID string) bool {
	return rddSessionPermissionSafeID.MatchString(sessionID)
}

// RDDSessionPermissionGranted reports whether sessionID holds the standing
// permission in this repository's Git common directory. It never mutates.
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

// RecordRDDSessionPermission persists the standing permission for sessionID.
// Recording the same session twice is idempotent.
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

// RevokeRDDSessionPermissions removes every session's permission for this
// repository and reports how many were removed.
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
	if removed > 0 {
		return removed, SyncReviewDirectory(dir)
	}
	return 0, nil
}
