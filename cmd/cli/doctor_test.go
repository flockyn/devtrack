package cli

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/hooks"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/store"
	"github.com/flockyn/devtrack/test/fixtures"
)

// useDoctor isolates Git and DevTrack's dirs and writes content as the
// config, unless it is empty. It returns the config path.
func useDoctor(t *testing.T, content string) string {
	t.Helper()
	fixtures.IsolateGit(t)
	path := useHome(t)
	if content != "" {
		writeConfig(t, path, content)
	}
	return path
}

func TestDoctorExitsZeroWhenEveryCheckPasses(t *testing.T) {
	useRoot(t)
	_, err := run(t, "dev", "install")
	require.NoError(t, err)
	out, err := run(t, "dev", "doctor")
	require.NoError(t, err, out)
	assert.NotContains(t, out, "[fail]")
}

func TestDoctorJSONListsEveryFailure(t *testing.T) {
	path := useDoctor(t, "")
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(paths.Data, nil, 0o600))
	t.Setenv("PATH", t.TempDir())

	out, err := run(t, "dev", "doctor", "--json")
	var got struct {
		OK     bool    `json:"ok"`
		Checks []check `json:"checks"`
	}
	require.NoError(t, json.Unmarshal([]byte(out), &got), out)
	assert.False(t, got.OK)
	failed := map[string]check{}
	for _, c := range got.Checks {
		if c.Status == checkFail {
			failed[c.Name] = c
		}
	}
	assert.ElementsMatch(t, []string{"config", "git", "hooks", "store"}, slices.Collect(maps.Keys(failed)))
	assert.Equal(t, check{Name: "config", Status: checkFail, Detail: "no config file at " + path,
		Fix: "run \"devtrack init\" to create one"}, failed["config"])
	assert.EqualError(t, err, fmt.Sprintf("4 of %d checks failed", len(got.Checks)))
}

func TestDoctorPassesValidConfig(t *testing.T) {
	path := useDoctor(t, "version = 1\n")
	out, _ := run(t, "dev", "doctor")
	assert.Contains(t, out, "[pass] config: "+path+" is valid\n")
}

func TestDoctorFailsMissingConfig(t *testing.T) {
	path := useDoctor(t, "")
	out, err := run(t, "dev", "doctor")
	require.Error(t, err)
	assert.Contains(t, out, "[fail] config: no config file at "+path+"\n"+
		"       fix: run \"devtrack init\" to create one\n")
}

func TestDoctorFailsInvalidConfig(t *testing.T) {
	path := useDoctor(t, "version = 2\n")
	out, err := run(t, "dev", "doctor")
	require.Error(t, err)
	assert.Contains(t, out, "[fail] config: "+path+":1: version: config version 2 is newer than this devtrack reads (1); update devtrack\n"+
		"       fix: edit "+path+", then run \"devtrack config validate\"\n")
}

func TestDoctorExplainsAConfigChangeFromAnEarlierVersion(t *testing.T) {
	useDoctor(t, "version = 1\n[log_repo]\npath = \"worklog\"\n")
	out, err := run(t, "dev", "doctor")
	require.Error(t, err)
	assert.Contains(t, out, "[warn] config upgrade: log_repo.path \"worklog\" is relative, which v0.1 accepted; "+
		"since v0.2.0 it must be absolute or start with ~/\n"+
		"       fix: set log_repo.path to the log repo's absolute path, such as ~/worklog\n")
}

func TestDoctorChecksGitVersion(t *testing.T) {
	useDoctor(t, "version = 1\n")
	out, _ := run(t, "dev", "doctor")
	assert.Regexp(t, `\[pass\] git: version [0-9]+\.[0-9]+[^\n]*; 2\.13 or later is needed\n`, out)
}

func TestDoctorFailsWithoutGit(t *testing.T) {
	useDoctor(t, "version = 1\n")
	t.Setenv("PATH", t.TempDir())
	out, err := run(t, "dev", "doctor")
	require.Error(t, err)
	assert.Regexp(t, `\[fail\] git: [^\n]+\n       fix: install Git 2\.13 or later\n`, out)
}

func TestDoctorChecksIncludeIfForEachRoot(t *testing.T) {
	root, global := useRoot(t)
	out, err := run(t, "dev", "doctor")
	require.Error(t, err)
	assert.Regexp(t, `\[fail\] includeIf: missing in `+regexp.QuoteMeta(global)+` for "gitdir[^"]*`+
		regexp.QuoteMeta(filepath.ToSlash(root))+`/"\n       fix: run "devtrack install"\n`, out)

	_, err = run(t, "dev", "install")
	require.NoError(t, err)
	out, _ = run(t, "dev", "doctor")
	assert.Contains(t, out, "[pass] includeIf: every root is included in "+global+"\n")
}

