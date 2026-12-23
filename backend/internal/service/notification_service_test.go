package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/dezhishen/now-and-again/backend/internal/apperr"
	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/dezhishen/now-and-again/backend/pkg/notification"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

type notificationSendCall struct {
	message notification.Message
	config  map[string]any
}

type fakeNotificationPlugin struct {
	name     string
	display  string
	validate func(map[string]any) error
	send     func(context.Context, notification.Message, map[string]any) error
	mu       sync.Mutex
	calls    []notificationSendCall
}

func (f *fakeNotificationPlugin) Name() string        { return f.name }
func (f *fakeNotificationPlugin) DisplayName() string { return f.display }
func (f *fakeNotificationPlugin) Description() string { return "fake notification channel" }
func (f *fakeNotificationPlugin) ConfigSchema() []notification.ConfigField {
	return []notification.ConfigField{{Key: "required", Label: "Required", Type: "text", Required: true}}
}
func (f *fakeNotificationPlugin) ValidateConfig(config map[string]any) error {
	if f.validate != nil {
		return f.validate(config)
	}
	if value, _ := config["required"].(string); value == "" {
		return errors.New("required is required")
	}
	return nil
}
func (f *fakeNotificationPlugin) Send(ctx context.Context, msg notification.Message, config map[string]any) error {
	f.mu.Lock()
	f.calls = append(f.calls, notificationSendCall{message: msg, config: config})
	f.mu.Unlock()
	if f.send != nil {
		return f.send(ctx, msg, config)
	}
	return nil
}
func (f *fakeNotificationPlugin) Calls() []notificationSendCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]notificationSendCall(nil), f.calls...)
}

func registerNotificationFake(t *testing.T, f *fakeNotificationPlugin) *fakeNotificationPlugin {
	t.Helper()
	if f.name == "" {
		f.name = "fake-" + uuid.NewString()
	}
	if f.display == "" {
		f.display = "Fake " + f.name
	}
	notification.Register(f)
	t.Cleanup(func() {
		// The registry is process-global and append-only in production; tests
		// use unique names so cleanup is not required.
	})
	return f
}

func newNotificationTestEnv(t *testing.T) (*NotificationService, *repository.NotificationRepo, *gorm.DB) {
	t.Helper()
	db := newScopeTestDB(t)
	if err := db.AutoMigrate(&model.NotificationEventSettingModel{}); err != nil {
		t.Fatalf("migrate event settings: %v", err)
	}
	repo := repository.NewNotificationRepo(db)
	svc := NewNotificationService(repo)
	return svc, repo, db
}

func validNotificationChannelInput(pluginName string) types.NotificationChannelInput {
	return types.NotificationChannelInput{
		Channel: pluginName,
		Enabled: true,
		Config:  map[string]any{"required": "ok"},
	}
}

func assertAppErrKind(t *testing.T, err error, kind apperr.Kind) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error kind %v, got nil", kind)
	}
	ae, ok := apperr.As(err)
	if !ok || ae.Kind != kind {
		t.Fatalf("error = %v, want kind %v", err, kind)
	}
}

func resetFakeNotificationCalls(plugin *fakeNotificationPlugin) {
	plugin.mu.Lock()
	plugin.calls = nil
	plugin.mu.Unlock()
}

func TestNotificationService_ChannelPluginsAndBuiltinEmail(t *testing.T) {
	svc, _, _ := newNotificationTestEnv(t)
	ctx := ctxWithUser(uuid.NewString())

	plugins := svc.ListChannelPlugins(ctx)
	if len(plugins) == 0 {
		t.Fatal("expected at least builtin plugins")
	}
	var emailDescriptor *types.NotificationChannelPlugin
	for i := range plugins {
		if plugins[i].Name == "email" {
			emailDescriptor = &plugins[i]
			break
		}
	}
	if emailDescriptor == nil {
		t.Fatalf("builtin email plugin not registered: %+v", plugins)
	}
	if emailDescriptor.DisplayName == "" || len(emailDescriptor.ConfigSchema) == 0 {
		t.Fatalf("email descriptor incomplete: %+v", emailDescriptor)
	}
	hasHost := false
	for _, field := range emailDescriptor.ConfigSchema {
		if field.Key == "smtp_host" {
			hasHost = true
		}
	}
	if !hasHost {
		t.Fatalf("email schema missing smtp_host: %+v", emailDescriptor.ConfigSchema)
	}
}

