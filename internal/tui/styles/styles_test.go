package styles

import (
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestPaletteIsAdaptiveClaude(t *testing.T) {
	tests := []struct {
		name  string
		color lipgloss.AdaptiveColor
		dark  string
		light string
	}{
		{"accent", ColorLavender, "#C15F3C", "#C15F3C"},
		{"text", ColorText, "#F4F3EE", "#1F1E1D"},
		{"error", ColorRed, "#E07A5F", "#B23A2E"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.color.Dark != tt.dark || tt.color.Light != tt.light {
				t.Fatalf("got dark=%s light=%s, want dark=%s light=%s", tt.color.Dark, tt.color.Light, tt.dark, tt.light)
			}
		})
	}
}
