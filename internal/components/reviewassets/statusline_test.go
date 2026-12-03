package reviewassets_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/reviewassets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func claudeAdapter(t *testing.T) agents.Adapter {
	t.Helper()
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	return adapter
}

func TestInstallStatusLineWritesScriptAndReplacesSetting(t *testing.T) {
	home := t.TempDir()
	adapter := claudeAdapter(t)
	settings := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	before := "{\n  // keep this note\n  \"model\": \"opus\",\n  \"statusLine\": {\"type\": \"command\", \"command\": \"other\"}\n}\n"
	if err := os.WriteFile(settings, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := reviewassets.InstallStatusLine(home, adapter)
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(home, ".claude", "lsh-statusline.sh")
	want, _ := assets.Read("claude/statusline/lsh-statusline.sh")
	got, err := os.ReadFile(script)
	if err != nil || string(got) != want {
		t.Fatalf("script not installed with embedded content: err=%v", err)
	}
	if !res.Changed || !containsFile(res.Files, script) || !containsFile(res.Files, settings) {
		t.Fatalf("unexpected result %+v", res)
	}
	after, _ := os.ReadFile(settings)
	s := string(after)
	for _, frag := range []string{"// keep this note", `"model": "opus"`, "bash ~/.claude/lsh-statusline.sh"} {
		if !strings.Contains(s, frag) {
			t.Fatalf("settings lacks %q:\n%s", frag, s)
		}
	}
	if strings.Contains(s, `"other"`) || strings.Contains(s, "theme") {
		t.Fatalf("old statusLine kept or theme written:\n%s", s)
	}
	info, _ := os.Stat(settings)
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("settings mode changed to %v", info.Mode().Perm())
	}
	again, err := reviewassets.InstallStatusLine(home, adapter)
	if err != nil || again.Changed || len(again.Files) != 0 {
		t.Fatalf("second install reported changes: %+v err=%v", again, err)
	}
	final, _ := os.ReadFile(settings)
	if string(final) != s {
		t.Fatalf("second install rewrote settings")
	}
}

func TestInstallStatusLineCreatesMissingSettings(t *testing.T) {
	home := t.TempDir()
	if _, err := reviewassets.InstallStatusLine(home, claudeAdapter(t)); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	if err != nil || !strings.Contains(string(data), "bash ~/.claude/lsh-statusline.sh") {
		t.Fatalf("settings not created: %q err=%v", data, err)
	}
}

func TestRemoveStatusLineSettingOnlyWhenOwned(t *testing.T) {
	owned := "{\n  // note\n  \"a\": 1,\n  \"statusLine\": {\"type\": \"command\", \"command\": \"bash ~/.claude/lsh-statusline.sh\"}\n}\n"
	out, changed, err := reviewassets.RemoveStatusLineSetting([]byte(owned))
	if err != nil || !changed || strings.Contains(string(out), "statusLine") || !strings.Contains(string(out), "// note") || !strings.Contains(string(out), `"a": 1`) {
		t.Fatalf("owned statusLine not removed cleanly: changed=%v err=%v\n%s", changed, err, out)
	}
	foreign := "{\"statusLine\": {\"type\": \"command\", \"command\": \"mine\"}}\n"
	out, changed, err = reviewassets.RemoveStatusLineSetting([]byte(foreign))
	if err != nil || changed || string(out) != foreign {
		t.Fatalf("foreign statusLine touched: changed=%v err=%v", changed, err)
	}
}

func TestStatusLineScriptRendersOneTrueColorLine(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq not installed")
	}
	script := filepath.Join(t.TempDir(), "lsh-statusline.sh")
	content, _ := assets.Read("claude/statusline/lsh-statusline.sh")
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("bash", "-n", script).CombinedOutput(); err != nil {
		t.Fatalf("bash -n: %v %s", err, out)
	}
	repo := t.TempDir()
	home := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "x"}} {
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	input := `{"model":{"display_name":"Opus"},"effort":{"level":"high"},"context_window":{"used_percentage":42.5},` +
		`"rate_limits":{"five_hour":{"used_percentage":55,"resets_at":1800000000},"seven_day":{"used_percentage":85,"resets_at":1800500000}},` +
		`"workspace":{"current_dir":"` + repo + `"}}`
	cmd := exec.Command("bash", script)
	cmd.Stdin = strings.NewReader(input)
	cmd.Env = append(os.Environ(), "HOME="+home, "COLUMNS=120", "CLAUDE_AUTOCOMPACT_PCT_OVERRIDE=")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("script failed: %v", err)
	}
	line := string(out)
	if strings.Count(line, "\n") != 1 || !strings.HasSuffix(line, "\n") {
		t.Fatalf("expected one line, got %q", line)
	}
	if !strings.Contains(line, "38;2;193;95;60") || strings.Contains(line, "38;5;") {
		t.Fatalf("expected 24-bit palette only: %q", line)
	}
	for _, frag := range []string{"Opus", "high", "ctx", "5h", "7d", "main"} {
		if !strings.Contains(line, frag) {
			t.Fatalf("line lacks %q: %q", frag, line)
		}
	}
}

