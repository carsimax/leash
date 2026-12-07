package reviewtransaction

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

const (
	// MaxFrozenCandidateDiffBytes bounds every Git view the prepared inspector
	// renders for a reviewer.
	MaxFrozenCandidateDiffBytes = 4 << 20
	// maxFrozenCandidateManifestBytes bounds the raw tree diff that the
	// changed-path manifest is derived from.
	maxFrozenCandidateManifestBytes = 4 << 20
)

// CandidatePathStatus is the single-letter Git status of one changed path.
type CandidatePathStatus string

const (
	CandidatePathAdded       CandidatePathStatus = "A"
	CandidatePathDeleted     CandidatePathStatus = "D"
	CandidatePathModified    CandidatePathStatus = "M"
	CandidatePathTypeChanged CandidatePathStatus = "T"
)

// ChangedPathManifestEntry describes one path of a frozen candidate. Its JSON
// form feeds ChangedPathManifestDigest, so the field set and tags are a stored
// contract; Generated stays omitempty so legacy manifests keep their digest.
type ChangedPathManifestEntry struct {
	Path              string              `json:"path"`
	Status            CandidatePathStatus `json:"status"`
	OldMode           string              `json:"old_mode"`
	NewMode           string              `json:"new_mode"`
	Deleted           bool                `json:"deleted"`
	TypeChanged       bool                `json:"type_changed"`
	ModeOnly          bool                `json:"mode_only"`
	IntendedUntracked bool                `json:"intended_untracked"`
	Generated         bool                `json:"generated,omitempty"`
}

// frozenCandidatePathObjectIDs keeps the full blob IDs of one manifest entry
// outside the manifest itself, so they never reach the manifest digest.
type frozenCandidatePathObjectIDs struct{ oldObjectID, newObjectID string }

// FrozenCandidateContext is the reviewer's frozen view of a snapshot.
type FrozenCandidateContext struct {
	BaseTree              string
	CandidateTree         string
	ChangedPathManifest   []ChangedPathManifestEntry
	RenamePairs           map[string]renamePairInfo
	RenamePairingDegraded bool
	repositoryRoot        string
	pathObjectIDs         []frozenCandidatePathObjectIDs
}

// PreparedCandidateInspector renders bounded Git views of one frozen
// candidate through an isolated Git environment until it is closed.
type PreparedCandidateInspector struct {
	frozen          FrozenCandidateContext
	isolation       []string
	attributesFile  string
	cleanup         func() error
	closed          bool
	renamePartners  map[string]string
	inspectionCache map[string][]byte
	inspectionMu    sync.Mutex
}

// CandidatePathObjectIDs reports the full old and new object IDs of the
// manifest entry at pathIndex, when both are known.
func (frozen FrozenCandidateContext) CandidatePathObjectIDs(pathIndex int) (oldObjectID, newObjectID string, ok bool) {
	if pathIndex < 0 || pathIndex >= len(frozen.pathObjectIDs) || pathIndex >= len(frozen.ChangedPathManifest) {
		return "", "", false
	}
	ids := frozen.pathObjectIDs[pathIndex]
	if ids.oldObjectID == "" || ids.newObjectID == "" {
		return "", "", false
	}
	return ids.oldObjectID, ids.newObjectID, true
}

