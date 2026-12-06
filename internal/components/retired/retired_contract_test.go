package retired_test

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/retired"
)

func contractHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LSH_HOME", "")
	return home
}

func contractPut(t *testing.T, path, content string, mode os.FileMode) {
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

func contractGet(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func contractGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("%s still exists (err=%v)", path, err)
	}
}

func contractPresent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("%s missing: %v", path, err)
	}
}

func contractMode(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

// --- GGA ---

func TestContractGGAPaths(t *testing.T) {
	got := retired.GGAPaths("/h")
	want := []string{"/h/.config/gga/config", "/h/.config/gga/AGENTS.md", "/h/.local/share/gga/lib/pr_mode.sh"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("GGAPaths = %v, want %v", got, want)
	}
	if rel := retired.GGAPaths(""); !reflect.DeepEqual(rel, []string{".config/gga/config", ".config/gga/AGENTS.md", ".local/share/gga/lib/pr_mode.sh"}) {
		t.Fatalf("GGAPaths(\"\") = %v", rel)
	}
}

func TestContractRemoveGGANothingInstalled(t *testing.T) {
	home := contractHome(t)
	removed, err := retired.RemoveGGA(home)
	if err != nil || removed != nil {
		t.Fatalf("RemoveGGA = %v, %v; want nil, nil", removed, err)
	}
	entries, err := os.ReadDir(home)
	if err != nil || len(entries) != 0 {
		t.Fatalf("home changed: %v %v", entries, err)
	}
}

func TestContractRemoveGGARemovesFilesAndEmptiedDirectories(t *testing.T) {
	home := contractHome(t)
	paths := retired.GGAPaths(home)
	for _, path := range paths {
		contractPut(t, path, "x", 0o644)
	}
	removed, err := retired.RemoveGGA(home)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(removed, paths) {
		t.Fatalf("removed = %v, want %v in that order", removed, paths)
	}
	for _, dir := range []string{".config/gga", ".local/share/gga/lib", ".local/share/gga"} {
		contractGone(t, filepath.Join(home, dir))
	}
	// Parents that are not gga's own stay, even when now empty.
	for _, dir := range []string{".config", ".local/share"} {
		contractPresent(t, filepath.Join(home, dir))
	}
	again, err := retired.RemoveGGA(home)
	if err != nil || again != nil {
		t.Fatalf("second RemoveGGA = %v, %v; want nil, nil", again, err)
	}
}

func TestContractRemoveGGAKeepsForeignFilesAndTheirDirectories(t *testing.T) {
	home := contractHome(t)
	paths := retired.GGAPaths(home)
	contractPut(t, paths[1], "agents", 0o644)
	contractPut(t, paths[2], "mode", 0o644)
	userConfig := filepath.Join(home, ".config", "gga", "mine.txt")
	userRuntime := filepath.Join(home, ".local", "share", "gga", "gga.sh")
	contractPut(t, userConfig, "mine", 0o644)
	contractPut(t, userRuntime, "upstream", 0o755)

	removed, err := retired.RemoveGGA(home)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(removed, []string{paths[1], paths[2]}) {
		t.Fatalf("removed = %v", removed)
	}
	if contractGet(t, userConfig) != "mine" || contractGet(t, userRuntime) != "upstream" {
		t.Fatal("foreign file changed")
	}
	contractGone(t, filepath.Join(home, ".local", "share", "gga", "lib"))
	contractPresent(t, filepath.Join(home, ".local", "share", "gga"))
	contractPresent(t, filepath.Join(home, ".config", "gga"))
}

func TestContractRemoveGGASkipsSymlinkedDirectories(t *testing.T) {
	home := contractHome(t)
	dotfiles := filepath.Join(home, "dotfiles", "gga")
	contractPut(t, filepath.Join(dotfiles, "config"), "c", 0o644)
	contractPut(t, filepath.Join(dotfiles, "AGENTS.md"), "a", 0o644)
	link := filepath.Join(home, ".config", "gga")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dotfiles, link); err != nil {
		t.Fatal(err)
	}
	// An empty linked lib directory must survive too.
	libTarget := filepath.Join(home, "dotfiles", "lib")
	if err := os.MkdirAll(libTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	libLink := filepath.Join(home, ".local", "share", "gga", "lib")
	if err := os.MkdirAll(filepath.Dir(libLink), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(libTarget, libLink); err != nil {
		t.Fatal(err)
	}

	removed, err := retired.RemoveGGA(home)
	if err != nil || removed != nil {
		t.Fatalf("RemoveGGA = %v, %v; want nil, nil", removed, err)
	}
	for _, path := range []string{link, libLink} {
		info, err := os.Lstat(path)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("link %s removed or replaced: %v %v", path, info, err)
		}
	}
	if contractGet(t, filepath.Join(dotfiles, "config")) != "c" || contractGet(t, filepath.Join(dotfiles, "AGENTS.md")) != "a" {
		t.Fatal("files behind the link changed")
	}
	contractPresent(t, libTarget)
}

func TestContractRemoveGGAFileErrorReportsEarlierRemovals(t *testing.T) {
	home := contractHome(t)
	paths := retired.GGAPaths(home)
	contractPut(t, paths[0], "c", 0o644)
	// A non-empty directory where the second managed file should be.
	contractPut(t, filepath.Join(paths[1], "inner"), "x", 0o644)
	contractPut(t, paths[2], "m", 0o644)

	removed, err := retired.RemoveGGA(home)
	if err == nil || !strings.HasPrefix(err.Error(), `remove retired gga file "`+paths[1]+`": `) {
		t.Fatalf("error = %v", err)
	}
	if !reflect.DeepEqual(removed, []string{paths[0]}) {
		t.Fatalf("removed = %v, want only the first file", removed)
	}
	// The run stopped: the third file was not reached.
	contractPresent(t, paths[2])
	contractPresent(t, filepath.Join(paths[1], "inner"))
}

// Pinned as-is: an empty directory sitting at a managed file path is removed
// and reported like a file.
func TestContractRemoveGGARemovesEmptyDirectoryAtFilePath(t *testing.T) {
	home := contractHome(t)
	paths := retired.GGAPaths(home)
	if err := os.MkdirAll(paths[0], 0o755); err != nil {
		t.Fatal(err)
	}
	removed, err := retired.RemoveGGA(home)
	if err != nil || !reflect.DeepEqual(removed, []string{paths[0]}) {
		t.Fatalf("RemoveGGA = %v, %v", removed, err)
	}
	contractGone(t, filepath.Join(home, ".config", "gga"))
}

func TestContractRemoveGGADirectoryErrorKeepsRemovedList(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission checks do not apply to root")
	}
	home := contractHome(t)
	paths := retired.GGAPaths(home)
	contractPut(t, paths[0], "c", 0o644)
	share := filepath.Join(home, ".local", "share")
	ggaDir := filepath.Join(share, "gga")
	if err := os.MkdirAll(ggaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(share, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(share, 0o755) })

	removed, err := retired.RemoveGGA(home)
	if err == nil || !strings.HasPrefix(err.Error(), `remove empty gga directory "`+ggaDir+`": `) {
		t.Fatalf("error = %v", err)
	}
	if !reflect.DeepEqual(removed, []string{paths[0]}) {
		t.Fatalf("removed = %v", removed)
	}
	// Directory cleanup stopped at the failure: ~/.config/gga comes later.
	contractPresent(t, filepath.Join(home, ".config", "gga"))
}

