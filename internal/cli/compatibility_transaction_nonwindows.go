package cli

import "github.com/gentleman-programming/gentle-ai/v5/internal/model"

// compatibilityRefreshTransaction is an anchored compatibility refresh that
// owns its own snapshot. This platform has none; the interface keeps the
// install and sync code paths uniform.
type compatibilityRefreshTransaction interface {
	Run() error
	Rollback() error
	ChangedFiles() []string
	Close() error
}

// usesAnchoredCompatibilityTransaction reports whether the compatibility
// refresh runs through an anchored transaction. It never does here: the
// refresh step writes through the physical directory writer and the caller
// backs up the planned paths.
func usesAnchoredCompatibilityTransaction() bool {
	return false
}

// newCompatibilityRefreshTransaction returns no transaction on this
// platform.
func newCompatibilityRefreshTransaction(string, []model.ComponentID, model.Selection) (compatibilityRefreshTransaction, error) {
	return nil, nil
}
