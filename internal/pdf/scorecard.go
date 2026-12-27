package pdf

import (
	"strings"

	"github.com/upca/cricketsummary/internal/query"
)

// StatusLabel is the banner for a match that is not finalized (§11.3).
func StatusLabel(status string) string {
	switch status {
	case "draft":
		return "DRAFT"
	case "in_progress":
		return "IN PROGRESS"
	case "completed":
		return "COMPLETED – NOT FINALIZED"
	}
	return ""
}

// FileName is the suggested scorecard name (spec §11.1):
// UPCA_Match_<TeamA>_vs_<TeamB>_<YYYY-MM-DD>.pdf, short names when long.
func FileName(sc *query.Scorecard) string {
	a, b := sc.Match.TeamA.Name, sc.Match.TeamB.Name
	if len(a)+len(b) > 70 {
		if sc.Match.TeamAShort != nil && *sc.Match.TeamAShort != "" {
			a = *sc.Match.TeamAShort
		}
		if sc.Match.TeamBShort != nil && *sc.Match.TeamBShort != "" {
			b = *sc.Match.TeamBShort
		}
	}
	clean := func(s string) string {
		var out strings.Builder
		for _, r := range s {
			switch {
			case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
				out.WriteRune(r)
			case r == ' ':
				out.WriteByte('_')
			}
		}
		return strings.Trim(out.String(), "_")
	}
	name := "UPCA_Match_" + clean(a) + "_vs_" + clean(b) + "_" + sc.Match.MatchDate
	if len(name) > 115 {
		name = name[:115]
	}
	return name + ".pdf"
}
