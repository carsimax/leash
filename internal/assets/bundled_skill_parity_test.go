package assets

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Skills published in the repository's root skills/ tree are also embedded;
// the two copies must stay byte-identical.
func TestPublicBundledSkillsMatchEmbeddedAssets(t *testing.T) {
	for _, skill := range []string{"lsh-bench"} {
		t.Run(skill, func(t *testing.T) {
			public, err := os.ReadFile(filepath.Join("..", "..", "skills", skill, "SKILL.md"))
			if err != nil {
				t.Fatalf("ReadFile(public source) error = %v", err)
			}
			embedded, err := Read("skills/" + skill + "/SKILL.md")
			if err != nil {
				t.Fatalf("Read(embedded asset) error = %v", err)
			}
			if !bytes.Equal(public, []byte(embedded)) {
				t.Fatal("public source skill and embedded distribution asset differ")
			}
		})
	}
}
