package handler

import (
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/dezhishen/now-and-again/backend/pkg/contracts"
)

type stubAPIKeyValidator struct{}

func (stubAPIKeyValidator) ValidateApiKey(raw string) (string, []string, error) { return "", nil, nil }

type stubFamilyValidator struct{}

func (stubFamilyValidator) ValidateMembership(userID, familyID string) error { return nil }
func (stubFamilyValidator) GetDefaultFamily(userID string) (string, error)   { return "", nil }
func (stubFamilyValidator) IsOwner(userID, familyID string) error            { return nil }

type stubAdminValidator struct{}

func (stubAdminValidator) IsAdmin(userID string) bool { return false }

func TestRegisterRoutesWithDeps(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	auth := router.Group("")
	adminAuth := auth.Group("")
	familyAuth := router.Group("")
	ownerAuth := familyAuth.Group("")

	RegisterRoutes(RouteDeps{
		Router:       router,
		Auth:         auth,
		AdminAuth:    adminAuth,
		FamilyAuth:   familyAuth,
		OwnerAuth:    ownerAuth,
		Contracts:    &contracts.AllContracts{},
		Image:        &ImageHandlers{},
		Settings:     &SettingsHandlers{},
		Task:         &TaskHandlers{},
		Todo:         &TodoHandlers{},
		Log:          &LogHandlers{},
		Ics:          &IcsHandlers{},
		Calendar:     &CalendarHandlers{},
		Location:     &LocationHandlers{},
		TaskTemplate: &TaskTemplateHandlers{},
		Webhook:      &WebhookHandlers{},
		Notification: &NotificationHandlers{},
	})

	routes := router.Routes()
	want := map[string]bool{
		"GET /api/system/status":                           false,
		"POST /api/tasks":                                  false,
		"GET /api/task-policies":                           false,
		"POST /api/admin/task-template-subscriptions":      false,
		"POST /api/task-templates":                         false,
		"GET /api/ics/:token":                              false,
		"GET /api/task-template-subscriptions":             false,
		"GET /api/family-webhooks":                         false,
		"PUT /api/family-webhooks":                         false,
		"GET /api/tasks/:task_id/webhooks":                 false,
		"PUT /api/tasks/:task_id/webhooks":                 false,
		"GET /api/notification-channel-plugins":            false,
		"GET /api/notification-channels":                   false,
		"POST /api/notification-channels":                  false,
		"PUT /api/notification-channels/:channel_id":       false,
		"DELETE /api/notification-channels/:channel_id":    false,
		"POST /api/notification-channels/:channel_id/test": false,
		"GET /api/notification-settings":                   false,
		"PUT /api/notification-settings":                   false,
		"GET /api/tasks/:task_id/notification-settings":    false,
		"PUT /api/tasks/:task_id/notification-settings":    false,
		"DELETE /api/tasks/:task_id/notification-settings": false,
		"GET /api/notification-policies":                   false,
		"PUT /api/notification-policies":                   false,
		"DELETE /api/notification-policies/:policy_id":     false,
	}
	for _, r := range routes {
		key := r.Method + " " + r.Path
		if _, ok := want[key]; ok {
			want[key] = true
		}
	}
	for k, found := range want {
		if !found {
			t.Errorf("route %q not registered", k)
		}
	}
}
