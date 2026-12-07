package reviewtransaction

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
)

// ErrConcurrentUpdate reports that the authority changed between a read and
// the write that depended on it. Callers wrap it with %w.
var ErrConcurrentUpdate = errors.New("review transaction changed concurrently")

// ErrInvalidSuccessor reports a successor record that cannot follow its
// predecessor.
var ErrInvalidSuccessor = errors.New("review transaction successor is invalid")

// lineageIDPattern is the canonical lowercase kebab-case lineage shape.
var lineageIDPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// legacyStoreWarnings receives the one-line notice printed when the
// pre-rename store cannot be deleted. Tests replace it.
var legacyStoreWarnings io.Writer = os.Stderr

// syncReviewDirectory flushes a directory entry to stable storage. Tests
// replace it to observe or fail the sync.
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

// directorySyncError reports that a file was published but its parent
// directory could not be synced afterwards.
type directorySyncError struct {
	path  string
	cause error
}

func (err *directorySyncError) Error() string {
	return fmt.Sprintf("sync parent directory for %q: %v", err.path, err.cause)
}

func (err *directorySyncError) Unwrap() error {
	return err.cause
}

// validateLineageID accepts 1 to 128 bytes of lowercase kebab-case.
func validateLineageID(lineageID string) error {
	if len(lineageID) == 0 || len(lineageID) > 128 || !lineageIDPattern.MatchString(lineageID) {
		return errors.New("lineage_id must be a canonical lowercase kebab-case identifier of at most 128 bytes")
	}
	return nil
}

// reviewAuthorityRootIn names the authority directory inside a Git common
// directory.
func reviewAuthorityRootIn(gitCommonDir string) string {
	return filepath.Join(gitCommonDir, "lsh", "review-transactions")
}

// reviewAuthorityRoot resolves the exact worktree root of repo and returns
// the authority directory under its Git common directory together with the
// canonical root. It deletes the pre-rename store on the way but creates
// nothing.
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

// removeLegacyReviewStore deletes <common>/gentle-ai when anything exists
// there. A failure only prints a warning; the next resolution tries again.
func removeLegacyReviewStore(gitCommonDir string) {
	legacy := filepath.Join(gitCommonDir, "gentle-ai")
	if _, err := os.Lstat(legacy); err != nil {
		return
	}
	if err := os.RemoveAll(legacy); err != nil {
		_, _ = fmt.Fprintf(legacyStoreWarnings, "lsh: could not remove the legacy gentle-ai review store %q (%v); delete it by hand\n", legacy, err)
	}
}

// snapshotsEqual compares every snapshot field except UnbornHead; nil and
// empty slices compare equal.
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

// SnapshotsEqualExact is snapshotsEqual plus an equal UnbornHead.
func SnapshotsEqualExact(previous, next Snapshot) bool {
	return snapshotsEqual(previous, next) && previous.UnbornHead == next.UnbornHead
}

// SyncReviewDirectory syncs a directory and tolerates filesystems that do
// not support directory sync.
func SyncReviewDirectory(path string) error {
	err := syncReviewDirectory(path)
	if err == nil || errors.Is(err, syscall.EINVAL) || errors.Is(err, errors.ErrUnsupported) {
		return nil
	}
	return err
}

// mkdirAllSync creates path and its missing ancestors, syncing the parent of
// every directory it creates (top down). Existing directories, including
// symlinks to directories, are accepted without a sync.
func mkdirAllSync(path string, mode os.FileMode) error {
	path = filepath.Clean(path)
	parent := filepath.Dir(path)
	if parent == path {
		return nil
	}
	if err := mkdirAllSync(parent, mode); err != nil {
		return err
	}
	if err := os.Mkdir(path, mode); err != nil {
		if !errors.Is(err, fs.ErrExist) {
			return err
		}
		info, statErr := os.Stat(path)
		if statErr != nil {
			return statErr
		}
		if !info.IsDir() {
			return &os.PathError{Op: "mkdir", Path: path, Err: syscall.ENOTDIR}
		}
		return nil
	}
	return SyncReviewDirectory(parent)
}

// writeAtomic publishes payload at path with exactly mode: a synced
// temporary file in the destination directory is renamed over the target,
// and the directory is synced afterwards.
func writeAtomic(path string, payload []byte, mode os.FileMode) error {
	directory := filepath.Dir(path)
	if err := mkdirAllSync(directory, 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(directory, ".atomic-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer func() { _ = os.Remove(temporaryPath) }()
	if err := temporary.Chmod(mode); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(payload); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := replaceFileAtomic(temporaryPath, path); err != nil {
		return err
	}
	if err := SyncReviewDirectory(directory); err != nil {
		return &directorySyncError{path: path, cause: err}
	}
	return nil
}
