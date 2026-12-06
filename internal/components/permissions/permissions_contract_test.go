package permissions_test

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/permissions"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// Contract tests for docs/specs/go/components-permissions.md, written against
// the exported API only.

// The managed defaults, in their managed order.
var (
	contractDeny = []string{
		"Bash(rm -rf /)",
		"Bash(sudo rm -rf /)",
		"Bash(rm -rf ~)",
		"Bash(sudo rm -rf ~)",
	}
	contractAsk = []string{
		"Read(.env)",
		"Read(.env.*)",
		"Edit(.env)",
		"Edit(.env.*)",
		"Read(~/.ssh/**)",
		"Edit(~/.ssh/**)",
		"Read(~/.credentials/**)",
		"Edit(~/.credentials/**)",
		"Read(~/Library/Keychains/**)",
		"Edit(~/Library/Keychains/**)",
		"Read(~/.aws/credentials)",
		"Edit(~/.aws/credentials)",
		"Read(~/.config/gh/hosts.yml)",
		"Edit(~/.config/gh/hosts.yml)",
		"Read(**/*.pem)",
		"Edit(**/*.pem)",
		"Read(**/*.key)",
		"Edit(**/*.key)",
		"Read(**/secrets/*)",
		"Edit(**/secrets/*)",
	}
	// Home rules written relative to the working directory by earlier
	// releases, each with its home-anchored replacement.
	contractStale = [][2]string{
		{"Read(.ssh/*)", "Read(~/.ssh/**)"},
		{"Edit(.ssh/*)", "Edit(~/.ssh/**)"},
		{"Read(.credentials/*)", "Read(~/.credentials/**)"},
		{"Edit(.credentials/*)", "Edit(~/.credentials/**)"},
		{"Read(Library/Keychains/*)", "Read(~/Library/Keychains/**)"},
		{"Edit(Library/Keychains/*)", "Edit(~/Library/Keychains/**)"},
		{"Read(.aws/credentials)", "Read(~/.aws/credentials)"},
		{"Edit(.aws/credentials)", "Edit(~/.aws/credentials)"},
		{"Read(.config/gh/hosts.yml)", "Read(~/.config/gh/hosts.yml)"},
		{"Edit(.config/gh/hosts.yml)", "Edit(~/.config/gh/hosts.yml)"},
	}
)

type contractOther struct{ settings string }

func (a contractOther) Agent() model.AgentID    { return "other-agent" }
func (a contractOther) Tier() model.SupportTier { return model.TierFull }
func (a contractOther) Detect(context.Context, string) (bool, string, string, bool, error) {
	return false, "", "", false, nil
}
func (a contractOther) InstallCommand(system.PlatformProfile) ([][]string, error) { return nil, nil }
func (a contractOther) GlobalConfigDir(string) string                             { return "" }
func (a contractOther) SystemPromptDir(string) string                             { return "" }
func (a contractOther) SystemPromptFile(string) string                            { return "" }
func (a contractOther) SkillsDir(string) string                                   { return "" }
func (a contractOther) SettingsPath(home string) string                           { return filepath.Join(home, a.settings) }
func (a contractOther) SystemPromptStrategy() model.SystemPromptStrategy {
	return model.StrategyMarkdownSections
}
func (a contractOther) MCPStrategy() model.MCPStrategy      { return model.StrategySeparateMCPFiles }
func (a contractOther) MCPConfigPath(string, string) string { return "" }
func (a contractOther) SupportsOutputStyles() bool          { return false }
func (a contractOther) OutputStyleDir(string) string        { return "" }
func (a contractOther) SupportsSlashCommands() bool         { return false }
func (a contractOther) CommandsDir(string) string           { return "" }
func (a contractOther) SupportsSubAgents() bool             { return false }
func (a contractOther) SubAgentsDir(string) string          { return "" }
func (a contractOther) EmbeddedSubAgentsDir() string        { return "" }
func (a contractOther) SupportsSkills() bool                { return false }
func (a contractOther) SupportsSystemPrompt() bool          { return false }
func (a contractOther) SupportsMCP() bool                   { return false }

func contractClaude() agents.Adapter { return claude.NewAdapter() }

func contractHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	return home
}

func contractSettings(home string) string { return filepath.Join(home, ".claude", "settings.json") }

func contractRead(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}

func contractSeed(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func contractJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func contractList(indent string, items []string) string {
	var b strings.Builder
	b.WriteString("[\n")
	for i, item := range items {
		b.WriteString(indent + "  \"" + item + "\"")
		if i < len(items)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString(indent + "]")
	return b.String()
}

// contractFresh is the exact document a fresh install writes.
func contractFresh() string {
	return "{\n  \"permissions\": {\n    \"ask\": " + contractList("    ", contractAsk) +
		",\n    \"defaultMode\": \"auto\",\n    \"deny\": " + contractList("    ", contractDeny) + "\n  }\n}\n"
}

// contractInject seeds the Claude settings file, injects twice, checks the
// second run is a byte-identical no-op and returns the decoded document.
func contractInject(t *testing.T, seed string) (doc map[string]any, perms map[string]any, first permissions.InjectionResult) {
	t.Helper()
	home := contractHome(t)
	path := contractSettings(home)
	contractSeed(t, path, seed, 0o644)
	first, err := permissions.Inject(home, contractClaude())
	if err != nil {
		t.Fatalf("Inject: %v", err)
	}
	if !reflect.DeepEqual(first.Files, []string{path}) {
		t.Fatalf("Files = %q, want [%q]", first.Files, path)
	}
	after := contractRead(t, path)
	if first.Changed != (after != seed) {
		t.Fatalf("Changed = %v but content changed = %v", first.Changed, after != seed)
	}
	second, err := permissions.Inject(home, contractClaude())
	if err != nil {
		t.Fatalf("second Inject: %v", err)
	}
	if second.Changed || contractRead(t, path) != after {
		t.Fatalf("second run is not a no-op:\nfirst:\n%s\nsecond:\n%s", after, contractRead(t, path))
	}
	if err := json.Unmarshal([]byte(after), &doc); err != nil {
		t.Fatalf("result is not strict JSON: %v\n%s", err, after)
	}
	perms, _ = doc["permissions"].(map[string]any)
	return doc, perms, first
}

func contractStrings(t *testing.T, v any) []string {
	t.Helper()
	list, ok := v.([]any)
	if !ok {
		t.Fatalf("value %#v is not a list", v)
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		s, ok := item.(string)
		if !ok {
			t.Fatalf("list item %#v is not a string", item)
		}
		out = append(out, s)
	}
	return out
}

func contractEqual(t *testing.T, what string, got, want []string) {
	t.Helper()
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s =\n%q\nwant\n%q", what, got, want)
	}
}

func TestContractTargetPath(t *testing.T) {
	home := contractHome(t)
	if got, want := permissions.TargetPath(home, contractClaude()), contractSettings(home); got != want {
		t.Fatalf("TargetPath(claude) = %q, want %q", got, want)
	}
	if got := permissions.TargetPath(home, contractOther{settings: "settings.json"}); got != "" {
		t.Fatalf("TargetPath(other) = %q, want empty", got)
	}
}

func TestContractFreshInstallWritesExactDocument(t *testing.T) {
	home := contractHome(t)
	path := contractSettings(home)
	res, err := permissions.Inject(home, contractClaude())
	if err != nil {
		t.Fatal(err)
	}
	if !res.Changed || res.Warnings != nil || !reflect.DeepEqual(res.Files, []string{path}) {
		t.Fatalf("result = %+v", res)
	}
	if got := contractRead(t, path); got != contractFresh() {
		t.Fatalf("settings =\n%s\nwant\n%s", got, contractFresh())
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("mode = %v, %v; want 0644", info.Mode().Perm(), err)
	}
	again, err := permissions.Inject(home, contractClaude())
	if err != nil || again.Changed || again.Warnings != nil || !reflect.DeepEqual(again.Files, []string{path}) {
		t.Fatalf("second run = %+v, %v", again, err)
	}

	for _, seed := range []string{"", "  \n", "{}", "{}\n"} {
		_, perms, first := contractInject(t, seed)
		if !first.Changed || first.Warnings != nil {
			t.Fatalf("seed %q: result = %+v", seed, first)
		}
		contractEqual(t, "ask", contractStrings(t, perms["ask"]), contractAsk)
		contractEqual(t, "deny", contractStrings(t, perms["deny"]), contractDeny)
	}
}

func TestContractNoTargetAndUnsupportedAgentAreNoOps(t *testing.T) {
	home := contractHome(t)
	other := contractOther{settings: "settings.json"}
	for name, call := range map[string]func() (permissions.InjectionResult, error){
		"Inject(other)": func() (permissions.InjectionResult, error) { return permissions.Inject(home, other) },
		"InjectAtPath(other)": func() (permissions.InjectionResult, error) {
			return permissions.InjectAtPath(filepath.Join(home, "x.json"), other)
		},
		"InjectAtPath(empty)":    func() (permissions.InjectionResult, error) { return permissions.InjectAtPath("", contractClaude()) },
		"InjectAtPath(empty, o)": func() (permissions.InjectionResult, error) { return permissions.InjectAtPath("", other) },
	} {
		res, err := call()
		if err != nil || res.Changed || res.Files != nil || res.Warnings != nil {
			t.Fatalf("%s = %+v, %v; want zero result", name, res, err)
		}
	}
	entries, err := os.ReadDir(home)
	if err != nil || len(entries) != 0 {
		t.Fatalf("home has %d entries (err %v), want none", len(entries), err)
	}
}

func TestContractInjectAtPathWritesCallerSelectedFile(t *testing.T) {
	home := contractHome(t)
	path := filepath.Join(home, "deep", "er", "custom.jsonc")
	res, err := permissions.InjectAtPath(path, contractClaude())
	if err != nil {
		t.Fatal(err)
	}
	if !res.Changed || !reflect.DeepEqual(res.Files, []string{path}) {
		t.Fatalf("result = %+v", res)
	}
	if got := contractRead(t, path); got != contractFresh() {
		t.Fatalf("settings =\n%s", got)
	}
	if _, err := os.Stat(contractSettings(home)); !os.IsNotExist(err) {
		t.Fatalf("the adapter's own settings path was touched: %v", err)
	}
}

func TestContractDefaultModeOwnership(t *testing.T) {
	cases := []struct {
		name, seed string
		want       any
	}{
		{"missing permissions", `{"model":"opus"}`, "auto"},
		{"missing key", `{"permissions":{"allow":["Read(a)"]}}`, "auto"},
		{"legacy value", `{"permissions":{"defaultMode":"bypassPermissions"}}`, "auto"},
		{"legacy value next to lists", `{"permissions":{"defaultMode":"bypassPermissions","deny":[],"ask":[]}}`, "auto"},
		{"missing key next to lists", `{"permissions":{"deny":[],"ask":[]}}`, "auto"},
		{"hand-set plan", `{"permissions":{"defaultMode":"plan"}}`, "plan"},
		{"hand-set default", `{"permissions":{"defaultMode":"default","deny":["X"]}}`, "default"},
		{"already auto", `{"permissions":{"defaultMode":"auto"}}`, "auto"},
		{"case differs from legacy", `{"permissions":{"defaultMode":"BypassPermissions"}}`, "BypassPermissions"},
		{"null", `{"permissions":{"defaultMode":null}}`, nil},
		{"non-string", `{"permissions":{"defaultMode":7}}`, float64(7)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, perms, _ := contractInject(t, tc.seed)
			got, present := perms["defaultMode"]
			if !present || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("defaultMode = %#v (present %v), want %#v", got, present, tc.want)
			}
		})
	}
}

