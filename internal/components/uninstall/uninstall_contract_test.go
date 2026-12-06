package uninstall_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/uninstall"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const (
	contractVersion        = "9.9.9-contract"
	contractStatusLineCmd  = "bash ~/.claude/lsh-statusline.sh"
	contractExecutableHint = "To completely remove lsh from your system, delete the executable (e.g., rm -f $(which lsh))"
)

var contractManagedHookCommands = []string{
	`lsh skill-registry refresh --quiet --no-gitignore --cwd "${CLAUDE_PROJECT_DIR:-$PWD}" || true`,
	`lsh skill-registry refresh --quiet --no-gitignore --cwd "$PWD" || true`,
	"lsh review stop-hook --agent claude-code",
	"lsh guard pre-tool",
	"lsh guard post-tool",
	"lsh guard prompt",
	"lsh session start",
	"lsh session end",
}

type contractLayout struct {
	home, claude, prompt, settings, userConfig, rules, skills, state, backups string
}

func contractNewLayout(t *testing.T) contractLayout {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("LSH_HOME", "")
	claude := filepath.Join(home, ".claude")
	return contractLayout{
		home:       home,
		claude:     claude,
		prompt:     filepath.Join(claude, "CLAUDE.md"),
		settings:   filepath.Join(claude, "settings.json"),
		userConfig: filepath.Join(home, ".claude.json"),
		rules:      filepath.Join(claude, "rules"),
		skills:     filepath.Join(claude, "skills"),
		state:      filepath.Join(home, ".lsh", "state.json"),
		backups:    filepath.Join(home, ".lsh", "backups"),
	}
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

func contractRead(t *testing.T, path string) string {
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

func contractExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func contractPerm(t *testing.T, path string) os.FileMode {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func contractQuote(value string) string {
	out, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(out)
}

// contractTree lists every file under root with its content, to prove that a
// refused operation changed nothing.
func contractTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			target, _ := os.Readlink(path)
			out[path] = "link:" + target
			return nil
		}
		if d.IsDir() {
			out[path+"/"] = ""
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out[path] = string(data)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func contractEmbeddedSkillNames(t *testing.T) []string {
	t.Helper()
	entries, err := fs.ReadDir(assets.FS, "skills")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() != "_shared" && !strings.HasPrefix(entry.Name(), "sdd-") {
			names = append(names, entry.Name())
		}
	}
	if len(names) == 0 {
		t.Fatal("no embedded skills")
	}
	return names
}

func contractSharedNames(t *testing.T) []string {
	t.Helper()
	names, err := assets.SharedSkillFileNames()
	if err != nil || len(names) == 0 {
		t.Fatalf("shared skill names = %v, %v", names, err)
	}
	return names
}

func contractSnapshotDirs(t *testing.T, l contractLayout) []string {
	t.Helper()
	entries, err := os.ReadDir(l.backups)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// --- construction and argument errors ---

func TestContractNewServiceCreatesBackupRoot(t *testing.T) {
	l := contractNewLayout(t)
	svc, err := uninstall.NewService(l.home, "", contractVersion)
	if err != nil || svc == nil {
		t.Fatalf("NewService = %v, %v", svc, err)
	}
	info, err := os.Stat(l.backups)
	if err != nil || !info.IsDir() {
		t.Fatalf("backup root: %v %v", info, err)
	}
	var _ uninstall.Manager = svc
	var _ uninstall.Snapshotter = backup.NewSnapshotter()
}

func TestContractNewServiceBackupRootError(t *testing.T) {
	l := contractNewLayout(t)
	contractWrite(t, filepath.Join(l.home, ".lsh"), "a file", 0o644)
	want := `create backup root "` + l.backups + `": `
	svc, err := uninstall.NewService(l.home, "", contractVersion)
	if svc != nil || err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Fatalf("NewService = %v, %v", svc, err)
	}
	for name, call := range map[string]func() (uninstall.Result, error){
		"PartialUninstall": func() (uninstall.Result, error) {
			return uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, nil)
		},
		"PartialUninstallWithEngramScopeSelection": func() (uninstall.Result, error) {
			return uninstall.PartialUninstallWithEngramScopeSelection(l.home, "", contractVersion, []string{"claude-code"}, nil, model.EngramUninstallScopeProject)
		},
		"CompleteUninstall": func() (uninstall.Result, error) {
			return uninstall.CompleteUninstall(l.home, "", contractVersion)
		},
	} {
		result, err := call()
		if err == nil || !strings.HasPrefix(err.Error(), want) || !reflect.DeepEqual(result, uninstall.Result{}) {
			t.Fatalf("%s = %+v, %v", name, result, err)
		}
	}
}

func TestContractArgumentErrorsChangeNothing(t *testing.T) {
	cases := []struct {
		name       string
		agents     []string
		components []string
		want       string
	}{
		{"no agents", nil, []string{"persona"}, "partial uninstall requires at least one agent"},
		{"empty agents", []string{}, nil, "partial uninstall requires at least one agent"},
		{"retired component", []string{"claude-code"}, []string{"persona", "sdd"}, `component "sdd" is retired and cannot be uninstalled; existing files and settings were preserved`},
		{"retired component wins over missing agents", nil, []string{"sdd"}, `component "sdd" is retired and cannot be uninstalled; existing files and settings were preserved`},
		{"unknown agent", []string{"cursor"}, []string{"persona"}, `unsupported agent "cursor"`},
		{"unknown agent after a known one", []string{"claude-code", "nope"}, nil, `unsupported agent "nope"`},
		{"unknown component", []string{"claude-code"}, []string{"persona", "themes"}, `plan uninstall for "claude-code"/"themes": unsupported component ID "themes"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := contractNewLayout(t)
			contractWrite(t, l.prompt, "<!-- lsh:persona -->\nx\n<!-- /lsh:persona -->\n", 0o644)
			contractWrite(t, l.state, `{"installed_agents":["claude-code"]}`, 0o644)
			before := contractTree(t, l.claude)

			result, err := uninstall.PartialUninstall(l.home, "", contractVersion, tc.agents, tc.components)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if !reflect.DeepEqual(result, uninstall.Result{}) {
				t.Fatalf("result = %+v, want zero", result)
			}
			if !reflect.DeepEqual(contractTree(t, l.claude), before) {
				t.Fatal("config tree changed")
			}
			if got := contractSnapshotDirs(t, l); len(got) != 0 {
				t.Fatalf("snapshots created: %v", got)
			}
			if contractRead(t, l.state) != `{"installed_agents":["claude-code"]}` {
				t.Fatal("state changed")
			}
		})
	}
}

// --- snapshot and result bookkeeping ---

func TestContractSnapshotMetadataAndRestore(t *testing.T) {
	l := contractNewLayout(t)
	original := "mine\n\n<!-- lsh:persona -->\nx\n<!-- /lsh:persona -->\n"
	contractWrite(t, l.prompt, original, 0o644)

	start := time.Now().UTC()
	result, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, []string{"persona"})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(result.BackupPath) != l.backups {
		t.Fatalf("BackupPath = %q, want a child of %q", result.BackupPath, l.backups)
	}
	stamp, err := time.Parse("20060102150405.000000000", filepath.Base(result.BackupPath))
	if err != nil {
		t.Fatalf("snapshot directory name %q: %v", filepath.Base(result.BackupPath), err)
	}
	if stamp.Before(start.Add(-2*time.Second)) || stamp.After(time.Now().UTC().Add(2*time.Second)) {
		t.Fatalf("snapshot stamp %v is not the current UTC time", stamp)
	}
	if result.Manifest.Source != backup.BackupSourceUninstall || result.Manifest.Description != "pre-uninstall snapshot" || result.Manifest.CreatedByVersion != contractVersion {
		t.Fatalf("manifest = %+v", result.Manifest)
	}
	stored, err := backup.ReadManifest(filepath.Join(result.BackupPath, backup.ManifestFilename))
	if err != nil {
		t.Fatal(err)
	}
	if stored.Source != backup.BackupSourceUninstall || stored.Description != "pre-uninstall snapshot" || stored.CreatedByVersion != contractVersion {
		t.Fatalf("stored manifest = %+v", stored)
	}
	if !reflect.DeepEqual(result.RestoreRoots, []string{l.home}) {
		t.Fatalf("RestoreRoots = %v", result.RestoreRoots)
	}

	if got := contractRead(t, l.prompt); got != "mine\n" {
		t.Fatalf("prompt = %q", got)
	}
	if err := (backup.RestoreService{Roots: result.RestoreRoots}).Restore(result.Manifest); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := contractRead(t, l.prompt); got != original {
		t.Fatalf("restored prompt = %q", got)
	}
}

func TestContractSnapshotFailureStopsBeforeAnyChange(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission checks do not apply to root")
	}
	l := contractNewLayout(t)
	svc, err := uninstall.NewService(l.home, "", contractVersion)
	if err != nil {
		t.Fatal(err)
	}
	original := "<!-- lsh:persona -->\nx\n<!-- /lsh:persona -->\n"
	contractWrite(t, l.prompt, original, 0o644)
	if err := os.Chmod(l.backups, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(l.backups, 0o755) })

	result, err := svc.PartialUninstall([]model.AgentID{model.AgentClaudeCode}, []model.ComponentID{model.ComponentPersona})
	if err == nil || !strings.HasPrefix(err.Error(), "create uninstall snapshot: ") {
		t.Fatalf("error = %v", err)
	}
	if !reflect.DeepEqual(result, uninstall.Result{}) {
		t.Fatalf("result = %+v", result)
	}
	if contractRead(t, l.prompt) != original {
		t.Fatal("prompt changed although the snapshot failed")
	}
}

func TestContractNothingInstalledIsANoOp(t *testing.T) {
	l := contractNewLayout(t)
	result, err := uninstall.CompleteUninstall(l.home, "", contractVersion)
	if err != nil {
		t.Fatal(err)
	}
	if result.ChangedFiles != nil || result.RemovedFiles != nil || result.RemovedDirectories != nil || result.FailedAgents != nil || result.AgentsRemovedFromState != nil {
		t.Fatalf("result = %+v", result)
	}
	if !reflect.DeepEqual(result.ManualActions, []string{contractExecutableHint}) {
		t.Fatalf("ManualActions = %v", result.ManualActions)
	}
	contractAbsent(t, l.claude)
	contractAbsent(t, l.state)
	if got := contractSnapshotDirs(t, l); len(got) != 1 {
		t.Fatalf("snapshots = %v, want one even when nothing changes", got)
	}

	partial, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if partial.ManualActions != nil {
		t.Fatalf("partial ManualActions = %v, want nil", partial.ManualActions)
	}
}

// --- persona ---

func TestContractPersonaComponent(t *testing.T) {
	l := contractNewLayout(t)
	contractWrite(t, l.prompt, "# Mine\n\n<!-- lsh:persona -->\np\n<!-- /lsh:persona -->\n\n<!-- lsh:engram-protocol -->\ne\n<!-- /lsh:engram-protocol -->\n", 0o600)
	contractWrite(t, l.settings, `{"outputStyle":"Neutral","permissions":{"allow":["x"]},"zeta":12345678901234567890,"alpha":1.50}`, 0o600)
	contractWrite(t, filepath.Join(l.rules, "lsh-commits.md"), "c", 0o644)
	contractWrite(t, filepath.Join(l.rules, "lsh-engram.md"), "e", 0o644)
	style := filepath.Join(l.claude, "output-styles", "neutral.md")
	contractWrite(t, style, "style", 0o644)
	contractWrite(t, l.state, `{"installed_agents":["claude-code"]}`, 0o644)

	result, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, []string{"persona"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.ChangedFiles, []string{l.prompt, l.settings}) {
		t.Fatalf("ChangedFiles = %v", result.ChangedFiles)
	}
	if !reflect.DeepEqual(result.RemovedFiles, []string{filepath.Join(l.rules, "lsh-commits.md")}) {
		t.Fatalf("RemovedFiles = %v", result.RemovedFiles)
	}
	if result.RemovedDirectories != nil {
		t.Fatalf("RemovedDirectories = %v", result.RemovedDirectories)
	}
	if got := contractRead(t, l.prompt); got != "# Mine\n\n<!-- lsh:engram-protocol -->\ne\n<!-- /lsh:engram-protocol -->\n" {
		t.Fatalf("prompt = %q", got)
	}
	if contractPerm(t, l.prompt) != 0o600 || contractPerm(t, l.settings) != 0o600 {
		t.Fatal("file modes were not kept")
	}
	if got := contractRead(t, l.settings); got != "{\n  \"alpha\": 1.50,\n  \"permissions\": {\n    \"allow\": [\n      \"x\"\n    ]\n  },\n  \"zeta\": 12345678901234567890\n}\n" {
		t.Fatalf("settings = %q", got)
	}
	// Pinned as-is: the output style file itself is not removed; its directory
	// is only removed when already empty, so the user is told to look at it.
	if contractRead(t, style) != "style" {
		t.Fatal("output style changed")
	}
	want := []string{
		"Remove manually if no longer needed: " + filepath.Dir(style) + " (directory still contains non-managed files)",
		"Remove manually if no longer needed: " + l.rules + " (directory still contains non-managed files)",
	}
	if !reflect.DeepEqual(result.ManualActions, want) {
		t.Fatalf("ManualActions = %v", result.ManualActions)
	}
	// A component-only removal never touches the recorded agents.
	if result.AgentsRemovedFromState != nil || contractRead(t, l.state) != `{"installed_agents":["claude-code"]}` {
		t.Fatalf("state touched: %v", result.AgentsRemovedFromState)
	}
}

func TestContractPersonaRemovesEmptiedFilesAndDirectories(t *testing.T) {
	l := contractNewLayout(t)
	contractWrite(t, l.prompt, "<!-- lsh:persona -->\np\n<!-- /lsh:persona -->\n", 0o644)
	contractWrite(t, l.settings, `{"outputStyle":"Anything at all"}`, 0o644)
	contractWrite(t, filepath.Join(l.rules, "lsh-commits.md"), "c", 0o644)
	if err := os.MkdirAll(filepath.Join(l.claude, "output-styles"), 0o755); err != nil {
		t.Fatal(err)
	}

	result, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, []string{"persona"})
	if err != nil {
		t.Fatal(err)
	}
	// Pinned as-is: a file a rewrite emptied and deleted is listed as changed.
	if !reflect.DeepEqual(result.ChangedFiles, []string{l.prompt, l.settings}) {
		t.Fatalf("ChangedFiles = %v", result.ChangedFiles)
	}
	if !reflect.DeepEqual(result.RemovedFiles, []string{filepath.Join(l.rules, "lsh-commits.md")}) {
		t.Fatalf("RemovedFiles = %v", result.RemovedFiles)
	}
	if !reflect.DeepEqual(result.RemovedDirectories, []string{l.rules, filepath.Join(l.claude, "output-styles")}) {
		t.Fatalf("RemovedDirectories = %v", result.RemovedDirectories)
	}
	if result.ManualActions != nil {
		t.Fatalf("ManualActions = %v", result.ManualActions)
	}
	for _, path := range []string{l.prompt, l.settings, l.rules, filepath.Join(l.claude, "output-styles")} {
		contractAbsent(t, path)
	}
	contractExists(t, l.claude)
}

func TestContractPersonaPreamble(t *testing.T) {
	cases := []struct {
		name, before, after string
	}{
		{
			"fingerprinted text before a marker goes",
			"## Personality\nSenior Architect\n## Rules\n- one\n\n<!-- lsh:engram-protocol -->\ne\n<!-- /lsh:engram-protocol -->\n",
			"<!-- lsh:engram-protocol -->\ne\n<!-- /lsh:engram-protocol -->\n",
		},
		{
			"frontmatter fingerprint",
			"---\nname: lsh Persona\ndescription: Teaching-oriented persona\n---\n\n<!-- lsh:other -->\nx\n<!-- /lsh:other -->\n",
			"<!-- lsh:other -->\nx\n<!-- /lsh:other -->\n",
		},
		{
			"preamble and persona block together",
			"## Personality\nSenior Architect\n## Rules\n\n<!-- lsh:persona -->\np\n<!-- /lsh:persona -->\n\n<!-- lsh:other -->\nx\n<!-- /lsh:other -->\n",
			"<!-- lsh:other -->\nx\n<!-- /lsh:other -->\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := contractNewLayout(t)
			contractWrite(t, l.prompt, tc.before, 0o644)
			result, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, []string{"persona"})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(result.ChangedFiles, []string{l.prompt}) {
				t.Fatalf("ChangedFiles = %v", result.ChangedFiles)
			}
			if got := contractRead(t, l.prompt); got != tc.after {
				t.Fatalf("prompt = %q, want %q", got, tc.after)
			}
		})
	}

	untouched := map[string]string{
		"fingerprints without any marker":  "## Personality\nSenior Architect\n## Rules\n- one\n",
		"two of three fingerprints":        "## Personality\nSenior Architect\n\n<!-- lsh:other -->\nx\n<!-- /lsh:other -->\n",
		"user text before a marker":        "# Mine\n\n<!-- lsh:other -->\nx\n<!-- /lsh:other -->\n",
		"fingerprints only after a marker": "<!-- lsh:other -->\nx\n<!-- /lsh:other -->\n## Personality\nSenior Architect\n## Rules\n",
	}
	for name, content := range untouched {
		t.Run(name, func(t *testing.T) {
			l := contractNewLayout(t)
			contractWrite(t, l.prompt, content, 0o644)
			result, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, []string{"persona"})
			if err != nil {
				t.Fatal(err)
			}
			if result.ChangedFiles != nil || contractRead(t, l.prompt) != content {
				t.Fatalf("prompt changed: %v %q", result.ChangedFiles, contractRead(t, l.prompt))
			}
		})
	}
}

// --- engram ---

func TestContractEngramGlobalScope(t *testing.T) {
	l := contractNewLayout(t)
	workspace := t.TempDir()
	contractWrite(t, filepath.Join(workspace, ".engram", "db.sqlite"), "data", 0o644)
	contractWrite(t, l.userConfig, "{\r\n  \"mcpServers\": {\"engram\": {\"command\": \"engram\"}, \"other\": {\"command\": \"x\"}},\r\n  \"numStartups\": 12345678901234567890\r\n}\r\n", 0o640)
	contractWrite(t, l.prompt, "mine\n\n<!-- lsh:engram-protocol -->\ne\n<!-- /lsh:engram-protocol -->\n", 0o644)
	contractWrite(t, filepath.Join(l.rules, "lsh-engram.md"), "e", 0o644)

	result, err := uninstall.PartialUninstall(l.home, workspace, contractVersion, []string{"claude-code"}, []string{"engram"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.ChangedFiles, []string{l.userConfig, l.prompt}) {
		t.Fatalf("ChangedFiles = %v", result.ChangedFiles)
	}
	if !reflect.DeepEqual(result.RemovedFiles, []string{filepath.Join(l.rules, "lsh-engram.md")}) || !reflect.DeepEqual(result.RemovedDirectories, []string{l.rules}) {
		t.Fatalf("removed = %v / %v", result.RemovedFiles, result.RemovedDirectories)
	}
	want := "{\r\n  \"mcpServers\": {\r\n    \"other\": {\r\n      \"command\": \"x\"\r\n    }\r\n  },\r\n  \"numStartups\": 12345678901234567890\r\n}\r\n"
	if got := contractRead(t, l.userConfig); got != want {
		t.Fatalf("user config = %q, want %q", got, want)
	}
	if contractPerm(t, l.userConfig) != 0o640 {
		t.Fatalf("user config mode = %v", contractPerm(t, l.userConfig))
	}
	if got := contractRead(t, l.prompt); got != "mine\n" {
		t.Fatalf("prompt = %q", got)
	}
	if contractRead(t, filepath.Join(workspace, ".engram", "db.sqlite")) != "data" {
		t.Fatal("project data removed by a global-scope uninstall")
	}
	if !reflect.DeepEqual(result.RestoreRoots, []string{l.home}) {
		t.Fatalf("RestoreRoots = %v", result.RestoreRoots)
	}
}

func TestContractEngramNeverDeletesTheClaudeRegistry(t *testing.T) {
	l := contractNewLayout(t)
	contractWrite(t, l.userConfig, `{"mcpServers":{"engram":{"command":"engram"}}}`, 0o600)
	result, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, []string{"engram"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.ChangedFiles, []string{l.userConfig}) {
		t.Fatalf("ChangedFiles = %v", result.ChangedFiles)
	}
	if got := contractRead(t, l.userConfig); got != "{}\n" {
		t.Fatalf("user config = %q, want an empty object kept on disk", got)
	}
	if contractPerm(t, l.userConfig) != 0o600 {
		t.Fatalf("mode = %v", contractPerm(t, l.userConfig))
	}
}

func TestContractEngramProjectScope(t *testing.T) {
	l := contractNewLayout(t)
	workspace := t.TempDir()
	data := filepath.Join(workspace, ".engram")
	contractWrite(t, filepath.Join(data, "db.sqlite"), "data", 0o644)
	contractWrite(t, filepath.Join(data, "nested", "x"), "x", 0o644)
	registry := `{"mcpServers":{"engram":{"command":"engram"}}}`
	contractWrite(t, l.userConfig, registry, 0o600)
	contractWrite(t, filepath.Join(l.rules, "lsh-engram.md"), "e", 0o644)
	contractWrite(t, l.state, `{"installed_agents":["claude-code"]}`, 0o644)

	result, err := uninstall.PartialUninstallWithEngramScopeSelection(l.home, workspace, contractVersion, []string{"claude-code"}, []string{"engram"}, model.EngramUninstallScopeProject)
	if err != nil {
		t.Fatal(err)
	}
	if result.ChangedFiles != nil || result.RemovedFiles != nil || !reflect.DeepEqual(result.RemovedDirectories, []string{data}) {
		t.Fatalf("result = %+v", result)
	}
	contractAbsent(t, data)
	contractExists(t, workspace)
	if contractRead(t, l.userConfig) != registry || contractRead(t, filepath.Join(l.rules, "lsh-engram.md")) != "e" {
		t.Fatal("global Engram integration changed by a project-scope uninstall")
	}
	if !reflect.DeepEqual(result.RestoreRoots, []string{l.home, workspace}) {
		t.Fatalf("RestoreRoots = %v", result.RestoreRoots)
	}
	if err := (backup.RestoreService{Roots: result.RestoreRoots}).Restore(result.Manifest); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if contractRead(t, filepath.Join(data, "db.sqlite")) != "data" || contractRead(t, filepath.Join(data, "nested", "x")) != "x" {
		t.Fatal("project data not restored")
	}
}

func TestContractEngramProjectScopeEdges(t *testing.T) {
	t.Run("blank workspace does nothing", func(t *testing.T) {
		l := contractNewLayout(t)
		registry := `{"mcpServers":{"engram":{"command":"engram"}}}`
		contractWrite(t, l.userConfig, registry, 0o600)
		result, err := uninstall.PartialUninstallWithEngramScopeSelection(l.home, "  ", contractVersion, []string{"claude-code"}, []string{"engram"}, model.EngramUninstallScopeProject)
		if err != nil {
			t.Fatal(err)
		}
		if result.ChangedFiles != nil || result.RemovedDirectories != nil || contractRead(t, l.userConfig) != registry {
			t.Fatalf("result = %+v", result)
		}
	})
	t.Run("no project data keeps home as the only root", func(t *testing.T) {
		l := contractNewLayout(t)
		workspace := t.TempDir()
		result, err := uninstall.PartialUninstallWithEngramScopeSelection(l.home, workspace, contractVersion, []string{"claude-code"}, []string{"engram"}, model.EngramUninstallScopeProject)
		if err != nil {
			t.Fatal(err)
		}
		// The planned path is still a backup target inside the workspace.
		if !reflect.DeepEqual(result.RestoreRoots, []string{l.home, workspace}) {
			t.Fatalf("RestoreRoots = %v", result.RestoreRoots)
		}
		if result.RemovedDirectories != nil {
			t.Fatalf("RemovedDirectories = %v", result.RemovedDirectories)
		}
	})
	t.Run("workspace equal to home adds no root", func(t *testing.T) {
		l := contractNewLayout(t)
		contractWrite(t, filepath.Join(l.home, ".engram", "db"), "d", 0o644)
		result, err := uninstall.PartialUninstallWithEngramScopeSelection(l.home, l.home+"/", contractVersion, []string{"claude-code"}, []string{"engram"}, model.EngramUninstallScopeProject)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(result.RestoreRoots, []string{l.home}) {
			t.Fatalf("RestoreRoots = %v", result.RestoreRoots)
		}
		contractAbsent(t, filepath.Join(l.home, ".engram"))
	})
	t.Run("any other scope value means global", func(t *testing.T) {
		l := contractNewLayout(t)
		workspace := t.TempDir()
		contractWrite(t, filepath.Join(workspace, ".engram", "db"), "d", 0o644)
		contractWrite(t, l.userConfig, `{"mcpServers":{"engram":{"command":"engram"}}}`, 0o600)
		result, err := uninstall.PartialUninstallWithEngramScopeSelection(l.home, workspace, contractVersion, []string{"claude-code"}, []string{"engram"}, "Project")
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(result.ChangedFiles, []string{l.userConfig}) {
			t.Fatalf("ChangedFiles = %v", result.ChangedFiles)
		}
		contractExists(t, filepath.Join(workspace, ".engram", "db"))
	})
}

func TestContractEngramScopeDoesNotStickToTheService(t *testing.T) {
	l := contractNewLayout(t)
	workspace := t.TempDir()
	svc, err := uninstall.NewService(l.home, workspace, contractVersion)
	if err != nil {
		t.Fatal(err)
	}
	agents := []model.AgentID{model.AgentClaudeCode}
	engram := []model.ComponentID{model.ComponentEngram}
	seed := func() {
		contractWrite(t, filepath.Join(workspace, ".engram", "db"), "d", 0o644)
		contractWrite(t, l.userConfig, `{"mcpServers":{"engram":{"command":"engram"}}}`, 0o600)
	}

	seed()
	if _, err := svc.PartialUninstallWithEngramScope(agents, engram, model.EngramUninstallScopeProject); err != nil {
		t.Fatal(err)
	}
	contractAbsent(t, filepath.Join(workspace, ".engram"))

	// The next plain call is global again.
	seed()
	result, err := svc.PartialUninstall(agents, engram)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.ChangedFiles, []string{l.userConfig}) {
		t.Fatalf("ChangedFiles = %v", result.ChangedFiles)
	}
	contractExists(t, filepath.Join(workspace, ".engram", "db"))

	// A scope set by hand is overridden by both entry points.
	seed()
	svc.SetEngramUninstallScope(model.EngramUninstallScopeProject)
	if _, err := svc.PartialUninstall(agents, engram); err != nil {
		t.Fatal(err)
	}
	contractExists(t, filepath.Join(workspace, ".engram", "db"))
	svc.SetEngramUninstallScope(model.EngramUninstallScopeProject)
	if _, err := svc.CompleteUninstall(); err != nil {
		t.Fatal(err)
	}
	contractExists(t, filepath.Join(workspace, ".engram", "db"))
}

// --- permissions ---

func TestContractPermissionsComponent(t *testing.T) {
	l := contractNewLayout(t)
	contractWrite(t, l.settings, "// mine\n{\n  \"permissions\": {\"allow\": [\"x\"]},\n  \"outputStyle\": \"Neutral\", // keep\n  \"html\": \"a<b\",\n}\n", 0o644)
	result, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, []string{"permissions"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.ChangedFiles, []string{l.settings}) || result.RemovedFiles != nil {
		t.Fatalf("result = %+v", result)
	}
	// Pinned as-is: the generic JSON cleaner normalizes the document, so
	// comments and trailing commas are lost and <, > and & become escapes.
	want := "{\n  \"html\": \"a" + `\u003c` + "b\",\n  \"outputStyle\": \"Neutral\"\n}\n"
	if got := contractRead(t, l.settings); got != want {
		t.Fatalf("settings = %q, want %q", got, want)
	}

	again, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, []string{"permissions"})
	if err != nil || again.ChangedFiles != nil {
		t.Fatalf("second run = %+v, %v", again, err)
	}
}

func TestContractJSONCleanupErrors(t *testing.T) {
	t.Run("unparseable settings", func(t *testing.T) {
		l := contractNewLayout(t)
		contractWrite(t, l.settings, "{not json", 0o644)
		contractWrite(t, l.state, `{"installed_agents":["claude-code"]}`, 0o644)
		result, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, []string{"permissions"})
		if err == nil || !strings.HasPrefix(err.Error(), `clean json file "`+l.settings+`": unmarshal json object: `) {
			t.Fatalf("error = %v", err)
		}
		if contractRead(t, l.settings) != "{not json" {
			t.Fatal("settings changed")
		}
		if !reflect.DeepEqual(result.FailedAgents, []model.AgentID{model.AgentClaudeCode}) {
			t.Fatalf("FailedAgents = %v", result.FailedAgents)
		}
		want := "Uninstall did not complete for claude-code at " + l.settings + ": " + err.Error() + ". Those agents are still recorded in " + l.state + ". Resolve the file, then rerun `lsh uninstall --agent claude-code --yes`."
		if !reflect.DeepEqual(result.ManualActions, []string{want}) {
			t.Fatalf("ManualActions = %v\nwant %v", result.ManualActions, want)
		}
		if result.BackupPath == "" {
			t.Fatal("a failed run must still report its snapshot")
		}
	})
	t.Run("trailing payload", func(t *testing.T) {
		l := contractNewLayout(t)
		contractWrite(t, l.settings, `{"permissions":{}} {"x":1}`, 0o644)
		_, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, []string{"permissions"})
		if err == nil || err.Error() != `clean json file "`+l.settings+`": unmarshal json object: unexpected trailing JSON payload` {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("symlinked settings", func(t *testing.T) {
		l := contractNewLayout(t)
		target := filepath.Join(l.home, "real.json")
		contractWrite(t, target, `{"permissions":{}}`, 0o644)
		if err := os.MkdirAll(l.claude, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, l.settings); err != nil {
			t.Fatal(err)
		}
		_, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, []string{"permissions"})
		if err == nil || err.Error() != `read json file "`+l.settings+`": refusing to read symlink "`+l.settings+`"` {
			t.Fatalf("error = %v", err)
		}
		if contractRead(t, target) != `{"permissions":{}}` {
			t.Fatal("link target changed")
		}
	})
	t.Run("symlinked prompt", func(t *testing.T) {
		l := contractNewLayout(t)
		target := filepath.Join(l.home, "real.md")
		contractWrite(t, target, "<!-- lsh:persona -->\np\n<!-- /lsh:persona -->\n", 0o644)
		if err := os.MkdirAll(l.claude, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, l.prompt); err != nil {
			t.Fatal(err)
		}
		_, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, []string{"persona"})
		if err == nil || err.Error() != `read file "`+l.prompt+`": refusing to read symlink "`+l.prompt+`"` {
			t.Fatalf("error = %v", err)
		}
		if contractRead(t, target) != "<!-- lsh:persona -->\np\n<!-- /lsh:persona -->\n" {
			t.Fatal("link target changed")
		}
	})
}

// --- skills ---

func TestContractSkillsComponent(t *testing.T) {
	l := contractNewLayout(t)
	embedded := contractEmbeddedSkillNames(t)
	shared := contractSharedNames(t)
	for _, name := range embedded {
		contractWrite(t, filepath.Join(l.skills, name, "SKILL.md"), "skill", 0o644)
	}
	for _, name := range shared {
		contractWrite(t, filepath.Join(l.skills, "_shared", name), "ref", 0o644)
	}
	retiredRef := filepath.Join(l.skills, "_shared", "provider-defect-report.md")
	contractWrite(t, retiredRef, "old", 0o644)
	userSkill := filepath.Join(l.skills, "my-skill", "SKILL.md")
	userNote := filepath.Join(l.skills, "_shared", "my-notes.md")
	oddSkill := filepath.Join(l.skills, "lsh-verification", "SKILL.md")
	contractWrite(t, userSkill, "mine", 0o644)
	contractWrite(t, userNote, "mine", 0o644)
	contractWrite(t, oddSkill, "orchestrator skill", 0o644)

	result, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, []string{"skills"})
	if err != nil {
		t.Fatal(err)
	}
	wantFiles := []string{}
	for _, name := range append(slices.Clone(shared), "provider-defect-report.md") {
		wantFiles = append(wantFiles, filepath.Join(l.skills, "_shared", name))
	}
	slices.Sort(wantFiles)
	if !reflect.DeepEqual(result.RemovedFiles, wantFiles) {
		t.Fatalf("RemovedFiles = %v\nwant %v", result.RemovedFiles, wantFiles)
	}
	wantDirs := []string{}
	for _, name := range embedded {
		wantDirs = append(wantDirs, filepath.Join(l.skills, name))
	}
	slices.Sort(wantDirs)
	if !reflect.DeepEqual(result.RemovedDirectories, wantDirs) {
		t.Fatalf("RemovedDirectories = %v\nwant %v", result.RemovedDirectories, wantDirs)
	}
	if result.ChangedFiles != nil {
		t.Fatalf("ChangedFiles = %v", result.ChangedFiles)
	}
	for _, path := range []string{userSkill, userNote} {
		if contractRead(t, path) != "mine" {
			t.Fatalf("%s changed", path)
		}
	}
	// The orchestrator's own skills belong to the full removal only.
	if contractRead(t, oddSkill) != "orchestrator skill" {
		t.Fatal("orchestrator skill removed by the skills component")
	}
	want := []string{
		"Remove manually if no longer needed: " + l.skills + " (directory still contains non-managed files)",
		"Remove manually if no longer needed: " + filepath.Join(l.skills, "_shared") + " (directory still contains non-managed files)",
	}
	if !reflect.DeepEqual(result.ManualActions, want) {
		t.Fatalf("ManualActions = %v", result.ManualActions)
	}
}

func TestContractSkillsRemovesEmptiedDirectoriesDeepestFirst(t *testing.T) {
	l := contractNewLayout(t)
	shared := contractSharedNames(t)
	contractWrite(t, filepath.Join(l.skills, "_shared", shared[0]), "ref", 0o644)
	result, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, []string{"skills"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.RemovedDirectories, []string{filepath.Join(l.skills, "_shared"), l.skills}) {
		t.Fatalf("RemovedDirectories = %v, want the child before its parent", result.RemovedDirectories)
	}
	contractAbsent(t, l.skills)
	contractExists(t, l.claude)
}

// --- full removal ---

func contractSeedFullInstall(t *testing.T, l contractLayout) {
	t.Helper()
	contractWrite(t, l.prompt, "# Mine\n\n<!-- lsh:persona -->\np\n<!-- /lsh:persona -->\n\n<!-- lsh:engram-protocol -->\ne\n<!-- /lsh:engram-protocol -->\n\n<!-- lsh:codegraph-guidance -->\nc\n<!-- /lsh:codegraph-guidance -->\n\ntail\n", 0o644)
	hook := func(command string) string {
		return `{"matcher":"","hooks":[{"type":"command","command":` + contractQuote(command) + `}]}`
	}
	settings := `{"model":"opus","outputStyle":"Neutral","permissions":{"allow":["x"]},` +
		`"statusLine":{"type":"command","command":` + contractQuote(contractStatusLineCmd) + `},` +
		`"hooks":{` +
		`"UserPromptSubmit":[` + hook(contractManagedHookCommands[0]) + `,` + hook(contractManagedHookCommands[1]) + `,` + hook("lsh guard prompt") + `],` +
		`"SessionStart":[` + hook("lsh review stop-hook --agent claude-code") + `,` + hook("lsh session start") + `,` + hook("mine start") + `],` +
		`"Stop":[{"matcher":"","hooks":[{"type":"command","command":"lsh review stop-hook --agent claude-code"},{"type":"command","command":"mine stop"}]}],` +
		`"PreToolUse":[` + hook("lsh guard pre-tool") + `],` +
		`"PostToolUse":[` + hook("lsh guard post-tool") + `],` +
		`"SessionEnd":[` + hook("lsh session end") + `],` +
		`"Notification":[` + hook("lsh guard prompt") + `]` +
		`}}`
	contractWrite(t, l.settings, settings, 0o600)
	contractWrite(t, l.userConfig, `{"mcpServers":{"engram":{"command":"engram"},"codegraph":{"command":"codegraph"}}}`, 0o600)
	for _, name := range []string{"lsh-commits.md", "lsh-engram.md", "lsh-codegraph.md", "lsh-orchestrator.md", "lsh-odd.md", "lsh-safety.md", "mine.md"} {
		contractWrite(t, filepath.Join(l.rules, name), name, 0o644)
	}
	contractWrite(t, filepath.Join(l.claude, "output-styles", "neutral.md"), "style", 0o644)
	contractWrite(t, filepath.Join(l.skills, contractEmbeddedSkillNames(t)[0], "SKILL.md"), "skill", 0o644)
	contractWrite(t, filepath.Join(l.skills, "lsh-verification", "SKILL.md"), "skill", 0o644)
	contractWrite(t, filepath.Join(l.skills, "lsh-odd-reference", "SKILL.md"), "skill", 0o644)
	contractWrite(t, filepath.Join(l.skills, "my-skill", "SKILL.md"), "mine", 0o644)
	contractWrite(t, filepath.Join(l.claude, "themes", "leash-dark.json"), "{}", 0o644)
	contractWrite(t, filepath.Join(l.claude, "themes", "leash-light.json"), "{}", 0o644)
	contractWrite(t, filepath.Join(l.claude, "lsh-statusline.sh"), "#!/bin/sh\n", 0o755)
	contractWrite(t, l.state, `{"installed_agents":["cursor","claude-code"],"custom":true}`, 0o644)
}

func contractCheckFullRemoval(t *testing.T, l contractLayout, result uninstall.Result, wantActions []string) {
	t.Helper()
	if !reflect.DeepEqual(result.ChangedFiles, []string{l.userConfig, l.prompt, l.settings}) {
		t.Fatalf("ChangedFiles = %v", result.ChangedFiles)
	}
	wantFiles := []string{
		filepath.Join(l.claude, "lsh-statusline.sh"),
		filepath.Join(l.rules, "lsh-codegraph.md"),
		filepath.Join(l.rules, "lsh-commits.md"),
		filepath.Join(l.rules, "lsh-engram.md"),
		filepath.Join(l.rules, "lsh-odd.md"),
		filepath.Join(l.rules, "lsh-orchestrator.md"),
		filepath.Join(l.rules, "lsh-safety.md"),
		filepath.Join(l.claude, "themes", "leash-dark.json"),
		filepath.Join(l.claude, "themes", "leash-light.json"),
	}
	if !reflect.DeepEqual(result.RemovedFiles, wantFiles) {
		t.Fatalf("RemovedFiles = %v\nwant %v", result.RemovedFiles, wantFiles)
	}
	wantDirs := []string{
		filepath.Join(l.skills, contractEmbeddedSkillNames(t)[0]),
		filepath.Join(l.skills, "lsh-odd-reference"),
		filepath.Join(l.skills, "lsh-verification"),
	}
	slices.Sort(wantDirs)
	wantDirs = append(wantDirs, filepath.Join(l.claude, "themes"))
	if !reflect.DeepEqual(result.RemovedDirectories, wantDirs) {
		t.Fatalf("RemovedDirectories = %v\nwant %v", result.RemovedDirectories, wantDirs)
	}
	if !reflect.DeepEqual(result.ManualActions, wantActions) {
		t.Fatalf("ManualActions = %v\nwant %v", result.ManualActions, wantActions)
	}
	if result.FailedAgents != nil {
		t.Fatalf("FailedAgents = %v", result.FailedAgents)
	}
	if !reflect.DeepEqual(result.AgentsRemovedFromState, []model.AgentID{model.AgentClaudeCode}) {
		t.Fatalf("AgentsRemovedFromState = %v", result.AgentsRemovedFromState)
	}

	if got := contractRead(t, l.prompt); got != "# Mine\n\ntail\n" {
		t.Fatalf("prompt = %q", got)
	}
	wantSettings := `{
  "hooks": {
    "Notification": [
      {
        "hooks": [
          {
            "command": "lsh guard prompt",
            "type": "command"
          }
        ],
        "matcher": ""
      }
    ],
    "SessionStart": [
      {
        "hooks": [
          {
            "command": "mine start",
            "type": "command"
          }
        ],
        "matcher": ""
      }
    ],
    "Stop": [
      {
        "hooks": [
          {
            "command": "mine stop",
            "type": "command"
          }
        ],
        "matcher": ""
      }
    ]
  },
  "model": "opus"
}
`
	if got := contractRead(t, l.settings); got != wantSettings {
		t.Fatalf("settings =\n%s\nwant\n%s", got, wantSettings)
	}
	if contractPerm(t, l.settings) != 0o600 {
		t.Fatalf("settings mode = %v", contractPerm(t, l.settings))
	}
	// CodeGraph's own MCP entry is not lsh's to remove.
	if got := contractRead(t, l.userConfig); got != "{\n  \"mcpServers\": {\n    \"codegraph\": {\n      \"command\": \"codegraph\"\n    }\n  }\n}\n" {
		t.Fatalf("user config = %q", got)
	}
	for _, kept := range []string{filepath.Join(l.rules, "mine.md"), filepath.Join(l.skills, "my-skill", "SKILL.md"), filepath.Join(l.claude, "output-styles", "neutral.md")} {
		contractExists(t, kept)
	}

	var state map[string]any
	if err := json.Unmarshal([]byte(contractRead(t, l.state)), &state); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(state["installed_agents"], []any{"cursor"}) {
		t.Fatalf("state installed_agents = %v", state["installed_agents"])
	}
}

func contractFullRemovalActions(l contractLayout) []string {
	return []string{
		"Remove manually if no longer needed: " + filepath.Join(l.claude, "output-styles") + " (directory still contains non-managed files)",
		"Remove manually if no longer needed: " + l.rules + " (directory still contains non-managed files)",
		"Remove manually if no longer needed: " + l.skills + " (directory still contains non-managed files)",
	}
}

func TestContractCompleteUninstall(t *testing.T) {
	l := contractNewLayout(t)
	contractSeedFullInstall(t, l)
	result, err := uninstall.CompleteUninstall(l.home, "", contractVersion)
	if err != nil {
		t.Fatal(err)
	}
	// The executable hint is appended after sorting, so it is always last.
	contractCheckFullRemoval(t, l, result, append(contractFullRemovalActions(l), contractExecutableHint))

	again, err := uninstall.CompleteUninstall(l.home, "", contractVersion)
	if err != nil {
		t.Fatal(err)
	}
	if again.ChangedFiles != nil || again.RemovedFiles != nil || again.RemovedDirectories != nil || again.AgentsRemovedFromState != nil {
		t.Fatalf("second run = %+v", again)
	}
}

func TestContractPartialUninstallWithEveryComponentIsAFullRemoval(t *testing.T) {
	for name, components := range map[string][]string{
		"no components listed":  nil,
		"all four in any order": {"skills", "permissions", "engram", "persona"},
	} {
		t.Run(name, func(t *testing.T) {
			l := contractNewLayout(t)
			contractSeedFullInstall(t, l)
			result, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, components)
			if err != nil {
				t.Fatal(err)
			}
			contractCheckFullRemoval(t, l, result, contractFullRemovalActions(l))
		})
	}
}

func TestContractThreeComponentsLeaveFullRemovalAssetsAlone(t *testing.T) {
	l := contractNewLayout(t)
	contractSeedFullInstall(t, l)
	result, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, []string{"persona", "engram", "permissions"})
	if err != nil {
		t.Fatal(err)
	}
	for _, kept := range []string{
		filepath.Join(l.claude, "lsh-statusline.sh"),
		filepath.Join(l.rules, "lsh-codegraph.md"),
		filepath.Join(l.rules, "lsh-orchestrator.md"),
		filepath.Join(l.rules, "lsh-odd.md"),
		filepath.Join(l.rules, "lsh-safety.md"),
		filepath.Join(l.claude, "themes", "leash-dark.json"),
		filepath.Join(l.skills, "lsh-verification", "SKILL.md"),
		filepath.Join(l.skills, contractEmbeddedSkillNames(t)[0], "SKILL.md"),
	} {
		contractExists(t, kept)
	}
	settings := contractRead(t, l.settings)
	for _, command := range contractManagedHookCommands {
		if !strings.Contains(settings, contractQuote(command)) {
			t.Fatalf("managed hook %q removed by a partial uninstall", command)
		}
	}
	if !strings.Contains(settings, contractStatusLineCmd) || strings.Contains(settings, "outputStyle") || strings.Contains(settings, "permissions") {
		t.Fatalf("settings = %s", settings)
	}
	if got := contractRead(t, l.prompt); got != "# Mine\n\n<!-- lsh:codegraph-guidance -->\nc\n<!-- /lsh:codegraph-guidance -->\n\ntail\n" {
		t.Fatalf("prompt = %q", got)
	}
	if result.AgentsRemovedFromState != nil || !strings.Contains(contractRead(t, l.state), "claude-code") {
		t.Fatal("state changed by a partial uninstall")
	}
}

func TestContractFullRemovalSettingsVariants(t *testing.T) {
	stop := `{"matcher":"","hooks":[{"type":"command","command":"lsh review stop-hook --agent claude-code"}]}`
	cases := []struct {
		name, before string
		after        *string // nil: the file must be gone
	}{
		{"only managed hooks and members deletes the file", `{"hooks":{"Stop":[` + stop + `]},"outputStyle":"Neutral","permissions":{}}`, nil},
		// Pinned as-is: the status line cleanup runs last and never deletes the
		// file, so a settings file emptied by it stays as an empty object.
		{"managed status line leaves an empty object", `{"hooks":{"Stop":[` + stop + `]},"statusLine":{"type":"command","command":"` + contractStatusLineCmd + `"},"outputStyle":"Neutral","permissions":{}}`, contractPtr("{\n}\n")},
		{"foreign statusLine is kept", `{"hooks":{"Stop":[` + stop + `]},"statusLine":{"type":"command","command":"my-line"}}`, contractPtr("{\n  \"statusLine\": {\n    \"command\": \"my-line\",\n    \"type\": \"command\"\n  }\n}\n")},
		{"edited managed command is kept", `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"lsh review stop-hook --agent claude-code --verbose"}]}]}}`, contractPtr(`{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"lsh review stop-hook --agent claude-code --verbose"}]}]}}`)},
		{"subagent stop is cleaned too", `{"hooks":{"SubagentStop":[` + stop + `]},"model":"opus"}`, contractPtr("{\n  \"model\": \"opus\"\n}\n")},
		// Pinned as-is: a group with an empty hooks list is dropped as well.
		{"empty group in a managed event is dropped", `{"hooks":{"Stop":[{"matcher":"x","hooks":[]}]},"model":"opus"}`, contractPtr("{\n  \"model\": \"opus\"\n}\n")},
		{"odd shapes are left alone", `{"hooks":{"Stop":["text",{"matcher":"x"}],"PreToolUse":{}},"model":"opus"}`, contractPtr(`{"hooks":{"Stop":["text",{"matcher":"x"}],"PreToolUse":{}},"model":"opus"}`)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := contractNewLayout(t)
			contractWrite(t, l.settings, tc.before, 0o644)
			if _, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, nil); err != nil {
				t.Fatal(err)
			}
			if tc.after == nil {
				contractAbsent(t, l.settings)
				return
			}
			if got := contractRead(t, l.settings); got != *tc.after {
				t.Fatalf("settings = %q\nwant %q", got, *tc.after)
			}
		})
	}
}

func contractPtr(value string) *string { return &value }

func TestContractFullRemovalKeepsJSONCTextAroundHooks(t *testing.T) {
	l := contractNewLayout(t)
	seed := "// header\n{\n  \"model\": \"opus\", // keep\n  \"hooks\": {\"Stop\": [{\"matcher\": \"\", \"hooks\": [{\"type\": \"command\", \"command\": \"lsh guard prompt\"}]}], \"Notification\": []},\n}\n"
	contractWrite(t, l.settings, seed, 0o644)
	result, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.ChangedFiles, []string{l.settings}) {
		t.Fatalf("ChangedFiles = %v", result.ChangedFiles)
	}
	want := "// header\n{\n  \"model\": \"opus\", // keep\n  \"hooks\": {\n    \"Notification\": []\n  },\n}\n"
	if got := contractRead(t, l.settings); got != want {
		t.Fatalf("settings = %q\nwant %q", got, want)
	}
}

func TestContractFullRemovalRefusesCommentedHooksAndKeepsAgentRecorded(t *testing.T) {
	l := contractNewLayout(t)
	seed := "{\n  \"hooks\": {\n    // mine\n    \"Stop\": [{\"hooks\": [{\"type\": \"command\", \"command\": \"lsh guard prompt\"}]}]\n  }\n}\n"
	contractWrite(t, l.settings, seed, 0o644)
	contractWrite(t, filepath.Join(l.rules, "lsh-commits.md"), "c", 0o644)
	contractWrite(t, l.state, `{"installed_agents":["claude-code"]}`, 0o644)

	result, err := uninstall.CompleteUninstall(l.home, "", contractVersion)
	wantErr := `clean skill-registry hook "` + l.settings + `": refuse to remove hooks [Stop] spelled with escapes or holding comments; remove the lsh hooks yourself`
	if err == nil || err.Error() != wantErr {
		t.Fatalf("error = %v\nwant %s", err, wantErr)
	}
	if contractRead(t, l.settings) != seed {
		t.Fatal("settings changed")
	}
	// Every other operation still ran.
	contractAbsent(t, filepath.Join(l.rules, "lsh-commits.md"))
	if !reflect.DeepEqual(result.RemovedFiles, []string{filepath.Join(l.rules, "lsh-commits.md")}) {
		t.Fatalf("RemovedFiles = %v", result.RemovedFiles)
	}
	if !reflect.DeepEqual(result.FailedAgents, []model.AgentID{model.AgentClaudeCode}) || result.AgentsRemovedFromState != nil {
		t.Fatalf("FailedAgents = %v, removed = %v", result.FailedAgents, result.AgentsRemovedFromState)
	}
	if contractRead(t, l.state) != `{"installed_agents":["claude-code"]}` {
		t.Fatal("a failed agent was removed from state")
	}
	want := "Uninstall did not complete for claude-code at " + l.settings + ": " + wantErr + ". Those agents are still recorded in " + l.state + ". Resolve the file, then rerun `lsh uninstall --agent claude-code --yes`."
	if !slices.Contains(result.ManualActions, want) {
		t.Fatalf("ManualActions = %v\nwant to contain %s", result.ManualActions, want)
	}
	// Pinned as-is: a failed complete uninstall returns before adding the
	// executable hint.
	if slices.Contains(result.ManualActions, contractExecutableHint) {
		t.Fatal("executable hint present on a failed run")
	}
}

// --- state ---

func TestContractStateUpdate(t *testing.T) {
	t.Run("agent not recorded", func(t *testing.T) {
		l := contractNewLayout(t)
		contractWrite(t, l.state, `{"installed_agents":["cursor"]}`, 0o644)
		result, err := uninstall.CompleteUninstall(l.home, "", contractVersion)
		if err != nil {
			t.Fatal(err)
		}
		if result.AgentsRemovedFromState != nil || contractRead(t, l.state) != `{"installed_agents":["cursor"]}` {
			t.Fatalf("state rewritten: %v", result.AgentsRemovedFromState)
		}
	})
	t.Run("unreadable state is an error after the cleanup", func(t *testing.T) {
		l := contractNewLayout(t)
		contractWrite(t, l.state, `{broken`, 0o644)
		contractWrite(t, filepath.Join(l.rules, "lsh-commits.md"), "c", 0o644)
		result, err := uninstall.CompleteUninstall(l.home, "", contractVersion)
		if err == nil || !strings.HasPrefix(err.Error(), "read install state: ") {
			t.Fatalf("error = %v", err)
		}
		contractAbsent(t, filepath.Join(l.rules, "lsh-commits.md"))
		if result.FailedAgents != nil || result.AgentsRemovedFromState != nil {
			t.Fatalf("result = %+v", result)
		}
		if contractRead(t, l.state) != `{broken` {
			t.Fatal("state changed")
		}
	})
	t.Run("state follows LSH_HOME while backups do not", func(t *testing.T) {
		l := contractNewLayout(t)
		elsewhere, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("LSH_HOME", elsewhere)
		contractWrite(t, filepath.Join(elsewhere, "state.json"), `{"installed_agents":["claude-code"]}`, 0o644)
		result, err := uninstall.CompleteUninstall(l.home, "", contractVersion)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(result.AgentsRemovedFromState, []model.AgentID{model.AgentClaudeCode}) {
			t.Fatalf("AgentsRemovedFromState = %v", result.AgentsRemovedFromState)
		}
		// Pinned as-is: the snapshot still goes under <home>/.lsh/backups.
		if filepath.Dir(result.BackupPath) != l.backups {
			t.Fatalf("BackupPath = %q", result.BackupPath)
		}
	})
}

// Pinned as-is: a prompt file with CRLF line ends comes back with a doubled
// carriage return on every line, because the section removal keeps the CRs and
// the line-end restoration then adds another one.
func TestContractMarkdownRewriteDoublesCarriageReturns(t *testing.T) {
	l := contractNewLayout(t)
	contractWrite(t, l.prompt, "mine\r\n\r\n<!-- lsh:persona -->\r\np\r\n<!-- /lsh:persona -->\r\nafter\r\n", 0o644)
	if _, err := uninstall.PartialUninstall(l.home, "", contractVersion, []string{"claude-code"}, []string{"persona"}); err != nil {
		t.Fatal(err)
	}
	if got, want := contractRead(t, l.prompt), "mine\r\r\n\r\r\n\r\r\nafter\r\r\n"; got != want {
		t.Fatalf("prompt = %q, want %q", got, want)
	}
}
