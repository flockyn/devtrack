package fixtures

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// Tokens the fake Google sign-in issues and the fake Drive API accepts.
const (
	GDriveRefreshToken = "test-refresh-token"
	GDriveAccessToken  = "test-access-token"
)

const gdriveCode = "test-code"

// GDriveFile is a file or folder in the fake Drive.
type GDriveFile struct {
	ID       string
	Name     string
	MimeType string
	Parents  []string
	Content  []byte
	Updates  int // how many times its content was replaced
}

// GDrive is a fake Google sign-in (consent page and token endpoint) and
// Drive API for one OAuth client. AuthURL, TokenURL and URL (the API base)
// are where a client under test should send its requests.
type GDrive struct {
	URL      string
	AuthURL  string
	TokenURL string

	clientID, clientSecret string

	mu        sync.Mutex
	files     []*GDriveFile
	challenge string
	redirect  string
	code      string
	nextID    int
}

// NewGDrive starts a fake for the OAuth client clientID with clientSecret,
// closed when t ends.
func NewGDrive(t testing.TB, clientID, clientSecret string) *GDrive {
	t.Helper()
	f := &GDrive{clientID: clientID, clientSecret: clientSecret}
	srv := httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(srv.Close)
	f.URL, f.AuthURL, f.TokenURL = srv.URL, srv.URL+"/auth", srv.URL+"/token"
	return f
}

// Approve plays the browser: it checks the consent page URL a client opened
// and follows the redirect back to the client with an authorization code.
func (f *GDrive) Approve(authURL string) error {
	u, err := url.Parse(authURL)
	if err != nil {
		return err
	}
	q := u.Query()
	switch {
	case q.Get("client_id") != f.clientID:
		return fmt.Errorf("client_id %q", q.Get("client_id"))
	case q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "":
		return errors.New("no S256 code challenge")
	case q.Get("access_type") != "offline":
		return errors.New("no offline access")
	}
	f.mu.Lock()
	f.challenge, f.redirect, f.code = q.Get("code_challenge"), q.Get("redirect_uri"), gdriveCode
	f.mu.Unlock()
	return redirect(q.Get("redirect_uri"), url.Values{"code": {gdriveCode}, "state": {q.Get("state")}})
}

// Deny plays the browser of a user who refuses consent on authURL.
func (f *GDrive) Deny(authURL string) error {
	u, err := url.Parse(authURL)
	if err != nil {
		return err
	}
	q := u.Query()
	return redirect(q.Get("redirect_uri"), url.Values{"error": {"access_denied"}, "state": {q.Get("state")}})
}

func redirect(to string, q url.Values) error {
	resp, err := http.Get(to + "?" + q.Encode())
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, err = io.Copy(io.Discard, resp.Body)
	return err
}

// Files returns the files and folders in the fake Drive, oldest first.
func (f *GDrive) Files() []GDriveFile {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]GDriveFile, len(f.files))
	for i, file := range f.files {
		out[i] = *file
	}
	return out
}

// Delete removes the file with id, as a user deleting it in Drive would.
func (f *GDrive) Delete(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, file := range f.files {
		if file.ID == id {
			f.files = append(f.files[:i], f.files[i+1:]...)
			return
		}
	}
}

func (f *GDrive) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/token" {
		f.token(w, r)
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+GDriveAccessToken {
		reply(w, http.StatusUnauthorized, driveError("Invalid Credentials"))
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/drive/v3/files":
		reply(w, http.StatusOK, map[string]any{"files": f.search(r.URL.Query().Get("q"))})
	case r.Method == http.MethodPost && r.URL.Path == "/drive/v3/files":
		var meta GDriveFile
		if err := json.NewDecoder(r.Body).Decode(&meta); err != nil {
			reply(w, http.StatusBadRequest, driveError(err.Error()))
			return
		}
		reply(w, http.StatusOK, map[string]string{"id": f.create(meta).ID})
	case r.Method == http.MethodPost && r.URL.Path == "/upload/drive/v3/files":
		meta, content, err := multipartBody(r)
		if err != nil {
			reply(w, http.StatusBadRequest, driveError(err.Error()))
			return
		}
		meta.Content = content
		reply(w, http.StatusOK, map[string]string{"id": f.create(meta).ID})
	case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/upload/drive/v3/files/"):
		f.update(w, r, strings.TrimPrefix(r.URL.Path, "/upload/drive/v3/files/"))
	default:
		reply(w, http.StatusNotFound, driveError("Not Found"))
	}
}

