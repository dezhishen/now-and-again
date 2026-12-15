package builtin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/dezhishen/now-and-again/backend/pkg/logger"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/dezhishen/now-and-again/backend/pkg/tasktemplate"
	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
)

// dataDir is set once at startup via SetDataDir.
var dataDir string

// SetDataDir sets the runtime data directory for reading templates from disk.
// Must be called before Sync().
func SetDataDir(dir string) { dataDir = dir }

// templatesDir returns the path where administrators can place custom .yaml templates.
// This is NOT populated by the application — admins manage files manually.
func templatesDir() string { return filepath.Join(dataDir, "templates") }

// ─── Provider ─────────────────────────────────────────────────────

type Provider struct {
	mu         sync.Mutex
	lastSync   time.Time
	syncStatus string
}

func init() {
	tasktemplate.Register(&Provider{syncStatus: "idle"})
}

func (p *Provider) Code() string        { return "builtin" }
func (p *Provider) Name() string        { return "内置模板" }
func (p *Provider) Description() string { return "系统预置的任务模板" }

// AllowFamilyRefresh reports that builtin templates are managed system-wide.
func (p *Provider) AllowFamilyRefresh() bool { return false }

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

	if dataDir == "" {
		return fmt.Errorf("builtin: data dir not set, call SetDataDir before Sync")
	}

	dir := templatesDir()

	// Ensure the templates directory exists (admins put .yaml files here).
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("builtin: create templates dir %s: %w", dir, err)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		logger.Infof("[builtin] no templates directory at %s, skipping (this is normal if no custom templates)", dir)
		return nil
	}
	if len(entries) == 0 {
		logger.Infof("[builtin] templates directory %s is empty, skipping", dir)
		return nil
	}

	// Phase 1: read + parse every YAML file outside the DB transaction.
	// Any failure aborts the sync without touching existing templates.
	seen := make(map[string]bool)
	var models []*model.TaskTemplateModel
	fileCount := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := filepath.Ext(entry.Name())
		if ext != ".yaml" && ext != ".yml" {
			continue
		}
		fileCount++
		path := filepath.Join(dir, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("builtin: read %s: %w", entry.Name(), err)
		}
		doc, err := parseYAMLDocument(data)
		if err != nil {
			return fmt.Errorf("builtin: parse %s: %w", entry.Name(), err)
		}
		for _, t := range doc.Templates {
			models = append(models, yamlEntryToModel("builtin", &t))
			seen[t.Code] = true
		}
		logger.Infof("[builtin] loaded %s (%d templates)", entry.Name(), len(doc.Templates))
	}
	if fileCount == 0 {
		logger.Infof("[builtin] templates directory %s has no yaml files, skipping", dir)
		return nil
	}

	// Phase 2: apply all upserts and stale deletions atomically.
	return storage.Tx(func(tx tasktemplate.TemplateStorage) error {
		existing, err := tx.FindByProvider("builtin")
		if err != nil {
			return fmt.Errorf("builtin: list existing: %w", err)
		}
		for _, m := range models {
			if err := tx.UpsertTemplate(m); err != nil {
				return fmt.Errorf("builtin: upsert template %s: %w", m.TemplateCode, err)
			}
		}
		for _, e := range existing {
			if !seen[e.TemplateCode] {
				if err := tx.DeleteTemplate("builtin", e.TemplateCode); err != nil {
					return fmt.Errorf("builtin: delete stale %s: %w", e.TemplateCode, err)
				}
			}
		}
		return nil
	})
}

// SyncOne is not supported for the builtin provider (no subscriptions).
func (p *Provider) SyncOne(ctx context.Context, storage tasktemplate.TemplateStorage, subscriptionURL string) error {
	return fmt.Errorf("builtin: SyncOne not supported, use Sync instead")
}

// ─── helpers ──────────────────────────────────────────────────────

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

func yamlEntryToModel(providerCode string, e *tasktemplate.TemplateYAMLEntry) *model.TaskTemplateModel {
	enabled := true
	if e.Enabled != nil {
		enabled = *e.Enabled
	}

	paramsJSON, _ := json.Marshal(e.Parameters)
	defaultsJSON, _ := json.Marshal(e.TaskDefaults)

	var extraJSON []byte
	if s, ok := e.ExtraSchema.(string); ok {
		// YAML literal block scalar (|) → raw Go template string
		extraJSON = []byte(s)
	} else {
		extraJSON, _ = json.Marshal(e.ExtraSchema)
	}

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
	}
}
