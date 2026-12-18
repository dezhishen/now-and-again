package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/dezhishen/now-and-again/backend/internal/apperr"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/dezhishen/now-and-again/backend/pkg/notification"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

func seedPolicyFamily(t *testing.T, db *gorm.DB, familyID, timezone string) {
	t.Helper()
	fam := &model.FamilyModel{
		BaseModel:  model.BaseModel{ID: familyID},
		Name:       "fam-" + familyID[:8],
		InviteCode: "inv-" + uuid.NewString()[:8],
		CreatedBy:  uuid.NewString(),
		Timezone:   timezone,
	}
	if err := db.Create(fam).Error; err != nil {
		t.Fatalf("create family: %v", err)
	}
}

func addPolicyMember(t *testing.T, db *gorm.DB, familyID, userID, role, status, displayName, email, phone string) {
	t.Helper()
	var userCount int64
	if err := db.Model(&model.UserModel{}).Where("id = ?", userID).Count(&userCount).Error; err != nil {
		t.Fatalf("count user: %v", err)
	}
	if userCount == 0 {
		user := &model.UserModel{
			BaseModel:   model.BaseModel{ID: userID},
			DisplayName: displayName,
			Email:       email,
			Phone:       phone,
			Timezone:    "UTC",
		}
		if err := db.Create(user).Error; err != nil {
			t.Fatalf("create user: %v", err)
		}
	}
	member := &model.FamilyMemberModel{
		BaseModel: model.BaseModel{ID: uuid.NewString()},
		FamilyID:  familyID,
		UserID:    userID,
		Role:      role,
		Status:    status,
	}
	if err := db.Create(member).Error; err != nil {
		t.Fatalf("create family member: %v", err)
	}
}

func seedPolicyGroup(t *testing.T, db *gorm.DB, familyID, groupID, createdBy string, memberIDs []string) {
	t.Helper()
	group := &model.FamilyGroupModel{
		BaseModel: model.BaseModel{ID: groupID},
		FamilyID:  familyID,
		Name:      "group-" + groupID[:8],
		CreatedBy: createdBy,
	}
	if err := db.Create(group).Error; err != nil {
		t.Fatalf("create group: %v", err)
	}
	for _, userID := range memberIDs {
		member := &model.FamilyGroupMemberModel{
			BaseModel: model.BaseModel{ID: uuid.NewString()},
			GroupID:   groupID,
			UserID:    userID,
			Role:      "member",
			Status:    "active",
		}
		if err := db.Create(member).Error; err != nil {
			t.Fatalf("create group member: %v", err)
		}
	}
}

func validPolicyInput() types.NotificationPolicyInput {
	return types.NotificationPolicyInput{
		ScopeType:      types.NotificationScopeFamily,
		Event:          types.NotificationEventTodoCreated,
		Enabled:        true,
		ChannelIDs:     []string{},
		Audience:       types.NotificationAudience{Type: types.NotificationAudienceFamily},
		LookaheadHours: 24,
		QuietHours:     types.NotificationQuietHours{Enabled: true, Start: "22:00", End: "08:00"},
	}
}

func resetFakeNotificationCalls(plugin *fakeNotificationPlugin) {
	plugin.mu.Lock()
	plugin.calls = nil
	plugin.mu.Unlock()
}

