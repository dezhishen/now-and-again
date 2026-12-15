package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/internal/requestctx"
	"github.com/dezhishen/now-and-again/backend/pkg/scheduler"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

var (
	tzSchedulerOnce sync.Once
	tzSchedulerErr  error
)

func ensureSchedulerForTest(t *testing.T) {
	t.Helper()
	tzSchedulerOnce.Do(func() { tzSchedulerErr = scheduler.Init() })
	if tzSchedulerErr != nil {
		t.Fatalf("scheduler.Init: %v", tzSchedulerErr)
	}
}

func newTaskServiceForTZTest(t *testing.T) (*TaskService, *repository.TaskRepo) {
	t.Helper()
	ensureSchedulerForTest(t)
	db := newScopeTestDB(t)
	repo := repository.NewTaskRepo(db)
	familyRepo := repository.NewFamilyRepo(db)
	svc := &TaskService{taskOrchestrator: newTaskOrchestrator(repo, familyRepo)}
	return svc, repo
}

func validCreateReq() *types.CreateTaskRequest {
	return &types.CreateTaskRequest{
		Task: types.Task{
			Name:         "任务",
			ScheduleType: "daily",
			ScheduleData: map[string]any{"time": "20:00"},
			Timezone:     "Asia/Shanghai",
		},
	}
}

func TestTaskService_CreateValidatesTimezoneAndSchedule(t *testing.T) {
	svc, _ := newTaskServiceForTZTest(t)
	ctx := ctxWithUserFamily("user-1", "fam-1")
	fid := uuid.New()

	// Missing timezone -> rejected.
	req := validCreateReq()
	req.Task.Timezone = ""
	if _, err := svc.Create(ctx, fid, req); err == nil {
		t.Error("missing timezone should be rejected")
	}

	// Invalid timezone -> rejected.
	req = validCreateReq()
	req.Task.Timezone = "Local"
	if _, err := svc.Create(ctx, fid, req); err == nil {
		t.Error("Local timezone should be rejected")
	}

	// Invalid schedule data -> rejected.
	req = validCreateReq()
	req.Task.ScheduleData = map[string]any{"time": "25:00"}
	if _, err := svc.Create(ctx, fid, req); err == nil {
		t.Error("invalid schedule time should be rejected")
	}

	// Valid task stores concrete timezone and wall-clock schedule_data.
	task, err := svc.Create(ctx, fid, validCreateReq())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if task.Timezone != "Asia/Shanghai" {
		t.Errorf("timezone = %q, want Asia/Shanghai", task.Timezone)
	}
	sd, ok := task.ScheduleData.(map[string]any)
	if !ok || sd["time"] != "20:00" {
		t.Errorf("schedule_data = %#v, want wall time 20:00", task.ScheduleData)
	}
	if task.ScheduledAt != nil {
		t.Errorf("recurring task scheduled_at should be nil, got %v", task.ScheduledAt)
	}
}

func TestTaskService_OnceComputesScheduledAtAndRejectsDSTGap(t *testing.T) {
	svc, _ := newTaskServiceForTZTest(t)
	ctx := ctxWithUserFamily("user-1", "fam-1")
	fid := uuid.New()

	req := &types.CreateTaskRequest{
		Task: types.Task{
			Name:         "体检",
			ScheduleType: "once",
			ScheduleData: map[string]any{"date": "2026-08-15", "time": "10:00"},
			Timezone:     "Asia/Shanghai",
		},
	}
	task, err := svc.Create(ctx, fid, req)
	if err != nil {
		t.Fatalf("Create once: %v", err)
	}
	if task.ScheduledAt == nil {
		t.Fatal("once task should have scheduled_at")
	}
	want := time.Date(2026, 8, 15, 2, 0, 0, 0, time.UTC)
	if !task.ScheduledAt.Equal(want) {
		t.Errorf("scheduled_at = %s, want %s", task.ScheduledAt.Format(time.RFC3339), want.Format(time.RFC3339))
	}

	// Nonexistent local time in DST gap -> rejected.
	dstReq := &types.CreateTaskRequest{
		Task: types.Task{
			Name:         "DST gap",
			ScheduleType: "once",
			ScheduleData: map[string]any{"date": "2026-03-08", "time": "02:30"},
			Timezone:     "America/New_York",
		},
	}
	if _, err := svc.Create(ctx, fid, dstReq); err == nil {
		t.Error("once task in DST nonexistent time should be rejected")
	}
}

