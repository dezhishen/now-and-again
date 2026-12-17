package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/dezhishen/now-and-again/backend/pkg/hook"
)

const (
	Name           = "webhook"
	Priority       = 100
	DefaultTimeout = 10 * time.Second
)

func init() {
	hook.Register(&Handler{})
}

type Handler struct{}

func (Handler) Name() string             { return Name }
func (Handler) Priority() int            { return Priority }
func (Handler) Events() []hook.EventType { return hook.AllEvents() }
func (Handler) Runner() string           { return hook.RunnerAsync }

type Config struct {
	URL            string            `json:"url"`
	Method         string            `json:"method,omitempty"`
	Headers        map[string]string `json:"headers,omitempty"`
	TimeoutSeconds int               `json:"timeout_seconds,omitempty"`
}

func parseConfig(raw map[string]any) (Config, error) {
	var cfg Config
	data, err := json.Marshal(raw)
	if err != nil {
		return cfg, fmt.Errorf("webhook: invalid config: %w", err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("webhook: invalid config: %w", err)
	}
	cfg.URL = strings.TrimSpace(cfg.URL)
	if cfg.URL == "" {
		return cfg, fmt.Errorf("webhook: url is required")
	}
	return cfg, nil
}

func (Handler) Handle(ctx context.Context, event hook.Event, raw map[string]any) error {
	cfg, err := parseConfig(raw)
	if err != nil {
		return err
	}
	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("webhook: marshal event: %w", err)
	}
	method := cfg.Method
	if method == "" {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, cfg.URL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("webhook: create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for key, value := range cfg.Headers {
		req.Header.Set(key, value)
	}

	timeout := DefaultTimeout
	if cfg.TimeoutSeconds > 0 {
		timeout = time.Duration(cfg.TimeoutSeconds) * time.Second
	}
	client := &http.Client{Timeout: timeout}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("webhook: request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return fmt.Errorf("webhook: unexpected status %d", resp.StatusCode)
	}
	return nil
}
