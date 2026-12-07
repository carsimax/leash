//go:build real_agent_e2e

// This file needs lsh's real agent detection to find an installed claude on
// PATH, because install refuses to configure a runtime that is missing. It
// is therefore left out of the plain `go test ./...` sweep; run it with
// `go test -tags real_agent_e2e ./e2e/organicruntime`.

package organicruntime_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// k8RoutingGuidanceRequired is the ODD routing guidance an installed agent
// must receive.
var k8RoutingGuidanceRequired = []string{
	"Organic Driven Development",
	"Direct inline",
	"Delegated direct",
	"when a relevant runnable deterministic test and clear expected outcome exist",
	"observe RED before implementation, implement GREEN, then refactor while tests stay green",
	"For passive documentation, unavailable runners, or no meaningful runnable RED",
	"run proportionate functional or structural checks",
}

// k8RoutingGuidanceRDD is the review-mode switch guidance.
var k8RoutingGuidanceRDD = []string{
	"lsh review mode enable|disable|status",
	"disabled/unmanaged",
}

func TestOrganicConfiguredAgentReceivesRoutingGuidanceRealAgents(t *testing.T) {
	t.Parallel()
	rows := []struct {
		name  string
		agent string
		path  string
	}{
		{name: "markdown section", agent: "claude-code", path: ".claude/CLAUDE.md"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			workspace := t.TempDir()
			home := t.TempDir()
			if _, err := organicGitOutput(context.Background(), workspace, "init", "--quiet", "--initial-branch=main", "."); err != nil {
				t.Fatal(err)
			}

			stdout, stderr, err := runOrganicCommand(t, organicBinary, workspace, organicEnvironment(home),
				"install", "--agent", row.agent, "--scope", "workspace", "--components", "permissions")
			if err != nil {
				t.Fatalf("install %s: %v\nstdout:\n%s\nstderr:\n%s", row.agent, err, stdout, stderr)
			}

			path := filepath.Join(workspace, row.path)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("configured agent %s received no routing guidance at %s: %v", row.agent, path, err)
			}
			for _, fragment := range append(append([]string{}, k8RoutingGuidanceRequired...), k8RoutingGuidanceRDD...) {
				if !k8Contains(string(data), fragment) {
					t.Fatalf("routing guidance for %s omits %q:\n%s", row.agent, fragment, data)
				}
			}
		})
	}
}
