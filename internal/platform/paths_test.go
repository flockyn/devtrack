package platform

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func fakeEnv(goos, home string, vars map[string]string) Env {
	return Env{
		Lookup: func(key string) (string, bool) {
			v, ok := vars[key]
			return v, ok
		},
		Home: home,
		GOOS: goos,
	}
}

func TestResolvePathsXDGDefaults(t *testing.T) {
	home := filepath.Join("home", "user")
	for _, goos := range []string{"linux", "darwin", "freebsd"} {
		t.Run(goos, func(t *testing.T) {
			p, err := ResolvePaths(fakeEnv(goos, home, nil))
			require.NoError(t, err)
			assert.Equal(t, Paths{
				Config: filepath.Join(home, ".config", "devtrack"),
				Data:   filepath.Join(home, ".local", "share", "devtrack"),
				State:  filepath.Join(home, ".local", "state", "devtrack"),
			}, p)
		})
	}
}

func TestResolvePathsHonoursXDGVariables(t *testing.T) {
	base := t.TempDir()
	vars := map[string]string{
		"XDG_CONFIG_HOME": filepath.Join(base, "cfg"),
		"XDG_DATA_HOME":   filepath.Join(base, "data"),
		"XDG_STATE_HOME":  filepath.Join(base, "state"),
	}
	p, err := ResolvePaths(fakeEnv("linux", "", vars))
	require.NoError(t, err)
	assert.Equal(t, Paths{
		Config: filepath.Join(base, "cfg", "devtrack"),
		Data:   filepath.Join(base, "data", "devtrack"),
		State:  filepath.Join(base, "state", "devtrack"),
	}, p)
}

func TestResolvePathsIgnoresRelativeXDGVariables(t *testing.T) {
	home := filepath.Join("home", "user")
	vars := map[string]string{"XDG_CONFIG_HOME": "relative/cfg"}
	p, err := ResolvePaths(fakeEnv("darwin", home, vars))
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, ".config", "devtrack"), p.Config)
}

func TestResolvePathsWindows(t *testing.T) {
	vars := map[string]string{
		"APPDATA":      filepath.Join("C:", "Users", "u", "AppData", "Roaming"),
		"LOCALAPPDATA": filepath.Join("C:", "Users", "u", "AppData", "Local"),
		// XDG variables are ignored on Windows.
		"XDG_CONFIG_HOME": t.TempDir(),
	}
	p, err := ResolvePaths(fakeEnv("windows", "", vars))
	require.NoError(t, err)
	assert.Equal(t, Paths{
		Config: filepath.Join(vars["APPDATA"], "devtrack"),
		Data:   filepath.Join(vars["LOCALAPPDATA"], "devtrack", "data"),
		State:  filepath.Join(vars["LOCALAPPDATA"], "devtrack", "state"),
	}, p)
}

func TestResolvePathsWindowsFallsBackToHome(t *testing.T) {
	home := filepath.Join("C:", "Users", "u")
	p, err := ResolvePaths(fakeEnv("windows", home, nil))
	require.NoError(t, err)
	assert.Equal(t, Paths{
		Config: filepath.Join(home, "AppData", "Roaming", "devtrack"),
		Data:   filepath.Join(home, "AppData", "Local", "devtrack", "data"),
		State:  filepath.Join(home, "AppData", "Local", "devtrack", "state"),
	}, p)
}

func TestResolvePathsDevtrackHomeOverridesAll(t *testing.T) {
	root := t.TempDir()
	for _, goos := range []string{"linux", "darwin", "windows"} {
		t.Run(goos, func(t *testing.T) {
			vars := map[string]string{
				"DEVTRACK_HOME":   root + string(filepath.Separator),
				"XDG_CONFIG_HOME": t.TempDir(),
				"APPDATA":         t.TempDir(),
			}
			p, err := ResolvePaths(fakeEnv(goos, "", vars))
			require.NoError(t, err)
			assert.Equal(t, Paths{
				Config: filepath.Join(root, "config"),
				Data:   filepath.Join(root, "data"),
				State:  filepath.Join(root, "state"),
			}, p)
		})
	}
}

