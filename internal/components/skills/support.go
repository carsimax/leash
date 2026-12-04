package skills

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// Support assets are the non-skill files that installed skills depend on:
// the skills/_shared references (skill-resolver, review-ledger-contract, ...)
// Up to v3.7.0 the SDD component installed them; its
// retirement dropped them by accident while the installed skills still point
// at them (#4471). The skills component now owns them.

const (
	// runtimeAgentIDPlaceholder is the identity slot the shared review ledger
	// contract carries; it is bound to the runtime that receives the bytes.
	runtimeAgentIDPlaceholder = "{{LSH_RUNTIME_AGENT_ID}}"
	sharedDirName             = "_shared"
	// compatibilityRuntimeSlot binds the shared ~/.agents/skills root, which
	// every runtime reads, to a generic slot instead of one runtime identity.
	compatibilityRuntimeSlot = "<runtime>"
)

// internalSharedSources are embedded under skills/_shared as source material
// for rendered prompts only. No installed text references them and v3.7.0
// never installed them.
var internalSharedSources = map[string]bool{"lsh-orchestrator-sections.md": true}

// retiredSharedReferences names skills/_shared files that earlier releases
// installed and no embedded asset replaces. Sync removes them and uninstall
// lists them, so a retired reference never lingers in an existing install.
var retiredSharedReferences = []string{"provider-defect-report.md"}

// RetiredSharedReferencePaths returns the retired skills/_shared files the
// skills component removes from skillDir. Backup targets and uninstall add
// them to SharedReferencePaths, which lists only files that are written.
func RetiredSharedReferencePaths(skillDir string) []string {
	paths := make([]string, 0, len(retiredSharedReferences))
	for _, name := range retiredSharedReferences {
		paths = append(paths, filepath.Join(skillDir, sharedDirName, name))
	}
	return paths
}

// SharedReferencePaths returns every skills/_shared file the skills
// component writes into skillDir.
func SharedReferencePaths(skillDir string) ([]string, error) {
	references, err := sharedReferences(skillDir)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(references))
	for _, reference := range references {
		paths = append(paths, reference.destination)
	}
	return paths, nil
}

func sharedReferences(skillDir string) ([]directoryAsset, error) {
	names, err := assets.SharedSkillFileNames()
	if err != nil {
		return nil, fmt.Errorf("resolve shared skill references: %w", err)
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("resolve shared skill references: embedded %s listing is empty", assets.SharedSkillDir)
	}
	references := make([]directoryAsset, 0, len(names))
	for _, name := range names {
		if internalSharedSources[name] {
			continue
		}
		references = append(references, directoryAsset{
			source:      assets.SharedSkillDir + "/" + name,
			destination: filepath.Join(skillDir, sharedDirName, filepath.FromSlash(name)),
		})
	}
	return references, nil
}

// SupportFilePaths returns every support file InjectWithCapability writes for
// the adapter: the shared references.
func SupportFilePaths(homeDir string, adapter agents.Adapter, skillIDs []model.SkillID) ([]string, error) {
	if !adapter.SupportsSkills() {
		return nil, nil
	}
	skillDir := adapter.SkillsDir(homeDir)
	if skillDir == "" {
		return nil, nil
	}
	return SharedReferencePaths(skillDir)
}

// injectSupportFiles writes the shared references for one runtime, binding the runtime identity the shared review contract states.
func injectSupportFiles(adapter agents.Adapter, skillDir string, skillIDs []model.SkillID) (InjectionResult, error) {
	result, err := injectSharedReferences(skillDir, string(adapter.Agent()), filemerge.WriteFileAtomic)
	if err != nil {
		return InjectionResult{}, err
	}
	return result, nil
}

// injectSharedReferences writes every installable skills/_shared reference
// through writeFile, binding the review contract's runtime placeholder.
func injectSharedReferences(skillDir, runtime string, writeFile func(string, []byte, fs.FileMode) (filemerge.WriteResult, error)) (InjectionResult, error) {
	result := InjectionResult{}
	references, err := sharedReferences(skillDir)
	if err != nil {
		return InjectionResult{}, err
	}
	for _, reference := range references {
		content, err := assets.Read(reference.source)
		if err != nil {
			return InjectionResult{}, fmt.Errorf("read %q: %w", reference.source, err)
		}
		if len(content) == 0 {
			return InjectionResult{}, fmt.Errorf("embedded asset %q is empty", reference.source)
		}
		content = strings.ReplaceAll(content, runtimeAgentIDPlaceholder, runtime)
		if err := result.write(writeFile, reference.destination, content); err != nil {
			return InjectionResult{}, err
		}
	}
	// A retired reference is removed only as a regular file; a directory or
	// symlink a user placed there is left alone.
	for _, path := range RetiredSharedReferencePaths(skillDir) {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if err := os.Remove(path); err != nil {
			return InjectionResult{}, fmt.Errorf("remove retired shared reference %q: %w", path, err)
		}
		result.Changed = true
	}
	return result, nil
}

func (r *InjectionResult) write(writeFile func(string, []byte, fs.FileMode) (filemerge.WriteResult, error), path, content string) error {
	written, err := writeFile(path, []byte(content), 0o644)
	if err != nil {
		return fmt.Errorf("write %q: %w", path, err)
	}
	r.Changed = r.Changed || written.Changed
	r.Files = append(r.Files, path)
	return nil
}
