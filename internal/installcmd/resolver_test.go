package installcmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/versions"
)

func TestValidateGoForModuleInstall(t *testing.T) {
	tests := []struct {
		name        string
		profile     system.PlatformProfile
		lookPath    func(string) (string, error)
		goVersion   func() ([]byte, error)
		env         map[string]string
		wantErr     bool
		errContains string
	}{
		{
			name:    "go not in PATH returns error mentioning Go 1.24+",
			profile: system.PlatformProfile{OS: "darwin"},
			lookPath: func(file string) (string, error) {
				return "", fmt.Errorf("not found")
			},
			goVersion:   func() ([]byte, error) { return nil, nil },
			env:         map[string]string{},
			wantErr:     true,
			errContains: "Go 1.24+",
		},
		{
			name:    "go version below 1.24 returns error",
			profile: system.PlatformProfile{OS: "darwin"},
			lookPath: func(file string) (string, error) {
				return "/usr/bin/go", nil
			},
			goVersion:   func() ([]byte, error) { return []byte("go version go1.21.0 darwin/arm64"), nil },
			env:         map[string]string{},
			wantErr:     true,
			errContains: "Go 1.24+",
		},
		{
			name:    "go version 1.23 returns error",
			profile: system.PlatformProfile{OS: "darwin"},
			lookPath: func(file string) (string, error) {
				return "/usr/bin/go", nil
			},
			goVersion:   func() ([]byte, error) { return []byte("go version go1.23.5 darwin/arm64"), nil },
			env:         map[string]string{},
			wantErr:     true,
			errContains: "Go 1.24+",
		},
		{
			name:    "GO111MODULE=off on darwin returns error with export fix",
			profile: system.PlatformProfile{OS: "darwin"},
			lookPath: func(file string) (string, error) {
				return "/usr/bin/go", nil
			},
			goVersion:   func() ([]byte, error) { return []byte("go version go1.24.0 darwin/arm64"), nil },
			env:         map[string]string{"GO111MODULE": "off"},
			wantErr:     true,
			errContains: "export GO111MODULE=on",
		},
		{
			name:    "go 1.24 without GO111MODULE=off succeeds",
			profile: system.PlatformProfile{OS: "darwin"},
			lookPath: func(file string) (string, error) {
				return "/usr/bin/go", nil
			},
			goVersion: func() ([]byte, error) { return []byte("go version go1.24.0 darwin/arm64"), nil },
			env:       map[string]string{},
			wantErr:   false,
		},
		{
			name:    "go 1.25 succeeds",
			profile: system.PlatformProfile{OS: "darwin"},
			lookPath: func(file string) (string, error) {
				return "/usr/bin/go", nil
			},
			goVersion: func() ([]byte, error) { return []byte("go version go1.25.0 darwin/arm64"), nil },
			env:       map[string]string{},
			wantErr:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			origLookPath := cmdLookPath
			origGoVersion := cmdGoVersion
			origGetenv := osGetenv
			cmdLookPath = tt.lookPath
			cmdGoVersion = tt.goVersion
			osGetenv = func(key string) string { return tt.env[key] }
			t.Cleanup(func() {
				cmdLookPath = origLookPath
				cmdGoVersion = origGoVersion
				osGetenv = origGetenv
			})

			err := validateGoForModuleInstall(tt.profile)
			if (err != nil) != tt.wantErr {
				t.Fatalf("validateGoForModuleInstall() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && !strings.Contains(err.Error(), tt.errContains) {
				t.Errorf("error = %q, want it to contain %q", err.Error(), tt.errContains)
			}
		})
	}
}

func TestResolveDependencyInstall(t *testing.T) {
	r := NewResolver()

	tests := []struct {
		name    string
		profile system.PlatformProfile
		dep     string
		want    CommandSequence
		wantErr bool
	}{
		{
			name:    "darwin has no package manager and returns error",
			profile: system.PlatformProfile{OS: "darwin"},
			dep:     "somepkg",
			wantErr: true,
		},
		{
			name:    "empty dependency returns error",
			profile: system.PlatformProfile{OS: "darwin"},
			dep:     "",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			command, err := r.ResolveDependencyInstall(tt.profile, tt.dep)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ResolveDependencyInstall() error = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.wantErr {
				return
			}

			if !reflect.DeepEqual(command, tt.want) {
				t.Fatalf("ResolveDependencyInstall() = %v, want %v", command, tt.want)
			}
		})
	}
}

