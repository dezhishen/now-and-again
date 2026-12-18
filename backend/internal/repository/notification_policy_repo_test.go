package repository

import (
	"errors"
	"testing"

	"gorm.io/gorm"
)

func TestNotificationRepo_PolicyUpsertListDeleteAndIsolation(t *testing.T) {
	repo := openNotificationTestRepo(t)

	created, err := repo.UpsertPolicy(&NotificationPolicyModel{
		FamilyID:       "fam-a",
		ScopeType:      "family",
		ScopeID:        "",
		Event:          "todo.created",
		Enabled:        true,
		ChannelIDs:     `["c1"]`,
		Audience:       `{"type":"family"}`,
		LookaheadHours: 24,
		IncludeOverdue: true,
		SendTimes:      `[]`,
		QuietHours:     `{"enabled":true,"start":"22:00","end":"08:00"}`,
		SortOrder:      1,
	})
	if err != nil {
		t.Fatalf("UpsertPolicy create: %v", err)
	}
	if created.ID == "" {
		t.Fatal("policy ID should be generated")
	}

	found, err := repo.FindPolicy("fam-a", "family", "", "todo.created")
	if err != nil {
		t.Fatalf("FindPolicy: %v", err)
	}
	if found.ID != created.ID || !found.Enabled || found.Audience != `{"type":"family"}` || found.QuietHours == "" {
		t.Fatalf("found policy = %+v", found)
	}

	updated, err := repo.UpsertPolicy(&NotificationPolicyModel{
		FamilyID:       "fam-a",
		ScopeType:      "family",
		ScopeID:        "",
		Event:          "todo.created",
		Enabled:        false,
		ChannelIDs:     `["c2"]`,
		Audience:       `{"type":"users","user_ids":["u1"]}`,
		LookaheadHours: 12,
		IncludeOverdue: false,
		SendTimes:      `[]`,
		QuietHours:     `{"enabled":false,"start":"22:00","end":"08:00"}`,
		SortOrder:      5,
	})
	if err != nil {
		t.Fatalf("UpsertPolicy update: %v", err)
	}
	if updated.ID != created.ID || updated.Enabled || updated.ChannelIDs != `["c2"]` || updated.LookaheadHours != 12 || updated.SortOrder != 5 {
		t.Fatalf("updated policy = %+v", updated)
	}
	var familyCount int64
	if err := repo.db.Model(&NotificationPolicyModel{}).Where("family_id = ?", "fam-a").Count(&familyCount).Error; err != nil {
		t.Fatalf("count policies: %v", err)
	}
	if familyCount != 1 {
		t.Fatalf("same scope/event should update in place, count = %d", familyCount)
	}

	groupPolicy, err := repo.UpsertPolicy(&NotificationPolicyModel{
		FamilyID: "fam-a", ScopeType: "group", ScopeID: "g1", Event: "todo.due_soon",
		Enabled: true, ChannelIDs: "[]", Audience: `{"type":"group"}`, LookaheadHours: 24,
		SendTimes: "[]", QuietHours: "{}", SortOrder: 0,
	})
	if err != nil {
		t.Fatalf("UpsertPolicy group: %v", err)
	}
	if _, err := repo.UpsertPolicy(&NotificationPolicyModel{
		FamilyID: "fam-a", ScopeType: "task", ScopeID: "t1", Event: "digest",
		Enabled: true, ChannelIDs: "[]", Audience: `{"type":"creator"}`, LookaheadHours: 48,
		IncludeOverdue: true, SendTimes: `["09:00","18:00"]`, QuietHours: "{}", SortOrder: 0,
	}); err != nil {
		t.Fatalf("UpsertPolicy task: %v", err)
	}

	list, err := repo.ListPolicies("fam-a")
	if err != nil {
		t.Fatalf("ListPolicies: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("ListPolicies len = %d, want 3: %+v", len(list), list)
	}
	if list[0].ScopeType != "family" || list[1].ScopeType != "group" || list[2].ScopeType != "task" {
		t.Fatalf("policy order = %+v", list)
	}

	if _, err := repo.FindPolicy("fam-b", "family", "", "todo.created"); err == nil {
		t.Fatal("cross-family FindPolicy should fail")
	}
	if _, err := repo.FindPolicyByID("fam-b", created.ID); err == nil {
		t.Fatal("cross-family FindPolicyByID should fail")
	}
	if others, err := repo.ListPolicies("fam-b"); err != nil || len(others) != 0 {
		t.Fatalf("cross-family ListPolicies = %+v err=%v", others, err)
	}
	if err := repo.DeletePolicy("fam-b", created.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("cross-family DeletePolicy err = %v, want not found", err)
	}
	if _, err := repo.FindPolicyByID("fam-a", created.ID); err != nil {
		t.Fatalf("cross-family delete must not remove policy: %v", err)
	}

	if err := repo.DeletePolicy("fam-a", groupPolicy.ID); err != nil {
		t.Fatalf("DeletePolicy: %v", err)
	}
	if _, err := repo.FindPolicyByID("fam-a", groupPolicy.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("deleted policy lookup err = %v, want not found", err)
	}
	if err := repo.DeletePolicy("fam-a", groupPolicy.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("second DeletePolicy err = %v, want not found", err)
	}
}

func TestMigrationV6_CreatesNotificationPoliciesTable(t *testing.T) {
	dir := t.TempDir()
	db, dbPath := openTestFileDB(t, dir)
	report, err := RunMigrations(db, MigrateOptions{DataDir: dir, DBPath: dbPath})
	if err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	if report.ToVersion != 6 {
		t.Fatalf("ToVersion = %d, want 6", report.ToVersion)
	}
	if ok, err := tableExists(db, "notification_policies"); err != nil || !ok {
		t.Fatalf("notification_policies table should exist (ok=%v err=%v)", ok, err)
	}
	if ok, err := columnExists(db, "notification_policies", "quiet_hours"); err != nil || !ok {
		t.Fatalf("notification_policies.quiet_hours should exist (ok=%v err=%v)", ok, err)
	}
	if ok, err := columnExists(db, "notification_policies", "audience"); err != nil || !ok {
		t.Fatalf("notification_policies.audience should exist (ok=%v err=%v)", ok, err)
	}
	again, err := RunMigrations(db, MigrateOptions{DataDir: dir, DBPath: dbPath})
	if err != nil || len(again.Applied) != 0 || again.ToVersion != 6 {
		t.Fatalf("second migration should be no-op: report=%+v err=%v", again, err)
	}
}
