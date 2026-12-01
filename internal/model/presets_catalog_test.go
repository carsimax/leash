package model_test

import (
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func TestComponentsForPresetNeverReturnsIDsMissingFromCatalog(t *testing.T) {
	known := map[model.ComponentID]bool{}
	for _, c := range catalog.MVPComponents() {
		known[c.ID] = true
	}
	for _, preset := range []model.PresetID{model.PresetFullGentleman, model.PresetEcosystemOnly, model.PresetMinimal, model.PresetCustom} {
		for _, persona := range []model.PersonaID{model.PersonaGentleman, model.PersonaNeutral, model.PersonaCustom} {
			for _, id := range model.ComponentsForPreset(preset, persona) {
				if !known[id] {
					t.Errorf("ComponentsForPreset(%q, %q) returned %q, missing from catalog", preset, persona, id)
				}
			}
		}
	}
}
