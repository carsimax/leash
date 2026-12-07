package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"github.com/gentleman-programming/gentle-ai/v5/internal/guard"
)

// maxTranscriptLineBytes is the longest transcript line the verifier scan
// reads; the scan stops silently at a longer one.
const maxTranscriptLineBytes = 16 << 20

const verifierSettleReminderText = "Verification reminder: your final message declares `Risk: item %d`, but no independent verifier was launched for this prompt. Now launch `lsh-verify` with the `Risk: item %d` line in its prompt. A user's visual or manual approval does not replace technical verification. If verification is unavailable, report the missing proof and do not claim the change complete."

const r9VerifierSubagent = "lsh-verify"

// transcriptEntry is the part of one Claude Code transcript line the scan reads.
type transcriptEntry struct {
	Type        string `json:"type"`
	IsSidechain bool   `json:"isSidechain"`
	Message     struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

// transcriptPart is one content part of a message.
type transcriptPart struct {
	Type  string          `json:"type"`
	Text  string          `json:"text"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

// verifierSettleReminder returns the verifier reminder for the latest prompt
// of the transcript, or "" when none is due.
func verifierSettleReminder(transcriptPath string) string {
	if transcriptPath == "" {
		return ""
	}
	file, err := os.Open(transcriptPath)
	if err != nil {
		return ""
	}
	defer file.Close()

	var finalText string
	attempted := false
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), maxTranscriptLineBytes)
	for scanner.Scan() {
		var entry transcriptEntry
		if json.Unmarshal(scanner.Bytes(), &entry) != nil || entry.IsSidechain {
			continue
		}
		switch entry.Type {
		case "user":
			if isPromptContent(entry.Message.Content) {
				finalText = ""
				attempted = false
			}
		case "assistant":
			text, launched := r9AssistantTurn(entry.Message.Content)
			if text != "" {
				finalText = text
			}
			if launched {
				attempted = true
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
	return fmt.Sprintf(verifierSettleReminderText, item, item)
}

// isPromptContent reports a typed prompt: a JSON string, or parts with at
// least one text part. Tool-result-only content is not a prompt.
func isPromptContent(content json.RawMessage) bool {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return true
	}
	var parts []transcriptPart
	if json.Unmarshal(content, &parts) != nil {
		return false
	}
	for _, part := range parts {
		if part.Type == "text" {
			return true
		}
	}
	return false
}

// r9AssistantTurn returns the concatenated text of an assistant message and
// whether it launched the independent verifier.
func r9AssistantTurn(content json.RawMessage) (string, bool) {
	var parts []transcriptPart
	if json.Unmarshal(content, &parts) != nil {
		return "", false
	}
	var text string
	launched := false
	for _, part := range parts {
		switch part.Type {
		case "text":
			text += part.Text
		case "tool_use":
			if (part.Name == "Agent" || part.Name == "Task") && r9SubagentType(part.Input) == r9VerifierSubagent {
				launched = true
			}
		}
	}
	return text, launched
}

func r9SubagentType(input json.RawMessage) string {
	var fields struct {
		SubagentType string `json:"subagent_type"`
	}
	if json.Unmarshal(input, &fields) != nil {
		return ""
	}
	return fields.SubagentType
}

// writeStopHookOutput prints the Stop decision: the review reminder as is,
// the verifier reminder alone, or both merged into one block.
func writeStopHookOutput(stdout io.Writer, verifier, review string) error {
	if verifier == "" {
		if review == "" {
			return nil
		}
		_, err := io.WriteString(stdout, review)
		return err
	}
	decision := map[string]string{"decision": r9DecisionBlock, "reason": verifier}
	if review != "" {
		var merged map[string]string
		if err := json.Unmarshal([]byte(review), &merged); err != nil {
			return err
		}
		merged["reason"] = verifier + "\n\n" + merged["reason"]
		decision = merged
	}
	line, err := json.Marshal(decision)
	if err != nil {
		return err
	}
	_, err = stdout.Write(append(line, '\n'))
	return err
}