// PrepareCandidateInspector validates the snapshot against the repository,
// derives its changed-path manifest from an isolated raw tree diff and returns
// an inspector that owns the isolated Git directory until Close.
func (builder SnapshotBuilder) PrepareCandidateInspector(ctx context.Context, snapshot Snapshot) (*PreparedCandidateInspector, error) {
	root, err := builder.repositoryRoot(ctx)
	if err != nil {
		return nil, err
	}
	builder.Repo = root
	if err := builder.ValidateEvidence(ctx, snapshot); err != nil {
		return nil, fmt.Errorf("validate frozen candidate snapshot: %w", err)
	}
	isolation, attributesFile, cleanup, err := isolatedImmutableTreeGitWithAttributesFile(ctx, root)
	if err != nil {
		return nil, fmt.Errorf("prepare isolated frozen candidate Git view: %w", err)
	}
	fail := func(cause error) (*PreparedCandidateInspector, error) {
		if cleanupErr := cleanup(); cleanupErr != nil {
			return nil, errors.Join(cause, fmt.Errorf("clean up prepared frozen candidate Git view: %w", cleanupErr))
		}
		return nil, cause
	}

	raw, err := runGitLimited(ctx, root, isolation, nil, maxFrozenCandidateManifestBytes,
		"diff", "--raw", "-z", "--full-index", "--abbrev=64", "--no-renames", "--no-ext-diff",
		"--no-textconv", "--ignore-submodules=none", snapshot.BaseTree, snapshot.CandidateTree, "--")
	if err != nil {
		return fail(fmt.Errorf("render frozen candidate manifest: %w", err))
	}
	modes, err := parseRawDiffModes(raw)
	if err != nil {
		return fail(err)
	}
	if len(modes) != len(snapshot.Paths) {
		return fail(errors.New("immutable raw tree diff does not exactly match snapshot paths"))
	}
	untracked := make(map[string]bool, len(snapshot.IntendedUntracked))
	for _, path := range snapshot.IntendedUntracked {
		untracked[path] = true
	}
	summarizeGenerated := snapshot.GeneratedPathInterpretation == GeneratedPathInterpretationSummaryV1
	manifest := make([]ChangedPathManifestEntry, 0, len(snapshot.Paths))
	objectIDs := make([]frozenCandidatePathObjectIDs, 0, len(snapshot.Paths))
	for _, path := range snapshot.Paths {
		mode, found := modes[path]
		if !found {
			return fail(fmt.Errorf("immutable snapshot path %q is missing from raw tree diff", path))
		}
		entry := ChangedPathManifestEntry{
			Path:              path,
			Status:            mode.status,
			OldMode:           mode.oldMode,
			NewMode:           mode.newMode,
			Deleted:           mode.status == CandidatePathDeleted,
			TypeChanged:       mode.status == CandidatePathTypeChanged,
			ModeOnly:          mode.status == CandidatePathModified && mode.oldObject == mode.newObject && mode.oldMode != mode.newMode,
			IntendedUntracked: untracked[path],
			Generated:         summarizeGenerated && isGeneratedCandidatePath(path),
		}
		if err := validateChangedPathManifestEntry(entry); err != nil {
			return fail(err)
		}
		manifest = append(manifest, entry)
		objectIDs = append(objectIDs, frozenCandidatePathObjectIDs{oldObjectID: mode.oldObject, newObjectID: mode.newObject})
	}

	pairs, degraded := frozenRenamePairs(ctx, root, isolation, snapshot.BaseTree, snapshot.CandidateTree)
	return &PreparedCandidateInspector{
		frozen: FrozenCandidateContext{
			BaseTree:              snapshot.BaseTree,
			CandidateTree:         snapshot.CandidateTree,
			ChangedPathManifest:   manifest,
			RenamePairs:           pairs,
			RenamePairingDegraded: degraded,
			repositoryRoot:        root,
			pathObjectIDs:         objectIDs,
		},
		isolation:      isolation,
		attributesFile: attributesFile,
		cleanup:        cleanup,
		renamePartners: renamePartnersFromManifest(pairs, manifest),
	}, nil
}

// renamePartnersFromManifest keeps only the rename pairs that join a deleted
// manifest path to an added one, mapping each side to the other.
func renamePartnersFromManifest(pairs map[string]renamePairInfo, manifest []ChangedPathManifestEntry) map[string]string {
	status := make(map[string]CandidatePathStatus, len(manifest))
	for _, entry := range manifest {
		status[entry.Path] = entry.Status
	}
	partners := map[string]string{}
	for path, pair := range pairs {
		if status[path] != CandidatePathDeleted || status[pair.partner] != CandidatePathAdded {
			continue
		}
		partners[path] = pair.partner
		partners[pair.partner] = path
	}
	return partners
}

// FrozenCandidateContext returns a copy of the inspector's frozen view that
// shares no slice or map with it.
func (inspector *PreparedCandidateInspector) FrozenCandidateContext() FrozenCandidateContext {
	frozen := inspector.frozen
	frozen.ChangedPathManifest = slices.Clone(inspector.frozen.ChangedPathManifest)
	frozen.RenamePairs = maps.Clone(inspector.frozen.RenamePairs)
	frozen.pathObjectIDs = slices.Clone(inspector.frozen.pathObjectIDs)
	return frozen
}

