package contracts

import (
	"context"
	"mime/multipart"

	"github.com/dezhishen/now-and-again/backend/pkg/types"
	"github.com/google/uuid"
)

// ─── User ─────────────────────────────────────────────────────────

type UserContract interface {
	Register(ctx context.Context, req *types.CreateUserRequest) (*types.User, error)
	Login(ctx context.Context, req *types.LoginRequest) (*types.TokenPair, error)
	Refresh(ctx context.Context, refreshToken string) (*types.TokenPair, error)
	Logout(ctx context.Context) error
	GetMe(ctx context.Context) (*types.User, error)
	UpdateMe(ctx context.Context, req *types.UpdateUserRequest) (*types.User, error)
	ListUsers(ctx context.Context, req *types.ListUsersRequest) (*types.ListUsersResponse, error)
	ResetPassword(ctx context.Context, req *types.ResetPasswordRequest) (string, error)
	ChangePassword(ctx context.Context, req *types.ChangePasswordRequest) error
	IsAdmin(userID string) bool
}

// ─── Family ───────────────────────────────────────────────────────

type FamilyContract interface {
	// Family CRUD
	Create(ctx context.Context, req *types.CreateFamilyRequest) (*types.Family, error)
	Join(ctx context.Context, req *types.JoinFamilyRequest) (*types.FamilyMember, error)
	Get(ctx context.Context, familyID uuid.UUID) (*types.Family, error)
	Update(ctx context.Context, familyID uuid.UUID, req *types.UpdateFamilyRequest) (*types.Family, error)
	Delete(ctx context.Context, familyID uuid.UUID) error
	Restore(ctx context.Context, familyID uuid.UUID) error
	ListMyFamilies(ctx context.Context) ([]types.Family, error)

	// Member management
	ListMembers(ctx context.Context, familyID uuid.UUID) ([]types.FamilyMember, error)
	UpdateMemberRole(ctx context.Context, familyID, userID uuid.UUID, role types.FamilyRole) error
	RemoveMember(ctx context.Context, familyID, userID uuid.UUID) error
	LeaveFamily(ctx context.Context, familyID uuid.UUID) error

	// Join request review (owner/admin only)
	ListJoinRequests(ctx context.Context, familyID uuid.UUID) ([]types.FamilyMember, error)
	ReviewJoinRequest(ctx context.Context, familyID uuid.UUID, req *types.ReviewJoinRequest) error

	// Family Group
	CreateGroup(ctx context.Context, familyID uuid.UUID, req *types.CreateFamilyGroupRequest) (*types.FamilyGroup, error)
	ListGroups(ctx context.Context, familyID uuid.UUID, name string) ([]types.FamilyGroup, error)
	DeleteGroup(ctx context.Context, groupID uuid.UUID, transferGroupID *uuid.UUID) error
	JoinGroup(ctx context.Context, groupID uuid.UUID) (*types.FamilyGroupMember, error)
	LeaveGroup(ctx context.Context, groupID uuid.UUID) error
	ListGroupMembers(ctx context.Context, groupID uuid.UUID) ([]types.FamilyGroupMember, error)
	RemoveGroupMember(ctx context.Context, groupID, userID uuid.UUID) error
	ListGroupJoinRequests(ctx context.Context, groupID uuid.UUID) ([]types.FamilyGroupMember, error)
	ReviewGroupJoinRequest(ctx context.Context, groupID uuid.UUID, req *types.ReviewGroupJoinRequest) error
}

// ─── API Key ──────────────────────────────────────────────────────

type ApiKeyContract interface {
	Create(ctx context.Context, req *types.CreateApiKeyRequest) (*types.CreateApiKeyResponse, error)
	List(ctx context.Context) ([]types.ApiKey, error)
	Revoke(ctx context.Context, keyID uuid.UUID) error
}

// ─── Floor Plan ──────────────────────────────────────────────────

type FloorPlanContract interface {
	Upload(ctx context.Context, familyID uuid.UUID, label string, isCover bool, file multipart.File, header *multipart.FileHeader) (*types.FloorPlan, error)
	ListByFamily(ctx context.Context, familyID uuid.UUID) ([]types.FloorPlan, error)
	GetByID(ctx context.Context, planID uuid.UUID) (*types.FloorPlan, error)
	SetCover(ctx context.Context, planID uuid.UUID) error
	Delete(ctx context.Context, planID uuid.UUID) error
}

// ─── Location ────────────────────────────────────────────────────

type LocationContract interface {
	CreateLocation(ctx context.Context, familyID uuid.UUID, req *types.CreateLocationRequest) (*types.Location, error)
	ListFamilyLocations(ctx context.Context, familyID uuid.UUID, name string) ([]types.Location, error)
	ListFloorPlanLocations(ctx context.Context, floorPlanID uuid.UUID) ([]types.Location, error)
	UpdateLocation(ctx context.Context, locationID uuid.UUID, req *types.UpdateLocationRequest) (*types.Location, error)
	DeleteLocation(ctx context.Context, locationID uuid.UUID) error
}

// ─── Task ─────────────────────────────────────────────────────────

// TaskContract defines the core task/todo operations that both server and CLI must implement.
type TaskContract interface {
	CreateTask(ctx context.Context, familyID uuid.UUID, req *types.CreateTaskRequest) (*types.Task, error)
	GetTask(ctx context.Context, taskID uuid.UUID) (*types.Task, error)
	GetTaskWithExtra(ctx context.Context, taskID uuid.UUID) (*types.TaskWithExtra, error)
	UpdateTask(ctx context.Context, taskID uuid.UUID, req *types.UpdateTaskRequest) (*types.Task, error)
	SetTaskEnabled(ctx context.Context, taskID uuid.UUID, enabled bool) (*types.Task, error)
	DeleteTask(ctx context.Context, taskID uuid.UUID) error
	ListTasks(ctx context.Context, familyID uuid.UUID) ([]types.Task, error)
	ListTasksFiltered(ctx context.Context, familyID uuid.UUID, archivedFilter, disabledFilter types.TriState, name string) ([]types.Task, error)
	TriggerTask(ctx context.Context, taskID uuid.UUID) error
}

