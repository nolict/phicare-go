package bot

import (
	"regexp"
	"strings"

	"github.com/abib/phicare-go/internal/wa"
)

var labeledNumberLine = regexp.MustCompile(`(?i)^\s*(?:\[?\d+\]?\s*)?(?:nomor|number|no)\s*[:=]\s*(.+)$`)

// parseNumbers extracts unique normalized phone numbers from free-form text.
// When labeled lines (e.g. "Nomor: +62...") exist, only those lines are used
// so metadata such as dates in pasted bio output is not mistaken for numbers.
func parseNumbers(text string) []string {
	var labeled []string
	for _, line := range strings.Split(text, "\n") {
		m := labeledNumberLine.FindStringSubmatch(line)
		if len(m) < 2 {
			continue
		}
		labeled = append(labeled, wa.ExtractNumbers(m[1])...)
	}
	candidates := labeled
	if len(candidates) == 0 {
		candidates = wa.ExtractNumbers(text)
	}
	seen := make(map[string]bool, len(candidates))
	out := make([]string, 0, len(candidates))
	for _, number := range candidates {
		normalized := wa.NormalizeNumber(number)
		if seen[normalized] {
			continue
		}
		seen[normalized] = true
		out = append(out, normalized)
	}
	return out
}
