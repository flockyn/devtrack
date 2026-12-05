package gdrive

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"golang.org/x/oauth2"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/docx"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/output"
	"github.com/flockyn/devtrack/internal/report"
)

const (
	folderType = "application/vnd.google-apps.folder"
	docxType   = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
)

// init registers the plugin under the built-in gdrive spec, so config
// validation stays the same.
func init() {
	spec, ok := config.Lookup(config.KindOutput, "gdrive")
	if !ok {
		panic("gdrive: no built-in config spec")
	}
	plugin.Register(config.KindOutput, "gdrive", plugin.Def{
		Spec: spec,
		New:  func(s config.Section) (any, error) { return New(s) },
	})
}

// GDrive keeps one file per report period in a Drive folder.
type GDrive struct {
	conf   *oauth2.Config
	base   string
	folder string // a filename pattern, such as Activity/{{.ISOYear}}
	format string // docx or md
	state  string
}

// New makes a Drive output from a valid [[outputs]] section.
func New(s config.Section) (*GDrive, error) {
	conf, err := oauthConfig(s)
	if err != nil {
		return nil, err
	}
	paths, err := platform.DefaultPaths()
	if err != nil {
		return nil, err
	}
	return &GDrive{
		conf: conf, base: Google.BaseURL, folder: s.String("folder"),
		format: cmp.Or(s.String("format"), "docx"), state: paths.State,
	}, nil
}

// filesFile maps each uploaded file's folder/name to its Drive id, in the
// state dir.
const filesFile = "gdrive-files.json"

// Publish updates the report period's file by the id stored at its first
// upload, or creates it in the folder when there is none or it is gone.
func (g *GDrive) Publish(ctx context.Context, r output.Report) error {
	if r.Path == "" {
		return nil
	}
	d, err := g.drive(ctx)
	if err != nil {
		return err
	}
	folder := ""
	if g.folder != "" {
		if folder, err = report.RenderFilename(g.folder, r.Day); err != nil {
			return fmt.Errorf("gdrive folder: %w", err)
		}
	}
	meta, content, err := g.file(r)
	if err != nil {
		return err
	}
	ids := g.loadIDs()
	key := path.Join(folder, meta.Name)
	if id, ok := ids[key]; ok {
		var gone *apiError
		if err := d.update(ctx, id, meta, content); !errors.As(err, &gone) || gone.Status != http.StatusNotFound {
			return err
		}
	}
	parent, err := d.folder(ctx, folder)
	if err != nil {
		return err
	}
	meta.Parents = []string{parent}
	if ids[key], err = d.create(ctx, meta, content); err != nil {
		return err
	}
	return g.saveIDs(ids)
}

// loadIDs reads the stored file ids; a missing or broken file stores none.
func (g *GDrive) loadIDs() map[string]string {
	ids := map[string]string{}
	if b, err := os.ReadFile(filepath.Join(g.state, filesFile)); err == nil {
		_ = json.Unmarshal(b, &ids)
	}
	return ids
}

func (g *GDrive) saveIDs(ids map[string]string) error {
	b, err := json.MarshalIndent(ids, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(g.state, filesFile), b, 0o600)
}

// file returns the Drive metadata and content of r in the output's format.
func (g *GDrive) file(r output.Report) (file, []byte, error) {
	base := strings.TrimSuffix(path.Base(r.Path), path.Ext(r.Path))
	if g.format == "md" {
		return file{Name: base + ".md", MimeType: "text/markdown"}, r.Content, nil
	}
	b, err := docx.Convert(r.Content)
	return file{Name: base + ".docx", MimeType: docxType}, b, err
}

// drive returns a Drive client signed in with the stored refresh token.
func (g *GDrive) drive(ctx context.Context) (*drive, error) {
	b, err := os.ReadFile(filepath.Join(g.state, tokenFile))
	if err != nil {
		return nil, fmt.Errorf("gdrive is not signed in; run devtrack auth gdrive: %w", err)
	}
	var tok oauth2.Token
	if err := json.Unmarshal(b, &tok); err != nil {
		return nil, fmt.Errorf("gdrive token: %w", err)
	}
	return &drive{http: g.conf.Client(ctx, &tok), base: g.base}, nil
}
