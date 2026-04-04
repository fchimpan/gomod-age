package reporter

import (
	"encoding/json"
	"io"

	"github.com/fchimpan/gomod-age/internal/checker"
)

// ReportJSON writes a JSON report to w.
func ReportJSON(w io.Writer, results *checker.Results) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(results)
}
