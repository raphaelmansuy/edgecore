package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHealthReportsAgentMetadata(t *testing.T) {
	app := &App{
		AgentName:   "hello-agent",
		Namespace:   "dev",
		PodName:     "hello-agent-123",
		OTelEnabled: true,
	}

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	var resp healthResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Agent != "hello-agent" || resp.Namespace != "dev" || !resp.OTelEnabled {
		t.Fatalf("response = %#v, want agent metadata", resp)
	}
}

func TestLLMProxiesGatewayWithNamespaceHeader(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-EdgeCore-Namespace"); got != "dev" {
			t.Fatalf("namespace header = %q, want dev", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"object": "chat.completion",
			"choices": []map[string]any{{
				"index": 0,
				"message": map[string]any{
					"role":    "assistant",
					"content": "Synthetic EdgeCore completion: routed through gateway",
				},
				"finish_reason": "stop",
			}},
		})
	}))
	defer upstream.Close()

	app := &App{
		HTTPClient:    &http.Client{Timeout: 5 * time.Second},
		GatewayURL:    upstream.URL,
		Namespace:     "dev",
		AgentName:     "hello-agent",
		CompressorURL: "http://unused",
	}

	body := mustJSON(t, llmRequest{Prompt: "route this prompt"})
	req := httptest.NewRequest(http.MethodPost, "/llm", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
}

func TestCompressProxiesCompressor(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/compress" {
			t.Fatalf("path = %q, want /compress", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"compressed":    true,
			"tokens_before": 100,
			"tokens_after":  40,
		})
	}))
	defer upstream.Close()

	app := &App{
		HTTPClient:    &http.Client{Timeout: 5 * time.Second},
		GatewayURL:    "http://unused",
		CompressorURL: upstream.URL,
		Namespace:     "dev",
	}

	body := mustJSON(t, compressionRequest{
		MaxTokens: 20,
		Messages: []chatMessage{
			{Role: "user", Content: "one"},
			{Role: "assistant", Content: "two"},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/compress", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
}

func mustJSON(t *testing.T, payload any) []byte {
	t.Helper()
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	return data
}
