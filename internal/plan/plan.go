package plan

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

type TaskStatus int

const (
	StatusPending TaskStatus = iota
	StatusRunning
	StatusDone
	StatusFailed
)

func (s TaskStatus) String() string {
	switch s {
	case StatusPending:
		return "pending"
	case StatusRunning:
		return "running"
	case StatusDone:
		return "done"
	case StatusFailed:
		return "failed"
	default:
		return "unknown"
	}
}

type Task struct {
	ID           string     `json:"id"`
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	Files        []string   `json:"files"`
	Dependencies []string   `json:"dependencies"`
	Status       TaskStatus `json:"-"`
	Err          error      `json:"-"`
}

type Plan struct {
	Title       string
	Description string
	Raw         string
	Tasks       []*Task
}

func Parse(markdown string) (*Plan, error) {
	p := &Plan{Raw: markdown}

	if m := regexp.MustCompile(`(?m)^#\s+(.+)$`).FindStringSubmatch(markdown); len(m) > 1 {
		p.Title = strings.TrimSpace(m[1])
	}

	lines := strings.Split(markdown, "\n")
	inHeader := false
	var descLines []string
	for _, line := range lines {
		if strings.HasPrefix(line, "# ") {
			inHeader = true
			continue
		}
		if inHeader {
			if strings.HasPrefix(line, "#") {
				break
			}
			trimmed := strings.TrimSpace(line)
			if trimmed != "" {
				descLines = append(descLines, trimmed)
			} else if len(descLines) > 0 {
				break
			}
		}
	}
	p.Description = strings.Join(descLines, " ")

	re := regexp.MustCompile("(?s)```json tasks\\s*\n(.+?)\n```")
	m := re.FindStringSubmatch(markdown)
	if len(m) < 2 {
		return nil, fmt.Errorf("plan is missing a ```json tasks``` block")
	}

	if err := json.Unmarshal([]byte(m[1]), &p.Tasks); err != nil {
		return nil, fmt.Errorf("parsing tasks JSON: %w", err)
	}

	if err := p.validate(); err != nil {
		return nil, err
	}

	return p, nil
}

func (p *Plan) validate() error {
	ids := make(map[string]bool, len(p.Tasks))
	for _, t := range p.Tasks {
		if t.ID == "" {
			return fmt.Errorf("task %q is missing an id", t.Title)
		}
		if ids[t.ID] {
			return fmt.Errorf("duplicate task id %q", t.ID)
		}
		ids[t.ID] = true
	}
	for _, t := range p.Tasks {
		for _, dep := range t.Dependencies {
			if !ids[dep] {
				return fmt.Errorf("task %q depends on unknown task %q", t.ID, dep)
			}
		}
	}
	return nil
}

func (p *Plan) TaskByID(id string) *Task {
	for _, t := range p.Tasks {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func (p *Plan) Summary() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Plan: %s (%d tasks)\n", p.Title, len(p.Tasks))
	for _, t := range p.Tasks {
		deps := "none"
		if len(t.Dependencies) > 0 {
			deps = strings.Join(t.Dependencies, ", ")
		}
		fmt.Fprintf(&sb, "  [%s] %s (deps: %s, files: %s)\n",
			t.ID, t.Title, deps, strings.Join(t.Files, ", "))
	}
	return sb.String()
}
