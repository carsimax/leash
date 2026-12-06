// Package installcmd answers which commands install a tool. In this build the
// only command is the npm one for Claude Code, which is shown to the user and
// never executed here; every other question resolves to a descriptive error.
package installcmd

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// CommandSequence is an ordered list of commands, each one an argv.
type CommandSequence = [][]string

// Resolver maps an agent, component or dependency to its install commands.
type Resolver interface {
	ResolveAgentInstall(profile system.PlatformProfile, agent model.AgentID) (CommandSequence, error)
	ResolveComponentInstall(profile system.PlatformProfile, component model.ComponentID) (CommandSequence, error)
	ResolveDependencyInstall(profile system.PlatformProfile, dependency string) (CommandSequence, error)
}

// The preflight checks reach outside the process only through these three
// variables, which the hooks in testhelper.go replace.
var (
	cmdLookPath  = exec.LookPath
	cmdGoVersion = func() ([]byte, error) { return exec.Command("go", "version").Output() }
	osGetenv     = os.Getenv
)

// Minimum Go toolchain accepted by the Go preflight.
const (
	minGoMajor = 1
	minGoMinor = 24
)

type resolver struct{}

// NewResolver returns the stateless resolver.
func NewResolver() Resolver {
	return resolver{}
}

// ResolveAgentInstall returns the command that installs agent. The profile
// does not change the answer. Package install scripts are always disabled and
// the command never uses sudo.
func (resolver) ResolveAgentInstall(_ system.PlatformProfile, agent model.AgentID) (CommandSequence, error) {
	if agent != model.AgentClaudeCode {
		return nil, fmt.Errorf("install command is not supported for agent %q", agent)
	}
	return CommandSequence{
		{"npm", "install", "-g", "--ignore-scripts", "@anthropic-ai/claude-code@latest"},
	}, nil
}

// ResolveComponentInstall always fails: no component is installed through a
// command sequence. Engram is installed by a release download elsewhere.
func (resolver) ResolveComponentInstall(profile system.PlatformProfile, component model.ComponentID) (CommandSequence, error) {
	if component == model.ComponentEngram {
		return nil, fmt.Errorf("engram on %q uses direct binary download — use engram.DownloadLatestBinary() instead of CommandSequence", profile.OS)
	}
	return nil, fmt.Errorf("install command is not supported for component %q", component)
}

// ResolveDependencyInstall always fails: system dependencies are never
// installed from here.
func (resolver) ResolveDependencyInstall(profile system.PlatformProfile, dependency string) (CommandSequence, error) {
	if dependency == "" {
		return nil, fmt.Errorf("dependency name is required")
	}
	return nil, fmt.Errorf("unsupported package manager for os=%q", profile.OS)
}

// ValidateAgentInstallPreflight checks that the tool needed to install agent
// is present. Agents that are not installed with npm need nothing.
func ValidateAgentInstallPreflight(profile system.PlatformProfile, agent model.AgentID) error {
	if agent != model.AgentClaudeCode {
		return nil
	}
	if _, err := cmdLookPath("npm"); err != nil {
		return fmt.Errorf(
			"Node.js / npm is required but `npm` was not found in PATH.\nInstall Node.js (npm is included) and retry:\n  %s",
			system.InstallHintForDep("node", profile),
		)
	}
	return nil
}

// validateGoForModuleInstall checks that a recent enough Go toolchain with
// modules enabled is available. Version output it cannot read is accepted.
func validateGoForModuleInstall(_ system.PlatformProfile) error {
	if _, err := cmdLookPath("go"); err != nil {
		return fmt.Errorf("Go 1.24+ is required to install Engram but was not found in PATH.\nPlease install Go from https://go.dev/dl/ and restart your terminal.")
	}

	output, err := cmdGoVersion()
	if err != nil {
		return fmt.Errorf("Go 1.24+ is required but could not verify the installed version.\nPlease ensure Go is properly installed: https://go.dev/dl/")
	}

	// Expected shape: "go version go1.24.0 os/arch". Output without a third
	// word or without a minor part is not judged, and a number that is not a
	// plain integer counts as zero.
	if words := strings.Fields(string(output)); len(words) >= 3 {
		version := strings.TrimPrefix(words[2], "go")
		if parts := strings.SplitN(version, ".", 3); len(parts) >= 2 {
			major, _ := strconv.Atoi(parts[0])
			minor, _ := strconv.Atoi(parts[1])
			if major < minGoMajor || (major == minGoMajor && minor < minGoMinor) {
				return fmt.Errorf("Go 1.24+ is required to install Engram, but found go%s.\nPlease update Go: https://go.dev/dl/", version)
			}
		}
	}

	if osGetenv("GO111MODULE") == "off" {
		return fmt.Errorf("Go modules are disabled (GO111MODULE=off).\nRun: export GO111MODULE=on  # then retry")
	}
	return nil
}
