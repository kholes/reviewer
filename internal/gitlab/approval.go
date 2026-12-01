package gitlab

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
)

type ApprovalState struct {
	Approved        bool   `json:"approved"`
	UserHasApproved bool   `json:"user_has_approved"`
	SHA             string `json:"sha"`
}

func (c *Client) GetApprovals(ctx context.Context, project string, iid int) (*ApprovalState, error) {
	var out ApprovalState
	path := fmt.Sprintf("/api/v4/projects/%s/merge_requests/%d/approvals", projectPath(project), iid)
	if err := c.getJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func (c *Client) Approve(ctx context.Context, project string, iid int, sha string) error {
	payload, err := json.Marshal(map[string]string{"sha": sha})
	if err != nil {
		return err
	}
	path := fmt.Sprintf("/api/v4/projects/%s/merge_requests/%d/approve", projectPath(project), iid)
	_, _, err = c.do(ctx, http.MethodPost, path, nil, bytes.NewReader(payload))
	return err
}

func (c *Client) Unapprove(ctx context.Context, project string, iid int) error {
	path := fmt.Sprintf("/api/v4/projects/%s/merge_requests/%d/unapprove", projectPath(project), iid)
	_, _, err := c.do(ctx, http.MethodPost, path, nil, nil)
	return err
}
