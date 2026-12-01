package reviewtransaction

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// gitIdentityMemo remembers, for ONE top-level operation, the successful
// answers of the read-only repository-identity probes (which worktree root,
// which git dirs, which object format). One review operation asks the same
// question about the same directory dozens of times; the answer cannot change
// underneath it except through the Git commands invalidated below.
//
// It lives only in a context.Context installed by the operation's entry point
// (WithGitIdentityMemo), never in package state, so a context without it
// behaves exactly as before. Only successes are stored.
type gitIdentityMemo struct {
	mu      sync.Mutex
	answers map[string][]byte
}

type gitIdentityMemoKey struct{}

// WithGitIdentityMemo returns ctx carrying a fresh per-operation memo, or ctx
// itself when it already carries one.
func WithGitIdentityMemo(ctx context.Context) context.Context {
	if _, ok := ctx.Value(gitIdentityMemoKey{}).(*gitIdentityMemo); ok {
		return ctx
	}
	return context.WithValue(ctx, gitIdentityMemoKey{}, &gitIdentityMemo{answers: map[string][]byte{}})
}

func gitIdentityMemoFrom(ctx context.Context) *gitIdentityMemo {
	memo, _ := ctx.Value(gitIdentityMemoKey{}).(*gitIdentityMemo)
	return memo
}

// gitIdentityProbeKey returns the memo key for exactly the read-only identity
// selectors, or "" for any other command. The key carries the absolute
// directory, the exact argv and the environment Git would actually receive
// (GIT_DIR, GIT_WORK_TREE, GIT_CEILING_DIRECTORIES, PATH, ... as sanitized).
func gitIdentityProbeKey(repo string, args []string) string {
	if len(args) < 2 || args[0] != "rev-parse" {
		return ""
	}
	switch strings.Join(args[1:], " ") {
	case "--show-toplevel", "--show-toplevel --git-common-dir --git-dir", "--show-object-format":
	default:
		return ""
	}
	abs, err := filepath.Abs(repo)
	if err != nil {
		return ""
	}
	env := sanitizedGitEnvironmentForRun(os.Environ(), nil, false)
	return filepath.Clean(abs) + "\x00" + strings.Join(args, "\x00") + "\x00" + strings.Join(env, "\x00")
}

func (memo *gitIdentityMemo) load(key string) ([]byte, bool) {
	memo.mu.Lock()
	defer memo.mu.Unlock()
	answer, ok := memo.answers[key]
	return append([]byte(nil), answer...), ok
}

func (memo *gitIdentityMemo) store(key string, answer []byte) {
	memo.mu.Lock()
	defer memo.mu.Unlock()
	memo.answers[key] = append([]byte(nil), answer...)
}

// invalidateFor drops every answer when a Git command that can create,
// move or re-home a repository or worktree runs through this boundary.
func (memo *gitIdentityMemo) invalidateFor(args []string) {
	if len(args) == 0 {
		return
	}
	switch args[0] {
	case "init", "clone", "worktree", "submodule", "config", "clean", "checkout", "switch", "reset", "restore", "rm", "mv":
		memo.mu.Lock()
		clear(memo.answers)
		memo.mu.Unlock()
	}
}
