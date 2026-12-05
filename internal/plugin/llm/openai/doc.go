// Package openai is the LLM plugin for OpenAI's Chat Completions API and the
// servers that copy it, such as OpenRouter, Groq, vLLM and LM Studio.
//
// The [llm] section with provider openai gives optionally an api_key, sent as
// a Bearer token and left out when empty, a model (gpt-4o-mini when empty) and
// a base_url (https://api.openai.com/v1 when empty), the URL the server's
// /chat/completions lives under. Each call posts the system prompt and one
// user message, asks for at most llm.MaxTokens tokens, times out after
// llm.Timeout, and returns the content of the first choice.
package openai
