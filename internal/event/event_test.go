package event

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/test/fixtures"
)

var jakarta = time.FixedZone("WIB", 7*60*60)

func commit() Event {
	return Event{
		Type: Commit, Time: time.Date(2026, 12, 1, 9, 30, 0, 0, jakarta),
		Repo: "app", Remote: "https://example.com/team/app.git", Branch: "main",
		SHA: "0123456789abcdef0123456789abcdef01234567", Subject: "Fix login",
		Author: "dev@example.com",
	}.Sealed()
}

func note() Event {
	return Event{
		Type: Note, Time: time.Date(2026, 12, 1, 10, 0, 0, 0, jakarta),
		Kind: "meeting", Text: "Planning", TimeFrom: "10:00", TimeTo: "11:00",
	}.Sealed()
}

func TestComputeIDIsDeterministic(t *testing.T) {
	a, b := commit(), commit()
	assert.Equal(t, a.ID, b.ID)
	assert.Len(t, a.ID, idLen)
	assert.Regexp(t, `^[0-9a-f]{16}$`, a.ID)
}

func TestComputeIDIgnoresZoneOfSameInstant(t *testing.T) {
	a := commit()
	b := a
	b.Time = a.Time.UTC()
	assert.Equal(t, a.ComputeID(), b.ComputeID())
}

func TestComputeIDChangesWithKeyFields(t *testing.T) {
	base := commit()
	changes := map[string]func(*Event){
		"type":   func(e *Event) { e.Type = Push },
		"repo":   func(e *Event) { e.Repo = "other" },
		"sha":    func(e *Event) { e.SHA = "fedcba" },
		"ref":    func(e *Event) { e.Ref = "refs/heads/main" },
		"target": func(e *Event) { e.Target = "abc" },
		"kind":   func(e *Event) { e.Kind = "work" },
		"text":   func(e *Event) { e.Text = "x" },
		"time":   func(e *Event) { e.Time = e.Time.Add(time.Nanosecond) },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			e := base
			change(&e)
			assert.NotEqual(t, base.ID, e.ComputeID())
		})
	}
}

func TestComputeIDIgnoresDescriptiveFields(t *testing.T) {
	base := commit()
	e := base
	e.Subject, e.Branch, e.Author, e.Remote, e.Device = "other", "dev", "x@example.com", "", "laptop"
	assert.Equal(t, base.ID, e.ComputeID())
}

func TestComputeIDOfCheckoutDependsOnBranch(t *testing.T) {
	a := commit()
	a.Type = Checkout
	b := a
	b.Branch = "feat"
	assert.NotEqual(t, a.ComputeID(), b.ComputeID())
}

func TestComputeIDOfOtherTypesIsStable(t *testing.T) {
	tests := map[Type]string{
		Commit: "8f472421f9dc2615", Merge: "44dbf0fce38a7aad", Rewrite: "cc8ebdc14eb5f8cd",
		Push: "aba3124ce41ade26", Note: "cebcb5223dcef775",
		NoteRemoved: "be29d5352f8d7d28", NoteUpdated: "a3bef069d022c015",
	}
	for typ, want := range tests {
		t.Run(string(typ), func(t *testing.T) {
			e := commit()
			e.Type, e.Kind, e.Text, e.Target = typ, "work", "Planning", "abc"
			for _, branch := range []string{"main", "feat"} {
				e.Branch = branch
				assert.Equal(t, want, e.ComputeID(), branch)
			}
		})
	}
}

func TestComputeIDSeparatesFields(t *testing.T) {
	a := Event{Type: Commit, Repo: "ab", SHA: "c", Time: time.Unix(0, 0)}
	b := Event{Type: Commit, Repo: "a", SHA: "bc", Time: time.Unix(0, 0)}
	assert.NotEqual(t, a.ComputeID(), b.ComputeID())
}

func TestSealedOverwritesID(t *testing.T) {
	e := commit()
	e.ID, e.V = "bogus", 0
	sealed := e.Sealed()
	assert.Equal(t, Version, sealed.V)
	assert.Equal(t, e.ComputeID(), sealed.ID)
}

