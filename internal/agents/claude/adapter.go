package claude

import (
	"context"
	"os"
	"os/exec"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/capabilitymanifest"
	"github.com/gentleman-programming/gentle-ai/v5/internal/installcmd"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// LookPathOverride is the binary lookup NewAdapter hands to the adapters it
// builds. Tests assign it to simulate the binary being present; an adapter
// keeps the function that was set when it was built.
var LookPathOverride = exec.LookPath

// Name of the agent binary and of the embedded directory of sub-agent assets.
const (
	binaryName           = "claude"
	embeddedSubAgentsDir = "claude/agents"
)

// statResult is the outcome of inspecting the config root.
type statResult struct {
	isDir bool
	err   error
}

// Adapter answers the agent questions for Claude Code. The zero value is
// usable: an unset field falls back to its default.
type Adapter struct {
	lookPath func(string) (string, error)
	statPath func(string) statResult
	resolver installcmd.Resolver
}

// NewAdapter returns an adapter that finds binaries with the current value of
// LookPathOverride and inspects the real file system.
func NewAdapter() *Adapter {
	return &Adapter{
		lookPath: LookPathOverride,
		statPath: statFollowingLinks,
		resolver: installcmd.NewResolver(),
	}
}

// statFollowingLinks inspects path, following symbolic links.
func statFollowingLinks(path string) statResult {
	info, err := os.Stat(path)
	if err != nil {
		return statResult{err: err}
	}
	return statResult{isDir: info.IsDir()}
}

// Agent returns the Claude Code identifier.
func (a *Adapter) Agent() model.AgentID {
	return model.AgentClaudeCode
}

// Tier returns the support tier.
func (a *Adapter) Tier() model.SupportTier {
	return model.TierFull
}

// Detect reports whether the agent binary is on PATH and whether the config
// root exists as a directory. A missing binary or a missing config root is
// not an error; any other inspection failure discards every result. The
// context is not used.
func (a *Adapter) Detect(_ context.Context, homeDir string) (bool, string, string, bool, error) {
	lookPath, statPath := a.lookPath, a.statPath
	if lookPath == nil {
		lookPath = LookPathOverride
	}
	if statPath == nil {
		statPath = statFollowingLinks
	}

	configPath := ConfigPath(homeDir)
	binaryPath, lookErr := lookPath(binaryName)
	installed := lookErr == nil

	stat := statPath(configPath)
	if stat.err != nil {
		if os.IsNotExist(stat.err) {
			return installed, binaryPath, configPath, false, nil
		}
		return false, "", "", false, stat.err
	}
	return installed, binaryPath, configPath, stat.isDir, nil
}

// CapabilityManifest returns the canonical manifest for Claude Code.
func (a *Adapter) CapabilityManifest() capabilitymanifest.AgentCapabilityManifest {
	return capabilitymanifest.MustForAgent(model.AgentClaudeCode)
}

// InstallCommand returns the command to show the user for installing the
// agent. It is not executed here.
func (a *Adapter) InstallCommand(profile system.PlatformProfile) ([][]string, error) {
	resolver := a.resolver
	if resolver == nil {
		resolver = installcmd.NewResolver()
	}
	return resolver.ResolveAgentInstall(profile, a.Agent())
}

// GlobalConfigDir returns the config root.
func (a *Adapter) GlobalConfigDir(homeDir string) string {
	return ConfigPath(homeDir)
}

// SystemPromptDir returns the directory of the system prompt file.
func (a *Adapter) SystemPromptDir(homeDir string) string {
	return ConfigPath(homeDir)
}

// SystemPromptFile returns the path of CLAUDE.md.
func (a *Adapter) SystemPromptFile(homeDir string) string {
	return promptFilePath(homeDir)
}

// SkillsDir returns the skills directory.
func (a *Adapter) SkillsDir(homeDir string) string {
	return inConfigRoot(homeDir, skillsDirName)
}

// SettingsPath returns the path of settings.json.
func (a *Adapter) SettingsPath(homeDir string) string {
	return inConfigRoot(homeDir, settingsFileName)
}

// RulesDir returns the directory of rule files.
func (a *Adapter) RulesDir(homeDir string) string {
	return RulesDir(homeDir)
}

// SystemPromptStrategy returns how managed text enters the system prompt.
func (a *Adapter) SystemPromptStrategy() model.SystemPromptStrategy {
	return model.StrategyMarkdownSections
}

// MCPStrategy returns how MCP servers are configured.
func (a *Adapter) MCPStrategy() model.MCPStrategy {
	return model.StrategySeparateMCPFiles
}

// MCPConfigPath returns the path of the file for one MCP server.
func (a *Adapter) MCPConfigPath(homeDir string, serverName string) string {
	return inConfigRoot(homeDir, mcpDirName, serverName+mcpFileSuffix)
}

// The Supports methods below answer from the manifest, so they cannot
// disagree with it.

// SupportsOutputStyles reports the manifest's output style claim.
func (a *Adapter) SupportsOutputStyles() bool {
	return a.CapabilityManifest().Features.OutputStyles
}

// OutputStyleDir returns the output styles directory.
func (a *Adapter) OutputStyleDir(homeDir string) string {
	return inConfigRoot(homeDir, outputStylesName)
}

// SupportsSlashCommands reports the manifest's slash command claim.
func (a *Adapter) SupportsSlashCommands() bool {
	return a.CapabilityManifest().Features.SlashCommands
}

// CommandsDir returns the slash commands directory.
func (a *Adapter) CommandsDir(homeDir string) string {
	return inConfigRoot(homeDir, commandsDirName)
}

// SupportsSubAgents reports the manifest's file sub-agent claim.
func (a *Adapter) SupportsSubAgents() bool {
	return a.CapabilityManifest().Features.FileSubAgents
}

// SubAgentsDir returns the sub-agents directory.
func (a *Adapter) SubAgentsDir(homeDir string) string {
	return inConfigRoot(homeDir, subAgentsDirName)
}

// EmbeddedSubAgentsDir returns the slash-separated directory of sub-agent
// files inside the embedded assets. It is not a disk path.
func (a *Adapter) EmbeddedSubAgentsDir() string {
	return embeddedSubAgentsDir
}

// SupportsSkills reports the manifest's skills claim.
func (a *Adapter) SupportsSkills() bool {
	return a.CapabilityManifest().Features.Skills
}

// SupportsSystemPrompt reports the manifest's system prompt claim.
func (a *Adapter) SupportsSystemPrompt() bool {
	return a.CapabilityManifest().Features.SystemPrompt
}

// SupportsMCP reports the manifest's MCP claim.
func (a *Adapter) SupportsMCP() bool {
	return a.CapabilityManifest().Features.MCP
}

// ClaudeModelID returns the model identifier for alias, which is the alias
// text itself.
func (a *Adapter) ClaudeModelID(alias model.ClaudeModelAlias) string {
	return string(alias)
}
