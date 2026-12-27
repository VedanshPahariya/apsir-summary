package pdf

import (
	_ "embed"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/upca/cricketsummary/internal/formulas"
	"github.com/upca/cricketsummary/internal/query"
)

// The scoresheet uses the app's own type: Barlow for text and Barlow
// Condensed for headings and figures (SIL OFL, fonts/OFL-Barlow.txt).

//go:embed fonts/Barlow-Regular.ttf
var barlowRegular []byte

//go:embed fonts/Barlow-SemiBold.ttf
var barlowSemiBold []byte

//go:embed fonts/BarlowCondensed-Regular.ttf
var condRegular []byte

//go:embed fonts/BarlowCondensed-SemiBold.ttf
var condSemiBold []byte

//go:embed fonts/BarlowCondensed-Bold.ttf
var condBold []byte

const (
	fText    = "Barlow"      // "" regular, "B" semibold
	fCond    = "BarlowCond"  // "" regular, "B" semibold
	fDisplay = "BarlowTitle" // "B" bold
)

type rgb [3]int

// palette is one app theme on white paper (frontend/src/index.css).
type palette struct{ brand, soft, line, accent rgb }

var palettes = map[string]palette{
	"pavilion":    {rgb{21, 59, 46}, rgb{228, 236, 230}, rgb{43, 90, 73}, rgb{200, 161, 58}},
	"stadium":     {rgb{16, 38, 74}, rgb{225, 232, 244}, rgb{40, 71, 119}, rgb{233, 162, 27}},
	"redball":     {rgb{38, 42, 47}, rgb{235, 233, 230}, rgb{68, 74, 82}, rgb{179, 38, 45}},
	"floodlights": {rgb{34, 49, 66}, rgb{227, 232, 238}, rgb{52, 70, 91}, rgb{240, 180, 60}},
}

var (
	ink     = rgb{24, 32, 28}
	soft    = rgb{88, 98, 92}
	rule    = rgb{190, 198, 190}
	blocked = rgb{244, 245, 242}
	white   = rgb{255, 255, 255}
)

// Sheet measurements in mm at scale 1, where text is 7 pt (the smallest size
// used). The whole sheet is scaled by sheet.k.
const (
	pageW, pageH = 297.0, 210.0
	margin       = 5.5
	footH        = 4.5 // page footer, not scaled
	titleBarH    = 6.4
	lineH        = 4.5
	barH         = 5.0
	capH         = 3.3
	rowH         = 3.25
	gapH         = 1.1
	textPt       = 7.0

	batRows, bowlRows, fowCols = 12, 10, 10
)

const maxScale = 1.3

type sheet struct {
	*Doc
	sc *query.Scorecard
	p  palette
	k  float64 // scale
	// notes are comments that did not fit their box, printed at the end.
	notes [][2]string
}

// Scorecard renders the match as the UPCA scoresheet: the same blocks, order,
// colours and type as the on-screen form (match details; each innings with
// batting, bowlers, batter milestones, extras, team milestones, totals, fall
// of wickets and comments; then result and officials). It is one A4
// landscape page, like the paper card. When the match needs more room (extra
// rows, long comments, 3rd and 4th innings) every innings gets its own page.
func Scorecard(sc *query.Scorecard, meta Meta, compress bool) ([]byte, error) {
	m := sc.Match
	meta.Title = fmt.Sprintf("%s vs %s, %s", m.TeamA.Name, m.TeamB.Name, m.MatchDate)
	d := New("L", meta)
	d.SetCompress(compress)
	d.AddUTF8FontFromBytes(fText, "", barlowRegular)
	d.AddUTF8FontFromBytes(fText, "B", barlowSemiBold)
	d.AddUTF8FontFromBytes(fCond, "", condRegular)
	d.AddUTF8FontFromBytes(fCond, "B", condSemiBold)
	d.AddUTF8FontFromBytes(fDisplay, "B", condBold)
	d.SetMargins(margin, margin, margin)
	p, ok := palettes[meta.Theme]
	if !ok {
		p = palettes["pavilion"]
		if meta.Theme == "dark" {
			p = palettes["floodlights"]
		}
	}
	s := &sheet{Doc: d, sc: sc, p: p, k: 1}
	d.SetFooterFunc(s.pageFooter)
	d.SetCellMargin(0)

	inns := sheetInnings(sc)
	avail := pageH - 2*margin - footH
	total := headH() + resultH()
	fits := len(inns) == 2
	for i := range inns {
		total += s.inningsH(&inns[i])
		fits = fits && s.commentsFit(&inns[i])
	}
	if fits && total <= avail {
		s.k = math.Min(maxScale, avail/total)
		d.AddPage()
		y := s.head(margin)
		for i := range inns {
			y = s.innings(&inns[i], y)
		}
		y = s.result(y)
		s.frame(margin, y)
	} else {
		// One innings per page, as large as the fullest page allows.
		worst := 0.0
		for i := range inns {
			h := headH() + s.inningsH(&inns[i])
			if i == len(inns)-1 {
				h += resultH()
			}
			worst = math.Max(worst, h)
		}
		s.k = math.Min(maxScale, avail/worst)
		for i := range inns {
			d.AddPage()
			y := s.innings(&inns[i], s.head(margin))
			if i == len(inns)-1 {
				y = s.result(y)
			}
			s.frame(margin, y)
		}
	}
	s.printNotes()
	return d.Bytes()
}

