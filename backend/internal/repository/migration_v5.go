package repository

import (
	"fmt"

	"gorm.io/gorm"
)

// migrateV5NotificationChannelsAndSettings adds the notification channel
// configuration table and the global/task-level notification settings table.
func migrateV5NotificationChannelsAndSettings(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&NotificationChannelModel{}); err != nil {
		return fmt.Errorf("ensure notification_channels table: %w", err)
	}
	if err := tx.AutoMigrate(&NotificationSettingModel{}); err != nil {
		return fmt.Errorf("ensure notification_settings table: %w", err)
	}
	return nil
}
