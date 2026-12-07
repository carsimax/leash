package reviewtransaction

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
)

// preparedCandidateSnapshot commits a base and a candidate that both touch
// one.txt and two.txt, and snapshots the candidate commit. rt_t8_contract_test
// relies on this name and signature.
func preparedCandidateSnapshot(t *testing.T) (string, Snapshot) {
	t.Helper()
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "one.txt", "base\n")
	writeSnapshotFile(t, repo, "two.txt", "base\n")
	gitSnapshot(t, repo, "add", "--", "one.txt", "two.txt")
	gitSnapshot(t, repo, "commit", "-m", "base")
	writeSnapshotFile(t, repo, "one.txt", "candidate one.txt\n")
	writeSnapshotFile(t, repo, "two.txt", "candidate two.txt\n")
	gitSnapshot(t, repo, "add", "--", "one.txt", "two.txt")
	gitSnapshot(t, repo, "commit", "-m", "candidate")
	revision := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD"))
	snapshot, err := SnapshotBuilder{Repo: repo}.Build(t.Context(), Target{Kind: TargetExactRevision, Revision: revision})
	if err != nil {
		t.Fatalf("build prepared candidate snapshot: %v", err)
	}
	return repo, snapshot
}

// resetGitObjectFormatCapabilityCache clears the remembered
// --show-object-format capability for one test and restores it afterwards.
// rt_t8_contract_test relies on this name and signature.
func resetGitObjectFormatCapabilityCache(t *testing.T) {
	t.Helper()
	gitShowObjectFormatMu.Lock()
	saved := gitShowObjectFormatUnsupported
	gitShowObjectFormatUnsupported = false
	gitShowObjectFormatMu.Unlock()
	t.Cleanup(func() {
		gitShowObjectFormatMu.Lock()
		gitShowObjectFormatUnsupported = saved
		gitShowObjectFormatMu.Unlock()
	})
}

// compatGitWithInput runs git in repo with input on stdin and returns the
// untrimmed combined output.
func compatGitWithInput(t *testing.T, repo string, input []byte, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	cmd.Stdin = bytes.NewReader(input)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return string(output)
}

func compatManifestPaths(entries []ChangedPathManifestEntry) []string {
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		paths = append(paths, entry.Path)
	}
	return paths
}

// compatIsolatedPathDiff diffs the frozen trees through the isolated git
// environment, scoped to logicalPath when it is not empty.
func compatIsolatedPathDiff(t *testing.T, repo string, frozen FrozenCandidateContext, logicalPath string) []byte {
	t.Helper()
	ctx := context.Background()
	env, cleanup, err := isolatedImmutableTreeGit(ctx, repo)
	if err != nil {
		t.Fatalf("isolatedImmutableTreeGit: %v", err)
	}
	t.Cleanup(func() { _ = cleanup() })
	args := []string{
		"--no-pager", "diff-tree", "-p", "--binary", "--full-index", "--no-color", "--no-renames",
		"--no-ext-diff", "--no-textconv", "--diff-algorithm=myers", "--no-indent-heuristic", "--unified=3",
		"--ignore-submodules=none", "--src-prefix=a/", "--dst-prefix=b/",
		frozen.BaseTree, frozen.CandidateTree, "--",
	}
	if logicalPath != "" {
		args = append(args, ":(literal)"+logicalPath)
	}
	output, err := runGitIsolated(ctx, repo, env, nil, args...)
	if err != nil {
		t.Fatalf("isolated diff of %q: %v", logicalPath, err)
	}
	return output
}

// compatOrderedPathDiff concatenates the path-scoped diffs in manifest order.
func compatOrderedPathDiff(t *testing.T, repo string, frozen FrozenCandidateContext) []byte {
	t.Helper()
	var out []byte
	for _, entry := range frozen.ChangedPathManifest {
		out = append(out, compatIsolatedPathDiff(t, repo, frozen, entry.Path)...)
	}
	return out
}

// compatPorcelainPathDiff diffs one path with plain git, exposed to whatever
// configuration and attributes the environment carries.
func compatPorcelainPathDiff(t *testing.T, repo string, frozen FrozenCandidateContext, logicalPath string) []byte {
	t.Helper()
	cmd := exec.Command("git", "-C", repo, "--no-pager", "diff", "--binary", "--full-index", "--no-color",
		"--no-renames", "--no-ext-diff", "--no-textconv", "--diff-algorithm=myers", "--no-indent-heuristic",
		"--unified=3", "--ignore-submodules=none", "--src-prefix=a/", "--dst-prefix=b/",
		frozen.BaseTree, frozen.CandidateTree, "--", ":(literal)"+logicalPath)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("porcelain diff of %q: %v\n%s", logicalPath, err, output)
	}
	return output
}

// compatWriteHostileGitConfig writes a git config file that points at a
// hostile attributes file and skews diff output.
func compatWriteHostileGitConfig(t *testing.T, path, attributesFile string) {
	t.Helper()
	settings := [][2]string{
		{"core.attributesFile", attributesFile},
		{"diff.external", "false"},
		{"diff.algorithm", "minimal"},
		{"diff.context", "0"},
	}
	for _, setting := range settings {
		output, err := exec.Command("git", "config", "--file", path, setting[0], setting[1]).CombinedOutput()
		if err != nil {
			t.Fatalf("git config --file %s %s: %v\n%s", path, setting[0], err, output)
		}
	}
}

