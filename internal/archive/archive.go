package archive

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/logrepo"
	"github.com/flockyn/devtrack/internal/plugin/output"
	"github.com/flockyn/devtrack/internal/report"
	"github.com/flockyn/devtrack/internal/store"
)

// Archiver archives finished years of the log repo.
type Archiver struct {
	Config  config.Archive
	Dir     string // the log repo
	Repo    *logrepo.Repo
	Store   *store.Store // the local events
	Outputs []output.Output

	zip func(dir string, files []string) ([]byte, error) // zipFiles when nil
}

// Errors Plan and Run return for a year they leave alone.
var (
	ErrArchived = errors.New("archive: the year is already archived")
	ErrNotOver  = errors.New("archive: the year's last ISO week is not over")
)

// Plan is what archiving a year writes and removes.
type Plan struct {
	Year   int
	Zip    string      // slash-separated, relative to the log repo
	Files  []string    // the log repo files the zip holds
	Remove []string    // the log repo files removed once the zip is verified
	Local  []time.Time // the local days whose files are deleted
}

// Run pulls the log repo, archives year at now, pushes, and returns what it
// did.
func (a *Archiver) Run(ctx context.Context, year int, now time.Time) (Plan, error) {
	if err := a.Repo.Pull(ctx); err != nil {
		return Plan{}, err
	}
	p, err := a.Plan(ctx, year, now)
	if err != nil || len(p.Files) == 0 {
		return p, err
	}
	zipFn := a.zip
	if zipFn == nil {
		zipFn = zipFiles
	}
	b, err := zipFn(a.Dir, p.Files)
	if err != nil {
		return p, err
	}
	zipPath := filepath.Join(a.Dir, filepath.FromSlash(p.Zip))
	if err := os.MkdirAll(filepath.Dir(zipPath), 0o755); err != nil {
		return p, fmt.Errorf("archive: %w", err)
	}
	if err := os.WriteFile(zipPath, b, 0o644); err != nil {
		return p, fmt.Errorf("archive: %w", err)
	}
	if err := verify(zipPath, a.Dir, p.Files); err != nil {
		return p, errors.Join(err, os.Remove(zipPath))
	}
	if err := a.remove(p.Remove); err != nil {
		return p, err
	}
	if err := a.Repo.Publish(ctx, "chore: archive "+strconv.Itoa(year), append([]string{p.Zip}, a.roots(year)...)...); err != nil {
		return p, err
	}
	sent := a.send(ctx, output.Archive{Year: year, Path: p.Zip, Content: b, Files: len(p.Files)})
	return p, errors.Join(sent, a.deleteLocal(ctx, p.Local))
}

// deleteLocal deletes the files of the local days.
func (a *Archiver) deleteLocal(ctx context.Context, days []time.Time) error {
	for _, day := range days {
		if err := a.Store.Remove(ctx, day); err != nil {
			return err
		}
	}
	return nil
}

// send hands z to every output that archives, when send_to_outputs is on,
// going on past the ones that fail.
func (a *Archiver) send(ctx context.Context, z output.Archive) error {
	if !a.Config.SendToOutputs {
		return nil
	}
	var errs []error
	for _, o := range a.Outputs {
		if ar, ok := o.(output.Archiver); ok {
			errs = append(errs, ar.Archive(ctx, z))
		}
	}
	return errors.Join(errs...)
}

// Plan returns what archiving year at now would write and remove, reading
// the log repo as it is. It fails with ErrNotOver before the year's last ISO
// week ends and with ErrArchived when the zip exists.
func (a *Archiver) Plan(ctx context.Context, year int, now time.Time) (Plan, error) {
	name, err := a.zipName(year)
	if err != nil {
		return Plan{}, err
	}
	if !Due(year, now, 0) {
		return Plan{}, fmt.Errorf("%w: %d", ErrNotOver, year)
	}
	p := Plan{Year: year, Zip: name}
	if a.exists(name) {
		return p, fmt.Errorf("%w: %s", ErrArchived, name)
	}
	for _, root := range a.roots(year) {
		files, err := a.files(root)
		if err != nil {
			return p, err
		}
		p.Files = append(p.Files, files...)
	}
	if a.Config.RemoveOriginals {
		p.Remove = p.Files
	}
	p.Local, err = a.local(ctx, year, now)
	return p, err
}

