package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/dezhishen/now-and-again/backend/pkg/tasktemplate"
	"gorm.io/gorm"
)

// ─── Fake transactional storage ──────────────────────────────────

type fakeStorage struct {
	templates    map[string]*model.TaskTemplateModel
	subs         []tasktemplate.SubscriptionInfo
	failUpsertAt int
	upsertCount  int
	deleteCalls  int
	txCount      int
}

func newFakeStorage() *fakeStorage {
	return &fakeStorage{templates: map[string]*model.TaskTemplateModel{}}
}

func fakeTemplateKey(tmpl *model.TaskTemplateModel) string {
	family := ""
	if tmpl.FamilyID != nil {
		family = *tmpl.FamilyID
	}
	return tmpl.ProviderCode + "|" + family + "|" + tmpl.TemplateCode
}

func (s *fakeStorage) UpsertTemplate(tmpl *model.TaskTemplateModel) error {
	s.upsertCount++
	if s.failUpsertAt > 0 && s.upsertCount == s.failUpsertAt {
		return errors.New("injected upsert failure")
	}
	cp := *tmpl
	s.templates[fakeTemplateKey(tmpl)] = &cp
	return nil
}

func (s *fakeStorage) DeleteTemplate(providerCode, templateCode string) error {
	s.deleteCalls++
	for k, v := range s.templates {
		if v.ProviderCode == providerCode && v.TemplateCode == templateCode {
			delete(s.templates, k)
		}
	}
	return nil
}

func (s *fakeStorage) FindByProvider(providerCode string) ([]*model.TaskTemplateModel, error) {
	var out []*model.TaskTemplateModel
	for _, v := range s.templates {
		if v.ProviderCode == providerCode {
			out = append(out, v)
		}
	}
	return out, nil
}

func (s *fakeStorage) ListSubscriptions(providerCode string) ([]tasktemplate.SubscriptionInfo, error) {
	if providerCode != "http" {
		return nil, nil
	}
	return s.subs, nil
}

func (s *fakeStorage) DB() *gorm.DB { return nil }

// Tx applies fn to a copy of the state and commits only when fn succeeds.
func (s *fakeStorage) Tx(fn func(tx tasktemplate.TemplateStorage) error) error {
	s.txCount++
	child := &fakeStorage{
		templates:    make(map[string]*model.TaskTemplateModel, len(s.templates)),
		subs:         s.subs,
		failUpsertAt: s.failUpsertAt,
	}
	for k, v := range s.templates {
		cp := *v
		child.templates[k] = &cp
	}
	err := fn(child)
	s.upsertCount += child.upsertCount
	s.deleteCalls += child.deleteCalls
	if err != nil {
		return err
	}
	s.templates = child.templates
	return nil
}

func (s *fakeStorage) hasTemplate(code string) bool {
	_, ok := s.templates["http||"+code]
	return ok
}

// ─── Test servers / YAML ─────────────────────────────────────────

func yamlWithCodes(codes ...string) string {
	out := "version: 1\nprovider:\n  code: http\n  name: test\ntemplates:\n"
	for _, c := range codes {
		out += "  - code: " + c + "\n    name: Template " + c + "\n    kind: simple\n"
	}
	return out
}

