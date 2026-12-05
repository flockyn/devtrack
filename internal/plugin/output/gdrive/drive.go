package gdrive

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
)

// drive calls the Drive API v3 as the signed-in user.
type drive struct {
	http *http.Client
	base string
}

// file is a Drive file's metadata and, for an upload, its content.
type file struct {
	ID       string   `json:"id,omitempty"`
	Name     string   `json:"name,omitempty"`
	MimeType string   `json:"mimeType,omitempty"`
	Parents  []string `json:"parents,omitempty"`
	Content  []byte   `json:"-"`
}

// apiError is a Drive API reply with an error status.
type apiError struct {
	Status  int
	Message string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("google drive: %d %s", e.Status, e.Message)
}

// folder returns the id of the folder at the slash-separated path, making
// the folders that are missing. The empty path is the Drive's root.
func (d *drive) folder(ctx context.Context, path string) (string, error) {
	parent := "root"
	if path == "" {
		return parent, nil
	}
	for _, name := range strings.Split(path, "/") {
		id, err := d.findFolder(ctx, name, parent)
		if err == nil && id == "" {
			made := file{Name: name, MimeType: folderType, Parents: []string{parent}}
			err = d.do(ctx, call{method: http.MethodPost, path: "/drive/v3/files", json: made, out: &made})
			id = made.ID
		}
		if err != nil {
			return "", err
		}
		parent = id
	}
	return parent, nil
}

// findFolder returns the id of the folder called name in parent, or "".
func (d *drive) findFolder(ctx context.Context, name, parent string) (string, error) {
	q := fmt.Sprintf("name = '%s' and mimeType = '%s' and '%s' in parents and trashed = false",
		queryQuoter.Replace(name), folderType, parent)
	var list struct {
		Files []file `json:"files"`
	}
	path := "/drive/v3/files?" + url.Values{"q": {q}, "fields": {"files(id)"}}.Encode()
	if err := d.do(ctx, call{method: http.MethodGet, path: path, out: &list}); err != nil || len(list.Files) == 0 {
		return "", err
	}
	return list.Files[0].ID, nil
}

// queryQuoter escapes a string in a Drive search query.
var queryQuoter = strings.NewReplacer(`\`, `\\`, `'`, `\'`)

// create uploads f as a new file and returns its id.
func (d *drive) create(ctx context.Context, f file) (string, error) {
	var made file
	err := d.do(ctx, call{method: http.MethodPost, path: "/upload/drive/v3/files", upload: &f, out: &made})
	return made.ID, err
}

// update replaces the content of the file with id by f's.
func (d *drive) update(ctx context.Context, id string, f file) error {
	path := "/upload/drive/v3/files/" + url.PathEscape(id)
	return d.do(ctx, call{method: http.MethodPatch, path: path, upload: &f, out: &file{}})
}

// call is one Drive API request: json is sent as the body, or upload as a
// multipart upload of its metadata and content; the reply goes into out.
type call struct {
	method, path string
	json         any
	upload       *file
	out          any
}

func (d *drive) do(ctx context.Context, c call) error {
	body, typ, err := c.body()
	if err != nil {
		return err
	}
	if c.upload != nil {
		c.path += "?uploadType=multipart"
	}
	req, err := http.NewRequestWithContext(ctx, c.method, d.base+c.path, body)
	if err != nil {
		return err
	}
	if typ != "" {
		req.Header.Set("Content-Type", typ)
	}
	resp, err := d.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		var reply struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&reply)
		return &apiError{Status: resp.StatusCode, Message: reply.Error.Message}
	}
	return json.NewDecoder(resp.Body).Decode(c.out)
}

// body returns the request body of c and its content type, if any.
func (c call) body() (io.Reader, string, error) {
	if c.upload == nil {
		if c.json == nil {
			return nil, "", nil
		}
		b, err := json.Marshal(c.json)
		return bytes.NewReader(b), "application/json", err
	}
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	meta, err := w.CreatePart(textproto.MIMEHeader{"Content-Type": {"application/json; charset=UTF-8"}})
	if err != nil {
		return nil, "", err
	}
	if err := json.NewEncoder(meta).Encode(c.upload); err != nil {
		return nil, "", err
	}
	media, err := w.CreatePart(textproto.MIMEHeader{"Content-Type": {c.upload.MimeType}})
	if err != nil {
		return nil, "", err
	}
	if _, err := media.Write(c.upload.Content); err != nil {
		return nil, "", err
	}
	return &buf, "multipart/related; boundary=" + w.Boundary(), w.Close()
}
