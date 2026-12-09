package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

// editInput is the hand-edited config the editor tests change.
func editInput(t *testing.T) string {
	t.Helper()
	return string(fixtures.Config(t, "edit.input.toml"))
}

// openDoc parses data as a Doc.
func openDoc(t *testing.T, data string) *Doc {
	t.Helper()
	d, err := ParseDoc([]byte(data))
	require.NoError(t, err)
	return d
}

// set sets path to v in d and returns the result.
func set(t *testing.T, d *Doc, path string, v any) *Doc {
	t.Helper()
	next, err := d.Set(path, v)
	require.NoError(t, err)
	return next
}

// replaced is s with old replaced once by new, failing when old is missing.
func replaced(t *testing.T, s, old, new string) string {
	t.Helper()
	require.Contains(t, s, old)
	return strings.Replace(s, old, new, 1)
}

func TestSetChangesOnlyTheBytesOfTheValue(t *testing.T) {
	in := editInput(t)
	tests := []struct {
		path     string
		v        any
		old, new string
	}{
		{"schedule.time", "17:30", "time = '17:00'", "time = '17:30'"},
		{"timezone", "UTC", `"Europe/Berlin"   # IANA name`, `"UTC"   # IANA name`},
		{"hosts[1].token", "env:GH_TOKEN", `token = "env:GITHUB_TOKEN"`, `token = "env:GH_TOKEN"`},
		{"collect.roots", []string{"~/code", "~/work"}, `roots   = ["~/code"]`, `roots   = ["~/code", "~/work"]`},
		{`collect.aliases."~/code/shop-api"`, "shop api", `= "shop"`, `= "shop api"`},
		{"log_repo.path", `C:\log "x"`, `"~/worklog"`, `"C:\\log \"x\""`},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got := set(t, openDoc(t, in), tt.path, tt.v)
			assert.Equal(t, replaced(t, in, tt.old, tt.new), string(got.Bytes()))
		})
	}
}

func TestSettingTheSameValueKeepsTheFileByteForByte(t *testing.T) {
	in := editInput(t)
	d := set(t, openDoc(t, in), "schedule.time", "17:00")
	d = set(t, d, "schedule.days", []string{"mon", "tue", "wed", "thu", "fri"})
	assert.Equal(t, in, string(d.Bytes()))
}

func TestSetAddsAMissingKeyAtTheEndOfItsTable(t *testing.T) {
	in := editInput(t)
	tests := []struct {
		path     string
		v        any
		old, new string
	}{
		{"schedule.wait_deadline", "19:00", "time = '17:00'\n", "time = '17:00'\nwait_deadline = \"19:00\"\n"},
		{"hosts[1].mine", true, "token = \"env:GITHUB_TOKEN\"\n", "token = \"env:GITHUB_TOKEN\"\nmine = true\n"},
		{"hosts[0].requires_vpn", true, "token = \"env:GITLAB_TOKEN\"\n", "token = \"env:GITLAB_TOKEN\"\nrequires_vpn = true\n"},
		{"llm.model", "claude-sonnet-5-5", "api_key  = \"env:ANTHROPIC_API_KEY\"\n",
			"api_key  = \"env:ANTHROPIC_API_KEY\"\nmodel = \"claude-sonnet-5-5\"\n"},
		{`collect.aliases."~/work/a.b"`, "ab", "= \"shop\"\n", "= \"shop\"\n\"~/work/a.b\" = \"ab\"\n"},
		{"collect.redaction.enabled", true, "\"~/code/shop-api\" = \"shop\"\n",
			"\"~/code/shop-api\" = \"shop\"\n\n[collect.redaction]\nenabled = true\n"},
		{"diffs.max_lines", int64(200), "path = \"~/reports\"\n", "path = \"~/reports\"\n\n[diffs]\nmax_lines = 200\n"},
		{"report.prompt", "default", "path = \"~/reports\"\n", "path = \"~/reports\"\n\n[report]\nprompt = \"default\"\n"},
		{"identities", []string{}, "identities = [\"you@example.com\"]", "identities = []"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			got := set(t, openDoc(t, in), tt.path, tt.v)
			assert.Equal(t, replaced(t, in, tt.old, tt.new), string(got.Bytes()))
		})
	}
}

