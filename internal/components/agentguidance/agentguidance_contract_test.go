package agentguidance_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance/legacypilot"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const (
	contractOrchestratorOpen  = "<!-- lsh:orchestrator -->"
	contractOrchestratorClose = "<!-- /lsh:orchestrator -->"
	contractRoutingOpen       = "<!-- lsh:agent-routing -->"
	contractRoutingClose      = "<!-- /lsh:agent-routing -->"
	contractRemoteOpen        = "<!-- lsh:remote-authorization -->"
	contractRemoteClose       = "<!-- /lsh:remote-authorization -->"
	contractLedgerName        = ".lsh-orchestrator-module-ownership.json"
)

var (
	contractRuleNames  = []string{"lsh-orchestrator.md", "lsh-odd.md", "lsh-safety.md"}
	contractSkillNames = []string{
		"lsh-review-lifecycle", "lsh-review-stop-codes", "lsh-verification", "lsh-writer-handoff",
		"lsh-skill-discovery", "lsh-maintenance-workflows", "lsh-blocking-prompts", "lsh-odd-reference", "lsh-odd-feature-tracking",
	}
	contractModuleNames = []string{"delegation", "verification", "maintenance", "tracking", "memory", "writer", "prompts", "skills"}
)

// contractSource is a review contract source with recognisable parts.
func contractSource(agent model.AgentID) (agentguidance.ReviewContract, error) {
	return agentguidance.ReviewContract{
		BeforeStopCodes: "CONTRACT-BEFORE for " + string(agent),
		StopCodes:       "### CONTRACT-STOP-CODES",
		AfterStopCodes:  "## CONTRACT-AFTER",
	}, nil
}

func contractOptions(global bool) agentguidance.RoutingOptions {
	return agentguidance.RoutingOptions{ReviewContract: contractSource, ClaudeGlobalModules: global}
}

func contractRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func contractWrite(t *testing.T, path, content string, mode fs.FileMode) {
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

func contractMode(t *testing.T, path string) fs.FileMode {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

// contractTree maps every file under root (slash-separated, relative) to its
// content; a symlink is recorded by its target.
func contractTree(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		switch {
		case entry.Type()&fs.ModeSymlink != 0:
			target, _ := os.Readlink(path)
			tree[rel] = "-> " + target
		case entry.IsDir():
			tree[rel+"/"] = ""
		default:
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return readErr
			}
			tree[rel] = string(data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func contractGlobalPaths(home string) []string {
	config := filepath.Join(home, ".claude")
	paths := contractModulePaths(home)
	for _, name := range contractRuleNames {
		paths = append(paths, filepath.Join(config, "rules", name))
	}
	for _, name := range contractSkillNames {
		paths = append(paths, filepath.Join(config, "skills", name, "SKILL.md"))
	}
	return paths
}

func contractModulePaths(home string) []string {
	config := filepath.Join(home, ".claude")
	paths := []string{filepath.Join(config, "CLAUDE.md")}
	for _, name := range contractModuleNames {
		paths = append(paths, filepath.Join(config, "lsh", "orchestrator", "orchestrator-"+name+".md"))
	}
	return append(paths, filepath.Join(config, "lsh", "orchestrator", contractLedgerName))
}

func contractInstalledFiles(home string) []string {
	return contractGlobalPaths(home)[10:]
}

func TestContractIdentifiersAndSentinels(t *testing.T) {
	if agentguidance.RoutingSectionID != "agent-routing" || agentguidance.OrchestratorSectionID != "orchestrator" {
		t.Fatalf("section ids = %q, %q", agentguidance.RoutingSectionID, agentguidance.OrchestratorSectionID)
	}
	if got := agentguidance.ErrInvalidTarget.Error(); got != "invalid routing guidance target directory" {
		t.Fatalf("ErrInvalidTarget = %q", got)
	}
	if got := agentguidance.ErrMissingReviewContract.Error(); got != "review execution contract source is not configured" {
		t.Fatalf("ErrMissingReviewContract = %q", got)
	}
}

func TestContractOwnedNameInventories(t *testing.T) {
	skills, rules := agentguidance.ClaudeGlobalSkillNames(), agentguidance.ClaudeGlobalRuleNames()
	if !reflect.DeepEqual(skills, contractSkillNames) {
		t.Fatalf("ClaudeGlobalSkillNames() = %v", skills)
	}
	if !reflect.DeepEqual(rules, contractRuleNames) {
		t.Fatalf("ClaudeGlobalRuleNames() = %v", rules)
	}
	skills[0], rules[0] = "mutated", "mutated"
	if agentguidance.ClaudeGlobalSkillNames()[0] != contractSkillNames[0] || agentguidance.ClaudeGlobalRuleNames()[0] != contractRuleNames[0] {
		t.Fatal("the inventories share their backing arrays with callers")
	}
}

func TestContractReviewContractWhole(t *testing.T) {
	contract := agentguidance.ReviewContract{BeforeStopCodes: "a", StopCodes: "b", AfterStopCodes: "c"}
	if got := contract.Whole(); got != "a\n\nb\n\nc" {
		t.Fatalf("Whole() = %q", got)
	}
	if got := (agentguidance.ReviewContract{}).Whole(); got != "\n\n\n\n" {
		t.Fatalf("zero Whole() = %q", got)
	}
}

func TestContractInjectRemoteAuthorization(t *testing.T) {
	body := strings.TrimSpace(assets.MustRead("generic/remote-authorization-contract.md"))
	block := contractRemoteOpen + "\n" + body + "\n" + contractRemoteClose + "\n"

	if got := agentguidance.InjectRemoteAuthorization(""); got != block {
		t.Fatalf("InjectRemoteAuthorization(\"\") = %q, want the bare managed block", got)
	}
	withText := agentguidance.InjectRemoteAuthorization("# Mine\n")
	if withText != "# Mine\n\n"+block {
		t.Fatalf("InjectRemoteAuthorization appended %q", withText)
	}
	if again := agentguidance.InjectRemoteAuthorization(withText); again != withText {
		t.Fatal("a second projection changed the prompt")
	}
	stale := "top\n" + contractRemoteOpen + "\nold text\n" + contractRemoteClose + "\nbottom\n"
	if got := agentguidance.InjectRemoteAuthorization(stale); got != "top\n"+contractRemoteOpen+"\n"+body+"\n"+contractRemoteClose+"\nbottom\n" {
		t.Fatalf("a stale block was not replaced in place: %q", got)
	}
}

func TestContractRoutingPaths(t *testing.T) {
	home := t.TempDir()
	core := filepath.Join(home, ".claude", "CLAUDE.md")

	paths, err := agentguidance.RoutingPathsWithOptions(home, model.AgentClaudeCode, agentguidance.RoutingOptions{})
	if err != nil || !reflect.DeepEqual(paths, []string{core}) {
		t.Fatalf("single-file paths = %v, %v", paths, err)
	}
	paths, err = agentguidance.RoutingPathsWithOptions(home, model.AgentClaudeCode, agentguidance.RoutingOptions{ClaudeGlobalModules: true})
	if err != nil || !reflect.DeepEqual(paths, contractGlobalPaths(home)) {
		t.Fatalf("global paths = %v, %v\nwant %v", paths, err, contractGlobalPaths(home))
	}
	if len(paths) != 22 {
		t.Fatalf("global delivery plans %d paths, want 22", len(paths))
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("planning touched the disk: %v, %v", entries, err)
	}

	// The single-file delivery accepts a relative root; the global one does not.
	paths, err = agentguidance.RoutingPathsWithOptions("rel", model.AgentClaudeCode, agentguidance.RoutingOptions{})
	if err != nil || !reflect.DeepEqual(paths, []string{filepath.Join("rel", ".claude", "CLAUDE.md")}) {
		t.Fatalf("relative single-file paths = %v, %v", paths, err)
	}
}

func TestContractRoutingTargetErrors(t *testing.T) {
	for _, tc := range []struct {
		name, target string
		agent        model.AgentID
		options      agentguidance.RoutingOptions
		message      string
		invalid      bool
	}{
		{"empty target", "", model.AgentClaudeCode, contractOptions(false), `invalid routing guidance target directory: ""`, true},
		{"blank target", " \t", model.AgentClaudeCode, contractOptions(true), `invalid routing guidance target directory: " \t"`, true},
		{"relative global target", "rel", model.AgentClaudeCode, contractOptions(true),
			`invalid routing guidance target directory: claude-code global modules need an absolute config dir, got "rel/.claude"`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			paths, err := agentguidance.RoutingPathsWithOptions(tc.target, tc.agent, tc.options)
			if paths != nil || err == nil || err.Error() != tc.message || errors.Is(err, agentguidance.ErrInvalidTarget) != tc.invalid {
				t.Fatalf("RoutingPathsWithOptions = %v, %v; want %q", paths, err, tc.message)
			}
			result, err := agentguidance.InjectRoutingWithOptions(tc.target, tc.agent, tc.options)
			if !reflect.DeepEqual(result, agentguidance.Result{}) || err == nil || err.Error() != tc.message {
				t.Fatalf("InjectRoutingWithOptions = %+v, %v; want %q", result, err, tc.message)
			}
		})
	}

	home := t.TempDir()
	for _, agent := range []model.AgentID{"", "opencode", "Claude-Code"} {
		paths, err := agentguidance.RoutingPathsWithOptions(home, agent, contractOptions(true))
		prefix := `resolve routing guidance adapter for "` + string(agent) + `": `
		if paths != nil || err == nil || !strings.HasPrefix(err.Error(), prefix) || errors.Is(err, agentguidance.ErrInvalidTarget) {
			t.Errorf("RoutingPathsWithOptions(%q) = %v, %v; want an adapter error", agent, paths, err)
		}
		result, err := agentguidance.InjectRoutingWithOptions(home, agent, contractOptions(false))
		if !reflect.DeepEqual(result, agentguidance.Result{}) || err == nil || !strings.HasPrefix(err.Error(), `render orchestrator for "`+string(agent)+`": `) {
			t.Errorf("InjectRoutingWithOptions(%q) = %+v, %v; want a render error", agent, result, err)
		}
		if _, err := agentguidance.RenderOrchestratorWithSource(agent, contractSource); err == nil || !strings.HasPrefix(err.Error(), `render orchestrator for "`+string(agent)+`": `) {
			t.Errorf("RenderOrchestratorWithSource(%q) error = %v", agent, err)
		}
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("a rejected call touched the disk: %v, %v", entries, err)
	}
}

func TestContractReviewContractSourceFailures(t *testing.T) {
	cause := errors.New("contract unavailable")
	for _, tc := range []struct {
		name    string
		source  agentguidance.ReviewContractSource
		message string
		is      error
	}{
		{"source error", func(model.AgentID) (agentguidance.ReviewContract, error) {
			return agentguidance.ReviewContract{}, cause
		},
			`render orchestrator for "claude-code": contract unavailable`, cause},
		{"blank first part", func(model.AgentID) (agentguidance.ReviewContract, error) {
			return agentguidance.ReviewContract{BeforeStopCodes: " \n", StopCodes: "### codes", AfterStopCodes: "tail"}, nil
		}, `render orchestrator for "claude-code": review execution contract source is not configured`, agentguidance.ErrMissingReviewContract},
		{"blank stop codes", func(model.AgentID) (agentguidance.ReviewContract, error) {
			return agentguidance.ReviewContract{BeforeStopCodes: "before", StopCodes: "", AfterStopCodes: "tail"}, nil
		}, `render orchestrator for "claude-code": review execution contract source is not configured`, agentguidance.ErrMissingReviewContract},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, global := range []bool{false, true} {
				home := t.TempDir()
				result, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode,
					agentguidance.RoutingOptions{ReviewContract: tc.source, ClaudeGlobalModules: global})
				if !reflect.DeepEqual(result, agentguidance.Result{}) || err == nil || err.Error() != tc.message || !errors.Is(err, tc.is) {
					t.Fatalf("global=%v: InjectRoutingWithOptions = %+v, %v; want %q", global, result, err, tc.message)
				}
				if entries, readErr := os.ReadDir(home); readErr != nil || len(entries) != 0 {
					t.Fatalf("global=%v: a failed render wrote %v", global, entries)
				}
			}
			if text, err := agentguidance.RenderOrchestratorWithSource(model.AgentClaudeCode, tc.source); text != "" || err == nil || err.Error() != tc.message {
				t.Fatalf("RenderOrchestratorWithSource = %q, %v", text, err)
			}
		})
	}

	// The render runs before the target is validated.
	_, err := agentguidance.InjectRoutingWithOptions("", model.AgentClaudeCode, agentguidance.RoutingOptions{
		ReviewContract: func(model.AgentID) (agentguidance.ReviewContract, error) {
			return agentguidance.ReviewContract{}, cause
		},
	})
	if !errors.Is(err, cause) {
		t.Fatalf("blank target with a failing source = %v, want the source error first", err)
	}

	// An empty tail is accepted.
	home := t.TempDir()
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, agentguidance.RoutingOptions{
		ReviewContract: func(model.AgentID) (agentguidance.ReviewContract, error) {
			return agentguidance.ReviewContract{BeforeStopCodes: "before", StopCodes: "### codes"}, nil
		},
	}); err != nil {
		t.Fatalf("a contract with an empty tail was refused: %v", err)
	}
}

