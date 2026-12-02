package persona

import (
	"path/filepath"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// OutputStylePaths describes the output-style resources owned for one persona.
// Write is also the post-apply verification target.
type OutputStylePaths struct {
	Write  string
	Backup []string
}

// OutputStyle describes the selected managed output style.
type OutputStyle struct {
	Name      string
	File      string
	AssetPath string
}

// ResourcePlan is the ephemeral managed-resource definition for one persona.
// It derives write, backup, verification, and removal paths without storing state.
type ResourcePlan struct {
	outputStyle *OutputStyle
}

var neutralOutputStyle = OutputStyle{Name: "Neutral", File: "neutral.md", AssetPath: "claude/output-style-neutral.md"}

// ResourcePlanFor returns the managed resources selected by persona.
func ResourcePlanFor(persona model.PersonaID) ResourcePlan {
	switch {
	case isGentlemanConversationPersona(persona), persona == model.PersonaNeutral:
		return ResourcePlan{outputStyle: &neutralOutputStyle}
	default:
		return ResourcePlan{}
	}
}

// OutputStyle returns the selected output-style definition, if this persona owns one.
func (p ResourcePlan) OutputStyle() (OutputStyle, bool) {
	if p.outputStyle == nil {
		return OutputStyle{}, false
	}
	return *p.outputStyle, true
}

// OutputStylePaths derives all output-style paths for a delivery directory.
func (p ResourcePlan) OutputStylePaths(dir string) OutputStylePaths {
	if dir == "" || p.outputStyle == nil {
		return OutputStylePaths{}
	}

	return OutputStylePaths{
		Write:  filepath.Join(dir, p.outputStyle.File),
		Backup: []string{filepath.Join(dir, p.outputStyle.File)},
	}
}
