package n8n_test

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	dtconfig "github.com/flockyn/devtrack/internal/config"
)

// builtins are the Node.js modules the Code nodes may require; the README
// asks for exactly these in NODE_FUNCTION_ALLOW_BUILTIN.
var builtins = []string{"crypto", "fs", "path"}

// runner runs a Code node's JavaScript as n8n's "Run Once for All Items" mode
// does, reading the codeRun from stdin and writing the returned items and the
// static data to stdout.
const runner = `
const input = JSON.parse(require('fs').readFileSync(0, 'utf8'));
if (input.now) {
  const RealDate = Date;
  const now = RealDate.parse(input.now);
  globalThis.Date = class extends RealDate {
    constructor(...args) { super(...(args.length ? args : [now])); }
    static now() { return now; }
  };
}
const only = (j) => new Proxy(j, {
  get: (o, k) => {
    if (typeof k === 'string' && !(k in o) && k !== 'toJSON' && k !== 'then') throw new Error('reads ' + k + ' from $input, which its input does not carry');
    return o[k];
  },
});
const wrap = (items, strict) => {
  const all = (items || []).map((j, i) => ({ json: strict ? only(j) : j, binary: (input.binary && input.binary[i]) ? { data: {} } : undefined }));
  return { first: () => all[0] };
};
const nodes = input.nodes || {};
const $ = (name) => {
  if (!(name in nodes)) throw new Error('node ' + name + ' has not run');
  return wrap(nodes[name]);
};
const staticData = input.staticData || {};
const allowed = new Set(input.builtins);
const req = (m) => { if (!allowed.has(m)) throw new Error('module not allowed: ' + m); return require(m); };
const self = { helpers: { getBinaryDataBuffer: async (i, prop) => Buffer.from(input.binary[i][prop], 'base64') } };
const AsyncFunction = Object.getPrototypeOf(async function () {}).constructor;
const $prevNode = { name: input.prevNode };
const fn = new AsyncFunction('$input', '$', '$prevNode', '$runIndex', '$getWorkflowStaticData', 'require', input.code);
fn.call(self, wrap(input.items, input.strict), $, $prevNode, input.runIndex || 0, () => staticData, req)
  .then((out) => process.stdout.write(JSON.stringify({ out: (out || []).map((o) => o.json), binary: (out || []).map((o) => o.binary || null), staticData })))
  .catch((e) => process.stdout.write(JSON.stringify({ error: String(e && e.stack || e) })));
`

// codeRun is the input of one Code node run.
type codeRun struct {
	Items      []map[string]any            `json:"items"`
	Nodes      map[string][]map[string]any `json:"nodes,omitempty"`
	Binary     []map[string][]byte         `json:"binary,omitempty"` // per item, by property
	RunIndex   int                         `json:"runIndex"`
	StaticData map[string]any              `json:"staticData,omitempty"`
	Now        string                      `json:"now,omitempty"`      // RFC 3339; empty: the real clock
	Strict     bool                        `json:"strict,omitempty"`   // reading a field the items lack throws
	PrevNode   string                      `json:"prevNode,omitempty"` // the node the items came from
}

// withConfig returns the Config node's output for a log repo at dir, as the
// nodes read it through $('Config').
func withConfig(dir string) map[string][]map[string]any {
	return map[string][]map[string]any{"Config": {{"config": config(dir)}}}
}

// codeResult is what a Code node run returned.
type codeResult struct {
	Out        []map[string]any            `json:"out"`
	Binary     []map[string]map[string]any `json:"binary"` // per item, by property
	StaticData map[string]any              `json:"staticData"`
	Error      string                      `json:"error"`
}

var nodePath = sync.OnceValues(func() (string, error) { return exec.LookPath("node") })

// nodeJS returns the node binary, skipping the test when there is none.
func nodeJS(t *testing.T) string {
	t.Helper()
	p, err := nodePath()
	if err != nil {
		t.Skip("Node.js is not installed")
	}
	return p
}

// runCode runs the JavaScript of the Code node called name in w and fails
// the test when it throws.
func runCode(t *testing.T, w workflow, name string, in codeRun) codeResult {
	t.Helper()
	res := tryCode(t, w, name, in)
	require.Empty(t, res.Error, "%s threw", name)
	return res
}

// tryCode runs the JavaScript of the Code node called name in w.
func tryCode(t *testing.T, w workflow, name string, in codeRun) codeResult {
	t.Helper()
	n := w.node(t, name)
	require.Equal(t, "n8n-nodes-base.code", n.Type, name)
	mode, _ := n.Parameters["mode"].(string)
	require.Contains(t, []string{"", "runOnceForAllItems"}, mode, name)
	src, _ := n.Parameters["jsCode"].(string)
	require.NotEmpty(t, src, name)
	var res codeResult
	runJS(t, runner, struct {
		codeRun
		Code     string   `json:"code"`
		Builtins []string `json:"builtins"`
	}{in, src, builtins}, &res)
	return res
}

// runJS runs script with Node.js, payload as JSON on stdin, and decodes the
// JSON it writes into out.
func runJS(t *testing.T, script string, payload, out any) {
	t.Helper()
	b, err := json.Marshal(payload)
	require.NoError(t, err)
	cmd := exec.Command(nodeJS(t), "-e", script)
	cmd.Stdin = bytes.NewReader(b)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	require.NoError(t, err, stderr.String())
	require.NoError(t, json.Unmarshal(stdout, out), string(stdout))
}

