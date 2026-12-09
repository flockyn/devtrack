package pipeline_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/collector"
	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/platform"
	"github.com/flockyn/devtrack/internal/plugin/host"
	"github.com/flockyn/devtrack/internal/report"
	"github.com/flockyn/devtrack/internal/store"
)

// midnight is the time of a task whose events are all at day's midnight.
var midnight = report.TimeRange{From: "00:00"}

func TestBuildDay(t *testing.T) {
	at := func(h int) time.Time { return day.Add(time.Duration(h) * time.Hour) }
	evs := []event.Event{
		{Type: event.Note, Time: at(8), Kind: "work", Text: "Support testing", TimeFrom: "09:00", TimeTo: "12:00"},
		{Type: event.Note, Time: at(8), Kind: "meeting", Text: "Rollout review", Project: "payment-service"},
		{Type: event.Note, Time: at(8), Kind: "blocker", Text: "No DB access"},
		{Type: event.Note, Time: at(8), Kind: "next", Text: "Pair on tokens"},
		{Type: event.Commit, Time: at(9), Repo: "payment-service", Remote: "git@git.example.com:acme/payment-service.git",
			Branch: "feature/PAY-1", SHA: "abc123", Subject: "Add retry for token refresh"},
		{Type: event.Commit, Time: at(10), Repo: "payment-service", Remote: "git@git.example.com:acme/payment-service.git",
			Branch: "feature/PAY-1", SHA: "def456", Subject: "Add retry for token refresh"},
		{Type: event.Push, Time: at(10), Repo: "payment-service", Remote: "git@git.example.com:acme/payment-service.git", Branch: "feature/PAY-1"},
		{Type: event.Commit, Time: at(11), Repo: "web-app", Remote: "https://github.example.com/acme/web-app.git",
			Branch: "fix/login", Subject: "Fix the login redirect"},
	}
	changes := []host.Change{
		{Number: 104, Title: "Tokenization retry", State: "opened", Pipeline: "failed",
			URL:    "https://git.example.com/acme/payment-service/-/merge_requests/104",
			Branch: host.Branch{Remote: "git@git.example.com:acme/payment-service.git", Name: "feature/PAY-1"}},
		{Number: 7, Title: "Docs", State: "merged", URL: "https://git.example.com/acme/payment-service-docs/-/merge_requests/7"},
	}

	got := pipeline.BuildDay(day, evs, changes)

	assert.Equal(t, report.Day{
		Date:     day,
		Work:     []report.Entry{{Text: "Support testing", Time: report.TimeRange{From: "09:00", To: "12:00"}}},
		Meetings: []report.Entry{{Text: "Rollout review", Time: report.TimeRange{From: "08:00"}, Project: "payment-service"}},
		Blockers: []report.Entry{{Text: "No DB access"}},
		Next:     []report.Entry{{Text: "Pair on tokens"}},
		Tasks: []report.Task{
			{Repo: "payment-service", Time: report.TimeRange{From: "09:00", To: "10:00"}, Title: "Tokenization retry", Lines: []string{"Add retry for token refresh"}, Changes: []report.Change{
				{Number: 104, URL: "https://git.example.com/acme/payment-service/-/merge_requests/104", State: "waiting for review, checks failing"},
			}},
			{Repo: "web-app", Time: report.TimeRange{From: "11:00"}, Lines: []string{"Fix the login redirect"}, Changes: []report.Change{
				{Branch: "fix/login", State: "in progress"},
			}},
			{Title: "Docs", Changes: []report.Change{
				{Number: 7, URL: "https://git.example.com/acme/payment-service-docs/-/merge_requests/7", State: "merged"},
			}},
		},
	}, got)
}

func TestBuildDayIgnoresCheckouts(t *testing.T) {
	at := func(h int) time.Time { return day.Add(time.Duration(h) * time.Hour) }
	evs := []event.Event{
		{Type: event.Checkout, Time: at(9), Repo: "app", Remote: "git@git.example.com:acme/app.git", Branch: "feat/x", SHA: "abc123"},
		{Type: event.Commit, Time: at(10), Repo: "app", Remote: "git@git.example.com:acme/app.git",
			Branch: "feat/x", SHA: "def456", Subject: "Add the x"},
		{Type: event.Checkout, Time: at(11), Repo: "app", Remote: "git@git.example.com:acme/app.git", Branch: "main", SHA: "abc123"},
		{Type: event.Checkout, Time: at(12), Repo: "docs", Remote: "git@git.example.com:acme/docs.git", Branch: "main", SHA: "fed321"},
	}

	got := pipeline.BuildDay(day, evs, nil)

	assert.Equal(t, []report.Task{
		{Repo: "app", Time: report.TimeRange{From: "10:00"}, Lines: []string{"Add the x"}, Changes: []report.Change{{Branch: "feat/x", State: "in progress"}}},
	}, got.Tasks)
}

