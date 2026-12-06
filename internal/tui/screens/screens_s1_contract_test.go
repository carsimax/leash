package screens

// Characterization tests for unit S1 of this package (shared row helpers,
// welcome, detection, install plan, installing, complete, Claude model picker
// and backup screens). Expected strings are complete screens with terminal
// styling removed, except in the style attribution test, which forces colour
// output. See docs/specs/go/tui-screens-s1.md.

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"github.com/gentleman-programming/gentle-ai/v5/internal/backup"
	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
	"github.com/gentleman-programming/gentle-ai/v5/internal/tui/styles"
	"github.com/gentleman-programming/gentle-ai/v5/internal/update"
	"github.com/muesli/termenv"
)

var s1EscapeSequence = regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]")

func s1Text(view string) string {
	return s1EscapeSequence.ReplaceAllString(view, "")
}

func s1Screen(rows ...string) string {
	return strings.Join(rows, "\n")
}

func s1Expect(t *testing.T, got, want string) {
	t.Helper()
	if plain := s1Text(got); plain != want {
		t.Fatalf("screen mismatch\n got: %q\nwant: %q\n--- got ---\n%s\n--- want ---\n%s", plain, want, plain, want)
	}
}

// s1Boxed draws the double-line box around rows. inner is the width of the
// text area; zero means the widest row.
func s1Boxed(inner int, rows ...string) string {
	for _, row := range rows {
		if n := utf8.RuneCountInString(row); n > inner {
			inner = n
		}
	}
	bar := strings.Repeat("═", inner+4)
	blank := "║" + strings.Repeat(" ", inner+4) + "║"
	out := []string{"╔" + bar + "╗", blank}
	for _, row := range rows {
		out = append(out, "║  "+row+strings.Repeat(" ", inner-utf8.RuneCountInString(row))+"  ║")
	}
	out = append(out, blank, "╚"+bar+"╝")
	return strings.Join(out, "\n")
}

// s1ForceColor makes styles emit escape sequences for the rest of the test.
func s1ForceColor(t *testing.T) {
	t.Helper()
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })
}

const (
	s1WelcomeKeys = "j/k: navigate • enter: select • q: quit"
	s1ListKeys    = "j/k: navigate • enter: select • esc: back"
)

func s1MenuRows(cursor int, upgradeLabel string) []string {
	labels := []string{
		"Start installation", upgradeLabel, "Sync configs", "Upgrade + Sync", "Configure models",
		"Manage backups", "Reset review store", "Receipt-Driven Development", "Managed uninstall", "Quit",
	}
	rows := make([]string, 0, len(labels))
	for i, label := range labels {
		prefix := "  "
		if i == cursor {
			prefix = "▸ "
		}
		rows = append(rows, prefix+label)
	}
	return rows
}

func TestS1ContractRowHelpers(t *testing.T) {
	if got := renderOptions(nil, 0); got != "" {
		t.Errorf("renderOptions(nil) = %q, want empty", got)
	}
	s1Expect(t, renderOptions([]string{"One", "Two", "Three"}, 1), "  One\n▸ Two\n  Three\n")
	s1Expect(t, renderOptions([]string{"One", "Two"}, -1), "  One\n  Two\n")
	s1Expect(t, renderOptions([]string{"One", "Two"}, 2), "  One\n  Two\n")

	s1Expect(t, renderCheckbox("Label", false, false), "  [ ] Label\n")
	s1Expect(t, renderCheckbox("Label", true, false), "  [x] Label\n")
	s1Expect(t, renderCheckbox("Label", false, true), "▸ [ ] Label\n")
	s1Expect(t, renderCheckbox("Label", true, true), "▸ [x] Label\n")
	s1Expect(t, renderCheckbox("", true, false), "  [x] \n")
}

func TestS1ContractOperationRunning(t *testing.T) {
	s1Expect(t, RenderOperationRunning("Restoring Backup", "Copying files...", 3),
		s1Screen("Restoring Backup", "", "⠸  Copying files...", "", "Please wait..."))
	s1Expect(t, RenderOperationRunning("", "", 10), s1Screen("", "", "⠋  ", "", "Please wait..."))
}

func TestS1ContractWelcomeOptions(t *testing.T) {
	available := []update.UpdateResult{{Status: update.UpToDate}, {Status: update.UpdateAvailable}}
	current := []update.UpdateResult{{Status: update.UpToDate}, {Status: update.CheckFailed}}
	cases := []struct {
		name    string
		results []update.UpdateResult
		done    bool
		upgrade string
	}{
		{"check pending", available, false, "Upgrade tools"},
		{"check pending without results", nil, false, "Upgrade tools"},
		{"updates available", available, true, "Upgrade tools ★"},
		{"nothing to update", current, true, "Upgrade tools (up to date)"},
		{"no results", nil, true, "Upgrade tools (up to date)"},
	}
	for _, tc := range cases {
		want := []string{
			"Start installation", tc.upgrade, "Sync configs", "Upgrade + Sync", "Configure models",
			"Manage backups", "Reset review store", "Receipt-Driven Development", "Managed uninstall", "Quit",
		}
		if got := WelcomeOptions(tc.results, tc.done); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: WelcomeOptions = %q, want %q", tc.name, got, want)
		}
	}
}

func TestS1ContractWelcomeFullView(t *testing.T) {
	rows := append([]string{"v1.2.3", "Menu"}, s1MenuRows(0, "Upgrade tools")...)
	rows = append(rows, s1WelcomeKeys)
	s1Expect(t, RenderWelcome(0, "1.2.3", "", nil, false), s1Boxed(0, rows...))
	s1Expect(t, RenderWelcomeWithWidth(0, "1.2.3", "", nil, false, 0), s1Boxed(0, rows...))
	s1Expect(t, RenderWelcomeWithViewport(0, "1.2.3", "", nil, false, -4, -1), s1Boxed(0, rows...))
	// Seventeen rows is exactly the height of the framed menu.
	s1Expect(t, RenderWelcomeWithViewport(0, "1.2.3", "", nil, false, 45, 17), s1Boxed(0, rows...))

	available := []update.UpdateResult{{Status: update.UpdateAvailable}}
	withBanner := append([]string{"dev", "engram 1.0.0 → 1.2.0", "run the upgrade", "Menu"}, s1MenuRows(9, "Upgrade tools ★")...)
	withBanner = append(withBanner, s1WelcomeKeys)
	s1Expect(t, RenderWelcomeWithWidth(9, "dev", "engram 1.0.0 → 1.2.0\nrun the upgrade", available, true, 80), s1Boxed(74, withBanner...))

	// The banner wraps to the text area of the frame (width minus six).
	wrapped := append([]string{"v2", "Updates are available for engram and", "codegraph", "Menu"}, s1MenuRows(-1, "Upgrade tools (up to date)")...)
	wrapped = append(wrapped, s1WelcomeKeys)
	s1Expect(t, RenderWelcomeWithViewport(-1, "2", "Updates are available for engram and codegraph", nil, true, 45, 0), s1Boxed(39, wrapped...))
}

func TestS1ContractWelcomeFrameWrapsLongRows(t *testing.T) {
	// Rows wider than the text area (width minus six) are wrapped by the frame.
	s1Expect(t, RenderWelcomeWithViewport(7, "1.2.3", "A banner that is long enough to wrap", nil, false, 30, 0), s1Boxed(24,
		"v1.2.3",
		"A banner that is long",
		"enough to wrap",
		"Menu",
		"  Start installation",
		"  Upgrade tools",
		"  Sync configs",
		"  Upgrade + Sync",
		"  Configure models",
		"  Manage backups",
		"  Reset review store",
		"▸ Receipt-Driven",
		"Development",
		"  Managed uninstall",
		"  Quit",
		"j/k: navigate • enter:",
		"select • q: quit",
	))
}

func TestS1ContractWelcomeCompactView(t *testing.T) {
	// One row too short for the frame: the bare menu, without version or banner.
	plain := append([]string{"Menu"}, s1MenuRows(2, "Upgrade tools")...)
	plain = append(plain, s1WelcomeKeys)
	s1Expect(t, RenderWelcomeWithViewport(2, "1.2.3", "a banner", nil, false, 45, 16), s1Screen(plain...))
	s1Expect(t, RenderWelcomeWithViewport(2, "1.2.3", "a banner", nil, false, 0, 12), s1Screen(plain...))

	// Narrow: every row wraps on its own; a wrapped row loses its indent and
	// the wrapped key hints are padded to their widest row.
	s1Expect(t, RenderWelcomeWithViewport(7, "1.2.3", "", nil, false, 20, 16), s1Screen(
		"Menu",
		"  Start installation",
		"  Upgrade tools",
		"  Sync configs",
		"  Upgrade + Sync",
		"  Configure models",
		"  Manage backups",
		"  Reset review store",
		"▸ Receipt-Driven",
		"Development",
		"  Managed uninstall",
		"  Quit",
		"j/k: navigate •   ",
		"enter: select • q:",
		"quit              ",
	))
	s1Expect(t, RenderWelcomeWithViewport(0, "1.2.3", "", nil, false, 20, 15), s1Screen(
		"Menu",
		"▸ Start installation",
		"  Upgrade tools",
		"  Sync configs",
		"  Upgrade + Sync",
		"  Configure models",
		"  Manage backups",
		"  Reset review store",
		"Receipt-Driven",
		"Development",
		"  Managed uninstall",
		"  Quit",
		"j/k: navigate •   ",
		"enter: select • q:",
		"quit              ",
	))
}