// Inspect renders one bounded Git view of the frozen candidate. Path
// operations (stat, patch, object) address a manifest entry by index; the
// whole-diff operations take a negative index.
func (inspector *PreparedCandidateInspector) Inspect(ctx context.Context, operation string, pathIndex int, side string) ([]byte, error) {
	if inspector == nil || inspector.closed {
		// refusal:by-design operator-knowledge: only the caller knows whether it still holds a live inspector to prepare again
		return nil, errors.New("prepared candidate inspector is closed")
	}
	pathOperation := operation == "stat" || operation == "patch" || operation == "object"
	if (pathOperation && pathIndex < 0) || (!pathOperation && pathIndex >= 0) || pathIndex >= len(inspector.frozen.ChangedPathManifest) {
		// refusal:by-design operator-knowledge: the caller must supply the manifest index it means to inspect
		return nil, errors.New("candidate inspection operation requires its exact canonical path index")
	}
	if operation == "object" {
		if side != "base" && side != "candidate" {
			// refusal:by-design operator-knowledge: only the caller knows which side of the candidate it wants to read
			return nil, errors.New("candidate object inspection requires side base or candidate")
		}
	} else if side != "" {
		// refusal:by-design operator-knowledge: the caller chose a side for an operation that has none
		return nil, errors.New("candidate inspection side is valid only for object content")
	}

	key := operation + "\x00" + strconv.Itoa(pathIndex) + "\x00" + side
	inspector.inspectionMu.Lock()
	cached, hit := inspector.inspectionCache[key]
	inspector.inspectionMu.Unlock()
	if hit {
		return slices.Clone(cached), nil
	}

	frozen := inspector.frozen
	args := []string{"--no-pager", "-c", "color.ui=false", "-c", "core.attributesFile=" + inspector.attributesFile, "-c", "diff.external="}
	switch operation {
	case "name-status", "numstat":
		args = append(args, "diff", "--"+operation, "--text", "--no-ext-diff", "--no-textconv", "--no-renames",
			"--ignore-submodules=none", frozen.BaseTree, frozen.CandidateTree, "--")
	case "stat":
		path := frozen.ChangedPathManifest[pathIndex].Path
		args = append(args, "diff", "--stat", "--text", "--no-ext-diff", "--no-textconv", "--no-renames",
			"--ignore-submodules=none", frozen.BaseTree, frozen.CandidateTree, "--", ":(literal)"+path)
	case "patch":
		// Binary content stays out of reviewer prompts, so --text is left off.
		path := frozen.ChangedPathManifest[pathIndex].Path
		partner, paired := inspector.renamePartners[path]
		renames := "--no-renames"
		if paired {
			renames = "-M"
		}
		args = append(args, "diff", "--patch", "--full-index", "--no-color", "--no-ext-diff", "--no-textconv", renames,
			"--diff-algorithm=myers", "--no-indent-heuristic", "--unified=3", "--ignore-submodules=none",
			frozen.BaseTree, frozen.CandidateTree, "--", ":(literal)"+path)
		if paired {
			args = append(args, ":(literal)"+partner)
		}
	case "object":
		tree := frozen.CandidateTree
		if side == "base" {
			tree = frozen.BaseTree
		}
		args = append(args, "cat-file", "-p", tree+":"+frozen.ChangedPathManifest[pathIndex].Path)
	default:
		// refusal:by-design operator-knowledge: only the caller knows which supported inspection it meant to request
		return nil, fmt.Errorf("unknown candidate inspection operation %q", operation)
	}

	output, err := runGitLimited(ctx, frozen.repositoryRoot, inspector.isolation, nil, MaxFrozenCandidateDiffBytes, args...)
	if err != nil {
		return nil, err
	}
	inspector.inspectionMu.Lock()
	if inspector.inspectionCache == nil {
		inspector.inspectionCache = map[string][]byte{}
	}
	inspector.inspectionCache[key] = slices.Clone(output)
	inspector.inspectionMu.Unlock()
	return output, nil
}

// Close releases the isolated Git directory. The inspector is marked closed
// before the cleanup runs, so a failing cleanup is reported only once.
func (inspector *PreparedCandidateInspector) Close() error {
	if inspector == nil || inspector.closed {
		return nil
	}
	inspector.closed = true
	if inspector.cleanup == nil {
		return nil
	}
	return inspector.cleanup()
}

// FrozenCandidateContext prepares an inspector only long enough to copy its
// frozen view.
func (builder SnapshotBuilder) FrozenCandidateContext(ctx context.Context, snapshot Snapshot) (FrozenCandidateContext, error) {
	inspector, err := builder.PrepareCandidateInspector(ctx, snapshot)
	if err != nil {
		return FrozenCandidateContext{}, err
	}
	frozen := inspector.FrozenCandidateContext()
	if err := inspector.Close(); err != nil {
		return FrozenCandidateContext{}, err
	}
	return frozen, nil
}

