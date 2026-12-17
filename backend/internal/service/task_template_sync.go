package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/dezhishen/now-and-again/backend/internal/apperr"
	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/pkg/logger"
	"github.com/dezhishen/now-and-again/backend/pkg/tasktemplate"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

// ─── Provider management ──────────────────────────────────────────

// ListProviders returns metadata for every registered provider.
func (s *TaskTemplateService) ListProviders(ctx context.Context) ([]types.TemplateProvider, error) {
	all := tasktemplate.AllProviders()
	result := make([]types.TemplateProvider, len(all))
	for i, p := range all {
		result[i] = types.TemplateProvider{
			Code:        p.Code(),
			Name:        p.Name(),
			Description: p.Description(),
			LastSyncAt:  p.LastSyncAt(),
			SyncStatus:  p.SyncStatus(),
		}
	}
	return result, nil
}

// RefreshSystemProvider triggers Sync on the named provider (system-level, admin-only).
func (s *TaskTemplateService) RefreshSystemProvider(ctx context.Context, providerCode string) error {
	p := tasktemplate.GetProvider(providerCode)
	if p == nil {
		return apperr.BadRequest(fmt.Sprintf("unknown provider: %s", providerCode))
	}
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	return p.Sync(ctx, s.repo)
}

// RefreshFamilyProvider triggers Sync for a family-level provider (e.g., family HTTP subs).
// The repo view is scoped to the family so writes and stale cleanup only touch
// that family's templates.
func (s *TaskTemplateService) RefreshFamilyProvider(ctx context.Context, familyID uuid.UUID, providerCode string) error {
	p := tasktemplate.GetProvider(providerCode)
	if p == nil {
		return apperr.BadRequest(fmt.Sprintf("unknown provider: %s", providerCode))
	}
	if policy, ok := p.(tasktemplate.FamilyRefreshPolicy); ok && !policy.AllowFamilyRefresh() {
		return apperr.Forbidden(fmt.Sprintf("%s provider is system-level only", providerCode))
	}
	storage := s.repo.ForFamilyStorage(familyID.String())
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	return p.Sync(ctx, storage)
}

// ─── Subscription management ──────────────────────────────────────

// ListSubscriptions returns subscriptions, system or family scoped.
func (s *TaskTemplateService) ListSubscriptions(ctx context.Context, familyID *uuid.UUID) ([]types.TaskTemplateSubscription, error) {
	var fid *string
	if familyID != nil {
		s := familyID.String()
		fid = &s
	}
	models, err := s.repo.FindSubscriptions(fid)
	if err != nil {
		return nil, fmt.Errorf("list subscriptions: %w", err)
	}
	result := make([]types.TaskTemplateSubscription, len(models))
	for i, m := range models {
		result[i] = subModelToDTO(&m)
	}
	return result, nil
}

// CreateSubscription creates a new subscription (system or family).
func (s *TaskTemplateService) CreateSubscription(ctx context.Context, familyID *uuid.UUID, req *types.CreateSubscriptionRequest) (*types.TaskTemplateSubscription, error) {
	var fid *string
	if familyID != nil {
		s := familyID.String()
		fid = &s
	}
	m := &repository.TaskTemplateSubscriptionModel{
		FamilyID:             fid,
		ProviderCode:         req.ProviderCode,
		URL:                  req.URL,
		Name:                 req.Name,
		AutoRefresh:          req.AutoRefresh,
		RefreshIntervalHours: req.RefreshIntervalHours,
		Enabled:              true,
	}
	if err := s.repo.CreateSubscription(m); err != nil {
		return nil, fmt.Errorf("create subscription: %w", err)
	}
	dto := subModelToDTO(m)
	return &dto, nil
}

// subscriptionInScope verifies a subscription belongs to the given scope:
// familyID == nil means system-level (admin), otherwise a family-level subscription.
func (s *TaskTemplateService) subscriptionInScope(m *repository.TaskTemplateSubscriptionModel, familyID *uuid.UUID) error {
	if familyID == nil {
		if m.FamilyID != nil {
			return apperr.NotFound("subscription not found")
		}
		return nil
	}
	if m.FamilyID == nil || *m.FamilyID != familyID.String() {
		return apperr.NotFound("subscription not found")
	}
	return nil
}

