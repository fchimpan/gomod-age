package checker_test

import (
	"context"
	"testing"
	"time"

	"github.com/fchimpan/gomod-age/internal/checker"
	"github.com/fchimpan/gomod-age/internal/resolver"
)

type mockProxy struct {
	times map[string]time.Time
	errs  map[string]error
}

func (m *mockProxy) GetVersionTime(_ context.Context, modulePath, version string) (time.Time, error) {
	key := modulePath + "@" + version
	if err, ok := m.errs[key]; ok {
		return time.Time{}, err
	}
	if t, ok := m.times[key]; ok {
		return t, nil
	}
	return time.Time{}, nil
}

func TestCheck_AllPass(t *testing.T) {
	now := time.Date(2024, 6, 10, 0, 0, 0, 0, time.UTC)
	proxy := &mockProxy{
		times: map[string]time.Time{
			"github.com/foo/bar@v1.0.0": time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC), // 9 days old
		},
	}

	modules := []resolver.Module{
		{Path: "github.com/foo/bar", Version: "v1.0.0"},
	}

	results, err := checker.Check(context.Background(), modules, proxy, checker.Config{
		MinAge:      3 * 24 * time.Hour,
		Concurrency: 1,
		Now:         now,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results.Violations) != 0 {
		t.Errorf("got %d violations, want 0", len(results.Violations))
	}
	if len(results.Passed) != 1 {
		t.Errorf("got %d passed, want 1", len(results.Passed))
	}
}