func TestContractOtherSettingsSurvive(t *testing.T) {
	doc, perms, res := contractInject(t, `{"model":"opus","permissions":{"allow":["Read(public.txt)"],"additionalDirectories":["/x"]},"hooks":{"a":[1,2.50]}}`)
	if res.Warnings != nil {
		t.Fatalf("Warnings = %q", res.Warnings)
	}
	if doc["model"] != "opus" || !reflect.DeepEqual(doc["hooks"], map[string]any{"a": []any{float64(1), 2.5}}) {
		t.Fatalf("unrelated members changed: %#v", doc)
	}
	contractEqual(t, "allow", contractStrings(t, perms["allow"]), []string{"Read(public.txt)"})
	contractEqual(t, "additionalDirectories", contractStrings(t, perms["additionalDirectories"]), []string{"/x"})
	contractEqual(t, "ask", contractStrings(t, perms["ask"]), contractAsk)
	contractEqual(t, "deny", contractStrings(t, perms["deny"]), contractDeny)
	if perms["defaultMode"] != "auto" {
		t.Fatalf("defaultMode = %v", perms["defaultMode"])
	}
}

func TestContractExistingListsBelongToTheUser(t *testing.T) {
	cases := []struct {
		name, seed         string
		wantDeny, wantAsk  []string
		denyRaw, askRaw    any
		checkRaw, checkAsk bool
	}{
		{name: "deny only", seed: `{"permissions":{"deny":["Read(mine)"]}}`, wantDeny: []string{"Read(mine)"}, wantAsk: contractAsk},
		{name: "ask only", seed: `{"permissions":{"ask":["Read(mine)"]}}`, wantDeny: contractDeny, wantAsk: []string{"Read(mine)"}},
		{name: "both", seed: `{"permissions":{"deny":["B","A","B"],"ask":["Z","Y"]}}`, wantDeny: []string{"B", "A", "B"}, wantAsk: []string{"Z", "Y"}},
		{name: "explicit empty lists", seed: `{"permissions":{"deny":[],"ask":[]}}`, wantDeny: []string{}, wantAsk: []string{}},
		{name: "empty deny seeds ask", seed: `{"permissions":{"deny":[]}}`, wantDeny: []string{}, wantAsk: contractAsk},
		{name: "empty ask seeds deny", seed: `{"permissions":{"ask":[]}}`, wantDeny: contractDeny, wantAsk: []string{}},
		{name: "a default ask rule kept in deny on purpose", seed: `{"permissions":{"deny":["Read(.env)"],"ask":[]}}`, wantDeny: []string{"Read(.env)"}, wantAsk: []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, perms, res := contractInject(t, tc.seed)
			if res.Warnings != nil {
				t.Fatalf("Warnings = %q", res.Warnings)
			}
			contractEqual(t, "deny", contractStrings(t, perms["deny"]), tc.wantDeny)
			contractEqual(t, "ask", contractStrings(t, perms["ask"]), tc.wantAsk)
			if _, ok := perms["deny"].([]any); !ok {
				t.Fatalf("deny = %#v, want a JSON list", perms["deny"])
			}
			if _, ok := perms["ask"].([]any); !ok {
				t.Fatalf("ask = %#v, want a JSON list", perms["ask"])
			}
		})
	}
}

