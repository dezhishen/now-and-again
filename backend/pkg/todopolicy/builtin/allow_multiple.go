package builtin

import "github.com/dezhishen/now-and-again/backend/pkg/todopolicy"

type allowMultipleStrategy struct{}

func init() {
	todopolicy.Register(&allowMultipleStrategy{})
}

func (s *allowMultipleStrategy) Name() string { return "allow_multiple" }

func (s *allowMultipleStrategy) Description() string {
	return "保留上次未完成待办，同时生成本次待办"
}

func (s *allowMultipleStrategy) Apply(ctx todopolicy.Context, store todopolicy.Store) (todopolicy.Decision, error) {
	for _, todo := range ctx.PendingTodos {
		if err := store.ClearActiveTodoID(todo.TaskID, todo.ID); err != nil {
			return todopolicy.Decision{}, err
		}
		if ctx.Task.ID != todo.TaskID {
			if err := store.ClearActiveTodoID(ctx.Task.ID, todo.ID); err != nil {
				return todopolicy.Decision{}, err
			}
		}
	}
	if err := store.CreateLog(ctx.Task.ID, "generated", "策略[allow_multiple]保留上次待办并生成本次待办"); err != nil {
		return todopolicy.Decision{}, err
	}
	return todopolicy.Decision{CreateNew: true, Summary: "允许并存"}, nil
}
