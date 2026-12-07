package app

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/update/upgrade"
)

// renderUpgradeReportForTest renders a report holding results.
func renderUpgradeReportForTest(results []upgrade.ToolUpgradeResult, dryRun bool) string {
	return upgrade.RenderUpgradeReport(upgrade.UpgradeReport{Results: results, DryRun: dryRun})
}

// The four RunArgs tests below replace no seam. They run the real platform
// gate, detection and engram release check (network), and the two without
// --dry-run run the real executor too. When the network is up and the engram
// on PATH is older than the latest release, that executor downloads engram
// and installs it into /usr/local/bin if writable, otherwise under the
// throwaway HOME. Replacing the executor or adding --dry-run would remove
// that hazard; that change is the owner's call and is not made here.

func TestRunArgs_UpgradeDryRun(t *testing.T) {
	var out bytes.Buffer
	if err := RunArgs([]string{"upgrade", "--dry-run"}, &out); err != nil && !strings.Contains(err.Error(), "update check failed") {
		t.Fatalf("RunArgs(upgrade --dry-run) error = %v", err)
	}
	text := out.String()
	if !k26ContainsAny(text, "dry", "Dry", "no upgrade", "No upgrade", "up to date", "Up to date", "Update check incomplete", "0 upgrade") {
		t.Logf("upgrade --dry-run output:\n%s", text)
		t.Errorf("output should mention dry-run or no upgrades available")
	}
	if k26ContainsAny(text, "Installing", "syncing", "Syncing") {
		t.Errorf("upgrade must not invoke install or sync pipelines; got: %s", text)
	}
}

func TestRunArgs_UpgradeNoArgs(t *testing.T) {
	var out bytes.Buffer
	if err := RunArgs([]string{"upgrade"}, &out); err != nil {
		if strings.Contains(err.Error(), "unknown command") {
			t.Fatalf("upgrade command is not registered: %v", err)
		}
		t.Logf("upgrade got non-fatal error (likely network): %v", err)
	}
}

func TestRunArgs_UpgradeToolFilter(t *testing.T) {
	var out bytes.Buffer
	if err := RunArgs([]string{"upgrade", "engram"}, &out); err != nil {
		if strings.Contains(err.Error(), "unknown command") {
			t.Fatalf("upgrade command is not registered: %v", err)
		}
		t.Logf("upgrade engram got non-fatal error (likely network/not installed): %v", err)
	}

	// Soft check: engram may be missing. The fixed manual hint names lsh in
	// every report, so it is removed before looking for lsh.
	rest := strings.ReplaceAll(out.String(), "lsh is updated manually: git pull && go install ./cmd/lsh", "")
	if strings.Contains(rest, "lsh") && !strings.Contains(rest, "engram") {
		t.Errorf("filtering to engram should not show lsh in output; got: %s", out.String())
	}
}

func TestRunArgs_UpgradeOutput_BinariesOnly(t *testing.T) {
	var out bytes.Buffer
	if err := RunArgs([]string{"upgrade", "--dry-run"}, &out); err != nil && !strings.Contains(err.Error(), "update check failed") {
		t.Fatalf("upgrade --dry-run: %v", err)
	}
	text := out.String()
	t.Logf("upgrade --dry-run output:\n%s", text)
	for _, banned := range []string{"Running install", "Syncing agent", "pipeline"} {
		if strings.Contains(text, banned) {
			t.Errorf("output must not contain %q — upgrade should not invoke install/sync: %s", banned, text)
		}
	}
}

func TestRenderUpgradeReport_Empty(t *testing.T) {
	text := renderUpgradeReportForTest(nil, false)
	if text == "" {
		t.Errorf("RenderUpgradeReport with empty results should still produce some output")
	}
	if !k26ContainsAny(text, "upgrade", "Upgrade", "up to date", "Up to date") {
		t.Errorf("empty upgrade report should mention 'upgrade' or 'up to date', got: %q", text)
	}
}

