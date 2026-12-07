package report

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/plugin/llm"
	mocks "github.com/flockyn/devtrack/test/mocks/llm"

	"github.com/flockyn/devtrack/test/fixtures"
)

const (
	plainFriday = "## Friday - Dec_05\n\n**✅ Done**\n\n" +
		"- **payment-service** · payment-service · merged · [#104](https://git.example.com/acme/payment-service/-/merge_requests/104)\n" +
		"- **Review onboarding docs**\n"
	oldFriday = "## Friday - Dec_05\n\n**✅ Done**\n\n" +
		"- **payment-service** · payment-service · opened · [#104](https://git.example.com/acme/payment-service/-/merge_requests/104)\n" +
		"- **Review onboarding docs**\n" +
		"- Called the bank about   the sandbox\n" +
		"    - [ticket](https://help.example.com/t/7)\n"
	goodFriday = "## Friday - Dec_05\n\n**✅ Done**\n\n" +
		"- **Payment tokenization release** · payment-service · merged · [#104](https://git.example.com/acme/payment-service/-/merge_requests/104)\n" +
		"    - Finished the payment tokenization work.\n" +
		"- **Review onboarding docs**\n" +
		"- Called the bank about the sandbox\n" +
		"    - [ticket](https://help.example.com/t/7)\n"
)

func TestValidateAcceptsAMergeThatKeepsHandWrittenLines(t *testing.T) {
	assert.Empty(t, Validate([]byte(goodFriday), []byte(oldFriday), []byte(plainFriday)))
	assert.Empty(t, Validate([]byte(plainFriday), nil, []byte(plainFriday)))
}

func TestValidateNeedsTheDayHeading(t *testing.T) {
	assert.Equal(t, []string{`the answer must start with the heading "## Friday - Dec_05"`},
		Validate([]byte("Here you go:\n\n"+plainFriday), nil, []byte(plainFriday)))
	assert.Equal(t, []string{`the answer must start with the heading "## Friday - Dec_05"`},
		Validate([]byte("## Thursday - Dec_04\n"), nil, []byte("## Friday - Dec_05\n")))
}

func TestValidateReportsDroppedHandWrittenLines(t *testing.T) {
	dropped := strings.Replace(goodFriday, "- Called the bank about the sandbox\n", "", 1)

	assert.Equal(t, []string{`hand-written line missing: "- Called the bank about   the sandbox"`},
		Validate([]byte(dropped), []byte(oldFriday), []byte(plainFriday)))
}

func TestValidateReportsMissingDataLinks(t *testing.T) {
	url := "https://git.example.com/acme/payment-service/-/merge_requests/104"
	noLink := strings.Replace(plainFriday, "[#104]("+url+")", "#104", 1)

	assert.Equal(t, []string{"link from the data missing: " + url,
		`meta line changed or missing: "payment-service · merged · [#104](` + url + `)"`},
		Validate([]byte(noLink), nil, []byte(plainFriday)))
}

const (
	plainMonday = "## Monday - Dec_07\n\n**✅ Done**\n\n" +
		"- **Referral rewards** · API Gateway · merged, checks passing · [#474](https://git.example.com/acme/api/-/merge_requests/474) · 09:12–11:40\n" +
		"    - feat: add rewards for partners\n" +
		"- **Sprint planning** · meeting · 10:00–11:00\n\n" +
		"**➡️ Next**\n\n- Follow up on the release reviews\n"
	standupMonday = "## Monday - Dec_07\n\n**✅ Done**\n\n" +
		"- **Referral rewards for partners** · API Gateway · merged, checks passing · [#474](https://git.example.com/acme/api/-/merge_requests/474) · 09:12–11:40\n" +
		"    - Added rewards for partners whose referral link brought in a sign-up.\n" +
		"- **Sprint planning** · meeting · 10:00–11:00\n\n" +
		"**➡️ Next**\n\n- Follow up on the release reviews.\n"
)

func TestValidateAcceptsAStandUpAnswer(t *testing.T) {
	assert.Empty(t, Validate([]byte(standupMonday), nil, []byte(plainMonday)))
}

