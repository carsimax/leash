package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/guard"
	"github.com/gentleman-programming/gentle-ai/v5/internal/oddsignal"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// rddStatusTimeout bounds how long the default status reader waits.
const rddStatusTimeout = 2 * time.Second

// guardRDDStatus reports the effective review mode of cwd and its source, or
// two empty strings when the mode is unknown.
var guardRDDStatus = defaultRDDStatus

func defaultRDDStatus(cwd string) (effective, source string) {
	ctx, cancel := context.WithTimeout(reviewtransaction.WithGitIdentityMemo(context.Background()), rddStatusTimeout)
	defer cancel()

	type answer struct{ effective, source string }
	// Buffered so an abandoned lookup can still deliver and exit.
	answers := make(chan answer, 1)
	go func() {
		defer func() {
			if recover() != nil {
				answers <- answer{}
			}
		}()
		status, err := ReviewModeStatus(ctx, cwd)
		if err != nil || !reviewModeStatusResolved(status) {
			answers <- answer{}
			return
		}
		answers <- answer{string(status.Effective), string(status.Source)}
	}()

	select {
	case got := <-answers:
		return got.effective, got.source
	case <-ctx.Done():
		return "", ""
	}
}

func runGuardPostTool(stdin io.Reader, stdout, stderr io.Writer) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			_, _ = fmt.Fprintf(stderr, "lsh guard: post-tool panicked, no notice: %v\n", recovered)
			err = nil
		}
	}()
	var in oddsignal.Input
	if decodeErr := decodeHookInput(stdin, &in); decodeErr != nil {
		if !errors.Is(decodeErr, io.EOF) {
			reportUnreadablePayload(stderr, decodeErr)
		}
		return nil
	}

	var notices []string
	if advisory := guard.InjectionAdvisory(in.ToolName, in.ToolInput, responseText(in.ToolResponse)); advisory != "" {
		notices = append(notices, advisory)
	}
	if in.AgentID == "" {
		notices = append(notices, primarySessionNotices(in)...)
	}
	if len(notices) > 0 {
		writeHookContext(stdout, "PostToolUse", strings.Join(notices, "\n"))
	}
	return nil
}

// primarySessionNotices applies the ODD signals to the session state. Notices
// count only when the updated state was saved.
func primarySessionNotices(in oddsignal.Input) []string {
	store, err := oddsignal.DefaultStore()
	if err != nil {
		return nil
	}
	state := store.Load(in.SessionID)
	notices := oddsignal.PostTool(in, &state, oddsignal.Deps{})
	if store.Save(in.SessionID, state) != nil {
		return nil
	}
	store.Prune(time.Now())
	return notices
}

// responseText joins every string found in a tool response by newlines:
// object members in key order, array items in order.
func responseText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	var texts []string
	collectStrings(value, &texts)
	return strings.Join(texts, "\n")
}

func collectStrings(value any, texts *[]string) {
	switch typed := value.(type) {
	case string:
		*texts = append(*texts, typed)
	case []any:
		for _, item := range typed {
			collectStrings(item, texts)
		}
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			collectStrings(typed[key], texts)
		}
	}
}

type promptInput struct {
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	AgentID   string `json:"agent_id"`
}

func runGuardPrompt(stdin io.Reader, stdout, stderr io.Writer) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			_, _ = fmt.Fprintf(stderr, "lsh guard: prompt panicked, no notice: %v\n", recovered)
			err = nil
		}
	}()
	var in promptInput
	if decodeErr := decodeHookInput(stdin, &in); decodeErr != nil {
		if !errors.Is(decodeErr, io.EOF) {
			reportUnreadablePayload(stderr, decodeErr)
		}
		return nil
	}
	if in.AgentID != "" {
		return nil
	}

	if store, storeErr := oddsignal.DefaultStore(); storeErr == nil {
		state := store.Load(in.SessionID)
		state.ResetTurn()
		_ = store.Save(in.SessionID, state)
	}

	cwd := in.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	effective, source := guardRDDStatus(cwd)
	writeHookContext(stdout, "UserPromptSubmit", oddsignal.RDDStatusLine(effective, source))
	return nil
}