func TestBuildDayPutsAChangeUnderTheRepoItWasLookedUpFor(t *testing.T) {
	remote := "https://git.example.com/old-group/api.git"
	evs := []event.Event{
		{Type: event.Commit, Time: day, Repo: "api", Remote: remote, Branch: "feature/invoice", Subject: "Add invoices"},
		{Type: event.Push, Time: day, Repo: "api", Remote: remote, Branch: "feature/invoice"},
	}
	changes := []host.Change{{
		Number: 474, Title: "Invoices", State: "merged", URL: "https://git.example.com/acme/backend/api/-/merge_requests/474",
		Branch: host.Branch{Remote: remote, Name: "feature/invoice"},
	}}

	got := pipeline.BuildDay(day, evs, changes)

	assert.Equal(t, []report.Task{
		{Repo: "api", Time: midnight, Title: "Invoices", Lines: []string{"Add invoices"}, Changes: []report.Change{
			{Number: 474, URL: "https://git.example.com/acme/backend/api/-/merge_requests/474", State: "merged"},
		}},
	}, got.Tasks)
}

func TestBuildDayMatchesAChangeWithoutARemoteByItsURL(t *testing.T) {
	evs := []event.Event{
		{Type: event.Push, Time: day, Repo: "api", Remote: "git@git.example.com:acme/api.git", Branch: "feature/invoice"},
	}
	changes := []host.Change{{
		Number: 5, Title: "Invoices", State: "opened", URL: "https://git.example.com/acme/api/-/merge_requests/5",
		Branch: host.Branch{Name: "feature/invoice"},
	}}

	got := pipeline.BuildDay(day, evs, changes)

	assert.Equal(t, []report.Task{
		{Repo: "api", Time: midnight, Title: "Invoices", Changes: []report.Change{
			{Number: 5, URL: "https://git.example.com/acme/api/-/merge_requests/5", State: "waiting for review"},
		}},
	}, got.Tasks)
}

func TestBuildDayKeepsAChangeOfARepoWithoutEventsApart(t *testing.T) {
	evs := []event.Event{
		{Type: event.Push, Time: day, Repo: "api", Remote: "git@git.example.com:acme/api.git", Branch: "feature/invoice"},
	}
	changes := []host.Change{{
		Number: 9, Title: "Wiki pages", State: "merged", URL: "https://git.example.com/acme/wiki/-/merge_requests/9",
		Branch: host.Branch{Remote: "git@git.example.com:acme/wiki.git", Name: "docs/pages"},
	}}

	got := pipeline.BuildDay(day, evs, changes)

	assert.Equal(t, []report.Task{
		{Repo: "api", Time: midnight, Changes: []report.Change{{Branch: "feature/invoice", State: "in progress"}}},
		{Title: "Wiki pages", Changes: []report.Change{
			{Number: 9, URL: "https://git.example.com/acme/wiki/-/merge_requests/9", State: "merged"},
		}},
	}, got.Tasks)
}

func TestBuildDayMatchesAChangeWhoseRemoteNoRepoHasByItsURL(t *testing.T) {
	evs := []event.Event{
		{Type: event.Push, Time: day, Repo: "api", Remote: "git@git.example.com:acme/api.git", Branch: "feature/invoice"},
	}
	changes := []host.Change{{
		Number: 6, Title: "Invoices", State: "opened", URL: "https://git.example.com/acme/api/-/merge_requests/6",
		Branch: host.Branch{Remote: "git@git.example.com:acme/old-api.git", Name: "feature/invoice"},
	}}

	got := pipeline.BuildDay(day, evs, changes)

	assert.Equal(t, []report.Task{
		{Repo: "api", Time: midnight, Title: "Invoices", Changes: []report.Change{
			{Number: 6, URL: "https://git.example.com/acme/api/-/merge_requests/6", State: "waiting for review"},
		}},
	}, got.Tasks)
}

