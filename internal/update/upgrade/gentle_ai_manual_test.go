package upgrade

import (
	"strings"
	"testing"
)

func TestRenderUpgradeReportShowsGentleAIManualHint(t *testing.T) {
	const want = "git pull && go build -o gentle-ai ./cmd/gentle-ai"
	for _, report := range []UpgradeReport{{}, {DryRun: true}} {
		if out := RenderUpgradeReport(report); !strings.Contains(out, want) {
			t.Fatalf("RenderUpgradeReport(%+v) missing %q:\n%s", report, want, out)
		}
	}
}
