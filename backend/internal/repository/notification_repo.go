package repository

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// NotificationRepo persists user-owned notification channel instances and
// personal notification settings.
type NotificationRepo struct {
	db *gorm.DB
}

func NewNotificationRepo(db *gorm.DB) *NotificationRepo {
	return &NotificationRepo{db: db}
}

const notificationChannelOrder = "sort_order ASC, created_at ASC, id ASC"

// ListChannels lists all channel instances owned by a user.
func (r *NotificationRepo) ListChannels(userID string) ([]NotificationChannelModel, error) {
	var rows []NotificationChannelModel
	err := r.db.Where("user_id = ?", userID).Order(notificationChannelOrder).Find(&rows).Error
	return rows, err
}

// ListEnabledChannels lists enabled channel instances owned by a user.
func (r *NotificationRepo) ListEnabledChannels(userID string) ([]NotificationChannelModel, error) {
	var rows []NotificationChannelModel
	err := r.db.Where("user_id = ? AND enabled = ?", userID, true).
		Order(notificationChannelOrder).Find(&rows).Error
	return rows, err
}

// FindChannel returns one channel instance owned by a user.
func (r *NotificationRepo) FindChannel(userID, id string) (*NotificationChannelModel, error) {
	var row NotificationChannelModel
	if err := r.db.Where("user_id = ? AND id = ?", userID, id).First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (r *NotificationRepo) CreateChannel(row *NotificationChannelModel) error {
	return r.db.Create(row).Error
}

// UpdateChannel updates a channel instance within its owner scope.
func (r *NotificationRepo) UpdateChannel(row *NotificationChannelModel) error {
	result := r.db.Model(&NotificationChannelModel{}).
		Where("user_id = ? AND id = ?", row.UserID, row.ID).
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

// DeleteChannel removes a channel instance within its owner scope.
func (r *NotificationRepo) DeleteChannel(userID, id string) error {
	result := r.db.Where("user_id = ? AND id = ?", userID, id).Delete(&NotificationChannelModel{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// FindSetting returns the personal setting of a user. It returns
// gorm.ErrRecordNotFound when no row exists.
func (r *NotificationRepo) FindSetting(userID string) (*NotificationSettingModel, error) {
	var row NotificationSettingModel
	if err := r.db.Where("user_id = ?", userID).First(&row).Error; err != nil {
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

// NotificationSettingUpsert is the repository-level payload for saving a
// user's complete notification preference.
type NotificationSettingUpsert struct {
	Enabled    bool
	ChannelIDs []string
	QuietHours string
}

// UpsertSetting creates or updates the personal setting of a user.
func (r *NotificationRepo) UpsertSetting(userID string, input NotificationSettingUpsert) (*NotificationSettingModel, error) {
	encoded, err := encodeChannelIDs(input.ChannelIDs)
	if err != nil {
		return nil, err
	}
	var saved NotificationSettingModel
	err = r.db.Transaction(func(tx *gorm.DB) error {
		var existing NotificationSettingModel
		findErr := tx.Where("user_id = ?", userID).First(&existing).Error
		if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
			return findErr
		}
		if findErr == nil {
			if err := tx.Model(&NotificationSettingModel{}).
				Where("id = ?", existing.ID).
				Updates(map[string]any{
					"enabled":     input.Enabled,
					"channel_ids": encoded,
					"quiet_hours": input.QuietHours,
				}).Error; err != nil {
				return err
			}
			return tx.Where("id = ?", existing.ID).First(&saved).Error
		}
		saved = NotificationSettingModel{
			UserID:     userID,
			Enabled:    input.Enabled,
			ChannelIDs: encoded,
			QuietHours: input.QuietHours,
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

// HasDelivery reports whether a scheduled notification with this idempotency
// key has already been delivered successfully.
func (r *NotificationRepo) HasDelivery(dedupeKey string) (bool, error) {
	var count int64
	err := r.db.Model(&NotificationDeliveryModel{}).Where("dedupe_key = ?", dedupeKey).Count(&count).Error
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// RecordDelivery records a successful scheduled notification delivery.
func (r *NotificationRepo) RecordDelivery(userID, kind, dedupeKey string, deliveredAt time.Time) error {
	row := NotificationDeliveryModel{
		UserID:      userID,
		Kind:        kind,
		DedupeKey:   dedupeKey,
		DeliveredAt: deliveredAt,
	}
	return r.db.Where("dedupe_key = ?", dedupeKey).FirstOrCreate(&row).Error
}

// NotificationEventSettingUpsert is the repository-level payload for one
// per-event notification preference.
type NotificationEventSettingUpsert struct {
	Event      string
	Enabled    bool
	ChannelIDs []string
	QuietHours string
	Options    string
}

// ListEventSettings returns all saved per-event settings for a user.
func (r *NotificationRepo) ListEventSettings(userID string) ([]NotificationEventSettingModel, error) {
	var rows []NotificationEventSettingModel
	err := r.db.Where("user_id = ?", userID).Order("event ASC").Find(&rows).Error
	return rows, err
}

// FindEventSetting returns one saved per-event setting.
func (r *NotificationRepo) FindEventSetting(userID, event string) (*NotificationEventSettingModel, error) {
	var row NotificationEventSettingModel
	if err := r.db.Where("user_id = ? AND event = ?", userID, event).First(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

// ReplaceEventSettings upserts all supplied event settings for a user in one
// transaction.
func (r *NotificationRepo) ReplaceEventSettings(userID string, inputs []NotificationEventSettingUpsert) ([]NotificationEventSettingModel, error) {
	var saved []NotificationEventSettingModel
	err := r.db.Transaction(func(tx *gorm.DB) error {
		for _, input := range inputs {
			encoded, err := encodeChannelIDs(input.ChannelIDs)
			if err != nil {
				return err
			}
			var existing NotificationEventSettingModel
			findErr := tx.Where("user_id = ? AND event = ?", userID, input.Event).First(&existing).Error
			if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
				return findErr
			}
			if findErr == nil {
				if err := tx.Model(&NotificationEventSettingModel{}).
					Where("id = ?", existing.ID).
					Updates(map[string]any{
						"enabled":     input.Enabled,
						"channel_ids": encoded,
						"quiet_hours": input.QuietHours,
						"options":     input.Options,
					}).Error; err != nil {
					return err
				}
				continue
			}
			row := NotificationEventSettingModel{
				UserID:     userID,
				Event:      input.Event,
				Enabled:    input.Enabled,
				ChannelIDs: encoded,
				QuietHours: input.QuietHours,
				Options:    input.Options,
			}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		return tx.Where("user_id = ?", userID).Order("event ASC").Find(&saved).Error
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}
