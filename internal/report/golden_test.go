package report

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var update = flag.Bool("update", false, "rewrite golden files in testdata")

// assertGolden compares got with testdata/<name>, or rewrites it with -update.
func assertGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", filepath.FromSlash(name))
	if *update {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, got, 0o644))
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(want), string(got))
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
