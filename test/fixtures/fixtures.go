// Package fixtures holds shared, package-agnostic test helpers and sample data
// used across the suite. It deliberately imports no project packages so any
// test (white-box included) can use it without an import cycle.
//
// Report goldens live under report/<format>/ and are embedded, so tests read
// them without depending on the working directory. To rewrite the goldens
// after an intended output change, run the tests with -update:
//
//	go test ./internal/report -update
//
// The flag writes to the source files in this directory, not to the embedded
// copy, so run the tests once more afterwards to compare against them.
package fixtures

import (
	"embed"
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//go:embed report
var files embed.FS

var update = flag.Bool("update", false, "rewrite golden files in test/fixtures")

// Report returns the report fixture at path, relative to report/, such as
// "weekly-days/hand_edited.input.md".
func Report(t *testing.T, path string) []byte {
	t.Helper()
	b, err := files.ReadFile("report/" + path)
	require.NoError(t, err)
	return b
}

// AssertReport compares got with the report golden at path, relative to
// report/. With -update it writes got to the golden's source file instead.
func AssertReport(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		writeSource(t, "report/"+path, got)
		return
	}
	assert.Equal(t, string(Report(t, path)), string(got))
}

// writeSource writes b to the fixture's file in the source tree, found
// relative to this file.
func writeSource(t *testing.T, path string, b []byte) {
	t.Helper()
	_, self, _, ok := runtime.Caller(0)
	require.True(t, ok, "locate fixtures source directory")
	dst := filepath.Join(filepath.Dir(self), filepath.FromSlash(path))
	require.NoError(t, os.MkdirAll(filepath.Dir(dst), 0o755))
	require.NoError(t, os.WriteFile(dst, b, 0o644))
}
