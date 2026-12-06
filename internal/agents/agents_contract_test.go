package agents_test

// Characterization tests for the agent registry, factory, capability
// resolution and discovery, written against the public API only.
//
// TestRegistryMatrixGolden renders the default registry (every agent, in
// order, with every adapter answer over a matrix of home directories), the
// factory verdict per agent identifier, the JSON-settings filter and the
// selection-scope classification into testdata/agents_matrix.golden.
// -update-agents-golden rewrites the golden from the implementation under
// test; a rewrite of the package must pass with the committed file untouched.
//
// File-system cases run under t.TempDir with HOME and LSH_HOME redirected.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/capabilitymanifest"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

var updateAgentsGolden = flag.Bool("update-agents-golden", false, "rewrite testdata/agents_matrix.golden from the current implementation")

// fakeAdapter is a complete Adapter whose answers each test sets. It also
// provides a capability manifest, canonical unless a test replaces it.
type fakeAdapter struct {
	agent       model.AgentID
	configDir   string
	settings    string
	detect      func(ctx context.Context, home string) (bool, string, string, bool, error)
	manifest    *capabilitymanifest.AgentCapabilityManifest
	flip        string // name of one Supports* projection to invert
	allFalse    bool   // every Supports* projection answers false
	detectCalls *int
}

func (f fakeAdapter) Agent() model.AgentID    { return f.agent }
func (f fakeAdapter) Tier() model.SupportTier { return model.TierFull }
func (f fakeAdapter) CapabilityManifest() capabilitymanifest.AgentCapabilityManifest {
	if f.manifest != nil {
		return *f.manifest
	}
	return capabilitymanifest.MustForAgent(model.AgentClaudeCode)
}
func (f fakeAdapter) Detect(ctx context.Context, home string) (bool, string, string, bool, error) {
	if f.detectCalls != nil {
		*f.detectCalls++
	}
	if f.detect != nil {
		return f.detect(ctx, home)
	}
	info, err := os.Stat(f.configDir)
	return false, "", f.configDir, err == nil && info.IsDir(), nil
}
func (f fakeAdapter) InstallCommand(system.PlatformProfile) ([][]string, error) { return nil, nil }
func (f fakeAdapter) GlobalConfigDir(string) string                             { return f.configDir }
func (f fakeAdapter) SystemPromptDir(string) string                             { return "" }
func (f fakeAdapter) SystemPromptFile(string) string                            { return "" }
func (f fakeAdapter) SkillsDir(string) string                                   { return "" }
func (f fakeAdapter) SettingsPath(string) string                                { return f.settings }
func (f fakeAdapter) SystemPromptStrategy() model.SystemPromptStrategy {
	return model.StrategyMarkdownSections
}
func (f fakeAdapter) MCPStrategy() model.MCPStrategy      { return model.StrategySeparateMCPFiles }
func (f fakeAdapter) MCPConfigPath(string, string) string { return "" }
func (f fakeAdapter) OutputStyleDir(string) string        { return "" }
func (f fakeAdapter) CommandsDir(string) string           { return "" }
func (f fakeAdapter) SubAgentsDir(string) string          { return "" }
func (f fakeAdapter) EmbeddedSubAgentsDir() string        { return "" }

func (f fakeAdapter) project(name string, claim bool) bool {
	if f.allFalse {
		return false
	}
	if f.flip == name {
		return !claim
	}
	return claim
}
func (f fakeAdapter) SupportsOutputStyles() bool {
	return f.project("SupportsOutputStyles", f.CapabilityManifest().Features.OutputStyles)
}
func (f fakeAdapter) SupportsSlashCommands() bool {
	return f.project("SupportsSlashCommands", f.CapabilityManifest().Features.SlashCommands)
}
func (f fakeAdapter) SupportsSubAgents() bool {
	return f.project("SupportsSubAgents", f.CapabilityManifest().Features.FileSubAgents)
}
func (f fakeAdapter) SupportsSkills() bool {
	return f.project("SupportsSkills", f.CapabilityManifest().Features.Skills)
}
func (f fakeAdapter) SupportsSystemPrompt() bool {
	return f.project("SupportsSystemPrompt", f.CapabilityManifest().Features.SystemPrompt)
}
func (f fakeAdapter) SupportsMCP() bool {
	return f.project("SupportsMCP", f.CapabilityManifest().Features.MCP)
}

// withoutManifest hides CapabilityManifest: only the Adapter method set is
// promoted through the embedded interface.
type withoutManifest struct{ agents.Adapter }

// withWorkflows adds the optional workflow projection.
type withWorkflows struct {
	fakeAdapter
	workflows bool
}

func (w withWorkflows) SupportsWorkflows() bool { return w.workflows }

