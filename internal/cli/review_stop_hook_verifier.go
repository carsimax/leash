package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"

	"github.com/gentleman-programming/gentle-ai/v5/internal/guard"
)

// Ported from gentle-shell lib/verifier-settle-reminder.ts: verifier admission
// only gates a launch that happens, so a turn can declare `Risk: item N` and end
// without attempting the independent verifier. Such a turn gets one reminder;
// stop_hook_active keeps it to one per prompt.

const maxTranscriptLineBytes = 16 << 20

func verifierSettleReminderText(item int) string {
	return fmt.Sprintf("Verification reminder: your final message declares `Risk: item %d`, but no independent verifier was launched for this prompt. Now launch `lsh-verify` with the `Risk: item %d` line in its prompt. A user's visual or manual approval does not replace technical verification. If verification is unavailable, report the missing proof and do not claim the change complete.", item, item)
}

type transcriptEntry struct {
	Type        string `json:"type"`
	IsSidechain bool   `json:"isSidechain"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type transcriptPart struct {
	Type  string         `json:"type"`
	Text  string         `json:"text"`
	Name  string         `json:"name"`
	Input map[string]any `json:"input"`
}

// verifierSettleReminder returns the reminder due for the current prompt of the
// primary transcript, or "" when none is due or the transcript is unreadable.
func verifierSettleReminder(transcriptPath string) string {
	if transcriptPath == "" {
		return ""
	}
	f, err := os.Open(transcriptPath)
	if err != nil {
		return ""
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64<<10), maxTranscriptLineBytes)
	var finalText string
	attempted := false
	for scanner.Scan() {
		var e transcriptEntry
		if json.Unmarshal(scanner.Bytes(), &e) != nil || e.IsSidechain {
			continue
		}
		switch e.Type {
		case "user":
			// A plain-text user message starts a new prompt; tool results do not.
			var text string
			if json.Unmarshal(e.Message.Content, &text) == nil {
				finalText, attempted = "", false
			}
		case "assistant":
			var parts []transcriptPart
			if json.Unmarshal(e.Message.Content, &parts) != nil {
				continue
			}
			text := ""
			for _, p := range parts {
				switch p.Type {
				case "text":
					text += p.Text
				case "tool_use":
					if (p.Name == "Agent" || p.Name == "Task") && p.Input["subagent_type"] == "lsh-verify" {
						attempted = true
					}
				}
			}
			if text != "" {
				finalText = text
			}
		}
	}
	if attempted || finalText == "" {
		return ""
	}
	item, ok := guard.DeclaredHighRiskItem(finalText)
	if !ok {
		return ""
	}
	return verifierSettleReminderText(item)
}
