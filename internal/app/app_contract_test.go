package app_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/app"
	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
)

// contractHome points HOME at a fresh directory, clears the isolation
// variables and pins the reported version.
func contractHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("LSH_HOME", "")
	t.Setenv("LSH_ENGRAM_BIN", "")
	previous := app.Version
	app.Version = "9.8.7-contract"
	t.Cleanup(func() { app.Version = previous })
	return home
}

// contractRun calls RunArgs and returns what it wrote to the given writer and
// to the process's standard error.
func contractRun(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	reader, writer, pipeErr := os.Pipe()
	if pipeErr != nil {
		t.Fatal(pipeErr)
	}
	previous := os.Stderr
	os.Stderr = writer
	captured := make(chan string, 1)
	go func() {
		data, _ := io.ReadAll(reader)
		captured <- string(data)
	}()
	var out bytes.Buffer
	err = app.RunArgs(args, &out)
	os.Stderr = previous
	_ = writer.Close()
	stderr = <-captured
	_ = reader.Close()
	return out.String(), stderr, err
}

func contractWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestContractVersionValues(t *testing.T) {
	if app.DefaultVersion != "1.0.2" {
		t.Fatalf("DefaultVersion = %q", app.DefaultVersion)
	}
	for _, value := range []string{"1.0.2", "v1.2.3", "", "Dev", "(devel)", " dev"} {
		if got := app.ResolveVersion(value); got != value {
			t.Errorf("ResolveVersion(%q) = %q, want it unchanged", value, got)
		}
	}
}

func TestContractVersionCommand(t *testing.T) {
	contractHome(t)
	for _, args := range [][]string{{"version"}, {"--version"}, {"-v"}, {"version", "--json", "extra"}} {
		stdout, stderr, err := contractRun(t, args...)
		if err != nil || stdout != "lsh 9.8.7-contract\n" || stderr != "" {
			t.Errorf("RunArgs(%q) = %q, %q, %v", args, stdout, stderr, err)
		}
	}
}

func TestContractHelpCommand(t *testing.T) {
	contractHome(t)
	help, stderr, err := contractRun(t, "help")
	if err != nil || stderr != "" {
		t.Fatalf("RunArgs(help) = %q, %v", stderr, err)
	}
	for _, args := range [][]string{{"--help"}, {"-h"}, {"help", "install"}} {
		if again, _, err := contractRun(t, args...); err != nil || again != help {
			t.Errorf("RunArgs(%q) does not print the global help: %v", args, err)
		}
	}

	if !strings.HasPrefix(help, "lsh — leash: a managed Claude Code setup (9.8.7-contract)\n\nUSAGE\n  lsh                     Launch interactive TUI\n  lsh <command> [flags]\n\nCOMMANDS\n") {
		t.Fatalf("help opens with:\n%.200s", help)
	}
	if !strings.HasSuffix(help, "\nFLAGS\n  --help, -h    Show global help; every review subcommand also supports help\n\nRun 'lsh help' for this message.\nDocumentation: https://github.com/Gentleman-Programming/gentle-ai\n") {
		t.Fatalf("help closes with:\n%s", help[len(help)-300:])
	}
	at := -1
	for _, entry := range []string{
		"\n  install      ", "\n  uninstall    ", "\n  sync         ", "\n  codegraph init --cwd <project-root>\n",
		"\n  skill-registry refresh [--force] [--quiet] [--no-gitignore] [--cwd <project>]\n",
		"\n  skill-registry list [--json] [--cwd <project>]\n",
		"\n  guard pre-tool\n", "\n  guard post-tool\n", "\n  guard prompt\n",
		"\n  guard floor [--cwd <repo>] [--base-ref <ref>] [--json]\n",
		"\n  statusline --segment\n", "\n  session start\n", "\n  session end\n",
		"\n  review start [--cwd <repo>] [--base-ref <ref>] [--focus <risk|resilience|readability|reliability>] [--locale <en|es>]\n",
		"\n  review capture-result --lineage <id> --target <id> --lens <lens> --order <n> --input <review.json>\n",
		"\n  review capture-correction-plan ", "\n  review capture-refuter ", "\n  review capture-validation ",
		"\n  review inspect-candidate ", "\n  review validate --gate <gate> [--cwd <repo>]\n", "\n  review status [--cwd <repo>]\n",
		"\n  review repair --preflight [--cwd <repo>]\n", "\n  review consent <status|revoke> [--cwd <repo>]\n",
		"\n  review mode <enable|disable|status> [--cwd <repo>] [--scope <global|clone>]\n",
		"\n\n  orchestrator mode <full-delegation|status> [--json]\n",
		"\n\n  update       Check for available updates\n", "\n  upgrade      Apply updates to managed tools\n",
		"\n  restore      Restore a config backup\n", "\n  doctor       ", "\n  version      Print version\n\nFLAGS\n",
	} {
		next := strings.Index(help, entry)
		if next < 0 || next < at {
			t.Fatalf("help entry %q is missing or out of order", entry)
		}
		at = next
	}
	if !strings.Contains(help, "(35% and 25% remaining, from the statusline bridge)") || strings.Contains(help, "%%") || strings.Contains(help, "%!") {
		t.Fatal("help does not render its percent signs literally")
	}
	if strings.Count(help, "9.8.7-contract") != 1 {
		t.Fatal("help must name the version exactly once")
	}
	sum := sha256.Sum256([]byte(help))
	if got := hex.EncodeToString(sum[:]); got != "a49cdc8426ea5729d178c9121d086877c9b178ed821a444dd7c1ab2b259933d5" {
		t.Fatalf("help text sha256 = %s; the help text is pinned byte for byte, see docs/specs/go/app.md", got)
	}
}

