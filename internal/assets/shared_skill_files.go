package assets

import (
	"fmt"
	"strings"
)

// SharedSkillDir is the embedded directory of files every skill can reference.
const SharedSkillDir = "skills/_shared"

// SharedSkillFileNames lists the files under SharedSkillDir, relative to it
// and sorted. Install, sync and upgrade derive the shared file set from it.
func SharedSkillFileNames() ([]string, error) {
	paths, err := filePaths(FS, SharedSkillDir)
	if err != nil {
		return nil, fmt.Errorf("list embedded %s: %w", SharedSkillDir, err)
	}
	names := make([]string, 0, len(paths))
	for _, path := range paths {
		names = append(names, strings.TrimPrefix(path, SharedSkillDir+"/"))
	}
	return names, nil
}
