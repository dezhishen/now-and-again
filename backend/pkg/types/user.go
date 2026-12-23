package types

import (
	"encoding/json"
	"time"
)

// ─── User ─────────────────────────────────────────────────────────

const (
	TodoViewStyleList     = "list"
	TodoViewStyleCalendar = "calendar"
)

const (
	TodoCalendarViewToday = "today"
	TodoCalendarViewWeek  = "week"
	TodoCalendarViewMonth = "month"
)

type User struct {
	ID               string    `json:"id"`
	DisplayName      string    `json:"display_name"`
	Email            string    `json:"email"`
	Phone            string    `json:"phone"`
	AvatarURL        string    `json:"avatar_url"`
	DefaultFamilyID  *string   `json:"default_family_id,omitempty"`
	TodoViewStyle    string    `json:"todo_view_style"`
	TodoCalendarView string    `json:"todo_calendar_view"`
	Roles            []string  `json:"roles"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// ─── Account ──────────────────────────────────────────────────────

type Account struct {
	ID                string    `json:"id"`
	UserID            string    `json:"user_id"`
	Provider          string    `json:"provider"`
	ProviderAccountID string    `json:"provider_account_id,omitempty"`
	Username          string    `json:"username,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
}

// ─── Auth ─────────────────────────────────────────────────────────

type CreateUserRequest struct {
	DisplayName string `json:"display_name" binding:"required,max=128"`
	Username    string `json:"username" binding:"required,min=3,max=64"`
	Email       string `json:"email" binding:"required,email,max=255"`
	Password    string `json:"password" binding:"required,min=8,max=255"`
	Phone       string `json:"phone,omitempty" binding:"max=20"`
}

type LoginRequest struct {
	Username string `json:"username" binding:"required,max=64"`
	Password string `json:"password" binding:"required,max=255"`
}

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	User         *User  `json:"user"`
}

type UpdateUserRequest struct {
	DisplayName      *string         `json:"display_name,omitempty" binding:"omitempty,max=128"`
	Email            *string         `json:"email,omitempty" binding:"omitempty,email,max=255"`
	Phone            *string         `json:"phone,omitempty" binding:"omitempty,max=20"`
	AvatarURL        *string         `json:"avatar_url,omitempty"`
	DefaultFamilyID  json.RawMessage `json:"default_family_id,omitempty"`
	TodoViewStyle    *string         `json:"todo_view_style,omitempty" binding:"omitempty,oneof=list calendar"`
	TodoCalendarView *string         `json:"todo_calendar_view,omitempty" binding:"omitempty,oneof=today week month"`
}

// ─── Admin ────────────────────────────────────────────────────────

type ListUsersRequest struct {
	Query    string `json:"query" form:"q"`
	Page     int    `json:"page" form:"page"`
	PageSize int    `json:"page_size" form:"page_size"`
}

type ListUsersResponse struct {
	Users      []User `json:"users"`
	Total      int64  `json:"total"`
	Page       int    `json:"page"`
	PageSize   int    `json:"page_size"`
	TotalPages int    `json:"total_pages"`
}

type ResetPasswordRequest struct {
	UserID string `json:"user_id" binding:"required,uuid"`
}

type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" binding:"required,min=1"`
	NewPassword string `json:"new_password" binding:"required,min=8,max=255"`
}

// ─── API Key ──────────────────────────────────────────────────────

type ApiKey struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	KeyPrefix  string     `json:"key_prefix"`
	RawKey     string     `json:"raw_key,omitempty"`
	Scopes     []string   `json:"scopes,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type CreateApiKeyRequest struct {
	Name      string     `json:"name" binding:"required"`
	Scopes    []string   `json:"scopes,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type CreateApiKeyResponse struct {
	ApiKey  *ApiKey `json:"api_key"`
	Message string  `json:"message"`
}
