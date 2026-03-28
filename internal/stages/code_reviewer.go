package stages

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tsurai/agentic-framework/internal/agents"
	"github.com/tsurai/agentic-framework/internal/config"
	"github.com/tsurai/agentic-framework/internal/plan"
)

const codeReviewerSystem = `You are a senior software engineer conducting a thorough code review.

For each file, evaluate:
- Correctness: does the logic match the stated requirements?
- Security: injection, improper error handling, secrets in code, etc.
- Performance: obvious inefficiencies, unnecessary allocations.
- Maintainability: naming, structure, missing error handling.
- Idiomatic style: follows conventions of the language.

Structure your review as markdown:
## Summary
<overall assessment>

## Issues
For each issue:
### [CRITICAL|MAJOR|MINOR] <short title>
File: <path>:<line-estimate>
<description and suggested fix>

## Verdict
PASS   – no critical or major issues
FAIL   – one or more critical or major issues found`

type CodeReviewer struct {
	agent *agents.Agent
	cfg   *config.Config
}

func NewCodeReviewer(cfg *config.Config) *CodeReviewer {
	return &CodeReviewer{
		cfg: cfg,
		agent: agents.New(agents.Config{
			Name:     "code-reviewer",
			Model:    cfg.Models.Reviewer.Model,
			Provider: agents.Provider(cfg.Models.Reviewer.Provider),
			BaseURL:  cfg.Models.Reviewer.BaseURL,
			APIKey:   cfg.Models.Reviewer.APIKey,
			System:   codeReviewerSystem,
		}),
	}
}

func (cr *CodeReviewer) Review(ctx context.Context, p *plan.Plan, taskDesc string) (reviewText string, passed bool, err error) {
	logStage("REVIEW-CODE", "Collecting generated files for review...")

	allFiles, err := cr.collectFiles(p)
	if err != nil {
		return "", false, fmt.Errorf("code reviewer: %w", err)
	}
	if len(allFiles) == 0 {
		return "No files were generated.", true, nil
	}

	logStage("REVIEW-CODE", "Reviewing %d file(s) with %s...", len(allFiles), cr.agent.Model())

	prompt := cr.buildPrompt(taskDesc, allFiles)
	reviewText, err = cr.agent.Complete(ctx, prompt)
	if err != nil {
		return "", false, fmt.Errorf("code reviewer: %w", err)
	}

	passed = isPassVerdict(reviewText)
	if passed {
		logStage("REVIEW-CODE", "Code review PASSED")
	} else {
		logStage("REVIEW-CODE", "Code review FAILED — see review output for details")
	}

	return reviewText, passed, nil
}

func (cr *CodeReviewer) collectFiles(p *plan.Plan) (map[string]string, error) {
	result := make(map[string]string)
	seen := make(map[string]bool)
	for _, task := range p.Tasks {
		for _, f := range task.Files {
			if seen[f] {
				continue
			}
			seen[f] = true
			full := filepath.Join(cr.cfg.Pipeline.OutputDir, f)
			data, err := os.ReadFile(full)
			if err != nil {
				if os.IsNotExist(err) {
					continue
				}
				return nil, err
			}
			result[f] = string(data)
		}
	}
	return result, nil
}

func (cr *CodeReviewer) buildPrompt(taskDesc string, files map[string]string) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "## Original requirement\n%s\n\n", taskDesc)
	fmt.Fprintf(&sb, "## Generated code (%d files)\n\n", len(files))
	for path, content := range files {
		fmt.Fprintf(&sb, "### %s\n```\n%s\n```\n\n", path, content)
	}
	return sb.String()
}

func isPassVerdict(review string) bool {
	upper := strings.ToUpper(review)
	lines := strings.Split(upper, "\n")
	for i, line := range lines {
		if strings.Contains(line, "VERDICT") {
			for _, next := range lines[i+1:] {
				next = strings.TrimSpace(next)
				if next == "" {
					continue
				}
				return strings.HasPrefix(next, "PASS")
			}
		}
	}
	return !strings.Contains(upper, "FAIL")
}

func logStage(stage, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	fmt.Printf("[%-12s] %s\n", stage, msg)
}
