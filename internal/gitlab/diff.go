package gitlab

import (
	"context"
	"fmt"
	"strings"
)

type Change struct {
	OldPath     string `json:"old_path"`
	NewPath     string `json:"new_path"`
	Diff        string `json:"diff"`
	NewFile     bool   `json:"new_file"`
	DeletedFile bool   `json:"deleted_file"`
	RenamedFile bool   `json:"renamed_file"`
	TooLarge    bool   `json:"too_large"`
	Collapsed   bool   `json:"collapsed"`
}

type MRChanges struct {
	SHA      string   `json:"sha"`
	Changes  []Change `json:"changes"`
	Diffs    []Change `json:"diffs"`
	Overflow bool     `json:"overflow"`
}

func (c *Client) GetChanges(ctx context.Context, project string, iid int) (*MRChanges, error) {
	var out MRChanges
	path := fmt.Sprintf("/api/v4/projects/%s/merge_requests/%d/changes", projectPath(project), iid)
	if err := c.getJSON(ctx, path, nil, &out); err != nil {
		return nil, err
	}
	if len(out.Changes) == 0 && len(out.Diffs) > 0 {
		out.Changes = out.Diffs
	}
	return &out, nil
}

func RenderDiff(changes *MRChanges, maxChars int) string {
	if changes == nil {
		return ""
	}
	if maxChars <= 0 {
		maxChars = 400000
	}
	var b strings.Builder
	if changes.Overflow {
		b.WriteString("WARNING: GitLab reported overflow=true; some files may be missing.\n\n")
	}
	for _, ch := range changes.Changes {
		path := ch.NewPath
		if path == "" {
			path = ch.OldPath
		}
		fmt.Fprintf(&b, "### %s\n", path)
		switch {
		case ch.NewFile:
			b.WriteString("(new file)\n")
		case ch.DeletedFile:
			b.WriteString("(deleted file)\n")
		case ch.RenamedFile:
			fmt.Fprintf(&b, "(renamed from %s)\n", ch.OldPath)
		}
		if ch.TooLarge || ch.Collapsed {
			b.WriteString("(diff omitted by GitLab: too large or collapsed)\n\n")
			continue
		}
		b.WriteString("```diff\n")
		b.WriteString(ch.Diff)
		if !strings.HasSuffix(ch.Diff, "\n") {
			b.WriteString("\n")
		}
		b.WriteString("```\n\n")
		if b.Len() > maxChars {
			b.WriteString("\n[diff truncated to stay within token budget]\n")
			break
		}
	}
	out := b.String()
	if len(out) > maxChars {
		return out[:maxChars] + "\n[diff truncated]\n"
	}
	return out
}
