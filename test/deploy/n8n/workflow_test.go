package n8n_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Workflow files shipped in deploy/n8n.
const (
	dailyFile    = "daily.json"
	decisionFile = "decision.json"
	fallbackFile = "fallback.json"
	githubFile   = "github.json"
	telegramFile = "telegram.json"
)

var workflowFiles = []string{dailyFile, decisionFile, fallbackFile, githubFile, telegramFile}

// workflow is the part of an n8n workflow export the tests read.
type workflow struct {
	Name        string                               `json:"name"`
	Nodes       []node                               `json:"nodes"`
	Connections map[string]map[string][][]connection `json:"connections"`
	Settings    map[string]any                       `json:"settings"`

	raw []byte // the file as exported
}

type node struct {
	ID          string                     `json:"id"`
	Name        string                     `json:"name"`
	Type        string                     `json:"type"`
	TypeVersion float64                    `json:"typeVersion"`
	Position    []float64                  `json:"position"`
	Parameters  map[string]any             `json:"parameters"`
	Credentials map[string]json.RawMessage `json:"credentials"`
	WebhookID   string                     `json:"webhookId"`
	OnError     string                     `json:"onError"`
	RetryOnFail bool                       `json:"retryOnFail"`
	MaxTries    float64                    `json:"maxTries"`

	AlwaysOutputData bool `json:"alwaysOutputData"`
}

type connection struct {
	Node  string `json:"node"`
	Type  string `json:"type"`
	Index int    `json:"index"`
}

// deployDir returns the absolute path of deploy/n8n.
func deployDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "..", "deploy", "n8n"))
	require.NoError(t, err)
	return dir
}

// load reads and parses the workflow file name.
func load(t *testing.T, name string) workflow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(deployDir(t), name))
	require.NoError(t, err)
	w := workflow{raw: b}
	require.NoError(t, json.Unmarshal(b, &w), name)
	return w
}

// node returns the node called name.
func (w workflow) node(t *testing.T, name string) node {
	t.Helper()
	i := slices.IndexFunc(w.Nodes, func(n node) bool { return n.Name == name })
	require.GreaterOrEqual(t, i, 0, "%s has no node %q", w.Name, name)
	return w.Nodes[i]
}

// ofType returns the nodes of type typ.
func (w workflow) ofType(typ string) []node {
	var out []node
	for _, n := range w.Nodes {
		if n.Type == typ {
			out = append(out, n)
		}
	}
	return out
}

// next returns the names of the nodes connected to the main output out of from.
func (w workflow) next(from string, out int) []string {
	outs := w.Connections[from]["main"]
	if out >= len(outs) {
		return nil
	}
	var names []string
	for _, c := range outs[out] {
		names = append(names, c.Node)
	}
	return names
}

// prev returns the names of the nodes whose main outputs connect to name.
func (w workflow) prev(name string) []string {
	var names []string
	for from, outs := range w.Connections {
		for _, out := range outs["main"] {
			if slices.ContainsFunc(out, func(c connection) bool { return c.Node == name }) {
				names = append(names, from)
				break
			}
		}
	}
	return names
}

func TestWorkflowsAreImportable(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(deployDir(t))
	require.NoError(t, err)
	var found []string
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".json" {
			found = append(found, e.Name())
		}
	}
	assert.ElementsMatch(t, workflowFiles, found)

	for _, name := range workflowFiles {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := load(t, name)
			assert.NotEmpty(t, w.Name)
			require.NotEmpty(t, w.Nodes)
			names, ids := map[string]bool{}, map[string]bool{}
			for _, n := range w.Nodes {
				assert.NotEmpty(t, n.Name)
				assert.False(t, names[n.Name], "repeated node name %q", n.Name)
				assert.False(t, ids[n.ID], "repeated node id %q", n.ID)
				names[n.Name], ids[n.ID] = true, true
				assert.NotEmpty(t, n.ID, n.Name)
				assert.Regexp(t, `^(n8n-nodes-base|@n8n/n8n-nodes-langchain)\.\w+$`, n.Type, n.Name)
				assert.Positive(t, n.TypeVersion, n.Name)
				assert.Len(t, n.Position, 2, n.Name)
				assert.NotNil(t, n.Parameters, n.Name)
			}
			for from, outs := range w.Connections {
				assert.True(t, names[from], "connection from unknown node %q", from)
				for _, out := range outs["main"] {
					for _, c := range out {
						assert.True(t, names[c.Node], "connection from %q to unknown node %q", from, c.Node)
						assert.Equal(t, "main", c.Type)
					}
				}
			}
			assert.Equal(t, "v1", w.Settings["executionOrder"])
		})
	}
}

// TestNodesWithAnErrorOutputDoNotAlwaysOutputData checks that a failed node
// fires only its error output: n8n also fires an empty regular output when
// the node always outputs data.
func TestNodesWithAnErrorOutputDoNotAlwaysOutputData(t *testing.T) {
	t.Parallel()
	for _, name := range workflowFiles {
		for _, n := range load(t, name).Nodes {
			if n.OnError == "continueErrorOutput" {
				assert.False(t, n.AlwaysOutputData, "%s: %s", name, n.Name)
			}
		}
	}
}
