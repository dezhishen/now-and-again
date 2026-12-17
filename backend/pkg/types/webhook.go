package types

import (
	"encoding/json"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/model"
)

// Webhook is a persisted webhook configuration. TaskID is nil for a
// family-level global webhook and non-nil for a task-level webhook.
type Webhook struct {
	ID              string            `json:"id"`
	FamilyID        string            `json:"family_id"`
	TaskID          *string           `json:"task_id,omitempty"`
	Name            string            `json:"name"`
	Enabled         bool              `json:"enabled"`
	URL             string            `json:"url"`
	Method          string            `json:"method"`
	Headers         map[string]string `json:"headers,omitempty"`
	TimeoutSeconds  int               `json:"timeout_seconds"`
	Events          []string          `json:"events,omitempty"`
	ExcludedTaskIDs []string          `json:"excluded_task_ids,omitempty"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
}

// WebhookInput is the replaceable configuration payload for a webhook.
type WebhookInput struct {
	Name            string            `json:"name"`
	Enabled         bool              `json:"enabled"`
	URL             string            `json:"url"`
	Method          string            `json:"method"`
	Headers         map[string]string `json:"headers,omitempty"`
	TimeoutSeconds  int               `json:"timeout_seconds"`
	Events          []string          `json:"events,omitempty"`
	ExcludedTaskIDs []string          `json:"excluded_task_ids,omitempty"`
}

// ReplaceWebhooksRequest is the body of PUT /family-webhooks and
// PUT /tasks/:task_id/webhooks.
type ReplaceWebhooksRequest struct {
	Webhooks []WebhookInput `json:"webhooks"`
}

// ParseJSONStringSlice decodes a JSON string array column; invalid/empty data
// yields nil.
func ParseJSONStringSlice(raw string) []string {
	if raw == "" {
		return nil
	}
	var values []string
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return nil
	}
	return values
}

// ParseJSONStringMap decodes a JSON object with string values; invalid/empty
// data yields nil.
func ParseJSONStringMap(raw string) map[string]string {
	if raw == "" {
		return nil
	}
	var values map[string]string
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return nil
	}
	return values
}

// WebhookFromModel converts a persistence model to the API DTO.
func WebhookFromModel(m *model.WebhookModel) *Webhook {
	if m == nil {
		return nil
	}
	var taskID *string
	if m.TaskID != nil {
		v := *m.TaskID
		taskID = &v
	}
	return &Webhook{
		ID:              m.ID,
		FamilyID:        m.FamilyID,
		TaskID:          taskID,
		Name:            m.Name,
		Enabled:         m.Enabled,
		URL:             m.URL,
		Method:          m.Method,
		Headers:         ParseJSONStringMap(m.Headers),
		TimeoutSeconds:  m.TimeoutSeconds,
		Events:          ParseJSONStringSlice(m.Events),
		ExcludedTaskIDs: ParseJSONStringSlice(m.ExcludedTaskIDs),
		CreatedAt:       m.CreatedAt,
		UpdatedAt:       m.UpdatedAt,
	}
}