func TestS1ContractWelcomeMinimumView(t *testing.T) {
	view := func(width, height int) string {
		return RenderWelcomeWithViewport(0, "1.2.3", "banner", nil, false, width, height)
	}
	s1Expect(t, view(0, 11), s1Screen("Start installation", s1WelcomeKeys))
	s1Expect(t, view(0, 2), s1Screen("Start installation", s1WelcomeKeys))
	s1Expect(t, view(0, 1), "Start installation")
	s1Expect(t, view(20, 14), s1Screen("Start installation", "j/k: navigate •   ", "enter: select • q:", "quit              "))
	s1Expect(t, view(20, 4), s1Screen("Start installation", "j/k: navigate •   ", "enter: select • q:", "quit              "))
	s1Expect(t, view(20, 3), s1Screen("Start installation", "j/k, enter, q"))
	s1Expect(t, view(20, 1), "Start installation")
	s1Expect(t, view(17, 2), s1Screen("Go", "j/k, enter, q"))
	s1Expect(t, view(12, 2), s1Screen("Go", "q"))
	s1Expect(t, view(10, 6), s1Screen("Go", "j/k:      ", "navigate •", "enter:    ", "select •  ", "q: quit   "))
	s1Expect(t, view(10, 5), s1Screen("Go", "q"))
	// Two columns or fewer never try the frame.
	s1Expect(t, view(2, 2), s1Screen("Go", "q"))
	s1Expect(t, view(2, 17), s1Screen("Go", "q"))
	// Enough rows for the hard-wrapped key hints: eighteen rows in all.
	s1Expect(t, view(2, 18), s1Screen("Go", "j/", "k:", "na", "vi", "ga", "te", "• ", "en", "te", "r:", "se", "le", "ct", "• ", "q:", "qu", "it"))
	s1Expect(t, view(1, 2), s1Screen(">", "q"))
	s1Expect(t, view(1, 1), ">")
}

func TestS1ContractWelcomeBannerWrap(t *testing.T) {
	cases := []struct {
		text  string
		width int
		want  string
	}{
		{"short", 0, "short"},
		{"one two three", -3, "one two three"},
		{"one two three", 13, "one two three"},
		{"one two three", 12, "one two\nthree"},
		{"one two three", 3, "one\ntwo\nthr\nee"},
		{"  padded   words  here ", 9, "padded\nwords\nhere"},
		{"  kept as is ", 13, "  kept as is "},
		{"first line here\n\nsecond", 10, "first line\nhere\n\nsecond"},
		{"abcdefghij tail", 4, "abcd\nefgh\nij\ntail"},
		{"ab 你好世界 cd", 4, "ab\n你好\n世界\ncd"},
		{"x 你好", 1, "x\n你\n好"},
	}
	for _, tc := range cases {
		if got := wrapWelcomeBanner(tc.text, tc.width); got != tc.want {
			t.Errorf("wrapWelcomeBanner(%q, %d) = %q, want %q", tc.text, tc.width, got, tc.want)
		}
	}
}

func TestS1ContractPlainLineWrap(t *testing.T) {
	cases := []struct {
		line  string
		width int
		want  []string
	}{
		{"", 5, []string{""}},
		{"fits", 4, []string{"fits"}},
		{"a b", 2, []string{"a", "b"}},
		{"aa bb cc", 5, []string{"aa bb", "cc"}},
		{"      ", 2, []string{""}},
		{"longword x", 4, []string{"long", "word", "x"}},
		{"x longword", 4, []string{"x", "long", "word"}},
	}
	for _, tc := range cases {
		if got := wrapPlainLine(tc.line, tc.width); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("wrapPlainLine(%q, %d) = %q, want %q", tc.line, tc.width, got, tc.want)
		}
	}
}

func TestS1ContractDetectionOptions(t *testing.T) {
	if got := strings.Join(DetectionOptions(), "|"); got != "Continue|Back" {
		t.Fatalf("DetectionOptions() = %q", got)
	}
	if got := strings.Join(DependencyTreeOptions(), "|"); got != "Continue|Back" {
		t.Fatalf("DependencyTreeOptions() = %q", got)
	}
}

func TestS1ContractDetectionScreen(t *testing.T) {
	s1Expect(t, RenderDetection(system.DetectionResult{}, 0), s1Screen(
		"System Detection",
		"",
		"  OS   ()",
		"  Shell  .",
		"  Supported  No",
		"",
		"▸ Continue",
		"  Back",
		"",
		s1ListKeys,
	))

	result := system.DetectionResult{
		System: system.SystemInfo{OS: "darwin", Arch: "arm64", Shell: "/bin/zsh", Supported: true},
		Tools: map[string]system.ToolStatus{
			"node": {Name: "ignored-name", Installed: false},
			"git":  {Installed: true},
			"brew": {Installed: true},
		},
		Configs: []system.ConfigState{
			{Agent: "claude-code", Exists: true},
			{Agent: "other", Exists: false},
		},
		Dependencies: system.DependencyReport{
			Dependencies: []system.Dependency{
				{Name: "git", Required: true, Installed: true, Version: "2.44.0"},
				{Name: "curl", Required: true, Installed: true},
				{Name: "go", Required: true},
				{Name: "node", Version: "ignored"},
				{Name: "npm", Installed: true, Version: "10.1.0"},
			},
			MissingRequired: []string{"go", "tar"},
			MissingOptional: []string{"node"},
		},
	}
	s1Expect(t, RenderDetection(result, 1), s1Screen(
		"System Detection",
		"",
		"  OS  darwin (arm64)",
		"  Shell  zsh",
		"  Supported  Yes",
		"",
		"Tools",
		"  brew: found",
		"  git: found",
		"  node: not found",
		"",
		"Dependencies",
		"  git: 2.44.0",
		"  curl: found",
		"  go: NOT FOUND (required)",
		"  node: not found (optional)",
		"  npm: 10.1.0 (optional)",
		"",
		"Missing required: go, tar",
		"",
		"Detected Configs",
		"  claude-code: present",
		"  other: missing",
		"",
		"  Continue",
		"▸ Back",
		"",
		s1ListKeys,
	))

	// Missing-required names are shown only under a dependency list.
	bare := system.DetectionResult{
		System:       system.SystemInfo{OS: "linux", Arch: "amd64", Shell: "fish"},
		Dependencies: system.DependencyReport{MissingRequired: []string{"go"}},
	}
	s1Expect(t, RenderDetection(bare, 2), s1Screen(
		"System Detection",
		"",
		"  OS  linux (amd64)",
		"  Shell  fish",
		"  Supported  No",
		"",
		"  Continue",
		"  Back",
		"",
		s1ListKeys,
	))

	onlyDeps := system.DetectionResult{
		System:       system.SystemInfo{OS: "darwin", Arch: "arm64", Shell: "/bin/zsh", Supported: true},
		Dependencies: system.DependencyReport{Dependencies: []system.Dependency{{Name: "git", Required: true, Installed: true}}},
	}
	s1Expect(t, RenderDetection(onlyDeps, 0), s1Screen(
		"System Detection",
		"",
		"  OS  darwin (arm64)",
		"  Shell  zsh",
		"  Supported  Yes",
		"",
		"Dependencies",
		"  git: found",
		"",
		"▸ Continue",
		"  Back",
		"",
		s1ListKeys,
	))
}

func TestS1ContractDependencyTreeScreen(t *testing.T) {
	s1Expect(t, RenderDependencyTree(planner.ResolvedPlan{AddedDependencies: []model.ComponentID{model.ComponentEngram}}, model.Selection{}, 0), s1Screen(
		"Install Plan",
		"",
		"No components selected yet.",
		"",
		"",
		"▸ Continue",
		"  Back",
		"",
		s1ListKeys,
	))

	descriptions := map[model.ComponentID]string{}
	for _, component := range catalog.MVPComponents() {
		descriptions[component.ID] = component.Description
	}
	plan := planner.ResolvedPlan{
		OrderedComponents: []model.ComponentID{model.ComponentEngram, "custom-component", model.ComponentSkills},
		AddedDependencies: []model.ComponentID{model.ComponentEngram, "not-in-plan"},
	}
	s1Expect(t, RenderDependencyTree(plan, model.Selection{}, 1), s1Screen(
		"Install Plan",
		"",
		"Components to install",
		"  1. engram auto-dependency",
		"     "+descriptions[model.ComponentEngram],
		"  2. custom-component included",
		"  3. skills included",
		"     "+descriptions[model.ComponentSkills],
		"",
		"  Continue",
		"▸ Back",
		"",
		s1ListKeys,
	))
}