func TestDoctorChecksTheHooksCallThisBinary(t *testing.T) {
	root, _ := useRoot(t)
	in, _, err := newInstaller()
	require.NoError(t, err)
	out, _ := run(t, "dev", "doctor")
	assert.Contains(t, out, "[fail] hooks: none in "+in.HooksDir()+"\n       fix: run \"devtrack install\"\n")

	_, err = run(t, "dev", "install")
	require.NoError(t, err)
	binary, err := binaryPath()
	require.NoError(t, err)
	out, _ = run(t, "dev", "doctor")
	assert.Contains(t, out, "[pass] hooks: they call "+filepath.ToSlash(binary)+"\n")

	_, err = in.Install(t.Context(), []string{root}, filepath.Join(root, "old", "devtrack"))
	require.NoError(t, err)
	out, _ = run(t, "dev", "doctor")
	assert.Contains(t, out, "[fail] hooks: they call "+filepath.ToSlash(filepath.Join(root, "old", "devtrack"))+
		", not "+filepath.ToSlash(binary)+"\n"+
		"       fix: run \"devtrack install\" to point them at this binary\n")
}

func TestDoctorWarnsAboutHookManagers(t *testing.T) {
	root, _ := useRoot(t)
	out, _ := run(t, "dev", "doctor")
	assert.Contains(t, out, "[pass] hook managers: none under the roots\n")

	repo := filepath.Join(root, "web")
	fixtures.Git(t, root, "init", "-q", repo)
	require.NoError(t, os.Mkdir(filepath.Join(repo, ".husky"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repo, "lefthook.yml"), nil, 0o644))
	out, _ = run(t, "dev", "doctor")
	assert.Contains(t, out, "[warn] hook managers: husky in "+repo+": "+hooks.Managers[0].Note+"\n")
	assert.Contains(t, out, "[warn] hook managers: lefthook in "+repo+": "+hooks.Managers[1].Note+"\n")
}

func TestDoctorChecksTheStoreIsWritable(t *testing.T) {
	useDoctor(t, "version = 1\n")
	paths, err := platform.DefaultPaths()
	require.NoError(t, err)
	out, _ := run(t, "dev", "doctor")
	assert.Contains(t, out, "[pass] store: "+filepath.Join(paths.Data, store.EventsDir)+" is writable\n")

	require.NoError(t, os.RemoveAll(paths.Data))
	require.NoError(t, os.WriteFile(paths.Data, nil, 0o600))
	out, err = run(t, "dev", "doctor")
	require.Error(t, err)
	assert.Regexp(t, `\[fail\] store: [^\n]*`+regexp.QuoteMeta(paths.Data)+`[^\n]*\n`+
		`       fix: make sure `+regexp.QuoteMeta(paths.Data)+` and `+regexp.QuoteMeta(paths.State)+
		` are directories you can write to\n`, out)
}

func TestDoctorChecksClockAndTimezone(t *testing.T) {
	s := useNotes(t, "")
	fixtures.IsolateGit(t)
	out, _ := run(t, "dev", "doctor")
	assert.Regexp(t, `\[pass\] clock: now [0-9]{4}-[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2} \+0700 in Asia/Jakarta\n`, out)

	_, err := run(t, "dev", "add", "Planning")
	require.NoError(t, err)
	later := time.Now().Add(48 * time.Hour)
	require.NoError(t, os.Chtimes(s.Path(time.Now()), later, later))
	out, _ = run(t, "dev", "doctor")
	assert.Regexp(t, `\[warn\] clock: events were written at [^\n]+, later than now \([^\n]+\); `+
		`the system clock may be behind\n       fix: set the system clock, such as by turning on network time\n`, out)
}

func TestDoctorFailsWithoutRoots(t *testing.T) {
	path := useDoctor(t, "version = 1\n")
	out, err := run(t, "dev", "doctor")
	require.Error(t, err)
	assert.Contains(t, out, "[fail] includeIf: collect.roots is empty\n"+
		"       fix: add the folders that hold your repositories to collect.roots in "+path+
		", then run \"devtrack install\"\n")
	assert.Contains(t, out, "[pass] hook managers: none under the roots\n", "empty roots fail only once")
}

func TestDoctorSkipsRootChecksWithoutConfig(t *testing.T) {
	useDoctor(t, "")
	out, _ := run(t, "dev", "doctor")
	assert.Contains(t, out, "[warn] includeIf: skipped; the config did not load\n")
}

func TestDoctorFailsConfigReadableByOthers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes do not apply on Windows")
	}
	path := useDoctor(t, "version = 1\n")
	require.NoError(t, os.Chmod(path, 0o644))
	out, err := run(t, "dev", "doctor")
	require.Error(t, err)
	assert.Contains(t, out, "[pass] config: "+path+" is valid\n")
	assert.Contains(t, out, "[fail] config permissions: "+path+
		" is accessible by group or others (mode 0644, want 0600)\n"+
		"       fix: chmod 600 "+path+"\n")
}