// compatRenameFixture stages a rename next to an unrelated addition and an
// unrelated deletion, and prepares an inspector over it.
func compatRenameFixture(t *testing.T) (string, *PreparedCandidateInspector, int, int, int, int) {
	t.Helper()
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "moved-source.txt", "line one\nline two\nline three\n")
	writeSnapshotFile(t, repo, "stays-deleted.txt", "unrelated content to delete\n")
	gitSnapshot(t, repo, "add", "--", "moved-source.txt", "stays-deleted.txt")
	gitSnapshot(t, repo, "commit", "-m", "base")
	gitSnapshot(t, repo, "mv", "moved-source.txt", "moved-destination.txt")
	gitSnapshot(t, repo, "rm", "--", "stays-deleted.txt")
	writeSnapshotFile(t, repo, "unrelated-add.txt", "unrelated content to add\n")
	gitSnapshot(t, repo, "add", "-A", "--")
	builder := SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(context.Background(), Target{
		Kind:              TargetCurrentChanges,
		Projection:        ProjectionStaged,
		IntendedUntracked: []string{},
	})
	if err != nil {
		t.Fatalf("build rename snapshot: %v", err)
	}
	inspector, err := builder.PrepareCandidateInspector(context.Background(), snapshot)
	if err != nil {
		t.Fatalf("PrepareCandidateInspector: %v", err)
	}
	t.Cleanup(func() { _ = inspector.Close() })
	paths := compatManifestPaths(inspector.FrozenCandidateContext().ChangedPathManifest)
	indexOf := func(path string) int {
		index := slices.Index(paths, path)
		if index < 0 {
			t.Fatalf("manifest is missing %s: %v", path, paths)
		}
		return index
	}
	return repo, inspector, indexOf("moved-source.txt"), indexOf("moved-destination.txt"),
		indexOf("unrelated-add.txt"), indexOf("stays-deleted.txt")
}

// compatInstallShowObjectFormatRejectingGit puts a git shim first on PATH that
// answers --show-object-format the way git before 2.38 does: by echoing it.
func compatInstallShowObjectFormatRejectingGit(t *testing.T) {
	t.Helper()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is unavailable")
	}
	dir := t.TempDir()
	script := "#!/bin/sh\n" +
		"for arg in \"$@\"; do\n" +
		"  if [ \"$arg\" = \"--show-object-format\" ]; then\n" +
		"    printf '%s\\n' \"$arg\"\n" +
		"    exit 0\n" +
		"  fi\n" +
		"done\n" +
		"exec \"$LSH_TEST_REAL_GIT\" \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o700); err != nil {
		t.Fatalf("write git shim: %v", err)
	}
	t.Setenv("LSH_TEST_REAL_GIT", realGit)
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// compatRequireEmptyRegularFile checks that a config carrier points at an
// empty regular file rather than at nothing or at os.DevNull.
func compatRequireEmptyRegularFile(carrier, path string) error {
	switch path {
	case "":
		return errors.New(carrier + " is missing")
	case os.DevNull:
		return errors.New(carrier + " still uses os.DevNull")
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != 0 {
		return errors.New(carrier + " is not an empty regular file")
	}
	return nil
}

// compatCountGitCommands wraps gitCommandContext with a counter and restores
// the original when the test ends.
func compatCountGitCommands(t *testing.T) *int {
	t.Helper()
	original := gitCommandContext
	var mu sync.Mutex
	count := new(int)
	gitCommandContext = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		mu.Lock()
		*count++
		mu.Unlock()
		return original(ctx, name, args...)
	}
	t.Cleanup(func() { gitCommandContext = original })
	return count
}

func TestCompatGeneratedCandidatePath(t *testing.T) {
	rows := []struct {
		name string
		path string
		want bool
	}{
		{"root package lock", "package-lock.json", true},
		{"nested npm shrinkwrap", "web/npm-shrinkwrap.json", true},
		{"nested pnpm lock", "packages/app/pnpm-lock.yaml", true},
		{"nested yarn lock", "frontend/yarn.lock", true},
		{"root go sum", "go.sum", true},
		{"nested cargo lock", "rust/Cargo.lock", true},
		{"existing golden rule", "internal/testdata/golden/rendered.golden", true},
		{"go module near miss", "go.mod", false},
		{"lockfile suffix near miss", "docs/yarn.lock.example", false},
		{"lockfile prefix near miss", "package-lock.json.bak", false},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			if got := isGeneratedCandidatePath(row.path); got != row.want {
				t.Fatalf("isGeneratedCandidatePath(%q) = %t, want %t", row.path, got, row.want)
			}
		})
	}
}