func TestResolveAgentInstall(t *testing.T) {
	r := NewResolver()

	tests := []struct {
		name    string
		profile system.PlatformProfile
		agent   model.AgentID
		want    CommandSequence
		wantErr bool
	}{
		{
			name:    "claude-code on darwin uses npm without sudo",
			profile: system.PlatformProfile{OS: "darwin"},
			agent:   model.AgentClaudeCode,
			want:    CommandSequence{{"npm", "install", "-g", "--ignore-scripts", "@anthropic-ai/claude-code@latest"}},
		},

		{
			name:    "unsupported agent returns error",
			profile: system.PlatformProfile{OS: "darwin"},
			agent:   "unsupported",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			command, err := r.ResolveAgentInstall(tt.profile, tt.agent)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ResolveAgentInstall() error = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.wantErr {
				return
			}

			if !reflect.DeepEqual(command, tt.want) {
				t.Fatalf("ResolveAgentInstall() = %v, want %v", command, tt.want)
			}
		})
	}
}

func TestValidateAgentInstallPreflight(t *testing.T) {
	tests := []struct {
		name        string
		profile     system.PlatformProfile
		agent       model.AgentID
		lookPath    func(string) (string, error)
		wantErr     bool
		errContains string
	}{
		{
			// ClaudeCode requires npm. This case verifies that npm being present
			// is sufficient for the preflight to pass.
			name:    "claude-code with npm present passes preflight",
			profile: system.PlatformProfile{OS: "darwin", Supported: true},
			agent:   model.AgentClaudeCode,
			lookPath: func(file string) (string, error) {
				if file == "npm" {
					return "/usr/local/bin/npm", nil
				}
				return "", fmt.Errorf("not found")
			},
			wantErr: false,
		},
		{
			// Bug A regression: ClaudeCode with npm absent must fail with a clear,
			// actionable error (not proceed into the pipeline to surface a cryptic
			// "exec: npm: executable file not found in PATH" during agent install).
			name:    "claude-code missing npm returns actionable remediation",
			profile: system.PlatformProfile{OS: "darwin", Supported: true},
			agent:   model.AgentClaudeCode,
			lookPath: func(file string) (string, error) {
				return "", fmt.Errorf("not found")
			},
			wantErr:     true,
			errContains: "install node from https://nodejs.org/ or with nvm",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls int
			lookPath := tt.lookPath
			if lookPath == nil {
				lookPath = func(string) (string, error) { return "", fmt.Errorf("not found") }
			}
			wrappedLookPath := func(file string) (string, error) {
				calls++
				return lookPath(file)
			}
			origLookPath := cmdLookPath
			cmdLookPath = wrappedLookPath
			t.Cleanup(func() { cmdLookPath = origLookPath })

			err := ValidateAgentInstallPreflight(tt.profile, tt.agent)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateAgentInstallPreflight() error = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.wantErr && !strings.Contains(err.Error(), tt.errContains) {
				t.Fatalf("ValidateAgentInstallPreflight() error = %q, want to contain %q", err.Error(), tt.errContains)
			}
		})
	}
}

func TestResolveComponentInstall(t *testing.T) {
	r := NewResolver()

	tests := []struct {
		name      string
		profile   system.PlatformProfile
		component model.ComponentID
		want      CommandSequence
		wantErr   bool
	}{
		{
			name:      "engram on darwin returns error (uses DownloadLatestBinary instead)",
			profile:   system.PlatformProfile{OS: "darwin"},
			component: model.ComponentEngram,
			wantErr:   true,
		},
		{
			name:      "gga on darwin uses git clone and install.sh",
			profile:   system.PlatformProfile{OS: "darwin"},
			component: model.ComponentGGA,
			want: CommandSequence{
				{"rm", "-rf", "/tmp/gentleman-guardian-angel"},
				{"mkdir", "-p", "/tmp/gentleman-guardian-angel"},
				{"git", "init", "/tmp/gentleman-guardian-angel"},
				{"git", "-C", "/tmp/gentleman-guardian-angel", "fetch", "--depth=1", "https://github.com/Gentleman-Programming/gentleman-guardian-angel.git", "refs/tags/v" + versions.GGAVersion + ":refs/tags/v" + versions.GGAVersion},
				{"git", "-C", "/tmp/gentleman-guardian-angel", "checkout", "-f", "refs/tags/v" + versions.GGAVersion},
				{"bash", "/tmp/gentleman-guardian-angel/install.sh"},
			},
		},
		{
			name:      "unsupported component returns error",
			profile:   system.PlatformProfile{OS: "darwin"},
			component: "unsupported",
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			command, err := r.ResolveComponentInstall(tt.profile, tt.component)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ResolveComponentInstall() error = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.wantErr {
				return
			}

			if !reflect.DeepEqual(command, tt.want) {
				t.Fatalf("ResolveComponentInstall() = %v, want %v", command, tt.want)
			}
		})
	}
}

