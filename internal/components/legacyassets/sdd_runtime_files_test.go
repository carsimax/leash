package legacyassets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRetireSDDOrchestratorBlockRemovesOnlyTheManagedBlock(t *testing.T) {
	dir := t.TempDir()
	prompt := filepath.Join(dir, "agents.md")
	content := "# Mine\n\n<!-- gentle-ai:engram-protocol -->\nengram\n<!-- /gentle-ai:engram-protocol -->\n\n<!-- gentle-ai:sdd-orchestrator -->\n# SDD Orchestrator\n<!-- /gentle-ai:sdd-orchestrator -->\n\n## After\n"
	writeFixture(t, prompt, []byte(content))

	// The removal target must not alias the active prompt on case-insensitive
	// filesystems; active-file identity preservation is covered separately.
	active := filepath.Join(dir, "active-prompt.md")
	writeFixture(t, active, []byte("# Active\n"))
	res, err := RetireSDDOrchestratorBlock(dir, prompt, active)
	if err != nil {
		t.Fatal(err)
	}
	want := "# Mine\n\n<!-- gentle-ai:engram-protocol -->\nengram\n<!-- /gentle-ai:engram-protocol -->\n\n## After\n"
	if got, _ := os.ReadFile(prompt); string(got) != want || !res.Removed {
		t.Fatalf("prompt = %q (removed %v), want %q", got, res.Removed, want)
	}
	if got, err := os.ReadFile(active); err != nil || string(got) != "# Active\n" {
		t.Fatalf("active prompt = %q, %v; want unchanged", got, err)
	}
	again, err := RetireSDDOrchestratorBlock(dir, prompt, "")
	if err != nil || again.Removed {
		t.Fatalf("second retirement = %+v, %v", again, err)
	}

	// An unterminated block has no ownership boundary: untouched, reported.
	open := "<!-- gentle-ai:sdd-orchestrator -->\nmine to the end\n"
	writeFixture(t, prompt, []byte(open))
	if res, err := RetireSDDOrchestratorBlock(dir, prompt, ""); err != nil || res.Removed || !strings.Contains(strings.Join(res.ManualActions(), "\n"), "move or delete it") {
		t.Fatalf("unterminated block = %+v %v, %v", res, res.ManualActions(), err)
	}
	if got, _ := os.ReadFile(prompt); string(got) != open {
		t.Fatalf("unterminated block rewritten: %q", got)
	}
}

// On a case-insensitive filesystem agents.md is the active AGENTS.md, whose
// block routing guidance converts in place; retirement leaves it alone.
func TestRetireSDDOrchestratorBlockSkipsTheActivePrompt(t *testing.T) {
	dir := t.TempDir()
	active := filepath.Join(dir, "AGENTS.md")
	content := "<!-- gentle-ai:sdd-orchestrator -->\nx\n<!-- /gentle-ai:sdd-orchestrator -->\n"
	writeFixture(t, active, []byte(content))
	alias := filepath.Join(dir, "alias.md")
	if err := os.Link(active, alias); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	res, err := RetireSDDOrchestratorBlock(dir, alias, active)
	if err != nil || res.Removed {
		t.Fatalf("result = %+v, %v", res, err)
	}
	if got, _ := os.ReadFile(active); string(got) != content {
		t.Fatalf("active prompt rewritten: %q", got)
	}
}

// Symlinked prompt files are never rewritten; the retired text is reported.
func TestRetiredSDDPromptTextInSymlinkIsReported(t *testing.T) {
	dir := t.TempDir()
	block := filepath.Join(dir, "dotfiles", "agents.md")
	writeFixture(t, block, []byte("<!-- gentle-ai:sdd-orchestrator -->\nx\n<!-- /gentle-ai:sdd-orchestrator -->\n"))
	link := filepath.Join(dir, "agents.md")
	if err := os.Symlink(block, link); err != nil {
		t.Fatal(err)
	}
	res, err := RetireSDDOrchestratorBlock(dir, link, "")
	if err != nil || res.Removed || len(res.ManualActions()) != 1 {
		t.Fatalf("symlinked prompt = %+v %v, %v", res, res.ManualActions(), err)
	}
}

// Retirement removes one exactly delimited block, its line ending, and one
// blank line before it; every other byte stays, including extra blank lines.
func TestRetireSDDOrchestratorBlockKeepsSurroundingBytesExact(t *testing.T) {
	dir := t.TempDir()
	prompt := filepath.Join(dir, "agents.md")
	block := "<!-- gentle-ai:sdd-orchestrator -->\nsdd\n<!-- /gentle-ai:sdd-orchestrator -->"
	for _, tc := range []struct{ before, after, want string }{
		{"a\n\n\n\n", "\n", "a\n\n\n"},
		{"a\n", "\nb\n", "a\nb\n"},
		{"", "\n\nb\n", "\nb\n"},
		{"a\r\n\r\n", "\r\nb  \r\n", "a\r\nb  \r\n"},
		{"a\n\n", "", "a\n"},
	} {
		writeFixture(t, prompt, []byte(tc.before+block+tc.after))
		res, err := RetireSDDOrchestratorBlock(dir, prompt, "")
		if err != nil || !res.Removed {
			t.Fatalf("%q: %+v, %v", tc.before+block+tc.after, res, err)
		}
		if got, _ := os.ReadFile(prompt); string(got) != tc.want {
			t.Errorf("%q -> %q, want %q", tc.before+block+tc.after, got, tc.want)
		}
	}
}

