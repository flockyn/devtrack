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
)

// builtins are the Node.js modules the Code nodes may require; the README
// asks for exactly these in NODE_FUNCTION_ALLOW_BUILTIN.
var builtins = []string{"crypto", "fs", "path"}

// runner runs one Code node's JavaScript the way n8n does in "Run Once for
// All Items" mode, with $input, $(name), $runIndex, $getWorkflowStaticData,
// this.helpers.getBinaryDataBuffer and a require limited to the allowed
// builtins. With "now" set, new Date() and Date.now() give that time. It reads
// the run from stdin and writes the returned items and the static data to
// stdout.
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
const wrap = (items) => {
  const all = (items || []).map((j, i) => ({ json: j, binary: (input.binary && input.binary[i]) ? { data: {} } : undefined }));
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
const fn = new AsyncFunction('$input', '$', '$runIndex', '$getWorkflowStaticData', 'require', input.code);
fn.call(self, wrap(input.items), $, input.runIndex || 0, () => staticData, req)
  .then((out) => process.stdout.write(JSON.stringify({ out: (out || []).map((o) => o.json), staticData })))
  .catch((e) => process.stdout.write(JSON.stringify({ error: String(e && e.stack || e) })));
`

// codeRun is the input of one Code node run.
type codeRun struct {
	Items      []map[string]any            `json:"items"`
	Nodes      map[string][]map[string]any `json:"nodes,omitempty"`
	Binary     []map[string][]byte         `json:"binary,omitempty"` // per item, by property
	RunIndex   int                         `json:"runIndex"`
	StaticData map[string]any              `json:"staticData,omitempty"`
	Now        string                      `json:"now,omitempty"` // RFC 3339; empty: the real clock
}

// withConfig returns the Config node's output for a log repo at dir, as the
// nodes read it through $('Config').
func withConfig(dir string) map[string][]map[string]any {
	return map[string][]map[string]any{"Config": {{"config": config(dir)}}}
}

// codeResult is what a Code node run returned.
type codeResult struct {
	Out        []map[string]any `json:"out"`
	StaticData map[string]any   `json:"staticData"`
	Error      string           `json:"error"`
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
	payload, err := json.Marshal(struct {
		codeRun
		Code     string   `json:"code"`
		Builtins []string `json:"builtins"`
	}{in, src, builtins})
	require.NoError(t, err)
	cmd := exec.Command(nodeJS(t), "-e", runner)
	cmd.Stdin = bytes.NewReader(payload)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	require.NoError(t, err, stderr.String())
	var res codeResult
	require.NoError(t, json.Unmarshal(out, &res), string(out))
	return res
}

// Markers around the report helpers pasted into several Code nodes.
const (
	sharedStart = "// ---- Shared with devtrack's report package"
	sharedEnd   = "// ---- end of shared code."
)

func TestCopiedCodeStaysTheSame(t *testing.T) {
	t.Parallel()
	// n8n Code nodes cannot share functions, so some code is pasted into
	// several nodes; the copies must not drift apart.
	copies := map[string][]string{} // what was copied: the copies, by node
	for _, file := range workflowFiles {
		w := load(t, file)
		for _, n := range w.ofType("n8n-nodes-base.code") {
			src, _ := n.Parameters["jsCode"].(string)
			if start := strings.Index(src, sharedStart); start >= 0 {
				end := strings.Index(src, sharedEnd)
				require.Greater(t, end, start, "%s: %s", file, n.Name)
				copies["report helpers"] = append(copies["report helpers"], src[start:end])
			}
			switch n.Name {
			case "Check signature":
				copies["signature check"] = append(copies["signature check"], src)
			case "Sign request", "Sign run", "Sign button":
				copies["request signing"] = append(copies["request signing"], src)
			}
		}
	}
	for what, want := range map[string]int{"report helpers": 3, "signature check": 2, "request signing": 3} {
		require.Len(t, copies[what], want, what)
		for _, c := range copies[what][1:] {
			assert.Equal(t, copies[what][0], c, what)
		}
	}
}

// exprRunner evaluates an n8n expression ("=" then text with {{ }} parts)
// for one item, with $json and $(name). A lone {{ }} gives its value as is.
const exprRunner = `
const input = JSON.parse(require('fs').readFileSync(0, 'utf8'));
const nodes = input.nodes || {};
const $ = (name) => {
  if (!(name in nodes)) throw new Error('node ' + name + ' has not run');
  return { first: () => ({ json: nodes[name][0] }) };
};
const run = (src) => new Function('$json', '$', 'return (' + src + ');')(input.item, $);
const text = input.expr.slice(1);
const lone = /^\{\{([\s\S]*?)\}\}$/.exec(text);
const value = lone ? run(lone[1]) : text.replace(/\{\{([\s\S]*?)\}\}/g, (_, src) => String(run(src)));
process.stdout.write(JSON.stringify({ value }));
`

// evalExpr evaluates the n8n expression expr for item, with the outputs of
// the nodes that ran before.
func evalExpr(t *testing.T, expr string, item map[string]any, nodes map[string][]map[string]any) any {
	t.Helper()
	require.True(t, strings.HasPrefix(expr, "="), "not an expression: %s", expr)
	payload, err := json.Marshal(map[string]any{"expr": expr, "item": item, "nodes": nodes})
	require.NoError(t, err)
	cmd := exec.Command(nodeJS(t), "-e", exprRunner)
	cmd.Stdin = bytes.NewReader(payload)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	require.NoError(t, err, "%s: %s", expr, stderr.String())
	var res struct {
		Value any `json:"value"`
	}
	require.NoError(t, json.Unmarshal(out, &res), string(out))
	return res.Value
}