// sheetInnings returns the innings to draw. The form always shows two, so
// one that has not started is a blank block for the side that will bat.
func sheetInnings(sc *query.Scorecard) []query.InningsView {
	m := sc.Match
	other := func(id string) query.Ref {
		if id == m.TeamA.ID {
			return m.TeamB
		}
		return m.TeamA
	}
	first := m.TeamA
	if m.TossWinner != nil {
		first = *m.TossWinner
		if m.TossDecision != nil && *m.TossDecision == "bowl" {
			first = other(first.ID)
		}
	}
	out := []query.InningsView{}
	for n := 1; n <= 4; n++ {
		var found *query.InningsView
		for i := range sc.Innings {
			if sc.Innings[i].InningsNumber == n {
				found = &sc.Innings[i]
			}
		}
		switch {
		case found != nil:
			out = append(out, *found)
			if n == 1 {
				first = found.BattingTeam
			}
		case n <= 2:
			bat := first
			if n == 2 {
				bat = other(first.ID)
			}
			out = append(out, query.InningsView{InningsNumber: n, BattingTeam: bat, BowlingTeam: other(bat.ID), Status: "not_started"})
		}
	}
	return out
}

// ── Heights at scale 1 ─────────────────────────────────────────────────

func headH() float64   { return titleBarH + 2*lineH + 0.8 }
func resultH() float64 { return 2*lineH + 1.4 }

func tableRows(iv *query.InningsView) int {
	return max(1+max(batRows, len(iv.Batting)), 1+max(bowlRows, len(iv.Bowling))+2)
}

// fowBlocks is how many grids of ten wickets the fall of wickets needs.
func fowBlocks(iv *query.InningsView) int {
	n := fowCols
	for _, f := range iv.FallOfWickets {
		n = max(n, f.WicketNumber)
	}
	return (n + fowCols - 1) / fowCols
}

func milestoneBatters(iv *query.InningsView) []query.BattingView {
	var out []query.BattingView
	for _, b := range iv.Batting {
		if len(b.Milestones) > 0 || (!b.DidNotBat && b.Runs >= 50) {
			out = append(out, b)
		}
	}
	return out
}

func bandH(iv *query.InningsView) float64 {
	h := 2*capH + gapH + 5*rowH                                 // extras and team milestones
	h = math.Max(h, capH+float64(4*fowBlocks(iv))*rowH+2*lineH) // fall of wickets and the innings line
	h = math.Max(h, 5.8*rowH+lineH)                             // totals box and innings time
	n := float64(2 + max(1, len(milestoneBatters(iv))))         // batter milestones
	return math.Max(h, capH+n*rowH)
}

func (s *sheet) inningsH(iv *query.InningsView) float64 {
	return barH + lineH + 0.6 + capH + float64(tableRows(iv))*rowH + gapH + bandH(iv) + gapH
}

// Column edges of the lower band: batter milestones, extras and team
// milestones, totals, fall of wickets, comments.
func (s *sheet) band() (x [5]float64, w [5]float64) {
	const g = 3.0
	inner := pageW - 2*margin - 2*pad
	share := [5]float64{.2, .255, .145, .275, .125}
	at := margin + pad
	for i := range share {
		w[i] = (inner - 4*g) * share[i]
		x[i] = at
		at += w[i] + g
	}
	return x, w
}

const pad = 2.2

func (s *sheet) commentLines(iv *query.InningsView) []string {
	if iv.Comments == nil || strings.TrimSpace(*iv.Comments) == "" {
		return nil
	}
	_, w := s.band()
	s.SetFont(s.family(*iv.Comments, fText), "", textPt*s.k)
	var out []string
	for _, para := range strings.Split(strings.ReplaceAll(*iv.Comments, "\r", ""), "\n") {
		if strings.TrimSpace(para) == "" {
			out = append(out, "")
			continue
		}
		out = append(out, s.SplitText(para, w[4]-2)...)
	}
	return out
}

