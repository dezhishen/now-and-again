package repository

import (
	"fmt"

	"gorm.io/gorm"
)

// migrateV4TaskHooks adds the task-level hooks JSON column and the hook_logs
// table used by the hook execution framework.
func migrateV4TaskHooks(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&TaskModel{}); err != nil {
		return fmt.Errorf("ensure tasks hooks column: %w", err)
	}
	if err := tx.AutoMigrate(&HookLogModel{}); err != nil {
		return fmt.Errorf("ensure hook_logs table: %w", err)
	}
	return nil
}
