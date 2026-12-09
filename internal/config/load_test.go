package config

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/report"
	"github.com/flockyn/devtrack/test/fixtures"
)

func writePrivate(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	require.NoError(t, platform.FixPrivateFile(path))
	return path
}

func problemsOf(t *testing.T, err error) []Problem {
	t.Helper()
	var ve *ValidationError
	require.ErrorAs(t, err, &ve)
	return ve.Problems
}

func TestLoadReadsPrivateFile(t *testing.T) {
	path := writePrivate(t, "version = 1\n")
	cfg, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, 1, cfg.Version)
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "config"))
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestLoadRefusesFileOthersCanRead(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes do not apply on Windows")
	}
	path := writePrivate(t, "version = 1\n")
	require.NoError(t, os.Chmod(path, 0o644))
	_, err := Load(path)
	var insecure *platform.InsecureFileError
	require.ErrorAs(t, err, &insecure)
	assert.Contains(t, err.Error(), "chmod 600")
}

func TestParseAppliesDefaults(t *testing.T) {
	cfg, err := Parse("config", []byte("version = 1\n"))
	require.NoError(t, err)
	want := Default()
	want.Version = 1
	want.Report.Filename = report.WeeklyDaysFilename
	want.file, want.pos = cfg.file, cfg.pos
	assert.Equal(t, &want, cfg)
}

func TestParseDefaultsTheRemoteTriggerToTheWebhook(t *testing.T) {
	cfg, err := Parse("config", []byte("version = 1\n[pipeline]\nmode = \"remote\"\n[pipeline.remote]\nwebhook = \"https://n8n.example.com/hook\"\n"))
	require.NoError(t, err)
	assert.Equal(t, TriggerWebhook, cfg.Pipeline.Remote.Trigger)
}

func TestParseDefaultsTheDriveFormatToDocx(t *testing.T) {
	cfg, err := Parse("config", []byte("version = 1\n[pipeline]\nmode = \"remote\"\n[pipeline.remote]\nwebhook = \"https://n8n.example.com/hook\"\n"))
	require.NoError(t, err)
	var out bytes.Buffer
	require.NoError(t, cfg.Show(&out))
	assert.Contains(t, out.String(), "\ndrive_format = 'docx'\n")
}

func TestParseDailyFormatDefaultsItsFilename(t *testing.T) {
	cfg, err := Parse("config", []byte("version = 1\n[report]\nformat = \"daily\"\n"))
	require.NoError(t, err)
	assert.Equal(t, report.DailyFilename, cfg.Report.Filename)
}

func TestParseKeepsGivenValues(t *testing.T) {
	cfg, err := Parse("config", []byte("version = 1\n[schedule]\ndays = [\"sat\"]\n[archive]\nenabled = false\n"))
	require.NoError(t, err)
	assert.Equal(t, []string{"sat"}, cfg.Schedule.Days)
	assert.False(t, cfg.Archive.Enabled)
	assert.True(t, cfg.Archive.RemoveOriginals)
}

func TestParseReportsUnknownKeysWithLines(t *testing.T) {
	doc := "version = 1\n[collect]\nroots = []\nroot = \"x\"\n\n[[hosts]]\ntype = \"github\"\ntoken = \"t\"\n" +
		"[hosts.extra]\nnope = 1\n"
	_, err := Parse("config", []byte(doc))
	assert.Equal(t, []Problem{
		{Key: "collect.root", Line: 4, Message: "unknown key"},
		{Key: "hosts[0].extra", Line: 9, Message: "unknown key"},
	}, problemsOf(t, err))
	assert.EqualError(t, err, "config:4: collect.root: unknown key\nconfig:9: hosts[0].extra: unknown key")
}

func TestParseReportsWrongTypeWithLine(t *testing.T) {
	_, err := Parse("config", []byte("version = 1\n[schedule]\ntime = 17\n"))
	ps := problemsOf(t, err)
	require.Len(t, ps, 1)
	assert.Equal(t, "schedule.time", ps[0].Key)
	assert.Equal(t, 3, ps[0].Line)
	assert.Contains(t, ps[0].Message, "cannot decode")
}

func TestParseReportsSyntaxErrorWithLine(t *testing.T) {
	_, err := Parse("config", []byte("version = 1\n[collect\n"))
	ps := problemsOf(t, err)
	require.Len(t, ps, 1)
	assert.Equal(t, 2, ps[0].Line)
}

func TestParseInvalidConfigListsEveryProblem(t *testing.T) {
	_, err := Parse("config", fixtures.Config(t, "invalid.input.toml"))
	var ve *ValidationError
	require.True(t, errors.As(err, &ve))
	fixtures.AssertConfig(t, "invalid.golden.txt", []byte(err.Error()+"\n"))
}

func TestParseExampleConfig(t *testing.T) {
	_, err := Parse("config", readExample(t))
	assert.NoError(t, err)
}

func TestParseVersion1Config(t *testing.T) {
	_, err := Parse("config", fixtures.V1(t, "config.toml"))
	assert.NoError(t, err)
}

func readExample(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "examples", "config"))
	require.NoError(t, err)
	return b
}
