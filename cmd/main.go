package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/tsurai/agentic-framework/internal/config"
	"github.com/tsurai/agentic-framework/internal/pipeline"
	"github.com/tsurai/agentic-framework/internal/selector"
)

var version = "dev"

func main() {
	var (
		configPath  = flag.String("config", "", "path to config file (default: auto-discover config.yaml)")
		outputDir   = flag.String("output", "", "override pipeline.output_dir")
		verbose     = flag.Bool("verbose", false, "override output.verbose")
		skipReview  = flag.Bool("skip-review", false, "skip the code review stage")
		interactive = flag.Bool("i", false, "interactively select models for each role before running")
		showVersion = flag.Bool("version", false, "print version and exit")
	)
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `Usage: agentic [flags] <task description>

Stages:
  1. Planner      generates an implementation plan  -> ./plans/<date>-<slug>/plan.md
  2. Plan Review  reviews and refines the plan
  3. Implement    runs parallel coder agents to write all files
  4. Code Review  reviews generated code            -> ./plans/<date>-<slug>/review.md

Config is searched in order: -config flag, ./config.yaml, ~/.config/agentic/config.yaml, defaults.

Flags:
`)
		flag.PrintDefaults()
		fmt.Fprintf(os.Stderr, `
Examples:
  agentic "Build a REST API for user management in Go"
  agentic -i "Add JWT auth middleware"
  agentic -config ~/myconfig.yaml -output ./generated "Implement rate limiter"
  agentic -skip-review "Create a CLI tool that converts JSON to YAML"
`)
	}
	flag.Parse()

	if *showVersion {
		fmt.Println("agentic", version)
		return
	}

	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "error: task description is required")
		flag.Usage()
		os.Exit(1)
	}

	taskDescription := strings.Join(flag.Args(), " ")

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if *outputDir != "" {
		cfg.Pipeline.OutputDir = *outputDir
	}
	if *verbose {
		cfg.Output.Verbose = true
	}

	if *interactive {
		if err := selector.Run(cfg); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
	}

	fmt.Printf("agentic %s\n\n", version)
	printConfig(cfg, *skipReview)

	pipe := pipeline.New(cfg)
	if *skipReview {
		pipe.SetSkipCodeReview(true)
	}

	ctx := context.Background()
	result, err := pipe.Run(ctx, taskDescription)
	if err != nil {
		fmt.Fprintf(os.Stderr, "\nerror: %v\n", err)
		os.Exit(1)
	}

	if result.ReviewText != "" && cfg.Output.Verbose {
		fmt.Println("\n── Code Review Output ───────────────────────────────────────────")
		fmt.Println(result.ReviewText)
	}

	fmt.Printf("Plan and review saved to: %s\n", result.PlanDir)

	if !result.Passed {
		fmt.Fprintln(os.Stderr, "\nwarning: code review found issues — see review output above")
		os.Exit(2)
	}
}

func printConfig(cfg *config.Config, skipReview bool) {
	printRole := func(name string, r config.RoleConfig) {
		extra := ""
		if r.BaseURL != "" {
			extra = fmt.Sprintf("  base: %s", r.BaseURL)
		}
		fmt.Printf("  %-8s  %s (%s)%s\n", name, r.Model, r.Provider, extra)
	}

	fmt.Println("Configuration:")
	printRole("planner", cfg.Models.Planner)
	printRole("coder", cfg.Models.Coder)
	printRole("reviewer", cfg.Models.Reviewer)
	fmt.Printf("  workers   %d\n", cfg.Pipeline.MaxCoderWorkers)
	fmt.Printf("  output    %s\n", cfg.Pipeline.OutputDir)
	if skipReview {
		fmt.Printf("  review    skipped\n")
	}
	fmt.Println()
}
