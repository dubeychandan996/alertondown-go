package alertondown

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHeartbeatWrapSuccessAndFailure(t *testing.T) {
	var paths []string
	var payloads []map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		payloads = append(payloads, body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	hb := NewHeartbeat(srv.URL + "/hb/tok_k8s")
	if err := hb.Wrap(context.Background(), func(ctx context.Context) error { return nil }); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(paths) != 2 || paths[0] != "/hb/tok_k8s/start" || paths[1] != "/hb/tok_k8s" {
		t.Fatalf("unexpected paths: %v", paths)
	}

	paths = nil
	payloads = nil
	wantErr := errors.New("disk full")
	err := hb.Wrap(context.Background(), func(ctx context.Context) error { return wantErr })
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected error %v, got %v", wantErr, err)
	}
	if len(paths) != 2 || paths[1] != "/hb/tok_k8s/fail" {
		t.Fatalf("expected /fail path, got %v", paths)
	}
	if payloads[1]["message"] != "disk full" {
		t.Fatalf("expected error message in fail payload, got %v", payloads[1])
	}
}

func TestClientAuthAndPublicTools(t *testing.T) {
	var seenAuth []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = append(seenAuth, r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := NewClient("aod_mcp_go123")
	c.BaseURL = srv.URL

	if _, err := c.ListMonitors(context.Background()); err != nil {
		t.Fatalf("ListMonitors failed: %v", err)
	}
	if _, err := c.CheckTool(context.Background(), "headers", "https://alertondown.com"); err != nil {
		t.Fatalf("CheckTool failed: %v", err)
	}
	if len(seenAuth) != 2 || seenAuth[0] != "Bearer aod_mcp_go123" || seenAuth[1] != "" {
		t.Fatalf("unexpected auth headers: %#v", seenAuth)
	}
}
