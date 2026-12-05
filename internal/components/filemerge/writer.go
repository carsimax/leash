// Package filemerge holds the write primitives and text merges every managed
// write goes through: durable file replacement, marker-delimited markdown
// sections, and JSON/JSONC merges that never clobber user content.
package filemerge

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// maxAtomicFileSize bounds how much of an existing destination is read for
// the "is the content already there" comparison.
const maxAtomicFileSize = 16 << 20

const (
	stagedFilePattern  = ".lsh-*.tmp"
	defaultCreateMode  = fs.FileMode(0o644)
	defaultForcedMode  = fs.FileMode(0o600)
	lockedFileFallback = fs.FileMode(0o600)
	createdParentMode  = fs.FileMode(0o700)
	relaxedParentMode  = fs.FileMode(0o755)
)

// WriteResult reports what a byte writer did to the destination.
type WriteResult struct {
	Changed bool
	Created bool
}

// StreamResult describes the bytes read back from the destination after a
// stream write.
type StreamResult struct {
	Bytes  int64
	Digest string
}

// stagedFile is the part of *os.File the durability sequence uses on the
// staged copy.
type stagedFile interface {
	io.Writer
	Name() string
	Chmod(fs.FileMode) error
	Sync() error
	Close() error
}

// Seams. Every publish goes through renameFn, every staged file through
// createStagedFile, and every parent-directory sync through syncDirFn.
var (
	renameFn = os.Rename

	createStagedFile = func(dir string) (stagedFile, error) {
		return os.CreateTemp(dir, stagedFilePattern)
	}

	syncDirFn = func(dir string) error {
		handle, err := os.Open(dir)
		if err != nil {
			return fmt.Errorf("open parent directory %q: %w", dir, err)
		}
		defer handle.Close()
		return handle.Sync()
	}
)

// WriteFileAtomic replaces path with content. An existing regular file keeps
// its mode; perm (0 means 0644) applies only when the file is created.
// Identical content leaves the file untouched.
func WriteFileAtomic(path string, content []byte, perm fs.FileMode) (WriteResult, error) {
	if perm == 0 {
		perm = defaultCreateMode
	}
	current, err := readForCompare(path)
	if err != nil {
		return WriteResult{}, err
	}
	if current.exists && bytes.Equal(current.data, content) {
		return WriteResult{}, nil
	}
	mode := perm
	if current.exists {
		mode = current.mode
		if mode == 0 {
			mode = lockedFileFallback
		}
	}
	published, err := publish(path, bytes.NewReader(content), mode)
	return WriteResult{Changed: published.landed, Created: published.landed && !current.exists}, err
}

// WriteFileAtomicMode replaces path with content and forces its mode to perm
// (0 means 0600). Identical content gets an in-place mode repair only.
func WriteFileAtomicMode(path string, content []byte, perm fs.FileMode) (WriteResult, error) {
	if perm == 0 {
		perm = defaultForcedMode
	}
	current, err := readForCompare(path)
	if err != nil {
		return WriteResult{}, err
	}
	if current.exists && bytes.Equal(current.data, content) {
		return repairMode(path, perm.Perm())
	}
	published, err := publish(path, bytes.NewReader(content), perm)
	return WriteResult{Changed: published.landed, Created: published.landed && !current.exists}, err
}

// WriteStreamAtomic replaces path with everything readable from src, mode
// perm (0 means 0644). The result describes the bytes read back from path.
func WriteStreamAtomic(path string, src io.Reader, perm fs.FileMode) (StreamResult, error) {
	published, err := publish(path, src, perm)
	if !published.landed {
		return StreamResult{}, err
	}
	return StreamResult{Bytes: published.size, Digest: published.digest}, err
}

// SyncDir flushes the directory's entries to stable storage.
func SyncDir(dir string) error {
	return syncDirFn(dir)
}

