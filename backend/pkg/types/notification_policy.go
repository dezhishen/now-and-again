package types

import (
	"encoding/json"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/model"
)

// Notification policy scopes.
const (
	NotificationScopeFamily = "family"
	NotificationScopeGroup  = "group"
	NotificationScopeTask   = "task"
)

// Notification policy events. Digest is a scheduled aggregate policy; the
// other values correspond to lifecycle events or watchdog scans.
const (
	NotificationEventTodoCreated     = "todo.created"
	NotificationEventTodoCompleted   = "todo.completed"
	NotificationEventTodoSkipped     = "todo.skipped"
	NotificationEventTodoInterrupted = "todo.interrupted"
	NotificationEventTodoDueSoon     = "todo.due_soon"
	NotificationEventTodoOverdue     = "todo.overdue"
	NotificationEventDigest          = "digest"
)

// NotificationAudience types.
const (
	NotificationAudienceFamily   = "family"
	NotificationAudienceGroup    = "group"
	NotificationAudienceCreator  = "creator"
	NotificationAudienceAssignee = "assignee"
	NotificationAudienceUsers    = "users"
)

// NotificationAudience decides which family members should receive a message.
type NotificationAudience struct {
	Type    string   `json:"type"`
	UserIDs []string `json:"user_ids,omitempty"`
}

// NotificationQuietHours suppresses deliveries inside a local-time window.
// Timezone is optional and falls back to the family timezone. Windows may wrap
// across midnight (for example 22:00-08:00).
type NotificationQuietHours struct {
	Enabled  bool   `json:"enabled"`
	Start    string `json:"start,omitempty"`
	End      string `json:"end,omitempty"`
	Timezone string `json:"timezone,omitempty"`
}

// NotificationPolicy is one resolved notification rule scoped to a family,
// group, or task.
type NotificationPolicy struct {
	ID             string                  `json:"id"`
	FamilyID       string                  `json:"family_id"`
	ScopeType      string                  `json:"scope_type"`
	ScopeID        string                  `json:"scope_id"`
	Event          string                  `json:"event"`
	Enabled        bool                    `json:"enabled"`
	ChannelIDs     []string                `json:"channel_ids"`
	Audience       NotificationAudience    `json:"audience"`
	LookaheadHours int                     `json:"lookahead_hours"`
	IncludeOverdue bool                    `json:"include_overdue"`
	SendTimes      []string                `json:"send_times"`
	QuietHours     NotificationQuietHours  `json:"quiet_hours"`
	SortOrder      int                     `json:"sort_order"`
	CreatedAt      time.Time               `json:"created_at"`
	UpdatedAt      time.Time               `json:"updated_at"`
}

// NotificationPolicyInput is the upsert payload for a notification policy.
type NotificationPolicyInput struct {
	ScopeType      string                 `json:"scope_type" binding:"required"`
	ScopeID        string                 `json:"scope_id,omitempty"`
	Event          string                 `json:"event" binding:"required"`
	Enabled        bool                   `json:"enabled"`
	ChannelIDs     []string               `json:"channel_ids"`
	Audience       NotificationAudience   `json:"audience"`
	LookaheadHours int                    `json:"lookahead_hours,omitempty"`
	IncludeOverdue bool                   `json:"include_overdue"`
	SendTimes      []string               `json:"send_times,omitempty"`
	QuietHours     NotificationQuietHours `json:"quiet_hours"`
	SortOrder      int                    `json:"sort_order,omitempty"`
}

// NotificationTarget supplies the business context used to resolve policy
// precedence and audience recipients.
type NotificationTarget struct {
	FamilyID   string
	TaskID     string
	GroupID    string
	CreatorID  string
	AssigneeID string
}

// NotificationEvents returns all supported policy event names.
func NotificationEvents() []string {
	return []string{
		NotificationEventTodoCreated,
		NotificationEventTodoCompleted,
		NotificationEventTodoSkipped,
		NotificationEventTodoInterrupted,
		NotificationEventTodoDueSoon,
		NotificationEventTodoOverdue,
		NotificationEventDigest,
	}
}

// IsValidNotificationEvent reports whether event is a known policy event.
func IsValidNotificationEvent(event string) bool {
	for _, candidate := range NotificationEvents() {
		if event == candidate {
			return true
		}
	}
	return false
}

// IsValidNotificationAudienceType reports whether audienceType is known.
func IsValidNotificationAudienceType(audienceType string) bool {
	switch audienceType {
	case NotificationAudienceFamily,
		NotificationAudienceGroup,
		NotificationAudienceCreator,
		NotificationAudienceAssignee,
		NotificationAudienceUsers:
		return true
	default:
		return false
	}
}

// ParseNotificationAudience decodes an audience JSON column into a value.
func ParseNotificationAudience(raw string) NotificationAudience {
	if raw == "" {
		return NotificationAudience{}
	}
	var audience NotificationAudience
	if err := json.Unmarshal([]byte(raw), &audience); err != nil {
		return NotificationAudience{}
	}
	return audience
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

// NotificationPolicyFromModel converts a persistence model to the API DTO.
func NotificationPolicyFromModel(m *model.NotificationPolicyModel) *NotificationPolicy {
	if m == nil {
		return nil
	}
	channelIDs := ParseJSONStringSlice(m.ChannelIDs)
	if channelIDs == nil {
		channelIDs = []string{}
	}
	sendTimes := ParseJSONStringSlice(m.SendTimes)
	if sendTimes == nil {
		sendTimes = []string{}
	}
	return &NotificationPolicy{
		ID:             m.ID,
		FamilyID:       m.FamilyID,
		ScopeType:      m.ScopeType,
		ScopeID:        m.ScopeID,
		Event:          m.Event,
		Enabled:        m.Enabled,
		ChannelIDs:     channelIDs,
		Audience:       ParseNotificationAudience(m.Audience),
		LookaheadHours: m.LookaheadHours,
		IncludeOverdue: m.IncludeOverdue,
		SendTimes:      sendTimes,
		QuietHours:     ParseNotificationQuietHours(m.QuietHours),
		SortOrder:      m.SortOrder,
		CreatedAt:      m.CreatedAt,
		UpdatedAt:      m.UpdatedAt,
	}
}
