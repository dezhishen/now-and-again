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
	if err := db.AutoMigrate(&model.NotificationChannelModel{}, &model.NotificationSettingModel{}); err != nil {
		t.Fatalf("migrate notification tables: %v", err)
	}
	return NewNotificationRepo(db)
}

func TestNotificationRepo_ChannelCRUDAndUserIsolation(t *testing.T) {
	repo := openNotificationTestRepo(t)

	enabled := &NotificationChannelModel{
		UserID: "user-a", Name: "email-1", Channel: "email", Enabled: true, Config: `{"smtp_host":"a"}`, SortOrder: 0,
	}
	disabled := &NotificationChannelModel{
		UserID: "user-a", Name: "email-2", Channel: "email", Enabled: false, Config: `{"smtp_host":"b"}`, SortOrder: 1,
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

	list, err := repo.ListChannels("user-a")
	if err != nil {
		t.Fatalf("ListChannels: %v", err)
	}
	if len(list) != 2 || list[0].Name != "email-1" || list[1].Name != "email-2" {
		t.Fatalf("ListChannels = %+v", list)
	}
	enabledList, err := repo.ListEnabledChannels("user-a")
	if err != nil {
		t.Fatalf("ListEnabledChannels: %v", err)
	}
	if len(enabledList) != 1 || enabledList[0].ID != enabled.ID {
		t.Fatalf("ListEnabledChannels = %+v", enabledList)
	}
	if other, err := repo.ListChannels("user-b"); err != nil || len(other) != 0 {
		t.Fatalf("cross-user channels = %+v err=%v", other, err)
	}
	if _, err := repo.FindChannel("user-b", enabled.ID); err == nil {
		t.Fatal("cross-user FindChannel should fail")
	}

	enabled.Name = "email-updated"
	enabled.Enabled = false
	if err := repo.UpdateChannel(enabled); err != nil {
		t.Fatalf("UpdateChannel: %v", err)
	}
	updated, err := repo.FindChannel("user-a", enabled.ID)
	if err != nil {
		t.Fatalf("FindChannel: %v", err)
	}
	if updated.Name != "email-updated" || updated.Enabled {
		t.Fatalf("updated channel = %+v", updated)
	}

	// Delete is scoped to an owner; a cross-user delete must not remove the row.
	_ = repo.DeleteChannel("user-b", disabled.ID)
	if remaining, err := repo.ListChannels("user-a"); err != nil || len(remaining) != 2 {
		t.Fatalf("cross-user delete should not remove row: %+v err=%v", remaining, err)
	}
	if err := repo.DeleteChannel("user-a", disabled.ID); err != nil {
		t.Fatalf("DeleteChannel: %v", err)
	}
	if _, err := repo.FindChannel("user-a", disabled.ID); err == nil {
		t.Fatal("deleted channel should not be found")
	}
}

func TestNotificationRepo_SettingUpsertPerUser(t *testing.T) {
	repo := openNotificationTestRepo(t)

	setting, err := repo.UpsertSetting("user-a", true, []string{"c1", "c2"}, `{"enabled":true,"start":"22:00","end":"08:00","timezone":"UTC"}`)
	if err != nil {
		t.Fatalf("UpsertSetting: %v", err)
	}
	if setting.ID == "" || !setting.Enabled || setting.QuietHours == "" {
		t.Fatalf("setting = %+v", setting)
	}
	var ids []string
	if err := json.Unmarshal([]byte(setting.ChannelIDs), &ids); err != nil || len(ids) != 2 || ids[0] != "c1" {
		t.Fatalf("channel ids = %q err=%v", setting.ChannelIDs, err)
	}
	found, err := repo.FindSetting("user-a")
	if err != nil {
		t.Fatalf("FindSetting: %v", err)
	}
	if found.ID != setting.ID || !found.Enabled {
		t.Fatalf("found setting = %+v", found)
	}

	updated, err := repo.UpsertSetting("user-a", false, []string{"c3"}, `{"enabled":false}`)
	if err != nil {
		t.Fatalf("update setting: %v", err)
	}
	if updated.ID != setting.ID || updated.Enabled || updated.QuietHours != `{"enabled":false}` {
		t.Fatalf("setting should update in place: %+v", updated)
	}
	var count int64
	repo.db.Model(&NotificationSettingModel{}).Where("user_id = ?", "user-a").Count(&count)
	if count != 1 {
		t.Fatalf("setting row count = %d, want 1", count)
	}
	if _, err := repo.FindSetting("user-b"); err == nil {
		t.Fatal("cross-user setting should not be found")
	}
}

func TestMigrationV7_PersonalNotificationSchema(t *testing.T) {
	dir := t.TempDir()
	db, dbPath := openTestFileDB(t, dir)
	report, err := RunMigrations(db, MigrateOptions{DataDir: dir, DBPath: dbPath})
	if err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	if report.ToVersion != 7 {
		t.Fatalf("ToVersion = %d, want 7", report.ToVersion)
	}
	for _, table := range []string{"notification_channels", "notification_settings"} {
		if ok, err := tableExists(db, table); err != nil || !ok {
			t.Fatalf("table %q should exist after v7 migration (ok=%v err=%v)", table, ok, err)
		}
	}
	if ok, err := columnExists(db, "notification_channels", "user_id"); err != nil || !ok {
		t.Fatalf("notification_channels.user_id should exist (ok=%v err=%v)", ok, err)
	}
	if ok, err := columnExists(db, "notification_settings", "quiet_hours"); err != nil || !ok {
		t.Fatalf("notification_settings.quiet_hours should exist (ok=%v err=%v)", ok, err)
	}
	if ok, _ := tableExists(db, "notification_policies"); ok {
		t.Fatal("legacy notification_policies table should be dropped by v7")
	}
	again, err := RunMigrations(db, MigrateOptions{DataDir: dir, DBPath: dbPath})
	if err != nil || len(again.Applied) != 0 || again.ToVersion != 7 {
		t.Fatalf("second migration should be no-op: report=%+v err=%v", again, err)
	}
}
