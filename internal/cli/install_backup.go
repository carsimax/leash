package cli

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
)

// prepareBackupStep snapshots every path the run may change before anything
// is applied. When the targets equal the latest snapshot, no new persistent
// snapshot is made: a temporary one serves the rollback instead.
type prepareBackupStep struct {
	id          string
	snapshotter backup.Snapshotter
	snapshotDir string
	targets     []string
	targetErr   error
	state       *runtimeState
	backupRoot  string
	deferPrune  bool
	source      backup.BackupSource
	description string
	appVersion  string
}

func (s prepareBackupStep) ID() string { return s.id }

func (s prepareBackupStep) Run() error {
	if s.targetErr != nil {
		return fmt.Errorf("resolve backup targets: %w", s.targetErr)
	}
	if s.backupRoot != "" && s.duplicatesLatestSnapshot() {
		return s.takeTransactionSnapshot()
	}

	manifest, err := s.snapshotter.Create(s.snapshotDir, s.targets)
	if err != nil {
		return fmt.Errorf("create backup snapshot: %w", err)
	}
	if s.source != "" || s.appVersion != "" {
		manifest.Source = s.source
		manifest.Description = s.description
		manifest.CreatedByVersion = s.appVersion
		if err := backup.WriteManifest(filepath.Join(s.snapshotDir, backup.ManifestFilename), manifest); err != nil {
			log.Printf("backup: write snapshot metadata: %v", err)
		}
	}
	if s.state != nil {
		s.state.manifest = manifest
	}
	if s.backupRoot == "" {
		return nil
	}
	if s.state != nil && filepath.Dir(filepath.Clean(manifest.RootDir)) == filepath.Clean(s.backupRoot) {
		created := manifest
		s.state.createdSnapshot = &created
	}
	if s.deferPrune {
		if s.state != nil {
			s.state.pendingPruneRoot = s.backupRoot
		}
		return nil
	}
	if _, err := backup.Prune(s.backupRoot, backup.DefaultRetentionCount); err != nil {
		log.Printf("backup: prune %s: %v", s.backupRoot, err)
	}
	return nil
}

// duplicatesLatestSnapshot reports whether the latest snapshot already holds
// exactly the current content of exactly these targets.
func (s prepareBackupStep) duplicatesLatestSnapshot() bool {
	checksum, err := backup.ComputeChecksum(s.targets)
	if err != nil {
		log.Printf("backup: compute checksum: %v", err)
		return false
	}
	if checksum == "" {
		return false
	}
	latest, found, err := backup.DuplicateManifest(s.backupRoot, checksum)
	if err != nil {
		log.Printf("backup: look up duplicate snapshot: %v", err)
		return false
	}
	return found && manifestTargetsMatch(latest, s.targets)
}

// takeTransactionSnapshot snapshots the targets into a temporary directory
// that only serves this run's rollback.
func (s prepareBackupStep) takeTransactionSnapshot() error {
	dir, err := os.MkdirTemp("", "lsh-rollback-*")
	if err != nil {
		return fmt.Errorf("create transaction snapshot directory: %w", err)
	}
	manifest, err := s.snapshotter.Create(dir, s.targets)
	if err != nil {
		_ = os.RemoveAll(dir)
		return fmt.Errorf("create transaction snapshot: %w", err)
	}
	if s.state == nil {
		_ = os.RemoveAll(dir)
		return nil
	}
	s.state.manifest = manifest
	s.state.rollbackSnapshotDir = dir
	return nil
}

// manifestTargetsMatch reports whether manifest recorded exactly the cleaned
// targets.
func manifestTargetsMatch(manifest backup.Manifest, targets []string) bool {
	recorded := make([]string, 0, len(manifest.Entries))
	for _, entry := range manifest.Entries {
		recorded = append(recorded, filepath.Clean(entry.OriginalPath))
	}
	wanted := make([]string, 0, len(targets))
	for _, target := range targets {
		wanted = append(wanted, filepath.Clean(target))
	}
	slices.Sort(recorded)
	slices.Sort(wanted)
	return slices.Equal(slices.Compact(recorded), slices.Compact(wanted))
}

// rollbackRestoreStep is the first apply step: it changes nothing, and its
// rollback restores the snapshot taken in prepare.
type rollbackRestoreStep struct {
	id           string
	state        *runtimeState
	homeDir      string
	workspaceDir string
}

func (s rollbackRestoreStep) ID() string { return s.id }

func (s rollbackRestoreStep) Run() error { return nil }

func (s rollbackRestoreStep) Rollback() error {
	defer s.state.cleanupRollbackSnapshot()
	if s.state == nil || len(s.state.manifest.Entries) == 0 {
		return nil
	}
	return backup.RestoreService{Roots: rollbackRoots(s.homeDir, s.workspaceDir)}.Restore(s.state.manifest)
}

// rollbackRoots are the directories a restore may touch: the home and a
// distinct workspace.
func rollbackRoots(homeDir, workspaceDir string) []string {
	roots := []string{homeDir}
	if workspaceDir != "" && filepath.Clean(workspaceDir) != filepath.Clean(homeDir) {
		roots = append(roots, workspaceDir)
	}
	return roots
}
