package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// TestFreshSyncWritesNoRetiredWorkflowReferences extends the embedded-asset
// and rendered-guidance ratchets to every byte a sync writes for each agent:
// skills, MCP and runtime configs, and agent YAML at any nesting level (Kimi
// agent specs included). The home starts empty, so any match was written by
// Gentle AI itself. Backup snapshots are excluded because they copy prior
// bytes rather than produce new ones. OpenCode runs against both runtime
// majors because each writes a different settings shape.
func TestFreshSyncWritesNoRetiredWorkflowReferences(t *testing.T) {
	components := []model.ComponentID{}
	for _, component := range catalog.MVPComponents() {
		components = append(components, component.ID)
	}
	var cases []model.AgentID
	for _, agent := range catalog.AllAgents() {
		if agent.ID == model.AgentConductor {
			continue // Catalog-only: sync has no target for it.
		}
		cases = append(cases, agent.ID)
	}
	for _, agentID := range cases {
		t.Run(string(agentID), func(t *testing.T) {
			home := t.TempDir()
			setSyncTestHome(t, home)
			if err := state.Write(home, state.InstallState{
				InstalledAgents: []string{string(agentID)}, SelectionConfigured: true,
				Components: components, Persona: string(model.PersonaGentleman),
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := RunSync([]string{"--agents", string(agentID)}); err != nil {
				t.Fatalf("RunSync() error = %v", err)
			}
			backups := filepath.Join(home, ".gentle-ai", "backups")
			scanned := 0
			err := filepath.WalkDir(home, func(path string, entry fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if path == backups {
					return filepath.SkipDir
				}
				if retiredWorkflowText.MatchString(entry.Name()) {
					t.Errorf("sync wrote a path naming a retired workflow: %s", path)
				}
				if entry.IsDir() {
					return nil
				}
				data, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				// The state file this test seeded proves nothing about what sync wrote.
				if path != state.Path(home) {
					scanned++
				}
				for index, line := range strings.Split(string(data), "\n") {
					if retiredWorkflowText.MatchString(line) {
						t.Errorf("%s:%d: sync wrote a retired workflow reference: %s", path, index+1, strings.TrimSpace(line))
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if scanned == 0 {
				t.Fatal("sync wrote no files to scan")
			}
		})
	}
}
