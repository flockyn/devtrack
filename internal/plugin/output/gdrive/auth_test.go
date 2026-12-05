package gdrive

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/test/fixtures"
)

const (
	clientID     = "test-client.apps.googleusercontent.com"
	clientSecret = "test-client-secret"
)

// newFake starts a fake Google, points the package at it and returns it with
// a gdrive section for its client and the state dir.
func newFake(t *testing.T) (*fixtures.GDrive, config.Section, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("DEVTRACK_HOME", home)
	f := fixtures.NewGDrive(t, clientID, clientSecret)
	saved := Google
	Google = Endpoints{AuthURL: f.AuthURL, TokenURL: f.TokenURL, BaseURL: f.URL}
	t.Cleanup(func() { Google = saved })
	s := config.Section{"type": "gdrive", "client_id": clientID, "client_secret": clientSecret}
	return f, s, filepath.Join(home, "state")
}

func TestAuthorizeStoresTheRefreshTokenOwnerOnly(t *testing.T) {
	f, s, state := newFake(t)

	err := Authorize(t.Context(), s, f.Approve)

	require.NoError(t, err)
	path := filepath.Join(state, tokenFile)
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(b), fixtures.GDriveRefreshToken)
	assert.NoError(t, platform.CheckPrivateFile(path))
}

func TestAuthorizeFailsWhenTheUserRefuses(t *testing.T) {
	f, s, state := newFake(t)

	err := Authorize(t.Context(), s, f.Deny)

	require.EqualError(t, err, "gdrive sign-in refused: access_denied")
	assert.NoFileExists(t, filepath.Join(state, tokenFile))
}