func TestS1ContractInstallingProgressBar(t *testing.T) {
	cases := []struct {
		percent int
		filled  int
		label   string
	}{
		{-20, 0, "-20%"},
		{0, 0, "0%"},
		{3, 0, "3%"},
		{4, 1, "4%"},
		{50, 15, "50%"},
		{99, 29, "99%"},
		{100, 30, "100%"},
		{250, 30, "250%"},
	}
	for _, tc := range cases {
		want := "Installing\n\n" + strings.Repeat("█", tc.filled) + strings.Repeat("░", 30-tc.filled) + " " + tc.label + "\n\n"
		s1Expect(t, RenderInstalling(InstallProgress{Percent: tc.percent}, "⠋"), want)
	}
}

func TestS1ContractInstallingScreen(t *testing.T) {
	bar := strings.Repeat("█", 12) + strings.Repeat("░", 18) + " 40%"
	progress := InstallProgress{
		Percent:     40,
		CurrentStep: "component:engram",
		Items: []ProgressItem{
			{Label: "prepare", Status: "succeeded"},
			{Label: "engram", Status: "running"},
			{Label: "skills", Status: "pending"},
			{Label: "persona", Status: ""},
			{Label: "permissions", Status: "skipped"},
			{Label: "theme", Status: "failed"},
			{Label: "hooks", Status: "rolled-back"},
		},
		Logs:   []string{"one", "two", "three\nthree-b", "four", "five", "six"},
		Failed: true,
	}
	s1Expect(t, RenderInstalling(progress, "⠹"), s1Screen(
		"Installing",
		"",
		bar,
		"Current: component:engram",
		"",
		"  ✓ prepare",
		"  ⠹ engram",
		"  · skills",
		"  · persona",
		"  − permissions (skipped)",
		"  ✗ theme",
		"  ↶ hooks (rolled back)",
		"",
		"Logs",
		"  two",
		"  three",
		"  three-b",
		"  four",
		"  five",
		"  six",
		"",
	))
	if progress.Items[4].Label != "permissions" {
		t.Fatalf("RenderInstalling changed the caller's items: %q", progress.Items[4].Label)
	}

	full := strings.Repeat("█", 30) + " 100%"
	done := InstallProgress{Percent: 100, Done: true, Items: []ProgressItem{
		{Label: "a", Status: "succeeded"}, {Label: "b", Status: "succeeded"},
	}}
	s1Expect(t, RenderInstalling(done, ""), s1Screen(
		"Installing", "", full, "", "  ✓ a", "  ✓ b", "",
		"All 2 steps completed successfully.", "Press Enter to continue.", ""))

	done.Items = append(done.Items, ProgressItem{Label: "c", Status: "failed"}, ProgressItem{Label: "d", Status: "skipped"})
	done.Failed = true
	s1Expect(t, RenderInstalling(done, ""), s1Screen(
		"Installing", "", full, "", "  ✓ a", "  ✓ b", "  ✗ c", "  − d (skipped)", "",
		"Completed with errors: 2 succeeded, 1 failed", "Press Enter to continue.", ""))

	s1Expect(t, RenderInstalling(InstallProgress{Percent: 100, Done: true}, ""), s1Screen(
		"Installing", "", full, "", "",
		"All 0 steps completed successfully.", "Press Enter to continue.", ""))
}

func TestS1ContractInstallingSkippedSummaryRunsIntoKeyHint(t *testing.T) {
	done := InstallProgress{Percent: 100, Done: true, Items: []ProgressItem{
		{Label: "a", Status: "succeeded"}, {Label: "b", Status: "skipped"},
	}}
	summary := "Completed: 1 succeeded, 1 skipped"
	s1Expect(t, RenderInstalling(done, ""), s1Screen(
		"Installing", "", strings.Repeat("█", 30)+" 100%", "", "  ✓ a", "  − b (skipped)", "",
		summary,
		strings.Repeat(" ", len(summary))+"Press Enter to continue.",
		""))
}

func TestS1ContractCompleteSuccess(t *testing.T) {
	tail := []string{
		"Next steps",
		"  1. Set your API keys",
		"  2. Run your selected agent",
		"  3. Describe a change; ODD keeps small work small",
		"",
		"Press Enter to exit.",
	}
	s1Expect(t, RenderComplete(CompletePayload{RollbackPerformed: true}), s1Screen(append([]string{
		"Done! Your AI agents are ready.",
		"",
		"  Configured agents  0",
		"  Installed components  0",
		"",
	}, tail...)...))

	payload := CompletePayload{
		ConfiguredAgents:    1,
		InstalledComponents: 4,
		MissingDeps:         []MissingDep{{Name: "node", InstallHint: "brew install node"}, {Name: "gh"}},
		AvailableUpdates: []UpdateInfo{
			{Name: "engram", InstalledVersion: "1.0.0", LatestVersion: "1.2.0", UpdateHint: "lsh upgrade"},
			{Name: "codegraph", InstalledVersion: "0.1", LatestVersion: "0.2"},
		},
		ManualActions: []string{"restart Claude Code", "review settings.json"},
	}
	s1Expect(t, RenderComplete(payload), s1Screen(append([]string{
		"Done! Your AI agents are ready.",
		"",
		"  Configured agents  1",
		"  Installed components  4",
		"",
		"Missing 2 dependency(ies):",
		"  node  brew install node",
		"  gh  ",
		"",
		"Available Updates",
		"  engram 1.0.0 -> 1.2.0  lsh upgrade",
		"  codegraph 0.1 -> 0.2",
		"",
		"Manual actions required",
		"  restart Claude Code",
		"  review settings.json",
		"",
	}, tail...)...))
}

func TestS1ContractCompleteFailure(t *testing.T) {
	tail := []string{
		"What to do",
		"  1. Check the error messages above",
		"  2. Fix the underlying issue (missing deps, permissions, etc.)",
		"  3. Run lsh again to retry",
		"",
		"Press Enter to exit.",
	}
	long := make([]string, 0, 17)
	shown := make([]string, 0, 16)
	for i := 1; i <= 17; i++ {
		long = append(long, fmt.Sprintf("line %d", i))
		if i <= 15 {
			shown = append(shown, fmt.Sprintf("    line %d", i))
		}
	}
	exact := strings.Join(long[:15], "\n")

	payload := CompletePayload{
		ConfiguredAgents:    7,
		InstalledComponents: 7,
		FailedSteps: []FailedStep{
			{ID: "component:engram", Error: "download failed\nstatus 503"},
			{ID: "component:long", Error: strings.Join(long, "\n")},
			{ID: "component:exact", Error: exact},
			{ID: "component:silent"},
		},
	}
	rows := []string{
		"Installation completed with errors.",
		"",
		"Failed steps",
		"  ✗ component:engram",
		"    download failed",
		"    status 503",
		"  ✗ component:long",
	}
	rows = append(rows, shown...)
	rows = append(rows, "    ... (truncated)", "  ✗ component:exact")
	rows = append(rows, shown...)
	rows = append(rows, "  ✗ component:silent", "    ", "")
	s1Expect(t, RenderComplete(payload), s1Screen(append(rows, tail...)...))

	rollback := CompletePayload{
		FailedSteps:       []FailedStep{{ID: "s", Error: "e"}},
		RollbackPerformed: true,
		RollbackComplete:  true,
		ManualActions:     []string{"restore by hand"},
		MissingDeps:       []MissingDep{{Name: "node", InstallHint: "brew install node"}},
		AvailableUpdates:  []UpdateInfo{{Name: "engram", InstalledVersion: "1", LatestVersion: "2"}},
	}
	screen := func(message string) string {
		return s1Screen(append([]string{
			"Installation completed with errors.",
			"",
			"Failed steps",
			"  ✗ s",
			"    e",
			"",
			message,
			"",
			"Manual actions required",
			"  restore by hand",
			"",
			"Missing 1 dependency(ies):",
			"  node  brew install node",
			"",
			"Available Updates",
			"  engram 1 -> 2",
			"",
		}, tail...)...)
	}
	s1Expect(t, RenderComplete(rollback), screen("Rollback completed — previous configuration restored."))
	rollback.RollbackComplete = false
	s1Expect(t, RenderComplete(rollback), screen("Rollback partially completed — manual recovery may be required."))
}

