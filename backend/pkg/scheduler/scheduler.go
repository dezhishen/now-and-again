package scheduler

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/go-co-op/gocron/v2"

	"github.com/dezhishen/now-and-again/backend/pkg/schedule"
	"github.com/dezhishen/now-and-again/backend/pkg/scheduler/engine"
	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
)

// ─── Package-level state ────────────────────────────────────────

var (
	logFunc   LogFunc
	mu        sync.Mutex
	scheduled = make(map[string]*scheduledTask)
	// generations invalidates stale fire callbacks after reschedule/unschedule.
	generations = make(map[string]uint64)
	nowFunc     = timeutil.Now
)

type scheduledTask struct {
	info       TaskInfo
	generation uint64
}

// ─── Public types ───────────────────────────────────────────────

// LogFunc records scheduler events to an external system (e.g. DB).
type LogFunc func(taskID, status, message string)

// TaskInfo is the contract between service layer and scheduler.
// All schedule interpretation is timezone-aware and wall-clock based;
// the scheduler only stores/resolves UTC instants internally.
type TaskInfo struct {
	TaskID       string
	ScheduleType string
	ScheduleData string     // wall-clock JSON interpreted in Timezone
	Timezone     string     // concrete IANA timezone
	ScheduledAt  *time.Time // authoritative UTC instant for once tasks
	OnFire       func(taskID string, triggeredAt time.Time) error
	OnDone       func(taskID string) // called when a one-shot task finishes (fired or manually completed)
}

// ─── Lifecycle ──────────────────────────────────────────────────

// Init initializes the singleton engine. Idempotent — safe to call multiple times.
func Init(opts ...gocron.SchedulerOption) error {
	return engine.Init(opts...)
}

// SetLogger sets the logging callback used by all scheduling operations.
func SetLogger(lf LogFunc) {
	mu.Lock()
	logFunc = lf
	mu.Unlock()
}

// Start begins the scheduler (non-blocking).
func Start() {
	engine.Get().Start()
	log("started", "", "")
}

// Stop gracefully shuts down the scheduler.
func Stop() error {
	return engine.Get().Stop()
}

// ─── Scheduling ─────────────────────────────────────────────────

// nextFire computes the next UTC instant strictly after now for a task.
// once tasks use ScheduledAt when present, otherwise ParseOnce.
func nextFire(t TaskInfo, now time.Time) (time.Time, error) {
	if err := timeutil.ValidateTimezone(t.Timezone); err != nil {
		return time.Time{}, err
	}
	if schedule.IsOneShot(t.ScheduleType) {
		if t.ScheduledAt != nil {
			at := t.ScheduledAt.UTC()
			if !at.After(now) {
				return time.Time{}, schedule.ErrNoNextOccurrence
			}
			return at, nil
		}
		instant, err := schedule.ParseOnce(t.ScheduleData, t.Timezone)
		if err != nil {
			return time.Time{}, err
		}
		if !instant.After(now) {
			return time.Time{}, schedule.ErrNoNextOccurrence
		}
		return instant.UTC(), nil
	}
	return schedule.NextOccurrence(t.ScheduleType, t.ScheduleData, t.Timezone, now)
}

func validScheduleType(t string) bool {
	return schedule.GetAction(t) != nil
}

