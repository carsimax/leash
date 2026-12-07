package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/engram"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/verify"
)

// homebrewEngramPaths are the macOS locations checked for an Engram that is
// installed but not on PATH.
var homebrewEngramPaths = []string{"/opt/homebrew/bin/engram", "/usr/local/bin/engram"}

// applyEngram makes an Engram binary available, runs `engram setup` where
// it applies and injects the Engram configuration for every adapter.
func (s componentApplyStep) applyEngram(adapters []agents.Adapter) error {
	command, available, err := s.engramCommand()
	if err != nil || !available {
		return err
	}

	mode := engram.ParseSetupMode(os.Getenv(engram.SetupModeEnvVar))
	strict := engram.ParseSetupStrict(os.Getenv(engram.SetupStrictEnvVar))
	version := s.state.engramVersionFor(command)

	agentIDs := make([]model.AgentID, 0, len(adapters))
	attemptsSetup := false
	for _, adapter := range adapters {
		agentIDs = append(agentIDs, adapter.Agent())
		attemptsSetup = attemptsSetup || engram.ShouldAttemptSetup(mode, adapter.Agent())
	}
	protocolFlag := attemptsSetup && resolveEngramProtocolFlag(command)
	slim := computeSlugSlimVerdicts(agentIDs, func(agent model.AgentID) bool {
		return engram.IsVerifiedSlimAdapter(agent, version)
	})

	setupDone := map[string]bool{}
	for _, adapter := range adapters {
		if err := runEngramSetup(command, adapter.Agent(), mode, strict, protocolFlag, slim, setupDone); err != nil {
			return err
		}
		dir := s.targetDir(adapter)
		options := engram.InjectOptions{Version: version}
		if s.scope == ScopeWorkspace {
			_, err = engram.InjectWorkspaceWithOptions(dir, adapter, options)
		} else {
			_, err = engram.InjectWithOptions(dir, adapter, options)
		}
		if err != nil {
			return fmt.Errorf("inject engram for %q: %w", adapter.Agent(), err)
		}
	}
	return nil
}

// runEngramSetup runs `engram setup <slug>` once per slug. A failure only
// counts in strict mode.
func runEngramSetup(command string, agent model.AgentID, mode engram.SetupMode, strict, protocolFlag bool, slim map[string]bool, done map[string]bool) error {
	if !engram.ShouldAttemptSetup(mode, agent) {
		return nil
	}
	slug, ok := engram.SetupAgentSlug(agent)
	if !ok || done[slug] {
		return nil
	}
	done[slug] = true
	args := []string{"setup", slug}
	if protocolFlag {
		if slim[slug] {
			args = append(args, "--protocol=slim")
		} else {
			args = append(args, "--protocol=full")
		}
	}
	if err := runCommand(command, args...); err != nil && strict {
		return fmt.Errorf("engram setup for %q: %w", agent, err)
	}
	return nil
}

// engramCommand returns the Engram command the step uses. available is false
// when Engram was only a dependency and could not be installed; the step
// then succeeds without configuring it.
func (s componentApplyStep) engramCommand() (command string, available bool, err error) {
	if bin, ok := engram.CallerBinary(); ok {
		return bin, true, nil
	}
	if s.channel.IsBeta() {
		bin, err := installBetaEngramFromMain()
		if err != nil {
			return "", false, fmt.Errorf("install beta engram from main: %w", err)
		}
		return bin, true, nil
	}
	if path, ok := resolveEngramInstalledPath(s.profile); ok {
		warnIfHomebrewManaged("engram", path)
		return path, true, nil
	}
	downloaded, err := engramDownloadFn(s.profile)
	if err != nil {
		if s.selection.HasComponent(model.ComponentEngram) {
			return "", false, fmt.Errorf("download engram binary: %w", err)
		}
		fmt.Fprintf(os.Stderr, "WARNING: engram could not be installed: %v\n", err)
		fmt.Fprintf(os.Stderr, "Install it with `%s`.\n", engramInstallCommand(s.agents))
		s.state.recordEngramInstallFailure(err)
		return "", false, nil
	}
	dir := filepath.Dir(downloaded)
	if err := addUserPath(dir); err != nil {
		fmt.Fprintf(os.Stderr, "WARNING: could not add %s to PATH: %v\n", dir, err)
	}
	return downloaded, true, nil
}

// engramInstallCommand is the command that installs Engram for agents.
func engramInstallCommand(agentIDs []model.AgentID) string {
	return "lsh install --agent " + strings.Join(agentIDsToStrings(agentIDs), ",") + " --components engram"
}

// resolveEngramInstalledPath finds an installed Engram: on PATH, then in the
// Homebrew directories on macOS.
func resolveEngramInstalledPath(profile system.PlatformProfile) (string, bool) {
	if path, err := cmdLookPath("engram"); err == nil {
		return path, true
	}
	if profile.OS != "darwin" {
		return "", false
	}
	for _, path := range homebrewEngramPaths {
		if isExecutableFile(path) {
			return path, true
		}
	}
	return "", false
}

