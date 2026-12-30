package export

import (
	"github.com/upca/cricketsummary/internal/pdf"
)

// PDFMeta is the footer information for exported tables.
type PDFMeta = pdf.Meta

// PDF renders a table on A4 (landscape when it has more than 7 columns)
// with a title block, repeated column headers and page footers.
func PDF(t Table, meta PDFMeta, compress bool) ([]byte, error) {
	orient := "P"
	if len(t.Columns) > 7 {
		orient = "L"
	}
	meta.Title = t.Title
	meta.Generated = t.Generated
	d := pdf.New(orient, meta)
	d.SetCompress(compress)
	d.AddPage()
	const logo = 13.0
	d.Logo(d.GetX()+d.Usable()-logo, d.GetY(), logo)
	d.SetFont(pdf.Font, "B", 9)
	d.SetTextColor(pdf.Muted[0], pdf.Muted[1], pdf.Muted[2])
	d.CellFormat(d.Usable(), 5, "UTTAR PRADESH CRICKET ASSOCIATION", "", 1, "L", false, 0, "")
	d.Heading(t.Title, 15)
	d.SetFont(pdf.Font, "", 8.5)
	d.SetTextColor(pdf.Muted[0], pdf.Muted[1], pdf.Muted[2])
	if t.Subtitle != "" {
		d.MultiCell(d.Usable(), 4.2, t.Subtitle, "", "L", false)
	}
	if t.Footnote != "" {
		d.MultiCell(d.Usable(), 4.2, t.Footnote, "", "L", false)
	}
	d.SetTextColor(0, 0, 0)
	d.Ln(3)
	total := 0.0
	for _, c := range t.Columns {
		w := c.Weight
		if w <= 0 {
			w = 1
		}
		total += w
	}
	cols := make([]pdf.TableCol, len(t.Columns))
	for i, c := range t.Columns {
		w := c.Weight
		if w <= 0 {
			w = 1
		}
		cols[i] = pdf.TableCol{Label: c.Label, Width: d.Usable() * w / total}
	}
	d.Table("", cols, dashed(t), 8.5)
	return d.Bytes()
}

// dashed is the table's rows with "-" for every zero figure.
func dashed(t Table) [][]string {
	out := make([][]string, len(t.Rows))
	for i, r := range t.Rows {
		out[i] = append([]string(nil), r...)
		for j := range out[i] {
			if j < len(t.Columns) && t.Columns[j].figure() {
				out[i][j] = pdf.Dash(out[i][j])
			}
		}
	}
	return out
}