func (s *sheet) commentRoom(iv *query.InningsView) int {
	return int((bandH(iv) - capH - 1.2) / 2.95)
}

func (s *sheet) commentsFit(iv *query.InningsView) bool {
	return len(s.commentLines(iv)) <= s.commentRoom(iv)
}

// ── Drawing ────────────────────────────────────────────────────────────

func (s *sheet) color(c rgb) { s.SetTextColor(c[0], c[1], c[2]) }
func (s *sheet) fill(c rgb)  { s.SetFillColor(c[0], c[1], c[2]) }
func (s *sheet) draw(c rgb, w float64) {
	s.SetDrawColor(c[0], c[1], c[2])
	s.SetLineWidth(w)
}

// family falls back to Noto Sans for a value with letters Barlow lacks.
func (s *sheet) family(v, fam string) string {
	for _, r := range v {
		if r > 0x17F && (r < 0x2010 || r > 0x2026) && r != 0x20B9 {
			return Font
		}
	}
	return fam
}

// put prints v in a box, vertically centred. Text that is too wide switches
// to the condensed cut and only then ends with an ellipsis; it is never
// smaller than 7 pt.
func (s *sheet) put(x, y, w, h float64, v, align, fam, style string, pt float64, c rgb) {
	if v == "" {
		return
	}
	pt *= s.k
	f := s.family(v, fam)
	s.SetFont(f, style, pt)
	if s.GetStringWidth(v) > w {
		if f != Font {
			f = fCond
			s.SetFont(f, style, pt)
		}
		for s.GetStringWidth(v) > w && pt > textPt {
			pt = math.Max(textPt, pt-0.25)
			s.SetFontSize(pt)
		}
		if s.GetStringWidth(v) > w {
			r := []rune(v)
			for len(r) > 1 && s.GetStringWidth(string(r)+"…") > w {
				r = r[:len(r)-1]
			}
			v = strings.TrimSpace(string(r)) + "…"
		}
	}
	s.color(c)
	s.SetXY(x, y)
	s.CellFormat(w, h, v, "", 0, align+"M", false, 0, "")
}

// blank is one labelled blank on the form: the label, then the value on a
// ruled line.
func (s *sheet) blank(x, y, w float64, label, value, align string) {
	h := lineH * s.k
	s.SetFont(fText, "", textPt*s.k)
	lw := 0.0
	if label != "" {
		lw = s.GetStringWidth(label) + 1.6*s.k
		s.put(x, y, lw, h, label, "L", fText, "", textPt, soft)
	}
	s.draw(rule, 0.15)
	s.Line(x+lw, y+h-0.7*s.k, x+w, y+h-0.7*s.k)
	s.put(x+lw+0.6, y, w-lw-1.2, h, value, align, fText, "B", textPt+0.4, ink)
}

type field struct {
	label, value string
	share        float64
	align        string
}

// blanks lays out one row of the form's labelled blanks.
func (s *sheet) blanks(y float64, fs []field) float64 {
	const g = 4.0
	total := 0.0
	for _, f := range fs {
		total += f.share
	}
	inner := pageW - 2*margin - 2*pad - g*float64(len(fs)-1)
	x := margin + pad
	for _, f := range fs {
		w := inner * f.share / total
		a := f.align
		if a == "" {
			a = "L"
		}
		s.blank(x, y, w, f.label, f.value, a)
		x += w + g
	}
	return y + lineH*s.k
}

func (s *sheet) caption(x, y, w float64, title, aside string) float64 {
	h := capH * s.k
	s.put(x, y, w, h, title, "L", fCond, "B", textPt+1, ink)
	if aside != "" {
		s.put(x+w*.35, y, w*.65, h, aside, "R", fText, "", textPt, soft)
	}
	return y + h
}

// cell is one square of a ruled grid.
type cell struct {
	v     string
	w     float64 // mm
	align string  // L, R or C
	kind  byte    // 0 value, 'h' header, 'n' row number, 'b' blocked, 'd' dark, 'm' muted, 's' strong
}