func TestResolveGGAInstall_UsesPinnedReleaseTag(t *testing.T) {
	r := NewResolver()
	cmds, err := r.ResolveComponentInstall(
		system.PlatformProfile{OS: "darwin"},
		model.ComponentGGA,
	)
	if err != nil {
		t.Fatalf("ResolveComponentInstall() error = %v", err)
	}
	if len(cmds) < 2 {
		t.Fatalf("ResolveComponentInstall() returned %d commands, want clone command", len(cmds))
	}

	tagRef := "refs/tags/v" + versions.GGAVersion
	wantFetch := []string{
		"git",
		"-C",
		"/tmp/gentleman-guardian-angel",
		"fetch",
		"--depth=1",
		"https://github.com/Gentleman-Programming/gentleman-guardian-angel.git",
		tagRef + ":" + tagRef,
	}
	if !reflect.DeepEqual(cmds[3], wantFetch) {
		t.Fatalf("GGA fetch command = %v, want %v", cmds[3], wantFetch)
	}
}

func TestGGAInstall_CleanupCommandBehavior(t *testing.T) {
	// Create a temp directory to simulate the clone destination.
	tmpDir := t.TempDir()
	staleDir := filepath.Join(tmpDir, "gentleman-guardian-angel")
	if err := os.MkdirAll(staleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Write a file to make it non-empty.
	staleFile := filepath.Join(staleDir, "stale_file.txt")
	if err := os.WriteFile(staleFile, []byte("stale content"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Resolve the installation command sequence to get the cleanup command.
	r := NewResolver()
	profile := system.PlatformProfile{OS: "darwin"}

	cmds, err := r.ResolveComponentInstall(profile, model.ComponentGGA)
	if err != nil {
		t.Fatalf("failed to resolve GGA install: %v", err)
	}
	if len(cmds) < 2 {
		t.Fatalf("expected at least 2 commands, got %d", len(cmds))
	}

	// Replace the resolved target path with our test staleDir in the cleanup command.
	cleanupCmd := cmds[0]
	// Cleanup command: rm -rf /tmp/gentleman-guardian-angel
	// Substitute /tmp/... with our local staleDir.
	testCmd := []string{cleanupCmd[0], cleanupCmd[1], staleDir}

	// Run the cleanup command.
	var execCmd *exec.Cmd
	if len(testCmd) > 1 {
		execCmd = exec.Command(testCmd[0], testCmd[1:]...)
	} else {
		execCmd = exec.Command(testCmd[0])
	}
	if out, err := execCmd.CombinedOutput(); err != nil {
		t.Fatalf("cleanup command failed: %v, output: %s", err, string(out))
	}

	// Assert the stale directory has been deleted.
	if _, err := os.Stat(staleDir); !os.IsNotExist(err) {
		t.Fatalf("expected stale directory %q to be deleted, but it still exists", staleDir)
	}

	// Run the cleanup command again (when directory doesn't exist) to verify no-op/success.
	if len(testCmd) > 1 {
		execCmd = exec.Command(testCmd[0], testCmd[1:]...)
	} else {
		execCmd = exec.Command(testCmd[0])
	}
	if out, err := execCmd.CombinedOutput(); err != nil {
		t.Fatalf("cleanup command failed on non-existent directory: %v, output: %s", err, string(out))
	}
}
