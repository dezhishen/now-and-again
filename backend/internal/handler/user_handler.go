package handler

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/types"
	"github.com/gin-gonic/gin"
)

type rtKey struct{}

func (h *UserHandlers) Register(c *gin.Context) {
	req, err := bindJSON[types.CreateUserRequest](c)
	if err != nil {
		validationError(c, err)
		return
	}
	user, err := h.C.Register(c.Request.Context(), req)
	if err != nil {
		serverError(c, err)
		return
	}
	created(c, user)
}

func (h *UserHandlers) Login(c *gin.Context) {
	req, err := bindJSON[types.LoginRequest](c)
	if err != nil {
		validationError(c, err)
		return
	}
	pair, err := h.C.Login(c.Request.Context(), req)
	if err != nil {
		serverError(c, err)
		return
	}
	setRefreshCookie(c, pair.RefreshToken)
	ok(c, gin.H{
		"access_token": pair.AccessToken,
		"expires_in":   pair.ExpiresIn,
		"user":         pair.User,
	})
}

func (h *UserHandlers) Refresh(c *gin.Context) {
	rt, err := c.Cookie("refresh_token")
	if err != nil || rt == "" {
		badRequest(c, "missing refresh token")
		return
	}
	pair, err := h.C.Refresh(c.Request.Context(), rt)
	if err != nil {
		c.SetCookie("refresh_token", "", -1, "/", "", refreshCookieSecure(c), true)
		if errors.Is(err, types.ErrRefreshTokenInvalid) {
			unauthorized(c, "refresh token已失效，请重新登录")
			return
		}
		serverError(c, err)
		return
	}
	setRefreshCookie(c, pair.RefreshToken)
	ok(c, gin.H{
		"access_token": pair.AccessToken,
		"expires_in":   pair.ExpiresIn,
		"user":         pair.User,
	})
}

func (h *UserHandlers) Logout(c *gin.Context) {
	rt, _ := c.Cookie("refresh_token")
	if rt != "" {
		ctx := context.WithValue(c.Request.Context(), rtKey{}, rt)
		c.Request = c.Request.WithContext(ctx)
		_ = h.C.Logout(c.Request.Context())
	}
	c.SetCookie("refresh_token", "", -1, "/", "", refreshCookieSecure(c), true)
	ok(c, gin.H{"message": "logged out"})
}

func (h *UserHandlers) GetMe(c *gin.Context) {
	user, err := h.C.GetMe(userCtx(c))
	if err != nil {
		unauthorized(c, err.Error())
		return
	}
	ok(c, user)
}

func (h *UserHandlers) UpdateMe(c *gin.Context) {
	req, err := bindJSON[types.UpdateUserRequest](c)
	if err != nil {
		validationError(c, err)
		return
	}
	user, err := h.C.UpdateMe(userCtx(c), req)
	if err != nil {
		serverError(c, err)
		return
	}
	ok(c, user)
}

func (h *UserHandlers) ListUsers(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	req := &types.ListUsersRequest{
		Query:    c.Query("q"),
		Page:     page,
		PageSize: pageSize,
	}

	resp, err := h.C.ListUsers(userCtx(c), req)
	if err != nil {
		serverError(c, err)
		return
	}
	ok(c, resp)
}

func (h *UserHandlers) ResetPassword(c *gin.Context) {
	req, err := bindJSON[types.ResetPasswordRequest](c)
	if err != nil {
		validationError(c, err)
		return
	}
	pwd, err := h.C.ResetPassword(userCtx(c), req)
	if err != nil {
		serverError(c, err)
		return
	}
	ok(c, gin.H{"message": "password reset successfully", "password": pwd})
}

func (h *UserHandlers) ChangePassword(c *gin.Context) {
	req, err := bindJSON[types.ChangePasswordRequest](c)
	if err != nil {
		validationError(c, err)
		return
	}
	if err := h.C.ChangePassword(userCtx(c), req); err != nil {
		serverError(c, err)
		return
	}
	ok(c, gin.H{"message": "password changed"})
}

func refreshCookieSecure(c *gin.Context) bool {
	return c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
}

func setRefreshCookie(c *gin.Context, token string) {
	c.SetCookie("refresh_token", token, int((7 * 24 * time.Hour).Seconds()), "/", "", refreshCookieSecure(c), true)
}