// --- Context7 ---

func TestContractContext7ConfigPath(t *testing.T) {
	if got := retired.Context7ConfigPath("/h"); got != "/h/.claude.json" {
		t.Fatalf("Context7ConfigPath = %q", got)
	}
}

func TestContractRemoveContext7RemovesReleasedEntries(t *testing.T) {
	cases := map[string]string{
		"unpinned":            `{"command":"npx","args":["-y","@upstash/context7-mcp"]}`,
		"pinned":              `{"args":["-y","--package=@upstash/context7-mcp@2.2.5","--","context7-mcp"],"command":"npx"}`,
		"reordered and loose": "{ \"args\" : [ \"-y\" , \"@upstash/context7-mcp\" ] ,\n \"command\" : \"npx\" }",
	}
	for name, entry := range cases {
		t.Run(name, func(t *testing.T) {
			home := contractHome(t)
			path := retired.Context7ConfigPath(home)
			contractPut(t, path, `{"zeta":12345678901234567890,"mcpServers":{"other":{"command":"x"},"context7":`+entry+`},"alpha":1.50}`, 0o644)

			changed, err := retired.RemoveContext7(home)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(changed, []string{path}) {
				t.Fatalf("changed = %v, want [%s]", changed, path)
			}
			want := "{\n  \"alpha\": 1.50,\n  \"mcpServers\": {\n    \"other\": {\n      \"command\": \"x\"\n    }\n  },\n  \"zeta\": 12345678901234567890\n}\n"
			if got := contractGet(t, path); got != want {
				t.Fatalf("file = %q, want %q", got, want)
			}
			if mode := contractMode(t, path); mode != 0o600 {
				t.Fatalf("mode = %v, want 0600 forced", mode)
			}
			again, err := retired.RemoveContext7(home)
			if err != nil || again != nil {
				t.Fatalf("second run = %v, %v; want nil, nil", again, err)
			}
		})
	}
}

