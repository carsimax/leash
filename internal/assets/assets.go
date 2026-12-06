// Package assets compiles the files lsh installs into the binary.
package assets

import "embed"

// FS holds the embedded asset trees. The all: prefix keeps names that start
// with "_" or ".", such as skills/_shared.
//
//go:embed all:claude all:engram all:generic all:skills
var FS embed.FS

// Read returns one embedded file as a string.
func Read(path string) (string, error) {
	content, err := FS.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(content), nil
}

// MustRead is Read for paths known at build time; it panics when the file
// cannot be read.
func MustRead(path string) string {
	content, err := Read(path)
	if err != nil {
		panic("assets: " + err.Error())
	}
	return content
}
