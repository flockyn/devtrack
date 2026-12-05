package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"strings"
)

// extract returns the devtrack binary in the archive named name: a .zip
// holding devtrack.exe, or a .tar.gz holding devtrack.
func extract(archive []byte, name string) ([]byte, error) {
	if strings.HasSuffix(name, ".zip") {
		return fromZip(archive)
	}
	return fromTarGz(archive)
}

func fromTarGz(archive []byte) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, errors.New("the archive holds no devtrack binary")
		}
		if err != nil {
			return nil, err
		}
		if h.Name == "devtrack" {
			return io.ReadAll(tr)
		}
	}
}

func fromZip(archive []byte) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}
	f, err := zr.Open("devtrack.exe")
	if err != nil {
		return nil, fmt.Errorf("the archive holds no devtrack.exe: %w", err)
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(f)
}
