package hook_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/hook"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

type testHandler struct {
	name     string
	priority int
	events   []hook.EventType
	runner   string
	fn       func(context.Context, hook.Event, map[string]any) error
}

func (h *testHandler) Name() string             { return h.name }
func (h *testHandler) Priority() int            { return h.priority }
func (h *testHandler) Events() []hook.EventType { return h.events }
func (h *testHandler) Runner() string           { return h.runner }
func (h *testHandler) Handle(ctx context.Context, event hook.Event, cfg map[string]any) error {
	if h.fn != nil {
		return h.fn(ctx, event, cfg)
	}
	return nil
}

type memStore struct {
	mu      sync.Mutex
	entries []hook.LogEntry
	ch      chan hook.LogEntry
}

func (s *memStore) CreateHookLog(entry hook.LogEntry) error {
	s.mu.Lock()
	s.entries = append(s.entries, entry)
	s.mu.Unlock()
	if s.ch != nil {
		select {
		case s.ch <- entry:
		default:
		}
	}
	return nil
}

func (s *memStore) snapshot() []hook.LogEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]hook.LogEntry, len(s.entries))
	copy(out, s.entries)
	return out
}

func testEvent() hook.Event {
	return hook.Event{
		Type:       hook.EventTaskCreated,
		OccurredAt: time.Now().UTC(),
		Task:       &types.Task{ID: "task-1", FamilyID: "family-1"},
	}
}

func TestRegistry_OrdersHandlersByPriorityThenName(t *testing.T) {
	reg := hook.NewRegistry()
	reg.Register(&testHandler{name: "z-late", priority: 10, events: []hook.EventType{hook.EventTaskCreated}})
	reg.Register(&testHandler{name: "a-first", priority: 1, events: []hook.EventType{hook.EventTaskCreated}})
	reg.Register(&testHandler{name: "b-second", priority: 10, events: []hook.EventType{hook.EventTaskCreated}})
	reg.Register(&testHandler{name: "other", priority: 0, events: []hook.EventType{hook.EventTaskDeleted}})

	got := reg.ForEvent(hook.EventTaskCreated)
	if len(got) != 3 {
		t.Fatalf("ForEvent returned %d handlers, want 3", len(got))
	}
	want := []string{"a-first", "b-second", "z-late"}
	for i, h := range got {
		if h.Name() != want[i] {
			t.Errorf("handler[%d] = %s, want %s", i, h.Name(), want[i])
		}
	}

	all := reg.All()
	if len(all) != 4 || all[0].Name() != "other" {
		t.Fatalf("All() should be sorted across all handlers, got %+v", all)
	}
}

func TestManager_FiresInPriorityOrderAndLogs(t *testing.T) {
	reg := hook.NewRegistry()
	var mu sync.Mutex
	var order []string
	var seenConfig map[string]any
	mk := func(name string, priority int, fail bool) *testHandler {
		return &testHandler{
			name:     name,
			priority: priority,
			events:   hook.AllEvents(),
			fn: func(_ context.Context, _ hook.Event, cfg map[string]any) error {
				mu.Lock()
				order = append(order, name)
				if name == "high" {
					seenConfig = cfg
				}
				mu.Unlock()
				if fail {
					return errors.New("boom")
				}
				return nil
			},
		}
	}
	reg.Register(mk("high", 10, true))
	reg.Register(mk("low", 1, false))
	reg.Register(mk("skipped-by-config", 0, false))

	store := &memStore{ch: make(chan hook.LogEntry, 8)}
	manager := hook.NewManager(reg, hook.NewRunnerRegistry(), store)
	configs := []types.HookConfig{
		{Name: "high", Config: map[string]any{"token": "abc"}},
		{Name: "low"},
		{Name: "skipped-by-config", Events: []string{string(hook.EventTaskDeleted)}},
	}

	if err := manager.Fire(context.Background(), testEvent(), configs); err != nil {
		t.Fatalf("Fire returned scheduling error: %v", err)
	}
	if order[0] != "low" || order[1] != "high" || len(order) != 2 {
		t.Fatalf("execution order = %v, want [low high]", order)
	}
	if seenConfig["token"] != "abc" {
		t.Fatalf("config passed to handler = %v", seenConfig)
	}

	logs := store.snapshot()
	if len(logs) != 2 {
		t.Fatalf("log count = %d, want 2", len(logs))
	}
	if logs[0].Hook != "low" || logs[0].Status != hook.LogStatusSuccess || logs[0].Runner != hook.RunnerSync {
		t.Errorf("first log = %+v", logs[0])
	}
	if logs[1].Hook != "high" || logs[1].Status != hook.LogStatusFailed || logs[1].Error != "boom" {
		t.Errorf("second log = %+v", logs[1])
	}
	if logs[0].FamilyID != "family-1" || logs[0].TaskID != "task-1" || logs[0].Event != hook.EventTaskCreated {
		t.Errorf("log metadata = %+v", logs[0])
	}
}

