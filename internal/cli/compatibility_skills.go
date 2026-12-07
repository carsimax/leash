package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/skills"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// defaultCompatibilityStepID is the step ID when the caller sets none.
const defaultCompatibilityStepID = "compatibility-skills-refresh"

// lstatCompatibilityDestination inspects a path of the compatibility tree
// without following a final symlink. Every inspection goes through it.
var lstatCompatibilityDestination = os.Lstat

// compatibilitySkillsRefreshStep refreshes the shared skills directory
// <home>/.agents/skills when the user already has it.
type compatibilitySkillsRefreshStep struct {
	id           string
	homeDir      string
	components   []model.ComponentID
	selection    model.Selection
	changedFiles *[]string
	transaction  compatibilityRefreshTransaction
	anchored     bool
}

func (s compatibilitySkillsRefreshStep) ID() string {
	if s.id == "" {
		return defaultCompatibilityStepID
	}
	return s.id
}

func (s compatibilitySkillsRefreshStep) Run() error {
	if s.anchored {
		if s.transaction == nil {
			return nil
		}
		return s.transaction.Run()
	}
	skillDir, exists, err := compatibilitySkillsDir(s.homeDir)
	if err != nil || !exists {
		return err
	}
	writer, err := newCompatibilityDirectoryWriter(s.homeDir, skillDir)
	if err != nil {
		return err
	}
	defer writer.Close()
	if _, err := compatibilitySkillFiles(skillDir, s.components, s.selection); err != nil {
		return err
	}
	skillIDs := selectedSkillIDs(s.selection)
	if !needsCompatibilitySkillsRefresh(s.components) || len(skillIDs) == 0 {
		return nil
	}
	result, err := skills.InjectDirectoryWithWriter(skillDir, skillIDs, writer.Write)
	if err != nil {
		return fmt.Errorf("refresh compatibility skills: %w", err)
	}
	if result.Changed && s.changedFiles != nil {
		*s.changedFiles = append(*s.changedFiles, result.Files...)
	}
	return nil
}

// Rollback undoes nothing on its own when unanchored: the caller restores
// the planned paths from its backup.
func (s compatibilitySkillsRefreshStep) Rollback() error {
	if !s.anchored || s.transaction == nil {
		return nil
	}
	return s.transaction.Rollback()
}

// needsCompatibilitySkillsRefresh reports whether the components include
// the skills component.
func needsCompatibilitySkillsRefresh(components []model.ComponentID) bool {
	for _, component := range components {
		if component == model.ComponentSkills {
			return true
		}
	}
	return false
}

// compatibilitySkillsDir returns <home>/.agents/skills and whether it exists
// as a physical directory below a physical .agents directory.
func compatibilitySkillsDir(homeDir string) (string, bool, error) {
	parent := filepath.Join(homeDir, ".agents")
	dir := filepath.Join(parent, "skills")
	isDir, err := isPhysicalCompatibilityDirectory(parent)
	if err != nil {
		return dir, false, fmt.Errorf("stat compatibility skills parent directory %q: %w", parent, err)
	}
	if !isDir {
		return dir, false, nil
	}
	isDir, err = isPhysicalCompatibilityDirectory(dir)
	if err != nil {
		return dir, false, fmt.Errorf("stat compatibility skills directory %q: %w", dir, err)
	}
	return dir, isDir, nil
}

// isPhysicalCompatibilityDirectory reports whether path is a directory and
// not a symlink. A missing path is not an error.
func isPhysicalCompatibilityDirectory(path string) (bool, error) {
	info, err := lstatCompatibilityDestination(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return info.IsDir(), nil
}

// compatibilitySkillsRefreshable reports whether a refresh for selection
// would do anything.
func compatibilitySkillsRefreshable(homeDir string, selection model.Selection) (bool, error) {
	_, exists, err := compatibilitySkillsDir(homeDir)
	if err != nil || !exists {
		return false, err
	}
	return needsCompatibilitySkillsRefresh(selection.Components) && len(selectedSkillIDs(selection)) > 0, nil
}

// compatibilitySkillPaths lists, without touching the disk, every file a
// refresh may write or remove, sorted and without duplicates.
func compatibilitySkillPaths(skillDir string, components []model.ComponentID, selection model.Selection) ([]string, error) {
	if !needsCompatibilitySkillsRefresh(components) {
		return nil, nil
	}
	skillFiles, err := skills.DirectoryPaths(skillDir, selectedSkillIDs(selection), "")
	if err != nil {
		return nil, fmt.Errorf("enumerate compatibility skills: %w", err)
	}
	shared, err := skills.SharedReferencePaths(skillDir)
	if err != nil {
		return nil, fmt.Errorf("enumerate compatibility shared references: %w", err)
	}
	all := append(append(append([]string{}, skillFiles...), shared...), skills.RetiredSharedReferencePaths(skillDir)...)
	sort.Strings(all)
	paths := all[:0]
	for i, path := range all {
		if i == 0 || path != all[i-1] {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

// compatibilitySkillFiles returns the planned paths after checking that
// every one of them can be written safely.
func compatibilitySkillFiles(skillDir string, components []model.ComponentID, selection model.Selection) ([]string, error) {
	paths, err := compatibilitySkillPaths(skillDir, components, selection)
	if err != nil {
		return nil, err
	}
	for _, path := range paths {
		if err := validateCompatibilityDestination(skillDir, path); err != nil {
			return nil, err
		}
	}
	return paths, nil
}

// validateCompatibilityDestination refuses a destination outside skillDir,
// below a symlinked or non-directory component, or that is not a regular
// file.
func validateCompatibilityDestination(skillDir, path string) error {
	parts, inside := compatibilityRelativeParts(skillDir, path)
	if !inside {
		return fmt.Errorf("compatibility destination %q escapes %q; remove the escaping destination, then rerun lsh install or lsh sync", path, skillDir)
	}
	if err := validateCompatibilityAncestors(skillDir, parts[:len(parts)-1]); err != nil {
		return err
	}
	info, err := lstatCompatibilityDestination(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("stat compatibility destination %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("compatibility destination %q must be a regular file; replace it with a regular file or remove it, then rerun lsh install or lsh sync", path)
	}
	return nil
}

// validateCompatibilityAncestors checks the directories below skillDir from
// the top down, stopping at the first one that does not exist.
func validateCompatibilityAncestors(skillDir string, dirs []string) error {
	current := skillDir
	for _, name := range dirs {
		current = filepath.Join(current, name)
		info, err := lstatCompatibilityDestination(current)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("stat compatibility destination ancestor %q: %w", current, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("compatibility destination ancestor %q must be a physical directory; replace it with a physical directory, then rerun lsh install or lsh sync", current)
		}
	}
	return nil
}

// compatibilityRelativeParts splits path into its components below root,
// and reports whether path lies strictly inside root (lexically).
func compatibilityRelativeParts(root, path string) ([]string, bool) {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, false
	}
	return strings.Split(rel, string(filepath.Separator)), true
}
