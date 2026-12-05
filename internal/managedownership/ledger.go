// Package managedownership defines the ownership ledger: a JSON file mapping
// each installed file name to the SHA-256 of the bytes that were written.
// Installers read it to prove a file on disk is still their unmodified copy.
// The package only hashes and reads; every installer writes its own ledger.
package managedownership

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

// Version is the only ledger format version that Read accepts.
const Version = 1

// Ledger is the on-disk shape. Field order and tags are part of the format.
type Ledger struct {
	Version int               `json:"version"`
	Files   map[string]string `json:"files"`
}

// Shape admits any struct type with exactly the Ledger fields and tags, so a
// caller can read into its own named type and see that name in decode errors.
type Shape interface {
	~struct {
		Version int               `json:"version"`
		Files   map[string]string `json:"files"`
	}
}

// Hash returns the lowercase hexadecimal SHA-256 of data.
func Hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Read loads and validates the ledger at path. Only the file names listed in
// names may appear as entries. It reports (empty ledger, false, nil) when
// nothing exists at path, (empty ledger, false, err) on any failure, and
// (ledger, true, nil) otherwise. The empty ledger has a fresh, non-nil Files
// map. Read never writes.
func Read[L Shape](path string, names []string) (L, bool, error) {
	ledger, exists, err := read[L](path, names)
	if err != nil || !exists {
		return L(Ledger{Version: Version, Files: map[string]string{}}), false, err
	}
	return ledger, true, nil
}

func read[L Shape](path string, names []string) (ledger L, exists bool, err error) {
	// Lstat, not Stat: a symlink is refused even when it points at a ledger.
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return ledger, false, nil
	}
	if err != nil {
		return ledger, false, fmt.Errorf("stat ownership ledger: %w", err)
	}
	if !info.Mode().IsRegular() {
		return ledger, false, fmt.Errorf("ownership ledger is not a regular file: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ledger, false, fmt.Errorf("read ownership ledger: %w", err)
	}
	// Decode straight into the caller's type: importers pin the type name and
	// offsets that json.Unmarshal reports.
	if err := json.Unmarshal(data, &ledger); err != nil {
		return ledger, false, fmt.Errorf("decode ownership ledger: %w", err)
	}
	// The conversion copies two words and shares the map; it exists because
	// fields cannot be selected through a type parameter.
	view := Ledger(ledger)
	if view.Version != Version || view.Files == nil {
		return ledger, false, errors.New("unsupported ownership ledger version or missing files")
	}
	if err := validateEntries(view.Files, names); err != nil {
		return ledger, false, err
	}
	return ledger, true, nil
}

// validateEntries reports the invalid entry with the smallest name, so the
// error does not depend on map iteration order.
func validateEntries(files map[string]string, names []string) error {
	allowed := newAllowlist(names)
	var first string
	var firstErr error
	for name, hash := range files {
		if firstErr != nil && name >= first {
			continue
		}
		if err := validateEntry(name, hash, allowed); err != nil {
			first, firstErr = name, err
		}
	}
	return firstErr
}

// linearAllowlistLimit is the allowlist size up to which scanning the slice
// beats building a set for one Read call.
const linearAllowlistLimit = 16

// allowlist answers membership in the caller's names without modifying them.
type allowlist struct {
	names []string
	set   map[string]struct{} // nil for short lists
}

func newAllowlist(names []string) allowlist {
	list := allowlist{names: names}
	if len(names) > linearAllowlistLimit {
		list.set = make(map[string]struct{}, len(names))
		for _, name := range names {
			list.set[name] = struct{}{}
		}
	}
	return list
}

func (list allowlist) has(name string) bool {
	if list.set != nil {
		_, ok := list.set[name]
		return ok
	}
	return slices.Contains(list.names, name)
}

func validateEntry(name, hash string, allowed allowlist) error {
	const hashLength = 2 * sha256.Size
	if len(hash) != hashLength || !allowed.has(name) {
		return fmt.Errorf("invalid ownership ledger entry %q", name)
	}
	// One pass: an uppercase letter anywhere outranks a non-hex byte, so the
	// first non-hex byte is only remembered until the scan ends.
	badAt, nonASCII := -1, false
	for i := 0; i < len(hash); i++ {
		c := hash[i]
		switch {
		case '0' <= c && c <= '9', 'a' <= c && c <= 'f':
			continue
		case 'A' <= c && c <= 'Z':
			return fmt.Errorf("invalid ownership ledger entry %q", name)
		case c >= 0x80:
			nonASCII = true
		}
		if badAt < 0 {
			badAt = i
		}
	}
	if badAt < 0 {
		return nil
	}
	// Non-ASCII uppercase letters count as uppercase too. No valid hash
	// reaches this allocation.
	if nonASCII && strings.ToLower(hash) != hash {
		return fmt.Errorf("invalid ownership ledger entry %q", name)
	}
	return fmt.Errorf("invalid ownership hash for %q: %w", name, hex.InvalidByteError(hash[badAt]))
}
