package scopes

import (
	"slices"
	"strings"
)

// ─── Individual Scopes ────────────────────────────────────────────

const (
	FamilyRead     = "family:read"
	FamilyWrite    = "family:write"
	FamilyAdmin    = "family:admin"
	FloorPlanRead  = "floorplan:read"
	FloorPlanWrite = "floorplan:write"
	TaskRead       = "task:read"
	TaskWrite      = "task:write"
	IcsRead        = "ics:read"
	UserRead       = "user:read"
	AdminRead      = "admin:read"
	AdminWrite     = "admin:write"
)

// ─── Scope Groups ─────────────────────────────────────────────────

var ReadScopes = []string{FamilyRead, FloorPlanRead, TaskRead, IcsRead, UserRead}
var WriteScopes = []string{FamilyRead, FamilyWrite, FloorPlanRead, FloorPlanWrite, TaskRead, TaskWrite, IcsRead, UserRead}
var AdminScopes = []string{FamilyRead, FamilyWrite, FamilyAdmin, FloorPlanRead, FloorPlanWrite, TaskRead, TaskWrite, IcsRead, UserRead, AdminRead, AdminWrite}

// All returns every defined scope.
func All() []string {
	return []string{
		FamilyRead, FamilyWrite, FamilyAdmin,
		FloorPlanRead, FloorPlanWrite,
		TaskRead, TaskWrite,
		IcsRead,
		UserRead,
		AdminRead, AdminWrite,
	}
}

// Valid checks if a scope string is known.
func Valid(scope string) bool {
	return slices.Contains(All(), scope)
}

// Has checks if the granted scopes contain the required scope.
// A scope group prefix match is not used — exact match only.
func Has(granted []string, required string) bool {
	return slices.Contains(granted, required)
}

var scopeGroupExpansions = map[string][]string{
	"read":  ReadScopes,
	"write": WriteScopes,
	"admin": AdminScopes,
}