func TestContractSingleFileDelivery(t *testing.T) {
	home := t.TempDir()
	core := filepath.Join(home, ".claude", "CLAUDE.md")
	var asked []model.AgentID
	options := agentguidance.RoutingOptions{ReviewContract: func(agent model.AgentID) (agentguidance.ReviewContract, error) {
		asked = append(asked, agent)
		return contractSource(agent)
	}}

	result, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, options)
	if err != nil || !result.Changed || !reflect.DeepEqual(result.Files, []string{core}) {
		t.Fatalf("first inject = %+v, %v", result, err)
	}
	for _, agent := range asked {
		if agent != model.AgentClaudeCode {
			t.Fatalf("the source was asked for %q", agent)
		}
	}
	if len(asked) == 0 {
		t.Fatal("the review contract source was never called")
	}
	if got := contractMode(t, core); got != 0o644 {
		t.Fatalf("new prompt file mode = %v, want 0644", got)
	}
	if tree := contractTree(t, home); len(tree) != 3 {
		t.Fatalf("single-file delivery wrote more than the prompt file: %v", tree)
	}

	prompt := contractRead(t, core)
	orchestrator, err := agentguidance.RenderOrchestratorWithSource(model.AgentClaudeCode, contractSource)
	if err != nil {
		t.Fatal(err)
	}
	head := contractOrchestratorOpen + "\n" + strings.TrimRight(orchestrator, "\n") + "\n" + contractOrchestratorClose + "\n\n" + contractRoutingOpen + "\n"
	if !strings.HasPrefix(prompt, head) {
		t.Fatalf("prompt does not open with the orchestrator block followed by the routing block:\n%.300s", prompt)
	}
	remote := contractRemoteOpen + "\n" + strings.TrimSpace(assets.MustRead("generic/remote-authorization-contract.md")) + "\n" + contractRemoteClose + "\n"
	if !strings.HasSuffix(prompt, "\n\n"+remote+contractRoutingClose+"\n") {
		t.Fatalf("prompt does not end with the remote authorization block nested in the routing block:\n%s", prompt[len(prompt)-300:])
	}
	for _, marker := range []string{contractOrchestratorOpen, contractOrchestratorClose, contractRoutingOpen, contractRoutingClose, contractRemoteOpen, contractRemoteClose} {
		if strings.Count(prompt, marker) != 1 {
			t.Fatalf("marker %s appears %d times", marker, strings.Count(prompt, marker))
		}
	}
	for _, part := range []string{"CONTRACT-BEFORE for claude-code", "### CONTRACT-STOP-CODES", "## CONTRACT-AFTER"} {
		if !strings.Contains(prompt, part) {
			t.Errorf("prompt lacks the review contract part %q", part)
		}
	}
	if strings.Contains(prompt, "{{") || strings.Contains(prompt, "<!-- b:") {
		t.Error("prompt carries a placeholder or a behavior anchor")
	}

	again, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, options)
	if err != nil || again.Changed || !reflect.DeepEqual(again.Files, []string{core}) {
		t.Fatalf("second inject = %+v, %v; want unchanged and the same file listed", again, err)
	}
	if contractRead(t, core) != prompt {
		t.Fatal("second inject changed the prompt")
	}
}

