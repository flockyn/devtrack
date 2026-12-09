// Package fixtures holds shared test helpers and sample data. It imports no
// project packages, so any test, white-box included, can use it without an
// import cycle.
//
// Report goldens live under report/<format>/, config files and goldens under
// config/. Both are embedded, so tests read them without depending on the
// working directory. To rewrite the goldens after an intended output change,
// run the tests with -update:
//
//	go test ./internal/report ./internal/config -update
//
// Event store samples live under events/: hand-written day files and the
// folded result expected from reading them, and a day's change records as
// the log repo holds them.
//
// Hook shim and global Git config goldens live under hooks/; rewrite them with
// "go test ./internal/hooks -update".
//
// GitLab API responses live under gitlab/: anonymised merge request lists by
// source branch and single merge requests with their head pipeline, and for
// the user's own requests the user, every request and the notes by request.
//
// [NewGitLabHost] starts a fake GitLab that takes pushes over HTTP and answers
// the merge request API with those responses.
//
// GitHub API responses live under github/: anonymised pull request lists by
// head branch, and the commit statuses and check runs of their head commits;
// for the user's own requests the user, every pull request and the reviews
// and issues by number.
//
// Anthropic API responses live under anthropic/: a Messages API reply with
// its text split across two content blocks, and an error reply.
//
// OpenAI-compatible Chat Completions responses live under openai/: a reply
// and an error reply. [NewChatModel] starts a fake of that API.
//
// Ollama API responses live under ollama/: a non-streamed chat reply and an
// error reply.
//
// The remote mode webhook payload lives under remote/, and [NewN8n] starts a
// fake n8n that checks signatures, records webhook calls and serves queued
// VPN decisions.
//
// The n8n workflows' inputs and goldens live under n8n/: Telegram /add
// messages and the remote events built from them. Rewrite the goldens with
// "go test ./test/deploy/n8n -update".
//
// [NewTelegram] starts a fake Telegram Bot API that records sent messages
// and serves button presses and user messages to getUpdates.
//
// [NewGDrive] starts a fake Google sign-in and Drive API: [GDrive.Approve]
// plays the browser on the consent page, and the Drive keeps its files in
// memory.
//
// Scheduler unit goldens live under scheduler/<backend>/; rewrite them with
// "go test ./internal/platform/scheduler/... -update".
//
// Word conversion inputs and their expected word/document.xml live under
// docx/; rewrite the goldens with "go test ./internal/docx -update".
//
// Terminal UI screen goldens live under tui/; rewrite them with
// "go test ./internal/tui -update".
//
// [Read] returns a file of the repository, and [CarriesBrand] and
// [UsesSiteAssets] check the pages served from docs/.
//
// Samples of every frozen format at version 1 live under v1/. They pin what
// 1.x must keep reading: never edit one, only add.
//
// The flag writes to the source files in this directory, not to the embedded
// copy, so run the tests once more afterwards to compare against them.
package fixtures