func TestCompatManifestGeneratedFieldPreservesLegacyJSON(t *testing.T) {
	const legacy = `[{"path":"tracked.txt","status":"M","old_mode":"100644","new_mode":"100644","deleted":false,"type_changed":false,"mode_only":false,"intended_untracked":false}]`
	var entries []ChangedPathManifestEntry
	if err := json.Unmarshal([]byte(legacy), &entries); err != nil {
		t.Fatalf("decode legacy manifest: %v", err)
	}
	encoded, err := json.Marshal(entries)
	if err != nil {
		t.Fatalf("encode manifest: %v", err)
	}
	if string(encoded) != legacy {
		t.Fatalf("re-encoded manifest = %s, want %s", encoded, legacy)
	}
	digest, err := ChangedPathManifestDigest(entries)
	if err != nil {
		t.Fatalf("ChangedPathManifestDigest: %v", err)
	}
	if want := "sha256:8bd4b582a3c47b04dc49eb4d921cb51eea66dc1e55cc4ff8eab63dd8c6469ea3"; digest != want {
		t.Fatalf("manifest digest = %s, want %s", digest, want)
	}
	entries[0].Generated = true
	encoded, err = json.Marshal(entries)
	if err != nil {
		t.Fatalf("encode generated manifest: %v", err)
	}
	if !bytes.Contains(encoded, []byte(`"generated":true`)) {
		t.Fatalf("generated manifest omits the flag: %s", encoded)
	}
}

func TestCompatFrozenContextUsesImmutableTreesAndCanonicalManifest(t *testing.T) {
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "binary.bin", "base\x00binary\n")
	writeSnapshotFile(t, repo, "docs/na\u00efve guide.md", "unchanged reference target\n")
	writeSnapshotFile(t, repo, "mode.sh", "#!/bin/sh\necho stable\n")
	writeSnapshotFile(t, repo, "type-entry", "regular\n")
	gitSnapshot(t, repo, "add", "--", "binary.bin", "docs/na\u00efve guide.md", "mode.sh", "type-entry")
	gitSnapshot(t, repo, "commit", "-m", "add context fixtures")

	writeSnapshotFile(t, repo, "added.txt", "added\n")
	writeSnapshotFile(t, repo, "tracked.txt", "changed\n")
	if err := os.WriteFile(filepath.Join(repo, "binary.bin"), []byte("changed\x00binary\x01\n"), 0o644); err != nil {
		t.Fatalf("write binary candidate: %v", err)
	}
	if err := os.Remove(filepath.Join(repo, "deleted.txt")); err != nil {
		t.Fatalf("remove deleted.txt: %v", err)
	}
	gitSnapshot(t, repo, "add", "-A", "--")
	gitSnapshot(t, repo, "update-index", "--chmod=+x", "--", "mode.sh")
	blob := strings.TrimSpace(compatGitWithInput(t, repo, []byte("destination.txt"), "hash-object", "-w", "--stdin"))
	gitSnapshot(t, repo, "update-index", "--cacheinfo", "120000,"+blob+",type-entry")
	baseCommit := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD"))
	gitSnapshot(t, repo, "update-index", "--add", "--cacheinfo", "160000,"+baseCommit+",vendor/submodule")
	gitSnapshot(t, repo, "commit", "-m", "candidate")
	candidateCommit := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD"))

	builder := SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(context.Background(), Target{Kind: TargetExactRevision, Revision: candidateCommit})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	baseline, err := builder.FrozenCandidateContext(context.Background(), snapshot)
	if err != nil {
		t.Fatalf("FrozenCandidateContext: %v", err)
	}
	if baseline.BaseTree != snapshot.BaseTree || baseline.CandidateTree != snapshot.CandidateTree {
		t.Fatalf("frozen trees %s..%s, want %s..%s",
			baseline.BaseTree, baseline.CandidateTree, snapshot.BaseTree, snapshot.CandidateTree)
	}
	baselineDiff := compatOrderedPathDiff(t, repo, baseline)
	if whole := compatIsolatedPathDiff(t, repo, baseline, ""); !bytes.Equal(baselineDiff, whole) {
		t.Fatalf("ordered path-scoped diffs do not rebuild the whole diff:\nordered:\n%s\nwhole:\n%s", baselineDiff, whole)
	}
	wantManifest := []ChangedPathManifestEntry{
		{Path: "added.txt", Status: CandidatePathAdded, OldMode: "000000", NewMode: "100644"},
		{Path: "binary.bin", Status: CandidatePathModified, OldMode: "100644", NewMode: "100644"},
		{Path: "deleted.txt", Status: CandidatePathDeleted, OldMode: "100644", NewMode: "000000", Deleted: true},
		{Path: "mode.sh", Status: CandidatePathModified, OldMode: "100644", NewMode: "100755", ModeOnly: true},
		{Path: "tracked.txt", Status: CandidatePathModified, OldMode: "100644", NewMode: "100644"},
		{Path: "type-entry", Status: CandidatePathTypeChanged, OldMode: "100644", NewMode: "120000", TypeChanged: true},
		{Path: "vendor/submodule", Status: CandidatePathAdded, OldMode: "000000", NewMode: "160000"},
	}
	if !reflect.DeepEqual(baseline.ChangedPathManifest, wantManifest) {
		t.Fatalf("manifest = %#v\nwant %#v", baseline.ChangedPathManifest, wantManifest)
	}
	if got := compatManifestPaths(baseline.ChangedPathManifest); !reflect.DeepEqual(got, snapshot.Paths) {
		t.Fatalf("manifest paths = %v, want snapshot paths %v", got, snapshot.Paths)
	}
	for _, marker := range []string{
		"diff --git a/added.txt b/added.txt",
		"GIT binary patch",
		"deleted file mode 100644",
		"old mode 100644\nnew mode 100755",
		"diff --git a/type-entry b/type-entry\ndeleted file mode 100644",
		"diff --git a/type-entry b/type-entry\nnew file mode 120000",
		"new file mode 160000",
	} {
		if !bytes.Contains(baselineDiff, []byte(marker)) {
			t.Errorf("frozen diff lacks %q", marker)
		}
	}
	if bytes.Contains(baselineDiff, []byte(repo)) {
		t.Fatalf("frozen diff discloses the repository path %s", repo)
	}

	for _, setting := range [][2]string{
		{"color.ui", "always"},
		{"diff.algorithm", "minimal"},
		{"diff.context", "0"},
		{"diff.external", "false"},
		{"diff.indentHeuristic", "true"},
		{"diff.mnemonicPrefix", "true"},
		{"diff.noprefix", "true"},
	} {
		gitSnapshot(t, repo, "config", setting[0], setting[1])
	}
	writeSnapshotFile(t, repo, "tracked.txt", "live workspace mutation\n")
	replayed, err := builder.FrozenCandidateContext(context.Background(), snapshot)
	if err != nil {
		t.Fatalf("FrozenCandidateContext under hostile config: %v", err)
	}
	if !reflect.DeepEqual(replayed, baseline) {
		t.Fatalf("hostile replay changed the frozen context:\n%#v\nwant %#v", replayed, baseline)
	}
	if got := compatOrderedPathDiff(t, repo, replayed); !bytes.Equal(got, baselineDiff) {
		t.Fatalf("hostile replay changed the diff:\n%s\nwant:\n%s", got, baselineDiff)
	}
}

