package assets_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
)

func TestContractEmbeddedRoots(t *testing.T) {
	entries, err := fs.ReadDir(assets.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	var roots []string
	for _, entry := range entries {
		if !entry.IsDir() {
			t.Errorf("embedded root %q is not a directory", entry.Name())
		}
		roots = append(roots, entry.Name())
	}
	if !reflect.DeepEqual(roots, []string{"claude", "engram", "generic", "skills"}) {
		t.Fatalf("embedded roots = %v, want claude, engram, generic, skills", roots)
	}
	// Nothing beside the four roots is embedded: not the Go sources, not the
	// licence file that sits in the package directory.
	for _, name := range []string{"assets.go", "LICENSE", "managed_digest.go"} {
		if _, err := fs.Stat(assets.FS, name); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s is embedded: %v", name, err)
		}
	}
}

func TestContractUnderscoreDirectoriesAreEmbedded(t *testing.T) {
	info, err := fs.Stat(assets.FS, "skills/_shared")
	if err != nil || !info.IsDir() {
		t.Fatalf("skills/_shared = %v, %v; names starting with an underscore must be embedded", info, err)
	}
}

func TestContractReadAndMustRead(t *testing.T) {
	const path = "generic/remote-authorization-contract.md"
	raw, err := assets.FS.ReadFile(path)
	if err != nil || len(raw) == 0 {
		t.Fatalf("FS.ReadFile(%q) = %d bytes, %v", path, len(raw), err)
	}
	content, err := assets.Read(path)
	if err != nil || content != string(raw) {
		t.Fatalf("Read(%q) differs from the embedded bytes: %v", path, err)
	}
	if got := assets.MustRead(path); got != string(raw) {
		t.Fatalf("MustRead(%q) differs from the embedded bytes", path)
	}
}

func contractPanic(run func()) (value any) {
	defer func() { value = recover() }()
	run()
	return nil
}

func TestContractMissingAndInvalidPaths(t *testing.T) {
	for path, message := range map[string]string{
		"nope.md":           "open nope.md: file does not exist",
		"":                  "open : file does not exist",
		"/generic":          "open /generic: file does not exist",
		"./generic":         "open ./generic: file does not exist",
		"generic/../claude": "open generic/../claude: file does not exist",
		`generic\x.md`:      `open generic\x.md: file does not exist`,
	} {
		content, err := assets.Read(path)
		if content != "" || err == nil || err.Error() != message || !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Read(%q) = %q, %v; want %q", path, content, err, message)
		}
		var pathError *fs.PathError
		if !errors.As(err, &pathError) {
			t.Errorf("Read(%q) error is %T, want the *fs.PathError unwrapped", path, err)
		}
		if got := contractPanic(func() { assets.MustRead(path) }); got != "assets: "+message {
			t.Errorf("MustRead(%q) panicked with %#v, want the string %q", path, got, "assets: "+message)
		}
	}

	// A directory is not a file.
	content, err := assets.Read("generic")
	if content != "" || err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Read(directory) = %q, %v; want a read error", content, err)
	}
	if got, ok := contractPanic(func() { assets.MustRead("generic") }).(string); !ok || got != "assets: "+err.Error() {
		t.Fatalf("MustRead(directory) panicked with %#v", got)
	}
}

func TestContractManagedDigestAlgorithm(t *testing.T) {
	var paths []string
	if err := fs.WalkDir(assets.FS, ".", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			paths = append(paths, path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	hash := sha256.New()
	for _, path := range paths {
		data, err := assets.FS.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		hash.Write([]byte(path))
		hash.Write([]byte{0})
		hash.Write(data)
		hash.Write([]byte{0})
	}
	want := "sha256:" + hex.EncodeToString(hash.Sum(nil))

	got, err := assets.ManagedDigest()
	if err != nil || got != want {
		t.Fatalf("ManagedDigest() = %q, %v; want %q over %d files", got, err, want, len(paths))
	}
	if !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(got) {
		t.Fatalf("ManagedDigest() = %q, want sha256:<64 lowercase hex>", got)
	}
	if again, err := assets.ManagedDigest(); err != nil || again != got {
		t.Fatalf("second ManagedDigest() = %q, %v", again, err)
	}
}

func TestContractSharedSkillFileNames(t *testing.T) {
	if assets.SharedSkillDir != "skills/_shared" {
		t.Fatalf("SharedSkillDir = %q", assets.SharedSkillDir)
	}
	var want []string
	if err := fs.WalkDir(assets.FS, "skills/_shared", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			want = append(want, strings.TrimPrefix(path, "skills/_shared/"))
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	sort.Strings(want)

	names, err := assets.SharedSkillFileNames()
	if err != nil || len(names) == 0 || !reflect.DeepEqual(names, want) {
		t.Fatalf("SharedSkillFileNames() = %v, %v; want %v", names, err, want)
	}
	for _, name := range names {
		if strings.HasPrefix(name, "/") || strings.HasPrefix(name, "skills/") || strings.Contains(name, `\`) {
			t.Errorf("name %q is not relative to the shared directory with forward slashes", name)
		}
		if _, err := assets.Read(assets.SharedSkillDir + "/" + name); err != nil {
			t.Errorf("shared file %q is not readable: %v", name, err)
		}
	}
	names[0] = "mutated"
	if again, err := assets.SharedSkillFileNames(); err != nil || !reflect.DeepEqual(again, want) {
		t.Fatalf("a caller's mutation reached the next listing: %v, %v", again, err)
	}
}