// Schedule registers or replaces a job for the given task.
// Every schedule is resolved to its next UTC occurrence and armed as a
// one-shot job; recurring jobs re-arm themselves after each fire.
func Schedule(t TaskInfo) error {
	if !validScheduleType(t.ScheduleType) {
		return fmt.Errorf("unknown schedule type: %s", t.ScheduleType)
	}
	if err := timeutil.ValidateTimezone(t.Timezone); err != nil {
		return err
	}

	now := nowFunc()
	next, err := nextFire(t, now)

	mu.Lock()
	_, hadPrevious := scheduled[t.TaskID]
	generations[t.TaskID]++
	gen := generations[t.TaskID]
	delete(scheduled, t.TaskID)
	if hadPrevious {
		engine.Get().RemoveJob(t.TaskID)
	}
	if err != nil {
		mu.Unlock()
		if errors.Is(err, schedule.ErrNoNextOccurrence) {
			log("skipped", t.TaskID, "no future occurrence")
			return nil
		}
		return err
	}
	mu.Unlock()

	// Arm the one-shot job before recording it so a failure leaves no stale state.
	// The generation is reserved; no other Schedule/Unschedule can interleave
	// with the same generation because it was already bumped under lock.
	rec := &scheduledTask{info: t, generation: gen}
	if err := addFireJob(t.TaskID, next, gen); err != nil {
		mu.Lock()
		if cur, ok := scheduled[t.TaskID]; ok && cur.generation == gen {
			delete(scheduled, t.TaskID)
		}
		mu.Unlock()
		return err
	}

	mu.Lock()
	if generations[t.TaskID] == gen {
		scheduled[t.TaskID] = rec
	}
	mu.Unlock()

	log("registered", t.TaskID, "schedule="+t.ScheduleType)
	return nil
}

func addFireJob(taskID string, at time.Time, gen uint64) error {
	def := engine.OneTimeJobDef(at)
	taskFn := gocron.NewTask(func() {
		fire(taskID, gen, at)
	})
	return engine.Get().AddJob(taskID, def, taskFn)
}

func fire(taskID string, gen uint64, target time.Time) {
	mu.Lock()
	rec, ok := scheduled[taskID]
	if !ok || rec.generation != gen || generations[taskID] != gen {
		mu.Unlock()
		return
	}
	info := rec.info
	logFuncLocal := logFunc
	mu.Unlock()

	log("triggered", taskID, "")
	var fireErr error
	if info.OnFire != nil {
		fireErr = info.OnFire(taskID, target)
	}
	if fireErr != nil {
		if logFuncLocal != nil {
			logFuncLocal(taskID, "error", fireErr.Error())
		}
	}

	mu.Lock()
	cur, ok := scheduled[taskID]
	if !ok || cur.generation != gen || generations[taskID] != gen {
		mu.Unlock()
		return
	}
	engine.Get().RemoveJob(taskID)

	if schedule.IsOneShot(info.ScheduleType) {
		delete(scheduled, taskID)
		mu.Unlock()
		if fireErr == nil {
			log("completed", taskID, "")
			if info.OnDone != nil {
				info.OnDone(taskID)
			}
		}
		return
	}

	// Recurring: re-arm at the next occurrence relative to now.
	next, err := nextFire(info, nowFunc())
	if err != nil {
		delete(scheduled, taskID)
		mu.Unlock()
		log("error", taskID, "next occurrence: "+err.Error())
		return
	}
	if err := addFireJob(taskID, next, gen); err != nil {
		delete(scheduled, taskID)
		mu.Unlock()
		log("error", taskID, err.Error())
		return
	}
	mu.Unlock()
}

// Unschedule removes a job by task ID.
func Unschedule(taskID string) {
	mu.Lock()
	_, had := scheduled[taskID]
	generations[taskID]++
	delete(scheduled, taskID)
	if had {
		engine.Get().RemoveJob(taskID)
	}
	mu.Unlock()
	log("removed", taskID, "")
}

// MarkCompleted signals that a task's todo was completed by the user.
// Only one-shot tasks are removed; recurring tasks keep their schedule.
func MarkCompleted(taskID string) {
	mu.Lock()
	rec, ok := scheduled[taskID]
	if !ok || !schedule.IsOneShot(rec.info.ScheduleType) {
		mu.Unlock()
		return
	}
	generations[taskID]++
	delete(scheduled, taskID)
	engine.Get().RemoveJob(taskID)
	onDone := rec.info.OnDone
	mu.Unlock()

	log("completed", taskID, "")
	if onDone != nil {
		onDone(taskID)
	}
}

// ─── Shared helpers ─────────────────────────────────────────────

// log writes a scheduler event through the registered LogFunc.
func log(status, taskID, message string) {
	mu.Lock()
	lf := logFunc
	mu.Unlock()
	if lf != nil {
		lf(taskID, status, message)
	}
}
