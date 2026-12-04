package fixtures

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// Release serves fake release files the way GitHub does:
// /latest/download/<file> and /download/<tag>/<file>.
type Release struct {
	URL       string
	mu        sync.Mutex
	files     map[string][]byte
	checksums map[string]string
	requested []string
}

// NewRelease starts a fake release server that stops when the test ends.
func NewRelease(t *testing.T) *Release {
	t.Helper()
	r := &Release{files: map[string][]byte{}, checksums: map[string]string{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.requested = append(r.requested, req.URL.Path)
		body, ok := r.files[req.URL.Path]
		if !ok {
			http.NotFound(w, req)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	r.URL = srv.URL
	return r
}

// dir returns the URL path holding a tag's files; tag "latest" is the latest release.
func dir(tag string) string {
	if tag == "latest" {
		return "/latest/download"
	}
	return "/download/" + tag
}

// Publish adds the archive for goos/goarch to a tag, holding a devtrack
// binary with the given content, and lists it in the tag's checksums.txt.
func (r *Release) Publish(t *testing.T, tag, goos, goarch, content string) {
	t.Helper()
	asset, archive := "devtrack_"+goos+"_"+goarch+".tar.gz", tarGz(t, "devtrack", content)
	if goos == "windows" {
		asset, archive = "devtrack_"+goos+"_"+goarch+".zip", zipped(t, "devtrack.exe", content)
	}
	sum := sha256.Sum256(archive)
	r.add(tag, asset, archive, hex.EncodeToString(sum[:]))
}

func (r *Release) add(tag, asset string, archive []byte, sum string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.files[path.Join(dir(tag), asset)] = archive
	r.checksums[tag] += sum + "  " + asset + "\n"
	r.files[path.Join(dir(tag), "checksums.txt")] = []byte(r.checksums[tag])
}

// SetChecksums replaces a tag's checksums.txt.
func (r *Release) SetChecksums(tag, content string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.files[path.Join(dir(tag), "checksums.txt")] = []byte(content)
}

// Requests returns the URL paths asked for so far.
func (r *Release) Requests() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.requested...)
}

func tarGz(t *testing.T, name, content string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	require.NoError(t, tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content))}))
	_, err := tw.Write([]byte(content))
	require.NoError(t, err)
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	return buf.Bytes()
}

func zipped(t *testing.T, name, content string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(name)
	require.NoError(t, err)
	_, err = w.Write([]byte(content))
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

// RunInstaller runs cmd with the installer variables cleared and the
// environment changed by env, later values winning and an empty value
// removing the variable, and returns its combined output.
func RunInstaller(cmd *exec.Cmd, env ...string) (string, error) {
	env = append([]string{"DEVTRACK_VERSION=", "DEVTRACK_REPO=", "DEVTRACK_INSTALL_DIR=", "DEVTRACK_DOWNLOAD_URL="}, env...)
	cmd.Env = environ(os.Environ(), env)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// environ applies changes to base and returns it sorted, as Windows expects.
// Names ignore case on Windows.
func environ(base, changes []string) []string {
	key := func(name string) string {
		if runtime.GOOS == "windows" {
			return strings.ToUpper(name)
		}
		return name
	}
	vars := map[string]string{}
	for _, kv := range append(base, changes...) {
		name, value, _ := strings.Cut(kv, "=")
		if name == "" {
			continue
		}
		if value == "" {
			delete(vars, key(name))
			continue
		}
		vars[key(name)] = kv
	}
	env := make([]string, 0, len(vars))
	for _, kv := range vars {
		env = append(env, kv)
	}
	slices.SortFunc(env, func(a, b string) int { return strings.Compare(key(a), key(b)) })
	return env
}

// ReadFile returns the file's content, or "" when it doesn't exist.
func ReadFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if os.IsNotExist(err) {
		return ""
	}
	require.NoError(t, err)
	return string(b)
}

// FakeBin writes sh scripts into a new folder and returns a PATH setting
// with that folder first.
func FakeBin(t *testing.T, scripts map[string]string) string {
	t.Helper()
	bin := t.TempDir()
	for name, body := range scripts {
		require.NoError(t, os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body), 0o755))
	}
	return "PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH")
}
