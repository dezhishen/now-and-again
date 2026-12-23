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
	testResult    *types.NotificationSendResult
	err           error
	lastChannelID string
	lastInput     any
	lastTestInput types.NotificationChannelTestRequest
	lastSetting   types.NotificationSettingInput
	lastEvents    []types.NotificationEventSettingInput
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
func (s *stubNotificationContract) GetSetting(context.Context) (*types.NotificationSetting, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.setting == nil {
		return &types.NotificationSetting{Enabled: false}, nil
	}
	return s.setting, nil
}
func (s *stubNotificationContract) PutSetting(_ context.Context, input types.NotificationSettingInput) (*types.NotificationSetting, error) {
	s.lastSetting = input
	if s.err != nil {
		return nil, s.err
	}
	return &types.NotificationSetting{ID: "setting-1", Enabled: input.Enabled, ChannelIDs: input.ChannelIDs, QuietHours: input.QuietHours}, nil
}

func (s *stubNotificationContract) GetEventSettings(context.Context) (*types.NotificationEventCatalog, error) {
	if s.err != nil {
		return nil, s.err
	}
	return &types.NotificationEventCatalog{
		Definitions: types.NotificationEventDefinitions(),
		Settings: []types.NotificationEventSetting{
			{Event: types.NotificationEventTodoDueSoon, Enabled: true, ChannelIDs: []string{"c1"}, Options: map[string]any{"lead_minutes": 60}},
		},
	}, nil
}
func (s *stubNotificationContract) PutEventSettings(_ context.Context, inputs []types.NotificationEventSettingInput) ([]types.NotificationEventSetting, error) {
	s.lastEvents = inputs
	if s.err != nil {
		return nil, s.err
	}
	return []types.NotificationEventSetting{{Event: inputs[0].Event, Enabled: inputs[0].Enabled, ChannelIDs: inputs[0].ChannelIDs, Options: inputs[0].Options}}, nil
}

