package hook

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/logger"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

// Manager resolves task hook configs against the registry and dispatches them.
type Manager struct {
	registry *Registry
	runners  *RunnerRegistry
	storeMu  sync.RWMutex
	store    LogStore
}

func NewManager(registry *Registry, runners *RunnerRegistry, store LogStore) *Manager {
	if registry == nil {
		registry = NewRegistry()
	}
	if runners == nil {
		runners = NewRunnerRegistry()
	}
	return &Manager{registry: registry, runners: runners, store: store}
}

func (m *Manager) Register(h Handler) { m.registry.Register(h) }

func (m *Manager) Registry() *Registry { return m.registry }

func (m *Manager) Runners() *RunnerRegistry { return m.runners }

func (m *Manager) SetLogStore(store LogStore) {
	m.storeMu.Lock()
	m.store = store
	m.storeMu.Unlock()
}

func (m *Manager) Validate(configs []types.HookConfig) error {
	for _, cfg := range configs {
		if strings.TrimSpace(cfg.Name) == "" {
			return fmt.Errorf("hook name is required")
		}
		h := m.registry.Get(cfg.Name)
		if h == nil {
			return fmt.Errorf("unknown hook: %s", cfg.Name)
		}
		runnerName := resolveRunnerName(cfg.Runner, h)
		if m.runners.Get(runnerName) == nil {
			return fmt.Errorf("unknown hook runner: %s", runnerName)
		}
		for _, eventName := range cfg.Events {
			if eventName == "*" {
				continue
			}
			if !containsEvent(h.Events(), EventType(eventName)) {
				return fmt.Errorf("hook %q does not support event: %s", cfg.Name, eventName)
			}
		}
	}
	return nil
}

func resolveRunnerName(configured string, h Handler) string {
	if configured != "" {
		return configured
	}
	if h.Runner() != "" {
		return h.Runner()
	}
	return DefaultRunner
}

// Fire triggers all registered hooks subscribed to event.Type in priority order.
// Hook execution is best-effort: handler failures are recorded in the configured
// LogStore and never block later hooks. Scheduling failures (unknown runner or a
// full async queue) are recorded as failed logs and returned as joined errors.
func (m *Manager) Fire(ctx context.Context, event Event, configs []types.HookConfig) error {
	if len(configs) == 0 {
		return nil
	}
	handlers := m.registry.ForEvent(event.Type)
	if len(handlers) == 0 {
		return nil
	}
	var errs []error
	for _, h := range handlers {
		handler := h
		for _, cfg := range configs {
			if cfg.Name != handler.Name() || !configAllowsEvent(cfg, event.Type) {
				continue
			}
			logName := cfg.Label
			if logName == "" {
				logName = handler.Name()
			}
			runnerName := resolveRunnerName(cfg.Runner, handler)
			runner := m.runners.Get(runnerName)
			if runner == nil {
				err := fmt.Errorf("unknown hook runner: %s", runnerName)
				m.writeLog(ctx, logEntryFrom(event, logName, runnerName, err, 0))
				errs = append(errs, fmt.Errorf("hook %s: %w", logName, err))
				continue
			}

			invocationConfig := cfg
			invocationRunner := runnerName
			invocationName := logName
			job := func(runCtx context.Context) {
				start := time.Now()
				var err error
				func() {
					defer func() {
						if recovered := recover(); recovered != nil {
							err = fmt.Errorf("panic: %v", recovered)
						}
					}()
					err = handler.Handle(runCtx, event, invocationConfig.Config)
				}()
				duration := time.Since(start)
				if err != nil {
					logger.Warnf("hook %s failed for %s: %v", invocationName, event.Type, err)
				}
				m.writeLog(runCtx, logEntryFrom(event, invocationName, invocationRunner, err, duration))
			}
			if err := runner.Run(ctx, job); err != nil {
				m.writeLog(ctx, logEntryFrom(event, invocationName, runnerName, err, 0))
				errs = append(errs, fmt.Errorf("hook %s: %w", invocationName, err))
			}
		}
	}
	return errors.Join(errs...)
}

func configAllowsEvent(cfg types.HookConfig, event EventType) bool {
	if len(cfg.Events) == 0 {
		return true
	}
	for _, name := range cfg.Events {
		if name == "*" || name == string(event) {
			return true
		}
	}
	return false
}

func containsEvent(events []EventType, target EventType) bool {
	for _, event := range events {
		if event == target {
			return true
		}
	}
	return false
}

func logEntryFrom(event Event, hookName, runnerName string, err error, duration time.Duration) LogEntry {
	entry := LogEntry{
		FamilyID: event.FamilyID(),
		TaskID:   event.TaskID(),
		TodoID:   event.TodoID(),
		Event:    event.Type,
		Hook:     hookName,
		Runner:   runnerName,
		Status:   LogStatusSuccess,
		Duration: duration,
	}
	if err != nil {
		entry.Status = LogStatusFailed
		entry.Error = err.Error()
	}
	return entry
}

func (m *Manager) writeLog(_ context.Context, entry LogEntry) {
	m.storeMu.RLock()
	store := m.store
	m.storeMu.RUnlock()
	if store == nil {
		return
	}
	if err := store.CreateHookLog(entry); err != nil {
		logger.Warnf("hook: save log failed: %v", err)
	}
}

var (
	defaultRegistry = NewRegistry()
	defaultRunners  = NewRunnerRegistry()
	defaultManager  = NewManager(defaultRegistry, defaultRunners, nil)
)

func Register(h Handler)         { defaultManager.Register(h) }
func GetManager() *Manager       { return defaultManager }
func DefaultRegistry() *Registry { return defaultRegistry }
