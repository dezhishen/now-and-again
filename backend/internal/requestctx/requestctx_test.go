package requestctx

import (
	"context"
	"testing"
)

func TestScopeRoundTrip(t *testing.T) {
	ctx := WithScope(context.Background(), Scope{
		UserID:          "user-1",
		FamilyID:        "fam-1",
		RequestTimezone: "Asia/Shanghai",
	})
	if got := UserID(ctx); got != "user-1" {
		t.Errorf("UserID = %q", got)
	}
	if got := FamilyID(ctx); got != "fam-1" {
		t.Errorf("FamilyID = %q", got)
	}
	if got := RequestTimezone(ctx); got != "Asia/Shanghai" {
		t.Errorf("RequestTimezone = %q", got)
	}
	if got := ScopeFrom(ctx); got != (Scope{UserID: "user-1", FamilyID: "fam-1", RequestTimezone: "Asia/Shanghai"}) {
		t.Errorf("ScopeFrom = %+v", got)
	}
}

func TestIndividualWithHelpers(t *testing.T) {
	ctx := context.Background()
	ctx = WithUserID(ctx, "u1")
	ctx = WithFamilyID(ctx, "f1")
	ctx = WithRequestTimezone(ctx, "Europe/London")
	if UserID(ctx) != "u1" || FamilyID(ctx) != "f1" || RequestTimezone(ctx) != "Europe/London" {
		t.Fatalf("unexpected values: %+v", ScopeFrom(ctx))
	}
}

func TestEmptyValuesIgnored(t *testing.T) {
	ctx := WithScope(WithUserID(context.Background(), "u1"), Scope{})
	if UserID(ctx) != "u1" {
		t.Errorf("WithScope(empty) should not clear existing user: %q", UserID(ctx))
	}
	if FamilyID(ctx) != "" || RequestTimezone(ctx) != "" {
		t.Errorf("unexpected empty fields: %+v", ScopeFrom(ctx))
	}
}

func TestNilAndBackground(t *testing.T) {
	if UserID(context.Background()) != "" || FamilyID(context.Background()) != "" || RequestTimezone(context.Background()) != "" {
		t.Fatal("background context should return empty scope")
	}
	// Must not panic on a nil context.
	var nilCtx context.Context
	_ = ScopeFrom(nilCtx)
}