func TestRenderUpgradeReport_DryRun(t *testing.T) {
	text := renderUpgradeReportForTest(nil, true)
	if !k26ContainsAny(text, "dry", "Dry") {
		t.Errorf("dry-run report should mention dry-run, got: %q", text)
	}
}

func TestRenderUpgradeReport_PerToolSemantics_Deterministic(t *testing.T) {
	// The manual-update line names lsh in every report, so the rows that look
	// for lsh would pass on that line alone. They are kept as inherited.
	rows := []struct {
		name    string
		dryRun  bool
		results []upgrade.ToolUpgradeResult
		want    []string
		reject  []string
	}{
		{
			name: "succeeded tool shows old→new version",
			results: []upgrade.ToolUpgradeResult{
				{ToolName: "engram", OldVersion: "0.3.0", NewVersion: "0.4.0", Status: upgrade.UpgradeSucceeded},
			},
			want:   []string{"engram", "0.3.0", "0.4.0", "[ok]"},
			reject: []string{"FAILED", "manual update required"},
		},
		{
			name: "dev-build skipped shows skipped status not failure",
			results: []upgrade.ToolUpgradeResult{
				{ToolName: "lsh", OldVersion: "dev", NewVersion: "1.0.0", Status: upgrade.UpgradeSkipped, ManualHint: "source build — upgrade manually or install a release binary"},
			},
			want:   []string{"lsh", "[--]", "source build"},
			reject: []string{"[!!]", "FAILED"},
		},
		{
			name: "manual fallback shows hint not failure",
			results: []upgrade.ToolUpgradeResult{
				{ToolName: "lsh", OldVersion: "1.0.0", NewVersion: "1.5.0", Status: upgrade.UpgradeSkipped, ManualHint: "Download from https://github.com/Gentleman-Programming/gentle-ai/releases"},
			},
			want:   []string{"lsh", "manual update required", "github.com", "[--]"},
			reject: []string{"[!!]", "FAILED"},
		},
		{
			name: "real failure shows error details",
			results: []upgrade.ToolUpgradeResult{
				{ToolName: "gga", OldVersion: "1.0.0", NewVersion: "2.0.0", Status: upgrade.UpgradeFailed, Err: errors.New("install.sh failed for gga: exit status 1")},
			},
			want:   []string{"gga", "FAILED", "exit status 1", "[!!]"},
			reject: []string{"manual update required"},
		},
		{
			name:   "dry-run shows pending upgrades",
			dryRun: true,
			results: []upgrade.ToolUpgradeResult{
				{ToolName: "engram", OldVersion: "0.3.0", NewVersion: "0.4.0", Status: upgrade.UpgradeSkipped},
			},
			want:   []string{"dry", "engram", "0.3.0", "0.4.0"},
			reject: []string{"FAILED"},
		},
		{
			name: "mixed: success + skip + manual in same report",
			results: []upgrade.ToolUpgradeResult{
				{ToolName: "engram", OldVersion: "0.3.0", NewVersion: "0.4.0", Status: upgrade.UpgradeSucceeded},
				{ToolName: "lsh", OldVersion: "dev", NewVersion: "1.5.0", Status: upgrade.UpgradeSkipped, ManualHint: "source build — upgrade manually"},
				{ToolName: "gga", OldVersion: "1.0.0", NewVersion: "2.0.0", Status: upgrade.UpgradeSkipped, ManualHint: "Download from https://github.com/Gentleman-Programming/gga/releases"},
			},
			want:   []string{"engram", "[ok]", "lsh", "[--]", "gga", "1 succeeded", "2 skipped"},
			reject: []string{"FAILED", "[!!]"},
		},
	}

	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			text := renderUpgradeReportForTest(row.results, row.dryRun)
			t.Logf("output:\n%s", text)
			for _, fragment := range row.want {
				if !strings.Contains(text, fragment) {
					t.Errorf("output must contain %q\nfull output:\n%s", fragment, text)
				}
			}
			for _, fragment := range row.reject {
				if strings.Contains(text, fragment) {
					t.Errorf("output must NOT contain %q\nfull output:\n%s", fragment, text)
				}
			}
		})
	}
}
