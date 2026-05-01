package openai

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type ChatMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
	Name    string `json:"name,omitempty"`
}

type ChatCompletionRequest struct {
	Model       string        `json:"model"`
	Messages    []ChatMessage `json:"messages"`
	Temperature *float64      `json:"temperature,omitempty"`
	Stream      bool          `json:"stream,omitempty"`
	MaxTokens   int           `json:"max_tokens,omitempty"`
}

type ChatCompletionResponse struct {
	ID      string                 `json:"id"`
	Object  string                 `json:"object"`
	Created int64                  `json:"created"`
	Model   string                 `json:"model"`
	Choices []ChatCompletionChoice `json:"choices"`
	Usage   Usage                  `json:"usage"`
}

type ChatCompletionChoice struct {
	Index        int              `json:"index"`
	Message      ChatMessage      `json:"message"`
	FinishReason string           `json:"finish_reason"`
	LogProbs     *json.RawMessage `json:"logprobs,omitempty"`
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

func MessageText(message ChatMessage) string {
	return TextContent(message.Content)
}

func TextContent(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case []any:
		parts := make([]string, 0, len(typed))
		for _, item := range typed {
			parts = append(parts, TextContent(item))
		}
		return strings.Join(filterEmpty(parts), "\n")
	case map[string]any:
		if text, ok := typed["text"].(string); ok {
			return text
		}
		data, _ := json.Marshal(typed)
		return string(data)
	default:
		return fmt.Sprint(typed)
	}
}

func ApproximateTextTokens(text string) int {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return 1
	}
	return len(fields) + 1
}

func ApproximateMessageTokens(messages []ChatMessage) int {
	total := 0
	for _, message := range messages {
		total += ApproximateTextTokens(MessageText(message)) + 2
	}
	return total
}

func NewChatCompletionResponse(model, content string, created time.Time, promptTokens int) ChatCompletionResponse {
	completionTokens := ApproximateTextTokens(content)
	return ChatCompletionResponse{
		ID:      fmt.Sprintf("chatcmpl-%d", created.UnixNano()),
		Object:  "chat.completion",
		Created: created.Unix(),
		Model:   model,
		Choices: []ChatCompletionChoice{{
			Index: 0,
			Message: ChatMessage{
				Role:    "assistant",
				Content: content,
			},
			FinishReason: "stop",
		}},
		Usage: Usage{
			PromptTokens:     promptTokens,
			CompletionTokens: completionTokens,
			TotalTokens:      promptTokens + completionTokens,
		},
	}
}

func filterEmpty(values []string) []string {
	filtered := values[:0]
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			filtered = append(filtered, value)
		}
	}
	return filtered
}
