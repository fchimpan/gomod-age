package reporter_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/fchimpan/gomod-age/internal/checker"
	"github.com/fchimpan/gomod-age/internal/reporter"
)

func TestReportText_AllPass(t *testing.T) {
	results := &checker.Results{
		Passed: []checker.ModuleResult{
			{Module: "github.com/foo/bar", Version: "v1.0.0"},
			{Module: "github.com/baz/qux", Version: "v2.0.0"},
		},
	}

	var buf bytes.Buffer
	reporter.ReportText(&buf, results)
	out := buf.String()

	if !strings.Contains(out, "All 2 modules pass") {
		t.Errorf("expected pass message, got:\n%s", out)
	}
}

func TestReportText_WithViolations(t *testing.T) {
	results := &checker.Results{
		Violations: []checker.ModuleResult{
			{
				Module:      "github.com/foo/bar",
				Version:     "v1.0.0",
				PublishTime: time.Date(2024, 6, 9, 0, 0, 0, 0, time.UTC),
				Age:         checker.JSONDuration(24 * time.Hour),
				MinAge:      checker.JSONDuration(3 * 24 * time.Hour),
				Remaining:   checker.JSONDuration(2 * 24 * time.Hour),
			},
		},
		Passed: []checker.ModuleResult{
			{Module: "github.com/ok/mod", Version: "v1.0.0"},
		},
	}

	var buf bytes.Buffer
	reporter.ReportText(&buf, results)
	out := buf.String()

	if !strings.Contains(out, "VIOLATIONS (1)") {
		t.Errorf("expected violations header, got:\n%s", out)
	}
	if !strings.Contains(out, "github.com/foo/bar") {
		t.Errorf("expected module name in output, got:\n%s", out)
	}
	if !strings.Contains(out, "1 passed, 1 violations") {
		t.Errorf("expected summary, got:\n%s", out)
	}
}

func TestReportText_WithSkippedAndErrors(t *testing.T) {
	results := &checker.Results{
		Skipped: []checker.ModuleResult{
			{Module: "github.com/skip/me", Version: "v1.0.0", Reason: "ignored by pattern"},
		},
		Errors: []checker.ModuleResult{
			{Module: "github.com/err/mod", Version: "v1.0.0", Reason: "proxy error: 404"},
		},
	}

	var buf bytes.Buffer
	reporter.ReportText(&buf, results)
	out := buf.String()

	if !strings.Contains(out, "SKIPPED (1)") {
		t.Errorf("expected skipped section, got:\n%s", out)
	}
	if !strings.Contains(out, "ERRORS (1)") {
		t.Errorf("expected errors section, got:\n%s", out)
	}
}

func TestReportJSON_Structure(t *testing.T) {
	results := &checker.Results{
		Violations: []checker.ModuleResult{
			{
				Module:      "github.com/foo/bar",
				Version:     "v1.0.0",
				PublishTime: time.Date(2024, 6, 9, 0, 0, 0, 0, time.UTC),
				Age:         checker.JSONDuration(24 * time.Hour),
				MinAge:      checker.JSONDuration(3 * 24 * time.Hour),
				Remaining:   checker.JSONDuration(2 * 24 * time.Hour),
			},
		},
		Passed: []checker.ModuleResult{
			{Module: "github.com/ok/mod", Version: "v2.0.0"},
		},
	}

	var buf bytes.Buffer
	if err := reporter.ReportJSON(&buf, results); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var parsed checker.Results
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("invalid JSON output: %v", err)
	}

	if len(parsed.Violations) != 1 {
		t.Errorf("got %d violations, want 1", len(parsed.Violations))
	}
	if len(parsed.Passed) != 1 {
		t.Errorf("got %d passed, want 1", len(parsed.Passed))
	}
	if parsed.Violations[0].Module != "github.com/foo/bar" {
		t.Errorf("got module %q, want %q", parsed.Violations[0].Module, "github.com/foo/bar")
	}
}
