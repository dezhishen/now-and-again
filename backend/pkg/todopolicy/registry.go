package todopolicy

import (
	"fmt"
	"sort"
	"sync"
)

// Registry is a thread-safe strategy registry.
type Registry struct {
	mu         sync.RWMutex
	strategies map[string]Strategy
}

// NewRegistry creates an empty strategy registry.
func NewRegistry() *Registry {
	return &Registry{strategies: make(map[string]Strategy)}
}

// Register adds a strategy. Panics on nil, empty name, or duplicate name.
func (r *Registry) Register(s Strategy) {
	if s == nil {
		panic("todopolicy: cannot register nil strategy")
	}
	name := s.Name()
	if name == "" {
		panic("todopolicy: strategy name must not be empty")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.strategies[name]; exists {
		panic(fmt.Sprintf("todopolicy: strategy %q already registered", name))
	}
	r.strategies[name] = s
}

// Get returns the strategy registered under name, or nil.
func (r *Registry) Get(name string) Strategy {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.strategies[name]
}

// IsRegistered reports whether name is registered.
func (r *Registry) IsRegistered(name string) bool {
	return r.Get(name) != nil
}

// All returns registered strategies sorted by name.
func (r *Registry) All() []Strategy {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]Strategy, 0, len(r.strategies))
	for _, s := range r.strategies {
		result = append(result, s)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name() < result[j].Name() })
	return result
}

// Resolve returns the requested strategy; empty or unknown names fall back to
// the default strategy.
func (r *Registry) Resolve(name string) Strategy {
	if name == "" {
		return r.Get(DefaultStrategy)
	}
	if s := r.Get(name); s != nil {
		return s
	}
	return r.Get(DefaultStrategy)
}

// ─── package-level convenience ──────────────────────────────────

var defaultRegistry = NewRegistry()

// Register adds s to the default package registry. Plugins call this from init().
func Register(s Strategy) { defaultRegistry.Register(s) }

// Get returns the registered strategy or nil.
func Get(name string) Strategy { return defaultRegistry.Get(name) }

// IsRegistered reports whether name is registered.
func IsRegistered(name string) bool { return defaultRegistry.IsRegistered(name) }

// All returns all registered strategies sorted by name.
func All() []Strategy { return defaultRegistry.All() }

// Resolve returns the requested strategy, falling back to DefaultStrategy.
func Resolve(name string) Strategy { return defaultRegistry.Resolve(name) }
