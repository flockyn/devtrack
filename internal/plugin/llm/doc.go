// Package llm defines the LLM plugin: the [LLM] interface that turns a system
// prompt and a user prompt into text. LLM plugins register a factory under
// [github.com/flockyn/devtrack/internal/config.KindLLM] with plugin.Register
// and are built from the [llm] section, whose provider key names the plugin.
//
// Every plugin bounds a call to [Timeout] and its answer to [MaxTokens]
// tokens, so a slow or wordy model cannot hold up the daily run.
package llm
