package pipeline

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/tsurai/agentic-framework/internal/config"
	"github.com/tsurai/agentic-framework/internal/plan"
	"github.com/tsurai/agentic-framework/internal/stages"
)

type Result struct {
	Plan       *plan.Plan
	PlanDir    string
	ReviewText string
	Passed     bool
	Duration   time.Duration
}

type Pipeline struct {
	cfg            *config.Config
	planner        *stages.Planner
	planReviewer   *stages.PlanReviewer
	implementer    *stages.Implementer
	codeReviewer   *stages.CodeReviewer
	skipCodeReview bool
}

func (p *Pipeline) SetSkipCodeReview(skip bool) { p.skipCodeReview = skip }

func New(cfg *config.Config) *Pipeline {
	return &Pipeline{
		cfg:          cfg,
		planner:      stages.NewPlanner(cfg),
		planReviewer: stages.NewPlanReviewer(cfg),
		implementer:  stages.NewImplementer(cfg),
		codeReviewer: stages.NewCodeReviewer(cfg),
	}
}

func (p *Pipeline) Run(ctx context.Context, taskDescription string) (*Result, error) {
	start := time.Now()

	fmt.Printf("\n╔══════════════════════════════════════════════════════════════╗\n")
	fmt.Printf("║            agentic-framework pipeline starting               ║\n")
	fmt.Printf("╚══════════════════════════════════════════════════════════════╝\n\n")

	fmt.Println("── Stage 1/4: Planning ──────────────────────────────────────────")
	generatedPlan, err := p.planner.Run(ctx, taskDescription)
	if err != nil {
		return nil, fmt.Errorf("planning stage: %w", err)
	}
	if p.cfg.Output.Verbose {
		fmt.Print(generatedPlan.Summary())
	}

	fmt.Println("\n── Stage 2/4: Plan Review ───────────────────────────────────────")
	reviewedPlan, err := p.planReviewer.Review(ctx, generatedPlan)
	if err != nil {
		return nil, fmt.Errorf("plan review stage: %w", err)
	}

	planDir := planDirPath(p.cfg.Pipeline.OutputDir, taskDescription)
	if p.cfg.Output.SavePlan {
		if err := savePlan(planDir, reviewedPlan); err != nil {
			fmt.Printf("[PIPELINE    ] Warning: could not save plan: %v\n", err)
		} else {
			fmt.Printf("[PIPELINE    ] Plan saved to %s\n", filepath.Join(planDir, "plan.md"))
		}
	}
	if p.cfg.Output.Verbose {
		fmt.Print(reviewedPlan.Summary())
	}

	fmt.Println("\n── Stage 3/4: Implementation ────────────────────────────────────")
	if err := p.implementer.Run(ctx, reviewedPlan, taskDescription); err != nil {
		return nil, fmt.Errorf("implementation stage: %w", err)
	}

	fmt.Println("\n── Stage 4/4: Code Review ───────────────────────────────────────")
	var reviewText string
	passed := true
	if !p.skipCodeReview {
		reviewText, passed, err = p.codeReviewer.Review(ctx, reviewedPlan, taskDescription)
		if err != nil {
			return nil, fmt.Errorf("code review stage: %w", err)
		}
		if reviewText != "" && p.cfg.Output.SavePlan {
			saveReview(planDir, reviewText)
		}
	} else {
		fmt.Println("[REVIEW-CODE ] Skipped.")
	}

	duration := time.Since(start)

	fmt.Printf("\n╔══════════════════════════════════════════════════════════════╗\n")
	if passed {
		fmt.Printf("║  Pipeline completed successfully in %-25s  ║\n", duration.Round(time.Second))
	} else {
		fmt.Printf("║  Pipeline completed with review issues (%s)  ║\n", duration.Round(time.Second))
	}
	fmt.Printf("╚══════════════════════════════════════════════════════════════╝\n\n")

	return &Result{
		Plan:       reviewedPlan,
		PlanDir:    planDir,
		ReviewText: reviewText,
		Passed:     passed,
		Duration:   duration,
	}, nil
}

func planDirPath(outputDir, taskDesc string) string {
	date := time.Now().Format("2006-01-02")
	slug := taskSlug(taskDesc)
	return filepath.Join(outputDir, "plans", date+"-"+slug)
}

func taskSlug(desc string) string {
	re := regexp.MustCompile(`[^a-z0-9]+`)
	words := strings.Fields(strings.ToLower(desc))
	if len(words) > 6 {
		words = words[:6]
	}
	var parts []string
	for _, w := range words {
		if s := re.ReplaceAllString(w, ""); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "-")
}

func savePlan(dir string, pl *plan.Plan) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "plan.md"), []byte(pl.Raw), 0o644)
}

func saveReview(dir, reviewText string) {
	_ = os.WriteFile(filepath.Join(dir, "review.md"), []byte(reviewText), 0o644)
}
