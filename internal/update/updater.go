package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// Updater updates the binary at Exe from the releases at API.
type Updater struct {
	API     string // the repository's API URL, such as https://api.github.com/repos/<owner>/<repo>
	Token   string // sent as a bearer token when set
	Current string // the running version
	Major   bool   // allow a newer major version
	Exe     string // the binary to replace, with symbolic links resolved
	GOOS    string
	GOARCH  string
}

// Result is the version updated from and to; they are equal when no update
// was needed. Manager is the command to run instead when a package manager
// installed the binary.
type Result struct {
	From, To string
	Manager  string
}

// Run replaces Exe with the newest release it may update to.
func (u Updater) Run(ctx context.Context) (Result, error) {
	RemoveOld(u.Exe)
	from := version(u.Current)
	if cmd := Manager(u.Exe); cmd != "" {
		return Result{From: from, Manager: cmd}, nil
	}
	releases, err := u.releases(ctx)
	if err != nil {
		return Result{}, err
	}
	rel, ok, err := Newest(releases, u.Current, u.Major)
	if err != nil || !ok {
		return Result{From: from, To: from}, err
	}
	binary, err := u.download(ctx, rel)
	if err != nil {
		return Result{}, err
	}
	if err := replace(u.Exe, binary, u.GOOS); err != nil {
		return Result{}, err
	}
	return Result{From: from, To: rel.Tag}, nil
}

// download returns the binary in rel's archive for u.GOOS and u.GOARCH,
// once the archive matches its sha256 in checksums.txt.
func (u Updater) download(ctx context.Context, rel Release) ([]byte, error) {
	name := assetName(u.GOOS, u.GOARCH)
	sums, err := u.fetch(ctx, rel, "checksums.txt")
	if err != nil {
		return nil, err
	}
	archive, err := u.fetch(ctx, rel, name)
	if err != nil {
		return nil, err
	}
	if err := verify(archive, sums, name); err != nil {
		return nil, err
	}
	return extract(archive, name)
}

// assetName returns the release archive for goos and goarch, as the install scripts name it.
func assetName(goos, goarch string) string {
	if goos == "windows" {
		return "devtrack_" + goos + "_" + goarch + ".zip"
	}
	return "devtrack_" + goos + "_" + goarch + ".tar.gz"
}

// fetch returns the content of rel's file named name.
func (u Updater) fetch(ctx context.Context, rel Release, name string) ([]byte, error) {
	a, err := rel.asset(name)
	if err != nil {
		return nil, err
	}
	body, err := u.open(ctx, a.URL, "application/octet-stream")
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	return io.ReadAll(body)
}

// releases returns the repository's releases.
func (u Updater) releases(ctx context.Context) ([]Release, error) {
	body, err := u.open(ctx, u.API+"/releases?per_page=100", "application/vnd.github+json")
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	var releases []Release
	if err := json.NewDecoder(body).Decode(&releases); err != nil {
		return nil, fmt.Errorf("read the releases: %w", err)
	}
	return releases, nil
}

// open sends a GET for url and returns the body of a 200 response.
func (u Updater) open(ctx context.Context, url, accept string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	if u.Token != "" {
		req.Header.Set("Authorization", "Bearer "+u.Token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", url, resp.Status)
	}
	return resp.Body, nil
}

// verify checks that archive matches the sha256 listed for name in sums.
func verify(archive, sums []byte, name string) error {
	for line := range strings.Lines(string(sums)) {
		fields := strings.Fields(line)
		if len(fields) != 2 || fields[1] != name {
			continue
		}
		sum := sha256.Sum256(archive)
		if got := hex.EncodeToString(sum[:]); got != fields[0] {
			return fmt.Errorf("checksum mismatch for %s (expected %s, got %s)", name, fields[0], got)
		}
		return nil
	}
	return fmt.Errorf("%s is not listed in checksums.txt", name)
}

// replace puts binary at exe through a temporary file next to it and a rename.
// Windows cannot replace a running binary, so there exe is first moved aside.
func replace(exe string, binary []byte, goos string) error {
	info, err := os.Stat(exe)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(exe), ".devtrack-update-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(binary)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), info.Mode().Perm())
	}
	if err != nil {
		return err
	}
	if goos != "windows" {
		return os.Rename(tmp.Name(), exe)
	}
	if err := os.Rename(exe, exe+".old"); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), exe); err != nil {
		_ = os.Rename(exe+".old", exe)
		return err
	}
	return nil
}

// RemoveOld removes the binary a Windows update moved aside, if any.
func RemoveOld(exe string) {
	_ = os.Remove(exe + ".old")
}