func (s *sheet) row(x, y float64, cs []cell) float64 {
	h := rowH * s.k
	for _, c := range cs {
		fam, style, pt, col := fText, "", textPt, ink
		bg := white
		switch c.kind {
		case 'h':
			fam, style, pt, bg = fCond, "B", textPt+0.3, s.p.soft
		case 'd':
			fam, style, pt, col, bg = fCond, "B", textPt+0.3, white, s.p.brand
		case 'n', 'm':
			col = soft
		case 'b':
			bg = blocked
		case 's':
			style = "B"
		}
		s.fill(bg)
		s.draw(rule, 0.15)
		s.Rect(x, y, c.w, h, "FD")
		a := c.align
		if a == "" {
			a = "L"
		}
		in := 0.8
		if c.w < 7 {
			in = 0.35 // narrow number columns
		}
		s.put(x+in, y, c.w-2*in, h, c.v, a, fam, style, pt, col)
		x += c.w
	}
	return y + h
}

func (s *sheet) frame(top, bottom float64) {
	s.draw(rule, 0.25)
	s.Rect(margin, top, pageW-2*margin, bottom-top, "D")
}

func (s *sheet) head(y float64) float64 {
	m := s.sc.Match
	h := titleBarH * s.k
	x, w := margin+pad, pageW-2*margin-2*pad
	s.put(x, y+0.3*s.k, w*.5, 3.5*s.k, "Uttar Pradesh Cricket Association", "L", fDisplay, "B", 11, s.p.brand)
	s.put(x, y+3.75*s.k, w*.5, 2.4*s.k, "Affiliated to the Board of Control for Cricket in India", "L", fText, "", textPt, soft)
	s.put(x+w*.5, y+0.3*s.k, w*.5, 3.5*s.k, "Match summary sheet", "R", fText, "", textPt+1, soft)
	var flags []string
	if l := StatusLabel(m.Status); l != "" {
		flags = append(flags, l)
	}
	if s.sc.HasUnsyncedChanges {
		flags = append(flags, "Contains changes not yet synced")
	}
	s.put(x+w*.5, y+3.75*s.k, w*.5, 2.4*s.k, strings.Join(flags, "  |  "), "R", fText, "B", textPt, rgb(Warn))
	y += h
	s.draw(rule, 0.15)
	s.Line(margin, y, pageW-margin, y)
	overs := "Unlimited"
	if m.OversPerInnings != nil {
		overs = strconv.Itoa(*m.OversPerInnings)
	}
	y = s.blanks(y, []field{{"Tournament", m.Tournament.Name, 1.15, ""}, {"Match", m.TeamA.Name + "  vs  " + m.TeamB.Name, 1.6, ""}, {"Overs match", overs, .4, "R"}})
	y = s.blanks(y, []field{{"Toss won by", name(m.TossWinner), 1.1, ""}, {"Decided to", title(text(m.TossDecision)), .6, ""}, {"On date", date(m.MatchDate), .7, ""},
		{"at", clock(m.MatchTime), .45, ""}, {"Ground", name(m.Ground), 1.4, ""}, {"Match no.", text(m.MatchNumber), .5, ""}})
	return y + 0.8*s.k
}

func (s *sheet) innings(iv *query.InningsView, y float64) float64 {
	k := s.k
	x, w := margin+pad, pageW-2*margin-2*pad
	sum := iv.Summary

	// The dark innings bar.
	s.fill(s.p.brand)
	s.Rect(margin, y, pageW-2*margin, barH*k, "F")
	s.put(x, y, 26*k, barH*k, ordinal(iv.InningsNumber)+" innings", "L", fDisplay, "B", 10.5, white)
	s.put(x+24*k, y, 18*k, barH*k, "Innings of", "L", fText, "", textPt, rgb{205, 215, 210})
	s.put(x+38*k, y, w*.5, barH*k, iv.BattingTeam.Name, "L", fText, "B", 8.5, white)
	if iv.ID != "" {
		s.put(x+w*.7, y, w*.3, barH*k, fmt.Sprintf("%s/%s  (%s ov)", shown(sum.GrandTotal), shown(sum.ComputedWickets), sum.OversForRate.Overs), "R", fDisplay, "B", 10.5, white)
	}
	y += barH * k
	y = s.blanks(y, []field{{"Started at", clock(iv.StartedAt), .8, ""}, {"Finished at", clock(iv.FinishedAt), .8, ""}, {"Captain", name(iv.Captain), 1.2, ""},
		{"Wicket keeper", name(iv.Wicketkeeper), 1.3, ""}, {"Innings", state(iv), 1.1, ""}})
	y += 0.6 * k

	// Batting and bowlers side by side.
	const g = 3.0
	bw := (w - g) * .62
	y1 := s.batting(iv, x, y, bw)
	y2 := s.bowling(iv, x+bw+g, y, w-g-bw)
	y = math.Max(math.Max(y1, y2), y+(capH+float64(tableRows(iv))*rowH)*k) + gapH*k
	s.lowerBand(iv, y)
	y += (bandH(iv) + gapH) * k
	s.draw(s.p.brand, 0.4)
	s.Line(margin, y, pageW-margin, y)
	return y
}