func TestCompatFrozenContextIntendedUntrackedAndEmptyCandidate(t *testing.T) {
	requireSnapshotGit(t)

	t.Run("intended untracked", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		writeSnapshotFile(t, repo, "intended.txt", "reviewed untracked\n")
		builder := SnapshotBuilder{Repo: repo}
		snapshot, err := builder.Build(context.Background(), Target{
			Kind:              TargetCurrentChanges,
			Projection:        ProjectionWorkspace,
			IntendedUntracked: []string{"intended.txt"},
		})
		if err != nil {
			t.Fatalf("Build: %v", err)
		}
		frozen, err := builder.FrozenCandidateContext(context.Background(), snapshot)
		if err != nil {
			t.Fatalf("FrozenCandidateContext: %v", err)
		}
		want := []ChangedPathManifestEntry{{
			Path: "intended.txt", Status: CandidatePathAdded, OldMode: "000000", NewMode: "100644", IntendedUntracked: true,
		}}
		if !reflect.DeepEqual(frozen.ChangedPathManifest, want) {
			t.Fatalf("manifest = %#v, want %#v", frozen.ChangedPathManifest, want)
		}
		if diff := compatOrderedPathDiff(t, repo, frozen); !bytes.Contains(diff, []byte("+reviewed untracked")) {
			t.Fatalf("diff lacks the intended untracked content:\n%s", diff)
		}
	})

	t.Run("empty candidate", func(t *testing.T) {
		repo := initSnapshotRepo(t)
		builder := SnapshotBuilder{Repo: repo}
		snapshot, err := builder.Build(context.Background(), Target{
			Kind:              TargetBaseDiff,
			Projection:        ProjectionWorkspace,
			BaseRef:           "HEAD",
			IntendedUntracked: []string{},
		})
		if err != nil {
			t.Fatalf("Build: %v", err)
		}
		frozen, err := builder.FrozenCandidateContext(context.Background(), snapshot)
		if err != nil {
			t.Fatalf("FrozenCandidateContext: %v", err)
		}
		if diff := compatOrderedPathDiff(t, repo, frozen); len(diff) != 0 {
			t.Fatalf("empty candidate produced a diff:\n%s", diff)
		}
		if frozen.ChangedPathManifest == nil || len(frozen.ChangedPathManifest) != 0 {
			t.Fatalf("manifest = %#v, want a non-nil empty list", frozen.ChangedPathManifest)
		}
	})
}

func TestCompatReviewerDiffUsesLiteralManifestPaths(t *testing.T) {
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	paths := []string{
		"literal*.txt", "literal-one.txt", "literal?.txt", "literal1.txt", "literal[1].txt",
		":(top)magic.txt", "magic.txt",
	}
	for _, version := range []string{"base", "candidate"} {
		for _, path := range paths {
			blob := strings.TrimSpace(compatGitWithInput(t, repo, []byte(version+" "+path+"\n"), "hash-object", "-w", "--stdin"))
			gitSnapshot(t, repo, "update-index", "--add", "--cacheinfo", "100644,"+blob+","+path)
		}
		gitSnapshot(t, repo, "commit", "-m", version)
	}
	revision := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD"))
	builder := SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(context.Background(), Target{Kind: TargetExactRevision, Revision: revision})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	frozen, err := builder.FrozenCandidateContext(context.Background(), snapshot)
	if err != nil {
		t.Fatalf("FrozenCandidateContext: %v", err)
	}
	if len(frozen.ChangedPathManifest) != 7 {
		t.Fatalf("manifest has %d entries, want 7: %v", len(frozen.ChangedPathManifest), compatManifestPaths(frozen.ChangedPathManifest))
	}
	for _, entry := range frozen.ChangedPathManifest {
		diff := string(compatIsolatedPathDiff(t, repo, frozen, entry.Path))
		if count := strings.Count(diff, "diff --git "); count != 1 {
			t.Fatalf("diff for %q holds %d file headers, want 1:\n%s", entry.Path, count, diff)
		}
		if !strings.Contains(diff, "+candidate "+entry.Path) {
			t.Fatalf("diff for %q lacks its own candidate line:\n%s", entry.Path, diff)
		}
	}
	if ordered, whole := compatOrderedPathDiff(t, repo, frozen), compatIsolatedPathDiff(t, repo, frozen, ""); !bytes.Equal(ordered, whole) {
		t.Fatalf("ordered literal diffs do not rebuild the whole diff")
	}
}

