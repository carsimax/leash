package system

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

type SystemInfo struct {
	OS        string
	Arch      string
	Shell     string
	Supported bool
	Profile   PlatformProfile
}

type PlatformProfile struct {
	OS          string
	NpmWritable bool // true when npm global prefix is user-writable (nvm/fnm/volta)
	GoAvailable bool // true when `go` is found on PATH (used for auto-detect)
	Supported   bool
}

// detectedToolNames is the fixed probe list passed to DetectTools.
func detectedToolNames() []string {
	return []string{"git", "curl", "node", "go"}
}

type DetectionResult struct {
	System       SystemInfo
	Tools        map[string]ToolStatus
	Configs      []ConfigState
	Dependencies DependencyReport
}

func IsSupportedOS(goos string) bool {
	return goos == "darwin"
}

func Detect(ctx context.Context) (DetectionResult, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return DetectionResult{}, err
	}

	tools := DetectTools(ctx, detectedToolNames())
	configs := ScanConfigs(homeDir)

	result := detectFromInputs(runtime.GOOS, runtime.GOARCH, os.Getenv("SHELL"), tools, configs)
	// A caller that supplies Engram skips the npm prefix probe: NpmWritable
	// only shapes install advice for npm-based agents that is never executed.
	if !callerSuppliesEngram() {
		result.System.Profile.NpmWritable = detectNpmWritable(homeDir)
	}
	result.Dependencies = DetectDependencies(ctx, result.System.Profile)

	return result, nil
}

// detectNpmWritable checks if npm's global prefix is under the user's home
// directory (nvm, fnm, volta, etc.), meaning sudo is not needed for global installs.
func detectNpmWritable(homeDir string) bool {
	out, err := runProbe(exec.Command("npm", "config", "get", "prefix"))
	if err != nil {
		return false
	}
	prefix := strings.TrimSpace(string(out))
	return strings.HasPrefix(prefix, homeDir)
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
	profile := PlatformProfile{OS: goos}

	// Detect Go availability for the go-install auto-detect order.
	if go_, ok := tools["go"]; ok && go_.Installed {
		profile.GoAvailable = true
	}

	switch goos {
	case "darwin":
		// macOS has no package manager gentle-ai drives: engram and gga come from
		// release download and git clone, and missing system tools get hints only.
		profile.Supported = true
		return profile
	default:
		profile.Supported = false
		return profile
	}
}
