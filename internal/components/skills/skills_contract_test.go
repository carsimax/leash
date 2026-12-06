package skills_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/skills"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// Contract tests for docs/specs/go/components-skills.md, written against the
// exported API. Expectations about installed content are derived from the
// embedded tree, so rewording an asset does not break them.

const (
	contractPlaceholder = "{{LSH_RUNTIME_AGENT_ID}}"
	contractRetiredName = "provider-defect-report.md"
)

type contractAdapter struct {
	agent    model.AgentID
	supports bool
	dir      string
}

func (a contractAdapter) Agent() model.AgentID    { return a.agent }
func (a contractAdapter) Tier() model.SupportTier { return model.TierFull }
func (a contractAdapter) Detect(context.Context, string) (bool, string, string, bool, error) {
	return false, "", "", false, nil
}
func (a contractAdapter) InstallCommand(system.PlatformProfile) ([][]string, error) { return nil, nil }
func (a contractAdapter) GlobalConfigDir(string) string                             { return "" }
func (a contractAdapter) SystemPromptDir(string) string                             { return "" }
func (a contractAdapter) SystemPromptFile(string) string                            { return "" }
func (a contractAdapter) SkillsDir(home string) string {
	if a.dir == "" {
		return ""
	}
	return filepath.Join(home, a.dir)
}
func (a contractAdapter) SettingsPath(string) string { return "" }
func (a contractAdapter) SystemPromptStrategy() model.SystemPromptStrategy {
	return model.StrategyMarkdownSections
}
func (a contractAdapter) MCPStrategy() model.MCPStrategy      { return model.StrategySeparateMCPFiles }
func (a contractAdapter) MCPConfigPath(string, string) string { return "" }
func (a contractAdapter) SupportsOutputStyles() bool          { return false }
func (a contractAdapter) OutputStyleDir(string) string        { return "" }
func (a contractAdapter) SupportsSlashCommands() bool         { return false }
func (a contractAdapter) CommandsDir(string) string           { return "" }
func (a contractAdapter) SupportsSubAgents() bool             { return false }
func (a contractAdapter) SubAgentsDir(string) string          { return "" }
func (a contractAdapter) EmbeddedSubAgentsDir() string        { return "" }
func (a contractAdapter) SupportsSkills() bool                { return a.supports }
func (a contractAdapter) SupportsSystemPrompt() bool          { return false }
func (a contractAdapter) SupportsMCP() bool                   { return false }

func contractClaude() agents.Adapter { return claude.NewAdapter() }

func contractHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	return home
}

// contractEmbedded lists the embedded files of one skill, slash-separated and
// relative to the skill directory, in the order the embedded tree is walked.
func contractEmbedded(t *testing.T, id string) []string {
	t.Helper()
	root := "skills/" + id
	var out []string
	err := fs.WalkDir(assets.FS, root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			out = append(out, strings.TrimPrefix(p, root+"/"))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	if len(out) == 0 {
		t.Fatalf("embedded skill %s has no files", id)
	}
	return out
}

func contractSkillPaths(t *testing.T, dir string, ids ...string) []string {
	t.Helper()
	var out []string
	for _, id := range ids {
		for _, rel := range contractEmbedded(t, id) {
			out = append(out, filepath.Join(dir, id, filepath.FromSlash(rel)))
		}
	}
	return out
}

func contractSharedNames(t *testing.T) []string {
	t.Helper()
	names, err := assets.SharedSkillFileNames()
	if err != nil || len(names) == 0 {
		t.Fatalf("shared names = %v, %v", names, err)
	}
	return names
}

func contractSharedPaths(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	for _, name := range contractSharedNames(t) {
		out = append(out, filepath.Join(dir, "_shared", filepath.FromSlash(name)))
	}
	return out
}

func contractSame(t *testing.T, what string, got, want []string) {
	t.Helper()
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s =\n%q\nwant\n%q", what, got, want)
	}
}

