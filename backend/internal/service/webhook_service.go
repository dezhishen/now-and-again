package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"github.com/dezhishen/now-and-again/backend/internal/apperr"
	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/internal/requestctx"
	"github.com/dezhishen/now-and-again/backend/pkg/hook"
	hookwebhook "github.com/dezhishen/now-and-again/backend/pkg/hook/webhook"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

const (
	defaultWebhookName    = hookwebhook.Name
	defaultWebhookTimeout = 10
	maxWebhookTimeout     = 300
	maxWebhookNameLen     = 128
)

var allowedWebhookMethods = map[string]struct{}{
	"GET":    {},
	"POST":   {},
	"PUT":    {},
	"PATCH":  {},
	"DELETE": {},
}

var knownWebhookEvents = func() map[string]struct{} {
	events := make(map[string]struct{}, len(hook.AllEvents()))
	for _, event := range hook.AllEvents() {
		events[string(event)] = struct{}{}
	}
	return events
}()

// WebhookService owns persistent webhook CRUD and runtime config resolution.
type WebhookService struct {
	repo       *repository.WebhookRepo
	taskRepo   *repository.TaskRepo
	familyRepo *repository.FamilyRepo
	resolver   *webhookResolver
}

func NewWebhookService(repo *repository.WebhookRepo, taskRepo *repository.TaskRepo, familyRepo *repository.FamilyRepo) *WebhookService {
	return &WebhookService{
		repo:       repo,
		taskRepo:   taskRepo,
		familyRepo: familyRepo,
		resolver:   newWebhookResolver(repo),
	}
}

