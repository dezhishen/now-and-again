package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/dezhishen/now-and-again/backend/pkg/notification"
	"github.com/dezhishen/now-and-again/backend/pkg/taskkind"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

type sentNotification struct {
	userID  string
	event   string
	title   string
	content string
}

type recordingNotifier struct {
	mu            sync.Mutex
	messages      []sentNotification
	settings      map[string]*types.NotificationSetting
	eventSettings map[string]map[string]*types.NotificationEventSetting
	fail          bool
}

func (f *recordingNotifier) SendEvent(_ context.Context, userID, event string, message notification.Message) ([]types.NotificationSendResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.messages = append(f.messages, sentNotification{userID: userID, event: event, title: message.Title, content: message.Content})
	if f.fail {
		return []types.NotificationSendResult{{ChannelID: "fake", Success: false, Error: "fake failure"}}, errors.New("fake failure")
	}
	return []types.NotificationSendResult{{ChannelID: "fake", Success: true}}, nil
}

func (f *recordingNotifier) ResolveSetting(userID string) (*types.NotificationSetting, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.settings == nil {
		return nil, nil
	}
	return f.settings[userID], nil
}

func (f *recordingNotifier) ResolveEventSetting(userID, event string) (*types.NotificationEventSetting, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.eventSettings != nil {
		if byEvent := f.eventSettings[userID]; byEvent != nil {
			if setting := byEvent[event]; setting != nil {
				return setting, nil
			}
		}
	}
	return &types.NotificationEventSetting{
		Event:   event,
		Enabled: true,
		Options: types.DefaultNotificationEventOptions(event),
	}, nil
}

func (f *recordingNotifier) clear() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.messages = nil
}

func (f *recordingNotifier) all() []sentNotification {
	f.mu.Lock()
	defer f.mu.Unlock()
	result := make([]sentNotification, len(f.messages))
	copy(result, f.messages)
	return result
}

func seedNotificationUser(t *testing.T, db *gorm.DB, id, displayName string) {
	t.Helper()
	user := &model.UserModel{
		BaseModel:   model.BaseModel{ID: id},
		DisplayName: displayName,
		Email:       id + "@example.com",
		Timezone:    "UTC",
	}
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("seed user %s: %v", id, err)
	}
}

