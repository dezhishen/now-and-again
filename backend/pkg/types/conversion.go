package types

import (
	"encoding/json"

	"github.com/dezhishen/now-and-again/backend/pkg/model"
)

// ─── Model → DTO conversions ─────────────────────────────────────
// These live in types because "types" defines the usage/API layer,
// while "model" only describes DB structure.

// TaskFromModel converts a model.TaskModel to the API DTO.
func TaskFromModel(m *model.TaskModel) *Task {
	var data any
	json.Unmarshal([]byte(m.ScheduleData), &data)
	return &Task{
		ID: m.ID, FamilyID: m.FamilyID, RootTaskID: m.RootTaskID, GroupID: m.GroupID.String,
		ParentTaskID: m.ParentTaskID.String, IsRoot: m.IsRoot,
		LocationID: m.LocationID.String,
		Name:       m.Name, ScheduleType: m.ScheduleType, ScheduleData: data,
		Timezone: m.Timezone, ScheduledAt: m.ScheduledAt,
		Duration:             m.Duration,
		PreviousTodoStrategy: m.PreviousTodoStrategy, Enabled: m.Enabled, Kind: m.Kind, DisplaySummary: m.DisplaySummary.String,
		Archived:   m.Archived,
		LastTodoAt: m.LastTodoAt,
		CreatedBy:  m.CreatedBy, CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}

// TodoFromModel converts a model.TodoModel to the API DTO.
func TodoFromModel(m *model.TodoModel) *Todo {
	var task *Task
	if m.Task.ID != "" {
		task = TaskFromModel(&m.Task)
	}
	var user *User
	if m.User.ID != "" {
		user = UserFromModel(&m.User)
	}
	return &Todo{
		ID: m.ID, TaskID: m.TaskID, FamilyID: m.FamilyID,
		LocationID: m.LocationID.String,
		AssignedTo: m.AssignedTo.String, Status: m.Status, Remark: m.Remark.String,
		DisplaySummary: m.DisplaySummary.String,
		TaskName:       m.TaskName,
		TaskKind:       m.TaskKind,
		DueStart:       m.DueStart,
		DueDate:        m.DueDate,
		CompletedAt:    m.CompletedAt, CompletedBy: m.CompletedBy.String,
		Task: task, User: user,
		CreatedAt: m.CreatedAt, UpdatedAt: m.UpdatedAt,
	}
}

// UserFromModel converts a model.UserModel to the API DTO.
func UserFromModel(m *model.UserModel) *User {
	roles := make([]string, 0, len(m.Roles))
	for _, ur := range m.Roles {
		roles = append(roles, ur.Role.Name)
	}
	todoViewStyle := m.TodoViewStyle
	if todoViewStyle == "" {
		todoViewStyle = TodoViewStyleList
	}
	todoCalendarView := m.TodoCalendarView
	if todoCalendarView == "" {
		todoCalendarView = TodoCalendarViewToday
	}
	return &User{
		ID:               m.ID,
		DisplayName:      m.DisplayName,
		Email:            m.Email,
		Phone:            m.Phone,
		AvatarURL:        m.AvatarURL,
		DefaultFamilyID:  m.DefaultFamilyID,
		TodoViewStyle:    todoViewStyle,
		TodoCalendarView: todoCalendarView,
		Roles:            roles,
		CreatedAt:        m.CreatedAt,
		UpdatedAt:        m.UpdatedAt,
	}
}