func (s *sheet) batting(iv *query.InningsView, x, y, w float64) float64 {
	y = s.caption(x, y, w, "Batting", iv.BattingTeam.Name)
	c := []float64{.03, .235, .125, .185, .185, .055, .05, .05, .0425, .0425}
	for i := range c {
		c[i] *= w
	}
	y = s.row(x, y, []cell{{"", c[0], "", 'h'}, {"Batter", c[1], "", 'h'}, {"How out", c[2], "", 'h'}, {"Fielder", c[3], "", 'h'}, {"Bowler", c[4], "", 'h'},
		{"Runs", c[5], "R", 'h'}, {"Min", c[6], "R", 'h'}, {"Balls", c[7], "R", 'h'}, {"4s", c[8], "R", 'h'}, {"6s", c[9], "R", 'h'}})
	for i := 0; i < max(batRows, len(iv.Batting)); i++ {
		no := cell{strconv.Itoa(i+1) + ")", c[0], "R", 'n'}
		if i >= len(iv.Batting) {
			y = s.row(x, y, []cell{no, {"", c[1], "", 0}, {"", c[2], "", 0}, {"", c[3], "", 0}, {"", c[4], "", 0}, {"", c[5], "", 0}, {"", c[6], "", 0}, {"", c[7], "", 0}, {"", c[8], "", 0}, {"", c[9], "", 0}})
			continue
		}
		b := iv.Batting[i]
		if b.DidNotBat || b.HowOut == nil {
			y = s.row(x, y, []cell{no, {b.Player.Name, c[1], "", 0}, {"Did not bat", c[2], "", 'm'}, {"", c[3], "", 'b'}, {"", c[4], "", 'b'}, {"", c[5], "", 0}, {"", c[6], "", 0}, {"", c[7], "", 0}, {"", c[8], "", 0}, {"", c[9], "", 0}})
			continue
		}
		fielder := name(b.Fielder)
		if fielder == "" && text(b.FielderName) != "" {
			fielder = *b.FielderName + " (sub)"
		}
		y = s.row(x, y, []cell{no, {b.Player.Name, c[1], "", 0}, {b.HowOut.Name, c[2], "", 0}, {fielder, c[3], "", 0}, {name(b.Bowler), c[4], "", 0},
			{strconv.Itoa(b.Runs), c[5], "R", 's'}, {count(b.Minutes), c[6], "R", 0}, {count(b.Balls), c[7], "R", 0}, {some(b.Fours), c[8], "R", 0}, {some(b.Sixes), c[9], "R", 0}})
	}
	return y
}

func (s *sheet) bowling(iv *query.InningsView, x, y, w float64) float64 {
	y = s.caption(x, y, w, "Bowlers", iv.BowlingTeam.Name)
	c := []float64{.05, .335, .08, .065, .08, .065, .07, .065, .19}
	for i := range c {
		c[i] *= w
	}
	y = s.row(x, y, []cell{{"", c[0], "", 'h'}, {"Bowler", c[1], "", 'h'}, {"O", c[2], "R", 'h'}, {"M", c[3], "R", 'h'}, {"R", c[4], "R", 'h'}, {"W", c[5], "R", 'h'},
		{"WD", c[6], "R", 'h'}, {"NB", c[7], "R", 'h'}, {"Bowler type", c[8], "", 'h'}})
	for i := 0; i < max(bowlRows, len(iv.Bowling)); i++ {
		r := []cell{{strconv.Itoa(i+1) + ")", c[0], "R", 'n'}, {"", c[1], "", 0}, {"", c[2], "R", 0}, {"", c[3], "R", 0}, {"", c[4], "R", 0}, {"", c[5], "R", 0}, {"", c[6], "R", 0}, {"", c[7], "R", 0}, {"", c[8], "", 0}}
		if i < len(iv.Bowling) {
			b := iv.Bowling[i]
			for j, v := range []string{b.Player.Name, b.Overs.Overs, strconv.Itoa(b.Maidens), strconv.Itoa(b.RunsConceded), strconv.Itoa(b.Wickets), strconv.Itoa(b.Wides), strconv.Itoa(b.NoBalls), name(b.BowlingType)} {
				r[j+1].v = v
			}
			r[5].kind = 's'
		}
		y = s.row(x, y, r)
	}
	y = s.row(x, y, []cell{{"", c[0], "", 0}, {"Bowling extras & other dismissals", c[1] + c[2] + c[3], "", 'm'}, {shown(iv.BowlingExtras.Runs), c[4], "R", 0}, {shown(iv.BowlingExtras.Wickets), c[5], "R", 0}, {"", c[6] + c[7] + c[8], "", 0}})
	ov := ""
	if iv.BowlingTotals.Overs != nil {
		ov = iv.BowlingTotals.Overs.Overs
	}
	return s.row(x, y, []cell{{"", c[0], "", 0}, {"Totals", c[1], "", 's'}, {ov, c[2], "R", 's'}, {"", c[3], "", 0}, {shown(iv.BowlingTotals.Runs), c[4], "R", 's'}, {shown(iv.BowlingTotals.Wickets), c[5], "R", 's'}, {"", c[6] + c[7] + c[8], "", 0}})
}

