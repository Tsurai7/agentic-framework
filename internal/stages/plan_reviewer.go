package stages

import (
	"context"
	"fmt"
	"strings"

	"github.com/tsurai/agentic-framework/internal/agents"
	"github.com/tsurai/agentic-framework/internal/config"
	"github.com/tsurai/agentic-framework/internal/plan"
)

const planReviewerSystem = `You are a senior software architect reviewing an implementation plan.

Evaluate the plan for:
1. Completeness – are all necessary files and steps covered?
2. Correctness   – are dependencies accurate? no circular deps?
3. Parallelism   – are tasks split to maximise concurrency?
4. File safety   – do concurrent tasks avoid writing the same file?
5. Clarity       – are descriptions detailed enough for a junior engineer?

If the plan is acceptable, respond EXACTLY with:
APPROVED
<the original plan markdown, unchanged>

If changes are needed, respond EXACTLY with:
REVISED
<the corrected plan markdown>

Do not add any other text outside those two sections.
The plan markdown MUST keep the ` + "```json tasks```" + ` block with the same schema.`

type PlanReviewer struct {
	agent   *agents.Agent
	maxIter int
}

func NewPlanReviewer(cfg *config.Config) *PlanReviewer {
	return &PlanReviewer{
		maxIter: cfg.Pipeline.MaxReviewIter,
		agent: agents.New(agents.Config{
			Name:     "plan-reviewer",
			Model:    cfg.Models.Planner.Model,
			Provider: agents.Provider(cfg.Models.Planner.Provider),
			BaseURL:  cfg.Models.Planner.BaseURL,
			APIKey:   cfg.Models.Planner.APIKey,
			System:   planReviewerSystem,
		}),
	}
}

func (r *PlanReviewer) Review(ctx context.Context, p *plan.Plan) (*plan.Plan, error) {
	current := p

	for i := 1; i <= r.maxIter; i++ {
		logStage("REVIEW", "Plan review iteration %d/%d with %s...", i, r.maxIter, r.agent.Model())

		response, err := r.agent.Complete(ctx, current.Raw)
		if err != nil {
			return nil, fmt.Errorf("plan reviewer: %w", err)
		}

		verdict, body, err := parseReviewResponse(response)
		if err != nil {
			return nil, fmt.Errorf("plan reviewer: iteration %d: %w", i, err)
		}

		switch verdict {
		case "APPROVED":
			logStage("REVIEW", "Plan approved on iteration %d", i)
			approved, parseErr := plan.Parse(body)
			if parseErr != nil {
				logStage("REVIEW", "Warning: approved body failed to parse (%v), keeping previous plan", parseErr)
				return current, nil
			}
			return approved, nil

		case "REVISED":
			logStage("REVIEW", "Plan revised, re-parsing...")
			revised, parseErr := plan.Parse(body)
			if parseErr != nil {
				return nil, fmt.Errorf("plan reviewer: revised plan is invalid: %w", parseErr)
			}
			current = revised

		default:
			return nil, fmt.Errorf("plan reviewer: unexpected verdict %q", verdict)
		}
	}

	logStage("REVIEW", "Max iterations reached, proceeding with last revision")
	return current, nil
}

func parseReviewResponse(response string) (verdict, body string, err error) {
	response = strings.TrimSpace(response)
	for _, v := range []string{"APPROVED", "REVISED"} {
		if strings.HasPrefix(response, v) {
			rest := strings.TrimPrefix(response, v)
			rest = strings.TrimLeft(rest, "\n\r")
			return v, rest, nil
		}
	}
	return "", "", fmt.Errorf("response must start with APPROVED or REVISED, got: %.80q", response)
}
