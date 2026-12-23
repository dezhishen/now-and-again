package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/dezhishen/now-and-again/backend/internal/apperr"
	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/internal/requestctx"
	"github.com/dezhishen/now-and-again/backend/pkg/timeutil"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

// ─── Family CRUD ──────────────────────────────────────────────────

func familyToType(f *repository.FamilyModel) *types.Family {
	return &types.Family{
		ID: f.ID, Name: f.Name, InviteCode: f.InviteCode,
		CreatedBy: f.CreatedBy, Timezone: f.Timezone, Archived: f.Archived,
		CreatedAt: f.CreatedAt, UpdatedAt: f.UpdatedAt,
	}
}

func (s *FamilyService) Create(ctx context.Context, req *types.CreateFamilyRequest) (*types.Family, error) {
	userID := requestctx.UserID(ctx)

	// Each user can create at most one family
	if _, err := s.repo.FindFamilyByCreator(userID); err == nil {
		return nil, apperr.Conflict("you have already created a family")
	}

	tz := req.Timezone
	if tz == "" {
		tz = requestctx.RequestTimezone(ctx)
	}
	if tz == "" {
		tz = "Asia/Shanghai"
	}
	if err := timeutil.ValidateTimezone(tz); err != nil {
		return nil, err
	}

	f := &repository.FamilyModel{
		Name:       req.Name,
		InviteCode: repository.GenInviteCode(),
		CreatedBy:  userID,
		Timezone:   tz,
	}
	if err := s.repo.CreateFamily(f); err != nil {
		return nil, fmt.Errorf("create family: %w", err)
	}

	m := &repository.FamilyMemberModel{
		FamilyID: f.ID,
		UserID:   userID,
		Role:     string(types.FamilyRoleOwner),
		Status:   "active",
		JoinedAt: timeutil.Now(),
	}
	if err := s.repo.AddMember(m); err != nil {
		return nil, fmt.Errorf("add creator: %w", err)
	}

	// Initialize default locations and groups for the new family
	InitFamilyDefaults(s.repo, s.floorPlanRepo, f.ID, userID)

	return familyToType(f), nil
}

func (s *FamilyService) Join(ctx context.Context, req *types.JoinFamilyRequest) (*types.FamilyMember, error) {
	userID := requestctx.UserID(ctx)

	f, err := s.repo.FindFamilyByInviteCode(req.InviteCode)
	if err != nil {
		return nil, types.ErrInvalidInviteCode
	}

	if existing, err := s.repo.FindMember(f.ID, userID); err == nil {
		decision := joinDecisionFor(existing.Status)
		if decision.Err != nil {
			return nil, decision.Err
		}
		if decision.Reapply {
			// Allow re-apply: update existing record back to pending
			existing.Status = string(types.MemberStatusPending)
			existing.JoinedAt = timeutil.Now()
			if err := s.repo.UpdateMember(existing); err != nil {
				return nil, fmt.Errorf("re-apply join: %w", err)
			}
			s.notifyFamilyJoinRequested(ctx, f, userID)
			return &types.FamilyMember{ID: existing.ID, FamilyID: existing.FamilyID, UserID: existing.UserID, Role: types.FamilyRole(existing.Role), Status: types.MemberStatusPending, JoinedAt: existing.JoinedAt}, nil
		}
	}

	m := &repository.FamilyMemberModel{
		FamilyID: f.ID, UserID: userID, Role: string(types.FamilyRoleMember),
		Status: "pending", JoinedAt: timeutil.Now(),
	}
	if err := s.repo.AddMember(m); err != nil {
		return nil, fmt.Errorf("join family: %w", err)
	}
	s.notifyFamilyJoinRequested(ctx, f, userID)

	return &types.FamilyMember{ID: m.ID, FamilyID: m.FamilyID, UserID: m.UserID, Role: types.FamilyRole(m.Role), Status: types.MemberStatus(m.Status), JoinedAt: m.JoinedAt}, nil
}

func (s *FamilyService) Get(ctx context.Context, familyID uuid.UUID) (*types.Family, error) {
	userID := requestctx.UserID(ctx)
	if userID == "" {
		return nil, apperr.Unauthorized("authentication required")
	}
	if err := s.repo.ValidateMembership(userID, familyID.String()); err != nil {
		return nil, apperr.NotFound("family not found")
	}
	f, err := s.repo.FindFamilyByID(familyID.String())
	if err != nil {
		return nil, apperr.NotFound("family not found")
	}
	return familyToType(f), nil
}

