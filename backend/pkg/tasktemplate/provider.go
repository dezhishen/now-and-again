package tasktemplate

import (
	"context"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"gorm.io/gorm"
)

// TemplateStorage is the database abstraction injected into providers.
// Each provider calls UpsertTemplate / DeleteTemplate to sync its data into
// the common task_templates table.  Pattern follows taskkind.TaskStorage.
type TemplateStorage interface {
	UpsertTemplate(tmpl *model.TaskTemplateModel) error
	DeleteTemplate(providerCode, templateCode string) error
	FindByProvider(providerCode string) ([]*model.TaskTemplateModel, error)

	// ListSubscriptions returns the subscription URLs for a given provider.
	// The returned subscriptions are scoped to the storage instance (system or family).
	ListSubscriptions(providerCode string) ([]SubscriptionInfo, error)

	// Tx runs fn inside a single database transaction. All writes made through
	// the TemplateStorage passed to fn are committed only when fn returns nil;
	// otherwise they are rolled back. The transactional storage preserves the
	// scope (system or family) of the receiver.
	Tx(fn func(tx TemplateStorage) error) error

	DB() *gorm.DB
}

// SubscriptionInfo describes a single subscription source.
type SubscriptionInfo struct {
	URL                  string
	Name                 string
	AutoRefresh          bool
	RefreshIntervalHours int
}

// FamilyRefreshPolicy is an optional provider capability: providers that do not
// support family-scoped refreshes (e.g. system builtin provider) implement it
// with AllowFamilyRefresh() == false.
type FamilyRefreshPolicy interface {
	AllowFamilyRefresh() bool
}

// Provider is the unified interface every task-template source must implement.
//
// The main flow MUST NOT type-assert or branch on a concrete provider type.
// All provider-specific behaviour is encapsulated inside Sync().
type Provider interface {
	// Code returns a unique provider identifier (e.g. "builtin", "http").
	Code() string

	// Name returns a human-readable label shown in the UI.
	Name() string

	// Description returns optional descriptive text.
	Description() string

	// Sync pulls the provider's templates and writes them into the database
	// via the supplied TemplateStorage.  Built-in providers read embedded
	// YAML; HTTP providers fetch remote URLs; both produce the same YAML
	// format and call the same storage methods.
	//
	// Sync is atomic: all sources must be fetched and parsed successfully
	// before any write is applied, and all writes (upserts + stale cleanup)
	// are executed inside one storage.Tx transaction.
	Sync(ctx context.Context, storage TemplateStorage) error

	// SyncOne fetches templates from a single subscription URL and upserts them.
	// Used when the user manually refreshes one subscription record. All upserts
	// run inside one storage.Tx transaction and are rolled back on any failure.
	SyncOne(ctx context.Context, storage TemplateStorage, subscriptionURL string) error

	// LastSyncAt returns the timestamp of the last successful sync.
	LastSyncAt() *time.Time

	// SyncStatus returns a short status string ("idle", "syncing", "error").
	SyncStatus() string
}
