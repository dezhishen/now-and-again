package types

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// NotificationEventKeys returns all configurable notification event keys in
// display order.
func NotificationEventKeys() []string {
	return []string{
		NotificationEventFamilyJoinRequest,
		NotificationEventFamilyJoinResult,
		NotificationEventGroupJoinRequest,
		NotificationEventGroupJoinResult,
		NotificationEventChainNextTodo,
		NotificationEventTodoDueSoon,
		NotificationEventTodoOverdue,
		NotificationEventDailyDigest,
	}
}

// IsNotificationEvent reports whether event is a known notification event.
func IsNotificationEvent(event string) bool {
	for _, key := range NotificationEventKeys() {
		if key == event {
			return true
		}
	}
	return false
}

// NotificationEventSetting is one user's independent configuration for a
// notification event: its own switch, channel selection, optional quiet-hours
// override, and event-specific options.
type NotificationEventSetting struct {
	Event      string                  `json:"event"`
	Enabled    bool                    `json:"enabled"`
	ChannelIDs []string                `json:"channel_ids"`
	QuietHours *NotificationQuietHours `json:"quiet_hours,omitempty"`
	Options    map[string]any          `json:"options"`
}

// NotificationEventSettingInput is the save payload for an event setting.
type NotificationEventSettingInput struct {
	Event      string                  `json:"event"`
	Enabled    bool                    `json:"enabled"`
	ChannelIDs []string                `json:"channel_ids"`
	QuietHours *NotificationQuietHours `json:"quiet_hours,omitempty"`
	Options    map[string]any          `json:"options,omitempty"`
}

// NotificationEventDefinition describes the configurable options supported by
// one notification event. The frontend renders these fields dynamically.
type NotificationEventDefinition struct {
	Event    string                    `json:"event"`
	Options  []NotificationConfigField `json:"options"`
	Defaults map[string]any            `json:"defaults"`
}

// NotificationEventCatalog combines event definitions with the current user's
// saved/default event settings.
type NotificationEventCatalog struct {
	Definitions []NotificationEventDefinition `json:"definitions"`
	Settings    []NotificationEventSetting    `json:"settings"`
}

func numberField(key, label, description string, defaultValue, min, max float64) NotificationConfigField {
	return NotificationConfigField{
		Key:         key,
		Label:       label,
		Type:        "number",
		Default:     strconv.FormatFloat(defaultValue, 'f', -1, 64),
		Description: description,
		Min:         strconv.FormatFloat(min, 'f', -1, 64),
		Max:         strconv.FormatFloat(max, 'f', -1, 64),
		Step:        "1",
	}
}

func checkboxField(key, label, description string, defaultValue bool) NotificationConfigField {
	value := "false"
	if defaultValue {
		value = "true"
	}
	return NotificationConfigField{
		Key:         key,
		Label:       label,
		Type:        "checkbox",
		Default:     value,
		Description: description,
	}
}

func textField(key, label, description, defaultValue, placeholder string) NotificationConfigField {
	return NotificationConfigField{
		Key:         key,
		Label:       label,
		Type:        "text",
		Default:     defaultValue,
		Placeholder: placeholder,
		Description: description,
	}
}

func notificationEventOptionFields(event string) ([]NotificationConfigField, bool) {
	var fields []NotificationConfigField
	switch event {
	case NotificationEventFamilyJoinRequest, NotificationEventFamilyJoinResult,
		NotificationEventGroupJoinRequest, NotificationEventGroupJoinResult,
		NotificationEventChainNextTodo:
		fields = []NotificationConfigField{}
	case NotificationEventTodoDueSoon:
		fields = []NotificationConfigField{
			numberField("lead_minutes", "临期提前时间（分钟）", "距离截止时间不足该值时发送临期提醒", DefaultReminderLeadMinutes, MinReminderLeadMinutes, MaxReminderLeadMinutes),
		}
	case NotificationEventTodoOverdue:
		fields = []NotificationConfigField{
			numberField("repeat_interval_minutes", "重复提醒间隔（分钟）", "0 表示仅逾期时提醒一次；大于 0 时按间隔重复提醒", 0, 0, MaxReminderLeadMinutes),
			numberField("max_repeats", "最多重复次数", "达到次数后停止重复；间隔为 0 时不生效", 3, 0, 100),
		}
	case NotificationEventDailyDigest:
		fields = []NotificationConfigField{
			textField("send_times", "每日发送时间", "多个时间用逗号分隔，例如 09:00, 18:30；按个人资料时区发送", DefaultDigestTime, "09:00, 18:30"),
			checkboxField("include_overdue", "包含已逾期待办", "摘要中列出已经逾期的待办", true),
			checkboxField("include_undated", "包含无截止时间待办", "摘要中列出尚未设置截止时间的待办", true),
			numberField("max_items", "摘要最多条目数", "摘要正文最多列出的待办数量", DefaultDigestMaxItems, 1, MaxDigestMaxItems),
		}
	default:
		return nil, false
	}
	return fields, true
}

// NotificationEventDefinitionByKey returns the option schema/defaults for one
// event.
func NotificationEventDefinitionByKey(event string) (NotificationEventDefinition, bool) {
	fields, ok := notificationEventOptionFields(event)
	if !ok {
		return NotificationEventDefinition{}, false
	}
	return NotificationEventDefinition{
		Event:    event,
		Options:  fields,
		Defaults: DefaultNotificationEventOptions(event),
	}, true
}

