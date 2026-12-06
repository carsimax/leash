package communitytool

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// The contract tests live in the internal package because the installer can
// only be kept away from real binaries through the package-level variables
// codeGraphInstalledVersion, codeGraphPackageLookPath and
// codeGraphPnpmGlobalBin.

const (
	contractCLIPath        = "/opt/fake/bin/codegraph"
	contractWiredConfig    = `{"mcpServers":{"codegraph":{"command":"codegraph","args":["serve","--mcp"]}}}`
	contractPkgInstall     = "npm install -g @colbymchenry/codegraph@latest"
	contractTargetInstall  = "codegraph install --target claude --location global --yes"
	contractBlindInstall   = "codegraph install --yes"
	contractMsgNoChange    = "CodeGraph is already available and configured for all detected supported agents. No changes were needed."
	contractMsgGuidance    = "CodeGraph is already available and MCP-configured. Agent guidance was updated so enabled agents lazily initialize project indexes when needed."
	contractMsgInstalled   = "CodeGraph CLI was installed and supported agents were connected. Project indexes will be created automatically when an enabled agent opens inside a project."
	contractFollowUp       = "CodeGraph markers can vary by upstream version; detection currently checks conservative MCP entries and instruction markers containing codegraph."
	contractReasonAbsent   = "agent config directory was not detected"
	contractReasonNoGuide  = "detected agent but no CodeGraph guidance marker was found in the system prompt file"
	contractReasonNoWiring = "found CodeGraph guidance but no effective MCP/tool wiring"
	contractReasonBoth     = "found CodeGraph guidance and MCP/tool wiring"
)

type contractEnv struct {
	home, claudeDir, prompt, rule, userConfig string
}

