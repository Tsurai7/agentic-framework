package stages

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/tsurai/agentic-framework/internal/agents"
	"github.com/tsurai/agentic-framework/internal/config"
	"github.com/tsurai/agentic-framework/internal/plan"
	"github.com/tsurai/agentic-framework/internal/scheduler"
)

const coderSystem = `You are an expert software engineer. Implement the task exactly as described.

Output ONLY the contents of the files you need to create or modify, using this
exact format for each file:

<file path="relative/path/to/file.go">
// full file contents here
</file>

Rules:
- Output complete, compilable code — no placeholders, no TODOs.
- Follow idiomatic conventions for the language.
- If you modify an existing file, output the complete new version.
- Do not write anything outside <file> blocks.`

type Implementer struct {
	cfg       *config.Config
	scheduler *scheduler.Scheduler
	mu        sync.RWMutex
	fileStore map[string]string
}

func NewImplementer(cfg *config.Config) *Implementer {
	return &Implementer{
		cfg:       cfg,
		scheduler: scheduler.New(cfg.Pipeline.MaxCoderWorkers),
		fileStore: make(map[string]string),
	}
}

func (im *Implementer) Run(ctx context.Context, p *plan.Plan, taskDescription string) error {
	logStage("IMPLEMENT", "Starting implementation (%d tasks, %d workers)",
		len(p.Tasks), im.cfg.Pipeline.MaxCoderWorkers)

	return im.scheduler.Run(ctx, p, func(ctx context.Context, task *plan.Task) error {
		return im.executeTask(ctx, task, p, taskDescription)
	})
}

func (im *Implementer) executeTask(ctx context.Context, task *plan.Task, p *plan.Plan, taskDesc string) error {
	logStage("IMPLEMENT", "[%s] starting: %s", task.ID, task.Title)

	coderAgent := agents.New(agents.Config{
		Name:     fmt.Sprintf("coder/%s", task.ID),
		Model:    im.cfg.Models.Coder.Model,
		Provider: agents.Provider(im.cfg.Models.Coder.Provider),
		BaseURL:  im.cfg.Models.Coder.BaseURL,
		APIKey:   im.cfg.Models.Coder.APIKey,
		System:   coderSystem,
	})

	prompt := im.buildCoderPrompt(task, p, taskDesc)
	response, err := coderAgent.Complete(ctx, prompt)
	if err != nil {
		return err
	}

	files, err := parseFileBlocks(response)
	if err != nil {
		return fmt.Errorf("parsing coder output: %w", err)
	}
	if len(files) == 0 {
		return fmt.Errorf("coder produced no <file> blocks for task %q", task.ID)
	}

	for relPath, content := range files {
		if err := writeFile(im.cfg.Pipeline.OutputDir, relPath, content); err != nil {
			return err
		}
		im.mu.Lock()
		im.fileStore[relPath] = content
		im.mu.Unlock()
		logStage("IMPLEMENT", "[%s] wrote %s", task.ID, relPath)
	}

	logStage("IMPLEMENT", "[%s] done (%d files)", task.ID, len(files))
	return nil
}

func (im *Implementer) buildCoderPrompt(task *plan.Task, p *plan.Plan, taskDesc string) string {
	var sb strings.Builder

	fmt.Fprintf(&sb, "Project goal: %s\n\n", taskDesc)

	if im.cfg.Project.Language != "" {
		fmt.Fprintf(&sb, "Language: %s\n", im.cfg.Project.Language)
	}
	if im.cfg.Project.Framework != "" {
		fmt.Fprintf(&sb, "Framework: %s\n", im.cfg.Project.Framework)
	}
	sb.WriteString("\n")

	depContext := im.buildDepContext(task, p)
	if depContext != "" {
		sb.WriteString("## Already-implemented files (your dependencies)\n\n")
		sb.WriteString(depContext)
		sb.WriteString("\n")
	}

	fmt.Fprintf(&sb, "## Your task: %s\n\n", task.Title)
	sb.WriteString(task.Description)
	sb.WriteString("\n\n")

	if len(task.Files) > 0 {
		sb.WriteString("Files to create/modify:\n")
		for _, f := range task.Files {
			fmt.Fprintf(&sb, "  - %s\n", f)
		}
	}

	return sb.String()
}

func (im *Implementer) buildDepContext(task *plan.Task, p *plan.Plan) string {
	seen := make(map[string]bool)
	var sb strings.Builder

	var gatherDep func(id string)
	gatherDep = func(id string) {
		dep := p.TaskByID(id)
		if dep == nil {
			return
		}
		for _, subDep := range dep.Dependencies {
			gatherDep(subDep)
		}
		for _, f := range dep.Files {
			if seen[f] {
				continue
			}
			seen[f] = true

			im.mu.RLock()
			content, ok := im.fileStore[f]
			im.mu.RUnlock()

			if ok {
				fmt.Fprintf(&sb, "### %s\n```\n%s\n```\n\n", f, content)
			}
		}
	}

	for _, depID := range task.Dependencies {
		gatherDep(depID)
	}
	return sb.String()
}

func parseFileBlocks(response string) (map[string]string, error) {
	re := regexp.MustCompile(`(?s)<file\s+path="([^"]+)">\s*(.*?)\s*</file>`)
	matches := re.FindAllStringSubmatch(response, -1)
	if len(matches) == 0 {
		return nil, nil
	}
	files := make(map[string]string, len(matches))
	for _, m := range matches {
		files[strings.TrimSpace(m[1])] = m[2]
	}
	return files, nil
}

func writeFile(outputDir, relPath, content string) error {
	full := filepath.Join(outputDir, relPath)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return fmt.Errorf("creating directory for %s: %w", relPath, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", relPath, err)
	}
	return nil
}
