package cli

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertDocxWritesNextToInput(t *testing.T) {
	in := filepath.Join(t.TempDir(), "2026-W49.md")
	require.NoError(t, os.WriteFile(in, []byte("# Weekly Activity Log\n"), 0o644))

	out, err := run(t, "dev", "convert", "docx", in)
	require.NoError(t, err)
	want := filepath.Join(filepath.Dir(in), "2026-W49.docx")
	assert.Equal(t, "Wrote "+want+"\n", out)
	assert.Contains(t, documentXML(t, want), "Weekly Activity Log")
}

func TestConvertDocxOutputFlag(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "log.md")
	require.NoError(t, os.WriteFile(in, []byte("Some text\n"), 0o644))
	want := filepath.Join(dir, "out", "report.docx")
	require.NoError(t, os.MkdirAll(filepath.Dir(want), 0o755))

	out, err := run(t, "dev", "convert", "docx", in, "-o", want)
	require.NoError(t, err)
	assert.Equal(t, "Wrote "+want+"\n", out)
	assert.Contains(t, documentXML(t, want), "Some text")
	assert.NoFileExists(t, filepath.Join(dir, "log.docx"))
}

func TestConvertDocxMissingInput(t *testing.T) {
	_, err := run(t, "dev", "convert", "docx", filepath.Join(t.TempDir(), "absent.md"))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

// documentXML returns word/document.xml from the .docx file at path.
func documentXML(t *testing.T, path string) string {
	t.Helper()
	r, err := zip.OpenReader(path)
	require.NoError(t, err)
	defer func() { _ = r.Close() }()
	f, err := r.Open("word/document.xml")
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(f)
	require.NoError(t, err)
	return string(b)
}
