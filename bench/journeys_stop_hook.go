package main

import (
	"fmt"
	"strings"
)

// Stop-hook stdin payloads. Their cwd is empty because Step.Stdin is a
// literal; the sandbox path reaches the hook through --cwd.
const (
	b4SessionStartPayload = `{"session_id":"bench-stop-hook","hook_event_name":"SessionStart","source":"startup"}`
	b4StopPayload         = `{"session_id":"bench-stop-hook","cwd":"","hook_event_name":"Stop","stop_hook_active":false}`
	b4ActiveStopPayload   = `{"session_id":"bench-stop-hook","cwd":"","hook_event_name":"Stop","stop_hook_active":true}`
)

// b4StopHookExitedCleanly fails unless the hook exited 0.
func b4StopHookExitedCleanly(observation Observation) error {
	if observation.ExitCode != 0 {
		return fmt.Errorf("stop-hook exited %d, want 0: %s", observation.ExitCode, observation.Stderr)
	}
	return nil
}

// b4StopHookSilent requires a clean exit with nothing on stdout.
func b4StopHookSilent(when string) func(*Sandbox, Observation) error {
	return func(_ *Sandbox, observation Observation) error {
		if err := b4StopHookExitedCleanly(observation); err != nil {
			return err
		}
		if strings.TrimSpace(observation.Stdout) != "" {
			return fmt.Errorf("expected empty stdout %s, got: %s", when, observation.Stdout)
		}
		return nil
	}
}

// b4StopHookBlocks requires a block decision that names the STATUS route.
func b4StopHookBlocks(_ *Sandbox, observation Observation) error {
	if err := b4StopHookExitedCleanly(observation); err != nil {
		return err
	}
	for _, want := range []string{`"decision":"block"`, "lsh review start"} {
		if !strings.Contains(observation.Stdout, want) {
			return fmt.Errorf("stdout missing %q: %s", want, observation.Stdout)
		}
	}
	return nil
}

// stopHookJourneys drives the Claude Code Stop hook through a session.
func stopHookJourneys() []Journey {
	hook := func(name, stdin string, after func(*Sandbox, Observation) error) Step {
		return Step{Name: name, Args: productArgs("review", "stop-hook", "--agent", "claude-code"), Stdin: stdin, After: after}
	}
	return []Journey{{
		ID:     "j125-claude-code-stop-hook-reminds-once-per-candidate",
		Title:  "Claude Code Stop hook reminds once per session and candidate",
		Source: "#4064: the hook hands the agent the STATUS preflight route instead of letting it report completion silently",
		Review: reviewOptedIn,
		Steps: []Step{
			b4FixtureStep("fixture: repo", baseRepo),
			hook("SessionStart baselines the clean repository silently", b4SessionStartPayload, b4StopHookSilent("on SessionStart")),
			b4FixtureStep("fixture: stage high-risk code", stageAuthCode),
			hook("an unreviewed candidate blocks with the STATUS preflight route", b4StopPayload, func(sandbox *Sandbox, observation Observation) error {
				return b4StopHookBlocks(sandbox, observation)
			}),
			hook("the same session and candidate is reminded only once", b4StopPayload, b4StopHookSilent("on the repeat reminder")),
			hook("an active Stop hook never reminds", b4ActiveStopPayload, b4StopHookSilent("while stop_hook_active is true")),
		},
	}}
}
