package todopolicy

import (
	"testing"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/model"
)

type stubStrategy struct {
	name string
}

func (s *stubStrategy) Name() string        { return s.name }
func (s *stubStrategy) Description() string { return "stub " + s.name }
func (s *stubStrategy) Apply(ctx Context, store Store) (Decision, error) {
	return Decision{CreateNew: false}, nil
}

func TestRegistry_RegisterGetAllResolve(t *testing.T) {
	r := NewRegistry()
	keep := &stubStrategy{name: DefaultStrategy}
	r.Register(keep)
	r.Register(&stubStrategy{name: "alpha"})

	if got := r.Get("alpha"); got == nil || got.Name() != "alpha" {
		t.Fatalf("Get(alpha) = %v", got)
	}
	if !r.IsRegistered(DefaultStrategy) {
		t.Fatal("default strategy should be registered")
	}
	if r.IsRegistered("missing") {
		t.Fatal("unknown strategy should not be registered")
	}

	all := r.All()
	if len(all) != 2 || all[0].Name() != "alpha" || all[1].Name() != DefaultStrategy {
		t.Fatalf("All() not sorted / complete: %+v", all)
	}

	if got := r.Resolve("missing"); got == nil || got.Name() != DefaultStrategy {
		t.Fatalf("Resolve(missing) = %v, want default", got)
	}
	if got := r.Resolve(""); got == nil || got.Name() != DefaultStrategy {
		t.Fatalf("Resolve(empty) = %v, want default", got)
	}
	if got := r.Resolve("alpha"); got == nil || got.Name() != "alpha" {
		t.Fatalf("Resolve(alpha) = %v", got)
	}
}

func TestRegistry_DuplicateAndEmptyPanic(t *testing.T) {
	r := NewRegistry()
	r.Register(&stubStrategy{name: "x"})
	assertPanics(t, func() { r.Register(&stubStrategy{name: "x"}) })
	assertPanics(t, func() { r.Register(&stubStrategy{name: ""}) })
}

func assertPanics(t *testing.T, fn func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	fn()
}

func TestContextCarriesPendingAndSchedule(t *testing.T) {
	anchor := time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC)
	ctx := Context{
		Task:         &model.TaskModel{Name: "t"},
		PendingTodos: []model.TodoModel{{TaskName: "old"}},
		NewTodoID:    "new",
		Anchor:       anchor,
		DueDate:      anchor.Add(24 * time.Hour),
	}
	if len(ctx.PendingTodos) != 1 || ctx.NewTodoID != "new" {
		t.Fatalf("unexpected context: %+v", ctx)
	}
}
