package tui

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
)

func TestReportLineIsTheLineTheEntryCameFrom(t *testing.T) {
	report := "## Tuesday - Dec_01\n\n**✅ Done**\n\n- **Review backlog** · app\n- **app** · main\n" +
		"    - Fix login\n\n**🚧 Blockers**\n\n- Waiting for VPN access\n"
	lines := strings.Split(report, "\n")
	tests := []struct {
		name string
		e    event.Event
		want int
	}{
		{"note", event.Event{Type: event.Note, Kind: "work", Text: "Review backlog"}, 4},
		{"commit", event.Event{Type: event.Commit, Repo: "app", Subject: "Fix login"}, 6},
		{"blocker", event.Event{Type: event.Note, Kind: "blocker", Text: "Waiting for VPN access"}, 10},
		{"not in the report", event.Event{Type: event.Note, Kind: "work", Text: "Lunch"}, -1},
		{"no text", event.Event{Type: event.Push, Repo: "app"}, -1},
		{"not a heading", event.Event{Type: event.Note, Kind: "work", Text: "Tuesday"}, -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, reportLine(lines, tt.e))
		})
	}
}

// reportRow returns the line of view that has want in its report column.
func reportRow(t *testing.T, view, want string) string {
	t.Helper()
	for _, l := range strings.Split(view, "\n") {
		if strings.Contains(l, want) {
			return l
		}
	}
	require.Failf(t, "no line", "%q in\n%s", want, view)
	return ""
}

func TestPOpensThePreviewBesideTheListOnAWideTerminal(t *testing.T) {
	m := press(t, sized(t, newModel(t, twoEntries()), 120), key("p"))
	view := m.View()

	assert.True(t, strings.HasPrefix(line(view, 0), "devtrack › Today › Preview "))
	assert.Regexp(t, `^▌ 08:00 +● work +Review backlog +│ +## Tuesday - Dec_01`, line(view, 4))
	assert.NotContains(t, view, "manual", "the list drops the source column")
	assert.Contains(t, reportRow(t, view, "- Review backlog"), "│ ▌ - Review backlog")
	assert.Equal(t, []string{"↑↓ select  r run daily  p esc close  q quit"}, lastLines(view, 1))

	view = press(t, m, key("down")).View()
	assert.Contains(t, reportRow(t, view, "- Fix login"), "│ ▌ - Fix login (app, main)")
	assert.Contains(t, reportRow(t, view, "- Review backlog"), "│   - Review backlog")
}

func TestThePreviewTakesTheWholeWidthBelow100Columns(t *testing.T) {
	view := press(t, sized(t, newModel(t, twoEntries()), 99), key("p")).View()

	assert.NotContains(t, view, "08:00")
	assert.Contains(t, view, "\n▌ - Review backlog\n")
	assert.Contains(t, view, "\n  ## Tuesday - Dec_01\n")
}

func TestPAndEscCloseThePreviewAndRRunsTheDay(t *testing.T) {
	m := press(t, sized(t, newModel(t, twoEntries()), 120), key("p"))
	for _, k := range []string{"p", "esc"} {
		assert.NotContains(t, press(t, m, key(k)).View(), "## Tuesday", k)
	}

	f := twoEntries()
	m = press(t, sized(t, newModel(t, f), 120), key("p"), key("r"))
	assert.Equal(t, []string{"2026-12-01"}, f.ran)
	assert.Contains(t, m.View(), "collect: 1 events")
}