func TestContractRemoveContext7LeavesEmptyServersObject(t *testing.T) {
	home := contractHome(t)
	path := retired.Context7ConfigPath(home)
	contractPut(t, path, `{"mcpServers":{"context7":{"command":"npx","args":["-y","@upstash/context7-mcp"]}}}`, 0o600)
	if _, err := retired.RemoveContext7(home); err != nil {
		t.Fatal(err)
	}
	if got := contractGet(t, path); got != "{\n  \"mcpServers\": {}\n}\n" {
		t.Fatalf("file = %q", got)
	}
}

// Pinned as-is: comments in the file are dropped when the entry is removed.
func TestContractRemoveContext7NormalizesCommentedFile(t *testing.T) {
	home := contractHome(t)
	path := retired.Context7ConfigPath(home)
	contractPut(t, path, "// mine\n{\"keep\": true, \"mcpServers\": {\"context7\": {\"command\": \"npx\", \"args\": [\"-y\", \"@upstash/context7-mcp\"],},},}\n", 0o600)
	changed, err := retired.RemoveContext7(home)
	if err != nil || len(changed) != 1 {
		t.Fatalf("RemoveContext7 = %v, %v", changed, err)
	}
	if got := contractGet(t, path); got != "{\n  \"keep\": true,\n  \"mcpServers\": {}\n}\n" {
		t.Fatalf("file = %q", got)
	}
}

func TestContractRemoveContext7LeavesEverythingElseUntouched(t *testing.T) {
	cases := map[string]string{
		"extra member":       `{"mcpServers":{"context7":{"command":"npx","args":["-y","@upstash/context7-mcp"],"env":{}}}}`,
		"other pin":          `{"mcpServers":{"context7":{"command":"npx","args":["-y","--package=@upstash/context7-mcp@2.2.6","--","context7-mcp"]}}}`,
		"other command":      `{"mcpServers":{"context7":{"command":"bunx","args":["-y","@upstash/context7-mcp"]}}}`,
		"args order":         `{"mcpServers":{"context7":{"command":"npx","args":["@upstash/context7-mcp","-y"]}}}`,
		"entry is a string":  `{"mcpServers":{"context7":"npx"}}`,
		"no context7":        `{"mcpServers":{"engram":{"command":"engram"}}}`,
		"servers not object": `{"mcpServers":[]}`,
		"no servers":         `{"model":"opus"}`,
		"different key case": `{"mcpServers":{"Context7":{"command":"npx","args":["-y","@upstash/context7-mcp"]}}}`,
		"unparsable":         "{not json",
		"array root":         `[{"mcpServers":{}}]`,
		"empty file":         "",
	}
	for name, seed := range cases {
		t.Run(name, func(t *testing.T) {
			home := contractHome(t)
			path := retired.Context7ConfigPath(home)
			contractPut(t, path, seed, 0o644)
			before, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			changed, err := retired.RemoveContext7(home)
			if err != nil || changed != nil {
				t.Fatalf("RemoveContext7 = %v, %v; want nil, nil", changed, err)
			}
			after, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if contractGet(t, path) != seed || !os.SameFile(before, after) || contractMode(t, path) != 0o644 {
				t.Fatal("file was touched")
			}
		})
	}
}

func TestContractRemoveContext7MissingFile(t *testing.T) {
	home := contractHome(t)
	changed, err := retired.RemoveContext7(home)
	if err != nil || changed != nil {
		t.Fatalf("RemoveContext7 = %v, %v; want nil, nil", changed, err)
	}
	contractGone(t, retired.Context7ConfigPath(home))
}

