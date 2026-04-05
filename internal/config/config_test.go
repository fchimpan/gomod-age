package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".gomod-age.json")
	os.WriteFile(path, []byte(`{
  "age": "7d",
  "indirect": true,
  "ignore": ["github.com/my-org/*"],
  "json": true,
  "concurrency": 5,
  "allow": [
    {"module": "github.com/new-lib/foo", "version": "v1.2.0", "reason": "reviewed in PR #42"},
    {"module": "github.com/other/bar", "version": "v0.9.0", "reason": "team-approved"}
  ]
}`), 0644)

	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.MinAge != 7*24*time.Hour {
		t.Errorf("MinAge = %v, want 7d", cfg.MinAge)
	}
	if !cfg.IncludeIndirect {
		t.Error("IncludeIndirect should be true")
	}
	if len(cfg.Ignore) != 1 || cfg.Ignore[0] != "github.com/my-org/*" {
		t.Errorf("Ignore = %v, want [github.com/my-org/*]", cfg.Ignore)
	}
	if !cfg.JSON {
		t.Error("JSON should be true")
	}
	if cfg.Concurrency != 5 {
		t.Errorf("Concurrency = %d, want 5", cfg.Concurrency)
	}
	if len(cfg.Allow) != 2 {
		t.Fatalf("Allow has %d entries, want 2", len(cfg.Allow))
	}
	if cfg.Allow[0].Module != "github.com/new-lib/foo" {
		t.Errorf("Allow[0].Module = %q", cfg.Allow[0].Module)
	}
	if cfg.Allow[0].Version != "v1.2.0" {
		t.Errorf("Allow[0].Version = %q", cfg.Allow[0].Version)
	}
	if cfg.Allow[0].Reason != "reviewed in PR #42" {
		t.Errorf("Allow[0].Reason = %q", cfg.Allow[0].Reason)
	}
}

func TestLoadFile_NotFound(t *testing.T) {
	cfg, err := LoadFile("/nonexistent/.gomod-age.json")
	if err != nil {
		t.Fatalf("missing file should not error: %v", err)
	}
	if cfg.MinAge != 0 {
		t.Errorf("MinAge = %v, want 0", cfg.MinAge)
	}
}

func TestLoadFile_InvalidJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".gomod-age.json")
	os.WriteFile(path, []byte(`{invalid`), 0644)

	_, err := LoadFile(path)
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestLoadFile_InvalidMinAge(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".gomod-age.json")
	os.WriteFile(path, []byte(`{"age": "abc"}`), 0644)

	_, err := LoadFile(path)
	if err == nil {
		t.Fatal("expected error for invalid min-age")
	}
}

func TestIsAllowed(t *testing.T) {
	cfg := &Config{
		Allow: []AllowEntry{
			{Module: "github.com/foo/bar", Version: "v1.0.0"},
			{Module: "github.com/baz/qux", Version: "v2.1.0"},
		},
	}

	tests := []struct {
		module  string
		version string
		want    bool
	}{
		{"github.com/foo/bar", "v1.0.0", true},
		{"github.com/foo/bar", "v1.0.1", false},
		{"github.com/baz/qux", "v2.1.0", true},
		{"github.com/unknown/mod", "v1.0.0", false},
	}

	for _, tt := range tests {
		t.Run(tt.module+"@"+tt.version, func(t *testing.T) {
			got := cfg.IsAllowed(tt.module, tt.version)
			if got != tt.want {
				t.Errorf("IsAllowed(%q, %q) = %v, want %v", tt.module, tt.version, got, tt.want)
			}
		})
	}
}

func TestMergeFlags(t *testing.T) {
	cfg := &Config{
		MinAge:      3 * 24 * time.Hour,
		Concurrency: 10,
	}

	if err := cfg.MergeFlags("7d", true, "github.com/skip/*", true, 20); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.MinAge != 7*24*time.Hour {
		t.Errorf("MinAge = %v, want 7d", cfg.MinAge)
	}
	if !cfg.JSON {
		t.Error("JSON should be true")
	}
	if !cfg.IncludeIndirect {
		t.Error("IncludeIndirect should be true")
	}
	if cfg.Concurrency != 20 {
		t.Errorf("Concurrency = %d, want 20", cfg.Concurrency)
	}
	if len(cfg.Ignore) != 1 || cfg.Ignore[0] != "github.com/skip/*" {
		t.Errorf("Ignore = %v", cfg.Ignore)
	}
}

func TestMergeFlags_InvalidAge(t *testing.T) {
	cfg := &Config{}
	err := cfg.MergeFlags("bogus", false, "", false, 0)
	if err == nil {
		t.Fatal("expected error for invalid age")
	}
}

func TestMergeFlags_IgnoreAppends(t *testing.T) {
	cfg := &Config{
		Ignore: []string{"github.com/existing/*"},
	}

	if err := cfg.MergeFlags("", false, "github.com/new/*", false, 0); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(cfg.Ignore) != 2 {
		t.Fatalf("Ignore = %v, want 2 entries", cfg.Ignore)
	}
	if cfg.Ignore[0] != "github.com/existing/*" {
		t.Errorf("Ignore[0] = %q, want github.com/existing/*", cfg.Ignore[0])
	}
	if cfg.Ignore[1] != "github.com/new/*" {
		t.Errorf("Ignore[1] = %q, want github.com/new/*", cfg.Ignore[1])
	}
}

func TestMergeFlags_DefaultsPreserved(t *testing.T) {
	cfg := &Config{
		MinAge:      7 * 24 * time.Hour,
		JSON:        true,
		Concurrency: 5,
		Ignore:      []string{"github.com/existing/*"},
	}

	if err := cfg.MergeFlags("", false, "", false, 0); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.MinAge != 7*24*time.Hour {
		t.Errorf("MinAge should be preserved: %v", cfg.MinAge)
	}
	if !cfg.JSON {
		t.Error("JSON should be preserved")
	}
	if cfg.Concurrency != 5 {
		t.Errorf("Concurrency should be preserved: %d", cfg.Concurrency)
	}
	if len(cfg.Ignore) != 1 {
		t.Errorf("Ignore should be preserved: %v", cfg.Ignore)
	}
}