import (
	"archive/zip"
	"bytes"
	"embed"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//go:embed report config events hooks gitlab github anthropic openai ollama scheduler docx remote n8n tui v1
var files embed.FS

// The -update flag is defined here unless teatest's golden package did; Go
// initializes it first, as packages init in import path order. Both share it.
func init() {
	if flag.Lookup("update") == nil {
		flag.Bool("update", false, "rewrite golden files in test/fixtures")
	}
}

// updating reports whether the tests run with -update.
func updating() bool {
	return flag.Lookup("update").Value.String() == "true"
}

// Report returns the report fixture at path, relative to report/, such as
// "weekly-days/hand_edited.input.md".
func Report(t *testing.T, path string) []byte {
	t.Helper()
	b, err := files.ReadFile("report/" + path)
	require.NoError(t, err)
	return b
}

// AssertReport compares got with the report golden at path, relative to
// report/. With -update it writes got to the golden's source file instead.
func AssertReport(t *testing.T, path string, got []byte) {
	t.Helper()
	if updating() {
		writeSource(t, "report/"+path, got)
		return
	}
	assert.Equal(t, string(Report(t, path)), string(got))
}

// V1 returns the version 1 format sample at path, relative to v1/, such as
// "events.jsonl".
func V1(t *testing.T, path string) []byte {
	t.Helper()
	b, err := files.ReadFile("v1/" + path)
	require.NoError(t, err)
	return b
}

// Events returns the event fixture at path, relative to events/, such as
// "day.input.jsonl".
func Events(t *testing.T, path string) []byte {
	t.Helper()
	b, err := files.ReadFile("events/" + path)
	require.NoError(t, err)
	return b
}

// AssertEvents compares got with the event golden at path, relative to
// events/. With -update it writes got to the golden's source file instead.
func AssertEvents(t *testing.T, path string, got []byte) {
	t.Helper()
	if updating() {
		writeSource(t, "events/"+path, got)
		return
	}
	assert.Equal(t, string(Events(t, path)), string(got))
}

// Config returns the config fixture at path, relative to config/, such as
// "secrets.input.toml".
func Config(t *testing.T, path string) []byte {
	t.Helper()
	b, err := files.ReadFile("config/" + path)
	require.NoError(t, err)
	return b
}

// AssertConfig compares got with the config golden at path, relative to
// config/. With -update it writes got to the golden's source file instead.
func AssertConfig(t *testing.T, path string, got []byte) {
	t.Helper()
	if updating() {
		writeSource(t, "config/"+path, got)
		return
	}
	assert.Equal(t, string(Config(t, path)), string(got))
}

// Hooks returns the hooks fixture at path, relative to hooks/, such as
// "post-commit.golden.sh".
func Hooks(t *testing.T, path string) []byte {
	t.Helper()
	b, err := files.ReadFile("hooks/" + path)
	require.NoError(t, err)
	return b
}

// AssertHooks compares got with the hooks golden at path, relative to
// hooks/. With -update it writes got to the golden's source file instead.
func AssertHooks(t *testing.T, path string, got []byte) {
	t.Helper()
	if updating() {
		writeSource(t, "hooks/"+path, got)
		return
	}
	assert.Equal(t, string(Hooks(t, path)), string(got))
}

// Scheduler returns the scheduler fixture at path, relative to scheduler/,
// such as "systemd/devtrack-daily.golden.timer".
func Scheduler(t *testing.T, path string) []byte {
	t.Helper()
	b, err := files.ReadFile("scheduler/" + path)
	require.NoError(t, err)
	return b
}

// AssertScheduler compares got with the scheduler golden at path, relative to
// scheduler/. With -update it writes got to the golden's source file instead.
func AssertScheduler(t *testing.T, path string, got []byte) {
	t.Helper()
	if updating() {
		writeSource(t, "scheduler/"+path, got)
		return
	}
	assert.Equal(t, string(Scheduler(t, path)), string(got))
}

// Docx returns the Word conversion fixture at path, relative to docx/, such
// as "headings.input.md".
func Docx(t *testing.T, path string) []byte {
	t.Helper()
	b, err := files.ReadFile("docx/" + path)
	require.NoError(t, err)
	return b
}

// TUI returns the terminal UI screen golden at path, relative to tui/, such
// as "today.golden.txt".
func TUI(t *testing.T, path string) []byte {
	t.Helper()
	b, err := files.ReadFile("tui/" + path)
	require.NoError(t, err)
	return b
}

// AssertDocx compares got with the Word conversion golden at path, relative to
// docx/. With -update it writes got to the golden's source file instead.
func AssertDocx(t *testing.T, path string, got []byte) {
	t.Helper()
	if updating() {
		writeSource(t, "docx/"+path, got)
		return
	}
	assert.Equal(t, string(Docx(t, path)), string(got))
}

// DocxPart returns the file name, such as "word/document.xml", from the .docx
// package b.
func DocxPart(t *testing.T, b []byte, name string) []byte {
	t.Helper()
	r, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	require.NoError(t, err)
	f, err := r.Open(name)
	require.NoError(t, err, name)
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(f)
	require.NoError(t, err)
	return data
}

// AssertTUI compares got with the screen golden at path, relative to tui/.
// With -update it writes got to the golden's source file instead.
func AssertTUI(t *testing.T, path string, got []byte) {
	t.Helper()
	if updating() {
		writeSource(t, "tui/"+path, got)
		return
	}
	assert.Equal(t, string(TUI(t, path)), string(got))
}

// GitLab returns the GitLab API response at path, relative to gitlab/, such
// as "merge_request_open.json".
func GitLab(t *testing.T, path string) []byte {
	t.Helper()
	b, err := files.ReadFile("gitlab/" + path)
	require.NoError(t, err)
	return b
}

// GitHub returns the GitHub API response at path, relative to github/, such
// as "pulls_open.json".
func GitHub(t *testing.T, path string) []byte {
	t.Helper()
	b, err := files.ReadFile("github/" + path)
	require.NoError(t, err)
	return b
}

// Anthropic returns the Anthropic API response at path, relative to
// anthropic/, such as "messages.json".
func Anthropic(t *testing.T, path string) []byte {
	t.Helper()
	b, err := files.ReadFile("anthropic/" + path)
	require.NoError(t, err)
	return b
}

// OpenAI returns the OpenAI-compatible API response at path, relative to
// openai/, such as "chat_completions.json".
func OpenAI(t *testing.T, path string) []byte {
	t.Helper()
	b, err := files.ReadFile("openai/" + path)
	require.NoError(t, err)
	return b
}

// Ollama returns the Ollama API response at path, relative to ollama/, such
// as "chat.json".
func Ollama(t *testing.T, path string) []byte {
	t.Helper()
	b, err := files.ReadFile("ollama/" + path)
	require.NoError(t, err)
	return b
}

// Remote returns the remote mode fixture at path, relative to remote/, such
// as "payload.json".
func Remote(t *testing.T, path string) []byte {
	t.Helper()
	b, err := files.ReadFile("remote/" + path)
	require.NoError(t, err)
	return b
}

// N8nFile returns the n8n workflow fixture at path, relative to n8n/, such
// as "add.input.json".
func N8nFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := files.ReadFile("n8n/" + path)
	require.NoError(t, err)
	return b
}