func TestSetAddsARootKeyAfterTheLastRootKey(t *testing.T) {
	got := set(t, openDoc(t, "version = 1\n\n[schedule]\ntime = \"17:00\"\n"), "timezone", "UTC")
	assert.Equal(t, "version = 1\ntimezone = \"UTC\"\n\n[schedule]\ntime = \"17:00\"\n", string(got.Bytes()))

	got = set(t, openDoc(t, "# DevTrack\n\n# When to run.\n# Weekdays.\n[schedule]\ntime = \"17:00\"\n"), "version", int64(1))
	assert.Equal(t, "# DevTrack\n\nversion = 1\n# When to run.\n# Weekdays.\n[schedule]\ntime = \"17:00\"\n", string(got.Bytes()),
		"with no root keys, before the comments that lead the first table")
}

func TestSetIndentsANewKeyLikeTheKeysAboveIt(t *testing.T) {
	in := "  version = 1\n\n[[hosts]]\n    type = \"github\"\n\n[pipeline]\n\tremote.webhook = \"https://n8n.example.com/x\"\n"
	got := set(t, openDoc(t, in), "hosts[0].token", "env:GH")
	assert.Equal(t, replaced(t, in, "    type = \"github\"\n", "    type = \"github\"\n    token = \"env:GH\"\n"), string(got.Bytes()))
	got = set(t, openDoc(t, in), "pipeline.remote.trigger", "push")
	assert.Equal(t, replaced(t, in, "/x\"\n", "/x\"\n\tremote.trigger = \"push\"\n"), string(got.Bytes()))
	got = set(t, openDoc(t, in), "timezone", "UTC")
	assert.Equal(t, replaced(t, in, "  version = 1\n", "  version = 1\n  timezone = \"UTC\"\n"), string(got.Bytes()))
}

func TestSetAddsAKeyBesideDottedKeysAndIntoInlineTables(t *testing.T) {
	got := set(t, openDoc(t, "version = 1\npipeline.remote.webhook = \"https://n8n.example.com/x\"\n# end\n"),
		"pipeline.remote.trigger", "push")
	assert.Equal(t, "version = 1\npipeline.remote.webhook = \"https://n8n.example.com/x\"\npipeline.remote.trigger = \"push\"\n# end\n",
		string(got.Bytes()))

	got = set(t, openDoc(t, "version = 1\n[pipeline]\nremote = { webhook = \"https://n8n.example.com/x\" }\n"),
		"pipeline.remote.trigger", "push")
	assert.Equal(t, "version = 1\n[pipeline]\nremote = { webhook = \"https://n8n.example.com/x\", trigger = \"push\" }\n",
		string(got.Bytes()))

	got = set(t, openDoc(t, "version = 1\n[pipeline]\nremote = {}\n"), "pipeline.remote.trigger", "push")
	assert.Equal(t, "version = 1\n[pipeline]\nremote = { trigger = \"push\" }\n", string(got.Bytes()))
}

func TestSetAMapChangesEachKeyInPlace(t *testing.T) {
	in := editInput(t)
	got := set(t, openDoc(t, in), "collect.aliases", map[string]string{"~/code/shop-api": "shop", "~/code/web": "web"})
	assert.Equal(t, replaced(t, in, "= \"shop\"\n", "= \"shop\"\n\"~/code/web\" = \"web\"\n"), string(got.Bytes()))

	got = set(t, got, "collect.aliases", map[string]string{"~/code/web": "site"})
	assert.Equal(t, replaced(t, in, "\"~/code/shop-api\" = \"shop\"\n", "\"~/code/web\" = \"site\"\n"), string(got.Bytes()))
}

func TestSetRefusesAPathItCannotPlace(t *testing.T) {
	d := openDoc(t, editInput(t))
	_, err := d.Set("hosts[5].token", "x")
	assert.ErrorContains(t, err, "hosts[5]")
	_, err = d.Set("schedule.time.hour", "x")
	assert.ErrorContains(t, err, "schedule.time")
}

