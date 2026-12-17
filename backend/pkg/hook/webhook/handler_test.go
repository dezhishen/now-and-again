package webhook

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/hook"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

func TestHandler_SendsEventJSON(t *testing.T) {
	var gotMethod, gotHeader string
	var gotEvent hook.Event
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotHeader = r.Header.Get("X-Test")
		if err := json.NewDecoder(r.Body).Decode(&gotEvent); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	event := hook.Event{
		Type:       hook.EventTodoCompleted,
		OccurredAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		Task:       &types.Task{ID: "task-1", FamilyID: "family-1"},
		Todo:       &types.Todo{ID: "todo-1", TaskID: "task-1", FamilyID: "family-1"},
	}
	err := (Handler{}).Handle(context.Background(), event, map[string]any{
		"url":     server.URL,
		"headers": map[string]any{"X-Test": "yes"},
	})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %s, want POST", gotMethod)
	}
	if gotHeader != "yes" {
		t.Errorf("custom header = %q, want yes", gotHeader)
	}
	if gotEvent.Type != hook.EventTodoCompleted || gotEvent.Task == nil || gotEvent.Task.ID != "task-1" {
		t.Errorf("event payload = %+v", gotEvent)
	}
}

func TestHandler_Errors(t *testing.T) {
	if err := (Handler{}).Handle(context.Background(), hook.Event{}, map[string]any{}); err == nil {
		t.Fatal("missing url should fail")
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	err := (Handler{}).Handle(context.Background(), hook.Event{}, map[string]any{"url": server.URL})
	if err == nil {
		t.Fatal("non-2xx response should fail")
	}
}

func TestHandler_Metadata(t *testing.T) {
	h := Handler{}
	if h.Name() != Name || h.Priority() != Priority || h.Runner() != hook.RunnerAsync {
		t.Fatalf("unexpected metadata: name=%s priority=%d runner=%s", h.Name(), h.Priority(), h.Runner())
	}
	if len(h.Events()) != len(hook.AllEvents()) {
		t.Fatalf("webhook should subscribe to all events, got %v", h.Events())
	}
}