func TestContractNonListMembersAreLeftAlone(t *testing.T) {
	t.Run("string deny, ask seeded", func(t *testing.T) {
		_, perms, _ := contractInject(t, `{"permissions":{"deny":"nope"}}`)
		if perms["deny"] != "nope" {
			t.Fatalf("deny = %#v", perms["deny"])
		}
		contractEqual(t, "ask", contractStrings(t, perms["ask"]), contractAsk)
	})
	t.Run("null ask, deny seeded", func(t *testing.T) {
		_, perms, _ := contractInject(t, `{"permissions":{"ask":null}}`)
		if v, present := perms["ask"]; !present || v != nil {
			t.Fatalf("ask = %#v (present %v), want null", v, present)
		}
		contractEqual(t, "deny", contractStrings(t, perms["deny"]), contractDeny)
	})
	t.Run("non-string entries survive", func(t *testing.T) {
		_, perms, _ := contractInject(t, `{"permissions":{"deny":[1,"Read(.ssh/*)",{"a":true},null]}}`)
		want := []any{float64(1), "Read(~/.ssh/**)", map[string]any{"a": true}, nil}
		if !reflect.DeepEqual(perms["deny"], want) {
			t.Fatalf("deny = %#v, want %#v", perms["deny"], want)
		}
	})
	t.Run("permissions is not an object", func(t *testing.T) {
		_, perms, _ := contractInject(t, `{"permissions":"all"}`)
		contractEqual(t, "ask", contractStrings(t, perms["ask"]), contractAsk)
		contractEqual(t, "deny", contractStrings(t, perms["deny"]), contractDeny)
		if perms["defaultMode"] != "auto" {
			t.Fatalf("defaultMode = %v", perms["defaultMode"])
		}
	})
}

