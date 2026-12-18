package repository

import (
	"fmt"

	"gorm.io/gorm"
)

// migrateV7PersonalNotifications replaces the family/task-scoped notification
// tables with user-scoped channels and a single personal setting per user.
// Notification policies are deferred and their legacy table is removed.
func migrateV7PersonalNotifications(tx *gorm.DB) error {
	if err := tx.Migrator().DropTable("notification_channels", "notification_settings", "notification_policies"); err != nil {
		return fmt.Errorf("drop legacy notification tables: %w", err)
	}
	if err := tx.AutoMigrate(&NotificationChannelModel{}); err != nil {
		return fmt.Errorf("ensure personal notification_channels table: %w", err)
	}
	if err := tx.AutoMigrate(&NotificationSettingModel{}); err != nil {
		return fmt.Errorf("ensure personal notification_settings table: %w", err)
	}
	return nil
}