func claudeFake() fakeAdapter { return fakeAdapter{agent: model.AgentClaudeCode} }

// isolate redirects HOME and clears LSH_HOME so the install state is looked
// up under the returned temp home only.
func isolate(t *testing.T) string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv(state.HomeEnv, "")
	return home
}

func mkdir(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// --- golden matrix ---------------------------------------------------------

func TestRegistryMatrixGolden(t *testing.T) {
	for _, name := range []string{"CLAUDE_CONFIG_DIR", "XDG_CONFIG_HOME"} {
		t.Setenv(name, "")
	}
	isolate(t)

	registry, err := agents.NewDefaultRegistry()
	if err != nil {
		t.Fatalf("NewDefaultRegistry() error = %v", err)
	}

	var b strings.Builder
	b.WriteString("# Generated by `go test ./internal/agents -run TestRegistryMatrixGolden -update-agents-golden`.\n")
	b.WriteString("# The default registry, the factory, the JSON-settings filter and the selection-scope classification.\n")

	fmt.Fprintf(&b, "\n== default registry: SupportedAgents = %q\n", registry.SupportedAgents())

	homes := []string{"/Users/u", "/Users/u/", "/Users/with space/home", "/Users/u/../v", "", "rel/home"}
	for _, id := range registry.SupportedAgents() {
		adapter, ok := registry.Get(id)
		if !ok {
			t.Fatalf("registry lists %q but Get misses it", id)
		}
		manifest, ok := registry.CapabilityManifest(id)
		if !ok {
			t.Fatalf("registry has no manifest for %q", id)
		}
		digest, err := manifest.Digest()
		if err != nil {
			t.Fatal(err)
		}
		install, installErr := adapter.InstallCommand(system.PlatformProfile{OS: "darwin"})
		_, detectsCodeGraph := adapter.(agents.EffectiveCodeGraphWiringDetector)
		_, providesManifest := adapter.(agents.CapabilityManifestProvider)

		fmt.Fprintf(&b, "\n== agent %q\n", id)
		fmt.Fprintf(&b, "  concrete type = %T\n", adapter)
		fmt.Fprintf(&b, "  Agent = %q\n  Tier = %q\n", adapter.Agent(), adapter.Tier())
		fmt.Fprintf(&b, "  SystemPromptStrategy = %d\n  MCPStrategy = %d\n", adapter.SystemPromptStrategy(), adapter.MCPStrategy())
		fmt.Fprintf(&b, "  SupportsOutputStyles = %t\n  SupportsSlashCommands = %t\n  SupportsSubAgents = %t\n", adapter.SupportsOutputStyles(), adapter.SupportsSlashCommands(), adapter.SupportsSubAgents())
		fmt.Fprintf(&b, "  SupportsSkills = %t\n  SupportsSystemPrompt = %t\n  SupportsMCP = %t\n", adapter.SupportsSkills(), adapter.SupportsSystemPrompt(), adapter.SupportsMCP())
		fmt.Fprintf(&b, "  EmbeddedSubAgentsDir = %q\n", adapter.EmbeddedSubAgentsDir())
		fmt.Fprintf(&b, "  InstallCommand(darwin) = %q, error %v\n", install, installErr)
		fmt.Fprintf(&b, "  implements CapabilityManifestProvider = %t\n", providesManifest)
		fmt.Fprintf(&b, "  implements EffectiveCodeGraphWiringDetector = %t\n", detectsCodeGraph)
		fmt.Fprintf(&b, "  registry manifest digest = %s\n", digest)

		for _, env := range []string{"<none>", "CLAUDE_CONFIG_DIR=/custom/claude"} {
			if env != "<none>" {
				t.Setenv("CLAUDE_CONFIG_DIR", "/custom/claude")
			}
			for _, home := range homes {
				fmt.Fprintf(&b, "\n  -- home=%q env=%s\n", home, env)
				fmt.Fprintf(&b, "    GlobalConfigDir = %s\n", adapter.GlobalConfigDir(home))
				fmt.Fprintf(&b, "    SystemPromptDir = %s\n", adapter.SystemPromptDir(home))
				fmt.Fprintf(&b, "    SystemPromptFile = %s\n", adapter.SystemPromptFile(home))
				fmt.Fprintf(&b, "    SkillsDir = %s\n", adapter.SkillsDir(home))
				fmt.Fprintf(&b, "    SettingsPath = %s\n", adapter.SettingsPath(home))
				fmt.Fprintf(&b, "    JSONSettingsPath = %s\n", agents.JSONSettingsPath(home, adapter))
				fmt.Fprintf(&b, "    MCPConfigPath(engram) = %s\n", adapter.MCPConfigPath(home, "engram"))
				fmt.Fprintf(&b, "    OutputStyleDir = %s\n", adapter.OutputStyleDir(home))
				fmt.Fprintf(&b, "    CommandsDir = %s\n", adapter.CommandsDir(home))
				fmt.Fprintf(&b, "    SubAgentsDir = %s\n", adapter.SubAgentsDir(home))
			}
		}
		t.Setenv("CLAUDE_CONFIG_DIR", "")
	}

	b.WriteString("\n== NewAdapter per identifier\n")
	for _, id := range []model.AgentID{
		"claude-code", "", "Claude-Code", "claude", "claude-code ", "cursor", "opencode", "pi", "codex", "gemini",
		"kiro-ide", "windsurf", "unknown-agent-xyz",
	} {
		adapter, err := agents.NewAdapter(id)
		if err != nil {
			fmt.Fprintf(&b, "  %q: error %q (adapter nil: %t, is ErrAgentNotSupported: %t)\n", id, err, adapter == nil, errors.Is(err, agents.ErrAgentNotSupported))
			continue
		}
		fmt.Fprintf(&b, "  %q: %T\n", id, adapter)
	}

	b.WriteString("\n== JSONSettingsPath per native settings path\n")
	for _, path := range []string{
		"/h/.claude/settings.json", "/h/settings.JSON", "/h/settings.jsonc", "/h/opencode.JsonC", "/h/config.toml",
		"/h/config.yaml", "/h/settings.json.bak", "/h/settings.json5", "/h/settings", "/h/.json", "/h/dir.json/settings",
		"settings.json", "", "/h/settings.json ", "/h/settings.json/",
	} {
		fmt.Fprintf(&b, "  %q -> %q\n", path, agents.JSONSettingsPath("/ignored", fakeAdapter{agent: model.AgentClaudeCode, settings: path}))
	}

	b.WriteString("\n== SelectionScopeFromInstallState\n")
	for _, tc := range []struct {
		installed  []string
		configured bool
	}{
		{nil, false},
		{[]string{}, false},
		{nil, true},
		{[]string{}, true},
		{[]string{"claude-code"}, false},
		{[]string{"claude-code"}, true},
		{[]string{"cursor", "claude-code", "kiro-ide"}, false},
		{[]string{"windsurf", "kimi"}, false},
		{[]string{"windsurf"}, true},
		{[]string{"claude-code", "claude-code"}, false},
		{[]string{"Claude-Code", "", " claude-code"}, false},
	} {
		scope := agents.SelectionScopeFromInstallState(state.InstallState{InstalledAgents: tc.installed, SelectionConfigured: tc.configured})
		fmt.Fprintf(&b, "  installed=%q configured=%t -> mode=%d ids=%q\n", tc.installed, tc.configured, scope.Mode, scope.AgentIDs)
	}

	path := filepath.Join("testdata", "agents_matrix.golden")
	got := b.String()
	if *updateAgentsGolden {
		mkdir(t, filepath.Dir(path))
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if got != string(want) {
		gotLines, wantLines := strings.Split(got, "\n"), strings.Split(string(want), "\n")
		for i := 0; i < len(gotLines) || i < len(wantLines); i++ {
			var g, w string
			if i < len(gotLines) {
				g = gotLines[i]
			}
			if i < len(wantLines) {
				w = wantLines[i]
			}
			if g != w {
				t.Fatalf("%s differs at line %d:\n got: %s\nwant: %s", path, i+1, g, w)
			}
		}
	}
}

// --- constants and errors --------------------------------------------------

func TestContractConstantsAndAliases(t *testing.T) {
	got := map[string]string{
		"AgentCapabilityManifestV1":         string(agents.AgentCapabilityManifestV1),
		"ContractWorkRoutingV1":             string(agents.ContractWorkRoutingV1),
		"ContractImmutableReviewExecutorV1": string(agents.ContractImmutableReviewExecutorV1),
		"ContractExposureDormant":           string(agents.ContractExposureDormant),
		"ContractExposureAdvertised":        string(agents.ContractExposureAdvertised),
		"ErrCapabilityNotSupported":         agents.ErrCapabilityNotSupported.Error(),
		"ErrAgentNotSupported":              agents.ErrAgentNotSupported.Error(),
		"ErrDuplicateAdapter":               agents.ErrDuplicateAdapter.Error(),
		"ErrCapabilityManifestUnavailable":  agents.ErrCapabilityManifestUnavailable.Error(),
		"ErrCapabilityManifestMismatch":     agents.ErrCapabilityManifestMismatch.Error(),
	}
	want := map[string]string{
		"AgentCapabilityManifestV1":         "lsh.agent-capability-manifest/v1",
		"ContractWorkRoutingV1":             "lsh.work-routing/v1",
		"ContractImmutableReviewExecutorV1": "lsh.immutable-review-executor/v1",
		"ContractExposureDormant":           "dormant",
		"ContractExposureAdvertised":        "advertised",
		"ErrCapabilityNotSupported":         "capability not supported",
		"ErrAgentNotSupported":              "agent not supported",
		"ErrDuplicateAdapter":               "adapter already registered",
		"ErrCapabilityManifestUnavailable":  "agent capability manifest unavailable",
		"ErrCapabilityManifestMismatch":     "agent capability manifest mismatch",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("constants = %v, want %v", got, want)
	}

	// The re-exported names are aliases, not new types: values flow both ways
	// without conversion.
	var manifest agents.AgentCapabilityManifest = capabilitymanifest.MustForAgent(model.AgentClaudeCode)
	var features capabilitymanifest.AgentFeatureClaims = manifest.Features
	var routing agents.ImplementationRoutingFacts = capabilitymanifest.CanonicalImplementationRouting()
	var contract agents.ContractID = capabilitymanifest.ContractReviewTransportV1
	var exposure agents.ContractExposure = capabilitymanifest.ContractExposureDormant
	var claims agents.AgentFeatureClaims = features
	_, _, _, _ = routing, contract, exposure, claims

	if agents.SelectionScopeFilesystemFallback != 0 || agents.SelectionScopeConfigured != 1 || agents.SelectionScopeUnavailable != 2 {
		t.Fatalf("selection scope modes = %d, %d, %d; want 0, 1, 2",
			agents.SelectionScopeFilesystemFallback, agents.SelectionScopeConfigured, agents.SelectionScopeUnavailable)
	}
	var zero agents.SelectionScope
	if zero.Mode != agents.SelectionScopeFilesystemFallback {
		t.Fatal("the zero SelectionScope is not the filesystem fallback")
	}
}

func TestContractErrorTypes(t *testing.T) {
	notSupported := agents.AgentNotSupportedError{Agent: "cursor"}
	if got, want := notSupported.Error(), `agent "cursor" is not supported in MVP`; got != want {
		t.Errorf("AgentNotSupportedError.Error() = %q, want %q", got, want)
	}
	if !errors.Is(notSupported, agents.ErrAgentNotSupported) || errors.Is(notSupported, agents.ErrCapabilityNotSupported) {
		t.Error("AgentNotSupportedError matches the wrong sentinel")
	}
	if !errors.Is(fmt.Errorf("wrapped: %w", notSupported), agents.ErrAgentNotSupported) {
		t.Error("a wrapped AgentNotSupportedError no longer matches its sentinel")
	}

	capability := agents.CapabilityNotSupportedError{Agent: "claude-code", Capability: agents.Capability("workflows")}
	if got, want := capability.Error(), `agent "claude-code" does not support capability "workflows"`; got != want {
		t.Errorf("CapabilityNotSupportedError.Error() = %q, want %q", got, want)
	}
	if !errors.Is(capability, agents.ErrCapabilityNotSupported) || errors.Is(capability, agents.ErrAgentNotSupported) {
		t.Error("CapabilityNotSupportedError matches the wrong sentinel")
	}
	if got, want := (agents.CapabilityNotSupportedError{}).Error(), `agent "" does not support capability ""`; got != want {
		t.Errorf("zero CapabilityNotSupportedError.Error() = %q, want %q", got, want)
	}
}

// --- factory and registry --------------------------------------------------

func TestContractNewAdapterBuildsTheClaudeAdapter(t *testing.T) {
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatalf("NewAdapter() error = %v", err)
	}
	if _, ok := adapter.(*claude.Adapter); !ok {
		t.Fatalf("NewAdapter() = %T, want *claude.Adapter", adapter)
	}
	other, _ := agents.NewAdapter(model.AgentClaudeCode)
	if adapter == other {
		t.Fatal("NewAdapter() returned the same instance twice; each call must build a new adapter")
	}

	adapter, err = agents.NewAdapter("cursor")
	if adapter != nil {
		t.Fatalf("NewAdapter(cursor) adapter = %v, want nil interface", adapter)
	}
	var typed agents.AgentNotSupportedError
	if !errors.As(err, &typed) || typed.Agent != "cursor" {
		t.Fatalf("NewAdapter(cursor) error = %#v, want AgentNotSupportedError{Agent: cursor}", err)
	}
	if got, want := err.Error(), `agent "cursor" is not supported in MVP`; got != want {
		t.Fatalf("NewAdapter(cursor) error = %q, want %q", got, want)
	}
}

func TestContractEmptyRegistry(t *testing.T) {
	registry, err := agents.NewRegistry()
	if err != nil || registry == nil {
		t.Fatalf("NewRegistry() = %v, %v", registry, err)
	}
	if ids := registry.SupportedAgents(); ids == nil || len(ids) != 0 {
		t.Fatalf("SupportedAgents() = %#v, want a non-nil empty slice", ids)
	}
	if adapter, ok := registry.Get(model.AgentClaudeCode); ok || adapter != nil {
		t.Fatalf("Get() on empty registry = %v, %t", adapter, ok)
	}
	if manifest, ok := registry.CapabilityManifest(model.AgentClaudeCode); ok || manifest != (agents.AgentCapabilityManifest{}) {
		t.Fatalf("CapabilityManifest() on empty registry = %+v, %t", manifest, ok)
	}
}

func TestContractRegisterStoresAdapterAndManifest(t *testing.T) {
	registry, err := agents.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	fake := claudeFake()
	fake.configDir = "/marker"
	if err := registry.Register(fake); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	got, ok := registry.Get(model.AgentClaudeCode)
	if !ok || got.GlobalConfigDir("") != "/marker" {
		t.Fatalf("Get() = %v, %t; want the registered adapter", got, ok)
	}
	manifest, ok := registry.CapabilityManifest(model.AgentClaudeCode)
	if !ok || manifest != capabilitymanifest.MustForAgent(model.AgentClaudeCode) {
		t.Fatalf("CapabilityManifest() = %+v, %t", manifest, ok)
	}
	if ids := registry.SupportedAgents(); !reflect.DeepEqual(ids, []model.AgentID{model.AgentClaudeCode}) {
		t.Fatalf("SupportedAgents() = %v", ids)
	}

	// SupportedAgents hands out a fresh slice each time.
	ids := registry.SupportedAgents()
	ids[0] = "tampered"
	if again := registry.SupportedAgents(); again[0] != model.AgentClaudeCode {
		t.Fatalf("SupportedAgents() shares its backing array: %v", again)
	}
}

func TestContractRegistryErrorText(t *testing.T) {
	t.Run("nil adapter", func(t *testing.T) {
		registry, err := agents.NewRegistry(nil)
		if registry != nil || err == nil || err.Error() != "adapter is nil" {
			t.Fatalf("NewRegistry(nil) = %v, %v", registry, err)
		}
		empty, _ := agents.NewRegistry()
		if err := empty.Register(nil); err == nil || err.Error() != "adapter is nil" {
			t.Fatalf("Register(nil) = %v", err)
		}
	})
	t.Run("duplicate", func(t *testing.T) {
		registry, err := agents.NewRegistry(claudeFake(), claudeFake())
		if registry != nil || err == nil || err.Error() != "adapter already registered: claude-code" {
			t.Fatalf("NewRegistry(dup) = %v, %v", registry, err)
		}
	})
	t.Run("duplicate keeps the first adapter", func(t *testing.T) {
		first := claudeFake()
		first.configDir = "/first"
		registry, err := agents.NewRegistry(first)
		if err != nil {
			t.Fatal(err)
		}
		second := claudeFake()
		second.configDir = "/second"
		if err := registry.Register(second); !errors.Is(err, agents.ErrDuplicateAdapter) {
			t.Fatalf("Register(dup) = %v", err)
		}
		if got, _ := registry.Get(model.AgentClaudeCode); got.GlobalConfigDir("") != "/first" {
			t.Fatal("a rejected duplicate replaced the registered adapter")
		}
	})
	t.Run("no manifest provider", func(t *testing.T) {
		registry, _ := agents.NewRegistry()
		err := registry.Register(withoutManifest{Adapter: claudeFake()})
		const want = `register adapter "claude-code": agent capability manifest unavailable: "claude-code"`
		if err == nil || err.Error() != want || !errors.Is(err, agents.ErrCapabilityManifestUnavailable) {
			t.Fatalf("Register() = %v, want %q", err, want)
		}
		if _, ok := registry.Get(model.AgentClaudeCode); ok {
			t.Fatal("a rejected adapter was stored")
		}
		if len(registry.SupportedAgents()) != 0 {
			t.Fatal("a rejected adapter is listed")
		}
	})
	t.Run("duplicate is checked before the manifest", func(t *testing.T) {
		registry, err := agents.NewRegistry(claudeFake())
		if err != nil {
			t.Fatal(err)
		}
		err = registry.Register(withoutManifest{Adapter: claudeFake()})
		if !errors.Is(err, agents.ErrDuplicateAdapter) {
			t.Fatalf("Register() = %v, want the duplicate error first", err)
		}
	})
}

// --- capability manifest resolution ---------------------------------------

func TestContractResolveCapabilityManifestErrors(t *testing.T) {
	canonical := capabilitymanifest.MustForAgent(model.AgentClaudeCode)
	tampered := canonical
	tampered.Features.MCP = false
	foreign := canonical
	foreign.AgentID = "someone-else"

	tests := []struct {
		name     string
		adapter  agents.Adapter
		sentinel error
		want     string
	}{
		{
			name:     "no manifest provider",
			adapter:  withoutManifest{Adapter: claudeFake()},
			sentinel: agents.ErrCapabilityManifestUnavailable,
			want:     `agent capability manifest unavailable: "claude-code"`,
		},
		{
			name:     "non-canonical manifest",
			adapter:  fakeAdapter{agent: model.AgentClaudeCode, manifest: &tampered},
			sentinel: agents.ErrCapabilityManifestMismatch,
			want:     `agent capability manifest mismatch for "claude-code": agent capability manifest for "claude-code" is not canonical`,
		},
		{
			name:     "manifest for an unsupported agent",
			adapter:  fakeAdapter{agent: model.AgentClaudeCode, manifest: &foreign},
			sentinel: agents.ErrCapabilityManifestMismatch,
			want:     `agent capability manifest mismatch for "claude-code": unsupported agent capability manifest: "someone-else"`,
		},
		{
			name:     "manifest names another agent than the adapter",
			adapter:  fakeAdapter{agent: "other-agent"},
			sentinel: agents.ErrCapabilityManifestMismatch,
			want:     `agent capability manifest mismatch: adapter "other-agent" returned manifest for "claude-code"`,
		},
		{
			name:     "first mismatching projection is reported",
			adapter:  fakeAdapter{agent: model.AgentClaudeCode, allFalse: true},
			sentinel: agents.ErrCapabilityManifestMismatch,
			want:     `agent capability manifest mismatch for "claude-code": SupportsOutputStyles=false, manifest=true`,
		},
		{
			name:     "workflow projection disagrees",
			adapter:  withWorkflows{fakeAdapter: claudeFake(), workflows: true},
			sentinel: agents.ErrCapabilityManifestMismatch,
			want:     `agent capability manifest mismatch for "claude-code": SupportsWorkflows=true, manifest=false`,
		},
	}
	for _, name := range []string{"SupportsOutputStyles", "SupportsSlashCommands", "SupportsSubAgents", "SupportsSkills", "SupportsSystemPrompt", "SupportsMCP"} {
		tests = append(tests, struct {
			name     string
			adapter  agents.Adapter
			sentinel error
			want     string
		}{
			name:     name + " disagrees",
			adapter:  fakeAdapter{agent: model.AgentClaudeCode, flip: name},
			sentinel: agents.ErrCapabilityManifestMismatch,
			want:     fmt.Sprintf(`agent capability manifest mismatch for "claude-code": %s=false, manifest=true`, name),
		})
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			manifest, err := agents.ResolveCapabilityManifest(tt.adapter)
			if err == nil || err.Error() != tt.want {
				t.Fatalf("ResolveCapabilityManifest() error = %v\nwant %q", err, tt.want)
			}
			if !errors.Is(err, tt.sentinel) {
				t.Fatalf("error %v does not match sentinel %v", err, tt.sentinel)
			}
			if manifest != (agents.AgentCapabilityManifest{}) {
				t.Fatalf("manifest on error = %+v, want zero", manifest)
			}
		})
	}
}

