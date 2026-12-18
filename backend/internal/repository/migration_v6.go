package repository

import (
	"fmt"

	"gorm.io/gorm"
)

// migrateV6NotificationPolicies adds the scope-aware notification policy table.
func migrateV6NotificationPolicies(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&NotificationPolicyModel{}); err != nil {
		return fmt.Errorf("ensure notification_policies table: %w", err)
	}
	return nil
}
