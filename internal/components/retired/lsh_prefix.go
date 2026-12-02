package retired

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// LegacyStateDirName is the state folder used before the lsh rename.
const LegacyStateDirName = ".gentle-ai"

// legacyRewrites maps a Claude config file to the exact legacy strings that
// must become their lsh spelling so sync recognizes its own blocks and hooks.
var legacyRewrites = map[string][][2]string{
	"CLAUDE.md": {
		{"<!-- gentle-ai:", "<!-- lsh:"},
		{"<!-- /gentle-ai:", "<!-- /lsh:"},
	},
	"settings.json": {
		{`"gentle-ai review stop-hook `, `"lsh review stop-hook `},
		{`"gentle-ai skill-registry refresh `, `"lsh skill-registry refresh `},
	},
}

// legacyClaudeAssets lists the assets installed under a name that the lsh
// rename replaced; sync installs their successors.
var legacyClaudeAssets = []string{
	filepath.Join("agents", "jd-fix-agent.md"),
	filepath.Join("agents", "jd-judge-a.md"),
	filepath.Join("agents", "jd-judge-b.md"),
	filepath.Join("skills", "judgment-day"),
	filepath.Join("skills", "rdd-defect-workflow"),
	filepath.Join("skills", "_shared", "odd-orchestrator-sections.md"),
}

// MigrateLegacyPrefix moves an installation made under the gentle-ai names to
// the lsh names. It runs only while ~/.gentle-ai exists and the lsh state
// folder does not; renaming the state folder is the last step, so a failed
// run is retried on the next start. It returns the paths it changed.
func MigrateLegacyPrefix(homeDir string) ([]string, error) {
	if os.Getenv(state.HomeEnv) != "" {
		return nil, nil // an explicit state folder is never a legacy install
	}
	legacy := filepath.Join(homeDir, LegacyStateDirName)
	current := state.Dir(homeDir)
	if info, err := os.Lstat(legacy); err != nil || !info.IsDir() {
		return nil, nil
	}
	if _, err := os.Lstat(current); err == nil {
		return nil, nil
	}
	claudeDir := filepath.Join(homeDir, ".claude")
	var changed []string
	for name, pairs := range legacyRewrites {
		path := filepath.Join(claudeDir, name)
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return changed, fmt.Errorf("read %q: %w", path, err)
		}
		text := string(data)
		for _, pair := range pairs {
			text = strings.ReplaceAll(text, pair[0], pair[1])
		}
		if text == string(data) {
			continue
		}
		if _, err := filemerge.WriteFileAtomic(path, []byte(text), 0o644); err != nil {
			return changed, fmt.Errorf("rewrite %q: %w", path, err)
		}
		changed = append(changed, path)
	}
	ledger, err := migrateAgentLedger(claudeDir)
	if err != nil {
		return changed, err
	}
	if ledger != "" {
		changed = append(changed, ledger)
	}
	backups, err := migrateBackupManifests(legacy, current)
	if err != nil {
		return changed, err
	}
	changed = append(changed, backups...)
	for _, rel := range legacyClaudeAssets {
		path := filepath.Join(claudeDir, rel)
		if _, err := os.Lstat(path); err != nil {
			continue
		}
		if err := os.RemoveAll(path); err != nil {
			return changed, fmt.Errorf("remove renamed asset %q: %w", path, err)
		}
		changed = append(changed, path)
	}
	if err := os.Rename(legacy, current); err != nil {
		return changed, fmt.Errorf("move %q to %q: %w", legacy, current, err)
	}
	return append(changed, current), nil
}

// migrateAgentLedger renames the native-agent ownership ledger and drops the
// entries of the removed jd-* agents, which the installer rejects as unknown.
func migrateAgentLedger(claudeDir string) (string, error) {
	oldLedger := filepath.Join(claudeDir, "agents", ".gentle-ai-native-agent-ownership.json")
	newLedger := filepath.Join(claudeDir, "agents", ".lsh-native-agent-ownership.json")
	data, err := os.ReadFile(oldLedger)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read agent ownership ledger: %w", err)
	}
	var ledger struct {
		Version int               `json:"version"`
		Files   map[string]string `json:"files"`
	}
	if err := json.Unmarshal(data, &ledger); err != nil {
		return "", fmt.Errorf("parse agent ownership ledger %q: %w", oldLedger, err)
	}
	for name := range ledger.Files {
		if strings.HasPrefix(name, "jd-") {
			delete(ledger.Files, name)
		}
	}
	out, err := json.MarshalIndent(ledger, "", "  ")
	if err != nil {
		return "", err
	}
	if _, err := filemerge.WriteFileAtomic(newLedger, append(out, '\n'), 0o644); err != nil {
		return "", fmt.Errorf("write agent ownership ledger: %w", err)
	}
	if err := os.Remove(oldLedger); err != nil {
		return "", fmt.Errorf("remove legacy agent ownership ledger: %w", err)
	}
	return newLedger, nil
}

// migrateBackupManifests points each backup manifest's absolute paths at the
// moved state folder, so restore and prune keep working after the move.
func migrateBackupManifests(legacy, current string) ([]string, error) {
	manifests, err := filepath.Glob(filepath.Join(legacy, "backups", "*", "manifest.json"))
	if err != nil {
		return nil, err
	}
	var changed []string
	for _, path := range manifests {
		data, err := os.ReadFile(path)
		if err != nil {
			return changed, fmt.Errorf("read backup manifest %q: %w", path, err)
		}
		text := strings.ReplaceAll(string(data), `"`+legacy+string(filepath.Separator), `"`+current+string(filepath.Separator))
		if text == string(data) {
			continue
		}
		if _, err := filemerge.WriteFileAtomic(path, []byte(text), 0o644); err != nil {
			return changed, fmt.Errorf("rewrite backup manifest %q: %w", path, err)
		}
		changed = append(changed, strings.Replace(path, legacy, current, 1))
	}
	return changed, nil
}
