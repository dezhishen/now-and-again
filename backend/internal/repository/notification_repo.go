package repository

import (
	"encoding/json"
	"errors"
	"fmt"

	"gorm.io/gorm"
)

// NotificationRepo persists notification channel instances and notification settings.
type NotificationRepo struct {
	db *gorm.DB
}

func NewNotificationRepo(db *gorm.DB) *NotificationRepo {
	return &NotificationRepo{db: db}
}

const notificationChannelOrder = "sort_order ASC, created_at ASC, id ASC"

// ListChannels lists all channel instances for a family.
func (r *NotificationRepo) ListChannels(familyID string) ([]NotificationChannelModel, error) {
	var rows []NotificationChannelModel
	err := r.db.Where("family_id = ?", familyID).Order(notificationChannelOrder).Find(&rows).Error
	return rows, err
}

// ListEnabledChannels lists enabled channel instances for a family.
func (r *NotificationRepo) ListEnabledChannels(familyID string) ([]NotificationChannelModel, error) {
	var rows []NotificationChannelModel
	err := r.db.Where("family_id = ? AND enabled = ?", familyID, true).
		Order(notificationChannelOrder).Find(&rows).Error
	return rows, err
}

// FindChannel returns one channel instance scoped to a family.
func (r *NotificationRepo) FindChannel(familyID, id string) (*NotificationChannelModel, error) {
	var row NotificationChannelModel
	if err := r.db.Where("family_id = ? AND id = ?", familyID, id).First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *NotificationRepo) CreateChannel(row *NotificationChannelModel) error {
	return r.db.Create(row).Error
}