func TestFamilyAndGroupJoinNotifications(t *testing.T) {
	db := newScopeTestDB(t)
	for _, u := range []struct{ id, name string }{
		{"owner", "家庭所有者"},
		{"admin", "家庭管理员"},
		{"member", "普通成员"},
		{"applicant", "申请人"},
		{"applicant2", "小组申请人"},
	} {
		seedNotificationUser(t, db, u.id, u.name)
	}

	familyID := uuid.NewString()
	if err := db.Create(&model.FamilyModel{
		BaseModel:  model.BaseModel{ID: familyID},
		Name:       "测试家庭",
		InviteCode: "JOINME",
		CreatedBy:  "owner",
		Timezone:   "UTC",
	}).Error; err != nil {
		t.Fatalf("seed family: %v", err)
	}
	for _, m := range []model.FamilyMemberModel{
		{FamilyID: familyID, UserID: "owner", Role: "owner", Status: "active"},
		{FamilyID: familyID, UserID: "admin", Role: "admin", Status: "active"},
		{FamilyID: familyID, UserID: "member", Role: "member", Status: "active"},
	} {
		if err := db.Create(&m).Error; err != nil {
			t.Fatalf("seed member %s: %v", m.UserID, err)
		}
	}

	notifier := &recordingNotifier{}
	svc := NewFamilyService(repository.NewFamilyRepo(db), repository.NewFloorPlanRepo(db), repository.NewUserRepo(db), notifier)

	if _, err := svc.Join(ctxWithUser("applicant"), &types.JoinFamilyRequest{InviteCode: "JOINME"}); err != nil {
		t.Fatalf("Join: %v", err)
	}
	msgs := notifier.all()
	if len(msgs) != 2 {
		t.Fatalf("family join request should notify 2 managers, got %d: %+v", len(msgs), msgs)
	}
	recipients := map[string]bool{}
	for _, msg := range msgs {
		recipients[msg.userID] = true
		if msg.title != "新的家庭加入申请" {
			t.Errorf("unexpected title: %q", msg.title)
		}
		if !strings.Contains(msg.content, "申请人") || !strings.Contains(msg.content, "测试家庭") {
			t.Errorf("unexpected content: %q", msg.content)
		}
	}
	if !recipients["owner"] || !recipients["admin"] || recipients["member"] || recipients["applicant"] {
		t.Errorf("unexpected recipients: %+v", recipients)
	}

	notifier.clear()
	if err := svc.ReviewJoinRequest(ctxWithUser("owner"), uuid.MustParse(familyID), &types.ReviewJoinRequest{
		UserID: "applicant",
		Action: types.MemberStatusActive,
	}); err != nil {
		t.Fatalf("ReviewJoinRequest: %v", err)
	}
	msgs = notifier.all()
	if len(msgs) != 1 || msgs[0].userID != "applicant" || msgs[0].title != "家庭加入申请已通过" {
		t.Fatalf("unexpected approval notification: %+v", msgs)
	}

	groupID := uuid.NewString()
	if err := db.Create(&model.FamilyGroupModel{
		BaseModel: model.BaseModel{ID: groupID},
		FamilyID:  familyID,
		Name:      "测试小组",
		CreatedBy: "owner",
	}).Error; err != nil {
		t.Fatalf("seed group: %v", err)
	}
	if err := db.Create(&model.FamilyGroupMemberModel{
		GroupID: groupID, UserID: "owner", Role: "owner", Status: "active",
	}).Error; err != nil {
		t.Fatalf("seed group owner: %v", err)
	}

	notifier.clear()
	groupCtx := ctxWithUserFamily("applicant2", familyID)
	if _, err := svc.JoinGroup(groupCtx, uuid.MustParse(groupID)); err != nil {
		t.Fatalf("JoinGroup: %v", err)
	}
	msgs = notifier.all()
	if len(msgs) != 1 || msgs[0].userID != "owner" || msgs[0].title != "新的小组加入申请" {
		t.Fatalf("unexpected group join notification: %+v", msgs)
	}
	if !strings.Contains(msgs[0].content, "小组申请人") || !strings.Contains(msgs[0].content, "测试小组") {
		t.Errorf("unexpected group content: %q", msgs[0].content)
	}

	notifier.clear()
	if err := svc.ReviewGroupJoinRequest(ctxWithUserFamily("owner", familyID), uuid.MustParse(groupID), &types.ReviewGroupJoinRequest{
		UserID: "applicant2",
		Action: types.MemberStatusRejected,
	}); err != nil {
		t.Fatalf("ReviewGroupJoinRequest: %v", err)
	}
	msgs = notifier.all()
	if len(msgs) != 1 || msgs[0].userID != "applicant2" || msgs[0].title != "小组加入申请未通过" {
		t.Fatalf("unexpected group review notification: %+v", msgs)
	}
}

func TestTaskStorage_CreateTodo_NotifiesDelegatedStepOnly(t *testing.T) {
	db := newTestDB(t)
	repo := repository.NewTaskRepo(db)
	root := createRootTask(t, db, nil)

	step := createChildTask(t, db, root.ID, nil)
	if err := db.Model(&model.TaskModel{}).Where("id = ?", step.ID).Updates(map[string]any{
		"kind":       "simple",
		"owner_kind": "chain",
		"timezone":   "UTC",
		"created_by": "assignee",
	}).Error; err != nil {
		t.Fatalf("mark chain step: %v", err)
	}
	notifier := &recordingNotifier{}
	storage := &_taskStorage{repo: repo, taskManager: taskkind.NewTaskManager(), notifier: notifier}

	todo, err := storage.CreateTodo(step.ID, "上一步备注")
	if err != nil || todo == nil {
		t.Fatalf("CreateTodo: todo=%v err=%v", todo, err)
	}
	msgs := notifier.all()
	if len(msgs) != 1 {
		t.Fatalf("expected 1 chain step notification, got %+v", msgs)
	}
	if msgs[0].userID != "assignee" || msgs[0].title != "下一步待办已生成" {
		t.Errorf("unexpected notification: %+v", msgs[0])
	}
	if !strings.Contains(msgs[0].content, "子任务") || !strings.Contains(msgs[0].content, "上一步备注") {
		t.Errorf("unexpected content: %q", msgs[0].content)
	}

	branch := createChildTask(t, db, root.ID, nil)
	if err := db.Model(&model.TaskModel{}).Where("id = ?", branch.ID).Updates(map[string]any{
		"kind":       "simple",
		"owner_kind": "simple",
		"timezone":   "UTC",
		"created_by": "assignee",
	}).Error; err != nil {
		t.Fatalf("mark internal branch: %v", err)
	}
	if _, err := storage.CreateTodo(branch.ID, ""); err != nil {
		t.Fatalf("CreateTodo branch: %v", err)
	}
	if got := len(notifier.all()); got != 1 {
		t.Fatalf("internal branch todo must not notify, got %d messages", got)
	}
}

func newReminderTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := newScopeTestDB(t)
	if err := db.AutoMigrate(&model.NotificationDeliveryModel{}); err != nil {
		t.Fatalf("migrate notification deliveries: %v", err)
	}
	return db
}

func seedReminderTask(t *testing.T, db *gorm.DB, assignedTo string) *model.TaskModel {
	t.Helper()
	taskID := uuid.New().String()
	task := &model.TaskModel{
		BaseModel:    model.BaseModel{ID: taskID},
		FamilyID:     "fam-reminder",
		RootTaskID:   taskID,
		IsRoot:       true,
		Name:         "清理设备",
		ScheduleType: "once",
		ScheduleData: `{"time":"09:00"}`,
		Timezone:     "UTC",
		Enabled:      true,
		Kind:         "simple",
		OwnerKind:    "simple",
		CreatedBy:    assignedTo,
	}
	if err := db.Create(task).Error; err != nil {
		t.Fatalf("seed task: %v", err)
	}
	return task
}

func seedReminderTodo(t *testing.T, db *gorm.DB, task *model.TaskModel, due time.Time) {
	t.Helper()
	todo := &model.TodoModel{
		BaseModel:  model.BaseModel{ID: uuid.New().String()},
		TaskID:     task.ID,
		FamilyID:   task.FamilyID,
		RootID:     task.ID,
		AssignedTo: sql.NullString{String: task.CreatedBy, Valid: true},
		Status:     "pending",
		TaskName:   task.Name,
		TaskKind:   task.Kind,
		DueStart:   due.Add(-time.Hour),
		DueDate:    due,
	}
	if err := db.Create(todo).Error; err != nil {
		t.Fatalf("seed todo: %v", err)
	}
}

func TestNotificationReminderService_DueOverdueDigestAndDedupe(t *testing.T) {
	db := newReminderTestDB(t)
	seedNotificationUser(t, db, "u1", "用户一")
	task := seedReminderTask(t, db, "u1")
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	seedReminderTodo(t, db, task, now.Add(-time.Hour))
	seedReminderTodo(t, db, task, now.Add(2*time.Hour))
	seedReminderTodo(t, db, task, now.Add(48*time.Hour))

	notifier := &recordingNotifier{settings: map[string]*types.NotificationSetting{
		"u1": {UserID: "u1", Enabled: true, ChannelIDs: []string{"fake"}},
	}}
	svc := NewNotificationReminderService(
		repository.NewTaskRepo(db),
		repository.NewNotificationRepo(db),
		notifier,
		repository.NewUserRepo(db),
	)
	svc.now = func() time.Time { return now }

	if err := svc.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	msgs := notifier.all()
	if len(msgs) != 3 {
		t.Fatalf("expected due, overdue and digest messages, got %d: %+v", len(msgs), msgs)
	}
	titles := map[string]bool{}
	for _, msg := range msgs {
		titles[msg.title] = true
		if msg.userID != "u1" {
			t.Errorf("unexpected recipient: %+v", msg)
		}
	}
	if !titles["待办已逾期"] || !titles["待办即将到期"] || !titles["每日待办摘要（2026-06-01）"] {
		t.Errorf("unexpected titles: %+v", titles)
	}

	if err := svc.RunOnce(context.Background()); err != nil {
		t.Fatalf("second RunOnce: %v", err)
	}
	if got := len(notifier.all()); got != 3 {
		t.Fatalf("second scan must not resend notifications, got %d messages", got)
	}
	var deliveries int64
	if err := db.Model(&model.NotificationDeliveryModel{}).Count(&deliveries).Error; err != nil {
		t.Fatalf("count deliveries: %v", err)
	}
	if deliveries != 3 {
		t.Fatalf("expected 3 delivery records, got %d", deliveries)
	}
}