func TestCompatReviewerDiffUsesRegularAttributesFile(t *testing.T) {
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "attribute-target.txt", "base\n")
	gitSnapshot(t, repo, "add", "--", "attribute-target.txt")
	gitSnapshot(t, repo, "commit", "-m", "base")
	writeSnapshotFile(t, repo, "attribute-target.txt", "candidate\n")
	gitSnapshot(t, repo, "add", "--", "attribute-target.txt")
	gitSnapshot(t, repo, "commit", "-m", "candidate")
	revision := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD"))
	builder := SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(context.Background(), Target{Kind: TargetExactRevision, Revision: revision})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	frozen, err := builder.FrozenCandidateContext(context.Background(), snapshot)
	if err != nil {
		t.Fatalf("FrozenCandidateContext: %v", err)
	}
	baseline, err := builder.InspectCandidate(context.Background(), snapshot, "patch", 0, "")
	if err != nil {
		t.Fatalf("InspectCandidate: %v", err)
	}
	if !bytes.Contains(baseline, []byte("+candidate")) || bytes.Contains(baseline, []byte("GIT binary patch")) {
		t.Fatalf("baseline patch is not a text patch:\n%s", baseline)
	}

	const binaryRule = "attribute-target.txt binary\n"
	attributes := filepath.Join(t.TempDir(), "attributes")
	if err := os.WriteFile(attributes, []byte(binaryRule), 0o644); err != nil {
		t.Fatalf("write attributes: %v", err)
	}
	gitSnapshot(t, repo, "config", "core.attributesFile", attributes)
	globalConfig := filepath.Join(t.TempDir(), "global.gitconfig")
	systemConfig := filepath.Join(t.TempDir(), "system.gitconfig")
	compatWriteHostileGitConfig(t, globalConfig, attributes)
	compatWriteHostileGitConfig(t, systemConfig, attributes)
	writeSnapshotFile(t, repo, filepath.Join(".git", "info", "attributes"), binaryRule)
	writeSnapshotFile(t, repo, ".gitattributes", binaryRule)
	t.Setenv("GIT_CONFIG_GLOBAL", globalConfig)
	t.Setenv("GIT_CONFIG_SYSTEM", systemConfig)
	t.Setenv("GIT_ATTR_SOURCE", "HEAD")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.attributesFile")
	t.Setenv("GIT_CONFIG_VALUE_0", attributes)

	originalStarter := gitProcessTreeStarter
	t.Cleanup(func() { gitProcessTreeStarter = originalStarter })
	var observeMu sync.Mutex
	observed := false
	var carrierErr error
	gitProcessTreeStarter = func(command *exec.Cmd) (func() error, error) {
		for _, arg := range command.Args {
			value, ok := strings.CutPrefix(arg, "core.attributesFile=")
			if !ok {
				continue
			}
			observeMu.Lock()
			observed = true
			if err := compatRequireEmptyRegularFile("core.attributesFile", value); err != nil {
				carrierErr = err
			}
			for _, prefix := range []string{"GIT_CONFIG_SYSTEM=", "GIT_CONFIG_GLOBAL="} {
				name := strings.TrimSuffix(prefix, "=")
				index := slices.IndexFunc(command.Env, func(entry string) bool { return strings.HasPrefix(entry, prefix) })
				if index < 0 {
					carrierErr = errors.New(name + " is missing")
					continue
				}
				if err := compatRequireEmptyRegularFile(name, strings.TrimPrefix(command.Env[index], prefix)); err != nil {
					carrierErr = err
				}
			}
			observeMu.Unlock()
		}
		return originalStarter(command)
	}

	replayed, err := builder.InspectCandidate(context.Background(), snapshot, "patch", 0, "")
	if err != nil {
		t.Fatalf("InspectCandidate under hostile attributes: %v", err)
	}
	observeMu.Lock()
	sawAttributes, failure := observed, carrierErr
	observeMu.Unlock()
	if !sawAttributes {
		t.Fatalf("isolated candidate inspection did not run core.attributesFile")
	}
	if failure != nil {
		t.Fatalf("isolated config carrier: %v", failure)
	}
	if !bytes.Equal(replayed, baseline) {
		t.Fatalf("hostile attributes changed the patch:\n%s\nwant:\n%s", replayed, baseline)
	}
	porcelain := compatPorcelainPathDiff(t, repo, frozen, "attribute-target.txt")
	if bytes.Equal(porcelain, baseline) || !bytes.Contains(porcelain, []byte("GIT binary patch")) {
		t.Fatalf("the hostile setup does not reach porcelain git, so the test proves nothing:\n%s", porcelain)
	}
}

