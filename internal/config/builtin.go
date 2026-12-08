package config

import "fmt"

func init() {
	registerHosts()
	registerLLMs()
	registerOutputs()
}

func registerHosts() {
	host := func(required ...string) Spec {
		return Spec{
			Keys:     map[string]ValueType{"url": TypeURL, "token": TypeSecret, "requires_vpn": TypeBool, "ssl_verify": TypeBool, "mine": TypeBool},
			Required: required,
		}
	}
	Register(KindHost, "gitlab", host("url", "token"))
	Register(KindHost, "github", host("token"))
}

func registerLLMs() {
	llm := func(required ...string) Spec {
		return Spec{
			Keys: map[string]ValueType{
				"model": TypeString, "api_key": TypeSecret, "base_url": TypeURL, "language": TypeString,
			},
			Required: required,
		}
	}
	Register(KindLLM, "anthropic", llm("api_key"))
	Register(KindLLM, "openai", llm())
	Register(KindLLM, "ollama", llm())
}

func registerOutputs() {
	Register(KindOutput, "telegram", Spec{
		Keys:     map[string]ValueType{"token": TypeSecret, "chat_id": TypeInt, "base_url": TypeURL},
		Required: []string{"token", "chat_id"},
	})
	Register(KindOutput, "gdrive", Spec{
		Keys: map[string]ValueType{
			"folder": TypeString, "format": TypeString, "client_id": TypeString, "client_secret": TypeSecret,
		},
		Required: []string{"client_id", "client_secret"},
		Validate: validateGDrive,
	})
	Register(KindOutput, "webhook", Spec{
		Keys:     map[string]ValueType{"url": TypeURL, "secret": TypeSecret},
		Required: []string{"url"},
	})
	Register(KindOutput, "file", Spec{
		Keys:     map[string]ValueType{"path": TypeString},
		Required: []string{"path"},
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
