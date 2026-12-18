package types

import (
	"encoding/json"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/model"
)

// NotificationConfigOption is a selectable option for a config field.
type NotificationConfigOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// NotificationConfigField describes one configuration field declared by a
// notification channel plugin, used by the frontend to render dynamic forms.
type NotificationConfigField struct {
	Key         string                     `json:"key"`
	Label       string                     `json:"label"`
	Type        string                     `json:"type"`
	Required    bool                       `json:"required,omitempty"`
	Default     string                     `json:"default,omitempty"`
	Placeholder string                     `json:"placeholder,omitempty"`
	Description string                     `json:"description,omitempty"`
	Options     []NotificationConfigOption `json:"options,omitempty"`
}

// NotificationChannelPlugin is the public descriptor of a registered channel plugin.
type NotificationChannelPlugin struct {
	Name         string                    `json:"name"`
	DisplayName  string                    `json:"display_name"`
	Description  string                    `json:"description,omitempty"`
	ConfigSchema []NotificationConfigField `json:"config_schema"`
}

// NotificationChannel is a persisted, user-owned channel instance.
type NotificationChannel struct {
	ID        string         `json:"id"`
	UserID    string         `json:"user_id"`
	Name      string         `json:"name"`
	Channel   string         `json:"channel"`
	Enabled   bool           `json:"enabled"`
	Config    map[string]any `json:"config"`
	SortOrder int            `json:"sort_order"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// NotificationChannelInput is the create/update payload for a channel instance.
type NotificationChannelInput struct {
	Name      string         `json:"name"`
	Channel   string         `json:"channel"`
	Enabled   bool           `json:"enabled"`
	Config    map[string]any `json:"config"`
	SortOrder int            `json:"sort_order"`
}

// NotificationChannelTestRequest is the payload for sending a test notification.
type NotificationChannelTestRequest struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

// NotificationQuietHours suppresses deliveries inside a local-time window.
// Timezone is optional and falls back to UTC when empty. Windows may wrap
// across midnight (for example 22:00-08:00).
type NotificationQuietHours struct {
	Enabled  bool   `json:"enabled"`
	Start    string `json:"start,omitempty"`
	End      string `json:"end,omitempty"`
	Timezone string `json:"timezone,omitempty"`
}

// NotificationSetting is the notification preference of one user.
type NotificationSetting struct {
	ID         string                 `json:"id"`
	UserID     string                 `json:"user_id"`
	Enabled    bool                   `json:"enabled"`
	ChannelIDs []string               `json:"channel_ids"`
	QuietHours NotificationQuietHours `json:"quiet_hours"`
	CreatedAt  time.Time              `json:"created_at"`
	UpdatedAt  time.Time              `json:"updated_at"`
}

// NotificationSettingInput is the save payload for notification settings.
type NotificationSettingInput struct {
	Enabled    bool                   `json:"enabled"`
	ChannelIDs []string               `json:"channel_ids"`
	QuietHours NotificationQuietHours `json:"quiet_hours"`
}

// NotificationSendResult reports the outcome of sending to one channel instance.
type NotificationSendResult struct {
	ChannelID   string `json:"channel_id"`
	ChannelName string `json:"channel_name"`
	Channel     string `json:"channel"`
	Success     bool   `json:"success"`
	Error       string `json:"error,omitempty"`
}

// ParseJSONAnyMap decodes a JSON object into a generic map; invalid/empty data
// yields an empty map so API responses always contain a JSON object.
func ParseJSONAnyMap(raw string) map[string]any {
	if raw == "" {
		return map[string]any{}
	}
	var values map[string]any
	if err := json.Unmarshal([]byte(raw), &values); err != nil || values == nil {
		return map[string]any{}
	}
	return values
}

// ParseNotificationQuietHours decodes a quiet-hours JSON column into a value.
func ParseNotificationQuietHours(raw string) NotificationQuietHours {
	if raw == "" {
		return NotificationQuietHours{}
	}
	var quietHours NotificationQuietHours
	if err := json.Unmarshal([]byte(raw), &quietHours); err != nil {
		return NotificationQuietHours{}
	}
	return quietHours
}

// NotificationChannelFromModel converts a persistence model to the API DTO.
func NotificationChannelFromModel(m *model.NotificationChannelModel) *NotificationChannel {
	if m == nil {
		return nil
	}
	return &NotificationChannel{
		ID:        m.ID,
		UserID:    m.UserID,
		Name:      m.Name,
		Channel:   m.Channel,
		Enabled:   m.Enabled,
		Config:    ParseJSONAnyMap(m.Config),
		SortOrder: m.SortOrder,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}
}

// NotificationSettingFromModel converts a persistence model to the API DTO.
func NotificationSettingFromModel(m *model.NotificationSettingModel) *NotificationSetting {
	if m == nil {
		return nil
	}
	channelIDs := ParseJSONStringSlice(m.ChannelIDs)
	if channelIDs == nil {
		channelIDs = []string{}
	}
	return &NotificationSetting{
		ID:         m.ID,
		UserID:     m.UserID,
		Enabled:    m.Enabled,
		ChannelIDs: channelIDs,
		QuietHours: ParseNotificationQuietHours(m.QuietHours),
		CreatedAt:  m.CreatedAt,
		UpdatedAt:  m.UpdatedAt,
	}
}
