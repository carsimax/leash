package persona

import (
	"path/filepath"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// OutputStylePaths describes the output-style resources owned for one persona.
// Write is also the post-apply verification target. Backup may include a retired
// style because a switch removes it and must be recoverable.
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

// LegacyGentlemanStyleFile is the retired output style, removed only when it
// still matches a formerly shipped version (filemerge.IsLegacyGentlemanStyle).
const LegacyGentlemanStyleFile = "gentleman.md"

var neutralOutputStyle = OutputStyle{Name: "Neutral", File: "neutral.md", AssetPath: "claude/output-style-neutral.md"}

func canonicalPersona(persona model.PersonaID) model.PersonaID {
	if persona == model.PersonaGentlemanNeutralArtifacts {
		return model.PersonaNeutral
	}
	return persona
}

// ResourcePlanFor returns the managed resources selected by persona.
func ResourcePlanFor(persona model.PersonaID) ResourcePlan {
	persona = canonicalPersona(persona)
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
		Backup: []string{filepath.Join(dir, LegacyGentlemanStyleFile), filepath.Join(dir, p.outputStyle.File)},
	}
}
