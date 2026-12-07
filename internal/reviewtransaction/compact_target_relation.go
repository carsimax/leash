package reviewtransaction

// compactTargetRelationKind names how a live target relates to the frozen
// target of a compact authority.
type compactTargetRelationKind string

const (
	compactTargetSame                compactTargetRelationKind = "same"
	compactTargetCompatibleAdvance   compactTargetRelationKind = "compatible-advance"
	compactTargetProvableContraction compactTargetRelationKind = "provable-contraction"
	compactTargetChangedScope        compactTargetRelationKind = "changed-scope"
	compactTargetUnsafe              compactTargetRelationKind = "unsafe"
)

// compactPathSetRelation names how a live path list relates to the genesis
// path list.
type compactPathSetRelation string

const (
	compactPathsSame        compactPathSetRelation = "same"
	compactPathsContraction compactPathSetRelation = "contraction"
	compactPathsOverlap     compactPathSetRelation = "overlap"
	compactPathsDisjoint    compactPathSetRelation = "disjoint"
	compactPathsInvalid     compactPathSetRelation = "invalid"
)

// compactTargetRelationEvidence carries the facts a caller can supply beyond
// the two snapshots themselves.
type compactTargetRelationEvidence struct {
	CompatibleAdvance   *BaseAdvanceCompatibility
	ExplicitScopeChange bool
}

// compactTargetRelation is a comparable classification result.
type compactTargetRelation struct {
	Kind  compactTargetRelationKind
	Paths compactPathSetRelation
}

// classifyCompactPathSetRelation compares two path lists that must already be
// canonical; anything else is invalid.
func classifyCompactPathSetRelation(genesisPaths, livePaths []string) compactPathSetRelation {
	if !cbPathsAlreadyCanonical(genesisPaths) || !cbPathsAlreadyCanonical(livePaths) {
		return compactPathsInvalid
	}
	if equalStrings(genesisPaths, livePaths) {
		return compactPathsSame
	}
	if len(livePaths) > 0 && len(livePaths) < len(genesisPaths) && pathsAreSubset(livePaths, genesisPaths) == nil {
		return compactPathsContraction
	}
	genesis := make(map[string]bool, len(genesisPaths))
	for _, path := range genesisPaths {
		genesis[path] = true
	}
	for _, path := range livePaths {
		if genesis[path] {
			return compactPathsOverlap
		}
	}
	return compactPathsDisjoint
}

func cbPathsAlreadyCanonical(paths []string) bool {
	canonical, err := canonicalPaths(paths)
	return err == nil && equalStrings(canonical, paths)
}

// classifyCompactTargetRelation classifies a live snapshot against the frozen
// one. It is pure: every input is a value the caller already holds.
func classifyCompactTargetRelation(frozen, live Snapshot, genesisPaths []string, evidence compactTargetRelationEvidence) compactTargetRelation {
	relation := compactTargetRelation{Kind: compactTargetUnsafe, Paths: classifyCompactPathSetRelation(genesisPaths, live.Paths)}
	if relation.Paths == compactPathsInvalid || !sameRecoveryProjection(frozen.Projection, live.Projection) {
		return relation
	}

	advance := evidence.CompatibleAdvance
	compatibleAdvance := advance != nil && advance.valid() &&
		advance.OriginalMergeBaseTree == frozen.BaseTree &&
		(live.BaseTree == advance.OriginalMergeBaseTree || live.BaseTree == advance.NewBaseTree) &&
		(live.CandidateTree == frozen.CandidateTree || live.CandidateTree == advance.MergedResultTree) &&
		advance.DeliveredPathsDigest == digestPaths(frozen.Paths)

	sameBase := frozen.BaseTree == live.BaseTree
	sameCandidate := frozen.CandidateTree == live.CandidateTree
	samePaths := equalStrings(frozen.Paths, live.Paths)
	substantive := !sameCandidate || !samePaths

	kindsCompatible := compactStartTargetKindsCompatible(frozen.Kind, live.Kind) ||
		(compatibleAdvance && frozen.Kind == TargetBaseDiff && live.Kind == TargetBaseWorkspaceOverlay) ||
		(evidence.ExplicitScopeChange && substantive)
	if !kindsCompatible {
		return relation
	}

	switch {
	case compatibleAdvance:
		relation.Kind = compactTargetCompatibleAdvance
	case sameBase && sameCandidate && samePaths:
		relation.Kind = compactTargetSame
	case relation.Paths == compactPathsContraction:
		relation.Kind = compactTargetProvableContraction
	case sameCandidate || relation.Paths == compactPathsSame || relation.Paths == compactPathsOverlap:
		relation.Kind = compactTargetChangedScope
	case evidence.ExplicitScopeChange && (!sameBase || !sameCandidate || !samePaths):
		relation.Kind = compactTargetChangedScope
	}
	return relation
}
