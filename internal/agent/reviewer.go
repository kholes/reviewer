package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/kholes/reviewer/internal/config"
	"github.com/kholes/reviewer/internal/confluence"
	gl "github.com/kholes/reviewer/internal/gitlab"
	"github.com/kholes/reviewer/internal/jira"
	"github.com/kholes/reviewer/internal/llm"
)

type Reviewer struct {
	App        *config.App
	GitLab     *gl.Client
	Jira       *jira.Client
	Confluence *confluence.Client
	LLM        *llm.Client
	Logger     *slog.Logger
}

type Request struct {
	Project   string
	IID       int
	JiraKey   string
	SDSPageID string
	Apply     bool
}

type Result struct {
	ReviewID     string
	Project      string
	IID          int
	HeadSHA      string
	JiraKey      string
	SDSTitle     string
	Decision     Decision
	GateFailures []string
	Posted       PostedActions
	Model        RequirementModel
	Analysis     ReviewAnalysis
	Final        FinalReview
}

type PostedActions struct {
	InlineComments int
	SummaryPosted  bool
	Approved       bool
}

func (r *Reviewer) Run(ctx context.Context, req Request) (*Result, error) {
	if r.Logger == nil {
		r.Logger = slog.Default()
	}
	repo, ok := r.App.RepositoryByProject(req.Project)
	if !ok {
		return nil, fmt.Errorf("no repositories/*.yaml mapping for project %s", req.Project)
	}
	if r.GitLab.BaseURL == "" && repo.Repository.Host != "" {
		r.GitLab.BaseURL = strings.TrimRight(repo.Repository.Host, "/")
	}

	mr, err := r.GitLab.GetMergeRequest(ctx, req.Project, req.IID)
	if err != nil {
		return nil, fmt.Errorf("fetch merge request: %w", err)
	}
	headSHA := mr.SHA
	if mr.DiffRefs.HeadSHA != "" {
		headSHA = mr.DiffRefs.HeadSHA
	}
	r.Logger.Info("loaded merge request", "iid", mr.IID, "sha", headSHA, "branch", mr.SourceBranch)

	changes, err := r.GitLab.GetChanges(ctx, req.Project, req.IID)
	if err != nil {
		return nil, fmt.Errorf("fetch diff: %w", err)
	}
	discussions, err := r.GitLab.GetDiscussions(ctx, req.Project, req.IID)
	if err != nil {
		return nil, fmt.Errorf("fetch discussions: %w", err)
	}
	ciSummary, ciStatus, err := r.GitLab.SummarizeCI(ctx, req.Project, req.IID, repo.Checks.RequiredCI)
	if err != nil {
		r.Logger.Warn("ci summary unavailable", "err", err)
		ciSummary = fmt.Sprintf("CI evidence unavailable: %v", err)
		ciStatus = map[string]string{}
	}

	jiraIssue, jiraText, jiraKey := r.resolveJira(ctx, req, repo, mr)
	sdsPage, sdsText := r.resolveSDS(ctx, req, repo, jiraIssue)

	reqPrompt, ok := r.App.Prompts["requirement-analysis"]
	if !ok {
		return nil, fmt.Errorf("missing prompts/requirement-analysis.md")
	}
	reviewPrompt, ok := r.App.Prompts["code-review"]
	if !ok {
		return nil, fmt.Errorf("missing prompts/code-review.md")
	}
	finalPrompt, ok := r.App.Prompts["final-review"]
	if !ok {
		return nil, fmt.Errorf("missing prompts/final-review.md")
	}

	reqUser := r.buildRequirementUser(repo, mr, jiraText, sdsText)
	reqRaw, err := r.chat(ctx, reqPrompt, reqUser)
	if err != nil {
		return nil, fmt.Errorf("requirement analysis: %w", err)
	}
	model, err := ParseRequirementModel(reqRaw)
	if err != nil {
		return nil, err
	}

	reviewUser := r.buildReviewUser(repo, mr, headSHA, changes, discussions, ciSummary, model)
	reviewRaw, err := r.chat(ctx, r.App.Skill+"\n\n"+r.App.PoliciesFor(repo)+"\n\n"+reviewPrompt, reviewUser)
	if err != nil {
		return nil, fmt.Errorf("code review: %w", err)
	}
	analysis, err := ParseReviewAnalysis(reviewRaw)
	if err != nil {
		return nil, err
	}
	if analysis.HeadSHA == "" {
		analysis.HeadSHA = headSHA
	}

	posted := PostedActions{}
	if req.Apply {
		n, err := r.postFindings(ctx, req, mr, discussions, analysis)
		if err != nil {
			return nil, err
		}
		posted.InlineComments = n
	}

	current, err := r.GitLab.GetMergeRequest(ctx, req.Project, req.IID)
	if err != nil {
		return nil, fmt.Errorf("re-fetch merge request: %w", err)
	}
	currentSHA := current.SHA
	if current.DiffRefs.HeadSHA != "" {
		currentSHA = current.DiffRefs.HeadSHA
	}

	finalUser := r.buildFinalUser(headSHA, currentSHA, model, analysis, ciSummary)
	finalRaw, err := r.chat(ctx, finalPrompt, finalUser)
	if err != nil {
		return nil, fmt.Errorf("final review: %w", err)
	}
	final, err := parseFinalReview(finalRaw)
	if err != nil {
		return nil, err
	}

	gate := Evaluate(GateInput{
		ReviewedSHA:               headSHA,
		CurrentSHA:                currentSHA,
		RequireCurrentHeadSHA:     r.App.Global.Reviewer.RequireCurrentHeadSHA,
		RequireTraceability:       r.App.Global.Approval.RequireRequirementTraceability,
		AllowUnresolvedQuestion:   r.App.Global.Approval.AllowApprovalWithUnresolvedQuestion,
		AllowBlockingSpecConflict: r.App.Global.Approval.AllowApprovalWithBlockingSpecConflict,
		AllowMinor:                r.App.Global.Approval.AllowApprovalWithMinor,
		AllowNit:                  r.App.Global.Approval.AllowApprovalWithNit,
		BlockingMinimum:           r.App.Global.Confidence.BlockingFindingMinimum,
		Model:                     model,
		Analysis:                  analysis,
		CISummary:                 ciSummary,
		RequiredCI:                repo.Checks.RequiredCI,
		CIStatus:                  ciStatus,
		RequireRequiredTests:      r.App.Global.Approval.RequireRequiredTests,
		RequireRelevantCI:         r.App.Global.Approval.RequireRelevantCI,
		LLMDecision:               final.Decision,
	})
	final.Decision = gate.Decision
	final.GateFailures = gate.Failures
	if final.HeadSHA == "" {
		final.HeadSHA = currentSHA
	}
	if strings.TrimSpace(final.SummaryMarkdown) == "" {
		final.SummaryMarkdown = fallbackSummary(final, gate, currentSHA)
	}

	if req.Apply {
		if err := r.applyDecision(ctx, req, currentSHA, final); err != nil {
			return nil, err
		}
		posted.SummaryPosted = r.App.Global.WritePolicy.AllowSummaryReview
		posted.Approved = final.Decision == DecisionApprove && r.App.Global.WritePolicy.AllowApprove
	}

	sdsTitle := ""
	if sdsPage != nil {
		sdsTitle = sdsPage.Title
	}
	return &Result{
		ReviewID:     fmt.Sprintf("%s!%d-%s-%d", req.Project, req.IID, shortSHA(currentSHA), time.Now().Unix()),
		Project:      req.Project,
		IID:          req.IID,
		HeadSHA:      currentSHA,
		JiraKey:      jiraKey,
		SDSTitle:     sdsTitle,
		Decision:     final.Decision,
		GateFailures: gate.Failures,
		Posted:       posted,
		Model:        model,
		Analysis:     analysis,
		Final:        final,
	}, nil
}

