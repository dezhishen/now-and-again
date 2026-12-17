package apperr

import (
	"errors"
	"fmt"
	"testing"
)

func TestConstructorsAndErrorText(t *testing.T) {
	cases := []struct {
		err  *Error
		kind Kind
		msg  string
	}{
		{NotFound("resource not found"), KindNotFound, "resource not found"},
		{Forbidden("only owner can do this"), KindForbidden, "only owner can do this"},
		{Conflict("already exists"), KindConflict, "already exists"},
		{Unauthorized("not authenticated"), KindUnauthorized, "not authenticated"},
		{Validation("invalid timezone"), KindValidation, "invalid timezone"},
		{BadRequest("bad input"), KindBadRequest, "bad input"},
	}
	for _, tc := range cases {
		if tc.err.Kind != tc.kind {
			t.Errorf("%T kind = %q, want %q", tc.err, tc.err.Kind, tc.kind)
		}
		if tc.err.Error() != tc.msg {
			t.Errorf("Error() = %q, want %q", tc.err.Error(), tc.msg)
		}
	}
}

func TestKindOfThroughWrap(t *testing.T) {
	inner := NotFound("task not found")
	wrapped := fmt.Errorf("load task: %w", inner)
	if kind, ok := KindOf(wrapped); !ok || kind != KindNotFound {
		t.Fatalf("KindOf = %q, %v; want %q, true", kind, ok, KindNotFound)
	}
	if _, ok := KindOf(errors.New("unknown")); ok {
		t.Fatal("unknown error should not report a kind")
	}
}

func TestWrapUnwrap(t *testing.T) {
	cause := errors.New("db down")
	err := Wrap(KindInternal, "create task", cause)
	if err.Error() != "create task: db down" {
		t.Errorf("Error() = %q", err.Error())
	}
	if !errors.Is(err, cause) {
		t.Error("wrapped cause should be accessible via errors.Is")
	}
	if kind, ok := KindOf(err); !ok || kind != KindInternal {
		t.Errorf("KindOf = %q, %v", kind, ok)
	}
}

func TestValidationFields(t *testing.T) {
	err := ValidationWithFields("参数校验失败", []FieldError{{Field: "timezone", Message: "invalid"}})
	if err.Kind != KindValidation || len(err.Fields) != 1 || err.Fields[0].Field != "timezone" {
		t.Fatalf("unexpected validation error: %+v", err)
	}
}
