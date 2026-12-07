package cli

import (
	"context"
	"errors"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// resolveReviewMutationRoot resolves the repository root of cwd for a verb
// that changes review authority, refusing while the switch is off.
func resolveReviewMutationRoot(ctx context.Context, cwd string) (string, error) {
	return resolveReviewOperationRoot(ctx, cwd, reviewtransaction.RDDOperationMutate)
}

// resolveReviewOperationRoot resolves the root first and only then consults
// the switch for the given operation.
func resolveReviewOperationRoot(ctx context.Context, cwd string, operation reviewtransaction.RDDOperation) (string, error) {
	root, err := reviewtransaction.SnapshotBuilder{Repo: cwd}.ResolveRepositoryRoot(ctx)
	if err != nil {
		return "", err
	}
	switch operation {
	case reviewtransaction.RDDOperationMutate:
		err = authorizeReviewAuthorityMutation(ctx, root)
	case reviewtransaction.RDDOperationAbandon:
		err = r5AuthorizeReviewRDDOperation(ctx, root, operation)
		if err == nil {
			err = authorizeManagedReviewerAssets()
		}
	default:
		err = r5AuthorizeReviewRDDOperation(ctx, root, operation)
	}
	if err != nil {
		return "", err
	}
	return root, nil
}

// authorizeReviewAuthorityMutation applies the switch and the managed-asset
// gate in front of any authority change.
func authorizeReviewAuthorityMutation(ctx context.Context, repo string) error {
	if err := r5AuthorizeReviewRDDOperation(ctx, repo, reviewtransaction.RDDOperationMutate); err != nil {
		return err
	}
	return authorizeManagedReviewerAssets()
}

func r5AuthorizeReviewRDDOperation(ctx context.Context, repo string, operation reviewtransaction.RDDOperation) error {
	global, err := readGlobalRDDMode()
	if err != nil {
		return err
	}
	_, err = reviewtransaction.AuthorizeRDDOperation(ctx, repo, global, operation)
	return reviewModeUnreadable(ctx, repo, global, err)
}

// reviewDrivenDevelopmentDisabled reports whether the switch is off for repo.
// A resolution failure counts as enabled; only an unsafe path is reported.
func reviewDrivenDevelopmentDisabled(ctx context.Context, repo string) (bool, error) {
	status, err := reviewModeStatus(ctx, repo)
	if err != nil {
		var unsafe *reviewtransaction.UnsafeRARPathError
		if errors.As(err, &unsafe) {
			return false, err
		}
		return false, nil
	}
	return !status.Enabled(), nil
}
