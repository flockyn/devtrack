package n8n_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/webhook"
	"github.com/flockyn/devtrack/test/fixtures"
)

// githubSecret is the repo webhook's secret in the tests.
const githubSecret = "hub-s3cret"

// githubPost is the Config node's output for a GitHub delivery of event with
// body, signed with sig in X-Hub-Signature-256 unless sig is empty.
func githubPost(event, body, sig string) codeRun {
	headers := map[string]any{"content-type": "application/json", "x-github-event": event}
	if sig != "" {
		headers["x-hub-signature-256"] = sig
	}
	return codeRun{
		Items:  []map[string]any{{"headers": headers, "config": config("")}},
		Binary: []map[string][]byte{{"data": []byte(body)}},
	}
}

// commit is a commit of a push event with message that adds and changes files.
func commit(message string, added, modified []string) map[string]any {
	return map[string]any{"message": message, "added": added, "modified": modified, "removed": []string{}}
}

// push is GitHub's push event of the fixture, to ref of a repo whose default
// branch is main, with commits in place of the fixture's.
func push(t *testing.T, ref string, commits ...map[string]any) string {
	t.Helper()
	var event map[string]any
	require.NoError(t, json.Unmarshal(fixtures.GitHub(t, "push.json"), &event))
	event["ref"], event["commits"] = ref, commits
	b, err := json.Marshal(event)
	require.NoError(t, err)
	return string(b)
}

func TestGitHubSignatureIsChecked(t *testing.T) {
	t.Parallel()
	w := load(t, githubFile)
	body := push(t, "refs/heads/main")
	cases := []struct {
		name   string
		in     codeRun
		status float64
	}{
		{"valid", githubPost("push", body, webhook.Sign(githubSecret, []byte(body))), 200},
		{"wrong", githubPost("push", body, webhook.Sign("other", []byte(body))), 401},
		{"devtrack's secret", githubPost("push", body, webhook.Sign(secret, []byte(body))), 401},
		{"changed body", githubPost("push", body+" ", webhook.Sign(githubSecret, []byte(body))), 401},
		{"missing", githubPost("push", body, ""), 401},
		{"empty secret", func() codeRun {
			in := githubPost("push", body, webhook.Sign("", []byte(body)))
			in.Items[0]["config"] = map[string]any{"githubSecret": ""}
			return in
		}(), 401},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			res := runCode(t, w, "Check GitHub signature", c.in)
			require.Len(t, res.Out, 1)
			assert.Equal(t, c.status, res.Out[0]["status"])
		})
	}
}

// daysPushed runs a signed delivery of event with body through the GitHub
// workflow's signature check and Days pushed, and returns the days it runs.
func daysPushed(t *testing.T, event, body string) []string {
	t.Helper()
	w := load(t, githubFile)
	checked := runCode(t, w, "Check GitHub signature", githubPost(event, body, webhook.Sign(githubSecret, []byte(body))))
	require.Len(t, checked.Out, 1)
	require.Equal(t, float64(200), checked.Out[0]["status"])
	days := []string{}
	for _, out := range runCode(t, w, "Days pushed", codeRun{Items: checked.Out}).Out {
		days = append(days, out["request"].(map[string]any)["day"].(string))
	}
	return days
}

func TestGitHubPushRunsTheDaysItsEventCommitsChanged(t *testing.T) {
	t.Parallel()
	body := push(t, "refs/heads/main",
		commit("chore: events through 2026-12-02",
			[]string{"events/2026/12/02.jsonl", "events/2026/12/02.changes.json", ".devtrack/report.toml"},
			[]string{"events/2026/12/01.jsonl"}),
		commit("chore: events through 2026-12-02", nil, []string{"events/2026/12/02.jsonl"}),
	)
	assert.Equal(t, []string{"2026-12-01", "2026-12-02"}, daysPushed(t, "push", body), "both days, oldest first")
}

func TestGitHubRunsTheDaysOfGitHubsPushPayload(t *testing.T) {
	t.Parallel()
	body := string(fixtures.GitHub(t, "push.json"))
	assert.Equal(t, []string{"2026-12-01", "2026-12-02"}, daysPushed(t, "push", body), "the events commit's days, not the docs commit's")
}