func TestContractUsageErrorsNeedNoSystemDetection(t *testing.T) {
	contractHome(t)
	t.Chdir(t.TempDir())
	for _, tc := range []struct {
		args    []string
		message string
	}{
		{[]string{"orchestrator"}, "usage: lsh orchestrator mode <full-delegation|status> [--json]"},
		{[]string{"orchestrator", "status"}, "usage: lsh orchestrator mode <full-delegation|status> [--json]"},
		{[]string{"orchestrator", "--help"}, "usage: lsh orchestrator mode <full-delegation|status> [--json]"},
		{[]string{"skill-registry"}, "usage: lsh skill-registry <refresh|list> [flags]"},
		{[]string{"skill-registry", "--help"}, `unknown skill-registry command "--help" (want refresh or list)`},
		{[]string{"skill-registry", "Refresh"}, `unknown skill-registry command "Refresh" (want refresh or list)`},
		{[]string{"skill-registry", "refresh", "--cwd"}, "--cwd requires a value"},
		{[]string{"skill-registry", "refresh", "--force", "--bogus", "--cwd"}, `unknown skill-registry refresh argument "--bogus"`},
		{[]string{"skill-registry", "refresh", "--json"}, `unknown skill-registry refresh argument "--json"`},
		{[]string{"skill-registry", "refresh", "--help"}, `unknown skill-registry refresh argument "--help"`},
		{[]string{"skill-registry", "list", "--cwd"}, "--cwd requires a value"},
		{[]string{"skill-registry", "list", "--force"}, `unknown skill-registry list argument "--force"`},
		{[]string{"skill-registry", "list", "extra"}, `unknown skill-registry list argument "extra"`},
		{[]string{"upgrade", "--help"}, `unsupported upgrade argument: "--help"`},
		{[]string{"upgrade", "-h"}, `unsupported upgrade argument: "-h"`},
		{[]string{"upgrade", "engram", "--dry-run", "--yes", "--also-bad"}, `unsupported upgrade argument: "--yes"`},
		{[]string{"upgrade", "-"}, `unsupported upgrade argument: "-"`},
	} {
		stdout, stderr, err := contractRun(t, tc.args...)
		if err == nil || err.Error() != tc.message || stdout != "" || stderr != "" {
			t.Errorf("RunArgs(%q) = %q, %q, %v; want the error %q and no output", tc.args, stdout, stderr, err, tc.message)
		}
	}
}

func TestContractIsolationVariablesAreCheckedAfterPlatformIndependentCommands(t *testing.T) {
	contractHome(t)
	t.Setenv("LSH_HOME", "relative/home")

	if stdout, _, err := contractRun(t, "version"); err != nil || stdout != "lsh 9.8.7-contract\n" {
		t.Fatalf("version with an invalid LSH_HOME = %q, %v; want it answered", stdout, err)
	}
	if _, _, err := contractRun(t, "upgrade", "--bogus"); err == nil || err.Error() != `unsupported upgrade argument: "--bogus"` {
		t.Fatalf("upgrade arguments must be rejected before the isolation check: %v", err)
	}
	for _, args := range [][]string{{"update"}, {"doctor"}, {"sync"}, {"install", "--dry-run"}, {"restore", "--list"}, {"no-such-command"}, {"upgrade", "--dry-run"}} {
		stdout, stderr, err := contractRun(t, args...)
		if err == nil || err.Error() != `LSH_HOME must be an absolute path, got "relative/home"` || stdout != "" || stderr != "" {
			t.Errorf("RunArgs(%q) = %q, %q, %v; want the LSH_HOME rejection and no output", args, stdout, stderr, err)
		}
	}
}

