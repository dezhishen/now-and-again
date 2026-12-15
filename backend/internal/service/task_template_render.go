package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"text/template"

	"github.com/google/uuid"
	"gopkg.in/yaml.v3"

	"github.com/dezhishen/now-and-again/backend/pkg/schedule"
	"github.com/dezhishen/now-and-again/backend/pkg/types"
)

// ─── Rendering ────────────────────────────────────────────────────

// Render resolves the template's TaskDefaults with the provided parameters.
func (s *TaskTemplateService) Render(ctx context.Context, familyID uuid.UUID, code string, params map[string]interface{}) (*types.RenderedTask, error) {
	m, err := s.repo.FindForFamilyByCode(familyID.String(), code)
	if err != nil {
		return nil, fmt.Errorf("render task template %s: %w", code, err)
	}

	var taskDefaults any
	if m.TaskDefaults != "" {
		rendered, err := renderTemplate(m.TaskDefaults, params)
		if err != nil {
			return nil, fmt.Errorf("render task defaults: %w", err)
		}
		if err := json.Unmarshal([]byte(rendered), &taskDefaults); err != nil {
			return nil, fmt.Errorf("parse rendered task defaults: %w", err)
		}
	}

	// Merge schedule params into task_defaults so the preview matches user selections.
	if tdMap, ok := taskDefaults.(map[string]interface{}); ok {
		if st, ok := params["_schedule_type"].(string); ok && st != "" {
			tdMap["schedule_type"] = st
		}
		scheduleType, _ := tdMap["schedule_type"].(string)
		// Build schedule_data via the registered schedule action, not from
		// stale template defaults or type-specific branches here.
		tdMap["schedule_data"] = schedule.BuildParamData(scheduleType, params)
		// Merge group and location
		if g, ok := params["_group"].(string); ok && g != "" {
			tdMap["group_id"] = g
		}
		if l, ok := params["_location"].(string); ok && l != "" {
			tdMap["location_id"] = l
		}
	}

	var extraSchema any
	if m.ExtraSchema != "" {
		rendered, err := renderTemplate(m.ExtraSchema, params)
		if err != nil {
			return nil, fmt.Errorf("render extra schema: %w", err)
		}
		// ExtraSchema may be stored as JSON or YAML (when using | in template)
		if err := json.Unmarshal([]byte(rendered), &extraSchema); err != nil {
			// Fallback: try YAML
			var yamlVal any
			if err2 := yaml.Unmarshal([]byte(rendered), &yamlVal); err2 != nil {
				return nil, fmt.Errorf("parse extra schema: %w", err)
			}
			// Convert YAML-decoded value to JSON-compatible form
			jsonBytes, _ := json.Marshal(yamlVal)
			json.Unmarshal(jsonBytes, &extraSchema)
		}
	}

	return &types.RenderedTask{
		TaskDefaults: taskDefaults,
		ExtraSchema:  extraSchema,
	}, nil
}

// renderTemplate applies Go text/template on a JSON string using the given params.
func renderTemplate(tmplStr string, params map[string]interface{}) (string, error) {
	tmpl, err := template.New("task").Parse(tmplStr)
	if err != nil {
		return "", fmt.Errorf("parse template: %w", err)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, params); err != nil {
		return "", fmt.Errorf("execute template: %w", err)
	}
	return buf.String(), nil
}
