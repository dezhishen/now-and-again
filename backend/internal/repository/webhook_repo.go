package repository

import (
	"gorm.io/gorm"
)

// WebhookRepo persists task-level and family-level webhook configurations.
type WebhookRepo struct {
	db *gorm.DB
}

func NewWebhookRepo(db *gorm.DB) *WebhookRepo {
	return &WebhookRepo{db: db}
}

const webhookOrder = "sort_order ASC, created_at ASC, id ASC"

// ListFamily lists all family-level (task_id IS NULL) webhooks.
func (r *WebhookRepo) ListFamily(familyID string) ([]WebhookModel, error) {
	var rows []WebhookModel
	err := r.db.Where("family_id = ? AND task_id IS NULL", familyID).Order(webhookOrder).Find(&rows).Error
	return rows, err
}

// ListTask lists all webhooks attached to one task.
func (r *WebhookRepo) ListTask(familyID, taskID string) ([]WebhookModel, error) {
	var rows []WebhookModel
	err := r.db.Where("family_id = ? AND task_id = ?", familyID, taskID).Order(webhookOrder).Find(&rows).Error
	return rows, err
}

// ReplaceFamily atomically replaces all family-level webhooks.
func (r *WebhookRepo) ReplaceFamily(familyID string, rows []WebhookModel) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("family_id = ? AND task_id IS NULL", familyID).Delete(&WebhookModel{}).Error; err != nil {
			return err
		}
		for i := range rows {
			rows[i].FamilyID = familyID
			rows[i].TaskID = nil
			rows[i].SortOrder = i
			if err := tx.Create(&rows[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// ReplaceTask atomically replaces all webhooks attached to one task.
func (r *WebhookRepo) ReplaceTask(familyID, taskID string, rows []WebhookModel) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("family_id = ? AND task_id = ?", familyID, taskID).Delete(&WebhookModel{}).Error; err != nil {
			return err
		}
		for i := range rows {
			tid := taskID
			rows[i].FamilyID = familyID
			rows[i].TaskID = &tid
			rows[i].SortOrder = i
			if err := tx.Create(&rows[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteByTaskID removes all webhooks attached to a deleted task.
func (r *WebhookRepo) DeleteByTaskID(taskID string) error {
	return r.db.Where("task_id = ?", taskID).Delete(&WebhookModel{}).Error
}

// ListEnabledTaskWebhooks returns enabled webhooks attached to any of taskIDs,
// ordered by submit order.
func (r *WebhookRepo) ListEnabledTaskWebhooks(familyID string, taskIDs []string) ([]WebhookModel, error) {
	if len(taskIDs) == 0 {
		return nil, nil
	}
	var rows []WebhookModel
	err := r.db.Where("family_id = ? AND task_id IN ? AND enabled = ?", familyID, taskIDs, true).
		Order(webhookOrder).Find(&rows).Error
	return rows, err
}

// ListEnabledFamilyWebhooks returns enabled family-level webhooks.
func (r *WebhookRepo) ListEnabledFamilyWebhooks(familyID string) ([]WebhookModel, error) {
	var rows []WebhookModel
	err := r.db.Where("family_id = ? AND task_id IS NULL AND enabled = ?", familyID, true).
		Order(webhookOrder).Find(&rows).Error
	return rows, err
}
