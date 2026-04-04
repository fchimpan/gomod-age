package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// AllowEntry represents a module@version that is explicitly allowed
// to bypass the minimum age check.
type AllowEntry struct {
	Module  string `yaml:"module"`
	Version string `yaml:"version"`
	Reason  string `yaml:"reason,omitempty"`
}

// Config holds all configuration for gomod-age.
type Config struct {
	MinAge          time.Duration `yaml:"-"`
	MinAgeRaw       string        `yaml:"age,omitempty"`
	IncludeIndirect bool          `yaml:"indirect,omitempty"`
	Ignore          []string      `yaml:"ignore,omitempty"`
	JSON            bool          `yaml:"json,omitempty"`
	Concurrency     int           `yaml:"concurrency,omitempty"`
	Allow           []AllowEntry  `yaml:"allow,omitempty"`
}

// LoadFile loads configuration from a YAML file.
// If the file does not exist, it returns a zero-value Config without error.
func LoadFile(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return &Config{}, nil
		}
		return nil, fmt.Errorf("reading config: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	if cfg.MinAgeRaw != "" {
		d, err := parseDuration(cfg.MinAgeRaw)
		if err != nil {
			return nil, fmt.Errorf("invalid min-age %q: %w", cfg.MinAgeRaw, err)
		}
		cfg.MinAge = d
	}

	return &cfg, nil
}

// IsAllowed checks if a specific module@version is in the allow list.
func (c *Config) IsAllowed(module, version string) bool {
	for _, a := range c.Allow {
		if a.Module == module && a.Version == version {
			return true
		}
	}
	return false
}

// MergeFlags overrides config values with non-zero flag values.
// Flags take priority over the config file.
// The -ignore flag appends to the config file's ignore list.
func (c *Config) MergeFlags(minAge string, jsonOutput bool, ignore string, includeIndirect bool, concurrency int) error {
	if minAge != "" {
		d, err := parseDuration(minAge)
		if err != nil {
			return fmt.Errorf("invalid -age value %q: %w", minAge, err)
		}
		c.MinAge = d
	}
	if jsonOutput {
		c.JSON = true
	}
	if ignore != "" {
		for _, p := range strings.Split(ignore, ",") {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				c.Ignore = append(c.Ignore, trimmed)
			}
		}
	}
	if includeIndirect {
		c.IncludeIndirect = true
	}
	if concurrency > 0 {
		c.Concurrency = concurrency
	}
	return nil
}

// ApplyDefaults fills in zero values with sensible defaults.
func (c *Config) ApplyDefaults() {
	if c.MinAge == 0 {
		c.MinAge = 3 * 24 * time.Hour
	}
	if c.Concurrency <= 0 {
		c.Concurrency = 10
	}
}

func parseDuration(s string) (time.Duration, error) {
	if s == "" {
		return 0, fmt.Errorf("empty duration string")
	}
	if numStr, ok := strings.CutSuffix(s, "d"); ok {
		f, err := strconv.ParseFloat(numStr, 64)
		if err != nil {
			return 0, fmt.Errorf("cannot parse %q as duration", s)
		}
		return time.Duration(f * float64(24*time.Hour)), nil
	}
	return time.ParseDuration(s)
}
