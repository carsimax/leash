package reviewtransaction

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// gitIdentityMemo caches the answers of a few read-only repository identity
// probes for the lifetime of one operation's context. It never outlives that
// context: there is no process-wide cache.
type gitIdentityMemo struct {
	mu      sync.Mutex
	answers map[string][]byte
}

type gitIdentityMemoKey struct{}

// WithGitIdentityMemo returns a context that carries an identity memo. A
// context that already carries one is returned unchanged.
func WithGitIdentityMemo(ctx context.Context) context.Context {
	if gitIdentityMemoFrom(ctx) != nil {
		return ctx
	}
	return context.WithValue(ctx, gitIdentityMemoKey{}, &gitIdentityMemo{answers: map[string][]byte{}})
}

// gitIdentityMemoFrom returns the memo carried by ctx, or nil.
func gitIdentityMemoFrom(ctx context.Context) *gitIdentityMemo {
	if ctx == nil {
		return nil
	}
	memo, _ := ctx.Value(gitIdentityMemoKey{}).(*gitIdentityMemo)
	return memo
}

// gpMemoizedProbeSelectors lists the exact rev-parse argument tails whose
// answers may be memoized.
var gpMemoizedProbeSelectors = map[string]bool{
	"--show-toplevel": true,
	"--show-toplevel --git-common-dir --git-dir": true,
	"--show-object-format":                       true,
}

// gpMemoInvalidatingCommands lists the Git verbs that may change what an
// identity probe answers; any of them clears the whole memo.
var gpMemoInvalidatingCommands = map[string]bool{
	"init":      true,
	"clone":     true,
	"worktree":  true,
	"submodule": true,
	"config":    true,
	"clean":     true,
	"checkout":  true,
	"switch":    true,
	"reset":     true,
	"restore":   true,
	"rm":        true,
	"mv":        true,
}

// gitIdentityProbeKey returns the memo key of a probe, or "" when the
// invocation is not a memoizable probe. The key binds the cleaned absolute
// directory spelling, the argv, and the environment Git would receive.
func gitIdentityProbeKey(repo string, args []string) string {
	if len(args) < 2 || args[0] != "rev-parse" {
		return ""
	}
	if !gpMemoizedProbeSelectors[strings.Join(args[1:], " ")] {
		return ""
	}
	absolute, err := filepath.Abs(repo)
	if err != nil {
		return ""
	}
	environment := sanitizedGitEnvironmentForRun(os.Environ(), nil, false)
	return filepath.Clean(absolute) + "\x00" + strings.Join(args, "\x00") + "\x00" + strings.Join(environment, "\x00")
}

func (memo *gitIdentityMemo) load(key string) ([]byte, bool) {
	memo.mu.Lock()
	defer memo.mu.Unlock()
	answer, ok := memo.answers[key]
	if !ok {
		return nil, false
	}
	return append([]byte(nil), answer...), true
}

func (memo *gitIdentityMemo) store(key string, answer []byte) {
	memo.mu.Lock()
	defer memo.mu.Unlock()
	memo.answers[key] = append([]byte(nil), answer...)
}

// invalidateFor clears every stored answer when args start with a verb that
// can change repository identity. Only the first argument is inspected.
func (memo *gitIdentityMemo) invalidateFor(args []string) {
	if len(args) == 0 || !gpMemoInvalidatingCommands[args[0]] {
		return
	}
	memo.mu.Lock()
	defer memo.mu.Unlock()
	clear(memo.answers)
}
