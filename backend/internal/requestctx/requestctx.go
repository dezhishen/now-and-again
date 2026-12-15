// Package requestctx provides typed access to request-scoped identity and
// timezone metadata. Using typed context keys instead of raw strings removes
// implicit coupling between middleware, handlers and services.
package requestctx

import "context"

type contextKey int

const (
	userIDKey contextKey = iota
	familyIDKey
	timezoneKey
)

// Scope carries the authenticated user, active family and client timezone
// resolved for a request.
type Scope struct {
	UserID          string
	FamilyID        string
	RequestTimezone string
}

// WithScope stores all non-empty fields of s on ctx.
func WithScope(ctx context.Context, s Scope) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if s.UserID != "" {
		ctx = WithUserID(ctx, s.UserID)
	}
	if s.FamilyID != "" {
		ctx = WithFamilyID(ctx, s.FamilyID)
	}
	if s.RequestTimezone != "" {
		ctx = WithRequestTimezone(ctx, s.RequestTimezone)
	}
	return ctx
}

func WithUserID(ctx context.Context, userID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, userIDKey, userID)
}

func WithFamilyID(ctx context.Context, familyID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, familyIDKey, familyID)
}

func WithRequestTimezone(ctx context.Context, timezone string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, timezoneKey, timezone)
}

func UserID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(userIDKey).(string)
	return v
}

func FamilyID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(familyIDKey).(string)
	return v
}

func RequestTimezone(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(timezoneKey).(string)
	return v
}

// ScopeFrom extracts the current scope from ctx.
func ScopeFrom(ctx context.Context) Scope {
	return Scope{
		UserID:          UserID(ctx),
		FamilyID:        FamilyID(ctx),
		RequestTimezone: RequestTimezone(ctx),
	}
}