// Markers around the report helpers, the card formatting and the event
// folding pasted into several Code nodes.
const (
	sharedStart = "// ---- Shared with devtrack's report package"
	sharedEnd   = "// ---- end of shared code."
	cardStart   = "// ---- Card formatting shared by the Telegram report cards"
	cardEnd     = "// ---- end of card formatting."
	eventsStart = "// ---- Events, as devtrack's store reads a day"
	eventsEnd   = "// ---- end of event folding."
	driveStart  = "// ---- Drive copy formats"
	driveEnd    = "// ---- end of Drive copy formats."
)

// pasted returns the code between the markers start and end in src, or "".
func pasted(t *testing.T, src, start, end, where string) string {
	t.Helper()
	i := strings.Index(src, start)
	if i < 0 {
		return ""
	}
	j := strings.Index(src, end)
	require.Greater(t, j, i, where)
	return src[i:j]
}

func TestCopiedCodeStaysTheSame(t *testing.T) {
	t.Parallel()
	// n8n Code nodes cannot share functions, so some code is pasted into
	// several nodes; the copies must not drift apart.
	copies := map[string][]string{} // what was copied: the copies, by node
	for _, file := range workflowFiles {
		w := load(t, file)
		for _, n := range w.ofType("n8n-nodes-base.code") {
			src, _ := n.Parameters["jsCode"].(string)
			where := file + ": " + n.Name
			if c := pasted(t, src, sharedStart, sharedEnd, where); c != "" {
				copies["report helpers"] = append(copies["report helpers"], c)
			}
			if c := pasted(t, src, cardStart, cardEnd, where); c != "" {
				copies["card formatting"] = append(copies["card formatting"], c)
			}
			if c := pasted(t, src, eventsStart, eventsEnd, where); c != "" {
				copies["event folding"] = append(copies["event folding"], c)
			}
			if c := pasted(t, src, driveStart, driveEnd, where); c != "" {
				copies["Drive copy formats"] = append(copies["Drive copy formats"], c)
			}
			switch n.Name {
			case "Check signature":
				copies["signature check"] = append(copies["signature check"], src)
			case "Sign request", "Sign run", "Sign button":
				copies["request signing"] = append(copies["request signing"], src)
			}
		}
	}
	for what, want := range map[string]int{"report helpers": 3, "card formatting": 2, "event folding": 2, "Drive copy formats": 2, "signature check": 2, "request signing": 4} {
		require.Len(t, copies[what], want, what)
		for _, c := range copies[what][1:] {
			assert.Equal(t, copies[what][0], c, what)
		}
	}
}

func TestCodeNodesReadOnlyWhatTheirInputCarries(t *testing.T) {
	t.Parallel()
	// An Execute Command node hands on the command's result alone, so a Code
	// node after one must take anything else from the node that has it.
	day := "2026-12-01"
	dir := logRepo(t, reportCase{day: day, local: []string{"day.input.jsonl"}}, settings(t, "weekly-days"), "")
	checked := 0
	for _, file := range workflowFiles {
		w := load(t, file)
		for _, n := range w.ofType("n8n-nodes-base.code") {
			for _, from := range w.prev(n.Name) {
				if w.node(t, from).Type != "n8n-nodes-base.executeCommand" {
					continue
				}
				checked++
				in := loadDay(dir, day)
				if file == telegramFile && n.Name == "Add note" {
					in = addRun(dir, []map[string]any{{"command": "add", "arg": "Standup", "date": 1796116542}})
				}
				if file == dailyFile && n.Name == "Drive file" {
					_, in.Nodes = driveDir(t, publishedToml(t, dtconfig.DriveDocx))
				}
				res := tryCode(t, w, n.Name, in)
				assert.Empty(t, res.Error, "%s: %s after %s", file, n.Name, from)
			}
		}
	}
	assert.Equal(t, 4, checked)
}

// exprRunner evaluates an n8n expression ("=" then text with {{ }} parts)
// for one item, with $json, $(name), $workflow and $execution. A lone {{ }}
// gives its value as is.
const exprRunner = `
const input = JSON.parse(require('fs').readFileSync(0, 'utf8'));
const nodes = input.nodes || {};
const $ = (name) => {
  if (!(name in nodes)) throw new Error('node ' + name + ' has not run');
  return { first: () => ({ json: nodes[name][0] }) };
};
const $workflow = { name: input.workflow };
const $execution = { id: input.execution };
const run = (src) => new Function('$json', '$', '$workflow', '$execution', 'return (' + src + ');')(input.item, $, $workflow, $execution);
const text = input.expr.slice(1);
const lone = /^\{\{((?:(?!\}\})[\s\S])*)\}\}$/.exec(text);
const value = lone ? run(lone[1]) : text.replace(/\{\{([\s\S]*?)\}\}/g, (_, src) => String(run(src)));
process.stdout.write(JSON.stringify({ value }));
`

// evalExpr evaluates the n8n expression expr for item, with the outputs of
// the nodes that ran before.
func evalExpr(t *testing.T, expr string, item map[string]any, nodes map[string][]map[string]any) any {
	t.Helper()
	return evalIn(t, workflow{}, "", expr, item, nodes)
}

// evalIn evaluates expr as evalExpr does, in the execution id of w.
func evalIn(t *testing.T, w workflow, id, expr string, item map[string]any, nodes map[string][]map[string]any) any {
	t.Helper()
	require.True(t, strings.HasPrefix(expr, "="), "not an expression: %s", expr)
	var res struct {
		Value any `json:"value"`
	}
	runJS(t, exprRunner, map[string]any{"expr": expr, "item": item, "nodes": nodes, "workflow": w.Name, "execution": id}, &res)
	return res.Value
}