func TestTaskService_UpdateTimezoneRecomputesOnceScheduledAt(t *testing.T) {
	svc, _ := newTaskServiceForTZTest(t)
	fid := uuid.New()
	ctx := ctxWithUserFamily("user-1", fid.String())

	req := &types.CreateTaskRequest{
		Task: types.Task{
			Name:         "体检",
			ScheduleType: "once",
			ScheduleData: map[string]any{"date": "2026-08-15", "time": "10:00"},
			Timezone:     "Asia/Shanghai",
		},
	}
	created, err := svc.Create(ctx, fid, req)
	if err != nil {
		t.Fatalf("Create once: %v", err)
	}
	taskID := uuid.MustParse(created.ID)

	updated, err := svc.Update(ctx, taskID, &types.UpdateTaskRequest{
		Task: &types.Task{Timezone: "Europe/London"},
	})
	if err != nil {
		t.Fatalf("Update timezone: %v", err)
	}
	if updated.Timezone != "Europe/London" {
		t.Errorf("timezone = %q, want Europe/London", updated.Timezone)
	}
	want := time.Date(2026, 8, 15, 9, 0, 0, 0, time.UTC) // 10:00 BST
	if updated.ScheduledAt == nil || !updated.ScheduledAt.Equal(want) {
		t.Errorf("scheduled_at = %v, want %s", updated.ScheduledAt, want.Format(time.RFC3339))
	}

	if _, err := svc.Update(ctx, taskID, &types.UpdateTaskRequest{
		Task: &types.Task{Timezone: "Not/AZone"},
	}); err == nil {
		t.Error("invalid timezone update should be rejected")
	}
}

func TestTaskService_IntervalNormalizesStartDate(t *testing.T) {
	svc, _ := newTaskServiceForTZTest(t)
	ctx := ctxWithUserFamily("user-1", "fam-1")
	req := &types.CreateTaskRequest{
		Task: types.Task{
			Name:         "每三天",
			ScheduleType: "interval",
			ScheduleData: map[string]any{"time": "09:00", "days": 3},
			Timezone:     "Asia/Shanghai",
		},
	}
	task, err := svc.Create(ctx, uuid.New(), req)
	if err != nil {
		t.Fatalf("Create interval: %v", err)
	}
	sd, ok := task.ScheduleData.(map[string]any)
	if !ok {
		t.Fatalf("schedule_data type = %T", task.ScheduleData)
	}
	start, _ := sd["start_date"].(string)
	if start == "" {
		t.Fatal("interval task should be normalized with start_date")
	}
	if _, err := time.Parse("2006-01-02", start); err != nil {
		t.Errorf("start_date %q invalid: %v", start, err)
	}
}

func TestFamilyService_TimezoneDefaultAndUpdate(t *testing.T) {
	db := newScopeTestDB(t)
	familyRepo := repository.NewFamilyRepo(db)
	svc := NewFamilyService(familyRepo, repository.NewFloorPlanRepo(db), repository.NewUserRepo(db))

	userID := uuid.New().String()
	ctx := requestctx.WithScope(context.Background(), requestctx.Scope{
		UserID:          userID,
		RequestTimezone: "Europe/London",
	})

	f, err := svc.Create(ctx, &types.CreateFamilyRequest{Name: "Home"})
	if err != nil {
		t.Fatalf("Create family: %v", err)
	}
	if f.Timezone != "Europe/London" {
		t.Errorf("family timezone = %q, want Europe/London (from request_timezone)", f.Timezone)
	}

	familyID := uuid.MustParse(f.ID)
	updated, err := svc.Update(ctx, familyID, &types.UpdateFamilyRequest{Name: "Home", Timezone: "Asia/Shanghai"})
	if err != nil {
		t.Fatalf("Update family timezone: %v", err)
	}
	if updated.Timezone != "Asia/Shanghai" {
		t.Errorf("updated family timezone = %q, want Asia/Shanghai", updated.Timezone)
	}

	if _, err := svc.Update(ctx, familyID, &types.UpdateFamilyRequest{Name: "Home", Timezone: "Local"}); err == nil {
		t.Error("invalid family timezone should be rejected")
	}

	got, err := svc.Get(ctx, familyID)
	if err != nil {
		t.Fatalf("Get family: %v", err)
	}
	if got.Timezone != "Asia/Shanghai" {
		t.Errorf("Get family timezone = %q, want Asia/Shanghai", got.Timezone)
	}
}
