package repository

import (
	"fmt"

	"gorm.io/gorm"
)

// migrateV9NotificationTriggerSettings adds per-event notification switches,
// reminder lead time, and daily digest time to personal notification settings.
func migrateV9NotificationTriggerSettings(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&NotificationSettingModel{}); err != nil {
		return fmt.Errorf("ensure notification trigger settings columns: %w", err)
	}
	return nil
}
