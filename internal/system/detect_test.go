package system

import "testing"

func TestDetectFromInputsMarksSupportedMacOS(t *testing.T) {
	result := detectFromInputs("darwin", "arm64", "/bin/zsh", nil, nil)

	if !result.System.Supported {
		t.Fatalf("expected supported system for darwin")
	}
	if result.System.OS != "darwin" || result.System.Arch != "arm64" || result.System.Shell != "/bin/zsh" {
		t.Fatalf("unexpected system info: %+v", result.System)
	}
	if result.System.Supported != result.System.Profile.Supported {
		t.Fatalf("System.Supported (%v) != Profile.Supported (%v)", result.System.Supported, result.System.Profile.Supported)
	}
}

func TestResolvePlatformProfileRejectsNonDarwin(t *testing.T) {
	for _, goos := range []string{"linux", "windows", "freebsd"} {
		if profile := resolvePlatformProfile(goos, toolsOnPath("apt", "dnf", "pacman")); profile.Supported {
			t.Fatalf("%s profile = %+v, want unsupported", goos, profile)
		}
	}
}

// TestGoAvailableInPlatformProfile asserts that GoAvailable in PlatformProfile
// reflects whether `go` is present in the tools map. This is the detection signal
// used for the go-install auto-detect.
func TestGoAvailableInPlatformProfile(t *testing.T) {
	tests := []struct {
		name        string
		tools       map[string]ToolStatus
		wantGoAvail bool
	}{
		{name: "go in tools and installed", tools: toolsOnPath("go"), wantGoAvail: true},
		{name: "go in tools but not installed", tools: map[string]ToolStatus{"go": {Name: "go", Installed: false}}},
		{name: "go not in tools map", tools: toolsOnPath("git")},
		{name: "nil tools map"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			profile := resolvePlatformProfile("darwin", tc.tools)
			if profile.GoAvailable != tc.wantGoAvail {
				t.Fatalf("GoAvailable = %v, want %v", profile.GoAvailable, tc.wantGoAvail)
			}
		})
	}
}

func TestDetectFromInputsShellDefaultsToUnknown(t *testing.T) {
	result := detectFromInputs("darwin", "arm64", "", nil, nil)
	if result.System.Shell != "unknown" {
		t.Fatalf("Shell = %q, want %q", result.System.Shell, "unknown")
	}
}

func toolsOnPath(names ...string) map[string]ToolStatus {
	tools := map[string]ToolStatus{}
	for _, name := range names {
		tools[name] = ToolStatus{Name: name, Installed: true}
	}
	return tools
}
