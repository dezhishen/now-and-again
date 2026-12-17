package scopes

import (
	"strings"
	"testing"
)

func TestValid_KnownScope(t *testing.T) {
	for _, s := range All() {
		if !Valid(s) {
			t.Errorf("Valid(%q) = false, want true", s)
		}
	}
}

func TestValid_UnknownScope(t *testing.T) {
	if Valid("unknown:scope") {
		t.Error("unknown scope should be invalid")
	}
	if Valid("") {
		t.Error("empty scope should be invalid")
	}
}

func TestHas_Match(t *testing.T) {
	if !Has([]string{"task:read", "task:write"}, "task:read") {
		t.Error("should match")
	}
}

func TestHas_NoMatch(t *testing.T) {
	if Has([]string{"task:read"}, "task:write") {
		t.Error("should not match")
	}
}

func TestHas_Empty(t *testing.T) {
	if Has(nil, "task:read") {
		t.Error("nil => false")
	}
	if Has([]string{}, "task:read") {
		t.Error("empty => false")
	}
}

func TestAll_MinSize(t *testing.T) {
	if n := len(All()); n < 10 {
		t.Errorf("got %d scopes, want >= 10", n)
	}
}

func TestExpandGroups_Read(t *testing.T) {
	r := ExpandGroups([]string{"read"})
	if len(r) != len(ReadScopes) {
		t.Errorf("got %d scopes, want %d", len(r), len(ReadScopes))
	}
}

func TestExpandGroups_Individual(t *testing.T) {
	r := ExpandGroups([]string{"task:read"})
	if len(r) != 1 || r[0] != "task:read" {
		t.Errorf("got %v", r)
	}
}

func TestRouteScope_Known(t *testing.T) {
	// Match keys that have single space between method and path
	if s := RouteScope("POST", "/api/tasks/:task_id/trigger"); s != "task:write" {
		t.Errorf("got %q", s)
	}
	if s := RouteScope("DELETE", "/api/tasks/:task_id"); s != "task:write" {
		t.Errorf("got %q", s)
	}
	if s := RouteScope("POST", "/api/task-templates"); s != "task:write" {
		t.Errorf("got %q", s)
	}
}

func TestRouteScope_Unknown(t *testing.T) {
	if s := RouteScope("GET", "/api/nonexistent"); s != "" {
		t.Errorf("got %q, want empty", s)
	}
}

func TestRouteScope_FormerlyBrokenRoutes(t *testing.T) {
	cases := []struct{ method, path, want string }{
		{"GET", "/api/tasks", TaskRead},
		{"POST", "/api/tasks", TaskWrite},
		{"PUT", "/api/tasks/:task_id", TaskWrite},
		{"PUT", "/api/tasks/:task_id/enabled", TaskWrite},
		{"GET", "/api/todos", TaskRead},
		{"GET", "/api/todos/:todo_id", TaskRead},
		{"PUT", "/api/todos/:todo_id", TaskWrite},
		{"GET", "/api/members", FamilyRead},
		{"PUT", "/api/members/:user_id/role", FamilyAdmin},
		{"GET", "/api/locations", FloorPlanRead},
		{"POST", "/api/locations", FloorPlanWrite},
		{"GET", "/api/calendar", TaskRead},
		{"GET", "/api/task-templates", TaskRead},
		{"GET", "/api/task-templates/:code", TaskRead},
		{"DELETE", "/api/task-template-subscriptions/:id", TaskWrite},
		{"GET", "/api/users/me/api-keys", UserRead},
		{"PUT", "/api/groups/:group_id/join-requests", FamilyAdmin},
		{"DELETE", "/api/groups/:group_id", FamilyWrite},
	}
	for _, tc := range cases {
		if got := RouteScope(tc.method, tc.path); got != tc.want {
			t.Errorf("RouteScope(%s %s) = %q, want %q", tc.method, tc.path, got, tc.want)
		}
	}
}

func TestRouteKeys_WellFormed(t *testing.T) {
	for k := range routeScopes {
		if strings.Contains(k, "  ") {
			t.Errorf("route key %q contains consecutive spaces", k)
		}
		if !strings.Contains(k, " /api/") {
			t.Errorf("route key %q is not an API path", k)
		}
	}
}

func TestDescriptions_AllScopes(t *testing.T) {
	d := Descriptions()
	for _, s := range All() {
		if _, ok := d[s]; !ok {
			t.Errorf("missing desc for %s", s)
		}
	}
}