func serveBody(t *testing.T, body string, status int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// ─── Tests: Sync ─────────────────────────────────────────────────

func TestSync_RollsBackAllWritesWhenUpsertFails(t *testing.T) {
	srv := serveBody(t, yamlWithCodes("t1", "t2"), http.StatusOK)
	st := newFakeStorage()
	st.subs = []tasktemplate.SubscriptionInfo{{URL: srv.URL, Name: "sub"}}
	st.templates["http||t0"] = &model.TaskTemplateModel{ProviderCode: "http", TemplateCode: "t0", Name: "old"}

	p := &Provider{syncStatus: "idle"}
	st.failUpsertAt = 2

	if err := p.Sync(context.Background(), st); err == nil {
		t.Fatal("expected error when upsert fails")
	}
	if len(st.templates) != 1 {
		t.Errorf("rollback failed: templates=%d, want 1", len(st.templates))
	}
	if !st.hasTemplate("t0") {
		t.Error("existing template must be preserved on failed sync")
	}
	if st.hasTemplate("t1") || st.hasTemplate("t2") {
		t.Error("partial templates must not be committed")
	}
	if st.deleteCalls != 0 {
		t.Errorf("stale deletes must not run on failed sync, got %d", st.deleteCalls)
	}
	if p.SyncStatus() != "error" {
		t.Errorf("status=%q, want error", p.SyncStatus())
	}
}

func TestSync_FetchFailureLeavesExistingDataUntouched(t *testing.T) {
	srv := serveBody(t, "boom", http.StatusInternalServerError)
	st := newFakeStorage()
	st.subs = []tasktemplate.SubscriptionInfo{{URL: srv.URL, Name: "sub"}}
	st.templates["http||t0"] = &model.TaskTemplateModel{ProviderCode: "http", TemplateCode: "t0", Name: "old"}

	p := &Provider{syncStatus: "idle"}
	if err := p.Sync(context.Background(), st); err == nil {
		t.Fatal("expected error on HTTP 500")
	}
	if len(st.templates) != 1 || !st.hasTemplate("t0") {
		t.Error("existing data must be untouched on fetch failure")
	}
	if st.txCount != 0 {
		t.Errorf("no transaction should be opened on fetch failure, got %d", st.txCount)
	}
}

func TestSync_MultipleSubscriptionsOneFailsNoPartialWrites(t *testing.T) {
	okSrv := serveBody(t, yamlWithCodes("t1"), http.StatusOK)
	badSrv := serveBody(t, "boom", http.StatusInternalServerError)

	st := newFakeStorage()
	st.subs = []tasktemplate.SubscriptionInfo{
		{URL: okSrv.URL, Name: "ok"},
		{URL: badSrv.URL, Name: "bad"},
	}
	st.templates["http||t0"] = &model.TaskTemplateModel{ProviderCode: "http", TemplateCode: "t0", Name: "old"}

	p := &Provider{syncStatus: "idle"}
	if err := p.Sync(context.Background(), st); err == nil {
		t.Fatal("expected error when one subscription fails")
	}
	if len(st.templates) != 1 || !st.hasTemplate("t0") {
		t.Error("first subscription must not be committed when a later one fails")
	}
}

func TestSync_SuccessUpsertsAndDeletesStale(t *testing.T) {
	srv := serveBody(t, yamlWithCodes("t1", "t2"), http.StatusOK)
	st := newFakeStorage()
	st.subs = []tasktemplate.SubscriptionInfo{{URL: srv.URL, Name: "sub"}}
	st.templates["http||t1"] = &model.TaskTemplateModel{ProviderCode: "http", TemplateCode: "t1", Name: "old name"}
	st.templates["http||stale"] = &model.TaskTemplateModel{ProviderCode: "http", TemplateCode: "stale", Name: "stale"}

	p := &Provider{syncStatus: "idle"}
	if err := p.Sync(context.Background(), st); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if !st.hasTemplate("t1") || !st.hasTemplate("t2") {
		t.Error("new templates should exist after sync")
	}
	if st.hasTemplate("stale") {
		t.Error("stale template should be deleted")
	}
	if st.templates["http||t1"].Name != "Template t1" {
		t.Errorf("t1 name not updated: %q", st.templates["http||t1"].Name)
	}
	if p.SyncStatus() != "idle" || p.LastSyncAt() == nil {
		t.Errorf("status=%q lastSync=%v", p.SyncStatus(), p.LastSyncAt())
	}
}

// ─── Tests: SyncOne ──────────────────────────────────────────────

func TestSyncOne_RollsBackAllWritesWhenUpsertFails(t *testing.T) {
	srv := serveBody(t, yamlWithCodes("t1", "t2"), http.StatusOK)
	st := newFakeStorage()
	st.templates["http||t0"] = &model.TaskTemplateModel{ProviderCode: "http", TemplateCode: "t0", Name: "old"}
	st.failUpsertAt = 2

	p := &Provider{syncStatus: "idle"}
	if err := p.SyncOne(context.Background(), st, srv.URL); err == nil {
		t.Fatal("expected error when upsert fails")
	}
	if len(st.templates) != 1 || !st.hasTemplate("t0") {
		t.Error("failed SyncOne must roll back all upserts and preserve existing data")
	}
	if p.SyncStatus() != "error" {
		t.Errorf("status=%q, want error", p.SyncStatus())
	}
}

func TestSyncOne_SuccessUpsertsTemplates(t *testing.T) {
	srv := serveBody(t, yamlWithCodes("t1"), http.StatusOK)
	st := newFakeStorage()
	st.templates["http||t0"] = &model.TaskTemplateModel{ProviderCode: "http", TemplateCode: "t0", Name: "old"}

	p := &Provider{syncStatus: "idle"}
	if err := p.SyncOne(context.Background(), st, srv.URL); err != nil {
		t.Fatalf("SyncOne: %v", err)
	}
	// SyncOne never deletes stale templates; existing t0 stays.
	if !st.hasTemplate("t0") || !st.hasTemplate("t1") {
		t.Errorf("expected t0 and t1 to exist, got %v", st.templates)
	}
}