func (f *GDrive) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	id, secret, ok := r.BasicAuth()
	if !ok {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	if id != f.clientID || secret != f.clientSecret {
		reply(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch r.PostForm.Get("grant_type") {
	case "authorization_code":
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		if f.code == "" || r.PostForm.Get("code") != f.code || r.PostForm.Get("redirect_uri") != f.redirect ||
			base64.RawURLEncoding.EncodeToString(sum[:]) != f.challenge {
			reply(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
			return
		}
		f.code = ""
		reply(w, http.StatusOK, map[string]any{
			"access_token": GDriveAccessToken, "refresh_token": GDriveRefreshToken, "token_type": "Bearer", "expires_in": 3600,
		})
	case "refresh_token":
		if r.PostForm.Get("refresh_token") != GDriveRefreshToken {
			reply(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
			return
		}
		reply(w, http.StatusOK, map[string]any{"access_token": GDriveAccessToken, "token_type": "Bearer", "expires_in": 3600})
	default:
		reply(w, http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
	}
}

var (
	queryName   = regexp.MustCompile(`name = '((?:[^'\\]|\\.)*)'`)
	queryParent = regexp.MustCompile(`'([^']*)' in parents`)
	queryMime   = regexp.MustCompile(`mimeType = '([^']*)'`)
)

// search returns the files matching the name, parent and mimeType terms of
// q. The caller holds f.mu.
func (f *GDrive) search(q string) []map[string]string {
	out := []map[string]string{}
	for _, file := range f.files {
		if m := queryName.FindStringSubmatch(q); m != nil && unescapeQuery(m[1]) != file.Name {
			continue
		}
		if m := queryParent.FindStringSubmatch(q); m != nil && (len(file.Parents) == 0 || file.Parents[0] != m[1]) {
			continue
		}
		if m := queryMime.FindStringSubmatch(q); m != nil && m[1] != file.MimeType {
			continue
		}
		out = append(out, map[string]string{"id": file.ID, "name": file.Name})
	}
	return out
}

func unescapeQuery(s string) string {
	return strings.NewReplacer(`\'`, `'`, `\\`, `\`).Replace(s)
}

// create adds a file made from meta. The caller holds f.mu.
func (f *GDrive) create(meta GDriveFile) *GDriveFile {
	f.nextID++
	meta.ID = fmt.Sprintf("file%d", f.nextID)
	if len(meta.Parents) == 0 {
		meta.Parents = []string{"root"}
	}
	f.files = append(f.files, &meta)
	return &meta
}

// update replaces the content of the file with id. The caller holds f.mu.
func (f *GDrive) update(w http.ResponseWriter, r *http.Request, id string) {
	meta, content, err := multipartBody(r)
	if err != nil {
		reply(w, http.StatusBadRequest, driveError(err.Error()))
		return
	}
	if len(meta.Parents) > 0 {
		reply(w, http.StatusBadRequest, driveError("parents is not writable in update"))
		return
	}
	for _, file := range f.files {
		if file.ID == id {
			file.Content = content
			file.Updates++
			if meta.Name != "" {
				file.Name = meta.Name
			}
			reply(w, http.StatusOK, map[string]string{"id": id})
			return
		}
	}
	reply(w, http.StatusNotFound, driveError("File not found: "+id))
}

// multipartBody reads a multipart upload: the JSON metadata, then the media.
func multipartBody(r *http.Request) (GDriveFile, []byte, error) {
	var meta GDriveFile
	if r.URL.Query().Get("uploadType") != "multipart" {
		return meta, nil, errors.New("uploadType is not multipart")
	}
	typ, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || typ != "multipart/related" {
		return meta, nil, fmt.Errorf("content type %q", r.Header.Get("Content-Type"))
	}
	mr := multipart.NewReader(r.Body, params["boundary"])
	part, err := mr.NextPart()
	if err != nil {
		return meta, nil, err
	}
	if err := json.NewDecoder(part).Decode(&meta); err != nil {
		return meta, nil, err
	}
	if part, err = mr.NextPart(); err != nil {
		return meta, nil, err
	}
	content, err := io.ReadAll(part)
	return meta, content, err
}

func driveError(message string) map[string]any {
	return map[string]any{"error": map[string]any{"message": message}}
}
