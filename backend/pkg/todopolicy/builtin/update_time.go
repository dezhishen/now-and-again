package builtin

import (
	"fmt"

	"github.com/dezhishen/now-and-again/backend/pkg/todopolicy"
)

type updateTimeStrategy struct{}

func init() {
	todopolicy.Register(&updateTimeStrategy{})
}

func (s *updateTimeStrategy) Name() string { return "update_time" }

func (s *updateTimeStrategy) Description() string {
	return "将上次未完成待办的时间更新为本次触发时间"
}

func (s *updateTimeStrategy) Apply(ctx todopolicy.Context, store todopolicy.Store) (todopolicy.Decision, error) {
	for _, todo := range ctx.PendingTodos {
		if err := store.UpdateTodoSchedule(todo.ID, ctx.Anchor, ctx.DueDate); err != nil {
			return todopolicy.Decision{}, err
		}
	}
	if len(ctx.PendingTodos) > 0 {
		if err := store.CreateLog(ctx.Task.ID, "rescheduled",
			fmt.Sprintf("策略[update_time]更新 %d 个上次待办时间: %s", len(ctx.PendingTodos), ctx.Task.Name)); err != nil {
			return todopolicy.Decision{}, err
		}
	}
	return todopolicy.Decision{CreateNew: false, Summary: "更新时间"}, nil
}
