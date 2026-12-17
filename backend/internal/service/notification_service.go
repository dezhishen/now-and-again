package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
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

// NotificationService owns notification channel instances, notification
// settings, and the independent delivery pipeline. It depends only on the
// notification.Channel plugin interface, never on concrete channel types.
type NotificationService struct {
	repo       *repository.NotificationRepo
	taskRepo   *repository.TaskRepo
	familyRepo *repository.FamilyRepo
}

func NewNotificationService(repo *repository.NotificationRepo, taskRepo *repository.TaskRepo, familyRepo *repository.FamilyRepo) *NotificationService {
	return &NotificationService{repo: repo, taskRepo: taskRepo, familyRepo: familyRepo}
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

// ListChannels lists the active family's channel instances (owner/admin only).
func (s *NotificationService) ListChannels(ctx context.Context) ([]types.NotificationChannel, error) {
	familyID, err := s.requireManager(ctx, "only owner/admin can view notification channels")
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.ListChannels(familyID)
	if err != nil {
		return nil, err
	}
	result := make([]types.NotificationChannel, 0, len(rows))
	for i := range rows {
		result = append(result, *types.NotificationChannelFromModel(&rows[i]))
	}
	return result, nil
}

// CreateChannel validates the plugin config and persists a channel instance.
func (s *NotificationService) CreateChannel(ctx context.Context, input types.NotificationChannelInput) (*types.NotificationChannel, error) {
	familyID, err := s.requireManager(ctx, "only owner/admin can manage notification channels")
	if err != nil {
		return nil, err
	}
	row, err := s.buildChannelRow(familyID, input)
	if err != nil {
		return nil, err
	}
	if err := s.repo.CreateChannel(row); err != nil {
		return nil, err
	}
	return types.NotificationChannelFromModel(row), nil
}

// UpdateChannel updates a channel instance belonging to the active family.
func (s *NotificationService) UpdateChannel(ctx context.Context, channelID string, input types.NotificationChannelInput) (*types.NotificationChannel, error) {
	familyID, err := s.requireManager(ctx, "only owner/admin can manage notification channels")
	if err != nil {
		return nil, err
	}
	existing, err := s.repo.FindChannel(familyID, channelID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperr.NotFound("notification channel not found")
		}
		return nil, err
	}
	updated, err := s.buildChannelRow(familyID, input)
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
	reloaded, err := s.repo.FindChannel(familyID, channelID)
	if err != nil {
		return nil, err
	}
	return types.NotificationChannelFromModel(reloaded), nil
}

// DeleteChannel removes a channel instance belonging to the active family.
func (s *NotificationService) DeleteChannel(ctx context.Context, channelID string) error {
	familyID, err := s.requireManager(ctx, "only owner/admin can manage notification channels")
	if err != nil {
		return err
	}
	if _, err := s.repo.FindChannel(familyID, channelID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.NotFound("notification channel not found")
		}
		return err
	}
	if err := s.repo.DeleteChannel(familyID, channelID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.NotFound("notification channel not found")
		}
		return err
	}
	return nil
}

// TestChannel sends a test notification directly through the channel's plugin.
func (s *NotificationService) TestChannel(ctx context.Context, channelID string, input types.NotificationChannelTestRequest) (*types.NotificationSendResult, error) {
	familyID, err := s.requireManager(ctx, "only owner/admin can test notification channels")
	if err != nil {
		return nil, err
	}
	row, err := s.repo.FindChannel(familyID, channelID)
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

// GetFamilySetting returns the family-global setting; an absent row yields a
// disabled default.
func (s *NotificationService) GetFamilySetting(ctx context.Context) (*types.NotificationSetting, error) {
	familyID, err := activeFamilyID(ctx)
	if err != nil {
		return nil, err
	}
	row, err := s.repo.FindSetting(familyID, nil)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return &types.NotificationSetting{
				FamilyID:   familyID,
				Enabled:    false,
				ChannelIDs: []string{},
			}, nil
		}
		return nil, err
	}
	return types.NotificationSettingFromModel(row), nil
}

// PutFamilySetting saves the family-global setting (owner/admin only).
func (s *NotificationService) PutFamilySetting(ctx context.Context, input types.NotificationSettingInput) (*types.NotificationSetting, error) {
	familyID, err := s.requireManager(ctx, "only owner/admin can manage notification settings")
	if err != nil {
		return nil, err
	}
	channelIDs, err := s.normalizeChannelIDs(familyID, input.ChannelIDs)
	if err != nil {
		return nil, err
	}
	row, err := s.repo.UpsertSetting(familyID, nil, input.Enabled, channelIDs)
	if err != nil {
		return nil, err
	}
	return types.NotificationSettingFromModel(row), nil
}