func TestContractSingleFileDeliveryKeepsUserTextAndMode(t *testing.T) {
	home := t.TempDir()
	core := filepath.Join(home, ".claude", "CLAUDE.md")
	contractWrite(t, core, "# Mine\n\n"+contractOrchestratorOpen+"\nstale orchestrator\n"+contractOrchestratorClose+"\n\nbetween\n\n"+
		contractRoutingOpen+"\nstale routing\n"+contractRoutingClose+"\n\ntail\n", 0o600)

	result, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, contractOptions(false))
	if err != nil || !result.Changed {
		t.Fatalf("inject = %+v, %v", result, err)
	}
	prompt := contractRead(t, core)
	if !strings.HasPrefix(prompt, "# Mine\n\n"+contractOrchestratorOpen+"\n") || !strings.HasSuffix(prompt, contractRoutingClose+"\n\ntail\n") ||
		!strings.Contains(prompt, contractOrchestratorClose+"\n\nbetween\n\n"+contractRoutingOpen+"\n") || strings.Contains(prompt, "stale") {
		t.Fatalf("user text around the managed blocks was not preserved in place:\n%.200s", prompt)
	}
	if got := contractMode(t, core); got != 0o600 {
		t.Fatalf("existing prompt file mode = %v, want the 0600 it had", got)
	}
}

