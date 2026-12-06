package screens

// Characterization tests for unit S2 of this package (upgrade, upgrade+sync,
// sync, update prompt, uninstall, install review, review mode and review
// store reset screens). Every expected string below is the complete screen
// text with terminal styling removed. See docs/specs/go/tui-screens-s2.md.

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	componentuninstall "github.com/gentleman-programming/gentle-ai/v5/internal/components/uninstall"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update/upgrade"
	"github.com/muesli/termenv"
)

var s2EscapeSequence = regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]")

// s2Text removes terminal styling so a screen compares as plain text.
func s2Text(view string) string {
	return s2EscapeSequence.ReplaceAllString(view, "")
}

// s2Screen joins the rows of an expected screen.
func s2Screen(rows ...string) string {
	return strings.Join(rows, "\n")
}

func s2Expect(t *testing.T, got, want string) {
	t.Helper()
	if plain := s2Text(got); plain != want {
		t.Fatalf("screen mismatch\n got: %q\nwant: %q\n--- got ---\n%s\n--- want ---\n%s", plain, want, plain, want)
	}
}

// s2Boxed draws the double-line box with one blank row above and below and
// two blank columns left and right of the content.
func s2Boxed(rows ...string) string {
	widest := 0
	for _, row := range rows {
		if n := utf8.RuneCountInString(row); n > widest {
			widest = n
		}
	}
	bar := strings.Repeat("═", widest+4)
	blank := "║" + strings.Repeat(" ", widest+4) + "║"
	out := []string{"╔" + bar + "╗", blank}
	for _, row := range rows {
		out = append(out, "║  "+row+strings.Repeat(" ", widest-utf8.RuneCountInString(row))+"  ║")
	}
	out = append(out, blank, "╚"+bar+"╝")
	return strings.Join(out, "\n")
}

func s2Tool(name, installed, latest string, status update.UpdateStatus) update.UpdateResult {
	return update.UpdateResult{
		Tool:             update.ToolInfo{Name: name},
		InstalledVersion: installed,
		LatestVersion:    latest,
		Status:           status,
	}
}

const (
	s2ReturnKeys = "enter: return • esc: back • q: quit"
	s2ListKeys   = "j/k: navigate • enter: select • esc: back"
)

func TestS2ContractSpinnerChar(t *testing.T) {
	want := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	for frame, glyph := range want {
		if got := SpinnerChar(frame); got != glyph {
			t.Errorf("SpinnerChar(%d) = %q, want %q", frame, got, glyph)
		}
	}
	if got := SpinnerChar(10); got != "⠋" {
		t.Errorf("SpinnerChar(10) = %q, want the first frame", got)
	}
	if got := SpinnerChar(23); got != "⠸" {
		t.Errorf("SpinnerChar(23) = %q, want the fourth frame", got)
	}
}

func TestS2ContractUpgradeWaitingStates(t *testing.T) {
	report := &upgrade.UpgradeReport{}

	s2Expect(t, RenderUpgrade(nil, nil, nil, true, true, 0, 0),
		s2Screen("Upgrade Tools", "", "⠋  Upgrading tools...", "", "Please wait..."))
	// Running wins over an unfinished check while there is no report.
	s2Expect(t, RenderUpgrade(nil, nil, errors.New("ignored"), true, false, 0, 2),
		s2Screen("Upgrade Tools", "", "⠹  Upgrading tools...", "", "Please wait..."))
	s2Expect(t, RenderUpgrade(nil, nil, nil, false, false, 0, 1),
		s2Screen("Upgrade Tools", "", "⠙  Checking for updates...", "", "Fetching latest version info..."))
	// An unfinished check hides a report and an error.
	s2Expect(t, RenderUpgrade(nil, report, errors.New("ignored"), true, false, 0, 11),
		s2Screen("Upgrade Tools", "", "⠙  Checking for updates...", "", "Fetching latest version info..."))
}

func TestS2ContractUpgradeErrorState(t *testing.T) {
	s2Expect(t, RenderUpgrade(nil, nil, errors.New("network down"), false, true, 0, 0),
		s2Screen("Upgrade Tools", "", "✗ Upgrade failed: network down", "", s2ReturnKeys))
}

func TestS2ContractUpgradeReadyState(t *testing.T) {
	results := []update.UpdateResult{
		s2Tool("engram", "1.0.0", "1.2.0", update.UpdateAvailable),
		s2Tool("lsh", "5.0.0", "5.0.0", update.UpToDate),
		s2Tool("bare", "", "", update.UpToDate),
		s2Tool("codegraph", "", "", update.NotInstalled),
		s2Tool("local", "dev", "", update.DevBuild),
		s2Tool("odd", "", "", update.CheckFailed),
		s2Tool("mystery", "", "", update.VersionUnknown),
	}
	s2Expect(t, RenderUpgrade(results, nil, nil, false, true, 3, 0), s2Screen(
		"Upgrade Tools",
		"",
		"  ↑  engram  1.0.0 → 1.2.0",
		"  lsh  ✓ up to date  5.0.0",
		"  bare  ✓ up to date",
		"  codegraph  (not installed)",
		"  local  (dev build — skip)",
		"  odd  (unknown)",
		"  mystery  (unknown)",
		"",
		"Press enter to upgrade all",
		"",
		"enter: upgrade • esc: back • q: quit",
	))

	s2Expect(t, RenderUpgrade(results[1:2], nil, nil, false, true, 0, 0), s2Screen(
		"Upgrade Tools",
		"",
		"  lsh  ✓ up to date  5.0.0",
		"",
		"✓ All tools are up to date",
		"",
		"esc: back • q: quit",
	))

	s2Expect(t, RenderUpgrade(nil, nil, nil, false, true, 0, 0), s2Screen(
		"Upgrade Tools",
		"",
		"",
		"✓ All tools are up to date",
		"",
		"esc: back • q: quit",
	))
}

func TestS2ContractUpgradeReportState(t *testing.T) {
	s2Expect(t, RenderUpgrade(nil, &upgrade.UpgradeReport{BackupWarning: "not shown"}, errors.New("ignored"), false, true, 0, 0),
		s2Screen("Upgrade Tools", "", "  ✓ All tools are up to date", "", s2ReturnKeys))

	report := &upgrade.UpgradeReport{
		BackupWarning: "snapshot skipped",
		Results: []upgrade.ToolUpgradeResult{
			{ToolName: "engram", OldVersion: "1.0.0", NewVersion: "1.2.0", Status: upgrade.UpgradeSucceeded},
			{ToolName: "codegraph", Status: upgrade.UpgradeFailed, Err: errors.New("download refused")},
			{ToolName: "quiet", Status: upgrade.UpgradeFailed},
			{ToolName: "lsh", Status: upgrade.UpgradeSkipped, ManualHint: "run: git pull"},
			{ToolName: "plain", Status: upgrade.UpgradeSkipped},
			{ToolName: "ghost", Status: upgrade.ToolUpgradeStatus("other")},
		},
	}
	s2Expect(t, RenderUpgrade(nil, report, nil, false, true, 0, 0), s2Screen(
		"Upgrade Tools",
		"",
		"  ✓  engram  1.0.0 → 1.2.0",
		"  ✗  codegraph",
		"     download refused",
		"  ✗  quiet",
		"  -  lsh  (skipped)",
		"     run: git pull",
		"  -  plain  (skipped)",
		"",
		"",
		"Summary: 1 upgraded  2 failed  2 skipped",
		"⚠ Backup warning: snapshot skipped",
		"",
		s2ReturnKeys,
	))

	onlyUnknown := &upgrade.UpgradeReport{Results: []upgrade.ToolUpgradeResult{{ToolName: "ghost"}}}
	s2Expect(t, RenderUpgrade(nil, onlyUnknown, nil, false, true, 0, 0),
		s2Screen("Upgrade Tools", "", "", "", "", "", s2ReturnKeys))

	onlySucceeded := &upgrade.UpgradeReport{Results: []upgrade.ToolUpgradeResult{
		{ToolName: "engram", OldVersion: "1", NewVersion: "2", Status: upgrade.UpgradeSucceeded},
	}}
	s2Expect(t, RenderUpgrade(nil, onlySucceeded, nil, false, true, 0, 0), s2Screen(
		"Upgrade Tools", "", "  ✓  engram  1 → 2", "", "Summary: 1 upgraded", "", s2ReturnKeys))
}

func TestS2ContractUpgradeManualHintWrapping(t *testing.T) {
	const hint = "Homebrew manages this binary: brew upgrade engram --fetch-HEAD --verbose --force-bottle"
	skipped := func(text string) *upgrade.UpgradeReport {
		return &upgrade.UpgradeReport{Results: []upgrade.ToolUpgradeResult{
			{ToolName: "engram", Status: upgrade.UpgradeSkipped, ManualHint: text},
		}}
	}
	tail := []string{"", "Summary: 1 skipped", "", s2ReturnKeys}
	screen := func(rows ...string) string {
		all := append([]string{"Upgrade Tools", "", "  -  engram  (skipped)"}, rows...)
		return s2Screen(append(all, tail...)...)
	}

	// Unknown width: one row, whatever its length.
	s2Expect(t, RenderUpgradeWithWidth(nil, skipped(hint), nil, false, true, 0, 0, 0),
		screen("     "+hint))

	// The hint fits in width minus the five-column indent: one row.
	s2Expect(t, RenderUpgradeWithWidth(nil, skipped(hint), nil, false, true, 0, 0, 5+len(hint)),
		screen("     "+hint))

	// One column short: the text after the first ": " moves to its own block.
	s2Expect(t, RenderUpgradeWithWidth(nil, skipped(hint), nil, false, true, 0, 0, 4+len(hint)), screen(
		"     Homebrew manages this binary:",
		"       brew upgrade engram --fetch-HEAD --verbose --force-bottle",
	))

	s2Expect(t, RenderUpgradeWithWidth(nil, skipped(hint), nil, false, true, 0, 0, 30), screen(
		"     Homebrew manages this",
		"     binary:",
		"       brew upgrade engram",
		"       --fetch-HEAD --verbose",
		"       --force-bottle",
	))

	// No ": " in the hint: plain word wrap at the five-column indent, and a
	// word wider than the row is cut into row-sized pieces.
	s2Expect(t, RenderUpgradeWithWidth(nil, skipped("see https://example.invalid/a/very/long/path for the steps"), nil, false, true, 0, 0, 20), screen(
		"     see",
		"     https://example",
		"     .invalid/a/very",
		"     /long/path",
		"     for the steps",
	))

	// Width no wider than the indent: nothing is wrapped.
	s2Expect(t, RenderUpgradeWithWidth(nil, skipped(hint), nil, false, true, 0, 0, 5),
		screen("     "+hint))
}

