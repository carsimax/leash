package backup

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// emptyChecksum is the SHA-256 of zero bytes, recorded when a snapshot holds
// no file content.
const emptyChecksum = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// Snapshotter captures paths into a snapshot directory.
type Snapshotter struct {
	now func() time.Time
}

// NewSnapshotter returns a snapshotter that reads the wall clock.
func NewSnapshotter() Snapshotter {
	return Snapshotter{now: time.Now}
}

// Create snapshots paths into snapshotDir and returns the manifest it wrote.
// Directories are recorded, not captured.
func (s Snapshotter) Create(snapshotDir string, paths []string) (Manifest, error) {
	if err := os.MkdirAll(snapshotDir, 0o755); err != nil {
		return Manifest{}, fmt.Errorf("create snapshot directory %q: %w", snapshotDir, err)
	}

	clock := s.now
	if clock == nil {
		clock = time.Now
	}
	manifest := Manifest{
		ID:        filepath.Base(snapshotDir),
		CreatedAt: clock().UTC(),
		RootDir:   snapshotDir,
		Entries:   make([]ManifestEntry, 0, len(paths)),
	}

	var archived []ArchiveEntry
	var sources []string
	for _, path := range paths {
		entry, err := classifyPath(filepath.Clean(path))
		if err != nil {
			return Manifest{}, err
		}
		manifest.Entries = append(manifest.Entries, entry)
		if entry.SnapshotPath != "" {
			archived = append(archived, ArchiveEntry{
				RelPath:    entry.SnapshotPath,
				SourcePath: entry.OriginalPath,
				Mode:       os.FileMode(entry.Mode),
			})
			sources = append(sources, entry.OriginalPath)
		}
	}

	manifest.FileCount = len(archived)
	manifest.Checksum = emptyChecksum
	if len(archived) > 0 {
		archivePath := filepath.Join(snapshotDir, ArchiveFilename)
		if err := CreateArchive(archivePath, archived); err != nil {
			return Manifest{}, fmt.Errorf("create archive %q: %w", archivePath, err)
		}
		manifest.Compressed = true
		checksum, err := ComputeChecksum(sources)
		if err != nil {
			log.Printf("backup: compute checksum: %v", err)
			checksum = ""
		}
		manifest.Checksum = checksum
	}

	if err := WriteManifest(filepath.Join(snapshotDir, ManifestFilename), manifest); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

// classifyPath inspects an already cleaned path, without following a final
// symlink, and returns its manifest entry. An entry with a SnapshotPath is
// one whose content goes into the archive.
func classifyPath(path string) (ManifestEntry, error) {
	entry := ManifestEntry{OriginalPath: path}

	info, err := os.Lstat(path)
	if err != nil {
		if isAbsence(err) {
			entry.Kind = PathKindRegularFile
			return entry, nil
		}
		return ManifestEntry{}, fmt.Errorf("lstat source path %q: %w", path, err)
	}

	mode := info.Mode()
	switch {
	case mode.IsRegular():
		return capturedFile(entry, mode), nil
	case mode.IsDir():
		entry.Existed = true
		entry.Kind = PathKindDirectory
		entry.Mode = uint32(mode)
		return entry, nil
	case mode&fs.ModeSymlink != 0:
		target, err := os.Readlink(path)
		if err != nil {
			return ManifestEntry{}, fmt.Errorf("read symlink %q: %w", path, err)
		}
		resolved, err := os.Stat(path)
		switch {
		case err != nil:
			// Dangling: nothing to capture and nothing to remove later.
		case resolved.IsDir():
			entry.Existed = true
			entry.Kind = PathKindSymlinkDirectory
			entry.Mode = uint32(mode.Perm())
			entry.LinkTarget = target
		case resolved.Mode().IsRegular():
			return capturedFile(entry, resolved.Mode()), nil
		}
		return entry, nil
	default:
		// Sockets, FIFOs and devices are neither captured nor removed.
		return entry, nil
	}
}

func capturedFile(entry ManifestEntry, mode fs.FileMode) ManifestEntry {
	entry.Existed = true
	entry.Kind = PathKindRegularFile
	entry.Mode = uint32(mode)
	entry.SnapshotPath = archiveMemberName(entry.OriginalPath)
	return entry
}

// archiveMemberName maps a cleaned source path to its archive member name:
// "files/" plus the path without its leading separator, with forward slashes.
func archiveMemberName(cleanPath string) string {
	return "files/" + filepath.ToSlash(strings.TrimPrefix(cleanPath, separator))
}

// isAbsence reports whether err means nothing can be at the path: it does
// not exist, or an ancestor is a regular file.
func isAbsence(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}