// NotificationEventDefinitions returns all event option definitions.
func NotificationEventDefinitions() []NotificationEventDefinition {
	keys := NotificationEventKeys()
	result := make([]NotificationEventDefinition, 0, len(keys))
	for _, key := range keys {
		if definition, ok := NotificationEventDefinitionByKey(key); ok {
			result = append(result, definition)
		}
	}
	return result
}

// DefaultNotificationEventOptions returns fully populated default options for
// an event.
func DefaultNotificationEventOptions(event string) map[string]any {
	options := map[string]any{}
	fields, ok := notificationEventOptionFields(event)
	if !ok {
		return options
	}
	for _, field := range fields {
		switch field.Type {
		case "checkbox":
			options[field.Key] = field.Default == "true"
		case "number":
			value, _ := strconv.Atoi(field.Default)
			options[field.Key] = value
		default:
			options[field.Key] = field.Default
		}
	}
	return options
}

// NormalizeNotificationEventOptions validates supplied event options, fills
// defaults, and rejects unknown keys.
func NormalizeNotificationEventOptions(event string, input map[string]any) (map[string]any, error) {
	definition, ok := NotificationEventDefinitionByKey(event)
	if !ok {
		return nil, fmt.Errorf("unknown notification event: %s", event)
	}
	result := DefaultNotificationEventOptions(event)
	fields := make(map[string]NotificationConfigField, len(definition.Options))
	for _, field := range definition.Options {
		fields[field.Key] = field
	}
	for key, raw := range input {
		field, exists := fields[key]
		if !exists {
			return nil, fmt.Errorf("unknown option for %s: %s", event, key)
		}
		switch field.Type {
		case "checkbox":
			value, ok := raw.(bool)
			if !ok {
				return nil, fmt.Errorf("%s.%s must be boolean", event, key)
			}
			result[key] = value
		case "number":
			number, ok := toFloat64(raw)
			if !ok || math.IsNaN(number) || math.IsInf(number, 0) {
				return nil, fmt.Errorf("%s.%s must be a number", event, key)
			}
			minValue, _ := strconv.ParseFloat(field.Min, 64)
			maxValue, _ := strconv.ParseFloat(field.Max, 64)
			if number < minValue || number > maxValue {
				return nil, fmt.Errorf("%s.%s must be between %s and %s", event, key, field.Min, field.Max)
			}
			if number != math.Trunc(number) {
				return nil, fmt.Errorf("%s.%s must be an integer", event, key)
			}
			result[key] = int(number)
		case "text":
			value, ok := raw.(string)
			if !ok {
				return nil, fmt.Errorf("%s.%s must be a string", event, key)
			}
			value = strings.TrimSpace(value)
			if key == "send_times" {
				times, err := NormalizeNotificationSendTimes(value)
				if err != nil {
					return nil, err
				}
				result[key] = strings.Join(times, ", ")
				continue
			}
			result[key] = value
		}
	}
	return result, nil
}

func toFloat64(raw any) (float64, bool) {
	switch value := raw.(type) {
	case int:
		return float64(value), true
	case int64:
		return float64(value), true
	case float64:
		return value, true
	case float32:
		return float64(value), true
	case json.Number:
		parsed, err := value.Float64()
		return parsed, err == nil
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

// NormalizeNotificationSendTimes parses, validates, deduplicates, and sorts a
// comma/semicolon/whitespace separated list of HH:MM times.
func NormalizeNotificationSendTimes(raw string) ([]string, error) {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '，' || r == '；' || r == ' ' || r == '\t' || r == '\n'
	})
	if len(parts) == 0 {
		return nil, fmt.Errorf("send_times must contain at least one HH:MM time")
	}
	seen := map[string]bool{}
	values := make([]string, 0, len(parts))
	for _, part := range parts {
		value := strings.TrimSpace(part)
		if len(value) != 5 || value[2] != ':' {
			return nil, fmt.Errorf("send_times must use HH:MM format: %s", value)
		}
		hour, errHour := strconv.Atoi(value[:2])
		minute, errMinute := strconv.Atoi(value[3:])
		if errHour != nil || errMinute != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
			return nil, fmt.Errorf("send_times must use HH:MM format: %s", value)
		}
		if seen[value] {
			continue
		}
		seen[value] = true
		values = append(values, value)
	}
	for i := 0; i < len(values); i++ {
		for j := i + 1; j < len(values); j++ {
			if values[j] < values[i] {
				values[i], values[j] = values[j], values[i]
			}
		}
	}
	return values, nil
}

// ParseNotificationEventOptions decodes persisted options and fills defaults.
func ParseNotificationEventOptions(event, raw string) map[string]any {
	defaults := DefaultNotificationEventOptions(event)
	if raw == "" {
		return defaults
	}
	var values map[string]any
	if err := json.Unmarshal([]byte(raw), &values); err != nil {
		return defaults
	}
	normalized, err := NormalizeNotificationEventOptions(event, values)
	if err != nil {
		return defaults
	}
	return normalized
}

// NotificationEventOptionBool returns a boolean option with a fallback.
func NotificationEventOptionBool(options map[string]any, key string, fallback bool) bool {
	if value, ok := options[key].(bool); ok {
		return value
	}
	return fallback
}

// NotificationEventOptionInt returns a numeric option with a fallback.
func NotificationEventOptionInt(options map[string]any, key string, fallback int) int {
	value, ok := options[key]
	if !ok {
		return fallback
	}
	number, ok := toFloat64(value)
	if !ok {
		return fallback
	}
	return int(number)
}

// NotificationEventOptionString returns a string option with a fallback.
func NotificationEventOptionString(options map[string]any, key, fallback string) string {
	if value, ok := options[key].(string); ok && value != "" {
		return value
	}
	return fallback
}
