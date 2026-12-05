// Package release_test checks the GoReleaser config against what the install guide and GitHub expect.
package release_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"text/template"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"
)

// nfpmTemplates returns the file_name_template of each nfpms entry in .goreleaser.yaml.
func nfpmTemplates(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", ".goreleaser.yaml"))
	require.NoError(t, err)
	var cfg struct {
		NFPMs []struct {
			FileNameTemplate string `yaml:"file_name_template"`
		} `yaml:"nfpms"`
	}
	require.NoError(t, yaml.Unmarshal(data, &cfg))
	require.NotEmpty(t, cfg.NFPMs)
	names := make([]string, len(cfg.NFPMs))
	for i, n := range cfg.NFPMs {
		require.NotEmpty(t, n.FileNameTemplate)
		names[i] = n.FileNameTemplate
	}
	return names
}

// render runs a file_name_template the way GoReleaser does, with its replace function, for a package that
// GoReleaser would conventionally name conventional.
func render(t *testing.T, tmpl, conventional string) string {
	t.Helper()
	funcs := template.FuncMap{"replace": strings.ReplaceAll}
	parsed, err := template.New("name").Funcs(funcs).Parse(tmpl)
	require.NoError(t, err)
	var out strings.Builder
	require.NoError(t, parsed.Execute(&out, map[string]string{"ConventionalFileName": conventional}))
	return out.String()
}

// GitHub replaces a "~" in an uploaded asset's name, so a package named with one would not match its line in
// checksums.txt.
func TestPackageNamesHaveNoTildeOnPrereleases(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"devtrack_0.5.0~rc.1_amd64.deb":     "devtrack_0.5.0.rc.1_amd64.deb",
		"devtrack-0.5.0~rc.1-1.x86_64.rpm":  "devtrack-0.5.0.rc.1-1.x86_64.rpm",
		"devtrack-0.5.0~rc.1-1.aarch64.rpm": "devtrack-0.5.0.rc.1-1.aarch64.rpm",
	}
	for _, tmpl := range nfpmTemplates(t) {
		for conventional, want := range cases {
			assert.Equal(t, want, render(t, tmpl, conventional))
		}
	}
}

func TestPackageNamesAreConventionalOnStableReleases(t *testing.T) {
	t.Parallel()
	for _, tmpl := range nfpmTemplates(t) {
		for _, name := range []string{"devtrack_0.5.0_arm64.deb", "devtrack-0.5.0-1.x86_64.rpm"} {
			assert.Equal(t, name, render(t, tmpl, name))
		}
	}
}

// tapTemplates returns the token and skip_upload templates of the Homebrew cask and the Scoop manifest.
func tapTemplates(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", ".goreleaser.yaml"))
	require.NoError(t, err)
	type tap struct {
		Repository struct {
			Token string `yaml:"token"`
		} `yaml:"repository"`
		SkipUpload string `yaml:"skip_upload"`
	}
	var cfg struct {
		Casks  []tap `yaml:"homebrew_casks"`
		Scoops []tap `yaml:"scoops"`
	}
	require.NoError(t, yaml.Unmarshal(data, &cfg))
	taps := append(cfg.Casks, cfg.Scoops...)
	require.Len(t, taps, 2)
	var out []string
	for _, tp := range taps {
		out = append(out, tp.Repository.Token, tp.SkipUpload)
	}
	return out
}

// renderEnv runs a template with only Go's built-in functions and the given environment as .Env, as
// GoReleaser does when it publishes; GoReleaser has no envOrDefault.
func renderEnv(t *testing.T, tmpl string, env map[string]string) string {
	t.Helper()
	parsed, err := template.New("tap").Parse(tmpl)
	require.NoError(t, err)
	var out strings.Builder
	require.NoError(t, parsed.Execute(&out, map[string]any{"Env": env}))
	return out.String()
}

func TestTapTemplatesRenderWithAndWithoutTheToken(t *testing.T) {
	t.Parallel()
	tmpls := tapTemplates(t)
	for i := 0; i < len(tmpls); i += 2 {
		token, skip := tmpls[i], tmpls[i+1]
		// GoReleaser accepts a repository token only in this exact form.
		assert.Equal(t, `{{ .Env.TAP_GITHUB_TOKEN }}`, token)
		assert.Equal(t, "secret", renderEnv(t, token, map[string]string{"TAP_GITHUB_TOKEN": "secret"}))
		assert.Equal(t, "auto", renderEnv(t, skip, map[string]string{"TAP_GITHUB_TOKEN": "secret"}))
		assert.Equal(t, "true", renderEnv(t, skip, map[string]string{}))
	}
}

// A GitHub App's token makes GitHub sign the tap commits, but only when GoReleaser leaves out the author.
func TestTapCommitsAreMadeAsTheGitHubApp(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("..", "..", ".goreleaser.yaml"))
	require.NoError(t, err)
	type tap struct {
		CommitAuthor struct {
			UseGitHubAppToken bool `yaml:"use_github_app_token"`
		} `yaml:"commit_author"`
	}
	var cfg struct {
		Casks  []tap `yaml:"homebrew_casks"`
		Scoops []tap `yaml:"scoops"`
	}
	require.NoError(t, yaml.Unmarshal(data, &cfg))
	taps := append(cfg.Casks, cfg.Scoops...)
	require.Len(t, taps, 2)
	for _, tp := range taps {
		assert.True(t, tp.CommitAuthor.UseGitHubAppToken)
	}
}
