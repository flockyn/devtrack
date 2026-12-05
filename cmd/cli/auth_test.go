package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/plugin/output/gdrive"
	"github.com/flockyn/devtrack/test/fixtures"
)

const gdriveConfig = `version = 1
[[outputs]]
type          = "gdrive"
client_id     = "test-client.apps.googleusercontent.com"
client_secret = "test-client-secret"
`

// useGDrive points gdrive at a fake Google whose consent page the browser
// approves, and returns it.
func useGDrive(t *testing.T) *fixtures.GDrive {
	t.Helper()
	f := fixtures.NewGDrive(t, "test-client.apps.googleusercontent.com", "test-client-secret")
	saved, savedOpen := gdrive.Google, openBrowser
	gdrive.Google = gdrive.Endpoints{AuthURL: f.AuthURL, TokenURL: f.TokenURL, BaseURL: f.URL}
	openBrowser = f.Approve
	t.Cleanup(func() { gdrive.Google, openBrowser = saved, savedOpen })
	return f
}

func TestAuthGDriveSignsInThroughTheBrowser(t *testing.T) {
	path := useHome(t)
	writeConfig(t, path, gdriveConfig)
	f := useGDrive(t)

	out, err := run(t, "dev", "auth", "gdrive")

	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(out, "Sign in to Google Drive in your browser; if it did not open, visit:\n"+f.AuthURL+"?"), out)
	assert.True(t, strings.HasSuffix(out, "\nSigned in to Google Drive.\n"), out)
	assert.FileExists(t, filepath.Join(filepath.Dir(filepath.Dir(path)), "state", "gdrive-token.json"))
}

func TestAuthGDriveNeedsAGDriveOutput(t *testing.T) {
	path := useHome(t)
	writeConfig(t, path, "version = 1\n")
	useGDrive(t)

	_, err := run(t, "dev", "auth", "gdrive")

	assert.EqualError(t, err, "no Google Drive output; add an [[outputs]] section with type gdrive")
}
