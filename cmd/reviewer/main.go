package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/kholes/reviewer/internal/agent"
	"github.com/kholes/reviewer/internal/config"
	"github.com/kholes/reviewer/internal/confluence"
	gl "github.com/kholes/reviewer/internal/gitlab"
	"github.com/kholes/reviewer/internal/jira"
	"github.com/kholes/reviewer/internal/llm"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "reviewer: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		printUsage()
		return fmt.Errorf("command required")
	}
	switch args[0] {
	case "review":
		return runReview(args[1:])
	case "help", "-h", "--help":
		printUsage()
		return nil
	default:
		printUsage()
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func runReview(args []string) error {
	fs := flag.NewFlagSet("review", flag.ContinueOnError)
	var (
		mrURL   = fs.String("mr", "", "GitLab merge request URL")
		project = fs.String("project", "", "GitLab project path, e.g. smpob/tije-smpob-api")
		iid     = fs.Int("iid", 0, "Merge request IID")
		jiraKey = fs.String("jira", "", "Explicit Jira issue key")
		sds     = fs.String("sds", "", "Confluence SDS URL or page ID")
		sdsPage = fs.String("sds-page", "", "Explicit Confluence page ID")
		root    = fs.String("root", "", "Reviewer workspace root (contains config/reviewer.yaml)")
		envFile = fs.String("env", ".env", "Env file to load if present")
		apply   = fs.Bool("apply", false, "Post comments and submit the review decision")
		timeout = fs.Duration("timeout", 15*time.Minute, "Overall review timeout")
		jsonOut = fs.Bool("json", false, "Print the result as JSON")
	)
	if err := fs.Parse(args); err != nil {
		return err
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	app, err := config.Load(*root)
	if err != nil {
		return err
	}
	if err := loadEnvFile(*envFile, app.Root); err != nil {
		return err
	}
	app.Secrets = config.LoadSecrets()

	refProject, refIID, host, err := resolveTarget(*mrURL, *project, *iid)
	if err != nil {
		return err
	}

	secrets := app.Secrets
	gitlabBase := secrets.GitLabBaseURL
	if gitlabBase == "" {
		gitlabBase = host
	}
	if repo, ok := app.RepositoryByProject(refProject); ok && gitlabBase == "" {
		gitlabBase = repo.Repository.Host
	}
	jiraBase := secrets.JiraBaseURL
	confluenceBase := secrets.ConfluenceBaseURL
	if repo, ok := app.RepositoryByProject(refProject); ok {
		if jiraBase == "" {
			jiraBase = repo.Requirements.Jira.Site
		}
		if confluenceBase == "" {
			confluenceBase = repo.Requirements.Confluence.Site
		}
	}

	reviewer := &agent.Reviewer{
		App:        app,
		GitLab:     gl.NewClient(gitlabBase, secrets.GitLabToken),
		Jira:       jira.NewClient(jiraBase, secrets.JiraEmail, secrets.JiraToken),
		Confluence: confluence.NewClient(confluenceBase, secrets.ConfluenceEmail, secrets.ConfluenceToken),
		LLM:        llm.NewClient(secrets.LLMBaseURL, secrets.LLMAPIKey, secrets.LLMModel),
		Logger:     logger,
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	result, err := reviewer.Run(ctx, agent.Request{
		Project:   refProject,
		IID:       refIID,
		JiraKey:   *jiraKey,
		SDSPageID: firstNonEmpty(confluence.ResolvePageID(*sds), strings.TrimSpace(*sdsPage)),
		Apply:     *apply,
	})
	if err != nil {
		return err
	}

	if *jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(result)
	}
	printResult(result, *apply)
	return nil
}

func loadEnvFile(envFile, root string) error {
	candidates := []string{envFile}
	if root != "" && envFile != "" && !filepath.IsAbs(envFile) {
		candidates = append(candidates, filepath.Join(root, envFile))
	}
	var loaded bool
	for _, path := range candidates {
		if _, err := os.Stat(path); err != nil {
			continue
		}
		if err := godotenv.Overload(path); err != nil {
			return fmt.Errorf("load env file %s: %w", path, err)
		}
		loaded = true
		break
	}
	if !loaded && envFile != ".env" {
		return fmt.Errorf("env file not found: %s", envFile)
	}
	return nil
}

func resolveTarget(mrURL, project string, iid int) (string, int, string, error) {
	if strings.TrimSpace(mrURL) != "" {
		ref, err := gl.ParseMRRef(mrURL)
		if err != nil {
			return "", 0, "", err
		}
		return ref.Project, ref.IID, ref.Host, nil
	}
	if project == "" || iid <= 0 {
		return "", 0, "", fmt.Errorf("provide --mr URL or both --project and --iid")
	}
	return project, iid, "", nil
}

func printResult(result *agent.Result, apply bool) {
	mode := "dry-run"
	if apply {
		mode = "apply"
	}
	fmt.Printf("Review ID: %s\n", result.ReviewID)
	fmt.Printf("Mode:      %s\n", mode)
	fmt.Printf("MR:        %s!%d\n", result.Project, result.IID)
	fmt.Printf("Head SHA:  %s\n", result.HeadSHA)
	fmt.Printf("Jira:      %s\n", empty(result.JiraKey))
	fmt.Printf("SDS:       %s\n", empty(result.SDSTitle))
	fmt.Printf("Decision:  %s\n", result.Decision)
	fmt.Printf("Findings:  %d\n", len(result.Analysis.Findings))
	fmt.Printf("Comments:  %d posted\n", result.Posted.InlineComments)
	if len(result.GateFailures) > 0 {
		fmt.Printf("\nGate failures:\n")
		for _, f := range result.GateFailures {
			fmt.Printf("- %s\n", f)
		}
	}
	if result.Final.SummaryMarkdown != "" {
		fmt.Printf("\n%s\n", result.Final.SummaryMarkdown)
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func empty(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func printUsage() {
	rootHint := "config/reviewer.yaml"
	if wd, err := os.Getwd(); err == nil {
		rootHint = filepath.Join(wd, "config", "reviewer.yaml")
	}
	fmt.Fprintf(os.Stdout, `Backend Go Autonomous Code Reviewer

Usage:
  reviewer review --mr <gitlab-mr-url> [--apply]
  reviewer review --project <path> --iid <n> [--apply]

Flags:
  --mr         GitLab merge request URL
  --project    GitLab project path
  --iid        Merge request IID
  --jira       Explicit Jira issue key
  --sds        Confluence SDS URL or page ID
  --sds-page   Explicit Confluence page ID
  --apply      Post inline comments and submit the decision
  --json       Print machine-readable output
  --root       Workspace root containing %s
  --env        Env file (default .env)
  --timeout    Overall timeout (default 15m)

Without --apply the reviewer runs in dry-run mode and does not write to GitLab.
`, rootHint)
}
