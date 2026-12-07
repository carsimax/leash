package components_test

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/claude"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/engram"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/persona"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/skills"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// update rewrites the golden files with the produced bytes instead of
// comparing against them: go test ./internal/components -update
var update = flag.Bool("update", false, "update golden files")

// goldenDirParts locates the repository-root testdata/golden directory from
// the package directory.
var goldenDirParts = []string{"..", "..", "testdata", "golden"}

// stubEngramPath is the engram binary location the golden MCP entry records.
const stubEngramPath = "/opt/homebrew/bin/engram"

// claudeAdapter returns the Claude Code adapter the installers write through.
func claudeAdapter() agents.Adapter {
	return claude.NewAdapter()
}

// readTestFile returns the bytes at path, failing the test when it cannot.
func readTestFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}

func goldenPath(name string) string {
	return filepath.Join(append(append([]string{}, goldenDirParts...), name)...)
}

// assertGolden requires got to equal the named golden byte for byte, or
// rewrites the golden when -update is set.
func assertGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := goldenPath(name)
	hint := "go test ./internal/components/ -run " + t.Name() + " -update"
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("create golden directory for %s: %v", path, err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatalf("write golden %s: %v", path, err)
		}
		t.Logf("updated golden %s", path)
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v (regenerate with: %s)", path, err, hint)
	}
	if string(got) == string(want) {
		return
	}
	at := firstDifference(got, want)
	t.Errorf("golden %s differs at byte %d\n--- got (around the difference)\n%s\n--- want (around the difference)\n%s\nregenerate with: %s",
		name, at, excerptAround(got, at), excerptAround(want, at), hint)
}

// firstDifference returns the index of the first differing byte, or the
// shorter length when one slice is a prefix of the other.
func firstDifference(a, b []byte) int {
	n := min(len(a), len(b))
	for i := range n {
		if a[i] != b[i] {
			return i
		}
	}
	return n
}

// excerptAround returns data from 80 bytes before at to 80 bytes after it,
// clamped to the slice bounds.
func excerptAround(data []byte, at int) string {
	start := max(at-80, 0)
	end := min(at+80, len(data))
	if start > end {
		start = end
	}
	return string(data[start:end])
}

// presetGolden fixes the JSON key order of one preset entry.
type presetGolden struct {
	Preset string   `json:"preset"`
	Skills []string `json:"skills"`
}

func TestGoldenConfigs(t *testing.T) {
	t.Run("skills presets", func(t *testing.T) {
		var names []string
		for _, id := range skills.DefaultSkills() {
			names = append(names, string(id))
		}
		data, err := json.MarshalIndent([]presetGolden{{Preset: "full-gentleman", Skills: names}}, "", "  ")
		if err != nil {
			t.Fatalf("marshal presets: %v", err)
		}
		assertGolden(t, "skills-presets.json", append(data, '\n'))
	})
}

func TestGoldenPersona_Claude_Neutral(t *testing.T) {
	home := t.TempDir()
	result, err := persona.InjectWorkspace(home, claudeAdapter(), model.PersonaNeutral)
	if err != nil {
		t.Fatalf("persona.InjectWorkspace: %v", err)
	}
	if !result.Changed {
		t.Fatal("persona.InjectWorkspace reported no change on a fresh home")
	}
	assertGolden(t, "persona-claude-neutral.golden",
		readTestFile(t, filepath.Join(home, ".claude", "CLAUDE.md")))
	assertGolden(t, "persona-claude-neutral-outputstyle.golden",
		readTestFile(t, filepath.Join(home, ".claude", "output-styles", "neutral.md")))
}

func TestGoldenEngram_Claude(t *testing.T) {
	t.Setenv("LSH_ENGRAM_BIN", "")
	home := t.TempDir()
	engram.SetLookPathForTest(t, stubEngramPath, "")
	result, err := engram.InjectWithOptions(home, claudeAdapter(), engram.InjectOptions{Version: "1.18.0"})
	if err != nil {
		t.Fatalf("engram.InjectWithOptions: %v", err)
	}
	if !result.Changed {
		t.Fatal("engram.InjectWithOptions reported no change on a fresh home")
	}
	assertGolden(t, "engram-claude-mcp.golden", readTestFile(t, claude.UserConfigPath(home)))

	rule := readTestFile(t, claude.RulePath(home, claude.RuleEngram))
	wrapped := "<!-- lsh:engram-protocol -->\n" + string(rule) + "<!-- /lsh:engram-protocol -->\n"
	assertGolden(t, "engram-claude-claudemd.golden", []byte(wrapped))
}

func TestGoldenPersona_Claude_GlobalCommitsRule(t *testing.T) {
	home := t.TempDir()
	if _, err := persona.Inject(home, claudeAdapter(), model.PersonaNeutral); err != nil {
		t.Fatalf("persona.Inject: %v", err)
	}
	const want = "- Write commit messages in the conventional commits format, and leave out \"Co-Authored-By\" trailers and any other AI attribution, so the history shows only the user as author.\n"
	got := string(readTestFile(t, claude.RulePath(home, claude.RuleCommits)))
	if got != want {
		t.Fatalf("commits rule = %q, want %q", got, want)
	}
}

func TestGoldenSkills_Claude(t *testing.T) {
	home := t.TempDir()
	result, err := skills.Inject(home, claudeAdapter(), []model.SkillID{model.SkillGoTesting, model.SkillCreator})
	if err != nil {
		t.Fatalf("skills.Inject: %v", err)
	}
	if !result.Changed {
		t.Fatal("skills.Inject reported no change on a fresh home")
	}
	skillDir := filepath.Join(home, ".claude", "skills")
	assertGolden(t, "skills-claude-go-testing.golden",
		readTestFile(t, filepath.Join(skillDir, "go-testing", "SKILL.md")))
	assertGolden(t, "skills-claude-skill-creator.golden",
		readTestFile(t, filepath.Join(skillDir, "skill-creator", "SKILL.md")))
}

func TestGoldenCombined_Claude(t *testing.T) {
	t.Setenv("LSH_ENGRAM_BIN", "")
	home := t.TempDir()
	engram.SetLookPathForTest(t, stubEngramPath, "")
	if _, err := persona.InjectWorkspace(home, claudeAdapter(), model.PersonaNeutral); err != nil {
		t.Fatalf("persona.InjectWorkspace: %v", err)
	}
	if _, err := engram.InjectWorkspaceWithOptions(home, claudeAdapter(), engram.InjectOptions{Version: "1.18.0"}); err != nil {
		t.Fatalf("engram.InjectWorkspaceWithOptions: %v", err)
	}
	assertGolden(t, "combined-claude-claudemd.golden",
		readTestFile(t, filepath.Join(home, ".claude", "CLAUDE.md")))
}