// local returns the local days of year and before that are older than
// local_retention days at now and that were pushed or the log repo holds.
func (a *Archiver) local(ctx context.Context, year int, now time.Time) ([]time.Time, error) {
	if a.Store == nil {
		return nil, nil
	}
	days, err := a.Store.Days(ctx, time.Time{}, now)
	if err != nil {
		return nil, err
	}
	var old []time.Time
	for _, day := range days {
		if day.Year() > year || day.AddDate(0, 0, a.Config.LocalRetention+1).After(now) {
			continue
		}
		ok, err := a.held(ctx, day)
		if err == nil && !ok {
			var pushed []time.Time
			pushed, err = a.Repo.Pushed([]time.Time{day})
			ok = len(pushed) == 1
		}
		if err != nil {
			return nil, err
		}
		if ok {
			old = append(old, day)
		}
	}
	return old, nil
}

// held reports whether the log repo's file of day has every local event of
// it, by id.
func (a *Archiver) held(ctx context.Context, day time.Time) (bool, error) {
	local, err := a.Store.Raw(ctx, day)
	if err != nil {
		return false, err
	}
	repo, err := a.Store.Under(a.Dir).Raw(ctx, day)
	if err != nil || len(repo) == 0 {
		return false, err
	}
	ids := make(map[string]bool, len(repo))
	for _, e := range repo {
		ids[e.ID] = true
	}
	for _, e := range local {
		if !ids[e.ID] {
			return false, nil
		}
	}
	return true, nil
}

// zipName returns the archive.name of year.
func (a *Archiver) zipName(year int) (string, error) {
	name, err := report.RenderFilename(a.Config.Name, time.Date(year, time.July, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		return "", fmt.Errorf("archive.name: %w", err)
	}
	return name, nil
}

// Archived reports whether the log repo holds the zip of year.
func (a *Archiver) Archived(year int) bool {
	_, ok := a.Zip(year)
	return ok
}

// Zip returns the slash-separated path of year's zip and whether the log
// repo holds it.
func (a *Archiver) Zip(year int) (string, bool) {
	name, err := a.zipName(year)
	return name, err == nil && a.exists(name)
}

// exists reports whether the slash-separated name is in the log repo.
func (a *Archiver) exists(name string) bool {
	_, err := os.Stat(filepath.Join(a.Dir, filepath.FromSlash(name)))
	return err == nil
}

// roots returns the slash-separated directories of the log repo that hold
// year: logs by ISO year and events by calendar year, as included.
func (a *Archiver) roots(year int) []string {
	var roots []string
	for _, inc := range a.Config.Include {
		roots = append(roots, path.Join(inc, strconv.Itoa(year)))
	}
	return roots
}

// files returns the files under root in the log repo, slash-separated and
// sorted.
func (a *Archiver) files(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(filepath.Join(a.Dir, filepath.FromSlash(root)), func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, err := filepath.Rel(a.Dir, p)
		files = append(files, filepath.ToSlash(rel))
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("archive: %w", err)
	}
	slices.Sort(files)
	return files, nil
}

// remove deletes files from the log repo, then the directories they leave
// empty.
func (a *Archiver) remove(files []string) error {
	top := filepath.Clean(a.Dir)
	for _, f := range files {
		p := filepath.Join(top, filepath.FromSlash(f))
		if err := os.Remove(p); err != nil {
			return fmt.Errorf("archive: %w", err)
		}
		dir := filepath.Dir(p)
		for dir != top && os.Remove(dir) == nil {
			dir = filepath.Dir(dir)
		}
	}
	return nil
}

// Auto archives the year before now's once it is due, unless the archive is
// off, and returns what it did, if anything. Once the year's zip exists it
// only deletes the local days that have outlived local_retention.
func (a *Archiver) Auto(ctx context.Context, now time.Time) (Plan, error) {
	grace, err := a.Config.GraceDuration()
	year := now.Year() - 1
	if err != nil || !a.Config.Enabled || !Due(year, now, grace) {
		return Plan{}, err
	}
	if a.Archived(year) {
		days, err := a.local(ctx, year, now)
		return Plan{}, errors.Join(err, a.deleteLocal(ctx, days))
	}
	p, err := a.Run(ctx, year, now)
	if errors.Is(err, ErrArchived) {
		return Plan{}, nil
	}
	return p, err
}
