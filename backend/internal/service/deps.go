package service

import (
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/scheduler"
	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
)

// TaskScheduler is the service-facing scheduling boundary. Injecting it lets
// services be tested without starting the global scheduler singleton.
type TaskScheduler interface {
	Schedule(t scheduler.TaskInfo) error
	Unschedule(taskID string)
	MarkCompleted(taskID string)
}

// Clock abstracts wall-clock reads for deterministic tests.
type Clock interface {
	Now() time.Time
}

type defaultTaskScheduler struct{}

func (defaultTaskScheduler) Schedule(t scheduler.TaskInfo) error { return scheduler.Schedule(t) }
func (defaultTaskScheduler) Unschedule(taskID string)            { scheduler.Unschedule(taskID) }
func (defaultTaskScheduler) MarkCompleted(taskID string)         { scheduler.MarkCompleted(taskID) }

type systemClock struct{}

func (systemClock) Now() time.Time { return timeutil.Now() }

func (o *taskOrchestrator) taskScheduler() TaskScheduler {
	if o.taskSched != nil {
		return o.taskSched
	}
	return defaultTaskScheduler{}
}

func (o *taskOrchestrator) now() time.Time {
	if o.clock != nil {
		return o.clock.Now()
	}
	return timeutil.Now()
}
