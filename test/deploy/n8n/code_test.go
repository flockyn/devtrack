package n8n_test

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/require"
)

// builtins are the Node.js modules the Code nodes may require; the README
// asks for exactly these in NODE_FUNCTION_ALLOW_BUILTIN.
var builtins = []string{"crypto", "fs", "path"}

// runner runs one Code node's JavaScript the way n8n does in "Run Once for
// All Items" mode, with $input, $json, $(name), $runIndex,
// $getWorkflowStaticData, this.helpers.getBinaryDataBuffer and a require
// limited to the allowed builtins. It reads the run from stdin and writes the
// returned items and the static data to stdout.
const runner = `
const input = JSON.parse(require('fs').readFileSync(0, 'utf8'));
const wrap = (items) => {
  const all = (items || []).map((j, i) => ({ json: j, binary: (input.binary && input.binary[i]) ? { data: {} } : undefined }));
  return { all: () => all, first: () => all[0], last: () => all[all.length - 1], item: all[0] };
};
const nodes = input.nodes || {};
const $ = (name) => {
  if (!(name in nodes)) throw new Error('node ' + name + ' has not run');
  return { ...wrap(nodes[name]), isExecuted: true };
};
const items = wrap(input.items);
const staticData = input.staticData || {};
const allowed = new Set(input.builtins);
const req = (m) => { if (!allowed.has(m)) throw new Error('module not allowed: ' + m); return require(m); };
const self = { helpers: { getBinaryDataBuffer: async (i, prop) => Buffer.from(input.binary[i][prop], 'base64') } };
const AsyncFunction = Object.getPrototypeOf(async function () {}).constructor;
const fn = new AsyncFunction('$input', '$', '$json', '$runIndex', '$getWorkflowStaticData', 'require', input.code);
fn.call(self, items, $, items.first() && items.first().json, input.runIndex || 0, () => staticData, req)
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
}

// codeResult is what a Code node run returned.
type codeResult struct {
	Out        []map[string]any `json:"out"`
	StaticData map[string]any   `json:"staticData"`
	Error      string           `json:"error"`
}

// nodeJS returns the node binary, skipping the test when there is none.
func nodeJS(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath("node")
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
