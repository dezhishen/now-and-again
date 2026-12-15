package repository

import (
	"fmt"

	"gorm.io/gorm"
)

const defaultTaskPreviousTodoStrategy = "keep"

// migrateV3PreviousTodoStrategy adds the previous_todo_strategy column and
// backfills legacy tasks with the historical keep behavior.
func migrateV3PreviousTodoStrategy(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&TaskModel{}); err != nil {
		return fmt.Errorf("ensure tasks previous_todo_strategy column: %w", err)
	}
	return tx.Model(&TaskModel{}).
		Where("previous_todo_strategy IS NULL OR previous_todo_strategy = ''").
		UpdateColumn("previous_todo_strategy", defaultTaskPreviousTodoStrategy).Error
}