func TestContractStaleDenyRulesAreAnchoredInPlace(t *testing.T) {
	t.Run("every stale rule", func(t *testing.T) {
		var seed, want []string
		seed = append(seed, "First")
		want = append(want, "First")
		for _, pair := range contractStale {
			seed = append(seed, pair[0])
			want = append(want, pair[1])
		}
		seed = append(seed, "Last")
		want = append(want, "Last")
		_, perms, _ := contractInject(t, `{"permissions":{"ask":[],"deny":`+contractJSON(t, seed)+`}}`)
		contractEqual(t, "deny", contractStrings(t, perms["deny"]), want)
		contractEqual(t, "ask", contractStrings(t, perms["ask"]), nil)
	})
	t.Run("anchored twin after the stale rule", func(t *testing.T) {
		_, perms, _ := contractInject(t, `{"permissions":{"deny":["A","Read(.ssh/*)","B","Read(~/.ssh/**)","C"]}}`)
		contractEqual(t, "deny", contractStrings(t, perms["deny"]), []string{"A", "B", "Read(~/.ssh/**)", "C"})
	})
	t.Run("anchored twin before the stale rule", func(t *testing.T) {
		_, perms, _ := contractInject(t, `{"permissions":{"deny":["Read(~/.ssh/**)","A","Read(.ssh/*)"]}}`)
		contractEqual(t, "deny", contractStrings(t, perms["deny"]), []string{"Read(~/.ssh/**)", "A"})
	})
	t.Run("stale rule listed twice", func(t *testing.T) {
		_, perms, _ := contractInject(t, `{"permissions":{"deny":["Edit(.aws/credentials)","A","Edit(.aws/credentials)"]}}`)
		contractEqual(t, "deny", contractStrings(t, perms["deny"]), []string{"Edit(~/.aws/credentials)", "A"})
	})
	t.Run("ask is never anchored", func(t *testing.T) {
		_, perms, _ := contractInject(t, `{"permissions":{"ask":["Read(.ssh/*)"]}}`)
		contractEqual(t, "ask", contractStrings(t, perms["ask"]), []string{"Read(.ssh/*)"})
	})
	t.Run("near misses are not stale", func(t *testing.T) {
		seed := []string{"Read(.ssh/**)", "read(.ssh/*)", "Write(.ssh/*)", " Read(.ssh/*)"}
		_, perms, _ := contractInject(t, `{"permissions":{"deny":`+contractJSON(t, seed)+`}}`)
		contractEqual(t, "deny", contractStrings(t, perms["deny"]), seed)
	})
}