func TestCompatFrozenContextIsolatesAttributesConfigAndLocale(t *testing.T) {
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, ".gitattributes", "attribute-target.txt binary\n")
	writeSnapshotFile(t, repo, "attribute-target.txt", "base\n")
	gitSnapshot(t, repo, "add", "--", ".gitattributes", "attribute-target.txt")
	gitSnapshot(t, repo, "commit", "-m", "add committed attributes")
	writeSnapshotFile(t, repo, "attribute-target.txt", "candidate\n")
	gitSnapshot(t, repo, "add", "--", "attribute-target.txt")
	gitSnapshot(t, repo, "commit", "-m", "candidate")
	revision := strings.TrimSpace(gitSnapshot(t, repo, "rev-parse", "HEAD"))
	builder := SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(context.Background(), Target{Kind: TargetExactRevision, Revision: revision})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	baseline, err := builder.FrozenCandidateContext(context.Background(), snapshot)
	if err != nil {
		t.Fatalf("FrozenCandidateContext: %v", err)
	}
	baselineStats, err := builder.DiffStats(context.Background(), snapshot)
	if err != nil {
		t.Fatalf("DiffStats: %v", err)
	}

	globalAttributes := filepath.Join(t.TempDir(), "global-attributes")
	if err := os.WriteFile(globalAttributes, []byte("attribute-target.txt binary\n"), 0o644); err != nil {
		t.Fatalf("write global attributes: %v", err)
	}
	globalConfig := filepath.Join(t.TempDir(), "gitconfig")
	compatWriteHostileGitConfig(t, globalConfig, globalAttributes)
	gitSnapshot(t, repo, "config", "core.attributesFile", globalAttributes)
	gitSnapshot(t, repo, "config", "diff.algorithm", "patience")
	gitSnapshot(t, repo, "config", "diff.context", "0")
	writeSnapshotFile(t, repo, filepath.Join(".git", "info", "attributes"), "attribute-target.txt binary\n")
	writeSnapshotFile(t, repo, ".gitattributes", "attribute-target.txt -diff\n")
	t.Setenv("GIT_CONFIG_GLOBAL", globalConfig)
	t.Setenv("GIT_DIFF_OPTS", "--unified=0")
	t.Setenv("LC_ALL", "hostile_INVALID.UTF-8")
	t.Setenv("LANG", "hostile_INVALID.UTF-8")
	t.Setenv("GIT_CONFIG_COUNT", "2")
	t.Setenv("GIT_CONFIG_KEY_0", "core.attributesFile")
	t.Setenv("GIT_CONFIG_VALUE_0", globalAttributes)
	t.Setenv("GIT_CONFIG_KEY_1", "diff.noprefix")
	t.Setenv("GIT_CONFIG_VALUE_1", "true")
	t.Setenv("GIT_ATTR_SOURCE", "HEAD")

	replayed, err := builder.FrozenCandidateContext(context.Background(), snapshot)
	if err != nil {
		t.Fatalf("FrozenCandidateContext under hostile environment: %v", err)
	}
	if !reflect.DeepEqual(replayed, baseline) {
		t.Fatalf("hostile environment changed the frozen context:\n%#v\nwant %#v", replayed, baseline)
	}
	stats, err := builder.DiffStats(context.Background(), snapshot)
	if err != nil {
		t.Fatalf("DiffStats under hostile environment: %v", err)
	}
	if !reflect.DeepEqual(stats, baselineStats) {
		t.Fatalf("hostile environment changed diff stats: %#v, want %#v", stats, baselineStats)
	}
}

func TestCompatHostileGitConfigEscapesWindowsPath(t *testing.T) {
	requireSnapshotGit(t)
	path := filepath.Join(t.TempDir(), "gitconfig")
	const attributesFile = `C:\Users\reviewer\global attributes`
	compatWriteHostileGitConfig(t, path, attributesFile)
	output, err := exec.Command("git", "config", "--file", path, "--get", "core.attributesFile").CombinedOutput()
	if err != nil {
		t.Fatalf("git config --get core.attributesFile: %v\n%s", err, output)
	}
	if got := strings.TrimSpace(string(output)); got != attributesFile {
		t.Fatalf("core.attributesFile = %q, want %q", got, attributesFile)
	}
}

