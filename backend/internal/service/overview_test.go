package service

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/internal/requestctx"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

func TestFamilyService_GetOverview(t *testing.T) {
	db := newScopeTestDB(t)
	repo := repository.NewFamilyRepo(db)
	svc := NewFamilyService(repo, repository.NewFloorPlanRepo(db), repository.NewUserRepo(db))

	const userID = "11111111-1111-1111-1111-111111111111"
	const otherUserID = "22222222-2222-2222-2222-222222222222"
	now := time.Now().UTC()

	families := []model.FamilyModel{
		{Name: "Owned active", InviteCode: "own-active", CreatedBy: userID},
		{Name: "Owned archived", InviteCode: "own-archived", CreatedBy: userID, Archived: true},
		{Name: "Joined active", InviteCode: "joined-active", CreatedBy: otherUserID},
		{Name: "Pending membership", InviteCode: "pending-family", CreatedBy: otherUserID},
	}
	for i := range families {
		if err := db.Create(&families[i]).Error; err != nil {
			t.Fatalf("create family: %v", err)
		}
	}
	ownedActive, ownedArchived, joinedActive, pendingFamily := families[0], families[1], families[2], families[3]

	members := []model.FamilyMemberModel{
		{FamilyID: ownedActive.ID, UserID: userID, Role: "owner", Status: "active"},
		{FamilyID: ownedArchived.ID, UserID: userID, Role: "owner", Status: "active"},
		{FamilyID: joinedActive.ID, UserID: userID, Role: "member", Status: "active"},
		{FamilyID: pendingFamily.ID, UserID: userID, Role: "member", Status: "pending"},
	}
	for i := range members {
		if err := db.Create(&members[i]).Error; err != nil {
			t.Fatalf("create family member: %v", err)
		}
	}

	groups := []model.FamilyGroupModel{
		{FamilyID: ownedActive.ID, Name: "Joined group", CreatedBy: userID},
		{FamilyID: ownedActive.ID, Name: "Other group", CreatedBy: userID},
		{FamilyID: joinedActive.ID, Name: "Pending group", CreatedBy: otherUserID},
		{FamilyID: ownedArchived.ID, Name: "Archived family group", CreatedBy: userID},
	}
	for i := range groups {
		if err := db.Create(&groups[i]).Error; err != nil {
			t.Fatalf("create group: %v", err)
		}
	}
	groupMembers := []model.FamilyGroupMemberModel{
		{GroupID: groups[0].ID, UserID: userID, Role: "member", Status: "active"},
		{GroupID: groups[2].ID, UserID: userID, Role: "member", Status: "pending"},
	}
	for i := range groupMembers {
		if err := db.Create(&groupMembers[i]).Error; err != nil {
			t.Fatalf("create group member: %v", err)
		}
	}

	createTask := func(familyID string, root, enabled, archived bool) model.TaskModel {
		t.Helper()
		task := model.TaskModel{
			FamilyID: familyID, IsRoot: root, Name: "Task", ScheduleType: "once",
			ScheduleData: "{}", Enabled: enabled, Archived: archived, CreatedBy: userID,
		}
		if err := db.Create(&task).Error; err != nil {
			t.Fatalf("create task: %v", err)
		}
		if !enabled {
			if err := db.Model(&task).Update("enabled", false).Error; err != nil {
				t.Fatalf("disable task: %v", err)
			}
		}
		return task
	}
	rootEnabled := createTask(ownedActive.ID, true, true, false)
	createTask(ownedActive.ID, true, true, true)
	createTask(ownedActive.ID, false, true, false)
	createTask(ownedArchived.ID, true, true, false)
	createTask(joinedActive.ID, true, false, false)

	createTodo := func(familyID, groupID, status string, due time.Time) {
		t.Helper()
		todo := model.TodoModel{
			TaskID: rootEnabled.ID, FamilyID: familyID, Status: status,
			TaskName: "Task", TaskKind: "", DueStart: due, DueDate: due,
		}
		if groupID != "" {
			todo.GroupID = sql.NullString{String: groupID, Valid: true}
		}
		if err := db.Create(&todo).Error; err != nil {
			t.Fatalf("create todo: %v", err)
		}
	}
	createTodo(ownedActive.ID, "", "pending", now.Add(-time.Hour))
	createTodo(ownedActive.ID, groups[0].ID, "pending", now.Add(time.Hour))
	createTodo(ownedActive.ID, groups[1].ID, "pending", now.Add(-time.Hour))
	createTodo(ownedActive.ID, groups[0].ID, "done", now.Add(-time.Hour))
	createTodo(joinedActive.ID, "", "pending", now.Add(time.Hour))
	createTodo(ownedArchived.ID, "", "pending", now.Add(-time.Hour))
	createTodo(pendingFamily.ID, "", "pending", now.Add(-time.Hour))

	overview, err := svc.GetOverview(requestctx.WithUserID(context.Background(), userID))
	if err != nil {
		t.Fatalf("GetOverview: %v", err)
	}

	if overview.Families != (types.OverviewFamilyStats{Total: 3, Active: 2, Archived: 1, Owned: 2}) {
		t.Fatalf("unexpected family stats: %+v", overview.Families)
	}
	if overview.Tasks != (types.OverviewTaskStats{Total: 3, Enabled: 1, Archived: 1}) {
		t.Fatalf("unexpected task stats: %+v", overview.Tasks)
	}
	if overview.Todos != (types.OverviewTodoStats{Pending: 3, Overdue: 1}) {
		t.Fatalf("unexpected todo stats: %+v", overview.Todos)
	}
	if overview.Groups != (types.OverviewGroupStats{Total: 3, Joined: 1}) {
		t.Fatalf("unexpected group stats: %+v", overview.Groups)
	}

	if _, err := svc.GetOverview(context.Background()); err == nil {
		t.Fatal("expected error without authenticated user")
	}
}