func TestNotificationPolicy_ValidationAndDefaults(t *testing.T) {
	svc, _, _, db := newNotificationTestEnv(t)
	plugin := registerNotificationFake(t, &fakeNotificationPlugin{})
	famID := uuid.NewString()
	ownerID := uuid.NewString()
	memberID := uuid.NewString()
	pendingID := uuid.NewString()
	seedPolicyFamily(t, db, famID, "UTC")
	addPolicyMember(t, db, famID, ownerID, "owner", "active", "Owner", "owner@example.com", "13800000001")
	addPolicyMember(t, db, famID, memberID, "member", "active", "Member", "member@example.com", "13800000002")
	addPolicyMember(t, db, famID, pendingID, "member", "pending", "Pending", "pending@example.com", "")
	otherFamID := uuid.NewString()
	otherOwnerID := uuid.NewString()
	seedPolicyFamily(t, db, otherFamID, "UTC")
	addPolicyMember(t, db, otherFamID, otherOwnerID, "owner", "active", "Other", "other@example.com", "")

	ownerCtx := ctxWithUserFamily(ownerID, famID)
	memberCtx := ctxWithUserFamily(memberID, famID)
	otherCtx := ctxWithUserFamily(otherOwnerID, otherFamID)

	c1, err := svc.CreateChannel(ownerCtx, validNotificationChannelInput(plugin.name))
	if err != nil {
		t.Fatalf("create channel c1: %v", err)
	}
	otherChannel, err := svc.CreateChannel(otherCtx, validNotificationChannelInput(plugin.name))
	if err != nil {
		t.Fatalf("create other channel: %v", err)
	}
	root := createRootTask(t, db, map[string]any{"family_id": famID})
	otherRoot := createRootTask(t, db, map[string]any{"family_id": otherFamID})
	groupID := uuid.NewString()
	seedPolicyGroup(t, db, famID, groupID, ownerID, []string{ownerID})
	otherGroupID := uuid.NewString()
	seedPolicyGroup(t, db, otherFamID, otherGroupID, otherOwnerID, []string{otherOwnerID})

	valid := validPolicyInput()
	valid.ChannelIDs = []string{c1.ID, c1.ID}
	valid.Audience = types.NotificationAudience{Type: types.NotificationAudienceUsers, UserIDs: []string{memberID, ownerID, memberID}}
	valid.QuietHours = types.NotificationQuietHours{Enabled: true, Start: " 22:00 ", End: " 08:00 ", Timezone: " Asia/Shanghai "}
	saved, err := svc.PutPolicy(ownerCtx, valid)
	if err != nil {
		t.Fatalf("PutPolicy valid: %v", err)
	}
	if saved.ID == "" || saved.FamilyID != famID || saved.ScopeType != types.NotificationScopeFamily || saved.ScopeID != "" {
		t.Fatalf("saved policy = %+v", saved)
	}
	if len(saved.ChannelIDs) != 1 || saved.ChannelIDs[0] != c1.ID {
		t.Fatalf("channel ids not deduped: %+v", saved.ChannelIDs)
	}
	if saved.Audience.Type != types.NotificationAudienceUsers || len(saved.Audience.UserIDs) != 2 || saved.Audience.UserIDs[0] != memberID || saved.Audience.UserIDs[1] != ownerID {
		t.Fatalf("audience not normalized: %+v", saved.Audience)
	}
	if saved.QuietHours.Enabled != true || saved.QuietHours.Start != "22:00" || saved.QuietHours.End != "08:00" || saved.QuietHours.Timezone != "Asia/Shanghai" {
		t.Fatalf("quiet hours not normalized: %+v", saved.QuietHours)
	}
	if saved.LookaheadHours != 24 || !saved.IncludeOverdue {
		t.Fatalf("defaults unexpected: %+v", saved)
	}

	// Empty audience defaults to family. Digest requires and normalizes send_times.
	digest := validPolicyInput()
	digest.Event = types.NotificationEventDigest
	digest.Audience = types.NotificationAudience{}
	digest.LookaheadHours = 0
	digest.IncludeOverdue = true
	digest.SendTimes = []string{"18:00", "09:00", "18:00"}
	digest.QuietHours = types.NotificationQuietHours{}
	digestSaved, err := svc.PutPolicy(ownerCtx, digest)
	if err != nil {
		t.Fatalf("PutPolicy digest: %v", err)
	}
	if digestSaved.Audience.Type != types.NotificationAudienceFamily || digestSaved.LookaheadHours != 24 || len(digestSaved.SendTimes) != 2 || digestSaved.SendTimes[0] != "09:00" || digestSaved.SendTimes[1] != "18:00" {
		t.Fatalf("digest policy = %+v", digestSaved)
	}

	// Group scope requires owner/admin and a same-family group.
	groupPolicy := validPolicyInput()
	groupPolicy.ScopeType = types.NotificationScopeGroup
	groupPolicy.ScopeID = groupID
	groupPolicy.Event = types.NotificationEventTodoDueSoon
	groupPolicy.QuietHours = types.NotificationQuietHours{}
	if _, err := svc.PutPolicy(ownerCtx, groupPolicy); err != nil {
		t.Fatalf("PutPolicy group: %v", err)
	}

	// Task scope follows task setting permissions (member allowed).
	taskPolicy := validPolicyInput()
	taskPolicy.ScopeType = types.NotificationScopeTask
	taskPolicy.ScopeID = root.ID
	taskPolicy.Event = types.NotificationEventTodoCompleted
	taskPolicy.QuietHours = types.NotificationQuietHours{}
	if _, err := svc.PutPolicy(memberCtx, taskPolicy); err != nil {
		t.Fatalf("PutPolicy task by member: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*types.NotificationPolicyInput)
	}{
		{"invalid scope type", func(in *types.NotificationPolicyInput) { in.ScopeType = "device" }},
		{"family with scope id", func(in *types.NotificationPolicyInput) { in.ScopeID = uuid.NewString() }},
		{"unknown event", func(in *types.NotificationPolicyInput) { in.Event = "todo.unknown" }},
		{"empty channel id", func(in *types.NotificationPolicyInput) { in.ChannelIDs = []string{" "} }},
		{"unknown channel id", func(in *types.NotificationPolicyInput) { in.ChannelIDs = []string{uuid.NewString()} }},
		{"cross family channel", func(in *types.NotificationPolicyInput) { in.ChannelIDs = []string{otherChannel.ID} }},
		{"invalid audience type", func(in *types.NotificationPolicyInput) { in.Audience = types.NotificationAudience{Type: "everyone"} }},
		{"users audience empty", func(in *types.NotificationPolicyInput) {
			in.Audience = types.NotificationAudience{Type: types.NotificationAudienceUsers}
		}},
		{"users audience empty id", func(in *types.NotificationPolicyInput) {
			in.Audience = types.NotificationAudience{Type: types.NotificationAudienceUsers, UserIDs: []string{""}}
		}},
		{"users audience non-member", func(in *types.NotificationPolicyInput) {
			in.Audience = types.NotificationAudience{Type: types.NotificationAudienceUsers, UserIDs: []string{uuid.NewString()}}
		}},
		{"users audience pending member", func(in *types.NotificationPolicyInput) {
			in.Audience = types.NotificationAudience{Type: types.NotificationAudienceUsers, UserIDs: []string{pendingID}}
		}},
		{"users audience other family", func(in *types.NotificationPolicyInput) {
			in.Audience = types.NotificationAudience{Type: types.NotificationAudienceUsers, UserIDs: []string{otherOwnerID}}
		}},
		{"non-users audience with ids", func(in *types.NotificationPolicyInput) {
			in.Audience = types.NotificationAudience{Type: types.NotificationAudienceFamily, UserIDs: []string{ownerID}}
		}},
		{"quiet hours enabled without start", func(in *types.NotificationPolicyInput) {
			in.QuietHours = types.NotificationQuietHours{Enabled: true, End: "08:00"}
		}},
		{"quiet hours enabled without end", func(in *types.NotificationPolicyInput) {
			in.QuietHours = types.NotificationQuietHours{Enabled: true, Start: "22:00"}
		}},
		{"quiet hours same start end", func(in *types.NotificationPolicyInput) {
			in.QuietHours = types.NotificationQuietHours{Enabled: true, Start: "22:00", End: "22:00"}
		}},
		{"quiet hours invalid start", func(in *types.NotificationPolicyInput) {
			in.QuietHours = types.NotificationQuietHours{Enabled: true, Start: "9:00", End: "08:00"}
		}},
		{"quiet hours invalid end", func(in *types.NotificationPolicyInput) {
			in.QuietHours = types.NotificationQuietHours{Enabled: true, Start: "22:00", End: "24:00"}
		}},
		{"quiet hours invalid timezone", func(in *types.NotificationPolicyInput) {
			in.QuietHours = types.NotificationQuietHours{Enabled: true, Start: "22:00", End: "08:00", Timezone: "Mars/Olympus"}
		}},
		{"digest without send times", func(in *types.NotificationPolicyInput) {
			in.Event = types.NotificationEventDigest
			in.SendTimes = nil
		}},
		{"digest invalid send time hour", func(in *types.NotificationPolicyInput) {
			in.Event = types.NotificationEventDigest
			in.SendTimes = []string{"25:00"}
		}},
		{"digest invalid send time minute", func(in *types.NotificationPolicyInput) {
			in.Event = types.NotificationEventDigest
			in.SendTimes = []string{"09:60"}
		}},
		{"digest malformed send time", func(in *types.NotificationPolicyInput) {
			in.Event = types.NotificationEventDigest
			in.SendTimes = []string{"9:00"}
		}},
		{"digest empty send time", func(in *types.NotificationPolicyInput) {
			in.Event = types.NotificationEventDigest
			in.SendTimes = []string{" "}
		}},
		{"non digest with send times", func(in *types.NotificationPolicyInput) {
			in.SendTimes = []string{"09:00"}
		}},
		{"lookahead negative", func(in *types.NotificationPolicyInput) { in.LookaheadHours = -1 }},
		{"lookahead too large", func(in *types.NotificationPolicyInput) { in.LookaheadHours = 169 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := validPolicyInput()
			input.ChannelIDs = []string{c1.ID}
			tc.mutate(&input)
			_, err := svc.PutPolicy(ownerCtx, input)
			assertAppErrKind(t, err, apperr.KindValidation)
		})
	}

	missingGroup := validPolicyInput()
	missingGroup.ScopeType = types.NotificationScopeGroup
	missingGroup.ScopeID = uuid.NewString()
	if _, err := svc.PutPolicy(ownerCtx, missingGroup); err == nil {
		t.Fatal("missing group policy should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindNotFound)
	}
	otherGroup := validPolicyInput()
	otherGroup.ScopeType = types.NotificationScopeGroup
	otherGroup.ScopeID = otherGroupID
	if _, err := svc.PutPolicy(ownerCtx, otherGroup); err == nil {
		t.Fatal("cross-family group policy should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindNotFound)
	}
	missingTask := validPolicyInput()
	missingTask.ScopeType = types.NotificationScopeTask
	missingTask.ScopeID = uuid.NewString()
	if _, err := svc.PutPolicy(memberCtx, missingTask); err == nil {
		t.Fatal("missing task policy should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindNotFound)
	}
	otherTask := validPolicyInput()
	otherTask.ScopeType = types.NotificationScopeTask
	otherTask.ScopeID = otherRoot.ID
	if _, err := svc.PutPolicy(memberCtx, otherTask); err == nil {
		t.Fatal("cross-family task policy should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindNotFound)
	}
}

func TestNotificationPolicy_PermissionsAndIsolation(t *testing.T) {
	svc, _, _, db := newNotificationTestEnv(t)
	plugin := registerNotificationFake(t, &fakeNotificationPlugin{})
	famID := uuid.NewString()
	ownerID := uuid.NewString()
	adminID := uuid.NewString()
	memberID := uuid.NewString()
	seedPolicyFamily(t, db, famID, "UTC")
	addPolicyMember(t, db, famID, ownerID, "owner", "active", "Owner", "owner@example.com", "")
	addPolicyMember(t, db, famID, adminID, "admin", "active", "Admin", "admin@example.com", "")
	addPolicyMember(t, db, famID, memberID, "member", "active", "Member", "member@example.com", "")
	otherFamID := uuid.NewString()
	otherOwnerID := uuid.NewString()
	seedPolicyFamily(t, db, otherFamID, "UTC")
	addPolicyMember(t, db, otherFamID, otherOwnerID, "owner", "active", "Other", "other@example.com", "")

	ownerCtx := ctxWithUserFamily(ownerID, famID)
	adminCtx := ctxWithUserFamily(adminID, famID)
	memberCtx := ctxWithUserFamily(memberID, famID)
	otherCtx := ctxWithUserFamily(otherOwnerID, otherFamID)
	c1, err := svc.CreateChannel(ownerCtx, validNotificationChannelInput(plugin.name))
	if err != nil {
		t.Fatalf("create channel: %v", err)
	}
	root := createRootTask(t, db, map[string]any{"family_id": famID})
	groupID := uuid.NewString()
	seedPolicyGroup(t, db, famID, groupID, ownerID, []string{ownerID})

	familyPolicy := validPolicyInput()
	familyPolicy.ChannelIDs = []string{c1.ID}
	savedFamily, err := svc.PutPolicy(ownerCtx, familyPolicy)
	if err != nil {
		t.Fatalf("owner PutPolicy family: %v", err)
	}

	memberFamily := validPolicyInput()
	memberFamily.ChannelIDs = []string{c1.ID}
	if _, err := svc.PutPolicy(memberCtx, memberFamily); err == nil {
		t.Fatal("member should not write family policy")
	} else {
		assertAppErrKind(t, err, apperr.KindForbidden)
	}
	memberGroup := validPolicyInput()
	memberGroup.ScopeType = types.NotificationScopeGroup
	memberGroup.ScopeID = groupID
	memberGroup.ChannelIDs = []string{c1.ID}
	if _, err := svc.PutPolicy(memberCtx, memberGroup); err == nil {
		t.Fatal("member should not write group policy")
	} else {
		assertAppErrKind(t, err, apperr.KindForbidden)
	}

	adminGroup := validPolicyInput()
	adminGroup.ScopeType = types.NotificationScopeGroup
	adminGroup.ScopeID = groupID
	adminGroup.Event = types.NotificationEventTodoDueSoon
	adminGroup.ChannelIDs = []string{c1.ID}
	savedGroup, err := svc.PutPolicy(adminCtx, adminGroup)
	if err != nil {
		t.Fatalf("admin PutPolicy group: %v", err)
	}

	taskPolicy := validPolicyInput()
	taskPolicy.ScopeType = types.NotificationScopeTask
	taskPolicy.ScopeID = root.ID
	taskPolicy.Event = types.NotificationEventTodoCompleted
	taskPolicy.ChannelIDs = []string{c1.ID}
	savedTask, err := svc.PutPolicy(memberCtx, taskPolicy)
	if err != nil {
		t.Fatalf("member PutPolicy task: %v", err)
	}

	listed, err := svc.ListPolicies(memberCtx)
	if err != nil {
		t.Fatalf("member ListPolicies: %v", err)
	}
	if len(listed) != 3 {
		t.Fatalf("ListPolicies len = %d, want 3: %+v", len(listed), listed)
	}
	otherList, err := svc.ListPolicies(otherCtx)
	if err != nil || len(otherList) != 0 {
		t.Fatalf("other family ListPolicies = %+v err=%v", otherList, err)
	}
	if err := svc.DeletePolicy(otherCtx, savedFamily.ID); err == nil {
		t.Fatal("cross-family delete should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindNotFound)
	}
	if err := svc.DeletePolicy(memberCtx, savedFamily.ID); err == nil {
		t.Fatal("member should not delete family policy")
	} else {
		assertAppErrKind(t, err, apperr.KindForbidden)
	}
	if err := svc.DeletePolicy(memberCtx, savedGroup.ID); err == nil {
		t.Fatal("member should not delete group policy")
	} else {
		assertAppErrKind(t, err, apperr.KindForbidden)
	}
	if err := svc.DeletePolicy(memberCtx, savedTask.ID); err != nil {
		t.Fatalf("member DeletePolicy task: %v", err)
	}
	if err := svc.DeletePolicy(adminCtx, savedGroup.ID); err != nil {
		t.Fatalf("admin DeletePolicy group: %v", err)
	}
	if err := svc.DeletePolicy(ownerCtx, uuid.NewString()); err == nil {
		t.Fatal("deleting unknown policy should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindNotFound)
	}
	if err := svc.DeletePolicy(ownerCtx, savedFamily.ID); err != nil {
		t.Fatalf("owner DeletePolicy family: %v", err)
	}
}

func TestNotificationService_ResolveEffectivePolicyPrecedence(t *testing.T) {
	svc, _, _, db := newNotificationTestEnv(t)
	plugin := registerNotificationFake(t, &fakeNotificationPlugin{})
	famID := uuid.NewString()
	ownerID := uuid.NewString()
	seedPolicyFamily(t, db, famID, "UTC")
	addPolicyMember(t, db, famID, ownerID, "owner", "active", "Owner", "owner@example.com", "")
	ownerCtx := ctxWithUserFamily(ownerID, famID)
	c1, err := svc.CreateChannel(ownerCtx, validNotificationChannelInput(plugin.name))
	if err != nil {
		t.Fatalf("create channel: %v", err)
	}
	root := createRootTask(t, db, map[string]any{"family_id": famID})
	groupID := uuid.NewString()
	seedPolicyGroup(t, db, famID, groupID, ownerID, []string{ownerID})

	put := func(scopeType, scopeID string, enabled bool, channelID string) *types.NotificationPolicy {
		t.Helper()
		input := validPolicyInput()
		input.ScopeType = scopeType
		input.ScopeID = scopeID
		input.Event = types.NotificationEventTodoDueSoon
		input.Enabled = enabled
		input.ChannelIDs = []string{channelID}
		input.QuietHours = types.NotificationQuietHours{}
		policy, err := svc.PutPolicy(ownerCtx, input)
		if err != nil {
			t.Fatalf("PutPolicy %s/%s: %v", scopeType, scopeID, err)
		}
		return policy
	}

	familyPolicy := put(types.NotificationScopeFamily, "", true, c1.ID)
	groupPolicy := put(types.NotificationScopeGroup, groupID, true, c1.ID)
	taskPolicy := put(types.NotificationScopeTask, root.ID, true, c1.ID)

	resolved, err := svc.ResolveEffectivePolicy(famID, root.ID, groupID, types.NotificationEventTodoDueSoon)
	if err != nil || resolved == nil || resolved.ID != taskPolicy.ID || resolved.ScopeType != types.NotificationScopeTask {
		t.Fatalf("task should win: %+v err=%v", resolved, err)
	}
	resolved, err = svc.ResolveEffectivePolicy(famID, "", groupID, types.NotificationEventTodoDueSoon)
	if err != nil || resolved == nil || resolved.ID != groupPolicy.ID || resolved.ScopeType != types.NotificationScopeGroup {
		t.Fatalf("group should win: %+v err=%v", resolved, err)
	}
	resolved, err = svc.ResolveEffectivePolicy(famID, "", "", types.NotificationEventTodoDueSoon)
	if err != nil || resolved == nil || resolved.ID != familyPolicy.ID || resolved.ScopeType != types.NotificationScopeFamily {
		t.Fatalf("family should win: %+v err=%v", resolved, err)
	}

	put(types.NotificationScopeTask, root.ID, false, c1.ID)
	resolved, err = svc.ResolveEffectivePolicy(famID, root.ID, groupID, types.NotificationEventTodoDueSoon)
	if err != nil || resolved == nil || resolved.ScopeType != types.NotificationScopeTask || resolved.Enabled {
		t.Fatalf("disabled task policy should override: %+v err=%v", resolved, err)
	}

	if err := svc.DeletePolicy(ownerCtx, taskPolicy.ID); err != nil {
		t.Fatalf("delete task policy: %v", err)
	}
	resolved, err = svc.ResolveEffectivePolicy(famID, root.ID, groupID, types.NotificationEventTodoDueSoon)
	if err != nil || resolved == nil || resolved.ID != groupPolicy.ID {
		t.Fatalf("group should resolve after task delete: %+v err=%v", resolved, err)
	}
	if err := svc.DeletePolicy(ownerCtx, groupPolicy.ID); err != nil {
		t.Fatalf("delete group policy: %v", err)
	}
	resolved, err = svc.ResolveEffectivePolicy(famID, root.ID, groupID, types.NotificationEventTodoDueSoon)
	if err != nil || resolved == nil || resolved.ID != familyPolicy.ID {
		t.Fatalf("family should resolve after group delete: %+v err=%v", resolved, err)
	}
	if err := svc.DeletePolicy(ownerCtx, familyPolicy.ID); err != nil {
		t.Fatalf("delete family policy: %v", err)
	}
	resolved, err = svc.ResolveEffectivePolicy(famID, root.ID, groupID, types.NotificationEventTodoDueSoon)
	if err != nil || resolved != nil {
		t.Fatalf("no policy should resolve to nil: %+v err=%v", resolved, err)
	}
	if resolved, err := svc.ResolveEffectivePolicy(famID, root.ID, groupID, types.NotificationEventTodoOverdue); err != nil || resolved != nil {
		t.Fatalf("other event should resolve to nil: %+v err=%v", resolved, err)
	}

	if _, err := svc.ResolveEffectivePolicy("", "", "", types.NotificationEventTodoCreated); err == nil {
		t.Fatal("empty family should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindValidation)
	}
	if _, err := svc.ResolveEffectivePolicy(famID, "", "", "bad.event"); err == nil {
		t.Fatal("invalid event should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindValidation)
	}
}

func TestNotificationService_ResolveAudience(t *testing.T) {
	svc, _, _, db := newNotificationTestEnv(t)
	famID := uuid.NewString()
	ownerID := uuid.NewString()
	memberID := uuid.NewString()
	pendingID := uuid.NewString()
	noEmailID := uuid.NewString()
	groupOnlyPendingID := uuid.NewString()
	otherUserID := uuid.NewString()
	seedPolicyFamily(t, db, famID, "UTC")
	addPolicyMember(t, db, famID, ownerID, "owner", "active", "Owner", "owner@example.com", "13800000001")
	addPolicyMember(t, db, famID, memberID, "member", "active", "Member", "member@example.com", "13800000002")
	addPolicyMember(t, db, famID, pendingID, "member", "pending", "Pending", "pending@example.com", "")
	addPolicyMember(t, db, famID, noEmailID, "member", "active", "NoEmail", "", "")
	addPolicyMember(t, db, famID, groupOnlyPendingID, "member", "pending", "GroupPending", "gp@example.com", "")
	addPolicyMember(t, db, uuid.NewString(), otherUserID, "owner", "active", "Other", "other@example.com", "")

	groupID := uuid.NewString()
	seedPolicyGroup(t, db, famID, groupID, ownerID, []string{ownerID, memberID, groupOnlyPendingID})
	otherGroupID := uuid.NewString()
	seedPolicyGroup(t, db, famID, otherGroupID, otherUserID, []string{otherUserID})

	target := types.NotificationTarget{FamilyID: famID, GroupID: groupID, CreatorID: ownerID, AssigneeID: memberID}

	familyRecipients, err := svc.resolveAudience(famID, types.NotificationAudience{Type: types.NotificationAudienceFamily}, target)
	if err != nil {
		t.Fatalf("resolve family: %v", err)
	}
	if len(familyRecipients) != 3 {
		t.Fatalf("family recipients = %+v, want 3 active members", familyRecipients)
	}
	byID := map[string]notification.Recipient{}
	for _, r := range familyRecipients {
		byID[r.UserID] = r
	}
	if _, exists := byID[pendingID]; exists {
		t.Fatal("pending family member should be excluded")
	}
	ownerRecipient, exists := byID[ownerID]
	if !exists || ownerRecipient.DisplayName != "Owner" || ownerRecipient.Email != "owner@example.com" || ownerRecipient.Phone != "13800000001" {
		t.Fatalf("owner recipient = %+v", ownerRecipient)
	}
	if _, exists := byID[noEmailID]; !exists {
		t.Fatal("active member without email should still be a recipient")
	}

	// Empty audience type defaults to family.
	defaultRecipients, err := svc.resolveAudience(famID, types.NotificationAudience{}, target)
	if err != nil || len(defaultRecipients) != 3 {
		t.Fatalf("default audience = %+v err=%v", defaultRecipients, err)
	}

	groupRecipients, err := svc.resolveAudience(famID, types.NotificationAudience{Type: types.NotificationAudienceGroup}, target)
	if err != nil {
		t.Fatalf("resolve group: %v", err)
	}
	if len(groupRecipients) != 2 || groupRecipients[0].UserID != ownerID || groupRecipients[1].UserID != memberID {
		t.Fatalf("group recipients = %+v, want active family group members only", groupRecipients)
	}
	if recipients, err := svc.resolveAudience(famID, types.NotificationAudience{Type: types.NotificationAudienceGroup}, types.NotificationTarget{FamilyID: famID}); err != nil || len(recipients) != 0 {
		t.Fatalf("group audience without group context = %+v err=%v", recipients, err)
	}
	if recipients, err := svc.resolveAudience(famID, types.NotificationAudience{Type: types.NotificationAudienceGroup}, types.NotificationTarget{FamilyID: famID, GroupID: otherGroupID}); err != nil || len(recipients) != 0 {
		t.Fatalf("group audience other family group = %+v err=%v", recipients, err)
	}

	creatorRecipients, err := svc.resolveAudience(famID, types.NotificationAudience{Type: types.NotificationAudienceCreator}, types.NotificationTarget{FamilyID: famID, CreatorID: memberID})
	if err != nil || len(creatorRecipients) != 1 || creatorRecipients[0].UserID != memberID {
		t.Fatalf("creator recipients = %+v err=%v", creatorRecipients, err)
	}
	assigneeRecipients, err := svc.resolveAudience(famID, types.NotificationAudience{Type: types.NotificationAudienceAssignee}, target)
	if err != nil || len(assigneeRecipients) != 1 || assigneeRecipients[0].UserID != memberID {
		t.Fatalf("assignee recipients = %+v err=%v", assigneeRecipients, err)
	}
	fallbackAssignee, err := svc.resolveAudience(famID, types.NotificationAudience{Type: types.NotificationAudienceAssignee}, types.NotificationTarget{FamilyID: famID, CreatorID: ownerID})
	if err != nil || len(fallbackAssignee) != 1 || fallbackAssignee[0].UserID != ownerID {
		t.Fatalf("assignee fallback recipients = %+v err=%v", fallbackAssignee, err)
	}
	inactiveAssignee, err := svc.resolveAudience(famID, types.NotificationAudience{Type: types.NotificationAudienceAssignee}, types.NotificationTarget{FamilyID: famID, CreatorID: ownerID, AssigneeID: pendingID})
	if err != nil || len(inactiveAssignee) != 1 || inactiveAssignee[0].UserID != ownerID {
		t.Fatalf("inactive assignee should fallback to creator: %+v err=%v", inactiveAssignee, err)
	}

	userRecipients, err := svc.resolveAudience(famID, types.NotificationAudience{Type: types.NotificationAudienceUsers, UserIDs: []string{memberID, memberID, ownerID}}, target)
	if err != nil || len(userRecipients) != 2 || userRecipients[0].UserID != memberID || userRecipients[1].UserID != ownerID {
		t.Fatalf("users recipients = %+v err=%v", userRecipients, err)
	}
	if recipients, err := svc.resolveAudience(famID, types.NotificationAudience{Type: types.NotificationAudienceUsers, UserIDs: []string{pendingID, otherUserID}}, target); err != nil || len(recipients) != 0 {
		t.Fatalf("inactive/other users should be filtered: %+v err=%v", recipients, err)
	}
	if _, err := svc.resolveAudience(famID, types.NotificationAudience{Type: "bad"}, target); err == nil {
		t.Fatal("invalid audience type should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindValidation)
	}
}

func TestNotificationService_SendForEventRoutingAndFallback(t *testing.T) {
	svc, _, _, db := newNotificationTestEnv(t)
	plugin := registerNotificationFake(t, &fakeNotificationPlugin{
		send: func(_ context.Context, _ notification.Message, cfg map[string]any) error {
			if cfg["fail"] == true {
				return &fakeSendError{}
			}
			return nil
		},
	})
	famID := uuid.NewString()
	ownerID := uuid.NewString()
	memberID := uuid.NewString()
	seedPolicyFamily(t, db, famID, "UTC")
	addPolicyMember(t, db, famID, ownerID, "owner", "active", "Owner", "owner@example.com", "")
	addPolicyMember(t, db, famID, memberID, "member", "active", "Member", "member@example.com", "")
	ownerCtx := ctxWithUserFamily(ownerID, famID)
	c1, err := svc.CreateChannel(ownerCtx, types.NotificationChannelInput{Name: "c1", Channel: plugin.name, Enabled: true, Config: map[string]any{"required": "ok"}})
	if err != nil {
		t.Fatalf("create c1: %v", err)
	}
	c2, err := svc.CreateChannel(ownerCtx, types.NotificationChannelInput{Name: "c2", Channel: plugin.name, Enabled: true, Config: map[string]any{"required": "ok"}})
	if err != nil {
		t.Fatalf("create c2: %v", err)
	}
	failing, err := svc.CreateChannel(ownerCtx, types.NotificationChannelInput{Name: "failing", Channel: plugin.name, Enabled: true, Config: map[string]any{"required": "ok", "fail": true}})
	if err != nil {
		t.Fatalf("create failing: %v", err)
	}
	root := createRootTask(t, db, map[string]any{"family_id": famID})
	groupID := uuid.NewString()
	seedPolicyGroup(t, db, famID, groupID, ownerID, []string{ownerID, memberID})

	policyInput := validPolicyInput()
	policyInput.ChannelIDs = []string{c1.ID, c2.ID}
	policyInput.Audience = types.NotificationAudience{Type: types.NotificationAudienceUsers, UserIDs: []string{memberID}}
	policyInput.QuietHours = types.NotificationQuietHours{}
	policy, err := svc.PutPolicy(ownerCtx, policyInput)
	if err != nil {
		t.Fatalf("PutPolicy: %v", err)
	}

	msg := notification.Message{Title: "任务提醒", Content: "内容"}
	target := types.NotificationTarget{FamilyID: famID, TaskID: root.ID, GroupID: groupID, CreatorID: ownerID, AssigneeID: memberID}
	results, err := svc.SendForEvent(context.Background(), types.NotificationEventTodoCreated, target, msg)
	if err != nil {
		t.Fatalf("SendForEvent: %v", err)
	}
	if len(results) != 2 || !results[0].Success || !results[1].Success {
		t.Fatalf("SendForEvent results = %+v", results)
	}
	calls := plugin.Calls()
	if len(calls) != 2 {
		t.Fatalf("plugin calls = %d, want 2", len(calls))
	}
	for _, call := range calls {
		if len(call.message.Recipients) != 1 || call.message.Recipients[0].UserID != memberID || call.message.Recipients[0].Email != "member@example.com" {
			t.Fatalf("message recipients = %+v", call.message.Recipients)
		}
		if call.message.Title != "任务提醒" || call.message.Content != "内容" {
			t.Fatalf("message payload = %+v", call.message)
		}
	}

	// A failing channel does not block the other and aggregates an error.
	resetFakeNotificationCalls(plugin)
	policyInput.ChannelIDs = []string{c1.ID, failing.ID}
	if _, err := svc.PutPolicy(ownerCtx, policyInput); err != nil {
		t.Fatalf("update policy with failing channel: %v", err)
	}
	results, err = svc.SendForEvent(context.Background(), types.NotificationEventTodoCreated, target, msg)
	if err == nil || !strings.Contains(err.Error(), "fake send failure") {
		t.Fatalf("SendForEvent failure error = %v", err)
	}
	if len(results) != 2 || !results[0].Success || results[1].Success {
		t.Fatalf("partial failure results = %+v", results)
	}
	if len(plugin.Calls()) != 2 {
		t.Fatalf("both channels should still be attempted: %+v", plugin.Calls())
	}

	// Disabled policy stays silent.
	resetFakeNotificationCalls(plugin)
	policyInput.Enabled = false
	if _, err := svc.PutPolicy(ownerCtx, policyInput); err != nil {
		t.Fatalf("disable policy: %v", err)
	}
	results, err = svc.SendForEvent(context.Background(), types.NotificationEventTodoCreated, target, msg)
	if err != nil || len(results) != 0 || len(plugin.Calls()) != 0 {
		t.Fatalf("disabled policy should be silent: results=%+v err=%v calls=%d", results, err, len(plugin.Calls()))
	}

	// Enabled policy with empty channels sends nothing.
	policyInput.Enabled = true
	policyInput.ChannelIDs = []string{}
	if _, err := svc.PutPolicy(ownerCtx, policyInput); err != nil {
		t.Fatalf("clear policy channels: %v", err)
	}
	results, err = svc.SendForEvent(context.Background(), types.NotificationEventTodoCreated, target, msg)
	if err != nil || len(results) != 0 {
		t.Fatalf("empty channel policy = %+v err=%v", results, err)
	}

	// Audience resolving to zero recipients sends nothing.
	policyInput.ChannelIDs = []string{c1.ID}
	policyInput.Audience = types.NotificationAudience{Type: types.NotificationAudienceUsers, UserIDs: []string{memberID}}
	if _, err := svc.PutPolicy(ownerCtx, policyInput); err != nil {
		t.Fatalf("restore policy: %v", err)
	}
	if err := db.Model(&model.FamilyMemberModel{}).Where("family_id = ? AND user_id = ?", famID, memberID).Update("status", "pending").Error; err != nil {
		t.Fatalf("deactivate member: %v", err)
	}
	resetFakeNotificationCalls(plugin)
	results, err = svc.SendForEvent(context.Background(), types.NotificationEventTodoCreated, target, msg)
	if err != nil || len(results) != 0 || len(plugin.Calls()) != 0 {
		t.Fatalf("empty audience should be silent: results=%+v err=%v calls=%d", results, err, len(plugin.Calls()))
	}
	if err := db.Model(&model.FamilyMemberModel{}).Where("family_id = ? AND user_id = ?", famID, memberID).Update("status", "active").Error; err != nil {
		t.Fatalf("reactivate member: %v", err)
	}

	// No policy for the event falls back to legacy settings-based Send.
	if _, err := svc.PutFamilySetting(ownerCtx, types.NotificationSettingInput{Enabled: true, ChannelIDs: []string{c2.ID}}); err != nil {
		t.Fatalf("put legacy setting: %v", err)
	}
	resetFakeNotificationCalls(plugin)
	results, err = svc.SendForEvent(context.Background(), types.NotificationEventTodoCompleted, target, msg)
	if err != nil || len(results) != 1 || !results[0].Success {
		t.Fatalf("legacy fallback results = %+v err=%v", results, err)
	}
	calls = plugin.Calls()
	if len(calls) != 1 || calls[0].config["required"] != "ok" || len(calls[0].message.Recipients) != 0 {
		t.Fatalf("legacy fallback calls = %+v", calls)
	}

	// A policy takes precedence over legacy settings.
	override := validPolicyInput()
	override.Event = types.NotificationEventTodoCompleted
	override.ChannelIDs = []string{c1.ID}
	override.QuietHours = types.NotificationQuietHours{}
	if _, err := svc.PutPolicy(ownerCtx, override); err != nil {
		t.Fatalf("put override policy: %v", err)
	}
	resetFakeNotificationCalls(plugin)
	results, err = svc.SendForEvent(context.Background(), types.NotificationEventTodoCompleted, target, msg)
	if err != nil || len(results) != 1 || len(plugin.Calls()) != 1 {
		t.Fatalf("policy override results = %+v err=%v calls=%d", results, err, len(plugin.Calls()))
	}
	if plugin.Calls()[0].config["required"] != "ok" {
		t.Fatalf("expected c1 to be used, got config %+v", plugin.Calls()[0].config)
	}

	// Task policy takes precedence in SendForEvent.
	taskOverride := validPolicyInput()
	taskOverride.ScopeType = types.NotificationScopeTask
	taskOverride.ScopeID = root.ID
	taskOverride.Event = types.NotificationEventTodoDueSoon
	taskOverride.ChannelIDs = []string{c2.ID}
	taskOverride.QuietHours = types.NotificationQuietHours{}
	if _, err := svc.PutPolicy(ownerCtx, taskOverride); err != nil {
		t.Fatalf("put task policy: %v", err)
	}
	resetFakeNotificationCalls(plugin)
	results, err = svc.SendForEvent(context.Background(), types.NotificationEventTodoDueSoon, target, msg)
	if err != nil || len(results) != 1 {
		t.Fatalf("task policy results = %+v err=%v", results, err)
	}

	if _, err := svc.SendForEvent(context.Background(), "bad.event", target, msg); err == nil {
		t.Fatal("invalid event should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindValidation)
	}
	if _, err := svc.SendForEvent(context.Background(), types.NotificationEventTodoCreated, types.NotificationTarget{}, msg); err == nil {
		t.Fatal("empty family target should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindValidation)
	}
	_ = policy
}

type fakeSendError struct{}

func (e *fakeSendError) Error() string { return "fake send failure" }

func TestNotificationService_QuietHours(t *testing.T) {
	svc, repo, _, db := newNotificationTestEnv(t)
	plugin := registerNotificationFake(t, &fakeNotificationPlugin{})
	famID := uuid.NewString()
	ownerID := uuid.NewString()
	seedPolicyFamily(t, db, famID, "Asia/Shanghai")
	addPolicyMember(t, db, famID, ownerID, "owner", "active", "Owner", "owner@example.com", "")
	ownerCtx := ctxWithUserFamily(ownerID, famID)
	c1, err := svc.CreateChannel(ownerCtx, validNotificationChannelInput(plugin.name))
	if err != nil {
		t.Fatalf("create channel: %v", err)
	}
	target := types.NotificationTarget{FamilyID: famID, CreatorID: ownerID}
	msg := notification.Message{Title: "提醒", Content: "内容"}

	putPolicy := func(quietHours types.NotificationQuietHours) {
		t.Helper()
		input := validPolicyInput()
		input.ChannelIDs = []string{c1.ID}
		input.Audience = types.NotificationAudience{Type: types.NotificationAudienceCreator}
		input.QuietHours = quietHours
		if _, err := svc.PutPolicy(ownerCtx, input); err != nil {
			t.Fatalf("PutPolicy: %v", err)
		}
	}

	putPolicy(types.NotificationQuietHours{Enabled: true, Start: "22:00", End: "08:00"})
	assertQuiet := func(name string, utc time.Time, wantCalls int) {
		t.Helper()
		resetFakeNotificationCalls(plugin)
		svc.now = func() time.Time { return utc }
		results, err := svc.SendForEvent(context.Background(), types.NotificationEventTodoCreated, target, msg)
		if err != nil {
			t.Fatalf("%s: SendForEvent: %v", name, err)
		}
		if len(plugin.Calls()) != wantCalls || len(results) != wantCalls {
			t.Fatalf("%s: calls=%d results=%d want=%d", name, len(plugin.Calls()), len(results), wantCalls)
		}
	}

	// Asia/Shanghai is UTC+8: 15:00 UTC = 23:00 local (quiet), 00:00 UTC = 08:00 local (allowed).
	assertQuiet("23:00 local inside wrap window", time.Date(2026, 1, 1, 15, 0, 0, 0, time.UTC), 0)
	assertQuiet("00:00 local inside wrap window", time.Date(2026, 1, 1, 16, 0, 0, 0, time.UTC), 0)
	assertQuiet("07:59 local inside wrap window", time.Date(2026, 1, 1, 23, 59, 0, 0, time.UTC), 0)
	assertQuiet("08:00 local boundary allowed", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), 1)
	assertQuiet("22:00 local boundary quiet", time.Date(2026, 1, 1, 14, 0, 0, 0, time.UTC), 0)
	assertQuiet("21:59 local allowed", time.Date(2026, 1, 1, 13, 59, 0, 0, time.UTC), 1)

	// Explicit timezone overrides family timezone.
	putPolicy(types.NotificationQuietHours{Enabled: true, Start: "22:00", End: "08:00", Timezone: "UTC"})
	assertQuiet("UTC window allows 23:00 Shanghai", time.Date(2026, 1, 1, 15, 0, 0, 0, time.UTC), 1)
	assertQuiet("UTC window quiet at 23:00 UTC", time.Date(2026, 1, 1, 23, 0, 0, 0, time.UTC), 0)

	// Non-wrapping daytime window.
	putPolicy(types.NotificationQuietHours{Enabled: true, Start: "09:00", End: "17:00", Timezone: "UTC"})
	assertQuiet("day window 08:59 allowed", time.Date(2026, 1, 1, 8, 59, 0, 0, time.UTC), 1)
	assertQuiet("day window 09:00 quiet", time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC), 0)
	assertQuiet("day window 10:00 quiet", time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC), 0)
	assertQuiet("day window 17:00 allowed", time.Date(2026, 1, 1, 17, 0, 0, 0, time.UTC), 1)

	// Disabled quiet hours never suppress.
	putPolicy(types.NotificationQuietHours{Enabled: false, Start: "22:00", End: "08:00"})
	assertQuiet("disabled quiet hours allow night send", time.Date(2026, 1, 1, 15, 0, 0, 0, time.UTC), 1)

	// Robustness: invalid persisted timezone surfaces a validation error.
	existing, err := repo.FindPolicy(famID, types.NotificationScopeFamily, "", types.NotificationEventTodoCreated)
	if err != nil {
		t.Fatalf("find policy: %v", err)
	}
	existing.QuietHours = `{"enabled":true,"start":"22:00","end":"08:00","timezone":"Bad/Zone"}`
	if _, err := repo.UpsertPolicy(existing); err != nil {
		t.Fatalf("store invalid quiet hours: %v", err)
	}
	if _, err := svc.SendForEvent(context.Background(), types.NotificationEventTodoCreated, target, msg); err == nil {
		t.Fatal("invalid persisted quiet hours should fail")
	} else {
		assertAppErrKind(t, err, apperr.KindValidation)
	}
}
