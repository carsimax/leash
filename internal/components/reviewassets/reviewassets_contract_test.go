package reviewassets_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const contractOwnedLine = "bash ~/.claude/lsh-statusline.sh"

var (
	contractAgentNames   = []string{"lsh-explore.md", "lsh-fix.md", "lsh-verify.md", "lsh-work.md", "lsh-judge-a.md", "lsh-judge-b.md"}
	contractRetiredNames = []string{"review-readability.md", "review-refuter.md", "review-reliability.md", "review-resilience.md", "review-risk.md"}
	contractThemeNames   = []string{"leash-dark.json", "leash-light.json"}
)

// contractWrappedAdapter hides everything but the Adapter interface (so the
// model resolver of the real adapter is not reachable) and can replace the
// runtime id or the agents directory.
type contractWrappedAdapter struct {
	agents.Adapter
	id       model.AgentID
	agentDir *string
}

func (a contractWrappedAdapter) Agent() model.AgentID {
	if a.id != "" {
		return a.id
	}
	return a.Adapter.Agent()
}

func (a contractWrappedAdapter) SubAgentsDir(home string) string {
	if a.agentDir != nil {
		return *a.agentDir
	}
	return a.Adapter.SubAgentsDir(home)
}

type contractInstall struct {
	t       *testing.T
	home    string
	adapter agents.Adapter
	agents  string
	themes  string
	ledger  string
}

func newContractInstall(t *testing.T) *contractInstall {
	t.Helper()
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".claude", "agents")
	return &contractInstall{
		t: t, home: home, adapter: adapter, agents: dir,
		themes: filepath.Join(home, ".claude", "themes"),
		ledger: filepath.Join(dir, ".lsh-native-agent-ownership.json"),
	}
}

func (c *contractInstall) run(opts reviewassets.InstallOptions) reviewassets.InstallResult {
	c.t.Helper()
	res, err := reviewassets.InstallNativeAgents(c.home, c.adapter, opts)
	if err != nil {
		c.t.Fatal(err)
	}
	return res
}

func (c *contractInstall) agent(name string) string { return filepath.Join(c.agents, name) }

func (c *contractInstall) read(path string) string {
	c.t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		c.t.Fatal(err)
	}
	return string(data)
}

func (c *contractInstall) write(path, body string) {
	c.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		c.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		c.t.Fatal(err)
	}
}

func (c *contractInstall) ledgerFiles() map[string]string {
	c.t.Helper()
	var doc struct {
		Version int               `json:"version"`
		Files   map[string]string `json:"files"`
	}
	if err := json.Unmarshal([]byte(c.read(c.ledger)), &doc); err != nil {
		c.t.Fatal(err)
	}
	if doc.Version != 1 {
		c.t.Fatalf("ledger version = %d, want 1", doc.Version)
	}
	return doc.Files
}

func contractSum(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

func contractLedger(files map[string]string) string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString("{\n  \"version\": 1,\n  \"files\": {")
	for i, name := range names {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString("\n    \"" + name + "\": \"" + files[name] + "\"")
	}
	if len(names) > 0 {
		b.WriteString("\n  ")
	}
	b.WriteString("}\n}\n")
	return b.String()
}