func TestGitHubRunsNothingWithoutAnEventsCommitOfTheDefaultBranch(t *testing.T) {
	t.Parallel()
	events := commit("chore: events through 2026-12-01", nil, []string{"events/2026/12/01.jsonl"})
	cases := map[string]struct{ event, body string }{
		"docs commits": {"push", push(t, "refs/heads/main",
			commit("docs: 2026-12-01", nil, []string{"logs/2026/2026_W49_Nov_30-Dec_04.md", "events/2026/12/01.generated.md"}),
			commit("docs: 2026-12-01", nil, []string{"events/2026/12/01.jsonl"}))},
		"remote notes": {"push", push(t, "refs/heads/main",
			commit("chore: remote note for 2026-12-01", []string{"events/2026/12/01.remote.jsonl"}, nil))},
		"other paths": {"push", push(t, "refs/heads/main",
			commit("chore: events through 2026-12-01", []string{"events/2026/12/01.remote.jsonl", "events/2026/12/01.changes.json", "notes/2026/12/01.jsonl"}, nil))},
		"removed only": {"push", push(t, "refs/heads/main",
			map[string]any{"message": "chore: events through 2026-12-01", "added": []string{}, "modified": []string{}, "removed": []string{"events/2026/12/01.jsonl"}})},
		"other branch": {"push", push(t, "refs/heads/backup", events)},
		"a tag":        {"push", push(t, "refs/tags/main", events)},
		"no commits":   {"push", push(t, "refs/heads/main")},
		"impossible dates": {"push", push(t, "refs/heads/main",
			commit("chore: events through 2026-12-01", []string{"events/2026/13/45.jsonl"}, []string{"events/2026/02/30.jsonl"}))},
		"ping": {"ping", `{"zen":"Keep it logically awesome.","hook_id":1}`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Empty(t, daysPushed(t, c.event, c.body))
		})
	}
}

func TestGitHubRunsNothingForARefusedDelivery(t *testing.T) {
	t.Parallel()
	w := load(t, githubFile)
	body := push(t, "refs/heads/main", commit("chore: events through 2026-12-01", nil, []string{"events/2026/12/01.jsonl"}))
	checked := runCode(t, w, "Check GitHub signature", githubPost("push", body, webhook.Sign("other", []byte(body))))
	assert.Empty(t, runCode(t, w, "Days pushed", codeRun{Items: checked.Out}).Out)
}

func TestGitHubRunsEachDayThroughTheDailyWebhook(t *testing.T) {
	t.Parallel()
	w := load(t, githubFile)
	hook, path := w.webhook(t, http.MethodPost)
	assert.Equal(t, "devtrack/github", path)
	assert.Equal(t, []string{"Config"}, w.next(hook.Name, 0))
	assert.Equal(t, []string{"Check GitHub signature"}, w.next("Config", 0))
	assert.Equal(t, []string{"Answer"}, w.next("Check GitHub signature", 0))
	assert.Equal(t, []string{"Days pushed"}, w.next("Answer", 0))
	assert.Equal(t, []string{"Each day"}, w.next("Days pushed", 0))

	each := w.node(t, "Each day")
	assert.Equal(t, "n8n-nodes-base.splitInBatches", each.Type)
	assert.Equal(t, float64(1), each.Parameters["batchSize"], "one day at a time")
	assert.Empty(t, w.next("Each day", 0), "nothing after the last day")
	assert.Equal(t, []string{"Sign request"}, w.next("Each day", 1))
	assert.Equal(t, []string{"Run the daily summary"}, w.next("Sign request", 0))
	assertSignedPost(t, w.node(t, "Run the daily summary"))
	assert.Equal(t, []string{"Let the day finish"}, w.next("Run the daily summary", 0))
	assert.Equal(t, "n8n-nodes-base.wait", w.node(t, "Let the day finish").Type)
	assert.Equal(t, []string{"Each day"}, w.next("Let the day finish", 0))
}

func TestGitHubGoesOnToTheNextDayWhenARunFails(t *testing.T) {
	t.Parallel()
	run := load(t, githubFile).node(t, "Run the daily summary")
	assert.True(t, run.RetryOnFail, "retries a failed POST")
	assert.Equal(t, float64(3), run.MaxTries)
	assert.Equal(t, "continueRegularOutput", run.OnError, "the loop takes the next day")
}

func TestGitHubPostsASignedRunOfThePushedDay(t *testing.T) {
	t.Parallel()
	w := load(t, githubFile)
	out := signRequest(t, w, map[string]any{"request": map[string]any{"day": "2026-12-01"}}, "2026-12-02T03:00:00Z")
	body, _ := out["body"].(string)
	assert.Equal(t, `{"v":1,"day":"2026-12-01"}`, body)
	assert.Equal(t, "https://n8n.example.com/webhook/devtrack/daily", out["url"])

	check := runCode(t, load(t, dailyFile), "Check signature", signedPost(body, out["signature"].(string)))
	require.Equal(t, float64(200), check.Out[0]["status"], "the daily workflow accepts it")
}

func TestFallbackSkipsADayThePushReported(t *testing.T) {
	t.Parallel()
	daily := load(t, dailyFile)
	out := signRequest(t, load(t, githubFile), map[string]any{"request": map[string]any{"day": "2026-12-01"}}, "2026-12-01T11:00:00Z")
	check := runCode(t, daily, "Check signature", signedPost(out["body"].(string), out["signature"].(string)))
	require.Equal(t, float64(200), check.Out[0]["status"])

	run := onceADay(t, daily, check.Out[0]["payload"].(map[string]any), map[string]any{})
	require.Len(t, run.Out, 1, "the push runs the day")
	fallback := map[string]any{"v": 1, "day": "2026-12-01", "fallback": true}
	assert.Empty(t, onceADay(t, daily, fallback, run.StaticData).Out, "no fallback after the push")
}