func (r *Reviewer) chat(ctx context.Context, system, user string) (string, error) {
	return r.LLM.Chat(ctx, []llm.Message{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	}, r.App.Global.Reviewer.LLMTemperature, r.App.Global.Reviewer.LLMMaxTokens)
}

func (r *Reviewer) resolveJira(ctx context.Context, req Request, repo config.Repository, mr *gl.MergeRequest) (*jira.Issue, string, string) {
	if r.Jira == nil || r.Jira.BaseURL == "" {
		return nil, "Jira client is not configured.", ""
	}
	key := strings.TrimSpace(req.JiraKey)
	if key == "" && repo.Requirements.Jira.DeriveIssueFromBranchOrPR {
		keys := jira.ExtractIssueKeys(mr.SourceBranch, mr.Title, mr.Description)
		key = PreferIssueKey(repo.Requirements.Jira.ProjectKey, keys)
	}
	if key == "" {
		return nil, "No Jira issue key found on branch, title, description, or --jira flag.", ""
	}
	issue, err := r.Jira.GetIssue(ctx, key)
	if err != nil {
		return nil, fmt.Sprintf("Failed to load Jira %s: %v", key, err), key
	}
	return issue, r.Jira.RenderIssue(issue), key
}

func (r *Reviewer) resolveSDS(ctx context.Context, req Request, repo config.Repository, issue *jira.Issue) (*confluence.Page, string) {
	if !repo.Requirements.Confluence.SDSRequired {
		return nil, "SDS is not required for this repository."
	}
	if r.Confluence == nil || r.Confluence.BaseURL == "" {
		return nil, "Confluence client is not configured."
	}
	order := repo.Requirements.Confluence.ResolutionOrder
	if len(order) == 0 {
		order = []string{"explicit_review_input", "jira_link", "repository_mapping"}
	}
	for _, step := range order {
		switch step {
		case "explicit_review_input":
			if req.SDSPageID == "" {
				continue
			}
			page, err := r.Confluence.GetPage(ctx, req.SDSPageID)
			if err != nil {
				r.Logger.Warn("explicit SDS lookup failed", "id", req.SDSPageID, "err", err)
				continue
			}
			return page, r.Confluence.Render(page)
		case "jira_link":
			if issue == nil || r.Jira == nil {
				continue
			}
			for _, u := range r.Jira.RemoteLinks(issue) {
				page, err := r.Confluence.PageFromURL(ctx, u)
				if err != nil || page == nil {
					continue
				}
				return page, r.Confluence.Render(page)
			}
		case "repository_mapping":
			if issue == nil {
				continue
			}
			page, err := r.Confluence.SearchTitle(ctx, repo.Requirements.Confluence.SpaceKey, issue.Key)
			if err != nil {
				r.Logger.Warn("sds title search failed", "err", err)
				continue
			}
			if page != nil {
				return page, r.Confluence.Render(page)
			}
		}
	}
	return nil, "SDS was required but no Confluence page could be resolved."
}

