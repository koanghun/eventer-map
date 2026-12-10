// Package llm calls an OpenAI-compatible chat endpoint (local llama-server by default).
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type Client struct {
	BaseURL string // e.g. http://127.0.0.1:8080/v1
	Model   string // ignored by llama-server, required by hosted APIs
	APIKey  string
	HTTP    *http.Client
}

func New(baseURL, model, apiKey string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Model:   model,
		APIKey:  apiKey,
		HTTP:    &http.Client{Timeout: 5 * time.Minute},
	}
}

type chatRequest struct {
	Model           string    `json:"model,omitempty"`
	Messages        []Message `json:"messages"`
	MaxTokens       int       `json:"max_tokens"`
	Temperature     float64   `json:"temperature"`
	ReasoningEffort string    `json:"reasoning_effort,omitempty"`
	ResponseFormat  any       `json:"response_format,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		FinishReason string  `json:"finish_reason"`
		Message      Message `json:"message"`
	} `json:"choices"`
}

// Chat returns the assistant text. Thinking is turned off: bot posts are short and the model's
// reasoning adds latency without improving them.
func (c *Client) Chat(ctx context.Context, msgs []Message, maxTokens int, temperature float64) (string, error) {
	return c.chat(ctx, chatRequest{Messages: msgs, MaxTokens: maxTokens, Temperature: temperature})
}

// ChatJSON is Chat constrained to a JSON object (grammar-enforced on llama-server).
func (c *Client) ChatJSON(ctx context.Context, msgs []Message, maxTokens int, temperature float64) (string, error) {
	return c.chat(ctx, chatRequest{
		Messages: msgs, MaxTokens: maxTokens, Temperature: temperature,
		ResponseFormat: map[string]string{"type": "json_object"},
	})
}

func (c *Client) chat(ctx context.Context, r chatRequest) (string, error) {
	r.Model, r.ReasoningEffort = c.Model, "off"
	body, err := json.Marshal(r)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(res.Body)
		return "", fmt.Errorf("llm: status %d: %s", res.StatusCode, buf.String())
	}
	var out chatResponse
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 {
		return "", fmt.Errorf("llm: empty choices")
	}
	if fr := out.Choices[0].FinishReason; fr == "length" {
		return "", fmt.Errorf("llm: output truncated (finish_reason=length)")
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}
