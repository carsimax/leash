package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/oddsignal"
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
	// demo sits where Claude Code lists skills natively; other does not.
	skill := filepath.Join(project, ".claude", "skills", "demo")
	_ = os.MkdirAll(skill, 0o755)
	_ = os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nname: demo\ndescription: \"Trigger: demo things\"\n---\nbody\n"), 0o644)
	otherDir := filepath.Join(project, "skills", "other")
	_ = os.MkdirAll(otherDir, 0o755)
	_ = os.WriteFile(filepath.Join(otherDir, "SKILL.md"), []byte("---\nname: other\ndescription: \"Trigger: other things\"\n---\nbody\n"), 0o644)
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
	// Break: listing natively listed skills again (name, trigger, path) or dropping
	// the path pattern or the rows of skills Claude Code does not list.
	if got.H.Event != "SessionStart" || !strings.Contains(got.H.Ctx, "## Skills to load before work") ||
		!strings.Contains(got.H.Ctx, filepath.Join(project, ".claude", "skills")+"/<name>/SKILL.md") ||
		!strings.Contains(got.H.Ctx, filepath.Join(home, ".claude", "skills")+"/<name>/SKILL.md") ||
		!strings.Contains(got.H.Ctx, "| `other` | Trigger: other things |") ||
		!strings.Contains(got.H.Ctx, filepath.Join(otherDir, "SKILL.md")) {
		t.Fatalf("context = %q", got.H.Ctx)
	}
	for _, native := range []string{"| `demo` |", "Trigger: demo things"} {
		if strings.Contains(got.H.Ctx, native) {
			t.Fatalf("context repeats natively listed skill %q: %q", native, got.H.Ctx)
		}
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

func tierState(t *testing.T, home, id string) oddsignal.State {
	t.Helper()
	return oddsignal.Store{Dir: filepath.Join(home, ".lsh", "odd-signal")}.Load(id)
}

// Break: not resetting on source compact, or resetting on other sources, or breaking start output.
func TestSessionStartCompactResetsTierState(t *testing.T) {
	home, _ := sessionHookEnv(t)
	store := oddsignal.Store{Dir: filepath.Join(home, ".lsh", "odd-signal")}
	seed := func() {
		if err := store.Save("c1", oddsignal.State{TierLevel: 2, TierCalls: 3, Lookups: 2}); err != nil {
			t.Fatal(err)
		}
	}
	run := func(source string) string {
		in, _ := json.Marshal(map[string]string{"session_id": "c1", "cwd": home, "source": source})
		var out bytes.Buffer
		if err := runSession([]string{"start"}, bytes.NewReader(in), &out, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	seed()
	before := time.Now().Unix()
	if out := run("compact"); out != "" {
		t.Fatalf("start output changed: %q", out)
	}
	st := tierState(t, home, "c1")
	if st.TierLevel != 0 || st.TierCalls != 0 || st.CompactedAt < before || st.Lookups != 2 {
		t.Fatalf("after compact: %+v", st)
	}
	for _, src := range []string{"startup", "resume", ""} {
		seed()
		run(src)
		if st := tierState(t, home, "c1"); st.TierLevel != 2 || st.TierCalls != 3 || st.CompactedAt != 0 {
			t.Fatalf("source %q changed state: %+v", src, st)
		}
	}
}

// Break: a compact reset failure (invalid id) breaking the hook.
func TestSessionStartCompactInvalidSessionIsSilent(t *testing.T) {
	sessionHookEnv(t)
	in, _ := json.Marshal(map[string]string{"session_id": "../x", "source": "compact"})
	var out, errb bytes.Buffer
	if err := runSession([]string{"start"}, bytes.NewReader(in), &out, &errb); err != nil || errb.Len() != 0 {
		t.Fatalf("err=%v stderr=%q", err, errb.String())
	}
}

// Break: a compaction grace off by one (>= vs >), not clearing the level, or the
// compact source changing session-start stdout.
func TestCompactThenGraceThenImmediateWarning(t *testing.T) {
	home, _ := sessionHookEnv(t)
	store := oddsignal.Store{Dir: filepath.Join(home, ".lsh", "odd-signal")}
	if err := store.Save("g1", oddsignal.State{TierLevel: 2}); err != nil {
		t.Fatal(err)
	}
	start := func(source string) string {
		in, _ := json.Marshal(map[string]string{"session_id": "g1", "cwd": home, "source": source})
		var out bytes.Buffer
		if err := runSession([]string{"start"}, bytes.NewReader(in), &out, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	startup := start("startup")
	if err := store.Save("g1", oddsignal.State{TierLevel: 2}); err != nil {
		t.Fatal(err)
	}
	if compact := start("compact"); compact != startup {
		t.Fatalf("compact stdout %q differs from startup %q", compact, startup)
	}
	c := tierState(t, home, "g1").CompactedAt
	if c == 0 {
		t.Fatal("compaction time not recorded")
	}
	ev := `{"session_id":"g1","tool_name":"Bash","tool_input":{"command":"echo hi"},"tool_response":{"stdout":"hi","interrupted":false}}`
	// Readings are stamped relative to C (about now), so they stay fresh for the bridge.
	for _, off := range []int64{60, 0} {
		writeBridge(t, "g1", 35, time.Unix(c+off, 0))
		if out, _ := postTool(t, ev); out != "" {
			t.Fatalf("reading at C+%d produced %q", off, out)
		}
	}
	writeBridge(t, "g1", 35, time.Unix(c+61, 0))
	if out, _ := postTool(t, ev); !strings.Contains(out, "Context WARNING: 35%") {
		t.Fatalf("reading at C+61 produced %q", out)
	}
}

// Break: emitting a table (or nothing) when every skill is one Claude Code lists
// itself: the path pattern is still needed, the rows are not.
func TestSessionStartOnlyNativeSkillsEmitsPathPatternWithoutTable(t *testing.T) {
	home, _ := sessionHookEnv(t)
	project := t.TempDir()
	_ = os.MkdirAll(filepath.Join(project, ".git"), 0o755)
	skill := filepath.Join(home, ".claude", "skills", "mine")
	_ = os.MkdirAll(skill, 0o755)
	_ = os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nname: mine\ndescription: \"Trigger: mine\"\n---\nbody\n"), 0o644)
	in, _ := json.Marshal(map[string]string{"session_id": "s5", "cwd": project, "source": "startup"})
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
	if !strings.Contains(got.H.Ctx, filepath.Join(home, ".claude", "skills")+"/<name>/SKILL.md") {
		t.Fatalf("context lacks the path pattern: %q", got.H.Ctx)
	}
	if strings.Contains(got.H.Ctx, "| Skill |") || strings.Contains(got.H.Ctx, "mine") {
		t.Fatalf("context lists a natively listed skill: %q", got.H.Ctx)
	}
}
