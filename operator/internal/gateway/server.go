package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	edgev1 "github.com/edgecore-io/edgecore/api/v1"
	"github.com/edgecore-io/edgecore/internal/openai"
)

const (
	namespaceHeader = "X-EdgeCore-Namespace"
)

var (
	errModelNotFound     = errors.New("model not found")
	errModelNotApproved  = errors.New("model is not approved")
	errNamespaceNotAllow = errors.New("namespace is not allowed to use model")
)

type Server struct {
	Client           client.Client
	CatalogNamespace string
	DefaultNamespace string
	Now              func() time.Time
}

type modelListResponse struct {
	Object string      `json:"object"`
	Data   []modelInfo `json:"data"`
}

type modelInfo struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	OwnedBy string `json:"owned_by"`
}

type errorResponse struct {
	Error apiError `json:"error"`
}

type apiError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/v1/models", s.handleModels)
	mux.HandleFunc("/v1/chat/completions", s.handleChatCompletions)
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	namespace := s.requestNamespace(r)
	models, err := s.approvedModels(r.Context(), namespace)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, modelListResponse{
		Object: "list",
		Data:   models,
	})
}

func (s *Server) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req openai.ChatCompletionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request_error", err.Error())
		return
	}
	if strings.TrimSpace(req.Model) == "" {
		writeError(w, http.StatusBadRequest, "invalid_request_error", "model is required")
		return
	}
	if len(req.Messages) == 0 {
		writeError(w, http.StatusBadRequest, "invalid_request_error", "messages are required")
		return
	}

	namespace := s.requestNamespace(r)
	model, err := s.resolveModel(r.Context(), req.Model, namespace)
	if err != nil {
		switch {
		case errors.Is(err, errModelNotFound):
			writeError(w, http.StatusNotFound, "model_not_found", err.Error())
		case errors.Is(err, errModelNotApproved), errors.Is(err, errNamespaceNotAllow):
			writeError(w, http.StatusForbidden, "permission_error", err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		}
		return
	}

	content := syntheticCompletion(req.Messages)
	promptTokens := openai.ApproximateMessageTokens(req.Messages)
	resp := openai.NewChatCompletionResponse(model.Spec.ModelName, content, s.now(), promptTokens)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) approvedModels(ctx context.Context, namespace string) ([]modelInfo, error) {
	entries, err := s.listModels(ctx)
	if err != nil {
		return nil, err
	}

	models := make([]modelInfo, 0, len(entries))
	for _, entry := range entries {
		if !entry.Spec.Approved || !namespaceAllowed(entry.Spec.AllowedNamespaces, namespace) {
			continue
		}
		models = append(models, modelInfo{
			ID:      entry.Spec.ModelName,
			Object:  "model",
			OwnedBy: entry.Spec.Provider,
		})
	}
	sort.Slice(models, func(i, j int) bool {
		return models[i].ID < models[j].ID
	})
	return models, nil
}

func (s *Server) resolveModel(ctx context.Context, requestedModel, namespace string) (*edgev1.ModelCatalogEntry, error) {
	entries, err := s.listModels(ctx)
	if err != nil {
		return nil, err
	}

	for i := range entries {
		entry := &entries[i]
		if entry.Spec.ModelName != requestedModel && entry.Name != requestedModel {
			continue
		}
		if !entry.Spec.Approved {
			return nil, errModelNotApproved
		}
		if !namespaceAllowed(entry.Spec.AllowedNamespaces, namespace) {
			return nil, errNamespaceNotAllow
		}
		return entry, nil
	}
	return nil, errModelNotFound
}

func (s *Server) listModels(ctx context.Context) ([]edgev1.ModelCatalogEntry, error) {
	var list edgev1.ModelCatalogEntryList
	if err := s.Client.List(ctx, &list, client.InNamespace(s.catalogNamespace())); err != nil {
		return nil, err
	}
	return list.Items, nil
}