type TodoContract interface {
	ListTodos(ctx context.Context, familyID uuid.UUID, groupID, status string) ([]types.Todo, error)
	GetTodo(ctx context.Context, todoID uuid.UUID) (*types.Todo, error)
	GetTodoWithExtra(ctx context.Context, todoID uuid.UUID) (*types.TodoWithExtra, error)
	CompleteTodo(ctx context.Context, todoID uuid.UUID, req *types.CompleteTodoRequest) (*types.Todo, error)
}

type LogContract interface {
	ListLogs(ctx context.Context, taskID uuid.UUID, limit, offset int, userOnly bool) ([]types.TaskLog, error)
}

type CalendarContract interface {
	GetCalendar(ctx context.Context, year, month int, groupID string) (any, error)
}

// ─── Webhook ──────────────────────────────────────────────────────

type WebhookContract interface {
	ListFamily(ctx context.Context) ([]types.Webhook, error)
	ReplaceFamily(ctx context.Context, inputs []types.WebhookInput) ([]types.Webhook, error)
	ListTask(ctx context.Context, taskID uuid.UUID) ([]types.Webhook, error)
	ReplaceTask(ctx context.Context, taskID uuid.UUID, inputs []types.WebhookInput) ([]types.Webhook, error)
}

// ─── Notification ─────────────────────────────────────────────────

type NotificationContract interface {
	ListChannelPlugins(ctx context.Context) []types.NotificationChannelPlugin
	ListChannels(ctx context.Context) ([]types.NotificationChannel, error)
	CreateChannel(ctx context.Context, input types.NotificationChannelInput) (*types.NotificationChannel, error)
	UpdateChannel(ctx context.Context, channelID string, input types.NotificationChannelInput) (*types.NotificationChannel, error)
	DeleteChannel(ctx context.Context, channelID string) error
	TestChannel(ctx context.Context, channelID string, input types.NotificationChannelTestRequest) (*types.NotificationSendResult, error)
	GetFamilySetting(ctx context.Context) (*types.NotificationSetting, error)
	PutFamilySetting(ctx context.Context, input types.NotificationSettingInput) (*types.NotificationSetting, error)
	GetTaskSetting(ctx context.Context, taskID uuid.UUID) (*types.NotificationSetting, error)
	PutTaskSetting(ctx context.Context, taskID uuid.UUID, input types.NotificationSettingInput) (*types.NotificationSetting, error)
	DeleteTaskSetting(ctx context.Context, taskID uuid.UUID) error
	ListPolicies(ctx context.Context) ([]types.NotificationPolicy, error)
	PutPolicy(ctx context.Context, input types.NotificationPolicyInput) (*types.NotificationPolicy, error)
	DeletePolicy(ctx context.Context, policyID string) error
}

// ─── Task Template ────────────────────────────────────────────────

// TaskTemplateContract defines template operations for both admin and family scopes.
type TaskTemplateContract interface {
	// Family-visible operations (system-level + family-level templates).
	List(ctx context.Context, familyID uuid.UUID, kind string) ([]types.TaskTemplate, error)
	GetByCode(ctx context.Context, familyID uuid.UUID, code string) (*types.TaskTemplate, error)
	Render(ctx context.Context, familyID uuid.UUID, code string, params map[string]interface{}) (*types.RenderedTask, error)

	// Family-level CRUD (owner only).
	CreateFamily(ctx context.Context, familyID uuid.UUID, req *types.CreateTaskTemplateRequest) (*types.TaskTemplate, error)
	UpdateFamily(ctx context.Context, familyID uuid.UUID, code string, req *types.UpdateTaskTemplateRequest) (*types.TaskTemplate, error)
	DeleteFamily(ctx context.Context, familyID uuid.UUID, code string) error

	// Provider management.
	ListProviders(ctx context.Context) ([]types.TemplateProvider, error)
	RefreshSystemProvider(ctx context.Context, providerCode string) error
	RefreshFamilyProvider(ctx context.Context, familyID uuid.UUID, providerCode string) error

	// Subscription management.
	ListSubscriptions(ctx context.Context, familyID *uuid.UUID) ([]types.TaskTemplateSubscription, error)
	CreateSubscription(ctx context.Context, familyID *uuid.UUID, req *types.CreateSubscriptionRequest) (*types.TaskTemplateSubscription, error)
	UpdateSubscription(ctx context.Context, familyID *uuid.UUID, id string, req *types.UpdateSubscriptionRequest) (*types.TaskTemplateSubscription, error)
	DeleteSubscription(ctx context.Context, familyID *uuid.UUID, id string) error
	RefreshSubscription(ctx context.Context, familyID *uuid.UUID, id string) (*types.TaskTemplateSubscription, error)
}

type AllContracts struct {
	User         UserContract
	Family       FamilyContract
	ApiKey       ApiKeyContract
	FloorPlan    FloorPlanContract
	Location     LocationContract
	Task         TaskContract
	Todo         TodoContract
	Log          LogContract
	Calendar     CalendarContract
	Webhook      WebhookContract
	Notification NotificationContract
	TaskTemplate TaskTemplateContract
}