func contractNewEnv(t *testing.T, withClaudeDir bool) contractEnv {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	env := contractEnv{
		home:       home,
		claudeDir:  filepath.Join(home, ".claude"),
		prompt:     filepath.Join(home, ".claude", "CLAUDE.md"),
		rule:       filepath.Join(home, ".claude", "rules", "lsh-codegraph.md"),
		userConfig: filepath.Join(home, ".claude.json"),
	}
	if withClaudeDir {
		if err := os.MkdirAll(env.claudeDir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return env
}

func contractWrite(t *testing.T, path, content string, mode os.FileMode) {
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

func contractReadFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func contractAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("%s exists (err=%v), want it absent", path, err)
	}
}

func contractVersion(t *testing.T, version string, ok bool) *[]string {
	t.Helper()
	probed := []string{}
	previous := codeGraphInstalledVersion
	codeGraphInstalledVersion = func(path string) (string, bool) {
		probed = append(probed, path)
		return version, ok
	}
	t.Cleanup(func() { codeGraphInstalledVersion = previous })
	return &probed
}

func contractPackageManagers(t *testing.T, available ...string) {
	t.Helper()
	previous := codeGraphPackageLookPath
	codeGraphPackageLookPath = func(name string) (string, error) {
		for _, candidate := range available {
			if candidate == name {
				return "/fake/" + name, nil
			}
		}
		return "", errors.New("not found")
	}
	t.Cleanup(func() { codeGraphPackageLookPath = previous })
}

func contractPnpmBin(t *testing.T, dir string, err error) {
	t.Helper()
	previous := codeGraphPnpmGlobalBin
	codeGraphPnpmGlobalBin = func() (string, error) { return dir, err }
	t.Cleanup(func() { codeGraphPnpmGlobalBin = previous })
}

func contractDetector(found map[string]string) Detector {
	return DetectorFunc(func(name string) (string, error) {
		if path, ok := found[name]; ok {
			return path, nil
		}
		return "", errors.New("not found")
	})
}

var contractCLIPresent = contractDetector(map[string]string{"codegraph": contractCLIPath})
var contractCLIAbsent = contractDetector(nil)

// contractRunner records commands and lets a test react to each one.
type contractRunner struct {
	commands []string
	onRun    func(command string) error
}

func (r *contractRunner) Run(name string, args ...string) error {
	command := strings.Join(append([]string{name}, args...), " ")
	r.commands = append(r.commands, command)
	if r.onRun != nil {
		return r.onRun(command)
	}
	return nil
}

func contractClaudeStatus(t *testing.T, status Status) AgentStatus {
	t.Helper()
	if len(status.Agents) != 1 || status.Agents[0].Agent != model.AgentClaudeCode {
		t.Fatalf("Agents = %+v, want exactly the Claude Code entry", status.Agents)
	}
	return status.Agents[0]
}

func contractLastAction(t *testing.T, result Result) string {
	t.Helper()
	if len(result.ManualActions) == 0 {
		t.Fatal("no manual actions")
	}
	return result.ManualActions[len(result.ManualActions)-1]
}

// --- definitions, constants, command lists ---

func TestContractDefinitionAndConstants(t *testing.T) {
	def, ok := DefinitionFor(model.CommunityToolCodeGraph)
	want := Definition{
		ID:          "codegraph",
		Name:        "CodeGraph",
		PackageName: "@colbymchenry/codegraph@latest",
		CommandName: "codegraph",
		RepoURL:     "https://github.com/colbymchenry/codegraph",
		Description: "Code graph indexing and MCP wiring for supported coding agents",
	}
	if !ok || def != want {
		t.Fatalf("DefinitionFor = %+v, %v", def, ok)
	}
	if def, ok := DefinitionFor("nope"); ok || def != (Definition{}) {
		t.Fatalf("DefinitionFor(unknown) = %+v, %v", def, ok)
	}
	if def, ok := DefinitionFor(""); ok || def != (Definition{}) {
		t.Fatalf("DefinitionFor(\"\") = %+v, %v", def, ok)
	}
	values := [][2]string{
		{string(AvailabilityAvailable), "available"},
		{string(AvailabilityMissing), "missing"},
		{string(AgentStatusUnavailable), "unavailable"},
		{string(AgentStatusConfigured), "configured"},
		{string(AgentStatusMissing), "missing"},
		{string(AgentStatusPending), "pending"},
	}
	for _, pair := range values {
		if pair[0] != pair[1] {
			t.Errorf("constant = %q, want %q", pair[0], pair[1])
		}
	}
	if codeGraphUpstreamVersion != "1.4.1" {
		t.Fatalf("codeGraphUpstreamVersion = %q", codeGraphUpstreamVersion)
	}
}

func TestContractFuncAdapters(t *testing.T) {
	path, err := DetectorFunc(func(name string) (string, error) { return "/x/" + name, nil }).LookPath("tool")
	if path != "/x/tool" || err != nil {
		t.Fatalf("DetectorFunc.LookPath = %q, %v", path, err)
	}
	var got []string
	sentinel := errors.New("boom")
	err = RunnerFunc(func(name string, args ...string) error {
		got = append([]string{name}, args...)
		return sentinel
	}).Run("a", "b", "c")
	if err != sentinel || !reflect.DeepEqual(got, []string{"a", "b", "c"}) {
		t.Fatalf("RunnerFunc.Run = %v, %v", got, err)
	}
}

func TestContractCommandLists(t *testing.T) {
	npm := []string{"npm", "install", "-g", "@colbymchenry/codegraph@latest"}
	pnpm := []string{"pnpm", "add", "-g", "@colbymchenry/codegraph@latest"}
	blind := []string{"codegraph", "install", "--yes"}

	if got := CodeGraphCommands(); !reflect.DeepEqual(got, [][]string{npm, blind}) {
		t.Fatalf("CodeGraphCommands = %v", got)
	}

	got, err := CodeGraphCommandsForDetector(contractDetector(map[string]string{"npm": "/n", "pnpm": "/p"}))
	if err != nil || !reflect.DeepEqual(got, [][]string{npm, blind}) {
		t.Fatalf("both managers = %v, %v; want npm preferred", got, err)
	}

	contractPnpmBin(t, "/pnpm/bin", nil)
	got, err = CodeGraphCommandsForDetector(contractDetector(map[string]string{"pnpm": "/p"}))
	if err != nil || !reflect.DeepEqual(got, [][]string{pnpm, blind}) {
		t.Fatalf("pnpm only = %v, %v", got, err)
	}

	got, err = CodeGraphCommandsForDetectorAndTargets(contractDetector(map[string]string{"npm": "/n"}), []string{"claude", "other"})
	want := [][]string{npm, {"codegraph", "install", "--target", "claude,other", "--location", "global", "--yes"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("with targets = %v, %v", got, err)
	}
	got, err = CodeGraphCommandsForDetectorAndTargets(contractDetector(map[string]string{"npm": "/n"}), []string{})
	if err != nil || !reflect.DeepEqual(got, [][]string{npm, blind}) {
		t.Fatalf("empty targets = %v, %v", got, err)
	}
}

func TestContractCommandListErrors(t *testing.T) {
	got, err := CodeGraphCommandsForDetector(contractCLIAbsent)
	if got != nil || err == nil || err.Error() != "CodeGraph installation requires either `npm` or `pnpm` in PATH" {
		t.Fatalf("no manager = %v, %v", got, err)
	}

	cause := errors.New("pnpm global binary directory is not usable: ERR_PNPM_NO_GLOBAL_BIN_DIR")
	contractPnpmBin(t, "", cause)
	got, err = CodeGraphCommandsForDetector(contractDetector(map[string]string{"pnpm": "/p"}))
	wantText := "CodeGraph installation found pnpm, but pnpm global installs are not ready. Run `pnpm setup`, restart your shell, then rerun lsh: " + cause.Error()
	if got != nil || err == nil || err.Error() != wantText || !errors.Is(err, cause) {
		t.Fatalf("pnpm bin failure = %v, %v", got, err)
	}

	contractPnpmBin(t, "", nil)
	got, err = CodeGraphCommandsForDetector(contractDetector(map[string]string{"pnpm": "/p"}))
	wantText = "CodeGraph installation found pnpm, but `pnpm bin -g` returned an empty global binary directory. Run `pnpm setup`, restart your shell, then rerun lsh"
	if got != nil || err == nil || err.Error() != wantText {
		t.Fatalf("pnpm empty bin = %v, %v", got, err)
	}
}

func TestContractVersionHelpers(t *testing.T) {
	parse := []struct {
		in, want string
		ok       bool
	}{
		{"1.4.1", "1.4.1", true},
		{"┌  CodeGraph v0.9.3\n", "0.9.3", true},
		{"codegraph 2.0 (build 7.1.3)", "2.0", true},
		{"version 12", "", false},
		{"", "", false},
		{"1.2.3.4-beta", "1.2.3.4", true},
	}
	for _, tc := range parse {
		got, ok := parseCodeGraphVersion(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("parseCodeGraphVersion(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
	less := []struct {
		a, b string
		want bool
	}{
		{"1.4.0", "1.4.1", true},
		{"1.4.1", "1.4.1", false},
		{"1.4.2", "1.4.1", false},
		{"1.4", "1.4.1", true},
		{"1.4.1", "1.4", false},
		{"1.4", "1.4.0", false},
		{"1.10.0", "1.9.9", false},
		{"0.9.3", "1.4.1", true},
		{"v1.4.0", "1.4.1", true},
		{" 1.4.0 ", "1.4.1", true},
		{"", "1.4.1", true},
		{"garbage", "0.0.0", false},
		{"1.x.9", "1.0.1", true},
	}
	for _, tc := range less {
		if got := codeGraphVersionLess(tc.a, tc.b); got != tc.want {
			t.Errorf("codeGraphVersionLess(%q, %q) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

// --- guidance text and paths ---

func TestContractGuidanceMarkdownStructure(t *testing.T) {
	text := CodeGraphGuidanceMarkdown()
	if !strings.HasPrefix(text, "## CodeGraph\n\n") {
		t.Fatalf("guidance does not start with the CodeGraph heading: %q", text[:min(len(text), 40)])
	}
	if strings.HasSuffix(text, "\n") {
		t.Fatal("guidance ends with a newline; the rule writer adds the final one")
	}
	// Status detection relies on this exact command spelling.
	if !strings.Contains(text, "lsh codegraph init --cwd <project-root>") {
		t.Fatal("guidance lacks the init command detection keys on")
	}
	if strings.Contains(text, "<!--") {
		t.Fatal("guidance must not carry marker comments")
	}
	// It must not be mistaken for the upstream block the cleaner removes.
	if contractLegacyText(t, text) {
		t.Fatal("guidance is recognized as legacy upstream guidance")
	}
}

// contractLegacyText reports legacy detection for a text by writing it where
// the detector reads it.
func contractLegacyText(t *testing.T, text string) bool {
	t.Helper()
	env := contractNewEnv(t, true)
	contractWrite(t, env.prompt, text, 0o644)
	return HasLegacyCodeGraphGuidance(env.home)
}

func TestContractPathListsWithoutClaude(t *testing.T) {
	env := contractNewEnv(t, false)
	if got := CodeGraphGuidancePaths(env.home); len(got) != 0 {
		t.Fatalf("CodeGraphGuidancePaths = %v", got)
	}
	if got := CodeGraphManagedPaths(env.home); len(got) != 0 {
		t.Fatalf("CodeGraphManagedPaths = %v", got)
	}
	result, err := InjectCodeGraphGuidance(env.home)
	if err != nil || result.Changed || result.Files != nil {
		t.Fatalf("InjectCodeGraphGuidance = %+v, %v", result, err)
	}
	contractAbsent(t, env.claudeDir)
}

func TestContractPathListsWithClaude(t *testing.T) {
	env := contractNewEnv(t, true)
	if got := CodeGraphGuidancePaths(env.home); !reflect.DeepEqual(got, []string{env.prompt}) {
		t.Fatalf("CodeGraphGuidancePaths = %v", got)
	}
	want := []string{env.userConfig, env.prompt, env.rule}
	if got := CodeGraphManagedPaths(env.home); !reflect.DeepEqual(got, want) {
		t.Fatalf("CodeGraphManagedPaths = %v, want %v", got, want)
	}
}

func TestContractSelectionScopesWritesButNotBackupSet(t *testing.T) {
	cases := map[string]struct {
		state    string
		selected bool
	}{
		"claude selected":       {`{"installed_agents":["claude-code"]}`, true},
		"other agent selected":  {`{"installed_agents":["cursor"]}`, false},
		"empty but configured":  {`{"installed_agents":[],"selection_configured":true}`, false},
		"state unreadable":      {`{broken`, false},
		"state without agents":  {`{}`, true},
		"empty selection array": {`{"installed_agents":[]}`, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			env := contractNewEnv(t, true)
			contractWrite(t, filepath.Join(env.home, ".lsh", "state.json"), tc.state, 0o644)

			paths := CodeGraphGuidancePaths(env.home)
			result, err := InjectCodeGraphGuidance(env.home)
			if err != nil {
				t.Fatal(err)
			}
			_, statErr := os.Stat(env.rule)
			if tc.selected {
				if !reflect.DeepEqual(paths, []string{env.prompt}) || !result.Changed || statErr != nil {
					t.Fatalf("selected: paths=%v result=%+v rule err=%v", paths, result, statErr)
				}
			} else {
				if len(paths) != 0 || result.Changed || result.Files != nil || !os.IsNotExist(statErr) {
					t.Fatalf("unselected: paths=%v result=%+v rule err=%v", paths, result, statErr)
				}
			}
			// The backup set follows detection, never the selection.
			managed := CodeGraphManagedPaths(env.home)
			if !reflect.DeepEqual(managed, []string{env.userConfig, env.prompt, env.rule}) {
				t.Fatalf("CodeGraphManagedPaths = %v", managed)
			}
		})
	}
}

// --- guidance injection ---

func TestContractInjectGuidanceWritesRuleAndReportsPromptPath(t *testing.T) {
	env := contractNewEnv(t, true)

	result, err := InjectCodeGraphGuidance(env.home)
	if err != nil {
		t.Fatal(err)
	}
	// Pinned as-is: the reported file is the prompt file, not the rule file.
	if !result.Changed || !reflect.DeepEqual(result.Files, []string{env.prompt}) {
		t.Fatalf("result = %+v", result)
	}
	if got := contractReadFile(t, env.rule); got != CodeGraphGuidanceMarkdown()+"\n" {
		t.Fatalf("rule file = %q", got)
	}
	info, err := os.Stat(env.rule)
	if err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("rule mode = %v, %v", info, err)
	}
	contractAbsent(t, env.prompt)

	again, err := InjectCodeGraphGuidance(env.home)
	if err != nil || again.Changed || !reflect.DeepEqual(again.Files, []string{env.prompt}) {
		t.Fatalf("second result = %+v, %v", again, err)
	}
	contractAbsent(t, env.prompt)
}

func TestContractInjectGuidanceRestoresEditedRule(t *testing.T) {
	env := contractNewEnv(t, true)
	contractWrite(t, env.rule, "edited by hand\n", 0o600)
	result, err := InjectCodeGraphGuidance(env.home)
	if err != nil || !result.Changed {
		t.Fatalf("result = %+v, %v", result, err)
	}
	if got := contractReadFile(t, env.rule); got != CodeGraphGuidanceMarkdown()+"\n" {
		t.Fatalf("rule file = %q", got)
	}
	if info, _ := os.Stat(env.rule); info.Mode().Perm() != 0o600 {
		t.Fatalf("rule mode = %v, want the existing 0600", info.Mode().Perm())
	}
}

func TestContractInjectGuidanceCleansPromptFile(t *testing.T) {
	upstream := "## CodeGraph\n\nIn repositories indexed by CodeGraph, reach for it BEFORE grep/find or reading files.\n\n- **MCP tool** (when available): `codegraph_explore` answers most code questions in one call.\n- **Shell** (always works): `codegraph explore \"query\"`.\n\nIf there is no `.codegraph/` directory, skip CodeGraph entirely.\n"
	cases := []struct {
		name, before, after string
	}{
		{
			"managed block",
			"mine\n\n<!-- lsh:codegraph-guidance -->\nold managed text\n<!-- /lsh:codegraph-guidance -->\n\ntail\n",
			"mine\n\ntail\n",
		},
		{
			"legacy marker block",
			"top\n\n<!-- CODEGRAPH_START -->\nold\n<!-- CODEGRAPH_END -->\n\nbottom\n",
			"top\n\nbottom\n",
		},
		{
			"legacy block only",
			"<!-- CODEGRAPH_START -->\nold\n<!-- CODEGRAPH_END -->\n",
			"",
		},
		{
			"legacy block at the end",
			"top\n\n<!-- CODEGRAPH_START -->\nold\n<!-- CODEGRAPH_END -->\n",
			"top",
		},
		{
			"unterminated start marker",
			"a\n<!-- CODEGRAPH_START -->\nb\n",
			"a\n\nb\n",
		},
		{
			"stray end marker",
			"a\n<!-- CODEGRAPH_END -->\nb\n",
			"a\n\nb\n",
		},
		{
			"two legacy blocks",
			"a\n<!-- CODEGRAPH_START -->1<!-- CODEGRAPH_END -->\nb\n<!-- CODEGRAPH_START -->2<!-- CODEGRAPH_END -->\nc\n",
			"a\n\nb\n\nc\n",
		},
		{
			"unmarked upstream section",
			"# Mine\n\n" + upstream + "\n## Other\n\ntext\n",
			"# Mine\n\n## Other\n\ntext\n",
		},
		{
			"unmarked upstream section at the end",
			"# Mine\n\n" + upstream,
			"# Mine",
		},
		{
			"upstream section with a manual note",
			"# Mine\n\n## CodeGraph\n\nmy own note\n\nIn repositories indexed by CodeGraph, reach for it BEFORE grep/find or reading files.\n\nIf there is no `.codegraph/` directory, skip CodeGraph entirely.\n\nsecond note\n\n## Other\n",
			// Pinned as-is: blank lines next to a removed line go with it.
			"# Mine\n\n## CodeGraph\n\nmy own note\nsecond note\n## Other\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := contractNewEnv(t, true)
			contractWrite(t, env.prompt, tc.before, 0o600)
			result, err := InjectCodeGraphGuidance(env.home)
			if err != nil {
				t.Fatal(err)
			}
			if !result.Changed || !reflect.DeepEqual(result.Files, []string{env.prompt}) {
				t.Fatalf("result = %+v", result)
			}
			if got := contractReadFile(t, env.prompt); got != tc.after {
				t.Fatalf("prompt = %q, want %q", got, tc.after)
			}
			if info, _ := os.Stat(env.prompt); info.Mode().Perm() != 0o600 {
				t.Fatalf("prompt mode = %v, want 0600 kept", info.Mode().Perm())
			}
			if got := contractReadFile(t, env.rule); got != CodeGraphGuidanceMarkdown()+"\n" {
				t.Fatal("rule file not written")
			}
		})
	}
}

func TestContractInjectGuidanceKeepsUnrelatedPromptText(t *testing.T) {
	cases := map[string]string{
		"plain user text":             "# Mine\n\nsome rules\n",
		"own CodeGraph section":       "## CodeGraph\n\nI like graphs.\n\n## Other\n",
		"upstream intro without skip": "## CodeGraph\n\nIn repositories indexed by CodeGraph, reach for it BEFORE grep/find or reading files.\n",
		"upstream skip without intro": "## CodeGraph\n\nIf there is no `.codegraph/` directory, skip CodeGraph entirely.\n",
		"upstream lines, no heading":  "In repositories indexed by CodeGraph, reach for it BEFORE grep/find or reading files.\n\nIf there is no `.codegraph/` directory, skip CodeGraph entirely.\n",
		"other lsh block":             "<!-- lsh:persona -->\nx\n<!-- /lsh:persona -->\n",
		"single blank line":           "a\n\nb\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			env := contractNewEnv(t, true)
			contractWrite(t, env.prompt, content, 0o644)
			before, _ := os.Stat(env.prompt)
			if _, err := InjectCodeGraphGuidance(env.home); err != nil {
				t.Fatal(err)
			}
			after, _ := os.Stat(env.prompt)
			if contractReadFile(t, env.prompt) != content || !os.SameFile(before, after) {
				t.Fatalf("prompt changed to %q", contractReadFile(t, env.prompt))
			}
		})
	}
}

// Pinned as-is: runs of blank lines anywhere in the prompt file are collapsed
// to a single blank line, also when no CodeGraph text is present.
func TestContractInjectGuidanceCollapsesBlankLineRuns(t *testing.T) {
	env := contractNewEnv(t, true)
	contractWrite(t, env.prompt, "a\n\n\n\nb\n", 0o644)
	result, err := InjectCodeGraphGuidance(env.home)
	if err != nil || !result.Changed {
		t.Fatalf("result = %+v, %v", result, err)
	}
	if got := contractReadFile(t, env.prompt); got != "a\n\nb\n" {
		t.Fatalf("prompt = %q", got)
	}
}

func TestContractInjectGuidancePromptReadError(t *testing.T) {
	env := contractNewEnv(t, true)
	if err := os.Mkdir(env.prompt, 0o755); err != nil {
		t.Fatal(err)
	}
	result, err := InjectCodeGraphGuidance(env.home)
	if err == nil || !strings.HasPrefix(err.Error(), `inject CodeGraph guidance for claude-code: read "`+env.prompt+`": `) {
		t.Fatalf("error = %v", err)
	}
	if result.Changed || result.Files != nil {
		t.Fatalf("result = %+v", result)
	}
	contractAbsent(t, env.rule)
}

func TestContractInjectIfSelected(t *testing.T) {
	env := contractNewEnv(t, true)
	for name, selected := range map[string][]model.CommunityToolID{"nil": nil, "empty": {}, "other": {"other-tool"}} {
		result, err := InjectCodeGraphGuidanceIfSelected(env.home, selected)
		if err != nil || result.Changed || result.Files != nil {
			t.Fatalf("%s: result = %+v, %v", name, result, err)
		}
		contractAbsent(t, env.rule)
	}
	result, err := InjectCodeGraphGuidanceIfSelected(env.home, []model.CommunityToolID{"other-tool", model.CommunityToolCodeGraph})
	if err != nil || !result.Changed || !reflect.DeepEqual(result.Files, []string{env.prompt}) {
		t.Fatalf("selected: result = %+v, %v", result, err)
	}
	if _, err := os.Stat(env.rule); err != nil {
		t.Fatal(err)
	}
}

func TestContractGuidancePredicates(t *testing.T) {
	type want struct{ managed, legacy bool }
	cases := map[string]struct {
		setup func(t *testing.T, env contractEnv)
		want  want
	}{
		"nothing": {func(*testing.T, contractEnv) {}, want{false, false}},
		"rule file, any content": {func(t *testing.T, env contractEnv) {
			contractWrite(t, env.rule, "", 0o644)
		}, want{true, false}},
		"managed marker in prompt": {func(t *testing.T, env contractEnv) {
			contractWrite(t, env.prompt, "x <!-- lsh:codegraph-guidance --> y", 0o644)
		}, want{true, false}},
		"closing marker alone": {func(t *testing.T, env contractEnv) {
			contractWrite(t, env.prompt, "<!-- /lsh:codegraph-guidance -->", 0o644)
		}, want{false, false}},
		"legacy start marker": {func(t *testing.T, env contractEnv) {
			contractWrite(t, env.prompt, "<!-- CODEGRAPH_START -->", 0o644)
		}, want{false, true}},
		"legacy end marker": {func(t *testing.T, env contractEnv) {
			contractWrite(t, env.prompt, "<!-- CODEGRAPH_END -->", 0o644)
		}, want{false, true}},
		"unmarked upstream section": {func(t *testing.T, env contractEnv) {
			contractWrite(t, env.prompt, "## CodeGraph\nIn repositories indexed by CodeGraph use it BEFORE grep/find or reading files\nIf there is no `.codegraph/` directory, skip CodeGraph entirely\n", 0o644)
		}, want{false, true}},
		"own CodeGraph section": {func(t *testing.T, env contractEnv) {
			contractWrite(t, env.prompt, "## CodeGraph\nmine\n", 0o644)
		}, want{false, false}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			env := contractNewEnv(t, true)
			tc.setup(t, env)
			if got := HasManagedCodeGraphGuidance(env.home); got != tc.want.managed {
				t.Errorf("HasManagedCodeGraphGuidance = %v", got)
			}
			if got := HasLegacyCodeGraphGuidance(env.home); got != tc.want.legacy {
				t.Errorf("HasLegacyCodeGraphGuidance = %v", got)
			}
			if got := HasAnyCodeGraphGuidance(env.home); got != (tc.want.managed || tc.want.legacy) {
				t.Errorf("HasAnyCodeGraphGuidance = %v", got)
			}
		})
	}
}

// Pinned as-is: the rule file counts as managed guidance even when the Claude
// config directory is not a selected agent, while prompt markers do not.
func TestContractManagedGuidanceRuleIgnoresSelection(t *testing.T) {
	env := contractNewEnv(t, true)
	contractWrite(t, filepath.Join(env.home, ".lsh", "state.json"), `{"installed_agents":["cursor"]}`, 0o644)
	contractWrite(t, env.prompt, "<!-- lsh:codegraph-guidance -->", 0o644)
	if HasManagedCodeGraphGuidance(env.home) {
		t.Fatal("prompt marker of an unselected agent counted")
	}
	contractWrite(t, env.rule, "x", 0o644)
	if !HasManagedCodeGraphGuidance(env.home) {
		t.Fatal("rule file did not count")
	}
}

func TestContractCleanLegacyGuidance(t *testing.T) {
	env := contractNewEnv(t, true)

	result, err := CleanLegacyCodeGraphGuidance(env.home)
	if err != nil || result.Changed || result.Files != nil {
		t.Fatalf("missing prompt: %+v, %v", result, err)
	}
	contractAbsent(t, env.prompt)

	contractWrite(t, env.prompt, "keep\n\n<!-- lsh:codegraph-guidance -->\nmanaged\n<!-- /lsh:codegraph-guidance -->\n\n<!-- CODEGRAPH_START -->\nold\n<!-- CODEGRAPH_END -->\n", 0o600)
	result, err = CleanLegacyCodeGraphGuidance(env.home)
	if err != nil || !result.Changed || !reflect.DeepEqual(result.Files, []string{env.prompt}) {
		t.Fatalf("legacy prompt: %+v, %v", result, err)
	}
	// Only legacy text goes; the managed block and the rule are not its business.
	if got := contractReadFile(t, env.prompt); got != "keep\n\n<!-- lsh:codegraph-guidance -->\nmanaged\n<!-- /lsh:codegraph-guidance -->" {
		t.Fatalf("prompt = %q", got)
	}
	if info, _ := os.Stat(env.prompt); info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v", info.Mode().Perm())
	}
	contractAbsent(t, env.rule)

	again, err := CleanLegacyCodeGraphGuidance(env.home)
	if err != nil || again.Changed || again.Files != nil {
		t.Fatalf("second run: %+v, %v", again, err)
	}
}

func TestContractCleanLegacyGuidanceReadError(t *testing.T) {
	env := contractNewEnv(t, true)
	if err := os.Mkdir(env.prompt, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := CleanLegacyCodeGraphGuidance(env.home)
	if err == nil || !strings.HasPrefix(err.Error(), `read "`+env.prompt+`": `) {
		t.Fatalf("error = %v", err)
	}
}

func TestContractRemoveRule(t *testing.T) {
	env := contractNewEnv(t, true)
	removed, err := RemoveClaudeCodeGraphRule(env.home)
	if err != nil || removed {
		t.Fatalf("absent rule: %v, %v", removed, err)
	}

	contractWrite(t, env.rule, "x", 0o644)
	other := filepath.Join(filepath.Dir(env.rule), "mine.md")
	contractWrite(t, other, "mine", 0o644)
	removed, err = RemoveClaudeCodeGraphRule(env.home)
	if err != nil || !removed {
		t.Fatalf("with sibling: %v, %v", removed, err)
	}
	contractAbsent(t, env.rule)
	if contractReadFile(t, other) != "mine" {
		t.Fatal("sibling rule changed")
	}

	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	contractWrite(t, env.rule, "x", 0o644)
	removed, err = RemoveClaudeCodeGraphRule(env.home)
	if err != nil || !removed {
		t.Fatalf("last rule: %v, %v", removed, err)
	}
	contractAbsent(t, filepath.Dir(env.rule))
}

// --- status ---

func TestContractDetectStatusUnknownTool(t *testing.T) {
	env := contractNewEnv(t, true)
	status := DetectStatus("nope", env.home, contractCLIPresent)
	want := Status{Tool: "nope", CLI: AvailabilityMissing, FollowUps: []string{`status detection for "nope" is not implemented`}}
	if !reflect.DeepEqual(status, want) {
		t.Fatalf("status = %+v", status)
	}
	if status.CodeGraphReconcileSatisfied() {
		t.Fatal("unknown tool reported as satisfied")
	}
}

func TestContractDetectStatusCLI(t *testing.T) {
	env := contractNewEnv(t, false)
	cases := map[string]struct {
		detector Detector
		cli      Availability
		path     string
	}{
		"found":      {contractCLIPresent, AvailabilityAvailable, contractCLIPath},
		"not found":  {contractCLIAbsent, AvailabilityMissing, ""},
		"blank path": {contractDetector(map[string]string{"codegraph": "  "}), AvailabilityMissing, ""},
		"path with error": {DetectorFunc(func(string) (string, error) {
			return contractCLIPath, errors.New("x")
		}), AvailabilityMissing, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var asked []string
			status := DetectStatus(model.CommunityToolCodeGraph, env.home, DetectorFunc(func(n string) (string, error) {
				asked = append(asked, n)
				return tc.detector.LookPath(n)
			}))
			if status.Tool != "codegraph" || status.CLI != tc.cli || status.CLIPath != tc.path {
				t.Fatalf("status = %+v", status)
			}
			if !reflect.DeepEqual(asked, []string{"codegraph"}) {
				t.Fatalf("detector asked for %v", asked)
			}
			if !reflect.DeepEqual(status.FollowUps, []string{contractFollowUp}) {
				t.Fatalf("FollowUps = %v", status.FollowUps)
			}
			agent := contractClaudeStatus(t, status)
			wantAgent := AgentStatus{Agent: "claude-code", Name: "Claude Code", Status: AgentStatusUnavailable, Reason: contractReasonAbsent}
			if agent != wantAgent {
				t.Fatalf("agent = %+v", agent)
			}
			if got := status.CodeGraphReconcileSatisfied(); got != (tc.cli == AvailabilityAvailable) {
				t.Fatalf("CodeGraphReconcileSatisfied = %v", got)
			}
		})
	}
}

func TestContractDetectStatusAgentStates(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, env contractEnv)
		want  func(env contractEnv) AgentStatus
	}{
		{"no guidance", func(t *testing.T, env contractEnv) {
			contractWrite(t, env.userConfig, contractWiredConfig, 0o644)
		}, func(env contractEnv) AgentStatus {
			return AgentStatus{Status: AgentStatusMissing, Detected: true, Path: env.prompt, Reason: contractReasonNoGuide}
		}},
		{"rule but no wiring", func(t *testing.T, env contractEnv) {
			contractWrite(t, env.rule, "anything", 0o644)
		}, func(env contractEnv) AgentStatus {
			return AgentStatus{Status: AgentStatusMissing, Detected: true, Path: env.prompt, Reason: contractReasonNoWiring}
		}},
		{"rule and wiring", func(t *testing.T, env contractEnv) {
			contractWrite(t, env.rule, "anything", 0o644)
			contractWrite(t, env.userConfig, contractWiredConfig, 0o644)
		}, func(env contractEnv) AgentStatus {
			return AgentStatus{Status: AgentStatusConfigured, Detected: true, Configured: true, Path: env.userConfig, Reason: contractReasonBoth}
		}},
		{"prompt marker and wiring", func(t *testing.T, env contractEnv) {
			contractWrite(t, env.prompt, "<!-- LSH:CodeGraph-Guidance -->", 0o644)
			contractWrite(t, env.userConfig, contractWiredConfig, 0o644)
		}, func(env contractEnv) AgentStatus {
			return AgentStatus{Status: AgentStatusConfigured, Detected: true, Configured: true, Path: env.userConfig, Reason: contractReasonBoth}
		}},
		{"prompt init command and wiring", func(t *testing.T, env contractEnv) {
			contractWrite(t, env.prompt, "Use CodeGraph. Run LSH CODEGRAPH INIT --CWD <PROJECT-ROOT> first.", 0o644)
			contractWrite(t, env.userConfig, contractWiredConfig, 0o644)
		}, func(env contractEnv) AgentStatus {
			return AgentStatus{Status: AgentStatusConfigured, Detected: true, Configured: true, Path: env.userConfig, Reason: contractReasonBoth}
		}},
		{"wiring with another command", func(t *testing.T, env contractEnv) {
			contractWrite(t, env.rule, "x", 0o644)
			contractWrite(t, env.userConfig, `{"mcpServers":{"codegraph":{"command":"/usr/local/bin/codegraph"}}}`, 0o644)
		}, func(env contractEnv) AgentStatus {
			return AgentStatus{Status: AgentStatusMissing, Detected: true, Path: env.prompt, Reason: contractReasonNoWiring}
		}},
		{"wiring file with comments", func(t *testing.T, env contractEnv) {
			contractWrite(t, env.rule, "x", 0o644)
			contractWrite(t, env.userConfig, "// c\n"+contractWiredConfig, 0o644)
		}, func(env contractEnv) AgentStatus {
			return AgentStatus{Status: AgentStatusMissing, Detected: true, Path: env.prompt, Reason: contractReasonNoWiring}
		}},
		{"codegraph mentioned elsewhere in config", func(t *testing.T, env contractEnv) {
			contractWrite(t, env.rule, "x", 0o644)
			contractWrite(t, env.userConfig, `{"projects":{"codegraph":{}},"mcpServers":{"other":{"command":"codegraph"}}}`, 0o644)
		}, func(env contractEnv) AgentStatus {
			return AgentStatus{Status: AgentStatusMissing, Detected: true, Path: env.prompt, Reason: contractReasonNoWiring}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := contractNewEnv(t, true)
			tc.setup(t, env)
			status := DetectStatus(model.CommunityToolCodeGraph, env.home, contractCLIPresent)
			want := tc.want(env)
			want.Agent, want.Name = "claude-code", "Claude Code"
			if got := contractClaudeStatus(t, status); got != want {
				t.Fatalf("agent = %+v\nwant   %+v", got, want)
			}
			if status.CodeGraphReconcileSatisfied() != want.Configured {
				t.Fatalf("CodeGraphReconcileSatisfied = %v", status.CodeGraphReconcileSatisfied())
			}
			missingCLI := DetectStatus(model.CommunityToolCodeGraph, env.home, contractCLIAbsent)
			if missingCLI.CodeGraphReconcileSatisfied() {
				t.Fatal("satisfied without a CLI")
			}
			if got := HasConfiguredCodeGraph(env.home, contractCLIAbsent); got {
				t.Fatal("HasConfiguredCodeGraph true without a CLI")
			}
		})
	}
}

