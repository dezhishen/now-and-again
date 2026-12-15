package handler

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/dezhishen/now-and-again/backend/internal/apperr"
	"github.com/dezhishen/now-and-again/backend/internal/requestctx"
	"github.com/dezhishen/now-and-again/backend/pkg/contracts"
	"github.com/dezhishen/now-and-again/backend/pkg/logger"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// ─── Context helpers ──────────────────────────────────────────────

func userCtx(c *gin.Context) context.Context {
	var scope requestctx.Scope
	if uid, ok := c.Get("user_id"); ok {
		scope.UserID, _ = uid.(string)
	}
	if fid, ok := c.Get("family_id"); ok {
		scope.FamilyID, _ = fid.(string)
	}
	if tz, ok := c.Get("request_timezone"); ok {
		scope.RequestTimezone, _ = tz.(string)
	}
	return requestctx.WithScope(c.Request.Context(), scope)
}

func familyID(c *gin.Context) string {
	fid, _ := c.Get("family_id")
	if fid != nil {
		return fid.(string)
	}
	return ""
}

// ─── Response helpers — all use unified types.APIError ────────────

func ok(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, gin.H{"success": true, "data": data})
}
func created(c *gin.Context, data interface{}) {
	c.JSON(http.StatusCreated, gin.H{"success": true, "data": data})
}

func apiError(c *gin.Context, status int, code types.ErrorCode, summary string) {
	c.AbortWithStatusJSON(status, gin.H{
		"success": false,
		"error":   types.APIError{Code: code, Summary: summary},
	})
}

func apiErrorDetails(c *gin.Context, status int, code types.ErrorCode, summary string, details []types.FieldError) {
	c.AbortWithStatusJSON(status, gin.H{
		"success": false,
		"error":   types.APIError{Code: code, Summary: summary, Details: details},
	})
}

func badRequest(c *gin.Context, summary string) {
	apiError(c, http.StatusBadRequest, types.ErrBadRequest, summary)
}

func serverError(c *gin.Context, err error) {
	if tryHandleKnownError(c, err) {
		return
	}
	logger.Errorf("handler error: %v", err)
	apiError(c, http.StatusInternalServerError, types.ErrInternal, "服务器内部错误")
}

func tryHandleKnownError(c *gin.Context, err error) bool {
	if err == nil {
		return false
	}

	// Typed application errors take precedence over legacy string matching.
	if ae, ok := apperr.As(err); ok {
		if action := appErrorActions[ae.Kind]; action != nil {
			action.Handle(c, ae)
			return true
		}
	}

	if errors.Is(err, types.ErrRefreshTokenInvalid) {
		unauthorized(c, "登录状态已过期，请重新登录")
		return true
	}

	if errors.Is(err, types.ErrInvalidInviteCode) {
		badRequest(c, "邀请码无效")
		return true
	}

	if errors.Is(err, gorm.ErrRecordNotFound) {
		notFound(c, "resource not found")
		return true
	}

	return false
}

func unauthorized(c *gin.Context, summary string) {
	apiError(c, http.StatusUnauthorized, types.ErrUnauthorized, summary)
}

func notFound(c *gin.Context, summary string) {
	apiError(c, http.StatusNotFound, types.ErrNotFound, summary)
}

// validationError returns a structured 400 with field-level details.
func validationError(c *gin.Context, err error) {
	var ve validator.ValidationErrors
	if errors.As(err, &ve) {
		fields := make([]types.FieldError, 0, len(ve))
		for _, fe := range ve {
			fields = append(fields, types.FieldError{
				Field:   lowerFirst(fe.Field()),
				Message: validationMsg(fe),
			})
		}
		apiErrorDetails(c, http.StatusBadRequest, types.ErrValidation, "参数校验失败", fields)
		return
	}
	badRequest(c, err.Error())
}

