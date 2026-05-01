package gateway

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
	"github.com/edgecore-io/edgecore/internal/openai"
)

func TestModelsReturnsApprovedModelsVisibleToNamespace(t *testing.T) {
	server := newTestServer(
		seedModel("edgecore-system", "local-llama", "local-llama", true, []string{"dev"}),
		seedModel("edgecore-system", "blocked", "blocked", false, []string{"dev"}),
	)

	req := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	req.Header.Set(namespaceHeader, "dev")
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var resp modelListResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.Data) != 1 || resp.Data[0].ID != "local-llama" {
		t.Fatalf("models = %#v, want only approved local-llama", resp.Data)
	}
}

func TestChatCompletionRejectsNamespaceOutsideAllowList(t *testing.T) {
	server := newTestServer(seedModel("edgecore-system", "local-llama", "local-llama", true, []string{"dev"}))
	body := mustJSON(t, openai.ChatCompletionRequest{
		Model: "local-llama",
		Messages: []openai.ChatMessage{{
			Role:    "user",
			Content: "hello",
		}},
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
	req.Header.Set(namespaceHeader, "prod")
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403: %s", rec.Code, rec.Body.String())
	}
}

func TestChatCompletionReturnsOpenAIShape(t *testing.T) {
	server := newTestServer(seedModel("edgecore-system", "local-llama", "local-llama", true, []string{"dev"}))
	body := mustJSON(t, openai.ChatCompletionRequest{
		Model: "local-llama",
		Messages: []openai.ChatMessage{{
			Role:    "user",
			Content: "Explain the current deployment state.",
		}},
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
	req.Header.Set(namespaceHeader, "dev")
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var resp openai.ChatCompletionResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Object != "chat.completion" {
		t.Fatalf("object = %q, want chat.completion", resp.Object)
	}
	if len(resp.Choices) != 1 || resp.Choices[0].Message.Role != "assistant" {
		t.Fatalf("choices = %#v, want single assistant message", resp.Choices)
	}
	if resp.Usage.TotalTokens <= 0 {
		t.Fatalf("usage = %#v, want token accounting", resp.Usage)
	}
}

func TestChatCompletionUsesSummaryModeForCompressionPrompts(t *testing.T) {
	server := newTestServer(seedModel("edgecore-system", "local-llama", "local-llama", true, []string{"dev"}))
	body := mustJSON(t, openai.ChatCompletionRequest{
		Model: "local-llama",
		Messages: []openai.ChatMessage{
			{Role: "system", Content: "You are the EdgeCore context compressor. Summarize older narrative turns."},
			{Role: "user", Content: "user: researched model routing\nassistant: identified budget limits\nuser: requested rollout plan"},
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", bytes.NewReader(body))
	req.Header.Set(namespaceHeader, "dev")
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}

	var resp openai.ChatCompletionResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	content := openai.MessageText(resp.Choices[0].Message)
	if content == "" || content == "Synthetic EdgeCore completion." {
		t.Fatalf("content = %q, want summary content", content)
	}
}

func newTestServer(objects ...clientObject) *Server {
	builder := fake.NewClientBuilder().WithScheme(NewScheme())
	rawObjects := make([]client.Object, 0, len(objects))
	for _, object := range objects {
		rawObjects = append(rawObjects, object)
	}
	builder = builder.WithObjects(rawObjects...)
	return &Server{
		Client:           builder.Build(),
		CatalogNamespace: "edgecore-system",
		DefaultNamespace: "edgecore-system",
		Now: func() time.Time {
			return time.Unix(1_746_144_000, 0).UTC()
		},
	}
}

type clientObject interface {
	client.Object
}

func seedModel(namespace, name, model string, approved bool, allowed []string) *edgev1.ModelCatalogEntry {
	return &edgev1.ModelCatalogEntry{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
		Spec: edgev1.ModelCatalogEntrySpec{
			Provider:          "local",
			ModelName:         model,
			Approved:          approved,
			AllowedNamespaces: allowed,
		},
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
