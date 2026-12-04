package plugin

import (
	"fmt"
	"reflect"
	"sync"

	"github.com/flockyn/devtrack/internal/config"
)

// Factory builds a plugin from its config section.
type Factory func(config.Section) (any, error)

var registry = struct {
	sync.RWMutex
	factories map[config.Kind]map[string]Factory
}{factories: map[config.Kind]map[string]Factory{}}

// Register sets the spec and factory for the plugin called name in sections
// of kind, replacing any earlier one.
func Register(kind config.Kind, name string, spec config.Spec, build Factory) {
	config.Register(kind, name, spec)
	registry.Lock()
	defer registry.Unlock()
	if registry.factories[kind] == nil {
		registry.factories[kind] = map[string]Factory{}
	}
	registry.factories[kind][name] = build
}

// Build makes the plugin that section s of kind selects.
func Build[T any](kind config.Kind, s config.Section) (T, error) {
	var zero T
	sel := kind.Selector()
	name := s.String(sel)
	registry.RLock()
	build, ok := registry.factories[kind][name]
	registry.RUnlock()
	if !ok {
		return zero, fmt.Errorf("unknown %s %q", sel, name)
	}
	p, err := build(s)
	if err != nil {
		return zero, err
	}
	t, ok := p.(T)
	if !ok {
		return zero, fmt.Errorf("%s %q does not build a %s", sel, name, reflect.TypeFor[T]())
	}
	return t, nil
}
