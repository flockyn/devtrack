package gdrive

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"golang.org/x/oauth2"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/docx"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/plugin/output"
	"github.com/flockyn/devtrack/internal/report"
)

const (
	folderType = "application/vnd.google-apps.folder"
	docxType   = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
)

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

// Publish creates the report period's file in the folder.
func (g *GDrive) Publish(ctx context.Context, r output.Report) error {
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
	parent, err := d.folder(ctx, folder)
	if err != nil {
		return err
	}
	meta, content, err := g.file(r)
	if err != nil {
		return err
	}
	meta.Parents = []string{parent}
	_, err = d.create(ctx, meta, content)
	return err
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
