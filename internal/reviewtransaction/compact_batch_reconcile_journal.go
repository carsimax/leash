package reviewtransaction

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// compactBatchReconcileMarker is the file name a retired batch reconciliation
// provider left in the authority root while a batch was prepared. Nothing in
// this build creates it; its presence only blocks authority access.
const compactBatchReconcileMarker = "batch-reconcile-journal.json"

// ErrCompactBatchReconcilePrepared reports that the authority root still
// holds a batch reconciliation marker.
var ErrCompactBatchReconcilePrepared = errors.New("compact batch reconciliation is prepared; exact replay is required")

// compactBatchReconcileMarkerPath names the marker inside an authority root.
func compactBatchReconcileMarkerPath(base string) string {
	return filepath.Join(base, compactBatchReconcileMarker)
}

// ensureNoPreparedCompactBatchReconciliation refuses while any entry exists
// at the marker path. It only inspects the path: the marker is never read,
// written or removed here. A path that cannot be inspected counts as a
// prepared batch, and the inspection error itself is not kept.
func ensureNoPreparedCompactBatchReconciliation(base string) error {
	_, err := os.Lstat(compactBatchReconcileMarkerPath(base))
	if err == nil {
		return ErrCompactBatchReconcilePrepared
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return fmt.Errorf("%w: inspect global marker", ErrCompactBatchReconcilePrepared)
}
