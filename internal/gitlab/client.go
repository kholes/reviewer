package gitlab

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	BaseURL    string
	Token      string
	HTTP       *http.Client
	MaxAttempt int
}

func NewClient(baseURL, token string) *Client {
	return &Client{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		Token:      sanitizeToken(token),
		HTTP:       &http.Client{Timeout: 45 * time.Second},
		MaxAttempt: 4,
	}
}

func (c *Client) do(ctx context.Context, method, path string, query url.Values, body io.Reader) ([]byte, int, error) {
	if c.BaseURL == "" {
		return nil, 0, fmt.Errorf("gitlab base URL is required")
	}
	if c.Token == "" {
		return nil, 0, fmt.Errorf("gitlab token is required")
	}
	u, err := url.Parse(c.BaseURL + path)
	if err != nil {
		return nil, 0, err
	}
	if query != nil {
		u.RawQuery = query.Encode()
	}

	var lastErr error
	backoff := 200 * time.Millisecond
	attempts := c.MaxAttempt
	if attempts < 1 {
		attempts = 1
	}
	for attempt := 1; attempt <= attempts; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
		if err != nil {
			return nil, 0, err
		}
		req.Header.Set("PRIVATE-TOKEN", c.Token)
		req.Header.Set("Authorization", "Bearer "+c.Token)
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", "backend-reviewer/1.0")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := c.HTTP.Do(req)
		if err != nil {
			lastErr = err
			if attempt == attempts {
				return nil, 0, err
			}
			if err := sleep(ctx, backoff); err != nil {
				return nil, 0, err
			}
			backoff *= 2
			continue
		}
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if readErr != nil {
			return nil, resp.StatusCode, readErr
		}
		if resp.StatusCode == http.StatusTooManyRequests || (resp.StatusCode >= 500 && resp.StatusCode <= 599) {
			lastErr = fmt.Errorf("gitlab %s %s: status %d: %s", method, path, resp.StatusCode, truncate(string(raw), 300))
			if attempt == attempts {
				return raw, resp.StatusCode, lastErr
			}
			if err := sleep(ctx, backoff); err != nil {
				return raw, resp.StatusCode, err
			}
			backoff *= 2
			continue
		}
		if resp.StatusCode >= 400 {
			return raw, resp.StatusCode, apiError(c.BaseURL, method, path, resp.StatusCode, raw)
		}
		return raw, resp.StatusCode, nil
	}
	return nil, 0, lastErr
}

func (c *Client) getJSON(ctx context.Context, path string, query url.Values, dest any) error {
	raw, _, err := c.do(ctx, http.MethodGet, path, query, nil)
	if err != nil {
		return err
	}
	if dest == nil {
		return nil
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return fmt.Errorf("decode gitlab %s: %w", path, err)
	}
	return nil
}

func projectPath(project string) string {
	return url.PathEscape(project)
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

func apiError(baseURL, method, path string, status int, raw []byte) error {
	msg := fmt.Sprintf("gitlab %s %s: status %d: %s", method, path, status, truncate(string(raw), 300))
	if status == http.StatusUnauthorized {
		return fmt.Errorf("%s\nGITLAB_TOKEN was rejected by %s. Create a Personal Access Token on that same host (not gitlab.com), scopes at least read_api + api:\n%s/-/user_settings/personal_access_tokens", msg, baseURL, baseURL)
	}
	if status == http.StatusForbidden {
		var body struct {
			Error            string `json:"error"`
			ErrorDescription string `json:"error_description"`
			Scope            string `json:"scope"`
		}
		_ = json.Unmarshal(raw, &body)
		if body.Error == "insufficient_scope" {
			return fmt.Errorf("%s\nGITLAB_TOKEN is valid but missing required scopes (%s). Create a new Personal Access Token (not an MCP/AI token) and enable api and read_api:\n%s/-/user_settings/personal_access_tokens", msg, body.Scope, baseURL)
		}
		return fmt.Errorf("%s\nToken is valid but this account cannot access the project. Use an account that can view the merge request.", msg)
	}
	return fmt.Errorf("%s", msg)
}

func sanitizeToken(token string) string {
	token = strings.TrimSpace(token)
	token = strings.Trim(token, `"'`)
	if len(token) >= 7 && strings.EqualFold(token[:7], "bearer ") {
		token = strings.TrimSpace(token[7:])
	}
	return token
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
