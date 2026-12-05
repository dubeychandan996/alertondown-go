// Package alertondown provides a zero-dependency Go SDK for AlertOnDown.com:
// dead-man's-switch cron heartbeats, REST v1 monitors/incidents/deploys,
// and free HTTP/SSL/DNS/RBL/Headers diagnostics.
package alertondown

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	DefaultBaseURL = "https://alertondown.com"
	SDKVersion     = "1.0.0"
)

// APIError represents a non-2xx HTTP response from AlertOnDown.
type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("alertondown API error (%d): %s", e.StatusCode, e.Message)
}

// Client is a zero-dependency REST v1 & diagnostics client for AlertOnDown.com.
type Client struct {
	APIKey     string
	BaseURL    string
	HTTPClient *http.Client
}

// NewClient initializes an AlertOnDown client. If apiKey is empty, ALERTONDOWN_API_KEY is read from the environment.
func NewClient(apiKey string) *Client {
	key := strings.TrimSpace(apiKey)
	if key == "" {
		key = strings.TrimSpace(os.Getenv("ALERTONDOWN_API_KEY"))
	}
	return &Client{
		APIKey:     key,
		BaseURL:    DefaultBaseURL,
		HTTPClient: &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func (c *Client) baseURL() string {
	if strings.TrimSpace(c.BaseURL) != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return DefaultBaseURL
}

// DoJSON executes a JSON request against AlertOnDown.
func (c *Client) DoJSON(ctx context.Context, method, path string, auth bool, payload any, out any) error {
	var bodyReader io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL()+path, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "alertondown-go/"+SDKVersion)
	if auth {
		if c.APIKey == "" {
			return &APIError{StatusCode: 401, Message: "missing API key (pass NewClient(key) or set ALERTONDOWN_API_KEY)"}
		}
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		var errBody struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(respBytes, &errBody)
		msg := errBody.Error
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return &APIError{StatusCode: resp.StatusCode, Message: msg}
	}
	if out != nil && len(respBytes) > 0 {
		return json.Unmarshal(respBytes, out)
	}
	return nil
}

// ListMonitors returns all workspace monitors.
func (c *Client) ListMonitors(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	err := c.DoJSON(ctx, http.MethodGet, "/api/v1/monitors", true, nil, &out)
	return out, err
}

// RecordDeploy posts a CI/CD deploy marker on your uptime timeline.
func (c *Client) RecordDeploy(ctx context.Context, title, version, environment string) (map[string]any, error) {
	if environment == "" {
		environment = "production"
	}
	payload := map[string]any{"title": title, "environment": environment}
	if version != "" {
		payload["version"] = version
	}
	var out map[string]any
	err := c.DoJSON(ctx, http.MethodPost, "/api/v1/deploys", true, payload, &out)
	return out, err
}

// CheckTool runs a zero-signup diagnostic ("http", "ssl", "dns", "blacklist", "headers", "redirects", "api").
func (c *Client) CheckTool(ctx context.Context, mode, target string) (map[string]any, error) {
	var out map[string]any
	err := c.DoJSON(ctx, http.MethodPost, "/api/v1/tools/check", false, map[string]string{
		"mode":   mode,
		"target": target,
	}, &out)
	return out, err
}

// Heartbeat wraps cron jobs and background workers with /start, success durationMs, and /fail signals.
type Heartbeat struct {
	HeartbeatURL   string
	HTTPClient     *http.Client
	SwallowErrors  bool
}

// NewHeartbeat constructs a dead-man's-switch heartbeat client from either a token or full /hb/<token> URL.
func NewHeartbeat(tokenOrURL string) *Heartbeat {
	trimmed := strings.TrimRight(strings.TrimSpace(tokenOrURL), "/")
	hbURL := trimmed
	if !strings.HasPrefix(trimmed, "http://") && !strings.HasPrefix(trimmed, "https://") {
		hbURL = DefaultBaseURL + "/hb/" + url.PathEscape(trimmed)
	}
	return &Heartbeat{
		HeartbeatURL:  hbURL,
		HTTPClient:    &http.Client{Timeout: 10 * time.Second},
		SwallowErrors: true,
	}
}

func (h *Heartbeat) send(ctx context.Context, suffix string, payload map[string]any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.HeartbeatURL+suffix, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "alertondown-go/"+SDKVersion)
	client := h.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		if h.SwallowErrors {
			return nil
		}
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode >= 400 && !h.SwallowErrors {
		return &APIError{StatusCode: resp.StatusCode, Message: http.StatusText(resp.StatusCode)}
	}
	return nil
}

// Start signals that a scheduled job has begun.
func (h *Heartbeat) Start(ctx context.Context) error {
	return h.send(ctx, "/start", map[string]any{"status": "start"})
}

// Ping reports successful completion with optional durationMs.
func (h *Heartbeat) Ping(ctx context.Context, durationMs int64) error {
	payload := map[string]any{"status": "ok", "exitCode": 0}
	if durationMs > 0 {
		payload["durationMs"] = durationMs
	}
	return h.send(ctx, "", payload)
}

// Fail reports immediate job failure and opens an AlertOnDown incident.
func (h *Heartbeat) Fail(ctx context.Context, exitCode int, durationMs int64, message string) error {
	if exitCode == 0 {
		exitCode = 1
	}
	payload := map[string]any{"status": "fail", "exitCode": exitCode}
	if durationMs > 0 {
		payload["durationMs"] = durationMs
	}
	if message != "" {
		if len(message) > 500 {
			message = message[:500]
		}
		payload["message"] = message
	}
	return h.send(ctx, "/fail", payload)
}

// Wrap executes fn while automatically reporting /start, durationMs on success, or /fail on error.
func (h *Heartbeat) Wrap(ctx context.Context, fn func(context.Context) error) error {
	if fn == nil {
		return errors.New("fn must not be nil")
	}
	_ = h.Start(ctx)
	started := time.Now()
	err := fn(ctx)
	durMs := time.Since(started).Milliseconds()
	if durMs < 1 {
		durMs = 1
	}
	if err != nil {
		_ = h.Fail(ctx, 1, durMs, err.Error())
		return err
	}
	_ = h.Ping(ctx, durMs)
	return nil
}