func (s *sheet) lowerBand(iv *query.InningsView, top float64) {
	k := s.k
	x, w := s.band()

	// Batter milestones: 50 and 100, and any further ones that were entered.
	y := s.caption(x[0], top, w[0], "Batter milestones", "")
	bats := milestoneBatters(iv)
	marks := []int{50, 100}
	for _, b := range bats {
		for _, m := range b.Milestones {
			marks = addMark(marks, m.MilestoneRuns)
		}
	}
	nw := w[0] * .45
	cw := (w[0] - nw) / float64(2*len(marks))
	r1, r2 := []cell{{"", nw, "", 'h'}}, []cell{{"", nw, "", 'h'}}
	for _, m := range marks {
		r1 = append(r1, cell{strconv.Itoa(m), 2 * cw, "C", 'h'})
		r2 = append(r2, cell{"Min", cw, "R", 'h'}, cell{"Balls", cw, "R", 'h'})
	}
	y = s.row(x[0], y, r1)
	y = s.row(x[0], y, r2)
	s.fill(s.p.soft)
	s.Rect(x[0], y-2*rowH*k, nw, 2*rowH*k, "FD")
	s.put(x[0]+0.8, y-2*rowH*k, nw-1.6, 2*rowH*k, "Batter", "L", fCond, "B", textPt+0.3, ink)
	for i := 0; i < max(1, len(bats)); i++ {
		r := []cell{{"", nw, "", 0}}
		var ms []query.MilestoneView
		if i < len(bats) {
			r[0].v, ms = bats[i].Player.Name, bats[i].Milestones
		}
		y = s.row(x[0], y, append(r, milestoneCells(marks, ms, cw)...))
	}

	// Extras, then team milestones.
	y = s.caption(x[1], top, w[1], "Extras", "")
	q := w[1] / 4
	y = s.row(x[1], y, []cell{{"Byes", q, "R", 'h'}, {"Leg byes", q, "R", 'h'}, {"Wides", q, "R", 'h'}, {"No balls", q, "R", 'h'}})
	e := iv.Extras
	y = s.row(x[1], y, []cell{{some(e.Byes), q, "R", 0}, {some(e.LegByes), q, "R", 0}, {some(e.Wides), q, "R", 0}, {some(e.NoBalls), q, "R", 0}})
	y = s.caption(x[1], y+gapH*k, w[1], "Team milestones", "")
	marks = []int{50, 100, 150, 200, 250, 300}
	for _, m := range iv.TeamMilestones {
		marks = addMark(marks, m.MilestoneRuns)
	}
	cw = w[1] / float64(2*len(marks))
	r1, r2 = nil, nil
	for _, m := range marks {
		r1 = append(r1, cell{strconv.Itoa(m) + " runs in", 2 * cw, "C", 'h'})
		r2 = append(r2, cell{"Min", cw, "R", 'h'}, cell{"Balls", cw, "R", 'h'})
	}
	y = s.row(x[1], y, r1)
	y = s.row(x[1], y, r2)
	s.row(x[1], y, milestoneCells(marks, iv.TeamMilestones, cw))

	s.totals(iv, x[2], top, w[2])
	s.wickets(iv, x[3], top, w[3])

	// Comments.
	y = s.caption(x[4], top, w[4], "Comments", "")
	s.fill(white)
	s.draw(rule, 0.15)
	s.Rect(x[4], y, w[4], (bandH(iv)-capH)*k, "FD")
	lines := s.commentLines(iv)
	if room := s.commentRoom(iv); len(lines) > room {
		s.notes = append(s.notes, [2]string{ordinal(iv.InningsNumber) + " innings", *iv.Comments})
		lines = append(lines[:room-1:room-1], "Continued on the last page")
	}
	for i, l := range lines {
		s.put(x[4]+1, y+(0.6+float64(i)*2.95)*k, w[4]-1.6, 2.95*k, l, "L", fText, "", textPt, ink)
	}
}

