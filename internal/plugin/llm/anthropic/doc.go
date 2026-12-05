// Package anthropic is the LLM plugin for Anthropic's Messages API.
//
// The [llm] section with provider anthropic gives an api_key, sent in the
// x-api-key header, and optionally a model (claude-sonnet-5-5 when empty) and
// a base_url (https://api.anthropic.com when empty). Each call posts one user
// message with the system prompt to /v1/messages, asks for at most
// llm.MaxTokens tokens, times out after llm.Timeout, and returns the text
// blocks of the reply joined together.
package anthropic