func TestContractResolveCapabilityManifestNilAdapter(t *testing.T) {
	manifest, err := agents.ResolveCapabilityManifest(nil)
	if err != agents.ErrCapabilityManifestUnavailable {
		t.Fatalf("ResolveCapabilityManifest(nil) error = %v, want the bare sentinel", err)
	}
	if manifest != (agents.AgentCapabilityManifest{}) {
		t.Fatalf("manifest = %+v, want zero", manifest)
	}
}

func TestContractManifestValidationErrorIsNotWrapped(t *testing.T) {
	foreign := capabilitymanifest.MustForAgent(model.AgentClaudeCode)
	foreign.AgentID = "someone-else"
	_, err := agents.ResolveCapabilityManifest(fakeAdapter{agent: model.AgentClaudeCode, manifest: &foreign})
	if errors.Is(err, capabilitymanifest.ErrUnsupportedAgent) {
		t.Fatal("the validation cause is reachable through errors.Is; today it is flattened to text")
	}
}

func TestContractResolveCapabilityManifestSuccess(t *testing.T) {
	want := capabilitymanifest.MustForAgent(model.AgentClaudeCode)
	for name, adapter := range map[string]agents.Adapter{
		"plain":                      claudeFake(),
		"workflow projection agrees": withWorkflows{fakeAdapter: claudeFake(), workflows: false},
	} {
		got, err := agents.ResolveCapabilityManifest(adapter)
		if err != nil || got != want {
			t.Errorf("%s: ResolveCapabilityManifest() = %+v, %v", name, got, err)
		}
	}
	real, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := agents.ResolveCapabilityManifest(real); err != nil || got != want {
		t.Fatalf("real adapter: ResolveCapabilityManifest() = %+v, %v", got, err)
	}
}

