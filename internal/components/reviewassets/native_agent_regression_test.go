package reviewassets

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// TestNativeAgentRenderStaysStableForExistingRuntimes pins the rendered
// native agents and their target directory for runtimes that already shipped
// them, so adding another runtime cannot change their output. Update a digest
// only when that runtime's agent assets or rendering intentionally change.
func TestNativeAgentRenderStaysStableForExistingRuntimes(t *testing.T) {
	t.Parallel()

	home := filepath.FromSlash("/home/user")
	cases := []struct {
		agent      model.AgentID
		dir        string
		wantDigest string
	}{
		{model.AgentClaudeCode, filepath.Join(home, ".claude", "agents"), "sha256:c43994f975747c52e52e917052fdfb84ad00dde04a9614975685b406e5c3e992"},
	}
	for _, tc := range cases {
		t.Run(string(tc.agent), func(t *testing.T) {
			t.Parallel()

			adapter, err := agents.NewAdapter(tc.agent)
			if err != nil {
				t.Fatal(err)
			}
			if got := adapter.SubAgentsDir(home); got != tc.dir {
				t.Fatalf("SubAgentsDir() = %q, want %q", got, tc.dir)
			}
			sum := sha256.New()
			for _, name := range NativeAgentManifest[tc.agent] {
				content, err := renderNativeAgent(adapter, name, InstallOptions{})
				if err != nil {
					t.Fatal(err)
				}
				fmt.Fprintf(sum, "%s\x00%s\x00", name, content)
			}
			if got := fmt.Sprintf("sha256:%x", sum.Sum(nil)); got != tc.wantDigest {
				t.Fatalf("rendered native agents digest = %q, want %q", got, tc.wantDigest)
			}
		})
	}
}