func TestDeleteRemovesTheKeyLine(t *testing.T) {
	in := editInput(t)
	got, err := openDoc(t, in).Delete("schedule.time")
	require.NoError(t, err)
	assert.Equal(t, replaced(t, in, "time = '17:00'\n", ""), string(got.Bytes()))

	got, err = openDoc(t, "version = 1\n[pipeline]\nremote = { webhook = \"x\", trigger = \"push\" }\n").Delete("pipeline.remote.webhook")
	require.NoError(t, err)
	assert.Equal(t, "version = 1\n[pipeline]\nremote = { trigger = \"push\" }\n", string(got.Bytes()))

	got, err = openDoc(t, in).Delete("diffs.mode")
	require.NoError(t, err)
	assert.Equal(t, in, string(got.Bytes()), "a missing key is no change")
}

func TestDeleteRemovesAPluginEntryCleanly(t *testing.T) {
	in := editInput(t)
	got, err := openDoc(t, in).Delete("hosts[0]")
	require.NoError(t, err)
	want := replaced(t, in, "# One table per code host.\n[[hosts]]\ntype  = \"gitlab\"\nurl   = \"https://gitlab.example.com\"\ntoken = \"env:GITLAB_TOKEN\"\n\n", "")
	assert.Equal(t, want, string(got.Bytes()), "with the comments right above its header")

	commented := "version = 1\n\n# GitHub.\n[[hosts]]\ntype = \"github\"\n# more to come\n\n# GitLab.\n[[hosts]]\ntype = \"gitlab\"\n# about the LLM\n[llm]\nprovider = \"ollama\"\n"
	got, err = openDoc(t, commented).Delete("hosts[0]")
	require.NoError(t, err)
	assert.Equal(t, replaced(t, commented, "# GitHub.\n[[hosts]]\ntype = \"github\"\n# more to come\n\n", ""), string(got.Bytes()),
		"with its trailing comments")
	got, err = openDoc(t, commented).Delete("hosts[1]")
	require.NoError(t, err)
	assert.Equal(t, replaced(t, commented, "# GitLab.\n[[hosts]]\ntype = \"gitlab\"\n", ""), string(got.Bytes()),
		"comments right above the next header stay with it")

	got, err = openDoc(t, in).Delete("outputs[0]")
	require.NoError(t, err)
	assert.Equal(t, replaced(t, in, "\n[[outputs]]\ntype = \"file\"\npath = \"~/reports\"\n", ""), string(got.Bytes()))

	got, err = openDoc(t, in).Delete("collect.aliases")
	require.NoError(t, err)
	assert.Equal(t, replaced(t, in, "[collect.aliases]\n\"~/code/shop-api\" = \"shop\"\n\n", ""), string(got.Bytes()))

	got, err = openDoc(t, "version = 1\n\n[[hosts]]\ntype = \"github\"\n[hosts.extra]\nk = 1\n\n[llm]\nprovider = \"ollama\"\n").Delete("hosts[0]")
	require.NoError(t, err)
	assert.Equal(t, "version = 1\n\n[llm]\nprovider = \"ollama\"\n", string(got.Bytes()), "with its subtables")
}

func TestAppendEntryAddsAnArrayTableAfterTheLastEntry(t *testing.T) {
	in := editInput(t)
	d, path, err := openDoc(t, in).AppendEntry("hosts")
	require.NoError(t, err)
	assert.Equal(t, "hosts[2]", path)
	d = set(t, d, "hosts[2].type", "gitlab")
	d = set(t, d, "hosts[2].url", "https://git.example.com")
	want := replaced(t, in, "token = \"env:GITHUB_TOKEN\"\n",
		"token = \"env:GITHUB_TOKEN\"\n\n[[hosts]]\ntype = \"gitlab\"\nurl = \"https://git.example.com\"\n")
	assert.Equal(t, want, string(d.Bytes()))
	assert.Equal(t, 3, d.Entries("hosts"))

	d, path, err = openDoc(t, in).AppendEntry("diffs.override")
	require.NoError(t, err)
	assert.Equal(t, "diffs.override[0]", path)
	d = set(t, d, "diffs.override[0].mode", "off")
	assert.Equal(t, in+"\n[[diffs.override]]\nmode = \"off\"\n", string(d.Bytes()))
}

