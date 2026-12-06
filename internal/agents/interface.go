// Package agents is the seam between "which coding agent is this" and "what
// do components do". It defines the adapter interface, builds and registers
// adapters with their validated capability manifests, and discovers which
// agents are present and selected on this machine. It resolves no path
// itself: every path comes from an adapter.
package agents

import (
	"context"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/capabilitymanifest"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// Capability names an optional integration feature of an agent.
type Capability string

// Adapter is what every agent integration implements. Other packages
// implement it in their tests, so its method set is fixed.
type Adapter interface {
	Agent() model.AgentID
	Tier() model.SupportTier
	Detect(ctx context.Context, homeDir string) (installed bool, binaryPath string, configPath string, configFound bool, err error)
	InstallCommand(profile system.PlatformProfile) ([][]string, error)
	GlobalConfigDir(homeDir string) string
	SystemPromptDir(homeDir string) string
	SystemPromptFile(homeDir string) string
	SkillsDir(homeDir string) string
	SettingsPath(homeDir string) string
	SystemPromptStrategy() model.SystemPromptStrategy
	MCPStrategy() model.MCPStrategy
	MCPConfigPath(homeDir string, serverName string) string
	SupportsOutputStyles() bool
	OutputStyleDir(homeDir string) string
	SupportsSlashCommands() bool
	CommandsDir(homeDir string) string
	SupportsSubAgents() bool
	SubAgentsDir(homeDir string) string
	EmbeddedSubAgentsDir() string
	SupportsSkills() bool
	SupportsSystemPrompt() bool
	SupportsMCP() bool
}

// EffectiveCodeGraphWiringDetector is an optional interface for adapters
// that can report where CodeGraph is wired for the agent.
type EffectiveCodeGraphWiringDetector interface {
	EffectiveCodeGraphWiring(homeDir string) (path string, configured bool)
}

// CapabilityManifestProvider is implemented by adapters that carry a typed
// capability manifest. The registry accepts no adapter without one.
type CapabilityManifestProvider interface {
	CapabilityManifest() capabilitymanifest.AgentCapabilityManifest
}
