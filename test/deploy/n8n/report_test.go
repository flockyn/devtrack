package n8n_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/report"
	"github.com/flockyn/devtrack/internal/store"
	"github.com/flockyn/devtrack/test/fixtures"
)

// answer is a fake LLM's answer to a user prompt.
type answer func(prompt string) (string, error)

// scripted is a fake LLM that gives its answers in turn and records the calls.
type scripted struct {
	answers []answer
	calls   [][2]string // system and user prompt
}

func (s *scripted) Complete(_ context.Context, system, prompt string) (string, error) {
	s.calls = append(s.calls, [2]string{system, prompt})
	return s.answers[len(s.calls)-1](prompt)
}

// data returns the plain section at the end of a user prompt.
func data(prompt string) string {
	_, plain, _ := strings.Cut(prompt, "\nData:\n\n")
	plain, _, _ = strings.Cut(plain, "\n\nYour last answer was rejected:")
	return plain
}

var (
	// dataOnly answers with the plain section, dropping hand-written lines.
	dataOnly answer = func(p string) (string, error) { return data(p), nil }
	// titled names the app task, as a model would.
	titled answer = func(p string) (string, error) {
		return strings.Replace(data(p), "\n- app\n", "\n- Login redirect fix\n", 1), nil
	}
	// keepAll answers with the data, then the current section's lines.
	keepAll answer = func(p string) (string, error) {
		_, current, _ := strings.Cut(p, "Current section:\n\n")
		current, _, _ = strings.Cut(current, "\nData:\n\n")
		_, body, _ := strings.Cut(current, "\n")
		return data(p) + "\n" + body, nil
	}
	// unknownURL adds a link that is in neither section.
	unknownURL answer = func(p string) (string, error) {
		return data(p) + "- [docs](https://example.com/unknown)\n", nil
	}
	failing answer = func(string) (string, error) { return "", errors.New("llm: 503 Service Unavailable") }
)

// reportCase is a day merged by local mode and by the n8n workflow.
type reportCase struct {
	name     string
	format   string
	language string
	day      string
	events   []string // events/... files of the log repo, as fixture paths
	existing string   // n8n fixture holding the report file, if any
	answers  []answer
	fallback bool
}

var jakarta = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		panic(err)
	}
	return loc
}()

// eventsFile returns the lines of the fixture at path for day.
func eventsFile(t *testing.T, path, day string) []byte {
	t.Helper()
	var b []byte
	if events, ok := strings.CutPrefix(path, "events/"); ok {
		b = fixtures.Events(t, events)
	} else {
		b = fixtures.N8nFile(t, strings.TrimPrefix(path, "n8n/"))
	}
	var out bytes.Buffer
	for line := range strings.Lines(string(b)) {
		if strings.Contains(line, `"time":"`+day) || !strings.Contains(line, `"type":"note"`) {
			out.WriteString(line)
		}
	}
	return out.Bytes()
}

// writeFile writes b to rel under dir, creating its directories.
func writeFile(t *testing.T, dir, rel string, b []byte) {
	t.Helper()
	path := filepath.Join(dir, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, b, 0o644))
}

// localMode merges the day as devtrack daily does in local mode, from the
// events of every file in one store day, and returns the summary, the fake
// LLM's calls and the report settings it publishes to .devtrack/.
func localMode(t *testing.T, c reportCase) (pipeline.Summary, *scripted, map[string][]byte) {
	t.Helper()
	date, err := time.ParseInLocation(time.DateOnly, c.day, jakarta)
	require.NoError(t, err)
	st := store.New(platform.Paths{Data: t.TempDir(), State: t.TempDir()}, jakarta)
	var lines []byte
	for _, path := range c.events {
		lines = append(lines, eventsFile(t, path, c.day)...)
	}
	require.NoError(t, os.MkdirAll(filepath.Dir(st.Path(date)), 0o755))
	require.NoError(t, os.WriteFile(st.Path(date), lines, 0o644))
	evs, err := st.Day(context.Background(), date)
	require.NoError(t, err)

	f, err := report.LoadFormat(c.format, nil)
	require.NoError(t, err)
	prompt, err := report.LoadPrompt("")
	require.NoError(t, err)
	fake := &scripted{answers: c.answers}
	rep := pipeline.Reporter{
		Merger: report.Merger{Format: f, LLM: fake, Prompt: prompt, Language: c.language},
		Dir:    t.TempDir(), Filename: f.Filename,
	}
	if c.existing != "" {
		name, err := report.RenderFilename(f.Filename, date)
		require.NoError(t, err)
		writeFile(t, rep.Dir, name, fixtures.N8nFile(t, c.existing))
	}
	sum, err := rep.Merge(context.Background(), pipeline.BuildDay(date, evs, nil))
	require.NoError(t, err)
	settings, err := rep.Settings()
	require.NoError(t, err)
	return sum, fake, settings
}