func TestContractNoArgumentsRefusesWithoutATerminal(t *testing.T) {
	contractHome(t)
	// A regular file is never a terminal, wherever the test is run from.
	file, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stdout
	os.Stdout = file
	t.Cleanup(func() {
		os.Stdout = previous
		_ = file.Close()
	})

	for _, args := range [][]string{nil, {}} {
		var out bytes.Buffer
		err := app.RunArgs(args, &out)
		const want = "lsh requires both stdin and stdout to be terminals (TTYs); use --version, lsh update, or --help for non-interactive use"
		if err == nil || err.Error() != want || out.Len() != 0 {
			t.Fatalf("RunArgs(%v) = %q, %v; want %q", args, out.String(), err, want)
		}
	}
}

func TestContractSkillRegistryListAndRefreshOutput(t *testing.T) {
	home := contractHome(t)
	bare := t.TempDir()
	t.Chdir(bare)

	if stdout, _, err := contractRun(t, "skill-registry", "list"); err != nil || stdout != "No skills found.\n" {
		t.Fatalf("list in an empty directory = %q, %v", stdout, err)
	}
	if stdout, _, err := contractRun(t, "skill-registry", "list", "--json"); err != nil || stdout != "[]\n" {
		t.Fatalf("list --json in an empty directory = %q, %v", stdout, err)
	}

	// A directory with no project marker is skipped: one line, or nothing
	// under --quiet, and no file is created either way.
	resolved, err := filepath.EvalSymlinks(bare)
	if err != nil {
		t.Fatal(err)
	}
	stdout, _, err := contractRun(t, "skill-registry", "refresh")
	notice := regexp.MustCompile(`^Skill registry refresh skipped \(no-project-marker\): (.+) is not a project root; run it from a project directory \(one containing \.git or \.atl\), or create the project first\.\n$`).FindStringSubmatch(stdout)
	if err != nil || notice == nil {
		t.Fatalf("refresh outside a project = %q, %v", stdout, err)
	}
	if shown, evalErr := filepath.EvalSymlinks(notice[1]); evalErr != nil || shown != resolved || !filepath.IsAbs(notice[1]) {
		t.Fatalf("skip notice names %q, want the absolute working directory %q", notice[1], resolved)
	}
	for _, flag := range []string{"--quiet", "-q"} {
		if stdout, _, err := contractRun(t, "skill-registry", "refresh", flag); err != nil || stdout != "" {
			t.Fatalf("refresh %s outside a project = %q, %v; want silence", flag, stdout, err)
		}
	}
	stdout, _, err = contractRun(t, "skill-registry", "refresh", "--cwd", home)
	if err != nil || !strings.HasPrefix(stdout, "Skill registry refresh skipped (home-directory): "+home+" is not a project root; ") {
		t.Fatalf("refresh --cwd <home> = %q, %v", stdout, err)
	}
	if entries, err := os.ReadDir(bare); err != nil || len(entries) != 0 {
		t.Fatalf("a skipped refresh wrote %v", entries)
	}

	// A project skill is listed as name, scope and path separated by tabs.
	project := t.TempDir()
	skill := filepath.Join(project, "skills", "contract-skill", "SKILL.md")
	contractWriteFile(t, skill, "---\nname: contract-skill\ndescription: a skill for the contract test\n---\n\nBody.\n")
	stdout, _, err = contractRun(t, "skill-registry", "list", "--cwd", project)
	fields := strings.Split(strings.TrimSuffix(stdout, "\n"), "\t")
	if err != nil || len(fields) != 3 || fields[0] != "contract-skill" || fields[1] != "project" || !strings.HasSuffix(fields[2], filepath.Join("skills", "contract-skill", "SKILL.md")) || !strings.HasSuffix(stdout, "\n") {
		t.Fatalf("list --cwd <project> = %q, %v", stdout, err)
	}
	stdout, _, err = contractRun(t, "skill-registry", "list", "--json", "--cwd", project)
	if err != nil || !regexp.MustCompile(`(?s)^\[\n  \{\n    "name": "contract-skill",\n    "scope": "project",\n    "description": "a skill for the contract test",\n    "path": "[^"]+SKILL\.md"\n  \}\n\]\n$`).MatchString(stdout) {
		t.Fatalf("list --json --cwd <project> = %q, %v", stdout, err)
	}
}

