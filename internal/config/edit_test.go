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
	want := replaced(t, in, "[[hosts]]\ntype  = \"gitlab\"\nurl   = \"https://gitlab.example.com\"\ntoken = \"env:GITLAB_TOKEN\"\n\n", "")
	assert.Equal(t, want, string(got.Bytes()))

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