func TestManager_FiresMultipleConfigsForSameHandlerAndEvent(t *testing.T) {
	reg := hook.NewRegistry()
	var mu sync.Mutex
	var calls []string
	reg.Register(&testHandler{
		name:     "multi",
		priority: 1,
		events:   hook.AllEvents(),
		fn: func(_ context.Context, _ hook.Event, cfg map[string]any) error {
			mu.Lock()
			calls = append(calls, cfg["id"].(string))
			mu.Unlock()
			return nil
		},
	})
	store := &memStore{}
	manager := hook.NewManager(reg, hook.NewRunnerRegistry(), store)
	configs := []types.HookConfig{
		{Name: "multi", Label: "first", Events: []string{string(hook.EventTaskCreated)}, Config: map[string]any{"id": "first"}},
		{Name: "multi", Label: "second", Config: map[string]any{"id": "second"}},
		{Name: "multi", Label: "deleted-only", Events: []string{string(hook.EventTaskDeleted)}, Config: map[string]any{"id": "deleted-only"}},
	}
	if err := manager.Fire(context.Background(), testEvent(), configs); err != nil {
		t.Fatalf("Fire: %v", err)
	}
	if len(calls) != 2 || calls[0] != "first" || calls[1] != "second" {
		t.Fatalf("calls = %v, want [first second]", calls)
	}
	logs := store.snapshot()
	if len(logs) != 2 {
		t.Fatalf("log count = %d, want 2", len(logs))
	}
	if logs[0].Hook != "first" || logs[1].Hook != "second" {
		t.Fatalf("log labels = [%s %s], want [first second]", logs[0].Hook, logs[1].Hook)
	}
}

func TestManager_RecoversPanicAndContinues(t *testing.T) {
	reg := hook.NewRegistry()
	var mu sync.Mutex
	var order []string
	reg.Register(&testHandler{
		name:     "panics",
		priority: 1,
		events:   []hook.EventType{hook.EventTaskCreated},
		fn: func(context.Context, hook.Event, map[string]any) error {
			panic("kaboom")
		},
	})
	reg.Register(&testHandler{
		name:     "after",
		priority: 2,
		events:   []hook.EventType{hook.EventTaskCreated},
		fn: func(context.Context, hook.Event, map[string]any) error {
			mu.Lock()
			order = append(order, "after")
			mu.Unlock()
			return nil
		},
	})
	store := &memStore{}
	manager := hook.NewManager(reg, hook.NewRunnerRegistry(), store)
	if err := manager.Fire(context.Background(), testEvent(), []types.HookConfig{
		{Name: "panics"},
		{Name: "after"},
	}); err != nil {
		t.Fatalf("Fire: %v", err)
	}
	if len(order) != 1 || order[0] != "after" {
		t.Fatalf("later handler did not run after panic: %v", order)
	}
	logs := store.snapshot()
	if len(logs) != 2 || logs[0].Status != hook.LogStatusFailed || logs[0].Error == "" || logs[1].Status != hook.LogStatusSuccess {
		t.Fatalf("panic should be logged as failure and later hook as success: %+v", logs)
	}
}

