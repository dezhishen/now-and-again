package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/dezhishen/now-and-again/backend/internal/apperr"
	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/internal/requestctx"
	"github.com/dezhishen/now-and-again/backend/pkg/notification"
	_ "github.com/dezhishen/now-and-again/backend/pkg/notification/builtin"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

const (
	maxNotificationChannelNameLen = 128
	defaultNotificationTestTitle  = "测试通知"
	defaultNotificationTestBody   = "这是一条来自 Now & Again 的测试通知。"
)

// NotificationService owns user-scoped notification channel instances,
// personal notification settings (including quiet hours), and the independent
// delivery pipeline. It depends only on the notification.Channel plugin
// interface, never on concrete channel types.
type NotificationService struct {
	repo *repository.NotificationRepo
	now  func() time.Time
}

func NewNotificationService(repo *repository.NotificationRepo) *NotificationService {
	return &NotificationService{repo: repo, now: time.Now}
}

// ListChannelPlugins returns descriptors for all registered channel plugins.
func (s *NotificationService) ListChannelPlugins(_ context.Context) []types.NotificationChannelPlugin {
	descriptors := notification.Descriptors()
	result := make([]types.NotificationChannelPlugin, 0, len(descriptors))
	for _, descriptor := range descriptors {
		fields := make([]types.NotificationConfigField, 0, len(descriptor.ConfigSchema))
		for _, field := range descriptor.ConfigSchema {
			options := make([]types.NotificationConfigOption, 0, len(field.Options))
			for _, option := range field.Options {
				options = append(options, types.NotificationConfigOption{Label: option.Label, Value: option.Value})
			}
			fields = append(fields, types.NotificationConfigField{
				Key:         field.Key,
				Label:       field.Label,
				Type:        field.Type,
				Required:    field.Required,
				Default:     field.Default,
				Placeholder: field.Placeholder,
				Description: field.Description,
				Options:     options,
			})
		}
		result = append(result, types.NotificationChannelPlugin{
			Name:         descriptor.Name,
			DisplayName:  descriptor.DisplayName,
			Description:  descriptor.Description,
			ConfigSchema: fields,
		})
	}
	return result
}

// ListChannels lists the current user's channel instances.
func (s *NotificationService) ListChannels(ctx context.Context) ([]types.NotificationChannel, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.ListChannels(userID)
	if err != nil {
		return nil, err
	}
	result := make([]types.NotificationChannel, 0, len(rows))
	for i := range rows {
		result = append(result, *types.NotificationChannelFromModel(&rows[i]))
	}
	return result, nil
}

// CreateChannel validates the plugin config and persists a channel instance
// owned by the current user.
func (s *NotificationService) CreateChannel(ctx context.Context, input types.NotificationChannelInput) (*types.NotificationChannel, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	row, err := s.buildChannelRow(userID, input)
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreateChannel(row); err != nil {
		return nil, err
	}
	return types.NotificationChannelFromModel(row), nil
}

// UpdateChannel updates a channel instance owned by the current user.
func (s *NotificationService) UpdateChannel(ctx context.Context, channelID string, input types.NotificationChannelInput) (*types.NotificationChannel, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	existing, err := s.repo.FindChannel(userID, channelID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.NotFound("notification channel not found")
		}
		return nil, err
	}
	updated, err := s.buildChannelRow(userID, input)
	if err != nil {
		return nil, err
	}
	updated.ID = existing.ID
	updated.CreatedAt = existing.CreatedAt
	if err := s.repo.UpdateChannel(updated); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.NotFound("notification channel not found")
		}
		return nil, err
	}
	reloaded, err := s.repo.FindChannel(userID, channelID)
	if err != nil {
		return nil, err
	}
	return types.NotificationChannelFromModel(reloaded), nil
}

// DeleteChannel removes a channel instance owned by the current user.
func (s *NotificationService) DeleteChannel(ctx context.Context, channelID string) error {
	userID, err := currentUserID(ctx)
	if err != nil {
		return err
	}
	if _, err := s.repo.FindChannel(userID, channelID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.NotFound("notification channel not found")
		}
		return err
	}
	if err := s.repo.DeleteChannel(userID, channelID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.NotFound("notification channel not found")
		}
		return err
	}
	return nil
}

