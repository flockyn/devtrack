package config

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/flockyn/devtrack/internal/platform"
)

//go:embed starter.toml
var starter []byte

// Starter returns the commented config that WriteStarter writes.
func Starter() []byte {
	return append([]byte(nil), starter...)
}

// WriteStarter creates path with the starter config, readable only by the
// current user. It refuses to overwrite an existing file.
func WriteStarter(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s already exists; edit it, or remove it to start over", path)
	}
	if err != nil {
		return fmt.Errorf("create config: %w", err)
	}
	_, err = f.Write(starter)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return platform.FixPrivateFile(path)
}