func TestBuildDayPutsAChangeUnderTheRepoOfTheFirstEventWithItsRemote(t *testing.T) {
	remote := "https://git.example.com/acme/api.git"
	evs := []event.Event{
		{Type: event.Push, Time: day, Repo: "api", Remote: "https://git.example.com/old/api.git", Branch: "main"},
		{Type: event.Push, Time: day, Repo: "api-hotfix", Remote: remote, Branch: "fix/x"},
		{Type: event.Push, Time: day, Repo: "api", Remote: remote, Branch: "fix/y"},
	}
	changes := []host.Change{{
		Number: 1, Title: "Hotfix", State: "opened", URL: "https://git.example.com/acme/api/-/merge_requests/1",
		Branch: host.Branch{Remote: remote, Name: "fix/x"},
	}}

	got := pipeline.BuildDay(day, evs, changes)

	assert.Equal(t, []report.Task{
		{Repo: "api", Time: midnight, Changes: []report.Change{{Branch: "main", State: "in progress"}, {Branch: "fix/y", State: "in progress"}}},
		{Repo: "api-hotfix", Time: midnight, Title: "Hotfix", Changes: []report.Change{
			{Number: 1, URL: "https://git.example.com/acme/api/-/merge_requests/1", State: "waiting for review"},
		}},
	}, got.Tasks)
}

func TestBuildDayTimesATaskFromItsFirstToItsLastGitEvent(t *testing.T) {
	jakarta, err := time.LoadLocation("Asia/Jakarta")
	require.NoError(t, err)
	monday := time.Date(2026, 12, 7, 0, 0, 0, 0, jakarta)
	utc := func(s string) time.Time {
		at, err := time.Parse(time.RFC3339, s)
		require.NoError(t, err)
		return at
	}
	api, web, ops := "git@git.example.com:acme/api.git", "git@git.example.com:acme/web.git", "git@git.example.com:acme/ops.git"
	evs := []event.Event{
		{Type: event.Commit, Time: utc("2026-12-07T02:12:00Z"), Repo: "api", Remote: api, Branch: "feat/a", Subject: "Add a"},
		{Type: event.Note, Time: utc("2026-12-07T03:00:00Z"), Kind: "work", Text: "Review"},
		{Type: event.Merge, Time: utc("2026-12-07T03:30:00Z"), Repo: "api", Remote: api, Branch: "main"},
		{Type: event.Rewrite, Time: utc("2026-12-07T04:00:00Z"), Repo: "api", Remote: api, Branch: "feat/a"},
		{Type: event.Push, Time: utc("2026-12-07T05:40:00+01:00"), Repo: "api", Remote: api, Branch: "feat/a"},
		{Type: event.Commit, Time: utc("2026-12-07T08:20:00Z"), Repo: "web", Remote: web, Branch: "fix/b", Subject: "Fix b"},
		{Type: event.Commit, Time: utc("2026-12-06T17:30:00Z"), Repo: "ops", Remote: ops, Branch: "main", Subject: "Raise c"},
		{Type: event.Push, Time: utc("2026-12-07T16:50:00Z"), Repo: "ops", Remote: ops, Branch: "main"},
	}

	got := pipeline.BuildDay(monday, evs, nil)

	times := map[string]report.TimeRange{}
	for _, task := range got.Tasks {
		times[task.Repo] = task.Time
	}
	assert.Equal(t, map[string]report.TimeRange{
		"api": {From: "09:12", To: "11:40"}, // several events, in another zone too
		"web": {From: "15:20"},              // one event
		"ops": {From: "00:30", To: "23:50"}, // from just after to just before the zone's midnight
	}, times)
}

func TestBuildDayNamesEachTaskAfterItsProject(t *testing.T) {
	api := "git@git.example.com:acme/api.git"
	evs := []event.Event{
		{Type: event.Push, Time: day, Repo: "api", Remote: api, Branch: "feat/a"},
		{Type: event.Push, Time: day, Repo: "Payments", Remote: "git@git.example.com:acme/pay.git", Branch: "feat/b"},
		{Type: event.Push, Time: day, Repo: "web", Remote: "git@git.example.com:acme/web.git", Branch: "feat/c"},
	}
	changes := []host.Change{{
		Number: 1, Title: "Referral rewards", State: "merged", URL: "https://git.example.com/acme/api/-/merge_requests/1",
		Project: "API Gateway", Branch: host.Branch{Remote: api, Name: "feat/a"},
	}}
	project := func(changes []host.Change) []string {
		var out []string
		for _, item := range pipeline.BuildDay(day, evs, changes).View().Done {
			p, _, _ := strings.Cut(item.Meta, " · ")
			out = append(out, p)
		}
		return out
	}

	assert.Equal(t, []string{"API Gateway", "Payments", "web"}, project(changes), "from the lookup, the alias, the folder")
	assert.Equal(t, []string{"api", "Payments", "web"}, project(nil), "without a lookup")
}

