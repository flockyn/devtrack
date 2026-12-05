package fixtures

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// ModelLine is the line the fake chat model adds to every section it writes.
const ModelLine = "- Summarised by the model"

// NewChatModel starts a fake OpenAI-compatible Chat Completions API, closed
// when t ends, and returns its base URL. It answers with the data section of
// the report prompt followed by [ModelLine].
func NewChatModel(t testing.TB) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if r.URL.Path != "/chat/completions" || json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Messages) == 0 {
			http.Error(w, `{"error":{"message":"bad request"}}`, http.StatusBadRequest)
			return
		}
		_, data, _ := strings.Cut(req.Messages[len(req.Messages)-1].Content, "Data:\n\n")
		answer := strings.TrimSpace(data) + "\n" + ModelLine + "\n"
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": answer}}},
		})
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}
