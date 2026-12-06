package upgrade

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/skills"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
)

// AppVersion is the lsh version recorded in the snapshot manifest; the app
// sets it at startup.
var AppVersion = "dev"

// snapshotCreator takes the pre-upgrade snapshot; tests replace it.
var snapshotCreator = func(snapshotDir string, paths []string) (backup.Manifest, error) {
	return backup.NewSnapshotter().Create(snapshotDir, paths)
}

// Execute is ExecuteWithOptions with only a progress writer; writers after
// the first are ignored.
func Execute(ctx context.Context, results []update.UpdateResult, profile system.PlatformProfile,
	homeDir string, dryRun bool, progress ...io.Writer) UpgradeReport {
	var options ExecuteOptions
	if len(progress) > 0 && progress[0] != nil {
		options.Progress = progress[0]
	}
	return ExecuteWithOptions(ctx, results, profile, homeDir, dryRun, options)
}

// ExecuteWithOptions upgrades every tool with an update available, one after
// another, after snapshotting the managed configuration. Dev builds and
// tools of unknown version are reported as skipped with a hint. A failed
// backup or a failed tool does not stop the run.
func ExecuteWithOptions(ctx context.Context, results []update.UpdateResult, profile system.PlatformProfile,
	homeDir string, dryRun bool, options ExecuteOptions) UpgradeReport {
	report := UpgradeReport{DryRun: dryRun}
	executable := withStatus(results, update.UpdateAvailable)
	devBuilds := withStatus(results, update.DevBuild)
	unknowns := withStatus(results, update.VersionUnknown)
	if len(executable)+len(devBuilds)+len(unknowns) == 0 {
		return report
	}

	progress := options.Progress
	if progress == nil {
		progress = io.Discard
	}
	if !dryRun && !options.SkipBackup && len(executable) > 0 {
		report.BackupID, report.BackupWarning = backUpConfig(homeDir, progress, options.BackupDiagnostics)
	}

	for _, r := range devBuilds {
		report.Results = append(report.Results, manualSkip(r, devBuildHint(r.Tool)))
	}
	for _, r := range unknowns {
		report.Results = append(report.Results, manualSkip(r, unknownVersionHint(r.Tool)))
	}
	for _, r := range executable {
		result := upgradeTool(ctx, r, profile, dryRun, progress)
		report.Results = append(report.Results, result)
		if result.Status == UpgradeSucceeded && result.ExitRequested {
			report.ExitRequested = true
			break
		}
	}
	return report
}

func withStatus(results []update.UpdateResult, status update.UpdateStatus) []update.UpdateResult {
	var matching []update.UpdateResult
	for _, r := range results {
		if r.Status == status {
			matching = append(matching, r)
		}
	}
	return matching
}

func baseResult(r update.UpdateResult, status ToolUpgradeStatus) ToolUpgradeResult {
	return ToolUpgradeResult{
		ToolName:   r.Tool.Name,
		OldVersion: r.InstalledVersion,
		NewVersion: r.LatestVersion,
		Method:     r.Tool.InstallMethod,
		Status:     status,
	}
}

func manualSkip(r update.UpdateResult, hint string) ToolUpgradeResult {
	result := baseResult(r, UpgradeSkipped)
	result.ManualHint = hint
	return result
}

func devBuildHint(tool update.ToolInfo) string {
	return "source build — upgrade manually or install a release binary from https://github.com/Gentleman-Programming/" +
		tool.Repo + "/releases"
}

func unknownVersionHint(tool update.ToolInfo) string {
	detect := tool.Name
	if len(tool.DetectCmd) > 0 {
		detect = strings.Join(tool.DetectCmd, " ")
	}
	return "installed binary was found but its version could not be determined — check `" + detect +
		"` and reinstall if it is a stale source/dev build"
}

// upgradeTool runs one tool's strategy behind a spinner. A dry run consults
// nothing and reports the tool as skipped.
func upgradeTool(ctx context.Context, r update.UpdateResult, profile system.PlatformProfile, dryRun bool, progress io.Writer) ToolUpgradeResult {
	spinner := NewSpinner(progress, fmt.Sprintf("Upgrading %s via %s (%s → %s)",
		r.Tool.Name, r.Tool.InstallMethod, r.InstalledVersion, r.LatestVersion))
	if dryRun {
		spinner.FinishSkipped()
		return baseResult(r, UpgradeSkipped)
	}

	exitRequested, err := runStrategy(ctx, r, profile)
	if hint, manual := AsManualFallback(err); manual {
		spinner.FinishSkipped()
		return manualSkip(r, hint)
	}
	if err != nil {
		spinner.Finish(false)
		result := baseResult(r, UpgradeFailed)
		result.Err = err
		return result
	}
	spinner.Finish(true)
	result := baseResult(r, UpgradeSucceeded)
	result.ExitRequested = exitRequested
	return result
}