// isExecutableFile reports whether path is a regular file with an execute bit.
func isExecutableFile(path string) bool {
	info, err := osStat(path)
	if err != nil {
		return false
	}
	return info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

// warnIfHomebrewManaged prints the Homebrew hand-over warning for a
// Homebrew-owned tool and reports whether it did.
func warnIfHomebrewManaged(tool, path string) bool {
	if !system.IsHomebrewManagedPath(path) {
		return false
	}
	fmt.Fprintf(os.Stderr, "WARNING: %s (%s)\n", system.HomebrewManagedWarning(tool), path)
	return true
}

// resolveEngramVersion returns the version line of command: the plain
// `engram` on PATH, or a specific binary.
func resolveEngramVersion(command string) (string, error) {
	if command == "" || command == "engram" {
		return verifyEngramVersion()
	}
	return verifyEngramVersionCommand(command)
}

// resolveEngramProtocolFlag reports whether `<command> setup` accepts
// --protocol. A failed probe means it does not.
func resolveEngramProtocolFlag(command string) bool {
	var output string
	var err error
	if command == "engram" {
		output, err = probeEngramProtocolFlag(context.Background())
	} else {
		output, err = probeEngramProtocolFlagCommand(context.Background(), command)
	}
	return err == nil && strings.Contains(output, "--protocol")
}

// computeSlugSlimVerdicts decides per setup slug whether the slim protocol
// applies: only when every agent sharing the slug is slim. Agents without a
// setup slug are left out.
func computeSlugSlimVerdicts(agentIDs []model.AgentID, isSlim func(model.AgentID) bool) map[string]bool {
	verdicts := map[string]bool{}
	for _, agent := range agentIDs {
		slug, ok := engram.SetupAgentSlug(agent)
		if !ok {
			continue
		}
		current, seen := verdicts[slug]
		if !seen {
			current = true
		}
		verdicts[slug] = current && isSlim(agent)
	}
	return verdicts
}

// betaEngramRequiresGo reports whether the run builds Engram from source:
// beta channel, Engram in the plan and no caller-supplied binary.
func betaEngramRequiresGo(channel InstallChannel, components []model.ComponentID) bool {
	if _, ok := engram.CallerBinary(); ok {
		return false
	}
	return channel.IsBeta() && containsComponent(components, model.ComponentEngram)
}

// engramHealthChecks are the soft checks of an install with Engram.
func engramHealthChecks(st *runtimeState, agentIDs []model.AgentID) []verify.Check {
	return []verify.Check{
		{
			ID:          "verify:engram:binary",
			Description: "engram binary on PATH (restart shell if missing)",
			Soft:        true,
			Run: func(context.Context) error {
				if err := engram.VerifyInstalled(); err != nil {
					return fmt.Errorf("%w\nInstall it with `%s`.\nIf engram was installed via `go install`, add it to PATH:\n  %s",
						err, engramInstallCommand(agentIDs), engramPathGuidance(os.Getenv("SHELL")))
				}
				return nil
			},
		},
		{
			ID:          "verify:engram:version",
			Description: "engram version returns valid output",
			Soft:        true,
			Run: func(context.Context) error {
				if engram.VerifyInstalled() != nil {
					return nil
				}
				if st != nil && st.engramVersionResolved {
					return st.engramVersionErr
				}
				_, err := verifyEngramVersion()
				return err
			},
		},
	}
}

// engramPathGuidance tells the user how to put the go-install bin directory
// on PATH for their shell.
func engramPathGuidance(shellPath string) string {
	dir := goInstallBinDir()
	switch {
	case strings.Contains(shellPath, "fish"):
		return "set -Ux fish_user_paths " + dir + " $fish_user_paths"
	case strings.Contains(shellPath, "zsh"):
		return `echo 'export PATH="` + dir + `:$PATH"' >> ~/.zshrc && source ~/.zshrc`
	case strings.Contains(shellPath, "bash"):
		return `echo 'export PATH="` + dir + `:$PATH"' >> ~/.bashrc && source ~/.bashrc`
	default:
		return "Add " + dir + " to your shell PATH and restart the terminal."
	}
}

// goInstallBinDir is where `go install` puts binaries, read from the
// environment.
func goInstallBinDir() string {
	if gobin := os.Getenv("GOBIN"); gobin != "" {
		return gobin
	}
	if gopath := os.Getenv("GOPATH"); gopath != "" {
		return filepath.Join(gopath, "bin")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, "go", "bin")
	}
	return filepath.Join("~", "go", "bin")
}

// isInPATH reports whether dir is exactly one of the PATH entries.
func isInPATH(dir string) bool {
	for _, entry := range filepath.SplitList(os.Getenv("PATH")) {
		if entry == dir {
			return true
		}
	}
	return false
}
