package repository

import (
	"encoding/json"
	"fmt"

	"gorm.io/gorm"

	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

type legacyNotificationSetting struct {
	UserID              string `gorm:"column:user_id"`
	ChannelIDs          string `gorm:"column:channel_ids"`
	QuietHours          string `gorm:"column:quiet_hours"`
	Events              string `gorm:"column:events"`
	ReminderLeadMinutes int    `gorm:"column:reminder_lead_minutes"`
	DigestTime          string `gorm:"column:digest_time"`
}

// migrateV10NotificationEventSettings creates independent per-event settings and
// migrates the temporary v9 global switches/schedule into per-event rows.
func migrateV10NotificationEventSettings(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&NotificationEventSettingModel{}); err != nil {
		return fmt.Errorf("ensure notification_event_settings table: %w", err)
	}

	hasLegacyColumns := tx.Migrator().HasColumn("notification_settings", "events")
	if !hasLegacyColumns {
		return nil
	}
	var legacy []legacyNotificationSetting
	if err := tx.Table("notification_settings").Find(&legacy).Error; err != nil {
		return fmt.Errorf("read legacy notification settings: %w", err)
	}
	for i := range legacy {
		row := legacy[i]
		var events map[string]bool
		if row.Events != "" {
			_ = json.Unmarshal([]byte(row.Events), &events)
		}
		for _, event := range types.NotificationEventKeys() {
			enabled := true
			if value, ok := events[event]; ok {
				enabled = value
			}
			options := types.DefaultNotificationEventOptions(event)
			switch event {
			case types.NotificationEventTodoDueSoon:
				if row.ReminderLeadMinutes > 0 {
					options["lead_minutes"] = row.ReminderLeadMinutes
				}
			case types.NotificationEventDailyDigest:
				if row.DigestTime != "" {
					if times, err := types.NormalizeNotificationSendTimes(row.DigestTime); err == nil {
						options["send_times"] = joinNotificationTimes(times)
					}
				}
			}
			encodedOptions, err := json.Marshal(options)
			if err != nil {
				return fmt.Errorf("encode migrated event options: %w", err)
			}
			channelIDs := row.ChannelIDs
			if channelIDs == "" {
				channelIDs = "[]"
			}
			setting := NotificationEventSettingModel{
				UserID:     row.UserID,
				Event:      event,
				Enabled:    enabled,
				ChannelIDs: channelIDs,
				QuietHours: "",
				Options:    string(encodedOptions),
			}
			if err := tx.Where("user_id = ? AND event = ?", row.UserID, event).FirstOrCreate(&setting).Error; err != nil {
				return fmt.Errorf("migrate notification event setting %s/%s: %w", row.UserID, event, err)
			}
		}
	}

	for _, column := range []string{"events", "reminder_lead_minutes", "digest_time"} {
		if tx.Migrator().HasColumn("notification_settings", column) {
			if err := tx.Exec("ALTER TABLE notification_settings DROP COLUMN " + column).Error; err != nil {
				return fmt.Errorf("drop legacy notification_settings.%s: %w", column, err)
			}
		}
	}
	return nil
}

func joinNotificationTimes(times []string) string {
	result := ""
	for i, value := range times {
		if i > 0 {
			result += ", "
		}
		result += value
	}
	return result
}