// GetTaskSetting returns the task-level override, or nil when absent.
func (s *NotificationService) GetTaskSetting(ctx context.Context, taskID uuid.UUID) (*types.NotificationSetting, error) {
	task, err := s.findTaskForFamily(ctx, taskID)
	if err != nil {
		return nil, err
	}
	row, err := s.repo.FindSetting(task.FamilyID, &task.ID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return types.NotificationSettingFromModel(row), nil
}

// PutTaskSetting saves a task-level override for a task in the active family.
func (s *NotificationService) PutTaskSetting(ctx context.Context, taskID uuid.UUID, input types.NotificationSettingInput) (*types.NotificationSetting, error) {
	task, err := s.findTaskForFamily(ctx, taskID)
	if err != nil {
		return nil, err
	}
	channelIDs, err := s.normalizeChannelIDs(task.FamilyID, input.ChannelIDs)
	if err != nil {
		return nil, err
	}
	row, err := s.repo.UpsertSetting(task.FamilyID, &task.ID, input.Enabled, channelIDs)
	if err != nil {
		return nil, err
	}
	return types.NotificationSettingFromModel(row), nil
}

// ResolveEffectiveSetting resolves the task level setting first, falling back
// to the family-global setting. A task setting overrides global even when it is
// disabled. Returns nil when neither exists.
func (s *NotificationService) ResolveEffectiveSetting(familyID, taskID string) (*types.NotificationSetting, error) {
	if taskID != "" {
		row, err := s.repo.FindSetting(familyID, &taskID)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		if err == nil {
			return types.NotificationSettingFromModel(row), nil
		}
	}
	row, err := s.repo.FindSetting(familyID, nil)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return types.NotificationSettingFromModel(row), nil
}

// Send resolves the effective setting and delivers the message to each
// configured channel. Per-channel failures are reported in the results and
// aggregated into the returned error, while other channels still run.
func (s *NotificationService) Send(ctx context.Context, familyID, taskID string, message notification.Message) ([]types.NotificationSendResult, error) {
	setting, err := s.ResolveEffectiveSetting(familyID, taskID)
	if err != nil {
		return nil, err
	}
	if setting == nil || !setting.Enabled {
		return []types.NotificationSendResult{}, nil
	}
	results := make([]types.NotificationSendResult, 0, len(setting.ChannelIDs))
	var failures []string
	for _, channelID := range setting.ChannelIDs {
		result := types.NotificationSendResult{ChannelID: channelID}
		row, err := s.repo.FindChannel(familyID, channelID)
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

// ─── Internal helpers ────────────────────────────────────────────

func (s *NotificationService) requireManager(ctx context.Context, forbiddenMessage string) (string, error) {
	familyID, err := activeFamilyID(ctx)
	if err != nil {
		return "", err
	}
	userID := requestctx.UserID(ctx)
	if userID == "" {
		return "", apperr.Unauthorized("authentication required")
	}
	member, err := s.familyRepo.FindMember(familyID, userID)
	if err != nil || member == nil || !roleCanManage(member.Role) {
		return "", apperr.Forbidden(forbiddenMessage)
	}
	return familyID, nil
}

func (s *NotificationService) findTaskForFamily(ctx context.Context, taskID uuid.UUID) (*repository.TaskModel, error) {
	task, err := s.taskRepo.FindTaskByID(taskID.String())
	if err != nil || task == nil {
		return nil, apperr.NotFound("task not found")
	}
	if err := requireActiveFamily(ctx, task.FamilyID); err != nil {
		return nil, err
	}
	return task, nil
}

func (s *NotificationService) buildChannelRow(familyID string, input types.NotificationChannelInput) (*repository.NotificationChannelModel, error) {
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
		FamilyID:  familyID,
		Name:      name,
		Channel:   plugin.Name(),
		Enabled:   input.Enabled,
		Config:    string(encoded),
		SortOrder: input.SortOrder,
	}, nil
}

func (s *NotificationService) normalizeChannelIDs(familyID string, raw []string) ([]string, error) {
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
		row, err := s.repo.FindChannel(familyID, id)
		if err != nil || row == nil || row.FamilyID != familyID {
			return nil, apperr.Validation(fmt.Sprintf("notification channel not found: %s", id))
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result, nil
}