func TestCompatFrozenContextRejectsSnapshotMetadataMismatch(t *testing.T) {
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "tracked.txt", "candidate\n")
	builder := SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(context.Background(), Target{
		Kind:              TargetCurrentChanges,
		Projection:        ProjectionWorkspace,
		IntendedUntracked: []string{},
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	snapshot.Paths = []string{"different.txt"}
	_, err = builder.FrozenCandidateContext(context.Background(), snapshot)
	if err == nil || !strings.Contains(err.Error(), "snapshot paths") {
		t.Fatalf("FrozenCandidateContext error = %v, want a snapshot paths mismatch", err)
	}
}

func TestCompatPreparedInspectorReusesOneSetup(t *testing.T) {
	requireSnapshotGit(t)
	repo, snapshot := preparedCandidateSnapshot(t)
	count := compatCountGitCommands(t)
	builder := SnapshotBuilder{Repo: repo}
	inspector, err := builder.PrepareCandidateInspector(t.Context(), snapshot)
	if err != nil {
		t.Fatalf("PrepareCandidateInspector: %v", err)
	}
	if got := compatManifestPaths(inspector.FrozenCandidateContext().ChangedPathManifest); !reflect.DeepEqual(got, snapshot.Paths) {
		t.Fatalf("manifest paths = %v, want %v", got, snapshot.Paths)
	}
	reads := []struct {
		operation string
		index     int
	}{{"name-status", -1}, {"numstat", -1}, {"patch", 0}, {"patch", 1}}
	for _, read := range reads {
		if _, err := inspector.Inspect(t.Context(), read.operation, read.index, ""); err != nil {
			t.Fatalf("Inspect(%s, %d): %v", read.operation, read.index, err)
		}
	}
	if *count != 12 {
		t.Fatalf("git commands = %d, want 12 (setup, raw diff, one -M numstat, four reads)", *count)
	}

	comparisons := []struct {
		operation string
		index     int
		side      string
	}{
		{"name-status", -1, ""}, {"numstat", -1, ""}, {"stat", 0, ""},
		{"patch", 0, ""}, {"object", 0, "base"}, {"object", 0, "candidate"},
	}
	for _, comparison := range comparisons {
		prepared, err := inspector.Inspect(t.Context(), comparison.operation, comparison.index, comparison.side)
		if err != nil {
			t.Fatalf("prepared Inspect(%s, %d, %q): %v", comparison.operation, comparison.index, comparison.side, err)
		}
		oneShot, err := builder.InspectCandidate(t.Context(), snapshot, comparison.operation, comparison.index, comparison.side)
		if err != nil {
			t.Fatalf("one-shot InspectCandidate(%s, %d, %q): %v", comparison.operation, comparison.index, comparison.side, err)
		}
		if !bytes.Equal(prepared, oneShot) {
			t.Fatalf("%s %d %q: prepared and one-shot output differ:\n%s\nvs\n%s",
				comparison.operation, comparison.index, comparison.side, prepared, oneShot)
		}
	}
	if _, err := inspector.Inspect(t.Context(), "patch", -1, ""); err == nil {
		t.Fatalf("patch without a canonical path index succeeded")
	}
	if err := inspector.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	calls := 0
	failing := &PreparedCandidateInspector{cleanup: func() error {
		calls++
		return errors.New("cleanup failed")
	}}
	if err := failing.Close(); err == nil || !strings.Contains(err.Error(), "cleanup failed") {
		t.Fatalf("first Close error = %v, want cleanup failed", err)
	}
	if err := failing.Close(); err != nil {
		t.Fatalf("second Close error = %v, want nil", err)
	}
	if calls != 1 {
		t.Fatalf("cleanup ran %d times, want 1", calls)
	}
}

func TestCompatPreparedInspectorMemoizesIdenticalInspection(t *testing.T) {
	requireSnapshotGit(t)
	repo, snapshot := preparedCandidateSnapshot(t)
	inspector, err := SnapshotBuilder{Repo: repo}.PrepareCandidateInspector(t.Context(), snapshot)
	if err != nil {
		t.Fatalf("PrepareCandidateInspector: %v", err)
	}
	t.Cleanup(func() { _ = inspector.Close() })
	count := compatCountGitCommands(t)

	var firstNameStatus, firstPatch []byte
	for round := 0; round < 4; round++ {
		nameStatus, err := inspector.Inspect(t.Context(), "name-status", -1, "")
		if err != nil {
			t.Fatalf("round %d name-status: %v", round, err)
		}
		patch, err := inspector.Inspect(t.Context(), "patch", 0, "")
		if err != nil {
			t.Fatalf("round %d patch: %v", round, err)
		}
		if round == 0 {
			firstNameStatus, firstPatch = nameStatus, patch
			continue
		}
		if !bytes.Equal(nameStatus, firstNameStatus) || !bytes.Equal(patch, firstPatch) {
			t.Fatalf("round %d output differs from round 0", round)
		}
	}
	if *count != 2 {
		t.Fatalf("git commands after four rounds = %d, want 2", *count)
	}
	if _, err := inspector.Inspect(t.Context(), "patch", 1, ""); err != nil {
		t.Fatalf("patch 1: %v", err)
	}
	if *count != 3 {
		t.Fatalf("git commands after a new path = %d, want 3", *count)
	}

	first, err := inspector.Inspect(t.Context(), "patch", 1, "")
	if err != nil {
		t.Fatalf("patch 1 again: %v", err)
	}
	clone := bytes.Clone(first)
	for i := range first {
		first[i] = 'X'
	}
	again, err := inspector.Inspect(t.Context(), "patch", 1, "")
	if err != nil {
		t.Fatalf("patch 1 after caller mutation: %v", err)
	}
	if !bytes.Equal(again, clone) {
		t.Fatalf("caller mutation leaked into the cache:\n%s\nwant:\n%s", again, clone)
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			if _, err := inspector.Inspect(t.Context(), "patch", index, ""); err != nil {
				t.Errorf("concurrent patch %d: %v", index, err)
			}
		}(i % 2)
	}
	wg.Wait()
}