// ExistingFileMode returns the permission bits of the regular file at path,
// 0600 when it has none, and fallback for anything that is not a regular
// file.
func ExistingFileMode(path string, fallback fs.FileMode) fs.FileMode {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return fallback
	}
	if mode := info.Mode().Perm(); mode != 0 {
		return mode
	}
	return lockedFileFallback
}

// RefuseLockedSettingsFile rejects a settings path that is a symlink, not a
// regular file, or a regular file with no permission bits at all.
func RefuseLockedSettingsFile(path string) error {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("inspect settings mode %q: %w", path, err)
	case info.Mode()&fs.ModeSymlink != 0:
		return fmt.Errorf("refuse to rewrite settings %q: selected path is a symlink; select a regular settings file before retrying", path)
	case !info.Mode().IsRegular():
		return fmt.Errorf("refuse to rewrite settings %q: selected path is not a regular file; select a regular settings file before retrying", path)
	case info.Mode().Perm() == 0:
		return fmt.Errorf("refuse to rewrite locked settings %q (mode 0000); restore read/write permissions explicitly before retrying", path)
	}
	return nil
}

// existingFile is the destination as it was before a byte write.
type existingFile struct {
	exists bool
	data   []byte
	mode   fs.FileMode
}

// readForCompare reads the destination without following a symlink and
// without reading more than maxAtomicFileSize bytes.
func readForCompare(path string) (existingFile, error) {
	current, err := readRegularFile(path)
	if err != nil {
		return existingFile{}, fmt.Errorf("read existing file %q: %w", path, err)
	}
	return current, nil
}

func readRegularFile(path string) (existingFile, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return existingFile{}, nil
	}
	if err != nil {
		return existingFile{}, err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return existingFile{}, fmt.Errorf("refusing to read symlink %q", path)
	}
	tooLarge := fmt.Errorf("file %q exceeds max atomic compare size %d bytes", path, maxAtomicFileSize)
	if info.Mode().IsRegular() && info.Size() > maxAtomicFileSize {
		return existingFile{}, tooLarge
	}
	handle, err := os.Open(path)
	if err != nil {
		return existingFile{}, err
	}
	defer handle.Close()
	data, err := io.ReadAll(io.LimitReader(handle, maxAtomicFileSize+1))
	if err != nil {
		return existingFile{}, err
	}
	if len(data) > maxAtomicFileSize {
		return existingFile{}, tooLarge
	}
	return existingFile{exists: true, data: data, mode: info.Mode().Perm()}, nil
}

// repairMode sets the permission bits of an existing file in place.
func repairMode(path string, perm fs.FileMode) (WriteResult, error) {
	before, err := os.Stat(path)
	if err != nil {
		return WriteResult{}, fmt.Errorf("stat %q before setting permissions: %w", path, err)
	}
	if before.Mode().Perm() == perm {
		return WriteResult{}, nil
	}
	if err := os.Chmod(path, perm); err != nil {
		return WriteResult{}, fmt.Errorf("set permissions on %q: %w", path, err)
	}
	after, err := os.Stat(path)
	if err != nil {
		return WriteResult{Changed: true}, fmt.Errorf("read back permissions on %q: %w", path, err)
	}
	return WriteResult{Changed: after.Mode().Perm() != before.Mode().Perm()}, nil
}

// publication is the outcome of the durability sequence. landed is true only
// when the destination was read back holding the staged bytes.
type publication struct {
	landed bool
	size   int64
	digest string
}