// AssertN8nFile compares got with the n8n workflow golden at path, relative
// to n8n/. With -update it writes got to the golden's source file instead.
func AssertN8nFile(t *testing.T, path string, got []byte) {
	t.Helper()
	if updating() {
		writeSource(t, "n8n/"+path, got)
		return
	}
	assert.Equal(t, string(N8nFile(t, path)), string(got))
}

// IsolateGit points Git's global config at a file in a new temp home, turns
// off the system config, sets a commit identity, and returns the global
// config's path. The file is not created.
func IsolateGit(t testing.TB) string {
	t.Helper()
	home := t.TempDir()
	global := filepath.Join(home, ".gitconfig")
	for key, value := range map[string]string{
		"HOME":                home,
		"USERPROFILE":         home,
		"XDG_CONFIG_HOME":     filepath.Join(home, ".config"),
		"GIT_CONFIG_GLOBAL":   global,
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME":     "Test",
		"GIT_AUTHOR_EMAIL":    "test@example.com",
		"GIT_COMMITTER_NAME":  "Test",
		"GIT_COMMITTER_EMAIL": "test@example.com",
	} {
		t.Setenv(key, value)
	}
	for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR"} {
		t.Setenv(key, "")
		require.NoError(t, os.Unsetenv(key))
	}
	return global
}

// Git runs git with args in dir and returns its output without surrounding space.
func Git(t testing.TB, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %s: %s", strings.Join(args, " "), out)
	return strings.TrimSpace(string(out))
}

// writeSource writes b to the fixture's file in the source tree, found
// relative to this file.
func writeSource(t *testing.T, path string, b []byte) {
	t.Helper()
	_, self, _, ok := runtime.Caller(0)
	require.True(t, ok, "locate fixtures source directory")
	dst := filepath.Join(filepath.Dir(self), filepath.FromSlash(path))
	require.NoError(t, os.MkdirAll(filepath.Dir(dst), 0o755))
	require.NoError(t, os.WriteFile(dst, b, 0o644))
}
