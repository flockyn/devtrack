package fixtures

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// N8n paths of the fake receiver.
const (
	N8nWebhookPath  = "/webhook/devtrack/daily"
	N8nDecisionPath = "/webhook/devtrack/decision"
)

// N8n is a fake n8n receiver. It accepts webhook calls and decision polls
// whose signature header matches sign, answering 401 otherwise, records the
// accepted webhook bodies and serves queued decisions, one per poll.
type N8n struct {
	*httptest.Server

	mu        sync.Mutex
	received  [][]byte
	decisions []string
	polls     []string
}

// NewN8n starts a fake n8n that checks signatures with sign; it is closed
// when t ends.
func NewN8n(t *testing.T, header string, sign func(body []byte) string) *N8n {
	t.Helper()
	n := &N8n{}
	n.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == N8nWebhookPath:
			if r.Header.Get(header) != sign(body) {
				http.Error(w, "bad signature", http.StatusUnauthorized)
				return
			}
			n.mu.Lock()
			n.received = append(n.received, body)
			n.mu.Unlock()
		case r.Method == http.MethodGet && r.URL.Path == N8nDecisionPath:
			if r.Header.Get(header) != sign([]byte(r.URL.RawQuery)) {
				http.Error(w, "bad signature", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"decision": n.next(r.URL.RawQuery)})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(n.Close)
	return n
}

// Webhook returns the URL of the fake webhook.
func (n *N8n) Webhook() string { return n.URL + N8nWebhookPath }

// Decide queues answers for the next decision polls: "skip", "keep" or ""
// for none yet. Polls past the queue get no answer.
func (n *N8n) Decide(answers ...string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.decisions = append(n.decisions, answers...)
}

// Received returns the bodies of the accepted webhook calls.
func (n *N8n) Received() [][]byte {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([][]byte(nil), n.received...)
}

// Polls returns the query of each accepted decision poll.
func (n *N8n) Polls() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.polls...)
}

// next records a poll with query and pops the next queued decision.
func (n *N8n) next(query string) string {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.polls = append(n.polls, query)
	if len(n.decisions) == 0 {
		return ""
	}
	d := n.decisions[0]
	n.decisions = n.decisions[1:]
	return d
}
