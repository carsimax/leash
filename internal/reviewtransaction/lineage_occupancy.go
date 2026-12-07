package reviewtransaction

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ExactReviewLineageOccupied reports whether any object exists at the exact
// lineage path of a known version root. It never loads or locks anything.
func ExactReviewLineageOccupied(ctx context.Context, repo, lineageID string) (bool, error) {
	if err := validateLineageID(lineageID); err != nil {
		return false, err
	}
	base, _, err := reviewAuthorityRoot(ctx, repo)
	if err != nil {
		return false, err
	}
	for _, version := range []string{"v2", "v3"} {
		_, err := os.Lstat(filepath.Join(base, version, lineageID))
		if err == nil {
			return true, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return false, fmt.Errorf("inspect exact review lineage %q in %s: %w", lineageID, version, err)
		}
	}
	return false, nil
}

// ExactReviewLineageForeignWorktree reports whether the lineage's frozen START
// was taken in a worktree other than the one repo resolves to. A missing or
// unreadable record is not foreign.
func ExactReviewLineageForeignWorktree(ctx context.Context, repo, lineageID string) (bool, error) {
	store, err := CompactAuthoritativeStore(ctx, repo, lineageID)
	if err != nil {
		return false, err
	}
	record, err := store.LoadContext(ctx)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) && IsCompactAuthorityOperationalFailure(err) {
			return false, err
		}
		return false, nil
	}
	binding := record.State.InitialAtomicStart
	if binding == nil {
		return false, nil
	}
	lease, err := OpenRepositoryIdentityLease(ctx, repo)
	if err != nil {
		return false, err
	}
	return binding.WorktreeIdentity != lease.Identity().RepositoryRef, nil
}