func TestValidateReportsAnotherSectionHeading(t *testing.T) {
	heading := standupMonday + "\n### Notes\n\n- Pairing\n"
	label := strings.Replace(standupMonday, "**➡️ Next**", "**Highlights**", 1)
	kept := "## Monday - Dec_07\n\n**Highlights**\n\n- Pairing\n"

	assert.Equal(t, []string{`section heading other than Done, Blockers and Next: "### Notes"`},
		Validate([]byte(heading), nil, []byte(plainMonday)))
	assert.Equal(t, []string{`section heading other than Done, Blockers and Next: "**Highlights**"`},
		Validate([]byte(label), nil, []byte(plainMonday)))
	assert.Empty(t, Validate([]byte(standupMonday+"\n**Highlights**\n\n- Pairing\n"), []byte(kept), []byte(plainMonday)),
		"a hand-written label")
}

// labelledDay is a day template of its own with "### Work" and "**Blockers**:".
const labelledDay = "## {{.Heading}}\n\n### Work\n\n{{range .Done}}- {{.Title}}\n{{end}}" +
	"{{with .Blockers}}\n**Blockers**:\n\n{{range .}}- {{.}}\n{{end}}{{end}}"

func TestMergeAcceptsTheHeadingsAndLabelsOfACustomDayTemplate(t *testing.T) {
	f, err := LoadFormat(FormatWeeklyDays, fstest.MapFS{"weekly-days/day.md.tmpl": {Data: []byte(labelledDay)}})
	require.NoError(t, err)
	day := Day{Date: date(2025, 12, 5), Work: []Entry{{Text: "Review onboarding docs"}}, Blockers: []Entry{{Text: "VPN down"}}}
	plain, err := f.RenderDay(day)
	require.NoError(t, err)
	model := mocks.NewMockLLM(t)
	model.EXPECT().Complete(mock.Anything, "the rules", mock.Anything).Return(string(plain), nil).Once()

	got, err := Merger{Format: f, LLM: model, Prompt: "the rules"}.Merge(t.Context(), Current{}, day)

	require.NoError(t, err)
	assert.Empty(t, got.Problems)
	assert.False(t, got.Fallback)
	assert.Equal(t, "## Friday - Dec_05\n\n### Work\n\n- Review onboarding docs\n\n**Blockers**:\n\n- VPN down\n", string(got.Section))
}

func TestValidateReportsABlockersSectionWithoutBlockers(t *testing.T) {
	blockers := strings.Replace(standupMonday, "**➡️ Next**", "**🚧 Blockers**\n\n- Waiting on QA\n\n**➡️ Next**", 1)
	old := "## Monday - Dec_07\n\n**🚧 Blockers**\n\n- Waiting on QA\n"

	assert.Equal(t, []string{"Blockers section without blockers in the data or the current section"},
		Validate([]byte(blockers), nil, []byte(plainMonday)))
	assert.Empty(t, Validate([]byte(blockers), []byte(old), []byte(plainMonday)), "blockers in the current section")
}

func TestValidateReportsAChangedMetaLine(t *testing.T) {
	changed := strings.Replace(standupMonday, "merged, checks passing", "merged", 1)
	dropped := strings.Replace(standupMonday, " · meeting · 10:00–11:00", "", 1)

	assert.Equal(t, []string{`meta line changed or missing: "API Gateway · merged, checks passing · ` +
		`[#474](https://git.example.com/acme/api/-/merge_requests/474) · 09:12–11:40"`},
		Validate([]byte(changed), nil, []byte(plainMonday)))
	assert.Equal(t, []string{`meta line changed or missing: "meeting · 10:00–11:00"`},
		Validate([]byte(dropped), nil, []byte(plainMonday)))
}

func TestValidateReportsUnknownURLs(t *testing.T) {
	invented := goodFriday + "- [deploy](https://ci.example.com/run/1)\n"

	assert.Equal(t, []string{"unknown URL: https://ci.example.com/run/1"},
		Validate([]byte(invented), []byte(oldFriday), []byte(plainFriday)))
}

func TestFallbackKeepsHandWrittenLinesAndAppendsThePlainList(t *testing.T) {
	got := Fallback([]byte(oldFriday), []byte(plainFriday))

	fixtures.AssertReport(t, "weekly-days/fallback_friday.golden.md", got)
	assert.Empty(t, Validate(got, []byte(oldFriday), []byte(plainFriday)))
	assert.Equal(t, string(got), string(Fallback(got, []byte(plainFriday))), "a second fallback changes nothing")
}