func TestContractReconcileSatisfiedIsPureOnStatus(t *testing.T) {
	base := Status{Tool: model.CommunityToolCodeGraph, CLI: AvailabilityAvailable}
	if !base.CodeGraphReconcileSatisfied() {
		t.Fatal("no agents: want satisfied")
	}
	base.Agents = []AgentStatus{{Detected: false, Configured: false}, {Detected: true, Configured: true}}
	if !base.CodeGraphReconcileSatisfied() {
		t.Fatal("undetected agents do not count")
	}
	base.Agents = append(base.Agents, AgentStatus{Detected: true})
	if base.CodeGraphReconcileSatisfied() {
		t.Fatal("a detected, unconfigured agent must fail the check")
	}
	if (Status{Tool: "other", CLI: AvailabilityAvailable}).CodeGraphReconcileSatisfied() {
		t.Fatal("other tool satisfied")
	}
	if (Status{}).CodeGraphReconcileSatisfied() {
		t.Fatal("zero status satisfied")
	}
}

func TestContractHasConfiguredAndRefresh(t *testing.T) {
	t.Run("wiring without guidance refreshes", func(t *testing.T) {
		env := contractNewEnv(t, true)
		contractWrite(t, env.userConfig, contractWiredConfig, 0o644)
		if !HasConfiguredCodeGraph(env.home, contractCLIPresent) {
			t.Fatal("HasConfiguredCodeGraph = false, want true for a wired detected agent")
		}
		result, attempted, err := RefreshCodeGraphGuidanceIfConfigured(env.home, contractCLIPresent)
		if err != nil || !attempted || !result.Changed || !reflect.DeepEqual(result.Files, []string{env.prompt}) {
			t.Fatalf("refresh = %+v, %v, %v", result, attempted, err)
		}
		if _, err := os.Stat(env.rule); err != nil {
			t.Fatal(err)
		}
		result, attempted, err = RefreshCodeGraphGuidanceIfConfigured(env.home, contractCLIPresent)
		if err != nil || !attempted || result.Changed {
			t.Fatalf("second refresh = %+v, %v, %v", result, attempted, err)
		}
	})
	t.Run("guidance without wiring refreshes", func(t *testing.T) {
		env := contractNewEnv(t, true)
		contractWrite(t, env.prompt, "<!-- CODEGRAPH_START -->\nold\n<!-- CODEGRAPH_END -->\n", 0o644)
		if HasConfiguredCodeGraph(env.home, contractCLIPresent) {
			t.Fatal("HasConfiguredCodeGraph = true without wiring")
		}
		result, attempted, err := RefreshCodeGraphGuidanceIfConfigured(env.home, contractCLIPresent)
		if err != nil || !attempted || !result.Changed {
			t.Fatalf("refresh = %+v, %v, %v", result, attempted, err)
		}
		if contractReadFile(t, env.prompt) != "" {
			t.Fatal("legacy block not removed")
		}
	})
	t.Run("nothing configured", func(t *testing.T) {
		env := contractNewEnv(t, true)
		result, attempted, err := RefreshCodeGraphGuidanceIfConfigured(env.home, contractCLIPresent)
		if err != nil || attempted || result.Changed || result.Files != nil {
			t.Fatalf("refresh = %+v, %v, %v", result, attempted, err)
		}
		contractAbsent(t, env.rule)
	})
	t.Run("no CLI", func(t *testing.T) {
		env := contractNewEnv(t, true)
		contractWrite(t, env.userConfig, contractWiredConfig, 0o644)
		contractWrite(t, env.rule, "stale", 0o644)
		result, attempted, err := RefreshCodeGraphGuidanceIfConfigured(env.home, contractCLIAbsent)
		if err != nil || attempted || result.Changed {
			t.Fatalf("refresh = %+v, %v, %v", result, attempted, err)
		}
		if contractReadFile(t, env.rule) != "stale" {
			t.Fatal("rule rewritten without a CLI")
		}
	})
	t.Run("refresh error still reports attempted", func(t *testing.T) {
		env := contractNewEnv(t, true)
		contractWrite(t, env.userConfig, contractWiredConfig, 0o644)
		contractWrite(t, env.rule, "x", 0o644)
		if err := os.Mkdir(env.prompt, 0o755); err != nil {
			t.Fatal(err)
		}
		_, attempted, err := RefreshCodeGraphGuidanceIfConfigured(env.home, contractCLIPresent)
		if err == nil || !attempted {
			t.Fatalf("refresh = %v, %v", attempted, err)
		}
	})
}