func contractRead(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

// contractTree returns every regular file under root, relative and sorted.
func contractTree(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if !d.IsDir() {
			rel, _ := filepath.Rel(root, p)
			out = append(out, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

func contractIDs(ids ...string) []model.SkillID {
	out := make([]model.SkillID, 0, len(ids))
	for _, id := range ids {
		out = append(out, model.SkillID(id))
	}
	return out
}

func TestContractIsSDDSkill(t *testing.T) {
	for id, want := range map[model.SkillID]bool{
		"sdd-init": true, "sdd-": true, "sdd-anything-else": true,
		"sdd": false, "": false, "SDD-init": false, "xsdd-init": false, "lsh-sdd-x": false, "go-testing": false,
	} {
		if got := skills.IsSDDSkill(id); got != want {
			t.Errorf("IsSDDSkill(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestContractPresets(t *testing.T) {
	wantDefault := contractIDs("lsh-judgment", "go-testing", "lsh-debugging", "lsh-diagnose", "skill-creator", "skill-improver",
		"skill-registry", "chained-pr", "cognitive-doc-design", "tui-design", "work-unit-commits")
	wantAll := contractIDs("lsh-judgment", "go-testing", "lsh-debugging", "lsh-diagnose", "lsh-bench", "skill-creator", "skill-improver",
		"skill-registry", "chained-pr", "cognitive-doc-design", "tui-design", "work-unit-commits", "lsh-review-defect-workflow")
	if got := skills.DefaultSkills(); !reflect.DeepEqual(got, wantDefault) {
		t.Fatalf("DefaultSkills() = %q, want %q", got, wantDefault)
	}
	if got := skills.AllSkillIDs(); !reflect.DeepEqual(got, wantAll) {
		t.Fatalf("AllSkillIDs() = %q, want %q", got, wantAll)
	}

	// Callers own the returned slices.
	for name, list := range map[string]func() []model.SkillID{"DefaultSkills": skills.DefaultSkills, "AllSkillIDs": skills.AllSkillIDs} {
		first := list()
		want := append([]model.SkillID{}, first...)
		for i := range first {
			first[i] = "scribbled"
		}
		_ = append(first[:1], "appended")
		if got := list(); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s() changed after the caller modified an earlier result: %q", name, got)
		}
	}

	// Every listed skill is embedded with a SKILL.md, and none is retired.
	for _, id := range wantAll {
		if skills.IsSDDSkill(id) {
			t.Fatalf("%q is a retired ID", id)
		}
		if _, err := assets.Read("skills/" + string(id) + "/SKILL.md"); err != nil {
			t.Fatalf("skill %q has no embedded SKILL.md: %v", id, err)
		}
	}
}

func TestContractDirectoryPaths(t *testing.T) {
	dir := filepath.Join("some", "skills")
	ids := contractIDs("tui-design", "sdd-apply", "no-such-skill", "", "../go-testing", "chained-pr", "tui-design")
	want := contractSkillPaths(t, dir, "tui-design", "chained-pr", "tui-design")
	for _, capability := range []string{"", "capable", "small", "anything"} {
		got, err := skills.DirectoryPaths(dir, ids, capability)
		if err != nil {
			t.Fatal(err)
		}
		contractSame(t, "DirectoryPaths("+capability+")", got, want)
	}

	// Files come in walk order: a directory's entries sorted by name, with a
	// subdirectory expanded where its name sorts.
	rel := contractEmbedded(t, "tui-design")
	if !containsAll(rel, "SKILL.md", "NOTICE.md", "references/commands.md") {
		t.Fatalf("unexpected embedded layout for tui-design: %q", rel)
	}
	if !sort.StringsAreSorted(rel) {
		t.Fatalf("walk order is not byte order for tui-design: %q", rel)
	}

	for _, empty := range [][]model.SkillID{nil, {}, contractIDs("sdd-init", "missing")} {
		got, err := skills.DirectoryPaths(dir, empty, "")
		if err != nil || len(got) != 0 {
			t.Fatalf("DirectoryPaths(%q) = %q, %v; want no paths", empty, got, err)
		}
	}

	// The path of an unused directory is only joined, never touched.
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("DirectoryPaths created %s", dir)
	}
}

func containsAll(list []string, want ...string) bool {
	have := map[string]bool{}
	for _, item := range list {
		have[item] = true
	}
	for _, item := range want {
		if !have[item] {
			return false
		}
	}
	return true
}

// Pinned as-is: any embedded directory under skills/ is accepted as a skill
// ID, including the shared-references directory.
func TestContractDirectoryPathsAcceptsSharedDirectoryAsID(t *testing.T) {
	got, err := skills.DirectoryPaths("d", contractIDs("_shared"), "")
	if err != nil {
		t.Fatal(err)
	}
	contractSame(t, "DirectoryPaths(_shared)", got, contractSharedPaths(t, "d"))
}

func TestContractInjectDirectoryWithCapability(t *testing.T) {
	for _, capability := range []string{"", "capable"} {
		t.Run("capability="+capability, func(t *testing.T) {
			dir := filepath.Join(contractHome(t), "nested", "skills")
			ids := contractIDs("go-testing", "sdd-verify", "ghost", "chained-pr")
			res, err := skills.InjectDirectoryWithCapability(dir, ids, capability)
			if err != nil {
				t.Fatal(err)
			}
			want := contractSkillPaths(t, dir, "go-testing", "chained-pr")
			contractSame(t, "Files", res.Files, want)
			if !res.Changed || !reflect.DeepEqual(res.Skipped, contractIDs("ghost")) {
				t.Fatalf("result = Changed %v, Skipped %q; want changed and only the unknown ID skipped", res.Changed, res.Skipped)
			}
			for _, id := range []string{"go-testing", "chained-pr"} {
				for _, rel := range contractEmbedded(t, id) {
					content := assets.MustRead("skills/" + id + "/" + rel)
					if capability != "" {
						content = filemerge.ExtractHTMLCommentSection(content, "model-"+capability)
					}
					path := filepath.Join(dir, id, filepath.FromSlash(rel))
					if got := contractRead(t, path); got != content {
						t.Fatalf("%s differs from the embedded asset", path)
					}
					if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o644 {
						t.Fatalf("mode of %s = %v, %v", path, info.Mode().Perm(), err)
					}
				}
			}
			// Directory injection writes skills only: no shared references.
			if got := len(contractTree(t, dir)); got != len(want) {
				t.Fatalf("tree holds %d files, want %d", got, len(want))
			}

			again, err := skills.InjectDirectoryWithCapability(dir, ids, capability)
			if err != nil {
				t.Fatal(err)
			}
			if again.Changed {
				t.Fatal("second run reported a change")
			}
			contractSame(t, "second run Files", again.Files, want)
			if !reflect.DeepEqual(again.Skipped, contractIDs("ghost")) {
				t.Fatalf("second run Skipped = %q", again.Skipped)
			}
		})
	}

	t.Run("nothing installable", func(t *testing.T) {
		dir := filepath.Join(contractHome(t), "skills")
		res, err := skills.InjectDirectoryWithCapability(dir, contractIDs("sdd-init"), "")
		if err != nil || res.Changed || len(res.Files) != 0 || res.Skipped != nil {
			t.Fatalf("result = %+v, %v", res, err)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("skills directory was created: %v", err)
		}
	})

	t.Run("drifted file is restored and user files stay", func(t *testing.T) {
		dir := filepath.Join(contractHome(t), "skills")
		ids := contractIDs("go-testing")
		if _, err := skills.InjectDirectoryWithCapability(dir, ids, ""); err != nil {
			t.Fatal(err)
		}
		skill := filepath.Join(dir, "go-testing", "SKILL.md")
		extra := filepath.Join(dir, "go-testing", "mine.md")
		if err := os.WriteFile(skill, []byte("edited"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(skill, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(extra, []byte("mine"), 0o644); err != nil {
			t.Fatal(err)
		}
		res, err := skills.InjectDirectoryWithCapability(dir, ids, "")
		if err != nil || !res.Changed {
			t.Fatalf("result = %+v, %v", res, err)
		}
		if contractRead(t, skill) != assets.MustRead("skills/go-testing/SKILL.md") {
			t.Fatal("SKILL.md was not restored")
		}
		if info, _ := os.Stat(skill); info.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %v, want the existing 0600 kept", info.Mode().Perm())
		}
		if contractRead(t, extra) != "mine" {
			t.Fatal("unmanaged file changed")
		}
	})
}

type contractCall struct {
	path    string
	content string
	mode    fs.FileMode
}

func TestContractWriterSeam(t *testing.T) {
	dir := filepath.Join(contractHome(t), "skills")
	ids := contractIDs("chained-pr", "ghost", "go-testing")
	want := contractSkillPaths(t, dir, "chained-pr", "go-testing")

	t.Run("receives every file in order and decides Changed", func(t *testing.T) {
		for _, changedAt := range []int{-1, len(want) - 1} {
			var calls []contractCall
			res, err := skills.InjectDirectoryWithCapabilityWithWriter(dir, ids, "", func(path string, content []byte, mode fs.FileMode) (filemerge.WriteResult, error) {
				calls = append(calls, contractCall{path, string(content), mode})
				return filemerge.WriteResult{Changed: len(calls)-1 == changedAt}, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if res.Changed != (changedAt >= 0) {
				t.Fatalf("Changed = %v with a change reported at call %d", res.Changed, changedAt)
			}
			contractSame(t, "Files", res.Files, want)
			if !reflect.DeepEqual(res.Skipped, contractIDs("ghost")) {
				t.Fatalf("Skipped = %q", res.Skipped)
			}
			if len(calls) != len(want) {
				t.Fatalf("writer called %d times, want %d", len(calls), len(want))
			}
			for i, call := range calls {
				if call.path != want[i] || call.mode != 0o644 || call.content == "" {
					t.Fatalf("call %d = %q mode %o (%d bytes), want %q mode 644", i, call.path, call.mode, len(call.content), want[i])
				}
			}
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Fatalf("the package wrote to disk behind the writer: %v", err)
		}
	})

	t.Run("first failure stops the run", func(t *testing.T) {
		boom := errors.New("boom")
		calls := 0
		res, err := skills.InjectDirectoryWithCapabilityWithWriter(dir, ids, "", func(string, []byte, fs.FileMode) (filemerge.WriteResult, error) {
			calls++
			if calls == 2 {
				return filemerge.WriteResult{Changed: true}, boom
			}
			return filemerge.WriteResult{Changed: true}, nil
		})
		wantErr := "write \"" + want[1] + "\": boom"
		if err == nil || err.Error() != wantErr || !errors.Is(err, boom) {
			t.Fatalf("error = %v, want %q wrapping the writer's error", err, wantErr)
		}
		if calls != 2 {
			t.Fatalf("writer called %d times, want 2", calls)
		}
		if res.Changed || res.Files != nil || res.Skipped != nil {
			t.Fatalf("result = %+v, want zero value", res)
		}
	})
}

func TestContractInjectDirectoryWithWriter(t *testing.T) {
	dir := filepath.Join(contractHome(t), ".agents", "skills")
	ids := contractIDs("go-testing", "sdd-init", "ghost")
	wantFiles := append(contractSkillPaths(t, dir, "go-testing"), contractSharedPaths(t, dir)...)

	var calls []contractCall
	res, err := skills.InjectDirectoryWithWriter(dir, ids, func(path string, content []byte, mode fs.FileMode) (filemerge.WriteResult, error) {
		calls = append(calls, contractCall{path, string(content), mode})
		return filemerge.WriteFileAtomic(path, content, mode)
	})
	if err != nil {
		t.Fatal(err)
	}
	contractSame(t, "Files", res.Files, wantFiles)
	if !res.Changed || !reflect.DeepEqual(res.Skipped, contractIDs("ghost")) {
		t.Fatalf("result = Changed %v, Skipped %q", res.Changed, res.Skipped)
	}
	if len(calls) != len(wantFiles) {
		t.Fatalf("writer called %d times, want %d", len(calls), len(wantFiles))
	}
	bound := 0
	for i, call := range calls {
		if call.path != wantFiles[i] || call.mode != 0o644 {
			t.Fatalf("call %d = %q mode %o", i, call.path, call.mode)
		}
	}
	for _, name := range contractSharedNames(t) {
		asset := assets.MustRead(assets.SharedSkillDir + "/" + name)
		got := contractRead(t, filepath.Join(dir, "_shared", filepath.FromSlash(name)))
		if got != strings.ReplaceAll(asset, contractPlaceholder, "<runtime>") {
			t.Fatalf("shared reference %s is not the asset with the generic runtime slot", name)
		}
		if strings.Contains(asset, contractPlaceholder) {
			bound++
		}
	}
	if bound == 0 {
		t.Fatal("no shared reference carries the runtime placeholder; the binding is not exercised")
	}

	t.Run("shared write failure", func(t *testing.T) {
		boom := errors.New("boom")
		first := contractSharedPaths(t, dir)[0]
		res, err := skills.InjectDirectoryWithWriter(dir, nil, func(path string, content []byte, mode fs.FileMode) (filemerge.WriteResult, error) {
			return filemerge.WriteResult{}, boom
		})
		if err == nil || err.Error() != "write \""+first+"\": boom" || !errors.Is(err, boom) {
			t.Fatalf("error = %v", err)
		}
		if res.Changed || res.Files != nil {
			t.Fatalf("result = %+v, want zero value", res)
		}
	})
}

func TestContractInjectForAdapter(t *testing.T) {
	home := contractHome(t)
	dir := filepath.Join(home, ".claude", "skills")
	ids := contractIDs("lsh-judgment", "sdd-apply", "ghost", "tui-design")
	want := append(contractSkillPaths(t, dir, "lsh-judgment", "tui-design"), contractSharedPaths(t, dir)...)

	res, err := skills.Inject(home, contractClaude(), ids)
	if err != nil {
		t.Fatal(err)
	}
	contractSame(t, "Files", res.Files, want)
	if !res.Changed || !reflect.DeepEqual(res.Skipped, contractIDs("ghost")) {
		t.Fatalf("result = Changed %v, Skipped %q", res.Changed, res.Skipped)
	}
	sorted := append([]string{}, want...)
	for i, p := range sorted {
		sorted[i], _ = filepath.Rel(home, p)
	}
	sort.Strings(sorted)
	contractSame(t, "files under home", contractTree(t, home), sorted)
	for _, name := range contractSharedNames(t) {
		asset := assets.MustRead(assets.SharedSkillDir + "/" + name)
		path := filepath.Join(dir, "_shared", filepath.FromSlash(name))
		if got := contractRead(t, path); got != strings.ReplaceAll(asset, contractPlaceholder, "claude-code") {
			t.Fatalf("shared reference %s is not the asset bound to the adapter's agent ID", name)
		}
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o644 {
			t.Fatalf("mode of %s = %v, %v", path, info.Mode().Perm(), err)
		}
	}

	again, err := skills.InjectWithCapability(home, contractClaude(), ids, "")
	if err != nil {
		t.Fatal(err)
	}
	if again.Changed {
		t.Fatal("second run reported a change")
	}
	contractSame(t, "second run Files", again.Files, want)

	t.Run("agent identity comes from the adapter", func(t *testing.T) {
		home := contractHome(t)
		adapter := contractAdapter{agent: "some-runtime", supports: true, dir: "sk"}
		res, err := skills.InjectWithCapability(home, adapter, nil, "capable")
		if err != nil {
			t.Fatal(err)
		}
		contractSame(t, "Files", res.Files, contractSharedPaths(t, filepath.Join(home, "sk")))
		for _, name := range contractSharedNames(t) {
			asset := assets.MustRead(assets.SharedSkillDir + "/" + name)
			got := contractRead(t, filepath.Join(home, "sk", "_shared", filepath.FromSlash(name)))
			// A capability never filters shared references.
			if got != strings.ReplaceAll(asset, contractPlaceholder, "some-runtime") {
				t.Fatalf("shared reference %s mismatch", name)
			}
		}
	})
}

func TestContractAdapterWithoutSkillsSkipsEverything(t *testing.T) {
	ids := contractIDs("go-testing", "sdd-init", "ghost")
	for name, adapter := range map[string]contractAdapter{
		"skills unsupported": {agent: "a", supports: false, dir: "sk"},
		"no skills dir":      {agent: "a", supports: true, dir: ""},
	} {
		t.Run(name, func(t *testing.T) {
			home := contractHome(t)
			for _, call := range []func() (skills.InjectionResult, error){
				func() (skills.InjectionResult, error) { return skills.Inject(home, adapter, ids) },
				func() (skills.InjectionResult, error) {
					return skills.InjectWithCapability(home, adapter, ids, "small")
				},
			} {
				res, err := call()
				if err != nil || res.Changed || res.Files != nil || !reflect.DeepEqual(res.Skipped, ids) {
					t.Fatalf("result = %+v, %v; want every requested ID skipped", res, err)
				}
			}
			paths, err := skills.SupportFilePaths(home, adapter, ids)
			if err != nil || paths != nil {
				t.Fatalf("SupportFilePaths = %q, %v; want nil", paths, err)
			}
			if entries, _ := os.ReadDir(home); len(entries) != 0 {
				t.Fatalf("home has %d entries, want none", len(entries))
			}
		})
	}
}

func TestContractPathHelpers(t *testing.T) {
	home := filepath.Join("h", "ome")
	dir := filepath.Join(home, ".claude", "skills")

	if got, want := skills.SkillPathForAgent(home, contractClaude(), "go-testing"), filepath.Join(dir, "go-testing", "SKILL.md"); got != want {
		t.Fatalf("SkillPathForAgent = %q, want %q", got, want)
	}
	// No capability, catalog or retirement check: the path is only joined.
	unsupported := contractAdapter{agent: "a", supports: false, dir: "sk"}
	if got, want := skills.SkillPathForAgent(home, unsupported, "sdd-init"), filepath.Join(home, "sk", "sdd-init", "SKILL.md"); got != want {
		t.Fatalf("SkillPathForAgent(unsupported, retired) = %q, want %q", got, want)
	}
	if got := skills.SkillPathForAgent(home, contractAdapter{supports: true}, "go-testing"); got != "" {
		t.Fatalf("SkillPathForAgent(no dir) = %q, want empty", got)
	}

	shared, err := skills.SharedReferencePaths(dir)
	if err != nil {
		t.Fatal(err)
	}
	contractSame(t, "SharedReferencePaths", shared, contractSharedPaths(t, dir))
	if !sort.StringsAreSorted(contractSharedNames(t)) {
		t.Fatal("shared names are not sorted")
	}

	support, err := skills.SupportFilePaths(home, contractClaude(), nil)
	if err != nil {
		t.Fatal(err)
	}
	contractSame(t, "SupportFilePaths", support, shared)
	withIDs, err := skills.SupportFilePaths(home, contractClaude(), contractIDs("go-testing", "ghost"))
	if err != nil {
		t.Fatal(err)
	}
	contractSame(t, "SupportFilePaths ignores the skill IDs", withIDs, shared)

	retired := skills.RetiredSharedReferencePaths(dir)
	contractSame(t, "RetiredSharedReferencePaths", retired, []string{filepath.Join(dir, "_shared", contractRetiredName)})
	for _, live := range shared {
		if live == retired[0] {
			t.Fatal("a retired reference is also a live one")
		}
	}
	if _, err := os.Stat("h"); !os.IsNotExist(err) {
		t.Fatal("path helpers touched the filesystem")
	}
}

func TestContractRetiredSharedReferenceRemoval(t *testing.T) {
	setup := func(t *testing.T) (home, retired string) {
		t.Helper()
		home = contractHome(t)
		if _, err := skills.Inject(home, contractClaude(), nil); err != nil {
			t.Fatal(err)
		}
		return home, filepath.Join(home, ".claude", "skills", "_shared", contractRetiredName)
	}

	t.Run("regular file is removed and reported as a change", func(t *testing.T) {
		home, retired := setup(t)
		if err := os.WriteFile(retired, []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
		res, err := skills.Inject(home, contractClaude(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if !res.Changed {
			t.Fatal("Changed = false although a retired reference was removed")
		}
		for _, f := range res.Files {
			if f == retired {
				t.Fatal("the removed path is listed in Files")
			}
		}
		if _, err := os.Lstat(retired); !os.IsNotExist(err) {
			t.Fatalf("retired reference still exists: %v", err)
		}
		again, err := skills.Inject(home, contractClaude(), nil)
		if err != nil || again.Changed {
			t.Fatalf("next run = %+v, %v; want unchanged", again, err)
		}
	})

	t.Run("directory is left alone", func(t *testing.T) {
		home, retired := setup(t)
		if err := os.Mkdir(retired, 0o755); err != nil {
			t.Fatal(err)
		}
		res, err := skills.Inject(home, contractClaude(), nil)
		if err != nil || res.Changed {
			t.Fatalf("result = %+v, %v", res, err)
		}
		if info, err := os.Lstat(retired); err != nil || !info.IsDir() {
			t.Fatalf("directory was removed: %v", err)
		}
	})

	t.Run("symlink is left alone", func(t *testing.T) {
		home, retired := setup(t)
		target := filepath.Join(home, "target.md")
		if err := os.WriteFile(target, []byte("t"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, retired); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		res, err := skills.Inject(home, contractClaude(), nil)
		if err != nil || res.Changed {
			t.Fatalf("result = %+v, %v", res, err)
		}
		if link, err := os.Readlink(retired); err != nil || link != target {
			t.Fatalf("symlink changed: %q, %v", link, err)
		}
	})

	t.Run("compatibility root removes it even when the writer reports no change", func(t *testing.T) {
		dir := filepath.Join(contractHome(t), "skills")
		retired := filepath.Join(dir, "_shared", contractRetiredName)
		if err := os.MkdirAll(filepath.Dir(retired), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(retired, []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
		res, err := skills.InjectDirectoryWithWriter(dir, nil, func(string, []byte, fs.FileMode) (filemerge.WriteResult, error) {
			return filemerge.WriteResult{}, nil
		})
		if err != nil || !res.Changed {
			t.Fatalf("result = %+v, %v; want Changed from the removal alone", res, err)
		}
		if _, err := os.Lstat(retired); !os.IsNotExist(err) {
			t.Fatalf("retired reference still exists: %v", err)
		}
	})

	t.Run("removal failure", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root can remove from a read-only directory")
		}
		home, retired := setup(t)
		if err := os.WriteFile(retired, []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
		shared := filepath.Dir(retired)
		if err := os.Chmod(shared, 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(shared, 0o755) })
		res, err := skills.Inject(home, contractClaude(), nil)
		prefix := "remove retired shared reference \"" + retired + "\": "
		if err == nil || !strings.HasPrefix(err.Error(), prefix) || !errors.Is(err, fs.ErrPermission) {
			t.Fatalf("error = %v, want prefix %q wrapping a permission error", err, prefix)
		}
		if res.Changed || res.Files != nil {
			t.Fatalf("result = %+v, want zero value", res)
		}
		if contractRead(t, retired) != "old" {
			t.Fatal("retired reference changed")
		}
	})
}

func TestContractWriteFailureLeavesEarlierFilesInPlace(t *testing.T) {
	home := contractHome(t)
	dir := filepath.Join(home, ".claude", "skills")
	// A regular file where the second skill's directory must go.
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	blocker := filepath.Join(dir, "go-testing")
	if err := os.WriteFile(blocker, []byte("in the way"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := skills.Inject(home, contractClaude(), contractIDs("chained-pr", "go-testing"))
	firstBlocked := contractSkillPaths(t, dir, "go-testing")[0]
	if err == nil || !strings.HasPrefix(err.Error(), "write \""+firstBlocked+"\": ") {
		t.Fatalf("error = %v, want a write error for %q", err, firstBlocked)
	}
	if res.Changed || res.Files != nil || res.Skipped != nil {
		t.Fatalf("result = %+v, want zero value", res)
	}
	if contractRead(t, blocker) != "in the way" {
		t.Fatal("blocking file changed")
	}
	// No rollback: the first skill is installed, the shared references are not.
	for _, p := range contractSkillPaths(t, dir, "chained-pr") {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("%s should have been written before the failure: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "_shared")); !os.IsNotExist(err) {
		t.Fatalf("shared references were written after a failure: %v", err)
	}
}