func TestJSONEncoding(t *testing.T) {
	b, err := json.Marshal(note())
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"v": 1, "id": "`+note().ID+`", "type": "note",
		"time": "2026-12-01T10:00:00+07:00",
		"kind": "meeting", "text": "Planning", "time_from": "10:00", "time_to": "11:00"
	}`, string(b))
}

func TestJSONRoundTripKeepsZone(t *testing.T) {
	want := Remove(note(), time.Date(2026, 12, 2, 8, 0, 0, 0, jakarta))
	b, err := json.Marshal(want)
	require.NoError(t, err)
	var got Event
	require.NoError(t, json.Unmarshal(b, &got))
	assert.True(t, want.Time.Equal(got.Time))
	_, offset := got.Time.Zone()
	assert.Equal(t, 7*60*60, offset)
	assert.Equal(t, want.ID, got.ComputeID())
	assert.Contains(t, string(b), `"target_time":"2026-12-01T10:00:00+07:00"`)
}

func TestTypeKnown(t *testing.T) {
	for _, typ := range []Type{Commit, Checkout, Merge, Rewrite, Push, Note, NoteRemoved, NoteUpdated} {
		assert.True(t, typ.Known(), typ)
	}
	assert.False(t, Type("deploy").Known())
	assert.False(t, Type("").Known())
}

func TestTypeIsCorrection(t *testing.T) {
	assert.True(t, NoteRemoved.IsCorrection())
	assert.True(t, NoteUpdated.IsCorrection())
	assert.False(t, Note.IsCorrection())
	assert.False(t, Commit.IsCorrection())
}

func TestValidate(t *testing.T) {
	at := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		edit func(Event) Event
		want error
	}{
		{"commit ok", func(Event) Event { return commit() }, nil},
		{"note ok", func(e Event) Event { return e }, nil},
		{"remove ok", func(e Event) Event { return Remove(e, at) }, nil},
		{"update ok", func(e Event) Event { return Update(e, e, at) }, nil},
		{"wrong version", func(e Event) Event { e.V = 0; return e }, ErrWrongVersion},
		{"newer version", func(e Event) Event { e.V = 2; return e }, ErrNewerVersion},
		{"unknown type", func(e Event) Event { e.Type = "deploy"; return e }, ErrUnknownType},
		{"no id", func(e Event) Event { e.ID = ""; return e }, ErrNoID},
		{"no time", func(e Event) Event { e.Time = time.Time{}; return e }, ErrNoTime},
		{"note no text", func(e Event) Event { e.Text = ""; return e }, ErrNoText},
		{"update no text", func(e Event) Event { e.Text = ""; return Update(e, e, at) }, ErrNoText},
		{"no target", func(e Event) Event { r := Remove(e, at); r.Target = ""; return r }, ErrNoTarget},
		{"no target time", func(e Event) Event { r := Remove(e, at); r.TargetTime = time.Time{}; return r }, ErrNoTargetTime},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.edit(note()).Validate()
			if tt.want == nil {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, tt.want)
		})
	}
}

func TestFileTime(t *testing.T) {
	n := note()
	at := n.Time.AddDate(0, 0, 3)
	assert.Equal(t, n.Time, n.FileTime())
	assert.Equal(t, n.Time, Remove(n, at).FileTime())
	assert.Equal(t, n.Time, Update(n, n, at).FileTime())
}

func TestRemove(t *testing.T) {
	n := note()
	at := n.Time.Add(time.Hour)
	r := Remove(n, at)
	assert.Equal(t, NoteRemoved, r.Type)
	assert.Equal(t, n.ID, r.Target)
	assert.Equal(t, at, r.Time)
	assert.Equal(t, r.ComputeID(), r.ID)
	assert.NotEqual(t, n.ID, r.ID)
}

func TestUpdate(t *testing.T) {
	n := note()
	changed := Event{Kind: "work", Text: "Review", TimeFrom: "13:00", TimeTo: "14:00", Project: "app", Repo: "ignored"}
	u := Update(n, changed, n.Time.Add(time.Hour))
	assert.Equal(t, NoteUpdated, u.Type)
	assert.Equal(t, n.ID, u.Target)
	assert.Equal(t, "Review", u.Text)
	assert.Equal(t, "app", u.Project)
	assert.Empty(t, u.Repo)
}

func TestApply(t *testing.T) {
	n := note()
	at := n.Time.Add(time.Hour)

	got, keep, err := n.Apply(Remove(n, at))
	require.NoError(t, err)
	assert.False(t, keep)
	assert.Zero(t, got)

	changed := Event{Kind: "work", Text: "Review", Project: "app"}
	got, keep, err = n.Apply(Update(n, changed, at))
	require.NoError(t, err)
	assert.True(t, keep)
	assert.Equal(t, n.ID, got.ID)
	assert.Equal(t, n.Time, got.Time)
	assert.Equal(t, "Review", got.Text)
	assert.Equal(t, "work", got.Kind)
	assert.Empty(t, got.TimeFrom)

	got, keep, err = n.Apply(commit())
	require.ErrorIs(t, err, ErrNotCorrection)
	assert.True(t, keep)
	assert.Equal(t, n, got)
}

func TestDescribe(t *testing.T) {
	tests := []struct {
		e    Event
		want string
	}{
		{Event{Type: Note, Text: "Plan"}, "Plan"},
		{Event{Type: Note, Text: "Plan", Project: "app"}, "Plan #app"},
		{Event{Type: Commit, Repo: "app", Subject: "Fix"}, "app: Fix"},
		{Event{Type: Commit, Subject: "Fix"}, "Fix"},
		{Event{Type: Checkout, Repo: "app", Branch: "main"}, "app main"},
		{Event{Type: Rewrite}, ""},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, tt.e.Describe())
	}
}

func TestWhenAndLabel(t *testing.T) {
	at := time.Date(2026, 12, 1, 2, 5, 0, 0, time.UTC)
	assert.Equal(t, "09:05", Event{Type: Commit, Time: at}.When(jakarta))
	assert.Equal(t, "09:00-10:00", Event{Type: Note, Time: at, TimeFrom: "09:00", TimeTo: "10:00"}.When(jakarta))
	assert.Equal(t, "commit", Event{Type: Commit, Kind: "ignored"}.Label())
	assert.Equal(t, "blocker", Event{Type: Note, Kind: "blocker"}.Label())
}

func TestVersion1FixtureKeepsItsShapeAndIDs(t *testing.T) {
	for line := range strings.Lines(string(fixtures.V1(t, "events.jsonl"))) {
		line = strings.TrimSuffix(line, "\n")
		var e Event
		require.NoError(t, json.Unmarshal([]byte(line), &e), line)
		require.NoError(t, e.Validate(), line)
		assert.Equal(t, e.ID, e.ComputeID(), line)
		b, err := json.Marshal(e)
		require.NoError(t, err)
		assert.Equal(t, line, string(b))
	}
}
