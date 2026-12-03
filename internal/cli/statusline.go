package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/contextbridge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/oddsignal"
)

// RunStatusline implements `lsh statusline --segment`.
func RunStatusline(args []string, stdout io.Writer) error {
	return runStatusline(args, os.Stdin, stdout)
}

// runStatusline prints one short segment for Claude Code's statusLine JSON on
// stdin. Bad or empty input prints nothing and exits 0; it never edits settings.
func runStatusline(args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) != 1 || args[0] != "--segment" {
		return errors.New("usage: lsh statusline --segment (reads Claude Code statusLine JSON on stdin)")
	}
	defer func() { _ = recover() }()
	var in struct {
		SessionID string `json:"session_id"`
		Cwd       string `json:"cwd"`
		Cost      struct {
			USD *float64 `json:"total_cost_usd"`
		} `json:"cost"`
		ContextWindow *struct {
			Used    *float64 `json:"used_percentage"`
			Left    *float64 `json:"remaining_percentage"`
			WinSize int64    `json:"context_window_size"`
		} `json:"context_window"`
	}
	if json.NewDecoder(io.LimitReader(stdin, maxGuardPayloadBytes)).Decode(&in) != nil {
		return nil
	}
	if cw := in.ContextWindow; cw != nil {
		// Bridge for the post-tool hook tiers; failures are silent.
		_ = contextbridge.Write(in.SessionID, cw.Used, cw.Left, cw.WinSize, time.Now())
	}
	var parts []string
	if store, err := oddsignal.DefaultStore(); err == nil {
		if p := store.Load(in.SessionID).Phase; p != "" {
			parts = append(parts, "ODD "+p)
		}
	}
	cwd := in.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	if eff, _ := guardRDDStatus(cwd); eff == "on" || eff == "off" {
		parts = append(parts, "RDD "+eff)
	}
	if in.Cost.USD != nil {
		parts = append(parts, fmt.Sprintf("$%.2f", *in.Cost.USD))
	}
	if len(parts) > 0 {
		_, _ = fmt.Fprintln(stdout, strings.Join(parts, " · "))
	}
	return nil
}
