package export

import (
	"bytes"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/upca/cricketsummary/internal/pdf"
)

// XLSX renders a table as an Excel workbook: title rows, styled frozen
// header, autofilter, numbers as numeric cells, sensible column widths.
// Cells are centred. A zero stays the number 0, so sums and sorting work,
// but its number format shows "-".
func XLSX(t Table) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "Data"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, err
	}
	titleStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true, Size: 14, Color: "1F2A55"}})
	subStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Size: 9, Color: "5A6478"}})
	headStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"1F2A55"}},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	centre := &excelize.Alignment{Horizontal: "center"}
	textStyle, _ := f.NewStyle(&excelize.Style{Alignment: centre})
	// numStyle keeps the figure's own number of decimals.
	numStyles := map[int]int{}
	numStyle := func(v string) int {
		_, frac, _ := strings.Cut(v, ".")
		id, ok := numStyles[len(frac)]
		if !ok {
			n := "0"
			if frac != "" {
				n += "." + strings.Repeat("0", len(frac))
			}
			format := n + ";-" + n + `;"-"`
			id, _ = f.NewStyle(&excelize.Style{Alignment: centre, CustomNumFmt: &format})
			numStyles[len(frac)] = id
		}
		return id
	}

	_ = f.SetCellValue(sheet, "A1", t.Title)
	_ = f.SetCellStyle(sheet, "A1", "A1", titleStyle)
	sub := t.Subtitle
	if !t.Generated.IsZero() {
		if sub != "" {
			sub += " · "
		}
		sub += "Generated " + t.Generated.Format("02 Jan 2006 15:04")
	}
	if t.Footnote != "" {
		sub += " · " + t.Footnote
	}
	_ = f.SetCellValue(sheet, "A2", sub)
	_ = f.SetCellStyle(sheet, "A2", "A2", subStyle)

	const headRow = 4
	for c, col := range t.Columns {
		cell, _ := excelize.CoordinatesToCellName(c+1, headRow)
		_ = f.SetCellValue(sheet, cell, col.Label)
		width := 10.0
		for _, r := range t.Rows {
			if c < len(r) && float64(len([]rune(r[c])))+2 > width {
				width = float64(len([]rune(r[c]))) + 2
			}
		}
		if float64(len(col.Label))+3 > width {
			width = float64(len(col.Label)) + 3
		}
		if width > 48 {
			width = 48
		}
		name, _ := excelize.ColumnNumberToName(c + 1)
		_ = f.SetColWidth(sheet, name, name, width)
	}
	last, _ := excelize.CoordinatesToCellName(len(t.Columns), headRow)
	first, _ := excelize.CoordinatesToCellName(1, headRow)
	_ = f.SetCellStyle(sheet, first, last, headStyle)

	for ri, row := range t.Rows {
		for c, v := range row {
			if c >= len(t.Columns) {
				break
			}
			cell, _ := excelize.CoordinatesToCellName(c+1, headRow+1+ri)
			if t.Columns[c].Numeric {
				if n, err := strconv.ParseInt(v, 10, 64); err == nil {
					_ = f.SetCellValue(sheet, cell, n)
					_ = f.SetCellStyle(sheet, cell, cell, numStyle(v))
					continue
				}
				if x, err := strconv.ParseFloat(v, 64); err == nil { // display value only; never used for computation
					_ = f.SetCellValue(sheet, cell, x)
					_ = f.SetCellStyle(sheet, cell, cell, numStyle(v))
					continue
				}
			}
			if t.Columns[c].figure() {
				v = pdf.Dash(v)
			}
			_ = f.SetCellValue(sheet, cell, v)
			_ = f.SetCellStyle(sheet, cell, cell, textStyle)
		}
	}
	end, _ := excelize.CoordinatesToCellName(len(t.Columns), headRow+len(t.Rows))
	if len(t.Rows) > 0 {
		_ = f.AutoFilter(sheet, first+":"+end, nil)
	}
	_ = f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: headRow, TopLeftCell: "A5", ActivePane: "bottomLeft"})
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
