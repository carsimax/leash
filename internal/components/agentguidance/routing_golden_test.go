package agentguidance_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
)

// The routing goldens pin the exact bytes RenderRouting emits per runtime, so a
// runtime-specific branch cannot move another runtime's guidance unnoticed.
//
// Regenerate after an intended canon change with
//
//	go test ./internal/components/agentguidance -run '^TestRenderRoutingMatchesGoldens$' -update
const (
	routingDigestsFile = "testdata/routing-sha256.json"
)

// update rewrites the routing digests and the skill-routing eval baseline.
var update = flag.Bool("update", false, "rewrite the routing digests and the skill-routing eval baseline")

func TestRenderRoutingMatchesGoldens(t *testing.T) {
	digests := map[string]string{}
	for _, agent := range catalog.AllAgents() {
		rendered, err := agentguidance.RenderRoutingMode(agent.ID, false)
		if err != nil {
			t.Fatalf("RenderRoutingMode(%q, false) error = %v", agent.ID, err)
		}
		sum := sha256.Sum256([]byte(rendered))
		digests[string(agent.ID)] = hex.EncodeToString(sum[:])
	}
	encoded, err := json.MarshalIndent(digests, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	encoded = append(encoded, '\n')

	if *update {
		if err := os.MkdirAll(filepath.Dir(routingDigestsFile), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(routingDigestsFile, encoded, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}

	current, err := os.ReadFile(routingDigestsFile)
	if err != nil {
		t.Fatalf("read %s: %v (run with -update to create it)", routingDigestsFile, err)
	}
	var want map[string]string
	if err := json.Unmarshal(current, &want); err != nil {
		t.Fatalf("decode %s: %v", routingDigestsFile, err)
	}
	if len(want) != len(digests) {
		t.Errorf("%s pins %d runtimes, RenderRouting covers %d", routingDigestsFile, len(want), len(digests))
	}
	for agent, got := range digests {
		if want[agent] != got {
			t.Errorf("RenderRoutingMode(%q, false) sha256 = %s, golden %s", agent, got, want[agent])
		}
	}
}