// logRepo returns a log repo as devtrack pushes it in remote mode for c: the
// day's events files, the settings in .devtrack/ and the existing report.
func logRepo(t *testing.T, c reportCase, settings map[string][]byte, reportPath string) string {
	t.Helper()
	dir := t.TempDir()
	y, m, d := c.day[:4], c.day[5:7], c.day[8:]
	for _, path := range c.events {
		name := d + ".jsonl"
		if strings.HasPrefix(path, "n8n/") {
			name = d + ".remote.jsonl"
		}
		writeFile(t, dir, "events/"+y+"/"+m+"/"+name, eventsFile(t, path, c.day))
	}
	for name, b := range settings {
		writeFile(t, dir, ".devtrack/"+name, b)
	}
	if c.existing != "" {
		writeFile(t, dir, reportPath, fixtures.N8nFile(t, c.existing))
	}
	return dir
}

// llmReply is the HTTP Request node's output for a fake LLM answer.
func llmReply(text string, err error) map[string]any {
	if err != nil {
		return map[string]any{"error": map[string]any{"message": err.Error()}}
	}
	return map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": text}}}}
}

// remoteMode runs the daily workflow's report nodes on dir, asking the
// answers in turn, and returns Check answer's last output and its prompts.
func remoteMode(t *testing.T, w workflow, dir string, c reportCase) (map[string]any, []string) {
	t.Helper()
	nodes := map[string][]map[string]any{"Config": {{"config": config(dir)}}}
	load := runCode(t, w, "Load day", codeRun{Items: []map[string]any{{"day": c.day}}, Nodes: nodes})
	require.Len(t, load.Out, 1)
	nodes["Load day"] = load.Out
	prompt, _ := load.Out[0]["user"].(string)
	prompts := []string{prompt}
	for i, a := range c.answers {
		res := runCode(t, w, "Check answer", codeRun{Items: []map[string]any{llmReply(a(prompt))}, Nodes: nodes, RunIndex: i})
		require.Len(t, res.Out, 1)
		if res.Out[0]["retry"] != true {
			return res.Out[0], prompts
		}
		prompt, _ = res.Out[0]["user"].(string)
		prompts = append(prompts, prompt)
	}
	require.Fail(t, "Check answer asked more often than local mode")
	return nil, nil
}