func TestValueReadsTheDocument(t *testing.T) {
	d := openDoc(t, editInput(t))
	v, ok := d.Value("hosts[1].type")
	assert.True(t, ok)
	assert.Equal(t, "github", v)
	v, _ = d.Value(`collect.aliases."~/code/shop-api"`)
	assert.Equal(t, "shop", v)
	v, _ = d.Value("collect.roots")
	assert.Equal(t, []any{"~/code"}, v)
	_, ok = d.Value("diffs.mode")
	assert.False(t, ok)
	assert.Equal(t, 2, d.Entries("hosts"))
	assert.Equal(t, 0, d.Entries("diffs.override"))
}

func TestEditsKeepTheLineEndingsOfACRLFFile(t *testing.T) {
	in := strings.ReplaceAll(editInput(t), "\n", "\r\n")
	d := set(t, openDoc(t, in), "schedule.wait_deadline", "19:00")
	d = set(t, d, "diffs.max_lines", int64(200))
	d = set(t, d, "version", int64(1))
	d, path, err := d.AppendEntry("hosts")
	require.NoError(t, err)
	d = set(t, d, path+".type", "github")
	d, err = d.Delete("outputs[0]")
	require.NoError(t, err)
	d, err = d.Delete("hosts[0]")
	require.NoError(t, err)

	out := string(d.Bytes())
	assert.Equal(t, strings.Count(out, "\n"), strings.Count(out, "\r\n"), "no bare LF in\n%q", out)
	assert.NotContains(t, out, "\r\n\r\n\r\n", "no doubled blank lines")
	v, _ := d.Value("schedule.wait_deadline")
	assert.Equal(t, "19:00", v)
	assert.Equal(t, 2, d.Entries("hosts"))
	assert.Equal(t, 0, d.Entries("outputs"))
}

func TestParseDocRefusesBrokenTOML(t *testing.T) {
	_, err := ParseDoc([]byte("version = \n"))
	assert.Error(t, err)
}

// roundTripOp is one change to a document: a value set, a key added, an
// entry of the array table path added with type v, or the table path removed.
type roundTripOp struct {
	path          string
	v             any
	entry, remove bool
	old, new      string // the change to the text: old replaced once by new
}

func (op roundTripOp) apply(t *testing.T, d *Doc) *Doc {
	t.Helper()
	switch {
	case op.remove:
		next, err := d.Delete(op.path)
		require.NoError(t, err)
		_, ok := next.Value(op.path)
		assert.False(t, ok, "%s is removed", op.path)
		return next
	case op.entry:
		next, path, err := d.AppendEntry(op.path)
		require.NoError(t, err)
		next = set(t, next, path+".type", op.v)
		v, _ := next.Value(path + ".type")
		assert.Equal(t, op.v, v)
		return next
	}
	next := set(t, d, op.path, op.v)
	v, _ := next.Value(op.path)
	assert.Equal(t, normalize(op.v), v)
	return next
}

