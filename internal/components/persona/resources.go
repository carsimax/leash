package persona

import (
	"path/filepath"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// OutputStyle names one output style a persona owns: the value written to
// the settings file, the installed file name and the embedded asset.
type OutputStyle struct {
	Name      string
	File      string
	AssetPath string
}

// OutputStylePaths holds the file an output style is written to and the
// files a caller snapshots before that write.
type OutputStylePaths struct {
	Write  string
	Backup []string
}

// ResourcePlan lists the managed resources of one persona. The zero value
// owns nothing.
type ResourcePlan struct {
	style *OutputStyle
}

var neutralOutputStyle = OutputStyle{
	Name:      "Neutral",
	File:      "neutral.md",
	AssetPath: "claude/output-style-neutral.md",
}

// ResourcePlanFor returns the plan of persona. Only the neutral persona owns
// an output style.
func ResourcePlanFor(persona model.PersonaID) ResourcePlan {
	if persona != model.PersonaNeutral {
		return ResourcePlan{}
	}
	style := neutralOutputStyle
	return ResourcePlan{style: &style}
}

// OutputStyle returns the output style the plan owns, if any.
func (p ResourcePlan) OutputStyle() (OutputStyle, bool) {
	if p.style == nil {
		return OutputStyle{}, false
	}
	return *p.style, true
}

// OutputStylePaths returns where the plan's output style lives inside dir.
// It is the zero value for an empty dir or a plan without a style.
func (p ResourcePlan) OutputStylePaths(dir string) OutputStylePaths {
	style, ok := p.OutputStyle()
	if !ok || dir == "" {
		return OutputStylePaths{}
	}
	path := filepath.Join(dir, style.File)
	return OutputStylePaths{Write: path, Backup: []string{path}}
}