// UpdateChannel updates a channel instance within its family.
func (r *NotificationRepo) UpdateChannel(row *NotificationChannelModel) error {
	result := r.db.Model(&NotificationChannelModel{}).
		Where("family_id = ? AND id = ?", row.FamilyID, row.ID).
		Updates(map[string]any{
			"name":       row.Name,
			"channel":    row.Channel,
			"enabled":    row.Enabled,
			"config":     row.Config,
			"sort_order": row.SortOrder,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// DeleteChannel removes a channel instance within its family.
func (r *NotificationRepo) DeleteChannel(familyID, id string) error {
	result := r.db.Where("family_id = ? AND id = ?", familyID, id).Delete(&NotificationChannelModel{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// FindSetting returns the global setting when taskID is nil, or the task-level
// setting otherwise. It returns gorm.ErrRecordNotFound when no row exists.
func (r *NotificationRepo) FindSetting(familyID string, taskID *string) (*NotificationSettingModel, error) {
	var row NotificationSettingModel
	query := r.db.Where("family_id = ?", familyID)
	if taskID == nil {
		query = query.Where("task_id IS NULL")
	} else {
		query = query.Where("task_id = ?", *taskID)
	}
	if err := query.First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func encodeChannelIDs(channelIDs []string) (string, error) {
	if len(channelIDs) == 0 {
		return "[]", nil
	}
	data, err := json.Marshal(channelIDs)
	if err != nil {
		return "", fmt.Errorf("encode channel_ids: %w", err)
	}
	return string(data), nil
}

// DeleteSetting removes the setting row for the given family/task scope.
// taskID nil targets the family-global setting. Missing rows are ignored.
func (r *NotificationRepo) DeleteSetting(familyID string, taskID *string) error {
	query := r.db.Where("family_id = ?", familyID)
	if taskID == nil {
		query = query.Where("task_id IS NULL")
	} else {
		query = query.Where("task_id = ?", *taskID)
	}
	return query.Delete(&NotificationSettingModel{}).Error
}

// UpsertSetting creates or updates the setting row for the given family and
// task scope (taskID nil = family-global).
func (r *NotificationRepo) UpsertSetting(familyID string, taskID *string, enabled bool, channelIDs []string) (*NotificationSettingModel, error) {
	encoded, err := encodeChannelIDs(channelIDs)
	if err != nil {
		return nil, err
	}
	var saved NotificationSettingModel
	err = r.db.Transaction(func(tx *gorm.DB) error {
		var existing NotificationSettingModel
		query := tx.Where("family_id = ?", familyID)
		if taskID == nil {
			query = query.Where("task_id IS NULL")
		} else {
			query = query.Where("task_id = ?", *taskID)
		}
		findErr := query.First(&existing).Error
		if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
			return findErr
		}
		if findErr == nil {
			if err := tx.Model(&NotificationSettingModel{}).
				Where("id = ?", existing.ID).
				Updates(map[string]any{"enabled": enabled, "channel_ids": encoded}).Error; err != nil {
				return err
			}
			if err := tx.Where("id = ?", existing.ID).First(&saved).Error; err != nil {
				return err
			}
			return nil
		}
		var taskCopy *string
		if taskID != nil {
			v := *taskID
			taskCopy = &v
		}
		saved = NotificationSettingModel{
			FamilyID:   familyID,
			TaskID:     taskCopy,
			Enabled:    enabled,
			ChannelIDs: encoded,
		}
		if err := tx.Create(&saved).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

// ─── Notification policies ───────────────────────────────────────

const notificationPolicyOrder = "scope_type ASC, sort_order ASC, created_at ASC, id ASC"

// ListPolicies lists all notification policies for a family.
func (r *NotificationRepo) ListPolicies(familyID string) ([]NotificationPolicyModel, error) {
	var rows []NotificationPolicyModel
	err := r.db.Where("family_id = ?", familyID).Order(notificationPolicyOrder).Find(&rows).Error
	return rows, err
}

// FindPolicy returns the policy matching the scope/event unique key.
func (r *NotificationRepo) FindPolicy(familyID, scopeType, scopeID, event string) (*NotificationPolicyModel, error) {
	var row NotificationPolicyModel
	err := r.db.Where(
		"family_id = ? AND scope_type = ? AND scope_id = ? AND event = ?",
		familyID, scopeType, scopeID, event,
	).First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// FindPolicyByID returns one policy scoped to a family.
func (r *NotificationRepo) FindPolicyByID(familyID, id string) (*NotificationPolicyModel, error) {
	var row NotificationPolicyModel
	err := r.db.Where("family_id = ? AND id = ?", familyID, id).First(&row).Error
	if err != nil {
		return nil, err
	}
	return &row, nil
}

// UpsertPolicy creates or updates the policy identified by its family/scope/event
// unique key. The saved row is reloaded and returned.
func (r *NotificationRepo) UpsertPolicy(row *NotificationPolicyModel) (*NotificationPolicyModel, error) {
	var saved NotificationPolicyModel
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var existing NotificationPolicyModel
		findErr := tx.Where(
			"family_id = ? AND scope_type = ? AND scope_id = ? AND event = ?",
			row.FamilyID, row.ScopeType, row.ScopeID, row.Event,
		).First(&existing).Error
		if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
			return findErr
		}
		if findErr == nil {
			if err := tx.Model(&NotificationPolicyModel{}).
				Where("id = ?", existing.ID).
				Updates(map[string]any{
					"enabled":         row.Enabled,
					"channel_ids":     row.ChannelIDs,
					"audience":        row.Audience,
					"lookahead_hours": row.LookaheadHours,
					"include_overdue": row.IncludeOverdue,
					"send_times":      row.SendTimes,
					"quiet_hours":     row.QuietHours,
					"sort_order":      row.SortOrder,
				}).Error; err != nil {
				return err
			}
			return tx.Where("id = ?", existing.ID).First(&saved).Error
		}
		if err := tx.Create(row).Error; err != nil {
			return err
		}
		saved = *row
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

// DeletePolicy removes one policy scoped to a family.
func (r *NotificationRepo) DeletePolicy(familyID, id string) error {
	result := r.db.Where("family_id = ? AND id = ?", familyID, id).Delete(&NotificationPolicyModel{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