// TestChannel sends a test notification directly through the channel's plugin.
func (s *NotificationService) TestChannel(ctx context.Context, channelID string, input types.NotificationChannelTestRequest) (*types.NotificationSendResult, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	row, err := s.repo.FindChannel(userID, channelID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.NotFound("notification channel not found")
		}
		return nil, err
	}
	plugin := notification.Get(row.Channel)
	if plugin == nil {
		return nil, apperr.Validation(fmt.Sprintf("notification channel plugin not found: %s", row.Channel))
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = defaultNotificationTestTitle
	}
	content := input.Content
	if content == "" {
		content = defaultNotificationTestBody
	}
	message := notification.Message{Title: title, Content: content}
	config := types.ParseJSONAnyMap(row.Config)
	result := &types.NotificationSendResult{
		ChannelID:   row.ID,
		ChannelName: row.Name,
		Channel:     row.Channel,
		Success:     true,
	}
	if err := plugin.Send(ctx, message, config); err != nil {
		result.Success = false
		result.Error = err.Error()
	}
	return result, nil
}

// GetSetting returns the current user's global notification setting; an absent
// row yields a disabled default.
func (s *NotificationService) GetSetting(ctx context.Context) (*types.NotificationSetting, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	row, err := s.repo.FindSetting(userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &types.NotificationSetting{
				UserID:     userID,
				Enabled:    false,
				ChannelIDs: []string{},
				QuietHours: types.NotificationQuietHours{},
			}, nil
		}
		return nil, err
	}
	return types.NotificationSettingFromModel(row), nil
}

// PutSetting saves the current user's global notification setting.
func (s *NotificationService) PutSetting(ctx context.Context, input types.NotificationSettingInput) (*types.NotificationSetting, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	channelIDs, err := s.normalizeChannelIDs(userID, input.ChannelIDs)
	if err != nil {
		return nil, err
	}
	quietHours, err := validateQuietHours(input.QuietHours)
	if err != nil {
		return nil, err
	}
	encodedQuietHours, err := json.Marshal(quietHours)
	if err != nil {
		return nil, apperr.Validation(fmt.Sprintf("invalid quiet_hours: %v", err))
	}
	row, err := s.repo.UpsertSetting(userID, repository.NotificationSettingUpsert{
		Enabled:    input.Enabled,
		ChannelIDs: channelIDs,
		QuietHours: string(encodedQuietHours),
	})
	if err != nil {
		return nil, err
	}
	return types.NotificationSettingFromModel(row), nil
}

// GetEventSettings returns all event definitions plus the current user's
// independent event settings, filling defaults for unsaved events.
func (s *NotificationService) GetEventSettings(ctx context.Context) (*types.NotificationEventCatalog, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := s.resolveAllEventSettings(userID)
	if err != nil {
		return nil, err
	}
	result := make([]types.NotificationEventSetting, 0, len(settings))
	for _, event := range types.NotificationEventKeys() {
		if setting, ok := settings[event]; ok {
			result = append(result, *setting)
		}
	}
	return &types.NotificationEventCatalog{
		Definitions: types.NotificationEventDefinitions(),
		Settings:    result,
	}, nil
}

