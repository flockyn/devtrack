package report

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDayView(t *testing.T) {
	v := sampleDay().View()

	assert.Equal(t, []string{"Sprint planning [10:00 - 11:00]", "Sync with infra on DB access [14:00 - 14:30]"}, v.Meetings)
	require.Len(t, v.Tasks, 3)
	assert.Equal(t, "invoice-service", v.Tasks[1].Title, "title falls back to repo")
	assert.Equal(t, TaskView{Title: "search-service", Lines: []string{"Search tuning chat [16:00 - 16:15]"}}, v.Tasks[2])
	assert.Equal(t, "Payment rollout review [15:00 - 15:30]", v.Tasks[0].Lines[3])
	assert.True(t, v.HasItems())
	assert.False(t, Day{}.View().HasItems())
}

func TestDayViewKeepsTheBlockersAndNextStepsOfEarlierVersions(t *testing.T) {
	v := Day{
		Blockers: []Entry{{Text: "VPN down", Time: TimeRange{From: "13:00"}}},
		Next:     []Entry{{Text: "Pair on token refresh", Time: TimeRange{"09:00", "10:00"}}, {Text: "Deploy"}},
	}.View()

	assert.Equal(t, []string{"VPN down [13:00]"}, v.Blockers)
	assert.Equal(t, []string{"Pair on token refresh [09:00 - 10:00]", "Deploy"}, v.Next)
	assert.Equal(t, []string{"VPN down · 13:00"}, v.BlockerLines)
	assert.Equal(t, []string{"Pair on token refresh · 09:00–10:00", "Deploy"}, v.NextLines)
}

func TestTimeRangeString(t *testing.T) {
	assert.Equal(t, "[09:00 - 12:00]", TimeRange{"09:00", "12:00"}.String())
	assert.Equal(t, "[09:00]", TimeRange{From: "09:00"}.String())
	assert.Equal(t, "[12:00]", TimeRange{To: "12:00"}.String())
	assert.Empty(t, TimeRange{}.String())
}

func TestChangeLine(t *testing.T) {
	assert.Equal(t, "web-app#7 opened", changeLine("web-app", Change{Number: 7, State: "opened"}))
	assert.Equal(t, "[web-app#main](https://example.com/b)", changeLine("web-app", Change{Branch: "main", URL: "https://example.com/b"}))
}

func TestSortedByTimeKeepsUntimedLast(t *testing.T) {
	got := sortedByTime([]Entry{{Text: "a"}, {Text: "b", Time: TimeRange{From: "11:00"}}, {Text: "c"}, {Text: "d", Time: TimeRange{From: "09:00"}}})

	assert.Equal(t, []string{"d", "b", "a", "c"}, []string{got[0].Text, got[1].Text, got[2].Text, got[3].Text})
}

// standupDay is Mon 07 Dec 2026 with two tasks, one merged with checks
// passing and one in progress, a meeting, a work entry and a next step.
func standupDay() Day {
	return Day{
		Date:     date(2026, 12, 7),
		Work:     []Entry{{Text: "Reviewed the release notes", Time: TimeRange{From: "13:00"}}},
		Meetings: []Entry{{Text: "Sprint planning", Time: TimeRange{"10:00", "11:00"}}},
		Tasks: []Task{
			{
				Title: "Referral rewards for partners", Repo: "api", Project: "API Gateway", Time: TimeRange{"09:12", "11:40"},
				Changes: []Change{{Number: 474, URL: "https://git.example.com/acme/api/-/merge_requests/474", State: "merged, checks passing"}},
				Lines:   []string{"feat: add rewards for partners", "fix: count each sign-up once"},
			},
			{
				Repo: "checkout", Time: TimeRange{"15:20", "16:45"},
				Changes: []Change{{Branch: "feat/retry", State: "in progress"}},
				Lines:   []string{"wip: retry the payment"},
			},
		},
		Next: []Entry{{Text: "Follow up on the release reviews"}},
	}
}

// sampleDay is a full day with every kind of entry, on Fri 05 Dec 2025.
func sampleDay() Day {
	return Day{
		Date: date(2025, 12, 5),
		Work: []Entry{
			{Text: "Support tokenization testing on staging", Time: TimeRange{"09:00", "12:00"}},
			{Text: "Review onboarding docs"},
		},
		Meetings: []Entry{
			{Text: "Sync with infra on DB access", Time: TimeRange{"14:00", "14:30"}},
			{Text: "Payment rollout review", Time: TimeRange{"15:00", "15:30"}, Project: "payment-service"},
			{Text: "Sprint planning", Time: TimeRange{"10:00", "11:00"}},
			{Text: "Search tuning chat", Time: TimeRange{"16:00", "16:15"}, Project: "search-service"},
		},
		Tasks: []Task{
			{
				Title: "Prepare release for payment tokenization",
				Repo:  "payment-service",
				Changes: []Change{
					{Number: 104, URL: "https://git.example.com/acme/payment-service/-/merge_requests/104", State: "pipeline failed"},
					{Branch: "feature/PAY-2764", URL: "https://git.example.com/acme/payment-service/-/tree/feature/PAY-2764", State: "in progress"},
				},
				Lines: []string{"Add retry for token refresh"},
			},
			{
				Repo: "invoice-service",
				Changes: []Change{
					{Number: 79, URL: "https://github.example.com/acme/invoice-service/pull/79", State: "merged"},
				},
			},
		},
		Blockers: []Entry{{Text: "Waiting for staging database access"}},
		Next:     []Entry{{Text: "Deploy invoice-service to staging"}, {Text: "Pair on token refresh", Time: TimeRange{"09:00", "10:00"}}},
	}
}
