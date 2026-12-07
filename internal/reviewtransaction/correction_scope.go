package reviewtransaction

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

// A bounded correction may only touch the paths the reviewers saw (the
// immutable genesis scope) plus companion test files that sit next to them.
// Everything in this file is a pure function of its arguments.

// correctionTestDirectoryNames lists the directory names, compared without
// regard to case, that hold companion tests of the directory above them.
var correctionTestDirectoryNames = map[string]struct{}{
	"test":      {},
	"tests":     {},
	"__tests__": {},
	"spec":      {},
	"specs":     {},
}

// correctionTestFileConvention describes how a test file name is formed from
// its stem for one extension: a required prefix or a required suffix.
type correctionTestFileConvention struct {
	prefixes []string
	suffixes []string
}

// correctionJavaScriptTestConvention is shared by every JavaScript and
// TypeScript flavour.
var correctionJavaScriptTestConvention = correctionTestFileConvention{suffixes: []string{".test", ".spec"}}

// correctionTestFileConventions maps an exact-case extension to its test
// file naming convention.
var correctionTestFileConventions = map[string]correctionTestFileConvention{
	".go":  {suffixes: []string{"_test"}},
	".py":  {prefixes: []string{"test_"}, suffixes: []string{"_test"}},
	".rb":  {suffixes: []string{"_test", "_spec"}},
	".exs": {suffixes: []string{"_test"}},
	".js":  correctionJavaScriptTestConvention,
	".jsx": correctionJavaScriptTestConvention,
	".mjs": correctionJavaScriptTestConvention,
	".cjs": correctionJavaScriptTestConvention,
	".ts":  correctionJavaScriptTestConvention,
	".tsx": correctionJavaScriptTestConvention,
	".mts": correctionJavaScriptTestConvention,
	".cts": correctionJavaScriptTestConvention,
}

// correctionTestDirectoryName reports whether a single directory name is a
// conventional test directory.
func correctionTestDirectoryName(name string) bool {
	_, ok := correctionTestDirectoryNames[strings.ToLower(name)]
	return ok
}

// correctionTestFileName reports whether a file name follows the test naming
// convention of its extension. The stem must carry more than the affix.
func correctionTestFileName(base string) bool {
	extension := path.Ext(base)
	convention, ok := correctionTestFileConventions[extension]
	if !ok {
		return false
	}
	stem := strings.TrimSuffix(base, extension)
	for _, prefix := range convention.prefixes {
		if len(stem) > len(prefix) && strings.HasPrefix(stem, prefix) {
			return true
		}
	}
	for _, suffix := range convention.suffixes {
		if len(stem) > len(suffix) && strings.HasSuffix(stem, suffix) {
			return true
		}
	}
	return false
}

// correctionCompanionDirectory reports whether a test added in addedDir sits
// beside sources in genesisDir: the same directory, or a test directory
// placed in genesisDir or in its parent.
func correctionCompanionDirectory(addedDir, genesisDir string) bool {
	if addedDir == genesisDir {
		return true
	}
	if !correctionTestDirectoryName(path.Base(addedDir)) {
		return false
	}
	parent := path.Dir(addedDir)
	return parent == genesisDir || parent == path.Dir(genesisDir)
}

// correctionAddedPathAdmissible reports whether a path outside the genesis
// scope is a companion test file of at least one genesis path.
func correctionAddedPathAdmissible(added string, genesis []string) bool {
	if !correctionTestFileName(path.Base(added)) {
		return false
	}
	addedDir := path.Dir(added)
	for _, genesisPath := range genesis {
		if correctionCompanionDirectory(addedDir, path.Dir(genesisPath)) {
			return true
		}
	}
	return false
}