var s1Roles = []struct{ key, label string }{
	{"lsh-explore", "ODD Explorer"},
	{"lsh-work", "ODD Worker"},
	{"lsh-verify", "ODD Verify"},
	{"lsh-judge-a", "JD Judge A"},
	{"lsh-judge-b", "JD Judge B"},
	{"lsh-fix", "JD Fix Agent"},
	{"risk", "review Risk"},
	{"readability", "review Readability"},
	{"reliability", "review Reliability"},
	{"resilience", "review Resilience"},
	{"refuter", "review Refuter"},
	{"validator", "review Validator"},
}

func TestS1ContractPickerRoleTables(t *testing.T) {
	if len(claudePhases) != len(s1Roles) || len(claudePhaseLabels) != len(s1Roles) {
		t.Fatalf("role tables hold %d keys and %d labels, want %d", len(claudePhases), len(claudePhaseLabels), len(s1Roles))
	}
	for i, role := range s1Roles {
		if claudePhases[i] != role.key {
			t.Errorf("claudePhases[%d] = %q, want %q", i, claudePhases[i], role.key)
		}
		if claudePhaseLabels[role.key] != role.label {
			t.Errorf("claudePhaseLabels[%q] = %q, want %q", role.key, claudePhaseLabels[role.key], role.label)
		}
	}
	if ClaudeModePhaseList != 0 || ClaudeModeModelSelect != 1 || ClaudeModeEffortSelect != 2 {
		t.Fatalf("picker modes = %d, %d, %d; want 0, 1, 2", ClaudeModePhaseList, ClaudeModeModelSelect, ClaudeModeEffortSelect)
	}
	if BackupMaxVisible != 10 {
		t.Fatalf("BackupMaxVisible = %d, want 10", BackupMaxVisible)
	}
}

func TestS1ContractPickerStateConstructors(t *testing.T) {
	defaults := model.ClaudeDefaultAssignments()

	empty := NewClaudeModelPickerStateFromPhaseAssignments(nil)
	if empty.Mode != ClaudeModePhaseList || empty.SelectedPhase != "" || !reflect.DeepEqual(empty.Assignments, defaults) {
		t.Fatalf("empty state = %+v, want the built-in table on the role list", empty)
	}

	saved := map[string]model.ClaudePhaseAssignment{
		"lsh-work":     {Model: model.ClaudeModelOpus, Effort: model.ClaudeEffortHigh},
		"lsh-verify":   {Model: "gpt", Effort: model.ClaudeEffortHigh},
		"risk":         {Model: model.ClaudeModelHaiku, Effort: "extreme"},
		"readability":  {Model: model.ClaudeModelFable},
		"orchestrator": {Model: "anything", Effort: "whatever"},
	}
	state := NewClaudeModelPickerStateFromPhaseAssignments(saved)
	want := model.ClaudeDefaultAssignments()
	want["lsh-work"] = saved["lsh-work"]
	want["readability"] = saved["readability"]
	want["orchestrator"] = saved["orchestrator"]
	if !reflect.DeepEqual(state.Assignments, want) {
		t.Fatalf("overlaid assignments = %v, want %v", state.Assignments, want)
	}
	if len(saved) != 5 {
		t.Fatalf("constructor changed its input: %v", saved)
	}

	legacy := NewClaudeModelPickerStateFromAssignments(map[string]model.ClaudeModelAlias{
		"lsh-work":   model.ClaudeModelOpus,
		"lsh-verify": "gpt",
		"extra":      model.ClaudeModelHaiku,
	})
	wantLegacy := model.ClaudeDefaultAssignments()
	wantLegacy["lsh-work"] = model.ClaudePhaseAssignment{Model: model.ClaudeModelOpus}
	wantLegacy["extra"] = model.ClaudePhaseAssignment{Model: model.ClaudeModelHaiku}
	if legacy.Mode != ClaudeModePhaseList || !reflect.DeepEqual(legacy.Assignments, wantLegacy) {
		t.Fatalf("legacy state = %+v, want %v", legacy, wantLegacy)
	}
	if got := NewClaudeModelPickerStateFromAssignments(nil); !reflect.DeepEqual(got.Assignments, defaults) {
		t.Fatalf("nil legacy assignments = %v, want the built-in table", got.Assignments)
	}
}

func TestS1ContractPickerOptionCount(t *testing.T) {
	state := NewClaudeModelPickerStateFromPhaseAssignments(nil)
	if got := ClaudeModelPickerOptionCount(state); got != 14 {
		t.Errorf("role list option count = %d, want 14", got)
	}
	state.Mode = ClaudeModeModelSelect
	if got := ClaudeModelPickerOptionCount(state); got != 5 {
		t.Errorf("model list option count = %d, want 5", got)
	}
	state.Mode, state.SelectedPhase = ClaudeModeEffortSelect, "lsh-work"
	if got := ClaudeModelPickerOptionCount(state); got != 7 {
		t.Errorf("effort list option count = %d, want 7", got)
	}
	state.SelectedPhase = "no-such-role"
	if got := ClaudeModelPickerOptionCount(state); got != 2 {
		t.Errorf("effort list option count for an unknown role = %d, want 2", got)
	}
	state.Mode = ClaudePickerMode(9)
	if got := ClaudeModelPickerOptionCount(state); got != 14 {
		t.Errorf("unknown mode option count = %d, want 14", got)
	}
}

func TestS1ContractPickerNavigation(t *testing.T) {
	state := NewClaudeModelPickerStateFromPhaseAssignments(nil)
	before := model.ClaudeDefaultAssignments()

	for _, key := range []string{"esc", "j", "k", "up", "down", " ", ""} {
		handled, result := HandleClaudeModelPickerNav(key, &state, 0)
		if handled || result != nil || state.Mode != ClaudeModePhaseList {
			t.Fatalf("role list key %q: handled=%v result=%v mode=%d", key, handled, result, state.Mode)
		}
	}
	if handled, result := HandleClaudeModelPickerNav("enter", &state, 13); handled || result != nil {
		t.Fatalf("enter on Back: handled=%v result=%v", handled, result)
	}
	if handled, result := HandleClaudeModelPickerNav("enter", &state, 14); handled || result != nil {
		t.Fatalf("enter past the last row: handled=%v result=%v", handled, result)
	}

	// Confirm returns an independent copy.
	handled, confirmed := HandleClaudeModelPickerNav("enter", &state, 12)
	if !handled || !reflect.DeepEqual(confirmed, before) || state.Mode != ClaudeModePhaseList {
		t.Fatalf("confirm: handled=%v result=%v", handled, confirmed)
	}
	confirmed["lsh-work"] = model.ClaudePhaseAssignment{Model: model.ClaudeModelHaiku}
	if !reflect.DeepEqual(state.Assignments, before) {
		t.Fatalf("changing the confirmed map changed the picker state")
	}

	// Enter on a role opens the model list.
	handled, result := HandleClaudeModelPickerNav("enter", &state, 1)
	if !handled || result != nil || state.Mode != ClaudeModeModelSelect || state.SelectedPhase != "lsh-work" {
		t.Fatalf("enter on role: handled=%v result=%v state=%+v", handled, result, state)
	}
	if handled, result := HandleClaudeModelPickerNav("j", &state, 0); handled || result != nil || state.Mode != ClaudeModeModelSelect {
		t.Fatalf("model list ignores other keys: handled=%v result=%v", handled, result)
	}
	// Esc and the Back row return to the role list without a change.
	if handled, result := HandleClaudeModelPickerNav("esc", &state, 0); !handled || result != nil || state.Mode != ClaudeModePhaseList {
		t.Fatalf("esc on model list: handled=%v result=%v mode=%d", handled, result, state.Mode)
	}
	state.Mode = ClaudeModeModelSelect
	if handled, result := HandleClaudeModelPickerNav("enter", &state, 4); !handled || result != nil || state.Mode != ClaudeModePhaseList {
		t.Fatalf("Back on model list: handled=%v result=%v mode=%d", handled, result, state.Mode)
	}
	if !reflect.DeepEqual(state.Assignments, before) {
		t.Fatalf("leaving the model list changed assignments")
	}

	// Choosing a model keeps an effort the model allows and opens efforts.
	state.Mode = ClaudeModeModelSelect
	handled, result = HandleClaudeModelPickerNav("enter", &state, 0)
	wantWork := model.ClaudePhaseAssignment{Model: model.ClaudeModelFable, Effort: model.ClaudeEffortMedium}
	if !handled || result != nil || state.Mode != ClaudeModeEffortSelect || state.Assignments["lsh-work"] != wantWork {
		t.Fatalf("choose model: handled=%v result=%v state=%+v", handled, result, state)
	}
	if handled, result := HandleClaudeModelPickerNav("k", &state, 0); handled || result != nil || state.Mode != ClaudeModeEffortSelect {
		t.Fatalf("effort list ignores other keys: handled=%v result=%v", handled, result)
	}
	// Esc and the Back row return to the model list.
	if handled, result := HandleClaudeModelPickerNav("esc", &state, 0); !handled || result != nil || state.Mode != ClaudeModeModelSelect {
		t.Fatalf("esc on effort list: handled=%v result=%v mode=%d", handled, result, state.Mode)
	}
	state.Mode = ClaudeModeEffortSelect
	if handled, result := HandleClaudeModelPickerNav("enter", &state, 6); !handled || result != nil || state.Mode != ClaudeModeModelSelect {
		t.Fatalf("Back on effort list: handled=%v result=%v mode=%d", handled, result, state.Mode)
	}
	// Choosing an effort stores it and returns to the role list.
	state.Mode = ClaudeModeEffortSelect
	efforts := []model.ClaudeEffort{
		model.ClaudeEffortDefault, model.ClaudeEffortLow, model.ClaudeEffortMedium,
		model.ClaudeEffortHigh, model.ClaudeEffortXHigh, model.ClaudeEffortMax,
	}
	for cursor, effort := range efforts {
		state.Mode = ClaudeModeEffortSelect
		handled, result = HandleClaudeModelPickerNav("enter", &state, cursor)
		if !handled || result != nil || state.Mode != ClaudeModePhaseList || state.Assignments["lsh-work"].Effort != effort {
			t.Fatalf("choose effort %d: handled=%v result=%v state=%+v", cursor, handled, result, state)
		}
	}

	// An effort the saved row carries but the model does not allow is reset.
	state.Assignments["risk"] = model.ClaudePhaseAssignment{Model: model.ClaudeModelOpus, Effort: "extreme"}
	state.Mode, state.SelectedPhase = ClaudeModeModelSelect, "risk"
	HandleClaudeModelPickerNav("enter", &state, 3)
	if got := state.Assignments["risk"]; got != (model.ClaudePhaseAssignment{Model: model.ClaudeModelHaiku}) {
		t.Fatalf("model change with a disallowed effort = %+v, want haiku with the default effort", got)
	}

	// A copy of the state shares the assignment table.
	clone := state
	clone.Mode, clone.SelectedPhase = ClaudeModeModelSelect, "refuter"
	HandleClaudeModelPickerNav("enter", &clone, 2)
	if state.Assignments["refuter"].Model != model.ClaudeModelSonnet {
		t.Fatalf("a state copy must share the assignment table")
	}
}

