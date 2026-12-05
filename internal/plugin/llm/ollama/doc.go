// Package ollama is the LLM plugin for a model served by Ollama.
//
// The [llm] section with provider ollama gives optionally a model (llama3.2
// when empty) and a base_url (http://localhost:11434 when empty); no key is
// sent. Each call posts the system prompt and one user message to /api/chat
// without streaming, asks for at most llm.MaxTokens tokens through
// num_predict, times out after llm.Timeout, and returns the reply's content.
package ollama
