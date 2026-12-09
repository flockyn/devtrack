package report

import (
	"fmt"

	"github.com/pelletier/go-toml/v2"
)

// settingsFile is report.toml: what a format and prompt cannot say alone.
type settingsFile struct {
	Format   string `toml:"format"`
	Filename string `toml:"filename"`
	Language string `toml:"language,omitempty"`

	DriveFormat string `toml:"drive_format,omitempty"` // missing means docx
}

// Settings returns the files that let another machine make the same report
// and its Drive copy: the format's templates, the prompt and report.toml, by
// path relative to the settings directory.
func (m Merger) Settings(filename, driveFormat string) (map[string][]byte, error) {
	settings, err := toml.Marshal(settingsFile{
		Format: m.Format.Name, Filename: filename, Language: m.Language, DriveFormat: driveFormat,
	})
	if err != nil {
		return nil, fmt.Errorf("report: settings: %w", err)
	}
	files := map[string][]byte{"prompt.md": []byte(m.Prompt), "report.toml": settings}
	for name, src := range m.Format.sources {
		files[m.Format.Name+"/"+name] = src
	}
	return files, nil
}