func s1RoleRow(prefix, label, alias, effort string) string {
	return prefix + fmt.Sprintf("%-20s", label) + " [" + alias + "] [" + effort + "]"
}

func s1DefaultRoleRows() []string {
	aliases := []string{"haiku", "sonnet", "opus", "opus", "sonnet", "sonnet", "opus", "sonnet", "sonnet", "sonnet", "opus", "opus"}
	rows := make([]string, 0, 14)
	for i, role := range s1Roles {
		rows = append(rows, s1RoleRow("  ", role.label, aliases[i], "medium"))
	}
	return append(rows, "  Confirm", "  ← Back")
}

func s1PickerScreen(rows []string, cursor int) string {
	const intro = "Select a role to choose its model, then choose a supported effort level."
	const keys = "j/k: navigate • enter: edit role / confirm • esc: back"
	out := []string{"Claude Model Assignments", "", intro, ""}
	for i, row := range rows {
		if i == cursor {
			row = "▸ " + strings.TrimPrefix(row, "  ")
		}
		out = append(out, row)
	}
	return s1Screen(append(out, "", keys)...)
}

func TestS1ContractPickerRoleList(t *testing.T) {
	state := NewClaudeModelPickerStateFromPhaseAssignments(nil)
	rows := s1DefaultRoleRows()

	if rows[0] != "  ODD Explorer         [haiku] [medium]" || rows[7] != "  review Readability   [sonnet] [medium]" {
		t.Fatalf("unexpected row layout: %q, %q", rows[0], rows[7])
	}
	s1Expect(t, RenderClaudeModelPicker(state, 0), s1PickerScreen(rows, 0))
	s1Expect(t, RenderClaudeModelPicker(state, 12, 0), s1PickerScreen(rows, 12))
	s1Expect(t, RenderClaudeModelPicker(state, 13, 20), s1PickerScreen(rows, 13))
	s1Expect(t, RenderClaudeModelPicker(state, 14, 99, 1), s1PickerScreen(rows, 14))
	s1Expect(t, RenderClaudeModelPicker(state, 3, -5), s1PickerScreen(rows, 3))
	state.Mode = ClaudePickerMode(9)
	s1Expect(t, RenderClaudeModelPicker(state, 0), s1PickerScreen(rows, 0))
}

func TestS1ContractPickerRoleListWindow(t *testing.T) {
	state := NewClaudeModelPickerStateFromPhaseAssignments(nil)
	rows := s1DefaultRoleRows()
	window := func(from, to, cursor int) string {
		return s1PickerScreen(rows[from:to], cursor-from)
	}

	s1Expect(t, RenderClaudeModelPicker(state, 0, 19), window(0, 13, 0))
	s1Expect(t, RenderClaudeModelPicker(state, 12, 19), window(0, 13, 12))
	s1Expect(t, RenderClaudeModelPicker(state, 13, 19), window(1, 14, 13))
	s1Expect(t, RenderClaudeModelPicker(state, 0, 10), window(0, 4, 0))
	s1Expect(t, RenderClaudeModelPicker(state, 3, 10), window(0, 4, 3))
	s1Expect(t, RenderClaudeModelPicker(state, 5, 10), window(2, 6, 5))
	s1Expect(t, RenderClaudeModelPicker(state, 12, 10), window(9, 13, 12))
	s1Expect(t, RenderClaudeModelPicker(state, 13, 10), window(10, 14, 13))
	// Six rows or fewer leave room for one row: the focused one.
	s1Expect(t, RenderClaudeModelPicker(state, 7, 6), window(7, 8, 7))
	s1Expect(t, RenderClaudeModelPicker(state, 13, 1), window(13, 14, 13))
	// A cursor past the last row shows the last window without a marker.
	s1Expect(t, RenderClaudeModelPicker(state, 40, 10), window(10, 14, 40))
}

func TestS1ContractPickerRoleListFallbacks(t *testing.T) {
	state := NewClaudeModelPickerStateFromPhaseAssignments(nil)
	state.Assignments["lsh-explore"] = model.ClaudePhaseAssignment{Model: model.ClaudeModelFable, Effort: model.ClaudeEffortDefault}
	state.Assignments["lsh-work"] = model.ClaudePhaseAssignment{Model: model.ClaudeModelOpus, Effort: model.ClaudeEffortXHigh}
	state.Assignments["lsh-verify"] = model.ClaudePhaseAssignment{Model: "gpt", Effort: model.ClaudeEffortMax}
	state.Assignments["lsh-judge-a"] = model.ClaudePhaseAssignment{Model: model.ClaudeModelHaiku, Effort: "extreme"}
	delete(state.Assignments, "lsh-judge-b")

	rows := s1DefaultRoleRows()
	rows[0] = s1RoleRow("  ", "ODD Explorer", "fable", "default")
	rows[1] = s1RoleRow("  ", "ODD Worker", "opus", "xhigh")
	rows[2] = s1RoleRow("  ", "ODD Verify", "opus", "medium")
	rows[3] = s1RoleRow("  ", "JD Judge A", "haiku", "default")
	rows[4] = s1RoleRow("  ", "JD Judge B", "sonnet", "medium")
	s1Expect(t, RenderClaudeModelPicker(state, 2), s1PickerScreen(rows, 2))
}

func TestS1ContractPickerModelList(t *testing.T) {
	state := NewClaudeModelPickerStateFromPhaseAssignments(nil)
	state.Mode, state.SelectedPhase = ClaudeModeModelSelect, "lsh-verify"
	const efforts = "default, low, medium, high, xhigh, max"
	screen := func(cursor int, header string) string {
		rows := []string{"  fable    " + efforts, "  opus     " + efforts, "  sonnet   " + efforts, "  haiku    " + efforts, "", "  ← Back"}
		if cursor >= 0 && cursor < 4 {
			rows[cursor] = "▸ " + rows[cursor][2:]
		}
		if cursor == 4 {
			rows[5] = "▸ ← Back"
		}
		out := append([]string{"Select Claude model", header, ""}, rows...)
		return s1Screen(append(out, "", "j/k: navigate • enter: select model • esc: back")...)
	}

	s1Expect(t, RenderClaudeModelPicker(state, 1), screen(1, "ODD Verify — current opus"))
	s1Expect(t, RenderClaudeModelPicker(state, 4, 3), screen(4, "ODD Verify — current opus"))
	s1Expect(t, RenderClaudeModelPicker(state, 5), screen(5, "ODD Verify — current opus"))
	state.SelectedPhase = "no-such-role"
	s1Expect(t, RenderClaudeModelPicker(state, 0), screen(0, " — current "))
}

