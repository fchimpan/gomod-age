package resolver

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
)

// Module represents a Go module dependency.
type Module struct {
	Path     string  // Module path
	Version  string  // Module version
	Indirect bool    // Whether this is an indirect dependency
	Replace  *Module // Replacement module, if any
	Main     bool    // Whether this is the main module
}

// Result holds the resolved modules and any warnings.
type Result struct {
	Modules  []Module
	Warnings []string
}

// Resolve runs "go list -m -json all" and returns the parsed modules.
// It filters out the main module and handles replace directives.
func Resolve(includeIndirect bool) (*Result, error) {
	return resolve(includeIndirect, nil)
}

// resolve is the internal implementation, accepting an optional executor for testing.
func resolve(includeIndirect bool, executor func(name string, args ...string) *exec.Cmd) (*Result, error) {
	if executor == nil {
		executor = exec.Command
	}

	cmd := executor("go", "list", "-m", "-json", "all")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list: %w: %s", err, strings.TrimSpace(stderr.String()))
	}

	return parseGoListOutput(stdout.Bytes(), includeIndirect)
}

// parseGoListOutput parses the JSON stream from "go list -m -json all".
func parseGoListOutput(data []byte, includeIndirect bool) (*Result, error) {
	var result Result
	dec := json.NewDecoder(bytes.NewReader(data))

	for dec.More() {
		var m Module
		if err := dec.Decode(&m); err != nil {
			return nil, fmt.Errorf("decoding module: %w", err)
		}

		// Skip the main module
		if m.Main {
			continue
		}

		// Skip indirect unless requested
		if m.Indirect && !includeIndirect {
			continue
		}

		// If replaced with a local path (no version), skip and warn
		if m.Replace != nil && m.Replace.Version == "" {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("skipping %s: replaced with local path %s", m.Path, m.Replace.Path))
			continue
		}

		result.Modules = append(result.Modules, m)
	}

	return &result, nil
}