func newNotificationTestRouter(stub *stubNotificationContract) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := &NotificationHandlers{Svc: stub}
	router := gin.New()
	router.GET("/api/notification-channel-plugins", h.ListChannelPlugins)
	router.GET("/api/users/me/notification-channels", h.ListChannels)
	router.POST("/api/users/me/notification-channels", h.CreateChannel)
	router.PUT("/api/users/me/notification-channels/:channel_id", h.UpdateChannel)
	router.DELETE("/api/users/me/notification-channels/:channel_id", h.DeleteChannel)
	router.POST("/api/users/me/notification-channels/:channel_id/test", h.TestChannel)
	router.GET("/api/users/me/notification-settings", h.GetSetting)
	router.PUT("/api/users/me/notification-settings", h.PutSetting)
	router.GET("/api/users/me/notification-event-settings", h.GetEventSettings)
	router.PUT("/api/users/me/notification-event-settings", h.PutEventSettings)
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

	rec = doNotificationRequest(router, http.MethodGet, "/api/users/me/notification-channels", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET channels status = %d body=%s", rec.Code, rec.Body.String())
	}

	createBody := `{"name":"email-1","channel":"email","enabled":true,"config":{"smtp_host":"smtp.example.com"},"sort_order":1}`
	rec = doNotificationRequest(router, http.MethodPost, "/api/users/me/notification-channels", createBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST channels status = %d body=%s", rec.Code, rec.Body.String())
	}
	createInput, ok := stub.lastInput.(types.NotificationChannelInput)
	if !ok || createInput.Channel != "email" || createInput.Config["smtp_host"] != "smtp.example.com" {
		t.Fatalf("create input = %+v", stub.lastInput)
	}

	channelID := uuid.NewString()
	updateBody := `{"name":"email-2","channel":"email","enabled":false,"config":{}}`
	rec = doNotificationRequest(router, http.MethodPut, "/api/users/me/notification-channels/"+channelID, updateBody)
	if rec.Code != http.StatusOK || stub.lastChannelID != channelID {
		t.Fatalf("PUT channel status=%d id=%s body=%s", rec.Code, stub.lastChannelID, rec.Body.String())
	}
	rec = doNotificationRequest(router, http.MethodPut, "/api/users/me/notification-channels/not-a-uuid", updateBody)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT invalid channel id status = %d, want 400", rec.Code)
	}
	rec = doNotificationRequest(router, http.MethodDelete, "/api/users/me/notification-channels/"+channelID, "")
	if rec.Code != http.StatusOK || stub.lastChannelID != channelID {
		t.Fatalf("DELETE channel status=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = doNotificationRequest(router, http.MethodPost, "/api/users/me/notification-channels/"+channelID+"/test", `{"title":"hello","content":"world"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST test channel status = %d body=%s", rec.Code, rec.Body.String())
	}
	if stub.lastTestInput.Title != "hello" || stub.lastTestInput.Content != "world" {
		t.Fatalf("test input = %+v", stub.lastTestInput)
	}

	stub.err = apperr.Unauthorized("authentication required")
	rec = doNotificationRequest(router, http.MethodGet, "/api/users/me/notification-channels", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d body=%s", rec.Code, rec.Body.String())
	}
	var errResp struct {
		Success bool `json:"success"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
	if errResp.Success {
		t.Fatal("unauthorized response success should be false")
	}
}

func TestNotificationHandlers_SettingRoutes(t *testing.T) {
	stub := &stubNotificationContract{
		setting: &types.NotificationSetting{
			ID: "setting-1", Enabled: true, ChannelIDs: []string{"c1"},
			QuietHours: types.NotificationQuietHours{Enabled: true, Start: "22:00", End: "08:00", Timezone: "Asia/Shanghai"},
		},
	}
	router := newNotificationTestRouter(stub)

	rec := doNotificationRequest(router, http.MethodGet, "/api/users/me/notification-settings", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET setting status = %d body=%s", rec.Code, rec.Body.String())
	}
	rec = doNotificationRequest(router, http.MethodPut, "/api/users/me/notification-settings",
		`{"enabled":true,"channel_ids":["c1","c2"],"quiet_hours":{"enabled":true,"start":"22:00","end":"08:00","timezone":"UTC"}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT setting status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !stub.lastSetting.Enabled || len(stub.lastSetting.ChannelIDs) != 2 ||
		!stub.lastSetting.QuietHours.Enabled || stub.lastSetting.QuietHours.Timezone != "UTC" {
		t.Fatalf("setting input = %+v", stub.lastSetting)
	}

	rec = doNotificationRequest(router, http.MethodPut, "/api/users/me/notification-settings", `{"enabled":true}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT minimal setting status = %d body=%s", rec.Code, rec.Body.String())
	}

	stub.err = apperr.Validation("invalid quiet_hours timezone: Mars/Olympus")
	rec = doNotificationRequest(router, http.MethodPut, "/api/users/me/notification-settings", `{"enabled":true}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT invalid setting status = %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestNotificationHandlers_EventSettingRoutes(t *testing.T) {
	stub := &stubNotificationContract{}
	router := newNotificationTestRouter(stub)

	rec := doNotificationRequest(router, http.MethodGet, "/api/users/me/notification-event-settings", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET event settings status = %d body=%s", rec.Code, rec.Body.String())
	}
	rec = doNotificationRequest(router, http.MethodPut, "/api/users/me/notification-event-settings",
		`[{"event":"todo_due_soon","enabled":true,"channel_ids":["c1"],"quiet_hours":{"enabled":true,"start":"23:00","end":"07:00","timezone":"UTC"},"options":{"lead_minutes":30}}]`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT event settings status = %d body=%s", rec.Code, rec.Body.String())
	}
	if len(stub.lastEvents) != 1 || stub.lastEvents[0].Event != types.NotificationEventTodoDueSoon ||
		len(stub.lastEvents[0].ChannelIDs) != 1 || stub.lastEvents[0].QuietHours == nil ||
		stub.lastEvents[0].QuietHours.Start != "23:00" {
		t.Fatalf("event setting input = %+v", stub.lastEvents)
	}

	stub.err = apperr.Validation("unknown notification event")
	rec = doNotificationRequest(router, http.MethodPut, "/api/users/me/notification-event-settings",
		`[{"event":"unknown","enabled":true}]`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT invalid event settings status = %d body=%s", rec.Code, rec.Body.String())
	}
}