// InspectCandidate prepares an inspector, renders one view and closes it.
func (builder SnapshotBuilder) InspectCandidate(ctx context.Context, snapshot Snapshot, operation string, pathIndex int, side string) ([]byte, error) {
	inspector, err := builder.PrepareCandidateInspector(ctx, snapshot)
	if err != nil {
		return nil, err
	}
	output, inspectErr := inspector.Inspect(ctx, operation, pathIndex, side)
	if closeErr := inspector.Close(); closeErr != nil {
		if inspectErr != nil {
			return nil, errors.Join(inspectErr, closeErr)
		}
		return nil, closeErr
	}
	return output, inspectErr
}

// isolatedImmutableTreeGit is the isolated environment without the
// attributes-file path.
func isolatedImmutableTreeGit(ctx context.Context, repo string) ([]string, func() error, error) {
	env, _, cleanup, err := isolatedImmutableTreeGitWithAttributesFile(ctx, repo)
	return env, cleanup, err
}

// isolatedImmutableTreeGitWithAttributesFile builds a throwaway bare Git
// directory inside the per-worktree Git directory that borrows the
// repository's object store but none of its configuration, attributes or
// refs, and returns the environment that selects it.
func isolatedImmutableTreeGitWithAttributesFile(ctx context.Context, repo string) (env []string, attributesFile string, cleanup func() error, err error) {
	noop := func() error { return nil }
	identity, err := reviewRepositoryIdentity(ctx, repo)
	if err != nil {
		return nil, "", noop, err
	}
	format, err := gitObjectFormat(ctx, identity.RepositoryRoot)
	if err != nil {
		return nil, "", noop, err
	}
	dir, err := os.MkdirTemp(identity.GitDir, ".lsh-frozen-git-*")
	if err != nil {
		return nil, "", noop, err
	}
	remove := func() error { return os.RemoveAll(dir) }
	fail := func(cause error) ([]string, string, func() error, error) {
		if removeErr := remove(); removeErr != nil {
			cause = errors.Join(cause, fmt.Errorf("clean up isolated frozen candidate Git view: %w", removeErr))
		}
		return nil, "", noop, cause
	}

	for _, name := range []string{"objects", "refs"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0o700); err != nil {
			return fail(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "HEAD"), []byte("ref: refs/heads/frozen-context\n"), 0o600); err != nil {
		return fail(err)
	}
	config := "[core]\n\trepositoryFormatVersion = 0\n\tbare = true\n"
	if format == "sha256" {
		config = "[core]\n\trepositoryFormatVersion = 1\n\tbare = true\n[extensions]\n\tobjectFormat = sha256\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte(config), 0o600); err != nil {
		return fail(err)
	}
	files := make([]string, 0, 3)
	for _, pattern := range []string{"git-iso-system-*", "git-iso-global-*", "git-iso-attrs-*"} {
		file, err := os.CreateTemp(dir, pattern)
		if err != nil {
			return fail(err)
		}
		if err := file.Close(); err != nil {
			return fail(err)
		}
		files = append(files, file.Name())
	}
	env = []string{
		"GIT_DIR=" + dir,
		"GIT_OBJECT_DIRECTORY=" + filepath.Join(identity.GitCommonDir, "objects"),
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_SYSTEM=" + files[0],
		"GIT_CONFIG_GLOBAL=" + files[1],
		"GIT_CONFIG_COUNT=0",
		"GIT_ATTR_NOSYSTEM=1",
		"LANG=C",
	}
	return env, files[2], remove, nil
}

// gitShowObjectFormatUnsupported remembers, process-wide, that the installed
// Git echoes `rev-parse --show-object-format` back instead of answering it.
var (
	gitShowObjectFormatMu          sync.Mutex
	gitShowObjectFormatUnsupported bool
)

