package repository

import (
	"fmt"

	"gorm.io/gorm"
)

func migrateV11TodoViewPreferences(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&UserModel{}); err != nil {
		return fmt.Errorf("add todo view preferences to users: %w", err)
	}
	return nil
}
