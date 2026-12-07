package reviewtransaction

import "context"

// AcknowledgedBoundary is the newest first-parent ancestor of HEAD that a
// chain of terminal consumption facts proves was reviewed, with the paths that
// changed after it and whether those changes are passive.
type AcknowledgedBoundary struct {
	Commit     string
	Tree       string
	DeltaPaths []string
	Passive    bool
}

// AcknowledgedPassivePredecessor reports whether a committed base-diff target
// only adds passive (low-risk) changes on top of an acknowledged boundary.
func AcknowledgedPassivePredecessor(ctx context.Context, repo string, live Snapshot) (bool, error) {
	boundary, found, err := acknowledgedBoundaryCommit(ctx, repo, live, false)
	if err != nil || !found {
		return false, err
	}
	return boundary.Passive, nil
}

// AcknowledgedBoundaryCommit finds the acknowledged boundary of a committed
// base-diff target, preferring an acknowledgement that reaches the live tree
// exactly.
func AcknowledgedBoundaryCommit(ctx context.Context, repo string, live Snapshot) (AcknowledgedBoundary, bool, error) {
	return acknowledgedBoundaryCommit(ctx, repo, live, true)
}

func acknowledgedBoundaryCommit(ctx context.Context, repo string, live Snapshot, preferExact bool) (AcknowledgedBoundary, bool, error) {
	if live.Kind != TargetBaseDiff || len(live.IntendedUntracked) > 0 || len(live.Paths) == 0 {
		return AcknowledgedBoundary{}, false, nil
	}
	defer StartStatusPhase(ctx, StatusPhasePredecessorConsumptionAncestry)()

	builder := SnapshotBuilder{Repo: repo}
	root, err := builder.repositoryRoot(ctx)
	if err != nil {
		return AcknowledgedBoundary{}, false, err
	}
	builder.Repo = root
	headTree, err := builder.resolveTree(ctx, "HEAD")
	if err != nil || headTree != live.CandidateTree {
		return AcknowledgedBoundary{}, false, err
	}
	ancestors, err := selectorlessCommittedBaseDiffAncestors(ctx, root)
	if err != nil || len(ancestors) == 0 {
		return AcknowledgedBoundary{}, false, err
	}
	lease, err := openRepositoryIdentityLeaseAtRoot(ctx, root)
	if err != nil {
		return AcknowledgedBoundary{}, false, err
	}
	identity := lease.Identity()
	authorityBase := reviewAuthorityRootIn(identity.GitCommonDir)

	// consumed reports whether the base-diff range from one tree to another
	// was acknowledged and burned, and the paths of that range.
	consumed := func(baseTree, candidateTree string) (bool, []string, error) {
		paths, err := builder.changedPaths(ctx, baseTree, candidateTree)
		if err != nil {
			return false, nil, err
		}
		target := IdentityForComponents(TargetBaseDiff, live.Projection, baseTree, candidateTree, digestPaths(paths))
		ok, err := compactTargetConsumedAtRoot(authorityBase, identity.RepositoryRoot, target)
		return ok, paths, err
	}
	confirm := func(boundary AcknowledgedBoundary) (AcknowledgedBoundary, bool, error) {
		if err := lease.Validate(ctx); err != nil {
			return AcknowledgedBoundary{}, false, err
		}
		return boundary, true, nil
	}

	// The walk runs oldest to newest: from the live base toward HEAD.
	walk := cbAcknowledgedWalkFromBase(ancestors, live.BaseTree)
	current := walk[0]
	reached := []selectorlessCommittedBaseDiffAncestor{current}
	checked := map[string]bool{}
	for step := 0; ; step++ {
		if preferExact && !checked[current.tree] && current.tree != live.BaseTree && current.tree != live.CandidateTree {
			checked[current.tree] = true
			ok, paths, err := consumed(current.tree, live.CandidateTree)
			if err != nil {
				return AcknowledgedBoundary{}, false, err
			}
			if ok {
				return confirm(AcknowledgedBoundary{Commit: current.commit, Tree: current.tree, DeltaPaths: paths})
			}
		}
		if step+1 >= len(walk) {
			break
		}
		next := walk[step+1]
		if next.tree == current.tree {
			continue
		}
		for index := len(reached) - 1; index >= 0; index-- {
			from := reached[index]
			if from.tree == next.tree {
				continue
			}
			ok, _, err := consumed(from.tree, next.tree)
			if err != nil {
				return AcknowledgedBoundary{}, false, err
			}
			if ok {
				reached = append(reached, next)
				current = next
				break
			}
		}
	}

	if current.tree == live.BaseTree {
		return AcknowledgedBoundary{}, false, nil
	}
	delta, err := builder.changedPaths(ctx, current.tree, live.CandidateTree)
	if err != nil {
		return AcknowledgedBoundary{}, false, err
	}
	if len(delta) == 0 {
		return confirm(AcknowledgedBoundary{Commit: current.commit, Tree: current.tree})
	}
	assessment, err := builder.AssessSnapshotRisk(ctx, Snapshot{
		Kind:                        TargetBaseDiff,
		Projection:                  live.Projection,
		BaseTree:                    current.tree,
		CandidateTree:               live.CandidateTree,
		GeneratedPathInterpretation: live.GeneratedPathInterpretation,
		Paths:                       delta,
		PathsDigest:                 digestPaths(delta),
	})
	if err != nil {
		return AcknowledgedBoundary{}, false, err
	}
	// guard:population acknowledged-passive-delta too-loose: a delta is suppressed as passive only when the risk assessment of exactly the post-boundary paths is low
	return confirm(AcknowledgedBoundary{Commit: current.commit, Tree: current.tree, DeltaPaths: delta, Passive: assessment.Level == RiskLow})
}

// cbAcknowledgedWalkFromBase orders the ancestors from the entry whose tree is
// the live base toward HEAD. A base outside the window becomes a synthetic
// entry, without a commit, older than every ancestor.
func cbAcknowledgedWalkFromBase(ancestors []selectorlessCommittedBaseDiffAncestor, baseTree string) []selectorlessCommittedBaseDiffAncestor {
	start := -1
	for index, ancestor := range ancestors {
		if ancestor.tree == baseTree {
			start = index
			break
		}
	}
	var walk []selectorlessCommittedBaseDiffAncestor
	if start < 0 {
		walk = append(walk, selectorlessCommittedBaseDiffAncestor{tree: baseTree})
		start = len(ancestors) - 1
	}
	for index := start; index >= 0; index-- {
		walk = append(walk, ancestors[index])
	}
	return walk
}
