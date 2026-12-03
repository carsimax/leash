package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sessionHookEnv(t *testing.T) (home, tmp string) {
	t.Helper()
	home, tmp = t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TMPDIR", tmp)
	t.Setenv("CLAUDE_ENV_FILE", "")
	return home, tmp
}

func TestSessionHookMalformedStdinIsSilent(t *testing.T) {
	sessionHookEnv(t)
	for _, sub := range []string{"start", "end"} {
		var out, errb bytes.Buffer
		if err := runSession([]string{sub}, strings.NewReader("{not json"), &out, &errb); err != nil || out.Len() != 0 || errb.Len() != 0 {
			t.Fatalf("%s: err=%v out=%q err=%q", sub, err, out.String(), errb.String())
		}
	}
	if err := runSession([]string{"bogus"}, strings.NewReader("{}"), &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("unknown subcommand accepted")
	}
}

func TestSessionStartEmitsSkillRegistryContext(t *testing.T) {
	home, _ := sessionHookEnv(t)
	project := t.TempDir()
	_ = os.MkdirAll(filepath.Join(project, ".git"), 0o755)
	skill := filepath.Join(project, ".claude", "skills", "demo")
	_ = os.MkdirAll(skill, 0o755)
	_ = os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nname: demo\ndescription: \"Trigger: demo things\"\n---\nbody\n"), 0o644)
	envFile := filepath.Join(t.TempDir(), "env.sh")
	t.Setenv("CLAUDE_ENV_FILE", envFile)

	in, _ := json.Marshal(map[string]string{"session_id": "s1", "cwd": project, "source": "startup"})
	var out bytes.Buffer
	if err := runSession([]string{"start"}, bytes.NewReader(in), &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	var got struct {
		H struct {
			Event string `json:"hookEventName"`
			Ctx   string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("output %q: %v", out.String(), err)
	}
	if got.H.Event != "SessionStart" || !strings.Contains(got.H.Ctx, "skill registry") ||
		!strings.Contains(got.H.Ctx, "| `demo` |") || !strings.Contains(got.H.Ctx, filepath.Join(skill, "SKILL.md")) {
		t.Fatalf("context = %q", got.H.Ctx)
	}
	if _, err := os.Stat(filepath.Join(project, ".atl")); !os.IsNotExist(err) {
		t.Fatalf("session start wrote .atl into the project: %v", err)
	}
	if b, _ := os.ReadFile(envFile); !strings.HasPrefix(string(b), "export TMPDIR='") {
		t.Fatalf("env file = %q", b)
	}
	if _, err := os.Stat(filepath.Join(home, ".lsh", "scratch", "s1.json")); err != nil {
		t.Fatal(err)
	}

	endIn, _ := json.Marshal(map[string]string{"session_id": "s1"})
	if err := runSession([]string{"end"}, bytes.NewReader(endIn), &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".lsh", "scratch", "s1.json")); !os.IsNotExist(err) {
		t.Fatal("ledger kept after end")
	}
}

func TestSessionStartSilentWithoutProject(t *testing.T) {
	home, _ := sessionHookEnv(t)
	in, _ := json.Marshal(map[string]string{"session_id": "s2", "cwd": home})
	var out bytes.Buffer
	if err := runSession([]string{"start"}, bytes.NewReader(in), &out, &bytes.Buffer{}); err != nil || out.Len() != 0 {
		t.Fatalf("err=%v out=%q", err, out.String())
	}
}

func TestSessionStartLeavesExistingAtlUntouchedAndUncached(t *testing.T) {
	sessionHookEnv(t)
	project := t.TempDir()
	_ = os.MkdirAll(filepath.Join(project, ".git"), 0o755)
	skill := filepath.Join(project, ".atl", "skills", "x")
	if err := os.MkdirAll(skill, 0o755); err != nil {
		t.Fatal(err)
	}
	skillBody := []byte("---\nname: x\ndescription: \"Trigger: x things\"\n---\nbody\n")
	skillPath := filepath.Join(skill, "SKILL.md")
	registryPath := filepath.Join(project, ".atl", "skill-registry.md")
	if err := os.WriteFile(skillPath, skillBody, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(registryPath, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}

	in, _ := json.Marshal(map[string]string{"session_id": "s3", "cwd": project, "source": "startup"})
	var out bytes.Buffer
	if err := runSession([]string{"start"}, bytes.NewReader(in), &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	var got struct {
		H struct {
			Ctx string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("output %q: %v", out.String(), err)
	}
	if !strings.Contains(got.H.Ctx, "| `x` |") {
		t.Fatalf("context lacks x row: %q", got.H.Ctx)
	}
	if b, err := os.ReadFile(registryPath); err != nil || string(b) != "old" {
		t.Fatalf("registry changed: %q %v", b, err)
	}
	if b, err := os.ReadFile(skillPath); err != nil || !bytes.Equal(b, skillBody) {
		t.Fatalf("skill changed: %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(project, ".atl", ".skill-registry.cache.json")); !os.IsNotExist(err) {
		t.Fatalf("cache file created: %v", err)
	}
}

func TestSessionStartSilentAndWritesNoAtlOutsideProjects(t *testing.T) {
	home, _ := sessionHookEnv(t)
	plain := t.TempDir()
	for name, cwd := range map[string]string{"home": home, "non-project temp dir": plain} {
		t.Run(name, func(t *testing.T) {
			in, _ := json.Marshal(map[string]string{"session_id": "s4", "cwd": cwd})
			var out, errb bytes.Buffer
			if err := runSession([]string{"start"}, bytes.NewReader(in), &out, &errb); err != nil || out.Len() != 0 || errb.Len() != 0 {
				t.Fatalf("err=%v out=%q err=%q", err, out.String(), errb.String())
			}
		})
	}
	for _, dir := range []string{home, plain} {
		if _, err := os.Stat(filepath.Join(dir, ".atl")); !os.IsNotExist(err) {
			t.Fatalf(".atl created in %s: %v", dir, err)
		}
	}
}
