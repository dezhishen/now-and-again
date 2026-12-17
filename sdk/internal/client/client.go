// Package client provides HTTP API clients for interacting with the Now & Again server.
package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// HTTPClient wraps the standard http.Client with base URL and auth token.
type HTTPClient struct {
	mu         sync.RWMutex
	BaseURL    string
	Token      string
	FamilyID   string // set for family-scoped requests
	Timezone   string // concrete IANA timezone sent as X-Timezone
	AuthMethod string // "jwt" or "apikey", auto-detected
	HTTPClient *http.Client
}

// NewHTTPClient creates a new HTTP client with sensible defaults.
func NewHTTPClient(baseURL, token string) *HTTPClient {
	return &HTTPClient{
		BaseURL:    baseURL,
		Token:      token,
		AuthMethod: detectAuthMethod(token),
		HTTPClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// SetToken updates the auth token and re-detects the auth method.
func (c *HTTPClient) SetToken(token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Token = token
	c.AuthMethod = detectAuthMethod(token)
}

// SetFamilyID sets the X-Family-Id header value for family-scoped requests.
func (c *HTTPClient) SetFamilyID(familyID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.FamilyID = familyID
}

// SetTimezone sets the X-Timezone header value (concrete IANA timezone).
func (c *HTTPClient) SetTimezone(tz string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Timezone = tz
}

// detectAuthMethod returns "apikey" if token starts with "na_", otherwise "jwt".
func detectAuthMethod(token string) string {
	if len(token) > 3 && token[:3] == "na_" {
		return "apikey"
	}
	return "jwt"
}

// SetBaseURL updates the base URL.
func (c *HTTPClient) SetBaseURL(url string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.BaseURL = url
}

// Do performs an HTTP request, sending X-Family-Id if set, and unmarshals the JSON response.
// This is the public version for SDK-level callers that need direct API access.
func (c *HTTPClient) Do(method, path string, body, result interface{}) error {
	return c.do(method, path, body, result)
}

// do performs an HTTP request and unmarshals the JSON response.
func (c *HTTPClient) do(method, path string, body, result interface{}) error {
	c.mu.RLock()
	baseURL, token, authMethod, familyID, timezone := c.BaseURL, c.Token, c.AuthMethod, c.FamilyID, c.Timezone
	c.mu.RUnlock()
	url := baseURL + path

	var bodyReader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		bodyReader = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, url, bodyReader)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if token != "" {
		if authMethod == "apikey" {
			req.Header.Set("X-API-Key", token)
		} else {
			req.Header.Set("Authorization", "Bearer "+token)
		}
	}
	if familyID != "" {
		req.Header.Set("X-Family-Id", familyID)
	}
	if timezone != "" {
		req.Header.Set("X-Timezone", timezone)
	}

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("do request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	// API response envelope: {"success":true,"data":{...}} or {"success":false,"error":"..."}
	// Note: "error" can be a plain string or a structured object.
	var envelope struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
		Error   json.RawMessage `json:"error,omitempty"`
	}
	if err := json.Unmarshal(respBody, &envelope); err != nil {
		return fmt.Errorf("parse response: %w (body: %s)", err, string(respBody))
	}

	if !envelope.Success {
		errMsg := unmarshalError(envelope.Error)
		return fmt.Errorf("api error: %s", errMsg)
	}

	if result != nil && envelope.Data != nil {
		if err := json.Unmarshal(envelope.Data, result); err != nil {
			return fmt.Errorf("unmarshal data: %w", err)
		}
	}

	return nil
}

// ─── Aggregate ────────────────────────────────────────────────────

// AllClients bundles all domain clients. Passed to CLI command handlers.
type AllClients struct {
	User     *UserClient
	Family   *FamilyClient
	ApiKey   *ApiKeyClient
	Task     *TaskClient
	Location *LocationClient
}

// NewAllClients creates all clients from a single HTTPClient.
func NewAllClients(httpClient *HTTPClient) *AllClients {
	return &AllClients{
		User:     NewUserClient(httpClient),
		Family:   NewFamilyClient(httpClient),
		ApiKey:   NewApiKeyClient(httpClient),
		Task:     NewTaskClient(httpClient),
		Location: NewLocationClient(httpClient),
	}
}

// unmarshalError extracts a human-readable message from the error field.
// The backend may return a plain string or a structured object.
func unmarshalError(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "unknown error"
	}
	// Try plain string first.
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	// Try structured error with "summary" field.
	var obj struct {
		Code    string `json:"code"`
		Summary string `json:"summary"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil && obj.Summary != "" {
		if obj.Code != "" {
			return obj.Code + ": " + obj.Summary
		}
		return obj.Summary
	}
	return string(raw)
}
