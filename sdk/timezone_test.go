package sdk

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/types"
	"github.com/dezhishen/now-and-again/sdk/internal/client"
)

func writeTaskSuccess(w http.ResponseWriter, task types.Task) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": task})
}

func TestNA_TimezoneName_Explicit(t *testing.T) {
	na := NewWithConfig(&Config{})
	loc, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	na.SetTimezone(loc)
	if got := na.TimezoneName(); got != "Asia/Tokyo" {
		t.Errorf("TimezoneName = %q, want Asia/Tokyo", got)
	}
}

func TestNA_TimezoneName_DefaultIsConcreteIANA(t *testing.T) {
	na := NewWithConfig(&Config{})
	name := na.TimezoneName()
	if name == "" || name == "Local" {
		t.Fatalf("TimezoneName = %q, want concrete IANA zone", name)
	}
	if _, err := time.LoadLocation(name); err != nil {
		t.Fatalf("TimezoneName %q is not a valid IANA zone: %v", name, err)
	}
}

func TestNA_CreateTaskSendsWallClockAndTimezone(t *testing.T) {
	var gotHeader string
	var gotBody types.CreateTaskRequest
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("X-Timezone")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		writeTaskSuccess(w, types.Task{ID: "t1", Name: gotBody.Task.Name, Timezone: gotBody.Task.Timezone})
	}))
	defer ts.Close()

	na := NewWithConfig(&Config{ServerURL: ts.URL, ActiveFamilyID: "550e8400-e29b-41d4-a716-446655440000"})
	loc, _ := time.LoadLocation("Asia/Shanghai")
	na.SetTimezone(loc)

	req := &types.CreateTaskRequest{
		Task: types.Task{
			Name:         "Send",
			ScheduleType: "once",
			ScheduleData: map[string]any{"date": "2026-08-15", "time": "10:00"},
		},
	}
	task, err := na.CreateTask(context.Background(), req)
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if gotHeader != "Asia/Shanghai" {
		t.Errorf("X-Timezone header = %q, want Asia/Shanghai", gotHeader)
	}
	if gotBody.Task.Timezone != "Asia/Shanghai" {
		t.Errorf("task timezone = %q, want Asia/Shanghai", gotBody.Task.Timezone)
	}
	sd, ok := gotBody.Task.ScheduleData.(map[string]any)
	if !ok {
		t.Fatalf("schedule_data type %T", gotBody.Task.ScheduleData)
	}
	if sd["date"] != "2026-08-15" || sd["time"] != "10:00" {
		t.Errorf("schedule_data = %v, want wall-clock 2026-08-15 10:00 unchanged", sd)
	}
	if task.Timezone != "Asia/Shanghai" {
		t.Errorf("returned task timezone = %q", task.Timezone)
	}
}

func TestNA_UpdateTaskOnlySetsTimezoneWhenScheduleChanges(t *testing.T) {
	var bodies []types.UpdateTaskRequest
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req types.UpdateTaskRequest
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &req)
		bodies = append(bodies, req)
		writeTaskSuccess(w, types.Task{ID: "t1", Name: "x"})
	}))
	defer ts.Close()

	na := NewWithConfig(&Config{ServerURL: ts.URL, ActiveFamilyID: "550e8400-e29b-41d4-a716-446655440000"})
	loc, _ := time.LoadLocation("Asia/Shanghai")
	na.SetTimezone(loc)
	taskID := "660e8400-e29b-41d4-a716-446655440000"

	// Name-only update must not overwrite the task timezone.
	if _, err := na.UpdateTask(context.Background(), taskID, &types.UpdateTaskRequest{
		Task: &types.Task{Name: "renamed"},
	}); err != nil {
		t.Fatalf("name-only UpdateTask: %v", err)
	}
	if len(bodies) != 1 || bodies[0].Task == nil || bodies[0].Task.Timezone != "" {
		t.Fatalf("name-only update should omit timezone, got %+v", bodies)
	}

	// Schedule change must include wall-clock data and the resolved timezone.
	if _, err := na.UpdateTask(context.Background(), taskID, &types.UpdateTaskRequest{
		Task: &types.Task{
			ScheduleType: "daily",
			ScheduleData: map[string]any{"time": "19:00"},
		},
	}); err != nil {
		t.Fatalf("schedule UpdateTask: %v", err)
	}
	if len(bodies) != 2 || bodies[1].Task == nil || bodies[1].Task.Timezone != "Asia/Shanghai" {
		t.Fatalf("schedule update timezone = %+v, want Asia/Shanghai", bodies)
	}
	sd := bodies[1].Task.ScheduleData.(map[string]any)
	if sd["time"] != "19:00" {
		t.Errorf("schedule time = %v, want 19:00 wall-clock", sd["time"])
	}
}

func TestNA_CreateTaskFromTemplateSetsTimezoneAndWallClock(t *testing.T) {
	var renderedParams map[string]any
	var gotBody types.CreateTaskRequest
	var gotHeader string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/task-templates/weekly/render":
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &renderedParams)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"success": true,
				"data": map[string]any{
					"task_defaults": map[string]any{
						"name":          "Weekly",
						"schedule_type": "daily",
						"schedule_data": map[string]any{"time": "19:00"},
						"kind":          "simple",
					},
				},
			})
		case "/api/tasks":
			gotHeader = r.Header.Get("X-Timezone")
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &gotBody)
			writeTaskSuccess(w, types.Task{ID: "t2", Name: "Weekly", Timezone: gotBody.Task.Timezone})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	na := NewWithConfig(&Config{ServerURL: ts.URL, ActiveFamilyID: "550e8400-e29b-41d4-a716-446655440000"})
	loc, _ := time.LoadLocation("Asia/Tokyo")
	na.SetTimezone(loc)

	if _, err := na.CreateTaskFromTemplate(context.Background(), "weekly", map[string]any{"area": "kitchen"}); err != nil {
		t.Fatalf("CreateTaskFromTemplate: %v", err)
	}
	if gotHeader != "Asia/Tokyo" {
		t.Errorf("X-Timezone header = %q, want Asia/Tokyo", gotHeader)
	}
	if gotBody.Task.Timezone != "Asia/Tokyo" {
		t.Errorf("task timezone = %q, want Asia/Tokyo", gotBody.Task.Timezone)
	}
	sd := gotBody.Task.ScheduleData.(map[string]any)
	if sd["time"] != "19:00" {
		t.Errorf("schedule time = %v, want 19:00 wall-clock", sd["time"])
	}
}

func TestHTTPClient_TimezoneHeader(t *testing.T) {
	var gotHeader string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("X-Timezone")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"data":[]}`))
	}))
	defer ts.Close()

	c := client.NewHTTPClient(ts.URL, "t")
	c.SetTimezone("Europe/Berlin")
	if err := c.Do("GET", "/api/tasks", nil, nil); err != nil {
		t.Fatalf("Do: %v", err)
	}
	if gotHeader != "Europe/Berlin" {
		t.Errorf("X-Timezone = %q, want Europe/Berlin", gotHeader)
	}
}