func TestContractRemoveContext7ReadError(t *testing.T) {
	home := contractHome(t)
	path := retired.Context7ConfigPath(home)
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	changed, err := retired.RemoveContext7(home)
	if err == nil || !strings.HasPrefix(err.Error(), `read "`+path+`": `) || changed != nil {
		t.Fatalf("RemoveContext7 = %v, %v", changed, err)
	}
}

func TestContractRemoveContext7RefusesSymlink(t *testing.T) {
	home := contractHome(t)
	path := retired.Context7ConfigPath(home)
	target := filepath.Join(home, "real.json")
	seed := `{"mcpServers":{"context7":{"command":"npx","args":["-y","@upstash/context7-mcp"]}}}`
	contractPut(t, target, seed, 0o644)
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	changed, err := retired.RemoveContext7(home)
	want := `read existing file "` + path + `": refusing to read symlink "` + path + `"`
	if err == nil || err.Error() != want || changed != nil {
		t.Fatalf("RemoveContext7 = %v, %v; want error %q", changed, err, want)
	}
	if contractGet(t, target) != seed {
		t.Fatal("link target changed")
	}
}

// --- legacy prefix migration ---

func TestContractLegacyStateDirName(t *testing.T) {
	if retired.LegacyStateDirName != ".gentle-ai" {
		t.Fatalf("LegacyStateDirName = %q", retired.LegacyStateDirName)
	}
}

func contractLegacyInstall(t *testing.T, home string) {
	t.Helper()
	claude := filepath.Join(home, ".claude")
	legacy := filepath.Join(home, ".gentle-ai")
	contractPut(t, filepath.Join(legacy, "state.json"), `{"agents":["claude-code"]}`, 0o644)
	contractPut(t, filepath.Join(claude, "CLAUDE.md"), "top\n<!-- gentle-ai:one -->\nbody gentle-ai:one\n<!-- /gentle-ai:one -->\n<!-- gentle-ai:two -->\n<!-- /gentle-ai:two -->\n", 0o600)
	contractPut(t, filepath.Join(claude, "settings.json"), `{"a":"gentle-ai review stop-hook --agent claude-code","b":"gentle-ai skill-registry refresh --quiet","c":"gentle-ai other thing","d":"x gentle-ai review stop-hook y"}`, 0o640)
	contractPut(t, filepath.Join(claude, "agents", ".gentle-ai-native-agent-ownership.json"), `{"version":3,"files":{"jd-fix-agent.md":"1","keep.md":"2","jd-other.md":"3"},"extra":true}`, 0o644)
	contractPut(t, filepath.Join(legacy, "backups", "b1", "manifest.json"), `{"root_dir": "`+legacy+`/backups/b1", "note": "`+legacy+`", "other": "/elsewhere`+legacy+`/x"}`, 0o644)
	contractPut(t, filepath.Join(legacy, "backups", "b2", "manifest.json"), `{"root_dir": "/unrelated"}`, 0o644)
	contractPut(t, filepath.Join(legacy, "backups", "a0", "manifest.json"), `{"root_dir": "`+legacy+`/backups/a0"}`, 0o644)
	for _, rel := range []string{"agents/jd-fix-agent.md", "agents/jd-judge-a.md", "agents/jd-judge-b.md", "skills/judgment-day/SKILL.md", "skills/rdd-defect-workflow/SKILL.md", "skills/_shared/odd-orchestrator-sections.md"} {
		contractPut(t, filepath.Join(claude, rel), "old", 0o644)
	}
	contractPut(t, filepath.Join(claude, "agents", "mine.md"), "mine", 0o644)
	contractPut(t, filepath.Join(claude, "skills", "_shared", "mine.md"), "mine", 0o644)
}

