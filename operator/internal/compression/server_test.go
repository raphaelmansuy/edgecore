package compression

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/edgecore-io/edgecore/internal/openai"
)

func TestCompressSkipsWhenBelowThreshold(t *testing.T) {
	server := &Server{
		Summarizer:         fakeSummarizer{},
		DefaultModel:       "local-llama",
		Threshold:          0.8,
		PreserveLastNTurns: 5,
		DefaultNamespace:   "dev",
	}

	body := mustJSON(t, CompressRequest{
		MaxTokens: 1000,
		Messages: []openai.ChatMessage{
			{Role: "user", Content: "hello"},
			{Role: "assistant", Content: "hi"},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/compress", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var resp CompressResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Compressed {
		t.Fatal("compressed = true, want false below threshold")
	}
	if len(resp.Messages) != 2 {
		t.Fatalf("messages = %#v, want original messages", resp.Messages)
	}
}

func TestCompressSummarizesNarrativeAndPreservesTools(t *testing.T) {
	server := &Server{
		Summarizer:         fakeSummarizer{summary: "researched rollout constraints"},
		DefaultModel:       "local-llama",
		Threshold:          0.5,
		PreserveLastNTurns: 2,
		DefaultNamespace:   "dev",
	}

	body := mustJSON(t, CompressRequest{
		MaxTokens: 20,
		Messages: []openai.ChatMessage{
			{Role: "user", Content: "Investigate how model routing should work in dev."},
			{Role: "assistant", Content: "I will inspect the approved models and budgets."},
			{Role: "tool", Content: `{"models":["local-llama"]}`},
			{Role: "user", Content: "Keep the last tool output verbatim."},
			{Role: "assistant", Content: "Understood and preserved."},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/compress", bytes.NewReader(body))
	req.Header.Set(namespaceHeader, "dev")
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var resp CompressResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !resp.Compressed {
		t.Fatal("compressed = false, want true")
	}
	if len(resp.Messages) != 4 {
		t.Fatalf("message count = %d, want 4", len(resp.Messages))
	}
	if resp.Messages[0].Role != "system" || !strings.Contains(openai.MessageText(resp.Messages[0]), "researched rollout constraints") {
		t.Fatalf("first message = %#v, want summary system message", resp.Messages[0])
	}
	if resp.Messages[1].Role != "tool" {
		t.Fatalf("second message role = %q, want tool", resp.Messages[1].Role)
	}
	if resp.TokensAfter >= resp.TokensBefore {
		t.Fatalf("tokens after = %d, want less than before %d", resp.TokensAfter, resp.TokensBefore)
	}
}

func TestGatewaySummarizerCallsGateway(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get(namespaceHeader); got != "dev" {
			t.Fatalf("namespace header = %q, want dev", got)
		}
		_ = json.NewEncoder(w).Encode(openai.NewChatCompletionResponse("local-llama", "summary text", time.Now(), 10))
	}))
	defer upstream.Close()

	client := &GatewaySummarizer{BaseURL: upstream.URL}
	summary, err := client.Summarize(context.Background(), "dev", "local-llama", []openai.ChatMessage{{Role: "user", Content: "compress this"}})
	if err != nil {
		t.Fatalf("Summarize() error = %v", err)
	}
	if summary != "summary text" {
		t.Fatalf("summary = %q, want summary text", summary)
	}
}

type fakeSummarizer struct {
	summary string
}

func (f fakeSummarizer) Summarize(context.Context, string, string, []openai.ChatMessage) (string, error) {
	return f.summary, nil
}

func mustJSON(t *testing.T, payload any) []byte {
	t.Helper()
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	return data
}
