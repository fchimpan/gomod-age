package diff

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
)

// ChangeType describes how a module dependency changed.
type ChangeType int

const (
	ChangeAdded   ChangeType = iota // New dependency
	ChangeUpdated                   // Version changed
)

// Change represents a single module change between base and current go.mod.
type Change struct {
	Module     string
	OldVersion string // Empty for newly added
	NewVersion string
	Type       ChangeType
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

// parseGoMod extracts require directives from go.mod content.
// Returns a map of module path -> version.
func parseGoMod(content string) map[string]string {
	mods := make(map[string]string)
	lines := strings.Split(content, "\n")

	inRequireBlock := false
	for _, line := range lines {
		line = strings.TrimSpace(line)

		if strings.HasPrefix(line, "require (") || line == "require (" {
			inRequireBlock = true
			continue
		}
		if inRequireBlock && line == ")" {
			inRequireBlock = false
			continue
		}

		if inRequireBlock {
			// Inside require block: "module/path v1.2.3 // indirect"
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				mods[parts[0]] = parts[1]
			}
			continue
		}

		// Single-line require: "require module/path v1.2.3"
		if rest, ok := strings.CutPrefix(line, "require "); ok {
			parts := strings.Fields(rest)
			if len(parts) >= 2 {
				mods[parts[0]] = parts[1]
			}
		}
	}

	return mods
}

// RefExists checks if a git ref exists in the current repository.
func RefExists(ref string) bool {
	cmd := exec.Command("git", "rev-parse", "--verify", "--quiet", ref)
	return cmd.Run() == nil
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
				Type:       ChangeAdded,
			})
		} else if oldVer != newVer {
			changes = append(changes, Change{
				Module:     mod,
				OldVersion: oldVer,
				NewVersion: newVer,
				Type:       ChangeUpdated,
			})
		}
	}

	// Sort for deterministic output
	sort.Slice(changes, func(i, j int) bool {
		return changes[i].Module < changes[j].Module
	})

	return changes
}
