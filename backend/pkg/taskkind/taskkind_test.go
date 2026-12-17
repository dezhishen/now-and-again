package taskkind

import (
	"testing"

	"github.com/dezhishen/now-and-again/backend/pkg/model"
)

type stubHandler struct{ kind string }

func (h stubHandler) Kind() string                                       { return h.kind }
func (stubHandler) SaveExtra(TaskStorage, *model.TaskModel, any) error   { return nil }
func (stubHandler) UpdateExtra(TaskStorage, *model.TaskModel, any) error { return nil }
func (stubHandler) DeleteExtra(TaskStorage, *model.TaskModel) error      { return nil }
func (stubHandler) OnTodo(TaskStorage, *model.TodoModel, any) error      { return nil }
func (stubHandler) GetExtra(TaskStorage, *model.TaskModel) (any, error)  { return nil, nil }

func newTestManager(defaultKind string) *TaskManager {
	tm := NewTaskManager()
	tm.RegisterDefault(stubHandler{kind: defaultKind})
	return tm
}

func TestNormalizeKind_UsesRegisteredDefault(t *testing.T) {
	tm := newTestManager("default-kind")
	if got := tm.NormalizeKind(""); got != "default-kind" {
		t.Errorf("NormalizeKind('') = %q, want 'default-kind'", got)
	}
}

func TestNormalizeKind_NonEmpty(t *testing.T) {
	tm := newTestManager("default-kind")
	tests := []string{"simple", "inspection", "chain", "custom_kind"}
	for _, input := range tests {
		got := tm.NormalizeKind(input)
		if got != input {
			t.Errorf("NormalizeKind(%q) = %q, want %q", input, got, input)
		}
	}
}

func TestIsDefaultKind(t *testing.T) {
	tm := newTestManager("default-kind")
	if !tm.IsDefaultKind("") {
		t.Error("IsDefaultKind('') = false, want true")
	}
	if !tm.IsDefaultKind("default-kind") {
		t.Error("IsDefaultKind('default-kind') = false, want true")
	}
	if tm.IsDefaultKind("inspection") {
		t.Error("IsDefaultKind('inspection') = true, want false")
	}
}

func TestResolveDispatchKind(t *testing.T) {
	tm := newTestManager("default-kind")
	// When ownerKind is empty/default, fall back to taskKind
	if got := tm.ResolveDispatchKind("", "inspection"); got != "inspection" {
		t.Errorf("ResolveDispatchKind('', 'inspection') = %q, want 'inspection'", got)
	}
	if got := tm.ResolveDispatchKind("default-kind", "chain"); got != "chain" {
		t.Errorf("ResolveDispatchKind('default-kind', 'chain') = %q, want 'chain'", got)
	}
	// When ownerKind is non-default, use it
	if got := tm.ResolveDispatchKind("inspection", "simple"); got != "inspection" {
		t.Errorf("ResolveDispatchKind('inspection', 'simple') = %q, want 'inspection'", got)
	}
}

func TestDefaultKind(t *testing.T) {
	tm := newTestManager("default-kind")
	if got := tm.DefaultKind(); got != "default-kind" {
		t.Errorf("DefaultKind() = %q, want 'default-kind'", got)
	}
}
