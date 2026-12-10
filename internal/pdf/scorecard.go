package pdf

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/upca/cricketsummary/internal/query"
)

const dash = "—"

func str(p *string) string {
	if p == nil || *p == "" {
		return dash
	}
	return *p
}

func num(p *int) string {
	if p == nil {
		return dash
	}
	return strconv.Itoa(*p)
}

func ref(r *query.Ref) string {
	if r == nil || r.Name == "" {
		return dash
	}
	return r.Name
}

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

// Scorecard renders the printed UPCA card from the scorecard read model:
// match header, then per innings header, batting, batter milestones, extras,
// team milestones, totals, FOW grid, innings line, bowling with the
// "Bowling Extras & Other Dismissals" and Totals rows, comments; then the
// match footer. One innings block per page (Q-D9).
func Scorecard(sc *query.Scorecard, meta Meta, compress bool) ([]byte, error) {
	m := sc.Match
	meta.Title = fmt.Sprintf("%s vs %s, %s", m.TeamA.Name, m.TeamB.Name, m.MatchDate)
	d := New("P", meta)
	d.SetCompress(compress)
	d.AddPage()
	header(d, sc)
	for i := range sc.Innings {
		if i > 0 {
			d.AddPage()
		}
		innings(d, &sc.Innings[i])
	}
	footer(d, sc)
	return d.Bytes()
}

func label(d *Doc, w float64, l, v string) {
	d.SetFont(Font, "", 7)
	d.SetTextColor(Muted[0], Muted[1], Muted[2])
	d.CellFormat(w, 3.6, strings.ToUpper(l), "", 2, "L", false, 0, "")
	d.SetFont(Font, "B", 9)
	d.SetTextColor(0, 0, 0)
	d.Cell(w, 5, v, "L", "", false, 9)
}

// grid prints label/value pairs in n columns.
func grid(d *Doc, pairs [][2]string, n int) {
	cw := d.Usable() / float64(n)
	l, _, _, _ := d.GetMargins()
	for i := 0; i < len(pairs); i += n {
		y := d.GetY()
		for j := 0; j < n && i+j < len(pairs); j++ {
			d.SetXY(l+float64(j)*cw, y)
			label(d, cw-2, pairs[i+j][0], pairs[i+j][1])
		}
		d.SetXY(l, y+9.5)
	}
}

func header(d *Doc, sc *query.Scorecard) {
	m := sc.Match
	d.SetFont(Font, "B", 9)
	d.SetTextColor(Muted[0], Muted[1], Muted[2])
	d.CellFormat(d.Usable(), 5, "UTTAR PRADESH CRICKET ASSOCIATION", "", 1, "C", false, 0, "")
	d.SetFont(Font, "B", 16)
	d.SetTextColor(Navy[0], Navy[1], Navy[2])
	d.Cell(d.Usable(), 8, m.TeamA.Name+"  vs  "+m.TeamB.Name, "C", "", false, 16)
	d.Ln(8)
	d.SetFont(Font, "", 9.5)
	d.SetTextColor(Muted[0], Muted[1], Muted[2])
	d.Cell(d.Usable(), 5, m.Tournament.Name, "C", "", false, 9.5)
	d.Ln(6)
	if lbl := StatusLabel(m.Status); lbl != "" || sc.HasUnsyncedChanges {
		parts := []string{}
		if lbl != "" {
			parts = append(parts, lbl)
		}
		if sc.HasUnsyncedChanges {
			parts = append(parts, "Contains changes not yet synced")
		}
		d.SetFont(Font, "B", 8.5)
		d.SetTextColor(Warn[0], Warn[1], Warn[2])
		d.CellFormat(d.Usable(), 5, strings.Join(parts, "  |  "), "", 1, "C", false, 0, "")
	}
	d.SetTextColor(0, 0, 0)
	d.Ln(2)
	opi := "Unlimited"
	if m.OversPerInnings != nil {
		opi = strconv.Itoa(*m.OversPerInnings)
	}
	grid(d, [][2]string{
		{"Tournament", m.Tournament.Name}, {"Overs per side", opi}, {"Toss won by", ref(m.TossWinner)}, {"Decided to", str(m.TossDecision)},
		{"Date", m.MatchDate}, {"Time", str(m.MatchTime)}, {"Ground", ref(m.Ground)}, {"Match no.", str(m.MatchNumber)},
	}, 4)
	d.SetDrawColor(Rule[0], Rule[1], Rule[2])
	l, _, _, _ := d.GetMargins()
	d.Line(l, d.GetY(), l+d.Usable(), d.GetY())
	d.Ln(3)
}

