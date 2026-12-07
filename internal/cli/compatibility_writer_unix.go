package cli

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"golang.org/x/sys/unix"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

const (
	// compatibilityMaxCompareSize caps the destination read for comparison.
	compatibilityMaxCompareSize = 16 << 20
	// compatibilityTempAttempts bounds the search for an unused temp name.
	compatibilityTempAttempts = 10
	// compatibilityCreatedDirMode is the mode of directories the writer adds.
	compatibilityCreatedDirMode = 0o700
)

// compatibilityDirectoryWriter writes files below the compatibility skills
// directory without following symlinks.
type compatibilityDirectoryWriter interface {
	Write(string, []byte, fs.FileMode) (filemerge.WriteResult, error)
	Close() error
}

// physicalCompatibilityWriter holds a descriptor of the skills directory;
// every operation is relative to it, so a path component swapped for a
// symlink after validation cannot redirect a write.
type physicalCompatibilityWriter struct {
	skillDir string
	rootFD   int
}

// newCompatibilityDirectoryWriter opens homeDir, then .agents and skills
// inside it without following symlinks.
func newCompatibilityDirectoryWriter(homeDir, skillDir string) (compatibilityDirectoryWriter, error) {
	homeFD, err := unix.Open(homeDir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("open compatibility home directory %q: %w", homeDir, err)
	}
	agentsFD, err := openPhysicalCompatibilityDirectory(homeFD, ".agents")
	_ = unix.Close(homeFD)
	if err != nil {
		return nil, err
	}
	skillsFD, err := openPhysicalCompatibilityDirectory(agentsFD, "skills")
	_ = unix.Close(agentsFD)
	if err != nil {
		return nil, err
	}
	return &physicalCompatibilityWriter{skillDir: skillDir, rootFD: skillsFD}, nil
}

func (w *physicalCompatibilityWriter) Close() error {
	if w.rootFD < 0 {
		return nil
	}
	err := unix.Close(w.rootFD)
	w.rootFD = -1
	return err
}

func (w *physicalCompatibilityWriter) Write(path string, content []byte, perm fs.FileMode) (filemerge.WriteResult, error) {
	parts, inside := compatibilityRelativeParts(w.skillDir, path)
	if !inside {
		// refusal:by-design operator-knowledge: only the caller knows which destination it meant inside the skills directory
		return filemerge.WriteResult{}, fmt.Errorf("compatibility destination %q escapes %q", path, w.skillDir)
	}
	dirFD, err := w.openParentDirectory(parts[:len(parts)-1])
	if err != nil {
		return filemerge.WriteResult{}, err
	}
	defer unix.Close(dirFD)

	name := parts[len(parts)-1]
	current, exists, err := readPhysicalCompatibilityFile(dirFD, name)
	if err != nil {
		return filemerge.WriteResult{}, err
	}
	if exists && bytes.Equal(current, content) {
		return filemerge.WriteResult{}, nil
	}
	if err := replaceCompatibilityFile(dirFD, name, path, content, perm); err != nil {
		return filemerge.WriteResult{}, err
	}
	result := filemerge.WriteResult{Changed: true, Created: !exists}
	landed, found, err := readPhysicalCompatibilityFile(dirFD, name)
	if err != nil {
		return result, err
	}
	if !found || !bytes.Equal(landed, content) {
		// refusal:by-design world-action: something else changed the destination between the rename and the read-back
		return result, fmt.Errorf("replace compatibility destination %q: the replacement did not land", path)
	}
	if err := unix.Fsync(dirFD); err != nil {
		return result, fmt.Errorf("sync compatibility parent directory for %q: %w", path, err)
	}
	return result, nil
}

// openParentDirectory opens, below the root, each directory of dirs in turn,
// creating the missing ones. The caller closes the returned descriptor.
func (w *physicalCompatibilityWriter) openParentDirectory(dirs []string) (int, error) {
	current, err := unix.Dup(w.rootFD)
	if err != nil {
		return -1, fmt.Errorf("open physical compatibility directory %q: %w", ".", err)
	}
	for _, name := range dirs {
		next, err := openOrCreateCompatibilityDirectory(current, name)
		_ = unix.Close(current)
		if err != nil {
			return -1, err
		}
		current = next
	}
	return current, nil
}

func openOrCreateCompatibilityDirectory(parentFD int, name string) (int, error) {
	fd, err := openDirectoryNoFollow(parentFD, name)
	if errors.Is(err, unix.ENOENT) {
		if mkErr := unix.Mkdirat(parentFD, name, compatibilityCreatedDirMode); mkErr != nil && !errors.Is(mkErr, unix.EEXIST) {
			return -1, fmt.Errorf("create physical compatibility directory %q: %w", name, mkErr)
		}
		fd, err = openDirectoryNoFollow(parentFD, name)
	}
	if err != nil {
		return -1, fmt.Errorf("open physical compatibility directory %q: %w", name, err)
	}
	return fd, nil
}