// totals is the form's dark totals box, with the innings time under it.
func (s *sheet) totals(iv *query.InningsView, x, y, w float64) {
	k := s.k
	sum := iv.Summary
	h := (bandH(iv) - lineH) * k
	s.fill(s.p.brand)
	s.RoundedRect(x, y, w, h, 1, "1234", "F")
	in := 2.0 * k
	line := h * .2
	for i, r := range [][2]string{{"Runs scored by bat", shown(sum.RunsByBat)}, {"Extra total", shown(sum.ExtrasTotal)}, {"Penalty runs", some(iv.Extras.PenaltyRuns)}} {
		ly := y + 0.4*k + float64(i)*line
		s.put(x+in, ly, w*.65, line, r[0], "L", fCond, "B", 8, white)
		s.put(x+w*.6, ly, w*.4-in, line, r[1], "R", fCond, "B", 9, white)
		s.draw(s.p.line, 0.15)
		s.Line(x+in, ly+line, x+w-in, ly+line)
	}
	gy := y + 0.4*k + 3*line
	gh := h - 0.4*k - 3*line
	s.fill(s.p.accent)
	s.Rect(x+in, gy+gh*.2, 0.7*k, gh*.6, "F")
	s.put(x+in+2*k, gy, w*.5-in-2*k, gh, "Grand total", "L", fDisplay, "B", 10, white)
	total := shown(sum.GrandTotal)
	if iv.ID != "" {
		total += "/" + shown(sum.ComputedWickets)
	}
	s.put(x+w*.5, gy, w*.5-in, gh, total, "R", fDisplay, "B", 17, white)

	mins := count(iv.DurationMinutes)
	if mins == "" && !sum.DurationFromTimes.Null {
		mins = sum.DurationFromTimes.Display
	}
	if mins != "" {
		mins += " mins"
	}
	s.blank(x, y+h, w, "Total innings time", mins, "R")
}

func (s *sheet) wickets(iv *query.InningsView, x, y, w float64) {
	y = s.caption(x, y, w, "Fall of wickets", "OG Bat is the outgoing batter's number on the card")
	by := map[int]query.FOWView{}
	for _, f := range iv.FallOfWickets {
		by[f.WicketNumber] = f
	}
	lw := w * .13
	cw := (w - lw) / fowCols
	for block := 0; block < fowBlocks(iv); block++ {
		rows := [][]cell{{{"FOW", lw, "", 'd'}}, {{"Score", lw, "", 'd'}}, {{"OG Bat", lw, "", 'd'}}, {{"Over", lw, "", 'd'}}}
		for i := block*fowCols + 1; i <= (block+1)*fowCols; i++ {
			var v [3]string
			if f, ok := by[i]; ok {
				v[0], v[1] = strconv.Itoa(f.Score), count(f.OGBat)
				if f.Over != nil {
					v[2] = f.Over.Overs
				}
			}
			rows[0] = append(rows[0], cell{strconv.Itoa(i), cw, "C", 'h'})
			for j := range v {
				rows[j+1] = append(rows[j+1], cell{v[j], cw, "C", 0})
			}
		}
		for _, r := range rows {
			y = s.row(x, y, r)
		}
	}
	sum := iv.Summary
	const g = 4.0
	half := (w - g) / 2
	overs, wkts := sum.OversForRate.Overs, count(iv.EnteredWickets)
	if iv.EnteredOvers != nil {
		overs = iv.EnteredOvers.Overs
	}
	if wkts == "" && iv.ID != "" {
		wkts = shown(sum.ComputedWickets)
	}
	unit := func(v, u string) string {
		if v == "" {
			return ""
		}
		return v + " " + u
	}
	s.blank(x, y, half, "In", unit(overs, "overs"), "R")
	s.blank(x+half+g, y, half, "For", unit(wkts, "wkts"), "R")
	y += lineH * s.k
	s.blank(x, y, half, "Runs per wicket", shown(sum.RunsPerWicket), "R")
	s.blank(x+half+g, y, half, "Run rate", shown(sum.RunRate), "R")
}