func TestContractLegacyDenyDefaultsMoveToAsk(t *testing.T) {
	legacy := func(extra ...string) []string {
		out := append([]string{}, contractDeny...)
		out = append(out, contractAsk...)
		return append(out, extra...)
	}

	t.Run("ask absent: default ask list is seeded", func(t *testing.T) {
		_, perms, _ := contractInject(t, `{"permissions":{"defaultMode":"bypassPermissions","deny":`+contractJSON(t, legacy("Read(~/private/**)"))+`}}`)
		contractEqual(t, "deny", contractStrings(t, perms["deny"]), append(append([]string{}, contractDeny...), "Read(~/private/**)"))
		contractEqual(t, "ask", contractStrings(t, perms["ask"]), contractAsk)
		if perms["defaultMode"] != "auto" {
			t.Fatalf("defaultMode = %v", perms["defaultMode"])
		}
	})

	t.Run("ask present: only missing moved rules are appended, in deny order", func(t *testing.T) {
		deny := []string{"Keep(1)"}
		for i := len(contractAsk) - 1; i >= 0; i-- {
			deny = append(deny, contractAsk[i])
		}
		deny = append(deny, "Keep(2)")
		_, perms, _ := contractInject(t, `{"permissions":{"ask":["Mine","Read(.env)"],"deny":`+contractJSON(t, deny)+`}}`)
		contractEqual(t, "deny", contractStrings(t, perms["deny"]), []string{"Keep(1)", "Keep(2)"})
		want := []string{"Mine", "Read(.env)"}
		for i := len(contractAsk) - 1; i >= 0; i-- {
			if contractAsk[i] != "Read(.env)" {
				want = append(want, contractAsk[i])
			}
		}
		contractEqual(t, "ask", contractStrings(t, perms["ask"]), want)
	})

	t.Run("stale spellings count once anchored", func(t *testing.T) {
		anchored := map[string]string{}
		for _, pair := range contractStale {
			anchored[pair[1]] = pair[0]
		}
		var deny, moved []string
		for _, rule := range contractAsk {
			moved = append(moved, rule)
			if stale, ok := anchored[rule]; ok {
				rule = stale
			}
			deny = append(deny, rule)
		}
		_, perms, _ := contractInject(t, `{"permissions":{"ask":[],"deny":`+contractJSON(t, deny)+`}}`)
		contractEqual(t, "deny", contractStrings(t, perms["deny"]), nil)
		if _, ok := perms["deny"].([]any); !ok {
			t.Fatalf("deny = %#v, want an empty JSON list", perms["deny"])
		}
		contractEqual(t, "ask", contractStrings(t, perms["ask"]), moved)
	})

	t.Run("one default missing: nothing moves", func(t *testing.T) {
		deny := append([]string{}, contractAsk[1:]...)
		_, perms, _ := contractInject(t, `{"permissions":{"ask":["Mine"],"deny":`+contractJSON(t, deny)+`}}`)
		contractEqual(t, "deny", contractStrings(t, perms["deny"]), deny)
		contractEqual(t, "ask", contractStrings(t, perms["ask"]), []string{"Mine"})
	})

	t.Run("a default listed twice in deny is appended twice", func(t *testing.T) {
		deny := append(append([]string{}, contractAsk...), contractAsk[0])
		_, perms, _ := contractInject(t, `{"permissions":{"ask":[],"deny":`+contractJSON(t, deny)+`}}`)
		contractEqual(t, "deny", contractStrings(t, perms["deny"]), nil)
		contractEqual(t, "ask", contractStrings(t, perms["ask"]), deny)
	})

	// Pinned as-is: with a non-list ask member the moved rules are dropped
	// from deny and land nowhere.
	t.Run("non-list ask loses the moved rules", func(t *testing.T) {
		_, perms, _ := contractInject(t, `{"permissions":{"ask":"later","deny":`+contractJSON(t, legacy())+`}}`)
		contractEqual(t, "deny", contractStrings(t, perms["deny"]), contractDeny)
		if perms["ask"] != "later" {
			t.Fatalf("ask = %#v", perms["ask"])
		}
	})
}

func TestContractCommentsAndLayoutOutsidePermissionsSurvive(t *testing.T) {
	home := contractHome(t)
	path := contractSettings(home)
	seed := "// top\n{\n\t\"zeta\": 1, // why\n\t\"permissions\": {\"allow\": [\"Read(a)\"], \"defaultMode\": \"plan\"},\n\t/* block */ \"alpha\": [1,\n\t\t2]\n}\n"
	contractSeed(t, path, seed, 0o600)
	res, err := permissions.Inject(home, contractClaude())
	if err != nil {
		t.Fatal(err)
	}
	if !res.Changed || res.Warnings != nil {
		t.Fatalf("result = %+v", res)
	}
	got := contractRead(t, path)
	start := strings.Index(got, "\"permissions\": {")
	if start < 0 {
		t.Fatalf("permissions member missing:\n%s", got)
	}
	head, tail := "// top\n{\n\t\"zeta\": 1, // why\n\t", ",\n\t/* block */ \"alpha\": [1,\n\t\t2]\n}\n"
	if !strings.HasPrefix(got, head) || !strings.HasSuffix(got, tail) {
		t.Fatalf("bytes outside the permissions member changed:\n%s", got)
	}
	value := got[len(head)+len("\"permissions\": ") : len(got)-len(tail)]
	wantValue := "{\n\t  \"allow\": [\n\t    \"Read(a)\"\n\t  ],\n\t  \"ask\": " + contractList("\t  ", contractAsk) +
		",\n\t  \"defaultMode\": \"plan\",\n\t  \"deny\": " + contractList("\t  ", contractDeny) + "\n\t}"
	if value != wantValue {
		t.Fatalf("permissions value =\n%s\nwant\n%s", value, wantValue)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, %v; want 0600 preserved", info.Mode().Perm(), err)
	}
	again, err := permissions.Inject(home, contractClaude())
	if err != nil || again.Changed || contractRead(t, path) != got {
		t.Fatalf("second run = %+v, %v", again, err)
	}
}

