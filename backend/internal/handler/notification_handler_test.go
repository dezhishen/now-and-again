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

type stubNotificationContract struct {
	plugins       []types.NotificationChannelPlugin
	channels      []types.NotificationChannel
	setting       *types.NotificationSetting
	taskSetting   *types.NotificationSetting
	testResult    *types.NotificationSendResult
	err           error
	lastChannelID string
	lastTaskID    uuid.UUID
	lastInput     any
	lastTestInput types.NotificationChannelTestRequest
	lastSetting   types.NotificationSettingInput
	lastTaskInput types.NotificationSettingInput
}

func (s *stubNotificationContract) ListChannelPlugins(context.Context) []types.NotificationChannelPlugin {
	return s.plugins
}
func (s *stubNotificationContract) ListChannels(context.Context) ([]types.NotificationChannel, error) {
	return s.channels, s.err
}
func (s *stubNotificationContract) CreateChannel(_ context.Context, input types.NotificationChannelInput) (*types.NotificationChannel, error) {
	s.lastInput = input
	if s.err != nil {
		return nil, s.err
	}
	return &types.NotificationChannel{ID: uuid.NewString(), Name: input.Name, Channel: input.Channel, Enabled: input.Enabled, Config: input.Config}, nil
}
func (s *stubNotificationContract) UpdateChannel(_ context.Context, channelID string, input types.NotificationChannelInput) (*types.NotificationChannel, error) {
	s.lastChannelID = channelID
	s.lastInput = input
	if s.err != nil {
		return nil, s.err
	}
	return &types.NotificationChannel{ID: channelID, Name: input.Name, Channel: input.Channel, Enabled: input.Enabled, Config: input.Config}, nil
}
func (s *stubNotificationContract) DeleteChannel(_ context.Context, channelID string) error {
	s.lastChannelID = channelID
	return s.err
}
func (s *stubNotificationContract) TestChannel(_ context.Context, channelID string, input types.NotificationChannelTestRequest) (*types.NotificationSendResult, error) {
	s.lastChannelID = channelID
	s.lastTestInput = input
	if s.err != nil {
		return nil, s.err
	}
	if s.testResult != nil {
		return s.testResult, nil
	}
	return &types.NotificationSendResult{ChannelID: channelID, Success: true}, nil
}
func (s *stubNotificationContract) GetFamilySetting(context.Context) (*types.NotificationSetting, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.setting == nil {
		return &types.NotificationSetting{Enabled: false}, nil
	}
	return s.setting, nil
}
func (s *stubNotificationContract) PutFamilySetting(_ context.Context, input types.NotificationSettingInput) (*types.NotificationSetting, error) {
	s.lastSetting = input
	if s.err != nil {
		return nil, s.err
	}
	return &types.NotificationSetting{ID: "global-1", Enabled: input.Enabled, ChannelIDs: input.ChannelIDs}, nil
}
func (s *stubNotificationContract) GetTaskSetting(_ context.Context, taskID uuid.UUID) (*types.NotificationSetting, error) {
	s.lastTaskID = taskID
	if s.err != nil {
		return nil, s.err
	}
	return s.taskSetting, nil
}
func (s *stubNotificationContract) PutTaskSetting(_ context.Context, taskID uuid.UUID, input types.NotificationSettingInput) (*types.NotificationSetting, error) {
	s.lastTaskID = taskID
	s.lastTaskInput = input
	if s.err != nil {
		return nil, s.err
	}
	id := taskID.String()
	return &types.NotificationSetting{ID: "task-setting-1", TaskID: &id, Enabled: input.Enabled, ChannelIDs: input.ChannelIDs}, nil
}

func newNotificationTestRouter(stub *stubNotificationContract) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := &NotificationHandlers{Svc: stub}
	router := gin.New()
	router.GET("/api/notification-channel-plugins", h.ListChannelPlugins)
	router.GET("/api/notification-channels", h.ListChannels)
	router.POST("/api/notification-channels", h.CreateChannel)
	router.PUT("/api/notification-channels/:channel_id", h.UpdateChannel)
	router.DELETE("/api/notification-channels/:channel_id", h.DeleteChannel)
	router.POST("/api/notification-channels/:channel_id/test", h.TestChannel)
	router.GET("/api/notification-settings", h.GetFamilySetting)
	router.PUT("/api/notification-settings", h.PutFamilySetting)
	router.GET("/api/tasks/:task_id/notification-settings", h.GetTaskSetting)
	router.PUT("/api/tasks/:task_id/notification-settings", h.PutTaskSetting)
	return router
}

