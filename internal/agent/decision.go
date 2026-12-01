package agent

import (
	"fmt"
	"strings"
)

type Decision string

const (
	DecisionApprove         Decision = "APPROVE"
	DecisionRequestChanges  Decision = "REQUEST_CHANGES"
	DecisionNeedsDiscussion Decision = "NEEDS_DISCUSSION"
)

type FinalReview struct {
	Decision               Decision `json:"decision"`
	HeadSHA                string   `json:"head_sha"`
	SummaryMarkdown        string   `json:"summary_markdown"`
	BlockingFindings       []string `json:"blocking_findings"`
	RequiredBeforeApproval []string `json:"required_before_approval"`
	GateFailures           []string `json:"gate_failures"`
	RawMarkdown            string   `json:"-"`
}

type GateInput struct {
	ReviewedSHA               string
	CurrentSHA                string
	RequireCurrentHeadSHA     bool
	RequireTraceability       bool
	AllowUnresolvedQuestion   bool
	AllowBlockingSpecConflict bool
	AllowMinor                bool
	AllowNit                  bool
	BlockingMinimum           string
	Model                     RequirementModel
	Analysis                  ReviewAnalysis
	CISummary                 string
	RequiredCI                []string
	CIStatus                  map[string]string
	RequireRequiredTests      bool
	RequireRelevantCI         bool
	LLMDecision               Decision
}

type GateResult struct {
	Decision     Decision
	Failures     []string
	BlockedBy    []Finding
	SpecConflict bool
}

func Evaluate(in GateInput) GateResult {
	var failures []string
	blocking := selectBlockingFindings(in.Analysis.Findings, in.BlockingMinimum)
	specConflict := in.Model.HasBlockingSpecConflict() && !in.AllowBlockingSpecConflict

	if in.RequireCurrentHeadSHA && in.CurrentSHA != "" && !equalSHA(in.ReviewedSHA, in.CurrentSHA) {
		failures = append(failures, fmt.Sprintf("stale head SHA: reviewed %s current %s", in.ReviewedSHA, in.CurrentSHA))
	}
	if specConflict {
		failures = append(failures, "blocking spec conflict remains unresolved")
	}
	if in.RequireTraceability {
		for _, id := range in.Model.MandatoryIDs() {
			tr, ok := in.Analysis.TraceByID(id)
			if !ok {
				failures = append(failures, fmt.Sprintf("%s has no traceability row", id))
				continue
			}
			switch tr.Status {
			case StatusImplemented, StatusNotApplicable:
			default:
				failures = append(failures, fmt.Sprintf("%s status is %s", id, tr.Status))
			}
		}
	}
	if !in.AllowUnresolvedQuestion && len(in.Analysis.Questions) > 0 && !in.Model.HasBlockingSpecConflict() {
		failures = append(failures, "unresolved questions remain")
	}
	for _, f := range blocking {
		failures = append(failures, fmt.Sprintf("%s [%s] %s", f.ID, f.Severity, f.Problem))
	}
	if in.RequireRelevantCI || in.RequireRequiredTests {
		failures = append(failures, missingCI(in.RequiredCI, in.CIStatus)...)
	}

	result := GateResult{
		BlockedBy:    blocking,
		SpecConflict: specConflict,
		Failures:     failures,
	}

	llmDecision := normalizeDecision(string(in.LLMDecision))
	switch {
	case specConflict:
		result.Decision = DecisionNeedsDiscussion
	case len(blocking) > 0:
		result.Decision = DecisionRequestChanges
	case hasStaleSHA(failures):
		result.Decision = DecisionRequestChanges
	case llmDecision == DecisionNeedsDiscussion && specConflict:
		result.Decision = DecisionNeedsDiscussion
	case llmDecision == DecisionRequestChanges:
		result.Decision = DecisionRequestChanges
	case len(failures) > 0:
		if llmDecision == DecisionNeedsDiscussion {
			result.Decision = DecisionNeedsDiscussion
		} else {
			result.Decision = DecisionRequestChanges
		}
	case llmDecision == DecisionApprove || llmDecision == "":
		result.Decision = DecisionApprove
	default:
		result.Decision = llmDecision
	}
	return result
}

func selectBlockingFindings(findings []Finding, minimum string) []Finding {
	var out []Finding
	for _, f := range findings {
		if !isBlockingFinding(f, minimum) {
			continue
		}
		out = append(out, f)
	}
	return out
}

func isBlockingFinding(f Finding, minimum string) bool {
	sev := strings.ToUpper(f.Severity)
	conf := strings.ToUpper(f.Confidence)
	min := strings.ToUpper(minimum)
	if min == "" {
		min = "HIGH"
	}
	if conf != "" && rankConfidence(conf) < rankConfidence(min) && (sev == "BLOCKER" || sev == "CRITICAL" || sev == "MAJOR") {
		return false
	}
	switch sev {
	case "BLOCKER", "CRITICAL", "MAJOR":
		return true
	default:
		return f.Blocking && sev != "NIT" && sev != "MINOR"
	}
}

func rankConfidence(v string) int {
	switch strings.ToUpper(v) {
	case "HIGH":
		return 3
	case "MEDIUM":
		return 2
	case "LOW":
		return 1
	default:
		return 0
	}
}

func missingCI(required []string, status map[string]string) []string {
	if len(required) == 0 {
		return nil
	}
	var failures []string
	for _, name := range required {
		got, ok := status[strings.ToLower(name)]
		if !ok {
			failures = append(failures, "required CI missing: "+name)
			continue
		}
		switch strings.ToLower(got) {
		case "success", "passed", "manual", "skipped":
		default:
			failures = append(failures, fmt.Sprintf("required CI %s status=%s", name, got))
		}
	}
	return failures
}

func normalizeDecision(raw string) Decision {
	s := strings.ToUpper(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, " ", "_")
	switch s {
	case "APPROVE", "APPROVED":
		return DecisionApprove
	case "REQUEST_CHANGES", "REQUESTCHANGES", "CHANGES_REQUESTED":
		return DecisionRequestChanges
	case "NEEDS_DISCUSSION", "NEEDSDISCUSSION", "NEEDS_DISCUSS":
		return DecisionNeedsDiscussion
	default:
		return Decision(s)
	}
}

func equalSHA(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

func hasStaleSHA(failures []string) bool {
	for _, f := range failures {
		if strings.Contains(f, "stale head SHA") {
			return true
		}
	}
	return false
}

func FormatInlineComment(f Finding) string {
	req := f.Requirement
	if req == "" {
		req = "REQ-UNMAPPED"
	}
	return fmt.Sprintf("**[%s][%s][%s]**\n\n%s\n\n%s\n\n%s\n\nConfidence: %s\n\nComment identity: `%s`",
		f.Severity, f.Category, req, strings.TrimSpace(f.Problem), strings.TrimSpace(f.Impact), strings.TrimSpace(f.Recommendation), f.Confidence, f.CommentIdentity)
}
