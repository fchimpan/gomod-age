package reporter

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/fchimpan/gomod-age/internal/checker"
)

// ReportText writes a human-readable report to w.
func ReportText(w io.Writer, results *checker.Results) {
	if len(results.Violations) == 0 && len(results.Errors) == 0 && len(results.Skipped) == 0 {
		fmt.Fprintf(w, "All %d modules pass the minimum age check.\n", len(results.Passed))
		return
	}

	if len(results.Violations) > 0 {
		fmt.Fprintf(w, "VIOLATIONS (%d):\n", len(results.Violations))
		fmt.Fprintf(w, "%-50s %-12s %-22s %-10s %s\n", "MODULE", "VERSION", "PUBLISHED", "AGE", "REMAINING")
		fmt.Fprintln(w, strings.Repeat("-", 110))
		for _, v := range results.Violations {
			fmt.Fprintf(w, "%-50s %-12s %-22s %-10s %s\n",
				truncate(v.Module, 50),
				v.Version,
				v.PublishTime.Format(time.RFC3339),
				formatDuration(v.Age.Duration()),
				formatDuration(v.Remaining.Duration()),
			)
		}
		fmt.Fprintln(w)
	}

	if len(results.Errors) > 0 {
		fmt.Fprintf(w, "ERRORS (%d):\n", len(results.Errors))
		for _, e := range results.Errors {
			fmt.Fprintf(w, "  %s@%s: %s\n", e.Module, e.Version, e.Reason)
		}
		fmt.Fprintln(w)
	}

	if len(results.Skipped) > 0 {
		fmt.Fprintf(w, "SKIPPED (%d):\n", len(results.Skipped))
		for _, s := range results.Skipped {
			fmt.Fprintf(w, "  %s@%s: %s\n", s.Module, s.Version, s.Reason)
		}
		fmt.Fprintln(w)
	}

	fmt.Fprintf(w, "Summary: %d passed, %d violations, %d skipped, %d errors\n",
		len(results.Passed), len(results.Violations), len(results.Skipped), len(results.Errors))
}

func formatDuration(d time.Duration) string {
	if d <= 0 {
		return "0s"
	}
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	minutes := int(d.Minutes()) % 60
	if days > 0 {
		return fmt.Sprintf("%dd%dh", days, hours)
	}
	if hours > 0 {
		return fmt.Sprintf("%dh%dm", hours, minutes)
	}
	return fmt.Sprintf("%dm", minutes)
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}
