package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/event"
)

func TestAOpensTheFormAndEnterSavesTheEntry(t *testing.T) {
	f := &fake{days: map[string][]event.Event{}}
	m := press(t, newModel(t, f), key("a"))
	require.Contains(t, m.View(), "Kind")
	require.Contains(t, m.View(), "2026-12-01", "the date starts on the day shown")

	m = typeText(t, m, "Review backlog")
	m = typeText(t, press(t, m, key("tab")), "09:00-10:30")
	m = typeText(t, press(t, m, key("tab")), "app")
	m = press(t, m, key("enter"))

	assert.Equal(t, []string{"2026-12-01 work|Review backlog|09:00-10:30|app"}, f.saved)
	assert.Contains(t, m.View(), "Added.")
	assert.Contains(t, m.View(), "Review backlog", "the day is read again")
	assert.NotContains(t, m.View(), "Kind")
}

func TestFormEscCancels(t *testing.T) {
	f := &fake{days: map[string][]event.Event{}}
	m := typeText(t, press(t, newModel(t, f), key("a")), "Draft")

	m = press(t, m, key("esc"))

	assert.Empty(t, f.saved)
	assert.NotContains(t, m.View(), "Kind")
}
