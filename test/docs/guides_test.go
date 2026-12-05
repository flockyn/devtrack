package docs_test

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/config"
)

// repoRoot returns the absolute path of the repository.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", ".."))
	require.NoError(t, err)
	return dir
}

// guides returns the Markdown guides under docs/guides, relative to the repository.
func guides(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(repoRoot(t), "docs", "guides", "*.md"))
	require.NoError(t, err)
	rel := make([]string, 0, len(files))
	for _, f := range files {
		r, err := filepath.Rel(repoRoot(t), f)
		require.NoError(t, err)
		rel = append(rel, filepath.ToSlash(r))
	}
	return rel
}

// linkedDocs returns the documents whose relative links are checked.
func linkedDocs(t *testing.T) []string {
	t.Helper()
	return append([]string{"README.md", "docs/README.md", "docs/index.html", "deploy/n8n/README.md"}, guides(t)...)
}

var (
	fence      = regexp.MustCompile("(?ms)^\\s*```.*?^\\s*```")
	codeSpan   = regexp.MustCompile("`[^`\n]*`")
	mdLink     = regexp.MustCompile(`\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	hrefLink   = regexp.MustCompile(`(?:href|src)="([^"]+)"`)
	liquidTag  = regexp.MustCompile(`\{\{|\{%`)
	rawOpen    = "<!-- {% raw %} -->"
	rawClose   = "<!-- {% endraw %} -->"
	keyCell    = regexp.MustCompile("^\\|\\s*`([a-z_]+)`\\s*\\|")
	tableName  = regexp.MustCompile("`\\[\\[?([a-z_.]+)\\]\\]?`")
	pluginName = regexp.MustCompile("`(?:type|provider) = \"([a-z-]+)\"`")
)

// relativeLinks returns the relative link targets in the document at path,
// leaving out code, absolute URLs and links within the page.
func relativeLinks(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), path))
	require.NoError(t, err)
	text := codeSpan.ReplaceAllString(fence.ReplaceAllString(string(b), ""), "")
	var links []string
	for _, re := range []*regexp.Regexp{mdLink, hrefLink} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			target := m[1]
			if strings.Contains(target, "://") || strings.HasPrefix(target, "#") || strings.HasPrefix(target, "mailto:") {
				continue
			}
			target, _, _ = strings.Cut(target, "#")
			links = append(links, target)
		}
	}
	return links
}

// resolves reports whether target, linked from the document at from, names a
// file or folder. Under docs/ a link to page.html also resolves to page.md,
// which GitHub Pages renders to that name.
func resolves(root, from, target string) bool {
	path := filepath.Join(root, filepath.Dir(from), filepath.FromSlash(target))
	if _, err := os.Stat(path); err == nil {
		return true
	}
	if strings.HasPrefix(from, "docs/") && strings.HasSuffix(path, ".html") {
		_, err := os.Stat(strings.TrimSuffix(path, ".html") + ".md")
		return err == nil
	}
	return false
}

func TestRelativeLinksResolve(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	for _, doc := range linkedDocs(t) {
		for _, target := range relativeLinks(t, doc) {
			assert.True(t, resolves(root, doc, target), "%s links to %s, which does not exist", doc, target)
		}
	}
}

func TestGuideLinksStayOnGitHubPages(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	docs := filepath.Join(root, "docs") + string(filepath.Separator)
	for _, guide := range guides(t) {
		for _, target := range relativeLinks(t, guide) {
			path := filepath.Join(root, filepath.Dir(guide), filepath.FromSlash(target))
			assert.True(t, strings.HasPrefix(path, docs),
				"%s links to %s, outside docs/, which GitHub Pages does not serve; use a github.com URL", guide, target)
		}
	}
}

func TestGuidesWithTemplatesAreRawForLiquid(t *testing.T) {
	t.Parallel()
	for _, guide := range guides(t) {
		b, err := os.ReadFile(filepath.Join(repoRoot(t), guide))
		require.NoError(t, err)
		text := string(b)
		outside, rest, found := strings.Cut(text, rawOpen)
		if found {
			_, after, _ := strings.Cut(rest, rawClose)
			outside += after
		}
		assert.False(t, liquidTag.MatchString(outside),
			"%s holds {{ or {%% outside %s … %s, which GitHub Pages' Liquid would eat", guide, rawOpen, rawClose)
	}
}

