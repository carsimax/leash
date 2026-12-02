package catalog

import "testing"

func TestCatalogHasNoRetiredThemeComponents(t *testing.T) {
	for _, c := range MVPComponents() {
		if c.ID == "theme" || c.ID == "claude-theme" {
			t.Fatalf("catalog still lists retired component %q", c.ID)
		}
	}
}
