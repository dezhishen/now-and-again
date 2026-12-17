package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/dezhishen/now-and-again/backend/internal/apperr"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

type stubWebhookContract struct {
	family     []types.Webhook
	task       []types.Webhook
	err        error
	lastTaskID uuid.UUID
	lastInput  []types.WebhookInput
}

func (s *stubWebhookContract) ListFamily(context.Context) ([]types.Webhook, error) {
	return s.family, s.err
}
func (s *stubWebhookContract) ReplaceFamily(_ context.Context, inputs []types.WebhookInput) ([]types.Webhook, error) {
	s.lastInput = inputs
	return s.family, s.err
}
func (s *stubWebhookContract) ListTask(_ context.Context, taskID uuid.UUID) ([]types.Webhook, error) {
	s.lastTaskID = taskID
	return s.task, s.err
}
func (s *stubWebhookContract) ReplaceTask(_ context.Context, taskID uuid.UUID, inputs []types.WebhookInput) ([]types.Webhook, error) {
	s.lastTaskID = taskID
	s.lastInput = inputs
	return s.task, s.err
}

func TestWebhookHandlers_FamilyAndTaskRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	stub := &stubWebhookContract{
		family: []types.Webhook{{ID: "w1", Name: "family-hook"}},
		task:   []types.Webhook{{ID: "w2", Name: "task-hook"}},
	}
	h := &WebhookHandlers{Svc: stub}
	router := gin.New()
	router.GET("/api/family-webhooks", h.ListFamily)
	router.PUT("/api/family-webhooks", h.ReplaceFamily)
	router.GET("/api/tasks/:task_id/webhooks", h.ListTask)
	router.PUT("/api/tasks/:task_id/webhooks", h.ReplaceTask)

	body := `{"webhooks":[{"name":"hook","enabled":true,"url":"https://example.com","events":["todo.created"]}]}`

	req := httptest.NewRequest(http.MethodPut, "/api/family-webhooks", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT family status = %d body=%s", rec.Code, rec.Body.String())
	}
	if len(stub.lastInput) != 1 || stub.lastInput[0].URL != "https://example.com" {
		t.Fatalf("family inputs = %+v", stub.lastInput)
	}

	taskID := uuid.New()
	req = httptest.NewRequest(http.MethodPut, "/api/tasks/"+taskID.String()+"/webhooks", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT task status = %d body=%s", rec.Code, rec.Body.String())
	}
	if stub.lastTaskID != taskID {
		t.Fatalf("task id = %s, want %s", stub.lastTaskID, taskID)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/tasks/not-a-uuid/webhooks", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("GET invalid task id status = %d, want 400", rec.Code)
	}

	stub.err = apperr.Forbidden("only owner/admin can manage family webhooks")
	req = httptest.NewRequest(http.MethodGet, "/api/family-webhooks", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("forbidden status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Success bool `json:"success"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Success {
		t.Fatal("forbidden response success should be false")
	}
}
