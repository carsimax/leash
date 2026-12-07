//go:build bench_fixture

package reviewtransaction

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// benchCrashAtPhaseFired records that the injected crash already happened in
// this process; the hook fires at most once.
var benchCrashAtPhaseFired bool

// init wraps the reclaim phase hook so the bench harness can interrupt a
// reclaim at a chosen phase for a chosen lineage. LSH_BENCH_CRASH_AT_PHASE
// holds "<phase>:<lineage_id>". Binaries built without the bench_fixture tag
// never link this file and ignore the variable.
func init() {
	delegate := compactReclaimPhaseHook
	compactReclaimPhaseHook = func(ctx context.Context, phase string, record CompactReclaimRecord) error {
		request := os.Getenv("LSH_BENCH_CRASH_AT_PHASE")
		if request != "" && !benchCrashAtPhaseFired {
			if wantPhase, wantLineage, ok := strings.Cut(request, ":"); ok && wantPhase == phase && wantLineage == record.LineageID {
				benchCrashAtPhaseFired = true
				// refusal:by-design world-action: a deliberate crash injected by the bench harness; the exit is to rerun without LSH_BENCH_CRASH_AT_PHASE
				return fmt.Errorf("bench_fixture: deterministic crash injected at phase %q for lineage %q", phase, record.LineageID)
			}
		}
		return delegate(ctx, phase, record)
	}
}
