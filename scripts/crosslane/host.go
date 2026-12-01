package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/cli"
)

// hostCommandTimeout bounds every command a lane runs, so a stalled provider
// surfaces as a bounded lane failure instead of hanging the battery.
const hostCommandTimeout = 12 * time.Minute

// mergeEnvironment overlays overrides onto the inherited environment,
// replacing any variable both define so no consumer-dependent duplicate-key
// resolution can leak the inherited value through.
func mergeEnvironment(overrides []string) []string {
	overridden := make(map[string]bool, len(overrides))
	for _, entry := range overrides {
		if name, _, found := strings.Cut(entry, "="); found {
			overridden[name] = true
		}
	}
	merged := make([]string, 0, len(os.Environ())+len(overrides))
	for _, entry := range os.Environ() {
		if name, _, found := strings.Cut(entry, "="); found && overridden[name] {
			continue
		}
		merged = append(merged, entry)
	}
	return append(merged, overrides...)
}

// runEnv mirrors run with a bounded timeout and per-lane environment
// overrides replacing their inherited counterparts.
func (b *battery) runEnv(dir string, env []string, args ...string) (string, string, int) {
	ctx, cancel := context.WithTimeout(context.Background(), hostCommandTimeout)
	defer cancel()
	command := exec.CommandContext(ctx, b.binary, args...)
	// Force Wait to close the stdout/stderr pipes after kill so grandchild
	// processes holding them open cannot block past the context cancel.
	command.WaitDelay = 30 * time.Second
	command.Dir = dir
	overrides := append([]string(nil), env...)
	if b.sandboxHome != "" {
		supplied := make(map[string]bool, len(overrides))
		for _, entry := range overrides {
			if name, _, found := strings.Cut(entry, "="); found {
				supplied[name] = true
			}
		}
		for _, name := range []string{"HOME", "USERPROFILE"} {
			if !supplied[name] {
				overrides = append(overrides, name+"="+b.sandboxHome)
			}
		}
	}
	if len(overrides) > 0 {
		command.Env = mergeEnvironment(overrides)
	}
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err := command.Run()
	code := 0
	if err != nil {
		code = 1
		if exit, ok := err.(*exec.ExitError); ok {
			code = exit.ExitCode()
		}
		if ctx.Err() != nil {
			return stdout.String(), fmt.Sprintf("timed out after %s: %s", hostCommandTimeout, stderr.String()), code
		}
	}
	return stdout.String(), stderr.String(), code
}

// runJSONEnv mirrors runJSON over runEnv.
func (b *battery) runJSONEnv(source, dir string, env []string, args ...string) (map[string]any, string, int) {
	stdout, stderr, code := b.runEnv(dir, env, args...)
	trimmed := strings.TrimSpace(stdout)
	if trimmed == "" {
		return nil, stderr, code
	}
	doc := b.record(source, []byte(trimmed))
	return doc, stderr, code
}

// statusEnv mirrors status with the lane's isolated environment.
func (b *battery) statusEnv(repo, agent string, env []string) (map[string]any, string, int) {
	doc, stderr, code := b.runJSONEnv("status", repo, env, b.statusArgs(repo, agent)...)
	if err := b.admitStatusScope(repo, doc); err != nil {
		return nil, err.Error(), 1
	}
	return doc, stderr, code
}

// runCommandLineEnv mirrors runCommandLine over runEnv with the product's
// quoting-aware splitter. Structured closures use runTransitionExecution instead.
func (b *battery) runCommandLineEnv(source, dir string, env []string, command string) (map[string]any, string, int) {
	words, err := cli.SplitPrintedCommandWords(command)
	if err != nil || len(words) < 2 || words[0] != "gentle-ai" {
		return nil, fmt.Sprintf("unexpected provider command %q", command), 1
	}
	return b.runJSONEnv(source, dir, env, words[1:]...)
}

// argumentTokens returns a collect input's provider-rendered argument tokens
// verbatim ("--name=value"), the exact argv the negotiated contract binds.
func argumentTokens(input map[string]any) []string {
	tokens := make([]string, 0)
	arguments, _ := input["arguments"].([]any)
	for _, raw := range arguments {
		argument, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if token, _ := argument["token"].(string); token != "" {
			tokens = append(tokens, token)
		}
	}
	return tokens
}

func hasArgument(input map[string]any, name string) bool {
	arguments, _ := input["arguments"].([]any)
	for _, raw := range arguments {
		if argument, ok := raw.(map[string]any); ok && argument["name"] == name {
			return true
		}
	}
	return false
}

// hostCorrectionReentry follows the provider-owned status continuation from a
// final correction_required capture. Hosts must never rebuild its selectors.
func (b *battery) hostCorrectionReentry(lane, check, repo string, env []string, closure map[string]any) bool {
	status, stderr, code := b.statusFromClosureEnv(repo, env, closure)
	if code != 0 || getString(status, "next_transition", "reason_code") != "correction_plan_required" {
		b.fail(lane, check, fmt.Sprintf("closure continuation exit=%d reason=%q %s", code, getString(status, "next_transition", "reason_code"), firstLine(stderr)))
		return false
	}
	b.pass(lane, check, "provider closure status_continuation re-entered correction planning without host selector reconstruction")
	return true
}
