package pipeline_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/flockyn/devtrack/internal/event"
	"github.com/flockyn/devtrack/internal/pipeline"
	"github.com/flockyn/devtrack/internal/plugin/host"
	"github.com/flockyn/devtrack/internal/report"
)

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
			URL: "https://git.example.com/acme/payment-service/-/merge_requests/104"},
		{Number: 7, Title: "Docs", State: "merged", URL: "https://git.example.com/acme/payment-service-docs/-/merge_requests/7"},
	}

	got := pipeline.BuildDay(day, evs, changes)

	assert.Equal(t, report.Day{
		Date:     day,
		Work:     []report.Entry{{Text: "Support testing", Time: report.TimeRange{From: "09:00", To: "12:00"}}},
		Meetings: []report.Entry{{Text: "Rollout review", Project: "payment-service"}},
		Blockers: []report.Entry{{Text: "No DB access"}},
		Next:     []report.Entry{{Text: "Pair on tokens"}},
		Tasks: []report.Task{
			{Repo: "payment-service", Lines: []string{"Tokenization retry", "Add retry for token refresh"}, Changes: []report.Change{
				{Number: 104, URL: "https://git.example.com/acme/payment-service/-/merge_requests/104", State: "opened, checks failed"},
			}},
			{Repo: "web-app", Lines: []string{"Fix the login redirect"}, Changes: []report.Change{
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
		{Repo: "app", Lines: []string{"Add the x"}, Changes: []report.Change{{Branch: "feat/x", State: "in progress"}}},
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
		{Repo: "api", Lines: []string{"Invoices", "Add invoices"}, Changes: []report.Change{
			{Number: 474, URL: "https://git.example.com/acme/backend/api/-/merge_requests/474", State: "merged"},
		}},
	}, got.Tasks)
}

func TestBuildDayMatchesAChangeWithoutARemoteByItsURL(t *testing.T) {
	evs := []event.Event{
		{Type: event.Push, Time: day, Repo: "api", Remote: "git@git.example.com:acme/api.git", Branch: "feature/invoice"},
	}
	changes := []host.Change{{Number: 5, Title: "Invoices", State: "opened", URL: "https://git.example.com/acme/api/-/merge_requests/5"}}

	got := pipeline.BuildDay(day, evs, changes)

	assert.Equal(t, []report.Task{
		{Repo: "api", Lines: []string{"Invoices"}, Changes: []report.Change{
			{Number: 5, URL: "https://git.example.com/acme/api/-/merge_requests/5", State: "opened"},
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
		{Repo: "api", Changes: []report.Change{{Branch: "feature/invoice", State: "in progress"}}},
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
		{Repo: "api", Lines: []string{"Invoices"}, Changes: []report.Change{
			{Number: 6, URL: "https://git.example.com/acme/api/-/merge_requests/6", State: "opened"},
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
		{Repo: "api", Changes: []report.Change{{Branch: "main", State: "in progress"}, {Branch: "fix/y", State: "in progress"}}},
		{Repo: "api-hotfix", Lines: []string{"Hotfix"}, Changes: []report.Change{
			{Number: 1, URL: "https://git.example.com/acme/api/-/merge_requests/1", State: "opened"},
		}},
	}, got.Tasks)
}