// PutEventSettings validates and saves independent per-event preferences.
func (s *NotificationService) PutEventSettings(ctx context.Context, inputs []types.NotificationEventSettingInput) ([]types.NotificationEventSetting, error) {
	userID, err := currentUserID(ctx)
	if err != nil {
		return nil, err
	}
	if len(inputs) == 0 {
		return nil, apperr.Validation("event settings must not be empty")
	}
	seen := make(map[string]bool, len(inputs))
	upserts := make([]repository.NotificationEventSettingUpsert, 0, len(inputs))
	for _, input := range inputs {
		event := strings.TrimSpace(input.Event)
		if !types.IsNotificationEvent(event) {
			return nil, apperr.Validation(fmt.Sprintf("unknown notification event: %s", event))
		}
		if seen[event] {
			return nil, apperr.Validation(fmt.Sprintf("duplicate notification event: %s", event))
		}
		seen[event] = true
		channelIDs, err := s.normalizeChannelIDs(userID, input.ChannelIDs)
		if err != nil {
			return nil, err
		}
		quietHoursJSON := ""
		if input.QuietHours != nil {
			quietHours, err := validateQuietHours(*input.QuietHours)
			if err != nil {
				return nil, err
			}
			encoded, err := json.Marshal(quietHours)
			if err != nil {
				return nil, apperr.Validation(fmt.Sprintf("invalid quiet_hours: %v", err))
			}
			quietHoursJSON = string(encoded)
		}
		options, err := types.NormalizeNotificationEventOptions(event, input.Options)
		if err != nil {
			return nil, apperr.Validation(err.Error())
		}
		encodedOptions, err := json.Marshal(options)
		if err != nil {
			return nil, apperr.Validation(fmt.Sprintf("invalid event options: %v", err))
		}
		upserts = append(upserts, repository.NotificationEventSettingUpsert{
			Event:      event,
			Enabled:    input.Enabled,
			ChannelIDs: channelIDs,
			QuietHours: quietHoursJSON,
			Options:    string(encodedOptions),
		})
	}
	if _, err := s.repo.ReplaceEventSettings(userID, upserts); err != nil {
		return nil, err
	}
	settings, err := s.resolveAllEventSettings(userID)
	if err != nil {
		return nil, err
	}
	result := make([]types.NotificationEventSetting, 0, len(inputs))
	for _, input := range inputs {
		if setting, ok := settings[input.Event]; ok {
			result = append(result, *setting)
		} else if setting, ok := settings[strings.TrimSpace(input.Event)]; ok {
			result = append(result, *setting)
		}
	}
	return result, nil
}

// ResolveEventSetting returns one user's event setting, or an enabled default
// when the event has not been customized yet.
func (s *NotificationService) ResolveEventSetting(userID, event string) (*types.NotificationEventSetting, error) {
	if !types.IsNotificationEvent(event) {
		return nil, nil
	}
	row, err := s.repo.FindEventSetting(userID, event)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &types.NotificationEventSetting{
				Event:      event,
				Enabled:    true,
				ChannelIDs: []string{},
				Options:    types.DefaultNotificationEventOptions(event),
			}, nil
		}
		return nil, err
	}
	return types.NotificationEventSettingFromModel(row), nil
}

func (s *NotificationService) resolveAllEventSettings(userID string) (map[string]*types.NotificationEventSetting, error) {
	result := make(map[string]*types.NotificationEventSetting, len(types.NotificationEventKeys()))
	for _, event := range types.NotificationEventKeys() {
		result[event] = &types.NotificationEventSetting{
			Event:      event,
			Enabled:    true,
			ChannelIDs: []string{},
			Options:    types.DefaultNotificationEventOptions(event),
		}
	}
	rows, err := s.repo.ListEventSettings(userID)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		setting := types.NotificationEventSettingFromModel(&rows[i])
		if setting != nil && types.IsNotificationEvent(setting.Event) {
			result[setting.Event] = setting
		}
	}
	return result, nil
}