func TestS2ContractUpgradeSyncWaitingStates(t *testing.T) {
	report := &upgrade.UpgradeReport{}

	s2Expect(t, RenderUpgradeSync(nil, nil, nil, nil, nil, true, false, 0, 0),
		s2Screen("Upgrade + Sync", "", "⠋  Checking for updates...", "", "Please wait..."))
	s2Expect(t, RenderUpgradeSync(nil, nil, nil, nil, nil, true, true, 0, 1),
		s2Screen("Upgrade + Sync", "", "⠙  Upgrading tools...", "", "Please wait..."))
	s2Expect(t, RenderUpgradeSync(nil, report, nil, nil, nil, true, true, 0, 2),
		s2Screen("Upgrade + Sync", "", "✓ Upgrade complete", "", "⠹  Syncing configurations...", "", "Please wait..."))
	s2Expect(t, RenderUpgradeSync(nil, report, nil, errors.New("boom"), nil, true, false, 0, 3),
		s2Screen("Upgrade + Sync", "", "✗ Upgrade failed", "", "⠸  Syncing configurations...", "", "Please wait..."))
	s2Expect(t, RenderUpgradeSync(nil, nil, nil, nil, nil, false, false, 0, 4),
		s2Screen("Upgrade + Sync", "", "⠼  Checking for updates...", "", "Waiting for version check to complete..."))
}

func TestS2ContractUpgradeSyncConfirmState(t *testing.T) {
	head := []string{
		"Upgrade + Sync",
		"",
		"This will perform two operations in sequence:",
		"",
		"  1. Upgrade tools",
		"     Updates lsh and engram to latest versions",
		"",
		"  2. Sync configurations",
		"     Re-applies dotfile configs to all detected agents",
		"",
	}
	tail := []string{"Press enter to begin", "", "enter: confirm • esc: back • q: quit"}
	screen := func(rows ...string) string {
		all := append(append([]string{}, head...), rows...)
		return s2Screen(append(all, tail...)...)
	}

	s2Expect(t, RenderUpgradeSync(nil, nil, []string{"ignored"}, nil, errors.New("ignored"), false, true, 0, 0), screen())
	s2Expect(t, RenderUpgradeSync([]update.UpdateResult{s2Tool("lsh", "1", "1", update.UpToDate)}, nil, nil, nil, nil, false, true, 0, 0),
		screen("All tools are already up to date (sync will still run)", ""))
	s2Expect(t, RenderUpgradeSync([]update.UpdateResult{
		s2Tool("lsh", "1", "1", update.UpToDate),
		s2Tool("engram", "1", "2", update.UpdateAvailable),
	}, nil, nil, nil, nil, false, true, 0, 0),
		screen("Updates available — tools will be upgraded", ""))
}

func TestS2ContractUpgradeSyncResultState(t *testing.T) {
	report := &upgrade.UpgradeReport{
		BackupWarning: "snapshot skipped",
		Results: []upgrade.ToolUpgradeResult{
			{ToolName: "engram", OldVersion: "1.0.0", NewVersion: "1.2.0", Status: upgrade.UpgradeSucceeded},
			{ToolName: "codegraph", Status: upgrade.UpgradeFailed, Err: errors.New("download refused")},
			{ToolName: "lsh", Status: upgrade.UpgradeSkipped, ManualHint: "run: git pull"},
			{ToolName: "ghost", Status: upgrade.ToolUpgradeStatus("other")},
		},
	}
	s2Expect(t, RenderUpgradeSync(nil, report, []string{"/a", "/b"}, nil, nil, false, true, 0, 0), s2Screen(
		"Upgrade + Sync",
		"",
		"Upgrade Results",
		"",
		"  ✓  engram  1.0.0 → 1.2.0",
		"  ✗  codegraph",
		"     download refused",
		"  -  lsh (skipped)",
		"     run: git pull",
		"",
		"  1 upgraded  1 failed  1 skipped",
		"  ⚠ snapshot skipped",
		"",
		"Sync Results",
		"",
		"  ✓  2 file(s) synchronized",
		"  - /a",
		"  - /b",
		"",
		"",
		s2ReturnKeys,
	))

	// An upgrade error hides the report; a sync error hides the file list.
	s2Expect(t, RenderUpgradeSync(nil, report, []string{"/a"}, errors.New("no network"), errors.New("disk full"), false, true, 0, 0), s2Screen(
		"Upgrade + Sync",
		"",
		"Upgrade Results",
		"",
		"✗ Upgrade failed: no network",
		"",
		"Sync Results",
		"",
		"  ✗ Sync failed: disk full",
		"",
		s2ReturnKeys,
	))

	// The result shows even while the version check is unfinished.
	s2Expect(t, RenderUpgradeSync(nil, &upgrade.UpgradeReport{BackupWarning: "kept"}, nil, nil, nil, false, false, 0, 0), s2Screen(
		"Upgrade + Sync",
		"",
		"Upgrade Results",
		"",
		"  ✓ All tools are up to date",
		"  ⚠ kept",
		"",
		"Sync Results",
		"",
		"  No files needed updating",
		"",
		s2ReturnKeys,
	))
}

func TestS2ContractUpgradeSyncResultWrapsHintAndCapsFileList(t *testing.T) {
	report := &upgrade.UpgradeReport{Results: []upgrade.ToolUpgradeResult{
		{ToolName: "engram", Status: upgrade.UpgradeSkipped, ManualHint: "Homebrew manages this binary: brew upgrade engram"},
	}}
	files := make([]string, 0, maxFilesToShow+2)
	rows := []string{
		"Upgrade + Sync",
		"",
		"Upgrade Results",
		"",
		"  -  engram (skipped)",
		"     Homebrew manages this",
		"     binary:",
		"       brew upgrade engram",
		"  1 skipped",
		"",
		"Sync Results",
		"",
		"  ✓  17 file(s) synchronized",
	}
	for i := 0; i < maxFilesToShow+2; i++ {
		files = append(files, fmt.Sprintf("/f%02d", i))
		if i < maxFilesToShow {
			rows = append(rows, fmt.Sprintf("  - /f%02d", i))
		}
	}
	rows = append(rows, "  ...and 2 more", "", "", s2ReturnKeys)

	if maxFilesToShow != 15 {
		t.Fatalf("maxFilesToShow = %d, want 15", maxFilesToShow)
	}
	s2Expect(t, RenderUpgradeSyncWithWidth(nil, report, files, nil, nil, false, true, 0, 0, 30), s2Screen(rows...))
}

func TestS2ContractSyncStates(t *testing.T) {
	s2Expect(t, RenderSync([]string{"/a"}, errors.New("ignored"), true, true, 5),
		s2Screen("Sync Configurations", "", "⠴  Syncing configurations...", "", "Please wait..."))

	s2Expect(t, RenderSync([]string{"/a"}, errors.New("ignored"), false, false, 0, []string{"ignored"}), s2Screen(
		"Sync Configurations",
		"",
		"Sync will re-apply your dotfile configurations",
		"to all detected AI agents on this machine.",
		"",
		"This operation:",
		"  • Reads your current agent selections",
		"  • Re-writes agent config files from templates",
		"  • Does not modify your global dotfiles",
		"",
		"Press enter to sync",
		"",
		"enter: confirm • esc: back • q: quit",
	))

	s2Expect(t, RenderSync([]string{"/a"}, errors.New("state locked"), false, true, 0, []string{"hidden"}), s2Screen(
		"Sync Configurations",
		"",
		"✗ Sync failed",
		"",
		"state locked",
		"",
		"Check your configuration and try again.",
		"",
		s2ReturnKeys,
	))

	s2Expect(t, RenderSync(nil, nil, false, true, 0), s2Screen(
		"Sync Configurations",
		"",
		"✓ Sync complete",
		"",
		"No agents detected or no files needed updating.",
		"",
		s2ReturnKeys,
	))

	s2Expect(t, RenderSync([]string{"/a", "/b"}, nil, false, true, 0, nil), s2Screen(
		"Sync Configurations",
		"",
		"✓ Sync complete",
		"",
		"2 file(s) synchronized",
		"  - /a",
		"  - /b",
		"",
		"",
		s2ReturnKeys,
	))
}

func TestS2ContractSyncManualActionsAndFileCap(t *testing.T) {
	// Manual actions follow the key hints; only the first list is read.
	s2Expect(t, RenderSync(nil, nil, false, true, 0, []string{"restart the agent", "review CLAUDE.md"}, []string{"second list"}), s2Screen(
		"Sync Configurations",
		"",
		"✓ Sync complete",
		"",
		"No agents detected or no files needed updating.",
		"",
		s2ReturnKeys,
		"",
		"Manual actions required:",
		"- restart the agent",
		"- review CLAUDE.md",
	))

	files := make([]string, 0, 16)
	rows := []string{"Sync Configurations", "", "✓ Sync complete", "", "16 file(s) synchronized"}
	for i := 0; i < 16; i++ {
		files = append(files, fmt.Sprintf("/f%02d", i))
		if i < 15 {
			rows = append(rows, fmt.Sprintf("  - /f%02d", i))
		}
	}
	rows = append(rows, "  ...and 1 more", "", "", s2ReturnKeys)
	s2Expect(t, RenderSync(files, nil, false, true, 0), s2Screen(rows...))

	// Exactly fifteen files: no overflow row.
	exact := RenderSync(files[:15], nil, false, true, 0)
	if strings.Contains(exact, "more") || !strings.Contains(exact, "  - /f14\n") {
		t.Fatalf("fifteen files must all be listed without an overflow row:\n%s", exact)
	}
}

func TestS2ContractUpdatePromptOptions(t *testing.T) {
	got := UpdatePromptOptions()
	want := []string{"Update now", "View changes", "Keep current version"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("UpdatePromptOptions() = %q, want %q", got, want)
	}
}

