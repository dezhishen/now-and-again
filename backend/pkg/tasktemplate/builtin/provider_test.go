package builtin

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/dezhishen/now-and-again/backend/pkg/tasktemplate"
	"gorm.io/gorm"
)

// ─── Fake transactional storage ──────────────────────────────────

type fakeStorage struct {
	templates    map[string]*model.TaskTemplateModel
	failUpsertAt int
	upsertCount  int
	deleteCalls  int
	txCount      int
}

func newFakeStorage() *fakeStorage {
	return &fakeStorage{templates: map[string]*model.TaskTemplateModel{}}
}

func fakeKey(tmpl *model.TaskTemplateModel) string {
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
	s.templates[fakeKey(tmpl)] = &cp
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

func (s *fakeStorage) ListSubscriptions(string) ([]tasktemplate.SubscriptionInfo, error) {
	return nil, nil
}

func (s *fakeStorage) DB() *gorm.DB { return nil }

func (s *fakeStorage) Tx(fn func(tx tasktemplate.TemplateStorage) error) error {
	s.txCount++
	child := &fakeStorage{
		templates:    make(map[string]*model.TaskTemplateModel, len(s.templates)),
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
	_, ok := s.templates["builtin||"+code]
	return ok
}

// ─── Fixtures ────────────────────────────────────────────────────

func writeTemplateFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	tplDir := filepath.Join(dir, "templates")
	if err := os.MkdirAll(tplDir, 0755); err != nil {
		t.Fatalf("mkdir templates: %v", err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(tplDir, name), []byte(content), 0644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	SetDataDir(dir)
}

func yamlWithCodes(codes ...string) string {
	out := "version: 1\nprovider:\n  code: builtin\n  name: test\ntemplates:\n"
	for _, c := range codes {
		out += "  - code: " + c + "\n    name: Template " + c + "\n    kind: simple\n"
	}
	return out
}

// ─── Tests ───────────────────────────────────────────────────────

func TestBuiltinSync_ParseFailureLeavesExistingDataUntouched(t *testing.T) {
	dir := t.TempDir()
	writeTemplateFiles(t, dir, map[string]string{
		"good.yaml": yamlWithCodes("t1"),
		"bad.yaml":  "templates: [broken",
	})
	st := newFakeStorage()
	st.templates["builtin||t0"] = &model.TaskTemplateModel{ProviderCode: "builtin", TemplateCode: "t0", Name: "old"}

	p := &Provider{syncStatus: "idle"}
	if err := p.Sync(context.Background(), st); err == nil {
		t.Fatal("expected error when one template file fails to parse")
	}
	if len(st.templates) != 1 || !st.hasTemplate("t0") {
		t.Error("existing data must be untouched when any file fails")
	}
	if st.txCount != 0 {
		t.Errorf("no transaction should be opened when parsing fails, got %d", st.txCount)
	}
	if p.SyncStatus() != "error" {
		t.Errorf("status=%q, want error", p.SyncStatus())
	}
}

func TestBuiltinSync_RollsBackAllWritesWhenUpsertFails(t *testing.T) {
	dir := t.TempDir()
	writeTemplateFiles(t, dir, map[string]string{
		"sub.yaml": yamlWithCodes("t1", "t2"),
	})
	st := newFakeStorage()
	st.templates["builtin||t0"] = &model.TaskTemplateModel{ProviderCode: "builtin", TemplateCode: "t0", Name: "old"}
	st.failUpsertAt = 2

	p := &Provider{syncStatus: "idle"}
	if err := p.Sync(context.Background(), st); err == nil {
		t.Fatal("expected error when upsert fails")
	}
	if len(st.templates) != 1 || !st.hasTemplate("t0") {
		t.Error("failed sync must roll back all upserts and keep existing data")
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

func TestBuiltinSync_SuccessUpsertsAndDeletesStale(t *testing.T) {
	dir := t.TempDir()
	writeTemplateFiles(t, dir, map[string]string{
		"sub.yaml": yamlWithCodes("t1", "t2"),
	})
	st := newFakeStorage()
	st.templates["builtin||t1"] = &model.TaskTemplateModel{ProviderCode: "builtin", TemplateCode: "t1", Name: "old name"}
	st.templates["builtin||stale"] = &model.TaskTemplateModel{ProviderCode: "builtin", TemplateCode: "stale", Name: "stale"}

	p := &Provider{syncStatus: "idle"}
	if err := p.Sync(context.Background(), st); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if !st.hasTemplate("t1") || !st.hasTemplate("t2") {
		t.Error("expected t1 and t2 after sync")
	}
	if st.hasTemplate("stale") {
		t.Error("stale template should be deleted")
	}
	if st.templates["builtin||t1"].Name != "Template t1" {
		t.Errorf("t1 name not updated: %q", st.templates["builtin||t1"].Name)
	}
	if p.SyncStatus() != "idle" || p.LastSyncAt() == nil {
		t.Errorf("status=%q lastSync=%v", p.SyncStatus(), p.LastSyncAt())
	}
}

func TestBuiltinSync_EmptyDirSkipsWithoutDeleting(t *testing.T) {
	dir := t.TempDir()
	writeTemplateFiles(t, dir, map[string]string{})
	st := newFakeStorage()
	st.templates["builtin||t0"] = &model.TaskTemplateModel{ProviderCode: "builtin", TemplateCode: "t0", Name: "old"}

	p := &Provider{syncStatus: "idle"}
	if err := p.Sync(context.Background(), st); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if !st.hasTemplate("t0") {
		t.Error("empty templates dir should not delete existing templates")
	}
}