// ResolveSetting returns a user's persisted setting, or nil when absent.
func (s *NotificationService) ResolveSetting(userID string) (*types.NotificationSetting, error) {
	row, err := s.repo.FindSetting(userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return types.NotificationSettingFromModel(row), nil
}

// Send delivers a message through the user's enabled personal channels.
// Disabled settings or active quiet hours silently skip delivery.
func (s *NotificationService) Send(ctx context.Context, userID string, message notification.Message) ([]types.NotificationSendResult, error) {
	setting, err := s.ResolveSetting(userID)
	if err != nil {
		return nil, err
	}
	return s.sendWithSetting(ctx, userID, setting, nil, message)
}

// SendEvent delivers an event-triggered message only when the user's global
// switch and the independent per-event switch are enabled. Per-event channels
// and quiet-hours override take precedence when configured.
func (s *NotificationService) SendEvent(ctx context.Context, userID, event string, message notification.Message) ([]types.NotificationSendResult, error) {
	setting, err := s.ResolveSetting(userID)
	if err != nil {
		return nil, err
	}
	if setting == nil || !setting.Enabled {
		return []types.NotificationSendResult{}, nil
	}
	eventSetting, err := s.ResolveEventSetting(userID, event)
	if err != nil {
		return nil, err
	}
	if eventSetting == nil || !eventSetting.Enabled {
		return []types.NotificationSendResult{}, nil
	}
	return s.sendWithSetting(ctx, userID, setting, eventSetting, message)
}

func (s *NotificationService) sendWithSetting(
	ctx context.Context,
	userID string,
	setting *types.NotificationSetting,
	eventSetting *types.NotificationEventSetting,
	message notification.Message,
) ([]types.NotificationSendResult, error) {
	if setting == nil || !setting.Enabled {
		return []types.NotificationSendResult{}, nil
	}
	quietHours := setting.QuietHours
	channelIDs := setting.ChannelIDs
	if eventSetting != nil {
		if eventSetting.QuietHours != nil {
			quietHours = *eventSetting.QuietHours
		}
		if len(eventSetting.ChannelIDs) > 0 {
			channelIDs = eventSetting.ChannelIDs
		}
	}
	if s.isQuietHours(quietHours, s.currentTime()) {
		return []types.NotificationSendResult{}, nil
	}
	return s.deliver(ctx, userID, channelIDs, message)
}

func (s *NotificationService) deliver(ctx context.Context, userID string, channelIDs []string, message notification.Message) ([]types.NotificationSendResult, error) {
	results := make([]types.NotificationSendResult, 0, len(channelIDs))
	var failures []string
	for _, channelID := range channelIDs {
		result := types.NotificationSendResult{ChannelID: channelID}
		row, err := s.repo.FindChannel(userID, channelID)
		if err != nil {
			result.Error = "notification channel not found"
			results = append(results, result)
			failures = append(failures, fmt.Sprintf("%s: %s", channelID, result.Error))
			continue
		}
		result.ChannelName = row.Name
		result.Channel = row.Channel
		if !row.Enabled {
			result.Error = "notification channel is disabled"
			results = append(results, result)
			failures = append(failures, fmt.Sprintf("%s: %s", row.Name, result.Error))
			continue
		}
		plugin := notification.Get(row.Channel)
		if plugin == nil {
			result.Error = fmt.Sprintf("notification channel plugin not found: %s", row.Channel)
			results = append(results, result)
			failures = append(failures, fmt.Sprintf("%s: %s", row.Name, result.Error))
			continue
		}
		config := types.ParseJSONAnyMap(row.Config)
		if err := plugin.Send(ctx, message, config); err != nil {
			result.Error = err.Error()
			results = append(results, result)
			failures = append(failures, fmt.Sprintf("%s: %s", row.Name, result.Error))
			continue
		}
		result.Success = true
		results = append(results, result)
	}
	if len(failures) > 0 {
		return results, fmt.Errorf("notification delivery failed: %s", strings.Join(failures, "; "))
	}
	return results, nil
}

// ─── Helpers ─────────────────────────────────────────────────────

func currentUserID(ctx context.Context) (string, error) {
	userID := requestctx.UserID(ctx)
	if userID == "" {
		return "", apperr.Unauthorized("authentication required")
	}
	return userID, nil
}

func (s *NotificationService) currentTime() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *NotificationService) isQuietHours(quietHours types.NotificationQuietHours, now time.Time) bool {
	if !quietHours.Enabled {
		return false
	}
	start, okStart := parseClockTime(strings.TrimSpace(quietHours.Start))
	end, okEnd := parseClockTime(strings.TrimSpace(quietHours.End))
	if !okStart || !okEnd || start == end {
		return false
	}
	timezone := strings.TrimSpace(quietHours.Timezone)
	if timezone == "" {
		timezone = "UTC"
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return false
	}
	local := now.In(location)
	current := local.Hour()*60 + local.Minute()
	if start < end {
		return current >= start && current < end
	}
	return current >= start || current < end
}