func innings(d *Doc, iv *query.InningsView) {
	d.Heading(fmt.Sprintf("Innings %d — %s", iv.InningsNumber, iv.BattingTeam.Name), 12)
	d.Ln(1)
	grid(d, [][2]string{
		{"Innings of", iv.BattingTeam.Name}, {"Started at", str(iv.StartedAt)}, {"Finished at", str(iv.FinishedAt)},
		{"Captain", ref(iv.Captain)}, {"Wicket keeper", ref(iv.Wicketkeeper)},
	}, 5)
	w := d.Usable()
	bat := make([][]string, 0, len(iv.Batting))
	for _, b := range iv.Batting {
		how, fielder, bowler := dash, dash, dash
		if !b.DidNotBat && b.HowOut != nil {
			how = b.HowOut.Name
		} else if b.DidNotBat {
			how = "did not bat"
		}
		if b.Fielder != nil {
			fielder = b.Fielder.Name
		} else if b.FielderName != nil {
			fielder = *b.FielderName + " (sub)"
		}
		if b.Bowler != nil {
			bowler = b.Bowler.Name
		}
		runs := strconv.Itoa(b.Runs)
		if b.DidNotBat {
			runs = ""
		}
		bat = append(bat, []string{strconv.Itoa(b.BattingPosition), b.Player.Name, how, fielder, bowler, runs, num(b.Minutes), num(b.Balls),
			strconv.Itoa(b.Fours), strconv.Itoa(b.Sixes)})
	}
	d.Table("Batting", []TableCol{{"#", w * .05, "R"}, {"Batter", w * .22, "L"}, {"How out", w * .14, "L"}, {"Fielder", w * .16, "L"},
		{"Bowler", w * .16, "L"}, {"R", w * .055, "R"}, {"Min", w * .055, "R"}, {"Balls", w * .055, "R"}, {"4s", w * .045, "R"}, {"6s", w * .045, "R"}}, bat, 8)

	// Batter milestones: 50, 100 and every further multiple of 50 reached.
	var ms [][]string
	for _, b := range iv.Batting {
		for _, m := range b.Milestones {
			ms = append(ms, []string{b.Player.Name, strconv.Itoa(m.MilestoneRuns), num(m.Minutes), num(m.Balls)})
		}
	}
	if len(ms) > 0 {
		d.Ln(2)
		d.Table("Batter milestones", []TableCol{{"Batter", w * .4, "L"}, {"Milestone", w * .2, "R"}, {"Minutes", w * .2, "R"}, {"Balls", w * .2, "R"}}, ms, 8)
	}

	// Extras and totals.
	d.Ln(2)
	d.Ensure(28)
	s := iv.Summary
	grid(d, [][2]string{
		{"Byes", strconv.Itoa(iv.Extras.Byes)}, {"Leg byes", strconv.Itoa(iv.Extras.LegByes)}, {"Wides", strconv.Itoa(iv.Extras.Wides)},
		{"No balls", strconv.Itoa(iv.Extras.NoBalls)}, {"Penalty runs", strconv.Itoa(s.PenaltyRuns)},
		{"Runs scored by bat", s.RunsByBat.Display}, {"Extra total", s.ExtrasTotal.Display}, {"Grand total", s.GrandTotal.Display},
		{"Total innings time", num(iv.DurationMinutes) + " min"}, {"Wickets", s.ComputedWickets.Display},
	}, 5)

	// Team milestones.
	if len(iv.TeamMilestones) > 0 {
		rows := make([][]string, len(iv.TeamMilestones))
		for i, m := range iv.TeamMilestones {
			rows[i] = []string{"Runs " + strconv.Itoa(m.MilestoneRuns), num(m.Minutes), num(m.Balls)}
		}
		d.Table("Team milestones", []TableCol{{"Milestone", w * .4, "L"}, {"Minutes", w * .3, "R"}, {"Balls", w * .3, "R"}}, rows, 8)
		d.Ln(2)
	}

	// Fall of wickets: 10 columns per grid row, rows Score / OG Bat / Over.
	if len(iv.FallOfWickets) > 0 {
		d.Ensure(26)
		d.SetFont(Font, "B", 9)
		d.SetTextColor(Navy[0], Navy[1], Navy[2])
		d.CellFormat(w, 5, "Fall of wickets", "", 1, "L", false, 0, "")
		d.SetTextColor(0, 0, 0)
		lw := w * .12
		cw := (w - lw) / 10
		for start := 0; start < len(iv.FallOfWickets); start += 10 {
			end := start + 10
			if end > len(iv.FallOfWickets) {
				end = len(iv.FallOfWickets)
			}
			chunk := iv.FallOfWickets[start:end]
			d.Ensure(22)
			rows := []struct {
				name string
				val  func(f query.FOWView) string
			}{
				{"Wicket", func(f query.FOWView) string { return strconv.Itoa(f.WicketNumber) }},
				{"Score", func(f query.FOWView) string { return strconv.Itoa(f.Score) }},
				{"OG Bat", func(f query.FOWView) string { return num(f.OGBat) }},
				{"Over", func(f query.FOWView) string {
					if f.Over == nil {
						return dash
					}
					return f.Over.Overs
				}},
			}
			for ri, r := range rows {
				fill := ri == 0
				d.SetFillColor(Band[0], Band[1], Band[2])
				d.SetFont(Font, "B", 8)
				d.Cell(lw, 5, r.name, "L", "1", fill, 8)
				if ri == 0 {
					d.SetFont(Font, "B", 8)
				} else {
					d.SetFont(Font, "", 8)
				}
				for _, f := range chunk {
					d.Cell(cw, 5, r.val(f), "C", "1", fill, 8)
				}
				d.Ln(5)
			}
			d.Ln(1.5)
		}
	}

	// Innings line.
	d.Ensure(10)
	d.SetFont(Font, "B", 9)
	line := fmt.Sprintf("In %s overs, for %s wickets  |  Runs per wicket %s  |  Run rate %s",
		s.OversForRate.Overs, s.ComputedWickets.Display, s.RunsPerWicket.Display, s.RunRate.Display)
	d.Cell(w, 6, line, "L", "", false, 9)
	d.Ln(7)

	// Bowling.
	bowl := make([][]string, 0, len(iv.Bowling)+2)
	for _, b := range iv.Bowling {
		bowl = append(bowl, []string{b.Player.Name, b.Overs.Overs, strconv.Itoa(b.Maidens), strconv.Itoa(b.RunsConceded),
			strconv.Itoa(b.Wickets), strconv.Itoa(b.Wides), strconv.Itoa(b.NoBalls), ref(b.BowlingType)})
	}
	bowl = append(bowl,
		[]string{"Bowling Extras & Other Dismissals", "", "", iv.BowlingExtras.Runs.Display, iv.BowlingExtras.Wickets.Display, "", "", ""},
		[]string{"Totals", iv.BowlingTotals.Overs.Overs, "", iv.BowlingTotals.Runs.Display, iv.BowlingTotals.Wickets.Display,
			strconv.Itoa(iv.Extras.Wides), strconv.Itoa(iv.Extras.NoBalls), ""})
	d.Table("Bowling", []TableCol{{"Bowler", w * .3, "L"}, {"O", w * .08, "R"}, {"M", w * .07, "R"}, {"R", w * .08, "R"}, {"W", w * .07, "R"},
		{"WD", w * .07, "R"}, {"NO", w * .07, "R"}, {"Bowler type", w * .26, "L"}}, bowl, 8)

	if iv.Comments != nil && *iv.Comments != "" {
		d.Ln(2)
		d.Ensure(12)
		d.SetFont(Font, "B", 8.5)
		d.CellFormat(w, 5, "Comments", "", 1, "L", false, 0, "")
		d.SetFont(Font, "", 8.5)
		d.MultiCell(w, 4.2, *iv.Comments, "", "L", false)
	}
}

func footer(d *Doc, sc *query.Scorecard) {
	m := sc.Match
	d.Ln(4)
	d.Ensure(34)
	l, _, _, _ := d.GetMargins()
	d.SetDrawColor(Rule[0], Rule[1], Rule[2])
	d.Line(l, d.GetY(), l+d.Usable(), d.GetY())
	d.Ln(2)
	d.Heading("Result", 11)
	won := dash
	if m.Winner != nil {
		won = m.Winner.Name
		if m.WinMargin != nil {
			won += fmt.Sprintf(" by %d %s", *m.WinMargin, str(m.WinMarginType))
		}
	}
	grid(d, [][2]string{
		{"Result", ref(m.ResultType)}, {"Won the match", won}, {"Man of the match", ref(m.PlayerOfMatch)}, {"Result note", str(m.ResultText)},
		{"Umpire 1", ref(m.Umpire1)}, {"Umpire 2", ref(m.Umpire2)}, {"Match referee / observer", ref(m.Referee)}, {"Scorer", ref(m.Scorer)},
	}, 4)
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
