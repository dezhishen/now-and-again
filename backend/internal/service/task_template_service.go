package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/google/uuid"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/pkg/types"

	// 插件目录自动汇总所有模板 Provider；新增 Provider 只需新增一个注册文件。
	_ "github.com/dezhishen/now-and-again/backend/pkg/tasktemplate/providers"
)

// TaskTemplateService handles template listing, rendering, and provider sync.
type TaskTemplateService struct {
	repo   *repository.TaskTemplateRepo
	syncMu sync.Mutex // serializes provider syncs (SQLite single-writer anyway)
}

func NewTaskTemplateService(repo *repository.TaskTemplateRepo) *TaskTemplateService {
	return &TaskTemplateService{repo: repo}
}

// ─── Family-visible queries ───────────────────────────────────────

// List returns all templates visible to a given family (system-level + family-level).
func (s *TaskTemplateService) List(ctx context.Context, familyID uuid.UUID, kind string) ([]types.TaskTemplate, error) {
	models, err := s.repo.FindAllForFamily(familyID.String(), kind)
	if err != nil {
		return nil, fmt.Errorf("list task templates: %w", err)
	}
	result := make([]types.TaskTemplate, len(models))
	for i, m := range models {
		result[i] = modelToDTO(&m)
	}
	return result, nil
}

// GetByCode returns a single template visible to the family.
func (s *TaskTemplateService) GetByCode(ctx context.Context, familyID uuid.UUID, code string) (*types.TaskTemplate, error) {
	m, err := s.repo.FindForFamilyByCode(familyID.String(), code)
	if err != nil {
		return nil, fmt.Errorf("get task template %s: %w", code, err)
	}
	dto := modelToDTO(m)
	return &dto, nil
}

// ─── Family-level CRUD (owner only) ──────────────────────────────

// CreateFamily creates a new family-level template.
func (s *TaskTemplateService) CreateFamily(ctx context.Context, familyID uuid.UUID, req *types.CreateTaskTemplateRequest) (*types.TaskTemplate, error) {
	fid := familyID.String()
	paramsJSON, _ := json.Marshal(req.Parameters)
	defaultsJSON, _ := json.Marshal(req.TaskDefaults)
	extraJSON, _ := json.Marshal(req.ExtraSchema)

	m := &repository.TaskTemplateModel{
		FamilyID:     &fid,
		ProviderCode: "family", // family-owned templates
		TemplateCode: req.TemplateCode,
		Name:         req.Name,
		Description:  req.Description,
		Kind:         req.Kind,
		Icon:         req.Icon,
		SortOrder:    req.SortOrder,
		Enabled:      req.Enabled,
		Parameters:   string(paramsJSON),
		TaskDefaults: string(defaultsJSON),
		ExtraSchema:  string(extraJSON),
	}

	if err := s.repo.CreateFamilyTemplate(m); err != nil {
		return nil, fmt.Errorf("create family template: %w", err)
	}

	dto := modelToDTO(m)
	return &dto, nil
}

// UpdateFamily updates an existing family-level template.
func (s *TaskTemplateService) UpdateFamily(ctx context.Context, familyID uuid.UUID, code string, req *types.UpdateTaskTemplateRequest) (*types.TaskTemplate, error) {
	m, err := s.repo.FindFamilyOwnedByCode(familyID.String(), code)
	if err != nil {
		return nil, fmt.Errorf("find family template %s: %w", code, err)
	}

	if req.Name != nil {
		m.Name = *req.Name
	}
	if req.Description != nil {
		m.Description = *req.Description
	}
	if req.Kind != nil {
		m.Kind = *req.Kind
	}
	if req.Icon != nil {
		m.Icon = *req.Icon
	}
	if req.SortOrder != nil {
		m.SortOrder = *req.SortOrder
	}
	if req.Enabled != nil {
		m.Enabled = *req.Enabled
	}
	if req.Parameters != nil {
		b, _ := json.Marshal(req.Parameters)
		m.Parameters = string(b)
	}
	if req.TaskDefaults != nil {
		b, _ := json.Marshal(req.TaskDefaults)
		m.TaskDefaults = string(b)
	}
	if req.ExtraSchema != nil {
		b, _ := json.Marshal(req.ExtraSchema)
		m.ExtraSchema = string(b)
	}

	if err := s.repo.UpdateFamilyTemplate(m); err != nil {
		return nil, fmt.Errorf("update family template: %w", err)
	}

	dto := modelToDTO(m)
	return &dto, nil
}

// DeleteFamily deletes a family-level template.
func (s *TaskTemplateService) DeleteFamily(ctx context.Context, familyID uuid.UUID, code string) error {
	return s.repo.DeleteFamilyTemplate(familyID.String(), code)
}

// ─── helpers ──────────────────────────────────────────────────────

func modelToDTO(m *repository.TaskTemplateModel) types.TaskTemplate {
	var params []types.TemplateParameter
	if m.Parameters != "" {
		json.Unmarshal([]byte(m.Parameters), &params)
	}
	var taskDefaults any
	if m.TaskDefaults != "" {
		json.Unmarshal([]byte(m.TaskDefaults), &taskDefaults)
	}
	var extraSchema any
	if m.ExtraSchema != "" {
		json.Unmarshal([]byte(m.ExtraSchema), &extraSchema)
	}

	return types.TaskTemplate{
		ID:           m.ID,
		FamilyID:     m.FamilyID,
		ProviderCode: m.ProviderCode,
		TemplateCode: m.TemplateCode,
		Name:         m.Name,
		Description:  m.Description,
		Kind:         m.Kind,
		Icon:         m.Icon,
		SortOrder:    m.SortOrder,
		Enabled:      m.Enabled,
		Parameters:   params,
		TaskDefaults: taskDefaults,
		ExtraSchema:  extraSchema,
		Version:      m.Version,
		CreatedAt:    m.CreatedAt,
		UpdatedAt:    m.UpdatedAt,
	}
}