// --- install ---

func TestContractInstallArgumentErrors(t *testing.T) {
	env := contractNewEnv(t, true)
	runner := &contractRunner{}

	result, err := InstallWithOptions(model.CommunityToolCodeGraph, "", InstallOptions{HomeDir: env.home}, nil, contractCLIPresent)
	if err == nil || err.Error() != "community tool runner is not configured" || !reflect.DeepEqual(result, Result{}) {
		t.Fatalf("nil runner = %+v, %v", result, err)
	}
	result, err = InstallWithHome("nope", "", env.home, runner, contractCLIPresent)
	if err == nil || err.Error() != `unknown community tool "nope"` || !reflect.DeepEqual(result, Result{}) {
		t.Fatalf("unknown tool = %+v, %v", result, err)
	}
	// Both checks come before anything is detected, so the legacy entry point
	// is safe to call here.
	if _, err := Install(model.CommunityToolCodeGraph, "", nil); err == nil || err.Error() != "community tool runner is not configured" {
		t.Fatalf("Install nil runner error = %v", err)
	}
	if _, err := Install("nope", "", runner); err == nil || err.Error() != `unknown community tool "nope"` {
		t.Fatalf("Install unknown tool error = %v", err)
	}
	if len(runner.commands) != 0 {
		t.Fatalf("commands ran: %v", runner.commands)
	}
	contractAbsent(t, env.rule)
}

