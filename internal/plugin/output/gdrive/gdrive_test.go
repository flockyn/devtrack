package gdrive

import (
	"io/fs"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/plugin"
	"github.com/flockyn/devtrack/internal/plugin/output"
	"github.com/flockyn/devtrack/test/fixtures"
)

// newOutput starts a fake Google, signs in to it and returns the output of a
// gdrive section with folder and format.
func newOutput(t *testing.T, folder, format string) (*fixtures.GDrive, *GDrive) {
	t.Helper()
	f, s, _ := newFake(t)
	require.NoError(t, saveToken(fixtures.GDriveRefreshToken))
	s["folder"], s["format"] = folder, format
	g, err := New(s)
	require.NoError(t, err)
	return f, g
}

// week is the report of a week that starts in one year and ends in the next.
func week(content string) output.Report {
	return output.Report{
		Day:     time.Date(2025, 12, 29, 0, 0, 0, 0, time.UTC),
		Path:    "logs/2026/2026_W01_Dec_29-Jan_02.md",
		Content: []byte(content),
		Section: []byte(content),
	}
}

func TestPublishCreatesTheWeeksDocxInTheFolder(t *testing.T) {
	f, g := newOutput(t, "Activity/{{.ISOYear}}", "")

	require.NoError(t, g.Publish(t.Context(), week("# Weekly Activity Log\n")))

	files := f.Files()
	require.Len(t, files, 3)
	assert.Equal(t, fixtures.GDriveFile{ID: "file1", Name: "Activity", MimeType: folderType, Parents: []string{"root"}}, files[0])
	assert.Equal(t, fixtures.GDriveFile{ID: "file2", Name: "2026", MimeType: folderType, Parents: []string{"file1"}}, files[1])
	doc := files[2]
	assert.Equal(t, "2026_W01_Dec_29-Jan_02.docx", doc.Name)
	assert.Equal(t, docxType, doc.MimeType)
	assert.Equal(t, []string{"file2"}, doc.Parents)
	assert.Contains(t, string(fixtures.DocxPart(t, doc.Content, "word/document.xml")), "Weekly Activity Log")
}

func TestPublishUpdatesTheWeeksFileOnTheSecondRun(t *testing.T) {
	f, g := newOutput(t, "Activity/{{.ISOYear}}", "md")
	require.NoError(t, g.Publish(t.Context(), week("# Monday\n")))

	require.NoError(t, g.Publish(t.Context(), week("# Monday\n\n# Tuesday\n")))

	files := f.Files()
	require.Len(t, files, 3, "no second folder or file")
	assert.Equal(t, fixtures.GDriveFile{
		ID: "file3", Name: "2026_W01_Dec_29-Jan_02.md", MimeType: "text/markdown", Parents: []string{"file2"},
		Content: []byte("# Monday\n\n# Tuesday\n"), Updates: 1,
	}, files[2])
}

func TestPublishCreatesTheFileAgainWhenItWasDeleted(t *testing.T) {
	f, g := newOutput(t, "Activity", "md")
	require.NoError(t, g.Publish(t.Context(), week("# Monday\n")))
	f.Delete("file2")

	require.NoError(t, g.Publish(t.Context(), week("# Tuesday\n")))
	require.NoError(t, g.Publish(t.Context(), week("# Wednesday\n")))

	files := f.Files()
	require.Len(t, files, 2)
	assert.Equal(t, "file3", files[1].ID)
	assert.Equal(t, "# Wednesday\n", string(files[1].Content))
	assert.Equal(t, 1, files[1].Updates, "the new id is stored")
}

func TestPublishSendsNothingWithoutAReport(t *testing.T) {
	f, g := newOutput(t, "Activity", "")

	require.NoError(t, g.Publish(t.Context(), output.Report{Day: time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)}))

	assert.Empty(t, f.Files())
}

func TestBuildMakesAGDriveOutput(t *testing.T) {
	t.Setenv("DEVTRACK_HOME", t.TempDir())
	t.Setenv("DEVTRACK_TEST_GDRIVE_SECRET", clientSecret)
	s := config.Section{
		"type": "gdrive", "client_id": clientID, "client_secret": "env:DEVTRACK_TEST_GDRIVE_SECRET",
		"folder": "Activity/{{.ISOYear}}",
	}

	got, err := plugin.Build[output.Output](config.KindOutput, s)
	require.NoError(t, err)
	g, ok := got.(*GDrive)
	require.True(t, ok)
	assert.Equal(t, clientSecret, g.conf.ClientSecret)
	assert.Equal(t, "docx", g.format)
}

func TestPublishAsksToSignInFirst(t *testing.T) {
	_, s, _ := newFake(t)
	g, err := New(s)
	require.NoError(t, err)

	err = g.Publish(t.Context(), week("# Monday\n"))

	assert.ErrorContains(t, err, "gdrive is not signed in; run devtrack auth gdrive")
	assert.ErrorIs(t, err, fs.ErrNotExist)
}

func TestArchiveUploadsTheZipToArchiveUnderTheFolderRoot(t *testing.T) {
	tests := []struct {
		name, folder string
		want         []string // the folders down to the zip's
	}{
		{"folder pattern", "Activity/{{.ISOYear}}", []string{"Activity", "archive"}},
		{"plain folder", "Work/Activity", []string{"Work", "Activity", "archive"}},
		{"no folder", "", []string{"archive"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, g := newOutput(t, tt.folder, "")

			require.NoError(t, g.Archive(t.Context(), output.Archive{Year: 2025, Path: "archive/2025.zip", Content: []byte("zip"), Files: 3}))

			files := f.Files()
			require.Len(t, files, len(tt.want)+1)
			parent := "root"
			for i, name := range tt.want {
				assert.Equal(t, fixtures.GDriveFile{ID: files[i].ID, Name: name, MimeType: folderType, Parents: []string{parent}}, files[i])
				parent = files[i].ID
			}
			assert.Equal(t, fixtures.GDriveFile{
				ID: files[len(tt.want)].ID, Name: "2025.zip", MimeType: "application/zip", Parents: []string{parent}, Content: []byte("zip"),
			}, files[len(tt.want)])
		})
	}
}
