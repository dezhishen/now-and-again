package taskui

import "testing"

type stubKindUI struct {
	kind  string
	order int
}

func (s stubKindUI) Kind() string      { return s.kind }
func (s stubKindUI) Label() string     { return s.kind }
func (s stubKindUI) MenuLabel() string { return s.kind }
func (s stubKindUI) Icon() string      { return "" }
func (s stubKindUI) Order() int        { return s.order }

func TestRegistryRegisterDefault(t *testing.T) {
	r := NewRegistry()
	r.Register(stubKindUI{kind: "first", order: 0})
	r.RegisterDefault(stubKindUI{kind: "default-kind", order: 1})

	if got := r.DefaultKind(); got != "default-kind" {
		t.Errorf("DefaultKind() = %q, want %q", got, "default-kind")
	}
}

func TestRegistryDefaultKindFallsBackToFirstOrderedKind(t *testing.T) {
	r := NewRegistry()
	r.Register(stubKindUI{kind: "later", order: 2})
	r.Register(stubKindUI{kind: "earlier", order: 1})

	if got := r.DefaultKind(); got != "earlier" {
		t.Errorf("DefaultKind() = %q, want %q", got, "earlier")
	}
}