func TestS2ContractUpdatePromptUnframedStates(t *testing.T) {
	available := []update.UpdateResult{s2Tool("engram", "1", "2", update.UpdateAvailable)}

	s2Expect(t, RenderUpdatePrompt(available, 2, 6, false),
		s2Screen("Update Available", "", "⠦  Checking for updates...", "", "Please wait..."))
	s2Expect(t, RenderUpdatePrompt([]update.UpdateResult{s2Tool("lsh", "1", "1", update.UpToDate)}, 0, 0, true),
		s2Screen("Update Available", "", "✓ All tools are up to date", "", "c / enter: continue • q: quit"))
	s2Expect(t, RenderUpdatePrompt(nil, 0, 0, true),
		s2Screen("Update Available", "", "✓ All tools are up to date", "", "c / enter: continue • q: quit"))
}

func TestS2ContractUpdatePromptFramedState(t *testing.T) {
	const keys = "↑/↓: move • enter: confirm (default: keep) • u: update • v: view changes • c: keep • q: quit"
	first := s2Tool("engram", "1.0.0", "1.2.0", update.UpdateAvailable)
	second := s2Tool("codegraph", "0.1", "0.2", update.UpdateAvailable)
	second.ReleaseURL = "https://example.invalid/second"
	third := s2Tool("other", "3", "4", update.UpdateAvailable)
	third.ReleaseURL = "https://example.invalid/third"
	current := s2Tool("lsh", "5", "5", update.UpToDate)
	current.ReleaseURL = "https://example.invalid/not-an-update"

	s2Expect(t, RenderUpdatePrompt([]update.UpdateResult{current, first, second, third}, 2, 0, true), s2Boxed(
		"Update Available",
		"",
		"New versions available:",
		"",
		"  ↑  engram  1.0.0 → 1.2.0",
		"  ↑  codegraph  0.1 → 0.2",
		"  ↑  other  3 → 4",
		"",
		"Release notes: https://example.invalid/second",
		"",
		"  Update now",
		"  View changes",
		"▸ Keep current version",
		"",
		keys,
	))

	s2Expect(t, RenderUpdatePrompt([]update.UpdateResult{first}, 0, 0, true), s2Boxed(
		"Update Available",
		"",
		"New versions available:",
		"",
		"  ↑  engram  1.0.0 → 1.2.0",
		"",
		"▸ Update now",
		"  View changes",
		"  Keep current version",
		"",
		keys,
	))
}