func syntheticCompletion(messages []openai.ChatMessage) string {
	if looksLikeCompressionPrompt(messages) {
		return summarizeNarrative(lastUserMessage(messages))
	}
	lastUser := lastUserMessage(messages)
	if lastUser == "" {
		lastUser = lastNonEmptyMessage(messages)
	}
	lastUser = normalizeWhitespace(lastUser)
	if lastUser == "" {
		return "Synthetic EdgeCore completion."
	}
	return "Synthetic EdgeCore completion: " + truncateText(lastUser, 240)
}

func looksLikeCompressionPrompt(messages []openai.ChatMessage) bool {
	for _, message := range messages {
		if strings.ToLower(message.Role) != "system" {
			continue
		}
		text := strings.ToLower(openai.MessageText(message))
		if strings.Contains(text, "edgecore context compressor") || strings.Contains(text, "summarize older narrative turns") {
			return true
		}
	}
	return false
}

func summarizeNarrative(source string) string {
	lines := strings.Split(source, "\n")
	fragments := make([]string, 0, len(lines))
	seen := map[string]struct{}{}
	for _, line := range lines {
		normalized := normalizeWhitespace(stripRolePrefix(line))
		if normalized == "" {
			continue
		}
		if len(normalized) > 60 {
			normalized = truncateText(normalized, 60)
		}
		if _, ok := seen[normalized]; ok {
			continue
		}
		seen[normalized] = struct{}{}
		fragments = append(fragments, normalized)
		if len(fragments) == 3 {
			break
		}
	}
	if len(fragments) == 0 {
		return "No earlier narrative turns required compression."
	}
	return strings.Join(fragments, "; ")
}

func lastUserMessage(messages []openai.ChatMessage) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if strings.ToLower(messages[i].Role) == "user" {
			return openai.MessageText(messages[i])
		}
	}
	return ""
}

func lastNonEmptyMessage(messages []openai.ChatMessage) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if text := openai.MessageText(messages[i]); strings.TrimSpace(text) != "" {
			return text
		}
	}
	return ""
}

func normalizeWhitespace(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func truncateText(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return strings.TrimSpace(string(runes[:limit])) + "..."
}

func stripRolePrefix(value string) string {
	trimmed := strings.TrimSpace(value)
	for _, prefix := range []string{"user:", "assistant:", "system:"} {
		if strings.HasPrefix(strings.ToLower(trimmed), prefix) {
			return strings.TrimSpace(trimmed[len(prefix):])
		}
	}
	return trimmed
}

func namespaceAllowed(allowed []string, namespace string) bool {
	if len(allowed) == 0 || strings.TrimSpace(namespace) == "" {
		return true
	}
	for _, item := range allowed {
		if item == namespace {
			return true
		}
	}
	return false
}

func (s *Server) requestNamespace(r *http.Request) string {
	if namespace := strings.TrimSpace(r.Header.Get(namespaceHeader)); namespace != "" {
		return namespace
	}
	if namespace := strings.TrimSpace(r.URL.Query().Get("namespace")); namespace != "" {
		return namespace
	}
	return s.defaultNamespace()
}

func (s *Server) catalogNamespace() string {
	if strings.TrimSpace(s.CatalogNamespace) == "" {
		return "edgecore-system"
	}
	return s.CatalogNamespace
}

func (s *Server) defaultNamespace() string {
	if strings.TrimSpace(s.DefaultNamespace) == "" {
		return "edgecore-system"
	}
	return s.DefaultNamespace
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now().UTC()
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, statusCode int, errorType, message string) {
	writeJSON(w, statusCode, errorResponse{
		Error: apiError{
			Message: message,
			Type:    errorType,
		},
	})
}

func NewScheme() *runtime.Scheme {
	scheme := runtime.NewScheme()
	_ = edgev1.AddToScheme(scheme)
	_ = corev1.AddToScheme(scheme)
	return scheme
}
