package service

import (
	"context"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/internal/requestctx"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

// newScopeTestDB migrates all models required by the family-scoping tests.
func newScopeTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := db.AutoMigrate(
		&model.UserModel{},
		&model.AccountModel{},
		&model.RoleModel{},
		&model.UserRoleModel{},
		&model.FamilyModel{},
		&model.FamilyMemberModel{},
		&model.FamilyGroupModel{},
		&model.FamilyGroupMemberModel{},
		&model.TaskModel{},
		&model.TodoModel{},
		&model.TaskLogModel{},
		&model.WebhookModel{},
		&model.HookLogModel{},
		&model.NotificationChannelModel{},
		&model.NotificationSettingModel{},
		&model.NotificationPolicyModel{},
		&model.ImageModel{},
		&model.FloorPlanModel{},
		&model.LocationModel{},
		&model.IcsFeedModel{},
		&model.ApiKeyModel{},
		&model.TaskTemplateModel{},
		&model.TaskTemplateSubscriptionModel{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func ctxWithUserFamily(userID, familyID string) context.Context {
	return requestctx.WithScope(context.Background(), requestctx.Scope{UserID: userID, FamilyID: familyID})
}

func ctxWithUser(userID string) context.Context {
	return requestctx.WithUserID(context.Background(), userID)
}

// ─── TaskService ─────────────────────────────────────────────────

func TestTaskService_CrossFamilyAccessDenied(t *testing.T) {
	db := newScopeTestDB(t)
	repo := repository.NewTaskRepo(db)
	familyRepo := repository.NewFamilyRepo(db)
	svc := &TaskService{taskOrchestrator: newTaskOrchestrator(repo, familyRepo)}

	root := createRootTask(t, db, map[string]any{"family_id": "family-a"})
	taskID := uuid.MustParse(root.ID)

	ownCtx := ctxWithUserFamily("user-a", "family-a")
	otherCtx := ctxWithUserFamily("user-b", "family-b")

	if _, err := svc.GetTask(ownCtx, taskID); err != nil {
		t.Fatalf("own family GetTask should succeed: %v", err)
	}
	if _, err := svc.GetTask(otherCtx, taskID); err == nil {
		t.Fatal("cross-family GetTask should fail")
	}
	if _, err := svc.GetTaskWithExtra(otherCtx, taskID); err == nil {
		t.Fatal("cross-family GetTaskWithExtra should fail")
	}

	if _, err := svc.Update(otherCtx, taskID, &types.UpdateTaskRequest{
		Task: &types.Task{Name: "hacked"},
	}); err == nil {
		t.Fatal("cross-family Update should fail")
	}
	if err := svc.Delete(otherCtx, taskID); err == nil {
		t.Fatal("cross-family Delete should fail")
	}
	if err := svc.Trigger(otherCtx, taskID); err == nil {
		t.Fatal("cross-family Trigger should fail")
	}
	if _, err := svc.GetTask(ownCtx, taskID); err != nil {
		t.Fatalf("task should still exist after rejected mutations: %v", err)
	}
}

// ─── TodoService ─────────────────────────────────────────────────

func TestTodoService_CrossFamilyAccessDenied(t *testing.T) {
	db := newScopeTestDB(t)
	repo := repository.NewTaskRepo(db)
	familyRepo := repository.NewFamilyRepo(db)
	svc := &TodoService{taskOrchestrator: newTaskOrchestrator(repo, familyRepo)}

	root := createRootTask(t, db, map[string]any{"family_id": "family-a"})
	todo := createTodo(t, db, map[string]any{"task_id": root.ID, "family_id": "family-a"})
	todoID := uuid.MustParse(todo.ID)
	otherCtx := ctxWithUserFamily("user-b", "family-b")

	if _, err := svc.GetTodo(otherCtx, todoID); err == nil {
		t.Fatal("cross-family GetTodo should fail")
	}
	if _, err := svc.GetTodoWithExtra(otherCtx, todoID); err == nil {
		t.Fatal("cross-family GetTodoWithExtra should fail")
	}
	if _, err := svc.CompleteTodo(otherCtx, todoID, &types.CompleteTodoRequest{
		Todo: &types.Todo{Status: string(types.TodoStatusDone)},
	}); err == nil {
		t.Fatal("cross-family CompleteTodo should fail")
	}

	var got model.TodoModel
	if err := db.First(&got, "id = ?", todo.ID).Error; err != nil {
		t.Fatalf("reload todo: %v", err)
	}
	if got.Status != string(types.TodoStatusPending) {
		t.Errorf("todo status changed after rejected completion: %s", got.Status)
	}
}

// ─── LogService ──────────────────────────────────────────────────

func TestLogService_CrossFamilyAccessDenied(t *testing.T) {
	db := newScopeTestDB(t)
	repo := repository.NewTaskRepo(db)
	svc := &LogService{repo: repo}

	root := createRootTask(t, db, map[string]any{"family_id": "family-a"})
	taskID := uuid.MustParse(root.ID)

	if _, err := svc.ListLogs(ctxWithUserFamily("user-b", "family-b"), taskID, 10, 0, false); err == nil {
		t.Fatal("cross-family ListLogs should fail")
	}
	if _, err := svc.ListLogs(ctxWithUserFamily("user-a", "family-a"), taskID, 10, 0, false); err != nil {
		t.Fatalf("own family ListLogs should succeed: %v", err)
	}
}

// ─── FloorPlanService / Location ─────────────────────────────────

func TestFloorPlanService_LocationCrossFamilyAccess(t *testing.T) {
	db := newScopeTestDB(t)
	repo := repository.NewFloorPlanRepo(db)
	svc := &FloorPlanService{repo: repo}

	loc := &repository.LocationModel{FamilyID: "family-a", Kind: "indoor", Name: "Kitchen", Color: "#3b82f6"}
	if err := repo.CreateLocation(loc); err != nil {
		t.Fatalf("create location: %v", err)
	}
	locID := uuid.MustParse(loc.ID)

	otherCtx := ctxWithUserFamily("user-b", "family-b")
	if _, err := svc.UpdateLocation(otherCtx, locID, &types.UpdateLocationRequest{Name: "hacked"}); err == nil {
		t.Fatal("cross-family UpdateLocation should fail")
	}
	if err := svc.DeleteLocation(otherCtx, locID); err == nil {
		t.Fatal("cross-family DeleteLocation should fail")
	}

	ownCtx := ctxWithUserFamily("user-a", "family-a")
	if _, err := svc.UpdateLocation(ownCtx, locID, &types.UpdateLocationRequest{Name: "Living"}); err != nil {
		t.Fatalf("own family UpdateLocation should succeed: %v", err)
	}
}

// ─── IcsService ──────────────────────────────────────────────────

func TestIcsService_CrossFamilyAccessDenied(t *testing.T) {
	db := newScopeTestDB(t)
	repo := repository.NewIcsRepo(db)
	svc := &IcsService{repo: repo}

	feed := &repository.IcsFeedModel{
		FamilyID:    "family-a",
		Name:        "feed-a",
		FilterDays:  7,
		FilterType:  "all",
		AuthType:    "api_key",
		AccessToken: "token-a",
		CreatedBy:   "user-a",
	}
	if err := repo.CreateFeed(feed); err != nil {
		t.Fatalf("create feed: %v", err)
	}

	if _, err := svc.Get("family-b", feed.ID); err == nil {
		t.Fatal("cross-family Get feed should fail")
	}
	if _, err := svc.Update("family-b", feed.ID, CreateIcsFeedInput{Name: "hacked", AuthType: "api_key"}); err == nil {
		t.Fatal("cross-family Update feed should fail")
	}
	if err := svc.Delete("family-b", feed.ID); err == nil {
		t.Fatal("cross-family Delete feed should fail")
	}
	if _, err := svc.Get("family-a", feed.ID); err != nil {
		t.Fatalf("own family Get feed should succeed: %v", err)
	}
}

// ─── TaskTemplateService subscriptions ───────────────────────────

func TestTaskTemplateService_SubscriptionScope(t *testing.T) {
	db := newScopeTestDB(t)
	repo := repository.NewTaskTemplateRepo(db)
	svc := &TaskTemplateService{repo: repo}

	familyA := uuid.New()
	familyB := uuid.New()
	ctx := ctxWithUserFamily("user-a", familyA.String())

	sub, err := svc.CreateSubscription(ctx, &familyA, &types.CreateSubscriptionRequest{
		ProviderCode: "http",
		URL:          "https://example.com/a.yaml",
		Name:         "A",
	})
	if err != nil {
		t.Fatalf("create subscription: %v", err)
	}

	newName := "hacked"
	if _, err := svc.UpdateSubscription(ctx, &familyB, sub.ID, &types.UpdateSubscriptionRequest{Name: &newName}); err == nil {
		t.Fatal("another family must not update the subscription")
	}
	if err := svc.DeleteSubscription(ctx, &familyB, sub.ID); err == nil {
		t.Fatal("another family must not delete the subscription")
	}
	if _, err := svc.RefreshSubscription(ctx, &familyB, sub.ID); err == nil {
		t.Fatal("another family must not refresh the subscription")
	}
	if err := svc.DeleteSubscription(ctx, nil, sub.ID); err == nil {
		t.Fatal("system-level scope must not touch a family subscription")
	}

	okName := "renamed"
	if _, err := svc.UpdateSubscription(ctx, &familyA, sub.ID, &types.UpdateSubscriptionRequest{Name: &okName}); err != nil {
		t.Fatalf("own family UpdateSubscription should succeed: %v", err)
	}
}

// ─── FamilyService member roles & groups ─────────────────────────

func TestFamilyService_UpdateMemberRolePermissions(t *testing.T) {
	db := newScopeTestDB(t)
	repo := repository.NewFamilyRepo(db)
	svc := &FamilyService{repo: repo}

	familyID := uuid.New()
	ownerID, adminID, memberID := uuid.New(), uuid.New(), uuid.New()
	members := []repository.FamilyMemberModel{
		{FamilyID: familyID.String(), UserID: ownerID.String(), Role: "owner", Status: "active"},
		{FamilyID: familyID.String(), UserID: adminID.String(), Role: "admin", Status: "active"},
		{FamilyID: familyID.String(), UserID: memberID.String(), Role: "member", Status: "active"},
	}
	for i := range members {
		if err := db.Create(&members[i]).Error; err != nil {
			t.Fatalf("seed member: %v", err)
		}
	}

	memberCtx := ctxWithUser(memberID.String())
	if err := svc.UpdateMemberRole(memberCtx, familyID, memberID, types.FamilyRoleOwner); err == nil {
		t.Fatal("plain member must not change roles")
	}

	adminCtx := ctxWithUser(adminID.String())
	if err := svc.UpdateMemberRole(adminCtx, familyID, memberID, types.FamilyRoleOwner); err == nil {
		t.Fatal("admin must not grant owner role")
	}
	if err := svc.UpdateMemberRole(adminCtx, familyID, memberID, types.FamilyRoleAdmin); err != nil {
		t.Fatalf("admin should promote member to admin: %v", err)
	}

	ownerCtx := ctxWithUser(ownerID.String())
	if err := svc.UpdateMemberRole(ownerCtx, familyID, memberID, types.FamilyRoleOwner); err != nil {
		t.Fatalf("owner should promote member: %v", err)
	}
	// Two owners now: demoting one is allowed.
	if err := svc.UpdateMemberRole(ownerCtx, familyID, memberID, types.FamilyRoleMember); err != nil {
		t.Fatalf("owner should demote when another owner exists: %v", err)
	}
	// Last owner cannot be demoted.
	if err := svc.UpdateMemberRole(ownerCtx, familyID, ownerID, types.FamilyRoleMember); err == nil {
		t.Fatal("must keep at least one owner")
	}
	// Invalid role must be rejected.
	if err := svc.UpdateMemberRole(ownerCtx, familyID, memberID, "superuser"); err == nil {
		t.Fatal("invalid role must be rejected")
	}
}

func TestFamilyService_GetRequiresMembership(t *testing.T) {
	db := newScopeTestDB(t)
	repo := repository.NewFamilyRepo(db)
	svc := &FamilyService{repo: repo}

	f := &repository.FamilyModel{Name: "F", InviteCode: "CODE1234", CreatedBy: "u-owner"}
	if err := repo.CreateFamily(f); err != nil {
		t.Fatalf("create family: %v", err)
	}
	if err := db.Create(&repository.FamilyMemberModel{
		FamilyID: f.ID, UserID: "u-owner", Role: "owner", Status: "active",
	}).Error; err != nil {
		t.Fatalf("seed member: %v", err)
	}

	familyID := uuid.MustParse(f.ID)
	if _, err := svc.Get(ctxWithUser("u-owner"), familyID); err != nil {
		t.Fatalf("member Get should succeed: %v", err)
	}
	if _, err := svc.Get(ctxWithUser("u-stranger"), familyID); err == nil {
		t.Fatal("non-member Get must fail")
	}
}

func TestFamilyService_GroupCrossFamilyAccess(t *testing.T) {
	db := newScopeTestDB(t)
	repo := repository.NewFamilyRepo(db)
	svc := &FamilyService{repo: repo}

	g := &repository.FamilyGroupModel{FamilyID: "family-a", Name: "g1", CreatedBy: "user-a"}
	if err := repo.CreateGroup(g); err != nil {
		t.Fatalf("create group: %v", err)
	}
	groupID := uuid.MustParse(g.ID)
	otherCtx := ctxWithUserFamily("user-b", "family-b")

	if _, err := svc.JoinGroup(otherCtx, groupID); err == nil {
		t.Fatal("cross-family JoinGroup should fail")
	}
	if err := svc.LeaveGroup(otherCtx, groupID); err == nil {
		t.Fatal("cross-family LeaveGroup should fail")
	}
	if _, err := svc.ListGroupMembers(otherCtx, groupID); err == nil {
		t.Fatal("cross-family ListGroupMembers should fail")
	}
	if _, err := svc.ListGroupJoinRequests(otherCtx, groupID); err == nil {
		t.Fatal("cross-family ListGroupJoinRequests should fail")
	}
	if err := svc.RemoveGroupMember(otherCtx, groupID, uuid.New()); err == nil {
		t.Fatal("cross-family RemoveGroupMember should fail")
	}
	if err := svc.ReviewGroupJoinRequest(otherCtx, groupID, &types.ReviewGroupJoinRequest{
		UserID: uuid.New().String(),
		Action: types.MemberStatusActive,
	}); err == nil {
		t.Fatal("cross-family ReviewGroupJoinRequest should fail")
	}
	if err := svc.DeleteGroup(otherCtx, groupID, nil); err == nil {
		t.Fatal("cross-family DeleteGroup should fail")
	}
}

func TestFamilyService_DeleteGroupPermissionsAndCleanup(t *testing.T) {
	db := newScopeTestDB(t)
	repo := repository.NewFamilyRepo(db)
	svc := &FamilyService{repo: repo}

	familyID := uuid.New()
	creatorID, memberID, adminID := uuid.New(), uuid.New(), uuid.New()
	for _, m := range []repository.FamilyMemberModel{
		{FamilyID: familyID.String(), UserID: creatorID.String(), Role: "member", Status: "active"},
		{FamilyID: familyID.String(), UserID: memberID.String(), Role: "member", Status: "active"},
		{FamilyID: familyID.String(), UserID: adminID.String(), Role: "admin", Status: "active"},
	} {
		if err := db.Create(&m).Error; err != nil {
			t.Fatalf("seed family member: %v", err)
		}
	}

	g := &repository.FamilyGroupModel{FamilyID: familyID.String(), Name: "g1", CreatedBy: creatorID.String()}
	if err := repo.CreateGroup(g); err != nil {
		t.Fatalf("create group: %v", err)
	}
	for _, m := range []repository.FamilyGroupMemberModel{
		{GroupID: g.ID, UserID: creatorID.String(), Role: "owner", Status: "active"},
		{GroupID: g.ID, UserID: memberID.String(), Role: "member", Status: "active"},
		{GroupID: g.ID, UserID: adminID.String(), Role: "member", Status: "pending"},
	} {
		if err := repo.AddGroupMember(&m); err != nil {
			t.Fatalf("seed group member: %v", err)
		}
	}

	task := createRootTask(t, db, map[string]any{"family_id": familyID.String()})
	if err := db.Model(&repository.TaskModel{}).Where("id = ?", task.ID).Update("group_id", g.ID).Error; err != nil {
		t.Fatalf("assign task group: %v", err)
	}
	todo := createTodo(t, db, map[string]any{"family_id": familyID.String(), "task_id": task.ID})
	if err := db.Model(&repository.TodoModel{}).Where("id = ?", todo.ID).Update("group_id", g.ID).Error; err != nil {
		t.Fatalf("assign todo group: %v", err)
	}
	feed := &repository.IcsFeedModel{
		FamilyID: familyID.String(), Name: "feed", FilterDays: 7, FilterType: "all",
		AuthType: "api_key", AccessToken: "group-delete-token", FilterGroupID: g.ID, CreatedBy: creatorID.String(),
	}
	if err := db.Create(feed).Error; err != nil {
		t.Fatalf("create ics feed: %v", err)
	}

	groupID := uuid.MustParse(g.ID)
	if err := svc.DeleteGroup(ctxWithUserFamily(memberID.String(), familyID.String()), groupID, nil); err == nil {
		t.Fatal("non-creator plain member must not delete group")
	}

	if err := svc.DeleteGroup(ctxWithUserFamily(creatorID.String(), familyID.String()), groupID, nil); err != nil {
		t.Fatalf("creator should delete group: %v", err)
	}

	var groupCount int64
	if err := db.Model(&repository.FamilyGroupModel{}).Where("id = ?", g.ID).Count(&groupCount).Error; err != nil || groupCount != 0 {
		t.Fatalf("group should be deleted, count=%d err=%v", groupCount, err)
	}
	var memberCount int64
	if err := db.Model(&repository.FamilyGroupMemberModel{}).Where("group_id = ?", g.ID).Count(&memberCount).Error; err != nil || memberCount != 0 {
		t.Fatalf("group members should be deleted, count=%d err=%v", memberCount, err)
	}
	var taskAfter repository.TaskModel
	if err := db.Where("id = ?", task.ID).First(&taskAfter).Error; err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if taskAfter.GroupID.Valid && taskAfter.GroupID.String != "" {
		t.Fatalf("task group_id should be cleared, got %q", taskAfter.GroupID.String)
	}
	var todoAfter repository.TodoModel
	if err := db.Where("id = ?", todo.ID).First(&todoAfter).Error; err != nil {
		t.Fatalf("reload todo: %v", err)
	}
	if todoAfter.GroupID.Valid && todoAfter.GroupID.String != "" {
		t.Fatalf("todo group_id should be cleared, got %q", todoAfter.GroupID.String)
	}
	var feedAfter repository.IcsFeedModel
	if err := db.Where("id = ?", feed.ID).First(&feedAfter).Error; err != nil {
		t.Fatalf("reload ics feed: %v", err)
	}
	if feedAfter.FilterGroupID != "" {
		t.Fatalf("ics feed filter_group_id should be cleared, got %q", feedAfter.FilterGroupID)
	}

	// A family admin may also delete groups created by other members.
	g2 := &repository.FamilyGroupModel{FamilyID: familyID.String(), Name: "g2", CreatedBy: memberID.String()}
	if err := repo.CreateGroup(g2); err != nil {
		t.Fatalf("create second group: %v", err)
	}
	if err := svc.DeleteGroup(ctxWithUserFamily(adminID.String(), familyID.String()), uuid.MustParse(g2.ID), nil); err != nil {
		t.Fatalf("family admin should delete group: %v", err)
	}
}

func TestFamilyService_DeleteGroupTransfersTasks(t *testing.T) {
	db := newScopeTestDB(t)
	repo := repository.NewFamilyRepo(db)
	svc := &FamilyService{repo: repo}

	familyID := uuid.New()
	creatorID := uuid.New()
	g := &repository.FamilyGroupModel{FamilyID: familyID.String(), Name: "source", CreatedBy: creatorID.String()}
	if err := repo.CreateGroup(g); err != nil {
		t.Fatalf("create source group: %v", err)
	}
	target := &repository.FamilyGroupModel{FamilyID: familyID.String(), Name: "target", CreatedBy: creatorID.String()}
	if err := repo.CreateGroup(target); err != nil {
		t.Fatalf("create target group: %v", err)
	}
	otherFamilyGroup := &repository.FamilyGroupModel{FamilyID: uuid.New().String(), Name: "other", CreatedBy: creatorID.String()}
	if err := repo.CreateGroup(otherFamilyGroup); err != nil {
		t.Fatalf("create other family group: %v", err)
	}

	task := createRootTask(t, db, map[string]any{"family_id": familyID.String()})
	if err := db.Model(&repository.TaskModel{}).Where("id = ?", task.ID).Update("group_id", g.ID).Error; err != nil {
		t.Fatalf("assign task group: %v", err)
	}
	todo := createTodo(t, db, map[string]any{"family_id": familyID.String(), "task_id": task.ID})
	if err := db.Model(&repository.TodoModel{}).Where("id = ?", todo.ID).Update("group_id", g.ID).Error; err != nil {
		t.Fatalf("assign todo group: %v", err)
	}

	ctx := ctxWithUserFamily(creatorID.String(), familyID.String())
	sourceID := uuid.MustParse(g.ID)
	targetID := uuid.MustParse(target.ID)

	if err := svc.DeleteGroup(ctx, sourceID, &sourceID); err == nil {
		t.Fatal("transferring tasks to the deleted group must fail")
	}
	otherID := uuid.MustParse(otherFamilyGroup.ID)
	if err := svc.DeleteGroup(ctx, sourceID, &otherID); err == nil {
		t.Fatal("transferring tasks to another family's group must fail")
	}
	if err := svc.DeleteGroup(ctx, sourceID, &targetID); err != nil {
		t.Fatalf("delete group with task transfer should succeed: %v", err)
	}

	var taskAfter repository.TaskModel
	if err := db.Where("id = ?", task.ID).First(&taskAfter).Error; err != nil {
		t.Fatalf("reload task: %v", err)
	}
	if !taskAfter.GroupID.Valid || taskAfter.GroupID.String != target.ID {
		t.Fatalf("task group_id = %q, want %q", taskAfter.GroupID.String, target.ID)
	}
	var todoAfter repository.TodoModel
	if err := db.Where("id = ?", todo.ID).First(&todoAfter).Error; err != nil {
		t.Fatalf("reload todo: %v", err)
	}
	if !todoAfter.GroupID.Valid || todoAfter.GroupID.String != target.ID {
		t.Fatalf("todo group_id = %q, want %q", todoAfter.GroupID.String, target.ID)
	}

	var groupCount int64
	if err := db.Model(&repository.FamilyGroupModel{}).Where("id = ?", g.ID).Count(&groupCount).Error; err != nil || groupCount != 0 {
		t.Fatalf("source group should be deleted, count=%d err=%v", groupCount, err)
	}
}
