package report

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/flockyn/devtrack/internal/diffs"
	"github.com/flockyn/devtrack/internal/plugin/llm"
)

// Validate returns the problems of answer, the LLM's merge of the old section
// with the plain section rendered from the day's data, or nil.
func Validate(answer, old, plain []byte) []string {
	var problems []string
	want := headings(plain)
	got := headings(answer)
	if len(want) > 0 && (len(got) == 0 || got[0].start != 0 || got[0].text != want[0].text || got[0].level != want[0].level) {
		problems = append(problems, fmt.Sprintf("the answer must start with the heading %q", firstLine(plain)))
	}
	problems = append(problems, placement(answer, settle(old, plain, nil), plain)...)
	have := urlSet(answer)
	for _, u := range urls(plain) {
		if !have[u] {
			problems = append(problems, "link from the data missing: "+u)
		}
	}
	data, before := urlSet(plain), urlSet(old)
	for _, u := range urls(answer) {
		if !data[u] && !before[u] {
			problems = append(problems, "unknown URL: "+u)
		}
	}
	problems = append(problems, sectionLabels(answer, old, plain)...)
	return append(problems, metaLines(answer, plain)...)
}

// The section labels of the stand-up layout.
const (
	labelDone     = "✅ Done"
	labelBlockers = "🚧 Blockers"
	labelNext     = "➡️ Next"
)

// labelPattern matches a line that is only bold text, a section label.
var labelPattern = regexp.MustCompile(`^\*\*(.+?)\*\*:?\s*$`)

// sectionLabels returns the problems of answer's headings and labels: only
// Done, Blockers and Next, one of plain or a hand-written one of old, and
// Blockers only when plain or old has blockers.
func sectionLabels(answer, old, plain []byte) []string {
	got := headings(answer)
	var problems []string
	kept := lineSet(plain)
	for _, line := range handWritten(old, plain) {
		kept[normalize(line)] = true
	}
	for _, h := range got[min(1, len(got)):] {
		line := firstLine(answer[h.start:])
		if !kept[normalize(line)] {
			problems = append(problems, fmt.Sprintf("section heading other than Done, Blockers and Next: %q", line))
		}
	}
	for _, line := range lines(answer) {
		m := labelPattern.FindStringSubmatch(line)
		switch {
		case m == nil || kept[normalize(line)]:
		case m[1] == labelBlockers && !hasBlockers(plain) && !hasBlockers(old):
			problems = append(problems, "Blockers section without blockers in the data or the current section")
		case m[1] != labelDone && m[1] != labelBlockers && m[1] != labelNext:
			problems = append(problems, fmt.Sprintf("section heading other than Done, Blockers and Next: %q", line))
		}
	}
	return problems
}

// hasBlockers reports whether section has a Blockers label, of this layout
// or the earlier "**Blockers**:".
func hasBlockers(section []byte) bool {
	for _, line := range lines(section) {
		if m := labelPattern.FindStringSubmatch(line); m != nil && strings.HasSuffix(m[1], "Blockers") {
			return true
		}
	}
	return false
}

// itemPattern matches a Done item, "- **title** · meta", with its meta.
var itemPattern = regexp.MustCompile(`^[-*+] \*\*.+?\*\* · (.+)$`)

// metaLines returns the problems of the meta lines of plain's Done items
// that answer has not kept as an item's meta, word for word.
func metaLines(answer, plain []byte) []string {
	have := map[string]bool{}
	for _, line := range lines(answer) {
		if m := itemPattern.FindStringSubmatch(line); m != nil {
			have[m[1]] = true
		}
	}
	var problems []string
	for _, line := range lines(plain) {
		if m := itemPattern.FindStringSubmatch(line); m != nil && !have[m[1]] {
			problems = append(problems, fmt.Sprintf("meta line changed or missing: %q", m[1]))
		}
	}
	return problems
}

