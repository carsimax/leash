// Package mutationjournal keeps an in-memory undo log for one install or sync
// step. Before a managed file changes, the journal records its bytes and mode;
// the step then writes and removes files through the journal, and Restore puts
// every changed file back when a later part of the step fails.
//
// Two guards apply to every operation: the path must resolve inside one of
// the journal's roots without being a symlink itself, and a file is only
// replaced, removed or restored while its content is the one the journal
// expects. The second guard is a compare-and-swap with a window between the
// check and the change; it reports concurrent edits, it does not lock them
// out. Nothing is persisted, and a Journal must be used from one goroutine.
package mutationjournal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

// writeFileAtomic is the single route to the disk for forward writes and for
// restores. It is a variable so tests can fail or count writes.
var writeFileAtomic = filemerge.WriteFileAtomicMode

// createdFileMode is the mode of a file the journal creates when the caller
// does not ask for one, and the mode a record reports for a path that had no
// before-image.
const createdFileMode fs.FileMode = 0o600

// OwnedFile is the record of one managed file that callers may store in their
// own manifests. The journal builds it and never writes it anywhere.
type OwnedFile struct {
	Before    *string `json:"before,omitempty"`
	After     string  `json:"after"`
	AfterHash string  `json:"afterHash"`
	Overlay   bool    `json:"overlay"`
	Adopted   bool    `json:"adopted,omitempty"`
	Mode      uint32  `json:"mode,omitempty"`
}

// content is what a path holds at one moment: nothing, or some bytes.
type content struct {
	present bool
	data    []byte
}

// entry is everything the journal knows about one path spelling.
type entry struct {
	// before is the state found by the first capture; mode belongs to it and
	// is meaningful only when before.present.
	before content
	mode   fs.FileMode
	// changed says the journal altered the path; last is then what it left
	// there, which is what Restore expects to find.
	changed bool
	last    content
}

// Journal is the undo log. Construct it with New; the zero value accepts no
// path and cannot record anything.
type Journal struct {
	roots   []string
	entries map[string]*entry
}

// New returns an empty journal that accepts paths under any of roots. The
// roots are copied and are not inspected until a path is checked against them.
func New(roots ...string) *Journal {
	return &Journal{
		roots:   slices.Clone(roots),
		entries: make(map[string]*entry),
	}
}

// Capture records the before-image of path unless this journal already has
// one for the same spelling. A missing file is recorded as absent.
func (j *Journal) Capture(path string) error {
	_, _, err := j.capture(path)
	return err
}

// capture validates path and returns its entry. fresh reports that the entry
// was read from disk by this call, so its before-image is the current content.
func (j *Journal) capture(path string) (e *entry, fresh bool, err error) {
	if err := j.Validate(path); err != nil {
		return nil, false, err
	}
	if known, ok := j.entries[path]; ok {
		return known, false, nil
	}
	e, err = readBeforeImage(path)
	if err != nil {
		return nil, false, err
	}
	j.entries[path] = e
	return e, true, nil
}

// readBeforeImage reads bytes and mode through one descriptor, so both
// describe the same file.
func readBeforeImage(path string) (*entry, error) {
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &entry{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read before-image %q: %w", path, err)
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat before-image %q: %w", path, err)
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("read before-image %q: %w", path, err)
	}
	return &entry{before: content{present: true, data: data}, mode: info.Mode().Perm()}, nil
}

// Write is WriteWithMode with no requested mode: a new file gets 0600.
func (j *Journal) Write(path string, data []byte) (OwnedFile, error) {
	return j.WriteWithMode(path, data, 0)
}

// WriteWithMode replaces path with data. An existing file keeps its mode; a
// new one gets mode, or 0600 when mode is zero. The write is refused when the
// file no longer matches its before-image, which includes a path this journal
// already changed.
func (j *Journal) WriteWithMode(path string, data []byte, mode os.FileMode) (OwnedFile, error) {
	e, fresh, err := j.capture(path)
	if err != nil {
		return OwnedFile{}, err
	}
	if !fresh {
		if err := expectContent(path, e.before); err != nil {
			return OwnedFile{}, err
		}
	}

	switch {
	case e.before.present:
		mode = e.mode
	case mode == 0:
		mode = createdFileMode
	}

	result, err := writeFileAtomic(path, data, mode)
	if result.Changed {
		// The destination was replaced even if a later step of the write
		// failed, so Restore has to undo it.
		e.changed = true
		e.last = content{present: true, data: bytes.Clone(data)}
	}
	if err != nil {
		return OwnedFile{}, fmt.Errorf("write %q: %w", path, err)
	}
	return j.OwnedFile(path, string(data), false, false), nil
}

// Remove deletes path when it existed at capture and still matches its
// before-image. It reports whether a file was deleted.
func (j *Journal) Remove(path string) (bool, error) {
	e, fresh, err := j.capture(path)
	if err != nil {
		return false, err
	}
	if !e.before.present {
		return false, nil
	}
	if !fresh {
		if err := expectContent(path, e.before); err != nil {
			return false, err
		}
	}
	if err := os.Remove(path); err != nil {
		return false, fmt.Errorf("remove %q: %w", path, err)
	}
	e.changed = true
	e.last = content{}
	return true, nil
}

// OwnedFile builds the record for path from its before-image. It never fails:
// a path without a before-image gives a nil Before and mode 0600.
func (j *Journal) OwnedFile(path, after string, overlay, adopted bool) OwnedFile {
	sum := sha256.Sum256([]byte(after))
	record := OwnedFile{
		After:     after,
		AfterHash: hex.EncodeToString(sum[:]),
		Overlay:   overlay,
		Adopted:   adopted,
		Mode:      uint32(createdFileMode),
	}
	if e, ok := j.entries[path]; ok && e.before.present {
		before := string(e.before.data)
		record.Before = &before
		record.Mode = uint32(e.mode)
	}
	return record
}

// Restore puts every changed path back to its before-image, in ascending
// order of the path strings. A path whose content is no longer what the
// journal left there is reported and left alone. Failures are joined and do
// not stop the remaining paths. The journal is not updated, so it is
// single-use: a second Restore reports a conflict for each restored path.
func (j *Journal) Restore() error {
	paths := make([]string, 0, len(j.entries))
	for path, e := range j.entries {
		if e.changed {
			paths = append(paths, path)
		}
	}
	slices.Sort(paths)

	var failures []error
	for _, path := range paths {
		if err := j.restoreEntry(path, j.entries[path]); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (j *Journal) restoreEntry(path string, e *entry) error {
	if err := j.Validate(path); err != nil {
		return err
	}
	if err := expectContent(path, e.last); err != nil {
		return err
	}
	if !e.before.present {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove %q: %w", path, err)
		}
		return nil
	}
	if _, err := writeFileAtomic(path, e.before.data, e.mode); err != nil {
		return fmt.Errorf("restore %q: %w", path, err)
	}
	return nil
}

// expectContent is the compare half of the compare-and-swap: it fails unless
// path currently holds exactly want.
func expectContent(path string, want content) error {
	if !want.present {
		_, err := os.Lstat(path)
		switch {
		case err == nil:
			return fmt.Errorf("mutation journal conflict for %q: expected path to be absent", path)
		case errors.Is(err, fs.ErrNotExist):
			return nil
		default:
			return fmt.Errorf("verify current file %q: %w", path, err)
		}
	}
	current, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("mutation journal conflict for %q: read current file: %w", path, err)
	}
	if !bytes.Equal(current, want.data) {
		return fmt.Errorf("mutation journal conflict for %q: file changed after capture", path)
	}
	return nil
}
