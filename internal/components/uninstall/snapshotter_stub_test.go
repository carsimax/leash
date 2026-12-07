package uninstall

import (
	"os"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
)

// stubSnapshotter stands in for the real backup snapshotter. It creates the
// snapshot directory but copies nothing, so tests stay fast and hermetic.
type stubSnapshotter struct{}

func (stubSnapshotter) Create(snapshotDir string, _ []string) (backup.Manifest, error) {
	if err := os.MkdirAll(snapshotDir, 0o755); err != nil {
		return backup.Manifest{}, err
	}
	return backup.Manifest{ID: "snapshot-001", CreatedAt: time.Now().UTC()}, nil
}

var _ Snapshotter = stubSnapshotter{}