// placement returns the problems of the old section's hand-written lines in
// answer: each must be kept, under its parent when answer has that parent, and
// not indented without one.
func placement(answer, old, plain []byte) []string {
	var problems []string
	got, all := lines(answer)[1:], lines(old)[1:]
	gotPar, par := parents(got), parents(all)
	data, urls := lineSet(plain), urlSet(plain)
	for i, line := range all {
		if !isHandWritten(line, data, urls) {
			continue
		}
		n := normalize(line)
		k := slices.IndexFunc(got, func(g string) bool { return normalize(g) == n })
		switch p := par[i]; {
		case k < 0:
			problems = append(problems, fmt.Sprintf("hand-written line missing: %q", line))
		case p >= 0 && find(got, all[p]) >= 0 && (gotPar[k] < 0 || !same(got[gotPar[k]], all[p])):
			problems = append(problems, fmt.Sprintf("hand-written line not under %q: %q", all[p], line))
		case gotPar[k] < 0 && indent(got[k]) > 0:
			problems = append(problems, fmt.Sprintf("hand-written line indented without a parent bullet: %q", line))
		}
	}
	return problems
}

// isHandWritten reports whether line is not blank, not one of the plain
// section's lines and holds none of its URLs.
func isHandWritten(line string, data, urls map[string]bool) bool {
	n := normalize(line)
	return n != "" && !data[n] && !hasAny(line, urls)
}

// handWritten returns the lines of the old section below its heading that
// did not come from the data: not blank, not a line of the plain section and
// not holding one of its URLs.
func handWritten(old, plain []byte) []string {
	data, urls := lineSet(plain), urlSet(plain)
	var out []string
	for _, line := range lines(old)[1:] {
		if isHandWritten(line, data, urls) {
			out = append(out, line)
		}
	}
	return out
}

// urlPattern matches a bare or Markdown-linked http(s) URL.
var urlPattern = regexp.MustCompile(`https?://[^\s<>()\[\]]+`)

// urls returns the distinct URLs in b in order.
func urls(b []byte) []string {
	var out []string
	for _, u := range urlPattern.FindAllString(string(b), -1) {
		if !slices.Contains(out, u) {
			out = append(out, u)
		}
	}
	return out
}

func urlSet(b []byte) map[string]bool {
	set := map[string]bool{}
	for _, u := range urls(b) {
		set[u] = true
	}
	return set
}

func hasAny(line string, urls map[string]bool) bool {
	for _, u := range urlPattern.FindAllString(line, -1) {
		if urls[u] {
			return true
		}
	}
	return false
}

func lines(b []byte) []string {
	return strings.Split(strings.ReplaceAll(strings.TrimRight(string(b), "\r\n"), "\r\n", "\n"), "\n")
}

// lineSet returns the normalized lines of b.
func lineSet(b []byte) map[string]bool {
	set := map[string]bool{}
	for _, line := range lines(b) {
		set[normalize(line)] = true
	}
	return set
}

// normalize drops a line's list marker and collapses its spaces, so moving a
// line to another level does not change it.
func normalize(line string) string {
	fields := strings.Fields(line)
	if len(fields) > 0 && isMarker(fields[0]) {
		fields = fields[1:]
	}
	return strings.Join(fields, " ")
}

func isMarker(field string) bool {
	return field == "-" || field == "*" || field == "+"
}

func firstLine(b []byte) string {
	line, _, _ := bytes.Cut(b, []byte("\n"))
	return string(bytes.TrimRight(line, "\r"))
}

// Fallback builds the section without the LLM: the old section's
// hand-written lines, each under its parent bullet when the plain section has
// it, the others first.
func Fallback(old, plain []byte) []byte {
	old = settle(old, plain, nil)
	if len(handWritten(old, plain)) == 0 {
		return plain
	}
	top, body := nest(old, plain)
	out := slices.Concat([]string{firstLine(plain), ""}, top, []string{""}, body)
	return []byte(strings.Join(squeeze(out), "\n") + "\n")
}

