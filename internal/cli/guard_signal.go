package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/oddsignal"
	"github.com/gentleman-programming/gentle-ai/v5/internal/reviewtransaction"
)

// guardRDDStatus resolves the effective RDD mode and its source for cwd;
// empty strings mean unknown. Tests replace it.
var guardRDDStatus = readRDDStatus

const rddStatusTimeout = 2 * time.Second

func readRDDStatus(cwd string) (string, string) {
	type res struct{ eff, src string }
	ch := make(chan res, 1)
	ctx, cancel := context.WithTimeout(reviewtransaction.WithGitIdentityMemo(context.Background()), rddStatusTimeout)
	defer cancel()
	go func() {
		defer func() { _ = recover() }()
		st, err := ReviewModeStatus(ctx, cwd)
		if err != nil || !reviewModeStatusResolved(st) {
			ch <- res{}
			return
		}
		ch <- res{string(st.Effective), string(st.Source)}
	}()
	select {
	case r := <-ch:
		return r.eff, r.src
	case <-ctx.Done():
		return "", ""
	}
}

func emitHookContext(stdout io.Writer, event string, notices []string) error {
	if len(notices) == 0 {
		return nil
	}
	return json.NewEncoder(stdout).Encode(map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName":     event,
		"additionalContext": strings.Join(notices, "\n"),
	}})
}

// runGuardPostTool is the PostToolUse hook: measured-fact notices for the primary session.
// Every failure is silent and exits nil.
func runGuardPostTool(stdin io.Reader, stdout, stderr io.Writer) (err error) {
	defer recoverGuardSignal("post-tool", stderr, &err)
	var in oddsignal.Input
	if e := json.NewDecoder(io.LimitReader(stdin, maxGuardPayloadBytes)).Decode(&in); e != nil {
		if e != io.EOF {
			_, _ = fmt.Fprintf(stderr, "lsh guard: ignoring unreadable hook payload: %v\n", e)
		}
		return nil
	}
	if in.AgentID != "" {
		return nil
	}
	store, e := oddsignal.DefaultStore()
	if e != nil {
		return nil
	}
	st := store.Load(in.SessionID)
	notices := oddsignal.PostTool(in, &st, oddsignal.Deps{})
	if store.Save(in.SessionID, st) != nil { // no session id or unwritable: the budget cannot persist, stay silent
		return nil
	}
	store.Prune(time.Now())
	return emitHookContext(stdout, "PostToolUse", notices)
}

// runGuardPrompt is the UserPromptSubmit hook: it starts a new turn budget and adds the RDD status line.
func runGuardPrompt(stdin io.Reader, stdout, stderr io.Writer) (err error) {
	defer recoverGuardSignal("prompt", stderr, &err)
	var in struct {
		SessionID string `json:"session_id"`
		Cwd       string `json:"cwd"`
		AgentID   string `json:"agent_id"`
	}
	if e := json.NewDecoder(io.LimitReader(stdin, maxGuardPayloadBytes)).Decode(&in); e != nil {
		if e != io.EOF {
			_, _ = fmt.Fprintf(stderr, "lsh guard: ignoring unreadable hook payload: %v\n", e)
		}
		return nil
	}
	if in.AgentID != "" {
		return nil
	}
	if store, e := oddsignal.DefaultStore(); e == nil {
		st := store.Load(in.SessionID)
		st.ResetTurn()
		_ = store.Save(in.SessionID, st)
	}
	cwd := in.Cwd
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	eff, src := guardRDDStatus(cwd)
	return emitHookContext(stdout, "UserPromptSubmit", []string{oddsignal.RDDStatusLine(eff, src)})
}

// A panic would exit 2, which Claude Code treats as blocking; fail open instead.
func recoverGuardSignal(name string, stderr io.Writer, err *error) {
	if r := recover(); r != nil {
		_, _ = fmt.Fprintf(stderr, "lsh guard: %s panicked, no notice: %v\n", name, r)
		*err = nil
	}
}
