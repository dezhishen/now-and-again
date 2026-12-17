package types

// HookConfig is one runtime hook invocation resolved from persistent
// configuration (for Webhook, rows from the webhooks table).
type HookConfig struct {
	// Name is the registered handler name, e.g. "webhook".
	Name string `json:"name"`
	// Label is the optional instance name used in hook_logs to distinguish
	// multiple invocations of the same handler.
	Label  string         `json:"label,omitempty"`
	Events []string       `json:"events,omitempty"` // empty means all events supported by the hook
	Runner string         `json:"runner,omitempty"` // optional override: sync / async
	Config map[string]any `json:"config,omitempty"`
}
