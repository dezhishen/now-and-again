package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/dezhishen/now-and-again/backend/pkg/contracts"
)

// Version is set at build time via ldflags: -X github.com/dezhishen/now-and-again/backend/internal/handler.Version=v1.2.3
var Version = "dev"

// RouteDeps groups every handler and router group needed to register routes.
type RouteDeps struct {
	Router       *gin.Engine
	Auth         *gin.RouterGroup
	AdminAuth    *gin.RouterGroup
	FamilyAuth   *gin.RouterGroup
	OwnerAuth    *gin.RouterGroup
	Contracts    *contracts.AllContracts
	Image        *ImageHandlers
	Settings     *SettingsHandlers
	Task         *TaskHandlers
	Todo         *TodoHandlers
	Log          *LogHandlers
	Ics          *IcsHandlers
	Calendar     *CalendarHandlers
	Location     *LocationHandlers
	Webhook      *WebhookHandlers
	Notification *NotificationHandlers
	TaskTemplate *TaskTemplateHandlers
}

func RegisterRoutes(d RouteDeps) {
	public, auth, adminAuth, familyAuth, ownerAuth := d.Router, d.Auth, d.AdminAuth, d.FamilyAuth, d.OwnerAuth
	h := NewHandlers(d.Contracts)
	imgHandler, settingsHandler := d.Image, d.Settings
	taskHandler, todoHandler, logHandler, icsHandler := d.Task, d.Todo, d.Log, d.Ics
	calendarHandler, locationHandler, taskTemplateHandler := d.Calendar, d.Location, d.TaskTemplate
	webhookHandler, notificationHandler := d.Webhook, d.Notification

	// ── Public ──────────────────────────────────────────────────
	public.GET("/api/system/status", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "ok",
			"version": Version,
		})
	})
	public.POST("/api/auth/register", h.User.Register)
	public.POST("/api/auth/login", h.User.Login)
	public.POST("/api/auth/refresh", h.User.Refresh)

	// Image serving (public)
	public.GET("/api/images/:id", imgHandler.Serve)

	// Public settings (scope=public only, no auth required)
	public.GET("/api/public/settings", settingsHandler.GetPublic)

	// ── Protected (no family required) ──────────────────────────
	auth.POST("/api/auth/logout", h.User.Logout)

	// User
	auth.GET("/api/users/me", h.User.GetMe)
	auth.PUT("/api/users/me", h.User.UpdateMe)
	auth.PUT("/api/users/me/password", h.User.ChangePassword)
	auth.GET("/api/users/me/families", h.Family.ListMyFamilies)
	auth.GET("/api/task-policies", taskHandler.ListPreviousTodoStrategies)

	// ── Admin-only ──────────────────────────────────────────────
	adminAuth.GET("/api/admin/users", h.User.ListUsers)
	adminAuth.POST("/api/admin/users/reset-password", h.User.ResetPassword)
	adminAuth.GET("/api/admin/settings", settingsHandler.GetAll)
	adminAuth.PUT("/api/admin/settings", settingsHandler.Update)

	// Family CRUD (no active family needed)
	auth.POST("/api/families", h.Family.Create)
	auth.POST("/api/families/join", h.Family.Join)
	auth.GET("/api/families/:family_id", h.Family.Get)
	auth.PATCH("/api/families/:family_id", h.Family.Update)
	auth.DELETE("/api/families/:family_id", h.Family.Delete)
	auth.POST("/api/families/:family_id/restore", h.Family.Restore)
	auth.POST("/api/families/:family_id/leave", h.Family.LeaveFamily)

	// API Keys
	auth.POST("/api/users/me/api-keys", h.ApiKey.Create)
	auth.GET("/api/users/me/api-keys", h.ApiKey.List)
	auth.DELETE("/api/users/me/api-keys/:key_id", h.ApiKey.Revoke)

	// ── Family-scoped (requires X-Family-Id header) ─────────────

	// Members
	familyAuth.GET("/api/members", h.Family.ListMembers)
	familyAuth.PUT("/api/members/:user_id/role", h.Family.UpdateMemberRole)
	familyAuth.DELETE("/api/members/:user_id", h.Family.RemoveMember)
	familyAuth.POST("/api/family/leave", h.Family.LeaveFamily)
	familyAuth.GET("/api/family/join-requests", h.Family.ListJoinRequests)
	familyAuth.PUT("/api/family/join-requests", h.Family.ReviewJoinRequest)

	// Family Groups
	familyAuth.POST("/api/groups", h.Family.CreateGroup)
	familyAuth.GET("/api/groups", h.Family.ListGroups)
	familyAuth.DELETE("/api/groups/:group_id", h.Family.DeleteGroup)
	familyAuth.POST("/api/groups/:group_id/join", h.Family.JoinGroup)
	familyAuth.POST("/api/groups/:group_id/leave", h.Family.LeaveGroup)
	familyAuth.GET("/api/groups/:group_id/members", h.Family.ListGroupMembers)
	familyAuth.DELETE("/api/groups/:group_id/members/:user_id", h.Family.RemoveGroupMember)
	familyAuth.GET("/api/groups/:group_id/join-requests", h.Family.ListGroupJoinRequests)
	familyAuth.PUT("/api/groups/:group_id/join-requests", h.Family.ReviewGroupJoinRequest)

	// Floor Plans
	familyAuth.POST("/api/floor-plans", h.FloorPlan.Upload)
	familyAuth.GET("/api/floor-plans", h.FloorPlan.ListByFamily)
	familyAuth.GET("/api/floor-plans/:plan_id", h.FloorPlan.GetByID)
	familyAuth.PUT("/api/floor-plans/:plan_id/cover", h.FloorPlan.SetCover)
	familyAuth.DELETE("/api/floor-plans/:plan_id", h.FloorPlan.Delete)

	// Locations
	familyAuth.GET("/api/locations", locationHandler.ListFamilyLocations)
	familyAuth.POST("/api/locations", locationHandler.CreateLocation)
	familyAuth.GET("/api/floor-plans/:plan_id/locations", locationHandler.ListFloorPlanLocations)
	familyAuth.PUT("/api/locations/:location_id", locationHandler.UpdateLocation)
	familyAuth.DELETE("/api/locations/:location_id", locationHandler.DeleteLocation)

	// Tasks
	familyAuth.POST("/api/tasks", taskHandler.Create)
	familyAuth.GET("/api/tasks", taskHandler.List)
	familyAuth.GET("/api/tasks/:task_id", taskHandler.Get)
	familyAuth.PUT("/api/tasks/:task_id", taskHandler.Update)
	familyAuth.PUT("/api/tasks/:task_id/enabled", taskHandler.SetEnabled)
	familyAuth.DELETE("/api/tasks/:task_id", taskHandler.Delete)
	familyAuth.POST("/api/tasks/:task_id/trigger", taskHandler.Trigger)

	// Webhooks
	familyAuth.GET("/api/family-webhooks", webhookHandler.ListFamily)
	familyAuth.PUT("/api/family-webhooks", webhookHandler.ReplaceFamily)
	familyAuth.GET("/api/tasks/:task_id/webhooks", webhookHandler.ListTask)
	familyAuth.PUT("/api/tasks/:task_id/webhooks", webhookHandler.ReplaceTask)

	// Notifications
	familyAuth.GET("/api/notification-channel-plugins", notificationHandler.ListChannelPlugins)
	familyAuth.GET("/api/notification-channels", notificationHandler.ListChannels)
	familyAuth.POST("/api/notification-channels", notificationHandler.CreateChannel)
	familyAuth.PUT("/api/notification-channels/:channel_id", notificationHandler.UpdateChannel)
	familyAuth.DELETE("/api/notification-channels/:channel_id", notificationHandler.DeleteChannel)
	familyAuth.POST("/api/notification-channels/:channel_id/test", notificationHandler.TestChannel)
	familyAuth.GET("/api/notification-settings", notificationHandler.GetFamilySetting)
	familyAuth.PUT("/api/notification-settings", notificationHandler.PutFamilySetting)
	familyAuth.GET("/api/tasks/:task_id/notification-settings", notificationHandler.GetTaskSetting)
	familyAuth.PUT("/api/tasks/:task_id/notification-settings", notificationHandler.PutTaskSetting)
	familyAuth.DELETE("/api/tasks/:task_id/notification-settings", notificationHandler.DeleteTaskSetting)
	familyAuth.GET("/api/notification-policies", notificationHandler.ListPolicies)
	familyAuth.PUT("/api/notification-policies", notificationHandler.PutPolicy)
	familyAuth.DELETE("/api/notification-policies/:policy_id", notificationHandler.DeletePolicy)

	// Task Logs
	familyAuth.GET("/api/tasks/:task_id/logs", logHandler.ListLogs)

	// Todos
	familyAuth.GET("/api/todos", todoHandler.ListTodos)
	familyAuth.GET("/api/todos/:todo_id", todoHandler.GetTodo)
	familyAuth.PUT("/api/todos/:todo_id", todoHandler.CompleteTodo)

	// Calendar
	familyAuth.GET("/api/calendar", calendarHandler.GetCalendar)

	// ICS Feeds
	familyAuth.POST("/api/ics-feeds", icsHandler.Create)
	familyAuth.GET("/api/ics-feeds", icsHandler.List)
	familyAuth.GET("/api/ics-feeds/:feed_id", icsHandler.Get)
	familyAuth.PUT("/api/ics-feeds/:feed_id", icsHandler.Update)
	familyAuth.DELETE("/api/ics-feeds/:feed_id", icsHandler.Delete)

	// ICS public endpoint (no JWT - custom auth)
	// Both routes: /api/ics/:token (legacy) and /api/ics/:token/:slug (friendly name in URL)
	public.GET("/api/ics/:token", icsHandler.ServeICS)
	public.GET("/api/ics/:token/:slug", icsHandler.ServeICS)

	// ── Task Templates (family-visible, all members) ───────────
	familyAuth.GET("/api/task-templates", taskTemplateHandler.List)
	familyAuth.GET("/api/task-templates/:code", taskTemplateHandler.Get)
	familyAuth.POST("/api/task-templates/:code/render", taskTemplateHandler.Render)
	familyAuth.GET("/api/task-templates/providers", taskTemplateHandler.ListProviders)

	// ── Task Template Subscriptions (family-visible) ────────────
	familyAuth.GET("/api/task-template-subscriptions", taskTemplateHandler.FamilyListSubscriptions)

	// ── Task Template admin-only routes ─────────────────────────
	adminAuth.POST("/api/admin/task-templates/providers/:code/refresh", taskTemplateHandler.AdminRefreshProvider)
	adminAuth.GET("/api/admin/task-template-subscriptions", taskTemplateHandler.AdminListSubscriptions)
	adminAuth.POST("/api/admin/task-template-subscriptions", taskTemplateHandler.AdminCreateSubscription)
	adminAuth.PUT("/api/admin/task-template-subscriptions/:id", taskTemplateHandler.AdminUpdateSubscription)
	adminAuth.DELETE("/api/admin/task-template-subscriptions/:id", taskTemplateHandler.AdminDeleteSubscription)
	adminAuth.POST("/api/admin/task-template-subscriptions/:id/refresh", taskTemplateHandler.AdminRefreshSubscription)

	// ── Family-owner template routes ────────────────────────────
	ownerAuth.POST("/api/task-templates", taskTemplateHandler.CreateFamily)
	ownerAuth.PUT("/api/task-templates/:code", taskTemplateHandler.UpdateFamily)
	ownerAuth.DELETE("/api/task-templates/:code", taskTemplateHandler.DeleteFamily)
	ownerAuth.POST("/api/task-templates/providers/:code/refresh", taskTemplateHandler.RefreshFamilyProvider)
	ownerAuth.POST("/api/task-template-subscriptions", taskTemplateHandler.FamilyCreateSubscription)
	ownerAuth.PUT("/api/task-template-subscriptions/:id", taskTemplateHandler.FamilyUpdateSubscription)
	ownerAuth.DELETE("/api/task-template-subscriptions/:id", taskTemplateHandler.FamilyDeleteSubscription)
	ownerAuth.POST("/api/task-template-subscriptions/:id/refresh", taskTemplateHandler.FamilyRefreshSubscription)
}
