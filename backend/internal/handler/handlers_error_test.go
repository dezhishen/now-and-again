package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/dezhishen/now-and-again/backend/internal/apperr"
)

func runTryHandleKnownError(t *testing.T, err error) (bool, int, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	handled := tryHandleKnownError(c, err)
	if !handled {
		return false, rec.Code, ""
	}
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return true, rec.Code, body.Error.Code
}

func TestTryHandleKnownError_TypedErrors(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		status  int
		code    string
		handled bool
	}{
		{"not_found", fmt.Errorf("load: %w", apperr.NotFound("task not found")), http.StatusNotFound, "NOT_FOUND", true},
		{"forbidden", apperr.Forbidden("only owner can do this"), http.StatusForbidden, "FORBIDDEN", true},
		{"conflict", apperr.Conflict("already exists"), http.StatusConflict, "CONFLICT", true},
		{"unauthorized", apperr.Unauthorized("not authenticated"), http.StatusUnauthorized, "UNAUTHORIZED", true},
		{"validation", apperr.Validation("invalid timezone"), http.StatusBadRequest, "VALIDATION_ERROR", true},
		{"internal", apperr.Wrap(apperr.KindInternal, "db", errors.New("boom")), http.StatusInternalServerError, "INTERNAL_ERROR", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handled, status, code := runTryHandleKnownError(t, tc.err)
			if handled != tc.handled || status != tc.status || code != tc.code {
				t.Fatalf("got handled=%v status=%d code=%q, want %v %d %q", handled, status, code, tc.handled, tc.status, tc.code)
			}
		})
	}
}

func TestTryHandleKnownError_GormNotFound(t *testing.T) {
	handled, status, code := runTryHandleKnownError(t, fmt.Errorf("find task: %w", gorm.ErrRecordNotFound))
	if !handled || status != http.StatusNotFound || code != "NOT_FOUND" {
		t.Fatalf("gorm not found got handled=%v status=%d code=%q", handled, status, code)
	}
}

func TestTryHandleKnownError_RemovedStringHeuristics(t *testing.T) {
	if handled, _, _ := runTryHandleKnownError(t, errors.New("resource not found")); handled {
		t.Fatal("raw string errors should no longer be guessed by message matching")
	}
	if handled, _, _ := runTryHandleKnownError(t, errors.New("some unexpected failure")); handled {
		t.Fatal("unknown error should not be handled as a known error")
	}
}
