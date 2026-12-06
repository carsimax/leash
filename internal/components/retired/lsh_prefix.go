package retired

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// LegacyStateDirName is the state folder of installations made under the
// gentle-ai names.
const LegacyStateDirName = ".gentle-ai"

const (
	legacyLedgerName  = ".gentle-ai-native-agent-ownership.json"
	currentLedgerName = ".lsh-native-agent-ownership.json"
	retiredAgentStem  = "jd-"
)

// renamedAssets are the paths under ~/.claude that were renamed or dropped
// together with the prefix.
var renamedAssets = []string{
	"agents/jd-fix-agent.md",
	"agents/jd-judge-a.md",
	"agents/jd-judge-b.md",
	"skills/judgment-day",
	"skills/rdd-defect-workflow",
	"skills/_shared/odd-orchestrator-sections.md",
}

// legacyMigration carries the directories of one migration and the paths it
// has changed so far.
type legacyMigration struct {
	claudeDir string
	legacyDir string
	stateDir  string
	changed   []string
}

// MigrateLegacyPrefix moves an installation made under the gentle-ai names
// to the lsh names. It returns the paths it changed; on an error those are
// the paths changed before it. The state folder moves last, so a failed run
// is retried on the next start.
func MigrateLegacyPrefix(homeDir string) ([]string, error) {
	if os.Getenv(state.HomeEnv) != "" {
		return nil, nil
	}
	m := &legacyMigration{
		claudeDir: filepath.Join(homeDir, ".claude"),
		legacyDir: filepath.Join(homeDir, LegacyStateDirName),
		stateDir:  state.Dir(homeDir),
	}
	if info, err := os.Lstat(m.legacyDir); err != nil || !info.IsDir() {
		return nil, nil
	}
	if _, err := os.Lstat(m.stateDir); err == nil {
		return nil, nil
	}

	steps := []func() error{m.rewriteConfigFiles, m.renameLedger, m.rewriteManifests, m.removeRenamedAssets, m.moveStateDir}
	for _, step := range steps {
		if err := step(); err != nil {
			return m.changed, err
		}
	}
	return m.changed, nil
}

func (m *legacyMigration) rewriteConfigFiles() error {
	files := []struct {
		name     string
		replacer *strings.Replacer
	}{
		{"CLAUDE.md", strings.NewReplacer("<!-- gentle-ai:", "<!-- lsh:", "<!-- /gentle-ai:", "<!-- /lsh:")},
		{"settings.json", strings.NewReplacer(
			`"gentle-ai review stop-hook `, `"lsh review stop-hook `,
			`"gentle-ai skill-registry refresh `, `"lsh skill-registry refresh `,
		)},
	}
	for _, file := range files {
		path := filepath.Join(m.claudeDir, file.name)
		original, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read %q: %w", path, err)
		}
		updated := file.replacer.Replace(string(original))
		if updated == string(original) {
			continue
		}
		if _, err := filemerge.WriteFileAtomic(path, []byte(updated), 0o644); err != nil {
			return fmt.Errorf("rewrite %q: %w", path, err)
		}
		m.changed = append(m.changed, path)
	}
	return nil
}

// renameLedger rewrites the agent ownership ledger under its new name,
// without the entries of the retired agents.
func (m *legacyMigration) renameLedger() error {
	legacyPath := filepath.Join(m.claudeDir, "agents", legacyLedgerName)
	currentPath := filepath.Join(m.claudeDir, "agents", currentLedgerName)
	raw, err := os.ReadFile(legacyPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read agent ownership ledger: %w", err)
	}
	var ledger struct {
		Version int               `json:"version"`
		Files   map[string]string `json:"files"`
	}
	if err := json.Unmarshal(raw, &ledger); err != nil {
		return fmt.Errorf("parse agent ownership ledger %q: %w", legacyPath, err)
	}
	for name := range ledger.Files {
		if strings.HasPrefix(name, retiredAgentStem) {
			delete(ledger.Files, name)
		}
	}
	encoded, err := json.MarshalIndent(ledger, "", "  ")
	if err != nil {
		return fmt.Errorf("write agent ownership ledger: %w", err)
	}
	if _, err := filemerge.WriteFileAtomic(currentPath, append(encoded, '\n'), 0o644); err != nil {
		return fmt.Errorf("write agent ownership ledger: %w", err)
	}
	if err := os.Remove(legacyPath); err != nil {
		return fmt.Errorf("remove legacy agent ownership ledger: %w", err)
	}
	m.changed = append(m.changed, currentPath)
	return nil
}

// rewriteManifests points the paths recorded in the backup manifests at the
// new state folder. Each manifest is reported where it will be after the
// move.
func (m *legacyMigration) rewriteManifests() error {
	manifests, _ := filepath.Glob(filepath.Join(m.legacyDir, "backups", "*", "manifest.json"))
	sort.Strings(manifests)
	legacyPrefix := `"` + m.legacyDir + string(filepath.Separator)
	currentPrefix := `"` + m.stateDir + string(filepath.Separator)
	for _, path := range manifests {
		original, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read backup manifest %q: %w", path, err)
		}
		updated := strings.ReplaceAll(string(original), legacyPrefix, currentPrefix)
		if updated == string(original) {
			continue
		}
		if _, err := filemerge.WriteFileAtomic(path, []byte(updated), 0o644); err != nil {
			return fmt.Errorf("rewrite backup manifest %q: %w", path, err)
		}
		m.changed = append(m.changed, m.stateDir+strings.TrimPrefix(path, m.legacyDir))
	}
	return nil
}

func (m *legacyMigration) removeRenamedAssets() error {
	for _, asset := range renamedAssets {
		path := filepath.Join(m.claudeDir, filepath.FromSlash(asset))
		if _, err := os.Lstat(path); err != nil {
			continue
		}
		if err := os.RemoveAll(path); err != nil {
			return fmt.Errorf("remove renamed asset %q: %w", path, err)
		}
		m.changed = append(m.changed, path)
	}
	return nil
}

func (m *legacyMigration) moveStateDir() error {
	if err := os.Rename(m.legacyDir, m.stateDir); err != nil {
		return fmt.Errorf("move %q to %q: %w", m.legacyDir, m.stateDir, err)
	}
	m.changed = append(m.changed, m.stateDir)
	return nil
}