// nest returns the plain section's body with the old section's hand-written
// lines under their parents, after the sibling they followed or else last,
// and the hand-written lines whose parent it does not have.
func nest(old, plain []byte) (top, body []string) {
	body = lines(plain)[1:]
	all := lines(old)[1:]
	par := parents(all)
	data, urls := lineSet(plain), urlSet(plain)
	for i, line := range all {
		if normalize(line) != "" && !isHandWritten(line, data, urls) {
			continue
		}
		q := -1
		if par[i] >= 0 {
			q = find(body, all[par[i]])
		}
		if q < 0 {
			top = append(top, line)
			continue
		}
		end := subtreeEnd(body, q)
		at := end
		for j := i - 1; j > par[i]; j-- {
			if s := find(body[q+1:end], all[j]); par[j] == par[i] && s >= 0 {
				at = subtreeEnd(body, q+1+s)
				break
			}
		}
		body = slices.Insert(body, at, line)
	}
	return top, body
}

// parents returns the index of each line's parent: the nearest non-blank
// line above it with less indentation, or -1.
func parents(all []string) []int {
	par := make([]int, len(all))
	for i, line := range all {
		par[i] = -1
		for j := i - 1; j >= 0 && normalize(line) != ""; j-- {
			if normalize(all[j]) != "" && indent(all[j]) < indent(line) {
				par[i] = j
				break
			}
		}
	}
	return par
}

func indent(line string) int {
	return len(line) - len(strings.TrimLeft(line, " \t"))
}

// find returns the index of the first of all that is the same line as line,
// or -1.
func find(all []string, line string) int {
	return slices.IndexFunc(all, func(a string) bool { return same(a, line) })
}

// same reports whether a and b are the same line: the same text or a link to
// the same URL.
func same(a, b string) bool {
	n := normalize(b)
	return n != "" && (normalize(a) == n || hasAny(a, urlSet([]byte(b))))
}

// subtreeEnd returns the index after the i-th line and the lines below it
// that are indented more.
func subtreeEnd(all []string, i int) int {
	j := i + 1
	for j < len(all) && normalize(all[j]) != "" && indent(all[j]) > indent(all[i]) {
		j++
	}
	return j
}

// squeeze turns each run of blank lines into one and drops trailing ones.
func squeeze(in []string) []string {
	out := in[:0:0]
	for _, line := range in {
		if normalize(line) == "" && (len(out) == 0 || normalize(out[len(out)-1]) == "") {
			continue
		}
		out = append(out, line)
	}
	if n := len(out); n > 0 && normalize(out[n-1]) == "" {
		out = out[:n-1]
	}
	return out
}

// Merger merges a day's data into its report section with an LLM.
type Merger struct {
	Format   *Format
	LLM      llm.LLM // nil always uses the plain list
	Prompt   string  // the system prompt
	Language string  // the language to write in; empty leaves it to the prompt

	changes []diffs.Record // the day's commit changes, set by Merge
}

// Merged is a merged day section and how it was made.
type Merged struct {
	Section   []byte
	Generated []byte   // the lines of Section this merge wrote, not kept from before
	Fallback  bool     // the plain list was used
	Problems  []string // why the last answer was rejected, or the LLM's error
}

// Current is the day's report before a merge: the whole report file and the
// lines the day's last merge generated, nil when there are none.
type Current struct {
	Doc       []byte
	Generated []byte
}

// Merge returns the day's section merged into its section of cur.Doc.
func (m Merger) Merge(ctx context.Context, cur Current, day Day) (Merged, error) {
	plain, err := m.Format.RenderDay(day)
	if err != nil {
		return Merged{}, err
	}
	old := settle(findSection(cur.Doc, plain), plain, cur.Generated)
	m.changes = day.Diffs
	merged := m.merge(ctx, old, plain)
	merged.Generated = generatedLines(merged.Section, old, plain)
	return merged, nil
}

