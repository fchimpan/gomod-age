package checker

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/fchimpan/gomod-age/internal/resolver"
)

// JSONDuration wraps time.Duration with human-readable JSON marshaling.
type JSONDuration time.Duration

func (d JSONDuration) MarshalJSON() ([]byte, error) {
	return []byte(`"` + time.Duration(d).String() + `"`), nil
}

func (d *JSONDuration) UnmarshalJSON(b []byte) error {
	// Strip quotes
	s := strings.Trim(string(b), `"`)
	dur, err := time.ParseDuration(s)
	if err != nil {
		return err
	}
	*d = JSONDuration(dur)
	return nil
}

func (d JSONDuration) Duration() time.Duration {
	return time.Duration(d)
}

// ProxyClient is the interface for querying module version publish times.
type ProxyClient interface {
	GetVersionTime(ctx context.Context, modulePath, version string) (time.Time, error)
}

// AllowFunc determines whether a module@version is explicitly allowed.
type AllowFunc func(module, version string) bool

// Config holds the checker configuration.
type Config struct {
	MinAge         time.Duration
	Concurrency    int
	Now            time.Time // Allows injection for testing; uses time.Now() if zero
	IgnorePatterns []string
	IsAllowed      AllowFunc // If set, allowed modules skip the age check
}

// ModuleResult holds the check result for a single module.
type ModuleResult struct {
	Module         string       `json:"module"`
	Version        string       `json:"version"`
	CheckedModule  string       `json:"checked_module,omitempty"`
	CheckedVersion string       `json:"checked_version,omitempty"`
	PublishTime    time.Time    `json:"publish_time"`
	Age            JSONDuration `json:"age"`
	MinAge         JSONDuration `json:"min_age"`
	Remaining      JSONDuration `json:"remaining,omitempty"`
	Reason         string       `json:"reason,omitempty"`
}

// Results holds the aggregated check results.
type Results struct {
	Violations []ModuleResult `json:"violations"`
	Passed     []ModuleResult `json:"passed"`
	Skipped    []ModuleResult `json:"skipped"`
	Errors     []ModuleResult `json:"errors,omitempty"`
}

// Check checks all modules against the minimum age policy.
func Check(ctx context.Context, modules []resolver.Module, proxy ProxyClient, cfg Config) (*Results, error) {
	now := cfg.Now
	if now.IsZero() {
		now = time.Now()
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 10
	}

	type indexedResult struct {
		index  int
		result ModuleResult
		kind   string // "violation", "passed", "skipped", "error"
	}

	results := make([]indexedResult, len(modules))
	sem := make(chan struct{}, cfg.Concurrency)
	var wg sync.WaitGroup

	for i, m := range modules {
		wg.Add(1)
		go func(i int, m resolver.Module) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			mr := ModuleResult{
				Module:  m.Path,
				Version: m.Version,
				MinAge:  JSONDuration(cfg.MinAge),
			}

			// Check ignore patterns
			if matchesAny(m.Path, cfg.IgnorePatterns) {
				mr.Reason = "ignored by pattern"
				results[i] = indexedResult{index: i, result: mr, kind: "skipped"}
				return
			}

			// Check allow list
			if cfg.IsAllowed != nil && cfg.IsAllowed(m.Path, m.Version) {
				mr.Reason = "explicitly allowed"
				results[i] = indexedResult{index: i, result: mr, kind: "skipped"}
				return
			}

			// Determine which module+version to actually check
			checkPath := m.Path
			checkVersion := m.Version
			if m.Replace != nil {
				checkPath = m.Replace.Path
				checkVersion = m.Replace.Version
				mr.CheckedModule = checkPath
				mr.CheckedVersion = checkVersion
			}

			publishTime, err := proxy.GetVersionTime(ctx, checkPath, checkVersion)
			if err != nil {
				mr.Reason = fmt.Sprintf("proxy error: %v", err)
				results[i] = indexedResult{index: i, result: mr, kind: "error"}
				return
			}

			if publishTime.IsZero() {
				mr.Reason = fmt.Sprintf("proxy returned no publish time for %s@%s", checkPath, checkVersion)
				results[i] = indexedResult{index: i, result: mr, kind: "error"}
				return
			}

			mr.PublishTime = publishTime
			age := now.Sub(publishTime)
			mr.Age = JSONDuration(age)

			if age < cfg.MinAge {
				mr.Remaining = JSONDuration(cfg.MinAge - age)
				results[i] = indexedResult{index: i, result: mr, kind: "violation"}
			} else {
				results[i] = indexedResult{index: i, result: mr, kind: "passed"}
			}
		}(i, m)
	}

	wg.Wait()

	// Sort by original index to ensure deterministic output
	sort.Slice(results, func(i, j int) bool {
		return results[i].index < results[j].index
	})

	var out Results
	for _, r := range results {
		switch r.kind {
		case "violation":
			out.Violations = append(out.Violations, r.result)
		case "passed":
			out.Passed = append(out.Passed, r.result)
		case "skipped":
			out.Skipped = append(out.Skipped, r.result)
		case "error":
			out.Errors = append(out.Errors, r.result)
		}
	}

	return &out, nil
}

// matchesAny checks if modulePath matches any of the patterns.
// Patterns use Go's path.Match syntax, similar to GOPRIVATE.
func matchesAny(modulePath string, patterns []string) bool {
	for _, pattern := range patterns {
		if matchPattern(modulePath, pattern) {
			return true
		}
	}
	return false
}

// matchPattern implements GOPRIVATE-style pattern matching.
// A pattern ending with /* matches the prefix and all subpaths.
func matchPattern(modulePath, pattern string) bool {
	// Try exact match first
	if matched, _ := path.Match(pattern, modulePath); matched {
		return true
	}

	// For patterns like "github.com/org/*", also match "github.com/org/mod/subpkg"
	if prefix, ok := strings.CutSuffix(pattern, "/*"); ok {
		if modulePath == prefix || strings.HasPrefix(modulePath, prefix+"/") {
			return true
		}
	}

	return false
}
