package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/report"
)

// Load reads the config file at path, refuses it when others can access it,
// and returns it decoded and validated.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	if err := platform.CheckPrivateFile(path); err != nil {
		return nil, err
	}
	return Parse(path, data)
}

// Parse decodes and validates data. Every problem is reported as part of a
// *ValidationError, with file as the name to show.
func Parse(file string, data []byte) (*Config, error) {
	cfg := Default()
	cfg.file = file
	cfg.pos = indexPositions(data)
	ps := &problems{pos: cfg.pos}
	dec := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		if !decodeProblems(ps, err) {
			return nil, ps.err(file)
		}
	}
	applyDefaults(&cfg)
	validate(ps, &cfg)
	if err := ps.err(file); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// decodeProblems turns a decode error into problems. It reports whether the
// decoded config is complete enough to validate further.
func decodeProblems(ps *problems, err error) bool {
	var strict *toml.StrictMissingError
	if errors.As(err, &strict) {
		for _, e := range strict.Errors {
			line, _ := e.Position()
			ps.list = append(ps.list, Problem{Key: ps.pos.at(line, e.Key()), Line: line, Message: "unknown key"})
		}
		return true
	}
	var de *toml.DecodeError
	if errors.As(err, &de) {
		line, _ := de.Position()
		ps.list = append(ps.list, Problem{Key: ps.pos.at(line, de.Key()), Line: line, Message: decodeMessage(de)})
		return false
	}
	ps.list = append(ps.list, Problem{Message: err.Error()})
	return false
}

// decodeMessage drops the library's "toml: " prefix.
func decodeMessage(de *toml.DecodeError) string {
	msg, _ := strings.CutPrefix(de.Error(), "toml: ")
	return msg
}

func applyDefaults(cfg *Config) {
	if cfg.Report.Filename != "" {
		return
	}
	switch cfg.Report.Format {
	case report.FormatWeeklyDays:
		cfg.Report.Filename = report.WeeklyDaysFilename
	case report.FormatDaily:
		cfg.Report.Filename = report.DailyFilename
	}
}
