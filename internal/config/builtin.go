package config

import "fmt"

func init() {
	registerHosts()
	registerLLMs()
	registerOutputs()
}

func registerHosts() {
	host := func(url string, required ...string) Spec {
		return Spec{
			Keys:     map[string]ValueType{"url": TypeURL, "token": TypeSecret, "requires_vpn": TypeBool, "ssl_verify": TypeBool, "mine": TypeBool},
			Required: required,
			About: map[string]string{
				"url":          url,
				"token":        "A token that can read the merge and pull requests.",
				"requires_vpn": "Only reachable over a VPN: a run waits for it until schedule.wait_deadline.",
				"ssl_verify":   "false skips the certificate check; the token then goes to whoever answers.",
				"mine":         "Also look up the requests you opened, merged, reviewed or approved that day.",
			},
			Defaults: map[string]any{"requires_vpn": false, "ssl_verify": true, "mine": false},
		}
	}
	Register(KindHost, "gitlab", host("Base URL, such as https://gitlab.example.com.", "url", "token"))
	Register(KindHost, "github", host("Base URL of GitHub Enterprise Server; leave it out for github.com.", "token"))
}

// registerLLMs registers the LLM plugins' specs. Their defaults copy each
// plugin's DefaultModel and DefaultBaseURL, which its tests hold to these.
func registerLLMs() {
	llm := func(model, baseURL string, required ...string) Spec {
		return Spec{
			Keys: map[string]ValueType{
				"model": TypeString, "api_key": TypeSecret, "base_url": TypeURL, "language": TypeString,
			},
			Required: required,
			About: map[string]string{
				"model":    "Model name.",
				"api_key":  "API key.",
				"base_url": "API URL.",
				"language": "Language to write the report in, such as English.",
			},
			Defaults: map[string]any{"model": model, "base_url": baseURL, "language": "the prompt's"},
		}
	}
	Register(KindLLM, "anthropic", llm("claude-sonnet-5-5", "https://api.anthropic.com", "api_key"))
	Register(KindLLM, "openai", llm("gpt-4o-mini", "https://api.openai.com/v1"))
	Register(KindLLM, "ollama", llm("llama3.2", "http://localhost:11434"))
}

func registerOutputs() {
	Register(KindOutput, "telegram", Spec{
		Keys:     map[string]ValueType{"token": TypeSecret, "chat_id": TypeInt, "base_url": TypeURL},
		Required: []string{"token", "chat_id"},
		About: map[string]string{
			"token":    "The bot's token, from @BotFather.",
			"chat_id":  "The chat to send to and answer, a number.",
			"base_url": "Bot API URL.",
		},
		Defaults: map[string]any{"base_url": "https://api.telegram.org"},
	})
	Register(KindOutput, "gdrive", Spec{
		Keys: map[string]ValueType{
			"folder": TypeString, "format": TypeString, "client_id": TypeString, "client_secret": TypeSecret,
		},
		Required: []string{"client_id", "client_secret"},
		Validate: validateGDrive,
		About: map[string]string{
			"folder":        "Folder path, a pattern like report.filename; made when missing.",
			"format":        "docx for a Word copy, or md.",
			"client_id":     "Your Google OAuth desktop client's id.",
			"client_secret": "That client's secret; then run devtrack auth gdrive once.",
		},
		Defaults: map[string]any{"folder": "My Drive", "format": "docx"},
	})
	Register(KindOutput, "webhook", Spec{
		Keys:     map[string]ValueType{"url": TypeURL, "secret": TypeSecret},
		Required: []string{"url"},
		About: map[string]string{
			"url":    "URL to POST the report to as JSON.",
			"secret": "Signs the body in the X-DevTrack-Signature header.",
		},
	})
	Register(KindOutput, "file", Spec{
		Keys:     map[string]ValueType{"path": TypeString},
		Required: []string{"path"},
		About:    map[string]string{"path": "Folder to copy the report file into."},
	})
}

func validateGDrive(s Section) error {
	switch f := s.String("format"); f {
	case "", "docx", "md":
		return nil
	default:
		return &KeyError{Key: "format", Err: fmt.Errorf("%q is not a format; use docx or md", f)}
	}
}
