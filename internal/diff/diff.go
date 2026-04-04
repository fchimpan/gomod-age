package diff

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
)

type changeType int

const (
	changeAdded   changeType = iota
	changeUpdated
)

// Change represents a single module change between base and current go.mod.
type Change struct {
	Module     string
	OldVersion string
	NewVersion string
	typ        changeType
}

// FromBaseRef compares the go.mod at the given git ref with the current go.mod
// and returns the list of changed (added or updated) modules.
func FromBaseRef(baseRef string) ([]Change, error) {
	baseContent, err := gitShowGoMod(baseRef)
	if err != nil {
		return nil, fmt.Errorf("reading go.mod from %q: %w", baseRef, err)
	}

	currentContent, err := readCurrentGoMod()
	if err != nil {
		return nil, fmt.Errorf("reading current go.mod: %w", err)
	}

	baseMods := parseGoMod(baseContent)
	currentMods := parseGoMod(currentContent)

	return changedModules(baseMods, currentMods), nil
}

// gitShowGoMod retrieves go.mod content from a git ref.
func gitShowGoMod(ref string) (string, error) {
	cmd := exec.Command("git", "show", ref+":go.mod")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git show %s:go.mod: %w: %s", ref, err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// readCurrentGoMod reads the current go.mod from the working directory.
func readCurrentGoMod() (string, error) {
	cmd := exec.Command("go", "env", "GOMOD")
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("go env GOMOD: %w", err)
	}
	gomodPath := strings.TrimSpace(stdout.String())
	if gomodPath == "" || gomodPath == "/dev/null" {
		return "", fmt.Errorf("no go.mod found in current directory")
	}

	data, err := os.ReadFile(gomodPath)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", gomodPath, err)
	}
	return string(data), nil
}

// parseGoMod extracts require and replace directives from go.mod content.
// Returns a map of module path -> version.
// For replace directives, the replacement version is tracked under the original module path.
func parseGoMod(content string) map[string]string {
	mods := make(map[string]string)
	lines := strings.Split(content, "\n")

	blockType := "" // "require" or "replace"
	for _, line := range lines {
		line = strings.TrimSpace(line)

		if strings.HasPrefix(line, "require (") {
			blockType = "require"
			continue
		}
		if strings.HasPrefix(line, "replace (") {
			blockType = "replace"
			continue
		}
		if blockType != "" && line == ")" {
			blockType = ""
			continue
		}

		if blockType == "require" {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				mods[parts[0]] = parts[1]
			}
			continue
		}

		if blockType == "replace" {
			parseReplaceLine(line, mods)
			continue
		}

		// Single-line require
		if rest, ok := strings.CutPrefix(line, "require "); ok {
			parts := strings.Fields(rest)
			if len(parts) >= 2 {
				mods[parts[0]] = parts[1]
			}
		}

		// Single-line replace
		if rest, ok := strings.CutPrefix(line, "replace "); ok {
			parseReplaceLine(rest, mods)
		}
	}

	return mods
}

// parseReplaceLine parses a replace directive line and updates the module map.
// Format: "old/path [v1.0.0] => new/path v2.0.0" or "old/path => ./local"
func parseReplaceLine(line string, mods map[string]string) {
	parts := strings.Fields(line)
	arrowIdx := -1
	for i, p := range parts {
		if p == "=>" {
			arrowIdx = i
			break
		}
	}
	if arrowIdx < 0 || arrowIdx+1 >= len(parts) {
		return
	}

	originalMod := parts[0]
	// After "=>": new module path and optionally version
	if arrowIdx+2 < len(parts) {
		// "old => new version" — track the replacement version under the original module
		mods[originalMod+":replace"] = parts[arrowIdx+1] + "@" + parts[arrowIdx+2]
	}
}

// changedModules compares base and current module maps and returns changes.
// Only additions and version updates are reported (removals are ignored).
func changedModules(base, current map[string]string) []Change {
	var changes []Change

	for mod, newVer := range current {
		oldVer, existed := base[mod]
		if !existed {
			changes = append(changes, Change{
				Module:     mod,
				NewVersion: newVer,
				typ:       changeAdded,
			})
		} else if oldVer != newVer {
			changes = append(changes, Change{
				Module:     mod,
				OldVersion: oldVer,
				NewVersion: newVer,
				typ:       changeUpdated,
			})
		}
	}

	// Sort for deterministic output
	sort.Slice(changes, func(i, j int) bool {
		return changes[i].Module < changes[j].Module
	})

	return changes
}
