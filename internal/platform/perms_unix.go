//go:build unix

package platform

import (
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// privateMode is the mode a private file must have.
const privateMode fs.FileMode = 0o600

// CheckPrivateFile reports an *InsecureFileError when group or others have any
// access to path. Mode 0600 (or stricter) passes.
func CheckPrivateFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("check permissions: %w", err)
	}
	mode := info.Mode().Perm()
	if mode&0o077 == 0 {
		return nil
	}
	return &InsecureFileError{
		Path:    path,
		Problem: fmt.Sprintf("is accessible by group or others (mode %04o, want %04o)", mode, privateMode),
		Fix:     "chmod 600 " + shellQuote(path),
	}
}

// FixPrivateFile sets mode 0600 on path.
func FixPrivateFile(path string) error {
	if err := os.Chmod(path, privateMode); err != nil {
		return fmt.Errorf("fix permissions: %w", err)
	}
	return nil
}

// shellQuote quotes s for a POSIX shell when it contains anything beyond a
// conservative set of safe characters.
func shellQuote(s string) string {
	safe := func(r rune) bool {
		return r < 128 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			strings.ContainsRune("/._-+:,@%", r))
	}
	if s != "" && strings.IndexFunc(s, func(r rune) bool { return !safe(r) }) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