func TestS2ContractUninstallModeOptions(t *testing.T) {
	want := []UninstallModeOption{
		{model.UninstallModePartial, "Partial Uninstall", "Select specific agents and components to remove"},
		{model.UninstallModeFull, "Full Uninstall", "Remove all lsh managed configuration from all agents"},
		{model.UninstallModeFullRemove, "Full Uninstall & Remove Binary", "Remove all configuration AND delete the lsh binary itself"},
		{model.UninstallModeCleanInstall, "Full Uninstall + Clean Install", "Remove all configuration, then re-sync all managed assets from scratch"},
	}
	got := UninstallModeOptions()
	if len(got) != len(want) {
		t.Fatalf("UninstallModeOptions() has %d entries, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("UninstallModeOptions()[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}

	var _ UninstallEngramScopeOption = UninstallEngramScopeOption{
		Scope: model.EngramUninstallScopeGlobal, Label: "", Description: "",
	}
}

func TestS2ContractUninstallOptionListsMirrorCatalog(t *testing.T) {
	agents, wantAgents := UninstallAgentOptions(), catalog.AllAgents()
	if len(agents) != len(wantAgents) {
		t.Fatalf("UninstallAgentOptions() has %d entries, want %d", len(agents), len(wantAgents))
	}
	for i := range wantAgents {
		if agents[i] != wantAgents[i] {
			t.Errorf("agent %d = %+v, want %+v", i, agents[i], wantAgents[i])
		}
	}
	components, wantComponents := UninstallComponentOptions(), catalog.MVPComponents()
	if len(components) != len(wantComponents) {
		t.Fatalf("UninstallComponentOptions() has %d entries, want %d", len(components), len(wantComponents))
	}
	for i := range wantComponents {
		if components[i] != wantComponents[i] {
			t.Errorf("component %d = %+v, want %+v", i, components[i], wantComponents[i])
		}
	}
}

func TestS2ContractUninstallModeScreen(t *testing.T) {
	screen := func(markers [5]string) string {
		return s2Screen(
			"Uninstall Mode Selection",
			"",
			"Choose how you want to uninstall lsh:",
			"",
			markers[0]+"Partial Uninstall",
			"  Select specific agents and components to remove",
			"",
			markers[1]+"Full Uninstall",
			"  Remove all lsh managed configuration from all agents",
			"",
			markers[2]+"Full Uninstall & Remove Binary",
			"  Remove all configuration AND delete the lsh binary itself",
			"  ⚠ WARNING: This cannot be undone without reinstalling",
			"",
			markers[3]+"Full Uninstall + Clean Install",
			"  Remove all configuration, then re-sync all managed assets from scratch",
			"",
			markers[4]+"Back",
			"",
			s2ListKeys,
		)
	}
	s2Expect(t, RenderUninstallMode(0), screen([5]string{"▸ ", "  ", "  ", "  ", "  "}))
	s2Expect(t, RenderUninstallMode(2), screen([5]string{"  ", "  ", "▸ ", "  ", "  "}))
	s2Expect(t, RenderUninstallMode(4), screen([5]string{"  ", "  ", "  ", "  ", "▸ "}))
	s2Expect(t, RenderUninstallMode(9), screen([5]string{"  ", "  ", "  ", "  ", "  "}))
}

func TestS2ContractUninstallAgentScreen(t *testing.T) {
	agents := catalog.AllAgents()
	screen := func(checked bool, cursor int, tail ...string) string {
		rows := []string{
			"Uninstall Managed Configs",
			"",
			"Use j/k to move, space to toggle, enter to continue.",
			"",
			"Select the agents whose lsh managed configuration should be removed.",
			"",
		}
		for i, agent := range agents {
			prefix, box := "  ", "[ ]"
			if i == cursor {
				prefix = "▸ "
			}
			if checked {
				box = "[x]"
			}
			rows = append(rows, prefix+box+" "+agent.Name)
		}
		rows = append(rows, "")
		rows = append(rows, tail...)
		return s2Screen(append(rows, "", "space: toggle • enter: confirm • esc: back")...)
	}
	all := make([]model.AgentID, 0, len(agents))
	for _, agent := range agents {
		all = append(all, agent.ID)
	}
	n := len(agents)

	s2Expect(t, RenderUninstall(nil, 0), screen(false, 0, "  Continue", "  Back"))
	s2Expect(t, RenderUninstall(nil, n), screen(false, n, "▸ Continue (select at least one agent)", "  Back"))
	s2Expect(t, RenderUninstall(nil, n+1), screen(false, n+1, "  Continue", "▸ Back"))
	s2Expect(t, RenderUninstall(all, 0), screen(true, 0, "  Continue", "  Back"))
	s2Expect(t, RenderUninstall(all, n), screen(true, n, "▸ Continue", "  Back"))
	s2Expect(t, RenderUninstall(all, n+1), screen(true, n+1, "  Continue", "▸ Back"))
	// An ID outside the catalog ticks nothing but still enables Continue.
	s2Expect(t, RenderUninstall([]model.AgentID{"not-an-agent"}, n), screen(false, n, "▸ Continue", "  Back"))
}

func TestS2ContractUninstallComponentScreen(t *testing.T) {
	components := catalog.MVPComponents()
	screen := func(checked map[model.ComponentID]bool, cursor int, tail ...string) string {
		rows := []string{
			"Uninstall Managed Components",
			"",
			"Use j/k to move, space to toggle, enter to continue.",
			"",
			"Select which lsh managed components should be removed from the selected agents.",
			"",
		}
		for i, component := range components {
			prefix, box := "  ", "[ ]"
			if i == cursor {
				prefix = "▸ "
			}
			if checked[component.ID] {
				box = "[x]"
			}
			rows = append(rows, prefix+box+" "+component.Name, "    "+component.Description)
		}
		rows = append(rows, "")
		rows = append(rows, tail...)
		return s2Screen(append(rows, "", "space: toggle • enter: continue • esc: back")...)
	}
	n := len(components)
	first := components[0].ID

	s2Expect(t, RenderUninstallComponents(nil, 1), screen(nil, 1, "  Continue", "  Back"))
	s2Expect(t, RenderUninstallComponents(nil, n), screen(nil, n, "▸ Continue (select at least one component)", "  Back"))
	s2Expect(t, RenderUninstallComponents(nil, n+1), screen(nil, n+1, "  Continue", "▸ Back"))
	s2Expect(t, RenderUninstallComponents([]model.ComponentID{first}, 0),
		screen(map[model.ComponentID]bool{first: true}, 0, "  Continue", "  Back"))
	s2Expect(t, RenderUninstallComponents([]model.ComponentID{first}, n),
		screen(map[model.ComponentID]bool{first: true}, n, "▸ Continue", "  Back"))
}

func TestS2ContractUninstallEngramScopeScreen(t *testing.T) {
	const intro = "Use j/k to move, space to toggle/select, enter to continue."
	const keys = "space: toggle/select • enter: continue • esc: back"

	s2Expect(t, RenderUninstallEngramScope(true, model.EngramUninstallScopeProject, 1), s2Screen(
		"Uninstall Scope Selection",
		"",
		intro,
		"",
		"Select Engram cleanup scope:",
		"  [x] Project-only cleanup",
		"    Delete only .engram/ in the current project",
		"▸ [ ] Global cleanup",
		"    Remove global Engram MCP/system prompt integration",
		"",
		"  Continue",
		"  Back",
		"",
		keys,
	))
	s2Expect(t, RenderUninstallEngramScope(true, model.EngramUninstallScopeGlobal, 2), s2Screen(
		"Uninstall Scope Selection",
		"",
		intro,
		"",
		"Select Engram cleanup scope:",
		"  [ ] Project-only cleanup",
		"    Delete only .engram/ in the current project",
		"  [x] Global cleanup",
		"    Remove global Engram MCP/system prompt integration",
		"",
		"▸ Continue",
		"  Back",
		"",
		keys,
	))
	// Without a project scope there is nothing to choose: only the actions.
	s2Expect(t, RenderUninstallEngramScope(false, model.EngramUninstallScopeGlobal, 1), s2Screen(
		"Uninstall Scope Selection",
		"",
		intro,
		"",
		"",
		"  Continue",
		"▸ Back",
		"",
		keys,
	))
}

func TestS2ContractUninstallConfirmRunningAndEmptyPartial(t *testing.T) {
	s2Expect(t, RenderUninstallConfirm(model.UninstallModeFull, nil, nil, "", false, 0, true, 7),
		s2Screen("Confirm Uninstall", "", "⠧  Removing managed configuration...", "", "Please wait..."))
	s2Expect(t, RenderUninstallConfirm(model.UninstallModePartial, nil, []model.ComponentID{model.ComponentEngram}, "", false, 0, false, 0),
		s2Screen("Confirm Uninstall", "", "No agents selected.", "", "enter: back • esc: back"))
}

func TestS2ContractUninstallConfirmModes(t *testing.T) {
	const backupNote = "A backup snapshot will be created before any file is modified."
	workspace := []string{
		"⚠ Workspace Assets Warning:",
		"  Removing Skills will delete workspace-scoped files like:",
		"  • .engram/ (persistent memory context)",
		"  • Skills directories",
		"",
		"  If you commit these deletions, ALL collaborators will lose this context!",
		"",
	}
	join := func(parts ...[]string) string {
		var rows []string
		for _, part := range parts {
			rows = append(rows, part...)
		}
		return s2Screen(rows...)
	}

	s2Expect(t, RenderUninstallConfirm(model.UninstallModePartial,
		[]model.AgentID{model.AgentClaudeCode, "custom-agent"},
		[]model.ComponentID{model.ComponentEngram, model.ComponentSkills, "custom-component"},
		model.EngramUninstallScopeProject, true, 1, false, 0),
		join([]string{
			"Confirm Uninstall",
			"",
			"Mode: Partial Uninstall",
			"",
			"Agents:",
			"  • Claude Code",
			"  • custom-agent",
			"",
			"Components:",
			"  • Engram",
			"  • Skills",
			"  • custom-component",
			"",
			"Engram cleanup scope:",
			"  • Project-only",
			"  • Deletes .engram/ in the current project only",
			"",
		}, workspace, []string{backupNote, "", "  Uninstall", "▸ Cancel", "", s2ListKeys}))

	// Project scope requested but not available: reported as Global.
	s2Expect(t, RenderUninstallConfirm(model.UninstallModePartial,
		[]model.AgentID{model.AgentClaudeCode}, []model.ComponentID{model.ComponentEngram},
		model.EngramUninstallScopeProject, false, 0, false, 0),
		s2Screen(
			"Confirm Uninstall",
			"",
			"Mode: Partial Uninstall",
			"",
			"Agents:",
			"  • Claude Code",
			"",
			"Components:",
			"  • Engram",
			"",
			"Engram cleanup scope:",
			"  • Global",
			"  • Removes global Engram MCP/system prompt configuration",
			"",
			backupNote,
			"",
			"▸ Uninstall",
			"  Cancel",
			"",
			s2ListKeys,
		))

	s2Expect(t, RenderUninstallConfirm(model.UninstallModeFull, nil, nil, "", false, 0, false, 0),
		join([]string{
			"Confirm Uninstall",
			"",
			"Mode: Full Uninstall",
			"",
			"This will remove all lsh managed configuration from all supported agents.",
			"",
		}, workspace, []string{backupNote, "", "▸ Uninstall", "  Cancel", "", s2ListKeys}))

	s2Expect(t, RenderUninstallConfirm(model.UninstallModeFullRemove, nil, nil, "", false, 0, false, 0),
		join([]string{
			"Confirm Uninstall",
			"",
			"Mode: Full Uninstall & Remove Binary",
			"",
			"This will remove all lsh managed configuration from all agents",
			"AND delete the lsh binary itself.",
			"",
			"⚠ WARNING: This action cannot be undone without reinstalling!",
			"",
		}, workspace, []string{backupNote, "", "▸ Uninstall", "  Cancel", "", s2ListKeys}))

	// Clean install carries no workspace warning unless Skills is listed.
	s2Expect(t, RenderUninstallConfirm(model.UninstallModeCleanInstall, nil, nil, "", false, 2, false, 0), s2Screen(
		"Confirm Uninstall",
		"",
		"Mode: Full Uninstall + Clean Install",
		"",
		"This will remove all lsh managed configuration from all agents",
		"and immediately re-sync all managed assets from scratch.",
		"",
		"Use this to fix broken configurations or reset to a clean state.",
		"",
		backupNote,
		"",
		"  Uninstall",
		"  Cancel",
		"",
		s2ListKeys,
	))

	// A mode outside the four known ones prints no mode block.
	s2Expect(t, RenderUninstallConfirm(model.UninstallMode("other"), nil, nil, "", false, 0, false, 0), s2Screen(
		"Confirm Uninstall",
		"",
		"",
		backupNote,
		"",
		"▸ Uninstall",
		"  Cancel",
		"",
		s2ListKeys,
	))
}

func s2Manifest() backup.Manifest {
	return backup.Manifest{
		ID:        "uninstall-20260302",
		CreatedAt: time.Date(2026, time.March, 2, 10, 11, 0, 0, time.Local),
		Source:    backup.BackupSourceUninstall,
		FileCount: 3,
	}
}

func TestS2ContractUninstallResultFailure(t *testing.T) {
	s2Expect(t, RenderUninstallResult(componentuninstall.Result{}, errors.New("permission denied"), model.UninstallModeCleanInstall, "", false, []string{"/a"}, errors.New("ignored")), s2Screen(
		"Uninstall Result",
		"",
		"✗ Uninstall failed",
		"",
		"Error:",
		"  permission denied",
		"",
		"",
		"",
		s2ReturnKeys,
	))

	result := componentuninstall.Result{
		Manifest:      s2Manifest(),
		ChangedFiles:  []string{"/home/.engram/x"},
		ManualActions: []string{"remove ~/.claude/x", "check PATH"},
	}
	s2Expect(t, RenderUninstallResult(result, errors.New("permission denied"), model.UninstallModeFull, "", false, nil, nil), s2Screen(
		"Uninstall Result",
		"",
		"✗ Uninstall failed",
		"",
		"Error:",
		"  permission denied",
		"",
		"Backup created before failure: uninstall-20260302",
		"uninstall — 2026-03-02 10:11 (3 files)",
		"",
		"Manual cleanup required:",
		"  • remove ~/.claude/x",
		"  • check PATH",
		"",
		s2ReturnKeys,
	))
}

func TestS2ContractUninstallResultSuccess(t *testing.T) {
	s2Expect(t, RenderUninstallResult(componentuninstall.Result{}, nil, model.UninstallModeFull, "", false, []string{"/ignored"}, errors.New("ignored")), s2Screen(
		"Uninstall Result",
		"",
		"✓ Uninstall complete",
		"",
		"Rewritten files: 0",
		"Deleted files: 0",
		"Deleted directories: 0",
		"",
		s2ReturnKeys,
	))

	result := componentuninstall.Result{
		Manifest:               s2Manifest(),
		ChangedFiles:           []string{"/home/.claude/settings.json", "/home/.claude/engram.md"},
		RemovedFiles:           []string{"/home/.claude/a"},
		RemovedDirectories:     []string{"/home/.claude/skills", "/work/x", "/work/y"},
		ManualActions:          []string{"remove ~/.claude/x"},
		AgentsRemovedFromState: []model.AgentID{model.AgentClaudeCode, "custom-agent"},
	}
	head := []string{
		"Uninstall Result",
		"",
		"✓ Uninstall complete",
		"",
		"Backup: uninstall-20260302",
		"uninstall — 2026-03-02 10:11 (3 files)",
		"",
		"Rewritten files: 2",
		"Deleted files: 1",
		"Deleted directories: 3",
		"Updated state.json: Claude Code, custom-agent",
		"",
		"Manual cleanup required:",
		"  • remove ~/.claude/x",
		"",
	}
	screen := func(rows ...string) string {
		all := append(append([]string{}, head...), rows...)
		return s2Screen(append(all, "", s2ReturnKeys)...)
	}

	s2Expect(t, RenderUninstallResult(result, nil, model.UninstallModePartial, model.EngramUninstallScopeProject, true, nil, nil),
		screen("Engram scope: Project-only (.engram/ removed from current workspace)"))
	s2Expect(t, RenderUninstallResult(result, nil, model.UninstallModePartial, model.EngramUninstallScopeProject, false, nil, nil),
		screen("Engram scope: Global (MCP/system prompt integration removed)"))
	s2Expect(t, RenderUninstallResult(result, nil, model.UninstallModeCleanInstall, model.EngramUninstallScopeGlobal, true, []string{"/a", "/b"}, nil),
		screen(
			"Engram scope: Global (MCP/system prompt integration removed)",
			"",
			"✓ Clean install sync complete",
			"Synced files: 2",
		))
	s2Expect(t, RenderUninstallResult(result, nil, model.UninstallModeCleanInstall, model.EngramUninstallScopeGlobal, true, []string{"/a"}, errors.New("sync broke")),
		screen(
			"Engram scope: Global (MCP/system prompt integration removed)",
			"",
			"✗ Clean install sync failed",
			"  sync broke",
			"",
			"You can run 'lsh sync' manually to retry.",
		))
}

func TestS2ContractUninstallResultEngramDetection(t *testing.T) {
	const scopeRow = "Engram scope: Global"
	cases := []struct {
		name   string
		result componentuninstall.Result
		want   bool
	}{
		{"changed file naming engram", componentuninstall.Result{ChangedFiles: []string{"/x/engram.json"}}, true},
		{"removed file naming engram", componentuninstall.Result{RemovedFiles: []string{"/x/engram"}}, true},
		{"removed directory with dot", componentuninstall.Result{RemovedDirectories: []string{"/x/.engram"}}, true},
		{"removed directory without dot", componentuninstall.Result{RemovedDirectories: []string{"/x/engram"}}, false},
		{"upper case does not match", componentuninstall.Result{ChangedFiles: []string{"/x/Engram.json"}}, false},
		{"nothing engram related", componentuninstall.Result{ChangedFiles: []string{"/x/a"}}, false},
	}
	for _, tc := range cases {
		got := strings.Contains(s2Text(RenderUninstallResult(tc.result, nil, model.UninstallModeFull, "", false, nil, nil)), scopeRow)
		if got != tc.want {
			t.Errorf("%s: scope row shown = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestS2ContractReviewOptions(t *testing.T) {
	if got := strings.Join(ReviewOptions(), "|"); got != "Install|Back" {
		t.Fatalf("ReviewOptions() = %q", got)
	}
}

func TestS2ContractReviewScreen(t *testing.T) {
	s2Expect(t, RenderReview(planner.ReviewPayload{}, 0, ""), s2Screen(
		"Review and Confirm",
		"",
		"  Agents  none",
		"  Persona  ",
		"  Preset  ",
		"",
		"▸ Install",
		"  Back",
		"",
		"enter: install • esc: back",
	))

	payload := planner.ReviewPayload{
		Agents:            []model.AgentID{model.AgentClaudeCode, "second"},
		UnsupportedAgents: []model.AgentID{"old-one", "old-two"},
		Persona:           "neutral",
		Preset:            "full",
		Components: []planner.ComponentAction{
			{ID: model.ComponentSkills, Action: "auto-dependency"},
			{ID: model.ComponentEngram, Action: "selected"},
		},
		AddedDependencies: []model.ComponentID{model.ComponentEngram},
		Skills:            []model.SkillID{"go-testing", "branch-pr"},
	}
	s2Expect(t, RenderReview(payload, 1, "enabled after install"), s2Screen(
		"Review and Confirm",
		"",
		"  Agents  claude-code, second",
		"  Persona  neutral",
		"  Preset  full",
		"  Receipt-Driven Development  enabled after install",
		"",
		"Components",
		"  skills selected",
		"  engram auto-dependency",
		"  Skills",
		"    go-testing",
		"    branch-pr",
		"",
		"Unsupported agents: old-one, old-two",
		"",
		"  Install",
		"▸ Back",
		"",
		"enter: install • esc: back",
	))

	// Skills are listed only under a non-empty component list.
	s2Expect(t, RenderReview(planner.ReviewPayload{Skills: []model.SkillID{"go-testing"}}, 5, ""), s2Screen(
		"Review and Confirm",
		"",
		"  Agents  none",
		"  Persona  ",
		"  Preset  ",
		"",
		"  Install",
		"  Back",
		"",
		"enter: install • esc: back",
	))
}

func TestS2ContractReviewModeOptions(t *testing.T) {
	on := reviewtransaction.RDDModeStatus{Schema: "s", Global: reviewtransaction.RDDModeOn}
	off := reviewtransaction.RDDModeStatus{Schema: "s", Global: reviewtransaction.RDDModeOff}
	failure := errors.New("boom")
	cases := []struct {
		name   string
		status reviewtransaction.RDDModeStatus
		err    error
		want   string
	}{
		{"on", on, nil, "Disable globally|Back"},
		{"off", off, nil, "Enable globally|Back"},
		{"zero status", reviewtransaction.RDDModeStatus{}, nil, "Enable globally|Back"},
		{"error without status", reviewtransaction.RDDModeStatus{Global: reviewtransaction.RDDModeOn}, failure, "Back"},
		{"error with status on", on, failure, "Disable globally|Back"},
		{"error with status off", off, failure, "Enable globally|Back"},
	}
	for _, tc := range cases {
		if got := strings.Join(ReviewModeOptions(tc.status, tc.err), "|"); got != tc.want {
			t.Errorf("%s: ReviewModeOptions = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestS2ContractReviewModeScreen(t *testing.T) {
	head := []string{
		"Receipt-Driven Development",
		"",
		"review runs a bounded review before delivery and records review evidence.",
		"Delivery remains governed by repository policy, including required checks and branch protection.",
		"",
	}
	screen := func(rows ...string) string {
		all := append(append([]string{}, head...), rows...)
		return s2Screen(append(all, "", s2ListKeys)...)
	}
	on := reviewtransaction.RDDModeStatus{Schema: "s", Global: reviewtransaction.RDDModeOn}
	off := reviewtransaction.RDDModeStatus{Schema: "s", Global: reviewtransaction.RDDModeOff}

	s2Expect(t, RenderReviewMode(on, nil, 0), screen(
		"review is currently ENABLED globally.",
		"Individual clones can override this global setting.",
		"",
		"",
		"Do you want to disable review globally?",
		"",
		"▸ Disable globally",
		"  Back",
	))
	s2Expect(t, RenderReviewMode(off, errors.New("write refused"), 1), screen(
		"review is currently DISABLED globally.",
		"Individual clones can override this global setting.",
		"",
		"",
		"Do you want to enable review globally?",
		"",
		"✗ Could not load or update review mode",
		"",
		"  write refused",
		"",
		"  Enable globally",
		"▸ Back",
	))
	s2Expect(t, RenderReviewMode(reviewtransaction.RDDModeStatus{}, errors.New("no store"), 0), screen(
		"✗ Could not load or update review mode",
		"",
		"  no store",
		"",
		"▸ Back",
	))
	s2Expect(t, RenderReviewMode(reviewtransaction.RDDModeStatus{}, nil, 1), screen(
		"  Enable globally",
		"▸ Back",
	))
}

func TestS2ContractReviewStoreResetBytes(t *testing.T) {
	cases := map[int64]string{
		-5:                           "-5 B",
		0:                            "0 B",
		1023:                         "1023 B",
		1024:                         "1.0 KB",
		1536:                         "1.5 KB",
		1024*1024 - 1:                "1024.0 KB",
		1024 * 1024:                  "1.0 MB",
		5 * 1024 * 1024 * 1024:       "5.0 GB",
		1 << 40:                      "1.0 TB",
		1 << 50:                      "1024.0 TB",
		3*1024*1024 + 300*1024 + 512: "3.3 MB",
	}
	for bytes, want := range cases {
		if got := ReviewStoreResetBytes(bytes); got != want {
			t.Errorf("ReviewStoreResetBytes(%d) = %q, want %q", bytes, got, want)
		}
	}
}

func s2ResetReport() reviewtransaction.StoreResetReport {
	return reviewtransaction.StoreResetReport{
		Repository: "/work/repo",
		StoreRoot:  "/work/repo/.git/lsh-review",
		Removable: []reviewtransaction.StoreResetEntry{
			{Name: "lineages", Present: true, Files: 12, Bytes: 2048},
			{Name: "absent", Present: false, Files: 99, Bytes: 4096},
			{Name: "snapshots", Present: true, Files: 3, Bytes: 500},
		},
		Preserved: []reviewtransaction.StoreResetEntry{
			{Name: "mode.json", Present: true, Bytes: 120, Reason: "kill switch"},
			{Name: "gone", Present: false, Bytes: 1, Reason: "not listed"},
		},
	}
}

func TestS2ContractReviewStoreResetOptions(t *testing.T) {
	ready := s2ResetReport()
	open := s2ResetReport()
	open.InFlight = []reviewtransaction.StoreResetLineage{{LineageID: "L1"}}
	empty := reviewtransaction.StoreResetReport{Removable: []reviewtransaction.StoreResetEntry{{Name: "absent"}}}

	cases := []struct {
		name    string
		report  reviewtransaction.StoreResetReport
		err     error
		options string
		count   int
		cursor  int
	}{
		{"ready", ready, nil, "Delete permanently|Cancel", 2, 1},
		{"survey failed", ready, errors.New("boom"), "Back", 1, 0},
		{"open reviews", open, nil, "Back", 1, 0},
		{"nothing present", empty, nil, "Back", 1, 0},
		{"zero report", reviewtransaction.StoreResetReport{}, nil, "Back", 1, 0},
	}
	for _, tc := range cases {
		if got := strings.Join(ReviewStoreResetConfirmOptions(tc.report, tc.err), "|"); got != tc.options {
			t.Errorf("%s: options = %q, want %q", tc.name, got, tc.options)
		}
		if got := ReviewStoreResetConfirmOptionCount(tc.report, tc.err); got != tc.count {
			t.Errorf("%s: option count = %d, want %d", tc.name, got, tc.count)
		}
		if got := ReviewStoreResetConfirmDefaultCursor(tc.report, tc.err); got != tc.cursor {
			t.Errorf("%s: default cursor = %d, want %d", tc.name, got, tc.cursor)
		}
	}
}

func TestS2ContractReviewStoreResetConfirmScreen(t *testing.T) {
	const backKeys = "enter: back • esc: back"

	s2Expect(t, RenderReviewStoreResetConfirm(s2ResetReport(), errors.New("store unreadable"), 0), s2Screen(
		"Reset Review Store",
		"",
		"✗ Could not read the review store",
		"",
		"  store unreadable",
		"",
		"▸ Back",
		"",
		backKeys,
	))

	empty := reviewtransaction.StoreResetReport{
		StoreRoot: "/store",
		Removable: []reviewtransaction.StoreResetEntry{{Name: "absent", Files: 4, Bytes: 9}},
		InFlight:  []reviewtransaction.StoreResetLineage{{LineageID: "L1"}},
	}
	s2Expect(t, RenderReviewStoreResetConfirm(empty, nil, 1), s2Screen(
		"Reset Review Store",
		"",
		"Store: /store",
		"",
		"This clone holds no review lineage state. Nothing to remove.",
		"",
		"  Back",
		"",
		backKeys,
	))

	s2Expect(t, RenderReviewStoreResetConfirm(s2ResetReport(), nil, 1), s2Screen(
		"Reset Review Store",
		"",
		"Store: /work/repo/.git/lsh-review",
		"",
		"Would remove:",
		"  lineages                             12 files      2.0 KB",
		"  snapshots                             3 files       500 B",
		"  total                                         2.5 KB",
		"",
		"Preserved:",
		"  mode.json                             120 B  kill switch",
		"",
		"Permanently delete 2.5 KB of review state for this clone?",
		"This action cannot be undone. Nothing is copied aside.",
		"",
		"  Delete permanently",
		"▸ Cancel",
		"",
		s2ListKeys,
	))

	open := s2ResetReport()
	open.Preserved = nil
	open.InFlight = []reviewtransaction.StoreResetLineage{
		{LineageID: "L-open", State: reviewtransaction.State("reviewing")},
		{LineageID: "L-bad", State: reviewtransaction.State("ignored"), Unreadable: "bad json"},
	}
	s2Expect(t, RenderReviewStoreResetConfirm(open, nil, 0), s2Screen(
		"Reset Review Store",
		"",
		"Store: /work/repo/.git/lsh-review",
		"",
		"Would remove:",
		"  lineages                             12 files      2.0 KB",
		"  snapshots                             3 files       500 B",
		"  total                                         2.5 KB",
		"",
		"2 review(s) have not reached a terminal state:",
		"  L-open (reviewing)",
		"  L-bad (unreadable: bad json)",
		"",
		"Finish or abandon them first. To remove them anyway, run:",
		"  lsh review store-reset --cwd /work/repo --confirm --include-in-flight",
		"",
		"▸ Back",
		"",
		backKeys,
	))

	// A name longer than the column pushes the rest of its row right.
	long := reviewtransaction.StoreResetReport{Removable: []reviewtransaction.StoreResetEntry{
		{Name: strings.Repeat("n", 34), Present: true, Files: 1234567, Bytes: 0},
	}}
	s2Expect(t, RenderReviewStoreResetConfirm(long, nil, 0), s2Screen(
		"Reset Review Store",
		"",
		"Store: ",
		"",
		"Would remove:",
		"  "+strings.Repeat("n", 34)+" 1234567 files         0 B",
		"  total                                            0 B",
		"",
		"Permanently delete 0 B of review state for this clone?",
		"This action cannot be undone. Nothing is copied aside.",
		"",
		"▸ Delete permanently",
		"  Cancel",
		"",
		s2ListKeys,
	))
}

func TestS2ContractReviewStoreResetResultScreen(t *testing.T) {
	const keys = "enter: back to menu • esc: back"

	s2Expect(t, RenderReviewStoreResetResult(reviewtransaction.StoreResetReport{RemovedFiles: 14, RemovedBytes: 2548}, nil), s2Screen(
		"Reset Review Store",
		"",
		"✓ Review store reset",
		"",
		"Freed 2.5 KB across 14 file(s).",
		"The receipt-driven-development kill switch was not changed.",
		"",
		keys,
	))

	s2Expect(t, RenderReviewStoreResetResult(reviewtransaction.StoreResetReport{RemovedBytes: 999, Residue: "/ignored"}, errors.New("locked by another run")), s2Screen(
		"Reset Review Store",
		"",
		"✗ Nothing was removed",
		"",
		"  locked by another run",
		"",
		keys,
	))

	partial := reviewtransaction.StoreResetReport{
		RemovedFiles: 3,
		RemovedBytes: 500,
		Removable: []reviewtransaction.StoreResetEntry{
			{Name: "lineages", Present: true, Removed: true},
			{Name: "snapshots", Present: true, Skipped: "permission denied"},
			{Name: "views", Present: false, Skipped: "busy"},
		},
	}
	s2Expect(t, RenderReviewStoreResetResult(partial, errors.New("incomplete")), s2Screen(
		"Reset Review Store",
		"",
		"⚠ Partially removed",
		"",
		"Freed 500 B across 3 file(s).",
		"",
		"Not removed:",
		"  snapshots: permission denied",
		"  views: busy",
		"",
		"",
		keys,
	))

	partial.Residue = "/store/.staging-1"
	s2Expect(t, RenderReviewStoreResetResult(partial, errors.New("incomplete")), s2Screen(
		"Reset Review Store",
		"",
		"⚠ Partially removed",
		"",
		"Freed 500 B across 3 file(s).",
		"",
		"Not removed:",
		"  snapshots: permission denied",
		"  views: busy",
		"",
		"Staging directory left behind: /store/.staging-1",
		"Those bytes are not reclaimed until it is deleted.",
		"",
		"",
		keys,
	))

	// Nothing freed, yet a registration was moved: still the partial screen.
	moved := reviewtransaction.StoreResetReport{
		UnrestoredAdminDirs: []reviewtransaction.StoreResetUnrestoredAdminDir{
			{Original: "/repo/.git/worktrees/a", Staged: "/store/.staging-1/a"},
			{Original: "/repo/.git/worktrees/b", Staged: "/store/.staging-1/b"},
		},
	}
	s2Expect(t, RenderReviewStoreResetResult(moved, errors.New("incomplete")), s2Screen(
		"Reset Review Store",
		"",
		"⚠ Partially removed",
		"",
		"Freed 0 B across 0 file(s).",
		"",
		"Not removed:",
		"",
		"Worktree registrations moved aside and not put back:",
		"  /repo/.git/worktrees/a",
		"    now at /store/.staging-1/a",
		"  /repo/.git/worktrees/b",
		"    now at /store/.staging-1/b",
		"Move each one back before using those candidate views again.",
		"",
		keys,
	))
}

func TestS2ContractStyleAttribution(t *testing.T) {
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })
	if styles.TitleStyle.Render("x") == "x" {
		t.Skip("colour output could not be forced")
	}
	title, heading, help, sub := styles.TitleStyle.Render, styles.HeadingStyle.Render, styles.HelpStyle.Render, styles.SubtextStyle.Render
	on, off := styles.SelectedStyle.Render, styles.UnselectedStyle.Render
	ok, bad, warn := styles.SuccessStyle.Render, styles.ErrorStyle.Render, styles.WarningStyle.Render
	same := func(name, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s styling mismatch\n got: %q\nwant: %q", name, got, want)
		}
	}
	option := func(label string, focused bool) string {
		if focused {
			return on("▸ "+label) + "\n"
		}
		return off("  "+label) + "\n"
	}
	failure := errors.New("boom")

	// Upgrade.
	same("upgrade running", RenderUpgrade(nil, nil, nil, true, true, 0, 0),
		title("Upgrade Tools")+"\n\n"+warn("⠋  Upgrading tools...")+"\n\n"+help("Please wait..."))
	same("upgrade checking", RenderUpgrade(nil, nil, nil, false, false, 0, 0),
		title("Upgrade Tools")+"\n\n"+warn("⠋  Checking for updates...")+"\n\n"+help("Fetching latest version info..."))
	same("upgrade error", RenderUpgrade(nil, nil, failure, false, true, 0, 0),
		title("Upgrade Tools")+"\n\n"+bad("✗ Upgrade failed: boom")+"\n\n"+help(s2ReturnKeys))
	same("upgrade ready", RenderUpgrade([]update.UpdateResult{
		s2Tool("a", "1", "2", update.UpdateAvailable),
		s2Tool("b", "1", "1", update.UpToDate),
		s2Tool("c", "", "", update.NotInstalled),
		s2Tool("d", "", "", update.DevBuild),
		s2Tool("e", "", "", update.CheckFailed),
	}, nil, nil, false, true, 0, 0), title("Upgrade Tools")+"\n\n"+
		"  "+warn("↑")+"  a  "+sub("1")+" → "+ok("2")+"\n"+
		"  "+on("b")+"  "+ok("✓ up to date")+"  "+sub("1")+"\n"+
		"  "+sub("c  "+sub("(not installed)"))+"\n"+
		"  "+sub("d  "+sub("(dev build — skip)"))+"\n"+
		"  "+sub("e  "+sub("(unknown)"))+"\n\n"+
		heading("Press enter to upgrade all")+"\n\n"+help("enter: upgrade • esc: back • q: quit"))
	same("upgrade nothing to do", RenderUpgrade(nil, nil, nil, false, true, 0, 0),
		title("Upgrade Tools")+"\n\n\n"+ok("✓ All tools are up to date")+"\n\n"+help("esc: back • q: quit"))
	report := &upgrade.UpgradeReport{
		BackupWarning: "w",
		Results: []upgrade.ToolUpgradeResult{
			{ToolName: "a", OldVersion: "1", NewVersion: "2", Status: upgrade.UpgradeSucceeded},
			{ToolName: "b", Status: upgrade.UpgradeFailed, Err: failure},
			{ToolName: "c", Status: upgrade.UpgradeSkipped, ManualHint: "hint"},
		},
	}
	same("upgrade report", RenderUpgrade(nil, report, nil, false, true, 0, 0), title("Upgrade Tools")+"\n\n"+
		"  "+ok("✓")+"  a  "+sub("1")+" → "+ok("2")+"\n"+
		"  "+bad("✗")+"  "+bad("b")+"\n     "+sub("boom")+"\n"+
		"  "+sub("-")+"  "+sub("c  "+sub("(skipped)"))+"\n     "+sub("hint")+"\n\n"+
		heading("Summary: ")+ok("1 upgraded")+"  "+bad("1 failed")+"  "+sub("1 skipped")+"\n"+
		warn("⚠ Backup warning: w")+"\n\n"+help(s2ReturnKeys))
	same("upgrade empty report", RenderUpgrade(nil, &upgrade.UpgradeReport{}, nil, false, true, 0, 0),
		title("Upgrade Tools")+"\n\n  "+ok("✓ All tools are up to date")+"\n\n"+help(s2ReturnKeys))

	// Upgrade + Sync.
	same("upgrade-sync syncing", RenderUpgradeSync(nil, report, nil, nil, nil, true, true, 0, 0), title("Upgrade + Sync")+"\n\n"+
		ok("✓ Upgrade complete")+"\n\n"+warn("⠋  Syncing configurations...")+"\n\n"+help("Please wait..."))
	same("upgrade-sync syncing after error", RenderUpgradeSync(nil, nil, nil, failure, nil, true, true, 0, 0), title("Upgrade + Sync")+"\n\n"+
		bad("✗ Upgrade failed")+"\n\n"+warn("⠋  Syncing configurations...")+"\n\n"+help("Please wait..."))
	same("upgrade-sync waiting", RenderUpgradeSync(nil, nil, nil, nil, nil, false, false, 0, 0), title("Upgrade + Sync")+"\n\n"+
		warn("⠋  Checking for updates...")+"\n\n"+help("Waiting for version check to complete..."))
	same("upgrade-sync confirm", RenderUpgradeSync([]update.UpdateResult{s2Tool("a", "1", "2", update.UpdateAvailable)}, nil, nil, nil, nil, false, true, 0, 0),
		title("Upgrade + Sync")+"\n\n"+off("This will perform two operations in sequence:")+"\n\n"+
			"  "+warn("1.")+" "+heading("Upgrade tools")+"\n     "+sub("Updates lsh and engram to latest versions")+"\n\n"+
			"  "+warn("2.")+" "+heading("Sync configurations")+"\n     "+sub("Re-applies dotfile configs to all detected agents")+"\n\n"+
			warn("Updates available — tools will be upgraded")+"\n\n"+
			heading("Press enter to begin")+"\n\n"+help("enter: confirm • esc: back • q: quit"))
	same("upgrade-sync confirm current", RenderUpgradeSync([]update.UpdateResult{s2Tool("a", "1", "1", update.UpToDate)}, nil, nil, nil, nil, false, true, 0, 0),
		title("Upgrade + Sync")+"\n\n"+off("This will perform two operations in sequence:")+"\n\n"+
			"  "+warn("1.")+" "+heading("Upgrade tools")+"\n     "+sub("Updates lsh and engram to latest versions")+"\n\n"+
			"  "+warn("2.")+" "+heading("Sync configurations")+"\n     "+sub("Re-applies dotfile configs to all detected agents")+"\n\n"+
			sub("All tools are already up to date (sync will still run)")+"\n\n"+
			heading("Press enter to begin")+"\n\n"+help("enter: confirm • esc: back • q: quit"))
	same("upgrade-sync result", RenderUpgradeSync(nil, report, []string{"/f"}, nil, nil, false, true, 0, 0), title("Upgrade + Sync")+"\n\n"+
		heading("Upgrade Results")+"\n\n"+
		"  "+ok("✓")+"  a  "+sub("1")+" → "+ok("2")+"\n"+
		"  "+bad("✗")+"  "+bad("b")+"\n     "+sub("boom")+"\n"+
		"  "+sub("-")+"  "+sub("c (skipped)")+"\n     "+sub("hint")+"\n"+
		"  "+ok("1 upgraded")+"  "+bad("1 failed")+"  "+sub("1 skipped")+"\n"+
		"  "+warn("⚠ w")+"\n\n"+
		heading("Sync Results")+"\n\n"+
		"  "+ok("✓")+"  "+heading("1 file(s)")+" synchronized\n"+sub("  - /f")+"\n\n\n"+help(s2ReturnKeys))
	same("upgrade-sync failed result", RenderUpgradeSync(nil, nil, nil, failure, failure, false, true, 0, 0), title("Upgrade + Sync")+"\n\n"+
		heading("Upgrade Results")+"\n\n"+bad("✗ Upgrade failed: boom")+"\n\n"+
		heading("Sync Results")+"\n\n  "+bad("✗ Sync failed: boom")+"\n\n"+help(s2ReturnKeys))
	same("upgrade-sync empty result", RenderUpgradeSync(nil, &upgrade.UpgradeReport{}, nil, nil, nil, false, true, 0, 0), title("Upgrade + Sync")+"\n\n"+
		heading("Upgrade Results")+"\n\n  "+ok("✓ All tools are up to date")+"\n\n"+
		heading("Sync Results")+"\n\n  "+sub("No files needed updating")+"\n\n"+help(s2ReturnKeys))

	// Sync.
	same("sync running", RenderSync(nil, nil, true, false, 0),
		title("Sync Configurations")+"\n\n"+warn("⠋  Syncing configurations...")+"\n\n"+help("Please wait..."))
	same("sync confirm", RenderSync(nil, nil, false, false, 0), title("Sync Configurations")+"\n\n"+
		off("Sync will re-apply your dotfile configurations")+"\n"+off("to all detected AI agents on this machine.")+"\n\n"+
		sub("This operation:")+"\n"+sub("  • Reads your current agent selections")+"\n"+
		sub("  • Re-writes agent config files from templates")+"\n"+sub("  • Does not modify your global dotfiles")+"\n\n"+
		heading("Press enter to sync")+"\n\n"+help("enter: confirm • esc: back • q: quit"))
	same("sync failed", RenderSync(nil, failure, false, true, 0), title("Sync Configurations")+"\n\n"+
		bad("✗ Sync failed")+"\n\n"+sub("boom")+"\n\n"+help("Check your configuration and try again.")+"\n\n"+help(s2ReturnKeys))
	same("sync files", RenderSync([]string{"/f"}, nil, false, true, 0, []string{"act"}), title("Sync Configurations")+"\n\n"+
		ok("✓ Sync complete")+"\n\n"+heading("1 file(s)")+" "+off("synchronized")+"\n"+sub("  - /f")+"\n\n\n"+help(s2ReturnKeys)+
		"\n\n"+warn("Manual actions required:")+"\n- act")
	same("sync nothing", RenderSync(nil, nil, false, true, 0), title("Sync Configurations")+"\n\n"+
		ok("✓ Sync complete")+"\n\n"+sub("No agents detected or no files needed updating.")+"\n\n"+help(s2ReturnKeys))
	sixteen := make([]string, 16)
	overflow := RenderSync(sixteen, nil, false, true, 0)
	if !strings.Contains(overflow, sub("  ...and 1 more")+"\n") {
		t.Errorf("overflow row styling mismatch: %q", overflow)
	}

	// Update prompt.
	same("update prompt checking", RenderUpdatePrompt(nil, 0, 0, false),
		title("Update Available")+"\n\n"+warn("⠋  Checking for updates...")+"\n\n"+help("Please wait..."))
	same("update prompt current", RenderUpdatePrompt(nil, 0, 0, true),
		title("Update Available")+"\n\n"+ok("✓ All tools are up to date")+"\n\n"+help("c / enter: continue • q: quit"))
	withURL := s2Tool("a", "1", "2", update.UpdateAvailable)
	withURL.ReleaseURL = "https://example.invalid/r"
	same("update prompt", RenderUpdatePrompt([]update.UpdateResult{withURL}, 2, 0, true), styles.FrameStyle.Render(
		title("Update Available")+"\n\n"+heading("New versions available:")+"\n\n"+
			"  "+warn("↑")+"  a  "+sub("1")+" → "+ok("2")+"\n\n"+
			sub("Release notes: https://example.invalid/r")+"\n\n"+
			option("Update now", false)+option("View changes", false)+option("Keep current version", true)+"\n"+
			help("↑/↓: move • enter: confirm (default: keep) • u: update • v: view changes • c: keep • q: quit")))

	// Uninstall.
	modes := RenderUninstallMode(2)
	same("uninstall modes", modes, title("Uninstall Mode Selection")+"\n\n"+sub("Choose how you want to uninstall lsh:")+"\n\n"+
		off("  Partial Uninstall")+"\n"+sub("  Select specific agents and components to remove")+"\n\n"+
		off("  Full Uninstall")+"\n"+sub("  Remove all lsh managed configuration from all agents")+"\n\n"+
		on("▸ Full Uninstall & Remove Binary")+"\n"+sub("  Remove all configuration AND delete the lsh binary itself")+"\n"+
		bad("  ⚠ WARNING: This cannot be undone without reinstalling")+"\n\n"+
		off("  Full Uninstall + Clean Install")+"\n"+sub("  Remove all configuration, then re-sync all managed assets from scratch")+"\n\n"+
		option("Back", false)+"\n"+help(s2ListKeys))

	agents := catalog.AllAgents()
	var agentRows strings.Builder
	for i, agent := range agents {
		if i == 0 {
			agentRows.WriteString(on("▸ "+off("[ ]")+" "+agent.Name) + "\n")
		} else {
			agentRows.WriteString(off("  "+off("[ ]")+" "+agent.Name) + "\n")
		}
	}
	agentHead := title("Uninstall Managed Configs") + "\n\n" + help("Use j/k to move, space to toggle, enter to continue.") + "\n\n" +
		sub("Select the agents whose lsh managed configuration should be removed.") + "\n\n"
	same("uninstall agents", RenderUninstall(nil, 0), agentHead+agentRows.String()+"\n"+
		sub("  Continue")+"\n"+option("Back", false)+"\n"+help("space: toggle • enter: confirm • esc: back"))
	if got := RenderUninstall(nil, len(agents)); !strings.Contains(got, "\n"+on("▸ "+sub("Continue")+" "+help("(select at least one agent)"))+"\n"+option("Back", false)) {
		t.Errorf("disabled Continue styling mismatch: %q", got)
	}
	if got := RenderUninstallComponents(nil, len(catalog.MVPComponents())); !strings.Contains(got, "\n"+on("▸ "+sub("Continue")+" "+help("(select at least one component)"))+"\n"+option("Back", false)) {
		t.Errorf("disabled component Continue styling mismatch: %q", got)
	}
	components := catalog.MVPComponents()
	var componentRows strings.Builder
	for i, component := range components {
		if i == 0 {
			componentRows.WriteString(off("  "+ok("[x]")+" "+component.Name) + "\n")
		} else {
			componentRows.WriteString(off("  "+off("[ ]")+" "+component.Name) + "\n")
		}
		componentRows.WriteString(sub("    "+component.Description) + "\n")
	}
	same("uninstall components", RenderUninstallComponents([]model.ComponentID{components[0].ID}, len(components)),
		title("Uninstall Managed Components")+"\n\n"+help("Use j/k to move, space to toggle, enter to continue.")+"\n\n"+
			sub("Select which lsh managed components should be removed from the selected agents.")+"\n\n"+
			componentRows.String()+"\n"+option("Continue", true)+option("Back", false)+"\n"+help("space: toggle • enter: continue • esc: back"))
	same("uninstall scope", RenderUninstallEngramScope(true, model.EngramUninstallScopeGlobal, 0),
		title("Uninstall Scope Selection")+"\n\n"+help("Use j/k to move, space to toggle/select, enter to continue.")+"\n\n"+
			sub("Select Engram cleanup scope:")+"\n"+
			on("▸ "+off("[ ]")+" Project-only cleanup")+"\n"+sub("    Delete only .engram/ in the current project")+"\n"+
			off("  "+ok("[x]")+" Global cleanup")+"\n"+sub("    Remove global Engram MCP/system prompt integration")+"\n\n"+
			option("Continue", false)+option("Back", false)+"\n"+help("space: toggle/select • enter: continue • esc: back"))

	const backupNote = "A backup snapshot will be created before any file is modified."
	workspace := warn("⚠ Workspace Assets Warning:") + "\n" + sub("  Removing Skills will delete workspace-scoped files like:") + "\n" +
		sub("  • .engram/ (persistent memory context)") + "\n" + sub("  • Skills directories") + "\n\n" +
		bad("  If you commit these deletions, ALL collaborators will lose this context!") + "\n\n"
	confirmTail := warn(backupNote) + "\n\n" + option("Uninstall", true) + option("Cancel", false) + "\n" + help(s2ListKeys)
	same("uninstall confirm running", RenderUninstallConfirm(model.UninstallModeFull, nil, nil, "", false, 0, true, 0),
		title("Confirm Uninstall")+"\n\n"+warn("⠋  Removing managed configuration...")+"\n\n"+help("Please wait..."))
	same("uninstall confirm empty", RenderUninstallConfirm(model.UninstallModePartial, nil, nil, "", false, 0, false, 0),
		title("Confirm Uninstall")+"\n\n"+warn("No agents selected.")+"\n\n"+help("enter: back • esc: back"))
	same("uninstall confirm partial", RenderUninstallConfirm(model.UninstallModePartial, []model.AgentID{"x"}, []model.ComponentID{model.ComponentEngram, model.ComponentSkills}, "", false, 0, false, 0),
		title("Confirm Uninstall")+"\n\n"+sub("Mode: Partial Uninstall")+"\n\n"+sub("Agents:")+"\n"+off("  • x")+"\n\n"+
			sub("Components:")+"\n"+off("  • Engram")+"\n"+off("  • Skills")+"\n\n"+
			sub("Engram cleanup scope:")+"\n"+off("  • Global")+"\n"+sub("  • Removes global Engram MCP/system prompt configuration")+"\n\n"+
			workspace+confirmTail)
	same("uninstall confirm full", RenderUninstallConfirm(model.UninstallModeFull, nil, nil, "", false, 0, false, 0),
		title("Confirm Uninstall")+"\n\n"+sub("Mode: Full Uninstall")+"\n\n"+
			off("This will remove all lsh managed configuration from all supported agents.")+"\n\n"+workspace+confirmTail)
	same("uninstall confirm full remove", RenderUninstallConfirm(model.UninstallModeFullRemove, nil, nil, "", false, 0, false, 0),
		title("Confirm Uninstall")+"\n\n"+bad("Mode: Full Uninstall & Remove Binary")+"\n\n"+
			off("This will remove all lsh managed configuration from all agents")+"\n"+bad("AND delete the lsh binary itself.")+"\n\n"+
			bad("⚠ WARNING: This action cannot be undone without reinstalling!")+"\n\n"+workspace+confirmTail)
	same("uninstall confirm clean", RenderUninstallConfirm(model.UninstallModeCleanInstall, nil, nil, "", false, 0, false, 0),
		title("Confirm Uninstall")+"\n\n"+ok("Mode: Full Uninstall + Clean Install")+"\n\n"+
			off("This will remove all lsh managed configuration from all agents")+"\n"+
			ok("and immediately re-sync all managed assets from scratch.")+"\n\n"+
			sub("Use this to fix broken configurations or reset to a clean state.")+"\n\n"+confirmTail)

	manifest := s2Manifest()
	label := manifest.DisplayLabel()
	same("uninstall failed", RenderUninstallResult(componentuninstall.Result{Manifest: manifest, ManualActions: []string{"act"}}, failure, model.UninstallModeFull, "", false, nil, nil),
		title("Uninstall Result")+"\n\n"+bad("✗ Uninstall failed")+"\n\n"+heading("Error:")+"\n"+bad("  boom")+"\n\n"+
			sub("Backup created before failure: ")+on(manifest.ID)+"\n"+sub(label)+
			"\n\n"+warn("Manual cleanup required:")+"\n"+off("  • act")+"\n\n"+help(s2ReturnKeys))
	done := componentuninstall.Result{
		Manifest:               manifest,
		ChangedFiles:           []string{"/engram"},
		AgentsRemovedFromState: []model.AgentID{"x"},
		ManualActions:          []string{"act"},
	}
	doneHead := title("Uninstall Result") + "\n\n" + ok("✓ Uninstall complete") + "\n\n" +
		sub("Backup: ") + on(manifest.ID) + "\n" + sub(label) + "\n\n" +
		off("Rewritten files: 1") + "\n" + off("Deleted files: 0") + "\n" + off("Deleted directories: 0") + "\n" +
		off("Updated state.json: x") + "\n\n" + warn("Manual cleanup required:") + "\n" + off("  • act") + "\n\n"
	same("uninstall done", RenderUninstallResult(done, nil, model.UninstallModeCleanInstall, model.EngramUninstallScopeProject, true, []string{"/f"}, nil),
		doneHead+off("Engram scope: Project-only (.engram/ removed from current workspace)")+"\n\n"+
			ok("✓ Clean install sync complete")+"\n"+off("Synced files: 1")+"\n\n"+help(s2ReturnKeys))
	same("uninstall done sync failed", RenderUninstallResult(done, nil, model.UninstallModeCleanInstall, "", false, nil, failure),
		doneHead+off("Engram scope: Global (MCP/system prompt integration removed)")+"\n\n"+
			bad("✗ Clean install sync failed")+"\n"+bad("  boom")+"\n\n"+warn("You can run 'lsh sync' manually to retry.")+"\n\n"+help(s2ReturnKeys))

	// Install review.
	same("review", RenderReview(planner.ReviewPayload{
		Agents:            []model.AgentID{"a"},
		UnsupportedAgents: []model.AgentID{"u"},
		Persona:           "p",
		Preset:            "q",
		Components:        []planner.ComponentAction{{ID: "c1"}, {ID: "c2"}},
		AddedDependencies: []model.ComponentID{"c2"},
		Skills:            []model.SkillID{"s"},
	}, 0, "mode"), title("Review and Confirm")+"\n\n"+
		"  "+heading("Agents")+"  "+off("a")+"\n"+"  "+heading("Persona")+"  "+off("p")+"\n"+"  "+heading("Preset")+"  "+off("q")+"\n"+
		"  "+heading("Receipt-Driven Development")+"  "+off("mode")+"\n\n"+
		heading("Components")+"\n"+"  "+off("c1")+" "+sub("selected")+"\n"+"  "+off("c2")+" "+warn("auto-dependency")+"\n"+
		heading("  Skills")+"\n"+"    "+sub("s")+"\n\n"+
		warn("Unsupported agents: u")+"\n\n"+option("Install", true)+option("Back", false)+"\n"+help("enter: install • esc: back"))

	// Review mode.
	modeHead := title("Receipt-Driven Development") + "\n\n" +
		sub("review runs a bounded review before delivery and records review evidence.") + "\n" +
		sub("Delivery remains governed by repository policy, including required checks and branch protection.") + "\n\n"
	same("review mode", RenderReviewMode(reviewtransaction.RDDModeStatus{Schema: "s", Global: reviewtransaction.RDDModeOn}, failure, 0),
		modeHead+heading("review is currently ENABLED globally.")+"\n"+sub("Individual clones can override this global setting.")+"\n\n"+
			"\n"+sub("Do you want to disable review globally?")+"\n\n"+
			bad("✗ Could not load or update review mode")+"\n\n"+bad("  boom")+"\n\n"+
			option("Disable globally", true)+option("Back", false)+"\n"+help(s2ListKeys))

	// Review store reset.
	const backKeys = "enter: back • esc: back"
	resetTitle := title("Reset Review Store") + "\n\n"
	same("reset survey failed", RenderReviewStoreResetConfirm(reviewtransaction.StoreResetReport{}, failure, 0),
		resetTitle+bad("✗ Could not read the review store")+"\n\n"+bad("  boom")+"\n\n"+option("Back", true)+"\n"+help(backKeys))
	same("reset empty", RenderReviewStoreResetConfirm(reviewtransaction.StoreResetReport{StoreRoot: "/s"}, nil, 0),
		resetTitle+heading("Store: ")+on("/s")+"\n\n"+ok("This clone holds no review lineage state. Nothing to remove.")+"\n\n"+
			option("Back", true)+"\n"+help(backKeys))
	ready := s2ResetReport()
	body := resetTitle + heading("Store: ") + on(ready.StoreRoot) + "\n\n" + heading("Would remove:") + "\n" +
		off("  lineages                             12 files      2.0 KB") + "\n" +
		off("  snapshots                             3 files       500 B") + "\n" +
		sub("  total                                         2.5 KB") + "\n\n" +
		heading("Preserved:") + "\n" + sub("  mode.json                             120 B  kill switch") + "\n\n"
	same("reset ready", RenderReviewStoreResetConfirm(ready, nil, 1), body+
		warn("Permanently delete 2.5 KB of review state for this clone?")+"\n"+
		warn("This action cannot be undone. Nothing is copied aside.")+"\n\n"+
		option("Delete permanently", false)+option("Cancel", true)+"\n"+help(s2ListKeys))
	ready.InFlight = []reviewtransaction.StoreResetLineage{{LineageID: "L", State: "open"}}
	same("reset open", RenderReviewStoreResetConfirm(ready, nil, 0), body+
		warn("1 review(s) have not reached a terminal state:")+"\n"+warn("  L (open)")+"\n\n"+
		off("Finish or abandon them first. To remove them anyway, run:")+"\n"+
		on("  lsh review store-reset --cwd /work/repo --confirm --include-in-flight")+"\n\n"+
		option("Back", true)+"\n"+help(backKeys))

	const menuKeys = "enter: back to menu • esc: back"
	same("reset done", RenderReviewStoreResetResult(reviewtransaction.StoreResetReport{RemovedFiles: 1, RemovedBytes: 2}, nil),
		resetTitle+ok("✓ Review store reset")+"\n\n"+off("Freed 2 B across 1 file(s).")+"\n"+
			sub("The receipt-driven-development kill switch was not changed.")+"\n\n"+help(menuKeys))
	same("reset nothing", RenderReviewStoreResetResult(reviewtransaction.StoreResetReport{}, failure),
		resetTitle+bad("✗ Nothing was removed")+"\n\n"+bad("  boom")+"\n\n"+help(menuKeys))
	same("reset partial", RenderReviewStoreResetResult(reviewtransaction.StoreResetReport{
		RemovedFiles: 1,
		RemovedBytes: 2,
		Removable:    []reviewtransaction.StoreResetEntry{{Name: "n", Skipped: "why"}},
		Residue:      "/r",
		UnrestoredAdminDirs: []reviewtransaction.StoreResetUnrestoredAdminDir{
			{Original: "/o", Staged: "/st"},
		},
	}, failure), resetTitle+warn("⚠ Partially removed")+"\n\n"+off("Freed 2 B across 1 file(s).")+"\n\n"+
		heading("Not removed:")+"\n"+bad("  n: why")+"\n\n"+
		warn("Staging directory left behind: /r")+"\n"+sub("Those bytes are not reclaimed until it is deleted.")+"\n\n"+
		bad("Worktree registrations moved aside and not put back:")+"\n"+bad("  /o")+"\n"+sub("    now at /st")+"\n"+
		sub("Move each one back before using those candidate views again.")+"\n\n"+help(menuKeys))
}
