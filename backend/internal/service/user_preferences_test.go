package service

import (
	"context"
	"testing"

	"github.com/dezhishen/now-and-again/backend/internal/repository"
	"github.com/dezhishen/now-and-again/backend/internal/requestctx"
	"github.com/dezhishen/now-and-again/backend/pkg/model"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

func TestUserService_UpdateTodoViewPreferences(t *testing.T) {
	db := newScopeTestDB(t)
	repo := repository.NewUserRepo(db)
	svc := NewUserService(repo, repository.NewSettingsRepo(db), "secret")

	user := &model.UserModel{DisplayName: "Tester", Email: "tester@example.com"}
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	ctx := requestctx.WithUserID(context.Background(), user.ID)

	loaded, err := svc.GetMe(ctx)
	if err != nil {
		t.Fatalf("GetMe: %v", err)
	}
	if loaded.TodoViewStyle != types.TodoViewStyleList || loaded.TodoCalendarView != types.TodoCalendarViewToday {
		t.Fatalf("unexpected default preferences: %+v", loaded)
	}

	style := types.TodoViewStyleCalendar
	view := types.TodoCalendarViewMonth
	updated, err := svc.UpdateMe(ctx, &types.UpdateUserRequest{
		TodoViewStyle:    &style,
		TodoCalendarView: &view,
	})
	if err != nil {
		t.Fatalf("UpdateMe: %v", err)
	}
	if updated.TodoViewStyle != style || updated.TodoCalendarView != view {
		t.Fatalf("unexpected updated preferences: %+v", updated)
	}

	reloaded, err := svc.GetMe(ctx)
	if err != nil {
		t.Fatalf("reload GetMe: %v", err)
	}
	if reloaded.TodoViewStyle != style || reloaded.TodoCalendarView != view {
		t.Fatalf("preferences were not persisted: %+v", reloaded)
	}

	invalidStyle := "board"
	if _, err := svc.UpdateMe(ctx, &types.UpdateUserRequest{TodoViewStyle: &invalidStyle}); err == nil {
		t.Fatal("expected invalid todo_view_style to be rejected")
	}
	invalidView := "year"
	if _, err := svc.UpdateMe(ctx, &types.UpdateUserRequest{TodoCalendarView: &invalidView}); err == nil {
		t.Fatal("expected invalid todo_calendar_view to be rejected")
	}
}