func TestNotificationReminderService_UsesPerUserTriggerConfig(t *testing.T) {
	db := newReminderTestDB(t)
	seedNotificationUser(t, db, "u1", "用户一")
	task := seedReminderTask(t, db, "u1")
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	seedReminderTodo(t, db, task, now.Add(20*time.Minute))
	seedReminderTodo(t, db, task, now.Add(time.Hour))

	dueSoon := &types.NotificationEventSetting{
		Event:   types.NotificationEventTodoDueSoon,
		Enabled: false,
		Options: map[string]any{"lead_minutes": 30},
	}
	digest := &types.NotificationEventSetting{
		Event:   types.NotificationEventDailyDigest,
		Enabled: true,
		Options: map[string]any{
			"send_times":      "11:00",
			"include_overdue": true,
			"include_undated": true,
			"max_items":       10,
		},
	}
	notifier := &recordingNotifier{
		settings: map[string]*types.NotificationSetting{
			"u1": {UserID: "u1", Enabled: true, ChannelIDs: []string{"fake"}},
		},
		eventSettings: map[string]map[string]*types.NotificationEventSetting{
			"u1": {
				types.NotificationEventTodoDueSoon: dueSoon,
				types.NotificationEventTodoOverdue: {Event: types.NotificationEventTodoOverdue, Enabled: true, Options: types.DefaultNotificationEventOptions(types.NotificationEventTodoOverdue)},
				types.NotificationEventDailyDigest: digest,
			},
		},
	}
	svc := NewNotificationReminderService(
		repository.NewTaskRepo(db),
		repository.NewNotificationRepo(db),
		notifier,
		repository.NewUserRepo(db),
	)
	svc.now = func() time.Time { return now }

	if err := svc.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce with disabled event: %v", err)
	}
	if got := len(notifier.all()); got != 0 {
		t.Fatalf("disabled due-soon event and future digest should send nothing, got %+v", notifier.all())
	}

	dueSoon.Enabled = true
	if err := svc.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce with custom schedule: %v", err)
	}
	msgs := notifier.all()
	if len(msgs) != 1 {
		t.Fatalf("lead=30 should only notify the 20-minute todo once and digest is before 11:00, got %+v", msgs)
	}
	if msgs[0].event != types.NotificationEventTodoDueSoon || msgs[0].title != "待办即将到期" {
		t.Fatalf("unexpected event notification: %+v", msgs[0])
	}
}