func TestContractInstallFreshMachine(t *testing.T) {
	env := contractNewEnv(t, true)
	probed := contractVersion(t, "9.9.9", true)
	installed := false
	detector := DetectorFunc(func(name string) (string, error) {
		if name == "codegraph" && installed {
			return contractCLIPath, nil
		}
		return "", errors.New("not found")
	})
	runner := &contractRunner{}
	runner.onRun = func(command string) error {
		switch command {
		case contractPkgInstall:
			installed = true
		case contractTargetInstall:
			contractWrite(t, env.userConfig, contractWiredConfig, 0o600)
		}
		return nil
	}

	result, err := InstallWithHome(model.CommunityToolCodeGraph, "/ignored/workspace", env.home, runner, detector)
	if err != nil {
		t.Fatal(err)
	}
	wantCommands := []string{contractPkgInstall, contractTargetInstall}
	if !reflect.DeepEqual(runner.commands, wantCommands) || !reflect.DeepEqual(result.CommandsRun, wantCommands) {
		t.Fatalf("commands = %v / %v", runner.commands, result.CommandsRun)
	}
	if result.Tool != "codegraph" || result.StatusBefore == nil || result.StatusAfter == nil {
		t.Fatalf("result = %+v", result)
	}
	if result.StatusBefore.CLI != AvailabilityMissing || result.StatusAfter.CLI != AvailabilityAvailable || !result.StatusAfter.CodeGraphReconcileSatisfied() {
		t.Fatalf("before = %+v after = %+v", result.StatusBefore, result.StatusAfter)
	}
	if !reflect.DeepEqual(result.ManualActions, []string{contractMsgInstalled}) {
		t.Fatalf("ManualActions = %v", result.ManualActions)
	}
	if got := contractReadFile(t, env.rule); got != CodeGraphGuidanceMarkdown()+"\n" {
		t.Fatal("rule not written")
	}
	// A CLI that was missing at the start is never version-probed.
	if len(*probed) != 0 {
		t.Fatalf("version probed for %v", *probed)
	}
}

