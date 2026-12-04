package app

import (
	"bytes"
	"strings"
	"testing"
)

func TestHelpContainsAllCommands(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.0.0-test")
	output := buf.String()

	commands := []string{"install", "uninstall", "sync", "guard pre-tool", "review start", "review capture-result", "review capture-correction-plan", "review capture-refuter", "review capture-validation", "review validate", "review status", "review repair", "update", "upgrade", "restore", "version"}
	for _, cmd := range commands {
		if !strings.Contains(output, cmd) {
			t.Errorf("help output missing command %q", cmd)
		}
	}
}

func TestHelpDoesNotAdvertiseNativeSDDCommands(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.0.0-test")
	for _, command := range []string{"sdd-status", "sdd-continue", "sdd-attempt"} {
		t.Run(command, func(t *testing.T) {
			if strings.Contains(buf.String(), command) {
				t.Errorf("help still advertises %q", command)
			}
		})
	}
}

// TestHelpAdvertisesNoRetiredWorkCommands keeps help and dispatch aligned: the
// retired remote control-plane commands no longer dispatch, so help must not
// advertise any of them.
func TestHelpAdvertisesNoRetiredWorkCommands(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.0.0-test")
	output := buf.String()

	for _, cmd := range []string{
		"work-capabilities", "work-start", "work-route", "work-advance",
		"work-verification-decide", "work-reconcile", "work-status", "work-transition",
		"WORK CONTRACT COMPATIBILITY",
	} {
		if strings.Contains(output, cmd) {
			t.Errorf("help output still advertises retired command surface %q", cmd)
		}
	}
}

func TestHelpContainsVersion(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.2.3")
	if !strings.Contains(buf.String(), "v1.2.3") {
		t.Error("help output should contain the version string")
	}
}

func TestHelpDescribesCurrentReviewAuthorityAndCompatibilitySyntax(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.0.0-test")
	output := buf.String()
	for _, want := range []string{
		"the final capture closes and burns its review",
		"ordinary repository policy decides delivery",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("help output missing %q", want)
		}
	}
}

func TestHelpRejectsStaleMutableAndMandatoryReviewWording(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.0.0-test")
	output := buf.String()
	for _, stale := range []string{
		"build a target and append to the review store",
		"Append a lifecycle step",
		"Export the validated full chain as a portable content-addressed bundle",
		"--bundle <path> --policy <path> --ledger <path> --evidence <path>",
		"Canonical empty ledger bytes",
		"review finalize",
		"retry-final-verification",
		"capture-evidence",
	} {
		if strings.Contains(output, stale) {
			t.Fatalf("help output retains stale review contract %q:\n%s", stale, output)
		}
	}
}

func TestHelpDocumentsUserControlledReviewModeKillSwitch(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.0.0-test")
	output := buf.String()
	for _, want := range []string{
		"review mode <enable|disable|status>",
		"--scope <global|clone>",
		"off wins",
		"status never mutates",
		"asks per candidate",
		"Review and allow this session",
		"'not now' applies to that candidate only",
		"lsh review mode disable",
		"[--locale <en|es>]",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("help output missing review mode documentation %q:\n%s", want, output)
		}
	}
	// The permanent disable stopped being a numbered answer, so the help must
	// not keep advertising it as one; issue #3445: the per-clone latch is
	// retired, consent is asked per candidate and never recorded for later ones.
	for _, stale := range []string{"never ask again", "Never ask again", "asks once per clone", "records that answer"} {
		if strings.Contains(output, stale) {
			t.Fatalf("help output still offers a permanent disable as an answer %q:\n%s", stale, output)
		}
	}
}

func TestHelpCommandsHeadingIsAligned(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.2.3")
	if !strings.Contains(buf.String(), "\nCOMMANDS\n  install") {
		t.Fatalf("help output has inconsistent command indentation:\n%s", buf.String())
	}
}

func TestHelpDoesNotAdvertiseRetiredVerifyValidator(t *testing.T) {
	var output bytes.Buffer
	printHelp(&output, "test")
	if strings.Contains(output.String(), "sdd-verify-validate") {
		t.Fatal("help advertises retired report admission")
	}
}

// Break: dropping the floor entry or the session-start ODD features mention from help.
func TestHelpAdvertisesFloorGuardAndSessionFeatures(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.0.0-test")
	for _, want := range []string{
		"guard floor [--cwd <repo>] [--base-ref <ref>] [--json]",
		"exit 0 clean, 1 findings, 2 could not run",
		"adds the project skill registry and the open ODD features as context",
	} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("help missing %q", want)
		}
	}
}

// Break: dropping the injection scan mention from the guard post-tool help.
func TestHelpMentionsInjectionScan(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.0.0-test")
	if !strings.Contains(buf.String(), "advisory\n               injection scan of Read, WebFetch and WebSearch content") {
		t.Error("help missing the advisory injection scan description")
	}
}

// Break: dropping the shrink guard (or the ask decision) from the guard pre-tool help.
func TestHelpPreToolMentionsShrinkGuard(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.0.0-test")
	out := buf.String()
	start := strings.Index(out, "guard pre-tool")
	end := strings.Index(out, "guard post-tool")
	if start < 0 || end < start {
		t.Fatal("help lacks guard pre-tool / guard post-tool entries")
	}
	section := out[start:end]
	for _, want := range []string{"feature document", "deny or ask decision"} {
		if !strings.Contains(section, want) {
			t.Errorf("guard pre-tool help missing %q in %q", want, section)
		}
	}
}

// Break: dropping the tier and compaction-reset text from the help entries (rendered with literal percent signs).
func TestHelpDescribesContextTiers(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.0.0-test")
	for _, want := range []string{"context-tier warnings", "(35% and 25% remaining", "resets the context-tier warnings"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("help missing %q", want)
		}
	}
}

// Break: dropping the consent command line from help, or keeping the old claim
// that an accepted review grants nothing for later candidates, fails here.
func TestHelpDocumentsReviewConsentCommandAndSessionAnswer(t *testing.T) {
	var buf bytes.Buffer
	printHelp(&buf, "v1.0.0-test")
	output := buf.String()
	for _, want := range []string{
		"review consent <status|revoke>",
		"remembered 'Review and allow this session' answer",
		"for the current Claude Code session and repository",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("help output missing %q:\n%s", want, output)
		}
	}
	if strings.Contains(output, "nothing is granted for later candidates") {
		t.Fatalf("help still claims nothing is granted for later candidates:\n%s", output)
	}
}