// contractTree maps every path below root to "<mode> <content>" (or a marker for directories and links).
func contractTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		switch {
		case info.IsDir():
			out[path] = "dir"
		case info.Mode()&os.ModeSymlink != 0:
			target, _ := os.Readlink(path)
			out[path] = "link " + target
		default:
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			out[path] = info.Mode().Perm().String() + " " + string(data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func contractFrontmatter(t *testing.T, content string) []string {
	t.Helper()
	if !strings.HasPrefix(content, "---\n") {
		t.Fatalf("content does not open with frontmatter: %.40q", content)
	}
	end := strings.Index(content, "\n---\n")
	if end < 0 {
		t.Fatal("frontmatter is not closed")
	}
	return strings.Split(content[4:end], "\n")
}

func contractLine(lines []string, prefix string) (string, bool) {
	for _, line := range lines {
		if strings.HasPrefix(line, prefix) {
			return line, true
		}
	}
	return "", false
}

func TestContractConstantsAndInventories(t *testing.T) {
	if reviewassets.OwnershipLedgerFilename != ".lsh-native-agent-ownership.json" {
		t.Errorf("OwnershipLedgerFilename = %q", reviewassets.OwnershipLedgerFilename)
	}
	if reviewassets.StatusLineFileName != "lsh-statusline.sh" {
		t.Errorf("StatusLineFileName = %q", reviewassets.StatusLineFileName)
	}
	if reviewassets.StatusLineCommand != contractOwnedLine {
		t.Errorf("StatusLineCommand = %q", reviewassets.StatusLineCommand)
	}
	want := map[model.AgentID][]string{model.AgentClaudeCode: contractAgentNames}
	if !reflect.DeepEqual(reviewassets.NativeAgentManifest, want) {
		t.Errorf("NativeAgentManifest = %v", reviewassets.NativeAgentManifest)
	}
	if !reviewassets.NativeAgentsSupported(model.AgentClaudeCode) || reviewassets.NativeAgentsSupported("other") || reviewassets.NativeAgentsSupported("") {
		t.Error("NativeAgentsSupported is not exactly the manifest's key set")
	}
	if !reviewassets.StatusLineSupported(model.AgentClaudeCode) || reviewassets.StatusLineSupported("other") {
		t.Error("StatusLineSupported is not Claude Code only")
	}

	all := append(append([]string(nil), contractAgentNames...), contractRetiredNames...)
	got := reviewassets.NativeAgentFileNames(model.AgentClaudeCode)
	if !reflect.DeepEqual(got, all) {
		t.Errorf("NativeAgentFileNames = %v, want shipped names then retired names", got)
	}
	got[0] = "scribbled"
	if reviewassets.NativeAgentFileNames(model.AgentClaudeCode)[0] != "lsh-explore.md" || reviewassets.NativeAgentManifest[model.AgentClaudeCode][0] != "lsh-explore.md" {
		t.Error("NativeAgentFileNames hands out shared storage")
	}
	if names := reviewassets.NativeAgentFileNames("other"); len(names) != 0 {
		t.Errorf("NativeAgentFileNames(other) = %v", names)
	}

	themes := reviewassets.ThemeFileNames(model.AgentClaudeCode)
	if !reflect.DeepEqual(themes, contractThemeNames) {
		t.Errorf("ThemeFileNames = %v", themes)
	}
	themes[0] = "scribbled"
	if reviewassets.ThemeFileNames(model.AgentClaudeCode)[0] != "leash-dark.json" {
		t.Error("ThemeFileNames hands out shared storage")
	}
	if names := reviewassets.ThemeFileNames("other"); len(names) != 0 {
		t.Errorf("ThemeFileNames(other) = %v", names)
	}

	c := newContractInstall(t)
	if got := reviewassets.ThemesDir(c.adapter, "/h"); got != "/h/.claude/themes" {
		t.Errorf("ThemesDir = %q", got)
	}
	if got := reviewassets.StatusLineScriptPath(c.adapter, "/h"); got != "/h/.claude/lsh-statusline.sh" {
		t.Errorf("StatusLineScriptPath = %q", got)
	}
}

func TestContractInjectCodeGraphToolGrant(t *testing.T) {
	const grant = "mcp__codegraph__codegraph_explore"
	doc := func(tools string) string { return "---\nname: x\n" + tools + "---\n\nbody\ntools: in body\n" }
	for _, tc := range []struct {
		name, prompt, guidance string
		agent                  model.AgentID
		want                   string
	}{
		{"appends to a tool list", doc("tools: Read, Grep\n"), "g", model.AgentClaudeCode, doc("tools: Read, Grep, " + grant + "\n")},
		{"blank guidance changes nothing", doc("tools: Read\n"), " \n\t", model.AgentClaudeCode, doc("tools: Read\n")},
		{"other runtime changes nothing", doc("tools: Read\n"), "g", "other", doc("tools: Read\n")},
		{"already granted", doc("tools: Read, " + grant + "\n"), "g", model.AgentClaudeCode, doc("tools: Read, " + grant + "\n")},
		{"empty tools stay empty", doc("tools:\n"), "g", model.AgentClaudeCode, doc("tools:\n")},
		{"blank tools stay blank", doc("tools:   \n"), "g", model.AgentClaudeCode, doc("tools:   \n")},
		{"empty list stays empty", doc("tools: []\n"), "g", model.AgentClaudeCode, doc("tools: []\n")},
		{"no tools line", doc(""), "g", model.AgentClaudeCode, doc("")},
		{"no closing fence", "tools: Read\nbody", "g", model.AgentClaudeCode, "tools: Read\nbody"},
		{"indented tools line is not a tools line", doc("  tools: Read\n"), "g", model.AgentClaudeCode, doc("  tools: Read\n")},
		{"only the first tools line", doc("tools: A\ntools: B\n"), "g", model.AgentClaudeCode, doc("tools: A, " + grant + "\ntools: B\n")},
		{"first tools line already empty stops the scan", doc("tools:\ntools: B\n"), "g", model.AgentClaudeCode, doc("tools:\ntools: B\n")},
		{"empty prompt", "", "g", model.AgentClaudeCode, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := reviewassets.InjectCodeGraphToolGrant(tc.prompt, tc.agent, tc.guidance); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
	// Text before the first fence counts as frontmatter: there is no check for an opening fence.
	loose := "tools: Read\n---\nbody"
	if got := reviewassets.InjectCodeGraphToolGrant(loose, model.AgentClaudeCode, "g"); got != "tools: Read, "+grant+"\n---\nbody" {
		t.Fatalf("loose frontmatter = %q", got)
	}
}

func TestContractReviewContractShapes(t *testing.T) {
	asset := strings.TrimSpace(assets.MustRead("skills/_shared/review-ledger-contract.md"))
	const group = "### Concurrent Reviewer Group\n\n"
	const placeholder = "{{LSH_RUNTIME_AGENT_ID}}"
	if !strings.Contains(asset, placeholder) {
		t.Fatal("the embedded contract no longer carries the runtime identity placeholder")
	}

	claude := reviewassets.ContractFor(model.AgentClaudeCode)
	if !strings.HasPrefix(claude, asset+"\n\n"+group) {
		t.Fatal("ContractFor(claude-code) is not the trimmed asset, a blank line, then the concurrent group")
	}
	if strings.Count(claude, group) != 1 || claude != strings.TrimSpace(claude) {
		t.Fatal("ContractFor(claude-code) repeats the group or carries outer whitespace")
	}
	if tail := claude[len(asset)+2+len(group):]; strings.Contains(tail, "\n#") || strings.TrimSpace(tail) == "" {
		t.Fatal("the concurrent group is not a single headed block with a body")
	}
	if !strings.Contains(claude, placeholder) {
		t.Fatal("ContractFor resolved the identity placeholder; only the execution contract does")
	}
	if other := reviewassets.ContractFor("unsupported-runtime"); other != asset {
		t.Fatal("ContractFor(unregistered runtime) is not the trimmed asset alone")
	}

	exec, err := reviewassets.ReviewExecutionContractFor(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	if exec != strings.ReplaceAll(claude, placeholder, "claude-code") || strings.Contains(exec, "{{LSH_") {
		t.Fatal("the execution contract is not ContractFor with every identity placeholder set to the runtime id")
	}
	for _, id := range []model.AgentID{"unsupported-runtime", ""} {
		got, err := reviewassets.ReviewExecutionContractFor(id)
		if got != "" || err == nil || err.Error() != string(id)+" does not render the review execution contract" {
			t.Fatalf("ReviewExecutionContractFor(%q) = %q, %v", id, got, err)
		}
		parts, err := reviewassets.ReviewContractFor(id)
		if parts.Whole() != "\n\n\n\n" || err == nil || err.Error() != string(id)+" does not render the review execution contract" {
			t.Fatalf("ReviewContractFor(%q) = %+v, %v", id, parts, err)
		}
	}

	parts, err := reviewassets.ReviewContractFor(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	const heading = "### Continue after a stop reason code"
	if parts.Whole() != exec {
		t.Fatal("the three parts joined by blank lines do not rebuild the execution contract")
	}
	if !strings.HasPrefix(parts.StopCodes, heading+"\n") {
		t.Fatalf("StopCodes opens with %.60q", parts.StopCodes)
	}
	for _, next := range []string{"\n### ", "\n## ", "\n# "} {
		if strings.Contains(parts.StopCodes, next) {
			t.Fatalf("StopCodes runs past the next heading (%q)", next)
		}
	}
	if !strings.HasPrefix(parts.AfterStopCodes, "#") || strings.Contains(parts.BeforeStopCodes, heading) || strings.Contains(parts.AfterStopCodes, heading) {
		t.Fatal("the stop code block is not cut out exactly once, up to the following heading")
	}
	for _, part := range []string{parts.BeforeStopCodes, parts.StopCodes, parts.AfterStopCodes} {
		if part == "" || part != strings.TrimSpace(part) {
			t.Fatal("a part is empty or carries outer whitespace")
		}
	}
	if !strings.HasSuffix(parts.AfterStopCodes, claude[len(asset)+2:]) && !strings.Contains(parts.AfterStopCodes, group) {
		t.Fatal("the concurrent group is not in the part after the stop codes")
	}
}

func TestContractFreshInstallWritesAgentsLedgerAndThemes(t *testing.T) {
	c := newContractInstall(t)
	res := c.run(reviewassets.InstallOptions{})

	var want []string
	hashes := map[string]string{}
	for _, name := range contractAgentNames {
		want = append(want, c.agent(name))
		body := c.read(c.agent(name))
		hashes[name] = contractSum(body)
		if st, _ := os.Stat(c.agent(name)); st.Mode().Perm() != 0o644 {
			t.Errorf("%s mode = %v, want 0644", name, st.Mode().Perm())
		}
		if strings.Contains(body, "{{") {
			t.Errorf("%s still carries a placeholder", name)
		}
	}
	want = append(want, c.ledger)
	for _, name := range contractThemeNames {
		path := filepath.Join(c.themes, name)
		want = append(want, path)
		if c.read(path) != assets.MustRead("claude/themes/"+name) {
			t.Errorf("theme %s differs from the embedded file", name)
		}
		if st, _ := os.Stat(path); st.Mode().Perm() != 0o644 {
			t.Errorf("theme %s mode = %v, want 0644", name, st.Mode().Perm())
		}
	}
	if !res.Changed || !reflect.DeepEqual(res.Files, want) || len(res.Skipped) != 0 {
		t.Fatalf("result = %+v\nwant Files %v", res, want)
	}
	if got := c.read(c.ledger); got != contractLedger(hashes) {
		t.Fatalf("ledger = %q\nwant %q", got, contractLedger(hashes))
	}
	if st, _ := os.Stat(c.ledger); st.Mode().Perm() != 0o644 {
		t.Errorf("ledger mode = %v, want 0644", st.Mode().Perm())
	}
	if entries, _ := os.ReadDir(c.agents); len(entries) != len(contractAgentNames)+1 {
		t.Errorf("agents directory holds %d entries, want the six agents and the ledger", len(entries))
	}
	if entries, _ := os.ReadDir(c.themes); len(entries) != len(contractThemeNames) {
		t.Errorf("themes directory holds %d entries", len(entries))
	}
	if _, err := os.Stat(filepath.Join(c.home, ".claude", "settings.json")); !os.IsNotExist(err) {
		t.Error("the agent installer touched settings.json")
	}

	before := contractTree(t, c.home)
	again := c.run(reviewassets.InstallOptions{})
	if again.Changed || len(again.Files) != 0 || len(again.Skipped) != 0 {
		t.Fatalf("second run = %+v, want no change", again)
	}
	if !reflect.DeepEqual(contractTree(t, c.home), before) {
		t.Fatal("second run changed the tree")
	}
}

func TestContractSkipThemesLeavesThemesAlone(t *testing.T) {
	c := newContractInstall(t)
	res := c.run(reviewassets.InstallOptions{SkipThemes: true})
	if _, err := os.Stat(c.themes); !os.IsNotExist(err) {
		t.Fatal("SkipThemes still created the themes directory")
	}
	if len(res.Files) != len(contractAgentNames)+1 || res.Files[len(res.Files)-1] != c.ledger {
		t.Fatalf("Files = %v", res.Files)
	}
}

func TestContractRenderedAgentStructure(t *testing.T) {
	c := newContractInstall(t)
	c.run(reviewassets.InstallOptions{SkipThemes: true})
	wantModel := map[string]string{
		"lsh-explore.md": "haiku", "lsh-work.md": "sonnet", "lsh-verify.md": "opus",
		"lsh-judge-a.md": "opus", "lsh-judge-b.md": "sonnet", "lsh-fix.md": "sonnet",
	}
	for _, name := range contractAgentNames {
		body := c.read(c.agent(name))
		fm := contractFrontmatter(t, body)
		if line, _ := contractLine(fm, "name: "); line != "name: "+strings.TrimSuffix(name, ".md") {
			t.Errorf("%s: %q", name, line)
		}
		if line, _ := contractLine(fm, "model: "); line != "model: "+wantModel[name] {
			t.Errorf("%s: %q, want model %s", name, line, wantModel[name])
		}
		if line, _ := contractLine(fm, "effort"); line != "effort: medium" {
			t.Errorf("%s: effort line %q, want the built-in medium", name, line)
		}
		tools, _ := contractLine(fm, "tools:")
		if strings.Contains(tools, "ENGRAM") {
			t.Errorf("%s: tools line keeps the engram placeholder", name)
		}
		for _, id := range []string{"codegraph-guidance"} {
			if strings.Contains(body, "<!-- lsh:"+id+" -->") {
				t.Errorf("%s: %s section present without guidance", name, id)
			}
		}
		lang := strings.Index(body, "<!-- lsh:agent-language-contract -->")
		langEnd := strings.Index(body, "<!-- /lsh:agent-language-contract -->")
		remote := strings.Index(body, "<!-- lsh:remote-authorization -->")
		if lang < 0 || langEnd < lang || remote < langEnd || !strings.HasSuffix(body, "<!-- /lsh:remote-authorization -->\n") {
			t.Errorf("%s: managed sections are not language contract then remote authorization at the end", name)
		}
	}
	work := c.read(c.agent("lsh-work.md"))
	tools, _ := contractLine(contractFrontmatter(t, work), "tools:")
	if !strings.HasSuffix(tools, ", mcp__engram__mem_save, mcp__plugin_engram_engram__mem_save") {
		t.Fatalf("lsh-work tools = %q, want both engram namespaces for mem_save", tools)
	}
	if strings.Contains(tools, "codegraph") {
		t.Fatalf("lsh-work tools carry the CodeGraph grant without guidance: %q", tools)
	}
}

func TestContractCodeGraphGuidanceAddsGrantAndSection(t *testing.T) {
	c := newContractInstall(t)
	c.run(reviewassets.InstallOptions{SkipThemes: true})
	plain := c.read(c.agent("lsh-work.md"))
	res := c.run(reviewassets.InstallOptions{SkipThemes: true, CodeGraphGuidanceMarkdown: "GUIDE LINE"})
	if !res.Changed || res.Files[len(res.Files)-1] != c.ledger {
		t.Fatalf("guidance change did not rewrite owned agents and the ledger: %+v", res)
	}
	for _, name := range contractAgentNames {
		body := c.read(c.agent(name))
		tools, _ := contractLine(contractFrontmatter(t, body), "tools:")
		if strings.Count(tools, "mcp__codegraph__codegraph_explore") != 1 {
			t.Errorf("%s: tools = %q, want exactly one CodeGraph grant", name, tools)
		}
		section := "<!-- lsh:codegraph-guidance -->\nGUIDE LINE\n<!-- /lsh:codegraph-guidance -->"
		at := strings.Index(body, section)
		if at < 0 || at > strings.Index(body, "<!-- lsh:agent-language-contract -->") {
			t.Errorf("%s: guidance section missing or after the language contract", name)
		}
		if c.ledgerFiles()[name] != contractSum(body) {
			t.Errorf("%s: ledger does not hold the hash of the rewritten file", name)
		}
	}
	// Blank guidance behaves as none, and going back restores the earlier bytes.
	c.run(reviewassets.InstallOptions{SkipThemes: true, CodeGraphGuidanceMarkdown: "  \n"})
	if c.read(c.agent("lsh-work.md")) != plain {
		t.Fatal("blank guidance did not render the same bytes as no guidance")
	}
}

func TestContractModelAndEffortAssignments(t *testing.T) {
	for _, tc := range []struct {
		name       string
		opts       reviewassets.InstallOptions
		wantModel  string
		wantEffort string // "" = no effort line at all
	}{
		{"built-in", reviewassets.InstallOptions{}, "sonnet", "effort: medium"},
		{"phase assignment", reviewassets.InstallOptions{ClaudePhaseAssignments: map[string]model.ClaudePhaseAssignment{"lsh-work": {Model: model.ClaudeModelOpus, Effort: model.ClaudeEffortMax}}}, "opus", "effort: max"},
		{"phase with default effort drops the line", reviewassets.InstallOptions{ClaudePhaseAssignments: map[string]model.ClaudePhaseAssignment{"lsh-work": {Model: model.ClaudeModelHaiku}}}, "haiku", ""},
		{"legacy alias carries no effort", reviewassets.InstallOptions{ClaudeModelAssignments: map[string]model.ClaudeModelAlias{"lsh-work": model.ClaudeModelFable}}, "fable", ""},
		{"phase beats legacy", reviewassets.InstallOptions{
			ClaudeModelAssignments: map[string]model.ClaudeModelAlias{"lsh-work": model.ClaudeModelFable},
			ClaudePhaseAssignments: map[string]model.ClaudePhaseAssignment{"lsh-work": {Model: model.ClaudeModelOpus, Effort: model.ClaudeEffortLow}},
		}, "opus", "effort: low"},
		{"invalid phase falls through to the built-in", reviewassets.InstallOptions{ClaudePhaseAssignments: map[string]model.ClaudePhaseAssignment{"lsh-work": {Model: "gpt", Effort: model.ClaudeEffortHigh}}}, "sonnet", "effort: medium"},
		{"another role's assignment is ignored", reviewassets.InstallOptions{ClaudePhaseAssignments: map[string]model.ClaudePhaseAssignment{"lsh-verify": {Model: model.ClaudeModelHaiku, Effort: model.ClaudeEffortLow}}}, "sonnet", "effort: medium"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newContractInstall(t)
			tc.opts.SkipThemes = true
			c.run(tc.opts)
			fm := contractFrontmatter(t, c.read(c.agent("lsh-work.md")))
			if line, _ := contractLine(fm, "model: "); line != "model: "+tc.wantModel {
				t.Fatalf("model line = %q", line)
			}
			line, has := contractLine(fm, "effort")
			if line != tc.wantEffort || has != (tc.wantEffort != "") {
				t.Fatalf("effort line = %q (present %v), want %q", line, has, tc.wantEffort)
			}
			for _, l := range fm {
				if strings.TrimSpace(l) == "" {
					t.Fatal("dropping the effort line left a blank frontmatter line")
				}
			}
		})
	}
}

func TestContractAdapterWithoutModelResolverKeepsModelPlaceholders(t *testing.T) {
	c := newContractInstall(t)
	c.adapter = contractWrappedAdapter{Adapter: c.adapter}
	c.run(reviewassets.InstallOptions{SkipThemes: true})
	body := c.read(c.agent("lsh-work.md"))
	if !strings.Contains(body, "model: {{CLAUDE_MODEL}}\n{{CLAUDE_EFFORT_FRONTMATTER}}\n") {
		t.Fatal("model placeholders were resolved without a model resolver")
	}
	if strings.Contains(body, "{{ENGRAM_TOOL_PREFIX}}") || !strings.Contains(body, "<!-- lsh:remote-authorization -->") {
		t.Fatal("the runtime-independent rendering steps did not run")
	}
}

func TestContractUnknownFilesAreSkippedAndNeverAdopted(t *testing.T) {
	c := newContractInstall(t)
	// Learn the rendered bytes from a throwaway install.
	ref := newContractInstall(t)
	ref.run(reviewassets.InstallOptions{SkipThemes: true})

	c.write(c.agent("lsh-fix.md"), "mine")
	c.write(c.agent("lsh-work.md"), ref.read(ref.agent("lsh-work.md"))) // matching bytes, but no ledger
	c.write(c.agent("notes.md"), "unrelated")
	res := c.run(reviewassets.InstallOptions{SkipThemes: true})
	if !reflect.DeepEqual(res.Skipped, []string{c.agent("lsh-fix.md"), c.agent("lsh-work.md")}) {
		t.Fatalf("Skipped = %v, want the two pre-existing files in manifest order", res.Skipped)
	}
	if c.read(c.agent("lsh-fix.md")) != "mine" || c.read(c.agent("notes.md")) != "unrelated" {
		t.Fatal("a user file was rewritten")
	}
	files := c.ledgerFiles()
	if len(files) != 4 {
		t.Fatalf("ledger tracks %d files, want the four it wrote", len(files))
	}
	for _, name := range []string{"lsh-fix.md", "lsh-work.md", "notes.md"} {
		if _, ok := files[name]; ok {
			t.Errorf("%s was adopted into the ledger", name)
		}
	}
	for _, path := range res.Files {
		if path == c.agent("lsh-fix.md") || path == c.agent("lsh-work.md") {
			t.Errorf("skipped file %s reported as written", path)
		}
	}
	again := c.run(reviewassets.InstallOptions{SkipThemes: true})
	if again.Changed || len(again.Files) != 0 || len(again.Skipped) != 2 {
		t.Fatalf("second run = %+v, want no change and the same two skips", again)
	}
}

func TestContractAllSkippedCreatesNoLedger(t *testing.T) {
	c := newContractInstall(t)
	for _, name := range contractAgentNames {
		c.write(c.agent(name), "mine "+name)
	}
	before := contractTree(t, c.home)
	res := c.run(reviewassets.InstallOptions{SkipThemes: true})
	if res.Changed || len(res.Files) != 0 || len(res.Skipped) != len(contractAgentNames) {
		t.Fatalf("result = %+v", res)
	}
	if !reflect.DeepEqual(contractTree(t, c.home), before) {
		t.Fatal("an install with nothing to own changed the tree")
	}
}

func TestContractOwnedFilesFollowTheLedgerHash(t *testing.T) {
	c := newContractInstall(t)
	c.run(reviewassets.InstallOptions{SkipThemes: true})
	rendered := c.read(c.agent("lsh-verify.md"))
	recorded := c.ledgerFiles()

	// Edited by the user: kept, reported, hash left as recorded.
	c.write(c.agent("lsh-verify.md"), "edited")
	// Deleted by the user: written again.
	if err := os.Remove(c.agent("lsh-fix.md")); err != nil {
		t.Fatal(err)
	}
	ledgerBefore := c.read(c.ledger)
	res := c.run(reviewassets.InstallOptions{SkipThemes: true})
	if !reflect.DeepEqual(res.Skipped, []string{c.agent("lsh-verify.md")}) || !reflect.DeepEqual(res.Files, []string{c.agent("lsh-fix.md")}) || !res.Changed {
		t.Fatalf("result = %+v", res)
	}
	if c.read(c.agent("lsh-verify.md")) != "edited" || c.read(c.ledger) != ledgerBefore {
		t.Fatal("an edited file was overwritten or the ledger was rewritten")
	}
	if contractSum(c.read(c.agent("lsh-fix.md"))) != recorded["lsh-fix.md"] {
		t.Fatal("the restored file does not match its recorded hash")
	}

	// Putting the recorded bytes back makes the file owned again.
	c.write(c.agent("lsh-verify.md"), rendered)
	res = c.run(reviewassets.InstallOptions{SkipThemes: true, CodeGraphGuidanceMarkdown: "G"})
	if len(res.Skipped) != 0 || c.read(c.agent("lsh-verify.md")) == rendered {
		t.Fatalf("a file matching its recorded hash was not updated: %+v", res)
	}
}

func TestContractLedgerIsValidatedBeforeAnyWrite(t *testing.T) {
	hash := strings.Repeat("ab", 32)
	for _, tc := range []struct{ name, body, want string }{
		{"not json", "{", "decode ownership ledger: unexpected end of JSON input"},
		{"wrong version", `{"version":2,"files":{}}`, "unsupported ownership ledger version or missing files"},
		{"missing files", `{"version":1}`, "unsupported ownership ledger version or missing files"},
		{"unknown name", `{"version":1,"files":{"notes.md":"` + hash + `"}}`, `invalid ownership ledger entry "notes.md"`},
		{"bad hash", `{"version":1,"files":{"lsh-work.md":"abc"}}`, `invalid ownership ledger entry "lsh-work.md"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newContractInstall(t)
			c.write(c.ledger, tc.body)
			c.write(c.agent("lsh-work.md"), "mine")
			before := contractTree(t, c.home)
			res, err := reviewassets.InstallNativeAgents(c.home, c.adapter, reviewassets.InstallOptions{})
			if err == nil || err.Error() != tc.want {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if res.Changed || len(res.Files) != 0 || len(res.Skipped) != 0 {
				t.Fatalf("result = %+v", res)
			}
			if !reflect.DeepEqual(contractTree(t, c.home), before) {
				t.Fatal("a rejected ledger still let the installer change files")
			}
		})
	}
	// A retired name is an allowed ledger entry.
	c := newContractInstall(t)
	c.write(c.ledger, `{"version":1,"files":{"review-risk.md":"`+hash+`"}}`)
	c.run(reviewassets.InstallOptions{SkipThemes: true})
}

func TestContractUnusableAgentPathsFailWithoutChanges(t *testing.T) {
	t.Run("symlinked agent file", func(t *testing.T) {
		c := newContractInstall(t)
		target := filepath.Join(c.home, "elsewhere.md")
		c.write(target, "target")
		if err := os.MkdirAll(c.agents, 0o755); err != nil {
			t.Fatal(err)
		}
		link := c.agent("lsh-verify.md")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		c.write(c.agent("lsh-explore.md"), "mine")
		before := contractTree(t, c.home)
		res, err := reviewassets.InstallNativeAgents(c.home, c.adapter, reviewassets.InstallOptions{})
		if err == nil || err.Error() != `refuse symlink mutation journal path "`+link+`"` {
			t.Fatalf("error = %v", err)
		}
		// Files examined before the failure are still reported as skipped.
		if res.Changed || len(res.Files) != 0 || !reflect.DeepEqual(res.Skipped, []string{c.agent("lsh-explore.md")}) {
			t.Fatalf("result = %+v", res)
		}
		if !reflect.DeepEqual(contractTree(t, c.home), before) {
			t.Fatal("the tree changed")
		}
	})
	t.Run("directory in an agent's place", func(t *testing.T) {
		c := newContractInstall(t)
		if err := os.MkdirAll(c.agent("lsh-fix.md"), 0o755); err != nil {
			t.Fatal(err)
		}
		before := contractTree(t, c.home)
		_, err := reviewassets.InstallNativeAgents(c.home, c.adapter, reviewassets.InstallOptions{})
		if err == nil || !strings.HasPrefix(err.Error(), "capture native agent lsh-fix.md: ") {
			t.Fatalf("error = %v", err)
		}
		if !reflect.DeepEqual(contractTree(t, c.home), before) {
			t.Fatal("the tree changed")
		}
	})
	t.Run("agents directory cannot be created", func(t *testing.T) {
		c := newContractInstall(t)
		c.write(filepath.Join(c.home, ".claude"), "file")
		_, err := reviewassets.InstallNativeAgents(c.home, c.adapter, reviewassets.InstallOptions{})
		if err == nil || !strings.HasPrefix(err.Error(), "create native agents directory: ") {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestContractUnsupportedRuntimeAndEmptyDirectory(t *testing.T) {
	c := newContractInstall(t)
	res, err := reviewassets.InstallNativeAgents(c.home, contractWrappedAdapter{Adapter: c.adapter, id: "other-agent"}, reviewassets.InstallOptions{})
	if err == nil || err.Error() != "unsupported native agent runtime: other-agent" || !reflect.DeepEqual(res, reviewassets.InstallResult{}) {
		t.Fatalf("unsupported runtime = %+v, %v", res, err)
	}
	empty := ""
	res, err = reviewassets.InstallNativeAgents(c.home, contractWrappedAdapter{Adapter: c.adapter, agentDir: &empty}, reviewassets.InstallOptions{})
	if err == nil || err.Error() != "empty native agents directory" || !reflect.DeepEqual(res, reviewassets.InstallResult{}) {
		t.Fatalf("empty directory = %+v, %v", res, err)
	}
	if entries, _ := os.ReadDir(c.home); len(entries) != 0 {
		t.Fatal("a refused install created files")
	}
}

func TestContractRetiredAgentsAreRemovedOnlyWhileUnmodified(t *testing.T) {
	c := newContractInstall(t)
	c.run(reviewassets.InstallOptions{SkipThemes: true})
	files := c.ledgerFiles()
	c.write(c.agent("review-risk.md"), "old risk")
	c.write(c.agent("review-refuter.md"), "edited refuter")
	c.write(c.agent("review-readability.md"), "never recorded")
	files["review-risk.md"] = contractSum("old risk")
	files["review-refuter.md"] = contractSum("recorded refuter")
	files["review-resilience.md"] = contractSum("already deleted")
	c.write(c.ledger, contractLedger(files))

	res := c.run(reviewassets.InstallOptions{SkipThemes: true})
	if !res.Changed || !reflect.DeepEqual(res.Files, []string{c.agent("review-risk.md"), c.ledger}) || len(res.Skipped) != 0 {
		t.Fatalf("result = %+v", res)
	}
	if _, err := os.Stat(c.agent("review-risk.md")); !os.IsNotExist(err) {
		t.Fatal("the unmodified retired agent was kept")
	}
	if c.read(c.agent("review-refuter.md")) != "edited refuter" || c.read(c.agent("review-readability.md")) != "never recorded" {
		t.Fatal("an edited or unrecorded retired agent was removed")
	}
	after := c.ledgerFiles()
	if len(after) != len(contractAgentNames) {
		t.Fatalf("ledger = %v, want only the shipped agents", after)
	}
	for _, name := range contractRetiredNames {
		if _, ok := after[name]; ok {
			t.Errorf("%s still tracked", name)
		}
	}
	if again := c.run(reviewassets.InstallOptions{SkipThemes: true}); again.Changed || len(again.Files) != 0 {
		t.Fatalf("second run = %+v", again)
	}
}

func TestContractLedgerHoldingOnlyRetiredEntriesIsRemoved(t *testing.T) {
	c := newContractInstall(t)
	for _, name := range contractAgentNames {
		c.write(c.agent(name), "mine "+name)
	}
	c.write(c.agent("review-risk.md"), "old risk")
	c.write(c.ledger, contractLedger(map[string]string{"review-risk.md": contractSum("old risk")}))
	res := c.run(reviewassets.InstallOptions{SkipThemes: true})
	if !res.Changed || !reflect.DeepEqual(res.Files, []string{c.agent("review-risk.md"), c.ledger}) || len(res.Skipped) != len(contractAgentNames) {
		t.Fatalf("result = %+v", res)
	}
	for _, gone := range []string{c.agent("review-risk.md"), c.ledger} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("%s still exists", filepath.Base(gone))
		}
	}
}

func TestContractThemeFailureRollsBackAgentsAndLedger(t *testing.T) {
	c := newContractInstall(t)
	c.write(c.agent("lsh-fix.md"), "mine")
	c.write(c.themes, "a file where the themes directory goes")
	before := contractTree(t, c.home)
	res, err := reviewassets.InstallNativeAgents(c.home, c.adapter, reviewassets.InstallOptions{})
	if err == nil || !strings.HasPrefix(err.Error(), "create themes directory: ") {
		t.Fatalf("error = %v", err)
	}
	if res.Changed || len(res.Files) != 0 || !reflect.DeepEqual(res.Skipped, []string{c.agent("lsh-fix.md")}) {
		t.Fatalf("result = %+v, want only the skips", res)
	}
	if !reflect.DeepEqual(contractTree(t, c.home), before) {
		t.Fatal("agents or the ledger survived a failed theme install")
	}
}

func TestContractInstallThemes(t *testing.T) {
	c := newContractInstall(t)
	res, err := reviewassets.InstallThemes(c.home, contractWrappedAdapter{Adapter: c.adapter, id: "other-agent"})
	if err != nil || !reflect.DeepEqual(res, reviewassets.InstallResult{}) {
		t.Fatalf("other runtime = %+v, %v", res, err)
	}
	if entries, _ := os.ReadDir(c.home); len(entries) != 0 {
		t.Fatal("a runtime without themes created files")
	}

	dark, light := filepath.Join(c.themes, "leash-dark.json"), filepath.Join(c.themes, "leash-light.json")
	res, err = reviewassets.InstallThemes(c.home, c.adapter)
	if err != nil || !res.Changed || !reflect.DeepEqual(res.Files, []string{dark, light}) || len(res.Skipped) != 0 {
		t.Fatalf("first run = %+v, %v", res, err)
	}
	res, err = reviewassets.InstallThemes(c.home, c.adapter)
	if err != nil || res.Changed || len(res.Files) != 0 {
		t.Fatalf("second run = %+v, %v", res, err)
	}

	// Themes have no ownership record: an edited theme is overwritten.
	c.write(light, `{"name":"edited"}`)
	c.write(filepath.Join(c.themes, "user.json"), "{}")
	res, err = reviewassets.InstallThemes(c.home, c.adapter)
	if err != nil || !res.Changed || !reflect.DeepEqual(res.Files, []string{light}) {
		t.Fatalf("after an edit = %+v, %v", res, err)
	}
	if c.read(light) != assets.MustRead("claude/themes/leash-light.json") || c.read(filepath.Join(c.themes, "user.json")) != "{}" {
		t.Fatal("the edited theme was not reset, or another theme was touched")
	}
	if _, err := os.Stat(filepath.Join(c.home, ".claude", "settings.json")); !os.IsNotExist(err) {
		t.Fatal("theme install wrote settings.json")
	}

	// A symlinked theme file is refused and nothing is written through it.
	target := filepath.Join(c.home, "theme-target.json")
	c.write(target, "target")
	if err := os.Remove(dark); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, dark); err != nil {
		t.Fatal(err)
	}
	res, err = reviewassets.InstallThemes(c.home, c.adapter)
	if err == nil || err.Error() != `refuse symlink mutation journal path "`+dark+`"` || !reflect.DeepEqual(res, reviewassets.InstallResult{}) {
		t.Fatalf("symlinked theme = %+v, %v", res, err)
	}
	if c.read(target) != "target" {
		t.Fatal("the symlink target was written")
	}
}

func TestContractInstallStatusLine(t *testing.T) {
	const fresh = "{\n  \"statusLine\": {\n    \"command\": \"bash ~/.claude/lsh-statusline.sh\",\n    \"type\": \"command\"\n  }\n}\n"
	c := newContractInstall(t)
	script := filepath.Join(c.home, ".claude", "lsh-statusline.sh")
	settings := filepath.Join(c.home, ".claude", "settings.json")

	res, err := reviewassets.InstallStatusLine(c.home, contractWrappedAdapter{Adapter: c.adapter, id: "other-agent"})
	if err != nil || !reflect.DeepEqual(res, reviewassets.InstallResult{}) {
		t.Fatalf("other runtime = %+v, %v", res, err)
	}
	if entries, _ := os.ReadDir(c.home); len(entries) != 0 {
		t.Fatal("a runtime without a status line created files")
	}

	res, err = reviewassets.InstallStatusLine(c.home, c.adapter)
	if err != nil || !res.Changed || !reflect.DeepEqual(res.Files, []string{script, settings}) || len(res.Skipped) != 0 {
		t.Fatalf("first run = %+v, %v", res, err)
	}
	if c.read(script) != assets.MustRead("claude/statusline/lsh-statusline.sh") {
		t.Fatal("the script differs from the embedded file")
	}
	if st, _ := os.Stat(script); st.Mode().Perm() != 0o755 {
		t.Fatalf("script mode = %v, want 0755", st.Mode().Perm())
	}
	if c.read(settings) != fresh {
		t.Fatalf("new settings = %q", c.read(settings))
	}
	if st, _ := os.Stat(settings); st.Mode().Perm() != 0o644 {
		t.Fatalf("new settings mode = %v, want 0644", st.Mode().Perm())
	}
	before := contractTree(t, c.home)
	res, err = reviewassets.InstallStatusLine(c.home, c.adapter)
	if err != nil || res.Changed || len(res.Files) != 0 || !reflect.DeepEqual(contractTree(t, c.home), before) {
		t.Fatalf("second run = %+v, %v", res, err)
	}

	// A drifted script is rewritten alone when the setting is already owned.
	c.write(script, "#!/bin/sh\n")
	res, err = reviewassets.InstallStatusLine(c.home, c.adapter)
	if err != nil || !reflect.DeepEqual(res.Files, []string{script}) || c.read(script) != assets.MustRead("claude/statusline/lsh-statusline.sh") {
		t.Fatalf("drifted script = %+v, %v", res, err)
	}
}

func TestContractInstallStatusLineReplacesForeignValueAndKeepsTheRest(t *testing.T) {
	for _, tc := range []struct{ name, line string }{
		{"foreign command", `{"type": "command", "command": "other"}`},
		{"owned command with an extra member", `{"type": "command", "command": "bash ~/.claude/lsh-statusline.sh", "padding": 0}`},
		{"owned command of another type", `{"type": "static", "command": "bash ~/.claude/lsh-statusline.sh"}`},
		{"not an object", `"bash ~/.claude/lsh-statusline.sh"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newContractInstall(t)
			settings := filepath.Join(c.home, ".claude", "settings.json")
			c.write(settings, "{\n  // keep me\n  \"model\": \"opus\",\n  \"statusLine\": "+tc.line+"\n}\n")
			if err := os.Chmod(settings, 0o600); err != nil {
				t.Fatal(err)
			}
			res, err := reviewassets.InstallStatusLine(c.home, c.adapter)
			if err != nil || !res.Changed || len(res.Files) != 2 || res.Files[1] != settings {
				t.Fatalf("result = %+v, %v", res, err)
			}
			got := c.read(settings)
			if !strings.Contains(got, "// keep me") || !strings.Contains(got, `"model": "opus"`) {
				t.Fatalf("settings lost a comment or a key: %s", got)
			}
			if strings.Contains(got, "padding") || strings.Contains(got, "other") || strings.Contains(got, "static") {
				t.Fatalf("the previous statusLine value was merged instead of replaced: %s", got)
			}
			if st, _ := os.Stat(settings); st.Mode().Perm() != 0o600 {
				t.Fatalf("settings mode = %v, want the existing 0600", st.Mode().Perm())
			}
			// The result is now recognized as owned.
			res, err = reviewassets.InstallStatusLine(c.home, c.adapter)
			if err != nil || res.Changed {
				t.Fatalf("second run = %+v, %v", res, err)
			}
			out, removed, err := reviewassets.RemoveStatusLineSetting([]byte(got))
			if err != nil || !removed || strings.Contains(string(out), "statusLine") || !strings.Contains(string(out), "// keep me") {
				t.Fatalf("RemoveStatusLineSetting on the installed result = %q, %v, %v", out, removed, err)
			}
		})
	}
}

func TestContractInstallStatusLineFailuresRestoreTheScript(t *testing.T) {
	t.Run("unparsable settings", func(t *testing.T) {
		c := newContractInstall(t)
		settings := filepath.Join(c.home, ".claude", "settings.json")
		c.write(settings, "{bad")
		before := contractTree(t, c.home)
		res, err := reviewassets.InstallStatusLine(c.home, c.adapter)
		if err == nil || !strings.HasPrefix(err.Error(), "set statusLine in "+settings+": ") || !reflect.DeepEqual(res, reviewassets.InstallResult{}) {
			t.Fatalf("result = %+v, %v", res, err)
		}
		if !reflect.DeepEqual(contractTree(t, c.home), before) {
			t.Fatal("the script written before the failure was not rolled back")
		}
	})
	t.Run("symlinked settings", func(t *testing.T) {
		c := newContractInstall(t)
		settings := filepath.Join(c.home, ".claude", "settings.json")
		target := filepath.Join(c.home, "real-settings.json")
		c.write(target, "{}")
		if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, settings); err != nil {
			t.Fatal(err)
		}
		before := contractTree(t, c.home)
		res, err := reviewassets.InstallStatusLine(c.home, c.adapter)
		if err == nil || err.Error() != `refuse symlink mutation journal path "`+settings+`"` || !reflect.DeepEqual(res, reviewassets.InstallResult{}) {
			t.Fatalf("result = %+v, %v", res, err)
		}
		if !reflect.DeepEqual(contractTree(t, c.home), before) {
			t.Fatal("the tree changed")
		}
	})
	t.Run("directory in the settings' place", func(t *testing.T) {
		c := newContractInstall(t)
		settings := filepath.Join(c.home, ".claude", "settings.json")
		if err := os.MkdirAll(settings, 0o755); err != nil {
			t.Fatal(err)
		}
		before := contractTree(t, c.home)
		_, err := reviewassets.InstallStatusLine(c.home, c.adapter)
		if err == nil || !strings.HasPrefix(err.Error(), "capture "+settings+": ") {
			t.Fatalf("error = %v", err)
		}
		if !reflect.DeepEqual(contractTree(t, c.home), before) {
			t.Fatal("the tree changed")
		}
	})
	t.Run("config directory cannot be created", func(t *testing.T) {
		c := newContractInstall(t)
		c.write(filepath.Join(c.home, ".claude"), "file")
		_, err := reviewassets.InstallStatusLine(c.home, c.adapter)
		if err == nil || !strings.HasPrefix(err.Error(), "create config directory: ") {
			t.Fatalf("error = %v", err)
		}
	})
}

func TestContractRemoveStatusLineSetting(t *testing.T) {
	const owned = `{"type":"command","command":"bash ~/.claude/lsh-statusline.sh"}`
	const refusal = " spelled with escapes or holding comments; remove the lsh status line yourself"
	for _, tc := range []struct {
		name, raw, want string
		removed         bool
		err             string
	}{
		{"owned, compact", `{"statusLine":` + owned + `,"a":1}`, `{"a":1}`, true, ""},
		{"owned, last member of an indented document", "{\n  \"a\": 1,\n  \"statusLine\": {\n    \"type\": \"command\",\n    \"command\": \"bash ~/.claude/lsh-statusline.sh\"\n  }\n}\n", "{\n  \"a\": 1\n}\n", true, ""},
		{"owned command with extra members goes whole", `{"statusLine":{"type":"command","command":"bash ~/.claude/lsh-statusline.sh","padding":0}}`, `{}`, true, ""},
		{"owned command of any type", `{"statusLine":{"type":"static","command":"bash ~/.claude/lsh-statusline.sh"}}`, `{}`, true, ""},
		{"foreign command", `{"statusLine":{"type":"command","command":"other"}}`, "", false, ""},
		{"command with different spacing is foreign", `{"statusLine":{"type":"command","command":"bash  ~/.claude/lsh-statusline.sh"}}`, "", false, ""},
		{"string value", `{"statusLine":"bash ~/.claude/lsh-statusline.sh"}`, "", false, ""},
		{"no statusLine", `{"a":1}`, "", false, ""},
		{"empty input", ``, "", false, ""},
		{"invalid json", `{bad`, "", false, "invalid character 'b' looking for beginning of object key string"},
		{"comment inside the member", "{\n  \"statusLine\": {\n    \"type\": \"command\", // c\n    \"command\": \"bash ~/.claude/lsh-statusline.sh\"\n  }\n}\n", "", false, "refuse to remove statusLine members [type command]" + refusal},
		{"escaped member name", "{\n  \"statusLine\": {\n    \"ty\\u0070e\": \"command\",\n    \"command\": \"bash ~/.claude/lsh-statusline.sh\"\n  }\n}\n", "", false, "refuse to remove statusLine members [type]" + refusal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, removed, err := reviewassets.RemoveStatusLineSetting([]byte(tc.raw))
			want := tc.want
			if !tc.removed {
				want = tc.raw // every refusal and every no-op hands the input back
			}
			if string(out) != want || removed != tc.removed {
				t.Fatalf("got %q, %v; want %q, %v", out, removed, want, tc.removed)
			}
			if (err == nil) != (tc.err == "") || (err != nil && err.Error() != tc.err) {
				t.Fatalf("error = %v, want %q", err, tc.err)
			}
		})
	}
}