func TestS1ContractPickerEffortList(t *testing.T) {
	state := NewClaudeModelPickerStateFromPhaseAssignments(nil)
	state.Mode, state.SelectedPhase = ClaudeModeEffortSelect, "risk"
	const keys = "j/k: navigate • enter: select effort • esc: back to model"

	s1Expect(t, RenderClaudeModelPicker(state, 2), s1Screen(
		"Select Claude effort",
		"review Risk — model opus",
		"",
		"  default",
		"  low",
		"▸ medium",
		"  high",
		"  xhigh",
		"  max",
		"",
		"  ← Back",
		"",
		keys,
	))
	s1Expect(t, RenderClaudeModelPicker(state, 6, 4), s1Screen(
		"Select Claude effort",
		"review Risk — model opus",
		"",
		"  default",
		"  low",
		"  medium",
		"  high",
		"  xhigh",
		"  max",
		"",
		"▸ ← Back",
		"",
		keys,
	))
	// An unknown model offers the default effort only.
	state.Assignments["risk"] = model.ClaudePhaseAssignment{Model: "gpt"}
	s1Expect(t, RenderClaudeModelPicker(state, 1), s1Screen(
		"Select Claude effort",
		"review Risk — model gpt",
		"",
		"  default",
		"",
		"▸ ← Back",
		"",
		keys,
	))
}

func s1Manifest(id string) backup.Manifest {
	return backup.Manifest{
		ID:        id,
		CreatedAt: time.Date(2026, time.March, 22, 15, 4, 0, 0, time.Local),
		Source:    backup.BackupSourceInstall,
		FileCount: 5,
	}
}

const (
	s1ManifestLabel = "install — 2026-03-22 15:04 (5 files)"
	s1BackupKeys    = "j/k: navigate • enter: restore • r: rename • d: delete • p: pin/unpin • esc: back"
)

func TestS1ContractBackupsEmptyList(t *testing.T) {
	want := s1Screen("Backup Management", "", "No backups found yet.", "", "▸ Back", "")
	s1Expect(t, RenderBackups(nil, 0, 0, nil), want)
	// The cursor, the scroll offset and a pin error do not change it.
	s1Expect(t, RenderBackups([]backup.Manifest{}, 7, 3, errors.New("hidden")), want)
}

func TestS1ContractBackupsList(t *testing.T) {
	plain := s1Manifest("b-plain")
	versioned := s1Manifest("b-versioned")
	versioned.CreatedByVersion = "5.1.0"
	described := s1Manifest("b-described")
	described.Description = "before the refactor"
	both := s1Manifest("b-both")
	both.CreatedByVersion, both.Description, both.Pinned = "5.2.0", "known good", true
	old := backup.Manifest{ID: "b-old", CreatedAt: time.Date(2025, time.January, 2, 3, 4, 0, 0, time.Local)}
	list := []backup.Manifest{plain, versioned, described, both, old}

	rows := []string{
		"  b-plain  (" + s1ManifestLabel + ")",
		"  b-versioned  (" + s1ManifestLabel + "  [v5.1.0])",
		"  b-described  (" + s1ManifestLabel + "  — before the refactor)",
		"  b-both  ([pinned] " + s1ManifestLabel + "  [v5.2.0]  — known good)",
		"  b-old  (unknown source — 2025-01-02 03:04)",
	}
	screen := func(cursor int, tail ...string) string {
		out := []string{"Backup Management", ""}
		for i, row := range rows {
			if i == cursor {
				row = "▸ " + row[2:]
			}
			out = append(out, row)
		}
		back := "  Back"
		if cursor == len(rows) {
			back = "▸ Back"
		}
		out = append(out, "", back, "", s1BackupKeys)
		return s1Screen(append(out, tail...)...)
	}

	s1Expect(t, RenderBackups(list, 0, 0, nil), screen(0))
	s1Expect(t, RenderBackups(list, 3, 0, nil), screen(3))
	s1Expect(t, RenderBackups(list, 5, 0, nil), screen(5))
	s1Expect(t, RenderBackups(list, 6, 0, nil), screen(6))
	s1Expect(t, RenderBackups(list, 1, 0, errors.New("manifest is read-only")), screen(1, "pin error: manifest is read-only"))
}

func TestS1ContractBackupsScrollWindow(t *testing.T) {
	list := make([]backup.Manifest, 0, 12)
	rows := make([]string, 0, 12)
	for i := 0; i < 12; i++ {
		id := fmt.Sprintf("b%02d", i)
		list = append(list, s1Manifest(id))
		rows = append(rows, "  "+id+"  ("+s1ManifestLabel+")")
	}
	screen := func(from, to, cursor int, above, below bool) string {
		out := []string{"Backup Management", ""}
		if above {
			out = append(out, "  ↑ more")
		}
		for i := from; i < to; i++ {
			row := rows[i]
			if i == cursor {
				row = "▸ " + row[2:]
			}
			out = append(out, row)
		}
		if below {
			out = append(out, "  ↓ more")
		}
		back := "  Back"
		if cursor == len(rows) {
			back = "▸ Back"
		}
		return s1Screen(append(out, "", back, "", s1BackupKeys)...)
	}

	s1Expect(t, RenderBackups(list, 0, 0, nil), screen(0, 10, 0, false, true))
	s1Expect(t, RenderBackups(list, 10, 1, nil), screen(1, 11, 10, true, true))
	s1Expect(t, RenderBackups(list, 12, 2, nil), screen(2, 12, 12, true, false))
	// The cursor is not pulled into the window, and an offset past the end
	// shows no rows.
	s1Expect(t, RenderBackups(list, 0, 2, nil), screen(2, 12, 0, true, false))
	s1Expect(t, RenderBackups(list, 11, 12, nil), screen(12, 12, 11, true, false))
	s1Expect(t, RenderBackups(list[:10], 9, 0, nil), screen(0, 10, 9, false, false))
}

func TestS1ContractRestoreScreens(t *testing.T) {
	manifest := s1Manifest("b-plain")

	confirm := func(first, second string) string {
		return s1Screen(
			"Restore Backup",
			"",
			"Backup: b-plain",
			s1ManifestLabel,
			"",
			"This will overwrite your current configuration.",
			"",
			first,
			second,
			"",
			s1ListKeys,
		)
	}
	s1Expect(t, RenderRestoreConfirm(manifest, 0), confirm("▸ Restore", "  Cancel"))
	s1Expect(t, RenderRestoreConfirm(manifest, 1), confirm("  Restore", "▸ Cancel"))
	s1Expect(t, RenderRestoreConfirm(manifest, 2), confirm("  Restore", "  Cancel"))

	s1Expect(t, RenderRestoreResult(manifest, nil), s1Screen(
		"Restore Result",
		"",
		"✓ Restore complete",
		"",
		"Restored: b-plain",
		s1ManifestLabel,
		"",
		"Your configuration has been restored from this backup.",
		"",
		"enter: back to backups • esc: back",
	))
	s1Expect(t, RenderRestoreResult(manifest, errors.New("archive is corrupt")), s1Screen(
		"Restore Result",
		"",
		"✗ Restore failed",
		"",
		"Backup: b-plain",
		"",
		"Error:",
		"  archive is corrupt",
		"",
		"Your files were not modified.",
		"",
		"enter: back to backups • esc: back",
	))
}

func TestS1ContractDeleteScreens(t *testing.T) {
	manifest := s1Manifest("b-plain")

	confirm := func(first, second string) string {
		return s1Screen(
			"Delete Backup",
			"",
			"Backup: b-plain",
			s1ManifestLabel,
			"",
			"Are you sure you want to permanently delete this backup?",
			"This action cannot be undone.",
			"",
			first,
			second,
			"",
			s1ListKeys,
		)
	}
	s1Expect(t, RenderDeleteConfirm(manifest, 0), confirm("▸ Delete", "  Cancel"))
	s1Expect(t, RenderDeleteConfirm(manifest, 1), confirm("  Delete", "▸ Cancel"))

	s1Expect(t, RenderDeleteResult(manifest, nil), s1Screen(
		"Delete Result",
		"",
		"✓ Backup deleted",
		"",
		"Deleted: b-plain",
		s1ManifestLabel,
		"",
		"The backup has been permanently removed.",
		"",
		"enter: back to backups • esc: back",
	))
	s1Expect(t, RenderDeleteResult(manifest, errors.New("directory busy")), s1Screen(
		"Delete Result",
		"",
		"✗ Delete failed",
		"",
		"Backup: b-plain",
		"",
		"Error:",
		"  directory busy",
		"",
		"The backup directory may still exist.",
		"",
		"enter: back to backups • esc: back",
	))
}