func openPhysicalCompatibilityDirectory(parentFD int, name string) (int, error) {
	fd, err := openDirectoryNoFollow(parentFD, name)
	if err != nil {
		return -1, fmt.Errorf("open physical compatibility directory %q: %w", name, err)
	}
	return fd, nil
}

func openDirectoryNoFollow(parentFD int, name string) (int, error) {
	return unix.Openat(parentFD, name, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
}

// readPhysicalCompatibilityFile reads name inside dirFD without following a
// symlink. A missing file reports exists == false.
func readPhysicalCompatibilityFile(dirFD int, name string) (content []byte, exists bool, err error) {
	fd, err := unix.Openat(dirFD, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if errors.Is(err, unix.ENOENT) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("open physical compatibility destination %q: %w", name, err)
	}
	defer unix.Close(fd)

	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil {
		return nil, false, fmt.Errorf("stat compatibility destination %q: %w", name, err)
	}
	if stat.Mode&unix.S_IFMT != unix.S_IFREG {
		// refusal:by-design world-action: the fix is replacing the non-file at the destination, which no lsh command does
		return nil, false, fmt.Errorf("compatibility destination %q must be a regular file", name)
	}
	if stat.Size > compatibilityMaxCompareSize {
		// refusal:by-design world-action: the oversized destination must be inspected and shrunk or removed by hand
		return nil, false, fmt.Errorf("compatibility destination %q exceeds max atomic compare size %d bytes", name, compatibilityMaxCompareSize)
	}
	data := make([]byte, 0, stat.Size)
	chunk := make([]byte, 32<<10)
	for {
		n, err := unix.Read(fd, chunk)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return nil, false, fmt.Errorf("read compatibility destination %q: %w", name, err)
		}
		if n == 0 {
			break
		}
		data = append(data, chunk[:n]...)
		if len(data) > compatibilityMaxCompareSize {
			// refusal:by-design world-action: the destination grew past the limit while it was read and must be inspected by hand
			return nil, false, fmt.Errorf("compatibility destination %q exceeds max atomic compare size %d bytes", name, compatibilityMaxCompareSize)
		}
	}
	return data, true, nil
}

// replaceCompatibilityFile writes content to a fresh temporary file next to
// name, gives it exactly perm, syncs it and renames it over name. The
// temporary file is removed on every failure before the rename.
func replaceCompatibilityFile(dirFD int, name, path string, content []byte, perm fs.FileMode) error {
	tempName, fd, err := createCompatibilityTempFile(dirFD)
	if err != nil {
		return err
	}
	tempPath := filepath.Join(filepath.Dir(path), tempName)
	open, renamed := true, false
	defer func() {
		if open {
			_ = unix.Close(fd)
		}
		if !renamed {
			_ = unix.Unlinkat(dirFD, tempName, 0)
		}
	}()

	if err := writeAllCompatibility(fd, content); err != nil {
		return fmt.Errorf("write compatibility temp file %q: %w", tempPath, err)
	}
	if err := unix.Fchmod(fd, uint32(perm.Perm())); err != nil {
		return fmt.Errorf("set compatibility temp file permissions for %q: %w", tempPath, err)
	}
	if err := unix.Fsync(fd); err != nil {
		return fmt.Errorf("sync compatibility temp file %q: %w", tempPath, err)
	}
	open = false
	if err := unix.Close(fd); err != nil {
		return fmt.Errorf("close compatibility temp file %q: %w", tempPath, err)
	}
	if err := unix.Renameat(dirFD, tempName, dirFD, name); err != nil {
		return fmt.Errorf("replace compatibility destination %q: %w", path, err)
	}
	renamed = true
	return nil
}

// createCompatibilityTempFile creates a new .lsh-<24 hex>.tmp file inside
// dirFD exclusively.
func createCompatibilityTempFile(dirFD int) (string, int, error) {
	for attempt := 0; attempt < compatibilityTempAttempts; attempt++ {
		random := make([]byte, 12)
		if _, err := rand.Read(random); err != nil {
			return "", -1, fmt.Errorf("generate compatibility temp file name: %w", err)
		}
		name := ".lsh-" + hex.EncodeToString(random) + ".tmp"
		fd, err := unix.Openat(dirFD, name, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
		if errors.Is(err, unix.EEXIST) {
			continue
		}
		if err != nil {
			return "", -1, fmt.Errorf("create compatibility temp file: %w", err)
		}
		return name, fd, nil
	}
	// refusal:by-design world-action: every generated name already existed, so the directory needs inspection by hand
	return "", -1, errors.New("create compatibility temp file: exhausted unique names")
}

func writeAllCompatibility(fd int, content []byte) error {
	for len(content) > 0 {
		n, err := unix.Write(fd, content)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return err
		}
		content = content[n:]
	}
	return nil
}