// admitCorrectionScope checks a correction snapshot's paths against the
// immutable genesis scope and returns the admitted additions in input order,
// or nil when the correction added nothing.
func admitCorrectionScope(paths, genesis []string) ([]string, error) {
	if canonical, err := canonicalPaths(paths); err != nil || !equalStrings(canonical, paths) {
		// refusal:by-design world-action: the snapshot was built elsewhere; the exit is to rebuild it with canonical paths
		return nil, errors.New("snapshot paths must be canonical")
	}
	if canonical, err := canonicalPaths(genesis); err != nil || !equalStrings(canonical, genesis) {
		// refusal:by-design world-action: the frozen genesis record is malformed; the exit is to repair the stored authority
		return nil, errors.New("genesis snapshot paths must be canonical")
	}
	var added []string
	for _, candidate := range paths {
		if stringIndex(genesis, candidate) >= 0 {
			continue
		}
		if !correctionAddedPathAdmissible(candidate, genesis) {
			// refusal:by-design operator-knowledge: only the operator knows whether the change belongs in a new review instead
			return nil, fmt.Errorf("correction path %q is outside immutable genesis scope", candidate)
		}
		added = append(added, candidate)
	}
	return added, nil
}

// correctionScopeRefused reports whether admitCorrectionScope refuses paths.
func correctionScopeRefused(paths, genesis []string) bool {
	_, err := admitCorrectionScope(paths, genesis)
	return err != nil
}

// CorrectionScopePaths returns the delivery scope of the state: the genesis
// paths, joined with the recorded correction additions when there are any.
// When the union cannot be made canonical the genesis paths are returned.
func (state CompactState) CorrectionScopePaths() []string {
	if len(state.CorrectionAddedPaths) == 0 {
		return state.GenesisPaths
	}
	union := make([]string, 0, len(state.GenesisPaths)+len(state.CorrectionAddedPaths))
	union = append(union, state.GenesisPaths...)
	union = append(union, state.CorrectionAddedPaths...)
	scope, err := canonicalPaths(union)
	if err != nil {
		return state.GenesisPaths
	}
	return scope
}

// compactCorrectionCandidateScope extends the delivery scope with every
// companion path the recorded correction attempts added.
func compactCorrectionCandidateScope(state CompactState) ([]string, error) {
	scope := state.CorrectionScopePaths()
	if len(state.CorrectionAttempts) == 0 {
		return scope, nil
	}
	var additions []string
	for _, attempt := range state.CorrectionAttempts {
		added, err := admitCorrectionScope(attempt.Snapshot.Paths, state.GenesisPaths)
		if err != nil {
			return nil, err
		}
		for _, candidate := range added {
			if stringIndex(scope, candidate) >= 0 || stringIndex(additions, candidate) >= 0 {
				continue
			}
			additions = append(additions, candidate)
		}
	}
	if len(additions) == 0 {
		return scope, nil
	}
	union := make([]string, 0, len(scope)+len(additions))
	union = append(union, scope...)
	union = append(union, additions...)
	return canonicalPaths(union)
}

// validateCompactCorrectionAddedPaths checks the persisted list of paths a
// completed correction added beyond the genesis scope.
func validateCompactCorrectionAddedPaths(state CompactState) error {
	added := state.CorrectionAddedPaths
	if len(added) == 0 {
		return nil
	}
	if canonical, err := canonicalPaths(added); err != nil || !equalStrings(canonical, added) {
		// refusal:by-design world-action: the persisted state is malformed; the exit is to repair the stored authority
		return errors.New("compact correction added paths must be canonical")
	}
	if len(state.CorrectionAttempts) == 0 && state.ActualCorrectionLines == nil {
		// refusal:by-design world-action: the persisted state is inconsistent; the exit is to repair the stored authority
		return errors.New("compact correction added paths require a completed correction")
	}
	for _, candidate := range added {
		if stringIndex(state.GenesisPaths, candidate) >= 0 {
			// refusal:by-design world-action: the persisted state restates genesis; the exit is to repair the stored authority
			return fmt.Errorf("compact correction added path %q is already inside the frozen genesis scope", candidate)
		}
		if !correctionAddedPathAdmissible(candidate, state.GenesisPaths) {
			// refusal:by-design world-action: the persisted state names a non-companion path; the exit is to repair the stored authority
			return fmt.Errorf("compact correction added path %q is not an admissible companion test path", candidate)
		}
	}
	return nil
}