func TestManager_AsyncRunnerLogsAfterCompletion(t *testing.T) {
	reg := hook.NewRegistry()
	handled := make(chan struct{})
	reg.Register(&testHandler{
		name:     "async-hook",
		priority: 1,
		events:   []hook.EventType{hook.EventTaskCreated},
		runner:   hook.RunnerAsync,
		fn: func(context.Context, hook.Event, map[string]any) error {
			close(handled)
			return nil
		},
	})
	store := &memStore{ch: make(chan hook.LogEntry, 4)}
	manager := hook.NewManager(reg, hook.NewRunnerRegistry(), store)
	if err := manager.Fire(context.Background(), testEvent(), []types.HookConfig{{Name: "async-hook"}}); err != nil {
		t.Fatalf("Fire: %v", err)
	}

	select {
	case <-handled:
	case <-time.After(2 * time.Second):
		t.Fatal("async handler was not invoked")
	}
	select {
	case entry := <-store.ch:
		if entry.Runner != hook.RunnerAsync || entry.Status != hook.LogStatusSuccess || entry.Hook != "async-hook" {
			t.Fatalf("async log entry = %+v", entry)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("async hook log was not written")
	}
}

func TestManager_Validate(t *testing.T) {
	reg := hook.NewRegistry()
	reg.Register(&testHandler{name: "h", events: []hook.EventType{hook.EventTaskCreated}})
	manager := hook.NewManager(reg, hook.NewRunnerRegistry(), nil)

	if err := manager.Validate([]types.HookConfig{{Name: "h", Events: []string{"*"}}}); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	if err := manager.Validate([]types.HookConfig{{Name: "missing"}}); err == nil {
		t.Fatal("unknown hook should be rejected")
	}
	if err := manager.Validate([]types.HookConfig{{Name: "h", Events: []string{string(hook.EventTodoCompleted)}}}); err == nil {
		t.Fatal("unsupported event should be rejected")
	}
	if err := manager.Validate([]types.HookConfig{{Name: "h", Runner: "nope"}}); err == nil {
		t.Fatal("unknown runner should be rejected")
	}
}

func TestAsyncRunner_BoundedQueueAndWorkerPool(t *testing.T) {
	r := hook.NewAsyncRunner(1, 1)
	ctx := context.Background()

	started := make(chan struct{})
	release := make(chan struct{})
	if err := r.Run(ctx, func(context.Context) {
		close(started)
		<-release
	}); err != nil {
		t.Fatalf("first Run: %v", err)
	}
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("first job did not start")
	}

	secondDone := make(chan struct{})
	if err := r.Run(ctx, func(context.Context) { close(secondDone) }); err != nil {
		t.Fatalf("second Run (queued): %v", err)
	}
	if err := r.Run(ctx, func(context.Context) {}); !errors.Is(err, hook.ErrQueueFull) {
		t.Fatalf("third Run error = %v, want ErrQueueFull", err)
	}

	close(release)
	select {
	case <-secondDone:
	case <-time.After(2 * time.Second):
		t.Fatal("queued job did not run after worker became free")
	}
}

func TestSyncRunner_RunsInline(t *testing.T) {
	called := false
	if err := (hook.SyncRunner{}).Run(context.Background(), func(context.Context) { called = true }); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !called {
		t.Fatal("sync runner did not call job inline")
	}
}

func TestRunnerRegistry(t *testing.T) {
	r := hook.NewRunnerRegistry()
	for _, name := range []string{hook.RunnerSync, hook.RunnerAsync} {
		if r.Get(name) == nil {
			t.Errorf("runner %q not registered", name)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("duplicate runner registration should panic")
		}
	}()
	r.Register(hook.SyncRunner{})
}
