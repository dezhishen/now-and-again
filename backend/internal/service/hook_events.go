package service

import (
	"context"

	"github.com/dezhishen/now-and-again/backend/pkg/hook"
	"github.com/dezhishen/now-and-again/backend/pkg/logger"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

var todoStatusHookEvents = map[types.TodoStatus]hook.EventType{
	types.TodoStatusDone:        hook.EventTodoCompleted,
	types.TodoStatusSkipped:     hook.EventTodoSkipped,
	types.TodoStatusInterrupted: hook.EventTodoInterrupted,
}

func (o *taskOrchestrator) fireHook(ctx context.Context, event hook.Event) {
	fireHookEvent(o.hooks, ctx, event)
}

func fireHookEvent(manager *hook.Manager, ctx context.Context, event hook.Event) {
	if manager == nil || event.Task == nil || len(event.Task.Hooks) == 0 {
		return
	}
	if err := manager.Fire(ctx, event, event.Task.Hooks); err != nil {
		logger.Warnf("hook: %v", err)
	}
}

func validateHookConfigs(manager *hook.Manager, configs []types.HookConfig) error {
	if manager == nil {
		return nil
	}
	return manager.Validate(configs)
}
