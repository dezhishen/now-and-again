package service

import (
	"context"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

func (s *FamilyService) notificationDisplayName(userID string) string {
	if s.userRepo != nil {
		if u, err := s.userRepo.FindUserByID(userID); err == nil && u != nil && u.DisplayName != "" {
			return u.DisplayName
		}
	}
	return userID
}

func (s *FamilyService) notifyFamilyJoinRequested(ctx context.Context, family *repository.FamilyModel, requesterID string) {
	if s.notifier == nil || family == nil {
		return
	}
	members, err := s.repo.ListMembers(family.ID)
	if err != nil {
		return
	}
	requesterName := s.notificationDisplayName(requesterID)
	content := "用户「" + requesterName + "」申请加入家庭「" + family.Name + "」，请及时审批。"
	for i := range members {
		m := members[i]
		if m.UserID == requesterID || m.Status != string(types.MemberStatusActive) || !roleCanManage(m.Role) {
			continue
		}
		sendBestEffortNotification(ctx, s.notifier, types.NotificationEventFamilyJoinRequest, m.UserID, "新的家庭加入申请", content)
	}
}

func (s *FamilyService) notifyFamilyJoinReviewed(ctx context.Context, familyID, applicantID, status string) {
	if s.notifier == nil {
		return
	}
	familyName := familyID
	if family, err := s.repo.FindFamilyByID(familyID); err == nil && family != nil && family.Name != "" {
		familyName = family.Name
	}
	title := "家庭加入申请未通过"
	content := "你加入家庭「" + familyName + "」的申请未通过。"
	if status == string(types.MemberStatusActive) {
		title = "家庭加入申请已通过"
		content = "你加入家庭「" + familyName + "」的申请已通过。"
	}
	sendBestEffortNotification(ctx, s.notifier, types.NotificationEventFamilyJoinResult, applicantID, title, content)
}

func (s *FamilyService) notifyGroupJoinRequested(ctx context.Context, group *repository.FamilyGroupModel, requesterID string) {
	if s.notifier == nil || group == nil || group.CreatedBy == "" || group.CreatedBy == requesterID {
		return
	}
	requesterName := s.notificationDisplayName(requesterID)
	content := "用户「" + requesterName + "」申请加入小组「" + group.Name + "」，请及时审批。"
	sendBestEffortNotification(ctx, s.notifier, types.NotificationEventGroupJoinRequest, group.CreatedBy, "新的小组加入申请", content)
}

func (s *FamilyService) notifyGroupJoinReviewed(ctx context.Context, group *repository.FamilyGroupModel, applicantID, status string) {
	if s.notifier == nil || group == nil {
		return
	}
	title := "小组加入申请未通过"
	content := "你加入小组「" + group.Name + "」的申请未通过。"
	if status == string(types.MemberStatusActive) {
		title = "小组加入申请已通过"
		content = "你加入小组「" + group.Name + "」的申请已通过。"
	}
	sendBestEffortNotification(ctx, s.notifier, types.NotificationEventGroupJoinResult, applicantID, title, content)
}