func TestFallbackWithoutHandWrittenLinesIsThePlainList(t *testing.T) {
	assert.Equal(t, plainFriday, string(Fallback(nil, []byte(plainFriday))))
	assert.Equal(t, plainFriday, string(Fallback([]byte("## Friday - Dec_05\n\n**✅ Done**\n\n- **Review onboarding docs**\n"), []byte(plainFriday))))
}

func newMerger(t *testing.T, model llm.LLM) Merger {
	t.Helper()
	f, err := LoadFormat(FormatWeeklyDays, nil)
	require.NoError(t, err)
	return Merger{Format: f, LLM: model, Prompt: "the rules", Language: "English"}
}

func TestMergeUsesAValidAnswer(t *testing.T) {
	model := mocks.NewMockLLM(t)
	doc := []byte("# Week\n\n" + oldFriday)
	model.EXPECT().Complete(mock.Anything, "the rules", mock.MatchedBy(func(p string) bool {
		return strings.Contains(p, "Write the section in English.") &&
			strings.Contains(p, "Current section:\n\n"+oldFriday) &&
			strings.Contains(p, "Data:\n\n"+plainFriday)
	})).Return(goodFriday+"\n\n", nil).Once()

	got, err := newMerger(t, model).Merge(t.Context(), Current{Doc: doc}, fridayDay())

	require.NoError(t, err)
	generated := "## Friday - Dec_05\n\n**✅ Done**\n\n" +
		"- **Payment tokenization release** · payment-service · merged · [#104](https://git.example.com/acme/payment-service/-/merge_requests/104)\n" +
		"    - Finished the payment tokenization work.\n" +
		"- **Review onboarding docs**\n"
	assert.Equal(t, Merged{Section: []byte(goodFriday), Generated: []byte(generated)}, got)
}

// fridayDay is the day that renders as plainFriday.
func fridayDay() Day {
	return Day{
		Date: date(2025, 12, 5),
		Work: []Entry{{Text: "Review onboarding docs"}},
		Tasks: []Task{{Repo: "payment-service", Changes: []Change{
			{Number: 104, URL: "https://git.example.com/acme/payment-service/-/merge_requests/104", State: "merged"},
		}}},
	}
}

func TestMergeRetriesOnceWithTheProblems(t *testing.T) {
	model := mocks.NewMockLLM(t)
	day := Day{Date: date(2025, 12, 5), Work: []Entry{{Text: "Review onboarding docs"}}}
	answer := "## Friday - Dec_05\n\n- Reviewed the onboarding docs\n"
	model.EXPECT().Complete(mock.Anything, "the rules", mock.Anything).Return("Sure!\n"+answer, nil).Once()
	model.EXPECT().Complete(mock.Anything, "the rules", mock.MatchedBy(func(p string) bool {
		return strings.Contains(p, "Your last answer was rejected:\n- the answer must start with the heading \"## Friday - Dec_05\"\n")
	})).Return(answer, nil).Once()

	got, err := newMerger(t, model).Merge(t.Context(), Current{}, day)

	require.NoError(t, err)
	assert.Equal(t, Merged{Section: []byte(answer), Generated: []byte(answer)}, got)
}

func TestMergeFallsBackWhenTheLLMDropsAHandWrittenLineGolden(t *testing.T) {
	model := mocks.NewMockLLM(t)
	m := newMerger(t, model)
	doc := fixtures.Report(t, "weekly-days/hand_edited.input.md")
	plain, err := m.Format.RenderDay(sampleDay())
	require.NoError(t, err)
	model.EXPECT().Complete(mock.Anything, "the rules", mock.Anything).Return(string(plain), nil).Twice()

	got, err := m.Merge(t.Context(), Current{Doc: doc}, sampleDay())

	require.NoError(t, err)
	assert.True(t, got.Fallback)
	assert.Equal(t, []string{`hand-written line missing: "- Item from an earlier run"`}, got.Problems)
	fixtures.AssertReport(t, "weekly-days/merge_fallback_friday.golden.md", got.Section)
}

