package cli

import (
	"context"
	"fmt"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// reviewStatusNonBlockingFindings attaches the non-blocking findings of a
// stopped compact authority. It returns nil, nil for every other target.
func reviewStatusNonBlockingFindings(ctx context.Context, root string, native reviewtransaction.TargetStatusResult) (*reviewtransaction.NonBlockingFindingSet, error) {
	stopped := native.State == reviewtransaction.StateCorrectionRequired || native.State == reviewtransaction.StateEscalated
	if native.Applicability != reviewtransaction.TargetApplicabilityCurrent || native.AuthorityVersion != reviewtransaction.AuthorityVersionCompact || !stopped {
		return nil, nil
	}
	store, err := reviewtransaction.CompactAuthoritativeStore(ctx, root, native.LineageID)
	if err != nil {
		return nil, fmt.Errorf("open review lineage for non-blocking findings: %w", err)
	}
	record, err := store.LoadContext(ctx)
	if err != nil {
		return nil, fmt.Errorf("read review lineage for non-blocking findings: %w", err)
	}
	if record.Revision != native.Revision {
		return nil, fmt.Errorf("review lineage %s changed while STATUS read it; rerun the same lsh review status command with unchanged arguments", native.LineageID)
	}
	return reviewtransaction.NonBlockingFindingSetFor(record.State), nil
}
