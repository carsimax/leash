package claude

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// lsh#5006 (F5): ~/.claude.json carries OAuth material, so every merge must
// leave it owner-only, whether or not the merge changed its bytes.
func TestMergeUserConfigForcesOAuthFileTo0600OnContentChange(t *testing.T) {
	home := t.TempDir()
	path := UserConfigPath(home)
	if err := os.WriteFile(path, []byte(`{"already":"set"}`+"\n"), 0o644); err != nil {
		t.Fatalf("seed user config: %v", err)
	}

	if _, _, err := MergeUserConfig(home, []byte(`{"added":"value"}`)); err != nil {
		t.Fatalf("merge user config: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat user config: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("user config mode = %o, want 600", got)
	}
}

func TestMergeUserConfigForcesOAuthFileTo0600OnIdenticalContent(t *testing.T) {
	home := t.TempDir()
	path := UserConfigPath(home)
	overlay := []byte(`{"already":"set"}`)
	canonical, err := filemerge.MergeJSONObjects(nil, overlay)
	if err != nil {
		t.Fatalf("render canonical config: %v", err)
	}
	if err := os.WriteFile(path, canonical, 0o644); err != nil {
		t.Fatalf("seed user config: %v", err)
	}

	if _, _, err := MergeUserConfig(home, overlay); err != nil {
		t.Fatalf("merge user config: %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read user config: %v", err)
	}
	if string(got) != string(canonical) {
		t.Fatalf("no-op merge changed the content:\n got %q\nwant %q", got, canonical)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat user config: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("user config mode = %o, want 600", perm)
	}
}

func TestAdapterDetect(t *testing.T) {
	configDir := filepath.Join("/tmp/home", ".claude")
	cases := []struct {
		name            string
		binary          string
		lookErr         error
		stat            statResult
		wantInstalled   bool
		wantBinary      string
		wantConfig      string
		wantConfigFound bool
		wantErr         bool
	}{
		{
			name:            "binary and config directory found",
			binary:          "/usr/local/bin/claude",
			stat:            statResult{isDir: true},
			wantInstalled:   true,
			wantBinary:      "/usr/local/bin/claude",
			wantConfig:      configDir,
			wantConfigFound: true,
		},
		{
			name:       "binary missing and config missing",
			lookErr:    errors.New("missing"),
			stat:       statResult{err: os.ErrNotExist},
			wantConfig: configDir,
		},
		{
			name:    "stat error bubbles up",
			binary:  "/usr/local/bin/claude",
			stat:    statResult{err: errors.New("permission denied")},
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			adapter := &Adapter{
				lookPath: func(string) (string, error) { return tc.binary, tc.lookErr },
				statPath: func(string) statResult { return tc.stat },
			}
			installed, binaryPath, configPath, configFound, err := adapter.Detect(context.Background(), "/tmp/home")
			if (err != nil) != tc.wantErr {
				t.Fatalf("Detect error = %v, want error %v", err, tc.wantErr)
			}
			if tc.wantErr {
				return
			}
			if installed != tc.wantInstalled {
				t.Fatalf("installed = %v, want %v", installed, tc.wantInstalled)
			}
			if binaryPath != tc.wantBinary {
				t.Fatalf("binaryPath = %q, want %q", binaryPath, tc.wantBinary)
			}
			if configPath != tc.wantConfig {
				t.Fatalf("configPath = %q, want %q", configPath, tc.wantConfig)
			}
			if configFound != tc.wantConfigFound {
				t.Fatalf("configFound = %v, want %v", configFound, tc.wantConfigFound)
			}
		})
	}
}

func TestAdapterSubAgentCapability(t *testing.T) {
	a := NewAdapter()
	if !a.SupportsSubAgents() {
		t.Error("SupportsSubAgents() = false, want true")
	}
	if got, want := a.SubAgentsDir("/home/test"), filepath.Join("/home/test", ".claude", "agents"); got != want {
		t.Errorf("SubAgentsDir = %q, want %q", got, want)
	}
	if got := a.EmbeddedSubAgentsDir(); got != "claude/agents" {
		t.Errorf("EmbeddedSubAgentsDir = %q, want %q", got, "claude/agents")
	}
}

func TestAdapterInstallCommand(t *testing.T) {
	cases := []struct {
		name    string
		profile system.PlatformProfile
		want    [][]string
	}{
		{
			name:    "darwin profile uses npm without sudo",
			profile: system.PlatformProfile{OS: "darwin"},
			want:    [][]string{{"npm", "install", "-g", "--ignore-scripts", "@anthropic-ai/claude-code@latest"}},
		},
	}

	a := NewAdapter()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := a.InstallCommand(tc.profile)
			if err != nil {
				t.Fatalf("InstallCommand: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("InstallCommand = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestAdapterSlashCommands(t *testing.T) {
	a := NewAdapter()
	if !a.SupportsSlashCommands() {
		t.Fatal("SupportsSlashCommands() = false, want true")
	}
	if got, want := a.CommandsDir("/home/u"), filepath.Join("/home/u", ".claude", "commands"); got != want {
		t.Fatalf("CommandsDir = %q, want %q", got, want)
	}
}