func TestMergeWithoutAnLLMUsesThePlainList(t *testing.T) {
	m := newMerger(t, nil)
	plain, err := m.Format.RenderDay(sampleDay())
	require.NoError(t, err)

	got, err := m.Merge(t.Context(), Current{}, sampleDay())

	require.NoError(t, err)
	assert.Equal(t, Merged{Section: plain, Generated: plain, Fallback: true}, got)
}

func TestMergeFallsBackWhenTheLLMFails(t *testing.T) {
	model := mocks.NewMockLLM(t)
	model.EXPECT().Complete(mock.Anything, mock.Anything, mock.Anything).Return("", errors.New("overloaded")).Once()
	m := newMerger(t, model)
	plain, err := m.Format.RenderDay(sampleDay())
	require.NoError(t, err)

	got, err := m.Merge(t.Context(), Current{}, sampleDay())

	require.NoError(t, err)
	assert.Equal(t, Merged{Section: plain, Generated: plain, Fallback: true, Problems: []string{"overloaded"}}, got)
}

// branchDay is a day with a branch of app; with request set, its request #7.
func branchDay(request bool) Day {
	c := Change{Branch: "feat/login", State: "in progress"}
	if request {
		c = Change{Number: 7, URL: "https://github.com/acme/app/pull/7", State: "open, checks failed"}
	}
	return Day{Date: date(2025, 12, 5), Tasks: []Task{{Repo: "app", Lines: []string{"Add login form"}, Changes: []Change{c}}}}
}

// mergedOnce returns the day merged once without its request and the
// report file after a line was added to the section by hand.
func mergedOnce(t *testing.T) Current {
	t.Helper()
	first, err := newMerger(t, nil).Merge(t.Context(), Current{}, branchDay(false))
	require.NoError(t, err)
	edited := strings.Replace(string(first.Section), "\n\n", "\n\n- Called the bank about the sandbox\n\n", 1)
	return Current{Doc: []byte("# Week\n\n" + edited), Generated: first.Generated}
}

func TestMergeAgainReplacesTheLinesOfAnEarlierMergeGolden(t *testing.T) {
	got, err := newMerger(t, nil).Merge(t.Context(), mergedOnce(t), branchDay(true))

	require.NoError(t, err)
	fixtures.AssertReport(t, "weekly-days/merged_again_friday.golden.md", got.Section)
}

func TestMergeAgainAsksTheLLMWithoutTheLinesOfAnEarlierMerge(t *testing.T) {
	cur := mergedOnce(t)
	current := "## Friday - Dec_05\n\n- Called the bank about the sandbox\n\n**✅ Done**\n\n" +
		"- **app** · app · open, checks failed · [#7](https://github.com/acme/app/pull/7)\n    - Add login form\n"
	model := mocks.NewMockLLM(t)
	m := newMerger(t, model)
	plain, err := m.Format.RenderDay(branchDay(true))
	require.NoError(t, err)
	model.EXPECT().Complete(mock.Anything, "the rules", mock.MatchedBy(func(p string) bool {
		return strings.Contains(p, "Current section:\n\n"+current+"\nData:")
	})).Return(string(plain), nil).Twice()

	got, err := m.Merge(t.Context(), cur, branchDay(true))

	require.NoError(t, err)
	assert.Equal(t, []string{`hand-written line missing: "- Called the bank about the sandbox"`}, got.Problems)
}

// requestDay is a day of review work and app's request #7 with the checks state.
func requestDay(work, checks string) Day {
	return Day{Date: date(2025, 12, 5), Work: []Entry{{Text: work}}, Tasks: []Task{{Repo: "app", Lines: []string{"Add login form"},
		Changes: []Change{{Number: 7, URL: "https://github.com/acme/app/pull/7", State: "open, checks " + checks}}}}}
}

// mergedWith returns the day merged once and the report file after line was
// added by hand after the line holding after.
func mergedWith(t *testing.T, day Day, after, line string) Current {
	t.Helper()
	first, err := newMerger(t, nil).Merge(t.Context(), Current{}, day)
	require.NoError(t, err)
	at := strings.Index(string(first.Section), after)
	require.GreaterOrEqual(t, at, 0)
	end := at + strings.Index(string(first.Section[at:]), "\n") + 1
	edited := string(first.Section[:end]) + line + "\n" + string(first.Section[end:])
	return Current{Doc: []byte("# Week\n\n" + edited), Generated: first.Generated}
}

