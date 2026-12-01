package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type App struct {
	Root     string
	Global   Global
	Repos    map[string]Repository
	Secrets  Secrets
	Policies map[string]string
	Prompts  map[string]string
	Skill    string
	Timeout  time.Duration
}

type Secrets struct {
	GitLabBaseURL     string
	GitLabToken       string
	JiraBaseURL       string
	JiraEmail         string
	JiraToken         string
	ConfluenceBaseURL string
	ConfluenceEmail   string
	ConfluenceToken   string
	LLMBaseURL        string
	LLMAPIKey         string
	LLMModel          string
}

type Global struct {
	Version       int                `yaml:"version"`
	Reviewer      ReviewerSettings   `yaml:"reviewer"`
	SourceOfTruth SourceOfTruth      `yaml:"source_of_truth"`
	Approval      ApprovalSettings   `yaml:"approval"`
	WritePolicy   WritePolicy        `yaml:"write_policy"`
	Confidence    ConfidenceSettings `yaml:"confidence"`
	Audit         AuditSettings      `yaml:"audit"`
}

type ReviewerSettings struct {
	Mode                  string  `yaml:"mode"`
	Language              string  `yaml:"language"`
	ReviewScope           string  `yaml:"review_scope"`
	MaxInlineComments     int     `yaml:"max_inline_comments"`
	CommentDeduplication  bool    `yaml:"comment_deduplication"`
	RequireCurrentHeadSHA bool    `yaml:"require_current_head_sha_for_decision"`
	PostNonBlockingNits   bool    `yaml:"post_non_blocking_nits"`
	MaxDiffChars          int     `yaml:"max_diff_chars"`
	LLMTemperature        float64 `yaml:"llm_temperature"`
	LLMMaxTokens          int     `yaml:"llm_max_tokens"`
}

type SourceOfTruth struct {
	Precedence                 []string `yaml:"precedence"`
	UnresolvedConflictDecision string   `yaml:"unresolved_conflict_decision"`
}

type ApprovalSettings struct {
	RequireRequirementTraceability        bool `yaml:"require_requirement_traceability"`
	RequireRequiredTests                  bool `yaml:"require_required_tests"`
	RequireRelevantCI                     bool `yaml:"require_relevant_ci"`
	AllowApprovalWithMinor                bool `yaml:"allow_approval_with_minor"`
	AllowApprovalWithNit                  bool `yaml:"allow_approval_with_nit"`
	AllowApprovalWithUnresolvedQuestion   bool `yaml:"allow_approval_with_unresolved_question"`
	AllowApprovalWithBlockingSpecConflict bool `yaml:"allow_approval_with_blocking_spec_conflict"`
}

type WritePolicy struct {
	AllowInlineComments  bool `yaml:"allow_inline_comments"`
	AllowSummaryReview   bool `yaml:"allow_summary_review"`
	AllowApprove         bool `yaml:"allow_approve"`
	AllowRequestChanges  bool `yaml:"allow_request_changes"`
	AllowSourceCodeWrite bool `yaml:"allow_source_code_write"`
	AllowCommit          bool `yaml:"allow_commit"`
	AllowPush            bool `yaml:"allow_push"`
	AllowMerge           bool `yaml:"allow_merge"`
}

type ConfidenceSettings struct {
	BlockingFindingMinimum string `yaml:"blocking_finding_minimum"`
	MediumConfidenceAction string `yaml:"medium_confidence_action"`
}

type AuditSettings struct {
	Enabled                 bool `yaml:"enabled"`
	RecordRequirementMatrix bool `yaml:"record_requirement_matrix"`
	RecordCIEvidence        bool `yaml:"record_ci_evidence"`
	RecordCommentIdentity   bool `yaml:"record_comment_identity"`
}

type Repository struct {
	Version      int                `yaml:"version"`
	Path         string             `yaml:"-"`
	Repository   RepositoryIdentity `yaml:"repository"`
	Requirements Requirements       `yaml:"requirements"`
	Branches     Branches           `yaml:"branches"`
	Review       ReviewSettings     `yaml:"review"`
	Checks       Checks             `yaml:"checks"`
	Integrations []Integration      `yaml:"integrations"`
	Contracts    Contracts          `yaml:"contracts"`
}