func TestBuildDaySaysEachStatusInPlainWords(t *testing.T) {
	for _, tt := range []struct{ state, pipeline, want string }{
		{"merged", "success", "merged, checks passing"},
		{"opened", "failed", "waiting for review, checks failing"},
		{"open", "failure", "waiting for review, checks failing"},
		{"closed", "", "closed"},
		{"merged", "manual", "merged"},
		{"open", "pending", "waiting for review"},
		{"locked", "running", "locked"},
	} {
		changes := []host.Change{{Number: 1, Title: "Docs", State: tt.state, Pipeline: tt.pipeline, URL: "https://git.example.com/acme/docs/-/merge_requests/1"}}

		got := pipeline.BuildDay(day, nil, changes)

		assert.Equal(t, tt.want, got.Tasks[0].Changes[0].State, "%s, %s", tt.state, tt.pipeline)
	}
}

func TestBuildDayGroupsTheUsersOwnRequestsByRepoOrProject(t *testing.T) {
	api := "git@git.example.com:acme/api.git"
	evs := []event.Event{{Type: event.Push, Time: day, Repo: "api", Remote: api, Branch: "feat/a"}}
	changes := []host.Change{
		{Number: 3, Title: "Release 2.4", State: "opened", URL: "https://git.example.com/acme/api/-/merge_requests/3", Project: "API Gateway",
			Branch: host.Branch{Remote: "https://git.example.com/acme/api.git", Name: "release/2.4"}, Role: host.RoleAuthor},
		{Number: 9, Title: "Partner sign-up", State: "opened", URL: "https://git.example.com/acme/shop/-/merge_requests/9", Project: "Shop",
			Branch: host.Branch{Remote: "https://git.example.com/acme/shop.git", Name: "feat/partners"}, Role: host.RoleReviewer},
	}

	got := pipeline.BuildDay(day, evs, changes)

	assert.Equal(t, []report.Task{
		{Repo: "api", Project: "API Gateway", Title: "Release 2.4", Time: midnight, Changes: []report.Change{
			{Number: 3, URL: "https://git.example.com/acme/api/-/merge_requests/3", State: "waiting for review"},
			{Branch: "feat/a", State: "in progress"},
		}},
		{Project: "Shop", Title: "Partner sign-up", Changes: []report.Change{
			{Number: 9, URL: "https://git.example.com/acme/shop/-/merge_requests/9", State: "reviewed"},
		}},
	}, got.Tasks)
}

func TestBuildDayKeepsAReviewApartFromTheUsersOwnWorkInItsRepo(t *testing.T) {
	api := "git@git.example.com:acme/api.git"
	evs := []event.Event{
		{Type: event.Commit, Time: day, Repo: "api", Remote: api, Branch: "feat/checkout-retry", Subject: "feat: retry checkout"},
	}
	changes := []host.Change{{
		Number: 9, Title: "Colleague's rate limit fix", State: "opened", URL: "https://git.example.com/acme/api/-/merge_requests/9",
		Project: "API Gateway", Branch: host.Branch{Remote: "https://git.example.com/acme/api.git", Name: "fix/rate-limit"},
		Role: host.RoleReviewer, Approved: true,
	}}

	got := pipeline.BuildDay(day, evs, changes)

	assert.Equal(t, []report.Task{
		{Repo: "api", Time: midnight, Lines: []string{"feat: retry checkout"}, Changes: []report.Change{
			{Branch: "feat/checkout-retry", State: "in progress"},
		}},
		{Project: "API Gateway", Title: "Colleague's rate limit fix", Changes: []report.Change{
			{Number: 9, URL: "https://git.example.com/acme/api/-/merge_requests/9", State: "approved"},
		}},
	}, got.Tasks)
}

func TestBuildDayShowsARequestTheUserOnlyReviewedAsReviewed(t *testing.T) {
	for _, tt := range []struct {
		role     string
		approved bool
		want     string
	}{
		{host.RoleReviewer, false, "reviewed"},
		{host.RoleReviewer, true, "approved"},
		{host.RoleAuthor, false, "waiting for review, checks passing"},
		{host.RoleMerger, true, "waiting for review, checks passing"},
	} {
		changes := []host.Change{{
			Number: 1, Title: "Referral rewards", State: "opened", Pipeline: "success", Role: tt.role, Approved: tt.approved,
			URL: "https://git.example.com/acme/api/-/merge_requests/1",
		}}

		got := pipeline.BuildDay(day, nil, changes)

		assert.Equal(t, tt.want, got.Tasks[0].Changes[0].State, "%s, approved %v", tt.role, tt.approved)
	}
}