func TestDailyMakesTheSameReportAsLocalMode(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	nodeJS(t)
	both := []string{"events/day.input.jsonl", "n8n/add.golden.jsonl"}
	cases := []reportCase{
		{name: "new weekly file", format: "weekly-days", day: "2026-12-01", events: both, answers: []answer{titled}},
		{name: "daily file in another language", format: "daily", language: "Bahasa Indonesia", day: "2026-12-01",
			events: both, answers: []answer{dataOnly}},
		{name: "hand-written lines kept by the fallback", format: "weekly-days", day: "2026-12-01", events: both,
			existing: "report.input.md", answers: []answer{dataOnly, dataOnly}, fallback: true},
		{name: "rejected answer asked again", format: "weekly-days", day: "2026-12-01", events: both,
			existing: "report.input.md", answers: []answer{unknownURL, keepAll}},
		{name: "LLM error falls back", format: "weekly-days", day: "2026-12-01", events: both,
			existing: "report.input.md", answers: []answer{failing}, fallback: true},
		{name: "remote notes only, inserted in date order", format: "weekly-days", day: "2026-12-02",
			events: []string{"n8n/add.golden.jsonl"}, existing: "report.input.md", answers: []answer{dataOnly}},
		{name: "last day inserted before a setext heading", format: "weekly-days", day: "2026-12-04",
			events: []string{"n8n/add.golden.jsonl"}, existing: "report.input.md", answers: []answer{dataOnly}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			sum, fake, settings := localMode(t, c)
			dir := logRepo(t, c, settings, sum.Path)

			out, prompts := remoteMode(t, w, dir, c)

			require.Len(t, prompts, len(fake.calls), "LLM calls")
			for i, call := range fake.calls {
				assert.Equal(t, call[1], prompts[i], "user prompt %d", i)
			}
			assert.Equal(t, sum.Path, out["path"])
			assert.Equal(t, string(sum.Section), out["section"])
			assert.Equal(t, c.fallback, out["fallback"])
			assert.Equal(t, sum.Fallback, out["fallback"])
			got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(sum.Path)))
			require.NoError(t, err)
			assert.Equal(t, string(sum.Doc), string(got))
		})
	}
}

func TestLoadDayUsesThePublishedPrompt(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	nodeJS(t)
	c := reportCase{format: "weekly-days", day: "2026-12-01", events: []string{"events/day.input.jsonl"}, answers: []answer{dataOnly}}
	_, fake, settings := localMode(t, c)
	settings["prompt.md"] = []byte("A prompt of the user's own.\n")
	dir := logRepo(t, c, settings, "")
	res := runCode(t, w, "Load day", codeRun{
		Items: []map[string]any{{"day": c.day}},
		Nodes: map[string][]map[string]any{"Config": {{"config": config(dir)}}},
	})
	assert.Equal(t, "A prompt of the user's own.\n", res.Out[0]["system"])
	assert.NotEqual(t, fake.calls[0][0], res.Out[0]["system"])
}

func TestLoadDayWithoutEventsMakesNoReport(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	nodeJS(t)
	c := reportCase{format: "weekly-days", day: "2026-12-03", answers: []answer{dataOnly}}
	_, _, settings := localMode(t, c)
	dir := logRepo(t, c, settings, "")
	res := runCode(t, w, "Load day", codeRun{
		Items: []map[string]any{{"day": "2026-12-03"}},
		Nodes: map[string][]map[string]any{"Config": {{"config": config(dir)}}},
	})
	require.Len(t, res.Out, 1)
	assert.Equal(t, true, res.Out[0]["empty"])
}

func TestLoadDayRefusesWhatItCannotRender(t *testing.T) {
	t.Parallel()
	w := load(t, dailyFile)
	nodeJS(t)
	c := reportCase{format: "weekly-days", day: "2026-12-01", events: []string{"events/day.input.jsonl"}, answers: []answer{dataOnly}}
	_, _, settings := localMode(t, c)
	for name, change := range map[string]func(map[string][]byte){
		"custom day template": func(s map[string][]byte) {
			s["weekly-days/day.md.tmpl"] = append([]byte("<!-- mine -->\n"), s["weekly-days/day.md.tmpl"]...)
		},
		"custom format": func(s map[string][]byte) {
			s["report.toml"] = bytes.ReplaceAll(s["report.toml"], []byte("weekly-days"), []byte("mine"))
		},
		"filename with template logic": func(s map[string][]byte) {
			s["report.toml"] = []byte("format = 'weekly-days'\nfilename = 'logs/{{if .Year}}x{{end}}.md'\n")
		},
		"no settings": func(s map[string][]byte) { clear(s) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := map[string][]byte{}
			for k, v := range settings {
				s[k] = v
			}
			change(s)
			dir := logRepo(t, c, s, "")
			res := tryCode(t, w, "Load day", codeRun{
				Items: []map[string]any{{"day": c.day}},
				Nodes: map[string][]map[string]any{"Config": {{"config": config(dir)}}},
			})
			assert.NotEmpty(t, res.Error)
		})
	}
}