type RepositoryIdentity struct {
	Name          string `yaml:"name"`
	Provider      string `yaml:"provider"`
	Host          string `yaml:"host"`
	Project       string `yaml:"project"`
	DefaultBranch string `yaml:"default_branch"`
	Language      string `yaml:"language"`
}

type Requirements struct {
	Jira       JiraRequirements       `yaml:"jira"`
	Confluence ConfluenceRequirements `yaml:"confluence"`
}

type JiraRequirements struct {
	Site                      string `yaml:"site"`
	ProjectKey                string `yaml:"project_key"`
	DeriveIssueFromBranchOrPR bool   `yaml:"derive_issue_from_branch_or_pr"`
}

type ConfluenceRequirements struct {
	SDSRequired     bool     `yaml:"sds_required"`
	Site            string   `yaml:"site"`
	SpaceKey        string   `yaml:"space_key"`
	ResolutionOrder []string `yaml:"resolution_order"`
}

type Branches struct {
	Protected []string `yaml:"protected"`
}

type ReviewSettings struct {
	Policies     []string     `yaml:"policies"`
	Risk         Risk         `yaml:"risk"`
	Architecture Architecture `yaml:"architecture"`
}

type Risk struct {
	FinancialTransactions  bool `yaml:"financial_transactions"`
	MultiTenant            bool `yaml:"multi_tenant"`
	ControlsPhysicalDevice bool `yaml:"controls_physical_device"`
}

type Architecture struct {
	Style                   string `yaml:"style"`
	Layout                  string `yaml:"layout"`
	EnforceModuleBoundaries bool   `yaml:"enforce_module_boundaries"`
}

type Checks struct {
	RequiredCI           []string          `yaml:"required_ci"`
	Commands             map[string]string `yaml:"commands"`
	RaceTestRequiredWhen []string          `yaml:"race_test_required_when"`
}

type Integration struct {
	Name           string   `yaml:"name"`
	Type           string   `yaml:"type"`
	Databases      []string `yaml:"databases"`
	RequireTimeout bool     `yaml:"require_timeout"`
	RequireContext bool     `yaml:"require_context"`
}

type Contracts struct {
	BackwardCompatibilityRequired                bool     `yaml:"backward_compatibility_required"`
	CoordinatedBreakingChangeRequiresExplicitSDS bool     `yaml:"coordinated_breaking_change_requires_explicit_sds"`
	Consumers                                    []string `yaml:"consumers"`
}

func FindRoot(start string) (string, error) {
	dir := start
	if dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		dir = wd
	}
	for {
		candidate := filepath.Join(dir, "config", "reviewer.yaml")
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("config/reviewer.yaml not found from %s", start)
		}
		dir = parent
	}
}

func Load(root string) (*App, error) {
	if root == "" {
		found, err := FindRoot("")
		if err != nil {
			return nil, err
		}
		root = found
	}
	app := &App{
		Root:     root,
		Repos:    map[string]Repository{},
		Policies: map[string]string{},
		Prompts:  map[string]string{},
		Timeout:  15 * time.Minute,
	}

	globalPath := filepath.Join(root, "config", "reviewer.yaml")
	raw, err := os.ReadFile(globalPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", globalPath, err)
	}
	if err := yaml.Unmarshal(raw, &app.Global); err != nil {
		return nil, fmt.Errorf("parse %s: %w", globalPath, err)
	}
	app.applyDefaults()

	repoDir := filepath.Join(root, "repositories")
	entries, err := os.ReadDir(repoDir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", repoDir, err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".yaml") {
			continue
		}
		path := filepath.Join(repoDir, entry.Name())
		repoRaw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		var repo Repository
		if err := yaml.Unmarshal(repoRaw, &repo); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		repo.Path = path
		if repo.Repository.Name == "" {
			repo.Repository.Name = strings.TrimSuffix(entry.Name(), ".yaml")
		}
		app.Repos[repo.Repository.Name] = repo
		if repo.Repository.Project != "" {
			app.Repos[repo.Repository.Project] = repo
		}
	}

	if err := app.loadMarkdownDir(filepath.Join(root, "policies"), app.Policies); err != nil {
		return nil, err
	}
	if err := app.loadMarkdownDir(filepath.Join(root, "prompts"), app.Prompts); err != nil {
		return nil, err
	}
	skill, err := os.ReadFile(filepath.Join(root, "SKILL.md"))
	if err != nil {
		return nil, fmt.Errorf("read SKILL.md: %w", err)
	}
	app.Skill = string(skill)
	app.Secrets = LoadSecrets()
	return app, nil
}

