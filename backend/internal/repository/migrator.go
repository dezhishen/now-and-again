package repository

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
	"gorm.io/gorm"
)

// ─── Versioned automatic migrations ──────────────────────────────
//
// Every schema/data change is an ordered, immutable Migration. Applied
// versions are recorded in the schema_migrations table. A database without
// any records is treated as version 0:
//   - empty database: baseline migration creates the schema;
//   - existing database created by an older app version (AutoMigrate only):
//     baseline migration reconciles the schema idempotently before recording
//     version 1.
// Before applying any pending migration the SQLite file is backed up, so a
// failed migration can always be restored from the pre-migration snapshot.

// SchemaMigration is the record of one applied migration version.
type SchemaMigration struct {
	Version   int       `gorm:"primaryKey;column:version"`
	Name      string    `gorm:"column:name;not null;size:128"`
	Checksum  string    `gorm:"column:checksum;not null;size:64"`
	AppliedAt time.Time `gorm:"column:applied_at;not null"`
}

func (SchemaMigration) TableName() string { return "schema_migrations" }

// Migration is a single ordered schema or data migration.
type Migration struct {
	Version int
	Name    string
	// Checksum is optional; when empty a deterministic checksum is derived
	// from version + name. Set an explicit checksum for SQL/data migrations
	// whose content must be protected against later edits.
	Checksum string
	Up       func(tx *gorm.DB) error
}

func (m Migration) checksum() string {
	if m.Checksum != "" {
		return m.Checksum
	}
	h := sha256.Sum256(fmt.Appendf(nil, "%d:%s", m.Version, m.Name))
	return hex.EncodeToString(h[:])
}

// MigrateOptions configures the automatic migration runner.
type MigrateOptions struct {
	DataDir string // directory that receives backups/<snapshot>.db
	DBPath  string // path of the SQLite database file to back up
}

// MigrationReport describes what RunMigrations did.
type MigrationReport struct {
	FromVersion int
	ToVersion   int
	Applied     []Migration
	BackupPath  string
}

func defaultMigrations() []Migration {
	return []Migration{
		{
			Version: 1,
			Name:    "baseline_schema",
			Up: func(tx *gorm.DB) error {
				return autoMigrateAll(tx)
			},
		},
		{
			Version:  2,
			Name:     "task_timezone_and_wall_clock_schedule",
			Checksum: migrationV2Checksum,
			Up:       migrateV2TaskTimezone,
		},
		{
			Version: 3,
			Name:    "task_previous_todo_strategy",
			Up:      migrateV3PreviousTodoStrategy,
		},
		{
			Version: 4,
			Name:    "webhooks_and_hook_logs",
			Up:      migrateV4WebhooksAndHookLogs,
		},
		{
			Version: 5,
			Name:    "notification_channels_and_settings",
			Up:      migrateV5NotificationChannelsAndSettings,
		},
		{
			Version: 6,
			Name:    "notification_policies",
			Up:      migrateV6NotificationPolicies,
		},
		{
			Version: 7,
			Name:    "personal_notification_channels_and_settings",
			Up:      migrateV7PersonalNotifications,
		},
		{
			Version: 8,
			Name:    "notification_delivery_dedupe",
			Up:      migrateV8NotificationDeliveries,
		},
		{
			Version: 9,
			Name:    "notification_trigger_settings",
			Up:      migrateV9NotificationTriggerSettings,
		},
		{
			Version: 10,
			Name:    "notification_event_settings",
			Up:      migrateV10NotificationEventSettings,
		},
		{
			Version: 11,
			Name:    "todo_view_preferences",
			Up:      migrateV11TodoViewPreferences,
		},
	}
}

// RunMigrations applies all pending versioned migrations to the database.
func RunMigrations(db *gorm.DB, opts MigrateOptions) (*MigrationReport, error) {
	return runMigrations(db, opts, defaultMigrations())
}

