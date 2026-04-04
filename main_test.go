package main

import (
	"testing"
)

func TestRun_InvalidFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want int
	}{
		{"invalid format", []string{"--all", "--format", "xml"}, exitError},
		{"invalid config", []string{"--all", "--config", "/dev/null/bad"}, exitError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := run(tt.args)
			if got != tt.want {
				t.Errorf("run(%v) = %d, want %d", tt.args, got, tt.want)
			}
		})
	}
}
