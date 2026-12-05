package fixtures

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
// /latest/download/<file> and /download/<tag>/<file>, and lists the
// releases at /releases as the GitHub releases API does.
type Release struct {
	URL       string
	mu        sync.Mutex
	files     map[string][]byte
	checksums map[string]string
	tags      []string
	assets    map[string][]string
	requested []string
	auth      string
}

// NewRelease starts a fake release server that stops when the test ends.
func NewRelease(t *testing.T) *Release {
	t.Helper()
	r := &Release{files: map[string][]byte{}, checksums: map[string]string{},
		assets: map[string][]string{}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.requested = append(r.requested, req.URL.Path)
		r.auth = req.Header.Get("Authorization")
		if req.URL.Path == "/releases" {
			_ = json.NewEncoder(w).Encode(r.list())
			return
		}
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
	r.publish(t, tag, goos, goarch, []archived{{name: "devtrack", content: []byte(content)}})
}

// PublishBuild adds the archive for goos/goarch to a tag laid out as the
// release build makes it: the binary at bin, with LICENSE and README.md from
// the repository at repo.
func (r *Release) PublishBuild(t *testing.T, tag, goos, goarch, bin, repo string) {
	t.Helper()
	files := []archived{{name: "devtrack", path: bin}, {name: "LICENSE"}, {name: "README.md"}}
	for i, f := range files {
		if f.path == "" {
			f.path = filepath.Join(repo, f.name)
		}
		b, err := os.ReadFile(f.path)
		require.NoError(t, err)
		files[i].content = b
	}
	r.publish(t, tag, goos, goarch, files)
}

// archived is a file in a release archive.
type archived struct {
	name    string
	path    string
	content []byte
}

func (r *Release) publish(t *testing.T, tag, goos, goarch string, files []archived) {
	t.Helper()
	asset, archive := "devtrack_"+goos+"_"+goarch+".tar.gz", tarGz(t, files)
	if goos == "windows" {
		files[0].name += ".exe"
		asset, archive = "devtrack_"+goos+"_"+goarch+".zip", zipped(t, files)
	}
	sum := sha256.Sum256(archive)
	r.add(tag, asset, archive, hex.EncodeToString(sum[:]))
}

func (r *Release) add(tag, asset string, archive []byte, sum string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.assets[tag]; !ok && tag != "latest" {
		r.tags = append(r.tags, tag)
	}
	r.assets[tag] = append(r.assets[tag], asset)
	r.files[path.Join(dir(tag), asset)] = archive
	r.checksums[tag] += sum + "  " + asset + "\n"
	r.files[path.Join(dir(tag), "checksums.txt")] = []byte(r.checksums[tag])
}

// Auth returns the Authorization header of the last request.
func (r *Release) Auth() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.auth
}

type releaseJSON struct {
	Tag        string      `json:"tag_name"`
	Prerelease bool        `json:"prerelease"`
	Assets     []assetJSON `json:"assets"`
}

type assetJSON struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// list returns the published tags, newest first, as the releases API does.
// A tag with a suffix (v0.1.0-rc.1) is a prerelease.
func (r *Release) list() []releaseJSON {
	var out []releaseJSON
	for _, tag := range slices.Backward(r.tags) {
		rel := releaseJSON{Tag: tag, Prerelease: strings.Contains(tag, "-")}
		for _, name := range append(r.assets[tag], "checksums.txt") {
			rel.Assets = append(rel.Assets, assetJSON{Name: name, URL: r.URL + path.Join(dir(tag), name)})
		}
		out = append(out, rel)
	}
	return out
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

func tarGz(t *testing.T, files []archived) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz, err := gzip.NewWriterLevel(&buf, gzip.NoCompression) // fast with a real binary inside
	require.NoError(t, err)
	tw := tar.NewWriter(gz)
	for _, f := range files {
		require.NoError(t, tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.content))}))
		_, err := tw.Write(f.content)
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	return buf.Bytes()
}

func zipped(t *testing.T, files []archived) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: f.name, Method: zip.Store})
		require.NoError(t, err)
		_, err = w.Write(f.content)
		require.NoError(t, err)
	}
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
