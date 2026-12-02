package reviewtransaction

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
)

var ErrConcurrentUpdate = errors.New("review transaction changed concurrently")
var ErrInvalidSuccessor = errors.New("review transaction successor is invalid")

var syncReviewDirectory = func(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	if err := directory.Sync(); err != nil {
		_ = directory.Close()
		return err
	}
	return directory.Close()
}

// mkdirAllSync creates the directory chain for path, like os.MkdirAll, but
// synchronizes the parent of every directory it actually creates (#1721): a
// newly created directory entry is not durable until its parent's own
// directory data is synced, and a caller that publishes a file beneath a
// freshly created directory (e.g. the first compact lineage under v2/) needs
// that entry durable before it reports the publish as complete.
//
// Components are created one at a time with os.Mkdir rather than detected via
// a Stat-before-MkdirAll check: os.Mkdir's own success/EEXIST outcome is race
// free, where a preceding Stat would leave a TOCTOU window against a
// concurrent creator.
func mkdirAllSync(path string, mode os.FileMode) error {
	path = filepath.Clean(path)
	parent := filepath.Dir(path)
	if parent == path {
		return nil
	}
	if err := mkdirAllSync(parent, mode); err != nil {
		return err
	}
	switch err := os.Mkdir(path, mode); {
	case err == nil:
		return SyncReviewDirectory(parent)
	case errors.Is(err, os.ErrExist):
		// Stat, not Lstat: an existing entry may be a symlink to a directory
		// (e.g. macOS /var -> /private/var), which must not be rejected as
		// "not a directory".
		info, statErr := os.Stat(path)
		if statErr != nil {
			return statErr
		}
		if !info.IsDir() {
			return &os.PathError{Op: "mkdir", Path: path, Err: syscall.ENOTDIR}
		}
		return nil
	default:
		return err
	}
}

type directorySyncError struct {
	path  string
	cause error
}

func (err *directorySyncError) Error() string {
	return fmt.Sprintf("sync parent directory for %q: %v", err.path, err.cause)
}

func (err *directorySyncError) Unwrap() error { return err.cause }

// SyncReviewDirectory persists a directory entry when the platform supports it.
// Filesystems may reject directory handles; in that case the file rename
// remains atomic, but power-loss durability of the directory entry is not claimed.
func SyncReviewDirectory(path string) error {
	if err := syncReviewDirectory(path); err != nil {
		if !errors.Is(err, syscall.EINVAL) && !errors.Is(err, errors.ErrUnsupported) {
			return err
		}
	}
	return nil
}

var lineageIDPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func reviewAuthorityRoot(ctx context.Context, repo string) (string, string, error) {
	root, err := (SnapshotBuilder{Repo: repo}).repositoryRoot(ctx)
	if err != nil {
		return "", "", fmt.Errorf("resolve authoritative review repository: %w", err)
	}
	identity, err := reviewRepositoryIdentityAtRoot(ctx, root)
	if err != nil {
		return "", "", fmt.Errorf("resolve repository Git identity: %w", err)
	}
	removeLegacyReviewStore(identity.GitCommonDir)
	return reviewAuthorityRootIn(identity.GitCommonDir), identity.RepositoryRoot, nil
}

// legacyStoreWarnings receives the notice when the legacy store cannot be removed.
var legacyStoreWarnings io.Writer = os.Stderr

// removeLegacyReviewStore deletes the review store written under the
// gentle-ai name: its schemas and digests predate the lsh rename, so no lsh
// build can read it. The lsh store never depends on it, so a failed removal
// only warns and review keeps working; the next resolution retries.
func removeLegacyReviewStore(gitCommonDir string) {
	legacy := filepath.Join(gitCommonDir, "gentle-ai")
	if _, err := os.Lstat(legacy); err != nil {
		return
	}
	if err := os.RemoveAll(legacy); err != nil {
		fmt.Fprintf(legacyStoreWarnings, "lsh: could not remove the legacy gentle-ai review store %q (%v); delete it by hand\n", legacy, err)
	}
}

func reviewAuthorityRootIn(gitCommonDir string) string {
	return filepath.Join(gitCommonDir, "lsh", "review-transactions")
}

func validateLineageID(lineageID string) error {
	if len(lineageID) == 0 || len(lineageID) > 128 || !lineageIDPattern.MatchString(lineageID) {
		return errors.New("lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes")
	}
	return nil
}

func snapshotsEqual(previous, next Snapshot) bool {
	return previous.Kind == next.Kind &&
		previous.Projection == next.Projection &&
		previous.GeneratedPathInterpretation == next.GeneratedPathInterpretation &&
		previous.BaseTree == next.BaseTree &&
		previous.CandidateTree == next.CandidateTree &&
		previous.PathsDigest == next.PathsDigest &&
		previous.IntendedUntrackedProof == next.IntendedUntrackedProof &&
		previous.Identity == next.Identity &&
		equalStrings(previous.IntendedUntracked, next.IntendedUntracked) &&
		equalStrings(previous.LedgerIDs, next.LedgerIDs) &&
		equalStrings(previous.Paths, next.Paths)
}

// SnapshotsEqualExact is the public post-check seam. Unlike the historical
// store comparison above it includes every Snapshot field, including
// UnbornHead, so a source-mutating verifier cannot silently change its subject.
func SnapshotsEqualExact(previous, next Snapshot) bool {
	return previous.UnbornHead == next.UnbornHead && snapshotsEqual(previous, next)
}

func writeAtomic(path string, payload []byte, mode os.FileMode) error {
	if err := mkdirAllSync(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".atomic-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if err := temp.Chmod(mode); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(payload); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := replaceFileAtomic(tempPath, path); err != nil {
		return err
	}
	if err := SyncReviewDirectory(filepath.Dir(path)); err != nil {
		return &directorySyncError{path: path, cause: err}
	}
	return nil
}
