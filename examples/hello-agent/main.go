package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type App struct {
	HTTPClient    *http.Client
	GatewayURL    string
	CompressorURL string
	Namespace     string
	AgentName     string
	PodName       string
	OTelEnabled   bool
}

type healthResponse struct {
	Status      string `json:"status"`
	Agent       string `json:"agent"`
	PodName     string `json:"podName,omitempty"`
	Namespace   string `json:"namespace,omitempty"`
	OTelEnabled bool   `json:"otelEnabled"`
}

type llmRequest struct {
	Model  string `json:"model,omitempty"`
	Prompt string `json:"prompt"`
}

type chatCompletionRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type compressionRequest struct {
	SessionID          string        `json:"session_id,omitempty"`
	Model              string        `json:"model,omitempty"`
	MaxTokens          int           `json:"max_tokens,omitempty"`
	PreserveLastNTurns int           `json:"preserve_last_n_turns,omitempty"`
	Messages           []chatMessage `json:"messages"`
}

func main() {
	app := &App{
		HTTPClient:    &http.Client{Timeout: 15 * time.Second},
		GatewayURL:    envOr("LITELLM_PROXY_URL", "http://localhost:4000"),
		CompressorURL: envOr("CONTEXT_COMPRESSOR_URL", "http://localhost:8081"),
		Namespace:     os.Getenv("POD_NAMESPACE"),
		AgentName:     os.Getenv("AGENT_DEPLOYMENT_NAME"),
		PodName:       os.Getenv("POD_NAME"),
		OTelEnabled:   os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "",
	}

	log.Print("hello-agent listening on :8080")
	if err := http.ListenAndServe(":8080", app.Handler()); err != nil {
		log.Fatal(err)
	}
}

func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", a.health)
	mux.HandleFunc("/health/live", a.health)
	mux.HandleFunc("/health/ready", a.health)
	mux.HandleFunc("/llm", a.handleLLM)
	mux.HandleFunc("/compress", a.handleCompress)
	return mux
}

func (a *App) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{
		Status:      "ok",
		Agent:       a.AgentName,
		PodName:     a.PodName,
		Namespace:   a.Namespace,
		OTelEnabled: a.OTelEnabled,
	})
}

func (a *App) handleLLM(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req llmRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Prompt) == "" {
		http.Error(w, "prompt is required", http.StatusBadRequest)
		return
	}

	payload := chatCompletionRequest{
		Model: defaultString(req.Model, "local-llama"),
		Messages: []chatMessage{
			{Role: "system", Content: "You are the EdgeCore hello-agent smoke path."},
			{Role: "user", Content: req.Prompt},
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	upstream, err := http.NewRequestWithContext(r.Context(), http.MethodPost, strings.TrimRight(a.GatewayURL, "/")+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	upstream.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(a.Namespace) != "" {
		upstream.Header.Set("X-EdgeCore-Namespace", a.Namespace)
	}

	resp, err := a.client().Do(upstream)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	copyResponse(w, resp)
}

func (a *App) handleCompress(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req compressionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(req.Messages) == 0 {
		http.Error(w, "messages are required", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(req.Model) == "" {
		req.Model = "local-llama"
	}

	body, err := json.Marshal(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	upstream, err := http.NewRequestWithContext(r.Context(), http.MethodPost, strings.TrimRight(a.CompressorURL, "/")+"/compress", bytes.NewReader(body))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	upstream.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(a.Namespace) != "" {
		upstream.Header.Set("X-EdgeCore-Namespace", a.Namespace)
	}

	resp, err := a.client().Do(upstream)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	copyResponse(w, resp)
}

func (a *App) client() *http.Client {
	if a.HTTPClient != nil {
		return a.HTTPClient
	}
	return &http.Client{Timeout: 15 * time.Second}
}

func copyResponse(w http.ResponseWriter, resp *http.Response) {
	for name, values := range resp.Header {
		for _, value := range values {
			w.Header().Add(name, value)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}

func defaultString(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
