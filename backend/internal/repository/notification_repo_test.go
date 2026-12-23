package repository

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

func openNotificationTestRepo(t *testing.T) *NotificationRepo {
	t.Helper()
	dir := t.TempDir()
	db, _ := openTestFileDB(t, dir)
	if err := db.AutoMigrate(&model.NotificationChannelModel{}, &model.NotificationSettingModel{}, &model.NotificationEventSettingModel{}); err != nil {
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

	setting, err := repo.UpsertSetting("user-a", NotificationSettingUpsert{
		Enabled:    true,
		ChannelIDs: []string{"c1", "c2"},
		QuietHours: `{"enabled":true,"start":"22:00","end":"08:00","timezone":"UTC"}`,
	})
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

	updated, err := repo.UpsertSetting("user-a", NotificationSettingUpsert{
		Enabled:    false,
		ChannelIDs: []string{"c3"},
		QuietHours: `{"enabled":false}`,
	})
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
	if report.ToVersion != 11 {
		t.Fatalf("ToVersion = %d, want 11", report.ToVersion)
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
	for _, column := range []string{"events", "reminder_lead_minutes", "digest_time"} {
		if ok, err := columnExists(db, "notification_settings", column); err != nil || ok {
			t.Fatalf("legacy notification_settings.%s should be removed by v10 (ok=%v err=%v)", column, ok, err)
		}
	}
	if ok, err := tableExists(db, "notification_event_settings"); err != nil || !ok {
		t.Fatalf("notification_event_settings table should exist after v10 (ok=%v err=%v)", ok, err)
	}
	for _, column := range []string{"user_id", "event", "enabled", "channel_ids", "quiet_hours", "options"} {
		if ok, err := columnExists(db, "notification_event_settings", column); err != nil || !ok {
			t.Fatalf("notification_event_settings.%s should exist (ok=%v err=%v)", column, ok, err)
		}
	}
	if ok, _ := tableExists(db, "notification_policies"); ok {
		t.Fatal("legacy notification_policies table should be dropped by v7")
	}
	again, err := RunMigrations(db, MigrateOptions{DataDir: dir, DBPath: dbPath})
	if err != nil || len(again.Applied) != 0 || again.ToVersion != 11 {
		t.Fatalf("second migration should be no-op: report=%+v err=%v", again, err)
	}
}

func TestNotificationRepo_EventSettingsReplacePerUser(t *testing.T) {
	repo := openNotificationTestRepo(t)

	saved, err := repo.ReplaceEventSettings("user-a", []NotificationEventSettingUpsert{
		{Event: "todo_due_soon", Enabled: true, ChannelIDs: []string{"c1", "c2"}, QuietHours: `{"enabled":true,"start":"23:00","end":"07:00"}`, Options: `{"lead_minutes":60}`},
		{Event: "daily_digest", Enabled: false, ChannelIDs: []string{"c2"}, QuietHours: "", Options: `{"send_times":"08:30"}`},
	})
	if err != nil {
		t.Fatalf("ReplaceEventSettings: %v", err)
	}
	if len(saved) != 2 {
		t.Fatalf("saved = %+v", saved)
	}
	found, err := repo.FindEventSetting("user-a", "todo_due_soon")
	if err != nil || !found.Enabled || found.ChannelIDs == "" || found.QuietHours == "" || found.Options == "" {
		t.Fatalf("event setting = %+v", found)
	}
	if _, err := repo.FindEventSetting("user-b", "todo_due_soon"); err == nil {
		t.Fatal("cross-user event setting should not be found")
	}

	// Replacing updates in place and does not create duplicate rows.
	updated, err := repo.ReplaceEventSettings("user-a", []NotificationEventSettingUpsert{
		{Event: "todo_due_soon", Enabled: false, ChannelIDs: []string{"c3"}, QuietHours: "", Options: `{"lead_minutes":30}`},
	})
	if err != nil {
		t.Fatalf("ReplaceEventSettings update: %v", err)
	}
	if len(updated) != 2 {
		t.Fatalf("existing unmentioned event row should remain: %+v", updated)
	}
	found, err = repo.FindEventSetting("user-a", "todo_due_soon")
	if err != nil || found.Enabled || found.ChannelIDs != `["c3"]` || found.QuietHours != "" || found.Options != `{"lead_minutes":30}` {
		t.Fatalf("updated event setting = %+v err=%v", found, err)
	}
	var count int64
	repo.db.Model(&NotificationEventSettingModel{}).Where("user_id = ? AND event = ?", "user-a", "todo_due_soon").Count(&count)
	if count != 1 {
		t.Fatalf("event setting row count = %d, want 1", count)
	}
}

func TestMigrationV10_MigratesV9SettingsIntoEvents(t *testing.T) {
	dir := t.TempDir()
	db, dbPath := openTestFileDB(t, dir)
	opts := MigrateOptions{DataDir: dir, DBPath: dbPath}
	if _, err := runMigrations(db, opts, defaultMigrations()[:9]); err != nil {
		t.Fatalf("migrate to v9: %v", err)
	}
	for _, statement := range []string{
		`ALTER TABLE notification_settings ADD COLUMN events text`,
		`ALTER TABLE notification_settings ADD COLUMN reminder_lead_minutes integer NOT NULL DEFAULT 1440`,
		`ALTER TABLE notification_settings ADD COLUMN digest_time varchar(5) NOT NULL DEFAULT '09:00'`,
	} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatalf("add legacy column: %v", err)
		}
	}
	if err := db.Exec(`INSERT INTO notification_settings (id, user_id, enabled, channel_ids, quiet_hours, events, reminder_lead_minutes, digest_time) VALUES ('s1', 'user-a', 1, '["c1"]', '{"enabled":false}', '{"daily_digest":false}', 60, '08:30')`).Error; err != nil {
		t.Fatalf("seed legacy setting: %v", err)
	}

	report, err := runMigrations(db, opts, defaultMigrations()[:10])
	if err != nil {
		t.Fatalf("migrate v9 to v10: %v", err)
	}
	if report.FromVersion != 9 || report.ToVersion != 10 || len(report.Applied) != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
	for _, column := range []string{"events", "reminder_lead_minutes", "digest_time"} {
		if ok, err := columnExists(db, "notification_settings", column); err != nil || ok {
			t.Fatalf("legacy column %s should be dropped (ok=%v err=%v)", column, ok, err)
		}
	}
	rows, err := NewNotificationRepo(db).ListEventSettings("user-a")
	if err != nil || len(rows) != len(types.NotificationEventKeys()) {
		t.Fatalf("migrated event settings = %+v err=%v", rows, err)
	}
	byEvent := map[string]NotificationEventSettingModel{}
	for _, row := range rows {
		byEvent[row.Event] = row
	}
	digest := byEvent[types.NotificationEventDailyDigest]
	if digest.Enabled || digest.ChannelIDs != `["c1"]` || !strings.Contains(digest.Options, "08:30") || strings.Contains(digest.Options, `"include_overdue":false`) {
		t.Fatalf("migrated digest setting = %+v", digest)
	}
	dueSoon := byEvent[types.NotificationEventTodoDueSoon]
	if !dueSoon.Enabled || !strings.Contains(dueSoon.Options, `"lead_minutes":60`) {
		t.Fatalf("migrated due-soon setting = %+v", dueSoon)
	}
}