func TestMergeAgainKeepsAHandWrittenLineUnderItsParentGolden(t *testing.T) {
	cur := mergedWith(t, requestDay("Review onboarding docs", "failed"), "checks failed", "    - Pairing with QA on the login flow")

	got, err := newMerger(t, nil).Merge(t.Context(), cur, requestDay("Review onboarding docs", "passed"))

	require.NoError(t, err)
	fixtures.AssertReport(t, "weekly-days/merged_again_under_parent_friday.golden.md", got.Section)
	plain, err := newMerger(t, nil).Format.RenderDay(requestDay("Review onboarding docs", "passed"))
	require.NoError(t, err)
	assert.Equal(t, string(got.Section), string(Fallback(got.Section, plain)), "a second fallback changes nothing")
}

// clockDay is a day of app's branch in progress since 09:30, until to if set.
func clockDay(to string) Day {
	return Day{Date: date(2025, 12, 5), Tasks: []Task{{Repo: "app", Time: TimeRange{"09:30", to}, Lines: []string{"Add login form"},
		Changes: []Change{{Branch: "feat/login", State: "in progress"}}}}}
}

func TestMergeAgainKeepsAHandWrittenLineUnderAnItemWhoseMetaChanged(t *testing.T) {
	pairing := "    - Pairing with QA"
	for name, c := range map[string]struct {
		before, after Day
		item          string
	}{
		"the time grows": {clockDay(""), clockDay("11:45"), "- **app** · app · in progress · 09:30–11:45\n"},
		"the status changes": {branchDay(false), branchDay(true),
			"- **app** · app · open, checks failed · [#7](https://github.com/acme/app/pull/7)\n"},
	} {
		t.Run(name, func(t *testing.T) {
			cur := mergedWith(t, c.before, "Add login form", pairing)

			got, err := newMerger(t, nil).Merge(t.Context(), cur, c.after)

			require.NoError(t, err)
			assert.Equal(t, "## Friday - Dec_05\n\n**✅ Done**\n\n"+c.item+"    - Add login form\n"+pairing+"\n", string(got.Section))
		})
	}
}

func TestMergeAgainMakesAHandWrittenLineWhoseParentIsGoneTopLevelGolden(t *testing.T) {
	cur := mergedWith(t, requestDay("Review onboarding docs", "passed"), "Review onboarding docs", "    - Notes are in the wiki")

	got, err := newMerger(t, nil).Merge(t.Context(), cur, requestDay("Review the onboarding docs", "passed"))

	require.NoError(t, err)
	fixtures.AssertReport(t, "weekly-days/merged_again_parent_gone_friday.golden.md", got.Section)
}

func TestValidateReportsAHandWrittenLineMovedFromItsParent(t *testing.T) {
	plain := "## Friday - Dec_05\n\n- app\n    - [app#7](https://github.com/acme/app/pull/7) open, checks passed\n- web\n    - Fix the header\n"
	old := "## Friday - Dec_05\n\n- app\n    - [app#7](https://github.com/acme/app/pull/7) open, checks failed\n" +
		"    - Pairing with QA on the login flow\n"
	moved := "## Friday - Dec_05\n\n    - Pairing with QA on the login flow\n\n" + strings.TrimPrefix(plain, "## Friday - Dec_05\n\n")
	elsewhere := plain + "    - Pairing with QA on the login flow\n"
	titled := strings.Replace(plain, "- app\n", "- Login redirect fix\n    - Pairing with QA on the login flow\n", 1)

	assert.Equal(t, []string{`hand-written line not under "- app": "    - Pairing with QA on the login flow"`},
		Validate([]byte(moved), []byte(old), []byte(plain)))
	assert.Equal(t, []string{`hand-written line not under "- app": "    - Pairing with QA on the login flow"`},
		Validate([]byte(elsewhere), []byte(old), []byte(plain)))
	assert.Empty(t, Validate([]byte(titled), []byte(old), []byte(plain)), "a parent the answer renamed")
	assert.Equal(t, []string{`hand-written line indented without a parent bullet: "    - Pairing with QA on the login flow"`},
		Validate([]byte(strings.Replace(moved, "- app\n", "- Login redirect fix\n", 1)), []byte(old), []byte(plain)))
}

