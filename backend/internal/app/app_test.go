package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/dezhishen/now-and-again/backend/internal/config"
)

type apiResponse struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *struct {
		Code    string `json:"code"`
		Summary string `json:"summary"`
	} `json:"error"`
}

func smokeRequest(t *testing.T, router *gin.Engine, method, path string, body any, headers map[string]string) (*httptest.ResponseRecorder, apiResponse) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	var resp apiResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("%s %s: decode response (status %d): %v body=%s", method, path, rec.Code, err, rec.Body.String())
	}
	return rec, resp
}

func TestAPI_SmokeCreateTaskTriggerTodo(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("NA_SYNC_TEMPLATES_ON_STARTUP", "false")
	t.Setenv("NA_FAMILY_DEFAULTS_INIT", "false")

	dir := t.TempDir()
	dbPath := filepath.Join(dir, "smoke.db")
	cfg := &config.Config{
		Port:      "0",
		JWTSecret: "smoke-secret",
		DataDir:   dir,
		UploadDir: filepath.Join(dir, "uploads"),
		Database: config.DatabaseConfig{
			DSN:  dbPath,
			Path: dbPath,
		},
	}
	application, err := New(cfg)
	if err != nil {
		t.Fatalf("app.New: %v", err)
	}
	if application.Router == nil {
		t.Fatal("router is nil")
	}

	rec, _ := smokeRequest(t, application.Router, http.MethodGet, "/api/system/status", nil, nil)
	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"status":"ok"`)) {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp apiResponse

	regBody := map[string]any{
		"username":     "smokeuser",
		"email":        "smoke@example.com",
		"password":     "password123",
		"display_name": "Smoke User",
	}
	rec, _ = smokeRequest(t, application.Router, http.MethodPost, "/api/auth/register", regBody, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register status = %d body=%s", rec.Code, rec.Body.String())
	}

	rec, resp = smokeRequest(t, application.Router, http.MethodPost, "/api/auth/login", map[string]any{
		"username": "smokeuser",
		"password": "password123",
	}, nil)
	if rec.Code != http.StatusOK || !resp.Success {
		t.Fatalf("login status = %d body=%s", rec.Code, rec.Body.String())
	}
	var loginData struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(resp.Data, &loginData); err != nil || loginData.AccessToken == "" {
		t.Fatalf("decode login token: %v data=%s", err, resp.Data)
	}
	authHeaders := map[string]string{"Authorization": "Bearer " + loginData.AccessToken}

	rec, resp = smokeRequest(t, application.Router, http.MethodPost, "/api/families", map[string]any{
		"name":     "Smoke Family",
		"timezone": "Asia/Shanghai",
	}, authHeaders)
	if rec.Code != http.StatusCreated || !resp.Success {
		t.Fatalf("create family status = %d body=%s", rec.Code, rec.Body.String())
	}
	var familyData struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(resp.Data, &familyData); err != nil || familyData.ID == "" {
		t.Fatalf("decode family: %v data=%s", err, resp.Data)
	}
	headers := map[string]string{
		"Authorization": "Bearer " + loginData.AccessToken,
		"X-Family-Id":   familyData.ID,
		"X-Timezone":    "Asia/Shanghai",
	}

	rec, resp = smokeRequest(t, application.Router, http.MethodPost, "/api/tasks", map[string]any{
		"task": map[string]any{
			"name":          "Smoke Task",
			"schedule_type": "daily",
			"schedule_data": map[string]any{"time": "09:00"},
			"timezone":      "Asia/Shanghai",
			"enabled":       true,
			"kind":          "simple",
		},
	}, headers)
	if rec.Code != http.StatusCreated || !resp.Success {
		t.Fatalf("create task status = %d body=%s", rec.Code, rec.Body.String())
	}
	var taskData struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(resp.Data, &taskData); err != nil || taskData.ID == "" {
		t.Fatalf("decode task: %v data=%s", err, resp.Data)
	}

	rec, _ = smokeRequest(t, application.Router, http.MethodPost, fmt.Sprintf("/api/tasks/%s/trigger", taskData.ID), nil, headers)
	if rec.Code != http.StatusOK {
		t.Fatalf("trigger status = %d body=%s", rec.Code, rec.Body.String())
	}

	rec, resp = smokeRequest(t, application.Router, http.MethodGet, "/api/task-policies", nil, authHeaders)
	if rec.Code != http.StatusOK || !resp.Success {
		t.Fatalf("list policies status = %d body=%s", rec.Code, rec.Body.String())
	}
	var policies []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(resp.Data, &policies); err != nil || len(policies) < 4 {
		t.Fatalf("decode policies: err=%v data=%s", err, resp.Data)
	}

	rec, resp = smokeRequest(t, application.Router, http.MethodGet, "/api/todos", nil, headers)
	if rec.Code != http.StatusOK || !resp.Success {
		t.Fatalf("list todos status = %d body=%s", rec.Code, rec.Body.String())
	}
	var todos []map[string]any
	if err := json.Unmarshal(resp.Data, &todos); err != nil || len(todos) != 1 {
		t.Fatalf("decode todos: err=%v count=%d data=%s", err, len(todos), resp.Data)
	}

	// Typed apperr mapping: unknown task must be 404 rather than 500.
	rec, resp = smokeRequest(t, application.Router, http.MethodGet, "/api/tasks/00000000-0000-0000-0000-000000000001", nil, headers)
	if rec.Code != http.StatusNotFound || resp.Success || resp.Error == nil || resp.Error.Code != "NOT_FOUND" {
		t.Fatalf("unknown task status = %d body=%s", rec.Code, rec.Body.String())
	}
}
