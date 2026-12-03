package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
)

func writeDoctorStatusFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func doctorStatusOutput(t *testing.T, home string) string {
	t.Helper()
	t.Setenv("HOME", home)
	t.Chdir(t.TempDir())
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := writeDoctorStatus(ctx, &out, home); err != nil {
		t.Fatalf("writeDoctorStatus: %v", err)
	}
	return out.String()
}

func TestDoctorStatus_ReportsFacts(t *testing.T) {
	home := t.TempDir()
	claude := filepath.Join(home, ".claude")
	writeDoctorStatusFile(t, filepath.Join(claude, "settings.json"), `{"hooks":{
	  "PreToolUse":[{"hooks":[{"type":"command","command":"lsh guard pre-tool"}]}],
	  "PostToolUse":[{"hooks":[{"type":"command","command":"lsh guard post-tool"}]}],
	  "UserPromptSubmit":[{"hooks":[{"type":"command","command":"echo personal"}]}],
	  "SessionStart":[{"hooks":[{"type":"command","command":"lsh session start"}]}]
	}}`)
	for _, name := range agentguidance.ClaudeGlobalRuleNames() {
		writeDoctorStatusFile(t, filepath.Join(claude, "rules", name), "x")
	}
	skillNames := agentguidance.ClaudeGlobalSkillNames()
	for _, name := range skillNames {
		writeDoctorStatusFile(t, filepath.Join(claude, "skills", name, "SKILL.md"), "x")
	}
	writeDoctorStatusFile(t, filepath.Join(claude, "agents", "lsh-explore.md"), "x")
	writeDoctorStatusFile(t, filepath.Join(claude, "agents", "lsh-work.md"), "x")
	writeDoctorStatusFile(t, filepath.Join(home, ".lsh", "scratch", "a.json"), "{}")
	writeDoctorStatusFile(t, filepath.Join(home, ".lsh", "scratch", "b.json"), "{}")
	writeDoctorStatusFile(t, filepath.Join(home, ".lsh", "state.json"), `{"rdd_mode":"off"}`)

	got := doctorStatusOutput(t, home)
	for _, want := range []string{
		"Claude status",
		"PreToolUse: 1 managed",
		"PostToolUse: 1 managed",
		"SessionStart: 1 managed",
		"missing hook: lsh guard prompt",
		"missing hook: lsh session end",
		"orchestrator layout: present, 3/3 rule(s), " + strconv.Itoa(len(skillNames)) + "/" + strconv.Itoa(len(skillNames)) + " skill(s) installed",
		"agent lsh-explore: present",
		"agent lsh-work: present",
		"agent lsh-verify: missing",
		"receipt-driven development: off (source: global)",
		"session scratch ledgers: 2",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "missing hook: lsh guard pre-tool") {
		t.Errorf("present hook reported missing:\n%s", got)
	}
}

func TestDoctorStatus_EmptyHomeReportsMissing(t *testing.T) {
	got := doctorStatusOutput(t, t.TempDir())
	for _, want := range []string{
		"settings.json: not found",
		"orchestrator layout: missing",
		"agent lsh-explore: missing",
		"agent lsh-work: missing",
		"agent lsh-verify: missing",
		"receipt-driven development: on (source: default)",
		"session scratch ledgers: 0",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestRunDoctor_StatusSectionKeepsExistingReport(t *testing.T) {
	home := t.TempDir()
	out := runDoctorAgentConfigFixture(t, home, `{"installed_agents":[]}`)
	for _, want := range []string{"lsh doctor — system health check", "Summary:", "Status:  ", "Claude status"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestDoctorStatus_PartialLayoutReportsIncomplete(t *testing.T) {
	home := t.TempDir()
	names := agentguidance.ClaudeGlobalRuleNames()
	writeDoctorStatusFile(t, filepath.Join(home, ".claude", "rules", names[0]), "x")
	got := doctorStatusOutput(t, home)
	want := "orchestrator layout: incomplete, 1/" + strconv.Itoa(len(names)) + " rule(s), 0/"
	if !strings.Contains(got, want) {
		t.Errorf("missing %q in:\n%s", want, got)
	}
}

// A skill directory without its SKILL.md is not an installed skill.
func TestDoctorStatus_EmptySkillDirDoesNotCountAsInstalled(t *testing.T) {
	home := t.TempDir()
	skills := agentguidance.ClaudeGlobalSkillNames()
	if err := os.MkdirAll(filepath.Join(home, ".claude", "skills", skills[0]), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := doctorStatusOutput(t, home); !strings.Contains(got, "orchestrator layout: missing (no lsh rules or skills)") {
		t.Errorf("empty skill dir counted as installed:\n%s", got)
	}

	writeDoctorStatusFile(t, filepath.Join(home, ".claude", "skills", skills[1], "SKILL.md"), "x")
	want := "0/" + strconv.Itoa(len(agentguidance.ClaudeGlobalRuleNames())) + " rule(s), 1/" + strconv.Itoa(len(skills)) + " skill(s) installed"
	if got := doctorStatusOutput(t, home); !strings.Contains(got, want) {
		t.Errorf("missing %q in:\n%s", want, got)
	}
}
