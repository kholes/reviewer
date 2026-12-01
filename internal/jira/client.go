package jira

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type Client struct {
	BaseURL    string
	Email      string
	Token      string
	HTTP       *http.Client
	MaxAttempt int
}

type Issue struct {
	ID     string         `json:"id"`
	Key    string         `json:"key"`
	Fields map[string]any `json:"fields"`
}

func NewClient(baseURL, email, token string) *Client {
	return &Client{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		Email:      email,
		Token:      token,
		HTTP:       &http.Client{Timeout: 45 * time.Second},
		MaxAttempt: 4,
	}
}

func (c *Client) GetIssue(ctx context.Context, key string) (*Issue, error) {
	if c.BaseURL == "" || c.Email == "" || c.Token == "" {
		return nil, fmt.Errorf("jira credentials are required")
	}
	path := "/rest/api/3/issue/" + url.PathEscape(key)
	query := url.Values{
		"expand": []string{"renderedFields,names,changelog"},
	}
	raw, err := c.get(ctx, path, query)
	if err != nil {
		return nil, err
	}
	var issue Issue
	if err := json.Unmarshal(raw, &issue); err != nil {
		return nil, fmt.Errorf("decode jira issue: %w", err)
	}
	return &issue, nil
}

func (c *Client) RenderIssue(issue *Issue) string {
	if issue == nil {
		return "No Jira issue resolved."
	}
	fields := issue.Fields
	if fields == nil {
		fields = map[string]any{}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Key: %s\n", issue.Key)
	fmt.Fprintf(&b, "Summary: %s\n", stringField(fields["summary"]))
	fmt.Fprintf(&b, "Status: %s\n", nestedName(fields["status"]))
	fmt.Fprintf(&b, "Issue type: %s\n", nestedName(fields["issuetype"]))
	fmt.Fprintf(&b, "Priority: %s\n", nestedName(fields["priority"]))
	fmt.Fprintf(&b, "Assignee: %s\n", nestedName(fields["assignee"]))
	b.WriteString("\n## Description\n")
	b.WriteString(strings.TrimSpace(ADFText(fields["description"])))
	b.WriteString("\n")

	if ac := extractNamedField(fields, "Acceptance Criteria", "acceptance criteria", "AC"); ac != "" {
		b.WriteString("\n## Acceptance Criteria\n")
		b.WriteString(ac)
		b.WriteString("\n")
	}
	if links := issueLinks(fields["issuelinks"]); links != "" {
		b.WriteString("\n## Linked Issues\n")
		b.WriteString(links)
	}
	return strings.TrimSpace(b.String())
}

func (c *Client) RemoteLinks(issue *Issue) []string {
	if issue == nil || issue.Fields == nil {
		return nil
	}
	text := c.RenderIssue(issue)
	return ExtractURLs(text)
}

func (c *Client) get(ctx context.Context, path string, query url.Values) ([]byte, error) {
	u, err := url.Parse(c.BaseURL + path)
	if err != nil {
		return nil, err
	}
	if query != nil {
		u.RawQuery = query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth(c.Email, c.Token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "backend-reviewer/1.0")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("jira GET %s: status %d: %s", path, resp.StatusCode, truncate(string(raw), 300))
	}
	return raw, nil
}

var issueKeyPattern = regexp.MustCompile(`\b([A-Z][A-Z0-9]+-\d+)\b`)

func ExtractIssueKeys(values ...string) []string {
	seen := map[string]bool{}
	var keys []string
	for _, v := range values {
		for _, m := range issueKeyPattern.FindAllString(v, -1) {
			if seen[m] {
				continue
			}
			seen[m] = true
			keys = append(keys, m)
		}
	}
	return keys
}

var urlPattern = regexp.MustCompile(`https?://[^\s)]+`)

func ExtractURLs(text string) []string {
	return urlPattern.FindAllString(text, -1)
}

func ADFText(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			if s := strings.TrimSpace(ADFText(item)); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, "\n")
	case map[string]any:
		typ, _ := t["type"].(string)
		if typ == "text" {
			s, _ := t["text"].(string)
			return s
		}
		if content, ok := t["content"].([]any); ok {
			joined := ADFText(content)
			switch typ {
			case "paragraph", "heading", "listItem", "blockquote", "codeBlock":
				return joined + "\n"
			default:
				return joined
			}
		}
		return ""
	default:
		return ""
	}
}

func stringField(v any) string {
	s, _ := v.(string)
	return s
}

func nestedName(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return stringField(v)
	}
	if name, ok := m["displayName"].(string); ok {
		return name
	}
	if name, ok := m["name"].(string); ok {
		return name
	}
	return ""
}

func extractNamedField(fields map[string]any, names ...string) string {
	want := map[string]bool{}
	for _, n := range names {
		want[strings.ToLower(n)] = true
	}
	for key, val := range fields {
		lk := strings.ToLower(key)
		if want[lk] {
			if s := strings.TrimSpace(ADFText(val)); s != "" {
				return s
			}
		}
	}
	return ""
}

func issueLinks(v any) string {
	arr, ok := v.([]any)
	if !ok {
		return ""
	}
	var b strings.Builder
	for _, item := range arr {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		for _, side := range []string{"inwardIssue", "outwardIssue"} {
			issue, _ := m[side].(map[string]any)
			if issue == nil {
				continue
			}
			key, _ := issue["key"].(string)
			fields, _ := issue["fields"].(map[string]any)
			fmt.Fprintf(&b, "- %s %s\n", key, stringField(fields["summary"]))
		}
	}
	return b.String()
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