// Ambiguous markers have no trustworthy ownership boundary: the file is kept
// byte for byte and reported.
func TestRetireSDDOrchestratorBlockPreservesAmbiguousMarkers(t *testing.T) {
	dir := t.TempDir()
	prompt := filepath.Join(dir, "agents.md")
	open, end := "<!-- gentle-ai:sdd-orchestrator -->", "<!-- /gentle-ai:sdd-orchestrator -->"
	for name, content := range map[string]string{
		"orphan open before a block": open + "\nmy notes\n\n" + open + "\nsdd\n" + end + "\n",
		"orphan close":               "my notes\n" + end + "\n",
		"close before open":          end + "\nmine\n" + open + "\n",
		"two blocks":                 open + "\na\n" + end + "\nmine\n" + open + "\nb\n" + end + "\n",
		"nested block":               open + "\n" + open + "\nx\n" + end + "\n" + end + "\n",
		"inline marker":              "see " + open + "\nx\n" + end + "\n",
		"marker not on its own line": open + " mine\nx\n" + end + "\n",
	} {
		writeFixture(t, prompt, []byte(content))
		res, err := RetireSDDOrchestratorBlock(dir, prompt, "")
		if err != nil || res.Removed {
			t.Fatalf("%s: %+v, %v", name, res, err)
		}
		if got, _ := os.ReadFile(prompt); string(got) != content {
			t.Errorf("%s: rewritten to %q", name, got)
		}
		if actions := res.ManualActions(); len(actions) != 1 || !strings.Contains(actions[0], prompt) || !strings.Contains(actions[0], "move or delete it") {
			t.Errorf("%s: ManualActions = %v", name, actions)
		}
	}
}

// A symlinked runtime directory (dotfiles) is never entered: the prompt
// behind it is not edited or snapshotted, and the directory is reported.
func TestRetiredSDDPromptTextBehindSymlinkedDirectoryIsReported(t *testing.T) {
	base := t.TempDir()
	dotfiles := filepath.Join(base, "dotfiles")
	blockContent := "mine\n\n<!-- gentle-ai:sdd-orchestrator -->\nx\n<!-- /gentle-ai:sdd-orchestrator -->\n"
	writeFixture(t, filepath.Join(dotfiles, "agents.md"), []byte(blockContent))
	root := filepath.Join(base, ".claude")
	if err := os.Symlink(dotfiles, root); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	prompt := filepath.Join(root, "agents.md")
	if RetirablePromptFile(root, prompt) {
		t.Error("a prompt behind a symlinked directory is retirable")
	}
	block, err := RetireSDDOrchestratorBlock(root, prompt, "")
	if err != nil || block.Removed || !strings.Contains(strings.Join(block.ManualActions(), "\n"), root) {
		t.Fatalf("prompt = %+v %v, %v", block, block.ManualActions(), err)
	}
	if got, _ := os.ReadFile(filepath.Join(dotfiles, "agents.md")); string(got) != blockContent {
		t.Errorf("agents.md behind the symlinked directory rewritten: %q", got)
	}

	// Nothing to retire behind the link: nothing to report.
	writeFixture(t, filepath.Join(dotfiles, "agents.md"), []byte("mine\n"))
	if res, err := RetireSDDOrchestratorBlock(root, prompt, ""); err != nil || len(res.ManualActions()) != 0 {
		t.Fatalf("clean prompt behind a link = %+v %v, %v", res, res.ManualActions(), err)
	}
	real := filepath.Join(base, "real")
	writeFixture(t, filepath.Join(real, "agents.md"), []byte(blockContent))
	if !RetirablePromptFile(real, filepath.Join(real, "agents.md")) {
		t.Error("a regular prompt in a real directory is not retirable")
	}
}

// A runtime home that is a regular file holds no prompt to retire; sync must
// not abort on the ENOTDIR its children report.
func TestRetiredSDDPromptTextUnderAFileRuntimeHomeIsAbsent(t *testing.T) {
	home := t.TempDir()
	for _, name := range []string{".claude"} {
		dir := filepath.Join(home, name)
		if err := os.WriteFile(dir, []byte("not a directory\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if res, err := RetireSDDOrchestratorBlock(dir, filepath.Join(dir, "agents.md"), ""); err != nil || res.Removed {
			t.Errorf("%s/agents.md: result %+v, error %v", name, res, err)
		}
		if got, err := os.ReadFile(dir); err != nil || string(got) != "not a directory\n" {
			t.Errorf("%s changed: %q, %v", name, got, err)
		}
	}
}
