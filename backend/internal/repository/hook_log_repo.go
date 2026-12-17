package repository

import (
	"github.com/dezhishen/now-and-again/backend/pkg/hook"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"gorm.io/gorm"
)

// HookLogRepo persists hook execution records to the hook_logs table.
type HookLogRepo struct {
	db *gorm.DB
}

func NewHookLogRepo(db *gorm.DB) *HookLogRepo {
	return &HookLogRepo{db: db}
}

var _ hook.LogStore = (*HookLogRepo)(nil)

func (r *HookLogRepo) CreateHookLog(entry hook.LogEntry) error {
	return r.db.Create(&model.HookLogModel{
		FamilyID:   entry.FamilyID,
		TaskID:     entry.TaskID,
		TodoID:     entry.TodoID,
		Event:      string(entry.Event),
		HookName:   entry.Hook,
		Runner:     entry.Runner,
		Status:     entry.Status,
		Error:      entry.Error,
		DurationMs: entry.Duration.Milliseconds(),
	}).Error
}

func (r *HookLogRepo) ListHookLogsByTask(taskID string) ([]model.HookLogModel, error) {
	var logs []model.HookLogModel
	err := r.db.Where("task_id = ?", taskID).Order("created_at DESC").Find(&logs).Error
	return logs, err
}