// ExpandGroups expands group keywords into individual scopes.
// "read" → ReadScopes, "write" → WriteScopes, "admin" → AdminScopes.
func ExpandGroups(input []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range input {
		list := scopeGroupExpansions[s]
		if list == nil && Valid(s) {
			list = []string{s}
		}
		for _, v := range list {
			if !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	return out
}

// RouteScope maps API routes to their required scope.
// Key = HTTP method + path (e.g. "POST /api/tasks").
// Every protected route (auth / familyAuth / adminAuth / ownerAuth) must be
// listed here; ScopeGuard denies API-key requests for unmapped routes.
func RouteScope(method, path string) string {
	key := strings.Join(strings.Fields(method+" "+path), " ")
	return routeScopes[key]
}

var routeScopes = map[string]string{

	// ── Auth / User ────────────────────────────────────────────
	"POST /api/auth/logout":                 UserRead,
	"GET /api/users/me":                     UserRead,
	"PUT /api/users/me":                     UserRead,
	"PUT /api/users/me/password":            UserRead,
	"GET /api/users/me/families":            FamilyRead,
	"GET /api/users/me/overview":            FamilyRead,
	"POST /api/users/me/api-keys":           UserRead,
	"GET /api/users/me/api-keys":            UserRead,
	"DELETE /api/users/me/api-keys/:key_id": UserRead,

	// ── Family ─────────────────────────────────────────────────
	"POST /api/families":                    FamilyWrite,
	"POST /api/families/join":               FamilyWrite,
	"GET /api/families/:family_id":          FamilyRead,
	"PATCH /api/families/:family_id":        FamilyWrite,
	"DELETE /api/families/:family_id":       FamilyAdmin,
	"POST /api/families/:family_id/restore": FamilyAdmin,
	"POST /api/families/:family_id/leave":   FamilyWrite,

	// Members (active family)
	"GET /api/members":               FamilyRead,
	"PUT /api/members/:user_id/role": FamilyAdmin,
	"DELETE /api/members/:user_id":   FamilyAdmin,
	"POST /api/family/leave":         FamilyWrite,
	"GET /api/family/join-requests":  FamilyRead,
	"PUT /api/family/join-requests":  FamilyAdmin,

	// Groups
	"POST /api/groups":                              FamilyWrite,
	"GET /api/groups":                               FamilyRead,
	"DELETE /api/groups/:group_id":                  FamilyWrite,
	"POST /api/groups/:group_id/join":               FamilyWrite,
	"POST /api/groups/:group_id/leave":              FamilyWrite,
	"GET /api/groups/:group_id/members":             FamilyRead,
	"DELETE /api/groups/:group_id/members/:user_id": FamilyAdmin,
	"GET /api/groups/:group_id/join-requests":       FamilyRead,
	"PUT /api/groups/:group_id/join-requests":       FamilyAdmin,

	// ── Floor Plans & Locations ────────────────────────────────
	"POST /api/floor-plans":                   FloorPlanWrite,
	"GET /api/floor-plans":                    FloorPlanRead,
	"GET /api/floor-plans/:plan_id":           FloorPlanRead,
	"PUT /api/floor-plans/:plan_id/cover":     FloorPlanWrite,
	"DELETE /api/floor-plans/:plan_id":        FloorPlanWrite,
	"GET /api/floor-plans/:plan_id/locations": FloorPlanRead,
	"GET /api/locations":                      FloorPlanRead,
	"POST /api/locations":                     FloorPlanWrite,
	"PUT /api/locations/:location_id":         FloorPlanWrite,
	"DELETE /api/locations/:location_id":      FloorPlanWrite,

	// ── Tasks / Todos / Logs / Calendar ────────────────────────
	"POST /api/tasks":                  TaskWrite,
	"GET /api/tasks":                   TaskRead,
	"GET /api/tasks/:task_id":          TaskRead,
	"PUT /api/tasks/:task_id":          TaskWrite,
	"PUT /api/tasks/:task_id/enabled":  TaskWrite,
	"DELETE /api/tasks/:task_id":       TaskWrite,
	"POST /api/tasks/:task_id/trigger": TaskWrite,
	"GET /api/tasks/:task_id/logs":     TaskRead,
	"GET /api/todos":                   TaskRead,
	"GET /api/todos/:todo_id":          TaskRead,
	"PUT /api/todos/:todo_id":          TaskWrite,
	"GET /api/calendar":                TaskRead,

	// ── ICS ────────────────────────────────────────────────────
	"POST /api/ics-feeds":            TaskWrite,
	"GET /api/ics-feeds":             IcsRead,
	"GET /api/ics-feeds/:feed_id":    IcsRead,
	"PUT /api/ics-feeds/:feed_id":    TaskWrite,
	"DELETE /api/ics-feeds/:feed_id": TaskWrite,

	// ── Admin ──────────────────────────────────────────────────
	"GET /api/admin/users":                                    AdminRead,
	"POST /api/admin/users/reset-password":                    AdminWrite,
	"GET /api/admin/settings":                                 AdminRead,
	"PUT /api/admin/settings":                                 AdminWrite,
	"POST /api/admin/task-templates/providers/:code/refresh":  AdminWrite,
	"GET /api/admin/task-template-subscriptions":              AdminRead,
	"POST /api/admin/task-template-subscriptions":             AdminWrite,
	"PUT /api/admin/task-template-subscriptions/:id":          AdminWrite,
	"DELETE /api/admin/task-template-subscriptions/:id":       AdminWrite,
	"POST /api/admin/task-template-subscriptions/:id/refresh": AdminWrite,

	// ── Task Templates ────────────────────────────────────────
	"GET /api/task-templates":                          TaskRead,
	"GET /api/task-templates/:code":                    TaskRead,
	"POST /api/task-templates/:code/render":            TaskRead,
	"GET /api/task-templates/providers":                TaskRead,
	"POST /api/task-templates":                         TaskWrite,
	"PUT /api/task-templates/:code":                    TaskWrite,
	"DELETE /api/task-templates/:code":                 TaskWrite,
	"POST /api/task-templates/providers/:code/refresh": TaskWrite,

	// ── Task Template Subscriptions ───────────────────────────
	"GET /api/task-template-subscriptions":              TaskRead,
	"POST /api/task-template-subscriptions":             TaskWrite,
	"PUT /api/task-template-subscriptions/:id":          TaskWrite,
	"DELETE /api/task-template-subscriptions/:id":       TaskWrite,
	"POST /api/task-template-subscriptions/:id/refresh": TaskWrite,
}

// Descriptions returns human-readable labels for UI.
func Descriptions() map[string]string {
	return map[string]string{
		FamilyRead:     "查看家庭信息",
		FamilyWrite:    "修改家庭资源",
		FamilyAdmin:    "管理家庭成员与角色",
		FloorPlanRead:  "查看户型图",
		FloorPlanWrite: "上传/编辑户型图",
		TaskRead:       "查看任务与待办",
		TaskWrite:      "创建/编辑任务",
		IcsRead:        "读取日历订阅",
		UserRead:       "查看个人信息",
		AdminRead:      "查看管理面板",
		AdminWrite:     "修改系统设置",
	}
}
