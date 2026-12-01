package jira

import (
	"strings"
	"testing"
)

func TestExtractIssueKeys(t *testing.T) {
	keys := ExtractIssueKeys("feature/DEL-4697-fix-auth", "DEL-4697: timeout on mqtt", "see also SB-12")
	if len(keys) != 2 {
		t.Fatalf("keys=%v", keys)
	}
	if keys[0] != "DEL-4697" || keys[1] != "SB-12" {
		t.Fatalf("keys=%v", keys)
	}
}

func TestADFText(t *testing.T) {
	doc := map[string]any{
		"type": "doc",
		"content": []any{
			map[string]any{
				"type": "paragraph",
				"content": []any{
					map[string]any{"type": "text", "text": "Must timeout."},
				},
			},
		},
	}
	got := strings.TrimSpace(ADFText(doc))
	if got != "Must timeout." {
		t.Fatalf("got %q", got)
	}
}