func TestNotificationService_ChannelCRUDAndUserIsolation(t *testing.T) {
	svc, repo, _ := newNotificationTestEnv(t)
	plugin := registerNotificationFake(t, &fakeNotificationPlugin{})
	userA := uuid.NewString()
	userB := uuid.NewString()
	ctxA := ctxWithUser(userA)
	ctxB := ctxWithUser(userB)

	if _, err := svc.CreateChannel(ctxWithUser(""), validNotificationChannelInput(plugin.name)); err == nil {
		t.Fatal("anonymous user should not create channels")
	} else {
		assertAppErrKind(t, err, apperr.KindUnauthorized)
	}
	if _, err := svc.CreateChannel(ctxA, validNotificationChannelInput("missing-"+uuid.NewString())); err == nil {
		t.Fatal("unknown plugin should fail validation")
	} else {
		assertAppErrKind(t, err, apperr.KindValidation)
	}
	badConfig := validNotificationChannelInput(plugin.name)
	badConfig.Config = map[string]any{}
	if _, err := svc.CreateChannel(ctxA, badConfig); err == nil {
		t.Fatal("plugin validation failure should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindValidation)
	}

	created, err := svc.CreateChannel(ctxA, validNotificationChannelInput(plugin.name))
	if err != nil {
		t.Fatalf("CreateChannel: %v", err)
	}
	if created.ID == "" || created.UserID != userA || created.Channel != plugin.name || !created.Enabled {
		t.Fatalf("created channel = %+v", created)
	}
	if created.Name != plugin.display {
		t.Fatalf("default name = %q, want %q", created.Name, plugin.display)
	}
	if created.Config["required"] != "ok" {
		t.Fatalf("config roundtrip = %+v", created.Config)
	}

	secondInput := validNotificationChannelInput(plugin.name)
	secondInput.Name = "second"
	secondInput.SortOrder = 2
	second, err := svc.CreateChannel(ctxA, secondInput)
	if err != nil {
		t.Fatalf("CreateChannel second: %v", err)
	}
	listed, err := svc.ListChannels(ctxA)
	if err != nil {
		t.Fatalf("ListChannels: %v", err)
	}
	if len(listed) != 2 || listed[0].ID != created.ID || listed[1].ID != second.ID {
		t.Fatalf("listed channels = %+v", listed)
	}
	if others, err := svc.ListChannels(ctxB); err != nil || len(others) != 0 {
		t.Fatalf("other user channels = %+v err=%v", others, err)
	}

	updateInput := validNotificationChannelInput(plugin.name)
	updateInput.Name = "renamed"
	updateInput.Enabled = false
	updateInput.Config = map[string]any{"required": "updated"}
	updated, err := svc.UpdateChannel(ctxA, created.ID, updateInput)
	if err != nil {
		t.Fatalf("UpdateChannel: %v", err)
	}
	if updated.Name != "renamed" || updated.Enabled || updated.Config["required"] != "updated" {
		t.Fatalf("updated channel = %+v", updated)
	}
	if _, err := svc.UpdateChannel(ctxB, created.ID, updateInput); err == nil {
		t.Fatal("cross-user update should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindNotFound)
	}
	badUpdate := validNotificationChannelInput(plugin.name)
	badUpdate.Config = map[string]any{}
	if _, err := svc.UpdateChannel(ctxA, created.ID, badUpdate); err == nil {
		t.Fatal("invalid update config should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindValidation)
	}
	unchanged, err := repo.FindChannel(userA, created.ID)
	if err != nil || unchanged.Name != "renamed" {
		t.Fatalf("failed update must not persist: %+v err=%v", unchanged, err)
	}

	// TestChannel sends through the plugin with the supplied message.
	testPlugin := registerNotificationFake(t, &fakeNotificationPlugin{})
	testChannel, err := svc.CreateChannel(ctxA, validNotificationChannelInput(testPlugin.name))
	if err != nil {
		t.Fatalf("CreateChannel for test: %v", err)
	}
	result, err := svc.TestChannel(ctxA, testChannel.ID, types.NotificationChannelTestRequest{Title: "测试标题", Content: "测试内容"})
	if err != nil {
		t.Fatalf("TestChannel: %v", err)
	}
	if result == nil || !result.Success || result.ChannelID != testChannel.ID {
		t.Fatalf("TestChannel result = %+v", result)
	}
	calls := testPlugin.Calls()
	if len(calls) != 1 || calls[0].message.Title != "测试标题" || calls[0].message.Content != "测试内容" || calls[0].config["required"] != "ok" {
		t.Fatalf("TestChannel plugin call = %+v", calls)
	}
	if _, err := svc.TestChannel(ctxB, testChannel.ID, types.NotificationChannelTestRequest{}); err == nil {
		t.Fatal("cross-user TestChannel should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindNotFound)
	}

	if err := svc.DeleteChannel(ctxB, second.ID); err == nil {
		t.Fatal("cross-user delete should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindNotFound)
	}
	if err := svc.DeleteChannel(ctxA, second.ID); err != nil {
		t.Fatalf("DeleteChannel: %v", err)
	}
	if _, err := repo.FindChannel(userA, second.ID); err == nil {
		t.Fatal("deleted channel still exists")
	}
}

func TestNotificationService_SettingsAndQuietHours(t *testing.T) {
	svc, repo, _ := newNotificationTestEnv(t)
	plugin := registerNotificationFake(t, &fakeNotificationPlugin{})
	userA := uuid.NewString()
	userB := uuid.NewString()
	ctxA := ctxWithUser(userA)
	ctxB := ctxWithUser(userB)

	c1, err := svc.CreateChannel(ctxA, validNotificationChannelInput(plugin.name))
	if err != nil {
		t.Fatalf("create c1: %v", err)
	}
	c2Input := validNotificationChannelInput(plugin.name)
	c2Input.Name = "c2"
	c2, err := svc.CreateChannel(ctxA, c2Input)
	if err != nil {
		t.Fatalf("create c2: %v", err)
	}
	otherChannel, err := svc.CreateChannel(ctxB, validNotificationChannelInput(plugin.name))
	if err != nil {
		t.Fatalf("create other channel: %v", err)
	}

	initial, err := svc.GetSetting(ctxA)
	if err != nil {
		t.Fatalf("GetSetting initial: %v", err)
	}
	if initial == nil || initial.Enabled || len(initial.ChannelIDs) != 0 || initial.UserID != userA || initial.QuietHours.Enabled {
		t.Fatalf("initial setting = %+v", initial)
	}
	if _, err := svc.PutSetting(ctxA, types.NotificationSettingInput{Enabled: true, ChannelIDs: []string{c1.ID, otherChannel.ID}}); err == nil {
		t.Fatal("cross-user channel ID should fail validation")
	} else {
		assertAppErrKind(t, err, apperr.KindValidation)
	}
	if _, err := svc.PutSetting(ctxA, types.NotificationSettingInput{Enabled: true, ChannelIDs: []string{" "}}); err == nil {
		t.Fatal("empty channel id should fail validation")
	} else {
		assertAppErrKind(t, err, apperr.KindValidation)
	}

	invalidQuietHours := []types.NotificationQuietHours{
		{Enabled: true, End: "08:00"},
		{Enabled: true, Start: "22:00"},
		{Enabled: true, Start: "22:00", End: "22:00"},
		{Enabled: true, Start: "9:00", End: "08:00"},
		{Enabled: true, Start: "22:00", End: "24:00"},
		{Enabled: true, Start: "22:00", End: "08:00", Timezone: "Mars/Olympus"},
	}
	for _, quiet := range invalidQuietHours {
		if _, err := svc.PutSetting(ctxA, types.NotificationSettingInput{Enabled: true, ChannelIDs: []string{c1.ID}, QuietHours: quiet}); err == nil {
			t.Fatalf("invalid quiet_hours should fail: %+v", quiet)
		} else {
			assertAppErrKind(t, err, apperr.KindValidation)
		}
	}

	setting, err := svc.PutSetting(ctxA, types.NotificationSettingInput{
		Enabled:    true,
		ChannelIDs: []string{c1.ID, c2.ID, c1.ID},
		QuietHours: types.NotificationQuietHours{Enabled: true, Start: " 22:00 ", End: " 08:00 ", Timezone: " Asia/Shanghai "},
	})
	if err != nil {
		t.Fatalf("PutSetting: %v", err)
	}
	if !setting.Enabled || len(setting.ChannelIDs) != 2 || setting.ChannelIDs[0] != c1.ID || setting.ChannelIDs[1] != c2.ID {
		t.Fatalf("setting = %+v", setting)
	}
	if !setting.QuietHours.Enabled || setting.QuietHours.Start != "22:00" || setting.QuietHours.End != "08:00" || setting.QuietHours.Timezone != "Asia/Shanghai" {
		t.Fatalf("quiet hours not normalized: %+v", setting.QuietHours)
	}
	reloaded, err := svc.GetSetting(ctxA)
	if err != nil || reloaded == nil || !reloaded.Enabled || len(reloaded.ChannelIDs) != 2 || reloaded.QuietHours.Timezone != "Asia/Shanghai" {
		t.Fatalf("reloaded setting = %+v err=%v", reloaded, err)
	}
	if otherSetting, err := svc.GetSetting(ctxB); err != nil || otherSetting.Enabled || len(otherSetting.ChannelIDs) != 0 {
		t.Fatalf("other user setting = %+v err=%v", otherSetting, err)
	}
	persisted, err := repo.FindSetting(userA)
	if err != nil || persisted == nil || !persisted.Enabled {
		t.Fatalf("persisted setting = %+v err=%v", persisted, err)
	}

	// Disabled quiet hours are allowed with empty fields.
	disabledQuiet, err := svc.PutSetting(ctxA, types.NotificationSettingInput{
		Enabled: true, ChannelIDs: []string{c1.ID},
		QuietHours: types.NotificationQuietHours{Enabled: false, Start: "22:00", End: "08:00"},
	})
	if err != nil || disabledQuiet.QuietHours.Enabled || disabledQuiet.QuietHours.Start != "22:00" {
		t.Fatalf("disabled quiet hours = %+v err=%v", disabledQuiet, err)
	}
}

func TestNotificationService_PerEventSettingsAndSendEvent(t *testing.T) {
	svc, repo, _ := newNotificationTestEnv(t)
	plugin := registerNotificationFake(t, &fakeNotificationPlugin{})
	userID := uuid.NewString()
	ctx := ctxWithUser(userID)
	channel1, err := svc.CreateChannel(ctx, validNotificationChannelInput(plugin.name))
	if err != nil {
		t.Fatalf("create channel 1: %v", err)
	}
	channel2Input := validNotificationChannelInput(plugin.name)
	channel2Input.Name = "channel-2"
	channel2, err := svc.CreateChannel(ctx, channel2Input)
	if err != nil {
		t.Fatalf("create channel 2: %v", err)
	}

	initial, err := svc.GetEventSettings(ctx)
	if err != nil {
		t.Fatalf("GetEventSettings initial: %v", err)
	}
	if len(initial.Definitions) != len(types.NotificationEventKeys()) || len(initial.Settings) != len(types.NotificationEventKeys()) {
		t.Fatalf("unexpected catalog sizes: %+v", initial)
	}
	for _, event := range initial.Settings {
		if !event.Enabled || len(event.ChannelIDs) != 0 {
			t.Fatalf("event %s default = %+v", event.Event, event)
		}
	}

	if _, err := svc.PutSetting(ctx, types.NotificationSettingInput{Enabled: true, ChannelIDs: []string{channel1.ID, channel2.ID}}); err != nil {
		t.Fatalf("PutSetting: %v", err)
	}
	withDefaults, err := svc.GetEventSettings(ctx)
	if err != nil {
		t.Fatalf("GetEventSettings with global defaults: %v", err)
	}
	for _, event := range withDefaults.Settings {
		if len(event.ChannelIDs) != 0 {
			t.Fatalf("event %s should keep empty channel override until saved: %+v", event.Event, event)
		}
	}

	invalidBatches := [][]types.NotificationEventSettingInput{
		{{Event: "unknown_event", Enabled: true}},
		{{Event: types.NotificationEventTodoDueSoon}, {Event: types.NotificationEventTodoDueSoon}},
		{{Event: types.NotificationEventTodoDueSoon, ChannelIDs: []string{"missing-channel"}}},
		{{Event: types.NotificationEventTodoDueSoon, Options: map[string]any{"unknown_option": 1}}},
		{{Event: types.NotificationEventTodoDueSoon, Options: map[string]any{"lead_minutes": 0}}},
		{{Event: types.NotificationEventTodoDueSoon, Options: map[string]any{"lead_minutes": types.MaxReminderLeadMinutes + 1}}},
		{{Event: types.NotificationEventDailyDigest, Options: map[string]any{"send_times": "09:00, 25:00"}}},
		{{Event: types.NotificationEventDailyDigest, QuietHours: &types.NotificationQuietHours{Enabled: true, Start: "22:00", End: "22:00"}}},
	}
	for _, inputs := range invalidBatches {
		if _, err := svc.PutEventSettings(ctx, inputs); err == nil {
			t.Fatalf("invalid event settings should fail: %+v", inputs)
		} else {
			assertAppErrKind(t, err, apperr.KindValidation)
		}
	}

	saved, err := svc.PutEventSettings(ctx, []types.NotificationEventSettingInput{
		{
			Event:      types.NotificationEventTodoDueSoon,
			Enabled:    true,
			ChannelIDs: []string{channel1.ID},
			QuietHours: &types.NotificationQuietHours{Enabled: true, Start: "23:00", End: "07:00", Timezone: "UTC"},
			Options:    map[string]any{"lead_minutes": 60},
		},
		{
			Event:      types.NotificationEventDailyDigest,
			Enabled:    false,
			ChannelIDs: []string{channel2.ID},
			Options:    map[string]any{"send_times": "18:30, 08:15, 08:15", "include_overdue": false, "max_items": 5},
		},
	})
	if err != nil {
		t.Fatalf("PutEventSettings: %v", err)
	}
	if len(saved) != 2 {
		t.Fatalf("saved event settings = %+v", saved)
	}
	dueSoon, err := repo.FindEventSetting(userID, types.NotificationEventTodoDueSoon)
	if err != nil || !strings.Contains(dueSoon.Options, `"lead_minutes":60`) || dueSoon.QuietHours == "" {
		t.Fatalf("persisted due-soon = %+v err=%v", dueSoon, err)
	}
	digestRow, err := repo.FindEventSetting(userID, types.NotificationEventDailyDigest)
	if err != nil || digestRow.Enabled || !strings.Contains(digestRow.Options, "08:15, 18:30") ||
		!strings.Contains(digestRow.Options, `"include_overdue":false`) ||
		!strings.Contains(digestRow.Options, `"max_items":5`) {
		t.Fatalf("persisted digest = %+v err=%v", digestRow, err)
	}

	msg := notification.Message{Title: "测试", Content: "内容"}
	results, err := svc.SendEvent(context.Background(), userID, types.NotificationEventDailyDigest, msg)
	if err != nil || len(results) != 0 || len(plugin.Calls()) != 0 {
		t.Fatalf("disabled digest should skip delivery: results=%+v err=%v calls=%+v", results, err, plugin.Calls())
	}
	svc.now = func() time.Time { return time.Date(2026, 6, 1, 23, 30, 0, 0, time.UTC) }
	results, err = svc.SendEvent(context.Background(), userID, types.NotificationEventTodoDueSoon, msg)
	if err != nil || len(results) != 0 || len(plugin.Calls()) != 0 {
		t.Fatalf("event quiet-hours override should suppress delivery: results=%+v err=%v calls=%+v", results, err, plugin.Calls())
	}
	svc.now = func() time.Time { return time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC) }
	results, err = svc.SendEvent(context.Background(), userID, types.NotificationEventTodoDueSoon, msg)
	if err != nil || len(results) != 1 || results[0].ChannelID != channel1.ID || len(plugin.Calls()) != 1 {
		t.Fatalf("due-soon should deliver via its own channel: results=%+v err=%v calls=%+v", results, err, plugin.Calls())
	}
	results, err = svc.SendEvent(context.Background(), userID, types.NotificationEventTodoOverdue, msg)
	if err != nil || len(results) != 2 || len(plugin.Calls()) != 3 {
		t.Fatalf("unconfigured event should inherit global channels: results=%+v err=%v calls=%+v", results, err, plugin.Calls())
	}
	results, err = svc.SendEvent(context.Background(), userID, "unknown_event", msg)
	if err != nil || len(results) != 0 || len(plugin.Calls()) != 3 {
		t.Fatalf("unknown event should skip: results=%+v err=%v", results, err)
	}
}

func TestNotificationService_SendRoutingAndFailures(t *testing.T) {
	svc, repo, _ := newNotificationTestEnv(t)
	plugin := registerNotificationFake(t, &fakeNotificationPlugin{
		send: func(_ context.Context, msg notification.Message, cfg map[string]any) error {
			if cfg["fail"] == true {
				return errors.New("fake send failure")
			}
			return nil
		},
	})
	userID := uuid.NewString()
	ctx := ctxWithUser(userID)

	makeChannel := func(name string, config map[string]any) *types.NotificationChannel {
		t.Helper()
		input := types.NotificationChannelInput{Name: name, Channel: plugin.name, Enabled: true, Config: config}
		ch, err := svc.CreateChannel(ctx, input)
		if err != nil {
			t.Fatalf("create channel %s: %v", name, err)
		}
		return ch
	}
	c1 := makeChannel("c1", map[string]any{"required": "ok", "tag": "one"})
	c2 := makeChannel("c2", map[string]any{"required": "ok", "tag": "two"})
	c3 := makeChannel("c3", map[string]any{"required": "ok", "tag": "three"})
	if _, err := svc.PutSetting(ctx, types.NotificationSettingInput{Enabled: true, ChannelIDs: []string{c1.ID, c2.ID}}); err != nil {
		t.Fatalf("put setting: %v", err)
	}

	msg := notification.Message{Title: "提醒", Content: "任务内容"}
	results, err := svc.Send(context.Background(), userID, msg)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("Send results = %+v", results)
	}
	for _, result := range results {
		if !result.Success || result.Error != "" {
			t.Fatalf("unexpected failure result: %+v", result)
		}
	}
	calls := plugin.Calls()
	if len(calls) != 2 {
		t.Fatalf("plugin calls = %d, want 2", len(calls))
	}
	for _, call := range calls {
		if call.message.Title != "提醒" || call.message.Content != "任务内容" {
			t.Fatalf("message not propagated: %+v", call.message)
		}
	}

	// Disabled channel in settings yields a failed result but does not block the other.
	if _, err := svc.UpdateChannel(ctx, c2.ID, types.NotificationChannelInput{Name: "c2", Channel: plugin.name, Enabled: false, Config: map[string]any{"required": "ok", "tag": "two"}}); err != nil {
		t.Fatalf("disable c2: %v", err)
	}
	results, err = svc.Send(context.Background(), userID, msg)
	if err == nil {
		t.Fatal("Send with disabled channel should return an error")
	}
	if len(results) != 2 {
		t.Fatalf("Send results with disabled channel = %+v", results)
	}
	successCount := 0
	for _, result := range results {
		if result.Success {
			successCount++
		}
	}
	if successCount != 1 {
		t.Fatalf("expected one success and one failure: %+v", results)
	}
	if _, err := svc.UpdateChannel(ctx, c2.ID, types.NotificationChannelInput{Name: "c2", Channel: plugin.name, Enabled: true, Config: map[string]any{"required": "ok", "tag": "two"}}); err != nil {
		t.Fatalf("re-enable c2: %v", err)
	}

	// A plugin send error produces a failed result and does not block other channels.
	failing := makeChannel("failing", map[string]any{"required": "ok", "fail": true})
	if _, err := svc.PutSetting(ctx, types.NotificationSettingInput{Enabled: true, ChannelIDs: []string{c1.ID, failing.ID, c2.ID}}); err != nil {
		t.Fatalf("put setting with failing channel: %v", err)
	}
	results, err = svc.Send(context.Background(), userID, msg)
	if err == nil || !strings.Contains(err.Error(), "fake send failure") {
		t.Fatalf("Send error = %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("results = %+v", results)
	}
	failedCount := 0
	for _, result := range results {
		if !result.Success {
			failedCount++
			if result.ChannelID == failing.ID && !strings.Contains(result.Error, "fake send failure") {
				t.Fatalf("failing result error = %+v", result)
			}
		}
	}
	if failedCount != 1 {
		t.Fatalf("failed count = %d, results = %+v", failedCount, results)
	}

	// Missing plugin becomes a per-channel failure.
	if err := repo.CreateChannel(&repository.NotificationChannelModel{
		UserID: userID, Name: "no-plugin", Channel: "missing-plugin-" + uuid.NewString(), Enabled: true, Config: `{"required":"ok"}`,
	}); err != nil {
		t.Fatalf("create orphan channel: %v", err)
	}
	channels, err := repo.ListChannels(userID)
	if err != nil {
		t.Fatalf("list channels: %v", err)
	}
	var orphanID string
	for i := range channels {
		if channels[i].Name == "no-plugin" {
			orphanID = channels[i].ID
		}
	}
	if orphanID == "" {
		t.Fatal("orphan channel not found")
	}
	if _, err := svc.PutSetting(ctx, types.NotificationSettingInput{Enabled: true, ChannelIDs: []string{c1.ID, orphanID}}); err != nil {
		t.Fatalf("put setting with orphan: %v", err)
	}
	results, err = svc.Send(context.Background(), userID, msg)
	if err == nil {
		t.Fatal("Send with missing plugin should fail")
	}
	if len(results) != 2 || !results[0].Success || results[1].Success {
		t.Fatalf("orphan results = %+v", results)
	}

	// Disabled setting sends nothing and returns no error.
	if _, err := svc.PutSetting(ctx, types.NotificationSettingInput{Enabled: false, ChannelIDs: []string{c3.ID}}); err != nil {
		t.Fatalf("disable setting: %v", err)
	}
	results, err = svc.Send(context.Background(), userID, msg)
	if err != nil || len(results) != 0 {
		t.Fatalf("disabled setting Send = %+v err=%v", results, err)
	}

	// User without settings sends nothing.
	results, err = svc.Send(context.Background(), uuid.NewString(), msg)
	if err != nil || len(results) != 0 {
		t.Fatalf("no setting Send = %+v err=%v", results, err)
	}
}

func TestNotificationService_SendRespectsQuietHours(t *testing.T) {
	svc, _, _ := newNotificationTestEnv(t)
	plugin := registerNotificationFake(t, &fakeNotificationPlugin{})
	userID := uuid.NewString()
	ctx := ctxWithUser(userID)
	channel, err := svc.CreateChannel(ctx, validNotificationChannelInput(plugin.name))
	if err != nil {
		t.Fatalf("create channel: %v", err)
	}
	if _, err := svc.PutSetting(ctx, types.NotificationSettingInput{
		Enabled:    true,
		ChannelIDs: []string{channel.ID},
		QuietHours: types.NotificationQuietHours{Enabled: true, Start: "22:00", End: "08:00", Timezone: "Asia/Shanghai"},
	}); err != nil {
		t.Fatalf("put setting: %v", err)
	}
	msg := notification.Message{Title: "t", Content: "c"}

	// 23:00 Asia/Shanghai (15:00 UTC) is quiet.
	svc.now = func() time.Time { return time.Date(2026, 6, 1, 15, 0, 0, 0, time.UTC) }
	results, err := svc.Send(context.Background(), userID, msg)
	if err != nil || len(results) != 0 {
		t.Fatalf("quiet time Send = %+v err=%v", results, err)
	}
	if len(plugin.Calls()) != 0 {
		t.Fatalf("quiet time should not call plugin: %+v", plugin.Calls())
	}

	// 07:59 Asia/Shanghai (23:59 UTC) is still inside the cross-midnight window.
	svc.now = func() time.Time { return time.Date(2026, 6, 1, 23, 59, 0, 0, time.UTC) }
	results, err = svc.Send(context.Background(), userID, msg)
	if err != nil || len(results) != 0 {
		t.Fatalf("late quiet time Send = %+v err=%v", results, err)
	}

	// 08:00 Asia/Shanghai is outside the half-open window [22:00, 08:00).
	svc.now = func() time.Time { return time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC) }
	results, err = svc.Send(context.Background(), userID, msg)
	if err != nil || len(results) != 1 || !results[0].Success {
		t.Fatalf("daytime Send = %+v err=%v", results, err)
	}
	if len(plugin.Calls()) != 1 {
		t.Fatalf("daytime plugin calls = %d, want 1", len(plugin.Calls()))
	}

	// Empty timezone falls back to UTC.
	svc.now = func() time.Time { return time.Date(2026, 6, 1, 23, 0, 0, 0, time.UTC) }
	if !svc.isQuietHours(types.NotificationQuietHours{Enabled: true, Start: "22:00", End: "08:00"}, svc.now()) {
		t.Fatal("quiet hours without timezone should fall back to UTC")
	}
	if svc.isQuietHours(types.NotificationQuietHours{Enabled: false, Start: "22:00", End: "08:00"}, svc.now()) {
		t.Fatal("disabled quiet hours should never be active")
	}
}
