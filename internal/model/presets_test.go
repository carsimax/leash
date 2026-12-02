package model

import "testing"

func TestComponentsForPresetHaveNoRetiredThemeComponents(t *testing.T) {
	for _, preset := range []PresetID{PresetFullGentleman, PresetEcosystemOnly, PresetMinimal, PresetCustom} {
		for _, persona := range []PersonaID{PersonaGentleman, PersonaCustom} {
			for _, c := range ComponentsForPreset(preset, persona) {
				if c == "theme" || c == "claude-theme" {
					t.Fatalf("ComponentsForPreset(%q, %q) includes retired component %q", preset, persona, c)
				}
			}
		}
	}
}

func TestExistingPresetsDoNotImplyCommunityTools(t *testing.T) {
	for _, preset := range []PresetID{PresetFullGentleman, PresetEcosystemOnly, PresetMinimal, PresetCustom} {
		t.Run(string(preset), func(t *testing.T) {
			selection := Selection{
				Preset:     preset,
				Components: ComponentsForPreset(preset, PersonaGentleman),
			}
			if len(selection.CommunityTools) != 0 {
				t.Fatalf("preset %q community tools = %v, want none", preset, selection.CommunityTools)
			}
		})
	}
}