// backUpConfig snapshots the managed configuration files and prunes old
// backups. It returns the snapshot ID and a warning; either may be empty.
// Pruning runs whether or not the snapshot succeeded.
func backUpConfig(homeDir string, progress, diagnostics io.Writer) (id, warning string) {
	backupRoot := filepath.Join(homeDir, ".lsh", "backups")
	spinner := NewSpinner(progress, "Creating pre-upgrade backup")
	id, warning = takeSnapshot(backupRoot, configPathsForBackup(homeDir, diagnostics), spinner, diagnostics)
	if _, err := backup.Prune(backupRoot, backup.DefaultRetentionCount); err != nil {
		log.Printf("backup: prune: %v", err)
	}
	return id, warning
}

// takeSnapshot creates the snapshot, stamps its manifest as an upgrade
// backup and finishes the spinner. A snapshot whose manifest could not be
// stamped still reports its ID, next to a warning.
func takeSnapshot(backupRoot string, paths []string, spinner *CLISpinner, diagnostics io.Writer) (id, warning string) {
	snapshotDir := filepath.Join(backupRoot, "upgrade-"+time.Now().UTC().Format("20060102T150405Z"))
	manifest, err := snapshotCreator(snapshotDir, paths)
	if err != nil {
		spinner.Finish(false)
		return "", fmt.Sprintf("pre-upgrade backup failed — upgrade will run without a backup: %v", err)
	}

	manifest.Source = backup.BackupSourceUpgrade
	manifest.Description = "pre-upgrade snapshot"
	manifest.CreatedByVersion = AppVersion
	if err := backup.WriteManifest(filepath.Join(snapshotDir, backup.ManifestFilename), manifest); err != nil {
		diagf(diagnostics, "backup: failed to write upgrade metadata to manifest: %v", err)
		spinner.FinishSkipped()
		return manifest.ID, fmt.Sprintf("backup created but metadata update failed: %v", err)
	}
	spinner.Finish(true)
	return manifest.ID, ""
}

// diagf writes one diagnostics line; a nil writer drops it.
func diagf(w io.Writer, format string, args ...any) {
	if w == nil {
		return
	}
	fmt.Fprintf(w, format+"\n", args...)
}

func firstWriter(writers []io.Writer) io.Writer {
	for _, w := range writers {
		if w != nil {
			return w
		}
	}
	return nil
}

// configPathsForBackup returns the files lsh may write for the agents in
// scope, existing or not: the install state plus each agent's managed
// files. The result is cleaned, deduplicated and unordered.
func configPathsForBackup(homeDir string, diagnostics ...io.Writer) []string {
	diag := firstWriter(diagnostics)
	paths := []string{state.Path(homeDir)}

	registry, err := agents.NewDefaultRegistry()
	if err != nil {
		diagf(diag, "backup: default agent registry unavailable: %v", err)
		return cleanPathSet(paths)
	}
	for _, id := range agentsInBackupScope(homeDir, registry, diag) {
		if adapter, ok := registry.Get(id); ok {
			paths = append(paths, managedAgentBackupPaths(homeDir, adapter, diag)...)
		}
	}
	return cleanPathSet(paths)
}

// agentsInBackupScope returns the agents whose files are backed up: the
// stored selection when there is one, the agents found on disk when the
// state stores none, and nothing when the state cannot be read.
func agentsInBackupScope(homeDir string, registry *agents.Registry, diag io.Writer) []model.AgentID {
	scope := agents.ReadSelectionScope(homeDir)
	switch scope.Mode {
	case agents.SelectionScopeConfigured:
		diagf(diag, "backup: using configured state.json agent scope (%d agents)", len(scope.AgentIDs))
		return scope.AgentIDs
	case agents.SelectionScopeUnavailable:
		diagf(diag, "backup: state.json unreadable; skipping agent-specific backup paths")
		return nil
	default:
		var ids []model.AgentID
		for _, installed := range agents.DiscoverInstalled(registry, homeDir) {
			ids = append(ids, installed.ID)
		}
		diagf(diag, "backup: state.json does not define agent scope, falling back to filesystem detection (%d agents)", len(ids))
		return ids
	}
}

// cleanPathSet cleans paths and drops blanks and duplicates.
func cleanPathSet(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	unique := make([]string, 0, len(paths))
	for _, p := range paths {
		if strings.TrimSpace(p) == "" {
			continue
		}
		p = filepath.Clean(p)
		if !seen[p] {
			seen[p] = true
			unique = append(unique, p)
		}
	}
	return unique
}

