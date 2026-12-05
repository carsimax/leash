// Package backup creates, lists, prunes and restores configuration snapshots.
//
// A snapshot is a directory holding a manifest.json and, when at least one
// regular file was captured, a snapshot.tar.gz with the file contents. The
// behavior of this package is specified in docs/specs/go/backup.md.
package backup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// BackupSource names the operation that took a snapshot.
type BackupSource string

const (
	BackupSourceInstall   BackupSource = "install"
	BackupSourceSync      BackupSource = "sync"
	BackupSourceUpgrade   BackupSource = "upgrade"
	BackupSourceUninstall BackupSource = "uninstall"
)

// Label returns the source's own string for a known source and
// "unknown source" for anything else.
func (s BackupSource) Label() string {
	switch s {
	case BackupSourceInstall, BackupSourceSync, BackupSourceUpgrade, BackupSourceUninstall:
		return string(s)
	default:
		return "unknown source"
	}
}

// PathKind records what stood at a snapshotted path.
type PathKind string

const (
	// PathKindUnknown is what manifests written before kinds existed carry.
	PathKindUnknown          PathKind = ""
	PathKindRegularFile      PathKind = "regular"
	PathKindDirectory        PathKind = "directory"
	PathKindSymlinkDirectory PathKind = "symlink_directory"
)

// ManifestEntry describes one snapshotted path. The JSON tags are the disk
// format.
type ManifestEntry struct {
	OriginalPath string   `json:"original_path"`
	SnapshotPath string   `json:"snapshot_path"`
	Existed      bool     `json:"existed"`
	Mode         uint32   `json:"mode,omitempty"`
	Kind         PathKind `json:"kind,omitempty"`
	LinkTarget   string   `json:"link_target,omitempty"`
}

// Manifest is the content of a snapshot's manifest.json. The JSON tags are
// the disk format; there is no version member.
type Manifest struct {
	ID               string          `json:"id"`
	CreatedAt        time.Time       `json:"created_at"`
	RootDir          string          `json:"root_dir"`
	Entries          []ManifestEntry `json:"entries"`
	Source           BackupSource    `json:"source,omitempty"`
	Description      string          `json:"description,omitempty"`
	FileCount        int             `json:"file_count,omitempty"`
	CreatedByVersion string          `json:"created_by_version,omitempty"`
	Pinned           bool            `json:"pinned,omitempty"`
	Compressed       bool            `json:"compressed,omitempty"`
	Checksum         string          `json:"checksum,omitempty"`
}

// DisplayLabel returns the one-line label shown in backup lists.
func (m Manifest) DisplayLabel() string {
	label := m.Source.Label() + " — " + m.CreatedAt.Local().Format("2006-01-02 15:04")
	if m.FileCount > 0 {
		label += fmt.Sprintf(" (%d files)", m.FileCount)
	}
	if m.Pinned {
		label = "[pinned] " + label
	}
	return label
}

// ManifestFilename is the name of the manifest inside a snapshot directory.
const ManifestFilename = "manifest.json"

// WriteManifest writes the manifest to path, creating missing parent
// directories. An existing file is rewritten in place.
func WriteManifest(path string, manifest Manifest) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create manifest directory %q: %w", path, err)
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal manifest: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write manifest %q: %w", path, err)
	}
	return nil
}

// ReadManifest loads a manifest of any generation. Nothing is validated.
func ReadManifest(path string) (Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, fmt.Errorf("read manifest %q: %w", path, err)
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("unmarshal manifest %q: %w", path, err)
	}
	return manifest, nil
}

// BackupRootFn returns the directory that holds every snapshot directory.
// It is read on each use and may be reassigned.
var BackupRootFn = func() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, ".lsh", "backups"), nil
}

// UserHomeDirFn returns the default restore root. It is read on each use and
// may be reassigned.
var UserHomeDirFn = os.UserHomeDir

const separator = string(filepath.Separator)

// strictlyInside reports whether path lies below dir, comparing the given
// spellings byte by byte. dir itself is not inside dir.
func strictlyInside(path, dir string) bool {
	return strings.HasPrefix(path, dir+separator)
}

// insideBackupRoot reports whether path lies strictly inside the backup
// root, lexically and, when the path exists, after resolving symlinks.
func insideBackupRoot(path string) bool {
	root, err := BackupRootFn()
	if err != nil {
		return false
	}
	root = filepath.Clean(root)
	path = filepath.Clean(path)
	if !strictlyInside(path, root) {
		return false
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		// Nothing to resolve yet (or a dangling final link): the lexical
		// check stands.
		return true
	}
	if resolvedRoot, err := filepath.EvalSymlinks(root); err == nil {
		root = resolvedRoot
	}
	return strictlyInside(resolved, root)
}

var errNoRootDir = errors.New("backup has no root directory")

// DeleteBackup removes the snapshot directory named by the manifest, provided
// it lies inside the backup root.
func DeleteBackup(manifest Manifest) error {
	if manifest.RootDir == "" {
		return errNoRootDir
	}
	if err := guardBackupDir(manifest.RootDir); err != nil {
		return err
	}
	return os.RemoveAll(manifest.RootDir)
}

// guardBackupDir refuses a directory that is not strictly inside the backup
// root. The message quotes the directory as given.
func guardBackupDir(dir string) error {
	if _, err := BackupRootFn(); err != nil {
		return fmt.Errorf("validate backup root dir: %w", err)
	}
	if !insideBackupRoot(dir) {
		return fmt.Errorf("backup RootDir %q is outside the expected backup directory — refusing to delete", dir)
	}
	return nil
}

// RenameBackup stores the given manifest with a new description.
func RenameBackup(manifest Manifest, newDescription string) error {
	manifest.Description = newDescription
	return rewriteManifest(manifest)
}

// TogglePin stores the given manifest with its pinned flag inverted.
func TogglePin(manifest Manifest) error {
	manifest.Pinned = !manifest.Pinned
	return rewriteManifest(manifest)
}

func rewriteManifest(manifest Manifest) error {
	if manifest.RootDir == "" {
		return errNoRootDir
	}
	return WriteManifest(filepath.Join(manifest.RootDir, ManifestFilename), manifest)
}
