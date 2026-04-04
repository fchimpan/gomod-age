package diff

import (
	"testing"
)

func TestParseGoMod(t *testing.T) {
	content := `module github.com/example/myproject

go 1.24

require (
	github.com/foo/bar v1.0.0
	github.com/baz/qux v2.1.0 // indirect
)

require github.com/single/mod v0.5.0

replace github.com/foo/bar => github.com/fork/bar v1.0.1
`
	mods := parseGoMod(content)

	if len(mods) != 3 {
		t.Fatalf("got %d modules, want 3", len(mods))
	}
	if v, ok := mods["github.com/foo/bar"]; !ok || v != "v1.0.0" {
		t.Errorf("foo/bar = %q, want v1.0.0", v)
	}
	if v, ok := mods["github.com/baz/qux"]; !ok || v != "v2.1.0" {
		t.Errorf("baz/qux = %q, want v2.1.0", v)
	}
	if v, ok := mods["github.com/single/mod"]; !ok || v != "v0.5.0" {
		t.Errorf("single/mod = %q, want v0.5.0", v)
	}
}

func TestParseGoMod_Empty(t *testing.T) {
	mods := parseGoMod(`module foo
go 1.24
`)
	if len(mods) != 0 {
		t.Errorf("got %d modules, want 0", len(mods))
	}
}

func TestChangedModules(t *testing.T) {
	base := map[string]string{
		"github.com/foo/bar":     "v1.0.0",
		"github.com/baz/qux":     "v2.0.0",
		"github.com/removed/mod": "v1.0.0",
	}
	current := map[string]string{
		"github.com/foo/bar":   "v1.0.0", // unchanged
		"github.com/baz/qux":   "v2.1.0", // version bumped
		"github.com/new/mod":   "v0.1.0", // newly added
	}

	changes := changedModules(base, current)

	if len(changes) != 2 {
		t.Fatalf("got %d changes, want 2", len(changes))
	}

	changeMap := make(map[string]Change)
	for _, c := range changes {
		changeMap[c.Module] = c
	}

	// Version bump
	bump, ok := changeMap["github.com/baz/qux"]
	if !ok {
		t.Fatal("expected baz/qux in changes")
	}
	if bump.OldVersion != "v2.0.0" || bump.NewVersion != "v2.1.0" {
		t.Errorf("baz/qux: old=%q new=%q", bump.OldVersion, bump.NewVersion)
	}
	if bump.Type != ChangeUpdated {
		t.Errorf("baz/qux type = %v, want Updated", bump.Type)
	}

	// New addition
	added, ok := changeMap["github.com/new/mod"]
	if !ok {
		t.Fatal("expected new/mod in changes")
	}
	if added.OldVersion != "" || added.NewVersion != "v0.1.0" {
		t.Errorf("new/mod: old=%q new=%q", added.OldVersion, added.NewVersion)
	}
	if added.Type != ChangeAdded {
		t.Errorf("new/mod type = %v, want Added", added.Type)
	}
}

func TestChangedModules_NoChanges(t *testing.T) {
	mods := map[string]string{
		"github.com/foo/bar": "v1.0.0",
	}
	changes := changedModules(mods, mods)
	if len(changes) != 0 {
		t.Errorf("got %d changes, want 0", len(changes))
	}
}

func TestChangedModules_AllNew(t *testing.T) {
	base := map[string]string{}
	current := map[string]string{
		"github.com/foo/bar": "v1.0.0",
		"github.com/baz/qux": "v2.0.0",
	}
	changes := changedModules(base, current)
	if len(changes) != 2 {
		t.Errorf("got %d changes, want 2", len(changes))
	}
}
