package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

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
	maxNotificationChannelNameLen    = 128
	defaultNotificationTestTitle     = "测试通知"
	defaultNotificationTestBody      = "这是一条来自 Now & Again 的测试通知。"
	defaultPolicyLookaheadHours      = 24
	minPolicyLookaheadHours          = 1
	maxPolicyLookaheadHours          = 168
	notificationPolicyManagerMessage = "only owner/admin can manage notification policies"
)

// NotificationService owns notification channel instances, notification
// settings, notification policies/audiences, and the independent delivery
// pipeline. It depends only on the notification.Channel plugin interface,
// never on concrete channel types.
type NotificationService struct {
	repo       *repository.NotificationRepo
	taskRepo   *repository.TaskRepo
	familyRepo *repository.FamilyRepo
	now        func() time.Time
}

func NewNotificationService(repo *repository.NotificationRepo, taskRepo *repository.TaskRepo, familyRepo *repository.FamilyRepo) *NotificationService {
	return &NotificationService{repo: repo, taskRepo: taskRepo, familyRepo: familyRepo, now: time.Now}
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

// DeleteTaskSetting removes a task-level override so the family default applies.
func (s *NotificationService) DeleteTaskSetting(ctx context.Context, taskID uuid.UUID) error {
	task, err := s.findTaskForFamily(ctx, taskID)
	if err != nil {
		return err
	}
	return s.repo.DeleteSetting(task.FamilyID, &task.ID)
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
	return s.deliver(ctx, familyID, setting.ChannelIDs, message)
}

func (s *NotificationService) deliver(ctx context.Context, familyID string, channelIDs []string, message notification.Message) ([]types.NotificationSendResult, error) {
	results := make([]types.NotificationSendResult, 0, len(channelIDs))
	var failures []string
	for _, channelID := range channelIDs {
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

// ─── Notification policies ───────────────────────────────────────

// ListPolicies lists policies for the active family (members can read).
func (s *NotificationService) ListPolicies(ctx context.Context) ([]types.NotificationPolicy, error) {
	familyID, err := activeFamilyID(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.ListPolicies(familyID)
	if err != nil {
		return nil, err
	}
	result := make([]types.NotificationPolicy, 0, len(rows))
	for i := range rows {
		result = append(result, *types.NotificationPolicyFromModel(&rows[i]))
	}
	return result, nil
}

// PutPolicy validates and upserts a policy keyed by family/scope/event.
// Family/group scopes require owner/admin; task scope follows task setting
// permissions (any active family member).
func (s *NotificationService) PutPolicy(ctx context.Context, input types.NotificationPolicyInput) (*types.NotificationPolicy, error) {
	scopeType := strings.TrimSpace(input.ScopeType)
	scopeID := strings.TrimSpace(input.ScopeID)
	event := strings.TrimSpace(input.Event)
	if !types.IsValidNotificationEvent(event) {
		return nil, apperr.Validation(fmt.Sprintf("invalid notification event: %s", event))
	}

	var familyID string
	switch scopeType {
	case types.NotificationScopeFamily:
		if scopeID != "" {
			return nil, apperr.Validation("scope_id must be empty for family scope")
		}
		fid, err := s.requireManager(ctx, notificationPolicyManagerMessage)
		if err != nil {
			return nil, err
		}
		familyID = fid
	case types.NotificationScopeGroup:
		fid, err := s.requireManager(ctx, notificationPolicyManagerMessage)
		if err != nil {
			return nil, err
		}
		if scopeID == "" {
			return nil, apperr.Validation("scope_id is required for group scope")
		}
		group, err := s.familyRepo.FindGroupByID(scopeID)
		if err != nil || group.FamilyID != fid {
			return nil, apperr.NotFound("group not found")
		}
		familyID = fid
	case types.NotificationScopeTask:
		fid, err := activeFamilyID(ctx)
		if err != nil {
			return nil, err
		}
		if scopeID == "" {
			return nil, apperr.Validation("scope_id is required for task scope")
		}
		task, err := s.taskRepo.FindTaskByID(scopeID)
		if err != nil || task.FamilyID != fid {
			return nil, apperr.NotFound("task not found")
		}
		familyID = fid
	default:
		return nil, apperr.Validation("scope_type must be family, group, or task")
	}

	channelIDs, err := s.normalizeChannelIDs(familyID, input.ChannelIDs)
	if err != nil {
		return nil, err
	}
	audience, err := s.validateAudience(familyID, input.Audience)
	if err != nil {
		return nil, err
	}
	quietHours, err := validateQuietHours(input.QuietHours)
	if err != nil {
		return nil, err
	}
	sendTimes, err := validateSendTimes(event, input.SendTimes)
	if err != nil {
		return nil, err
	}
	lookahead := input.LookaheadHours
	if lookahead == 0 {
		lookahead = defaultPolicyLookaheadHours
	}
	if lookahead < minPolicyLookaheadHours || lookahead > maxPolicyLookaheadHours {
		return nil, apperr.Validation(fmt.Sprintf("lookahead_hours must be between %d and %d", minPolicyLookaheadHours, maxPolicyLookaheadHours))
	}

	encodedChannels, err := encodeJSONList(channelIDs)
	if err != nil {
		return nil, err
	}
	encodedAudience, err := json.Marshal(audience)
	if err != nil {
		return nil, apperr.Validation(fmt.Sprintf("invalid audience: %v", err))
	}
	encodedSendTimes, err := encodeJSONList(sendTimes)
	if err != nil {
		return nil, err
	}
	encodedQuietHours, err := json.Marshal(quietHours)
	if err != nil {
		return nil, apperr.Validation(fmt.Sprintf("invalid quiet_hours: %v", err))
	}

	row := &repository.NotificationPolicyModel{
		FamilyID:       familyID,
		ScopeType:      scopeType,
		ScopeID:        scopeID,
		Event:          event,
		Enabled:        input.Enabled,
		ChannelIDs:     encodedChannels,
		Audience:       string(encodedAudience),
		LookaheadHours: lookahead,
		IncludeOverdue: input.IncludeOverdue,
		SendTimes:      encodedSendTimes,
		QuietHours:     string(encodedQuietHours),
		SortOrder:      input.SortOrder,
	}
	saved, err := s.repo.UpsertPolicy(row)
	if err != nil {
		return nil, err
	}
	return types.NotificationPolicyFromModel(saved), nil
}

// DeletePolicy removes one policy from the active family. Family/group scoped
// policies require owner/admin.
func (s *NotificationService) DeletePolicy(ctx context.Context, policyID string) error {
	familyID, err := activeFamilyID(ctx)
	if err != nil {
		return err
	}
	row, err := s.repo.FindPolicyByID(familyID, policyID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.NotFound("notification policy not found")
		}
		return err
	}
	if row.ScopeType == types.NotificationScopeFamily || row.ScopeType == types.NotificationScopeGroup {
		if _, err := s.requireManager(ctx, notificationPolicyManagerMessage); err != nil {
			return err
		}
	}
	if err := s.repo.DeletePolicy(familyID, policyID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return apperr.NotFound("notification policy not found")
		}
		return err
	}
	return nil
}

// ResolveEffectivePolicy resolves the most specific policy for an event using
// task > group > family precedence. A disabled policy is still returned so it
// can override less specific scopes. Returns nil when no policy matches.
func (s *NotificationService) ResolveEffectivePolicy(familyID, taskID, groupID, event string) (*types.NotificationPolicy, error) {
	if familyID == "" {
		return nil, apperr.Validation("family_id is required")
	}
	if !types.IsValidNotificationEvent(event) {
		return nil, apperr.Validation(fmt.Sprintf("invalid notification event: %s", event))
	}
	type policyScope struct {
		scopeType string
		scopeID   string
	}
	scopes := make([]policyScope, 0, 3)
	if taskID != "" {
		scopes = append(scopes, policyScope{scopeType: types.NotificationScopeTask, scopeID: taskID})
	}
	if groupID != "" {
		scopes = append(scopes, policyScope{scopeType: types.NotificationScopeGroup, scopeID: groupID})
	}
	scopes = append(scopes, policyScope{scopeType: types.NotificationScopeFamily, scopeID: ""})
	for _, scope := range scopes {
		row, err := s.repo.FindPolicy(familyID, scope.scopeType, scope.scopeID, event)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			return nil, err
		}
		return types.NotificationPolicyFromModel(row), nil
	}
	return nil, nil
}

// SendForEvent delivers a message for a notification event. When a policy
// matches it controls channels, audience, and quiet hours; when no policy
// exists the legacy settings-based Send path is used.
func (s *NotificationService) SendForEvent(ctx context.Context, event string, target types.NotificationTarget, message notification.Message) ([]types.NotificationSendResult, error) {
	if !types.IsValidNotificationEvent(event) {
		return nil, apperr.Validation(fmt.Sprintf("invalid notification event: %s", event))
	}
	if strings.TrimSpace(target.FamilyID) == "" {
		return nil, apperr.Validation("family_id is required")
	}
	policy, err := s.ResolveEffectivePolicy(target.FamilyID, target.TaskID, target.GroupID, event)
	if err != nil {
		return nil, err
	}
	if policy == nil {
		return s.Send(ctx, target.FamilyID, target.TaskID, message)
	}
	if !policy.Enabled {
		return []types.NotificationSendResult{}, nil
	}
	quiet, err := s.isQuietHours(target.FamilyID, policy.QuietHours, s.currentTime())
	if err != nil {
		return nil, err
	}
	if quiet {
		return []types.NotificationSendResult{}, nil
	}
	recipients, err := s.resolveAudience(target.FamilyID, policy.Audience, target)
	if err != nil {
		return nil, err
	}
	if len(recipients) == 0 {
		return []types.NotificationSendResult{}, nil
	}
	enriched := message
	enriched.Recipients = recipients
	return s.deliver(ctx, target.FamilyID, policy.ChannelIDs, enriched)
}

// ─── Policy helpers ──────────────────────────────────────────────

func (s *NotificationService) currentTime() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *NotificationService) validateAudience(familyID string, input types.NotificationAudience) (types.NotificationAudience, error) {
	audienceType := strings.TrimSpace(input.Type)
	if audienceType == "" {
		audienceType = types.NotificationAudienceFamily
	}
	if !types.IsValidNotificationAudienceType(audienceType) {
		return types.NotificationAudience{}, apperr.Validation(fmt.Sprintf("invalid audience type: %s", audienceType))
	}
	out := types.NotificationAudience{Type: audienceType}
	if audienceType != types.NotificationAudienceUsers {
		for _, raw := range input.UserIDs {
			if strings.TrimSpace(raw) != "" {
				return types.NotificationAudience{}, apperr.Validation("audience.user_ids is only supported for users audience")
			}
		}
		return out, nil
	}

	ids := make([]string, 0, len(input.UserIDs))
	seen := make(map[string]struct{}, len(input.UserIDs))
	for _, raw := range input.UserIDs {
		id := strings.TrimSpace(raw)
		if id == "" {
			return types.NotificationAudience{}, apperr.Validation("audience.user_ids contains an empty id")
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return types.NotificationAudience{}, apperr.Validation("audience.user_ids is required for users audience")
	}
	members, err := s.familyRepo.ListMembers(familyID)
	if err != nil {
		return types.NotificationAudience{}, err
	}
	active := make(map[string]struct{}, len(members))
	for i := range members {
		active[members[i].UserID] = struct{}{}
	}
	for _, id := range ids {
		if _, ok := active[id]; !ok {
			return types.NotificationAudience{}, apperr.Validation(fmt.Sprintf("audience user is not an active family member: %s", id))
		}
	}
	out.UserIDs = ids
	return out, nil
}

func (s *NotificationService) resolveAudience(familyID string, audience types.NotificationAudience, target types.NotificationTarget) ([]notification.Recipient, error) {
	audienceType := strings.TrimSpace(audience.Type)
	if audienceType == "" {
		audienceType = types.NotificationAudienceFamily
	}
	if !types.IsValidNotificationAudienceType(audienceType) {
		return nil, apperr.Validation(fmt.Sprintf("invalid audience type: %s", audienceType))
	}
	members, err := s.familyRepo.ListMembers(familyID)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]repository.FamilyMemberModel, len(members))
	for i := range members {
		byID[members[i].UserID] = members[i]
	}
	recipients := make([]notification.Recipient, 0, len(members))
	seen := make(map[string]struct{}, len(members))
	addUser := func(userID string) bool {
		userID = strings.TrimSpace(userID)
		if userID == "" {
			return false
		}
		member, ok := byID[userID]
		if !ok {
			return false
		}
		if _, duplicate := seen[userID]; duplicate {
			return true
		}
		seen[userID] = struct{}{}
		recipients = append(recipients, notification.Recipient{
			UserID:      member.UserID,
			DisplayName: member.User.DisplayName,
			Email:       member.User.Email,
			Phone:       member.User.Phone,
		})
		return true
	}

	switch audienceType {
	case types.NotificationAudienceFamily:
		for i := range members {
			addUser(members[i].UserID)
		}
	case types.NotificationAudienceGroup:
		groupID := strings.TrimSpace(target.GroupID)
		if groupID == "" {
			return recipients, nil
		}
		group, err := s.familyRepo.FindGroupByID(groupID)
		if err != nil || group.FamilyID != familyID {
			return recipients, nil
		}
		groupMembers, err := s.familyRepo.ListGroupMembers(groupID)
		if err != nil {
			return nil, err
		}
		for i := range groupMembers {
			addUser(groupMembers[i].UserID)
		}
	case types.NotificationAudienceCreator:
		addUser(target.CreatorID)
	case types.NotificationAudienceAssignee:
		if !addUser(target.AssigneeID) {
			addUser(target.CreatorID)
		}
	case types.NotificationAudienceUsers:
		for _, userID := range audience.UserIDs {
			addUser(userID)
		}
	}
	return recipients, nil
}