// --- discovery -------------------------------------------------------------

func registryOf(t *testing.T, adapter agents.Adapter) *agents.Registry {
	t.Helper()
	registry, err := agents.NewRegistry(adapter)
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}
	return registry
}

func TestContractDiscoverInstalledGates(t *testing.T) {
	type detectResult struct {
		installed   bool
		configFound bool
		err         error
	}
	tests := []struct {
		name      string
		detect    detectResult
		configDir func(t *testing.T, home string) string
		want      bool
	}{
		{name: "config found and directory exists", detect: detectResult{configFound: true}, configDir: existingDir, want: true},
		{name: "binary installed and directory exists", detect: detectResult{installed: true}, configDir: existingDir, want: true},
		{name: "neither installed nor config found", detect: detectResult{}, configDir: existingDir},
		{name: "detect error", detect: detectResult{installed: true, configFound: true, err: errors.New("boom")}, configDir: existingDir},
		{name: "config directory is a regular file", detect: detectResult{installed: true, configFound: true}, configDir: regularFile},
		{name: "config directory missing", detect: detectResult{installed: true, configFound: true}, configDir: missingPath},
		{name: "empty config directory", detect: detectResult{installed: true, configFound: true}, configDir: func(*testing.T, string) string { return "" }},
		{name: "symlink to a directory", detect: detectResult{configFound: true}, configDir: symlinkedDir, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := isolate(t)
			dir := tt.configDir(t, home)
			calls := 0
			var gotHome string
			var gotCtx context.Context
			adapter := fakeAdapter{
				agent:       model.AgentClaudeCode,
				configDir:   dir,
				detectCalls: &calls,
				detect: func(ctx context.Context, h string) (bool, string, string, bool, error) {
					gotCtx, gotHome = ctx, h
					// The reported config path is deliberately different from
					// GlobalConfigDir: discovery must use the latter.
					return tt.detect.installed, "/bin/x", "/detect/says/elsewhere", tt.detect.configFound, tt.detect.err
				},
			}
			got := agents.DiscoverInstalled(registryOf(t, adapter), home)
			if calls != 1 || gotHome != home || gotCtx == nil {
				t.Fatalf("Detect called %d time(s) with home %q, ctx %v", calls, gotHome, gotCtx)
			}
			if !tt.want {
				if len(got) != 0 {
					t.Fatalf("DiscoverInstalled() = %v, want none", got)
				}
				return
			}
			want := []agents.InstalledAgent{{ID: model.AgentClaudeCode, ConfigDir: dir}}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("DiscoverInstalled() = %v, want %v", got, want)
			}
			if roots := agents.ConfigRootsForBackup(registryOf(t, adapter), home); !reflect.DeepEqual(roots, []string{dir}) {
				t.Fatalf("ConfigRootsForBackup() = %v, want [%s]", roots, dir)
			}
		})
	}
}