// gitObjectFormat reports the repository's object format, sha1 or sha256.
func gitObjectFormat(ctx context.Context, repo string) (string, error) {
	gitShowObjectFormatMu.Lock()
	unsupported := gitShowObjectFormatUnsupported
	gitShowObjectFormatMu.Unlock()
	if !unsupported {
		output, err := runGit(ctx, repo, nil, nil, "rev-parse", "--show-object-format")
		if err != nil {
			return "", err
		}
		format := strings.TrimSpace(string(output))
		switch {
		case format == "sha1" || format == "sha256":
			return format, nil
		case strings.HasPrefix(format, "--"):
			gitShowObjectFormatMu.Lock()
			gitShowObjectFormatUnsupported = true
			gitShowObjectFormatMu.Unlock()
		default:
			return "", fmt.Errorf("unsupported Git object format %q", format)
		}
	}
	return legacyGitObjectFormat(ctx, repo)
}

// legacyGitObjectFormat reads extensions.objectformat directly, for Git
// releases that predate --show-object-format.
func legacyGitObjectFormat(ctx context.Context, repo string) (string, error) {
	output, err := runGit(ctx, repo, nil, nil, "config", "--get", "extensions.objectformat")
	if err != nil {
		var gitErr *GitCommandError
		if errors.As(err, &gitErr) && gitErr.ExitCode == 1 {
			return "sha1", nil
		}
		return "", err
	}
	format := strings.ToLower(strings.TrimSpace(string(output)))
	switch format {
	case "":
		return "sha1", nil
	case "sha1", "sha256":
		return format, nil
	}
	return "", fmt.Errorf("unsupported Git object format %q", format)
}

// isGeneratedCandidatePath reports paths a generated-summary interpretation
// treats as generated: golden files and dependency lockfiles.
func isGeneratedCandidatePath(logicalPath string) bool {
	return isGeneratedGoldenPath(logicalPath) || IsDependencyLockCandidatePath(logicalPath)
}

// IsDependencyLockCandidatePath reports whether the base name of the path is
// one of the well-known dependency lockfiles (case-sensitive).
func IsDependencyLockCandidatePath(logicalPath string) bool {
	normalized := strings.TrimPrefix(filepath.ToSlash(logicalPath), "./")
	switch filepath.Base(normalized) {
	case "package-lock.json", "npm-shrinkwrap.json", "pnpm-lock.yaml", "yarn.lock", "go.sum", "Cargo.lock":
		return true
	}
	return false
}

// validateChangedPathManifestEntry checks that one entry's modes and flags are
// consistent with its status.
func validateChangedPathManifestEntry(entry ChangedPathManifestEntry) error {
	const absent = "000000"
	if entry.Path == "" || !validRawGitMode(entry.OldMode) || !validRawGitMode(entry.NewMode) {
		return fmt.Errorf("invalid frozen candidate manifest entry for %q", entry.Path)
	}
	switch entry.Status {
	case CandidatePathAdded:
		if entry.OldMode != absent || entry.NewMode == absent || entry.Deleted || entry.TypeChanged || entry.ModeOnly {
			return fmt.Errorf("invalid added frozen candidate manifest entry for %q", entry.Path)
		}
	case CandidatePathDeleted:
		if entry.OldMode == absent || entry.NewMode != absent || !entry.Deleted || entry.TypeChanged || entry.ModeOnly {
			return fmt.Errorf("invalid deleted frozen candidate manifest entry for %q", entry.Path)
		}
	case CandidatePathModified:
		if entry.OldMode == absent || entry.NewMode == absent || entry.Deleted || entry.TypeChanged {
			return fmt.Errorf("invalid modified frozen candidate manifest entry for %q", entry.Path)
		}
	case CandidatePathTypeChanged:
		if entry.OldMode == absent || entry.NewMode == absent || entry.Deleted || !entry.TypeChanged || entry.ModeOnly {
			return fmt.Errorf("invalid type-changed frozen candidate manifest entry for %q", entry.Path)
		}
	default:
		return fmt.Errorf("unsupported frozen candidate status %q for %q", entry.Status, entry.Path)
	}
	return nil
}

// ValidateChangedPathManifest validates every entry and requires the paths to
// be in canonical order without duplicates. A nil manifest is missing; an
// empty one is valid.
func ValidateChangedPathManifest(entries []ChangedPathManifestEntry) error {
	if entries == nil {
		return errors.New("frozen candidate changed-path manifest is missing")
	}
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		if err := validateChangedPathManifestEntry(entry); err != nil {
			return err
		}
		paths = append(paths, entry.Path)
	}
	canonical, err := canonicalPaths(paths)
	if err != nil || !equalStrings(canonical, paths) {
		return errors.New("frozen candidate changed-path manifest is not canonical")
	}
	return nil
}