func TestEveryGuideIsLinkedFromReadmeAndLandingPage(t *testing.T) {
	t.Parallel()
	want := []string{
		"configuration", "install", "manual-entries", "plugins", "privacy", "remote-mode",
	}
	var got []string
	for _, guide := range guides(t) {
		got = append(got, strings.TrimSuffix(filepath.Base(guide), ".md"))
	}
	assert.ElementsMatch(t, want, got)
	readme := relativeLinks(t, "README.md")
	landing := relativeLinks(t, "docs/index.html")
	for _, name := range got {
		assert.Contains(t, readme, "docs/guides/"+name+".md", "README.md does not link the %s guide", name)
		assert.Contains(t, landing, "guides/"+name+".html", "docs/index.html does not link the %s guide", name)
	}
}

// guideKeys returns the keys the configuration guide documents: the first
// cell of a table row, under the heading of its table and, for a plugin,
// the heading with its type or provider.
func guideKeys(t *testing.T) (core []string, plugins map[config.Kind]map[string][]string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "docs", "guides", "configuration.md"))
	require.NoError(t, err)
	plugins = map[config.Kind]map[string][]string{}
	section, plugin := "", ""
	for line := range strings.Lines(string(b)) {
		switch {
		case strings.HasPrefix(line, "### "):
			section, plugin = "", ""
			if m := tableName.FindStringSubmatch(line); m != nil {
				section = m[1]
			}
		case strings.HasPrefix(line, "#### "):
			plugin = ""
			if m := pluginName.FindStringSubmatch(line); m != nil {
				plugin = m[1]
			}
		}
		m := keyCell.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		switch kind := config.Kind(section); kind {
		case config.KindHost, config.KindLLM, config.KindOutput:
			if plugins[kind] == nil {
				plugins[kind] = map[string][]string{}
			}
			plugins[kind][plugin] = append(plugins[kind][plugin], m[1])
		default:
			core = append(core, strings.TrimPrefix(section+"."+m[1], "."))
		}
	}
	return core, plugins
}

// leafKeys lists the dotted key of every value under t, leaving out the
// tables themselves and the plugin sections.
func leafKeys(t reflect.Type, prefix string) []string {
	var keys []string
	for f := range t.Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("toml"), ",")
		if !f.IsExported() || name == "" || f.Type == reflect.TypeFor[config.Section]() ||
			f.Type == reflect.TypeFor[[]config.Section]() {
			continue
		}
		key := strings.TrimPrefix(prefix+"."+name, ".")
		if f.Type.Kind() == reflect.Struct {
			keys = append(keys, leafKeys(f.Type, key)...)
			continue
		}
		keys = append(keys, key)
	}
	return keys
}

func TestConfigurationGuideMatchesSchema(t *testing.T) {
	t.Parallel()
	core, plugins := guideKeys(t)
	schema := leafKeys(reflect.TypeFor[config.Config](), "")
	for _, key := range core {
		assert.Contains(t, schema, key, "the configuration guide documents %s, which the schema lacks", key)
	}
	for _, key := range schema {
		assert.Contains(t, core, key, "the configuration guide lacks %s", key)
	}
	for _, kind := range []config.Kind{config.KindHost, config.KindLLM, config.KindOutput} {
		for _, name := range config.Names(kind) {
			spec, _ := config.Lookup(kind, name)
			documented := plugins[kind][name]
			for key := range spec.Keys {
				assert.Contains(t, documented, key, "the configuration guide lacks %s %q key %s", kind, name, key)
			}
			for _, key := range documented {
				_, ok := spec.Keys[key]
				assert.True(t, ok || key == kind.Selector(),
					"the configuration guide documents %s %q key %s, which the spec lacks", kind, name, key)
			}
		}
		for name := range plugins[kind] {
			assert.True(t, slices.Contains(config.Names(kind), name),
				"the configuration guide documents %s %q, which is no plugin", kind, name)
		}
	}
}
