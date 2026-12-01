package gitlab

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type MergeRequest struct {
	ID             int      `json:"id"`
	IID            int      `json:"iid"`
	Title          string   `json:"title"`
	Description    string   `json:"description"`
	State          string   `json:"state"`
	SHA            string   `json:"sha"`
	DiffRefs       DiffRefs `json:"diff_refs"`
	SourceBranch   string   `json:"source_branch"`
	TargetBranch   string   `json:"target_branch"`
	WebURL         string   `json:"web_url"`
	ProjectID      int      `json:"project_id"`
	Author         User     `json:"author"`
	WorkInProgress bool     `json:"work_in_progress"`
	Draft          bool     `json:"draft"`
}

type DiffRefs struct {
	BaseSHA  string `json:"base_sha"`
	StartSHA string `json:"start_sha"`
	HeadSHA  string `json:"head_sha"`
}

type User struct {
	ID       int    `json:"id"`
	Username string `json:"username"`
	Name     string `json:"name"`
}

type Pipeline struct {
	ID     int    `json:"id"`
	Status string `json:"status"`
	Ref    string `json:"ref"`
	SHA    string `json:"sha"`
	WebURL string `json:"web_url"`
}

type Job struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	Stage     string `json:"stage"`
	Status    string `json:"status"`
	AllowFail bool   `json:"allow_failure"`
	WebURL    string `json:"web_url"`
}

type Discussion struct {
	ID    string `json:"id"`
	Notes []Note `json:"notes"`
}

type Note struct {
	ID         int       `json:"id"`
	Body       string    `json:"body"`
	System     bool      `json:"system"`
	Resolvable bool      `json:"resolvable"`
	Resolved   bool      `json:"resolved"`
	Author     User      `json:"author"`
	Position   *Position `json:"position"`
}

type Position struct {
	BaseSHA      string `json:"base_sha,omitempty"`
	StartSHA     string `json:"start_sha,omitempty"`
	HeadSHA      string `json:"head_sha,omitempty"`
	PositionType string `json:"position_type,omitempty"`
	NewPath      string `json:"new_path,omitempty"`
	OldPath      string `json:"old_path,omitempty"`
	NewLine      int    `json:"new_line,omitempty"`
	OldLine      int    `json:"old_line,omitempty"`
}

type MRRef struct {
	Host    string
	Project string
	IID     int
}

var mrURLPattern = regexp.MustCompile(`(?i)^https?://([^/]+)/(.+?)/-/merge_requests/(\d+)(?:/.*)?$`)

func ParseMRRef(raw string) (MRRef, error) {
	raw = strings.TrimSpace(raw)
	m := mrURLPattern.FindStringSubmatch(raw)
	if m == nil {
		return MRRef{}, fmt.Errorf("unrecognized merge request URL: %s", raw)
	}
	iid, err := strconv.Atoi(m[3])
	if err != nil {
		return MRRef{}, fmt.Errorf("invalid merge request iid: %w", err)
	}
	host := m[1]
	u, err := url.Parse(raw)
	if err == nil && u.Scheme != "" {
		host = u.Scheme + "://" + u.Host
	} else {
		host = "https://" + host
	}
	return MRRef{
		Host:    host,
		Project: strings.Trim(m[2], "/"),
		IID:     iid,
	}, nil
}

func (c *Client) GetMergeRequest(ctx context.Context, project string, iid int) (*MergeRequest, error) {
	var mr MergeRequest
	path := fmt.Sprintf("/api/v4/projects/%s/merge_requests/%d", projectPath(project), iid)
	if err := c.getJSON(ctx, path, nil, &mr); err != nil {
		return nil, err
	}
	if mr.DiffRefs.HeadSHA == "" {
		mr.DiffRefs.HeadSHA = mr.SHA
	}
	return &mr, nil
}

func (c *Client) GetDiscussions(ctx context.Context, project string, iid int) ([]Discussion, error) {
	var out []Discussion
	path := fmt.Sprintf("/api/v4/projects/%s/merge_requests/%d/discussions", projectPath(project), iid)
	query := url.Values{"per_page": []string{"100"}}
	if err := c.getJSON(ctx, path, query, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) GetPipelines(ctx context.Context, project string, iid int) ([]Pipeline, error) {
	var out []Pipeline
	path := fmt.Sprintf("/api/v4/projects/%s/merge_requests/%d/pipelines", projectPath(project), iid)
	query := url.Values{"per_page": []string{"20"}}
	if err := c.getJSON(ctx, path, query, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) GetPipelineJobs(ctx context.Context, project string, pipelineID int) ([]Job, error) {
	var out []Job
	path := fmt.Sprintf("/api/v4/projects/%s/pipelines/%d/jobs", projectPath(project), pipelineID)
	query := url.Values{"per_page": []string{"100"}}
	if err := c.getJSON(ctx, path, query, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) SummarizeCI(ctx context.Context, project string, iid int, required []string) (string, map[string]string, error) {
	pipelines, err := c.GetPipelines(ctx, project, iid)
	if err != nil {
		return "", nil, err
	}
	if len(pipelines) == 0 {
		return "No pipelines found for this merge request.", map[string]string{}, nil
	}
	latest := pipelines[0]
	jobs, err := c.GetPipelineJobs(ctx, project, latest.ID)
	if err != nil {
		return fmt.Sprintf("Latest pipeline #%d status=%s sha=%s (jobs unavailable: %v)", latest.ID, latest.Status, latest.SHA, err), map[string]string{"pipeline": latest.Status}, nil
	}
	statusByName := map[string]string{"pipeline": latest.Status}
	var b strings.Builder
	fmt.Fprintf(&b, "Latest pipeline #%d status=%s sha=%s\n", latest.ID, latest.Status, latest.SHA)
	for _, job := range jobs {
		statusByName[strings.ToLower(job.Name)] = job.Status
		statusByName[strings.ToLower(job.Stage)] = job.Status
		fmt.Fprintf(&b, "- %s [%s] status=%s allow_failure=%t\n", job.Name, job.Stage, job.Status, job.AllowFail)
	}
	if len(required) > 0 {
		b.WriteString("Required checks:\n")
		for _, name := range required {
			got, ok := statusByName[strings.ToLower(name)]
			if !ok {
				fmt.Fprintf(&b, "- %s: MISSING\n", name)
				continue
			}
			fmt.Fprintf(&b, "- %s: %s\n", name, got)
		}
	}
	return strings.TrimSpace(b.String()), statusByName, nil
}
