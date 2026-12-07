package reviewtransaction

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// PrepareReviewRepositoryRoot returns the repository root for workspace.
// When workspace is a directory that no repository covers and that has no
// .git entry on its way to the filesystem root, Git is initialized in the
// workspace itself first. Existing but unusable Git metadata is never
// touched.
func PrepareReviewRepositoryRoot(ctx context.Context, workspace string) (string, error) {
	defer StartStatusPhase(ctx, StatusPhaseRepositoryIdentityResolution)()
	builder := SnapshotBuilder{Repo: workspace}
	root, resolveErr := builder.ResolveRepositoryRoot(ctx)
	if resolveErr == nil {
		return root, nil
	}
	if !ReviewRootResolutionReportsNoRepository(resolveErr) {
		return "", resolveErr
	}
	canonical, err := canonicalRepositoryPath(workspace)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(canonical)
	if err != nil || !info.IsDir() {
		return "", resolveErr
	}
	present, err := reviewWorkspaceHasGitMetadata(canonical)
	if err != nil || present {
		return "", resolveErr
	}
	if _, probeErr := runGitIsolated(ctx, canonical, nil, nil, "rev-parse", "--is-inside-work-tree"); !reviewIsolatedProbeReportsNoRepository(probeErr) {
		return "", resolveErr
	}
	if _, err := runGitIsolated(ctx, canonical, nil, nil, "init", "--quiet"); err != nil {
		return "", err
	}
	return builder.ResolveRepositoryRoot(ctx)
}

// reviewWorkspaceHasGitMetadata reports whether any directory from
// workspace up to the filesystem root holds a .git entry of any kind.
func reviewWorkspaceHasGitMetadata(workspace string) (bool, error) {
	directory := filepath.Clean(workspace)
	for {
		if _, err := os.Lstat(filepath.Join(directory, ".git")); err == nil {
			return true, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return false, err
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			return false, nil
		}
		directory = parent
	}
}

// ReviewRootResolutionReportsNoRepository reports whether err is the exit
// 128 of the top-level probe, i.e. no repository covers the path.
func ReviewRootResolutionReportsNoRepository(err error) bool {
	return reviewGitCommandExited128(err, "rev-parse", "--show-toplevel")
}

// reviewIsolatedProbeReportsNoRepository is the same classification for the
// isolated work-tree probe.
func reviewIsolatedProbeReportsNoRepository(err error) bool {
	return reviewGitCommandExited128(err, "rev-parse", "--is-inside-work-tree")
}

// reviewGitCommandExited128 reports whether err carries a Git command that
// exited 128 with exactly args.
func reviewGitCommandExited128(err error, args ...string) bool {
	var commandErr *GitCommandError
	if !errors.As(err, &commandErr) || commandErr.ExitCode != 128 || len(commandErr.Args) != len(args) {
		return false
	}
	for index, arg := range args {
		if commandErr.Args[index] != arg {
			return false
		}
	}
	return true
}
