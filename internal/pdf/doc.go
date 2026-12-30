// Package pdf renders PDFs locally and offline with go-pdf/fpdf and embedded
// Noto Sans (SIL OFL, fonts/OFL.txt): the UPCA scorecard (spec §11) and any
// exported table. Text is measured before it is placed; a value shrinks to
// no less than 7 pt and then ends with an ellipsis, so nothing overflows.
package pdf

import (
	"bytes"
	"embed"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

//go:embed fonts/NotoSans-Regular.ttf
var notoRegular []byte

//go:embed fonts/NotoSans-Bold.ttf
var notoBold []byte

// assets holds upca-logo.png once `go run ./scripts/setlogo` has been run.
//
//go:embed assets
var assets embed.FS

// Font is the embedded family name.
const Font = "Noto"

// Brand colours (navy, muted text, rule lines, header fill).
var (
	Navy  = [3]int{31, 42, 85}
	Muted = [3]int{90, 100, 120}
	Rule  = [3]int{210, 216, 226}
	Band  = [3]int{238, 241, 247}
	Warn  = [3]int{176, 96, 0}
)

// Meta is printed in every page footer.
type Meta struct {
	Title      string
	Generated  time.Time
	AppVersion string
	FormulaSet string // "be_v1 (provisional)"
	LastSync   string // "" = never
	Theme      string // UI theme id; colours the scoresheet ("" = pavilion)
}

// Doc wraps fpdf with house styles.
type Doc struct {
	*fpdf.Fpdf
	Meta Meta
	// Compress may be turned off in tests so text can be asserted.
	compress bool
}

// New starts an A4 document with 12 mm margins (Q-D9).
func New(orientation string, m Meta) *Doc {
	f := fpdf.New(orientation, "mm", "A4", "")
	f.AddUTF8FontFromBytes(Font, "", notoRegular)
	f.AddUTF8FontFromBytes(Font, "B", notoBold)
	f.SetMargins(12, 12, 12)
	f.SetAutoPageBreak(false, 14)
	f.AliasNbPages("{nb}")
	f.SetTitle(m.Title, true)
	f.SetCreator("UPCA Cricket Summary "+m.AppVersion, true)
	d := &Doc{Fpdf: f, Meta: m, compress: true}
	f.SetFooterFunc(d.footer)
	return d
}

// SetCompress toggles stream compression (tests turn it off).
func (d *Doc) SetCompress(on bool) { d.compress = on; d.Fpdf.SetCompression(on) }

func (d *Doc) footer() {
	_, h := d.GetPageSize()
	l, _, r, _ := d.GetMargins()
	w, _ := d.GetPageSize()
	d.SetY(h - 10)
	d.SetDrawColor(Rule[0], Rule[1], Rule[2])
	d.Line(l, h-11, w-r, h-11)
	d.SetFont(Font, "", 7)
	d.SetTextColor(Muted[0], Muted[1], Muted[2])
	sync := d.Meta.LastSync
	if sync == "" {
		sync = "never"
	}
	left := fmt.Sprintf("Generated %s | App %s | Calculations: formula set %s | Last sync: %s",
		d.Meta.Generated.Format("02 Jan 2006 15:04"), d.Meta.AppVersion, d.Meta.FormulaSet, sync)
	d.CellFormat(w-l-r-30, 4, d.Fit(left, w-l-r-30, 7), "", 0, "L", false, 0, "")
	d.CellFormat(30, 4, fmt.Sprintf("Page %d of {nb}", d.PageNo()), "", 0, "R", false, 0, "")
	d.SetTextColor(0, 0, 0)
}

// ContentBottom is the lowest y content may reach.
func (d *Doc) ContentBottom() float64 {
	_, h := d.GetPageSize()
	return h - 14
}

// Usable is the width between margins.
func (d *Doc) Usable() float64 {
	w, _ := d.GetPageSize()
	l, _, r, _ := d.GetMargins()
	return w - l - r
}

// Fit returns s so that it fits width at the current font: it shrinks the
// font down to 7 pt and, if still too wide, truncates with an ellipsis. The
// caller's font size is changed when shrinking.
func (d *Doc) Fit(s string, width, base float64) string {
	style := "" // keep current style
	size := base
	d.SetFontSize(size)
	pad := 1.2
	for d.GetStringWidth(s)+pad > width && size > 7 {
		size -= 0.5
		d.SetFontSize(size)
	}
	if d.GetStringWidth(s)+pad <= width {
		return s
	}
	_ = style
	r := []rune(s)
	for len(r) > 1 && d.GetStringWidth(string(r)+"…")+pad > width {
		r = r[:len(r)-1]
	}
	return strings.TrimSpace(string(r)) + "…"
}

// Cell prints one fitted cell and restores the font size.
func (d *Doc) Cell(w, h float64, s string, align string, border string, fill bool, size float64) {
	t := d.Fit(s, w, size)
	d.CellFormat(w, h, t, border, 0, align, fill, 0, "")
	d.SetFontSize(size)
}

// Heading prints a section heading.
func (d *Doc) Heading(s string, size float64) {
	d.SetFont(Font, "B", size)
	d.SetTextColor(Navy[0], Navy[1], Navy[2])
	d.CellFormat(d.Usable(), size*0.5, s, "", 1, "L", false, 0, "")
	d.SetTextColor(0, 0, 0)
}

// Ensure starts a new page when fewer than need mm remain.
func (d *Doc) Ensure(need float64) bool {
	if d.GetY()+need > d.ContentBottom() {
		d.AddPage()
		return true
	}
	return false
}

// Logo draws the UPCA logo in a square of size mm, keeping its shape. It
// reports false, drawing nothing, when no logo file has been added.
func (d *Doc) Logo(x, y, size float64) bool {
	b, err := assets.ReadFile("assets/upca-logo.png")
	if err != nil {
		return false
	}
	opt := fpdf.ImageOptions{ImageType: "PNG"}
	info := d.RegisterImageOptionsReader("upca-logo", opt, bytes.NewReader(b))
	if info == nil || d.Err() || info.Width() <= 0 || info.Height() <= 0 {
		return false
	}
	w, h := size, size
	if info.Width() > info.Height() {
		h = size * info.Height() / info.Width()
	} else {
		w = size * info.Width() / info.Height()
	}
	d.ImageOptions("upca-logo", x+(size-w)/2, y+(size-h)/2, w, h, false, opt, 0, "")
	return true
}

// Dash is a figure as exports show it: "-" for zero ("0", "0.00", "+0.000")
// and for no value, otherwise the figure itself.
func Dash(v string) string {
	if v == "—" || v == "–" {
		return "-"
	}
	if f, err := strconv.ParseFloat(v, 64); err == nil && f == 0 {
		return "-"
	}
	return v
}

// TableCol is one column of a PDF table; headings and values are centred.
type TableCol struct {
	Label string
	Width float64 // mm
}

// Table draws rows with a header that repeats at the top of every page the
// table continues onto. title is repeated as "… (continued)".
func (d *Doc) Table(title string, cols []TableCol, rows [][]string, size float64) {
	rowH := size*0.5 + 1.6
	head := func(cont bool) {
		if title != "" {
			t := title
			if cont {
				t += " (continued)"
			}
			d.SetFont(Font, "B", size+1)
			d.SetTextColor(Navy[0], Navy[1], Navy[2])
			d.CellFormat(d.Usable(), rowH, t, "", 1, "L", false, 0, "")
		}
		d.SetFont(Font, "B", size)
		d.SetFillColor(Navy[0], Navy[1], Navy[2])
		d.SetTextColor(255, 255, 255)
		for _, c := range cols {
			d.Cell(c.Width, rowH, c.Label, "C", "", true, size)
		}
		d.Ln(rowH)
		d.SetTextColor(0, 0, 0)
		d.SetFont(Font, "", size)
	}
	// Keep the title and header with at least two rows (no orphan header).
	d.Ensure(rowH*4 + 2)
	head(false)
	d.SetDrawColor(Rule[0], Rule[1], Rule[2])
	for i, r := range rows {
		if d.GetY()+rowH > d.ContentBottom() {
			d.AddPage()
			head(true)
		}
		fill := i%2 == 1
		d.SetFillColor(Band[0], Band[1], Band[2])
		for j, c := range cols {
			v := ""
			if j < len(r) {
				v = r[j]
			}
			d.Cell(c.Width, rowH, v, "C", "B", fill, size)
		}
		d.Ln(rowH)
	}
	if len(rows) == 0 {
		d.SetTextColor(Muted[0], Muted[1], Muted[2])
		d.CellFormat(d.Usable(), rowH, "No rows match the filters.", "", 1, "L", false, 0, "")
		d.SetTextColor(0, 0, 0)
	}
}

// Bytes renders the document.
func (d *Doc) Bytes() ([]byte, error) {
	var buf bytes.Buffer
	if err := d.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