func TestContractOrchestratorBlockGoesAheadOfAnExistingRoutingBlock(t *testing.T) {
	home := t.TempDir()
	core := filepath.Join(home, ".claude", "CLAUDE.md")
	contractWrite(t, core, "# Mine\n\n"+contractRoutingOpen+"\nstale routing\n"+contractRoutingClose+"\n\ntail\n", 0o644)

	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, contractOptions(false)); err != nil {
		t.Fatal(err)
	}
	orchestrator, err := agentguidance.RenderOrchestratorWithSource(model.AgentClaudeCode, contractSource)
	if err != nil {
		t.Fatal(err)
	}
	prompt := contractRead(t, core)
	want := "# Mine\n\n" + contractOrchestratorOpen + "\n" + strings.TrimRight(orchestrator, "\n") + "\n" + contractOrchestratorClose + "\n\n" + contractRoutingOpen + "\n"
	if !strings.HasPrefix(prompt, want) || !strings.HasSuffix(prompt, contractRoutingClose+"\n\ntail\n") {
		t.Fatalf("orchestrator block was not inserted directly ahead of the routing block:\n%.200s", prompt)
	}

	// A routing marker that does not start a line is not an insertion point:
	// the orchestrator block is appended at the end instead.
	contractWrite(t, core, "text "+contractRoutingOpen+"\nstale routing\n"+contractRoutingClose+"\n", 0o644)
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, contractOptions(false)); err != nil {
		t.Fatal(err)
	}
	prompt = contractRead(t, core)
	if !strings.HasPrefix(prompt, "text "+contractRoutingOpen+"\n") || strings.Index(prompt, contractOrchestratorOpen) < strings.Index(prompt, contractRoutingClose) {
		t.Fatalf("orchestrator block was not appended after an inline routing block:\n%.200s", prompt)
	}
}

var contractSkillShape = regexp.MustCompile(`(?s)\A---\nname: ([^\n]+)\ndescription: ("[^\n]*")\n---\n\n(.+)\z`)

func TestContractGlobalDelivery(t *testing.T) {
	home := t.TempDir()
	config := filepath.Join(home, ".claude")

	result, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, contractOptions(true))
	if err != nil || !result.Changed || !reflect.DeepEqual(result.Files, contractInstalledFiles(home)) {
		t.Fatalf("first global inject = %+v, %v\nwant files %v", result, err, contractInstalledFiles(home))
	}
	if _, err := os.Lstat(filepath.Join(config, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Fatalf("global delivery created CLAUDE.md: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(config, "lsh")); !os.IsNotExist(err) {
		t.Fatalf("global delivery created module storage: %v", err)
	}
	for _, path := range contractInstalledFiles(home) {
		if got := contractMode(t, path); got != 0o644 {
			t.Errorf("%s mode = %v, want 0644", path, got)
		}
		content := contractRead(t, path)
		if strings.Contains(content, "{{") || strings.Contains(content, "<!-- b:") {
			t.Errorf("%s carries a placeholder or a behavior anchor", path)
		}
	}

	safety := contractRead(t, filepath.Join(config, "rules", "lsh-safety.md"))
	if safety != agentguidance.InjectRemoteAuthorization("") {
		t.Fatalf("lsh-safety.md is not the bare remote authorization block:\n%s", safety)
	}
	for _, name := range contractSkillNames {
		match := contractSkillShape.FindStringSubmatch(contractRead(t, filepath.Join(config, "skills", name, "SKILL.md")))
		if match == nil || match[1] != name {
			t.Errorf("skill %s has no frontmatter naming itself", name)
		}
	}
	lifecycle := contractRead(t, filepath.Join(config, "skills", "lsh-review-lifecycle", "SKILL.md"))
	stopCodes := contractRead(t, filepath.Join(config, "skills", "lsh-review-stop-codes", "SKILL.md"))
	if !strings.Contains(lifecycle, "CONTRACT-BEFORE for claude-code") || !strings.Contains(lifecycle, "## CONTRACT-AFTER") || !strings.Contains(stopCodes, "### CONTRACT-STOP-CODES") {
		t.Error("the review skills do not carry the parts of the review contract")
	}

	again, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, contractOptions(true))
	if err != nil || again.Changed || len(again.Files) != 0 {
		t.Fatalf("second global inject = %+v, %v; want nothing changed and no files", again, err)
	}

	// Rules and skills carry no ownership record: an edited file is rewritten.
	edited := filepath.Join(config, "rules", "lsh-odd.md")
	original := contractRead(t, edited)
	contractWrite(t, edited, "my own rule\n", 0o600)
	third, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, contractOptions(true))
	if err != nil || !third.Changed || !reflect.DeepEqual(third.Files, []string{edited}) {
		t.Fatalf("inject over an edited rule = %+v, %v", third, err)
	}
	if contractRead(t, edited) != original || contractMode(t, edited) != 0o600 {
		t.Fatal("the edited rule was not rewritten with its existing mode")
	}
}