// UpdateSubscription updates an existing subscription.
func (s *TaskTemplateService) UpdateSubscription(ctx context.Context, familyID *uuid.UUID, id string, req *types.UpdateSubscriptionRequest) (*types.TaskTemplateSubscription, error) {
	m, err := s.repo.FindSubscriptionByID(id)
	if err != nil {
		return nil, fmt.Errorf("find subscription %s: %w", id, err)
	}
	if err := s.subscriptionInScope(m, familyID); err != nil {
		return nil, err
	}
	if req.URL != nil {
		m.URL = *req.URL
	}
	if req.Name != nil {
		m.Name = *req.Name
	}
	if req.AutoRefresh != nil {
		m.AutoRefresh = *req.AutoRefresh
	}
	if req.RefreshIntervalHours != nil {
		m.RefreshIntervalHours = *req.RefreshIntervalHours
	}
	if req.Enabled != nil {
		m.Enabled = *req.Enabled
	}
	if err := s.repo.UpdateSubscription(m); err != nil {
		return nil, fmt.Errorf("update subscription: %w", err)
	}
	dto := subModelToDTO(m)
	return &dto, nil
}

// DeleteSubscription removes a subscription.
func (s *TaskTemplateService) DeleteSubscription(ctx context.Context, familyID *uuid.UUID, id string) error {
	m, err := s.repo.FindSubscriptionByID(id)
	if err != nil {
		return fmt.Errorf("find subscription %s: %w", id, err)
	}
	if err := s.subscriptionInScope(m, familyID); err != nil {
		return err
	}
	return s.repo.DeleteSubscription(id)
}

// RefreshSubscription triggers a single-subscription refresh via the appropriate provider.
func (s *TaskTemplateService) RefreshSubscription(ctx context.Context, familyID *uuid.UUID, id string) (*types.TaskTemplateSubscription, error) {
	m, err := s.repo.FindSubscriptionByID(id)
	if err != nil {
		return nil, fmt.Errorf("find subscription %s: %w", id, err)
	}
	if err := s.subscriptionInScope(m, familyID); err != nil {
		return nil, err
	}

	p := tasktemplate.GetProvider(m.ProviderCode)
	if p == nil {
		return nil, apperr.BadRequest(fmt.Sprintf("unknown provider: %s", m.ProviderCode))
	}

	var storage tasktemplate.TemplateStorage = s.repo
	if m.FamilyID != nil {
		storage = s.repo.ForFamilyStorage(*m.FamilyID)
	}

	s.syncMu.Lock()
	err = p.SyncOne(ctx, storage, m.URL)
	s.syncMu.Unlock()
	if err != nil {
		return nil, fmt.Errorf("refresh subscription %s: %w", id, err)
	}

	// Reload to get updated timestamps.
	m, err = s.repo.FindSubscriptionByID(id)
	if err != nil {
		return nil, fmt.Errorf("reload subscription %s: %w", id, err)
	}
	dto := subModelToDTO(m)
	return &dto, nil
}

// SyncAll synchronises every registered provider at system level. Called at startup.
// Individual provider failures are logged but do not stop the remaining providers.
func (s *TaskTemplateService) SyncAll(ctx context.Context) error {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	var firstErr error
	for _, p := range tasktemplate.AllProviders() {
		if err := p.Sync(ctx, s.repo); err != nil {
			logger.Warnf("[task-template] sync provider %s failed: %v", p.Code(), err)
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func subModelToDTO(m *repository.TaskTemplateSubscriptionModel) types.TaskTemplateSubscription {
	return types.TaskTemplateSubscription{
		ID:                   m.ID,
		FamilyID:             m.FamilyID,
		ProviderCode:         m.ProviderCode,
		URL:                  m.URL,
		Name:                 m.Name,
		AutoRefresh:          m.AutoRefresh,
		RefreshIntervalHours: m.RefreshIntervalHours,
		Enabled:              m.Enabled,
		CreatedAt:            m.CreatedAt,
		UpdatedAt:            m.UpdatedAt,
	}
}