// merge asks the LLM for the merge of old and plain, falling back to the
// plain list.
func (m Merger) merge(ctx context.Context, old, plain []byte) Merged {
	if m.LLM == nil {
		return Merged{Section: Fallback(old, plain), Fallback: true}
	}
	prompt := m.userPrompt(old, plain)
	var problems []string
	for range 2 {
		if problems != nil {
			prompt += "\n\nYour last answer was rejected:\n- " + strings.Join(problems, "\n- ") +
				"\n\nAnswer again with the whole section."
		}
		answer, err := m.LLM.Complete(ctx, m.Prompt, prompt)
		if err != nil {
			return Merged{Section: Fallback(old, plain), Fallback: true, Problems: []string{err.Error()}}
		}
		section := []byte(strings.TrimSpace(answer) + "\n")
		problems = append(Validate(section, old, plain), quoted(section, old, m.changes)...)
		if len(problems) == 0 {
			return Merged{Section: section}
		}
	}
	return Merged{Section: Fallback(old, plain), Fallback: true, Problems: problems}
}

// generatedLines returns the lines of section that are not hand-written
// lines of old: the lines the merge generated.
func generatedLines(section, old, plain []byte) []byte {
	kept := map[string]bool{}
	for _, line := range handWritten(old, plain) {
		kept[normalize(line)] = true
	}
	var gen []string
	for _, line := range lines(section) {
		if !kept[normalize(line)] {
			gen = append(gen, line)
		}
	}
	return []byte(strings.Join(gen, "\n") + "\n")
}

// settle returns old without the lines an earlier merge generated that the
// data no longer has, a Done item whose meta changed renewed, and each indented
// hand-written line whose parent is gone moved to the top, with its subtree.
func settle(old, plain, generated []byte) []byte {
	all := lines(old)
	body := all[1:]
	par := parents(body)
	gen, data, urls := lineSet(generated), lineSet(plain), urlSet(plain)
	hand := func(i int) bool { return isHandWritten(body[i], data, urls) }
	stale := func(i int) bool { return hand(i) && gen[normalize(body[i])] }
	renewed := renew(body, plain, stale)
	cut := make([]int, len(body))
	var moved, rest []string
	for i, line := range body {
		switch p := par[i]; {
		case stale(i):
			continue
		case !hand(i):
		case p >= 0 && cut[p] > 0:
			cut[i] = cut[p]
		case indent(line) > 0 && (p < 0 || stale(p)):
			cut[i] = indent(line)
			if !isMarker(strings.Fields(line)[0]) {
				line = line[:cut[i]] + "- " + line[cut[i]:]
			}
		}
		if cut[i] > 0 {
			moved = append(moved, line[cut[i]:])
		} else {
			rest = append(rest, line)
		}
	}
	if len(rest) == len(body) && !renewed {
		return old
	}
	if moved != nil {
		moved = append([]string{""}, moved...)
	}
	return []byte(strings.Join(slices.Concat(all[:1], moved, rest), "\n") + "\n")
}

// titlePattern matches a Done item's start, "- **title**", before its meta.
var titlePattern = regexp.MustCompile(`^[-*+] (\*\*.+?\*\*)(?: · |$)`)

// itemTitle returns the bold title of a Done item line, or "".
func itemTitle(line string) string {
	if m := titlePattern.FindStringSubmatch(line); m != nil {
		return m[1]
	}
	return ""
}

// renew replaces each stale Done item of body with the item of plain that has
// its title and that body lacks, so the lines below it keep their parent. It
// reports whether it replaced any.
func renew(body []string, plain []byte, stale func(int) bool) bool {
	have := map[string]bool{}
	for _, line := range body {
		have[normalize(line)] = true
	}
	items := map[string]string{}
	for _, line := range lines(plain) {
		if t := itemTitle(line); t != "" && !have[normalize(line)] && items[t] == "" {
			items[t] = line
		}
	}
	renewed := false
	for i, line := range body {
		if t := itemTitle(line); items[t] != "" && stale(i) {
			body[i], renewed = items[t], true
			delete(items, t)
		}
	}
	return renewed
}

// userPrompt asks for the merge of the old section, if any, with plain.
func (m Merger) userPrompt(old, plain []byte) string {
	var b strings.Builder
	if m.Language != "" {
		b.WriteString("Write the section in " + m.Language + ".\n\n")
	}
	current := "(none)\n"
	if old != nil {
		current = string(old)
	}
	b.WriteString(changesContext(m.changes))
	b.WriteString("Current section:\n\n" + current + "\nData:\n\n" + string(plain))
	return b.String()
}
