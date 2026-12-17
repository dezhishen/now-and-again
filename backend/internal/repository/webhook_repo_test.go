package repository

import (
	"testing"

	"github.com/dezhishen/now-and-again/backend/pkg/model"
)

func openWebhookTestRepo(t *testing.T) *WebhookRepo {
	t.Helper()
	dir := t.TempDir()
	db, _ := openTestFileDB(t, dir)
	if err := db.AutoMigrate(&model.WebhookModel{}); err != nil {
		t.Fatalf("migrate webhooks: %v", err)
	}
	return NewWebhookRepo(db)
}

func TestWebhookRepo_ReplaceAndListScopes(t *testing.T) {
	repo := openWebhookTestRepo(t)

	taskRows := []model.WebhookModel{
		{Name: "task-first", Enabled: true, URL: "https://example.com/1"},
		{Name: "task-second", Enabled: false, URL: "https://example.com/2"},
	}
	if err := repo.ReplaceTask("fam-a", "task-1", taskRows); err != nil {
		t.Fatalf("ReplaceTask: %v", err)
	}
	got, err := repo.ListTask("fam-a", "task-1")
	if err != nil {
		t.Fatalf("ListTask: %v", err)
	}
	if len(got) != 2 || got[0].Name != "task-first" || got[1].Name != "task-second" {
		t.Fatalf("task webhooks order/content = %+v", got)
	}
	for i, row := range got {
		if row.FamilyID != "fam-a" || row.TaskID == nil || *row.TaskID != "task-1" || row.SortOrder != i {
			t.Errorf("task webhook[%d] scope/order = %+v", i, row)
		}
	}
	if other, err := repo.ListTask("fam-b", "task-1"); err != nil || len(other) != 0 {
		t.Fatalf("cross-family task webhooks = %+v err=%v", other, err)
	}

	familyRows := []model.WebhookModel{
		{Name: "global-first", Enabled: true, URL: "https://example.com/g1"},
		{Name: "global-disabled", Enabled: false, URL: "https://example.com/g2"},
	}
	if err := repo.ReplaceFamily("fam-a", familyRows); err != nil {
		t.Fatalf("ReplaceFamily: %v", err)
	}
	family, err := repo.ListFamily("fam-a")
	if err != nil {
		t.Fatalf("ListFamily: %v", err)
	}
	if len(family) != 2 || family[0].Name != "global-first" || family[1].Name != "global-disabled" {
		t.Fatalf("family webhooks = %+v", family)
	}
	for i, row := range family {
		if row.FamilyID != "fam-a" || row.TaskID != nil || row.SortOrder != i {
			t.Errorf("family webhook[%d] scope/order = %+v", i, row)
		}
	}
	if other, err := repo.ListFamily("fam-b"); err != nil || len(other) != 0 {
		t.Fatalf("cross-family global webhooks = %+v err=%v", other, err)
	}

	enabledGlobal, err := repo.ListEnabledFamilyWebhooks("fam-a")
	if err != nil {
		t.Fatalf("ListEnabledFamilyWebhooks: %v", err)
	}
	if len(enabledGlobal) != 1 || enabledGlobal[0].Name != "global-first" {
		t.Fatalf("enabled global webhooks = %+v", enabledGlobal)
	}
	enabledTask, err := repo.ListEnabledTaskWebhooks("fam-a", []string{"task-1"})
	if err != nil {
		t.Fatalf("ListEnabledTaskWebhooks: %v", err)
	}
	if len(enabledTask) != 1 || enabledTask[0].Name != "task-first" {
		t.Fatalf("enabled task webhooks = %+v", enabledTask)
	}

	if err := repo.DeleteByTaskID("task-1"); err != nil {
		t.Fatalf("DeleteByTaskID: %v", err)
	}
	if remaining, err := repo.ListTask("fam-a", "task-1"); err != nil || len(remaining) != 0 {
		t.Fatalf("task webhooks not deleted: %+v err=%v", remaining, err)
	}
	if still, err := repo.ListFamily("fam-a"); err != nil || len(still) != 2 {
		t.Fatalf("global webhooks should survive task cleanup: %+v err=%v", still, err)
	}

	if err := repo.ReplaceFamily("fam-a", nil); err != nil {
		t.Fatalf("clear family webhooks: %v", err)
	}
	if remaining, err := repo.ListFamily("fam-a"); err != nil || len(remaining) != 0 {
		t.Fatalf("family webhooks not cleared: %+v err=%v", remaining, err)
	}
}

func TestMigrationV4_CreatesWebhookAndHookLogTables(t *testing.T) {
	dir := t.TempDir()
	db, dbPath := openTestFileDB(t, dir)
	if _, err := RunMigrations(db, MigrateOptions{DataDir: dir, DBPath: dbPath}); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	for _, table := range []string{"webhooks", "hook_logs"} {
		if ok, err := tableExists(db, table); err != nil || !ok {
			t.Fatalf("table %q should exist after v4 migration (ok=%v err=%v)", table, ok, err)
		}
	}
	if ok, err := columnExists(db, "tasks", "hooks"); err != nil || ok {
		t.Fatalf("tasks.hooks column should not exist (ok=%v err=%v)", ok, err)
	}
}
