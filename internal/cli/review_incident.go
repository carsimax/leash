package cli

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// Git ownership refusal vocabulary.
const (
	gitDieExitCode       = 128
	gitSafeDirectoryHint = "git config --global --add safe.directory "

	reviewGitTrustRefusalCode   = "git_repository_untrusted"
	reviewGitTrustRefusalAction = "Git declined to open the bound repository in this process because it is owned by a different account; lsh never provisions a safe.directory exception and never bypasses that protection. Restart the host process under a Git context that already trusts that repository, then retry the same exact binding"

	reviewAuthorityNewerReleaseCode = "review_authority_newer_release"
)

// Remaining opaque repository-context codes and actions.
const (
	r7NewerReleaseAction          = "upgrade this lsh, or invoke the newer build directly; an editor plugin resolves lsh from PATH, so run `which -a lsh` and make the newer build the one it finds first"
	r7Rctx2ResolutionCode         = "rctx2_resolution_failed"
	r7Rctx2ResolutionAction       = "inspect the underlying cause; verify --cwd names the intended repository and that its active authority matches the exact native binding; refreshing alone may not repair repository or authority failures"
	r7Rctx2BindingUnusableCode    = "rctx2_binding_unusable"
	r7Rctx2BindingUnusableAct     = "the handle is structurally invalid or does not match the supplied repository and binding; verify --cwd, then refresh the exact native next_transition without reconstructing its tokens"
	r7RepositoryContextCode       = "repository_context_unavailable"
	r7OpaqueContextRefresh        = "refresh the exact native next_transition before retrying"
	r7AuthorityUnavailableCode    = "repository_context_authority_unavailable"
	reviewOpaqueContextCauseLimit = 512
)

// reviewOpaqueContextOperationError is a typed, path-free failure of an
// operation bound by a provider-issued repository context.
type reviewOpaqueContextOperationError struct {
	Code   string
	Action string
	Cause  string
}

func (err *reviewOpaqueContextOperationError) Error() string {
	if err.Cause == "" {
		return err.Code + ": provider-issued review repository context operation failed; " + err.Action
	}
	return err.Code + ": provider-issued review repository context operation failed; cause: " + err.Cause + "; " + err.Action
}

// reviewOpaqueContextCause returns a preflight-classified opaque failure whose
// cause is flattened and scrubbed.
func reviewOpaqueContextCause(code, action string, cause error) error {
	return reviewPreflightError(&reviewOpaqueContextOperationError{
		Code: code, Action: action, Cause: reviewScrubOpaqueContextCause(cause),
	})
}

// reviewOpaqueContextCauseChain flattens an unwrap chain into one message,
// dropping blank links and links already contained in what was collected.
func reviewOpaqueContextCauseChain(err error) string {
	var collected string
	for current := err; current != nil; current = errors.Unwrap(current) {
		message := strings.TrimSpace(current.Error())
		if message == "" || strings.Contains(collected, message) {
			continue
		}
		if collected == "" {
			collected = message
		} else {
			collected += ": " + message
		}
	}
	return collected
}

// reviewScrubOpaqueContextCause scrubs the flattened cause and bounds it to
// reviewOpaqueContextCauseLimit runes.
func reviewScrubOpaqueContextCause(err error) string {
	scrubbed := reviewScrubDefectReportField(reviewOpaqueContextCauseChain(err))
	if utf8.RuneCountInString(scrubbed) <= reviewOpaqueContextCauseLimit {
		return scrubbed
	}
	runes := []rune(scrubbed)
	return string(runes[:reviewOpaqueContextCauseLimit]) + " (truncated)"
}

// resolveOpaqueReviewRepositoryRoot resolves the repository root bound by a
// provider-issued context handle.
func resolveOpaqueReviewRepositoryRoot(ctx context.Context, repo, handle string, binding reviewtransaction.ReviewRepositoryContextBinding) (string, error) {
	root, err := reviewtransaction.ResolveReviewRepositoryContext(ctx, repo, handle, binding)
	if err != nil {
		return "", reviewRepositoryContextResolutionFailure(err)
	}
	return root, nil
}

// reviewRepositoryContextResolutionFailure classifies a failed context
// resolution into the opaque failure vocabulary.
func reviewRepositoryContextResolutionFailure(err error) error {
	if reviewGitOwnershipRefusal(err) {
		return reviewPreflightError(&reviewOpaqueContextOperationError{Code: reviewGitTrustRefusalCode, Action: reviewGitTrustRefusalAction})
	}
	if errors.Is(err, reviewtransaction.ErrCompactAuthorityFromNewerRelease) {
		return reviewOpaqueContextCause(reviewAuthorityNewerReleaseCode, r7NewerReleaseAction, err)
	}
	var resolution *reviewtransaction.ReviewRepositoryContextV2ResolutionError
	if errors.As(err, &resolution) {
		return reviewOpaqueContextCause(r7Rctx2ResolutionCode, r7Rctx2ResolutionAction, err)
	}
	if errors.Is(err, reviewtransaction.ErrReviewRepositoryContextV2BindingUnusable) {
		return reviewOpaqueContextCause(r7Rctx2BindingUnusableCode, r7Rctx2BindingUnusableAct, err)
	}
	return reviewOpaqueContextCause(r7RepositoryContextCode, r7OpaqueContextRefresh, err)
}

// reviewGitOwnershipRefusal recognizes Git's dubious-ownership refusal.
func reviewGitOwnershipRefusal(err error) bool {
	var gitErr *reviewtransaction.GitCommandError
	if !errors.As(err, &gitErr) || gitErr.ExitCode != gitDieExitCode || !strings.Contains(gitErr.Output, gitSafeDirectoryHint) {
		return false
	}
	for _, line := range strings.Split(gitErr.Output, "\n") {
		line = strings.TrimRight(line, "\r")
		if !strings.HasPrefix(line, "fatal: ") {
			continue
		}
		if strings.Contains(line, "detected dubious ownership in repository at '") ||
			(strings.Contains(line, "unsafe repository ('") && strings.Contains(line, "' is owned by someone else)")) {
			return true
		}
	}
	return false
}
