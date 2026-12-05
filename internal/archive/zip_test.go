package archive

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeFiles writes each slash-separated path with its content under dir.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
}

// corrupt flips a byte in the middle of the compressed data of the entry
// called name in the zip b.
func corrupt(t *testing.T, b []byte, name string) {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	require.NoError(t, err)
	for _, f := range r.File {
		if f.Name == name {
			off, err := f.DataOffset()
			require.NoError(t, err)
			b[off+int64(f.CompressedSize64)/2] ^= 0xff
			return
		}
	}
	t.Fatalf("no entry %s", name)
}

func TestVerifyChecksEveryEntryAgainstTheOriginals(t *testing.T) {
	names := []string{"events/2025/12/31.jsonl", "logs/2025/2025_W52.md"}
	setup := func(t *testing.T) (dir, zipPath string, b []byte) {
		dir = t.TempDir()
		writeFiles(t, dir, map[string]string{names[0]: `{"id":"a"}` + "\n", names[1]: "# Week 52\n"})
		b, err := zipFiles(dir, names)
		require.NoError(t, err)
		return dir, filepath.Join(t.TempDir(), "2025.zip"), b
	}
	t.Run("a good zip", func(t *testing.T) {
		dir, zipPath, b := setup(t)
		require.NoError(t, os.WriteFile(zipPath, b, 0o644))

		assert.NoError(t, verify(zipPath, dir, names))
	})
	t.Run("a corrupted entry", func(t *testing.T) {
		dir, zipPath, b := setup(t)
		corrupt(t, b, names[1])
		require.NoError(t, os.WriteFile(zipPath, b, 0o644))

		assert.ErrorIs(t, verify(zipPath, dir, names), ErrCorrupt)
	})
	t.Run("a missing entry", func(t *testing.T) {
		dir, zipPath, _ := setup(t)
		b, err := zipFiles(dir, names[:1])
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(zipPath, b, 0o644))

		assert.ErrorIs(t, verify(zipPath, dir, names), ErrCorrupt)
	})
	t.Run("a changed original", func(t *testing.T) {
		dir, zipPath, b := setup(t)
		require.NoError(t, os.WriteFile(zipPath, b, 0o644))
		writeFiles(t, dir, map[string]string{names[1]: "# Week 52, edited\n"})

		assert.ErrorIs(t, verify(zipPath, dir, names), ErrCorrupt)
	})
	t.Run("not a zip", func(t *testing.T) {
		dir, zipPath, _ := setup(t)
		require.NoError(t, os.WriteFile(zipPath, []byte("junk"), 0o644))

		assert.ErrorIs(t, verify(zipPath, dir, names), ErrCorrupt)
	})
}
