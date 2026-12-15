package http

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/dezhishen/now-and-again/backend/pkg/logger"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/dezhishen/now-and-again/backend/pkg/tasktemplate"
	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
)

// Provider fetches templates from remote HTTP(S) URLs and syncs them into the DB.
// Subscription URLs are read from TemplateStorage.ListSubscriptions(), which is
// scoped to system-level or family-level by the caller.
type Provider struct {
	mu         sync.Mutex
	lastSync   time.Time
	syncStatus string
}

func init() {
	tasktemplate.Register(&Provider{syncStatus: "idle"})
}

func (p *Provider) Code() string        { return "http" }
func (p *Provider) Name() string        { return "远程订阅" }
func (p *Provider) Description() string { return "通过 HTTP(S) 订阅远程任务模板" }

func (p *Provider) LastSyncAt() *time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.lastSync.IsZero() {
		return nil
	}
	t := p.lastSync
	return &t
}

func (p *Provider) SyncStatus() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.syncStatus
}

func (p *Provider) setSyncStatus(status string) {
	p.mu.Lock()
	p.syncStatus = status
	p.mu.Unlock()
}

func (p *Provider) finishSync(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil {
		p.syncStatus = "error"
		return
	}
	p.syncStatus = "idle"
	p.lastSync = timeutil.Now()
}

func (p *Provider) Sync(ctx context.Context, storage tasktemplate.TemplateStorage) (retErr error) {
	p.setSyncStatus("syncing")
	defer func() { p.finishSync(retErr) }()

	subs, err := storage.ListSubscriptions("http")
	if err != nil {
		return fmt.Errorf("http: read subscriptions: %w", err)
	}
	if len(subs) == 0 {
		return nil
	}

	// Phase 1: fetch + parse everything outside the DB transaction so no
	// database lock is held while doing network I/O. Any failure aborts the
	// whole sync without touching existing data.
	seen := make(map[string]bool)
	var models []*model.TaskTemplateModel
	for _, sub := range subs {
		logger.Infof("[http] syncing subscription %q from %s", sub.Name, sub.URL)
		data, err := fetchURL(ctx, sub.URL)
		if err != nil {
			return fmt.Errorf("http: fetch %s: %w", sub.URL, err)
		}
		doc, err := parseYAMLDocument(data)
		if err != nil {
			return fmt.Errorf("http: parse %s: %w", sub.URL, err)
		}
		for _, t := range doc.Templates {
			models = append(models, yamlEntryToModel("http", &t, sub.URL))
			seen[t.Code] = true
		}
		logger.Infof("[http] subscription %q fetched (%d templates)", sub.Name, len(doc.Templates))
	}

	// Phase 2: apply all upserts and stale deletions atomically.
	return storage.Tx(func(tx tasktemplate.TemplateStorage) error {
		existing, err := tx.FindByProvider("http")
		if err != nil {
			return fmt.Errorf("http: list existing: %w", err)
		}
		for _, m := range models {
			if err := tx.UpsertTemplate(m); err != nil {
				return fmt.Errorf("http: upsert template %s: %w", m.TemplateCode, err)
			}
		}
		for _, e := range existing {
			if !seen[e.TemplateCode] {
				if err := tx.DeleteTemplate("http", e.TemplateCode); err != nil {
					return fmt.Errorf("http: delete stale %s: %w", e.TemplateCode, err)
				}
			}
		}
		return nil
	})
}

// SyncOne fetches templates from a single subscription URL and upserts them.
// Unlike Sync, it does not delete stale templates — it only adds/updates.
func (p *Provider) SyncOne(ctx context.Context, storage tasktemplate.TemplateStorage, subscriptionURL string) (retErr error) {
	p.setSyncStatus("syncing")
	defer func() { p.finishSync(retErr) }()

	logger.Infof("[http] syncing single subscription from %s", subscriptionURL)
	data, err := fetchURL(ctx, subscriptionURL)
	if err != nil {
		return fmt.Errorf("http: fetch %s: %w", subscriptionURL, err)
	}

	doc, err := parseYAMLDocument(data)
	if err != nil {
		return fmt.Errorf("http: parse %s: %w", subscriptionURL, err)
	}

	models := make([]*model.TaskTemplateModel, 0, len(doc.Templates))
	for _, t := range doc.Templates {
		models = append(models, yamlEntryToModel("http", &t, subscriptionURL))
	}

	if err := storage.Tx(func(tx tasktemplate.TemplateStorage) error {
		for _, m := range models {
			if err := tx.UpsertTemplate(m); err != nil {
				return fmt.Errorf("http: upsert template %s: %w", m.TemplateCode, err)
			}
		}
		return nil
	}); err != nil {
		return err
	}

	logger.Infof("[http] single subscription synced successfully (%d templates)", len(doc.Templates))
	return nil
}

// ─── helpers ──────────────────────────────────────────────────────

var httpClient = &http.Client{Timeout: 30 * time.Second}

func fetchURL(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func parseYAMLDocument(data []byte) (*tasktemplate.TemplateYAMLDocument, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc tasktemplate.TemplateYAMLDocument
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	if doc.Version == 0 {
		doc.Version = 1
	}
	return &doc, nil
}

func yamlEntryToModel(providerCode string, e *tasktemplate.TemplateYAMLEntry, sourceURL string) *model.TaskTemplateModel {
	enabled := true
	if e.Enabled != nil {
		enabled = *e.Enabled
	}

	paramsJSON, _ := json.Marshal(e.Parameters)
	defaultsJSON, _ := json.Marshal(e.TaskDefaults)

	var extraJSON []byte
	if s, ok := e.ExtraSchema.(string); ok {
		extraJSON = []byte(s)
	} else {
		extraJSON, _ = json.Marshal(e.ExtraSchema)
	}
	meta, _ := json.Marshal(map[string]string{"source_url": sourceURL})

	return &model.TaskTemplateModel{
		ProviderCode: providerCode,
		TemplateCode: e.Code,
		Name:         e.Name,
		Description:  e.Description,
		Kind:         e.Kind,
		Icon:         e.Icon,
		SortOrder:    e.SortOrder,
		Enabled:      enabled,
		Parameters:   string(paramsJSON),
		TaskDefaults: string(defaultsJSON),
		ExtraSchema:  string(extraJSON),
		Version:      e.Version,
		Metadata:     string(meta),
	}
}
