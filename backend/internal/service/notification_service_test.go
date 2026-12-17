package service

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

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

func newNotificationTestEnv(t *testing.T) (*NotificationService, *repository.NotificationRepo, *repository.TaskRepo, *gorm.DB) {
	t.Helper()
	db := newScopeTestDB(t)
	repo := repository.NewNotificationRepo(db)
	taskRepo := repository.NewTaskRepo(db)
	familyRepo := repository.NewFamilyRepo(db)
	svc := NewNotificationService(repo, taskRepo, familyRepo)
	return svc, repo, taskRepo, db
}

func seedNotificationFamily(t *testing.T, db *gorm.DB, familyID, userID, role string) {
	t.Helper()
	var familyCount int64
	if err := db.Model(&model.FamilyModel{}).Where("id = ?", familyID).Count(&familyCount).Error; err != nil {
		t.Fatalf("count family: %v", err)
	}
	if familyCount == 0 {
		fam := &model.FamilyModel{
			BaseModel:  model.BaseModel{ID: familyID},
			Name:       "fam-" + familyID[:8],
			InviteCode: "inv-" + uuid.NewString()[:8],
			CreatedBy:  userID,
			Timezone:   "UTC",
		}
		if err := db.Create(fam).Error; err != nil {
			t.Fatalf("create family: %v", err)
		}
	}
	member := &model.FamilyMemberModel{
		BaseModel: model.BaseModel{ID: uuid.NewString()},
		FamilyID:  familyID,
		UserID:    userID,
		Role:      role,
		Status:    "active",
	}
	if err := db.Create(member).Error; err != nil {
		t.Fatalf("create member: %v", err)
	}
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

func TestNotificationService_ChannelPluginsAndBuiltinEmail(t *testing.T) {
	svc, _, _, _ := newNotificationTestEnv(t)
	ctx := ctxWithUserFamily(uuid.NewString(), uuid.NewString())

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

func TestNotificationService_ChannelCRUDAndPermissions(t *testing.T) {
	svc, repo, _, db := newNotificationTestEnv(t)
	plugin := registerNotificationFake(t, &fakeNotificationPlugin{})
	famID := uuid.NewString()
	ownerID := uuid.NewString()
	memberID := uuid.NewString()
	adminID := uuid.NewString()
	seedNotificationFamily(t, db, famID, ownerID, "owner")
	seedNotificationFamily(t, db, famID, memberID, "member")
	seedNotificationFamily(t, db, famID, adminID, "admin")
	otherFamID := uuid.NewString()
	otherOwnerID := uuid.NewString()
	seedNotificationFamily(t, db, otherFamID, otherOwnerID, "owner")

	ownerCtx := ctxWithUserFamily(ownerID, famID)
	memberCtx := ctxWithUserFamily(memberID, famID)
	adminCtx := ctxWithUserFamily(adminID, famID)
	otherCtx := ctxWithUserFamily(otherOwnerID, otherFamID)

	if _, err := svc.CreateChannel(memberCtx, validNotificationChannelInput(plugin.name)); err == nil {
		t.Fatal("member should not create channels")
	} else {
		assertAppErrKind(t, err, apperr.KindForbidden)
	}
	if _, err := svc.CreateChannel(ownerCtx, validNotificationChannelInput("missing-"+uuid.NewString())); err == nil {
		t.Fatal("unknown plugin should fail validation")
	} else {
		assertAppErrKind(t, err, apperr.KindValidation)
	}
	badConfig := validNotificationChannelInput(plugin.name)
	badConfig.Config = map[string]any{}
	if _, err := svc.CreateChannel(ownerCtx, badConfig); err == nil {
		t.Fatal("plugin validation failure should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindValidation)
	}

	created, err := svc.CreateChannel(ownerCtx, validNotificationChannelInput(plugin.name))
	if err != nil {
		t.Fatalf("CreateChannel: %v", err)
	}
	if created.ID == "" || created.FamilyID != famID || created.Channel != plugin.name || !created.Enabled {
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
	second, err := svc.CreateChannel(ownerCtx, secondInput)
	if err != nil {
		t.Fatalf("CreateChannel second: %v", err)
	}
	if _, err := svc.CreateChannel(memberCtx, validNotificationChannelInput(plugin.name)); err == nil {
		t.Fatal("member create should stay forbidden")
	}
	if _, err := svc.ListChannels(memberCtx); err == nil {
		t.Fatal("member should not list channels")
	} else {
		assertAppErrKind(t, err, apperr.KindForbidden)
	}
	listed, err := svc.ListChannels(ownerCtx)
	if err != nil {
		t.Fatalf("ListChannels: %v", err)
	}
	if len(listed) != 2 || listed[0].ID != created.ID || listed[1].ID != second.ID {
		t.Fatalf("listed channels = %+v", listed)
	}
	if others, err := svc.ListChannels(otherCtx); err != nil || len(others) != 0 {
		t.Fatalf("other family channels = %+v err=%v", others, err)
	}

	updateInput := validNotificationChannelInput(plugin.name)
	updateInput.Name = "renamed"
	updateInput.Enabled = false
	updateInput.Config = map[string]any{"required": "updated"}
	updated, err := svc.UpdateChannel(adminCtx, created.ID, updateInput)
	if err != nil {
		t.Fatalf("admin UpdateChannel: %v", err)
	}
	if updated.Name != "renamed" || updated.Enabled || updated.Config["required"] != "updated" {
		t.Fatalf("updated channel = %+v", updated)
	}
	if _, err := svc.UpdateChannel(otherCtx, created.ID, updateInput); err == nil {
		t.Fatal("cross-family update should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindNotFound)
	}
	badUpdate := validNotificationChannelInput(plugin.name)
	badUpdate.Config = map[string]any{}
	if _, err := svc.UpdateChannel(ownerCtx, created.ID, badUpdate); err == nil {
		t.Fatal("invalid update config should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindValidation)
	}
	unchanged, err := repo.FindChannel(famID, created.ID)
	if err != nil || unchanged.Name != "renamed" {
		t.Fatalf("failed update must not persist: %+v err=%v", unchanged, err)
	}

	// TestChannel sends through the plugin with the supplied message.
	emailPlugin := registerNotificationFake(t, &fakeNotificationPlugin{})
	emailChannel, err := svc.CreateChannel(ownerCtx, validNotificationChannelInput(emailPlugin.name))
	if err != nil {
		t.Fatalf("CreateChannel for test: %v", err)
	}
	result, err := svc.TestChannel(ownerCtx, emailChannel.ID, types.NotificationChannelTestRequest{Title: "测试标题", Content: "测试内容"})
	if err != nil {
		t.Fatalf("TestChannel: %v", err)
	}
	if result == nil || !result.Success || result.ChannelID != emailChannel.ID {
		t.Fatalf("TestChannel result = %+v", result)
	}
	calls := emailPlugin.Calls()
	if len(calls) != 1 || calls[0].message.Title != "测试标题" || calls[0].message.Content != "测试内容" || calls[0].config["required"] != "ok" {
		t.Fatalf("TestChannel plugin call = %+v", calls)
	}
	if _, err := svc.TestChannel(otherCtx, emailChannel.ID, types.NotificationChannelTestRequest{}); err == nil {
		t.Fatal("cross-family TestChannel should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindNotFound)
	}
	if _, err := svc.TestChannel(memberCtx, emailChannel.ID, types.NotificationChannelTestRequest{}); err == nil {
		t.Fatal("member TestChannel should be forbidden")
	} else {
		assertAppErrKind(t, err, apperr.KindForbidden)
	}

	if err := svc.DeleteChannel(memberCtx, created.ID); err == nil {
		t.Fatal("member delete should be forbidden")
	} else {
		assertAppErrKind(t, err, apperr.KindForbidden)
	}
	if err := svc.DeleteChannel(otherCtx, second.ID); err == nil {
		t.Fatal("cross-family delete should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindNotFound)
	}
	if err := svc.DeleteChannel(ownerCtx, second.ID); err != nil {
		t.Fatalf("owner DeleteChannel: %v", err)
	}
	if _, err := repo.FindChannel(famID, second.ID); err == nil {
		t.Fatal("deleted channel still exists")
	}
}

func TestNotificationService_SettingsAndEffectiveResolution(t *testing.T) {
	svc, repo, _, db := newNotificationTestEnv(t)
	plugin := registerNotificationFake(t, &fakeNotificationPlugin{})
	famID := uuid.NewString()
	ownerID := uuid.NewString()
	memberID := uuid.NewString()
	seedNotificationFamily(t, db, famID, ownerID, "owner")
	seedNotificationFamily(t, db, famID, memberID, "member")
	otherFamID := uuid.NewString()
	otherOwnerID := uuid.NewString()
	seedNotificationFamily(t, db, otherFamID, otherOwnerID, "owner")
	ownerCtx := ctxWithUserFamily(ownerID, famID)
	memberCtx := ctxWithUserFamily(memberID, famID)
	otherCtx := ctxWithUserFamily(otherOwnerID, otherFamID)

	c1, err := svc.CreateChannel(ownerCtx, validNotificationChannelInput(plugin.name))
	if err != nil {
		t.Fatalf("create c1: %v", err)
	}
	c2Input := validNotificationChannelInput(plugin.name)
	c2Input.Name = "c2"
	c2, err := svc.CreateChannel(ownerCtx, c2Input)
	if err != nil {
		t.Fatalf("create c2: %v", err)
	}
	otherChannel, err := svc.CreateChannel(otherCtx, validNotificationChannelInput(plugin.name))
	if err != nil {
		t.Fatalf("create other channel: %v", err)
	}

	initial, err := svc.GetFamilySetting(ownerCtx)
	if err != nil {
		t.Fatalf("GetFamilySetting initial: %v", err)
	}
	if initial == nil || initial.Enabled || len(initial.ChannelIDs) != 0 || initial.TaskID != nil {
		t.Fatalf("initial family setting = %+v", initial)
	}
	if memberInitial, err := svc.GetFamilySetting(memberCtx); err != nil || memberInitial == nil || memberInitial.Enabled {
		t.Fatalf("member should read default family setting: %+v err=%v", memberInitial, err)
	}

	if _, err := svc.PutFamilySetting(memberCtx, types.NotificationSettingInput{Enabled: true, ChannelIDs: []string{c1.ID}}); err == nil {
		t.Fatal("member should not write global setting")
	} else {
		assertAppErrKind(t, err, apperr.KindForbidden)
	}
	if _, err := svc.PutFamilySetting(ownerCtx, types.NotificationSettingInput{Enabled: true, ChannelIDs: []string{c1.ID, otherChannel.ID}}); err == nil {
		t.Fatal("cross-family channel ID should fail validation")
	} else {
		assertAppErrKind(t, err, apperr.KindValidation)
	}
	global, err := svc.PutFamilySetting(ownerCtx, types.NotificationSettingInput{Enabled: true, ChannelIDs: []string{c1.ID, c2.ID, c1.ID}})
	if err != nil {
		t.Fatalf("PutFamilySetting: %v", err)
	}
	if !global.Enabled || len(global.ChannelIDs) != 2 || global.ChannelIDs[0] != c1.ID || global.ChannelIDs[1] != c2.ID {
		t.Fatalf("global setting = %+v", global)
	}
	reloaded, err := svc.GetFamilySetting(ownerCtx)
	if err != nil || reloaded == nil || !reloaded.Enabled || len(reloaded.ChannelIDs) != 2 {
		t.Fatalf("reloaded global = %+v err=%v", reloaded, err)
	}

	// No task setting yet: effective setting falls back to global.
	root := createRootTask(t, db, map[string]any{"family_id": famID})
	effective, err := svc.ResolveEffectiveSetting(famID, "")
	if err != nil || effective == nil || effective.TaskID != nil || len(effective.ChannelIDs) != 2 {
		t.Fatalf("effective global = %+v err=%v", effective, err)
	}
	if taskSetting, err := svc.GetTaskSetting(ownerCtx, uuid.MustParse(root.ID)); err != nil || taskSetting != nil {
		t.Fatalf("task setting should be absent: %+v err=%v", taskSetting, err)
	}
	effective, err = svc.ResolveEffectiveSetting(famID, root.ID)
	if err != nil || effective == nil || effective.TaskID != nil || len(effective.ChannelIDs) != 2 {
		t.Fatalf("task without override should resolve to global: %+v err=%v", effective, err)
	}

	// Any active family member can write task-level setting, but it must belong to family.
	if _, err := svc.PutTaskSetting(memberCtx, uuid.MustParse(root.ID), types.NotificationSettingInput{Enabled: true, ChannelIDs: []string{otherChannel.ID}}); err == nil {
		t.Fatal("cross-family channel in task setting should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindValidation)
	}
	taskSetting, err := svc.PutTaskSetting(memberCtx, uuid.MustParse(root.ID), types.NotificationSettingInput{Enabled: false, ChannelIDs: []string{c2.ID, c2.ID}})
	if err != nil {
		t.Fatalf("PutTaskSetting: %v", err)
	}
	if taskSetting.TaskID == nil || *taskSetting.TaskID != root.ID || taskSetting.Enabled || len(taskSetting.ChannelIDs) != 1 || taskSetting.ChannelIDs[0] != c2.ID {
		t.Fatalf("task setting = %+v", taskSetting)
	}
	gotTask, err := svc.GetTaskSetting(ownerCtx, uuid.MustParse(root.ID))
	if err != nil || gotTask == nil || gotTask.TaskID == nil || *gotTask.TaskID != root.ID || gotTask.Enabled {
		t.Fatalf("GetTaskSetting = %+v err=%v", gotTask, err)
	}

	// Task-level setting, even disabled, overrides global.
	effective, err = svc.ResolveEffectiveSetting(famID, root.ID)
	if err != nil || effective == nil || effective.TaskID == nil || *effective.TaskID != root.ID || effective.Enabled || len(effective.ChannelIDs) != 1 || effective.ChannelIDs[0] != c2.ID {
		t.Fatalf("disabled task setting should override global: %+v err=%v", effective, err)
	}
	globalAfter, err := svc.GetFamilySetting(ownerCtx)
	if err != nil || !globalAfter.Enabled {
		t.Fatalf("task setting must not mutate global: %+v err=%v", globalAfter, err)
	}

	// Cross-family task access is denied.
	otherTask := createRootTask(t, db, map[string]any{"family_id": otherFamID})
	if _, err := svc.PutTaskSetting(ownerCtx, uuid.MustParse(otherTask.ID), types.NotificationSettingInput{Enabled: true}); err == nil {
		t.Fatal("cross-family task setting write should fail")
	}
	if _, err := svc.GetTaskSetting(ownerCtx, uuid.MustParse(otherTask.ID)); err == nil {
		t.Fatal("cross-family task setting read should fail")
	}

	// Fresh family with no settings resolves to nil.
	nilSetting, err := svc.ResolveEffectiveSetting(otherFamID, "")
	if err != nil || nilSetting != nil {
		t.Fatalf("empty family resolve = %+v err=%v", nilSetting, err)
	}

	// Verify persistence helper produced valid JSON for the task setting.
	row, err := repo.FindSetting(famID, &root.ID)
	if err != nil || row == nil || row.Enabled {
		t.Fatalf("persisted task setting = %+v err=%v", row, err)
	}
}

func TestNotificationService_SendRoutingAndFailures(t *testing.T) {
	svc, repo, _, db := newNotificationTestEnv(t)
	plugin := registerNotificationFake(t, &fakeNotificationPlugin{
		send: func(_ context.Context, msg notification.Message, cfg map[string]any) error {
			if cfg["fail"] == true {
				return errors.New("fake send failure")
			}
			return nil
		},
	})
	famID := uuid.NewString()
	ownerID := uuid.NewString()
	seedNotificationFamily(t, db, famID, ownerID, "owner")
	ctx := ctxWithUserFamily(ownerID, famID)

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
	if _, err := svc.PutFamilySetting(ctx, types.NotificationSettingInput{Enabled: true, ChannelIDs: []string{c1.ID, c2.ID}}); err != nil {
		t.Fatalf("put global setting: %v", err)
	}

	msg := notification.Message{Title: "提醒", Content: "任务内容"}
	results, err := svc.Send(ctx, famID, "", msg)
	if err != nil {
		t.Fatalf("Send global: %v", err)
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
	results, err = svc.Send(ctx, famID, "", msg)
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
	if _, err := svc.PutFamilySetting(ctx, types.NotificationSettingInput{Enabled: true, ChannelIDs: []string{c1.ID, failing.ID, c2.ID}}); err != nil {
		t.Fatalf("put setting with failing channel: %v", err)
	}
	results, err = svc.Send(ctx, famID, "", msg)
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

	// Missing channel row and missing plugin both become per-channel failures.
	missingChannelID := uuid.NewString()
	if err := repo.CreateChannel(&repository.NotificationChannelModel{
		FamilyID: famID, Name: "no-plugin", Channel: "missing-plugin-" + uuid.NewString(), Enabled: true, Config: `{"required":"ok"}`,
	}); err != nil {
		t.Fatalf("create orphan channel: %v", err)
	}
	// Fetch the generated ID via list.
	channels, err := repo.ListChannels(famID)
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
	if _, err := repo.UpsertSetting(famID, nil, true, []string{c1.ID, missingChannelID, orphanID}); err != nil {
		t.Fatalf("upsert setting: %v", err)
	}
	results, err = svc.Send(ctx, famID, "", msg)
	if err == nil {
		t.Fatal("Send with missing channels should fail")
	}
	if len(results) != 3 {
		t.Fatalf("results with missing channels = %+v", results)
	}
	successCount = 0
	for _, result := range results {
		if result.Success {
			successCount++
		}
	}
	if successCount != 1 {
		t.Fatalf("only c1 should succeed: %+v", results)
	}

	// Task-level setting overrides global routing.
	root := createRootTask(t, db, map[string]any{"family_id": famID})
	if _, err := svc.PutTaskSetting(ctx, uuid.MustParse(root.ID), types.NotificationSettingInput{Enabled: true, ChannelIDs: []string{c3.ID}}); err != nil {
		t.Fatalf("put task setting: %v", err)
	}
	plugin.mu.Lock()
	plugin.calls = nil
	plugin.mu.Unlock()
	results, err = svc.Send(ctx, famID, root.ID, msg)
	if err != nil {
		t.Fatalf("Send task override: %v", err)
	}
	if len(results) != 1 || results[0].ChannelID != c3.ID || !results[0].Success {
		t.Fatalf("task override results = %+v", results)
	}
	calls = plugin.Calls()
	if len(calls) != 1 || calls[0].config["tag"] != "three" {
		t.Fatalf("task override plugin calls = %+v", calls)
	}

	// Disabled effective setting sends nothing and returns no error.
	if _, err := svc.PutTaskSetting(ctx, uuid.MustParse(root.ID), types.NotificationSettingInput{Enabled: false, ChannelIDs: []string{c3.ID}}); err != nil {
		t.Fatalf("disable task setting: %v", err)
	}
	results, err = svc.Send(ctx, famID, root.ID, msg)
	if err != nil || len(results) != 0 {
		t.Fatalf("disabled setting Send = %+v err=%v", results, err)
	}

	// Family without settings sends nothing.
	results, err = svc.Send(ctx, uuid.NewString(), "", msg)
	if err != nil || len(results) != 0 {
		t.Fatalf("no setting Send = %+v err=%v", results, err)
	}
}
