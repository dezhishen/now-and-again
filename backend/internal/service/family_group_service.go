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

// ─── Family Group ─────────────────────────────────────────────────

func toGroup(g *repository.FamilyGroupModel) *types.FamilyGroup {
	return &types.FamilyGroup{ID: g.ID, FamilyID: g.FamilyID, Name: g.Name, Description: g.Description, CreatedBy: g.CreatedBy, CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt}
}

func toGroupMember(m *repository.FamilyGroupMemberModel) *types.FamilyGroupMember {
	var u *types.User
	if m.User.ID != "" {
		u = userModelToUser(&m.User)
	}
	return &types.FamilyGroupMember{ID: m.ID, GroupID: m.GroupID, UserID: m.UserID, Role: types.GroupRole(m.Role), Status: types.MemberStatus(m.Status), JoinedAt: m.JoinedAt, User: u}
}

func (s *FamilyService) CreateGroup(ctx context.Context, familyID uuid.UUID, req *types.CreateFamilyGroupRequest) (*types.FamilyGroup, error) {
	userID := requestctx.UserID(ctx)
	g := &repository.FamilyGroupModel{FamilyID: familyID.String(), Name: req.Name, Description: req.Description, CreatedBy: userID}
	if err := s.repo.CreateGroup(g); err != nil {
		return nil, err
	}
	gm := &repository.FamilyGroupMemberModel{GroupID: g.ID, UserID: userID, Role: "owner", Status: "active", JoinedAt: timeutil.Now()}
	if err := s.repo.AddGroupMember(gm); err != nil {
		return nil, err
	}
	return toGroup(g), nil
}

func (s *FamilyService) ListGroups(ctx context.Context, familyID uuid.UUID, name string) ([]types.FamilyGroup, error) {
	groups, err := s.repo.ListGroups(familyID.String(), name)
	if err != nil {
		return nil, err
	}
	result := make([]types.FamilyGroup, len(groups))
	for i, g := range groups {
		result[i] = *toGroup(&g)
	}
	return result, nil
}

func (s *FamilyService) DeleteGroup(ctx context.Context, groupID uuid.UUID, transferGroupID *uuid.UUID) error {
	g, err := s.groupInActiveFamily(ctx, groupID)
	if err != nil {
		return err
	}
	callerID := requestctx.UserID(ctx)
	if g.CreatedBy != callerID {
		caller, err := s.repo.FindMember(g.FamilyID, callerID)
		if err != nil || !roleCanManage(caller.Role) {
			return apperr.Forbidden("only group creator or family owner/admin can delete group")
		}
	}

	var transferID *string
	if transferGroupID != nil {
		if *transferGroupID == groupID {
			return apperr.Validation("cannot transfer tasks to the group being deleted")
		}
		target, err := s.repo.FindGroupByID(transferGroupID.String())
		if err != nil || target.FamilyID != g.FamilyID {
			return apperr.NotFound("transfer target group not found")
		}
		id := transferGroupID.String()
		transferID = &id
	}
	return s.repo.DeleteGroup(groupID.String(), transferID)
}