func (r *Reviewer) buildRequirementUser(repo config.Repository, mr *gl.MergeRequest, jiraText, sdsText string) string {
	repoYAML, _ := json.MarshalIndent(repo, "", "  ")
	return fmt.Sprintf(`# Merge Request
Title: %s
Branch: %s -> %s
Description:
%s

# Jira
%s

# SDS
%s

# Repository Config
%s

# Source of truth precedence
%s
`, mr.Title, mr.SourceBranch, mr.TargetBranch, mr.Description, jiraText, sdsText, string(repoYAML), strings.Join(r.App.Global.SourceOfTruth.Precedence, ", "))
}

func (r *Reviewer) buildReviewUser(repo config.Repository, mr *gl.MergeRequest, headSHA string, changes *gl.MRChanges, discussions []gl.Discussion, ciSummary string, model RequirementModel) string {
	return fmt.Sprintf(`# Merge Request
IID: %d
Head SHA: %s
Title: %s
Branch: %s -> %s

# Requirement Model
%s

# Existing Discussions
%s

# CI Evidence
%s

# Diff
%s

# Repository risk/architecture
financial_transactions=%t multi_tenant=%t controls_physical_device=%t style=%s
`, mr.IID, headSHA, mr.Title, mr.SourceBranch, mr.TargetBranch, model.RawMarkdown, renderDiscussions(discussions), ciSummary, gl.RenderDiff(changes, r.App.Global.Reviewer.MaxDiffChars), repo.Review.Risk.FinancialTransactions, repo.Review.Risk.MultiTenant, repo.Review.Risk.ControlsPhysicalDevice, repo.Review.Architecture.Style)
}

func (r *Reviewer) buildFinalUser(reviewedSHA, currentSHA string, model RequirementModel, analysis ReviewAnalysis, ciSummary string) string {
	return fmt.Sprintf(`# SHAs
Reviewed: %s
Current: %s

# Requirement Model
%s

# Review Analysis
%s

# CI Evidence
%s
`, reviewedSHA, currentSHA, model.RawMarkdown, analysis.RawMarkdown, ciSummary)
}

func (r *Reviewer) postFindings(ctx context.Context, req Request, mr *gl.MergeRequest, existing []gl.Discussion, analysis ReviewAnalysis) (int, error) {
	if !r.App.Global.WritePolicy.AllowInlineComments {
		return 0, nil
	}
	known := discussionIdentities(existing)
	posted := 0
	max := r.App.Global.Reviewer.MaxInlineComments
	for _, f := range analysis.Findings {
		if posted >= max {
			break
		}
		if !r.shouldComment(f) {
			continue
		}
		if r.App.Global.Reviewer.CommentDeduplication && known[f.CommentIdentity] {
			continue
		}
		body := FormatInlineComment(f)
		disc := gl.CreateDiscussionRequest{Body: body}
		if f.Path != "" && f.NewLine > 0 {
			disc.Position = &gl.Position{
				BaseSHA:      mr.DiffRefs.BaseSHA,
				StartSHA:     mr.DiffRefs.StartSHA,
				HeadSHA:      mr.DiffRefs.HeadSHA,
				PositionType: "text",
				NewPath:      f.Path,
				OldPath:      f.OldPath,
				NewLine:      f.NewLine,
			}
			if disc.Position.OldPath == "" {
				disc.Position.OldPath = f.Path
			}
		}
		if _, err := r.GitLab.CreateDiscussion(ctx, req.Project, req.IID, disc); err != nil {
			if disc.Position != nil {
				r.Logger.Warn("inline comment failed, posting without position", "finding", f.ID, "err", err)
				disc.Position = nil
				if _, err := r.GitLab.CreateDiscussion(ctx, req.Project, req.IID, disc); err != nil {
					return posted, fmt.Errorf("post comment %s: %w", f.ID, err)
				}
			} else {
				return posted, fmt.Errorf("post comment %s: %w", f.ID, err)
			}
		}
		posted++
		known[f.CommentIdentity] = true
	}
	return posted, nil
}

