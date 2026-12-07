package diffs

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncodeWritesOneLineWithoutEscapingHTML(t *testing.T) {
	zero := 0
	r := Record{V: 1, Repo: "api", SHA: "9b07d4e", Mode: ModeLines, Body: "Use <b> & co.", Files: []File{
		{Path: "a.go", Add: 1, Comments: &zero, Hunks: []string{"@@ -1,0 +1 @@", "+x := a && b"}},
		{Path: "go.sum", Add: 4, Del: 1, Skipped: "lock file"},
	}}
	assert.Equal(t, `{"v":1,"repo":"api","sha":"9b07d4e","mode":"lines","body":"Use <b> & co.","files":[`+
		`{"path":"a.go","add":1,"del":0,"comments":0,"hunks":["@@ -1,0 +1 @@","+x := a && b"]},`+
		`{"path":"go.sum","add":4,"del":1,"skipped":"lock file"}]}`+"\n", string(Encode(r)))
}

func TestEncodeWritesNoFilesAsAnEmptyList(t *testing.T) {
	assert.Equal(t, `{"v":1,"repo":"api","sha":"9b07d4e","mode":"stats","body":"","files":[]}`+"\n",
		string(Encode(Record{V: 1, Repo: "api", SHA: "9b07d4e", Mode: ModeStats})))
}

func TestDecodeKeepsTheLastRecordOfACommitInItsPlace(t *testing.T) {
	text := `{"v":1,"repo":"api","sha":"aaaaaaa","mode":"stats","body":"first","files":[]}
not json
{"v":1,"repo":"web","sha":"bbbbbbb","mode":"stats","body":"","files":[]}
{"v":1,"repo":"api","sha":"aaaaaaa","mode":"lines","body":"again","files":[]}
{"v":1,"repo":"","sha":"ccccccc","mode":"stats","body":"","files":[]}
`
	rs, err := Decode([]byte(text))
	require.NoError(t, err)
	require.Len(t, rs, 2)
	assert.Equal(t, "again", rs[0].Body)
	assert.Equal(t, "web", rs[1].Repo)
}

func TestDecodeRefusesANewerVersion(t *testing.T) {
	_, err := Decode([]byte(`{"v":2,"repo":"api","sha":"aaaaaaa"}` + "\n"))
	assert.ErrorContains(t, err, "update devtrack")
}
