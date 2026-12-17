// Package taskui holds CLI-side task-kind presentation and interactive
// extension points. Task kinds register themselves from init() so the core
// command flow never branches on concrete kind names.
package taskui

import (
	"fmt"
	"sort"
	"sync"
)

// PromptFunc is the CLI prompt callback used by interactive builders.
type PromptFunc func(label, hint, defaultVal string) string

// KindUI is the minimal metadata every task-kind UI plugin provides.
type KindUI interface {
	Kind() string
	Label() string
	MenuLabel() string
	Icon() string
	Order() int
}

// InteractiveExtraBuilder collects kind-specific extra data in interactive
// task creation. Returning nil means the user did not configure extra data.
type InteractiveExtraBuilder interface {
	BuildExtra(prompt PromptFunc) interface{}
	EmptyExtraMessage() string
}

// NestedExtraBuilder builds kind-specific extra data when this kind is used as
// a branch task or a chain step.
type NestedExtraBuilder interface {
	BuildNestedExtra(prompt PromptFunc) interface{}
}

// SummaryPrinter renders kind-specific extra in the confirmation summary.
type SummaryPrinter interface {
	PrintSummary(extra interface{})
}

// NestedInfoPrinter renders kind-specific nested details in `task info`.
type NestedInfoPrinter interface {
	PrintInfo(extra map[string]interface{})
}

// Registry is a thread-safe task-kind UI registry.
type Registry struct {
	mu          sync.RWMutex
	uIs         map[string]KindUI
	defaultKind string
}

func NewRegistry() *Registry {
	return &Registry{uIs: make(map[string]KindUI)}
}

// Register adds a kind UI plugin. Panics on nil, empty kind, or duplicate.
func (r *Registry) Register(ui KindUI) {
	if ui == nil {
		panic("taskui: cannot register nil kind UI")
	}
	kind := ui.Kind()
	if kind == "" {
		panic("taskui: kind must not be empty")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.uIs[kind]; exists {
		panic(fmt.Sprintf("taskui: kind %q already registered", kind))
	}
	r.uIs[kind] = ui
}

// RegisterDefault adds a kind UI plugin and marks it as the default kind.
func (r *Registry) RegisterDefault(ui KindUI) {
	r.Register(ui)
	r.mu.Lock()
	r.defaultKind = ui.Kind()
	r.mu.Unlock()
}

// DefaultKind returns the registered default kind, or the first kind by order.
func (r *Registry) DefaultKind() string {
	r.mu.RLock()
	defaultKind := r.defaultKind
	r.mu.RUnlock()
	if defaultKind != "" {
		return defaultKind
	}
	all := r.All()
	if len(all) == 0 {
		return ""
	}
	return all[0].Kind()
}

func (r *Registry) Get(kind string) KindUI {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.uIs[kind]
}

// All returns registered kind UIs ordered by Order then Kind.
func (r *Registry) All() []KindUI {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]KindUI, 0, len(r.uIs))
	for _, ui := range r.uIs {
		result = append(result, ui)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Order() != result[j].Order() {
			return result[i].Order() < result[j].Order()
		}
		return result[i].Kind() < result[j].Kind()
	})
	return result
}

// ─── package-level convenience ──────────────────────────────────

var defaultRegistry = NewRegistry()

func Register(ui KindUI)        { defaultRegistry.Register(ui) }
func RegisterDefault(ui KindUI) { defaultRegistry.RegisterDefault(ui) }
func Get(kind string) KindUI    { return defaultRegistry.Get(kind) }
func All() []KindUI             { return defaultRegistry.All() }
func DefaultKind() string       { return defaultRegistry.DefaultKind() }