func TestContractMigrateLegacyPrefixFullRun(t *testing.T) {
	home := contractHome(t)
	contractLegacyInstall(t, home)
	claude := filepath.Join(home, ".claude")
	legacy := filepath.Join(home, ".gentle-ai")
	current := filepath.Join(home, ".lsh")

	changed, err := retired.MigrateLegacyPrefix(home)
	if err != nil {
		t.Fatal(err)
	}

	// The two rewritten config files come first, in either order.
	if len(changed) < 2 {
		t.Fatalf("changed = %v", changed)
	}
	head := slices.Clone(changed[:2])
	slices.Sort(head)
	if !reflect.DeepEqual(head, []string{filepath.Join(claude, "CLAUDE.md"), filepath.Join(claude, "settings.json")}) {
		t.Fatalf("first two changed paths = %v", changed[:2])
	}
	wantTail := []string{
		filepath.Join(claude, "agents", ".lsh-native-agent-ownership.json"),
		filepath.Join(current, "backups", "a0", "manifest.json"),
		filepath.Join(current, "backups", "b1", "manifest.json"),
		filepath.Join(claude, "agents", "jd-fix-agent.md"),
		filepath.Join(claude, "agents", "jd-judge-a.md"),
		filepath.Join(claude, "agents", "jd-judge-b.md"),
		filepath.Join(claude, "skills", "judgment-day"),
		filepath.Join(claude, "skills", "rdd-defect-workflow"),
		filepath.Join(claude, "skills", "_shared", "odd-orchestrator-sections.md"),
		current,
	}
	if !reflect.DeepEqual(changed[2:], wantTail) {
		t.Fatalf("changed tail = %v\nwant %v", changed[2:], wantTail)
	}

	if got, want := contractGet(t, filepath.Join(claude, "CLAUDE.md")), "top\n<!-- lsh:one -->\nbody gentle-ai:one\n<!-- /lsh:one -->\n<!-- lsh:two -->\n<!-- /lsh:two -->\n"; got != want {
		t.Fatalf("CLAUDE.md = %q, want %q", got, want)
	}
	if mode := contractMode(t, filepath.Join(claude, "CLAUDE.md")); mode != 0o600 {
		t.Fatalf("CLAUDE.md mode = %v, want 0600 kept", mode)
	}
	if got, want := contractGet(t, filepath.Join(claude, "settings.json")), `{"a":"lsh review stop-hook --agent claude-code","b":"lsh skill-registry refresh --quiet","c":"gentle-ai other thing","d":"x gentle-ai review stop-hook y"}`; got != want {
		t.Fatalf("settings.json = %q, want %q", got, want)
	}
	if mode := contractMode(t, filepath.Join(claude, "settings.json")); mode != 0o640 {
		t.Fatalf("settings.json mode = %v, want 0640 kept", mode)
	}

	contractGone(t, filepath.Join(claude, "agents", ".gentle-ai-native-agent-ownership.json"))
	if got, want := contractGet(t, filepath.Join(claude, "agents", ".lsh-native-agent-ownership.json")), "{\n  \"version\": 3,\n  \"files\": {\n    \"keep.md\": \"2\"\n  }\n}\n"; got != want {
		t.Fatalf("ledger = %q, want %q", got, want)
	}

	contractGone(t, legacy)
	if got := contractGet(t, filepath.Join(current, "state.json")); got != `{"agents":["claude-code"]}` {
		t.Fatalf("state.json = %q", got)
	}
	if got, want := contractGet(t, filepath.Join(current, "backups", "b1", "manifest.json")), `{"root_dir": "`+current+`/backups/b1", "note": "`+legacy+`", "other": "/elsewhere`+legacy+`/x"}`; got != want {
		t.Fatalf("manifest b1 = %q, want %q", got, want)
	}
	if got := contractGet(t, filepath.Join(current, "backups", "b2", "manifest.json")); got != `{"root_dir": "/unrelated"}` {
		t.Fatalf("manifest b2 = %q", got)
	}

	for _, rel := range []string{"agents/jd-fix-agent.md", "agents/jd-judge-a.md", "agents/jd-judge-b.md", "skills/judgment-day", "skills/rdd-defect-workflow", "skills/_shared/odd-orchestrator-sections.md"} {
		contractGone(t, filepath.Join(claude, rel))
	}
	for _, rel := range []string{"agents/mine.md", "skills/_shared/mine.md"} {
		if contractGet(t, filepath.Join(claude, rel)) != "mine" {
			t.Fatalf("user file %s changed", rel)
		}
	}

	again, err := retired.MigrateLegacyPrefix(home)
	if err != nil || again != nil {
		t.Fatalf("second run = %v, %v; want nil, nil", again, err)
	}
}

func TestContractMigrateLegacyPrefixBareStateFolder(t *testing.T) {
	home := contractHome(t)
	if err := os.Mkdir(filepath.Join(home, ".gentle-ai"), 0o755); err != nil {
		t.Fatal(err)
	}
	changed, err := retired.MigrateLegacyPrefix(home)
	if err != nil || !reflect.DeepEqual(changed, []string{filepath.Join(home, ".lsh")}) {
		t.Fatalf("MigrateLegacyPrefix = %v, %v", changed, err)
	}
	contractGone(t, filepath.Join(home, ".gentle-ai"))
	contractPresent(t, filepath.Join(home, ".lsh"))
	contractGone(t, filepath.Join(home, ".claude"))
}

