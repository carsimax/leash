package state

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// ManifestSchema is the schema string written into the manifest.
const ManifestSchema = "lsh.managed-assets/v1"

const (
	manifestFileName = "managed-assets.manifest.json"
	journalFileName  = "managed-assets.journal"

	// journalCapBytes is the journal's size limit and the longest line the
	// reader accepts.
	journalCapBytes = 1 << 20

	bundleDigestAlgo = "sha256"
)

// Producer identifies the binary that wrote a manifest.
type Producer struct {
	BinaryVersion string `json:"binary_version"`
	Commit        string `json:"commit"`
}

// BundleDigest is the digest of a manifest's producer and resources.
type BundleDigest struct {
	Algo   string `json:"algo"`
	Digest string `json:"digest"`
}

// ExtentKind says how much of a target a resource owns.
type ExtentKind string

const (
	ExtentFull        ExtentKind = "full"
	ExtentMarkerBlock ExtentKind = "marker-block"
)

// Ownership says who owns an extent.
type Ownership string

const (
	OwnershipManaged Ownership = "managed"
	OwnershipUser    Ownership = "user"
)

// OwnedExtent is the part of a target file a resource covers.
type OwnedExtent struct {
	Kind      ExtentKind `json:"kind"`
	MarkerID  string     `json:"marker_id,omitempty"`
	Start     int        `json:"start,omitempty"`
	End       int        `json:"end,omitempty"`
	Ownership Ownership  `json:"ownership"`
}

// ManifestResource is one managed resource.
type ManifestResource struct {
	ID          string      `json:"id"`
	Adapter     string      `json:"adapter"`
	Target      string      `json:"target"`
	OwnedExtent OwnedExtent `json:"owned_extent"`
	Desired     string      `json:"desired"`
	Observed    string      `json:"observed,omitempty"`
}

// Manifest is the content of the managed-assets manifest file.
type Manifest struct {
	Schema    string             `json:"schema"`
	Producer  Producer           `json:"producer"`
	Bundle    BundleDigest       `json:"bundle"`
	Resources []ManifestResource `json:"resources"`
}

// JournalEntry is one line of the managed-assets journal.
type JournalEntry struct {
	TS       string `json:"ts"`
	Op       string `json:"op"`
	RunID    string `json:"run_id"`
	Resource string `json:"resource,omitempty"`
}

// Journal operations.
const (
	OpIntent    = "intent"
	OpComplete  = "complete"
	OpTruncated = "truncated"
)

// canonicalResource is the part of a resource the bundle digest covers.
type canonicalResource struct {
	ID          string      `json:"id"`
	OwnedExtent OwnedExtent `json:"owned_extent"`
	Desired     string      `json:"desired"`
}

// canonicalBundle is the digest's input, encoded as compact JSON.
type canonicalBundle struct {
	Producer  Producer            `json:"producer"`
	Resources []canonicalResource `json:"resources"`
}

// truncationMarker is the single line a capped journal is reduced to. Unlike
// a JournalEntry it has no run_id member.
type truncationMarker struct {
	TS string `json:"ts"`
	Op string `json:"op"`
}

// ManifestPath returns the location of the managed-assets manifest.
func ManifestPath(homeDir string) string {
	return filepath.Join(Dir(homeDir), manifestFileName)
}

// JournalPath returns the location of the managed-assets journal.
func JournalPath(homeDir string) string {
	return filepath.Join(Dir(homeDir), journalFileName)
}

// ReadManifest loads the manifest without validating it. A missing file
// gives the file-system error itself.
func ReadManifest(homeDir string) (Manifest, error) {
	data, err := os.ReadFile(ManifestPath(homeDir))
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// WriteManifestAtomic replaces the manifest file with m exactly as given.
func WriteManifestAtomic(homeDir string, m Manifest) error {
	return writeDocument(homeDir, ManifestPath(homeDir), m)
}

// ComputeBundleDigest returns the lowercase hex SHA-256 of m's producer and
// its resources sorted by ID, leaving out schema, bundle, adapter, target and
// observed.
func ComputeBundleDigest(m Manifest) string {
	canonical := canonicalBundle{
		Producer:  m.Producer,
		Resources: make([]canonicalResource, len(m.Resources)),
	}
	for i, resource := range m.Resources {
		canonical.Resources[i] = canonicalResource{
			ID:          resource.ID,
			OwnedExtent: resource.OwnedExtent,
			Desired:     resource.Desired,
		}
	}
	sort.SliceStable(canonical.Resources, func(i, j int) bool {
		return canonical.Resources[i].ID < canonical.Resources[j].ID
	})
	// These types cannot fail to encode.
	data, _ := json.Marshal(canonical)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// WithBundleDigest returns a copy of m whose bundle holds its digest.
func (m Manifest) WithBundleDigest() Manifest {
	m.Bundle = BundleDigest{Algo: bundleDigestAlgo, Digest: ComputeBundleDigest(m)}
	return m
}

// AppendJournal appends one record to the journal and then applies the size
// cap.
func AppendJournal(homeDir, op, runID, resource string) error {
	if err := os.MkdirAll(Dir(homeDir), dirMode); err != nil {
		return err
	}
	line, err := json.Marshal(JournalEntry{
		TS:       time.Now().UTC().Format(time.RFC3339Nano),
		Op:       op,
		RunID:    runID,
		Resource: resource,
	})
	if err != nil {
		return err
	}
	path := JournalPath(homeDir)
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, fileMode)
	if err != nil {
		return err
	}
	if _, err := file.Write(append(line, '\n')); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return capJournal(path)
}

// capJournal reduces a journal larger than journalCapBytes to a single
// truncation marker, in place and keeping the file's mode.
func capJournal(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Size() <= journalCapBytes {
		return nil
	}
	line, err := json.Marshal(truncationMarker{
		TS: time.Now().UTC().Format(time.RFC3339Nano),
		Op: OpTruncated,
	})
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	if _, err := file.Write(append(line, '\n')); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// ReadJournal returns the journal's entries since the last truncation
// marker. Lines that are not journal entries are skipped; a missing file is
// an empty journal.
func ReadJournal(homeDir string) ([]JournalEntry, error) {
	file, err := os.Open(JournalPath(homeDir))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer file.Close()

	var entries []JournalEntry
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), journalCapBytes)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var entry JournalEntry
		if err := json.Unmarshal(line, &entry); err != nil {
			continue
		}
		if entry.Op == OpTruncated {
			entries = entries[:0]
		}
		entries = append(entries, entry)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return entries, nil
}