func TestContractGlobalDeliveryMigratesTheSingleFileLayout(t *testing.T) {
	home := t.TempDir()
	config := filepath.Join(home, ".claude")
	core := filepath.Join(config, "CLAUDE.md")
	contractWrite(t, core, "# Mine\n\nkeep me\n", 0o600)
	if err := legacypilot.Install(home); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(config, "lsh", "orchestrator")
	edited := filepath.Join(dir, legacypilot.ModuleFiles[0])
	contractWrite(t, edited, "user edit\n", 0o644)
	contractWrite(t, filepath.Join(dir, "notes.md"), "user notes\n", 0o644)

	result, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, contractOptions(true))
	if err != nil || !result.Changed {
		t.Fatalf("migrating inject = %+v, %v", result, err)
	}
	want := append(contractInstalledFiles(home), core)
	for _, name := range legacypilot.ModuleFiles[1:] {
		want = append(want, filepath.Join(dir, name))
	}
	want = append(want, filepath.Join(dir, contractLedgerName))
	if !reflect.DeepEqual(result.Files, want) {
		t.Fatalf("files = %v\nwant rules, skills, CLAUDE.md, retired modules, ledger: %v", result.Files, want)
	}
	if got := contractRead(t, core); got != "# Mine\n\nkeep me\n" || contractMode(t, core) != 0o600 {
		t.Fatalf("CLAUDE.md after migration = %q, want only the user text with its mode", got)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, entry := range entries {
		left = append(left, entry.Name())
	}
	sort.Strings(left)
	if !reflect.DeepEqual(left, []string{"notes.md", legacypilot.ModuleFiles[0]}) {
		t.Fatalf("module directory holds %v, want the edited module and the unknown file", left)
	}
	if contractRead(t, edited) != "user edit\n" {
		t.Fatal("the edited module was changed")
	}
}

func TestContractGlobalDeliveryRemovesEmptyModuleDirectories(t *testing.T) {
	home := t.TempDir()
	if err := legacypilot.Install(home); err != nil {
		t.Fatal(err)
	}
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, contractOptions(true)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(home, ".claude", "lsh")); !os.IsNotExist(err) {
		t.Fatalf("emptied module storage was kept: %v", err)
	}
	// CLAUDE.md held nothing but the managed blocks: it stays, empty.
	if got := contractRead(t, filepath.Join(home, ".claude", "CLAUDE.md")); got != "" {
		t.Fatalf("CLAUDE.md = %q, want an empty file", got)
	}
}

func TestContractGlobalDeliveryRefusesAnInvalidLedgerBeforeAnyWrite(t *testing.T) {
	for name, tc := range map[string]struct{ ledger, want string }{
		"malformed":       {"{", "decode ownership ledger"},
		"wrong version":   {`{"version":2,"files":{}}`, "unsupported ownership ledger"},
		"unknown file":    {`{"version":1,"files":{"notes.md":"` + strings.Repeat("a", 64) + `"}}`, "invalid ownership ledger entry"},
		"not a real file": {"", "ownership ledger is not a regular file"},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			ledger := filepath.Join(home, ".claude", "lsh", "orchestrator", contractLedgerName)
			if tc.ledger == "" {
				outside := filepath.Join(home, "outside.json")
				contractWrite(t, outside, `{"version":1,"files":{}}`, 0o644)
				if err := os.MkdirAll(filepath.Dir(ledger), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, ledger); err != nil {
					t.Fatal(err)
				}
			} else {
				contractWrite(t, ledger, tc.ledger, 0o644)
			}
			before := contractTree(t, home)

			result, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, contractOptions(true))
			if !reflect.DeepEqual(result, agentguidance.Result{}) || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("inject = %+v, %v; want an error containing %q", result, err, tc.want)
			}
			if after := contractTree(t, home); !reflect.DeepEqual(after, before) {
				t.Fatalf("a refused delivery changed the tree:\n%v\nwant\n%v", after, before)
			}
		})
	}
}