func TestFallbackMakesAnIndentedLineWithoutAParentTopLevel(t *testing.T) {
	plain := "## Saturday - Dec_06\n\n- app\n    - [app#7](https://github.com/acme/app/pull/7) open, checks passed\n"
	old := "## Saturday - Dec_06\n\n    - Pairing with QA on the login flow\n        - with the release checklist\n\n" +
		strings.TrimPrefix(plain, "## Saturday - Dec_06\n\n")

	got := Fallback([]byte(old), []byte(plain))

	assert.Equal(t, "## Saturday - Dec_06\n\n- Pairing with QA on the login flow\n    - with the release checklist\n\n"+
		strings.TrimPrefix(plain, "## Saturday - Dec_06\n\n"), string(got))
	assert.Empty(t, Validate(got, []byte(old), []byte(plain)))
	assert.Equal(t, string(got), string(Fallback(got, []byte(plain))), "a second fallback changes nothing")
}

func TestMergeAgainAsksTheLLMWithALineWhoseParentIsGoneAtTheTop(t *testing.T) {
	cur := mergedWith(t, requestDay("Review onboarding docs", "passed"), "Add login form", "        - Waiting on the design review")
	current := "## Friday - Dec_05\n\n- Waiting on the design review\n\n**✅ Done**\n\n" +
		"- **app** · app · open, checks passed · [#7](https://github.com/acme/app/pull/7)\n- **Review onboarding docs**\n"
	model := mocks.NewMockLLM(t)
	model.EXPECT().Complete(mock.Anything, "the rules", mock.MatchedBy(func(p string) bool {
		return strings.Contains(p, "Current section:\n\n"+current+"\nData:")
	})).Return("", errors.New("overloaded")).Once()

	_, err := newMerger(t, model).Merge(t.Context(), cur, Day{Date: date(2025, 12, 5), Work: []Entry{{Text: "Review onboarding docs"}},
		Tasks: []Task{{Repo: "app", Lines: []string{"Fix the login form"},
			Changes: []Change{{Number: 7, URL: "https://github.com/acme/app/pull/7", State: "open, checks passed"}}}}})

	require.NoError(t, err)
}

func TestMergeAgainRewritesASectionOfTheEarlierLayout(t *testing.T) {
	earlier := "## Friday - Dec_05\n\n- Review onboarding docs\n- Meetings\n    - Sprint planning [10:00 - 11:00]\n" +
		"- app\n    - [app#7](https://github.com/acme/app/pull/7) open, checks passed\n    - Pairing with QA\n    - Add login form\n" +
		"\n**Blockers**:\n\n- VPN down\n"
	cur := Current{
		Doc:       []byte("# Week\n\n" + earlier),
		Generated: []byte(strings.Replace(earlier, "    - Pairing with QA\n", "", 1)),
	}
	day := Day{
		Date: date(2025, 12, 5), Work: []Entry{{Text: "Review onboarding docs"}},
		Meetings: []Entry{{Text: "Sprint planning", Time: TimeRange{"10:00", "11:00"}}},
		Tasks: []Task{{Repo: "app", Lines: []string{"Add login form"},
			Changes: []Change{{Number: 7, URL: "https://github.com/acme/app/pull/7", State: "merged"}}}},
		Blockers: []Entry{{Text: "VPN down"}},
	}

	got, err := newMerger(t, nil).Merge(t.Context(), cur, day)

	require.NoError(t, err)
	assert.Equal(t, "## Friday - Dec_05\n\n- Pairing with QA\n\n**✅ Done**\n\n"+
		"- **app** · app · merged · [#7](https://github.com/acme/app/pull/7)\n    - Add login form\n"+
		"- **Sprint planning** · meeting · 10:00–11:00\n- **Review onboarding docs**\n\n"+
		"**🚧 Blockers**\n\n- VPN down\n", string(got.Section))
}