func validateQuietHours(input types.NotificationQuietHours) (types.NotificationQuietHours, error) {
	quietHours := types.NotificationQuietHours{
		Enabled:  input.Enabled,
		Start:    strings.TrimSpace(input.Start),
		End:      strings.TrimSpace(input.End),
		Timezone: strings.TrimSpace(input.Timezone),
	}
	if quietHours.Timezone != "" {
		if _, err := time.LoadLocation(quietHours.Timezone); err != nil {
			return types.NotificationQuietHours{}, apperr.Validation(fmt.Sprintf("invalid quiet_hours timezone: %s", quietHours.Timezone))
		}
	}
	if quietHours.Start != "" {
		if _, ok := parseClockTime(quietHours.Start); !ok {
			return types.NotificationQuietHours{}, apperr.Validation("quiet_hours.start must be HH:MM")
		}
	}
	if quietHours.End != "" {
		if _, ok := parseClockTime(quietHours.End); !ok {
			return types.NotificationQuietHours{}, apperr.Validation("quiet_hours.end must be HH:MM")
		}
	}
	if !quietHours.Enabled {
		return quietHours, nil
	}
	if quietHours.Start == "" || quietHours.End == "" {
		return types.NotificationQuietHours{}, apperr.Validation("quiet_hours start and end are required when enabled")
	}
	if quietHours.Start == quietHours.End {
		return types.NotificationQuietHours{}, apperr.Validation("quiet_hours start and end must differ")
	}
	return quietHours, nil
}

func parseClockTime(raw string) (int, bool) {
	if len(raw) != 5 || raw[2] != ':' {
		return 0, false
	}
	hour, errHour := strconv.Atoi(raw[:2])
	minute, errMinute := strconv.Atoi(raw[3:])
	if errHour != nil || errMinute != nil {
		return 0, false
	}
	if hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return 0, false
	}
	return hour*60 + minute, true
}

func (s *NotificationService) buildChannelRow(userID string, input types.NotificationChannelInput) (*repository.NotificationChannelModel, error) {
	channelType := strings.TrimSpace(input.Channel)
	if channelType == "" {
		return nil, apperr.Validation("channel is required")
	}
	plugin := notification.Get(channelType)
	if plugin == nil {
		return nil, apperr.Validation(fmt.Sprintf("unknown notification channel plugin: %s", channelType))
	}
	config := input.Config
	if config == nil {
		config = map[string]any{}
	}
	if err := plugin.ValidateConfig(config); err != nil {
		return nil, apperr.Validation(fmt.Sprintf("invalid channel config: %v", err))
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = strings.TrimSpace(plugin.DisplayName())
		if name == "" {
			name = plugin.Name()
		}
	}
	if len(name) > maxNotificationChannelNameLen {
		return nil, apperr.Validation(fmt.Sprintf("channel name must be at most %d characters", maxNotificationChannelNameLen))
	}
	encoded, err := json.Marshal(config)
	if err != nil {
		return nil, apperr.Validation(fmt.Sprintf("invalid channel config: %v", err))
	}
	return &repository.NotificationChannelModel{
		UserID:    userID,
		Name:      name,
		Channel:   plugin.Name(),
		Enabled:   input.Enabled,
		Config:    string(encoded),
		SortOrder: input.SortOrder,
	}, nil
}

func (s *NotificationService) normalizeChannelIDs(userID string, raw []string) ([]string, error) {
	result := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, value := range raw {
		id := strings.TrimSpace(value)
		if id == "" {
			return nil, apperr.Validation("channel_ids contains an empty id")
		}
		if _, exists := seen[id]; exists {
			continue
		}
		row, err := s.repo.FindChannel(userID, id)
		if err != nil || row == nil || row.UserID != userID {
			return nil, apperr.Validation(fmt.Sprintf("notification channel not found: %s", id))
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result, nil
}
