package skills

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const (
	// sharedDirName is the directory, inside a skills directory, that holds
	// the references several skills share.
	sharedDirName = "_shared"
	// runtimeAgentIDPlaceholder is replaced in shared references by the
	// runtime that reads them.
	runtimeAgentIDPlaceholder = "{{LSH_RUNTIME_AGENT_ID}}"
	// compatibilityRuntimeSlot stands for the runtime in the compatibility
	// root, which no single runtime owns.
	compatibilityRuntimeSlot = "<runtime>"
)

// retiredSharedReferenceNames are shared references earlier releases
// installed and this one removes.
var retiredSharedReferenceNames = []string{"provider-defect-report.md"}

// SharedReferencePaths returns where the shared references are installed
// inside skillDir, sorted by name.
func SharedReferencePaths(skillDir string) ([]string, error) {
	names, err := sharedReferenceNames()
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(names))
	for _, name := range names {
		paths = append(paths, sharedReferencePath(skillDir, name))
	}
	return paths, nil
}

// RetiredSharedReferencePaths returns the shared references inside skillDir
// that an injection removes.
func RetiredSharedReferencePaths(skillDir string) []string {
	paths := make([]string, 0, len(retiredSharedReferenceNames))
	for _, name := range retiredSharedReferenceNames {
		paths = append(paths, sharedReferencePath(skillDir, name))
	}
	return paths
}

// SupportFilePaths returns the shared references Inject writes for the
// adapter, whatever the skills requested; nil when it has no skills
// directory.
func SupportFilePaths(homeDir string, adapter agents.Adapter, skillIDs []model.SkillID) ([]string, error) {
	skillDir := adapterSkillsDir(homeDir, adapter)
	if skillDir == "" {
		return nil, nil
	}
	return SharedReferencePaths(skillDir)
}

func sharedReferencePath(skillDir, name string) string {
	return filepath.Join(skillDir, sharedDirName, filepath.FromSlash(name))
}

func sharedReferenceNames() ([]string, error) {
	names, err := assets.SharedSkillFileNames()
	if err != nil {
		return nil, fmt.Errorf("resolve shared skill references: %w", err)
	}
	if len(names) == 0 {
		return nil, errors.New("resolve shared skill references: embedded skills/_shared listing is empty")
	}
	return names, nil
}

// withSharedReferences adds the shared references to an injection into
// skillDir. Any error discards the whole result.
func withSharedReferences(result InjectionResult, skillDir, runtime string, writeFile fileWriter) (InjectionResult, error) {
	if err := injectSharedReferences(&result, skillDir, runtime, writeFile); err != nil {
		return InjectionResult{}, err
	}
	return result, nil
}

// injectSharedReferences writes the shared references into skillDir with the
// runtime placeholder bound to runtime, then removes the retired ones.
func injectSharedReferences(result *InjectionResult, skillDir, runtime string, writeFile fileWriter) error {
	names, err := sharedReferenceNames()
	if err != nil {
		return err
	}
	for _, name := range names {
		content, err := readEmbedded(assets.SharedSkillDir + "/" + name)
		if err != nil {
			return err
		}
		content = strings.ReplaceAll(content, runtimeAgentIDPlaceholder, runtime)
		if err := result.write(writeFile, sharedReferencePath(skillDir, name), content); err != nil {
			return err
		}
	}
	for _, path := range RetiredSharedReferencePaths(skillDir) {
		removed, err := removeRegularFile(path)
		if err != nil {
			return fmt.Errorf("remove retired shared reference %q: %w", path, err)
		}
		result.Changed = result.Changed || removed
	}
	return nil
}

// removeRegularFile removes path when it is a regular file and reports
// whether it did. Anything else, a missing path included, is left alone.
func removeRegularFile(path string) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false, nil
	}
	if err := os.Remove(path); err != nil {
		return false, err
	}
	return true, nil
}
