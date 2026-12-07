package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/contextbridge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/oddsignal"
)

const statuslineUsage = "usage: lsh statusline --segment (reads Claude Code statusLine JSON on stdin)"

type statuslineInput struct {
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	Cost      *struct {
		TotalCostUSD *float64 `json:"total_cost_usd"`
	} `json:"cost"`
	ContextWindow *struct {
		UsedPercentage      *float64 `json:"used_percentage"`
		RemainingPercentage *float64 `json:"remaining_percentage"`
		ContextWindowSize   int64    `json:"context_window_size"`
	} `json:"context_window"`
}

// RunStatusline runs `lsh statusline --segment` with the process stdin.
func RunStatusline(args []string, stdout io.Writer) error {
	return runStatusline(args, os.Stdin, stdout)
}

// runStatusline prints one status-line segment. Anything but a usage error
// ends silently with nil, a panic included.
func runStatusline(args []string, stdin io.Reader, stdout io.Writer) (err error) {
	if len(args) != 1 || args[0] != "--segment" {
		return errors.New(statuslineUsage)
	}
	defer func() {
		if recover() != nil {
			err = nil
		}
	}()

	var in statuslineInput
	if decodeHookInput(stdin, &in) != nil {
		return nil
	}
	if window := in.ContextWindow; window != nil {
		_ = contextbridge.Write(in.SessionID, window.UsedPercentage, window.RemainingPercentage, window.ContextWindowSize, time.Now())
	}

	var parts []string
	if store, storeErr := oddsignal.DefaultStore(); storeErr == nil {
		if phase := store.Load(in.SessionID).Phase; phase != "" {
			parts = append(parts, "ODD "+phase)
		}
	}
	cwd := in.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	if effective, _ := guardRDDStatus(cwd); effective == "on" || effective == "off" {
		parts = append(parts, "RDD "+effective)
	}
	if in.Cost != nil && in.Cost.TotalCostUSD != nil {
		parts = append(parts, fmt.Sprintf("$%.2f", *in.Cost.TotalCostUSD))
	}
	if len(parts) > 0 {
		_, _ = fmt.Fprintln(stdout, strings.Join(parts, " · "))
	}
	return nil
}
