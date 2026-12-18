package repository

import (
	"encoding/json"
	"testing"

	"github.com/dezhishen/now-and-again/backend/pkg/model"
)

func openNotificationTestRepo(t *testing.T) *NotificationRepo {
	t.Helper()
	dir := t.TempDir()
	db, _ := openTestFileDB(t, dir)
	if err := db.AutoMigrate(&model.NotificationChannelModel{}, &model.NotificationSettingModel{}, &model.NotificationPolicyModel{}); err != nil {
		t.Fatalf("migrate notification tables: %v", err)
	}
	return NewNotificationRepo(db)
}

func TestNotificationRepo_ChannelCRUDAndFamilyIsolation(t *testing.T) {
	repo := openNotificationTestRepo(t)

	enabled := &NotificationChannelModel{
		FamilyID: "fam-a", Name: "email-1", Channel: "email", Enabled: true, Config: `{"smtp_host":"a"}`, SortOrder: 0,
	}
	disabled := &NotificationChannelModel{
		FamilyID: "fam-a", Name: "email-2", Channel: "email", Enabled: false, Config: `{"smtp_host":"b"}`, SortOrder: 1,
	}
	if err := repo.CreateChannel(enabled); err != nil {
		t.Fatalf("CreateChannel enabled: %v", err)
	}
	if err := repo.CreateChannel(disabled); err != nil {
		t.Fatalf("CreateChannel disabled: %v", err)
	}
	if enabled.ID == "" || disabled.ID == "" {
		t.Fatal("channel IDs should be generated")
	}

	list, err := repo.ListChannels("fam-a")
	if err != nil {
		t.Fatalf("ListChannels: %v", err)
	}
	if len(list) != 2 || list[0].Name != "email-1" || list[1].Name != "email-2" {
		t.Fatalf("ListChannels = %+v", list)
	}
	enabledList, err := repo.ListEnabledChannels("fam-a")
	if err != nil {
		t.Fatalf("ListEnabledChannels: %v", err)
	}
	if len(enabledList) != 1 || enabledList[0].ID != enabled.ID {
		t.Fatalf("ListEnabledChannels = %+v", enabledList)
	}
	if other, err := repo.ListChannels("fam-b"); err != nil || len(other) != 0 {
		t.Fatalf("cross-family channels = %+v err=%v", other, err)
	}
	if _, err := repo.FindChannel("fam-b", enabled.ID); err == nil {
		t.Fatal("cross-family FindChannel should fail")
	}

	enabled.Name = "email-updated"
	enabled.Enabled = false
	if err := repo.UpdateChannel(enabled); err != nil {
		t.Fatalf("UpdateChannel: %v", err)
	}
	updated, err := repo.FindChannel("fam-a", enabled.ID)
	if err != nil {
		t.Fatalf("FindChannel: %v", err)
	}
	if updated.Name != "email-updated" || updated.Enabled {
		t.Fatalf("updated channel = %+v", updated)
	}

	// Delete is scoped to a family; a cross-family delete must not remove the row.
	_ = repo.DeleteChannel("fam-b", disabled.ID)
	if remaining, err := repo.ListChannels("fam-a"); err != nil || len(remaining) != 2 {
		t.Fatalf("cross-family delete should not remove row: %+v err=%v", remaining, err)
	}
	if err := repo.DeleteChannel("fam-a", disabled.ID); err != nil {
		t.Fatalf("DeleteChannel: %v", err)
	}
	if _, err := repo.FindChannel("fam-a", disabled.ID); err == nil {
		t.Fatal("deleted channel should not be found")
	}
}

func TestNotificationRepo_SettingUpsertScopes(t *testing.T) {
	repo := openNotificationTestRepo(t)

	global, err := repo.UpsertSetting("fam-a", nil, true, []string{"c1", "c2"})
	if err != nil {
		t.Fatalf("UpsertSetting global: %v", err)
	}
	if global.ID == "" || !global.Enabled {
		t.Fatalf("global setting = %+v", global)
	}
	var ids []string
	if err := json.Unmarshal([]byte(global.ChannelIDs), &ids); err != nil || len(ids) != 2 || ids[0] != "c1" {
		t.Fatalf("channel ids = %q err=%v", global.ChannelIDs, err)
	}
	found, err := repo.FindSetting("fam-a", nil)
	if err != nil {
		t.Fatalf("FindSetting global: %v", err)
	}
	if found.ID != global.ID || !found.Enabled {
		t.Fatalf("found global = %+v", found)
	}

	updated, err := repo.UpsertSetting("fam-a", nil, false, []string{"c3"})
	if err != nil {
		t.Fatalf("update global setting: %v", err)
	}
	if updated.ID != global.ID || updated.Enabled {
		t.Fatalf("global setting should update in place: %+v", updated)
	}
	var globalCount int64
	repo.db.Model(&NotificationSettingModel{}).Where("family_id = ? AND task_id IS NULL", "fam-a").Count(&globalCount)
	if globalCount != 1 {
		t.Fatalf("global setting row count = %d, want 1", globalCount)
	}

	taskID := "task-1"
	if _, err := repo.FindSetting("fam-a", &taskID); err == nil {
		t.Fatal("task setting should not exist yet")
	}
	taskSetting, err := repo.UpsertSetting("fam-a", &taskID, true, []string{"c4"})
	if err != nil {
		t.Fatalf("UpsertSetting task: %v", err)
	}
	if taskSetting.TaskID == nil || *taskSetting.TaskID != taskID || !taskSetting.Enabled {
		t.Fatalf("task setting = %+v", taskSetting)
	}
	globalAgain, err := repo.FindSetting("fam-a", nil)
	if err != nil || globalAgain.Enabled {
		t.Fatalf("global setting changed by task upsert: %+v err=%v", globalAgain, err)
	}
	if _, err := repo.FindSetting("fam-b", nil); err == nil {
		t.Fatal("cross-family setting should not be found")
	}
	if _, err := repo.FindSetting("fam-a", &taskID); err != nil {
		t.Fatalf("task setting lost: %v", err)
	}
}

func TestMigrationV5_CreatesNotificationTables(t *testing.T) {
	dir := t.TempDir()
	db, dbPath := openTestFileDB(t, dir)
	if _, err := RunMigrations(db, MigrateOptions{DataDir: dir, DBPath: dbPath}); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	for _, table := range []string{"notification_channels", "notification_settings"} {
		if ok, err := tableExists(db, table); err != nil || !ok {
			t.Fatalf("table %q should exist after v5 migration (ok=%v err=%v)", table, ok, err)
		}
	}
	report, err := RunMigrations(db, MigrateOptions{DataDir: dir, DBPath: dbPath})
	if err != nil || len(report.Applied) != 0 || report.ToVersion != 6 {
		t.Fatalf("second migration should be no-op: report=%+v err=%v", report, err)
	}
}