func (s *FamilyService) JoinGroup(ctx context.Context, groupID uuid.UUID) (*types.FamilyGroupMember, error) {
	userID := requestctx.UserID(ctx)
	g, err := s.groupInActiveFamily(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if existing, err := s.repo.FindGroupMember(groupID.String(), userID); err == nil {
		decision := joinDecisionFor(existing.Status)
		if decision.Err != nil {
			return nil, decision.Err
		}
		if decision.Reapply {
			// Allow re-apply: update existing record back to pending
			existing.Status = string(types.MemberStatusPending)
			existing.JoinedAt = timeutil.Now()
			if err := s.repo.UpdateGroupMember(existing); err != nil {
				return nil, fmt.Errorf("re-apply join: %w", err)
			}
			s.notifyGroupJoinRequested(ctx, g, userID)
			return toGroupMember(existing), nil
		}
	}
	m := &repository.FamilyGroupMemberModel{GroupID: groupID.String(), UserID: userID, Role: "member", Status: "pending", JoinedAt: timeutil.Now()}
	if err := s.repo.AddGroupMember(m); err != nil {
		return nil, err
	}
	s.notifyGroupJoinRequested(ctx, g, userID)
	return toGroupMember(m), nil
}

func (s *FamilyService) LeaveGroup(ctx context.Context, groupID uuid.UUID) error {
	if _, err := s.groupInActiveFamily(ctx, groupID); err != nil {
		return err
	}
	userID := requestctx.UserID(ctx)
	// Group owner cannot leave — must transfer ownership or delete the group.
	member, err := s.repo.FindGroupMember(groupID.String(), userID)
	if err == nil && member != nil && roleIsOwner(member.Role) {
		return apperr.Conflict("不能离开自己创建的小组，请先转让组长或删除小组")
	}
	return s.repo.DeleteGroupMember(groupID.String(), userID)
}

func (s *FamilyService) ListGroupMembers(ctx context.Context, groupID uuid.UUID) ([]types.FamilyGroupMember, error) {
	if _, err := s.groupInActiveFamily(ctx, groupID); err != nil {
		return nil, err
	}
	members, err := s.repo.ListGroupMembers(groupID.String())
	if err != nil {
		return nil, err
	}
	result := make([]types.FamilyGroupMember, len(members))
	for i, m := range members {
		result[i] = *toGroupMember(&m)
	}
	return result, nil
}

func (s *FamilyService) RemoveGroupMember(ctx context.Context, groupID, userID uuid.UUID) error {
	callerID := requestctx.UserID(ctx)
	g, err := s.groupInActiveFamily(ctx, groupID)
	if err != nil {
		return err
	}
	if g.CreatedBy != callerID {
		return apperr.Forbidden("only group creator can remove members")
	}
	return s.repo.DeleteGroupMember(groupID.String(), userID.String())
}

func (s *FamilyService) ListGroupJoinRequests(ctx context.Context, groupID uuid.UUID) ([]types.FamilyGroupMember, error) {
	if _, err := s.groupInActiveFamily(ctx, groupID); err != nil {
		return nil, err
	}
	members, err := s.repo.ListGroupMembersByStatus(groupID.String(), "pending")
	if err != nil {
		return nil, err
	}
	result := make([]types.FamilyGroupMember, len(members))
	for i, m := range members {
		result[i] = *toGroupMember(&m)
	}
	return result, nil
}

func (s *FamilyService) ReviewGroupJoinRequest(ctx context.Context, groupID uuid.UUID, req *types.ReviewGroupJoinRequest) error {
	action := joinReviewActions[req.Action]
	if action == nil {
		return apperr.Validation("action must be 'active' or 'rejected'")
	}
	callerID := requestctx.UserID(ctx)
	g, err := s.groupInActiveFamily(ctx, groupID)
	if err != nil {
		return err
	}
	if g.CreatedBy != callerID {
		return apperr.Forbidden("only group creator can review join requests")
	}
	m, err := s.repo.FindGroupMember(groupID.String(), req.UserID)
	if err != nil || m.Status != string(types.MemberStatusPending) {
		return apperr.NotFound("join request not found")
	}
	action.Apply(&m.Status, &m.JoinedAt)
	if err := s.repo.UpdateGroupMember(m); err != nil {
		return err
	}
	s.notifyGroupJoinReviewed(ctx, g, req.UserID, m.Status)
	return nil
}

// groupInActiveFamily ensures the group exists and belongs to the family
// selected for the current request (context family_id set by FamilyGuard).
func (s *FamilyService) groupInActiveFamily(ctx context.Context, groupID uuid.UUID) (*repository.FamilyGroupModel, error) {
	fid, err := activeFamilyID(ctx)
	if err != nil {
		return nil, err
	}
	g, err := s.repo.FindGroupByID(groupID.String())
	if err != nil || g.FamilyID != fid {
		return nil, apperr.NotFound("group not found")
	}
	return g, nil
}