func TestContractFallbackWarnsAndNormalizes(t *testing.T) {
	const suffix = "); the file was normalized to strict JSON"
	cases := []struct {
		name, seed, cause string
		check             func(t *testing.T, got string)
	}{
		{
			name:  "comment inside permissions",
			seed:  "{\n  // top\n  \"model\": \"opus\",\n  \"permissions\": {\n    // mine\n    \"allow\": [\"Read(a)\"]\n  }\n}\n",
			cause: "refuse to rewrite JSONC \"permissions\" with nested comments; move comments outside this value before retrying",
			check: func(t *testing.T, got string) {
				if strings.Contains(got, "//") || !strings.Contains(got, "\"model\": \"opus\"") || !strings.Contains(got, "\"Read(a)\"") {
					t.Fatalf("normalized document =\n%s", got)
				}
			},
		},
		{
			name:  "duplicate keys",
			seed:  "{\"a\":1,\"a\":2}\n",
			cause: "refuse to merge JSONC settings; resolve duplicate keys and retry: duplicate JSON key \"a\"",
			check: func(t *testing.T, got string) {
				if !strings.HasPrefix(got, "{\n  \"a\": 2,\n  \"permissions\": {\n") {
					t.Fatalf("normalized document =\n%s", got)
				}
			},
		},
		{
			name:  "unparseable document is replaced by the defaults",
			seed:  "{not json\n",
			cause: "refuse to merge JSONC settings; resolve duplicate keys and retry: invalid character",
			check: func(t *testing.T, got string) {
				if got != contractFresh() {
					t.Fatalf("document =\n%s", got)
				}
			},
		},
		{
			name:  "non-object root is replaced by the defaults",
			seed:  "[1, 2]\n",
			cause: "refuse to merge malformed jsonc: ",
			check: func(t *testing.T, got string) {
				if got != contractFresh() {
					t.Fatalf("document =\n%s", got)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			home := contractHome(t)
			path := contractSettings(home)
			contractSeed(t, path, tc.seed, 0o644)
			res, err := permissions.Inject(home, contractClaude())
			if err != nil {
				t.Fatal(err)
			}
			prefix := "comments in " + path + " could not be preserved (" + tc.cause
			if len(res.Warnings) != 1 || !strings.HasPrefix(res.Warnings[0], prefix) || !strings.HasSuffix(res.Warnings[0], suffix) {
				t.Fatalf("Warnings = %q, want one starting with %q", res.Warnings, prefix)
			}
			if !res.Changed {
				t.Fatal("Changed = false")
			}
			got := contractRead(t, path)
			tc.check(t, got)
			again, err := permissions.Inject(home, contractClaude())
			if err != nil || again.Changed || again.Warnings != nil {
				t.Fatalf("second run = %+v, %v; want a clean no-op", again, err)
			}
		})
	}
}

func TestContractMalformedJSONCPathFails(t *testing.T) {
	home := contractHome(t)
	path := filepath.Join(home, "settings.jsonc")
	contractSeed(t, path, "{not json\n", 0o644)
	res, err := permissions.InjectAtPath(path, contractClaude())
	if err == nil || !strings.HasPrefix(err.Error(), "refuse to merge JSONC settings; resolve duplicate keys and retry: ") {
		t.Fatalf("error = %v", err)
	}
	if res.Changed || res.Files != nil || res.Warnings != nil {
		t.Fatalf("result = %+v, want zero value", res)
	}
	if got := contractRead(t, path); got != "{not json\n" {
		t.Fatalf("settings = %q, want untouched", got)
	}
}

func TestContractFailuresLeaveSettingsUnchanged(t *testing.T) {
	t.Run("symlinked settings", func(t *testing.T) {
		home := contractHome(t)
		path := contractSettings(home)
		target := filepath.Join(home, "dotfiles", "settings.json")
		contractSeed(t, target, "{\"model\":\"opus\"}\n", 0o644)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		res, err := permissions.Inject(home, contractClaude())
		want := "read existing file \"" + path + "\": refusing to read symlink \"" + path + "\""
		if err == nil || err.Error() != want {
			t.Fatalf("error = %v, want %q", err, want)
		}
		if res.Changed || res.Files != nil || res.Warnings != nil {
			t.Fatalf("result = %+v, want zero value", res)
		}
		if got := contractRead(t, target); got != "{\"model\":\"opus\"}\n" {
			t.Fatalf("target changed: %q", got)
		}
		if link, err := os.Readlink(path); err != nil || link != target {
			t.Fatalf("symlink changed: %q, %v", link, err)
		}
	})

	t.Run("settings path is a directory", func(t *testing.T) {
		home := contractHome(t)
		path := contractSettings(home)
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		res, err := permissions.Inject(home, contractClaude())
		if err == nil || !strings.HasPrefix(err.Error(), "read json file \""+path+"\": ") {
			t.Fatalf("error = %v, want read json file prefix", err)
		}
		if res.Changed || res.Files != nil {
			t.Fatalf("result = %+v, want zero value", res)
		}
	})

	t.Run("unreadable settings", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root reads any file")
		}
		home := contractHome(t)
		path := contractSettings(home)
		contractSeed(t, path, "{}\n", 0o000)
		t.Cleanup(func() { _ = os.Chmod(path, 0o600) })
		_, err := permissions.Inject(home, contractClaude())
		if err == nil || !strings.HasPrefix(err.Error(), "read json file \""+path+"\": ") || !errors.Is(err, fs.ErrPermission) {
			t.Fatalf("error = %v, want a wrapped permission error", err)
		}
		if info, statErr := os.Stat(path); statErr != nil || info.Mode().Perm() != 0 {
			t.Fatalf("mode changed: %v, %v", info.Mode().Perm(), statErr)
		}
	})
}

