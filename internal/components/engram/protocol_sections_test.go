package engram

import (
	"os"
	"strings"
	"testing"
)

func readProtocolFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatalf("ReadFile(testdata/%s) error = %v", name, err)
	}
	return string(data)
}

func TestProtocolFullByteEqualsPreConsolidationClaudeAsset(t *testing.T) {
	want := readProtocolFixture(t, "protocol-full.md")
	got := protocolFull()
	if got != want {
		t.Fatalf("protocolFull() not byte-identical to pre-consolidation claude/engram-protocol.md\nwant (%d bytes):\n%s\ngot (%d bytes):\n%s", len(want), want, len(got), got)
	}
}

func TestProtocolSlimMatchesDecision2Block(t *testing.T) {
	want := readProtocolFixture(t, "protocol-slim.md")
	got := protocolSlim()
	if got != want {
		t.Fatalf("protocolSlim() mismatch\nwant:\n%s\ngot:\n%s", want, got)
	}
	if !strings.Contains(got, "MCP server instructions and the SessionStart hook") {
		t.Fatal("protocolSlim() missing pointer to the full protocol location")
	}
}

func TestRenderedProtocolUsesOnlyRuntimeSessionIdentity(t *testing.T) {
	t.Run("full", func(t *testing.T) {
		content := protocolFull()
		for _, phrase := range []string{
			"workspace directory supplied by the runtime",
			"authoritative session ID that the top-level runtime already registered",
			"Do not invent, derive, generate or register a session ID",
			"do not call `mem_session_start` to create one",
			"The only time you call `mem_session_start` is the retry under Recovery below",
			"Reuse that exact identity across compaction",
			"omit `session_id` entirely",
		} {
			if !strings.Contains(content, phrase) {
				t.Errorf("rendered protocol missing required session-identity contract %q", phrase)
			}
		}
		if strings.Contains(content, "Call `mem_session_start`") {
			t.Error("rendered protocol must not direct the model to register a session")
		}
	})
}

func TestExtractProtocolSectionBoundsBothMarkerPairs(t *testing.T) {
	content := protocolAssetContent()
	for _, row := range []struct {
		name   string
		prefix string
	}{
		{"full", "## Engram Persistent Memory — Protocol"},
		{"slim", "## Engram Persistent Memory"},
	} {
		open := "<!-- section:" + row.name + " -->"
		close := "<!-- /section:" + row.name + " -->"
		if !strings.Contains(content, open) {
			t.Fatalf("canonical asset missing open marker %q", open)
		}
		if !strings.Contains(content, close) {
			t.Fatalf("canonical asset missing close marker %q", close)
		}
		section := extractProtocolSection(content, row.name)
		if section == content {
			t.Fatalf("extractProtocolSection(%q) fell back to full content — markers not bounded correctly", row.name)
		}
		if !strings.HasPrefix(section, row.prefix) {
			head := section
			if len(head) > 40 {
				head = head[:40]
			}
			t.Fatalf("extractProtocolSection(%q) = %q, want prefix %q", row.name, head, row.prefix)
		}
	}
}

func TestProtocolAmbiguousProjectRecoveryDistinction(t *testing.T) {
	required := []invariant{
		{"ambiguous-project-error-code", "ambiguous_project"},
		{"session-start-target", "mem_session_start"},
		{"session-start-directory-retry", "directory"},
		{"session-start-unregistered-id", "unregistered"},
		{"write-tools-target-mem-save", "mem_save"},
		{"write-tools-target-mem-save-prompt", "mem_save_prompt"},
		{"write-tools-target-mem-session-summary", "mem_session_summary"},
		{"write-tools-available-projects", "available_projects"},
		{"write-tools-project-choice-reason", "project_choice_reason=user_selected_after_ambiguous_project"},
		{"write-tools-recovery-token", "recovery_token"},
	}

	for _, surface := range []struct {
		name    string
		content string
	}{
		{"full", protocolFull()},
		{"slim", protocolSlim()},
	} {
		t.Run(surface.name, func(t *testing.T) {
			for _, inv := range required {
				if !strings.Contains(surface.content, inv.phrase) {
					t.Errorf("surface %q missing required phrase %q (%s)", surface.name, inv.phrase, inv.name)
				}
			}

			normalized := normalizeForSemanticMatch(surface.content)
			if !strings.Contains(normalized, "`mem_session_start` fails with `ambiguous_project`") ||
				!strings.Contains(normalized, "retry `mem_session_start` with that root as `directory`") {
				t.Errorf("surface %q does not connect mem_session_start ambiguous_project to directory retry", surface.name)
			}

			fullExclusion := strings.Contains(normalized, "`mem_session_start`") &&
				strings.Contains(normalized, "does not accept `project`, `project_choice_reason`, or `recovery_token`")
			slimExclusion := strings.Contains(normalized, "do not pass `project`, `project_choice_reason`, or `recovery_token` to `mem_session_start`")
			if !fullExclusion && !slimExclusion {
				t.Errorf("surface %q does not enforce exclusion of project, project_choice_reason, and recovery_token from mem_session_start", surface.name)
			}

			if !strings.Contains(normalized, "choose exactly one value from `available_projects`") ||
				!strings.Contains(normalized, "`project`, `project_choice_reason=user_selected_after_ambiguous_project`, and the returned `recovery_token`") {
				t.Errorf("surface %q does not connect write-tool recovery parameters to available_projects selection", surface.name)
			}
		})
	}
}