func TestContractInstallMissingCLIWithoutAgents(t *testing.T) {
	env := contractNewEnv(t, false)
	contractVersion(t, "", false)
	installed := false
	detector := DetectorFunc(func(string) (string, error) {
		if installed {
			return contractCLIPath, nil
		}
		return "", errors.New("not found")
	})
	runner := &contractRunner{onRun: func(string) error { installed = true; return nil }}

	result, err := InstallWithHome(model.CommunityToolCodeGraph, "", env.home, runner, detector)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.CommandsRun, []string{contractPkgInstall}) {
		t.Fatalf("commands = %v, want only the package install", result.CommandsRun)
	}
	if !reflect.DeepEqual(result.ManualActions, []string{contractMsgInstalled}) {
		t.Fatalf("ManualActions = %v", result.ManualActions)
	}
	contractAbsent(t, env.claudeDir)
}

func TestContractInstallUsesPnpmFromPackageLookPath(t *testing.T) {
	env := contractNewEnv(t, false)
	contractVersion(t, "", false)
	contractPackageManagers(t, "pnpm")
	contractPnpmBin(t, "/pnpm/bin", nil)
	installed := false
	// The detector argument claims npm exists; the package manager choice must
	// not consult it.
	detector := DetectorFunc(func(name string) (string, error) {
		if name == "npm" || (name == "codegraph" && installed) {
			return "/x/" + name, nil
		}
		return "", errors.New("not found")
	})
	runner := &contractRunner{onRun: func(string) error { installed = true; return nil }}
	result, err := InstallWithHome(model.CommunityToolCodeGraph, "", env.home, runner, detector)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.CommandsRun, []string{"pnpm add -g @colbymchenry/codegraph@latest"}) {
		t.Fatalf("commands = %v", result.CommandsRun)
	}
}

func TestContractInstallNoPackageManager(t *testing.T) {
	env := contractNewEnv(t, true)
	contractVersion(t, "", false)
	contractPackageManagers(t)
	runner := &contractRunner{}
	result, err := InstallWithHome(model.CommunityToolCodeGraph, "", env.home, runner, contractCLIAbsent)
	if err == nil || err.Error() != "CodeGraph installation requires either `npm` or `pnpm` in PATH" {
		t.Fatalf("error = %v", err)
	}
	if len(runner.commands) != 0 || result.CommandsRun != nil || result.StatusBefore == nil || result.StatusAfter != nil || result.ManualActions != nil {
		t.Fatalf("result = %+v", result)
	}
	contractAbsent(t, env.rule)
}

func TestContractInstallShortCircuits(t *testing.T) {
	t.Run("already reconciled", func(t *testing.T) {
		env := contractNewEnv(t, true)
		probed := contractVersion(t, "1.4.1", true)
		contractWrite(t, env.userConfig, contractWiredConfig, 0o644)
		contractWrite(t, env.rule, CodeGraphGuidanceMarkdown()+"\n", 0o644)
		runner := &contractRunner{}
		result, err := InstallWithHome(model.CommunityToolCodeGraph, "", env.home, runner, contractCLIPresent)
		if err != nil {
			t.Fatal(err)
		}
		if len(runner.commands) != 0 || result.CommandsRun != nil {
			t.Fatalf("commands = %v", runner.commands)
		}
		if !reflect.DeepEqual(result.ManualActions, []string{contractMsgNoChange}) {
			t.Fatalf("ManualActions = %v", result.ManualActions)
		}
		if result.StatusBefore == nil || result.StatusAfter == nil || !result.StatusAfter.CodeGraphReconcileSatisfied() {
			t.Fatalf("result = %+v", result)
		}
		if !reflect.DeepEqual(*probed, []string{contractCLIPath}) {
			t.Fatalf("version probed with %v, want the resolved path once", *probed)
		}
	})
	t.Run("stale rule is refreshed", func(t *testing.T) {
		env := contractNewEnv(t, true)
		contractVersion(t, "", false)
		contractWrite(t, env.userConfig, contractWiredConfig, 0o644)
		contractWrite(t, env.rule, "older text\n", 0o644)
		runner := &contractRunner{}
		result, err := InstallWithHome(model.CommunityToolCodeGraph, "", env.home, runner, contractCLIPresent)
		if err != nil || len(runner.commands) != 0 {
			t.Fatalf("result = %+v, %v, commands %v", result, err, runner.commands)
		}
		if !reflect.DeepEqual(result.ManualActions, []string{contractMsgGuidance}) {
			t.Fatalf("ManualActions = %v", result.ManualActions)
		}
		if contractReadFile(t, env.rule) != CodeGraphGuidanceMarkdown()+"\n" {
			t.Fatal("rule not refreshed")
		}
	})
	t.Run("wired agent missing only guidance is repaired", func(t *testing.T) {
		env := contractNewEnv(t, true)
		contractVersion(t, "2.0.0", true)
		contractWrite(t, env.userConfig, contractWiredConfig, 0o644)
		runner := &contractRunner{}
		result, err := InstallWithHome(model.CommunityToolCodeGraph, "", env.home, runner, contractCLIPresent)
		if err != nil || len(runner.commands) != 0 {
			t.Fatalf("result = %+v, %v, commands %v", result, err, runner.commands)
		}
		if !reflect.DeepEqual(result.ManualActions, []string{contractMsgGuidance}) {
			t.Fatalf("ManualActions = %v", result.ManualActions)
		}
		if result.StatusBefore.CodeGraphReconcileSatisfied() || !result.StatusAfter.CodeGraphReconcileSatisfied() {
			t.Fatal("status before/after not as expected")
		}
	})
	t.Run("no agents detected", func(t *testing.T) {
		env := contractNewEnv(t, false)
		contractVersion(t, "1.4.1", true)
		runner := &contractRunner{}
		result, err := InstallWithHome(model.CommunityToolCodeGraph, "", env.home, runner, contractCLIPresent)
		if err != nil || len(runner.commands) != 0 || !reflect.DeepEqual(result.ManualActions, []string{contractMsgNoChange}) {
			t.Fatalf("result = %+v, %v", result, err)
		}
		contractAbsent(t, env.claudeDir)
	})
}

