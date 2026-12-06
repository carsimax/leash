package assets

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"sort"
)

// ManagedDigest identifies the embedded assets of this build: two builds
// report the same value only when they ship the same paths and bytes.
func ManagedDigest() (string, error) {
	return managedDigest(FS)
}

// managedDigest hashes every file of fsys in path order as
// path, NUL, content, NUL.
func managedDigest(fsys fs.FS) (string, error) {
	paths, err := filePaths(fsys, ".")
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	separator := []byte{0}
	for _, path := range paths {
		content, err := fs.ReadFile(fsys, path)
		if err != nil {
			return "", err
		}
		hash.Write([]byte(path))
		hash.Write(separator)
		hash.Write(content)
		hash.Write(separator)
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil)), nil
}

// filePaths returns the sorted paths of every non-directory entry under root.
func filePaths(fsys fs.FS, root string) ([]string, error) {
	var paths []string
	err := fs.WalkDir(fsys, root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	return paths, nil
}
