package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	BaseURL    string
	APIKey     string
	Model      string
	HTTP       *http.Client
	MaxAttempt int
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Temperature float64   `json:"temperature"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message Message `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func NewClient(baseURL, apiKey, model string) *Client {
	return &Client{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		APIKey:     apiKey,
		Model:      model,
		HTTP:       &http.Client{Timeout: 180 * time.Second},
		MaxAttempt: 3,
	}
}

func (c *Client) Chat(ctx context.Context, messages []Message, temperature float64, maxTokens int) (string, error) {
	if err := c.validate(); err != nil {
		return "", err
	}
	payload, err := json.Marshal(chatRequest{
		Model:       c.Model,
		Messages:    messages,
		Temperature: temperature,
		MaxTokens:   maxTokens,
	})
	if err != nil {
		return "", err
	}

	endpoint := c.BaseURL + "/chat/completions"
	var lastErr error
	backoff := 500 * time.Millisecond
	attempts := c.MaxAttempt
	if attempts < 1 {
		attempts = 1
	}
	for attempt := 1; attempt <= attempts; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
		if err != nil {
			return "", err
		}
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "backend-reviewer/1.0")

		resp, err := c.HTTP.Do(req)
		if err != nil {
			lastErr = err
			if attempt == attempts {
				return "", err
			}
			if err := sleep(ctx, backoff); err != nil {
				return "", err
			}
			backoff *= 2
			continue
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if readErr != nil {
			return "", readErr
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			if isQuotaError(raw) {
				return "", llmAPIError(c.BaseURL, resp.StatusCode, raw)
			}
			lastErr = llmAPIError(c.BaseURL, resp.StatusCode, raw)
			if attempt == attempts {
				return "", lastErr
			}
			if err := sleep(ctx, backoff); err != nil {
				return "", err
			}
			backoff *= 2
			continue
		}
		if resp.StatusCode >= 400 {
			return "", llmAPIError(c.BaseURL, resp.StatusCode, raw)
		}
		var out chatResponse
		if err := json.Unmarshal(raw, &out); err != nil {
			return "", fmt.Errorf("decode llm response: %w", err)
		}
		if out.Error != nil && out.Error.Message != "" {
			return "", fmt.Errorf("llm error: %s", out.Error.Message)
		}
		if len(out.Choices) == 0 {
			return "", fmt.Errorf("llm returned no choices")
		}
		return strings.TrimSpace(out.Choices[0].Message.Content), nil
	}
	return "", lastErr
}

func (c *Client) validate() error {
	if c.APIKey == "" {
		return fmt.Errorf("llm api key is required")
	}
	if c.Model == "" {
		return fmt.Errorf("llm model is required")
	}
	base := strings.ToLower(c.BaseURL)
	switch {
	case strings.Contains(base, "groq.com") && !strings.HasPrefix(c.APIKey, "gsk_"):
		return fmt.Errorf("Groq LLM_BASE_URL needs a Groq key starting with gsk_. Create one at https://console.groq.com/keys — an OpenAI sk- key will not work")
	case strings.Contains(base, "openai.com") && strings.HasPrefix(c.APIKey, "gsk_"):
		return fmt.Errorf("OpenAI LLM_BASE_URL needs an sk- key. For Groq set LLM_BASE_URL=https://api.groq.com/openai/v1")
	}
	return nil
}

func llmAPIError(baseURL string, status int, raw []byte) error {
	msg := fmt.Sprintf("llm status %d: %s", status, truncate(string(raw), 300))
	if status == http.StatusUnauthorized {
		if strings.Contains(strings.ToLower(baseURL), "groq.com") {
			return fmt.Errorf("%s\nGroq rejected LLM_API_KEY. Create a key at https://console.groq.com/keys (must start with gsk_) and set LLM_BASE_URL=https://api.groq.com/openai/v1", msg)
		}
		return fmt.Errorf("%s\nLLM_API_KEY is invalid. For OpenAI create a key at https://platform.openai.com/api-keys", msg)
	}
	if status == http.StatusNotFound && strings.Contains(string(raw), "model_not_found") {
		return fmt.Errorf("%s\nLLM_MODEL is not available on this provider. For Groq free testing use openai/gpt-oss-20b (or openai/gpt-oss-120b). llama-3.3-70b-versatile was retired.", msg)
	}
	if isQuotaError(raw) {
		return fmt.Errorf("%s\nProvider credit/quota is exhausted. For OpenAI: https://platform.openai.com/settings/organization/billing — or use Groq for free testing.", msg)
	}
	return fmt.Errorf("%s", msg)
}

func isQuotaError(raw []byte) bool {
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return false
	}
	code := strings.ToLower(body.Error.Code + " " + body.Error.Type + " " + body.Error.Message)
	return strings.Contains(code, "insufficient_quota") ||
		strings.Contains(code, "credit_balance_exhausted") ||
		strings.Contains(code, "no credits remaining")
}

func ExtractJSON(text string) (json.RawMessage, error) {
	trimmed := strings.TrimSpace(text)
	if block, ok := lastFence(trimmed, "json"); ok {
		trimmed = block
	} else if block, ok := lastFence(trimmed, ""); ok && looksLikeJSON(block) {
		trimmed = block
	}
	start := strings.IndexAny(trimmed, "{[")
	if start < 0 {
		return nil, fmt.Errorf("no JSON object found in llm output")
	}
	candidate := trimmed[start:]
	for _, closer := range []byte{'}', ']'} {
		end := strings.LastIndexByte(candidate, closer)
		if end < 0 {
			continue
		}
		chunk := strings.TrimSpace(candidate[:end+1])
		if json.Valid([]byte(chunk)) {
			return json.RawMessage(chunk), nil
		}
	}
	return nil, fmt.Errorf("llm JSON block is not valid")
}

func lastFence(text, lang string) (string, bool) {
	needle := "```"
	if lang != "" {
		needle = "```" + lang
	}
	start := strings.LastIndex(strings.ToLower(text), strings.ToLower(needle))
	if start < 0 {
		return "", false
	}
	rest := text[start:]
	nl := strings.Index(rest, "\n")
	if nl < 0 {
		return "", false
	}
	body := rest[nl+1:]
	end := strings.Index(body, "```")
	if end < 0 {
		return strings.TrimSpace(body), true
	}
	return strings.TrimSpace(body[:end]), true
}

func looksLikeJSON(s string) bool {
	s = strings.TrimSpace(s)
	return strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[")
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
