package builtin

import (
	"fmt"

	"github.com/dezhishen/now-and-again/backend/pkg/todopolicy"
)

type skipStrategy struct{}

func init() {
	todopolicy.Register(&skipStrategy{})
}

func (s *skipStrategy) Name() string { return "skip" }

func (s *skipStrategy) Description() string {
	return "跳过上次未完成待办，并生成本次待办"
}

func (s *skipStrategy) Apply(ctx todopolicy.Context, store todopolicy.Store) (todopolicy.Decision, error) {
	remark := fmt.Sprintf("策略[skip]自动跳过未完成待办: %s", ctx.Task.Name)
	for _, todo := range ctx.PendingTodos {
		if err := store.SkipTodo(todo.ID, remark); err != nil {
			return todopolicy.Decision{}, err
		}
		if err := store.ClearActiveTodoID(todo.TaskID, todo.ID); err != nil {
			return todopolicy.Decision{}, err
		}
		if ctx.Task.ID != todo.TaskID {
			if err := store.ClearActiveTodoID(ctx.Task.ID, todo.ID); err != nil {
				return todopolicy.Decision{}, err
			}
		}
	}
	if len(ctx.PendingTodos) > 0 {
		if err := store.CreateLog(ctx.Task.ID, "skipped",
			fmt.Sprintf("策略[skip]跳过 %d 个上次待办，生成本次待办: %s", len(ctx.PendingTodos), ctx.Task.Name)); err != nil {
			return todopolicy.Decision{}, err
		}
	}
	return todopolicy.Decision{CreateNew: true, Summary: "跳过上次待办"}, nil
}
