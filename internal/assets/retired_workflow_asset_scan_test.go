package assets

import (
	"io/fs"
	"path"
	"regexp"
	"strings"
	"testing"
)

var retiredWorkflowAssetText = regexp.MustCompile(`(?i)sdd|openspec`)

// retiredWorkflowAssetAllowlist maps an embedded path to the reason it may
// still name a retired workflow. It is empty and may only shrink; the
// mechanism stays so an exception has to be written down.
var retiredWorkflowAssetAllowlist = map[string]string{}

func TestEmbeddedAssetsHaveNoRetiredWorkflowReferences(t *testing.T) {
	seen := map[string]bool{}
	files := 0
	err := fs.WalkDir(FS, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		_, allowed := retiredWorkflowAssetAllowlist[name]
		if retiredWorkflowAssetText.MatchString(path.Base(name)) {
			if allowed {
				seen[name] = true
			} else {
				t.Errorf("%s: embedded path names a retired workflow", name)
			}
		}
		if entry.IsDir() {
			return nil
		}
		files++
		for index, line := range strings.Split(MustRead(name), "\n") {
			if !retiredWorkflowAssetText.MatchString(line) {
				continue
			}
			if allowed {
				seen[name] = true
				continue
			}
			t.Errorf("%s:%d: retired workflow reference: %s", name, index+1, strings.TrimSpace(line))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files == 0 {
		t.Fatal("no embedded assets scanned")
	}
	for name := range retiredWorkflowAssetAllowlist {
		if !seen[name] {
			t.Errorf("%s is allowlisted but no longer names a retired workflow; remove the entry", name)
		}
	}
}
