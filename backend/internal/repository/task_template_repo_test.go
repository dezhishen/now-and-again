package repository

import (
	"errors"
	"testing"

	"github.com/dezhishen/now-and-again/backend/pkg/tasktemplate"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func newTemplateTestRepo(t *testing.T) (*TaskTemplateRepo, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&TaskTemplateModel{}, &TaskTemplateSubscriptionModel{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return NewTaskTemplateRepo(db), db
}

func TestTaskTemplateRepo_TxRollsBackAllChanges(t *testing.T) {
	repo, db := newTemplateTestRepo(t)

	if err := repo.UpsertTemplate(&TaskTemplateModel{ProviderCode: "http", TemplateCode: "t0", Name: "old"}); err != nil {
		t.Fatalf("seed template: %v", err)
	}

	err := repo.Tx(func(tx tasktemplate.TemplateStorage) error {
		if err := tx.UpsertTemplate(&TaskTemplateModel{ProviderCode: "http", TemplateCode: "t1", Name: "new"}); err != nil {
			return err
		}
		return errors.New("boom")
	})
	if err == nil {
		t.Fatal("expected transaction error")
	}

	var count int64
	db.Model(&TaskTemplateModel{}).Where("template_code = ?", "t1").Count(&count)
	if count != 0 {
		t.Errorf("rolled back template should not exist, count=%d", count)
	}
	db.Model(&TaskTemplateModel{}).Where("template_code = ?", "t0").Count(&count)
	if count != 1 {
		t.Errorf("existing template should still exist, count=%d", count)
	}
}

func TestTaskTemplateRepo_FamilyScopeIsolation(t *testing.T) {
	repo, db := newTemplateTestRepo(t)

	// System-level template.
	if err := repo.UpsertTemplate(&TaskTemplateModel{ProviderCode: "http", TemplateCode: "shared", Name: "sys"}); err != nil {
		t.Fatalf("seed system template: %v", err)
	}
	// Family-level templates with the same template code.
	famA := repo.ForFamilyStorage("fam-a")
	famB := repo.ForFamilyStorage("fam-b")
	if err := famA.UpsertTemplate(&TaskTemplateModel{ProviderCode: "http", TemplateCode: "shared", Name: "A"}); err != nil {
		t.Fatalf("upsert family A template: %v", err)
	}
	if err := famB.UpsertTemplate(&TaskTemplateModel{ProviderCode: "http", TemplateCode: "shared", Name: "B"}); err != nil {
		t.Fatalf("upsert family B template: %v", err)
	}
	if err := famA.UpsertTemplate(&TaskTemplateModel{ProviderCode: "http", TemplateCode: "only-a", Name: "A2"}); err != nil {
		t.Fatalf("upsert family A only template: %v", err)
	}

	var famATemplates []TaskTemplateModel
	db.Where("family_id = ?", "fam-a").Find(&famATemplates)
	if len(famATemplates) != 2 {
		t.Fatalf("family A should have 2 templates, got %d", len(famATemplates))
	}
	for _, tmpl := range famATemplates {
		if tmpl.FamilyID == nil || *tmpl.FamilyID != "fam-a" {
			t.Errorf("family A template has wrong family_id: %v", tmpl.FamilyID)
		}
	}

	// FindByProvider must be scoped.
	foundA, err := famA.FindByProvider("http")
	if err != nil {
		t.Fatalf("FindByProvider family A: %v", err)
	}
	if len(foundA) != 2 {
		t.Errorf("family A FindByProvider = %d, want 2", len(foundA))
	}
	foundSystem, err := repo.FindByProvider("http")
	if err != nil {
		t.Fatalf("FindByProvider system: %v", err)
	}
	if len(foundSystem) != 1 || foundSystem[0].Name != "sys" {
		t.Errorf("system FindByProvider = %+v, want only system template", foundSystem)
	}

	// DeleteTemplate must only delete within the scope.
	if err := famA.DeleteTemplate("http", "shared"); err != nil {
		t.Fatalf("family delete: %v", err)
	}
	var systemCount, famACount, famBCount int64
	db.Model(&TaskTemplateModel{}).Where("template_code = ? AND family_id IS NULL", "shared").Count(&systemCount)
	db.Model(&TaskTemplateModel{}).Where("template_code = ? AND family_id = ?", "shared", "fam-a").Count(&famACount)
	db.Model(&TaskTemplateModel{}).Where("template_code = ? AND family_id = ?", "shared", "fam-b").Count(&famBCount)
	if systemCount != 1 || famACount != 0 || famBCount != 1 {
		t.Errorf("scoped delete wrong: system=%d famA=%d famB=%d", systemCount, famACount, famBCount)
	}

	// ListSubscriptions must be scoped to the storage's family.
	sysSub := &TaskTemplateSubscriptionModel{ProviderCode: "http", URL: "https://sys", Name: "sys sub", Enabled: true}
	famASub := &TaskTemplateSubscriptionModel{ProviderCode: "http", URL: "https://fam-a", Name: "famA sub", Enabled: true}
	famBSub := &TaskTemplateSubscriptionModel{ProviderCode: "http", URL: "https://fam-b", Name: "famB sub", Enabled: true}
	famAID, famBID := "fam-a", "fam-b"
	famASub.FamilyID = &famAID
	famBSub.FamilyID = &famBID
	for _, sub := range []*TaskTemplateSubscriptionModel{sysSub, famASub, famBSub} {
		if err := db.Create(sub).Error; err != nil {
			t.Fatalf("create subscription: %v", err)
		}
	}
	subsA, err := famA.ListSubscriptions("http")
	if err != nil {
		t.Fatalf("ListSubscriptions family A: %v", err)
	}
	if len(subsA) != 1 || subsA[0].URL != "https://fam-a" {
		t.Errorf("family A subscriptions = %+v, want only fam-a", subsA)
	}
	subsSys, err := repo.ListSubscriptions("http")
	if err != nil {
		t.Fatalf("ListSubscriptions system: %v", err)
	}
	if len(subsSys) != 1 || subsSys[0].URL != "https://sys" {
		t.Errorf("system subscriptions = %+v, want only sys", subsSys)
	}
}

func TestTaskTemplateRepo_SystemStorageRejectsFamilyTemplate(t *testing.T) {
	repo, _ := newTemplateTestRepo(t)
	fam := "fam-a"
	err := repo.UpsertTemplate(&TaskTemplateModel{
		FamilyID: &fam, ProviderCode: "http", TemplateCode: "t1", Name: "x",
	})
	if err == nil {
		t.Fatal("system storage must reject writes of family-scoped templates")
	}
}

func TestTaskTemplateRepo_TxPreservesFamilyScope(t *testing.T) {
	repo, db := newTemplateTestRepo(t)
	famA := repo.ForFamilyStorage("fam-a")

	err := famA.Tx(func(tx tasktemplate.TemplateStorage) error {
		if err := tx.UpsertTemplate(&TaskTemplateModel{ProviderCode: "http", TemplateCode: "t1", Name: "A"}); err != nil {
			return err
		}
		found, err := tx.FindByProvider("http")
		if err != nil {
			return err
		}
		if len(found) != 1 || found[0].FamilyID == nil || *found[0].FamilyID != "fam-a" {
			return errors.New("Tx storage did not preserve family scope")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("scoped Tx: %v", err)
	}
	var tmpl TaskTemplateModel
	if err := db.Where("template_code = ?", "t1").First(&tmpl).Error; err != nil {
		t.Fatalf("query template: %v", err)
	}
	if tmpl.FamilyID == nil || *tmpl.FamilyID != "fam-a" {
		t.Errorf("template family_id = %v, want fam-a", tmpl.FamilyID)
	}
}

func TestTaskTemplateRepo_UpsertUpdatesWithoutDuplicating(t *testing.T) {
	repo, db := newTemplateTestRepo(t)
	for _, name := range []string{"v1", "v2"} {
		if err := repo.UpsertTemplate(&TaskTemplateModel{ProviderCode: "http", TemplateCode: "t1", Name: name}); err != nil {
			t.Fatalf("upsert %s: %v", name, err)
		}
	}
	var count int64
	db.Model(&TaskTemplateModel{}).Where("provider_code = ? AND template_code = ?", "http", "t1").Count(&count)
	if count != 1 {
		t.Errorf("expected 1 row after upsert, got %d", count)
	}
	var tmpl TaskTemplateModel
	db.Where("template_code = ?", "t1").First(&tmpl)
	if tmpl.Name != "v2" {
		t.Errorf("name=%q, want v2", tmpl.Name)
	}
}
