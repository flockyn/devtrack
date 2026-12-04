package config

import (
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/pelletier/go-toml/v2"
)

// Show writes the config as TOML, defaults included and secrets masked.
func (c *Config) Show(w io.Writer) error {
	enc := toml.NewEncoder(w).SetIndentTables(false)
	if err := enc.Encode(c.Masked()); err != nil {
		return fmt.Errorf("show config: %w", err)
	}
	return nil
}

// Masked returns a copy of c that is safe to print: secrets become Mask
// unless they are env:NAME references, and URLs lose their passwords.
func (c *Config) Masked() *Config {
	m := *c
	m.LogRepo.Remote = redactURL(c.LogRepo.Remote)
	m.Pipeline.Remote.Webhook = redactURL(c.Pipeline.Remote.Webhook)
	m.Pipeline.Remote.Secret = c.Pipeline.Remote.Secret.Masked()
	m.Hosts = maskSections(KindHost, c.Hosts)
	m.LLM = maskSection(KindLLM, c.LLM)
	m.Outputs = maskSections(KindOutput, c.Outputs)
	return &m
}

func maskSections(kind Kind, list []Section) []Section {
	if list == nil {
		return nil
	}
	out := make([]Section, len(list))
	for i, s := range list {
		out[i] = maskSection(kind, s)
	}
	return out
}

// maskSection masks by the plugin's spec. Without a spec every string is
// masked, since any of them could be a secret.
func maskSection(kind Kind, s Section) Section {
	if s == nil {
		return nil
	}
	out := maps.Clone(s)
	spec, known := Lookup(kind, s.String(kind.Selector()))
	for key, v := range s {
		str, ok := v.(string)
		if !ok || key == kind.Selector() {
			continue
		}
		switch vt, listed := spec.Keys[key]; {
		case !known || !listed || vt == TypeSecret:
			out[key] = string(Secret(str).Masked())
		case vt == TypeURL:
			out[key] = redactURL(str)
		}
	}
	return out
}

// CheckSecrets resolves every env:NAME reference through lookup and reports
// the ones whose variable is unset or empty.
func (c *Config) CheckSecrets(lookup func(string) (string, bool)) error {
	ps := &problems{pos: c.pos}
	check := func(key string, s Secret) {
		if _, err := s.Value(lookup); err != nil {
			ps.add(key, "%v", err)
		}
	}
	check("pipeline.remote.secret", c.Pipeline.Remote.Secret)
	each := func(kind Kind, path string, s Section) {
		spec, _ := Lookup(kind, s.String(kind.Selector()))
		for _, key := range slices.Sorted(maps.Keys(spec.Keys)) {
			if spec.Keys[key] == TypeSecret {
				check(join(path, key), s.Secret(key))
			}
		}
	}
	for i, s := range c.Hosts {
		each(KindHost, fmt.Sprintf("hosts[%d]", i), s)
	}
	if c.LLM != nil {
		each(KindLLM, "llm", c.LLM)
	}
	for i, s := range c.Outputs {
		each(KindOutput, fmt.Sprintf("outputs[%d]", i), s)
	}
	return ps.err(c.file)
}
