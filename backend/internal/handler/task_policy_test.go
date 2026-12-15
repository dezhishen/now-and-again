package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	// Register built-in strategies for this handler-only test binary.
	_ "github.com/dezhishen/now-and-again/backend/pkg/todopolicy/builtin"
)

func TestListPreviousTodoStrategies(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/api/task-policies", (&TaskHandlers{}).ListPreviousTodoStrategies)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/task-policies", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Success bool `json:"success"`
		Data    []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !resp.Success {
		t.Fatalf("success=false body=%s", rec.Body.String())
	}
	found := map[string]bool{}
	for _, p := range resp.Data {
		found[p.Name] = p.Description != ""
	}
	for _, name := range []string{"keep", "update_time", "skip", "allow_multiple"} {
		if !found[name] {
			t.Errorf("strategy %q missing from response: %+v", name, resp.Data)
		}
	}
}