func (s *FamilyService) Update(ctx context.Context, familyID uuid.UUID, req *types.UpdateFamilyRequest) (*types.Family, error) {
	userID := requestctx.UserID(ctx)

	f, err := s.repo.FindFamilyByID(familyID.String())
	if err != nil {
		return nil, apperr.NotFound("family not found")
	}

	// Only owner or admin can update
	m, err := s.repo.FindMember(familyID.String(), userID)
	if err != nil || !roleCanManage(m.Role) {
		return nil, apperr.Forbidden("only owner/admin can update family")
	}

	if req.Name != "" {
		f.Name = req.Name
	}
	if req.Timezone != "" {
		if err := timeutil.ValidateTimezone(req.Timezone); err != nil {
			return nil, err
		}
		f.Timezone = req.Timezone
	}
	if err := s.repo.UpdateFamily(f); err != nil {
		return nil, fmt.Errorf("update family: %w", err)
	}
	return familyToType(f), nil
}

func (s *FamilyService) Delete(ctx context.Context, familyID uuid.UUID) error {
	userID := requestctx.UserID(ctx)

	f, err := s.repo.FindFamilyByID(familyID.String())
	if err != nil {
		return apperr.NotFound("family not found")
	}
	if f.CreatedBy != userID {
		return apperr.Forbidden("only owner can archive family")
	}

	return s.repo.DeleteFamily(familyID.String())
}

func (s *FamilyService) Restore(ctx context.Context, familyID uuid.UUID) error {
	userID := requestctx.UserID(ctx)

	f, err := s.repo.FindFamilyByID(familyID.String())
	if err != nil {
		return apperr.NotFound("family not found")
	}
	if f.CreatedBy != userID {
		return apperr.Forbidden("only owner can restore family")
	}
	if !f.Archived {
		return apperr.Conflict("family is not archived")
	}

	return s.repo.RestoreFamily(familyID.String())
}

func (s *FamilyService) ListMyFamilies(ctx context.Context) ([]types.Family, error) {
	userID := requestctx.UserID(ctx)
	families, err := s.repo.ListFamiliesByUserID(userID)
	if err != nil {
		return nil, fmt.Errorf("list families: %w", err)
	}
	result := make([]types.Family, len(families))
	for i, f := range families {
		thumb := ""
		var coverID *string
		if f.CoverImage != nil && f.CoverImage.ID != "" {
			thumb = "/api/images/" + f.CoverImage.ID
			coverID = &f.CoverImage.ID
		}
		result[i] = types.Family{
			ID: f.ID, Name: f.Name, InviteCode: f.InviteCode,
			CreatedBy: f.CreatedBy, Timezone: f.Timezone, Archived: f.Archived,
			CoverImageID: coverID, ThumbnailURL: thumb,
			CreatedAt: f.CreatedAt, UpdatedAt: f.UpdatedAt,
		}
	}
	return result, nil
}

func (s *FamilyService) GetOverview(ctx context.Context) (*types.UserOverview, error) {
	userID := requestctx.UserID(ctx)
	if userID == "" {
		return nil, apperr.Unauthorized("authentication required")
	}
	overview, err := s.repo.GetUserOverview(userID, timeutil.Now())
	if err != nil {
		return nil, fmt.Errorf("get user overview: %w", err)
	}
	return overview, nil
}

// ─── FamilyValidator (middleware) ─────────────────────────────────

func (s *FamilyService) ValidateMembership(userID, familyID string) error {
	return s.repo.ValidateMembership(userID, familyID)
}

func (s *FamilyService) GetDefaultFamily(userID string) (string, error) {
	user, err := s.userRepo.FindUserByID(userID)
	if err != nil {
		return "", err
	}
	if user.DefaultFamilyID != nil && *user.DefaultFamilyID != "" {
		return *user.DefaultFamilyID, nil
	}
	return "", nil
}

func (s *FamilyService) IsOwner(userID, familyID string) error {
	f, err := s.repo.FindFamilyByID(familyID)
	if err != nil {
		return err
	}
	if f.CreatedBy != userID {
		return apperr.Forbidden("not the owner")
	}
	return nil
}
