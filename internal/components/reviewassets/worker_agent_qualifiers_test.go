package reviewassets_test

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
)

// Breaks guarded: dropping the Bash restriction from lsh-work, or losing the
// verifier's scope, floor-guard command or rejected-command invariant from
// lsh-verify or the shared verify method (a rewrite that keeps the prose
// readable but drops the qualifier).
func TestWorkerAgentQualifiersSurviveRewrite(t *testing.T) {
	t.Parallel()
	cases := map[string][]string{
		"claude/agents/lsh-work.md": {
			"Bash is used only for safe working-tree inspection and the commands the parent authorized",
			"only with the project name the parent passes",
		},
		"claude/agents/lsh-verify.md": {
			"Scope is the assigned unit plus the interactions it affects",
			"lsh guard floor --cwd <workspace> --base-ref <baseline commit>",
			"stored data stays byte-identical",
		},
		"skills/_shared/verify-method.md": {
			"Scope is the assigned unit plus the interactions it affects",
			"lsh guard floor --cwd <workspace> --base-ref <baseline commit>",
			"stored data stays byte-identical",
		},
	}
	for path, wants := range cases {
		data, err := fs.ReadFile(assets.FS, path)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range wants {
			if !strings.Contains(string(data), want) {
				t.Errorf("%s lacks %q", path, want)
			}
		}
	}
}