func existingDir(t *testing.T, home string) string {
	return mkdir(t, filepath.Join(home, "agent-config"))
}
func missingPath(_ *testing.T, home string) string { return filepath.Join(home, "absent") }
func regularFile(t *testing.T, home string) string {
	path := filepath.Join(home, "a-file")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
func symlinkedDir(t *testing.T, home string) string {
	target := mkdir(t, filepath.Join(home, "real-config"))
	link := filepath.Join(home, "linked-config")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	return link
}

func TestContractDiscoverInstalledReturnsNilWhenNothingFound(t *testing.T) {
	home := isolate(t)
	registry, err := agents.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if got := agents.DiscoverInstalled(registry, home); got != nil {
		t.Fatalf("DiscoverInstalled(empty registry) = %#v, want nil", got)
	}
	if got := agents.ConfigRootsForBackup(registry, home); got == nil || len(got) != 0 {
		t.Fatalf("ConfigRootsForBackup(empty registry) = %#v, want non-nil empty", got)
	}
}

func TestContractDiscoverInstalledDefaultRegistryIgnoresAFileAtTheConfigRoot(t *testing.T) {
	home := isolate(t)
	if err := os.WriteFile(filepath.Join(home, ".claude"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	registry, err := agents.NewDefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if got := agents.DiscoverInstalled(registry, home); len(got) != 0 {
		t.Fatalf("DiscoverInstalled() = %v, want none for a file at ~/.claude", got)
	}
}

func TestContractDiscoverSelected(t *testing.T) {
	configured := func(ids ...string) *state.InstallState {
		return &state.InstallState{InstalledAgents: ids, SelectionConfigured: true}
	}
	tests := []struct {
		name      string
		state     *state.InstallState
		malformed bool
		installed bool // whether the config directory exists
		want      bool
		wantNil   bool
	}{
		{name: "no state, installed: filesystem fallback", installed: true, want: true},
		{name: "no state, not installed", wantNil: true},
		{name: "incidental state, installed: filesystem fallback", state: &state.InstallState{}, installed: true, want: true},
		{name: "selected and installed", state: configured("claude-code"), installed: true, want: true},
		{name: "selected but not installed", state: configured("claude-code"), wantNil: true},
		{name: "legacy selection without the flag", state: &state.InstallState{InstalledAgents: []string{"claude-code"}}, installed: true, want: true},
		{name: "configured empty selection excludes an installed agent", state: configured(), installed: true, wantNil: true},
		{name: "selection of retired agents only excludes an installed agent", state: &state.InstallState{InstalledAgents: []string{"cursor"}}, installed: true, wantNil: true},
		{name: "unreadable state fails closed", malformed: true, installed: true, wantNil: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := isolate(t)
			dir := filepath.Join(home, ".claude")
			if tt.installed {
				mkdir(t, dir)
			}
			switch {
			case tt.malformed:
				mkdir(t, filepath.Dir(state.Path(home)))
				if err := os.WriteFile(state.Path(home), []byte("{not json"), 0o644); err != nil {
					t.Fatal(err)
				}
			case tt.state != nil:
				if err := state.Write(home, *tt.state); err != nil {
					t.Fatal(err)
				}
			}
			calls := 0
			adapter := fakeAdapter{agent: model.AgentClaudeCode, configDir: dir, detectCalls: &calls}
			got := agents.DiscoverSelected(registryOf(t, adapter), home)
			if tt.want {
				want := []agents.InstalledAgent{{ID: model.AgentClaudeCode, ConfigDir: dir}}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("DiscoverSelected() = %v, want %v", got, want)
				}
				return
			}
			if tt.wantNil && got != nil {
				t.Fatalf("DiscoverSelected() = %#v, want nil", got)
			}
			if tt.malformed && calls != 0 {
				t.Fatalf("unreadable state still probed the file system (%d Detect calls)", calls)
			}
		})
	}
}

func TestContractReadSelectionScopeDetails(t *testing.T) {
	t.Run("fallback and unavailable carry no agent list", func(t *testing.T) {
		home := isolate(t)
		if got := agents.ReadSelectionScope(home); got.Mode != agents.SelectionScopeFilesystemFallback || got.AgentIDs != nil {
			t.Fatalf("missing state: %+v", got)
		}
		mkdir(t, state.Path(home)) // a directory where state.json should be
		if got := agents.ReadSelectionScope(home); got.Mode != agents.SelectionScopeUnavailable || got.AgentIDs != nil {
			t.Fatalf("directory at state path: %+v", got)
		}
	})
	t.Run("order and duplicates of the stored selection are kept", func(t *testing.T) {
		got := agents.SelectionScopeFromInstallState(state.InstallState{InstalledAgents: []string{"cursor", "claude-code", "hermes", "claude-code"}})
		want := []model.AgentID{model.AgentClaudeCode, model.AgentClaudeCode}
		if got.Mode != agents.SelectionScopeConfigured || !reflect.DeepEqual(got.AgentIDs, want) {
			t.Fatalf("SelectionScopeFromInstallState() = %+v, want configured %v", got, want)
		}
	})
	t.Run("state is located through LSH_HOME when it is absolute", func(t *testing.T) {
		home := isolate(t)
		lshHome := mkdir(t, filepath.Join(t.TempDir(), "lsh-home"))
		t.Setenv(state.HomeEnv, lshHome)
		if err := state.Write(home, state.InstallState{SelectionConfigured: true}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(lshHome, "state.json")); err != nil {
			t.Fatalf("state was not written under LSH_HOME: %v", err)
		}
		if got := agents.ReadSelectionScope("/a/home/that/does/not/exist"); got.Mode != agents.SelectionScopeConfigured {
			t.Fatalf("ReadSelectionScope() = %+v, want the state under LSH_HOME", got)
		}
	})
}

// TestContractOptionalInterfacesAreStructural pins the method sets of the two
// optional interfaces other packages assert against.
func TestContractOptionalInterfacesAreStructural(t *testing.T) {
	var _ agents.EffectiveCodeGraphWiringDetector = codeGraphDetector{}
	var _ agents.CapabilityManifestProvider = claudeFake()
	var _ agents.Adapter = claudeFake()
	var _ agents.Adapter = (*claude.Adapter)(nil)
	var _ agents.CapabilityManifestProvider = (*claude.Adapter)(nil)
}

type codeGraphDetector struct{}

func (codeGraphDetector) EffectiveCodeGraphWiring(homeDir string) (path string, configured bool) {
	return homeDir, true
}