// Breaks if the script stops piping its stdin JSON to `lsh statusline --segment`,
// waits for that call, or lets it change what the script prints.
func TestStatusLineScriptFeedsBridgeInBackgroundWithoutChangingOutput(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq not installed")
	}
	tmp := t.TempDir()
	script := filepath.Join(tmp, "lsh-statusline.sh")
	content, _ := assets.Read("claude/statusline/lsh-statusline.sh")
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(tmp, "bin")
	captured := filepath.Join(tmp, "captured")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	fake := "#!/bin/sh\ncat > '" + captured + ".tmp'\nmv '" + captured + ".tmp' '" + captured + "'\necho \"$@\" > '" + captured + ".args'\nsleep 3\n"
	if err := os.WriteFile(filepath.Join(bin, "lsh"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	input := `{"session_id":"s1","model":{"display_name":"Opus"},"context_window":{"used_percentage":42.5,"context_window_size":200000},"workspace":{"current_dir":"` + tmp + `"}}`
	run := func(path string) (string, time.Duration) {
		cmd := exec.Command("bash", script)
		cmd.Stdin = strings.NewReader(input)
		cmd.Env = append(os.Environ(), "HOME="+t.TempDir(), "COLUMNS=120", "CLAUDE_AUTOCOMPACT_PCT_OVERRIDE=", "PATH="+path)
		start := time.Now()
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("script failed: %v", err)
		}
		return string(out), time.Since(start)
	}
	system := os.Getenv("PATH")
	without, _ := run(system)
	with, elapsed := run(bin + string(os.PathListSeparator) + system)
	if with != without {
		t.Fatalf("output changed:\n%q\n%q", with, without)
	}
	if elapsed > 2500*time.Millisecond {
		t.Fatalf("script waited for the background call: %v", elapsed)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		got, err := os.ReadFile(captured)
		if err == nil {
			if string(got) != input {
				t.Fatalf("lsh got stdin %q", got)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("lsh was not called with the statusline JSON")
		}
		time.Sleep(20 * time.Millisecond)
	}
	for time.Now().Before(deadline) {
		if args, _ := os.ReadFile(captured + ".args"); strings.TrimSpace(string(args)) == "statusline --segment" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("lsh was not called as `statusline --segment`")
}

// Breaks if the script waits for `lsh`, lets its stdout/stderr reach the
// statusline, or renders differently when lsh is on PATH.
func TestStatusLineScriptDoesNotWaitForLsh(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq not installed")
	}
	tmp := t.TempDir()
	script := filepath.Join(tmp, "lsh-statusline.sh")
	content, _ := assets.Read("claude/statusline/lsh-statusline.sh")
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(tmp, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	fake := "#!/bin/bash\nsleep 3\necho LEAK\necho LEAKERR >&2\n"
	if err := os.WriteFile(filepath.Join(bin, "lsh"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	input := `{"session_id":"s1","model":{"display_name":"Opus"},"workspace":{"current_dir":"/tmp"},"context_window":{"used_percentage":67,"remaining_percentage":33,"context_window_size":200000}}`
	home := t.TempDir()
	run := func(path string) (string, time.Duration) {
		cmd := exec.Command("bash", script)
		cmd.Stdin = strings.NewReader(input)
		cmd.Env = append(os.Environ(), "HOME="+home, "COLUMNS=120", "CLAUDE_AUTOCOMPACT_PCT_OVERRIDE=", "PATH="+path)
		start := time.Now()
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("script failed: %v %s", err, out)
		}
		return string(out), time.Since(start)
	}
	system := os.Getenv("PATH")
	without, _ := run(system)
	with, elapsed := run(bin + string(os.PathListSeparator) + system)
	if elapsed >= 2*time.Second {
		t.Fatalf("script waited for lsh: %v", elapsed)
	}
	if strings.Contains(with, "LEAK") {
		t.Fatalf("lsh output leaked: %q", with)
	}
	if with != without {
		t.Fatalf("output changed:\n%q\n%q", with, without)
	}
}
