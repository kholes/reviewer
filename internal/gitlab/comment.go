package gitlab

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

type CreateDiscussionRequest struct {
	Body     string    `json:"body"`
	Position *Position `json:"position,omitempty"`
}

func (c *Client) CreateDiscussion(ctx context.Context, project string, iid int, req CreateDiscussionRequest) (*Discussion, error) {
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/api/v4/projects/%s/merge_requests/%d/discussions", projectPath(project), iid)
	raw, _, err := c.do(ctx, http.MethodPost, path, nil, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	var out Discussion
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode discussion: %w", err)
	}
	return &out, nil
}

func (c *Client) CreateNote(ctx context.Context, project string, iid int, body string) (*Note, error) {
	payload, err := json.Marshal(map[string]string{"body": body})
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("/api/v4/projects/%s/merge_requests/%d/notes", projectPath(project), iid)
	raw, _, err := c.do(ctx, http.MethodPost, path, nil, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	var out Note
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode note: %w", err)
	}
	return &out, nil
}
