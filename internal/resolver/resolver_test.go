package resolver

import (
	"encoding/json"
	"testing"
)

func TestParseGoListOutput_DirectOnly(t *testing.T) {
	modules := []Module{
		{Path: "myproject", Version: "", Main: true},
		{Path: "github.com/foo/bar", Version: "v1.0.0", Indirect: false},
		{Path: "github.com/baz/qux", Version: "v2.1.0", Indirect: true},
	}
	data := marshalModules(t, modules)

	result, err := parseGoListOutput(data, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result.Modules) != 1 {
		t.Fatalf("got %d modules, want 1", len(result.Modules))
	}
	if result.Modules[0].Path != "github.com/foo/bar" {
		t.Errorf("got %q, want %q", result.Modules[0].Path, "github.com/foo/bar")
	}
}

func TestParseGoListOutput_IncludeIndirect(t *testing.T) {
	modules := []Module{
		{Path: "myproject", Version: "", Main: true},
		{Path: "github.com/foo/bar", Version: "v1.0.0", Indirect: false},
		{Path: "github.com/baz/qux", Version: "v2.1.0", Indirect: true},
	}
	data := marshalModules(t, modules)

	result, err := parseGoListOutput(data, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result.Modules) != 2 {
		t.Fatalf("got %d modules, want 2", len(result.Modules))
	}
}

func TestParseGoListOutput_ReplaceWithLocalPath(t *testing.T) {
	modules := []Module{
		{Path: "myproject", Version: "", Main: true},
		{
			Path:    "github.com/foo/bar",
			Version: "v1.0.0",
			Replace: &Module{Path: "../local/bar", Version: ""},
		},
	}
	data := marshalModules(t, modules)

	result, err := parseGoListOutput(data, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result.Modules) != 0 {
		t.Fatalf("got %d modules, want 0 (local replace should be skipped)", len(result.Modules))
	}
	if len(result.Warnings) != 1 {
		t.Fatalf("got %d warnings, want 1", len(result.Warnings))
	}
}

func TestParseGoListOutput_ReplaceWithModule(t *testing.T) {
	modules := []Module{
		{Path: "myproject", Version: "", Main: true},
		{
			Path:    "github.com/foo/bar",
			Version: "v1.0.0",
			Replace: &Module{Path: "github.com/fork/bar", Version: "v1.0.1"},
		},
	}
	data := marshalModules(t, modules)

	result, err := parseGoListOutput(data, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result.Modules) != 1 {
		t.Fatalf("got %d modules, want 1", len(result.Modules))
	}
	m := result.Modules[0]
	if m.Replace == nil {
		t.Fatal("expected Replace to be set")
	}
	if m.Replace.Path != "github.com/fork/bar" {
		t.Errorf("got replace path %q, want %q", m.Replace.Path, "github.com/fork/bar")
	}
}

func TestParseGoListOutput_SkipsMainModule(t *testing.T) {
	modules := []Module{
		{Path: "myproject", Version: "", Main: true},
	}
	data := marshalModules(t, modules)

	result, err := parseGoListOutput(data, true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result.Modules) != 0 {
		t.Fatalf("got %d modules, want 0", len(result.Modules))
	}
}

func TestParseGoListOutput_EmptyInput(t *testing.T) {
	result, err := parseGoListOutput([]byte{}, false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(result.Modules) != 0 {
		t.Fatalf("got %d modules, want 0", len(result.Modules))
	}
}

func marshalModules(t *testing.T, modules []Module) []byte {
	t.Helper()
	var data []byte
	for _, m := range modules {
		b, err := json.Marshal(m)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		data = append(data, b...)
		data = append(data, '\n')
	}
	return data
}
