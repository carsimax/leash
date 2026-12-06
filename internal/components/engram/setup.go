package engram

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// Environment variables that steer `engram setup`.
const (
	SetupModeEnvVar   = "LSH_ENGRAM_SETUP_MODE"
	SetupStrictEnvVar = "LSH_ENGRAM_SETUP_STRICT"
)

// SetupMode says whether `engram setup` is attempted.
type SetupMode string

const (
	SetupModeOff       SetupMode = "off"
	SetupModeSupported SetupMode = "supported"
)

// commandProbeTimeout bounds the short informational engram commands.
const commandProbeTimeout = 5 * time.Second

// Process launchers. Tests replace them so that no real engram starts.
var (
	execCommand        = exec.Command
	execCommandContext = exec.CommandContext
)

// runProtocolProbeCommand runs `<command> setup --help` and returns stdout.
var runProtocolProbeCommand = func(ctx context.Context, command string) ([]byte, error) {
	return runEngramCommand(ctx, command, "setup", "--help")
}

// runEngramCommand runs command (engram when blank) without stdin and
// returns its stdout.
func runEngramCommand(ctx context.Context, command string, args ...string) ([]byte, error) {
	if strings.TrimSpace(command) == "" {
		command = engramBinaryName
	}
	return execCommandContext(ctx, command, args...).Output()
}

// ParseSetupMode reads the setup mode; only "off" turns setup off.
func ParseSetupMode(value string) SetupMode {
	if strings.EqualFold(strings.TrimSpace(value), string(SetupModeOff)) {
		return SetupModeOff
	}
	return SetupModeSupported
}

// ParseSetupStrict reads a boolean switch: 1, true, yes or on.
func ParseSetupStrict(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// SetupAgentSlug returns the name `engram setup` uses for agent.
func SetupAgentSlug(agent model.AgentID) (string, bool) {
	if agent == model.AgentClaudeCode {
		return "claude-code", true
	}
	return "", false
}

// ShouldAttemptSetup reports whether `engram setup` runs for agent.
func ShouldAttemptSetup(mode SetupMode, agent model.AgentID) bool {
	_, known := SetupAgentSlug(agent)
	return known && mode == SetupModeSupported
}

// ProbeProtocolFlag returns the help text of `engram setup`.
func ProbeProtocolFlag(ctx context.Context) (string, error) {
	return ProbeProtocolFlagCommand(ctx, engramBinaryName)
}

// ProbeProtocolFlagCommand returns the help text of `<command> setup`, so
// the caller can see which flags the binary supports.
func ProbeProtocolFlagCommand(ctx context.Context, command string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, commandProbeTimeout)
	defer cancel()
	output, err := runProtocolProbeCommand(ctx, command)
	if err != nil {
		return "", fmt.Errorf("probe engram setup --help: %w", err)
	}
	return string(output), nil
}