func TestCompatFrozenContextRenamePairsAreNotAliased(t *testing.T) {
	_, inspector, oldIndex, _, _, _ := compatRenameFixture(t)
	frozen := inspector.FrozenCandidateContext()
	if len(frozen.RenamePairs) == 0 {
		t.Fatalf("rename fixture produced no rename pairs")
	}
	for key := range frozen.RenamePairs {
		delete(frozen.RenamePairs, key)
	}
	frozen.RenamePairs["forged"] = renamePairInfo{partner: "forged-partner"}

	replayed := inspector.FrozenCandidateContext()
	if len(replayed.RenamePairs) == 0 {
		t.Fatalf("caller edits emptied the inspector's rename pairs")
	}
	if _, forged := replayed.RenamePairs["forged"]; forged {
		t.Fatalf("caller edits added a forged rename pair to the inspector")
	}
	patch, err := inspector.Inspect(context.Background(), "patch", oldIndex, "")
	if err != nil {
		t.Fatalf("Inspect patch: %v", err)
	}
	if !bytes.Contains(patch, []byte("rename from")) {
		t.Fatalf("patch for the renamed source is not rename-aware:\n%s", patch)
	}
}

func TestCompatPreparedInspectorPatchIsRenameAware(t *testing.T) {
	_, inspector, oldIndex, newIndex, _, _ := compatRenameFixture(t)
	for _, index := range []int{oldIndex, newIndex} {
		patch, err := inspector.Inspect(context.Background(), "patch", index, "")
		if err != nil {
			t.Fatalf("Inspect patch %d: %v", index, err)
		}
		text := string(patch)
		for _, want := range []string{"rename from moved-source.txt", "rename to moved-destination.txt"} {
			if !strings.Contains(text, want) {
				t.Fatalf("patch %d lacks %q:\n%s", index, want, text)
			}
		}
		for _, unwanted := range []string{"deleted file mode", "new file mode"} {
			if strings.Contains(text, unwanted) {
				t.Fatalf("patch %d contains %q:\n%s", index, unwanted, text)
			}
		}
	}
}

func TestCompatPreparedInspectorPatchStaysNoRenameWhenUnpaired(t *testing.T) {
	_, inspector, _, _, addedIndex, deletedIndex := compatRenameFixture(t)
	added, err := inspector.Inspect(context.Background(), "patch", addedIndex, "")
	if err != nil {
		t.Fatalf("Inspect added patch: %v", err)
	}
	if !bytes.Contains(added, []byte("new file mode")) || bytes.Contains(added, []byte("rename")) {
		t.Fatalf("unpaired addition patch is wrong:\n%s", added)
	}
	deleted, err := inspector.Inspect(context.Background(), "patch", deletedIndex, "")
	if err != nil {
		t.Fatalf("Inspect deleted patch: %v", err)
	}
	if !bytes.Contains(deleted, []byte("deleted file mode")) || bytes.Contains(deleted, []byte("rename")) {
		t.Fatalf("unpaired deletion patch is wrong:\n%s", deleted)
	}
}

func TestCompatPreparedInspectorDegradesWhenPairingFails(t *testing.T) {
	requireSnapshotGit(t)
	repo := initSnapshotRepo(t)
	writeSnapshotFile(t, repo, "moved-source.txt", "line one\nline two\nline three\n")
	gitSnapshot(t, repo, "add", "--", "moved-source.txt")
	gitSnapshot(t, repo, "commit", "-m", "base")
	gitSnapshot(t, repo, "mv", "moved-source.txt", "moved-destination.txt")
	gitSnapshot(t, repo, "add", "-A", "--")
	builder := SnapshotBuilder{Repo: repo}
	snapshot, err := builder.Build(context.Background(), Target{
		Kind:              TargetCurrentChanges,
		Projection:        ProjectionStaged,
		IntendedUntracked: []string{},
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	original := gitCommandContext
	t.Cleanup(func() { gitCommandContext = original })
	gitCommandContext = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		if slices.Contains(args, "-M") {
			return original(ctx, "git", "not-a-real-git-subcommand-for-testing")
		}
		return original(ctx, name, args...)
	}

	inspector, err := builder.PrepareCandidateInspector(context.Background(), snapshot)
	if err != nil {
		t.Fatalf("PrepareCandidateInspector must degrade to no renames instead of aborting: %v", err)
	}
	defer func() { _ = inspector.Close() }()
	index := slices.Index(compatManifestPaths(inspector.FrozenCandidateContext().ChangedPathManifest), "moved-source.txt")
	if index < 0 {
		index = 0
	}
	patch, err := inspector.Inspect(context.Background(), "patch", index, "")
	if err != nil {
		t.Fatalf("Inspect patch: %v", err)
	}
	if !bytes.Contains(patch, []byte("deleted file mode")) {
		t.Fatalf("degraded patch is not a plain deletion:\n%s", patch)
	}
}

func TestCompatGitObjectFormatDegradesOnOldGit(t *testing.T) {
	requireSnapshotGit(t)
	resetGitObjectFormatCapabilityCache(t)
	repo := initSnapshotRepo(t)
	compatInstallShowObjectFormatRejectingGit(t)

	format, err := gitObjectFormat(context.Background(), repo)
	if err != nil || format != "sha1" {
		t.Fatalf("gitObjectFormat = %q, %v; want sha1, nil", format, err)
	}
	gitShowObjectFormatMu.Lock()
	unsupported := gitShowObjectFormatUnsupported
	gitShowObjectFormatMu.Unlock()
	if !unsupported {
		t.Fatalf("the capability cache did not record that --show-object-format is unsupported")
	}
	format, err = gitObjectFormat(context.Background(), repo)
	if err != nil || format != "sha1" {
		t.Fatalf("second gitObjectFormat = %q, %v; want sha1, nil", format, err)
	}
}