func TestCheck_Violation(t *testing.T) {
	now := time.Date(2024, 6, 10, 0, 0, 0, 0, time.UTC)
	proxy := &mockProxy{
		times: map[string]time.Time{
			"github.com/foo/bar@v1.0.0": time.Date(2024, 6, 9, 0, 0, 0, 0, time.UTC), // 1 day old
		},
	}

	modules := []resolver.Module{
		{Path: "github.com/foo/bar", Version: "v1.0.0"},
	}

	results, err := checker.Check(context.Background(), modules, proxy, checker.Config{
		MinAge:      3 * 24 * time.Hour,
		Concurrency: 1,
		Now:         now,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results.Violations) != 1 {
		t.Fatalf("got %d violations, want 1", len(results.Violations))
	}
	v := results.Violations[0]
	if v.Module != "github.com/foo/bar" {
		t.Errorf("got module %q, want %q", v.Module, "github.com/foo/bar")
	}
	if v.Age.Duration() >= 3*24*time.Hour {
		t.Errorf("age %v should be less than 3 days", v.Age)
	}
}

func TestCheck_IgnorePattern(t *testing.T) {
	now := time.Date(2024, 6, 10, 0, 0, 0, 0, time.UTC)
	proxy := &mockProxy{
		times: map[string]time.Time{
			"github.com/myorg/internal@v1.0.0": time.Date(2024, 6, 9, 0, 0, 0, 0, time.UTC), // 1 day old, would violate
		},
	}

	modules := []resolver.Module{
		{Path: "github.com/myorg/internal", Version: "v1.0.0"},
	}

	results, err := checker.Check(context.Background(), modules, proxy, checker.Config{
		MinAge:         3 * 24 * time.Hour,
		Concurrency:    1,
		Now:            now,
		IgnorePatterns: []string{"github.com/myorg/*"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results.Violations) != 0 {
		t.Errorf("got %d violations, want 0 (ignored module)", len(results.Violations))
	}
	if len(results.Skipped) != 1 {
		t.Errorf("got %d skipped, want 1", len(results.Skipped))
	}
}

func TestCheck_ReplaceModule(t *testing.T) {
	now := time.Date(2024, 6, 10, 0, 0, 0, 0, time.UTC)
	proxy := &mockProxy{
		times: map[string]time.Time{
			// The replacement module should be checked, not the original
			"github.com/fork/bar@v1.0.1": time.Date(2024, 6, 9, 0, 0, 0, 0, time.UTC), // 1 day old
		},
	}

	modules := []resolver.Module{
		{
			Path:    "github.com/foo/bar",
			Version: "v1.0.0",
			Replace: &resolver.Module{Path: "github.com/fork/bar", Version: "v1.0.1"},
		},
	}

	results, err := checker.Check(context.Background(), modules, proxy, checker.Config{
		MinAge:      3 * 24 * time.Hour,
		Concurrency: 1,
		Now:         now,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results.Violations) != 1 {
		t.Fatalf("got %d violations, want 1", len(results.Violations))
	}
	v := results.Violations[0]
	if v.Module != "github.com/foo/bar" {
		t.Errorf("got module %q, want original path %q", v.Module, "github.com/foo/bar")
	}
	if v.CheckedModule != "github.com/fork/bar" {
		t.Errorf("got checked module %q, want %q", v.CheckedModule, "github.com/fork/bar")
	}
}

func TestCheck_MultipleModules_Concurrent(t *testing.T) {
	now := time.Date(2024, 6, 10, 0, 0, 0, 0, time.UTC)
	proxy := &mockProxy{
		times: map[string]time.Time{
			"github.com/a/a@v1.0.0": time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC), // pass
			"github.com/b/b@v1.0.0": time.Date(2024, 6, 9, 0, 0, 0, 0, time.UTC), // violate
			"github.com/c/c@v1.0.0": time.Date(2024, 6, 5, 0, 0, 0, 0, time.UTC), // pass
			"github.com/d/d@v1.0.0": time.Date(2024, 6, 8, 0, 0, 0, 0, time.UTC), // violate
		},
	}

	modules := []resolver.Module{
		{Path: "github.com/a/a", Version: "v1.0.0"},
		{Path: "github.com/b/b", Version: "v1.0.0"},
		{Path: "github.com/c/c", Version: "v1.0.0"},
		{Path: "github.com/d/d", Version: "v1.0.0"},
	}

	results, err := checker.Check(context.Background(), modules, proxy, checker.Config{
		MinAge:      3 * 24 * time.Hour,
		Concurrency: 2,
		Now:         now,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results.Violations) != 2 {
		t.Errorf("got %d violations, want 2", len(results.Violations))
	}
	if len(results.Passed) != 2 {
		t.Errorf("got %d passed, want 2", len(results.Passed))
	}
}

func TestCheck_ExactBoundary(t *testing.T) {
	now := time.Date(2024, 6, 10, 12, 0, 0, 0, time.UTC)
	// Exactly 3 days old
	proxy := &mockProxy{
		times: map[string]time.Time{
			"github.com/foo/bar@v1.0.0": time.Date(2024, 6, 7, 12, 0, 0, 0, time.UTC),
		},
	}

	modules := []resolver.Module{
		{Path: "github.com/foo/bar", Version: "v1.0.0"},
	}

	results, err := checker.Check(context.Background(), modules, proxy, checker.Config{
		MinAge:      3 * 24 * time.Hour,
		Concurrency: 1,
		Now:         now,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Exactly at the boundary should pass
	if len(results.Violations) != 0 {
		t.Errorf("got %d violations, want 0 (exactly at boundary should pass)", len(results.Violations))
	}
}

func TestCheck_AllowList(t *testing.T) {
	now := time.Date(2024, 6, 10, 0, 0, 0, 0, time.UTC)
	proxy := &mockProxy{
		times: map[string]time.Time{
			"github.com/foo/bar@v1.0.0": time.Date(2024, 6, 9, 0, 0, 0, 0, time.UTC), // 1 day old, would violate
		},
	}

	modules := []resolver.Module{
		{Path: "github.com/foo/bar", Version: "v1.0.0"},
	}

	results, err := checker.Check(context.Background(), modules, proxy, checker.Config{
		MinAge:      3 * 24 * time.Hour,
		Concurrency: 1,
		Now:         now,
		IsAllowed: func(module, version string) bool {
			return module == "github.com/foo/bar" && version == "v1.0.0"
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results.Violations) != 0 {
		t.Errorf("got %d violations, want 0 (allowed module)", len(results.Violations))
	}
	if len(results.Skipped) != 1 {
		t.Fatalf("got %d skipped, want 1", len(results.Skipped))
	}
	if results.Skipped[0].Reason != "explicitly allowed" {
		t.Errorf("reason = %q, want %q", results.Skipped[0].Reason, "explicitly allowed")
	}
}

func TestCheck_AllowList_DifferentVersion(t *testing.T) {
	now := time.Date(2024, 6, 10, 0, 0, 0, 0, time.UTC)
	proxy := &mockProxy{
		times: map[string]time.Time{
			"github.com/foo/bar@v1.0.1": time.Date(2024, 6, 9, 0, 0, 0, 0, time.UTC), // 1 day old
		},
	}

	modules := []resolver.Module{
		{Path: "github.com/foo/bar", Version: "v1.0.1"},
	}

	results, err := checker.Check(context.Background(), modules, proxy, checker.Config{
		MinAge:      3 * 24 * time.Hour,
		Concurrency: 1,
		Now:         now,
		IsAllowed: func(module, version string) bool {
			// Only v1.0.0 is allowed, not v1.0.1
			return module == "github.com/foo/bar" && version == "v1.0.0"
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// v1.0.1 is NOT allowed, so it should violate
	if len(results.Violations) != 1 {
		t.Errorf("got %d violations, want 1 (different version not allowed)", len(results.Violations))
	}
}

func TestCheck_ZeroPublishTime(t *testing.T) {
	now := time.Date(2024, 6, 10, 0, 0, 0, 0, time.UTC)
	proxy := &mockProxy{
		times: map[string]time.Time{
			// zero time (proxy returned no Time field)
			"buf.build/gen/go/example/mod@v1.0.0": {},
		},
	}

	modules := []resolver.Module{
		{Path: "buf.build/gen/go/example/mod", Version: "v1.0.0"},
	}

	results, err := checker.Check(context.Background(), modules, proxy, checker.Config{
		MinAge:      3 * 24 * time.Hour,
		Concurrency: 1,
		Now:         now,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(results.Passed) != 0 {
		t.Errorf("got %d passed, want 0 (zero time should not pass)", len(results.Passed))
	}
	if len(results.Errors) != 1 {
		t.Fatalf("got %d errors, want 1", len(results.Errors))
	}
	if results.Errors[0].Reason == "" {
		t.Error("expected non-empty error reason")
	}
}