func TestS1ContractRenameScreen(t *testing.T) {
	const keys = "enter: save • esc: cancel • ←/→: move cursor • backspace: delete"
	manifest := s1Manifest("b-plain")
	screen := func(input string, extra ...string) string {
		out := []string{"Rename Backup", "", "Backup: b-plain", s1ManifestLabel, ""}
		out = append(out, extra...)
		return s1Screen(append(out, "New description:", "  > "+input, "", keys)...)
	}

	s1Expect(t, RenderRenameBackup(manifest, "", 0), screen("|"))
	s1Expect(t, RenderRenameBackup(manifest, "héllo", 0), screen("|héllo"))
	s1Expect(t, RenderRenameBackup(manifest, "héllo", 2), screen("hé|llo"))
	s1Expect(t, RenderRenameBackup(manifest, "héllo", 5), screen("héllo|"))
	// A cursor outside the text draws no marker.
	s1Expect(t, RenderRenameBackup(manifest, "héllo", 6), screen("héllo"))
	s1Expect(t, RenderRenameBackup(manifest, "héllo", -1), screen("héllo"))

	manifest.Description = "before the refactor"
	label := s1ManifestLabel
	s1Expect(t, RenderRenameBackup(manifest, "new", 3), s1Screen(
		"Rename Backup",
		"",
		"Backup: b-plain",
		label,
		"",
		"Current description: before the refactor",
		"",
		"New description:",
		"  > new|",
		"",
		keys,
	))
}