func runMigrations(db *gorm.DB, opts MigrateOptions, migrations []Migration) (*MigrationReport, error) {
	// Validate the migration list: unique, positive, strictly ascending.
	byVersion := make(map[int]Migration, len(migrations))
	latest := 0
	for _, m := range migrations {
		if m.Version <= 0 {
			return nil, fmt.Errorf("invalid migration version %d", m.Version)
		}
		if m.Up == nil {
			return nil, fmt.Errorf("migration %d (%s) has nil Up", m.Version, m.Name)
		}
		if _, dup := byVersion[m.Version]; dup {
			return nil, fmt.Errorf("duplicate migration version %d", m.Version)
		}
		if m.Version <= latest {
			return nil, fmt.Errorf("migrations must be strictly ascending (got %d after %d)", m.Version, latest)
		}
		latest = m.Version
		byVersion[m.Version] = m
	}

	report := &MigrationReport{}

	hasVersionTable, err := tableExists(db, SchemaMigration{}.TableName())
	if err != nil {
		return nil, fmt.Errorf("check schema_migrations: %w", err)
	}
	if hasVersionTable {
		records, err := loadSchemaMigrations(db)
		if err != nil {
			return nil, err
		}
		for _, rec := range records {
			m, ok := byVersion[rec.Version]
			if !ok {
				if rec.Version > latest {
					return nil, fmt.Errorf("database schema version %d is newer than this binary supports (max %d)", rec.Version, latest)
				}
				return nil, fmt.Errorf("schema_migrations contains unknown version %d", rec.Version)
			}
			if rec.Checksum != m.checksum() {
				return nil, fmt.Errorf("migration %d (%s) checksum mismatch: database=%s binary=%s",
					rec.Version, m.Name, rec.Checksum, m.checksum())
			}
			report.FromVersion = rec.Version
		}
	}

	// Pending migrations in ascending order.
	var pending []Migration
	for _, m := range migrations {
		if m.Version > report.FromVersion {
			pending = append(pending, m)
		}
	}
	report.ToVersion = report.FromVersion
	if len(pending) == 0 {
		return report, nil
	}

	// Version 0 detection: a legacy unversioned database already has user
	// tables; a fresh database does not. Both need the baseline migration,
	// but only the former (and any already-versioned database) must be backed
	// up before we touch the file.
	hasUserTables, err := databaseHasUserTables(db)
	if err != nil {
		return nil, fmt.Errorf("inspect database tables: %w", err)
	}
	needBackup := report.FromVersion > 0 || hasUserTables
	if needBackup {
		if opts.DataDir == "" || opts.DBPath == "" {
			return report, fmt.Errorf("database backup required before migration v%d -> v%d, but backup options are not configured",
				report.FromVersion, pending[len(pending)-1].Version)
		}
		backupPath, err := backupDatabaseFile(db, opts, report.FromVersion, pending[len(pending)-1].Version)
		if err != nil {
			return report, err
		}
		report.BackupPath = backupPath
	}

	// Only now create the version table / touch the schema.
	if !hasVersionTable {
		if err := db.AutoMigrate(&SchemaMigration{}); err != nil {
			return report, fmt.Errorf("create schema_migrations table: %w", err)
		}
	}

	for _, m := range pending {
		mig := m
		err := db.Transaction(func(tx *gorm.DB) error {
			if err := mig.Up(tx); err != nil {
				return err
			}
			rec := SchemaMigration{
				Version:   mig.Version,
				Name:      mig.Name,
				Checksum:  mig.checksum(),
				AppliedAt: timeutil.Now(),
			}
			return tx.Create(&rec).Error
		})
		if err != nil {
			return report, fmt.Errorf("migration %d (%s) failed: %w", mig.Version, mig.Name, err)
		}
		report.Applied = append(report.Applied, mig)
		report.ToVersion = mig.Version
	}

	return report, nil
}

func tableExists(db *gorm.DB, name string) (bool, error) {
	var count int64
	err := db.Raw("SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?", name).Scan(&count).Error
	return count > 0, err
}

func databaseHasUserTables(db *gorm.DB) (bool, error) {
	var count int64
	err := db.Raw("SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' AND name <> ?",
		SchemaMigration{}.TableName()).Scan(&count).Error
	return count > 0, err
}

func loadSchemaMigrations(db *gorm.DB) ([]SchemaMigration, error) {
	var records []SchemaMigration
	if err := db.Order("version ASC").Find(&records).Error; err != nil {
		return nil, fmt.Errorf("load schema_migrations: %w", err)
	}
	for i, rec := range records {
		expected := i + 1
		if rec.Version != expected {
			return nil, fmt.Errorf("schema_migrations has non-contiguous versions (expected %d, got %d)", expected, rec.Version)
		}
	}
	return records, nil
}

// backupDatabaseFile copies the SQLite database file into DataDir/backups.
// It checkpoints the WAL first so the copied file is a complete snapshot.
func backupDatabaseFile(db *gorm.DB, opts MigrateOptions, fromVersion, toVersion int) (string, error) {
	if _, err := os.Stat(opts.DBPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("database file %s not found for backup", opts.DBPath)
		}
		return "", fmt.Errorf("stat database file for backup: %w", err)
	}

	backupDir := filepath.Join(opts.DataDir, "backups")
	if err := os.MkdirAll(backupDir, 0755); err != nil {
		return "", fmt.Errorf("create backup directory: %w", err)
	}

	// Flush WAL into the main database file so a plain file copy is complete.
	if err := db.Exec("PRAGMA wal_checkpoint(TRUNCATE)").Error; err != nil {
		return "", fmt.Errorf("wal checkpoint before backup: %w", err)
	}

	timestamp := timeutil.Now().Format("20060102-150405")
	base := fmt.Sprintf("now-and-again-v%d-to-v%d-%s", fromVersion, toVersion, timestamp)
	for i := 0; i < 100; i++ {
		name := base
		if i > 0 {
			name = fmt.Sprintf("%s-%d", base, i)
		}
		dst := filepath.Join(backupDir, name+".db")
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		if err := copyFileAtomic(opts.DBPath, dst); err != nil {
			return "", fmt.Errorf("backup database file: %w", err)
		}
		return dst, nil
	}
	return "", fmt.Errorf("backup database file: could not allocate backup filename")
}

func copyFileAtomic(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