func TestContractMigrateLegacyPrefixGuards(t *testing.T) {
	seed := "<!-- gentle-ai:persona -->"
	check := func(t *testing.T, home string) {
		t.Helper()
		changed, err := retired.MigrateLegacyPrefix(home)
		if err != nil || changed != nil {
			t.Fatalf("MigrateLegacyPrefix = %v, %v; want nil, nil", changed, err)
		}
		if got := contractGet(t, filepath.Join(home, ".claude", "CLAUDE.md")); got != seed {
			t.Fatalf("CLAUDE.md = %q", got)
		}
	}
	t.Run("no legacy folder", func(t *testing.T) {
		home := contractHome(t)
		contractPut(t, filepath.Join(home, ".claude", "CLAUDE.md"), seed, 0o644)
		check(t, home)
		contractGone(t, filepath.Join(home, ".lsh"))
	})
	t.Run("legacy is a regular file", func(t *testing.T) {
		home := contractHome(t)
		contractPut(t, filepath.Join(home, ".gentle-ai"), "x", 0o644)
		contractPut(t, filepath.Join(home, ".claude", "CLAUDE.md"), seed, 0o644)
		check(t, home)
		contractGone(t, filepath.Join(home, ".lsh"))
	})
	t.Run("legacy is a symlink to a directory", func(t *testing.T) {
		home := contractHome(t)
		real := filepath.Join(home, "real-state")
		contractPut(t, filepath.Join(real, "state.json"), "{}", 0o644)
		if err := os.Symlink(real, filepath.Join(home, ".gentle-ai")); err != nil {
			t.Fatal(err)
		}
		contractPut(t, filepath.Join(home, ".claude", "CLAUDE.md"), seed, 0o644)
		check(t, home)
		contractGone(t, filepath.Join(home, ".lsh"))
	})
	t.Run("lsh folder exists", func(t *testing.T) {
		home := contractHome(t)
		contractPut(t, filepath.Join(home, ".gentle-ai", "state.json"), "old", 0o644)
		contractPut(t, filepath.Join(home, ".lsh", "state.json"), "new", 0o644)
		contractPut(t, filepath.Join(home, ".claude", "CLAUDE.md"), seed, 0o644)
		check(t, home)
		if contractGet(t, filepath.Join(home, ".lsh", "state.json")) != "new" || contractGet(t, filepath.Join(home, ".gentle-ai", "state.json")) != "old" {
			t.Fatal("state folders changed")
		}
	})
	t.Run("lsh path is a regular file", func(t *testing.T) {
		home := contractHome(t)
		contractPut(t, filepath.Join(home, ".gentle-ai", "state.json"), "old", 0o644)
		contractPut(t, filepath.Join(home, ".lsh"), "file", 0o644)
		contractPut(t, filepath.Join(home, ".claude", "CLAUDE.md"), seed, 0o644)
		check(t, home)
	})
	for name, value := range map[string]string{"absolute override": "/somewhere/else", "relative override": "relative"} {
		t.Run(name, func(t *testing.T) {
			home := contractHome(t)
			t.Setenv("LSH_HOME", value)
			contractPut(t, filepath.Join(home, ".gentle-ai", "state.json"), "old", 0o644)
			contractPut(t, filepath.Join(home, ".claude", "CLAUDE.md"), seed, 0o644)
			check(t, home)
			contractPresent(t, filepath.Join(home, ".gentle-ai", "state.json"))
			contractGone(t, filepath.Join(home, ".lsh"))
		})
	}
}