func doNotificationRequest(router *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestNotificationHandlers_ChannelRoutes(t *testing.T) {
	stub := &stubNotificationContract{
		plugins:  []types.NotificationChannelPlugin{{Name: "email", DisplayName: "Email", ConfigSchema: []types.NotificationConfigField{{Key: "smtp_host"}}}},
		channels: []types.NotificationChannel{{ID: "c1", Name: "email-1", Channel: "email"}},
	}
	router := newNotificationTestRouter(stub)

	rec := doNotificationRequest(router, http.MethodGet, "/api/notification-channel-plugins", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET plugins status = %d body=%s", rec.Code, rec.Body.String())
	}
	var pluginsResp struct {
		Success bool `json:"success"`
		Data    []struct {
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &pluginsResp); err != nil || !pluginsResp.Success || len(pluginsResp.Data) != 1 || pluginsResp.Data[0].Name != "email" {
		t.Fatalf("plugins response = %s err=%v", rec.Body.String(), err)
	}

	rec = doNotificationRequest(router, http.MethodGet, "/api/notification-channels", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET channels status = %d body=%s", rec.Code, rec.Body.String())
	}

	createBody := `{"name":"email-1","channel":"email","enabled":true,"config":{"smtp_host":"smtp.example.com"},"sort_order":1}`
	rec = doNotificationRequest(router, http.MethodPost, "/api/notification-channels", createBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST channels status = %d body=%s", rec.Code, rec.Body.String())
	}
	createInput, ok := stub.lastInput.(types.NotificationChannelInput)
	if !ok || createInput.Channel != "email" || createInput.Config["smtp_host"] != "smtp.example.com" {
		t.Fatalf("create input = %+v", stub.lastInput)
	}

	channelID := uuid.NewString()
	updateBody := `{"name":"email-2","channel":"email","enabled":false,"config":{}}`
	rec = doNotificationRequest(router, http.MethodPut, "/api/notification-channels/"+channelID, updateBody)
	if rec.Code != http.StatusOK || stub.lastChannelID != channelID {
		t.Fatalf("PUT channel status=%d id=%s body=%s", rec.Code, stub.lastChannelID, rec.Body.String())
	}
	rec = doNotificationRequest(router, http.MethodPut, "/api/notification-channels/not-a-uuid", updateBody)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT invalid channel id status = %d, want 400", rec.Code)
	}
	rec = doNotificationRequest(router, http.MethodDelete, "/api/notification-channels/"+channelID, "")
	if rec.Code != http.StatusOK || stub.lastChannelID != channelID {
		t.Fatalf("DELETE channel status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = doNotificationRequest(router, http.MethodPost, "/api/notification-channels/"+channelID+"/test", `{"title":"hello","content":"world"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST test channel status = %d body=%s", rec.Code, rec.Body.String())
	}
	if stub.lastTestInput.Title != "hello" || stub.lastTestInput.Content != "world" {
		t.Fatalf("test input = %+v", stub.lastTestInput)
	}

	stub.err = apperr.Forbidden("only owner/admin can manage notification channels")
	rec = doNotificationRequest(router, http.MethodGet, "/api/notification-channels", "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("forbidden status = %d body=%s", rec.Code, rec.Body.String())
	}
	var errResp struct {
		Success bool `json:"success"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
	if errResp.Success {
		t.Fatal("forbidden response success should be false")
	}
}

func TestNotificationHandlers_SettingsRoutes(t *testing.T) {
	stub := &stubNotificationContract{
		setting: &types.NotificationSetting{ID: "global-1", Enabled: true, ChannelIDs: []string{"c1"}},
	}
	router := newNotificationTestRouter(stub)

	rec := doNotificationRequest(router, http.MethodGet, "/api/notification-settings", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET family setting status = %d body=%s", rec.Code, rec.Body.String())
	}
	rec = doNotificationRequest(router, http.MethodPut, "/api/notification-settings", `{"enabled":true,"channel_ids":["c1","c2"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT family setting status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !stub.lastSetting.Enabled || len(stub.lastSetting.ChannelIDs) != 2 {
		t.Fatalf("family setting input = %+v", stub.lastSetting)
	}

	taskID := uuid.New()
	rec = doNotificationRequest(router, http.MethodGet, "/api/tasks/"+taskID.String()+"/notification-settings", "")
	if rec.Code != http.StatusOK || stub.lastTaskID != taskID {
		t.Fatalf("GET task setting status=%d id=%s body=%s", rec.Code, stub.lastTaskID, rec.Body.String())
	}
	rec = doNotificationRequest(router, http.MethodPut, "/api/tasks/"+taskID.String()+"/notification-settings", `{"enabled":false,"channel_ids":[]}`)
	if rec.Code != http.StatusOK || stub.lastTaskID != taskID || stub.lastTaskInput.Enabled {
		t.Fatalf("PUT task setting status=%d id=%s input=%+v body=%s", rec.Code, stub.lastTaskID, stub.lastTaskInput, rec.Body.String())
	}
	rec = doNotificationRequest(router, http.MethodGet, "/api/tasks/not-a-uuid/notification-settings", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("GET invalid task id status = %d, want 400", rec.Code)
	}
	rec = doNotificationRequest(router, http.MethodPut, "/api/tasks/not-a-uuid/notification-settings", `{"enabled":true}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT invalid task id status = %d, want 400", rec.Code)
	}

	stub.err = apperr.Forbidden("only owner/admin can manage notification settings")
	rec = doNotificationRequest(router, http.MethodPut, "/api/notification-settings", `{"enabled":true,"channel_ids":[]}`)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("PUT forbidden status = %d body=%s", rec.Code, rec.Body.String())
	}
}
