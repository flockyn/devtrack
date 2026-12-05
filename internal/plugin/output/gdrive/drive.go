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

// file is the metadata of a Drive file.
type file struct {
	ID       string   `json:"id,omitempty"`
	Name     string   `json:"name,omitempty"`
	MimeType string   `json:"mimeType,omitempty"`
	Parents  []string `json:"parents,omitempty"`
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
		id, err := d.find(ctx, file{Name: name, MimeType: folderType, Parents: []string{parent}})
		if err != nil {
			return "", err
		}
		if id == "" {
			var made file
			err = d.call(ctx, http.MethodPost, "/drive/v3/files", file{Name: name, MimeType: folderType, Parents: []string{parent}}, &made)
			id = made.ID
		}
		if err != nil {
			return "", err
		}
		parent = id
	}
	return parent, nil
}

// find returns the id of the file with f's name, type and parent, or "".
func (d *drive) find(ctx context.Context, f file) (string, error) {
	q := fmt.Sprintf("name = '%s' and mimeType = '%s' and '%s' in parents and trashed = false",
		quote(f.Name), f.MimeType, f.Parents[0])
	var list struct {
		Files []file `json:"files"`
	}
	err := d.call(ctx, http.MethodGet, "/drive/v3/files?"+url.Values{"q": {q}, "fields": {"files(id)"}}.Encode(), nil, &list)
	if err != nil || len(list.Files) == 0 {
		return "", err
	}
	return list.Files[0].ID, nil
}

// quote escapes s for a string in a Drive search query.
func quote(s string) string {
	return strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s)
}

// create uploads content as a new file with meta and returns its id.
func (d *drive) create(ctx context.Context, meta file, content []byte) (string, error) {
	var made file
	err := d.upload(ctx, http.MethodPost, "/upload/drive/v3/files", meta, content, &made)
	return made.ID, err
}

// update replaces the content of the file with id.
func (d *drive) update(ctx context.Context, id string, meta file, content []byte) error {
	return d.upload(ctx, http.MethodPatch, "/upload/drive/v3/files/"+url.PathEscape(id), meta, content, &file{})
}

// upload sends meta and content as one multipart upload.
func (d *drive) upload(ctx context.Context, method, path string, meta file, content []byte, out any) error {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreatePart(textproto.MIMEHeader{"Content-Type": {"application/json; charset=UTF-8"}})
	if err == nil {
		err = json.NewEncoder(part).Encode(meta)
	}
	if err == nil {
		part, err = w.CreatePart(textproto.MIMEHeader{"Content-Type": {meta.MimeType}})
	}
	if err == nil {
		_, err = part.Write(content)
	}
	if err == nil {
		err = w.Close()
	}
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, d.base+path+"?uploadType=multipart", &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "multipart/related; boundary="+w.Boundary())
	return d.do(req, out)
}

// call sends in as JSON, when not nil, and decodes the reply into out.
func (d *drive) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, d.base+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return d.do(req, out)
}

func (d *drive) do(req *http.Request, out any) error {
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
	return json.NewDecoder(resp.Body).Decode(out)
}
