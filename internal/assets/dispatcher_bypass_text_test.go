package assets

import (
	"io/fs"
	"strings"
	"testing"
)

// No embedded markdown asset may tell an actor to bypass or distrust the
// native dispatcher (#3814).
func TestNoAssetInstructsActorsToBypassTheDispatcher(t *testing.T) {
	forbidden := []string{
		"do NOT invoke the dispatcher",
		"do not invoke the dispatcher",
		"always emits `artifactStore: openspec`",
		"cannot observe Engram-backed",
	}
	err := fs.WalkDir(FS, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(name, ".md") {
			return nil
		}
		content := MustRead(name)
		for _, phrase := range forbidden {
			if strings.Contains(content, phrase) {
				t.Errorf("%s instructs actors to bypass or distrust the native dispatcher: %q", name, phrase)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk assets: %v", err)
	}
}
