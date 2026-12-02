package model_test

import (
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func TestDefaultComponentsNeverReturnIDsMissingFromCatalog(t *testing.T) {
	known := map[model.ComponentID]bool{}
	for _, c := range catalog.MVPComponents() {
		known[c.ID] = true
	}
	for _, id := range model.DefaultComponents() {
		if !known[id] {
			t.Errorf("DefaultComponents() returned %q, missing from catalog", id)
		}
	}
}