func (s *sheet) result(y float64) float64 {
	m := s.sc.Match
	y += 0.4 * s.k
	won := name(m.Winner)
	if won != "" && m.WinMargin != nil {
		won += fmt.Sprintf(" by %d %s", *m.WinMargin, text(m.WinMarginType))
	}
	y = s.blanks(y, []field{{"Result", name(m.ResultType), .7, ""}, {"Won the match", won, 1.3, ""}, {"Man of the match", name(m.PlayerOfMatch), 1.2, ""}, {"Result note", text(m.ResultText), 1.6, ""}})
	y = s.blanks(y, []field{{"Umpire 1", name(m.Umpire1), 1, ""}, {"Umpire 2", name(m.Umpire2), 1, ""}, {"Match referee / observer", name(m.Referee), 1.3, ""}, {"Scorer", name(m.Scorer), 1, ""}})
	return y + s.k
}

// printNotes prints comments that did not fit their box, in full.
func (s *sheet) printNotes() {
	if len(s.notes) == 0 {
		return
	}
	s.k = 1
	s.SetAutoPageBreak(true, margin+footH+1)
	s.AddPage()
	w := pageW - 2*margin
	for _, n := range s.notes {
		s.SetX(margin)
		s.SetFont(fDisplay, "B", 13)
		s.color(s.p.brand)
		s.CellFormat(w, 7, "Comments, "+n[0], "", 1, "L", false, 0, "")
		s.SetFont(s.family(n[1], fText), "", 10)
		s.color(ink)
		s.MultiCell(w, 5, n[1], "", "L", false)
		s.Ln(4)
	}
	s.SetAutoPageBreak(false, 0)
}

func (s *sheet) pageFooter() {
	sync := s.Meta.LastSync
	if sync == "" {
		sync = "never"
	}
	k := s.k
	s.k = 1
	y := pageH - margin - footH + 1
	s.put(margin, y, pageW-2*margin-40, 3.5, fmt.Sprintf("Generated %s  |  App %s  |  Calculations: formula set %s  |  Last sync: %s",
		s.Meta.Generated.Format("02 Jan 2006 15:04"), s.Meta.AppVersion, s.Meta.FormulaSet, sync), "L", fText, "", textPt, soft)
	s.SetFont(fText, "", textPt)
	s.SetXY(pageW-margin-30, y)
	s.CellFormat(30, 3.5, fmt.Sprintf("Page %d of {nb}", s.PageNo()), "", 0, "RM", false, 0, "")
	s.k = k
}

// ── Values as the form shows them (blank when empty) ───────────────────

func text(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func name(r *query.Ref) string {
	if r == nil {
		return ""
	}
	return r.Name
}

func count(p *int) string {
	if p == nil {
		return ""
	}
	return strconv.Itoa(*p)
}

func some(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func shown(c formulas.Computed) string {
	if c.Display == "" {
		return "–"
	}
	return c.Display
}

func title(v string) string {
	if v == "" {
		return ""
	}
	return strings.ToUpper(v[:1]) + v[1:]
}

func date(v string) string {
	if t, err := time.Parse("2006-01-02", v); err == nil {
		return t.Format("02 Jan 2006")
	}
	return v
}

func clock(p *string) string {
	v := text(p)
	for _, f := range []string{"15:04", "15:04:05"} {
		if t, err := time.Parse(f, v); err == nil {
			return t.Format("03:04 PM")
		}
	}
	return v
}

func ordinal(n int) string {
	return map[int]string{1: "1st", 2: "2nd", 3: "3rd"}[n] + map[bool]string{true: strconv.Itoa(n) + "th"}[n > 3]
}

// state is the form's "Innings" choice in words.
func state(iv *query.InningsView) string {
	switch iv.Status {
	case "in_progress":
		return "In progress"
	case "closed":
		if c := text(iv.Closure); c != "" {
			return "Closed: " + strings.ReplaceAll(c, "_", " ")
		}
		return "Closed"
	}
	return "Not started"
}

func addMark(marks []int, n int) []int {
	for i, m := range marks {
		if m == n {
			return marks
		}
		if m > n {
			return append(marks[:i:i], append([]int{n}, marks[i:]...)...)
		}
	}
	return append(marks, n)
}

func milestoneCells(marks []int, ms []query.MilestoneView, w float64) []cell {
	var out []cell
	for _, mark := range marks {
		var a, b string
		for _, m := range ms {
			if m.MilestoneRuns == mark {
				a, b = count(m.Minutes), count(m.Balls)
			}
		}
		out = append(out, cell{a, w, "R", 0}, cell{b, w, "R", 0})
	}
	return out
}
