package upgrade

import (
	"strings"
	"testing"
)

func TestRenderUpgradeReportShowsLshManualHint(t *testing.T) {
	const want = "git pull && go build -o lsh ./cmd/lsh"
	for _, report := range []UpgradeReport{{}, {DryRun: true}} {
		if out := RenderUpgradeReport(report); !strings.Contains(out, want) {
			t.Fatalf("RenderUpgradeReport(%+v) missing %q:\n%s", report, want, out)
		}
	}
}
