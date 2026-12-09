package fixtures

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Balanced returns the text of src from the first open after the first match
// of start, a regular expression, through its matching close.
func Balanced(t *testing.T, src, start string, open, close byte) string {
	t.Helper()
	loc := regexp.MustCompile(start).FindStringIndex(src)
	require.NotNil(t, loc, "no %s", start)
	at := loc[0] + strings.IndexByte(src[loc[0]:], open)
	depth := 0
	for i := at; i < len(src); i++ {
		switch src[i] {
		case open:
			depth++
		case close:
			if depth--; depth == 0 {
				return src[at : i+1]
			}
		}
	}
	require.Fail(t, "unbalanced", "%s never closes", start)
	return ""
}

// HintText renders a JavaScript array of hint groups, each a list of [key,
// action] pairs, the way the TUI prints them on one line.
func HintText(t *testing.T, src string) string {
	t.Helper()
	var groups, keys, pair []string
	depth := 0
	for i := 0; i < len(src); i++ {
		switch c := src[i]; c {
		case '[':
			depth++
		case ']':
			switch depth {
			case 3:
				require.Len(t, pair, 2, "a hint is not a key and an action: %v", pair)
				keys, pair = append(keys, pair[0]+" "+pair[1]), nil
			case 2:
				groups, keys = append(groups, strings.Join(keys, "  ")), nil
			}
			depth--
		case '\'', '"':
			end := strings.IndexByte(src[i+1:], c)
			require.GreaterOrEqual(t, end, 0, "unclosed string in %s", src)
			pair = append(pair, src[i+1:i+1+end])
			i += end + 1
		}
	}
	return strings.Join(groups, " │ ")
}

// TUIHints returns the key hints under the status line of the TUI's golden
// screen name, wrapped lines joined as groups.
func TUIHints(t *testing.T, name string) string {
	t.Helper()
	golden := strings.TrimRight(Read(t, "test/fixtures/tui/"+name+".golden.txt"), "\n")
	lines := strings.Split(golden, "\n")
	blank := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == "" {
			blank = i
		}
	}
	require.Less(t, blank+2, len(lines), "%s has no hints under its status line", name)
	hints := lines[blank+2:]
	for i := range hints {
		hints[i] = strings.TrimRight(hints[i], " ")
	}
	return strings.Join(hints, " │ ")
}