func (a *App) applyDefaults() {
	r := &a.Global.Reviewer
	if r.MaxInlineComments <= 0 {
		r.MaxInlineComments = 25
	}
	if r.MaxDiffChars <= 0 {
		r.MaxDiffChars = 400000
	}
	if r.LLMMaxTokens <= 0 {
		r.LLMMaxTokens = 8000
	}
	if r.LLMTemperature == 0 {
		r.LLMTemperature = 0.1
	}
	if a.Global.Confidence.BlockingFindingMinimum == "" {
		a.Global.Confidence.BlockingFindingMinimum = "HIGH"
	}
	if a.Global.SourceOfTruth.UnresolvedConflictDecision == "" {
		a.Global.SourceOfTruth.UnresolvedConflictDecision = "NEEDS_DISCUSSION"
	}
}

func (a *App) loadMarkdownDir(dir string, dest map[string]string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read %s: %w", dir, err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			return fmt.Errorf("read %s: %w", entry.Name(), err)
		}
		name := strings.TrimSuffix(entry.Name(), ".md")
		dest[name] = string(raw)
	}
	return nil
}

func (a *App) RepositoryByProject(project string) (Repository, bool) {
	if repo, ok := a.Repos[project]; ok {
		return repo, true
	}
	for _, repo := range a.Repos {
		if repo.Repository.Project == project || repo.Repository.Name == project {
			return repo, true
		}
	}
	return Repository{}, false
}

func (a *App) PoliciesFor(repo Repository) string {
	var b strings.Builder
	names := repo.Review.Policies
	if len(names) == 0 {
		names = []string{"golang", "security", "database", "concurrency", "api"}
	}
	for _, name := range names {
		body, ok := a.Policies[name]
		if !ok {
			continue
		}
		b.WriteString("# Policy: ")
		b.WriteString(name)
		b.WriteString("\n\n")
		b.WriteString(body)
		b.WriteString("\n\n")
	}
	return b.String()
}

func LoadSecrets() Secrets {
	jiraEmail := getenv("JIRA_EMAIL", "")
	jiraToken := getenv("JIRA_API_TOKEN", getenv("JIRA_TOKEN", ""))
	return Secrets{
		GitLabBaseURL:     strings.TrimRight(getenv("GITLAB_BASE_URL", ""), "/"),
		GitLabToken:       getenv("GITLAB_TOKEN", getenv("GITLAB_PRIVATE_TOKEN", "")),
		JiraBaseURL:       strings.TrimRight(getenv("JIRA_BASE_URL", ""), "/"),
		JiraEmail:         jiraEmail,
		JiraToken:         jiraToken,
		ConfluenceBaseURL: strings.TrimRight(getenv("CONFLUENCE_BASE_URL", ""), "/"),
		ConfluenceEmail:   getenv("CONFLUENCE_EMAIL", jiraEmail),
		ConfluenceToken:   getenv("CONFLUENCE_API_TOKEN", getenv("CONFLUENCE_TOKEN", jiraToken)),
		LLMBaseURL:        strings.TrimRight(getenv("LLM_BASE_URL", "https://api.openai.com/v1"), "/"),
		LLMAPIKey:         getenv("LLM_API_KEY", getenv("OPENAI_API_KEY", "")),
		LLMModel:          getenv("LLM_MODEL", "gpt-4o"),
	}
}

func getenv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return strings.Trim(v, `"'`)
	}
	return fallback
}
