package compression

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/edgecore-io/edgecore/internal/openai"
)

const namespaceHeader = "X-EdgeCore-Namespace"

type Summarizer interface {
	Summarize(ctx context.Context, namespace, model string, messages []openai.ChatMessage) (string, error)
}

type Server struct {
	Summarizer         Summarizer
	DefaultNamespace   string
	DefaultModel       string
	Threshold          float64
	PreserveLastNTurns int
}

type CompressRequest struct {
	SessionID          string               `json:"session_id,omitempty"`
	Model              string               `json:"model,omitempty"`
	MaxTokens          int                  `json:"max_tokens,omitempty"`
	PreserveLastNTurns int                  `json:"preserve_last_n_turns,omitempty"`
	Messages           []openai.ChatMessage `json:"messages"`
}

type CompressResponse struct {
	SessionID          string               `json:"session_id,omitempty"`
	Model              string               `json:"model"`
	Compressed         bool                 `json:"compressed"`
	ThresholdTokens    int                  `json:"threshold_tokens"`
	TokensBefore       int                  `json:"tokens_before"`
	TokensAfter        int                  `json:"tokens_after"`
	PreserveLastNTurns int                  `json:"preserve_last_n_turns"`
	Messages           []openai.ChatMessage `json:"messages"`
}

type GatewaySummarizer struct {
	BaseURL    string
	HTTPClient *http.Client
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/compress", s.handleCompress)
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleCompress(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req CompressRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(req.Messages) == 0 {
		http.Error(w, "messages are required", http.StatusBadRequest)
		return
	}
	if s.Summarizer == nil {
		http.Error(w, "summarizer is not configured", http.StatusInternalServerError)
		return
	}

	resp, err := s.compress(r.Context(), s.requestNamespace(r), req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) compress(ctx context.Context, namespace string, req CompressRequest) (CompressResponse, error) {
	model := req.Model
	if strings.TrimSpace(model) == "" {
		model = s.defaultModel()
	}
	preserveLast := req.PreserveLastNTurns
	if preserveLast <= 0 {
		preserveLast = s.preserveLastNTurns()
	}
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 50000
	}
	thresholdTokens := int(float64(maxTokens) * s.threshold())
	tokensBefore := openai.ApproximateMessageTokens(req.Messages)
	if tokensBefore <= thresholdTokens || len(req.Messages) <= preserveLast {
		return CompressResponse{
			SessionID:          req.SessionID,
			Model:              model,
			Compressed:         false,
			ThresholdTokens:    thresholdTokens,
			TokensBefore:       tokensBefore,
			TokensAfter:        tokensBefore,
			PreserveLastNTurns: preserveLast,
			Messages:           req.Messages,
		}, nil
	}

	cut := len(req.Messages) - preserveLast
	oldMessages := req.Messages[:cut]
	recentMessages := req.Messages[cut:]
	narrative, tools := splitOldMessages(oldMessages)

	compressed := make([]openai.ChatMessage, 0, len(req.Messages))
	if len(narrative) > 0 {
		summary, err := s.Summarizer.Summarize(ctx, namespace, model, summaryPromptMessages(narrative))
		if err != nil {
			return CompressResponse{}, err
		}
		if strings.TrimSpace(summary) != "" {
			compressed = append(compressed, openai.ChatMessage{
				Role:    "system",
				Content: "[Previous conversation summary] " + strings.TrimSpace(summary),
			})
		}
	}
	compressed = append(compressed, tools...)
	compressed = append(compressed, recentMessages...)

	tokensAfter := openai.ApproximateMessageTokens(compressed)
	if tokensAfter >= tokensBefore {
		return CompressResponse{
			SessionID:          req.SessionID,
			Model:              model,
			Compressed:         false,
			ThresholdTokens:    thresholdTokens,
			TokensBefore:       tokensBefore,
			TokensAfter:        tokensBefore,
			PreserveLastNTurns: preserveLast,
			Messages:           req.Messages,
		}, nil
	}
	return CompressResponse{
		SessionID:          req.SessionID,
		Model:              model,
		Compressed:         true,
		ThresholdTokens:    thresholdTokens,
		TokensBefore:       tokensBefore,
		TokensAfter:        tokensAfter,
		PreserveLastNTurns: preserveLast,
		Messages:           compressed,
	}, nil
}

// splitOldMessages keeps tool messages verbatim because they often carry the
// exact evidence an agent needs to cite or replay later. Older prose can be
// compressed; tool payloads should remain lossless.
func splitOldMessages(messages []openai.ChatMessage) (narrative []openai.ChatMessage, tools []openai.ChatMessage) {
	for _, message := range messages {
		if strings.EqualFold(message.Role, "tool") {
			tools = append(tools, message)
			continue
		}
		narrative = append(narrative, message)
	}
	return narrative, tools
}

func summaryPromptMessages(messages []openai.ChatMessage) []openai.ChatMessage {
	// ASCII flow:
	// old narrative turns --> formatted transcript --> gateway summary --> system summary message
	//
	// The prompt is deliberately strict because compression is lossy by design;
	// the only safe version is the one that names what must be preserved.
	return []openai.ChatMessage{
		{
			Role:    "system",
			Content: "You are the EdgeCore context compressor. Summarize older narrative turns. Preserve facts, decisions, open questions, and promised follow-up work. Do not rewrite or mention tool payloads.",
		},
		{
			Role:    "user",
			Content: formatNarrative(messages),
		},
	}
}

func formatNarrative(messages []openai.ChatMessage) string {
	lines := make([]string, 0, len(messages))
	for _, message := range messages {
		text := strings.TrimSpace(openai.MessageText(message))
		if text == "" {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s: %s", strings.ToLower(message.Role), text))
	}
	return strings.Join(lines, "\n")
}

func (g *GatewaySummarizer) Summarize(ctx context.Context, namespace, model string, messages []openai.ChatMessage) (string, error) {
	payload := openai.ChatCompletionRequest{
		Model:    model,
		Messages: messages,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(g.BaseURL, "/")+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.TrimSpace(namespace) != "" {
		req.Header.Set(namespaceHeader, namespace)
	}

	resp, err := g.client().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("gateway returned status %d", resp.StatusCode)
	}

	var completion openai.ChatCompletionResponse
	if err := json.NewDecoder(resp.Body).Decode(&completion); err != nil {
		return "", err
	}
	if len(completion.Choices) == 0 {
		return "", fmt.Errorf("gateway returned no choices")
	}
	return openai.MessageText(completion.Choices[0].Message), nil
}

func (g *GatewaySummarizer) client() *http.Client {
	if g.HTTPClient != nil {
		return g.HTTPClient
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func (s *Server) requestNamespace(r *http.Request) string {
	if namespace := strings.TrimSpace(r.Header.Get(namespaceHeader)); namespace != "" {
		return namespace
	}
	return s.defaultNamespace()
}

func (s *Server) defaultNamespace() string {
	if strings.TrimSpace(s.DefaultNamespace) == "" {
		return "edgecore-system"
	}
	return s.DefaultNamespace
}

func (s *Server) defaultModel() string {
	if strings.TrimSpace(s.DefaultModel) == "" {
		return "local-llama"
	}
	return s.DefaultModel
}

func (s *Server) threshold() float64 {
	if s.Threshold <= 0 {
		return 0.8
	}
	return s.Threshold
}

func (s *Server) preserveLastNTurns() int {
	if s.PreserveLastNTurns <= 0 {
		return 5
	}
	return s.PreserveLastNTurns
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}
