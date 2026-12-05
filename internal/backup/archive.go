package backup

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ArchiveFilename is the name of the content archive inside a snapshot
// directory.
const ArchiveFilename = "snapshot.tar.gz"

// ArchiveEntry is one regular file going into, or coming out of, an archive.
type ArchiveEntry struct {
	RelPath    string
	SourcePath string
	Mode       os.FileMode
}

// CreateArchive writes a gzip-compressed tar at archivePath holding one
// regular-file member per entry, in order. A partially written file is left
// behind on error.
func CreateArchive(archivePath string, entries []ArchiveEntry) (err error) {
	dir := filepath.Dir(archivePath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create archive directory %q: %w", dir, err)
	}
	file, err := os.OpenFile(archivePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("create archive file %q: %w", archivePath, err)
	}
	defer func() {
		if closeErr := file.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close archive file %q: %w", archivePath, closeErr)
		}
	}()

	gz := gzip.NewWriter(file)
	tw := tar.NewWriter(gz)
	for _, entry := range entries {
		content, err := os.ReadFile(entry.SourcePath)
		if err != nil {
			return fmt.Errorf("read source file %q: %w", entry.SourcePath, err)
		}
		header := &tar.Header{
			Typeflag: tar.TypeReg,
			Name:     filepath.ToSlash(entry.RelPath),
			Mode:     int64(entry.Mode),
			Size:     int64(len(content)),
		}
		if err := tw.WriteHeader(header); err != nil {
			return fmt.Errorf("write tar header for %q: %w", entry.RelPath, err)
		}
		if _, err := tw.Write(content); err != nil {
			return fmt.Errorf("write tar content for %q: %w", entry.RelPath, err)
		}
	}
	if err := tw.Close(); err != nil {
		return fmt.Errorf("close tar writer: %w", err)
	}
	if err := gz.Close(); err != nil {
		return fmt.Errorf("close gzip writer: %w", err)
	}
	return nil
}

// ExtractArchive extracts the regular-file members of archivePath below
// destDir and lists them in archive order. Other member types are skipped;
// a member whose name leaves destDir aborts the extraction.
func ExtractArchive(archivePath string, destDir string) ([]ArchiveEntry, error) {
	file, err := os.Open(archivePath)
	if err != nil {
		return nil, fmt.Errorf("open archive %q: %w", archivePath, err)
	}
	defer file.Close()

	gz, err := gzip.NewReader(file)
	if err != nil {
		return nil, fmt.Errorf("create gzip reader for %q: %w", archivePath, err)
	}
	defer gz.Close()

	cleanDest := filepath.Clean(destDir)
	tr := tar.NewReader(gz)
	var extracted []ArchiveEntry
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return extracted, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read tar entry: %w", err)
		}
		// The NUL type flag is the pre-POSIX spelling of a regular file.
		if header.Typeflag != tar.TypeReg && header.Typeflag != 0 {
			continue
		}
		dest := filepath.Join(destDir, header.Name)
		if !strictlyInside(filepath.Clean(dest), cleanDest) {
			return nil, fmt.Errorf("archive entry %q escapes destination directory", header.Name)
		}
		if err := extractMember(dest, tr, os.FileMode(header.Mode).Perm()); err != nil {
			return nil, err
		}
		extracted = append(extracted, ArchiveEntry{
			RelPath:    header.Name,
			SourcePath: dest,
			Mode:       os.FileMode(header.Mode),
		})
	}
}

func extractMember(dest string, content io.Reader, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("create directories for %q: %w", dest, err)
	}
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return fmt.Errorf("create extracted file %q: %w", dest, err)
	}
	if _, err := io.Copy(out, content); err != nil {
		out.Close()
		return fmt.Errorf("write extracted file %q: %w", dest, err)
	}
	if err := out.Close(); err != nil {
		return fmt.Errorf("close extracted file %q: %w", dest, err)
	}
	return nil
}