func TestNotificationReminderService_EventOptionsRepeatAndDigestFilters(t *testing.T) {
	db := newReminderTestDB(t)
	seedNotificationUser(t, db, "u1", "用户一")
	task := seedReminderTask(t, db, "u1")
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	seedReminderTodo(t, db, task, now.Add(-2*time.Hour))
	seedReminderTodo(t, db, task, now.Add(48*time.Hour))
	seedReminderTodo(t, db, task, now.Add(72*time.Hour))
	undated := &model.TodoModel{
		BaseModel:  model.BaseModel{ID: uuid.NewString()},
		TaskID:     task.ID,
		FamilyID:   task.FamilyID,
		RootID:     task.ID,
		AssignedTo: sql.NullString{String: "u1", Valid: true},
		Status:     "pending",
		TaskName:   task.Name,
		TaskKind:   task.Kind,
	}
	if err := db.Create(undated).Error; err != nil {
		t.Fatalf("seed undated todo: %v", err)
	}

	notifier := &recordingNotifier{
		settings: map[string]*types.NotificationSetting{
			"u1": {UserID: "u1", Enabled: true, ChannelIDs: []string{"fake"}},
		},
		eventSettings: map[string]map[string]*types.NotificationEventSetting{
			"u1": {
				types.NotificationEventTodoDueSoon: {Event: types.NotificationEventTodoDueSoon, Enabled: false, Options: types.DefaultNotificationEventOptions(types.NotificationEventTodoDueSoon)},
				types.NotificationEventTodoOverdue: {
					Event:   types.NotificationEventTodoOverdue,
					Enabled: true,
					Options: map[string]any{"repeat_interval_minutes": 60, "max_repeats": 2},
				},
				types.NotificationEventDailyDigest: {
					Event:   types.NotificationEventDailyDigest,
					Enabled: true,
					Options: map[string]any{
						"send_times":      "09:00, 18:00",
						"include_overdue": false,
						"include_undated": false,
						"max_items":       1,
					},
				},
			},
		},
	}
	svc := NewNotificationReminderService(
		repository.NewTaskRepo(db),
		repository.NewNotificationRepo(db),
		notifier,
		repository.NewUserRepo(db),
	)
	svc.now = func() time.Time { return now }

	if err := svc.RunOnce(context.Background()); err != nil {
		t.Fatalf("first RunOnce: %v", err)
	}
	msgs := notifier.all()
	if len(msgs) != 2 {
		t.Fatalf("expected overdue repeat and filtered digest, got %+v", msgs)
	}
	for _, msg := range msgs {
		switch msg.event {
		case types.NotificationEventTodoOverdue:
			if msg.title != "待办已逾期" {
				t.Fatalf("unexpected overdue notification: %+v", msg)
			}
		case types.NotificationEventDailyDigest:
			if !strings.Contains(msg.content, "你当前有 2 项待办") || !strings.Contains(msg.content, "另有 1 项待办") || strings.Contains(msg.content, "[已逾期]") {
				t.Fatalf("unexpected digest content: %q", msg.content)
			}
			if !strings.Contains(msg.title, "2026-06-01") {
				t.Fatalf("unexpected digest title: %q", msg.title)
			}
		default:
			t.Fatalf("unexpected event: %+v", msg)
		}
	}

	if err := svc.RunOnce(context.Background()); err != nil {
		t.Fatalf("second RunOnce: %v", err)
	}
	if got := len(notifier.all()); got != 2 {
		t.Fatalf("second scan must not resend, got %d messages", got)
	}

	// Five hours overdue exceeds max_repeats=2 for interval 60 minutes.
	now = time.Date(2026, 6, 1, 13, 0, 0, 0, time.UTC)
	if err := svc.RunOnce(context.Background()); err != nil {
		t.Fatalf("third RunOnce: %v", err)
	}
	if got := len(notifier.all()); got != 2 {
		t.Fatalf("repeat limit should suppress reminder, got %d messages", got)
	}
}

func TestNotificationReminderService_RetriesAfterFailedDelivery(t *testing.T) {
	db := newReminderTestDB(t)
	seedNotificationUser(t, db, "u1", "用户一")
	task := seedReminderTask(t, db, "u1")
	now := time.Date(2026, 6, 1, 8, 0, 0, 0, time.UTC)
	seedReminderTodo(t, db, task, now.Add(2*time.Hour))

	notifier := &recordingNotifier{
		settings: map[string]*types.NotificationSetting{
			"u1": {UserID: "u1", Enabled: true, ChannelIDs: []string{"fake"}},
		},
		fail: true,
	}
	svc := NewNotificationReminderService(
		repository.NewTaskRepo(db),
		repository.NewNotificationRepo(db),
		notifier,
		repository.NewUserRepo(db),
	)
	svc.now = func() time.Time { return now }

	if err := svc.RunOnce(context.Background()); err != nil {
		t.Fatalf("first RunOnce: %v", err)
	}
	if len(notifier.all()) != 1 {
		t.Fatalf("expected one attempted delivery")
	}
	var deliveries int64
	db.Model(&model.NotificationDeliveryModel{}).Count(&deliveries)
	if deliveries != 0 {
		t.Fatalf("failed delivery must not be recorded, got %d", deliveries)
	}

	notifier.mu.Lock()
	notifier.fail = false
	notifier.messages = nil
	notifier.mu.Unlock()
	if err := svc.RunOnce(context.Background()); err != nil {
		t.Fatalf("second RunOnce: %v", err)
	}
	if len(notifier.all()) != 1 {
		t.Fatalf("expected retry delivery")
	}
	db.Model(&model.NotificationDeliveryModel{}).Count(&deliveries)
	if deliveries != 1 {
		t.Fatalf("successful retry must be recorded, got %d", deliveries)
	}
}
