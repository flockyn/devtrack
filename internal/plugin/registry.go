package plugin

import (
	"fmt"
	"reflect"
	"sync"

	"github.com/flockyn/devtrack/internal/config"
)

// Def is a plugin's config spec and the func that builds it from its section.
type Def struct {
	Spec config.Spec
	New  func(config.Section) (any, error)
}

var registry = struct {
	sync.RWMutex
	defs map[config.Kind]map[string]Def
}{defs: map[config.Kind]map[string]Def{}}

// Register sets the definition of the plugin called name in sections of kind,
// replacing any earlier one.
func Register(kind config.Kind, name string, def Def) {
	config.Register(kind, name, def.Spec)
	registry.Lock()
	defer registry.Unlock()
	if registry.defs[kind] == nil {
		registry.defs[kind] = map[string]Def{}
	}
	registry.defs[kind][name] = def
}

// Has reports whether a plugin called name is registered for kind.
func Has(kind config.Kind, name string) bool {
	registry.RLock()
	defer registry.RUnlock()
	_, ok := registry.defs[kind][name]
	return ok
}

// Build makes the plugin that section s of kind selects.
func Build[T any](kind config.Kind, s config.Section) (T, error) {
	var zero T
	sel := kind.Selector()
	name := s.String(sel)
	registry.RLock()
	def, ok := registry.defs[kind][name]
	registry.RUnlock()
	if !ok {
		return zero, fmt.Errorf("unknown %s %q", sel, name)
	}
	p, err := def.New(s)
	if err != nil {
		return zero, err
	}
	t, ok := p.(T)
	if !ok {
		return zero, fmt.Errorf("%s %q does not build a %s", sel, name, reflect.TypeFor[T]())
	}
	return t, nil
}