func TestContractMigrateLegacyPrefixLedgerVariants(t *testing.T) {
	t.Run("no files member", func(t *testing.T) {
		home := contractHome(t)
		contractPut(t, filepath.Join(home, ".gentle-ai", "state.json"), "{}", 0o644)
		contractPut(t, filepath.Join(home, ".claude", "agents", ".gentle-ai-native-agent-ownership.json"), `{}`, 0o644)
		if _, err := retired.MigrateLegacyPrefix(home); err != nil {
			t.Fatal(err)
		}
		if got := contractGet(t, filepath.Join(home, ".claude", "agents", ".lsh-native-agent-ownership.json")); got != "{\n  \"version\": 0,\n  \"files\": null\n}\n" {
			t.Fatalf("ledger = %q", got)
		}
	})
	t.Run("malformed ledger stops before the move", func(t *testing.T) {
		home := contractHome(t)
		old := filepath.Join(home, ".claude", "agents", ".gentle-ai-native-agent-ownership.json")
		prompt := filepath.Join(home, ".claude", "CLAUDE.md")
		asset := filepath.Join(home, ".claude", "agents", "jd-judge-a.md")
		contractPut(t, filepath.Join(home, ".gentle-ai", "state.json"), "{}", 0o644)
		contractPut(t, prompt, "<!-- gentle-ai:x -->", 0o644)
		contractPut(t, old, "{broken", 0o644)
		contractPut(t, asset, "old", 0o644)

		changed, err := retired.MigrateLegacyPrefix(home)
		if err == nil || !strings.HasPrefix(err.Error(), `parse agent ownership ledger "`+old+`": `) {
			t.Fatalf("error = %v", err)
		}
		if !reflect.DeepEqual(changed, []string{prompt}) {
			t.Fatalf("changed = %v, want the already rewritten prompt", changed)
		}
		if contractGet(t, prompt) != "<!-- lsh:x -->" {
			t.Fatal("the prompt rewrite that preceded the failure was expected to stay")
		}
		if contractGet(t, old) != "{broken" {
			t.Fatal("ledger changed")
		}
		contractPresent(t, asset)
		contractPresent(t, filepath.Join(home, ".gentle-ai", "state.json"))
		contractGone(t, filepath.Join(home, ".lsh"))
		contractGone(t, filepath.Join(home, ".claude", "agents", ".lsh-native-agent-ownership.json"))

		// Repairing the cause lets the next run finish.
		contractPut(t, old, `{"version":1,"files":{}}`, 0o644)
		retry, err := retired.MigrateLegacyPrefix(home)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{filepath.Join(home, ".claude", "agents", ".lsh-native-agent-ownership.json"), asset, filepath.Join(home, ".lsh")}
		if !reflect.DeepEqual(retry, want) {
			t.Fatalf("retry changed = %v, want %v", retry, want)
		}
	})
}

func TestContractMigrateLegacyPrefixReadErrors(t *testing.T) {
	t.Run("config file is a directory", func(t *testing.T) {
		home := contractHome(t)
		contractPut(t, filepath.Join(home, ".gentle-ai", "state.json"), "{}", 0o644)
		settings := filepath.Join(home, ".claude", "settings.json")
		if err := os.MkdirAll(settings, 0o755); err != nil {
			t.Fatal(err)
		}
		_, err := retired.MigrateLegacyPrefix(home)
		if err == nil || !strings.HasPrefix(err.Error(), `read "`+settings+`": `) {
			t.Fatalf("error = %v", err)
		}
		contractPresent(t, filepath.Join(home, ".gentle-ai"))
		contractGone(t, filepath.Join(home, ".lsh"))
	})
	t.Run("ledger is a directory", func(t *testing.T) {
		home := contractHome(t)
		contractPut(t, filepath.Join(home, ".gentle-ai", "state.json"), "{}", 0o644)
		if err := os.MkdirAll(filepath.Join(home, ".claude", "agents", ".gentle-ai-native-agent-ownership.json"), 0o755); err != nil {
			t.Fatal(err)
		}
		changed, err := retired.MigrateLegacyPrefix(home)
		if err == nil || !strings.HasPrefix(err.Error(), "read agent ownership ledger: ") || changed != nil {
			t.Fatalf("MigrateLegacyPrefix = %v, %v", changed, err)
		}
		contractGone(t, filepath.Join(home, ".lsh"))
	})
	t.Run("backup manifest is a directory", func(t *testing.T) {
		home := contractHome(t)
		manifest := filepath.Join(home, ".gentle-ai", "backups", "b1", "manifest.json")
		if err := os.MkdirAll(manifest, 0o755); err != nil {
			t.Fatal(err)
		}
		_, err := retired.MigrateLegacyPrefix(home)
		if err == nil || !strings.HasPrefix(err.Error(), `read backup manifest "`+manifest+`": `) {
			t.Fatalf("error = %v", err)
		}
		contractGone(t, filepath.Join(home, ".lsh"))
	})
}
