// Package export turns any list or report into a file: a registry of
// datasets builds a Table with every filtered row (not just the visible
// page), and writers render it as XLSX or PDF.
package export

import (
	"strings"
	"time"
)

// Column describes one table column. Every column is centred, and zero
// figures are shown as "-".
type Column struct {
	Label   string
	Weight  float64 // relative width
	Numeric bool    // plain numbers: XLSX writes numeric cells
	Figure  bool    // a figure that is not a plain number (overs, best bowling)
}

func (c Column) figure() bool { return c.Numeric || c.Figure }

// Table is a rectangular, already-formatted result. Cells are display
// strings; Numeric columns hold plain decimal numbers or "—".
type Table struct {
	Title     string
	Subtitle  string // filter summary
	Columns   []Column
	Rows      [][]string
	Generated time.Time
	Footnote  string // e.g. formula set "be_v1 (provisional)"
}

// FileName builds a safe file name: letters, digits, space, _ and -, under
// 120 characters (spec §11.1).
func FileName(parts ...string) string {
	var b strings.Builder
	for i, p := range parts {
		if i > 0 {
			b.WriteByte('_')
		}
		for _, r := range strings.TrimSpace(p) {
			switch {
			case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
				b.WriteRune(r)
			case r == ' ':
				b.WriteByte('_')
			}
		}
	}
	s := strings.Trim(b.String(), "_")
	for strings.Contains(s, "__") {
		s = strings.ReplaceAll(s, "__", "_")
	}
	if len(s) > 110 {
		s = s[:110]
	}
	if s == "" {
		s = "UPCA_export"
	}
	return s
}
