package skills

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// skillFiles drops the support files (skills/_shared references) so assertions can count only the per-skill files.
func skillFiles(files []string) []string {
	var out []string
	sep := string(filepath.Separator)
	for _, file := range files {
		if strings.Contains(file, sep+sharedDirName+sep) || strings.Contains(file, sep+"commands"+sep) {
			continue
		}
		out = append(out, file)
	}
	return out
}

func TestInjectWritesSupportFiles(t *testing.T) {
	shared, err := assets.SharedSkillFileNames()
	if err != nil {
		t.Fatal(err)
	}
	shared = slices.DeleteFunc(shared, func(name string) bool { return internalSharedSources[name] })
	for _, tt := range []struct {
		agent model.AgentID
	}{
		{agent: model.AgentClaudeCode},
	} {
		t.Run(string(tt.agent), func(t *testing.T) {
			home := t.TempDir()
			adapter, err := agents.NewAdapter(tt.agent)
			if err != nil {
				t.Fatal(err)
			}
			result, err := Inject(home, adapter, []model.SkillID{model.SkillCreator, model.SkillJudgmentDay})
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range shared {
				path := filepath.Join(adapter.SkillsDir(home), sharedDirName, name)
				content, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("shared reference %s missing: %v", name, err)
				}
				if strings.Contains(string(content), runtimeAgentIDPlaceholder) {
					t.Fatalf("shared reference %s keeps the runtime placeholder", name)
				}
			}
			if _, err := os.Stat(filepath.Join(adapter.SkillsDir(home), sharedDirName, "lsh-orchestrator-sections.md")); !os.IsNotExist(err) {
				t.Fatalf("internal lsh-orchestrator-sections.md installed: %v", err)
			}
			declared, err := SupportFilePaths(home, adapter, []model.SkillID{model.SkillCreator, model.SkillJudgmentDay})
			if err != nil {
				t.Fatal(err)
			}
			written := map[string]bool{}
			for _, file := range result.Files {
				written[file] = true
			}
			for _, path := range declared {
				if !written[path] {
					t.Fatalf("declared support path %s was not reported as written", path)
				}
			}

			again, err := Inject(home, adapter, []model.SkillID{model.SkillCreator, model.SkillJudgmentDay})
			if err != nil || again.Changed {
				t.Fatalf("second inject changed=%v err=%v", again.Changed, err)
			}
		})
	}
}

func TestInjectDirectoryWithWriterBindsGenericRuntimeSlot(t *testing.T) {
	skillDir := t.TempDir()
	result, err := InjectDirectoryWithWriter(skillDir, []model.SkillID{model.SkillCreator}, filemerge.WriteFileAtomic)
	if err != nil {
		t.Fatal(err)
	}
	ledger, err := os.ReadFile(filepath.Join(skillDir, sharedDirName, "review-ledger-contract.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ledger), "--agent "+compatibilityRuntimeSlot) {
		t.Fatal("compatibility review ledger contract is not bound to the generic runtime slot")
	}
	declared, err := SharedReferencePaths(skillDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range declared {
		if !slices.Contains(result.Files, path) {
			t.Fatalf("declared shared reference %s was not written: %v", path, result.Files)
		}
	}
}

// Break: dropping the retired-reference removal from injectSharedReferences
// leaves provider-defect-report.md in existing installs after every sync;
// removing the regular-file guard would delete a user directory of that name.
func TestInjectRemovesRetiredSharedReferences(t *testing.T) {
	home := t.TempDir()
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(adapter.SkillsDir(home), sharedDirName)
	retired := filepath.Join(shared, "provider-defect-report.md")
	if err := os.MkdirAll(shared, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(retired, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := Inject(home, adapter, []model.SkillID{model.SkillCreator})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(retired); !os.IsNotExist(err) {
		t.Fatalf("retired reference survived sync: %v", err)
	}
	if !result.Changed {
		t.Fatal("removal not reported as a change")
	}
	if !slices.Contains(RetiredSharedReferencePaths(adapter.SkillsDir(home)), retired) {
		t.Fatal("retired reference path is not exported for backup and uninstall")
	}

	// A directory with that name is not a managed file and stays.
	dir := filepath.Join(shared, "provider-defect-report.md")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Inject(home, adapter, []model.SkillID{model.SkillCreator}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		t.Fatalf("user directory was removed: %v", err)
	}
}
