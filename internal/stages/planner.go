package stages

import (
	"context"
	"fmt"

	"github.com/tsurai/agentic-framework/internal/agents"
	"github.com/tsurai/agentic-framework/internal/config"
	"github.com/tsurai/agentic-framework/internal/plan"
)

const plannerSystem = `You are a senior software architect. Given a feature request you produce a
detailed, structured implementation plan in markdown.

Your output MUST contain a fenced code block tagged "json tasks" with the full
task list. Every other part of the document is free-form narrative.

Task JSON schema (array of objects):
  id           – unique kebab-case identifier
  title        – short human-readable title
  description  – detailed instructions the implementing engineer will follow
  files        – list of file paths this task creates or modifies (relative to project root)
  dependencies – list of task IDs that MUST complete before this task starts

Rules:
- Maximise parallelism: only add a dependency when a task truly requires another's output.
- Each task should touch a cohesive set of files (e.g. one package, one layer).
- File paths must be relative and must not overlap between concurrent tasks.
- Descriptions must be self-contained: the coder will not see other tasks.
- Do NOT add tasks for writing tests unless explicitly asked.

Example output structure:

# Plan: <title>

<one-paragraph overview>

## Tasks

` + "```json tasks" + `
[
  {
    "id": "setup-module",
    "title": "Initialise Go module and project structure",
    "description": "Create go.mod with module path ...",
    "files": ["go.mod"],
    "dependencies": []
  },
  {
    "id": "db-schema",
    "title": "Database schema",
    "description": "Create internal/db/schema.go ...",
    "files": ["internal/db/schema.go"],
    "dependencies": ["setup-module"]
  }
]
` + "```" + `

## Notes

<any extra context>`

type Planner struct {
	agent *agents.Agent
	cfg   *config.Config
}

func NewPlanner(cfg *config.Config) *Planner {
	return &Planner{
		cfg: cfg,
		agent: agents.New(agents.Config{
			Name:     "planner",
			Model:    cfg.Models.Planner.Model,
			Provider: agents.Provider(cfg.Models.Planner.Provider),
			BaseURL:  cfg.Models.Planner.BaseURL,
			APIKey:   cfg.Models.Planner.APIKey,
			System:   plannerSystem,
		}),
	}
}

func (p *Planner) Run(ctx context.Context, taskDescription string) (*plan.Plan, error) {
	prompt := p.buildPrompt(taskDescription)

	logStage("PLAN", "Generating plan with %s...", p.agent.Model())
	raw, err := p.agent.Complete(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("planner: %w", err)
	}

	parsed, err := plan.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("planner: invalid plan output: %w\n\nRaw output:\n%s", err, raw)
	}

	logStage("PLAN", "Generated plan with %d tasks", len(parsed.Tasks))
	return parsed, nil
}

func (p *Planner) buildPrompt(taskDescription string) string {
	lang := p.cfg.Project.Language
	if lang == "" {
		lang = "Go"
	}
	framework := ""
	if p.cfg.Project.Framework != "" {
		framework = fmt.Sprintf("\nFramework/libraries: %s", p.cfg.Project.Framework)
	}
	extra := ""
	if p.cfg.Project.Description != "" {
		extra = fmt.Sprintf("\nProject context: %s", p.cfg.Project.Description)
	}

	return fmt.Sprintf(`Language: %s%s%s

Task:
%s`, lang, framework, extra, taskDescription)
}
