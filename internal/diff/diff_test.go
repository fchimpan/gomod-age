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

	if v, ok := mods["github.com/foo/bar"]; !ok || v != "v1.0.0" {
		t.Errorf("foo/bar = %q, want v1.0.0", v)
	}
	if v, ok := mods["github.com/baz/qux"]; !ok || v != "v2.1.0" {
		t.Errorf("baz/qux = %q, want v2.1.0", v)
	}
	if v, ok := mods["github.com/single/mod"]; !ok || v != "v0.5.0" {
		t.Errorf("single/mod = %q, want v0.5.0", v)
	}
	// replace directive should also be tracked
	if v, ok := mods["github.com/foo/bar:replace"]; !ok || v != "github.com/fork/bar@v1.0.1" {
		t.Errorf("foo/bar:replace = %q, want github.com/fork/bar@v1.0.1", v)
	}
}

func TestParseGoMod_ReplaceBlock(t *testing.T) {
	content := `module example.com/mymod

go 1.24

require github.com/foo/bar v1.0.0

replace (
	github.com/foo/bar => github.com/fork/bar v2.0.0
	github.com/baz/qux => ./local
)
`
	mods := parseGoMod(content)

	if v, ok := mods["github.com/foo/bar:replace"]; !ok || v != "github.com/fork/bar@v2.0.0" {
		t.Errorf("foo/bar:replace = %q, want github.com/fork/bar@v2.0.0", v)
	}
	// local replace has no version, should not be tracked
	if _, ok := mods["github.com/baz/qux:replace"]; ok {
		t.Error("local replace should not be tracked")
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

	bump, ok := changeMap["github.com/baz/qux"]
	if !ok {
		t.Fatal("expected baz/qux in changes")
	}
	if bump.OldVersion != "v2.0.0" || bump.NewVersion != "v2.1.0" {
		t.Errorf("baz/qux: old=%q new=%q", bump.OldVersion, bump.NewVersion)
	}
	if bump.typ != changeUpdated {
		t.Errorf("baz/qux type = %v, want changeUpdated", bump.typ)
	}

	added, ok := changeMap["github.com/new/mod"]
	if !ok {
		t.Fatal("expected new/mod in changes")
	}
	if added.OldVersion != "" || added.NewVersion != "v0.1.0" {
		t.Errorf("new/mod: old=%q new=%q", added.OldVersion, added.NewVersion)
	}
	if added.typ != changeAdded {
		t.Errorf("new/mod type = %v, want changeAdded", added.typ)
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

func TestChangedModules_ReplaceChanged(t *testing.T) {
	base := map[string]string{
		"github.com/foo/bar":         "v1.0.0",
		"github.com/foo/bar:replace": "github.com/fork/bar@v1.0.0",
	}
	current := map[string]string{
		"github.com/foo/bar":         "v1.0.0", // require unchanged
		"github.com/foo/bar:replace": "github.com/fork/bar@v1.1.0", // replace bumped
	}

	changes := changedModules(base, current)
	if len(changes) != 1 {
		t.Fatalf("got %d changes, want 1 (replace change)", len(changes))
	}
	if changes[0].Module != "github.com/foo/bar:replace" {
		t.Errorf("module = %q, want github.com/foo/bar:replace", changes[0].Module)
	}
}