func (s *WebhookService) ListFamily(ctx context.Context) ([]types.Webhook, error) {
	familyID, err := activeFamilyID(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.ListFamily(familyID)
	if err != nil {
		return nil, err
	}
	return webhookModelsToTypes(rows), nil
}

func (s *WebhookService) ReplaceFamily(ctx context.Context, inputs []types.WebhookInput) ([]types.Webhook, error) {
	familyID, err := activeFamilyID(ctx)
	if err != nil {
		return nil, err
	}
	userID := requestctx.UserID(ctx)
	if userID == "" {
		return nil, apperr.Unauthorized("authentication required")
	}
	member, err := s.familyRepo.FindMember(familyID, userID)
	if err != nil || !roleCanManage(member.Role) {
		return nil, apperr.Forbidden("only owner/admin can manage family webhooks")
	}
	rows, err := s.buildWebhookModels(inputs, familyID, true)
	if err != nil {
		return nil, err
	}
	if err := s.repo.ReplaceFamily(familyID, rows); err != nil {
		return nil, err
	}
	listed, err := s.repo.ListFamily(familyID)
	if err != nil {
		return nil, err
	}
	return webhookModelsToTypes(listed), nil
}

func (s *WebhookService) ListTask(ctx context.Context, taskID uuid.UUID) ([]types.Webhook, error) {
	task, err := s.findTaskForFamily(ctx, taskID)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.ListTask(task.FamilyID, task.ID)
	if err != nil {
		return nil, err
	}
	return webhookModelsToTypes(rows), nil
}

func (s *WebhookService) ReplaceTask(ctx context.Context, taskID uuid.UUID, inputs []types.WebhookInput) ([]types.Webhook, error) {
	task, err := s.findTaskForFamily(ctx, taskID)
	if err != nil {
		return nil, err
	}
	rows, err := s.buildWebhookModels(inputs, task.FamilyID, false)
	if err != nil {
		return nil, err
	}
	if err := s.repo.ReplaceTask(task.FamilyID, task.ID, rows); err != nil {
		return nil, err
	}
	listed, err := s.repo.ListTask(task.FamilyID, task.ID)
	if err != nil {
		return nil, err
	}
	return webhookModelsToTypes(listed), nil
}

// ResolveForEvent returns the ordered runtime hook invocations for event:
// task-level webhooks first, then non-blacklisted family-level webhooks.
func (s *WebhookService) ResolveForEvent(event hook.Event) ([]types.HookConfig, error) {
	return s.resolver.ResolveForEvent(event)
}

func (s *WebhookService) findTaskForFamily(ctx context.Context, taskID uuid.UUID) (*repository.TaskModel, error) {
	task, err := s.taskRepo.FindTaskByID(taskID.String())
	if err != nil || task == nil {
		return nil, apperr.NotFound("task not found")
	}
	if err := requireActiveFamily(ctx, task.FamilyID); err != nil {
		return nil, err
	}
	return task, nil
}

func webhookModelsToTypes(rows []repository.WebhookModel) []types.Webhook {
	result := make([]types.Webhook, 0, len(rows))
	for i := range rows {
		result = append(result, *types.WebhookFromModel(&rows[i]))
	}
	return result
}

func (s *WebhookService) buildWebhookModels(inputs []types.WebhookInput, familyID string, allowExcluded bool) ([]repository.WebhookModel, error) {
	rows := make([]repository.WebhookModel, 0, len(inputs))
	for i, input := range inputs {
		row, err := s.buildWebhookModel(input, i, familyID, allowExcluded)
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func (s *WebhookService) buildWebhookModel(input types.WebhookInput, index int, familyID string, allowExcluded bool) (repository.WebhookModel, error) {
	var row repository.WebhookModel
	prefix := fmt.Sprintf("webhook[%d]", index)

	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = defaultWebhookName
	}
	if len(name) > maxWebhookNameLen {
		return row, apperr.Validation(fmt.Sprintf("%s name is too long", prefix))
	}

	rawURL := strings.TrimSpace(input.URL)
	if rawURL == "" {
		return row, apperr.Validation(fmt.Sprintf("%s url is required", prefix))
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return row, apperr.Validation(fmt.Sprintf("%s url must be a valid http/https URL", prefix))
	}

	method := strings.ToUpper(strings.TrimSpace(input.Method))
	if method == "" {
		method = "POST"
	}
	if _, ok := allowedWebhookMethods[method]; !ok {
		return row, apperr.Validation(fmt.Sprintf("%s method is invalid: %s", prefix, method))
	}

	timeout := input.TimeoutSeconds
	if timeout == 0 {
		timeout = defaultWebhookTimeout
	}
	if timeout < 1 || timeout > maxWebhookTimeout {
		return row, apperr.Validation(fmt.Sprintf("%s timeout_seconds must be between 1 and %d", prefix, maxWebhookTimeout))
	}

	headers, err := normalizeWebhookHeaders(input.Headers, prefix)
	if err != nil {
		return row, err
	}
	events, err := normalizeWebhookEvents(input.Events, prefix)
	if err != nil {
		return row, err
	}
	excluded, err := s.normalizeExcludedTasks(input.ExcludedTaskIDs, familyID, allowExcluded, prefix)
	if err != nil {
		return row, err
	}

	row.Name = name
	row.Enabled = input.Enabled
	row.URL = rawURL
	row.Method = method
	row.TimeoutSeconds = timeout
	row.Headers = marshalJSONString(headers)
	row.Events = marshalJSONString(events)
	row.ExcludedTaskIDs = marshalJSONString(excluded)
	return row, nil
}

func normalizeWebhookHeaders(headers map[string]string, prefix string) (map[string]string, error) {
	if len(headers) == 0 {
		return nil, nil
	}
	result := make(map[string]string, len(headers))
	for key, value := range headers {
		k := strings.TrimSpace(key)
		if k == "" || strings.ContainsAny(k, "\r\n") || strings.ContainsAny(value, "\r\n") {
			return nil, apperr.Validation(fmt.Sprintf("%s is invalid", prefix))
		}
		result[k] = value
	}
	return result, nil
}

func normalizeWebhookEvents(events []string, prefix string) ([]string, error) {
	if len(events) == 0 {
		return nil, nil
	}
	result := make([]string, 0, len(events))
	seen := make(map[string]struct{}, len(events))
	for _, raw := range events {
		event := strings.TrimSpace(raw)
		if event == "" {
			continue
		}
		if event != "*" {
			if _, ok := knownWebhookEvents[event]; !ok {
				return nil, apperr.Validation(fmt.Sprintf("%s has unknown event: %s", prefix, event))
			}
		}
		if _, exists := seen[event]; exists {
			continue
		}
		seen[event] = struct{}{}
		result = append(result, event)
	}
	if len(result) == 0 {
		return nil, nil
	}
	return result, nil
}

func (s *WebhookService) normalizeExcludedTasks(ids []string, familyID string, allowExcluded bool, prefix string) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if !allowExcluded {
		return nil, apperr.Validation(fmt.Sprintf("%s cannot set excluded_task_ids", prefix))
	}
	result := make([]string, 0, len(ids))
	seen := make(map[string]struct{}, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			return nil, apperr.Validation(fmt.Sprintf("%s has empty excluded_task_id", prefix))
		}
		if _, exists := seen[id]; exists {
			continue
		}
		task, err := s.taskRepo.FindTaskByID(id)
		if err != nil || task == nil || task.FamilyID != familyID {
			return nil, apperr.Validation(fmt.Sprintf("%s excluded task not found: %s", prefix, id))
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result, nil
}

func marshalJSONString(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case []string:
		if len(v) == 0 {
			return ""
		}
	case map[string]string:
		if len(v) == 0 {
			return ""
		}
	}
	data, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(data)
}

// ─── Runtime resolution ─────────────────────────────────────────

type webhookResolver struct {
	repo *repository.WebhookRepo
}

func newWebhookResolver(repo *repository.WebhookRepo) *webhookResolver {
	return &webhookResolver{repo: repo}
}

func (r *webhookResolver) ResolveForEvent(event hook.Event) ([]types.HookConfig, error) {
	if r == nil || r.repo == nil || event.Task == nil {
		return nil, nil
	}
	task := event.Task
	taskIDs := []string{task.ID}
	rootID := task.RootTaskID
	if rootID == "" {
		rootID = task.ID
	}
	if rootID != "" && rootID != task.ID {
		taskIDs = append(taskIDs, rootID)
	}
	taskRows, err := r.repo.ListEnabledTaskWebhooks(task.FamilyID, taskIDs)
	if err != nil {
		return nil, err
	}
	familyRows, err := r.repo.ListEnabledFamilyWebhooks(task.FamilyID)
	if err != nil {
		return nil, err
	}
	configs := make([]types.HookConfig, 0, len(taskRows)+len(familyRows))
	for _, row := range taskRows {
		if cfg, ok := webhookConfigFromModel(row, event); ok {
			configs = append(configs, cfg)
		}
	}
	for _, row := range familyRows {
		if webhookExcluded(row, task) {
			continue
		}
		if cfg, ok := webhookConfigFromModel(row, event); ok {
			configs = append(configs, cfg)
		}
	}
	return configs, nil
}

func (r *webhookResolver) DeleteByTaskID(taskID string) error {
	if r == nil || r.repo == nil {
		return nil
	}
	return r.repo.DeleteByTaskID(taskID)
}

func webhookConfigFromModel(row repository.WebhookModel, event hook.Event) (types.HookConfig, bool) {
	events := types.ParseJSONStringSlice(row.Events)
	if !webhookAllowsEvent(events, string(event.Type)) {
		return types.HookConfig{}, false
	}
	label := row.Name
	if label == "" {
		label = defaultWebhookName
	}
	config := map[string]any{
		"url":             row.URL,
		"method":          row.Method,
		"timeout_seconds": row.TimeoutSeconds,
	}
	if headers := types.ParseJSONStringMap(row.Headers); len(headers) > 0 {
		config["headers"] = headers
	}
	return types.HookConfig{
		Name:   defaultWebhookName,
		Label:  label,
		Events: events,
		Config: config,
	}, true
}

func webhookAllowsEvent(events []string, eventType string) bool {
	if len(events) == 0 {
		return true
	}
	for _, event := range events {
		if event == "*" || event == eventType {
			return true
		}
	}
	return false
}

func webhookExcluded(row repository.WebhookModel, task *types.Task) bool {
	excluded := types.ParseJSONStringSlice(row.ExcludedTaskIDs)
	if len(excluded) == 0 {
		return false
	}
	rootID := task.RootTaskID
	if rootID == "" {
		rootID = task.ID
	}
	for _, id := range excluded {
		if id == task.ID || (rootID != "" && id == rootID) {
			return true
		}
	}
	return false
}