func TestContractLegacyMigrationRunsBeforeEveryCommand(t *testing.T) {
	home := contractHome(t)
	if err := os.MkdirAll(filepath.Join(home, ".gentle-ai"), 0o755); err != nil {
		t.Fatal(err)
	}
	prompt := filepath.Join(home, ".claude", "CLAUDE.md")
	contractWriteFile(t, prompt, "<!-- gentle-ai:persona -->\nmine\n<!-- /gentle-ai:persona -->\n")

	stdout, stderr, err := contractRun(t, "version")
	if err != nil || stdout != "lsh 9.8.7-contract\n" {
		t.Fatalf("version over a legacy install = %q, %v", stdout, err)
	}
	if !regexp.MustCompile("^lsh: migrated the legacy gentle-ai install \\([1-9][0-9]* paths\\); run `lsh sync` to refresh managed assets\n$").MatchString(stderr) {
		t.Fatalf("migration notice = %q", stderr)
	}
	data, readErr := os.ReadFile(prompt)
	if readErr != nil || string(data) != "<!-- lsh:persona -->\nmine\n<!-- /lsh:persona -->\n" {
		t.Fatalf("CLAUDE.md after migration = %q, %v", data, readErr)
	}

	// Nothing is left to migrate: the next command is silent.
	if _, stderr, err := contractRun(t, "version"); err != nil || stderr != "" {
		t.Fatalf("second run = %q, %v; want no notice", stderr, err)
	}
}

func TestContractLegacyMigrationFailureStopsEveryCommand(t *testing.T) {
	home := contractHome(t)
	if err := os.MkdirAll(filepath.Join(home, ".gentle-ai"), 0o755); err != nil {
		t.Fatal(err)
	}
	contractWriteFile(t, filepath.Join(home, ".claude", "agents", ".gentle-ai-native-agent-ownership.json"), "{not json")

	for _, args := range [][]string{{"version"}, {"help"}, {"skill-registry"}} {
		stdout, _, err := contractRun(t, args...)
		if err == nil || !strings.HasPrefix(err.Error(), "migrate legacy gentle-ai install to lsh: parse agent ownership ledger ") || stdout != "" {
			t.Errorf("RunArgs(%q) = %q, %v; want the migration failure and no output", args, stdout, err)
		}
	}

	// LSH_HOME switches the migration off, so the same tree answers.
	t.Setenv("LSH_HOME", filepath.Join(home, "isolated"))
	if stdout, stderr, err := contractRun(t, "version"); err != nil || stdout != "lsh 9.8.7-contract\n" || stderr != "" {
		t.Fatalf("version with LSH_HOME set = %q, %q, %v", stdout, stderr, err)
	}
}

func contractManifest(t *testing.T, root, dir, id string, created time.Time) {
	t.Helper()
	if err := backup.WriteManifest(filepath.Join(root, dir, backup.ManifestFilename), backup.Manifest{ID: id, CreatedAt: created, RootDir: filepath.Join(root, dir)}); err != nil {
		t.Fatal(err)
	}
}

func contractBackupIDs(manifests []backup.Manifest) []string {
	var ids []string
	for _, manifest := range manifests {
		ids = append(ids, manifest.ID)
	}
	return ids
}

func TestContractListBackups(t *testing.T) {
	home := contractHome(t)
	if got := app.ListBackups(); got != nil {
		t.Fatalf("ListBackups() without a backups directory = %v, want nil", got)
	}

	root := filepath.Join(home, ".lsh", "backups")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := app.ListBackups(); got == nil || len(got) != 0 {
		t.Fatalf("ListBackups() with an empty backups directory = %#v, want an empty non-nil slice", got)
	}

	base := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	// Directory names sort a, b, c; creation times do not.
	contractManifest(t, root, "a", "middle", base.Add(time.Hour))
	contractManifest(t, root, "b", "newest", base.Add(2*time.Hour))
	contractManifest(t, root, "c", "oldest", base)
	contractWriteFile(t, filepath.Join(root, "d", "manifest.json"), "{not json")
	contractWriteFile(t, filepath.Join(root, "e", "other.json"), "{}")
	contractWriteFile(t, filepath.Join(root, "manifest.json"), `{"id":"stray file"}`)
	contractManifest(t, filepath.Join(root, "f"), "nested", "too deep", base.Add(9*time.Hour))

	if got := contractBackupIDs(app.ListBackups()); !reflect.DeepEqual(got, []string{"newest", "middle", "oldest"}) {
		t.Fatalf("ListBackups() ids = %v, want newest first and unreadable entries skipped", got)
	}

	// LSH_HOME moves the backups directory.
	isolated := t.TempDir()
	t.Setenv("LSH_HOME", isolated)
	if got := app.ListBackups(); got != nil {
		t.Fatalf("ListBackups() under an empty LSH_HOME = %v, want nil", got)
	}
	contractManifest(t, filepath.Join(isolated, "backups"), "x", "isolated", base)
	if got := contractBackupIDs(app.ListBackups()); !reflect.DeepEqual(got, []string{"isolated"}) {
		t.Fatalf("ListBackups() under LSH_HOME = %v", got)
	}
}