func TestBuildDayTimesANoteWithoutARangeByWhenItWasAdded(t *testing.T) {
	evs := []event.Event{
		{Type: event.Note, Time: day.Add(14*time.Hour + 5*time.Minute), Kind: "work", Text: "Fix the login form"},
		{Type: event.Note, Time: day.Add(14 * time.Hour), Kind: "meeting", Text: "Planning", TimeFrom: "10:00", TimeTo: "11:00"},
	}

	got := pipeline.BuildDay(day, evs, nil)

	assert.Equal(t, report.TimeRange{From: "14:05"}, got.Work[0].Time, "without a range")
	assert.Equal(t, report.TimeRange{From: "10:00", To: "11:00"}, got.Meetings[0].Time, "with a range")
}

func TestBuildDayTimesBlockersAndNextItemsOnlyByTheirRange(t *testing.T) {
	evs := []event.Event{
		{Type: event.Note, Time: day.Add(9 * time.Hour), Kind: "blocker", Text: "No DB access"},
		{Type: event.Note, Time: day.Add(9 * time.Hour), Kind: "next", Text: "Pair on tokens"},
		{Type: event.Note, Time: day.Add(13 * time.Hour), Kind: "blocker", Text: "VPN down", TimeFrom: "13:00", TimeTo: "14:00"},
		{Type: event.Note, Time: day.Add(15 * time.Hour), Kind: "next", Text: "Demo", TimeFrom: "15:00", TimeTo: "16:00"},
	}

	got := pipeline.BuildDay(day, evs, nil)

	assert.Equal(t, []report.Entry{{Text: "No DB access"}, {Text: "VPN down", Time: report.TimeRange{From: "13:00", To: "14:00"}}}, got.Blockers)
	assert.Equal(t, []report.Entry{{Text: "Pair on tokens"}, {Text: "Demo", Time: report.TimeRange{From: "15:00", To: "16:00"}}}, got.Next)
}

func TestBuildDayTimesANoteInTheDaysZone(t *testing.T) {
	jakarta, err := time.LoadLocation("Asia/Jakarta")
	require.NoError(t, err)
	tuesday := time.Date(2026, 12, 1, 0, 0, 0, 0, jakarta)
	evs := []event.Event{{Type: event.Note, Time: time.Date(2026, 11, 30, 23, 30, 0, 0, time.UTC), Kind: "work", Text: "Early fix"}}

	got := pipeline.BuildDay(tuesday, evs, nil)

	assert.Equal(t, report.TimeRange{From: "06:30"}, got.Work[0].Time)
}

func TestBuildDayTimesACorrectedNoteByWhenItWasFirstAdded(t *testing.T) {
	dir := t.TempDir()
	s := store.New(platform.Paths{Data: filepath.Join(dir, "data"), State: filepath.Join(dir, "state")}, time.UTC)
	note := event.Event{Type: event.Note, Time: day.Add(9*time.Hour + 15*time.Minute), Kind: "work", Text: "Fix the form"}.Sealed()
	changed := event.Event{Kind: "work", Text: "Fix the login form"}
	require.NoError(t, s.Append(t.Context(), note, event.Update(note, changed, day.Add(14*time.Hour))))
	evs, err := s.Day(t.Context(), day)
	require.NoError(t, err)

	got := pipeline.BuildDay(day, evs, nil)

	assert.Equal(t, []report.Entry{{Text: "Fix the login form", Time: report.TimeRange{From: "09:15"}}}, got.Work)
}

func TestBuildDayTimesANoteWhoseRangeWasRemovedByItsOldRangeStart(t *testing.T) {
	dir := t.TempDir()
	s := store.New(platform.Paths{Data: filepath.Join(dir, "data"), State: filepath.Join(dir, "state")}, time.UTC)
	note := collector.Entry{Kind: "work", Text: "Support QA", TimeFrom: "10:00", TimeTo: "12:00"}.Note(day.Add(14 * time.Hour))
	changed := event.Event{Kind: "work", Text: "Support QA"}
	require.NoError(t, s.Append(t.Context(), note, event.Update(note, changed, day.Add(15*time.Hour))))
	evs, err := s.Day(t.Context(), day)
	require.NoError(t, err)

	got := pipeline.BuildDay(day, evs, nil)

	assert.Equal(t, []report.Entry{{Text: "Support QA", Time: report.TimeRange{From: "10:00"}}}, got.Work)
}
