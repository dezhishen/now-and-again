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
	fireHookEvent(o.hooks, o.webhooks, ctx, event)
}

func fireHookEvent(manager *hook.Manager, resolver *webhookResolver, ctx context.Context, event hook.Event) {
	if manager == nil || event.Task == nil {
		return
	}
	var configs []types.HookConfig
	if resolver != nil {
		resolved, err := resolver.ResolveForEvent(event)
		if err != nil {
			logger.Warnf("hook: resolve webhooks failed: %v", err)
			return
		}
		configs = resolved
	}
	if len(configs) == 0 {
		return
	}
	if err := manager.Fire(ctx, event, configs); err != nil {
		logger.Warnf("hook: %v", err)
	}
}
