// Package fixtures holds shared test helpers and sample data. It imports no
// project packages, so any test, white-box included, can use it without an
// import cycle.
//
// Report goldens live under report/<format>/, config files and goldens under
// config/. Both are embedded, so tests read them without depending on the
// working directory. To rewrite the goldens after an intended output change,
// run the tests with -update:
//
//	go test ./internal/report ./internal/config -update
//
// Event store samples live under events/: hand-written day files and the
// folded result expected from reading them.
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

//go:embed report config events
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

// Events returns the event fixture at path, relative to events/, such as
// "day.input.jsonl".
func Events(t *testing.T, path string) []byte {
	t.Helper()
	b, err := files.ReadFile("events/" + path)
	require.NoError(t, err)
	return b
}

// AssertEvents compares got with the event golden at path, relative to
// events/. With -update it writes got to the golden's source file instead.
func AssertEvents(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		writeSource(t, "events/"+path, got)
		return
	}
	assert.Equal(t, string(Events(t, path)), string(got))
}

// Config returns the config fixture at path, relative to config/, such as
// "secrets.input.toml".
func Config(t *testing.T, path string) []byte {
	t.Helper()
	b, err := files.ReadFile("config/" + path)
	require.NoError(t, err)
	return b
}

// AssertConfig compares got with the config golden at path, relative to
// config/. With -update it writes got to the golden's source file instead.
func AssertConfig(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		writeSource(t, "config/"+path, got)
		return
	}
	assert.Equal(t, string(Config(t, path)), string(got))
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
