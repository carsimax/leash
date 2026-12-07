package cli

import (
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// reviewStatusPhaseTimingsEnvVar opts every STATUS into the phase-timing
// line on stderr.
const reviewStatusPhaseTimingsEnvVar = "LSH_STATUS_PHASE_TIMINGS"

// reviewStatusPhaseTimingsWriter receives the phase-timing line; tests
// replace it.
var reviewStatusPhaseTimingsWriter io.Writer = os.Stderr

// reviewStatusPhaseTimingsEnvEnabled reads the environment opt-in alone. An
// empty or unparsable value is false.
func reviewStatusPhaseTimingsEnvEnabled() bool {
	enabled, err := strconv.ParseBool(strings.TrimSpace(os.Getenv(reviewStatusPhaseTimingsEnvVar)))
	return err == nil && enabled
}

// reviewStatusPhaseTimingsEnabled starts from the environment and lets the
// last --phase-timings flag before "--" decide. An unparsable flag value
// keeps the previous decision.
func reviewStatusPhaseTimingsEnabled(args []string) bool {
	enabled := reviewStatusPhaseTimingsEnvEnabled()
	for _, argument := range args {
		if argument == "--" {
			break
		}
		if argument == "--phase-timings" {
			enabled = true
			continue
		}
		if value, found := strings.CutPrefix(argument, "--phase-timings="); found {
			if parsed, err := strconv.ParseBool(value); err == nil {
				enabled = parsed
			}
		}
	}
	return enabled
}

// emitReviewStatusPhaseTimings writes the one-line timing summary.
func emitReviewStatusPhaseTimings(timings *reviewtransaction.StatusPhaseTimings) {
	if timings == nil || reviewStatusPhaseTimingsWriter == nil {
		return
	}
	_, _ = io.WriteString(reviewStatusPhaseTimingsWriter, timings.Snapshot().FormatSummary()+"\n")
}