// publish runs the durability sequence: prepare the parent, stage, copy,
// chmod, sync, close, rename, read back, sync the parent. Chmod comes before
// the file sync and the rename before the directory sync on purpose: a crash
// never exposes the file with the wrong mode, and publication is separate
// from durability.
func publish(path string, src io.Reader, mode fs.FileMode) (publication, error) {
	if mode == 0 {
		mode = defaultCreateMode
	}
	dir := filepath.Dir(path)
	if err := prepareParent(dir, path); err != nil {
		return publication{}, err
	}
	staged, err := stage(dir, path, src, mode.Perm())
	if err != nil {
		return publication{}, err
	}
	if err := renameFn(staged.name, path); err != nil {
		_ = os.Remove(staged.name)
		return publication{}, fmt.Errorf("replace %q atomically: %w", path, err)
	}
	size, digest, err := digestFile(path)
	if err != nil {
		_ = os.Remove(staged.name)
		return publication{}, fmt.Errorf("read back %q after replacement: %w", path, err)
	}
	if size != staged.size || digest != staged.digest {
		_ = os.Remove(staged.name)
		return publication{}, fmt.Errorf("replace %q atomically: the replacement did not land. The destination holds %d bytes (%s); %d bytes (%s) were written",
			path, size, digest, staged.size, staged.digest)
	}
	result := publication{landed: true, size: size, digest: digest}
	if err := SyncDir(dir); err != nil {
		return result, fmt.Errorf("sync parent directory for %q: %w", path, err)
	}
	return result, nil
}

// prepareParent makes sure the destination's directory exists, is a
// directory (possibly behind a symlink) and is writable by its owner.
func prepareParent(dir, path string) error {
	info, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(dir, createdParentMode); err != nil {
			return fmt.Errorf("create parent directories for %q: %w", path, err)
		}
		info, err = os.Lstat(dir)
	}
	if err != nil {
		return fmt.Errorf("stat parent directory for %q: %w", path, err)
	}
	target := dir
	if info.Mode()&fs.ModeSymlink != 0 {
		if target, err = filepath.EvalSymlinks(dir); err != nil {
			return fmt.Errorf("resolving symlink parent %q for %q: %w", dir, path, err)
		}
		if info, err = os.Stat(target); err != nil {
			return fmt.Errorf("stat symlink target %q for %q: %w", target, path, err)
		}
	}
	if !info.IsDir() {
		return fmt.Errorf("parent path %q for %q is not a directory", dir, path)
	}
	if info.Mode().Perm()&0o200 == 0 {
		if err := os.Chmod(target, relaxedParentMode); err != nil {
			return fmt.Errorf("relax parent directory permissions for %q: %w", path, err)
		}
	}
	return nil
}

// stagedCopy identifies a closed staged file and what was written to it.
type stagedCopy struct {
	name   string
	size   int64
	digest string
}

// stage writes src to a new staged file in dir, sets its final mode, syncs
// and closes it. On failure the staged file is removed.
func stage(dir, path string, src io.Reader, mode fs.FileMode) (stagedCopy, error) {
	file, err := createStagedFile(dir)
	if err != nil {
		return stagedCopy{}, fmt.Errorf("create temp file for %q: %w", path, err)
	}
	name := file.Name()
	closed := false
	fail := func(step string, cause error) (stagedCopy, error) {
		if !closed {
			_ = file.Close()
		}
		_ = os.Remove(name)
		return stagedCopy{}, fmt.Errorf("%s temp file for %q: %w", step, path, cause)
	}

	digest := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, digest), src)
	if err != nil {
		return fail("write", err)
	}
	if err := file.Chmod(mode); err != nil {
		return fail("set permissions on", err)
	}
	if err := file.Sync(); err != nil {
		return fail("sync", err)
	}
	closed = true
	if err := file.Close(); err != nil {
		return fail("close", err)
	}
	return stagedCopy{name: name, size: size, digest: hexDigest(digest)}, nil
}

// digestFile hashes the file at path, refusing a symlink.
func digestFile(path string) (int64, string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, "", err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return 0, "", fmt.Errorf("destination %q is a symlink", path)
	}
	handle, err := os.Open(path)
	if err != nil {
		return 0, "", err
	}
	defer handle.Close()
	digest := sha256.New()
	size, err := io.Copy(digest, handle)
	if err != nil {
		return 0, "", err
	}
	return size, hexDigest(digest), nil
}

func hexDigest(digest hash.Hash) string {
	return hex.EncodeToString(digest.Sum(nil))
}
