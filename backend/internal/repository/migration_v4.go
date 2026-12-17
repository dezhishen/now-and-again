package repository

import (
	"fmt"

	"gorm.io/gorm"
)

// migrateV4WebhooksAndHookLogs adds the webhooks configuration table and the
// hook_logs execution table used by the hook execution framework.
func migrateV4WebhooksAndHookLogs(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&WebhookModel{}); err != nil {
		return fmt.Errorf("ensure webhooks table: %w", err)
	}
	if err := tx.AutoMigrate(&HookLogModel{}); err != nil {
		return fmt.Errorf("ensure hook_logs table: %w", err)
	}
	return nil
}