func (r *Reviewer) shouldComment(f Finding) bool {
	sev := strings.ToUpper(f.Severity)
	if sev == "NIT" && !r.App.Global.Reviewer.PostNonBlockingNits {
		return false
	}
	if (sev == "BLOCKER" || sev == "CRITICAL" || sev == "MAJOR") && rankConfidence(f.Confidence) < rankConfidence(r.App.Global.Confidence.BlockingFindingMinimum) {
		return false
	}
	return strings.TrimSpace(f.Problem) != ""
}

func (r *Reviewer) applyDecision(ctx context.Context, req Request, sha string, final FinalReview) error {
	if r.App.Global.WritePolicy.AllowSummaryReview {
		if _, err := r.GitLab.CreateNote(ctx, req.Project, req.IID, final.SummaryMarkdown); err != nil {
			return fmt.Errorf("post summary: %w", err)
		}
	}
	switch final.Decision {
	case DecisionApprove:
		if r.App.Global.WritePolicy.AllowApprove {
			if err := r.GitLab.Approve(ctx, req.Project, req.IID, sha); err != nil {
				return fmt.Errorf("approve mr: %w", err)
			}
		}
	case DecisionRequestChanges, DecisionNeedsDiscussion:
		if r.App.Global.WritePolicy.AllowRequestChanges {
			_ = r.GitLab.Unapprove(ctx, req.Project, req.IID)
		}
	}
	return nil
}

func parseFinalReview(raw string) (FinalReview, error) {
	var out FinalReview
	out.RawMarkdown = raw
	payload, err := llm.ExtractJSON(raw)
	if err != nil {
		return out, fmt.Errorf("final review JSON: %w", err)
	}
	if err := json.Unmarshal(payload, &out); err != nil {
		return out, fmt.Errorf("decode final review: %w", err)
	}
	out.Decision = normalizeDecision(string(out.Decision))
	out.RawMarkdown = raw
	if out.SummaryMarkdown == "" {
		out.SummaryMarkdown = stripJSON(raw)
	}
	return out, nil
}

func renderDiscussions(discussions []gl.Discussion) string {
	if len(discussions) == 0 {
		return "(none)"
	}
	var b strings.Builder
	for _, d := range discussions {
		for _, n := range d.Notes {
			if n.System || strings.TrimSpace(n.Body) == "" {
				continue
			}
			path := ""
			if n.Position != nil {
				path = n.Position.NewPath
			}
			fmt.Fprintf(&b, "- discussion=%s note=%d resolved=%t path=%s\n%s\n\n", d.ID, n.ID, n.Resolved, path, n.Body)
		}
	}
	if b.Len() == 0 {
		return "(none)"
	}
	return b.String()
}

func discussionIdentities(discussions []gl.Discussion) map[string]bool {
	out := map[string]bool{}
	for _, d := range discussions {
		for _, n := range d.Notes {
			body := n.Body
			if i := strings.Index(body, "Comment identity:"); i >= 0 {
				ident := strings.TrimSpace(strings.Trim(body[i+len("Comment identity:"):], " `\n"))
				if ident != "" {
					out[ident] = true
				}
			}
		}
	}
	return out
}

func fallbackSummary(final FinalReview, gate GateResult, sha string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Automated Backend Review\n**Decision:** %s\n**Head SHA:** `%s`\n\n", final.Decision, sha)
	if len(gate.Failures) > 0 {
		b.WriteString("### Gate Failures\n")
		for _, f := range gate.Failures {
			fmt.Fprintf(&b, "- %s\n", f)
		}
	}
	return b.String()
}

func stripJSON(raw string) string {
	idx := strings.LastIndex(strings.ToLower(raw), "```json")
	if idx > 0 {
		return strings.TrimSpace(raw[:idx])
	}
	return strings.TrimSpace(raw)
}

func shortSHA(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}
