package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/fchimpan/gomod-age/internal/checker"
	"github.com/fchimpan/gomod-age/internal/config"
	"github.com/fchimpan/gomod-age/internal/diff"
	"github.com/fchimpan/gomod-age/internal/proxy"
	"github.com/fchimpan/gomod-age/internal/reporter"
	"github.com/fchimpan/gomod-age/internal/resolver"
)

const (
	exitOK        = 0
	exitViolation = 1
	exitError     = 2
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("gomod-age", flag.ContinueOnError)

	var (
		minAgeStr       string
		includeIndirect bool
		ignoreStr       string
		format          string
		concurrency     int
		configPath      string
		baseRef         string
		all             bool
	)

	fs.StringVar(&configPath, "config", ".gomod-age.yaml", "path to config file")
	fs.StringVar(&minAgeStr, "min-age", "", "minimum release age (e.g., 3d, 72h)")
	fs.BoolVar(&includeIndirect, "include-indirect", false, "include indirect dependencies")
	fs.StringVar(&ignoreStr, "ignore", "", "comma-separated module patterns to ignore (GOPRIVATE-style)")
	fs.StringVar(&format, "format", "", "output format: text, json")
	fs.IntVar(&concurrency, "concurrency", 0, "number of concurrent proxy queries")
	fs.StringVar(&baseRef, "base", "", "git ref to compare go.mod against (e.g., main, HEAD~1)")
	fs.BoolVar(&all, "all", false, "check all dependencies (not just changed ones)")

	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return exitError
	}

	// Load config file
	cfg, err := config.LoadFile(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return exitError
	}

	// Flags override config file
	cfg.MergeFlags(minAgeStr, format, ignoreStr, includeIndirect, concurrency)
	cfg.ApplyDefaults()

	if cfg.Format != "text" && cfg.Format != "json" {
		fmt.Fprintf(os.Stderr, "Error: invalid format %q (must be text or json)\n", cfg.Format)
		return exitError
	}

	// Auto-add GOPRIVATE patterns to ignore list
	if goprivate := os.Getenv("GOPRIVATE"); goprivate != "" {
		for _, p := range strings.Split(goprivate, ",") {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				cfg.Ignore = append(cfg.Ignore, trimmed)
			}
		}
	}

	// Determine mode: diff (default) or all
	if !all && baseRef == "" {
		// Default: try to use "main" as base ref, fall back to --all
		baseRef = detectDefaultBase()
		if baseRef == "" {
			all = true
		}
	}

	var modules []resolver.Module

	if all {
		// Full audit mode
		resolved, err := resolver.Resolve(cfg.IncludeIndirect)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return exitError
		}
		for _, w := range resolved.Warnings {
			fmt.Fprintf(os.Stderr, "Warning: %s\n", w)
		}
		modules = resolved.Modules
	} else {
		// Diff mode: only check changed dependencies
		changes, err := diff.FromBaseRef(baseRef)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return exitError
		}
		if len(changes) == 0 {
			fmt.Fprintln(os.Stderr, "No dependency changes detected.")
			return exitOK
		}

		// Resolve all modules to get full metadata (replace directives, etc.)
		resolved, err := resolver.Resolve(cfg.IncludeIndirect)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return exitError
		}
		for _, w := range resolved.Warnings {
			fmt.Fprintf(os.Stderr, "Warning: %s\n", w)
		}

		// Filter to only changed modules
		changedSet := make(map[string]bool, len(changes))
		for _, c := range changes {
			changedSet[c.Module] = true
		}
		for _, m := range resolved.Modules {
			if changedSet[m.Path] {
				modules = append(modules, m)
			}
		}
	}

	if len(modules) == 0 {
		fmt.Fprintln(os.Stderr, "No modules to check.")
		return exitOK
	}

	// Check module ages
	proxyClient := proxy.NewClient()
	results, err := checker.Check(context.Background(), modules, proxyClient, checker.Config{
		MinAge:         cfg.MinAge,
		Concurrency:    cfg.Concurrency,
		IgnorePatterns: cfg.Ignore,
		IsAllowed:      cfg.IsAllowed,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return exitError
	}

	// Report results
	switch cfg.Format {
	case "json":
		if err := reporter.ReportJSON(os.Stdout, results); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			return exitError
		}
	default:
		reporter.ReportText(os.Stdout, results)
	}

	// Proxy errors should cause exit 2 (tool error), not silent pass
	if len(results.Errors) > 0 && len(results.Violations) == 0 {
		return exitError
	}
	if len(results.Violations) > 0 {
		return exitViolation
	}
	return exitOK
}

// detectDefaultBase tries common default branch names.
func detectDefaultBase() string {
	for _, ref := range []string{"origin/main", "origin/master", "main", "master"} {
		if diff.RefExists(ref) {
			return ref
		}
	}
	return ""
}