func TestContractModulePathsFollowTheLedger(t *testing.T) {
	home := t.TempDir()
	paths, err := agentguidance.ClaudeGlobalModulePaths(home)
	if paths != nil || err != nil {
		t.Fatalf("without a ledger = %v, %v; want nil, nil", paths, err)
	}

	// A user file where a module directory would be means there is no ledger.
	contractWrite(t, filepath.Join(home, ".claude", "lsh"), "a file\n", 0o644)
	if paths, err := agentguidance.ClaudeGlobalModulePaths(home); paths != nil || err != nil {
		t.Fatalf("with a file at lsh = %v, %v; want nil, nil", paths, err)
	}
	result, err := agentguidance.RetireClaudeGlobalModules(home, contractSource)
	if err != nil || !reflect.DeepEqual(result, agentguidance.Result{}) {
		t.Fatalf("retire with a file at lsh = %+v, %v", result, err)
	}

	paths, err = agentguidance.ClaudeGlobalModulePaths("rel")
	if paths != nil || !errors.Is(err, agentguidance.ErrInvalidTarget) ||
		err.Error() != `invalid routing guidance target directory: claude-code global modules need an absolute config dir, got "rel/.claude"` {
		t.Fatalf("relative home = %v, %v", paths, err)
	}
	if _, err := agentguidance.RetireClaudeGlobalModules("rel", contractSource); !errors.Is(err, agentguidance.ErrInvalidTarget) {
		t.Fatalf("retire with a relative home = %v", err)
	}

	installed := t.TempDir()
	if err := legacypilot.Install(installed); err != nil {
		t.Fatal(err)
	}
	paths, err = agentguidance.ClaudeGlobalModulePaths(installed)
	if err != nil || !reflect.DeepEqual(paths, contractModulePaths(installed)) || len(paths) != 10 {
		t.Fatalf("with a ledger = %v, %v\nwant %v", paths, err, contractModulePaths(installed))
	}

	// Only the ledger's presence is probed: its content is not read here.
	garbage := t.TempDir()
	contractWrite(t, filepath.Join(garbage, ".claude", "lsh", "orchestrator", contractLedgerName), "{", 0o644)
	if paths, err := agentguidance.ClaudeGlobalModulePaths(garbage); err != nil || len(paths) != 10 {
		t.Fatalf("with a malformed ledger = %v, %v; want the ten paths", paths, err)
	}
}

func TestContractRetireWithoutLedgerChangesNothing(t *testing.T) {
	home := t.TempDir()
	core := filepath.Join(home, ".claude", "CLAUDE.md")
	contractWrite(t, core, "# Mine\n", 0o644)
	contractWrite(t, filepath.Join(home, ".claude", "lsh", "orchestrator", "orchestrator-writer.md"), "unowned\n", 0o644)
	before := contractTree(t, home)

	// The source is not consulted: a nil one is fine here.
	result, err := agentguidance.RetireClaudeGlobalModules(home, nil)
	if err != nil || !reflect.DeepEqual(result, agentguidance.Result{}) {
		t.Fatalf("retire = %+v, %v; want a zero result", result, err)
	}
	if after := contractTree(t, home); !reflect.DeepEqual(after, before) {
		t.Fatal("retire without a ledger changed the tree")
	}
}

