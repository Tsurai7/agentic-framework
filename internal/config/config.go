package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/viper"
)

type RoleConfig struct {
	Model    string `mapstructure:"model"`
	Provider string `mapstructure:"provider"`
	BaseURL  string `mapstructure:"base_url"`
	APIKey   string `mapstructure:"api_key"`
}

type Models struct {
	Planner  RoleConfig `mapstructure:"planner"`
	Coder    RoleConfig `mapstructure:"coder"`
	Reviewer RoleConfig `mapstructure:"reviewer"`
}

type Pipeline struct {
	MaxCoderWorkers int    `mapstructure:"max_coder_workers"`
	OutputDir       string `mapstructure:"output_dir"`
	MaxReviewIter   int    `mapstructure:"max_review_iterations"`
}

type Project struct {
	Language    string `mapstructure:"language"`
	Framework   string `mapstructure:"framework"`
	Description string `mapstructure:"description"`
}

type Output struct {
	Verbose  bool `mapstructure:"verbose"`
	SavePlan bool `mapstructure:"save_plan"`
}

type Config struct {
	Models   Models   `mapstructure:"models"`
	Pipeline Pipeline `mapstructure:"pipeline"`
	Project  Project  `mapstructure:"project"`
	Output   Output   `mapstructure:"output"`
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("models.planner.model", "claude-opus-4-6")
	v.SetDefault("models.planner.provider", "anthropic")
	v.SetDefault("models.coder.model", "claude-haiku-4-5-20251001")
	v.SetDefault("models.coder.provider", "anthropic")
	v.SetDefault("models.reviewer.model", "claude-sonnet-4-6")
	v.SetDefault("models.reviewer.provider", "anthropic")
	v.SetDefault("pipeline.max_coder_workers", 4)
	v.SetDefault("pipeline.output_dir", ".")
	v.SetDefault("pipeline.max_review_iterations", 3)
	v.SetDefault("project.language", "go")
	v.SetDefault("output.verbose", true)
	v.SetDefault("output.save_plan", true)
}

// Load reads configuration from path if non-empty (explicit), otherwise
// searches for config.yaml in the current directory and then in
// ~/.config/agentic/. Falls back to built-in defaults when no file is found.
func Load(path string) (*Config, error) {
	v := viper.New()
	setDefaults(v)

	if path != "" {
		v.SetConfigFile(path)
		if err := v.ReadInConfig(); err != nil {
			return nil, fmt.Errorf("reading config %q: %w", path, err)
		}
	} else {
		v.SetConfigName("config")
		v.SetConfigType("yaml")
		v.AddConfigPath(".")
		if home, err := os.UserHomeDir(); err == nil {
			v.AddConfigPath(filepath.Join(home, ".config", "agentic"))
		}
		if err := v.ReadInConfig(); err != nil {
			var notFound viper.ConfigFileNotFoundError
			if !errors.As(err, &notFound) {
				return nil, fmt.Errorf("reading config: %w", err)
			}
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}
	return &cfg, nil
}
