package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/dezhishen/now-and-again/backend/internal/apperr"
	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/internal/requestctx"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

// ─── Members ──────────────────────────────────────────────────────

func toFamilyMember(m *repository.FamilyMemberModel) *types.FamilyMember {
	var u *types.User
	if m.User.ID != "" {
		u = userModelToUser(&m.User)
	}
	return &types.FamilyMember{ID: m.ID, FamilyID: m.FamilyID, UserID: m.UserID, Role: types.FamilyRole(m.Role), Status: types.MemberStatus(m.Status), JoinedAt: m.JoinedAt, User: u}
}

func (s *FamilyService) ListMembers(ctx context.Context, familyID uuid.UUID) ([]types.FamilyMember, error) {
	members, err := s.repo.ListMembers(familyID.String())
	if err != nil {
		return nil, err
	}
	result := make([]types.FamilyMember, len(members))
	for i, m := range members {
		result[i] = *toFamilyMember(&m)
	}
	return result, nil
}

func (s *FamilyService) UpdateMemberRole(ctx context.Context, familyID, userID uuid.UUID, role types.FamilyRole) error {
	if !roleIsValid(role) {
		return apperr.Validation(fmt.Sprintf("invalid role: %s", role))
	}

	callerID := requestctx.UserID(ctx)
	if callerID == "" {
		return apperr.Unauthorized("authentication required")
	}
	caller, err := s.repo.FindMember(familyID.String(), callerID)
	if err != nil || caller.Status != string(types.MemberStatusActive) || !roleCanManage(caller.Role) {
		return apperr.Forbidden("only owner/admin can update member role")
	}

	target, err := s.repo.FindMember(familyID.String(), userID.String())
	if err != nil || target.Status != string(types.MemberStatusActive) {
		return apperr.NotFound("member not found")
	}

	// Only the owner can assign or modify the owner role.
	if !roleIsOwner(caller.Role) && (role == types.FamilyRoleOwner || roleIsOwner(target.Role)) {
		return apperr.Forbidden("only owner can change owner role")
	}

	// Never demote the last remaining owner.
	if roleIsOwner(target.Role) && role != types.FamilyRoleOwner {
		members, err := s.repo.ListMembers(familyID.String())
		if err == nil {
			owners := 0
			for _, m := range members {
				if roleIsOwner(m.Role) {
					owners++
				}
			}
			if owners <= 1 {
				return apperr.Conflict("family must have at least one owner")
			}
		}
	}

	target.Role = string(role)
	return s.repo.UpdateMember(target)
}

func (s *FamilyService) RemoveMember(ctx context.Context, familyID, userID uuid.UUID) error {
	callerID := requestctx.UserID(ctx)
	caller, err := s.repo.FindMember(familyID.String(), callerID)
	if err != nil || !roleCanManage(caller.Role) {
		return apperr.Forbidden("only owner/admin can remove members")
	}
	return s.repo.DeleteMember(familyID.String(), userID.String())
}

func (s *FamilyService) LeaveFamily(ctx context.Context, familyID uuid.UUID) error {
	userID := requestctx.UserID(ctx)
	// Prevent the last remaining member from leaving (would orphan the family).
	members, err := s.repo.ListMembers(familyID.String())
	if err == nil && len(members) <= 1 {
		return apperr.Conflict("不能离开：你是该家庭的唯一成员，请先删除家庭")
	}
	return s.repo.DeleteMember(familyID.String(), userID)
}

// ─── Join Requests ────────────────────────────────────────────────

func (s *FamilyService) ListJoinRequests(ctx context.Context, familyID uuid.UUID) ([]types.FamilyMember, error) {
	members, err := s.repo.ListMembersByStatus(familyID.String(), "pending")
	if err != nil {
		return nil, err
	}
	result := make([]types.FamilyMember, len(members))
	for i, m := range members {
		result[i] = *toFamilyMember(&m)
	}
	return result, nil
}

func (s *FamilyService) ReviewJoinRequest(ctx context.Context, familyID uuid.UUID, req *types.ReviewJoinRequest) error {
	action := joinReviewActions[req.Action]
	if action == nil {
		return apperr.Validation("action must be 'active' or 'rejected'")
	}
	callerID := requestctx.UserID(ctx)
	caller, err := s.repo.FindMember(familyID.String(), callerID)
	if err != nil || !roleCanManage(caller.Role) {
		return apperr.Forbidden("only owner/admin can review join requests")
	}
	m, err := s.repo.FindMember(familyID.String(), req.UserID)
	if err != nil || m.Status != string(types.MemberStatusPending) {
		return apperr.NotFound("join request not found")
	}
	action.Apply(&m.Status, &m.JoinedAt)
	if err := s.repo.UpdateMember(m); err != nil {
		return err
	}
	s.notifyFamilyJoinReviewed(ctx, familyID.String(), req.UserID, m.Status)
	return nil
}