func TestContractRetireRestoresTheMonolithAndRemovesOwnedModules(t *testing.T) {
	home := t.TempDir()
	config := filepath.Join(home, ".claude")
	core := filepath.Join(config, "CLAUDE.md")
	dir := filepath.Join(config, "lsh", "orchestrator")
	contractWrite(t, core, "# Mine\n", 0o600)
	if err := legacypilot.Install(home); err != nil {
		t.Fatal(err)
	}
	// Stand in for a core that pointed at modules, edit one module and add a
	// file the ledger never knew.
	prompt := contractRead(t, core)
	begin, end := strings.Index(prompt, contractOrchestratorOpen), strings.Index(prompt, contractOrchestratorClose)
	contractWrite(t, core, prompt[:begin]+contractOrchestratorOpen+"\nmodule core\n"+prompt[end:], 0o600)
	edited := filepath.Join(dir, legacypilot.ModuleFiles[1])
	contractWrite(t, edited, "user edit\n", 0o644)
	contractWrite(t, filepath.Join(dir, "notes.md"), "user notes\n", 0o644)

	result, err := agentguidance.RetireClaudeGlobalModules(home, contractSource)
	if err != nil || !result.Changed {
		t.Fatalf("retire = %+v, %v", result, err)
	}
	want := []string{core}
	for index, name := range legacypilot.ModuleFiles {
		if index != 1 {
			want = append(want, filepath.Join(dir, name))
		}
	}
	want = append(want, filepath.Join(dir, contractLedgerName))
	if !reflect.DeepEqual(result.Files, want) {
		t.Fatalf("files = %v\nwant core, retired modules in known-name order, ledger: %v", result.Files, want)
	}

	monolith, err := agentguidance.RenderOrchestratorWithSource(model.AgentClaudeCode, contractSource)
	if err != nil {
		t.Fatal(err)
	}
	after := contractRead(t, core)
	if !strings.HasPrefix(after, "# Mine\n\n"+contractOrchestratorOpen+"\n"+strings.TrimRight(monolith, "\n")+"\n"+contractOrchestratorClose+"\n") ||
		strings.Contains(after, "module core") || after[strings.Index(after, contractOrchestratorClose):] != prompt[end:] {
		t.Fatalf("only the orchestrator block of CLAUDE.md may change:\n%.200s", after)
	}
	if got := contractMode(t, core); got != 0o600 {
		t.Fatalf("CLAUDE.md mode = %v, want the 0600 it had", got)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, entry := range entries {
		left = append(left, entry.Name())
	}
	sort.Strings(left)
	if !reflect.DeepEqual(left, []string{"notes.md", legacypilot.ModuleFiles[1]}) {
		t.Fatalf("module directory holds %v, want the edited module and the unknown file", left)
	}

	// With the ledger gone a second retirement has nothing to do.
	again, err := agentguidance.RetireClaudeGlobalModules(home, contractSource)
	if err != nil || !reflect.DeepEqual(again, agentguidance.Result{}) {
		t.Fatalf("second retire = %+v, %v", again, err)
	}
}

func TestContractRetireKeepsTheEmptiedDirectory(t *testing.T) {
	home := t.TempDir()
	if err := legacypilot.Install(home); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, ".claude", "lsh", "orchestrator")
	if _, err := agentguidance.RetireClaudeGlobalModules(home, contractSource); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("module directory after retirement = %v, %v; want it kept and empty", entries, err)
	}
}

func TestContractRetireFailsClosedBeforeAnyWrite(t *testing.T) {
	cause := errors.New("no contract")
	for name, tc := range map[string]struct {
		arrange func(t *testing.T, home, dir string)
		source  agentguidance.ReviewContractSource
		want    string
	}{
		"source error": {func(*testing.T, string, string) {}, func(model.AgentID) (agentguidance.ReviewContract, error) {
			return agentguidance.ReviewContract{}, cause
		}, `render orchestrator for "claude-code": no contract`},
		"malformed ledger": {func(t *testing.T, _, dir string) {
			contractWrite(t, filepath.Join(dir, contractLedgerName), "{", 0o644)
		}, contractSource, "decode ownership ledger"},
		"module symlink": {func(t *testing.T, home, dir string) {
			contractWrite(t, filepath.Join(home, "outside.md"), "outside\n", 0o644)
			if err := os.Symlink(filepath.Join(home, "outside.md"), filepath.Join(dir, "orchestrator-memory.md")); err != nil {
				t.Fatal(err)
			}
		}, contractSource, "orchestrator-memory.md is not a regular file"},
		"module directory": {func(t *testing.T, _, dir string) {
			if err := os.Mkdir(filepath.Join(dir, "orchestrator-tracking.md"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, contractSource, "orchestrator-tracking.md is not a regular file"},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			if err := legacypilot.Install(home); err != nil {
				t.Fatal(err)
			}
			tc.arrange(t, home, filepath.Join(home, ".claude", "lsh", "orchestrator"))
			before := contractTree(t, home)
			result, err := agentguidance.RetireClaudeGlobalModules(home, tc.source)
			if !reflect.DeepEqual(result, agentguidance.Result{}) || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("retire = %+v, %v; want an error containing %q", result, err, tc.want)
			}
			if after := contractTree(t, home); !reflect.DeepEqual(after, before) {
				t.Fatal("a refused retirement changed the tree")
			}
		})
	}
}
