package agent

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kholes/reviewer/internal/llm"
)

type RequirementStatus string

const (
	StatusImplemented    RequirementStatus = "IMPLEMENTED"
	StatusPartial        RequirementStatus = "PARTIAL"
	StatusNotImplemented RequirementStatus = "NOT_IMPLEMENTED"
	StatusNotTested      RequirementStatus = "NOT_TESTED"
	StatusConflict       RequirementStatus = "CONFLICT"
	StatusNotApplicable  RequirementStatus = "NOT_APPLICABLE"
)

type RequirementModel struct {
	Sources       Sources        `json:"sources"`
	Requirements  []Requirement  `json:"requirements"`
	SpecConflicts []SpecConflict `json:"spec_conflicts"`
	OpenQuestions []string       `json:"open_questions"`
	ReviewFocus   []string       `json:"review_focus"`
	RawMarkdown   string         `json:"-"`
}

type Sources struct {
	Jira string `json:"jira"`
	SDS  string `json:"sds"`
}

type Requirement struct {
	ID               string `json:"id"`
	Category         string `json:"category"`
	Requirement      string `json:"requirement"`
	Mandatory        bool   `json:"mandatory"`
	ExpectedEvidence string `json:"expected_evidence"`
	Source           string `json:"source"`
}

type SpecConflict struct {
	ID          string `json:"id"`
	Description string `json:"description"`
}

type Traceability struct {
	Requirement    string            `json:"requirement"`
	Implementation string            `json:"implementation"`
	Test           string            `json:"test"`
	Status         RequirementStatus `json:"status"`
	Evidence       string            `json:"evidence"`
}

type Finding struct {
	ID              string `json:"id"`
	Severity        string `json:"severity"`
	Category        string `json:"category"`
	Requirement     string `json:"requirement"`
	Path            string `json:"path"`
	OldPath         string `json:"old_path"`
	NewLine         int    `json:"new_line"`
	OldLine         int    `json:"old_line"`
	Problem         string `json:"problem"`
	Impact          string `json:"impact"`
	Evidence        string `json:"evidence"`
	Recommendation  string `json:"recommendation"`
	Confidence      string `json:"confidence"`
	Blocking        bool   `json:"blocking"`
	CommentIdentity string `json:"comment_identity"`
}

type ReviewAnalysis struct {
	HeadSHA                   string         `json:"head_sha"`
	Traceability              []Traceability `json:"traceability"`
	Findings                  []Finding      `json:"findings"`
	ExistingFindingsRechecked []string       `json:"existing_findings_rechecked"`
	Questions                 []string       `json:"questions"`
	CIEvidence                string         `json:"ci_evidence"`
	RawMarkdown               string         `json:"-"`
}

func ParseRequirementModel(raw string) (RequirementModel, error) {
	var model RequirementModel
	model.RawMarkdown = raw
	payload, err := llm.ExtractJSON(raw)
	if err != nil {
		return model, fmt.Errorf("requirement model JSON: %w", err)
	}
	if err := json.Unmarshal(payload, &model); err != nil {
		return model, fmt.Errorf("decode requirement model: %w", err)
	}
	model.RawMarkdown = raw
	return model, nil
}

func ParseReviewAnalysis(raw string) (ReviewAnalysis, error) {
	var analysis ReviewAnalysis
	analysis.RawMarkdown = raw
	payload, err := llm.ExtractJSON(raw)
	if err != nil {
		return analysis, fmt.Errorf("review analysis JSON: %w", err)
	}
	if err := json.Unmarshal(payload, &analysis); err != nil {
		return analysis, fmt.Errorf("decode review analysis: %w", err)
	}
	analysis.RawMarkdown = raw
	for i := range analysis.Findings {
		f := &analysis.Findings[i]
		f.Severity = strings.ToUpper(strings.TrimSpace(f.Severity))
		f.Confidence = strings.ToUpper(strings.TrimSpace(f.Confidence))
		if f.OldPath == "" {
			f.OldPath = f.Path
		}
		if f.CommentIdentity == "" {
			f.CommentIdentity = fmt.Sprintf("%s:%s:%s:%s", f.Path, f.Category, f.Requirement, f.ID)
		}
		if f.ID == "" {
			f.ID = fmt.Sprintf("F-%03d", i+1)
		}
	}
	return analysis, nil
}

func (m RequirementModel) HasBlockingSpecConflict() bool {
	return len(m.SpecConflicts) > 0
}

func (m RequirementModel) MandatoryIDs() []string {
	var ids []string
	for _, req := range m.Requirements {
		if req.Mandatory {
			ids = append(ids, req.ID)
		}
	}
	return ids
}

func (a ReviewAnalysis) TraceByID(id string) (Traceability, bool) {
	for _, t := range a.Traceability {
		if t.Requirement == id {
			return t, true
		}
	}
	return Traceability{}, false
}

func PreferIssueKey(projectKey string, keys []string) string {
	if len(keys) == 0 {
		return ""
	}
	if projectKey != "" {
		prefix := strings.ToUpper(projectKey) + "-"
		for _, key := range keys {
			if strings.HasPrefix(strings.ToUpper(key), prefix) {
				return key
			}
		}
	}
	return keys[0]
}
