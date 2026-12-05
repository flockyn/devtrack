package archive

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// ErrCorrupt is returned when a written zip does not match its originals.
var ErrCorrupt = errors.New("archive: zip does not match the originals")

// zipFiles returns a zip of files, slash-separated paths under dir, in order.
func zipFiles(dir string, files []string) ([]byte, error) {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, name := range files {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			return nil, fmt.Errorf("archive: %w", err)
		}
		f, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
		if err != nil {
			return nil, fmt.Errorf("archive: %w", err)
		}
		if _, err := f.Write(b); err != nil {
			return nil, fmt.Errorf("archive: %w", err)
		}
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("archive: %w", err)
	}
	return buf.Bytes(), nil
}

// verify reopens the zip at zipPath and checks that it holds exactly files,
// each with the same SHA-256 as its original under dir.
func verify(zipPath, dir string, files []string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrCorrupt, err)
	}
	defer func() { _ = r.Close() }()
	if len(r.File) != len(files) {
		return fmt.Errorf("%w: %d entries, want %d", ErrCorrupt, len(r.File), len(files))
	}
	for i, f := range r.File {
		if f.Name != files[i] {
			return fmt.Errorf("%w: entry %s, want %s", ErrCorrupt, f.Name, files[i])
		}
		got, err := entrySum(f)
		if err != nil {
			return fmt.Errorf("%w: %s: %w", ErrCorrupt, f.Name, err)
		}
		original, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f.Name)))
		if err != nil {
			return fmt.Errorf("archive: %w", err)
		}
		if got != sha256.Sum256(original) {
			return fmt.Errorf("%w: %s differs", ErrCorrupt, f.Name)
		}
	}
	return nil
}

// entrySum returns the SHA-256 of f's content, read whole so its CRC is checked.
func entrySum(f *zip.File) ([sha256.Size]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	defer func() { _ = rc.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, rc); err != nil {
		return [sha256.Size]byte{}, err
	}
	return [sha256.Size]byte(h.Sum(nil)), nil
}
