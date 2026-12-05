package system

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// ConfigState describes one agent's configuration directory.
type ConfigState struct {
	Agent       string
	Path        string
	Exists      bool
	IsDirectory bool
}

// ToolStatus is the result of looking one executable up on PATH.
type ToolStatus struct {
	Name      string
	Installed bool
	Path      string
}

// PlatformProfile is what installers and resolvers need to know about the
// platform.
type PlatformProfile struct {
	OS          string
	NpmWritable bool
	GoAvailable bool
	Supported   bool
}

// SystemInfo describes the host. Supported mirrors Profile.Supported.
type SystemInfo struct {
	OS        string
	Arch      string
	Shell     string
	Supported bool
	Profile   PlatformProfile
}

// DetectionResult is everything Detect gathers.
type DetectionResult struct {
	System       SystemInfo
	Tools        map[string]ToolStatus
	Configs      []ConfigState
	Dependencies DependencyReport
}

// knownAgentConfigs repeats the agent ID and global config directory of each
// adapter; this package cannot import them (the adapters import it).
var knownAgentConfigs = [...]struct{ agent, dir string }{
	{agent: "claude-code", dir: ".claude"},
}

// detectedTools are the tools Detect looks up on PATH.
var detectedTools = []string{"git", "curl", "node", "go"}

// Detect gathers the host description, tool and config presence and the
// dependency report. The only failure is an unresolvable home directory.
func Detect(ctx context.Context) (DetectionResult, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return DetectionResult{}, err
	}

	result := detectFromInputs(runtime.GOOS, runtime.GOARCH, os.Getenv("SHELL"),
		DetectTools(ctx, detectedTools), ScanConfigs(home))
	if !probesDisabled() {
		result.System.Profile.NpmWritable = npmPrefixUnderHome(ctx, home)
	}
	result.Dependencies = DetectDependencies(ctx, result.System.Profile)
	return result, nil
}

// probesDisabled reports whether the caller supplies its own Engram binary,
// in which case no command is started.
func probesDisabled() bool {
	return os.Getenv(EngramBinEnv) != ""
}

// npmPrefixUnderHome reports whether npm's global prefix is the home
// directory or lies below it, so global installs need no elevated rights.
func npmPrefixUnderHome(ctx context.Context, home string) bool {
	out, err := probe(ctx, "npm", "config", "get", "prefix")
	if err != nil {
		return false
	}
	prefix := string(bytes.TrimSpace(out))
	if prefix == "" {
		return false
	}
	rel, err := filepath.Rel(home, prefix)
	return err == nil && filepath.IsLocal(rel)
}

func detectFromInputs(goos, arch, shell string, tools map[string]ToolStatus, configs []ConfigState) DetectionResult {
	if shell == "" {
		shell = "unknown"
	}
	profile := resolvePlatformProfile(goos, tools)
	return DetectionResult{
		System: SystemInfo{
			OS:        goos,
			Arch:      arch,
			Shell:     shell,
			Supported: profile.Supported,
			Profile:   profile,
		},
		Tools:   tools,
		Configs: configs,
	}
}

func resolvePlatformProfile(goos string, tools map[string]ToolStatus) PlatformProfile {
	return PlatformProfile{
		OS:          goos,
		GoAvailable: tools["go"].Installed,
		Supported:   IsSupportedOS(goos),
	}
}

// DetectTools looks each name up on PATH. No process is started and ctx is
// not used.
func DetectTools(_ context.Context, names []string) map[string]ToolStatus {
	tools := make(map[string]ToolStatus, len(names))
	for _, name := range names {
		status := ToolStatus{Name: name}
		if path, err := exec.LookPath(name); err == nil {
			status.Installed = true
			status.Path = path
		}
		tools[name] = status
	}
	return tools
}

// ScanConfigs reports, for every known agent, whether its configuration
// directory exists under homeDir. Symlinks are followed; Path keeps the
// unresolved name.
func ScanConfigs(homeDir string) []ConfigState {
	configs := make([]ConfigState, 0, len(knownAgentConfigs))
	for _, known := range knownAgentConfigs {
		state := ConfigState{Agent: known.agent, Path: filepath.Join(homeDir, known.dir)}
		if info, err := os.Stat(state.Path); err == nil {
			state.Exists = true
			state.IsDirectory = info.IsDir()
		}
		configs = append(configs, state)
	}
	return configs
}
