package repository

import (
	"fmt"

	"gorm.io/gorm"
)

// migrateV8NotificationDeliveries adds the idempotency table used by scheduled
// due/overdue reminders and the daily digest.
func migrateV8NotificationDeliveries(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&NotificationDeliveryModel{}); err != nil {
		return fmt.Errorf("ensure notification_deliveries table: %w", err)
	}
	return nil
}