func TestResolvePathsWithoutHome(t *testing.T) {
	for _, goos := range []string{"linux", "windows"} {
		t.Run(goos, func(t *testing.T) {
			_, err := ResolvePaths(fakeEnv(goos, "", nil))
			assert.ErrorIs(t, err, ErrNoHome)
		})
	}
}

func TestResolvePathsNilLookup(t *testing.T) {
	p, err := ResolvePaths(Env{Home: "h", GOOS: "linux"})
	require.NoError(t, err)
	assert.Equal(t, filepath.Join("h", ".config", "devtrack"), p.Config)
}

func TestSystemEnv(t *testing.T) {
	env := SystemEnv()
	assert.NotNil(t, env.Lookup)
	assert.NotEmpty(t, env.GOOS)

	t.Setenv("DEVTRACK_HOME", t.TempDir())
	p, err := DefaultPaths()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(os.Getenv("DEVTRACK_HOME"), "config"), p.Config)
}

func TestFindConfigFile(t *testing.T) {
	tests := []struct {
		name      string
		existing  []string
		wantName  string
		wantFound bool
	}{
		{name: "none", wantName: "config"},
		{name: "config", existing: []string{"config"}, wantName: "config", wantFound: true},
		{name: "config.toml", existing: []string{"config.toml"}, wantName: "config.toml", wantFound: true},
		{name: "both prefers config", existing: []string{"config.toml", "config"}, wantName: "config", wantFound: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, name := range tt.existing {
				require.NoError(t, os.WriteFile(filepath.Join(dir, name), nil, 0o600))
			}
			path, found, err := Paths{Config: dir}.ConfigFile()
			require.NoError(t, err)
			assert.Equal(t, filepath.Join(dir, tt.wantName), path)
			assert.Equal(t, tt.wantFound, found)
		})
	}
}

func TestFindConfigFileStatError(t *testing.T) {
	dir := t.TempDir()
	notDir := filepath.Join(dir, "file")
	require.NoError(t, os.WriteFile(notDir, nil, 0o600))
	// A path below a regular file fails with ENOTDIR, not ErrNotExist, on Unix;
	// on Windows it is reported as not found. Either way no panic and no false hit.
	path, found, err := FindConfigFile(notDir)
	assert.False(t, found)
	if err == nil {
		assert.Equal(t, filepath.Join(notDir, "config"), path)
	}
}

func TestRemoveData(t *testing.T) {
	p := Paths{Data: filepath.Join(t.TempDir(), "data")}
	require.NoError(t, os.MkdirAll(filepath.Join(p.Data, "events"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(p.Data, "events", "day.jsonl"), []byte("{}\n"), 0o600))

	require.NoError(t, p.RemoveData())
	assert.NoDirExists(t, p.Data)
	assert.NoError(t, p.RemoveData(), "removing again is a no-op")
}

func TestEnvFoldsCase(t *testing.T) {
	for goos, want := range map[string]bool{"darwin": true, "windows": true, "linux": false, "freebsd": false} {
		assert.Equal(t, want, Env{GOOS: goos}.FoldsCase(), goos)
	}
}

func TestExpandHome(t *testing.T) {
	home := t.TempDir()
	for path, want := range map[string]string{
		"~":          home,
		"~/log":      filepath.Join(home, "log"),
		home + "/x/": filepath.Join(home, "x"),
	} {
		got, err := ExpandHome(path, home)
		require.NoError(t, err, path)
		assert.Equal(t, want, got, path)
	}
}

func TestExpandHomeRejects(t *testing.T) {
	_, err := ExpandHome("log", t.TempDir())
	assert.ErrorContains(t, err, `"log": not an absolute path`)

	_, err = ExpandHome("~/log", "")
	assert.ErrorContains(t, err, `"~/log": home directory is unknown`)
}
