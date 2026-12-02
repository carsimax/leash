package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	orch := filepath.Join(claude, "lsh", "orchestrator")
	writeDoctorStatusFile(t, filepath.Join(orch, ".lsh-orchestrator-module-ownership.json"), `{"version":1,"files":{}}`)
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
		"orchestrator modules: layout present",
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
		"orchestrator modules: layout missing",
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
