package report

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/flockyn/devtrack/internal/diffs"
	mocks "github.com/flockyn/devtrack/test/mocks/llm"
)

// changedDay is the day of fridayDay with the records of its commits.
func changedDay() Day {
	d := fridayDay()
	zero := 0
	d.Diffs = []diffs.Record{
		{V: 1, Repo: "payment-service", SHA: "9b07d4e", Mode: "lines", Body: "Tokenize cards before storing them.",
			Why: "diffs.mode", Files: []diffs.File{
				{Path: "internal/pay/token.go", Add: 2, Del: 1, Comments: &zero, Hunks: []string{
					"@@ -10 +10,2 @@ func Store(c Card) error {",
					"-\treturn db.Save(c.Number)",
					"+\ttok := vault.Tokenize(c.Number)",
					"+\treturn db.Save(tok)",
				}},
				{Path: "go.sum", Add: 2, Skipped: "lock file"},
			}},
	}
	return d
}

// fridayDoc is a report holding oldFriday, whose hand-written lines
// goodFriday keeps.
func fridayDoc() Current {
	return Current{Doc: []byte("# Week\n\n" + oldFriday)}
}

// changesBlock is how the prompt gives changedDay's records.
const changesBlock = "Changes of the day's commits, as context for describing the work. Never quote code, file paths or identifiers from them:\n\n" +
	`{"v":1,"repo":"payment-service","sha":"9b07d4e","mode":"lines","body":"Tokenize cards before storing them.","files":[` +
	`{"path":"internal/pay/token.go","add":2,"del":1,"comments":0,"hunks":["@@ -10 +10,2 @@ func Store(c Card) error {","-\treturn db.Save(c.Number)","+\ttok := vault.Tokenize(c.Number)","+\treturn db.Save(tok)"]},` +
	`{"path":"go.sum","add":2,"del":0,"skipped":"lock file"}]}` + "\n\n"

func TestMergeGivesTheLLMTheChangesAsContext(t *testing.T) {
	model := mocks.NewMockLLM(t)
	model.EXPECT().Complete(mock.Anything, "the rules", mock.MatchedBy(func(p string) bool {
		return strings.HasPrefix(p, "Write the section in English.\n\n"+changesBlock+"Current section:\n\n"+oldFriday)
	})).Return(goodFriday, nil).Once()

	got, err := newMerger(t, model).Merge(t.Context(), fridayDoc(), changedDay())

	require.NoError(t, err)
	assert.False(t, got.Fallback)
}

func TestMergeWithoutChangesLeavesThemOutOfThePrompt(t *testing.T) {
	model := mocks.NewMockLLM(t)
	model.EXPECT().Complete(mock.Anything, "the rules", mock.MatchedBy(func(p string) bool {
		return strings.HasPrefix(p, "Write the section in English.\n\nCurrent section:")
	})).Return(goodFriday, nil).Once()

	_, err := newMerger(t, model).Merge(t.Context(), fridayDoc(), fridayDay())

	require.NoError(t, err)
}

func TestMergeRejectsAnAnswerQuotingTheChanges(t *testing.T) {
	model := mocks.NewMockLLM(t)
	quoting := strings.Replace(goodFriday, "Finished the payment tokenization work.",
		"Now calls tok := vault.Tokenize(c.Number) in internal/pay/token.go.", 1)
	model.EXPECT().Complete(mock.Anything, "the rules", mock.Anything).Return(quoting, nil).Once()
	model.EXPECT().Complete(mock.Anything, "the rules", mock.MatchedBy(func(p string) bool {
		return strings.Contains(p, "Your last answer was rejected:\n"+
			"- quotes a changed line: \"tok := vault.Tokenize(c.Number)\"\n"+
			"- names a file path: \"internal/pay/token.go\"\n")
	})).Return(goodFriday, nil).Once()

	got, err := newMerger(t, model).Merge(t.Context(), fridayDoc(), changedDay())

	require.NoError(t, err)
	assert.Equal(t, goodFriday, string(got.Section))
}

func TestMergeAcceptsAHandWrittenLineThatNamesAChangedPath(t *testing.T) {
	byHand := func(s string) string {
		return strings.NewReplacer("about   the sandbox", "about go.sum", "about the sandbox", "about go.sum").Replace(s)
	}
	model := mocks.NewMockLLM(t)
	model.EXPECT().Complete(mock.Anything, "the rules", mock.Anything).Return(byHand(goodFriday), nil).Once()

	got, err := newMerger(t, model).Merge(t.Context(), Current{Doc: []byte("# Week\n\n" + byHand(oldFriday))}, changedDay())

	require.NoError(t, err)
	assert.False(t, got.Fallback, got.Problems)
	assert.Equal(t, byHand(goodFriday), string(got.Section))
}

func TestMergeWithoutAnLLMLeavesTheChangesOut(t *testing.T) {
	m := newMerger(t, nil)
	plain, err := m.Format.RenderDay(changedDay())
	require.NoError(t, err)

	got, err := m.Merge(t.Context(), Current{}, changedDay())

	require.NoError(t, err)
	assert.Equal(t, plain, got.Section)
	assert.NotContains(t, string(got.Section), "token.go")
}

func TestQuotedFindsLongChangedLinesAndPaths(t *testing.T) {
	rs := changedDay().Diffs
	tests := map[string][]string{
		"Cards are now tokenized before they are stored.":         nil,
		"Uses db.Save(tok) now.":                                  nil, // shorter than 20 characters
		"It no longer runs return db.Save(c.Number) on the card.": {`quotes a changed line: "return db.Save(c.Number)"`},
		"Bumped go.sum.":                    {`names a file path: "go.sum"`},
		"See (internal/pay/token.go)":       {`names a file path: "internal/pay/token.go"`},
		"Fixed xinternal/pay/token.gox too": nil,
	}
	for answer, want := range tests {
		assert.Equal(t, want, quoted([]byte(answer), nil, rs), answer)
	}
}

func TestQuotedLeavesPathsWithoutAFolderOrExtensionAlone(t *testing.T) {
	rs := []diffs.Record{{V: 1, Repo: "app", SHA: "aaaaaaa", Files: []diffs.File{{Path: "Makefile"}, {Path: "app"}}}}
	assert.Nil(t, quoted([]byte("Updated the app and its Makefile."), nil, rs))
}