func TestS1ContractStyleAttribution(t *testing.T) {
	s1ForceColor(t)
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

	same("options", renderOptions([]string{"A", "B"}, 1), off("  A")+"\n"+on("▸ B")+"\n")
	same("checkbox unfocused", renderCheckbox("L", true, false), off("  "+ok("[x]")+" L")+"\n")
	same("checkbox focused", renderCheckbox("L", false, true), on("▸ "+off("[ ]")+" L")+"\n")
	same("operation", RenderOperationRunning("T", "d", 0), title("T")+"\n\n"+warn("⠋  d")+"\n\n"+help("Please wait..."))

	same("welcome minimum focused", RenderWelcomeWithViewport(0, "1", "", nil, false, 0, 2), on("Start installation")+"\n"+help(s1WelcomeKeys))
	same("welcome minimum unfocused", RenderWelcomeWithViewport(4, "1", "", nil, false, 0, 2), off("Start installation")+"\n"+help(s1WelcomeKeys))
	same("welcome compact", RenderWelcomeWithViewport(9, "1", "", nil, false, 0, 12),
		heading("Menu")+"\n"+renderOptions(WelcomeOptions(nil, false), 9)+help(s1WelcomeKeys))
	same("welcome framed", RenderWelcome(0, "1.2.3", "note", nil, false),
		styles.FrameStyle.Render(sub("v1.2.3")+"\n"+warn("note")+"\n"+heading("Menu")+"\n"+renderOptions(WelcomeOptions(nil, false), 0)+help(s1WelcomeKeys)))

	detection := system.DetectionResult{
		System: system.SystemInfo{OS: "darwin", Arch: "arm64", Shell: "/bin/zsh", Supported: true},
		Tools:  map[string]system.ToolStatus{"git": {Installed: true}, "node": {}},
		Dependencies: system.DependencyReport{
			Dependencies:    []system.Dependency{{Name: "git", Required: true, Installed: true}, {Name: "go", Required: true}, {Name: "node"}},
			MissingRequired: []string{"go"},
		},
		Configs: []system.ConfigState{{Agent: "claude-code", Exists: true}, {Agent: "other"}},
	}
	same("detection", RenderDetection(detection, 0), title("System Detection")+"\n\n"+
		"  "+heading("OS")+"  "+off("darwin (arm64)")+"\n"+
		"  "+heading("Shell")+"  "+off("zsh")+"\n"+
		"  "+heading("Supported")+"  "+ok("Yes")+"\n\n"+
		heading("Tools")+"\n"+
		"  "+off("git")+": "+ok("found")+"\n"+
		"  "+off("node")+": "+bad("not found")+"\n\n"+
		heading("Dependencies")+"\n"+
		"  "+off("git")+": "+ok("found")+"\n"+
		"  "+off("go")+": "+bad("NOT FOUND (required)")+"\n"+
		"  "+off("node")+": "+bad("not found")+sub(" (optional)")+"\n\n"+
		warn("Missing required: go")+"\n\n"+
		heading("Detected Configs")+"\n"+
		"  "+off("claude-code")+": "+ok("present")+"\n"+
		"  "+off("other")+": "+bad("missing")+"\n\n"+
		renderOptions([]string{"Continue", "Back"}, 0)+"\n"+help(s1ListKeys))
	same("detection unsupported", RenderDetection(system.DetectionResult{}, 0), title("System Detection")+"\n\n"+
		"  "+heading("OS")+"  "+off(" ()")+"\n"+
		"  "+heading("Shell")+"  "+off(".")+"\n"+
		"  "+heading("Supported")+"  "+bad("No")+"\n\n"+
		renderOptions([]string{"Continue", "Back"}, 0)+"\n"+help(s1ListKeys))

	same("empty plan", RenderDependencyTree(planner.ResolvedPlan{}, model.Selection{}, 0),
		title("Install Plan")+"\n\n"+warn("No components selected yet.")+"\n\n\n"+renderOptions([]string{"Continue", "Back"}, 0)+"\n"+help(s1ListKeys))
	same("plan", RenderDependencyTree(planner.ResolvedPlan{
		OrderedComponents: []model.ComponentID{"x-one", "x-two"},
		AddedDependencies: []model.ComponentID{"x-two"},
	}, model.Selection{}, 0), title("Install Plan")+"\n\n"+heading("Components to install")+"\n"+
		"  "+sub("1.")+" "+off("x-one")+" "+ok("included")+"\n"+
		"  "+sub("2.")+" "+off("x-two")+" "+warn("auto-dependency")+"\n\n"+
		renderOptions([]string{"Continue", "Back"}, 0)+"\n"+help(s1ListKeys))

	filled, empty := styles.ProgressFilled.Render, styles.ProgressEmpty.Render
	same("installing", RenderInstalling(InstallProgress{
		Percent:     50,
		CurrentStep: "step",
		Items: []ProgressItem{
			{Label: "a", Status: "succeeded"}, {Label: "b", Status: "skipped"}, {Label: "c", Status: "rolled-back"},
			{Label: "d", Status: "failed"}, {Label: "e", Status: "running"}, {Label: "f"},
		},
		Logs:   []string{"log"},
		Done:   true,
		Failed: true,
	}, "*"), title("Installing")+"\n\n"+
		filled(strings.Repeat("█", 15))+empty(strings.Repeat("░", 15))+" "+styles.PercentStyle.Render("50%")+"\n"+
		sub("Current: step")+"\n\n"+
		"  "+ok("✓")+" "+off("a")+"\n"+
		"  "+sub("−")+" "+off("b (skipped)")+"\n"+
		"  "+sub("↶")+" "+off("c (rolled back)")+"\n"+
		"  "+bad("✗")+" "+off("d")+"\n"+
		"  "+warn("*")+" "+off("e")+"\n"+
		"  "+sub("·")+" "+off("f")+"\n\n"+
		heading("Logs")+"\n"+sub("  log")+"\n\n"+
		warn("Completed with errors: 1 succeeded, 1 failed")+"\n"+help("Press Enter to continue.")+"\n")
	same("installing success", RenderInstalling(InstallProgress{Done: true}, ""), title("Installing")+"\n\n"+
		filled("")+empty(strings.Repeat("░", 30))+" "+styles.PercentStyle.Render("0%")+"\n\n\n"+
		ok("All 0 steps completed successfully.")+"\n"+help("Press Enter to continue.")+"\n")
	same("installing skipped", RenderInstalling(InstallProgress{Done: true, Items: []ProgressItem{{Label: "b", Status: "skipped"}}}, ""),
		title("Installing")+"\n\n"+
			filled("")+empty(strings.Repeat("░", 30))+" "+styles.PercentStyle.Render("0%")+"\n\n"+
			"  "+sub("−")+" "+off("b (skipped)")+"\n\n"+
			sub("Completed: 0 succeeded, 1 skipped\n")+help("Press Enter to continue.")+"\n")

	same("complete", RenderComplete(CompletePayload{
		ConfiguredAgents:    1,
		InstalledComponents: 2,
		MissingDeps:         []MissingDep{{Name: "node", InstallHint: "hint"}},
		AvailableUpdates:    []UpdateInfo{{Name: "e", InstalledVersion: "1", LatestVersion: "2", UpdateHint: "h"}},
		ManualActions:       []string{"act"},
	}), ok("Done! Your AI agents are ready.")+"\n\n"+
		"  "+heading("Configured agents")+"  "+ok("1")+"\n"+
		"  "+heading("Installed components")+"  "+ok("2")+"\n\n"+
		warn("Missing 1 dependency(ies):")+"\n  "+warn("node")+"  "+sub("hint")+"\n\n"+
		heading("Available Updates")+"\n"+warn("  e 1 -> 2")+"  "+sub("h")+"\n\n"+
		warn("Manual actions required")+"\n  "+warn("act")+"\n\n"+
		heading("Next steps")+"\n"+off("  1. Set your API keys")+"\n"+off("  2. Run your selected agent")+"\n"+
		off("  3. Describe a change; ODD keeps small work small")+"\n\n"+help("Press Enter to exit."))
	same("complete failed", RenderComplete(CompletePayload{
		FailedSteps:       []FailedStep{{ID: "s", Error: "e"}},
		RollbackPerformed: true,
	}), bad("Installation completed with errors.")+"\n\n"+heading("Failed steps")+"\n"+
		"  "+bad("✗ s")+"\n    "+sub("e")+"\n\n"+
		warn("Rollback partially completed — manual recovery may be required.")+"\n\n"+
		heading("What to do")+"\n"+off("  1. Check the error messages above")+"\n"+
		off("  2. Fix the underlying issue (missing deps, permissions, etc.)")+"\n"+
		off("  3. Run lsh again to retry")+"\n\n"+help("Press Enter to exit."))

	state := NewClaudeModelPickerStateFromPhaseAssignments(map[string]model.ClaudePhaseAssignment{
		"lsh-explore": {Model: model.ClaudeModelFable},
		"lsh-work":    {Model: model.ClaudeModelOpus, Effort: model.ClaudeEffortHigh},
	})
	list := RenderClaudeModelPicker(state, 1, 8)
	same("picker window", list, title("Claude Model Assignments")+"\n\n"+
		sub("Select a role to choose its model, then choose a supported effort level.")+"\n\n"+
		off("  "+fmt.Sprintf("%-20s", "ODD Explorer")+" "+title("[fable]")+" "+sub("[default]"))+"\n"+
		on("▸ "+fmt.Sprintf("%-20s", "ODD Worker")+" "+warn("[opus]")+" "+warn("[high]"))+"\n\n"+
		help("j/k: navigate • enter: edit role / confirm • esc: back"))
	tags := RenderClaudeModelPicker(NewClaudeModelPickerStateFromPhaseAssignments(nil), 13, 9)
	same("picker tail window", tags, title("Claude Model Assignments")+"\n\n"+
		sub("Select a role to choose its model, then choose a supported effort level.")+"\n\n"+
		off("  "+fmt.Sprintf("%-20s", "review Validator")+" "+warn("[opus]")+" "+warn("[medium]"))+"\n"+
		off("  Confirm")+"\n"+on("▸ ← Back")+"\n\n"+
		help("j/k: navigate • enter: edit role / confirm • esc: back"))
	first := RenderClaudeModelPicker(NewClaudeModelPickerStateFromPhaseAssignments(nil), 0, 8)
	same("picker head window", first, title("Claude Model Assignments")+"\n\n"+
		sub("Select a role to choose its model, then choose a supported effort level.")+"\n\n"+
		on("▸ "+fmt.Sprintf("%-20s", "ODD Explorer")+" "+sub("[haiku]")+" "+warn("[medium]"))+"\n"+
		off("  "+fmt.Sprintf("%-20s", "ODD Worker")+" "+ok("[sonnet]")+" "+warn("[medium]"))+"\n\n"+
		help("j/k: navigate • enter: edit role / confirm • esc: back"))

	state.Mode, state.SelectedPhase = ClaudeModeModelSelect, "lsh-work"
	const efforts = "default, low, medium, high, xhigh, max"
	same("picker models", RenderClaudeModelPicker(state, 2), title("Select Claude model")+"\n"+
		sub("ODD Worker — current opus")+"\n\n"+
		off("  fable    "+efforts)+"\n"+off("  opus     "+efforts)+"\n"+on("▸ sonnet   "+efforts)+"\n"+off("  haiku    "+efforts)+"\n\n"+
		off("  ← Back")+"\n\n"+help("j/k: navigate • enter: select model • esc: back"))
	state.Mode = ClaudeModeEffortSelect
	same("picker efforts", RenderClaudeModelPicker(state, 0), title("Select Claude effort")+"\n"+
		sub("ODD Worker — model opus")+"\n\n"+
		on("▸ default")+"\n"+off("  low")+"\n"+off("  medium")+"\n"+off("  high")+"\n"+off("  xhigh")+"\n"+off("  max")+"\n\n"+
		off("  ← Back")+"\n\n"+help("j/k: navigate • enter: select effort • esc: back to model"))

	manifest := s1Manifest("id")
	manifest.Description = "desc"
	label := manifest.DisplayLabel()
	same("backups empty", RenderBackups(nil, 0, 0, nil), title("Backup Management")+"\n\n"+warn("No backups found yet.")+"\n\n"+on("▸ Back")+"\n")
	many := make([]backup.Manifest, 12)
	for i := range many {
		many[i] = s1Manifest(fmt.Sprintf("m%02d", i))
	}
	var window strings.Builder
	for i := 1; i < 11; i++ {
		row := fmt.Sprintf("m%02d  (%s)", i, s1ManifestLabel)
		if i == 1 {
			window.WriteString(on("▸ "+row) + "\n")
		} else {
			window.WriteString(off("  "+row) + "\n")
		}
	}
	same("backups", RenderBackups(many, 1, 1, errors.New("boom")), title("Backup Management")+"\n\n"+
		sub("  ↑ more")+"\n"+window.String()+sub("  ↓ more")+"\n\n"+off("  Back")+"\n\n"+help(s1BackupKeys)+"\n"+bad("pin error: boom"))
	same("restore confirm", RenderRestoreConfirm(manifest, 0), title("Restore Backup")+"\n\n"+
		heading("Backup: ")+on("id")+"\n"+sub(label)+"\n\n"+warn("This will overwrite your current configuration.")+"\n\n"+
		renderOptions([]string{"Restore", "Cancel"}, 0)+"\n"+help(s1ListKeys))
	same("restore ok", RenderRestoreResult(manifest, nil), title("Restore Result")+"\n\n"+ok("✓ Restore complete")+"\n\n"+
		sub("Restored: ")+on("id")+"\n"+sub(label)+"\n\n"+off("Your configuration has been restored from this backup.")+"\n\n"+
		help("enter: back to backups • esc: back"))
	same("restore failed", RenderRestoreResult(manifest, errors.New("e")), title("Restore Result")+"\n\n"+bad("✗ Restore failed")+"\n\n"+
		sub("Backup: ")+on("id")+"\n\n"+heading("Error:")+"\n"+bad("  e")+"\n\n"+sub("Your files were not modified.")+"\n\n"+
		help("enter: back to backups • esc: back"))
	same("delete confirm", RenderDeleteConfirm(manifest, 1), title("Delete Backup")+"\n\n"+
		heading("Backup: ")+on("id")+"\n"+sub(label)+"\n\n"+
		warn("Are you sure you want to permanently delete this backup?")+"\n"+warn("This action cannot be undone.")+"\n\n"+
		renderOptions([]string{"Delete", "Cancel"}, 1)+"\n"+help(s1ListKeys))
	same("delete ok", RenderDeleteResult(manifest, nil), title("Delete Result")+"\n\n"+ok("✓ Backup deleted")+"\n\n"+
		sub("Deleted: ")+on("id")+"\n"+sub(label)+"\n\n"+off("The backup has been permanently removed.")+"\n\n"+
		help("enter: back to backups • esc: back"))
	same("delete failed", RenderDeleteResult(manifest, errors.New("e")), title("Delete Result")+"\n\n"+bad("✗ Delete failed")+"\n\n"+
		sub("Backup: ")+on("id")+"\n\n"+heading("Error:")+"\n"+bad("  e")+"\n\n"+sub("The backup directory may still exist.")+"\n\n"+
		help("enter: back to backups • esc: back"))
	same("rename", RenderRenameBackup(manifest, "ab", 1), title("Rename Backup")+"\n\n"+
		heading("Backup: ")+on("id")+"\n"+sub(label)+"\n\n"+sub("Current description: ")+off("desc")+"\n\n"+
		heading("New description:")+"\n"+off("  > ")+"a"+on("|")+"b"+"\n\n"+
		help("enter: save • esc: cancel • ←/→: move cursor • backspace: delete"))
}
