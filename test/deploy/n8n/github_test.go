package n8n_test

import (
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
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

// pushedItems runs a signed delivery of event with body through the GitHub
// workflow's signature check and Days pushed, and returns the items it loops over.
func pushedItems(t *testing.T, event, body string) []map[string]any {
	t.Helper()
	w := load(t, githubFile)
	checked := runCode(t, w, "Check GitHub signature", githubPost(event, body, webhook.Sign(githubSecret, []byte(body))))
	require.Len(t, checked.Out, 1)
	require.Equal(t, float64(200), checked.Out[0]["status"])
	return runCode(t, w, "Days pushed", codeRun{Items: checked.Out}).Out
}

// daysPushed returns the days a delivery of event with body runs, as
// pushedItems does.
func daysPushed(t *testing.T, event, body string) []string {
	t.Helper()
	days := []string{}
	for _, out := range pushedItems(t, event, body) {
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

func TestGitHubPushRunsTheDayAnEmptyEventsCommitNames(t *testing.T) {
	t.Parallel()
	body := push(t, "refs/heads/main", commit("chore: events through 2026-12-03", nil, nil))
	assert.Equal(t, []string{"2026-12-03"}, daysPushed(t, "push", body))
}

func TestGitHubPushRunsTheDayAnEventsCommitWithABodyNames(t *testing.T) {
	t.Parallel()
	body := push(t, "refs/heads/main", commit("chore: events through 2026-12-03\n\nCo-Authored-By: A <a@example.com>\n", nil, nil))
	assert.Equal(t, []string{"2026-12-03"}, daysPushed(t, "push", body))
}

func TestGitHubPushRunsTheNamedDayAndTheChangedDaysOnceEachOldestFirst(t *testing.T) {
	t.Parallel()
	body := push(t, "refs/heads/main",
		commit("chore: events through 2026-12-02", []string{"events/2026/12/02.jsonl"}, nil),
		commit("chore: events through 2026-12-01", nil, nil),
		commit("chore: events through 2026-12-02", nil, nil),
	)
	assert.Equal(t, []string{"2026-12-01", "2026-12-02"}, daysPushed(t, "push", body))
}

func TestGitHubPushRunsOnlyTheNamedDayOfAnEventsCommitWithoutDayFiles(t *testing.T) {
	t.Parallel()
	cases := map[string]map[string]any{
		"other paths":      commit("chore: events through 2026-12-01", []string{"events/2026/12/03.remote.jsonl", "events/2026/12/03.changes.json", "notes/2026/12/03.jsonl"}, nil),
		"removed only":     {"message": "chore: events through 2026-12-01", "added": []string{}, "modified": []string{}, "removed": []string{"events/2026/12/03.jsonl"}},
		"impossible dates": commit("chore: events through 2026-12-01", []string{"events/2026/13/45.jsonl"}, []string{"events/2026/02/30.jsonl"}),
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, []string{"2026-12-01"}, daysPushed(t, "push", push(t, "refs/heads/main", c)))
		})
	}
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
		"other branch": {"push", push(t, "refs/heads/backup", events)},
		"a tag":        {"push", push(t, "refs/tags/main", events)},
		"no commits":   {"push", push(t, "refs/heads/main")},
		"impossible dates": {"push", push(t, "refs/heads/main",
			commit("chore: events through 2026-02-30", []string{"events/2026/13/45.jsonl"}, []string{"events/2026/02/30.jsonl"}))},
		"a message with more than the day": {"push", push(t, "refs/heads/main",
			commit("chore: events through 2026-12-01 and more", nil, nil),
			commit("chore: events through 2026-12-1", nil, nil))},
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

// setFields returns the output of the Edit Fields node n for item.
func setFields(t *testing.T, n node, item map[string]any) map[string]any {
	t.Helper()
	require.Equal(t, "n8n-nodes-base.set", n.Type, n.Name)
	out := map[string]any{}
	if n.Parameters["includeOtherFields"] == true {
		maps.Copy(out, item)
	}
	for _, a := range n.Parameters["assignments"].(map[string]any)["assignments"].([]any) {
		a := a.(map[string]any)
		v := a["value"]
		if s, ok := v.(string); ok && strings.HasPrefix(s, "=") {
			v = evalExpr(t, s, item, nil)
		}
		path := strings.Split(a["name"].(string), ".")
		m := out
		for _, k := range path[:len(path)-1] {
			if _, ok := m[k].(map[string]any); !ok {
				m[k] = map[string]any{}
			}
			m = m[k].(map[string]any)
		}
		m[path[len(path)-1]] = v
	}
	return out
}

// pushLoop runs the GitHub workflow's loop from Each day over items and returns
// what the days' runs did, in order. A run the loop doesn't wait for is run
// after the loop, as it would end later.
func pushLoop(t *testing.T, w workflow, items []map[string]any, run func(item map[string]any) (string, error)) []string {
	t.Helper()
	var log []string
	var later []map[string]any
	daily := load(t, dailyFile).Name
	each := w.node(t, "Each day")
	require.Equal(t, "n8n-nodes-base.splitInBatches", each.Type)
	require.Equal(t, float64(1), each.Parameters["batchSize"], "one day at a time")
	for _, item := range items {
		name := w.next(each.Name, 1)
		for len(name) == 1 && name[0] != each.Name {
			n := w.node(t, name[0])
			switch n.Type {
			case "n8n-nodes-base.code":
				res := runCode(t, w, n.Name, codeRun{Items: []map[string]any{item}, Nodes: withConfig("")})
				require.Len(t, res.Out, 1, n.Name)
				item = res.Out[0]
			case "n8n-nodes-base.set":
				item = setFields(t, n, item)
			case "n8n-nodes-base.executeWorkflow":
				ref, _ := n.Parameters["workflowId"].(map[string]any)
				require.Equal(t, daily, ref["cachedResultName"], n.Name)
				log = append(log, "start "+bodyDay(t, item))
				if opts, _ := n.Parameters["options"].(map[string]any); opts["waitForSubWorkflow"] != true {
					later = append(later, item)
					break
				}
				done := ran(run(item))
				log = append(log, done)
				if strings.HasPrefix(done, "failed ") && n.OnError != "continueRegularOutput" {
					return log
				}
			default:
				require.Failf(t, "unknown node type", "%s: %s", n.Name, n.Type)
			}
			name = w.next(n.Name, 0)
		}
		require.Equal(t, []string{each.Name}, name, "the loop goes back to Each day")
	}
	assert.Empty(t, w.next(each.Name, 0), "nothing after the last day")
	for _, item := range later {
		log = append(log, ran(run(item)))
	}
	return log
}

// bodyDay returns the day of the signed request item.
func bodyDay(t *testing.T, item map[string]any) string {
	t.Helper()
	var body struct{ Day string }
	require.NoError(t, json.Unmarshal([]byte(item["body"].(string)), &body))
	return body.Day
}

// ran is what a daily run of day that ended with err did.
func ran(day string, err error) string {
	if err != nil {
		return "failed " + day
	}
	return "end " + day
}

// dailyFromPush returns a run for pushLoop that runs the daily workflow as a
// sub-workflow on the log repo clone at dir, from the pull to the push. Days in fail fail.
func dailyFromPush(t *testing.T, dir string, fail ...string) func(map[string]any) (string, error) {
	t.Helper()
	daily := load(t, dailyFile)
	triggers := daily.ofType("n8n-nodes-base.executeWorkflowTrigger")
	require.Len(t, triggers, 1, "the daily workflow runs as a sub-workflow")
	assert.Equal(t, "passthrough", triggers[0].Parameters["inputSource"])
	require.Equal(t, []string{"Config"}, daily.next(triggers[0].Name, 0))
	id := 0
	return func(item map[string]any) (string, error) {
		given := maps.Clone(item)
		given["config"] = config(dir)
		check := runCode(t, daily, "Check signature", codeRun{Items: []map[string]any{given}})
		require.Equal(t, float64(200), check.Out[0]["status"], "the daily workflow accepts it")
		once := onceADay(t, daily, check.Out[0]["payload"].(map[string]any), map[string]any{})
		require.Len(t, once.Out, 1)
		day := once.Out[0]["day"].(string)
		if slices.Contains(fail, day) {
			return day, errors.New("the run failed")
		}
		id++
		_, stderr, err := runCommand(t, daily, "Take lock", strconv.Itoa(id), nil, dailyNodes(dir, day))
		require.NoError(t, err, stderr)
		dailyRun(t, daily, dir, day, strconv.Itoa(id))
		return day, nil
	}
}

// twoDaysPushed is the delivery of a push of the events of 2026-12-01 and 2026-12-02.
func twoDaysPushed(t *testing.T) []map[string]any {
	t.Helper()
	return pushedItems(t, "push", push(t, "refs/heads/main",
		commit("chore: events through 2026-12-02", nil, []string{"events/2026/12/01.jsonl", "events/2026/12/02.jsonl"})))
}

func TestGitHubRunsAPushsDaysOneAfterAnother(t *testing.T) {
	dir, remote := twoDays(t)
	w := load(t, githubFile)
	log := pushLoop(t, w, twoDaysPushed(t), dailyFromPush(t, dir))
	assert.Equal(t, []string{"start 2026-12-01", "end 2026-12-01", "start 2026-12-02", "end 2026-12-02"}, log,
		"each day's run ends before the next day's starts, oldest first")
	assert.Equal(t, "docs: 2026-12-02\ndocs: 2026-12-01\ninit", fixtures.Git(t, remote, "log", "--format=%s", "main"))
	assert.NoDirExists(t, lockDir(dir))
	assert.Empty(t, w.ofType("n8n-nodes-base.wait"), "no fixed wait between the days")
}

func TestGitHubGoesOnToTheNextDayWhenARunFails(t *testing.T) {
	dir, remote := twoDays(t)
	w := load(t, githubFile)
	log := pushLoop(t, w, twoDaysPushed(t), dailyFromPush(t, dir, "2026-12-01"))
	assert.Equal(t, []string{"start 2026-12-01", "failed 2026-12-01", "start 2026-12-02", "end 2026-12-02"}, log)
	assert.Equal(t, "docs: 2026-12-02\ninit", fixtures.Git(t, remote, "log", "--format=%s", "main"))
}

// signedDay returns what the GitHub workflow hands the daily workflow to run
// day, as the daily workflow's Config node hands it on.
func signedDay(t *testing.T, day, now string) codeRun {
	t.Helper()
	w := load(t, githubFile)
	out := signRequest(t, w, map[string]any{"request": map[string]any{"day": day}}, now)
	item := setFields(t, w.node(t, "Signed day"), out)
	item["config"] = config("")
	return codeRun{Items: []map[string]any{item}}
}

func TestGitHubAnswersThenLoopsOverTheDays(t *testing.T) {
	t.Parallel()
	w := load(t, githubFile)
	hook, path := w.webhook(t, http.MethodPost)
	assert.Equal(t, "devtrack/github", path)
	assert.Equal(t, []string{"Config"}, w.next(hook.Name, 0))
	assert.Equal(t, []string{"Answer"}, w.next("Check GitHub signature", 0))
	assert.Equal(t, []string{"Days pushed"}, w.next("Answer", 0))
	assert.Equal(t, []string{"Each day"}, w.next("Days pushed", 0))
}

func TestGitHubRunsASignedRunOfThePushedDay(t *testing.T) {
	t.Parallel()
	in := signedDay(t, "2026-12-01", "2026-12-02T03:00:00Z")
	body, _ := in.Items[0]["body"].(string)
	assert.Equal(t, `{"v":1,"day":"2026-12-01"}`, body)
	assert.Equal(t, map[string]any{header: webhook.Sign(secret, []byte(body))}, in.Items[0]["headers"])

	daily := load(t, dailyFile)
	check := runCode(t, daily, "Check signature", in)
	require.Equal(t, float64(200), check.Out[0]["status"], "the daily workflow accepts it")
	in.Items[0]["body"] = strings.Replace(body, "01", "02", 1)
	check = runCode(t, daily, "Check signature", in)
	assert.Equal(t, float64(401), check.Out[0]["status"], "a changed body is refused")
}

func TestFallbackSkipsADayThePushReported(t *testing.T) {
	t.Parallel()
	daily := load(t, dailyFile)
	check := runCode(t, daily, "Check signature", signedDay(t, "2026-12-01", "2026-12-01T11:00:00Z"))
	require.Equal(t, float64(200), check.Out[0]["status"])

	run := onceADay(t, daily, check.Out[0]["payload"].(map[string]any), map[string]any{})
	require.Len(t, run.Out, 1, "the push runs the day")
	fallback := map[string]any{"v": 1, "day": "2026-12-01", "fallback": true}
	assert.Empty(t, onceADay(t, daily, fallback, run.StaticData).Out, "no fallback after the push")
}
