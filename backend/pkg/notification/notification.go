// Package notification defines the pluggable notification channel framework.
// Channel implementations register themselves during init(); the core service
// only depends on the Channel interface and never on concrete channel types.
package notification

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// ConfigOption is a selectable option for a channel configuration field.
type ConfigOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// ConfigField describes one configuration field declared by a channel plugin.
type ConfigField struct {
	Key         string         `json:"key"`
	Label       string         `json:"label"`
	Type        string         `json:"type"`
	Required    bool           `json:"required,omitempty"`
	Default     string         `json:"default,omitempty"`
	Placeholder string         `json:"placeholder,omitempty"`
	Description string         `json:"description,omitempty"`
	Options     []ConfigOption `json:"options,omitempty"`
}

// ChannelDescriptor is the public metadata of a registered channel plugin.
type ChannelDescriptor struct {
	Name         string        `json:"name"`
	DisplayName  string        `json:"display_name"`
	Description  string        `json:"description,omitempty"`
	ConfigSchema []ConfigField `json:"config_schema"`
}

// Descriptor is kept as an alias for callers that use the shorter name.
type Descriptor = ChannelDescriptor

// Recipient is a resolved notification target. Channels pick the contact
// field they understand (for example email uses Email).
type Recipient struct {
	UserID      string `json:"user_id"`
	DisplayName string `json:"display_name,omitempty"`
	Email       string `json:"email,omitempty"`
	Phone       string `json:"phone,omitempty"`
}

// Message is the channel-agnostic notification payload.
type Message struct {
	Title      string      `json:"title"`
	Content    string      `json:"content"`
	Recipients []Recipient `json:"recipients,omitempty"`
}

// Channel is implemented by notification channel plugins.
type Channel interface {
	Name() string
	DisplayName() string
	Description() string
	ConfigSchema() []ConfigField
	ValidateConfig(config map[string]any) error
	Send(ctx context.Context, message Message, config map[string]any) error
}

// Registry stores channel plugins by name.
type Registry struct {
	mu       sync.RWMutex
	channels map[string]Channel
}

// NewRegistry creates an empty channel registry.
func NewRegistry() *Registry {
	return &Registry{channels: make(map[string]Channel)}
}

// Register adds a channel plugin. Duplicate, empty, or nil registrations panic
// because they indicate a programming error in a plugin's init().
func (r *Registry) Register(channel Channel) {
	if channel == nil {
		panic("notification: cannot register nil channel")
	}
	name := strings.TrimSpace(channel.Name())
	if name == "" {
		panic("notification: channel name must not be empty")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.channels == nil {
		r.channels = make(map[string]Channel)
	}
	if _, exists := r.channels[name]; exists {
		panic(fmt.Sprintf("notification: channel %q already registered", name))
	}
	r.channels[name] = channel
}

// Get returns the channel plugin with the given name, or nil if absent.
func (r *Registry) Get(name string) Channel {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.channels[name]
}

// All returns registered channel plugins sorted by Name.
func (r *Registry) All() []Channel {
	r.mu.RLock()
	channels := make([]Channel, 0, len(r.channels))
	for _, channel := range r.channels {
		channels = append(channels, channel)
	}
	r.mu.RUnlock()
	sort.Slice(channels, func(i, j int) bool {
		return channels[i].Name() < channels[j].Name()
	})
	return channels
}

// Descriptors returns plugin descriptors sorted by Name.
func (r *Registry) Descriptors() []ChannelDescriptor {
	channels := r.All()
	descriptors := make([]ChannelDescriptor, 0, len(channels))
	for _, channel := range channels {
		descriptors = append(descriptors, ChannelDescriptor{
			Name:         channel.Name(),
			DisplayName:  channel.DisplayName(),
			Description:  channel.Description(),
			ConfigSchema: channel.ConfigSchema(),
		})
	}
	return descriptors
}

var defaultRegistry = NewRegistry()

// Register registers a channel in the process-global registry.
func Register(channel Channel) {
	defaultRegistry.Register(channel)
}

// Get looks up a channel in the process-global registry.
func Get(name string) Channel {
	return defaultRegistry.Get(name)
}

// All returns all channels registered in the process-global registry.
func All() []Channel {
	return defaultRegistry.All()
}

// Descriptors returns descriptors from the process-global registry.
func Descriptors() []ChannelDescriptor {
	return defaultRegistry.Descriptors()
}