// managedAgentBackupPaths lists the files lsh manages for one agent: the
// prompt file, the settings, the embedded sub-agents, the embedded skills
// and, for Claude Code, the user registry and the rule modules.
func managedAgentBackupPaths(homeDir string, adapter agents.Adapter, diagnostics io.Writer) []string {
	var paths []string
	if adapter.SupportsSystemPrompt() {
		paths = append(paths, adapter.SystemPromptFile(homeDir))
	}
	paths = append(paths, adapter.SettingsPath(homeDir))
	if adapter.SupportsSubAgents() {
		paths = append(paths, embeddedFilesUnder(adapter.EmbeddedSubAgentsDir(), adapter.SubAgentsDir(homeDir), diagnostics)...)
	}
	paths = append(paths, managedSkillBackupPaths(homeDir, adapter, diagnostics)...)
	if adapter.Agent() == model.AgentClaudeCode {
		paths = append(paths, claudeOnlyBackupPaths(homeDir, diagnostics)...)
	}
	return dropBlank(paths)
}

func claudeOnlyBackupPaths(homeDir string, diagnostics io.Writer) []string {
	paths := []string{claude.UserConfigPath(homeDir)}
	modules, err := agentguidance.RoutingPathsWithOptions(homeDir, model.AgentClaudeCode,
		agentguidance.RoutingOptions{ClaudeGlobalModules: true})
	if err != nil {
		diagf(diagnostics, "backup: skipping Claude module paths: %v", err)
		return paths
	}
	return append(paths, modules...)
}

// managedSkillBackupPaths lists where every embedded skill file and shared
// skill file is installed for the agent; nil when it has no skills
// directory.
func managedSkillBackupPaths(homeDir string, adapter agents.Adapter, diagnostics io.Writer) []string {
	if !adapter.SupportsSkills() {
		return nil
	}
	skillsDir := adapter.SkillsDir(homeDir)
	if skillsDir == "" {
		return nil
	}

	var paths []string
	for _, id := range skills.AllSkillIDs() {
		embedded := path.Join("skills", string(id))
		paths = append(paths, embeddedFilesUnder(embedded, filepath.Join(skillsDir, string(id)), diagnostics)...)
	}
	shared, err := assets.SharedSkillFileNames()
	if err != nil {
		diagf(diagnostics, "backup: skipping embedded path %s: %v", assets.SharedSkillDir, err)
		return paths
	}
	for _, name := range shared {
		paths = append(paths, filepath.Join(skillsDir, "_shared", filepath.FromSlash(name)))
	}
	return paths
}

// embeddedFilesUnder maps every file embedded below embeddedDir to the same
// relative path below targetDir. An embedded directory that cannot be
// walked contributes nothing.
func embeddedFilesUnder(embeddedDir, targetDir string, diagnostics io.Writer) []string {
	var paths []string
	err := fs.WalkDir(assets.FS, embeddedDir, func(assetPath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		rel := strings.TrimPrefix(assetPath, embeddedDir+"/")
		paths = append(paths, filepath.Join(targetDir, filepath.FromSlash(rel)))
		return nil
	})
	if err != nil {
		diagf(diagnostics, "backup: skipping embedded path %s: %v", embeddedDir, err)
		return nil
	}
	return paths
}

func dropBlank(paths []string) []string {
	kept := paths[:0]
	for _, p := range paths {
		if strings.TrimSpace(p) != "" {
			kept = append(kept, p)
		}
	}
	return kept
}

// enumerateFilesInDir lists the files below dir in lexical order: regular
// files and symlinks to files. Symlinks to directories and broken symlinks
// are skipped. Directories whose lower-cased name is set in excludeDirNames
// are skipped with their subtree, except dir itself. Unreadable entries are
// reported to the first non-nil diagnostics writer and skipped, so the error
// is always nil.
func enumerateFilesInDir(dir string, excludeDirNames map[string]bool, diagnostics ...io.Writer) ([]string, error) {
	diag := firstWriter(diagnostics)
	root := filepath.Clean(dir)
	var files []string
	_ = filepath.WalkDir(root, func(entryPath string, entry fs.DirEntry, walkErr error) error {
		switch {
		case walkErr != nil:
			diagf(diag, "backup: skipping unreadable path %s: %v", entryPath, walkErr)
		case entry.IsDir():
			if entryPath != root && excludeDirNames[strings.ToLower(entry.Name())] {
				diagf(diag, "backup: excluding directory %s (matched exclude list)", entryPath)
				return filepath.SkipDir
			}
		case entry.Type().IsRegular():
			files = append(files, entryPath)
		case entry.Type()&fs.ModeSymlink != 0:
			if target, err := os.Stat(entryPath); err == nil && !target.IsDir() {
				files = append(files, entryPath)
			}
		}
		return nil
	})
	return files, nil
}
