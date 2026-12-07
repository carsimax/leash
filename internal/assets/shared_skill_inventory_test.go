package assets

import (
	"io/fs"
	"sort"
	"strings"
	"testing"
)

// listByReadDir lists every file under dir with plain fs.ReadDir recursion, so
// the production inventory is compared against a separate traversal.
func listByReadDir(t *testing.T, dir, prefix string) []string {
	t.Helper()
	entries, err := fs.ReadDir(FS, dir)
	if err != nil {
		t.Fatalf("ReadDir(FS, %q) error = %v", dir, err)
	}
	var files []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			files = append(files, listByReadDir(t, dir+"/"+name, prefix+name+"/")...)
			continue
		}
		files = append(files, prefix+name)
	}
	return files
}

func sharedSkillNames(t *testing.T) []string {
	t.Helper()
	names, err := SharedSkillFileNames()
	if err != nil {
		t.Fatalf("SharedSkillFileNames() error = %v", err)
	}
	return names
}

func TestSharedSkillFileNamesMatchesEmbeddedListing(t *testing.T) {
	want := listByReadDir(t, SharedSkillDir, "")
	sort.Strings(want)

	got := sharedSkillNames(t)
	if len(got) != len(want) {
		t.Fatalf("SharedSkillFileNames() = %v (%d files), want %v (%d files)", got, len(got), want, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("SharedSkillFileNames()[%d] = %q, want %q (full: %v)", i, got[i], want[i], got)
		}
	}
}

func TestSharedSupportDirectoryIsDocumentedButNotInvokable(t *testing.T) {
	hasReadme := false
	for _, name := range sharedSkillNames(t) {
		if name == "SKILL.md" {
			t.Fatal("shared support directory must not embed an invokable SKILL.md")
		}
		if name == "README.md" {
			hasReadme = true
		}
	}
	if !hasReadme {
		t.Fatal("shared support directory must embed README.md")
	}

	readme := MustRead(SharedSkillDir + "/README.md")
	if strings.HasPrefix(readme, "---") {
		t.Fatal("shared README.md must not contain skill frontmatter")
	}
	if !strings.Contains(readme, "not an invokable skill") {
		t.Fatal("shared README.md must explain that the directory is support-only")
	}
}

func TestSharedSkillFileNamesIsSortedAndReadable(t *testing.T) {
	got := sharedSkillNames(t)
	if len(got) == 0 {
		t.Fatal("SharedSkillFileNames() returned no files; the shared inventory cannot be empty")
	}
	if !sort.StringsAreSorted(got) {
		t.Fatalf("SharedSkillFileNames() = %v, want sorted order", got)
	}
	for _, name := range got {
		content, err := Read(SharedSkillDir + "/" + name)
		if err != nil {
			t.Errorf("SharedSkillFileNames() reported %q but it is not readable: %v", name, err)
			continue
		}
		if content == "" {
			t.Errorf("SharedSkillFileNames() reported %q but the embedded asset is empty", name)
		}
	}
}

func TestSharedReviewLedgerContractNamesTheRealCaptureInputFlag(t *testing.T) {
	contract := MustRead("skills/_shared/review-ledger-contract.md")
	if strings.Contains(contract, "--result-artifact") {
		t.Fatalf("shared review ledger contract still prescribes a --result-artifact flag the CLI does not accept")
	}
	if !strings.Contains(contract, "--input") {
		t.Fatalf("shared review ledger contract never names the --input capture flag")
	}
}