func TestEditsRoundTripEveryOtherByte(t *testing.T) {
	tests := []struct {
		name string
		in   string
		crlf bool
		ops  []roundTripOp
	}{
		{name: "CRLF", crlf: true,
			in: "version = 1\n\n[schedule]\ntime = \"17:00\"\n\n[[hosts]]\ntype = \"github\"\ntoken = \"env:GH\"\n",
			ops: []roundTripOp{
				{path: "schedule.time", v: "18:00", old: `time = "17:00"`, new: `time = "18:00"`},
				{path: "schedule.wait_deadline", v: "19:00", old: "time = \"17:00\"\n", new: "time = \"17:00\"\nwait_deadline = \"19:00\"\n"},
				{path: "hosts", v: "gitlab", entry: true, old: "token = \"env:GH\"\n", new: "token = \"env:GH\"\n\n[[hosts]]\ntype = \"gitlab\"\n"},
				{path: "hosts[0]", remove: true, old: "\n[[hosts]]\ntype = \"github\"\ntoken = \"env:GH\"\n", new: ""},
			}},
		{name: "no trailing newline",
			in: "version = 1\n[schedule]\ntime = \"17:00\"\n[[hosts]]\ntype = \"github\"",
			ops: []roundTripOp{
				{path: "schedule.time", v: "18:00", old: `"17:00"`, new: `"18:00"`},
				{path: "schedule.wait_deadline", v: "19:00", old: "time = \"17:00\"\n", new: "time = \"17:00\"\nwait_deadline = \"19:00\"\n"},
				{path: "hosts[0].token", v: "env:GH", old: `type = "github"`, new: "type = \"github\"\ntoken = \"env:GH\"\n"},
				{path: "hosts", v: "gitlab", entry: true, old: `type = "github"`, new: "type = \"github\"\n\n[[hosts]]\ntype = \"gitlab\"\n"},
				{path: "hosts[0]", remove: true, old: "[[hosts]]\ntype = \"github\"", new: ""},
			}},
		{name: "multi-line and literal strings",
			in: "version = 1\n\n[report]\nformat = 'md'\nprompt = \"\"\"\nSummarise\nthe day.\"\"\"\n\n[[outputs]]\ntype = \"webhook\"\nurl = '''https://example.com/hook'''\n",
			ops: []roundTripOp{
				{path: "report.prompt", v: "short", old: "\"\"\"\nSummarise\nthe day.\"\"\"", new: `"short"`},
				{path: "report.format", v: "html", old: `'md'`, new: `'html'`},
				{path: "outputs[0].url", v: "https://example.com/new", old: `'''https://example.com/hook'''`, new: `"https://example.com/new"`},
				{path: "report.extra", v: "x", old: "the day.\"\"\"\n", new: "the day.\"\"\"\nextra = \"x\"\n"},
				{path: "outputs", v: "file", entry: true, old: "hook'''\n", new: "hook'''\n\n[[outputs]]\ntype = \"file\"\n"},
				{path: "outputs[0]", remove: true, old: "\n[[outputs]]\ntype = \"webhook\"\nurl = '''https://example.com/hook'''\n", new: ""},
			}},
		{name: "array spanning lines",
			in: "version = 1\n\n[collect]\nexclude = []\nroots = [\n  \"~/code\",\n  \"~/work\",\n]\n\n[[hosts]]\ntype = \"github\"\n",
			ops: []roundTripOp{
				{path: "collect.roots", v: []string{"~/a"}, old: "[\n  \"~/code\",\n  \"~/work\",\n]", new: `["~/a"]`},
				{path: "collect.depth", v: int64(3), old: "  \"~/work\",\n]\n", new: "  \"~/work\",\n]\ndepth = 3\n"},
				{path: "hosts", v: "gitlab", entry: true, old: "type = \"github\"\n", new: "type = \"github\"\n\n[[hosts]]\ntype = \"gitlab\"\n"},
				{path: "hosts[0]", remove: true, old: "\n[[hosts]]\ntype = \"github\"\n", new: ""},
			}},
		{name: "quoted keys",
			in: "version = 1\n\n[collect.aliases]\n\"~/code/a=b\" = \"ab\"\n'~/code/lit' = \"lit\"\n\n[[hosts]]\n\"type\" = \"github\"\n",
			ops: []roundTripOp{
				{path: `collect.aliases."~/code/a=b"`, v: "x", old: `= "ab"`, new: `= "x"`},
				{path: `collect.aliases."~/code/lit"`, v: "y", old: `= "lit"`, new: `= "y"`},
				{path: "hosts[0].type", v: "gitlab", old: `"type" = "github"`, new: `"type" = "gitlab"`},
				{path: `collect.aliases."~/new key"`, v: "n", old: "= \"lit\"\n", new: "= \"lit\"\n\"~/new key\" = \"n\"\n"},
				{path: "hosts", v: "gitlab", entry: true, old: "\"type\" = \"github\"\n", new: "\"type\" = \"github\"\n\n[[hosts]]\ntype = \"gitlab\"\n"},
				{path: "hosts[0]", remove: true, old: "\n[[hosts]]\n\"type\" = \"github\"\n", new: ""},
			}},
		{name: "Unicode keys and values",
			in: "version = 1\n\n[collect.aliases]\n\"~/código/ünï\" = \"日本\"\n\n[[hosts]]\ntype = \"github\"\n",
			ops: []roundTripOp{
				{path: `collect.aliases."~/código/ünï"`, v: "café", old: `"日本"`, new: `"café"`},
				{path: `collect.aliases."~/naïve"`, v: "ñ", old: "\"日本\"\n", new: "\"日本\"\n\"~/naïve\" = \"ñ\"\n"},
				{path: "hosts", v: "gitlab", entry: true, old: "type = \"github\"\n", new: "type = \"github\"\n\n[[hosts]]\ntype = \"gitlab\"\n"},
				{path: "hosts[0]", remove: true, old: "\n[[hosts]]\ntype = \"github\"\n", new: ""},
			}},
		{name: "inline comments after values",
			in: "version = 1 # format\n\n[schedule]\ntime = \"17:00\" # local\ndays = [\"mon\"] # only\n\n[[hosts]] # first\ntype = \"github\" # kind\n",
			ops: []roundTripOp{
				{path: "schedule.time", v: "18:00", old: `"17:00" # local`, new: `"18:00" # local`},
				{path: "schedule.days", v: []string{"tue"}, old: `["mon"] # only`, new: `["tue"] # only`},
				{path: "schedule.wait_deadline", v: "19:00", old: "# only\n", new: "# only\nwait_deadline = \"19:00\"\n"},
				{path: "hosts", v: "gitlab", entry: true, old: "# kind\n", new: "# kind\n\n[[hosts]]\ntype = \"gitlab\"\n"},
				{path: "hosts[0]", remove: true, old: "\n[[hosts]] # first\ntype = \"github\" # kind\n", new: ""},
			}},
		{name: "dotted keys",
			in: "version = 1\nschedule.time = \"17:00\"\n\n[pipeline]\nremote.webhook = \"https://n8n.example.com/x\"\n\n[[hosts]]\ntype = \"github\"\napi.timeout = 5\n",
			ops: []roundTripOp{
				{path: "pipeline.remote.webhook", v: "https://n8n.example.com/y", old: "/x\"", new: "/y\""},
				{path: "schedule.time", v: "18:00", old: `"17:00"`, new: `"18:00"`},
				{path: "schedule.wait_deadline", v: "19:00", old: "schedule.time = \"17:00\"\n", new: "schedule.time = \"17:00\"\nschedule.wait_deadline = \"19:00\"\n"},
				{path: "pipeline.remote.trigger", v: "push", old: "/x\"\n", new: "/x\"\nremote.trigger = \"push\"\n"},
				{path: "hosts[0].api.retries", v: int64(2), old: "api.timeout = 5\n", new: "api.timeout = 5\napi.retries = 2\n"},
				{path: "hosts", v: "gitlab", entry: true, old: "api.timeout = 5\n", new: "api.timeout = 5\n\n[[hosts]]\ntype = \"gitlab\"\n"},
				{path: "hosts[0]", remove: true, old: "\n[[hosts]]\ntype = \"github\"\napi.timeout = 5\n", new: ""},
			}},
	}
	for _, tt := range tests {
		eol := func(s string) string {
			if tt.crlf {
				return strings.ReplaceAll(s, "\n", "\r\n")
			}
			return s
		}
		for _, op := range tt.ops {
			t.Run(tt.name+"/"+op.path, func(t *testing.T) {
				in := eol(tt.in)
				got := op.apply(t, openDoc(t, in))
				assert.Equal(t, replaced(t, in, eol(op.old), eol(op.new)), string(got.Bytes()))
			})
		}
	}
}