func lowerFirst(s string) string {
	if len(s) == 0 {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// appErrorAction maps an apperr kind to its HTTP response strategy.
type appErrorAction interface {
	Handle(c *gin.Context, ae *apperr.Error)
}

type appErrorActionFunc func(c *gin.Context, ae *apperr.Error)

func (f appErrorActionFunc) Handle(c *gin.Context, ae *apperr.Error) { f(c, ae) }

var appErrorActions = map[apperr.Kind]appErrorAction{
	apperr.KindNotFound: appErrorActionFunc(func(c *gin.Context, ae *apperr.Error) {
		notFound(c, ae.Error())
	}),
	apperr.KindForbidden: appErrorActionFunc(func(c *gin.Context, ae *apperr.Error) {
		apiError(c, http.StatusForbidden, types.ErrForbidden, ae.Error())
	}),
	apperr.KindConflict: appErrorActionFunc(func(c *gin.Context, ae *apperr.Error) {
		apiError(c, http.StatusConflict, types.ErrConflict, ae.Error())
	}),
	apperr.KindUnauthorized: appErrorActionFunc(func(c *gin.Context, ae *apperr.Error) {
		unauthorized(c, ae.Error())
	}),
	apperr.KindValidation: appErrorActionFunc(func(c *gin.Context, ae *apperr.Error) {
		if len(ae.Fields) > 0 {
			fields := make([]types.FieldError, 0, len(ae.Fields))
			for _, f := range ae.Fields {
				fields = append(fields, types.FieldError{Field: f.Field, Message: f.Message})
			}
			apiErrorDetails(c, http.StatusBadRequest, types.ErrValidation, ae.Error(), fields)
			return
		}
		apiError(c, http.StatusBadRequest, types.ErrValidation, ae.Error())
	}),
	apperr.KindBadRequest: appErrorActionFunc(func(c *gin.Context, ae *apperr.Error) {
		badRequest(c, ae.Error())
	}),
	apperr.KindInternal: appErrorActionFunc(func(c *gin.Context, ae *apperr.Error) {
		logger.Errorf("handler internal error: %v", ae)
		apiError(c, http.StatusInternalServerError, types.ErrInternal, "服务器内部错误")
	}),
}

// validationMessageAction formats a single validation failure.
type validationMessageAction interface {
	Format(fe validator.FieldError) string
}

type validationMessageFunc func(fe validator.FieldError) string

func (f validationMessageFunc) Format(fe validator.FieldError) string { return f(fe) }

var validationMessageActions = map[string]validationMessageAction{
	"required": validationMessageFunc(func(validator.FieldError) string { return "不能为空" }),
	"min": validationMessageFunc(func(fe validator.FieldError) string {
		return "长度不足，最小 " + fe.Param()
	}),
	"max": validationMessageFunc(func(fe validator.FieldError) string {
		return "超出最大长度限制 " + fe.Param()
	}),
	"email": validationMessageFunc(func(validator.FieldError) string { return "邮箱格式不正确" }),
}

var validationMessageFallback = validationMessageFunc(func(fe validator.FieldError) string {
	return "校验失败: " + fe.Tag()
})

func validationMsg(fe validator.FieldError) string {
	action := validationMessageActions[fe.Tag()]
	if action == nil {
		action = validationMessageFallback
	}
	return action.Format(fe)
}

// ─── Param parsers ────────────────────────────────────────────────

func bindJSON[T any](c *gin.Context) (*T, error) {
	var req T
	if err := c.ShouldBindJSON(&req); err != nil {
		return nil, err
	}
	return &req, nil
}

func paramUUID(c *gin.Context, name string) (uuid.UUID, error) {
	return uuid.Parse(c.Param(name))
}
func queryInt(c *gin.Context, name string, defaultVal int) int {
	s := c.Query(name)
	if s == "" {
		return defaultVal
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return defaultVal
	}
	return v
}

// ─── Handler structs ──────────────────────────────────────────────

type AllHandlers struct {
	User      *UserHandlers
	Family    *FamilyHandlers
	ApiKey    *ApiKeyHandlers
	FloorPlan *FloorPlanHandlers
}

type UserHandlers struct{ C contracts.UserContract }
type FamilyHandlers struct{ C contracts.FamilyContract }
type ApiKeyHandlers struct{ C contracts.ApiKeyContract }
type FloorPlanHandlers struct{ C contracts.FloorPlanContract }

func NewHandlers(all *contracts.AllContracts) *AllHandlers {
	return &AllHandlers{
		User:      &UserHandlers{C: all.User},
		Family:    &FamilyHandlers{C: all.Family},
		ApiKey:    &ApiKeyHandlers{C: all.ApiKey},
		FloorPlan: &FloorPlanHandlers{C: all.FloorPlan},
	}
}
