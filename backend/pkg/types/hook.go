package types

import "encoding/json"

// HookConfig configures one hook attached to a task.
type HookConfig struct {
	Name   string         `json:"name"`
	Events []string       `json:"events,omitempty"` // empty means all events supported by the hook
	Runner string         `json:"runner,omitempty"` // optional override: sync / async
	Config map[string]any `json:"config,omitempty"`
}

// ParseHookConfigs decodes the JSON column stored on tasks. Invalid/empty data
// produces no hooks.
func ParseHookConfigs(raw string) []HookConfig {
	if raw == "" {
		return nil
	}
	var configs []HookConfig
	if err := json.Unmarshal([]byte(raw), &configs); err != nil {
		return nil
	}
	return configs
}

// MarshalHookConfigs encodes hook configs for the tasks.hooks JSON column.
func MarshalHookConfigs(configs []HookConfig) (string, error) {
	if len(configs) == 0 {
		return "", nil
	}
	data, err := json.Marshal(configs)
	if err != nil {
		return "", err
	}
	return string(data), nil
}