func (s *NotificationService) isQuietHours(familyID string, quietHours types.NotificationQuietHours, now time.Time) (bool, error) {
	if !quietHours.Enabled {
		return false, nil
	}
	start, okStart := parseClockTime(strings.TrimSpace(quietHours.Start))
	end, okEnd := parseClockTime(strings.TrimSpace(quietHours.End))
	if !okStart || !okEnd || start == end {
		return false, apperr.Validation("invalid quiet_hours configuration")
	}
	timezone := strings.TrimSpace(quietHours.Timezone)
	if timezone == "" {
		family, err := s.familyRepo.FindFamilyByID(familyID)
		if err != nil {
			return false, err
		}
		timezone = strings.TrimSpace(family.Timezone)
	}
	if timezone == "" {
		timezone = "UTC"
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return false, apperr.Validation(fmt.Sprintf("invalid quiet_hours timezone: %s", timezone))
	}
	local := now.In(location)
	current := local.Hour()*60 + local.Minute()
	if start < end {
		return current >= start && current < end, nil
	}
	return current >= start || current < end, nil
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

func validateSendTimes(event string, raw []string) ([]string, error) {
	result := make([]string, 0, len(raw))
	seen := make(map[string]struct{}, len(raw))
	for _, value := range raw {
		clock := strings.TrimSpace(value)
		if clock == "" {
			return nil, apperr.Validation("send_times contains an empty time")
		}
		if _, ok := parseClockTime(clock); !ok {
			return nil, apperr.Validation(fmt.Sprintf("send_times must be HH:MM: %s", clock))
		}
		if _, duplicate := seen[clock]; duplicate {
			continue
		}
		seen[clock] = struct{}{}
		result = append(result, clock)
	}
	sort.Strings(result)
	if event == types.NotificationEventDigest {
		if len(result) == 0 {
			return nil, apperr.Validation("digest policy requires at least one send time")
		}
	} else if len(result) > 0 {
		return nil, apperr.Validation("send_times is only supported for digest policies")
	}
	return result, nil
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

func encodeJSONList(values []string) (string, error) {
	if len(values) == 0 {
		return "[]", nil
	}
	data, err := json.Marshal(values)
	if err != nil {
		return "", err
	}
	return string(data), nil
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
