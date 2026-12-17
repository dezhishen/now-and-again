package hook

import (
	"context"
	"fmt"
	"sync"
)

const (
	RunnerSync    = "sync"
	RunnerAsync   = "async"
	DefaultRunner = RunnerSync

	DefaultAsyncWorkers = 4
	DefaultAsyncQueue   = 64
)

// Job is one unit of hook execution.
type Job func(ctx context.Context)

// Runner controls how a hook invocation is executed.
type Runner interface {
	Name() string
	Run(ctx context.Context, job Job) error
}

// SyncRunner executes the hook inline.
type SyncRunner struct{}

func (SyncRunner) Name() string { return RunnerSync }

func (SyncRunner) Run(ctx context.Context, job Job) error {
	job(ctx)
	return nil
}

// AsyncRunner executes hooks on a bounded worker pool. Jobs beyond the queue
// capacity are rejected instead of spawning unbounded goroutines.
type AsyncRunner struct {
	name      string
	workers   int
	jobs      chan func()
	startOnce sync.Once
}

func NewAsyncRunner(workers, queueSize int) *AsyncRunner {
	if workers <= 0 {
		workers = DefaultAsyncWorkers
	}
	if queueSize <= 0 {
		queueSize = DefaultAsyncQueue
	}
	return &AsyncRunner{
		name:    RunnerAsync,
		workers: workers,
		jobs:    make(chan func(), queueSize),
	}
}

func (r *AsyncRunner) Name() string { return r.name }

func (r *AsyncRunner) Run(ctx context.Context, job Job) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.startOnce.Do(func() {
		for i := 0; i < r.workers; i++ {
			go r.worker()
		}
	})
	queued := func() {
		job(context.WithoutCancel(ctx))
	}
	select {
	case r.jobs <- queued:
		return nil
	default:
		return ErrQueueFull
	}
}

func (r *AsyncRunner) worker() {
	for job := range r.jobs {
		job()
	}
}

// RunnerRegistry maps runner names to implementations.
type RunnerRegistry struct {
	mu      sync.RWMutex
	runners map[string]Runner
}

func NewRunnerRegistry() *RunnerRegistry {
	r := &RunnerRegistry{runners: make(map[string]Runner)}
	r.Register(SyncRunner{})
	r.Register(NewAsyncRunner(DefaultAsyncWorkers, DefaultAsyncQueue))
	return r
}

func (r *RunnerRegistry) Register(runner Runner) {
	if runner == nil {
		panic("hook: cannot register nil runner")
	}
	name := runner.Name()
	if name == "" {
		panic("hook: runner name must not be empty")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.runners[name]; exists {
		panic(fmt.Sprintf("hook: runner %q already registered", name))
	}
	r.runners[name] = runner
}

func (r *RunnerRegistry) Get(name string) Runner {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.runners[name]
}
