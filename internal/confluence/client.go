package confluence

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
	BaseURL string
	Email   string
	Token   string
	HTTP    *http.Client
}

type Page struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Status  string `json:"status"`
	Title   string `json:"title"`
	Version *struct {
		Number  int    `json:"number"`
		When    string `json:"when"`
		Message string `json:"message"`
	} `json:"version"`
	Body struct {
		Storage struct {
			Value string `json:"value"`
		} `json:"storage"`
	} `json:"body"`
	Links struct {
		WebUI string `json:"webui"`
	} `json:"_links"`
}

type searchResult struct {
	Results []Page `json:"results"`
}

func NewClient(baseURL, email, token string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(strings.TrimSuffix(baseURL, "/wiki"), "/"),
		Email:   email,
		Token:   token,
		HTTP:    &http.Client{Timeout: 45 * time.Second},
	}
}

func (c *Client) GetPage(ctx context.Context, id string) (*Page, error) {
	path := "/wiki/rest/api/content/" + url.PathEscape(id)
	query := url.Values{"expand": []string{"body.storage,version"}}
	raw, err := c.get(ctx, path, query)
	if err != nil {
		return nil, err
	}
	var page Page
	if err := json.Unmarshal(raw, &page); err != nil {
		return nil, fmt.Errorf("decode confluence page: %w", err)
	}
	return &page, nil
}

func (c *Client) SearchTitle(ctx context.Context, spaceKey, title string) (*Page, error) {
	if title == "" {
		return nil, fmt.Errorf("confluence title is required")
	}
	cql := fmt.Sprintf(`type=page AND title~"%s"`, escapeCQL(title))
	if spaceKey != "" {
		cql = fmt.Sprintf(`space="%s" AND %s`, escapeCQL(spaceKey), cql)
	}
	path := "/wiki/rest/api/content/search"
	query := url.Values{
		"cql":    []string{cql},
		"limit":  []string{"5"},
		"expand": []string{"body.storage,version"},
	}
	raw, err := c.get(ctx, path, query)
	if err != nil {
		return nil, err
	}
	var res searchResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, fmt.Errorf("decode confluence search: %w", err)
	}
	if len(res.Results) == 0 {
		return nil, nil
	}
	return &res.Results[0], nil
}

func (c *Client) PageFromURL(ctx context.Context, rawURL string) (*Page, error) {
	id, ok := PageIDFromURL(rawURL)
	if !ok {
		return nil, nil
	}
	return c.GetPage(ctx, id)
}

func (c *Client) Render(page *Page) string {
	if page == nil {
		return "No SDS page resolved."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Title: %s\n", page.Title)
	fmt.Fprintf(&b, "ID: %s\n", page.ID)
	fmt.Fprintf(&b, "Status: %s\n", page.Status)
	if page.Version != nil {
		fmt.Fprintf(&b, "Version: %d (%s)\n", page.Version.Number, page.Version.When)
		if page.Version.Message != "" {
			fmt.Fprintf(&b, "Version message: %s\n", page.Version.Message)
		}
	}
	b.WriteString("\n")
	b.WriteString(HTMLToText(page.Body.Storage.Value))
	return strings.TrimSpace(b.String())
}

func (c *Client) get(ctx context.Context, path string, query url.Values) ([]byte, error) {
	if c.BaseURL == "" || c.Email == "" || c.Token == "" {
		return nil, fmt.Errorf("confluence credentials are required")
	}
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
		return nil, fmt.Errorf("confluence GET %s: status %d: %s", path, resp.StatusCode, truncate(string(raw), 300))
	}
	return raw, nil
}

var (
	pageIDPattern   = regexp.MustCompile(`/pages/(\d+)`)
	viewpagePattern = regexp.MustCompile(`[?&]pageId=(\d+)`)
	tagPattern      = regexp.MustCompile(`(?s)<[^>]+>`)
	spacePattern    = regexp.MustCompile(`\s+`)
)

func PageIDFromURL(raw string) (string, bool) {
	if m := pageIDPattern.FindStringSubmatch(raw); len(m) == 2 {
		return m[1], true
	}
	if m := viewpagePattern.FindStringSubmatch(raw); len(m) == 2 {
		return m[1], true
	}
	return "", false
}

// ResolvePageID accepts a Confluence URL or a numeric page ID.
func ResolvePageID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if id, ok := PageIDFromURL(raw); ok {
		return id
	}
	return raw
}

func HTMLToText(html string) string {
	replaced := strings.ReplaceAll(html, "<br", "\n<br")
	replaced = strings.ReplaceAll(replaced, "</p>", "\n</p>")
	replaced = strings.ReplaceAll(replaced, "</li>", "\n</li>")
	replaced = strings.ReplaceAll(replaced, "</h1>", "\n</h1>")
	replaced = strings.ReplaceAll(replaced, "</h2>", "\n</h2>")
	replaced = strings.ReplaceAll(replaced, "</h3>", "\n</h3>")
	text := tagPattern.ReplaceAllString(replaced, "")
	text = strings.ReplaceAll(text, "&nbsp;", " ")
	text = strings.ReplaceAll(text, "&amp;", "&")
	text = strings.ReplaceAll(text, "&lt;", "<")
	text = strings.ReplaceAll(text, "&gt;", ">")
	text = strings.ReplaceAll(text, "&quot;", `"`)
	text = spacePattern.ReplaceAllString(text, " ")
	text = strings.ReplaceAll(text, " \n", "\n")
	return strings.TrimSpace(text)
}

func escapeCQL(s string) string {
	return strings.ReplaceAll(s, `"`, `\"`)
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
