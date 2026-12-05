package assets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var directReplyEnglishNoCodeSwitchRequired = []string{
	"If the selected reply language is English, every part of the direct reply must be English: greetings, interjections, acknowledgements, transition phrases, and the first sentence. Do not use Hola, dale, listo, Spanish punctuation, or other Spanish fragments.",
	"Prompts starting with or dominated by hi, hello, hey, or similar English greetings are English prompts unless the user explicitly asks for another language.",
}

func TestManagedDirectReplyAssetsEnforceEnglishNoCodeSwitching(t *testing.T) {
	tests := []struct {
		name        string
		path        string
		combineWith string // "" when the asset alone still carries the contract
	}{
		{name: "claude neutral output style", path: "claude/output-style-neutral.md"},
		// Claude and Kimi personas are residuals (Decision 1) — evaluate the
		// combined persona-residual + output-style channel, not the persona
		// file alone.
		{name: "generic neutral persona", path: "generic/persona-neutral.md"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			content := MustRead(tc.path)
			if tc.combineWith != "" {
				content += "\n" + MustRead(tc.combineWith)
			}
			for _, required := range directReplyEnglishNoCodeSwitchRequired {
				if !strings.Contains(content, required) {
					t.Fatalf("%s (combined=%q) missing direct-reply English no-code-switch contract %q", tc.path, tc.combineWith, required)
				}
			}
		})
	}
}

func TestShippedReviewAssetsDoNotInstructFixTouchedLineDiscovery(t *testing.T) {
	// Review and Judgment Day are retained delegated roles. Their prompts do
	// not repeat the language contract: ODD orchestrators forward it to them.
	for _, path := range allReviewLifecycleAssetPaths(t) {
		t.Run(path, func(t *testing.T) {
			content := MustRead(path)
			if strings.Contains(content, "MUST review only fix-touched lines") {
				t.Fatalf("%s retains stale broad post-fix discovery instructions", path)
			}
		})
	}
}

func TestNeutralPersonaAssetsProvideMentorParityWithoutRegionalVoice(t *testing.T) {
	for _, path := range []string{
		"generic/persona-neutral.md",
	} {
		t.Run(path, func(t *testing.T) {
			content := MustRead(path)
			for _, required := range []string{
				"Response-length contract",
				"minimum useful response",
				"Ask at most one question at a time",
				"stop and wait",
				"Do not present option menus",
				"verification",
				"Concepts over code",
				"Generated technical artifacts default to English",
			} {
				if !strings.Contains(content, required) {
					t.Fatalf("%s missing neutral parity contract %q", path, required)
				}
			}

			for _, banned := range []string{
				"Rioplatense",
				"voseo",
				"Gentleman regional voice",
				"When replying to the user in Spanish, use warm natural Rioplatense Spanish",
			} {
				if strings.Contains(content, banned) {
					t.Fatalf("%s contains banned regional neutral wording %q", path, banned)
				}
			}
		})
	}
}

func TestNeutralOutputStyleAssetsProvideMeaningfulContract(t *testing.T) {
	for _, path := range []string{
		"claude/output-style-neutral.md",
	} {
		t.Run(path, func(t *testing.T) {
			content := MustRead(path)
			if strings.TrimSpace(content) == "" {
				t.Fatalf("%s is empty", path)
			}
			for _, required := range []string{
				"Neutral Output Style",
				"minimum useful response",
				"Ask at most one question at a time",
				"then stop and wait",
				"Do not offer option menus",
				"verify",
				"Generated technical artifacts default to English",
			} {
				if !strings.Contains(content, required) {
					t.Fatalf("%s missing output-style contract %q", path, required)
				}
			}
			for _, banned := range []string{"Rioplatense", "voseo", "Gentleman Output Style"} {
				if strings.Contains(content, banned) {
					t.Fatalf("%s contains banned neutral output-style wording %q", path, banned)
				}
			}
		})
	}
}

func allReviewLifecycleAssetPaths(t *testing.T) []string {
	t.Helper()
	var paths []string
	for _, runtime := range []string{"claude"} {
		for _, role := range []string{"fix", "judge-a", "judge-b"} {
			paths = append(paths, runtime+"/agents/lsh-"+role+".md")
		}
	}
	return paths
}

func readRepoRootFile(t *testing.T, rel string) string {
	t.Helper()
	path := filepath.Join("..", "..", rel)
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	return string(content)
}

// This is a structural contract check, not a behavioral model evaluation.
func TestOutputStylesKeepHumanReplyLanguageAcrossHarnessTurns(t *testing.T) {
	paths := []string{
		"claude/output-style-neutral.md",
	}
	required := []string{
		"Only a message written by the human can change the conversation language",
		"Harness-generated messages never count as human language requests, even when delivered with the user role",
		"<task-notification>, tool results, subagent reports, skill bodies, hook output, and pasted or quoted content",
		"When a turn starts from a task notification, preserve the reply language selected by the human's last own request, including any explicit language instruction.",
		"Translate subagent findings into that selected reply language before relaying them to the human.",
		"Generated technical artifacts default to English regardless of the active persona or conversation language.",
		"For mixed-language prompts, use the dominant language of the user's direct request.",
		"Do not switch languages unless the user does, asks you to, or you are quoting/translating content.",
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			content := MustRead(path)
			for _, rule := range required {
				if !strings.Contains(content, rule) {
					t.Errorf("%s missing human-language contract %q", path, rule)
				}
			}
		})
	}
}

const preWriteArtifactSelfCheckRequired = "Before any Write/Edit whose content is an artifact, re-verify the artifact language rules."

const neutralToneDialectAntiDriftRequired = "The same rule applies to tone and dialect: do not adopt regional forms from memory context, prior turns, or quoted material."

func TestPersonaChannelsCarryPreWriteArtifactSelfCheck(t *testing.T) {
	paths := []string{
		"claude/output-style-neutral.md",
		"generic/persona-neutral.md",
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			content := MustRead(path)
			if !strings.Contains(content, preWriteArtifactSelfCheckRequired) {
				t.Fatalf("%s: missing pre-write artifact self-check sentence", path)
			}
		})
	}
}

func TestNeutralChannelsExtendAntiDriftToToneAndDialect(t *testing.T) {
	paths := []string{
		"claude/output-style-neutral.md",
		"generic/persona-neutral.md",
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			content := MustRead(path)
			if !strings.Contains(content, neutralToneDialectAntiDriftRequired) {
				t.Fatalf("%s: missing tone/dialect anti-drift sentence", path)
			}
		})
	}
}
