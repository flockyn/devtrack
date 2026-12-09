package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/flockyn/devtrack/internal/platform"
)

// ErrChanged is returned by Save when the file no longer holds the text it
// was read with.
var ErrChanged = errors.New("the config file changed on disk since it was opened")

// Save writes data to path, which was read as was, once data passes the
// check "config validate" makes; ErrChanged when the file changed since.
func Save(path string, was, data []byte) error {
	if _, err := Parse(path, data); err != nil {
		return err
	}
	disk, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read config: %w", err)
	}
	if !bytes.Equal(disk, was) {
		return ErrChanged
	}
	return write(path, data)
}

// Overwrite is Save whatever the file holds now.
func Overwrite(path string, data []byte) error {
	if _, err := Parse(path, data); err != nil {
		return err
	}
	return write(path, data)
}

// write replaces path with data through a renamed temporary file, keeping
// the owner's permissions; group and other access always goes, since Load
// refuses a file others can read.
func write(path string, data []byte) error {
	path, err := filepath.EvalSymlinks(path) // replace a link's target, not the link
	if err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	perm := info.Mode().Perm() &^ 0o077
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*")
	if err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // gone once renamed
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), perm)
	}
	if err == nil && runtime.GOOS == "windows" {
		err = platform.FixPrivateFile(tmp.Name()) // modes do not reach Windows ACLs
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return fmt.Errorf("save config: %w", err)
	}
	return nil
}