func TestContractBOMIsKept(t *testing.T) {
	home := contractHome(t)
	path := contractSettings(home)
	contractSeed(t, path, "\xEF\xBB\xBF{\"model\":\"opus\"}\n", 0o644)
	if _, err := permissions.Inject(home, contractClaude()); err != nil {
		t.Fatal(err)
	}
	got := contractRead(t, path)
	if !strings.HasPrefix(got, "\xEF\xBB\xBF{\"model\":\"opus\",\n  \"permissions\": {") {
		t.Fatalf("document = %q", got)
	}
}

// Pinned as-is: a document whose lists and mode are all the user's is still
// re-rendered once, because the user's lists travel through the merge.
func TestContractUserOwnedPermissionsAreReRenderedOnce(t *testing.T) {
	home := contractHome(t)
	path := contractSettings(home)
	contractSeed(t, path, `{"permissions":{"deny":["X"],"ask":["Y"],"defaultMode":"plan"},"z":1}`, 0o644)
	res, err := permissions.Inject(home, contractClaude())
	if err != nil {
		t.Fatal(err)
	}
	want := "{\"permissions\":{\n  \"ask\": [\n    \"Y\"\n  ],\n  \"defaultMode\": \"plan\",\n  \"deny\": [\n    \"X\"\n  ]\n},\"z\":1}\n"
	if got := contractRead(t, path); got != want || !res.Changed || res.Warnings != nil {
		t.Fatalf("result = %+v, document = %q, want %q", res, got, want)
	}
	again, err := permissions.Inject(home, contractClaude())
	if err != nil || again.Changed {
		t.Fatalf("second run = %+v, %v", again, err)
	}
}
