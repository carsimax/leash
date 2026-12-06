// Package skills copies the embedded skills, and the references they share,
// into a skills directory.
package skills

import (
	"fmt"
	"io/fs"
	"log"
	"path/filepath"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const (
	embeddedSkillsRoot = "skills"
	skillFileName      = "SKILL.md"
	installedFileMode  = 0o644
)

// InjectionResult reports the files a call handled, whether any changed and
// the requested skills that have no embedded directory.
type InjectionResult struct {
	Changed bool
	Files   []string
	Skipped []model.SkillID
}

// fileWriter has the signature of filemerge.WriteFileAtomic.
type fileWriter = func(string, []byte, fs.FileMode) (filemerge.WriteResult, error)

// embeddedFile pairs an embedded asset with the path it is installed at.
type embeddedFile struct {
	asset       string
	destination string
}

// Inject installs the skills and the shared references into the adapter's
// skills directory.
func Inject(homeDir string, adapter agents.Adapter, skillIDs []model.SkillID) (InjectionResult, error) {
	return InjectWithCapability(homeDir, adapter, skillIDs, "")
}

// InjectWithCapability is Inject with skill files reduced to their section
// for the model capability, where they have one. An adapter without a skills
// directory reports every requested skill as skipped.
func InjectWithCapability(homeDir string, adapter agents.Adapter, skillIDs []model.SkillID, capability string) (InjectionResult, error) {
	skillDir := adapterSkillsDir(homeDir, adapter)
	if skillDir == "" {
		return InjectionResult{Skipped: skillIDs}, nil
	}
	result, err := InjectDirectoryWithCapability(skillDir, skillIDs, capability)
	if err != nil {
		return InjectionResult{}, err
	}
	return withSharedReferences(result, skillDir, string(adapter.Agent()), filemerge.WriteFileAtomic)
}

// InjectDirectoryWithWriter installs the skills and the shared references
// into the compatibility root skillDir, which every runtime reads.
func InjectDirectoryWithWriter(skillDir string, skillIDs []model.SkillID, writeFile func(string, []byte, fs.FileMode) (filemerge.WriteResult, error)) (InjectionResult, error) {
	result, err := InjectDirectoryWithCapabilityWithWriter(skillDir, skillIDs, "", writeFile)
	if err != nil {
		return InjectionResult{}, err
	}
	return withSharedReferences(result, skillDir, compatibilityRuntimeSlot, writeFile)
}

// InjectDirectoryWithCapability installs the skills into skillDir with the
// atomic file writer. It writes no shared reference.
func InjectDirectoryWithCapability(skillDir string, skillIDs []model.SkillID, capability string) (InjectionResult, error) {
	return InjectDirectoryWithCapabilityWithWriter(skillDir, skillIDs, capability, filemerge.WriteFileAtomic)
}

// InjectDirectoryWithCapabilityWithWriter installs the skills into skillDir
// through writeFile. It writes no shared reference.
func InjectDirectoryWithCapabilityWithWriter(skillDir string, skillIDs []model.SkillID, capability string, writeFile func(string, []byte, fs.FileMode) (filemerge.WriteResult, error)) (InjectionResult, error) {
	files, skipped, err := resolveSkillFiles(skillDir, skillIDs)
	if err != nil {
		return InjectionResult{}, err
	}
	result := InjectionResult{Skipped: skipped}
	for _, file := range files {
		content, err := readEmbedded(file.asset)
		if err != nil {
			return InjectionResult{}, err
		}
		if capability != "" {
			content = filemerge.ExtractHTMLCommentSection(content, "model-"+capability)
		}
		if err := result.write(writeFile, file.destination, content); err != nil {
			return InjectionResult{}, err
		}
	}
	return result, nil
}

// DirectoryPaths returns the paths an injection of skillIDs into skillDir
// would write, without the shared references. The capability does not change
// which files exist.
func DirectoryPaths(skillDir string, skillIDs []model.SkillID, capability string) ([]string, error) {
	files, _, err := resolveSkillFiles(skillDir, skillIDs)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, file.destination)
	}
	return paths, nil
}

// SkillPathForAgent returns where the adapter keeps the SKILL.md of id, or
// "" when the adapter has no skills directory.
func SkillPathForAgent(homeDir string, adapter agents.Adapter, id model.SkillID) string {
	skillDir := adapter.SkillsDir(homeDir)
	if skillDir == "" {
		return ""
	}
	return filepath.Join(skillDir, string(id), skillFileName)
}

// adapterSkillsDir returns the adapter's skills directory, or "" when the
// adapter does not support skills.
func adapterSkillsDir(homeDir string, adapter agents.Adapter) string {
	if !adapter.SupportsSkills() {
		return ""
	}
	return adapter.SkillsDir(homeDir)
}

// write hands one file to the writer and records it.
func (r *InjectionResult) write(writeFile fileWriter, destination, content string) error {
	written, err := writeFile(destination, []byte(content), installedFileMode)
	if err != nil {
		return fmt.Errorf("write %q: %w", destination, err)
	}
	r.Files = append(r.Files, destination)
	r.Changed = r.Changed || written.Changed
	return nil
}

// readEmbedded returns an embedded file's content, which must not be empty.
func readEmbedded(asset string) (string, error) {
	content, err := assets.Read(asset)
	if err != nil {
		return "", fmt.Errorf("read %q: %w", asset, err)
	}
	if content == "" {
		return "", fmt.Errorf("embedded asset %q is empty", asset)
	}
	return content, nil
}

// resolveSkillFiles lists the embedded files of each skill, in the order of
// skillIDs, with their destinations under skillDir. Retired IDs are ignored
// and IDs without an embedded directory are returned as skipped.
func resolveSkillFiles(skillDir string, skillIDs []model.SkillID) (files []embeddedFile, skipped []model.SkillID, err error) {
	for _, id := range skillIDs {
		if IsSDDSkill(id) {
			continue
		}
		root := embeddedSkillsRoot + "/" + string(id)
		entries, err := fs.ReadDir(assets.FS, root)
		if err != nil {
			log.Printf("skills: skipping %q — embedded asset not found: %v", id, err)
			skipped = append(skipped, id)
			continue
		}
		if len(entries) == 0 {
			return nil, nil, fmt.Errorf("skill %q: embedded directory exists but is empty — build may be corrupt", id)
		}
		names, err := embeddedFileNames(root)
		if err != nil {
			return nil, nil, fmt.Errorf("skill %q: enumerate embedded directory: %w", id, err)
		}
		for _, name := range names {
			files = append(files, embeddedFile{
				asset:       root + "/" + name,
				destination: filepath.Join(skillDir, string(id), filepath.FromSlash(name)),
			})
		}
	}
	return files, skipped, nil
}

// embeddedFileNames returns every regular file below root, recursively and
// in walk order, as slash-separated names relative to root.
func embeddedFileNames(root string) ([]string, error) {
	var names []string
	err := fs.WalkDir(assets.FS, root, func(assetPath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type().IsRegular() {
			names = append(names, strings.TrimPrefix(assetPath, root+"/"))
		}
		return nil
	})
	return names, err
}
