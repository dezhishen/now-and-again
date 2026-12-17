package hook

import (
	"fmt"
	"sort"
	"sync"
)

// Registry keeps hooks indexed by event type. Each event's handler list is
// sorted by Priority ascending, then Name ascending.
type Registry struct {
	mu      sync.RWMutex
	byName  map[string]Handler
	byEvent map[EventType][]Handler
}

func NewRegistry() *Registry {
	return &Registry{
		byName:  make(map[string]Handler),
		byEvent: make(map[EventType][]Handler),
	}
}

func (r *Registry) Register(h Handler) {
	if h == nil {
		panic("hook: cannot register nil handler")
	}
	name := h.Name()
	if name == "" {
		panic("hook: handler name must not be empty")
	}
	events := h.Events()
	if len(events) == 0 {
		panic(fmt.Sprintf("hook: handler %q must declare at least one event", name))
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.byName[name]; exists {
		panic(fmt.Sprintf("hook: handler %q already registered", name))
	}
	r.byName[name] = h
	seen := make(map[EventType]struct{}, len(events))
	for _, event := range events {
		if _, exists := seen[event]; exists {
			continue
		}
		seen[event] = struct{}{}
		r.byEvent[event] = append(r.byEvent[event], h)
		sortHandlers(r.byEvent[event])
	}
}

func sortHandlers(handlers []Handler) {
	sort.SliceStable(handlers, func(i, j int) bool {
		if handlers[i].Priority() != handlers[j].Priority() {
			return handlers[i].Priority() < handlers[j].Priority()
		}
		return handlers[i].Name() < handlers[j].Name()
	})
}

func (r *Registry) Get(name string) Handler {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.byName[name]
}

func (r *Registry) ForEvent(event EventType) []Handler {
	r.mu.RLock()
	defer r.mu.RUnlock()
	list := r.byEvent[event]
	result := make([]Handler, len(list))
	copy(result, list)
	return result
}

func (r *Registry) All() []Handler {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]Handler, 0, len(r.byName))
	for _, h := range r.byName {
		result = append(result, h)
	}
	sortHandlers(result)
	return result
}
