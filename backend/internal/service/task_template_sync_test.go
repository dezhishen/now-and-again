package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func newTemplateSyncDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(
		&repository.TaskTemplateModel{},
		&repository.TaskTemplateSubscriptionModel{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func syncYAML(codes ...string) string {
	out := "version: 1\nprovider:\n  code: http\n  name: test\ntemplates:\n"
	for _, c := range codes {
		out += "  - code: " + c + "\n    name: Template " + c + "\n    kind: simple\n"
	}
	return out
}

func TestRefreshFamilyProvider_ScopedSyncAndStaleCleanup(t *testing.T) {
	db := newTemplateSyncDB(t)
	repo := repository.NewTaskTemplateRepo(db)
	svc := NewTaskTemplateService(repo)

	familyID := uuid.New()
	famID := familyID.String()

	var famHits, sysHits int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/family.yaml":
			atomic.AddInt32(&famHits, 1)
			_, _ = w.Write([]byte(syncYAML("fresh", "fresh2")))
		case "/system.yaml":
			atomic.AddInt32(&sysHits, 1)
			_, _ = w.Write([]byte(syncYAML("sys-new")))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	// Family subscription + system subscription. Family refresh must only use
	// the family-scoped subscription.
	if err := repo.CreateSubscription(&repository.TaskTemplateSubscriptionModel{
		FamilyID: &famID, ProviderCode: "http", URL: srv.URL + "/family.yaml", Name: "family", Enabled: true,
	}); err != nil {
		t.Fatalf("create family subscription: %v", err)
	}
	if err := repo.CreateSubscription(&repository.TaskTemplateSubscriptionModel{
		ProviderCode: "http", URL: srv.URL + "/system.yaml", Name: "system", Enabled: true,
	}); err != nil {
		t.Fatalf("create system subscription: %v", err)
	}

	// Seed stale templates: one family-scoped, one system-scoped.
	if err := db.Create(&repository.TaskTemplateModel{
		FamilyID: &famID, ProviderCode: "http", TemplateCode: "stale-family", Name: "stale family",
	}).Error; err != nil {
		t.Fatalf("seed family template: %v", err)
	}
	if err := db.Create(&repository.TaskTemplateModel{
		ProviderCode: "http", TemplateCode: "stale-system", Name: "stale system",
	}).Error; err != nil {
		t.Fatalf("seed system template: %v", err)
	}

	if err := svc.RefreshFamilyProvider(context.Background(), familyID, "http"); err != nil {
		t.Fatalf("RefreshFamilyProvider: %v", err)
	}

	if got := atomic.LoadInt32(&famHits); got != 1 {
		t.Errorf("family subscription hits = %d, want 1", got)
	}
	if got := atomic.LoadInt32(&sysHits); got != 0 {
		t.Errorf("system subscription must not be fetched for family refresh, hits = %d", got)
	}

	var familyTemplates []repository.TaskTemplateModel
	db.Where("family_id = ? AND provider_code = ?", famID, "http").Find(&familyTemplates)
	gotCodes := map[string]bool{}
	for _, tmpl := range familyTemplates {
		gotCodes[tmpl.TemplateCode] = true
	}
	if len(gotCodes) != 2 || !gotCodes["fresh"] || !gotCodes["fresh2"] {
		t.Errorf("family templates = %v, want fresh + fresh2 (stale-family deleted)", gotCodes)
	}

	var systemCount int64
	db.Model(&repository.TaskTemplateModel{}).
		Where("provider_code = ? AND family_id IS NULL AND template_code = ?", "http", "stale-system").
		Count(&systemCount)
	if systemCount != 1 {
		t.Errorf("system template must not be deleted by family sync, count=%d", systemCount)
	}
}

func TestRefreshFamilyProvider_ErrorLeavesFamilyDataUntouched(t *testing.T) {
	db := newTemplateSyncDB(t)
	repo := repository.NewTaskTemplateRepo(db)
	svc := NewTaskTemplateService(repo)

	familyID := uuid.New()
	famID := familyID.String()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("boom"))
	}))
	t.Cleanup(srv.Close)

	if err := repo.CreateSubscription(&repository.TaskTemplateSubscriptionModel{
		FamilyID: &famID, ProviderCode: "http", URL: srv.URL, Name: "family", Enabled: true,
	}); err != nil {
		t.Fatalf("create subscription: %v", err)
	}
	if err := db.Create(&repository.TaskTemplateModel{
		FamilyID: &famID, ProviderCode: "http", TemplateCode: "existing", Name: "existing",
	}).Error; err != nil {
		t.Fatalf("seed template: %v", err)
	}

	if err := svc.RefreshFamilyProvider(context.Background(), familyID, "http"); err == nil {
		t.Fatal("expected error when remote fetch fails")
	}
	var count int64
	db.Model(&repository.TaskTemplateModel{}).Where("family_id = ? AND template_code = ?", famID, "existing").Count(&count)
	if count != 1 {
		t.Errorf("existing family template must remain untouched, count=%d", count)
	}
}

func TestRefreshSubscription_WritesToFamilyScope(t *testing.T) {
	db := newTemplateSyncDB(t)
	repo := repository.NewTaskTemplateRepo(db)
	svc := NewTaskTemplateService(repo)

	familyID := uuid.New()
	famID := familyID.String()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(syncYAML("sub-tpl")))
	}))
	t.Cleanup(srv.Close)

	sub := &repository.TaskTemplateSubscriptionModel{
		FamilyID: &famID, ProviderCode: "http", URL: srv.URL, Name: "family sub", Enabled: true,
	}
	if err := repo.CreateSubscription(sub); err != nil {
		t.Fatalf("create subscription: %v", err)
	}

	if _, err := svc.RefreshSubscription(context.Background(), &familyID, sub.ID); err != nil {
		t.Fatalf("RefreshSubscription: %v", err)
	}

	var tmpl repository.TaskTemplateModel
	if err := db.Where("provider_code = ? AND template_code = ?", "http", "sub-tpl").First(&tmpl).Error; err != nil {
		t.Fatalf("load template: %v", err)
	}
	if tmpl.FamilyID == nil || *tmpl.FamilyID != famID {
		t.Errorf("template family_id = %v, want %s", tmpl.FamilyID, famID)
	}
}
