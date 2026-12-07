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

// A fresh sync into an empty HOME must not write any byte or path that names a
// retired workflow, for any agent. Backups are skipped because they copy
// whatever bytes existed before.
func TestFreshSyncWritesNoRetiredWorkflowReferences(t *testing.T) {
	for _, agent := range catalog.AllAgents() {
		id := string(agent.ID)
		t.Run(id, func(t *testing.T) {
			home := t.TempDir()
			setSyncTestHome(t, home)

			var components []model.ComponentID
			for _, component := range catalog.MVPComponents() {
				components = append(components, component.ID)
			}
			if err := state.Write(home, state.InstallState{
				InstalledAgents:     []string{id},
				SelectionConfigured: true,
				Components:          components,
				Persona:             "gentleman",
			}); err != nil {
				t.Fatal(err)
			}

			if _, err := RunSync([]string{"--agents", id}); err != nil {
				t.Fatalf("RunSync() error = %v", err)
			}

			backups := filepath.Join(home, ".lsh", "backups")
			statePath := state.Path(home)
			scanned := 0
			err := filepath.WalkDir(home, func(path string, entry fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if entry.IsDir() && path == backups {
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
				if path != statePath {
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
