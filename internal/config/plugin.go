package config

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// Kind names a config section that plugins fill.
type Kind string

// Plugin section kinds.
const (
	KindHost   Kind = "hosts"
	KindLLM    Kind = "llm"
	KindOutput Kind = "outputs"
)

// Selector returns the key that names the plugin in a section of this kind.
func (k Kind) Selector() string {
	if k == KindLLM {
		return "provider"
	}
	return "type"
}

// ValueType is the type a plugin key holds.
type ValueType int

// Value types of plugin keys.
const (
	TypeString  ValueType = iota // a string
	TypeSecret                   // a string that may be an env:NAME reference; masked when shown
	TypeURL                      // an http or https URL; a password in it is masked when shown
	TypeInt                      // an integer
	TypeBool                     // true or false
	TypeStrings                  // an array of strings
	TypeChoice                   // one of a field's choices
	TypeChoices                  // an array of some of a field's choices
	TypeMap                      // a table of strings
)

// Spec describes the keys a plugin accepts in its section.
type Spec struct {
	Keys     map[string]ValueType // every key besides the selector
	Required []string             // keys that must be present
	About    map[string]string    // each key's one-line description
	Defaults map[string]any       // what a key is when unset, as Settings shows it
	// Validate, when set, runs after the keys and types check out. Return a
	// *KeyError to point at a key.
	Validate func(Section) error
}

// KeyError is a Spec.Validate error about one key of the section.
type KeyError struct {
	Key string
	Err error
}

// Error returns the key and the problem.
func (e *KeyError) Error() string { return e.Key + ": " + e.Err.Error() }

// Unwrap returns the problem.
func (e *KeyError) Unwrap() error { return e.Err }

var registry = struct {
	sync.RWMutex
	specs map[Kind]map[string]Spec
}{specs: map[Kind]map[string]Spec{}}

// Register sets the spec for the plugin called name in sections of kind,
// replacing any earlier one.
func Register(kind Kind, name string, spec Spec) {
	registry.Lock()
	defer registry.Unlock()
	if registry.specs[kind] == nil {
		registry.specs[kind] = map[string]Spec{}
	}
	registry.specs[kind][name] = spec
}

// Lookup returns the spec registered for name in sections of kind.
func Lookup(kind Kind, name string) (Spec, bool) {
	registry.RLock()
	defer registry.RUnlock()
	spec, ok := registry.specs[kind][name]
	return spec, ok
}

// Names returns the sorted plugin names registered for kind.
func Names(kind Kind) []string {
	registry.RLock()
	defer registry.RUnlock()
	names := make([]string, 0, len(registry.specs[kind]))
	for name := range registry.specs[kind] {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Section is one plugin's table, as decoded from TOML.
type Section map[string]any

// String returns the string at key, or "" when it is missing.
func (s Section) String(key string) string {
	v, _ := s[key].(string)
	return v
}

// Secret returns the secret at key.
func (s Section) Secret(key string) Secret {
	return Secret(s.String(key))
}

// Int returns the integer at key, or 0 when it is missing.
func (s Section) Int(key string) int64 {
	v, _ := s[key].(int64)
	return v
}

// Bool returns the boolean at key, or false when it is missing.
func (s Section) Bool(key string) bool {
	v, _ := s[key].(bool)
	return v
}

// BoolOr returns the boolean at key, or def when it is missing.
func (s Section) BoolOr(key string, def bool) bool {
	if v, ok := s[key].(bool); ok {
		return v
	}
	return def
}

// Strings returns the strings at key, or nil when it is missing.
func (s Section) Strings(key string) []string {
	items, _ := s[key].([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		if str, ok := item.(string); ok {
			out = append(out, str)
		}
	}
	return out
}

// sectionCheck validates one plugin section found at path.
type sectionCheck struct {
	ps   *problems
	kind Kind
	path string
}

func (c sectionCheck) run(s Section) {
	sel := c.kind.Selector()
	name, ok := s[sel].(string)
	if !ok || name == "" {
		c.ps.add(c.path, "missing %s; one of: %s", sel, strings.Join(Names(c.kind), ", "))
		return
	}
	spec, ok := Lookup(c.kind, name)
	if !ok {
		c.ps.add(join(c.path, sel), "unknown %s %q; one of: %s", sel, name, strings.Join(Names(c.kind), ", "))
		return
	}
	before := len(c.ps.list)
	c.keys(s, spec)
	if len(c.ps.list) > before || spec.Validate == nil {
		return
	}
	if err := spec.Validate(s); err != nil {
		var ke *KeyError
		if errors.As(err, &ke) {
			c.ps.add(join(c.path, ke.Key), "%v", ke.Err)
		} else {
			c.ps.add(c.path, "%v", err)
		}
	}
}

func (c sectionCheck) keys(s Section, spec Spec) {
	for _, key := range slices.Sorted(maps.Keys(s)) {
		if key == c.kind.Selector() {
			continue
		}
		vt, ok := spec.Keys[key]
		if !ok {
			c.ps.add(join(c.path, key), "unknown key")
			continue
		}
		if err := checkValue(vt, s[key]); err != nil {
			c.ps.add(join(c.path, key), "%v", err)
		}
	}
	for _, key := range spec.Required {
		if v, ok := s[key]; !ok || v == "" {
			c.ps.add(join(c.path, key), "missing; this key is required")
		}
	}
}

func checkValue(vt ValueType, v any) error {
	switch vt {
	case TypeInt:
		if _, ok := v.(int64); !ok {
			return fmt.Errorf("want an integer, got %s", describe(v))
		}
	case TypeBool:
		if _, ok := v.(bool); !ok {
			return fmt.Errorf("want true or false, got %s", describe(v))
		}
	case TypeStrings:
		return checkStrings(v)
	default:
		return checkText(vt, v)
	}
	return nil
}

func checkStrings(v any) error {
	items, ok := v.([]any)
	if !ok {
		return fmt.Errorf("want an array of strings, got %s", describe(v))
	}
	for _, item := range items {
		if _, ok := item.(string); !ok {
			return fmt.Errorf("want an array of strings, got %s", describe(item))
		}
	}
	return nil
}

func checkText(vt ValueType, v any) error {
	s, ok := v.(string)
	if !ok {
		return fmt.Errorf("want a string, got %s", describe(v))
	}
	switch vt {
	case TypeSecret:
		return Secret(s).check()
	case TypeURL:
		if s == "" {
			return nil
		}
		return checkURL(s)
	}
	return nil
}

// describe formats a decoded value for a message, quoting strings.
func describe(v any) string {
	if s, ok := v.(string); ok {
		return strconv.Quote(s)
	}
	return fmt.Sprint(v)
}