func TestContractInstallReconcilesUnwiredAgentWithExistingCLI(t *testing.T) {
	env := contractNewEnv(t, true)
	contractVersion(t, "1.4.1", true)
	runner := &contractRunner{}
	runner.onRun = func(string) error {
		contractWrite(t, env.userConfig, contractWiredConfig, 0o600)
		return nil
	}
	result, err := InstallWithHome(model.CommunityToolCodeGraph, "", env.home, runner, contractCLIPresent)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.CommandsRun, []string{contractTargetInstall}) {
		t.Fatalf("commands = %v, want only the target install", result.CommandsRun)
	}
	if !reflect.DeepEqual(result.ManualActions, []string{contractMsgInstalled}) {
		t.Fatalf("ManualActions = %v", result.ManualActions)
	}
}

func TestContractInstallStaleCLI(t *testing.T) {
	gap := "CodeGraph 1.4.0 is older than the 1.4.1 target contract lsh is written against, so agent targets were left to CodeGraph's own detection. Run `npm install -g @colbymchenry/codegraph@latest` (or `pnpm add -g @colbymchenry/codegraph@latest`) and rerun lsh to get explicit target selection."
	upgraded := "CodeGraph was upgraded from 1.4.0, which is older than the 1.4.1 target contract lsh is written against, so agent targets were left to CodeGraph's own detection on this run; rerun lsh to restore explicit target selection."

	t.Run("reconciled but stale upgrades blind", func(t *testing.T) {
		env := contractNewEnv(t, true)
		contractVersion(t, "1.4.0", true)
		contractWrite(t, env.userConfig, contractWiredConfig, 0o644)
		contractWrite(t, env.rule, CodeGraphGuidanceMarkdown()+"\n", 0o644)
		runner := &contractRunner{}
		result, err := InstallWithHome(model.CommunityToolCodeGraph, "", env.home, runner, contractCLIPresent)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(result.CommandsRun, []string{contractPkgInstall, contractBlindInstall}) {
			t.Fatalf("commands = %v", result.CommandsRun)
		}
		if !reflect.DeepEqual(result.ManualActions, []string{upgraded, contractMsgInstalled}) {
			t.Fatalf("ManualActions = %v", result.ManualActions)
		}
	})
	t.Run("stale without agents keeps both commands", func(t *testing.T) {
		env := contractNewEnv(t, false)
		contractVersion(t, "0.9.3", true)
		runner := &contractRunner{}
		result, err := InstallWithHome(model.CommunityToolCodeGraph, "", env.home, runner, contractCLIPresent)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(result.CommandsRun, []string{contractPkgInstall, contractBlindInstall}) {
			t.Fatalf("commands = %v", result.CommandsRun)
		}
		if !reflect.DeepEqual(result.ManualActions, []string{contractMsgInstalled}) {
			t.Fatalf("ManualActions = %v", result.ManualActions)
		}
	})
	t.Run("failed upgrade carries the gap hint and rolls back", func(t *testing.T) {
		env := contractNewEnv(t, true)
		contractVersion(t, "1.4.0", true)
		contractWrite(t, env.userConfig, contractWiredConfig, 0o640)
		contractWrite(t, env.prompt, "mine\n", 0o600)
		boom := errors.New("exit status 1")
		runner := &contractRunner{}
		runner.onRun = func(command string) error {
			if command == contractBlindInstall {
				contractWrite(t, env.userConfig, "{}", 0o644)
				contractWrite(t, env.prompt, "clobbered", 0o644)
				contractWrite(t, env.rule, "created by the tool", 0o644)
				return boom
			}
			return nil
		}
		result, err := InstallWithHome(model.CommunityToolCodeGraph, "", env.home, runner, contractCLIPresent)
		if err == nil || err.Error() != `run "codegraph install --yes": exit status 1` || !errors.Is(err, boom) {
			t.Fatalf("error = %v", err)
		}
		if !reflect.DeepEqual(result.CommandsRun, []string{contractPkgInstall, contractBlindInstall}) {
			t.Fatalf("commands = %v", result.CommandsRun)
		}
		if !reflect.DeepEqual(result.ManualActions, []string{gap}) {
			t.Fatalf("ManualActions = %v", result.ManualActions)
		}
		if contractReadFile(t, env.userConfig) != contractWiredConfig || contractReadFile(t, env.prompt) != "mine\n" {
			t.Fatal("rollback did not restore file contents")
		}
		for path, mode := range map[string]os.FileMode{env.userConfig: 0o640, env.prompt: 0o600} {
			if info, _ := os.Stat(path); info.Mode().Perm() != mode {
				t.Fatalf("%s mode = %v, want %v", path, info.Mode().Perm(), mode)
			}
		}
		contractAbsent(t, env.rule)
	})
	t.Run("stale with no package manager reports the hint without rollback", func(t *testing.T) {
		env := contractNewEnv(t, true)
		contractVersion(t, "1.4.0", true)
		contractPackageManagers(t)
		contractWrite(t, env.userConfig, contractWiredConfig, 0o644)
		contractWrite(t, env.rule, "x", 0o644)
		runner := &contractRunner{}
		result, err := InstallWithHome(model.CommunityToolCodeGraph, "", env.home, runner, contractCLIPresent)
		if err == nil || err.Error() != "CodeGraph installation requires either `npm` or `pnpm` in PATH" {
			t.Fatalf("error = %v", err)
		}
		if !reflect.DeepEqual(result.ManualActions, []string{gap}) || len(runner.commands) != 0 {
			t.Fatalf("result = %+v", result)
		}
	})
	t.Run("unknown version is not stale", func(t *testing.T) {
		env := contractNewEnv(t, true)
		contractVersion(t, "0.0.1", false)
		contractWrite(t, env.userConfig, contractWiredConfig, 0o644)
		contractWrite(t, env.rule, CodeGraphGuidanceMarkdown()+"\n", 0o644)
		runner := &contractRunner{}
		result, err := InstallWithHome(model.CommunityToolCodeGraph, "", env.home, runner, contractCLIPresent)
		if err != nil || len(runner.commands) != 0 || !reflect.DeepEqual(result.ManualActions, []string{contractMsgNoChange}) {
			t.Fatalf("result = %+v, %v", result, err)
		}
	})
}

