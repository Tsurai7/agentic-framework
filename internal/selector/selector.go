package selector

import (
	"errors"
	"fmt"

	"github.com/charmbracelet/huh"
	"github.com/tsurai/agentic-framework/internal/config"
	"github.com/tsurai/agentic-framework/internal/cursor"
)

type modelPreset struct {
	label   string
	model   string
	baseURL string
}

var presets = map[string][]modelPreset{
	"anthropic": {
		{"claude-opus-4-6      (smartest, most expensive)", "claude-opus-4-6", ""},
		{"claude-sonnet-4-6    (balanced)", "claude-sonnet-4-6", ""},
		{"claude-haiku-4-5     (fastest, cheapest)", "claude-haiku-4-5-20251001", ""},
	},
	"cursor": func() []modelPreset {
		ps := make([]modelPreset, len(cursor.Models))
		for i, m := range cursor.Models {
			ps[i] = modelPreset{m, m, cursor.DefaultBaseURL()}
		}
		return ps
	}(),
	"openai": {
		{"gpt-4o        (best quality)", "gpt-4o", ""},
		{"gpt-4o-mini   (fast, cheap)", "gpt-4o-mini", ""},
		{"o3-mini       (reasoning)", "o3-mini", ""},
	},
	"ollama": {
		{"qwen2.5-coder:32b   (best local quality)", "qwen2.5-coder:32b", "http://localhost:11434/v1"},
		{"qwen2.5-coder:14b   (balanced local)", "qwen2.5-coder:14b", "http://localhost:11434/v1"},
		{"qwen2.5-coder:7b    (fast local)", "qwen2.5-coder:7b", "http://localhost:11434/v1"},
		{"deepseek-coder-v2:16b", "deepseek-coder-v2:16b", "http://localhost:11434/v1"},
	},
}

var providers = []string{"anthropic", "cursor", "openai", "ollama"}

var roleDescriptions = map[string]string{
	"Planner":  "creates the implementation plan — use your smartest model",
	"Coder":    "implements tasks in parallel — use a fast, cheap model",
	"Reviewer": "reviews generated code — balanced quality/cost",
}

func Run(cfg *config.Config) error {
	fmt.Println("Configure models for this run. Press Ctrl+C to cancel.")
	fmt.Println()

	roles := []struct {
		name string
		role *config.RoleConfig
	}{
		{"Planner", &cfg.Models.Planner},
		{"Coder", &cfg.Models.Coder},
		{"Reviewer", &cfg.Models.Reviewer},
	}

	for _, r := range roles {
		if err := pickRole(r.name, r.role); err != nil {
			if errors.Is(err, huh.ErrUserAborted) {
				return fmt.Errorf("cancelled")
			}
			return err
		}
	}
	return nil
}

func pickRole(name string, rc *config.RoleConfig) error {
	fmt.Printf("--- %s  (%s)\n", name, roleDescriptions[name])

	provider := rc.Provider
	if provider == "" {
		provider = "anthropic"
	}

	providerForm := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Provider").
				Options(huh.NewOptions(providers...)...).
				Value(&provider),
		),
	).WithShowHelp(false)

	if err := providerForm.Run(); err != nil {
		return err
	}

	ps, ok := presets[provider]
	if !ok || len(ps) == 0 {
		return pickCustomModel(name, provider, rc)
	}

	options := make([]huh.Option[string], len(ps)+1)
	for i, p := range ps {
		options[i] = huh.NewOption(p.label, p.model)
	}
	options[len(ps)] = huh.NewOption("custom (enter manually)", "__custom__")

	currentModel := rc.Model
	modelForm := huh.NewForm(
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Model").
				Options(options...).
				Value(&currentModel),
		),
	).WithShowHelp(false)

	if err := modelForm.Run(); err != nil {
		return err
	}

	if currentModel == "__custom__" {
		return pickCustomModel(name, provider, rc)
	}

	rc.Provider = provider
	rc.Model = currentModel

	for _, p := range ps {
		if p.model == currentModel && p.baseURL != "" {
			rc.BaseURL = p.baseURL
			break
		}
	}

	fmt.Println()
	return nil
}

func pickCustomModel(name, provider string, rc *config.RoleConfig) error {
	model := rc.Model
	baseURL := rc.BaseURL

	fields := []huh.Field{
		huh.NewInput().
			Title(fmt.Sprintf("%s — model name", name)).
			Placeholder("e.g. my-model-name").
			Value(&model),
	}

	if provider == "openai" || provider == "ollama" || provider == "cursor" {
		fields = append(fields,
			huh.NewInput().
				Title("Base URL").
				Placeholder("e.g. http://localhost:11434/v1").
				Value(&baseURL),
		)
	}

	form := huh.NewForm(huh.NewGroup(fields...)).WithShowHelp(false)
	if err := form.Run(); err != nil {
		return err
	}

	rc.Provider = provider
	rc.Model = model
	if baseURL != "" {
		rc.BaseURL = baseURL
	}

	fmt.Println()
	return nil
}