func TestContractInstallForce(t *testing.T) {
	t.Run("current and reconciled", func(t *testing.T) {
		env := contractNewEnv(t, true)
		contractVersion(t, "1.4.1", true)
		contractWrite(t, env.userConfig, contractWiredConfig, 0o644)
		contractWrite(t, env.rule, CodeGraphGuidanceMarkdown()+"\n", 0o644)
		runner := &contractRunner{}
		result, err := InstallWithOptions(model.CommunityToolCodeGraph, "", InstallOptions{HomeDir: env.home, ForceCommunityTools: true}, runner, contractCLIPresent)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(result.CommandsRun, []string{contractPkgInstall, contractTargetInstall}) {
			t.Fatalf("commands = %v", result.CommandsRun)
		}
		if !reflect.DeepEqual(result.ManualActions, []string{contractMsgInstalled}) {
			t.Fatalf("ManualActions = %v", result.ManualActions)
		}
	})
	t.Run("no agents runs only the package install", func(t *testing.T) {
		env := contractNewEnv(t, false)
		contractVersion(t, "1.4.1", true)
		runner := &contractRunner{}
		result, err := InstallWithOptions(model.CommunityToolCodeGraph, "", InstallOptions{HomeDir: env.home, ForceCommunityTools: true}, runner, contractCLIPresent)
		if err != nil || !reflect.DeepEqual(result.CommandsRun, []string{contractPkgInstall}) {
			t.Fatalf("result = %+v, %v", result, err)
		}
	})
}

func TestContractInstallFailuresRollBack(t *testing.T) {
	t.Run("package install leaves no CLI", func(t *testing.T) {
		env := contractNewEnv(t, true)
		contractVersion(t, "", false)
		contractWrite(t, env.prompt, "mine\n", 0o644)
		runner := &contractRunner{}
		runner.onRun = func(string) error {
			contractWrite(t, env.prompt, "clobbered", 0o644)
			return nil
		}
		result, err := InstallWithHome(model.CommunityToolCodeGraph, "", env.home, runner, contractCLIAbsent)
		if err == nil || err.Error() != "CodeGraph package installation did not leave a runnable codegraph CLI available" {
			t.Fatalf("error = %v", err)
		}
		if !reflect.DeepEqual(result.CommandsRun, []string{contractPkgInstall}) {
			t.Fatalf("commands = %v, want the run to stop after the package install", result.CommandsRun)
		}
		if result.StatusAfter == nil || result.StatusAfter.CLI != AvailabilityMissing {
			t.Fatalf("StatusAfter = %+v", result.StatusAfter)
		}
		if contractReadFile(t, env.prompt) != "mine\n" {
			t.Fatal("prompt not restored")
		}
		contractAbsent(t, env.rule)
	})
	t.Run("first command fails", func(t *testing.T) {
		env := contractNewEnv(t, true)
		contractVersion(t, "", false)
		boom := errors.New("network down")
		runner := &contractRunner{onRun: func(string) error { return boom }}
		result, err := InstallWithHome(model.CommunityToolCodeGraph, "", env.home, runner, contractCLIAbsent)
		if err == nil || err.Error() != `run "`+contractPkgInstall+`": network down` || !errors.Is(err, boom) {
			t.Fatalf("error = %v", err)
		}
		if !reflect.DeepEqual(result.CommandsRun, []string{contractPkgInstall}) || result.StatusAfter != nil || result.ManualActions != nil {
			t.Fatalf("result = %+v", result)
		}
	})
	t.Run("agent still unconfigured afterwards", func(t *testing.T) {
		env := contractNewEnv(t, true)
		contractVersion(t, "1.4.1", true)
		runner := &contractRunner{} // the tool "succeeds" but writes no wiring
		result, err := InstallWithHome(model.CommunityToolCodeGraph, "", env.home, runner, contractCLIPresent)
		if err == nil || err.Error() != "CodeGraph install did not configure detected supported agents: Claude Code" {
			t.Fatalf("error = %v", err)
		}
		if !reflect.DeepEqual(result.CommandsRun, []string{contractTargetInstall}) || result.StatusAfter == nil {
			t.Fatalf("result = %+v", result)
		}
		// The guidance written before the failed check is rolled back.
		contractAbsent(t, env.rule)
	})
	t.Run("guidance injection fails", func(t *testing.T) {
		env := contractNewEnv(t, true)
		contractVersion(t, "1.4.1", true)
		contractWrite(t, env.userConfig, contractWiredConfig, 0o644)
		contractWrite(t, env.rule, "x", 0o644)
		runner := &contractRunner{}
		// A directory at the prompt path makes the injection fail on the
		// short-circuit route.
		if err := os.Mkdir(env.prompt, 0o755); err != nil {
			t.Fatal(err)
		}
		result, err := InstallWithHome(model.CommunityToolCodeGraph, "", env.home, runner, contractCLIPresent)
		if err == nil || !strings.HasPrefix(err.Error(), `inject CodeGraph guidance for claude-code: read "`+env.prompt+`": `) {
			t.Fatalf("error = %v", err)
		}
		if result.StatusAfter != nil || len(runner.commands) != 0 {
			t.Fatalf("result = %+v", result)
		}
		if contractReadFile(t, env.rule) != "x" {
			t.Fatal("rule changed")
		}
	})
}

func TestContractValidateInstallStatus(t *testing.T) {
	if err := validateCodeGraphInstallStatus(Status{Tool: "other"}); err != nil {
		t.Fatalf("other tool: %v", err)
	}
	err := validateCodeGraphInstallStatus(Status{Tool: model.CommunityToolCodeGraph, CLI: AvailabilityMissing})
	if err == nil || err.Error() != "CodeGraph install did not leave the codegraph CLI available" {
		t.Fatalf("missing CLI: %v", err)
	}
	err = validateCodeGraphInstallStatus(Status{Tool: model.CommunityToolCodeGraph, CLI: AvailabilityAvailable, Agents: []AgentStatus{
		{Name: "A", Detected: true}, {Name: "B", Detected: true, Configured: true}, {Name: "C"}, {Name: "D", Detected: true},
	}})
	if err == nil || err.Error() != "CodeGraph install did not configure detected supported agents: A, D" {
		t.Fatalf("unconfigured agents: %v", err)
	}
	if err := validateCodeGraphInstallStatus(Status{Tool: model.CommunityToolCodeGraph, CLI: AvailabilityAvailable}); err != nil {
		t.Fatalf("clean status: %v", err)
	}
}

func TestContractSnapshotAndRestore(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "a", "existing.json")
	absent := filepath.Join(dir, "b", "absent.json")
	folder := filepath.Join(dir, "folder")
	contractWrite(t, existing, "original", 0o640)
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}

	snapshots, err := snapshotCodeGraphPaths([]string{existing, absent, folder})
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshots) != 2 {
		t.Fatalf("snapshots = %d, want the directory skipped", len(snapshots))
	}

	contractWrite(t, existing, "changed", 0o600)
	contractWrite(t, absent, "created", 0o644)
	if err := restoreCodeGraphPaths(snapshots); err != nil {
		t.Fatal(err)
	}
	if contractReadFile(t, existing) != "original" {
		t.Fatal("content not restored")
	}
	if info, _ := os.Stat(existing); info.Mode().Perm() != 0o640 {
		t.Fatalf("mode = %v", info.Mode().Perm())
	}
	contractAbsent(t, absent)
	// The directory the created file lived in is left behind.
	if _, err := os.Stat(filepath.Dir(absent)); err != nil {
		t.Fatal(err)
	}

	// A removed file and its parent are recreated.
	if err := os.RemoveAll(filepath.Dir(existing)); err != nil {
		t.Fatal(err)
	}
	if err := restoreCodeGraphPaths(snapshots); err != nil {
		t.Fatal(err)
	}
	if contractReadFile(t, existing) != "original" {
		t.Fatal("removed file not recreated")
	}

	if got, err := snapshotCodeGraphPaths(nil); err != nil || len(got) != 0 {
		t.Fatalf("empty snapshot = %v, %v", got, err)
	}
}

func TestContractCompatibilityTable(t *testing.T) {
	if len(codeGraphCompatibilityTable) != 1 {
		t.Fatalf("table has %d entries", len(codeGraphCompatibilityTable))
	}
	entry, ok := codeGraphCompatibilityTable[model.AgentClaudeCode]
	if !ok || entry.Agent != model.AgentClaudeCode || entry.Strategy != codeGraphNative || entry.Target != "claude" || entry.OwnedPaths == nil || entry.Postcondition == nil {
		t.Fatalf("claude entry = %+v, %v", entry, ok)
	}
	if codeGraphNative != codeGraphStrategy("native") || codeGraphExcluded != codeGraphStrategy("excluded") {
		t.Fatal("strategy constants changed")
	}
}
