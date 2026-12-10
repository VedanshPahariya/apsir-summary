package rules

import "github.com/upca/cricketsummary/internal/overs"

// Innings status and closure values (BE §6.7).
var (
	InningsStatuses = map[string]bool{"not_started": true, "in_progress": true, "closed": true}
	InningsClosures = map[string]bool{"all_out": true, "overs_complete": true, "declared": true, "target_reached": true, "abandoned": true, "other": true}
)

// MaxBattingRows is the batting card limit.
const MaxBattingRows = 20

// Innings is the editable innings header plus extras.
type Innings struct {
	InningsNumber                          int
	BattingTeamID, BowlingTeamID           string
	StartedAt, FinishedAt                  *string
	DurationMinutes                        *int
	CaptainPlayerID, WicketkeeperPlayerID  *string
	Byes, LegByes, Wides, NoBalls, Penalty int
	LegalBalls                             *int
	Wickets                                *int
	Status                                 string
	Closure                                *string
	Comments                               *string
}

// MatchCtx is the match context an innings rule needs.
type MatchCtx struct {
	TeamAID, TeamBID string
	// Squads maps team id -> set of player ids in that team's match squad.
	Squads map[string]map[string]bool
	// InningsNumbers maps an existing innings number -> innings id.
	InningsNumbers map[int]string
}

// BowlingTeamFor returns the other team, or "" when battingTeam is not in the match.
func (m MatchCtx) BowlingTeamFor(battingTeam string) string {
	switch battingTeam {
	case m.TeamAID:
		return m.TeamBID
	case m.TeamBID:
		return m.TeamAID
	}
	return ""
}

// ValidateInnings checks BE §10.13 innings rules. selfID is the innings id
// (for uniqueness of innings_number on update).
func ValidateInnings(in Innings, selfID string, m MatchCtx) error {
	var c Collector
	if in.InningsNumber < 1 || in.InningsNumber > 4 {
		c.Add("innings_number", "The innings number must be between 1 and 4.")
	} else if other, ok := m.InningsNumbers[in.InningsNumber]; ok && other != selfID {
		c.Add("innings_number", "This match already has that innings.")
	}
	bowling := m.BowlingTeamFor(in.BattingTeamID)
	if bowling == "" {
		c.Add("batting_team_id", "The batting team must be one of the two teams.")
	} else if in.BowlingTeamID != bowling {
		c.Add("bowling_team_id", "The bowling team must be the other team.")
	}
	squad := m.Squads[in.BattingTeamID]
	if bowling != "" && set(in.CaptainPlayerID) && !squad[*in.CaptainPlayerID] {
		c.AddCode(CodeNotInSquad, "captain_player_id", "The captain must be in the batting team's squad.")
	}
	if bowling != "" && set(in.WicketkeeperPlayerID) && !squad[*in.WicketkeeperPlayerID] {
		c.AddCode(CodeNotInSquad, "wicketkeeper_player_id", "The wicketkeeper must be in the batting team's squad.")
	}
	if set(in.StartedAt) && !ParseTime(*in.StartedAt) {
		c.Add("started_at", "Must be a time like 09:30.")
	}
	if set(in.FinishedAt) && !ParseTime(*in.FinishedAt) {
		c.Add("finished_at", "Must be a time like 13:05.")
	}
	if in.DurationMinutes != nil && (*in.DurationMinutes < 0 || *in.DurationMinutes > 65535) {
		c.Add("duration_minutes", "The duration is out of range.")
	}
	checkExtras(&c, in.Byes, in.LegByes, in.Wides, in.NoBalls, in.Penalty)
	if in.LegalBalls != nil && (*in.LegalBalls < 0 || *in.LegalBalls > overs.MaxBalls) {
		c.Add("overs", "The overs are out of range.")
	}
	if in.Wickets != nil && (*in.Wickets < 0 || *in.Wickets > MaxBattingRows) {
		c.Add("wickets", "The wickets are out of range.")
	}
	if in.Status != "" && !InningsStatuses[in.Status] {
		c.Add("status", "The status is not valid.")
	}
	if set(in.Closure) && !InningsClosures[*in.Closure] {
		c.Add("closure", "The closure is not valid.")
	}
	if in.Comments != nil {
		checkLen(&c, "comments", *in.Comments, 0, 2000)
	}
	return c.Err()
}

// ValidateExtras checks extras 0–999 (BE §10.13).
func ValidateExtras(byes, legByes, wides, noBalls, penalty int) error {
	var c Collector
	checkExtras(&c, byes, legByes, wides, noBalls, penalty)
	return c.Err()
}

func checkExtras(c *Collector, byes, legByes, wides, noBalls, penalty int) {
	for _, x := range []struct {
		f string
		v int
	}{{"byes", byes}, {"leg_byes", legByes}, {"wides", wides}, {"no_balls", noBalls}, {"penalty_runs", penalty}} {
		if x.v < 0 || x.v > 999 {
			c.Add(x.f, "Must be between 0 and 999.")
		}
	}
}

// InningsCtx is the innings context for section rules.
type InningsCtx struct {
	BattingSquad map[string]bool
	BowlingSquad map[string]bool
	KeeperID     *string // the fielding side's wicketkeeper, nil when unknown
}

// BatterMilestone is a batter's 50/100/… milestone.
type BatterMilestone struct {
	MilestoneRuns int
	Minutes       *int
	Balls         *int
}

// BattingEntry is one row of the batting card.
type BattingEntry struct {
	ID              string
	BattingPosition int
	PlayerID        string
	DismissalTypeID *string
	FielderPlayerID *string
	FielderName     *string
	BowlerPlayerID  *string
	Runs            int
	Minutes, Balls  *int
	Fours, Sixes    int
	Milestones      []BatterMilestone
}

// ValidateBattingCard checks the whole card (BE §9.5 batting rules).
// Paths are "entries.<i>.<field>".
func ValidateBattingCard(entries []BattingEntry, ctx InningsCtx, ref RefData) error {
	var c Collector
	if len(entries) > MaxBattingRows {
		c.Add("entries", "A batting card can have at most 20 batters.")
	}
	positions, players := map[int]bool{}, map[string]bool{}
	for i, e := range entries {
		p := "entries." + itoa(i) + "."
		if e.BattingPosition < 1 || e.BattingPosition > MaxBattingRows {
			c.Add(p+"batting_position", "The batting position must be between 1 and 20.")
		} else if positions[e.BattingPosition] {
			c.Add(p+"batting_position", "Each batting position can be used once.")
		}
		positions[e.BattingPosition] = true
		if e.PlayerID == "" {
			c.Add(p+"player_id", "The batter is required.")
		} else if players[e.PlayerID] {
			c.Add(p+"player_id", "A batter can appear once.")
		}
		players[e.PlayerID] = true
		if e.PlayerID != "" && !ctx.BattingSquad[e.PlayerID] {
			c.AddCode(CodeNotInSquad, p+"player_id", "The batter must be in the batting team's squad.")
		}
		validateBattingRow(&c, p, e, ctx, ref)
	}
	return c.Err()
}

// ValidateBattingEntry checks one row against the rest of the card.
func ValidateBattingEntry(e BattingEntry, others []BattingEntry, ctx InningsCtx, ref RefData) error {
	all := append([]BattingEntry{}, others...)
	all = append(all, e)
	return ValidateBattingCard(all, ctx, ref)
}

func validateBattingRow(c *Collector, p string, e BattingEntry, ctx InningsCtx, ref RefData) {
	hasFielder := set(e.FielderPlayerID) || set(e.FielderName)
	if set(e.FielderPlayerID) && set(e.FielderName) {
		c.Add(p+"fielder_name", "Give either a fielder from the squad or a substitute's name, not both.")
	}
	if e.FielderName != nil {
		checkLen(c, p+"fielder_name", *e.FielderName, 0, 120)
	}
	if !set(e.DismissalTypeID) {
		if set(e.BowlerPlayerID) || hasFielder {
			c.AddCode(CodeDismissalRule, p+"dismissal_type_id", "Choose how the batter was out before naming a bowler or fielder.")
		}
	} else {
		d, ok := ref.Dismissals[*e.DismissalTypeID]
		if !ok {
			c.Add(p+"dismissal_type_id", "The selected value does not exist.")
		} else {
			switch d.BowlerRule {
			case RuleRequired:
				if !set(e.BowlerPlayerID) {
					c.AddCode(CodeDismissalRule, p+"bowler_player_id", "This dismissal needs a bowler.")
				}
			case RuleForbidden:
				if set(e.BowlerPlayerID) {
					c.AddCode(CodeDismissalRule, p+"bowler_player_id", "This dismissal cannot have a bowler.")
				}
			}
			switch d.FielderRule {
			case RuleRequired:
				if !hasFielder {
					c.AddCode(CodeDismissalRule, p+"fielder_player_id", "This dismissal needs a fielder.")
				}
			case RuleForbidden:
				if hasFielder {
					c.AddCode(CodeDismissalRule, p+"fielder_player_id", "This dismissal cannot have a fielder.")
				}
			}
			// KeeperID is the fielding side's keeper; when it is unknown the
			// server stays the judge (BACKEND_GAPS: which keeper BE compares).
			if d.FielderMustBeKeeper && hasFielder {
				if set(e.FielderName) || (ctx.KeeperID != nil && (!set(e.FielderPlayerID) || *e.FielderPlayerID != *ctx.KeeperID)) {
					c.AddCode(CodeDismissalRule, p+"fielder_player_id", "Only the innings wicketkeeper can make this dismissal.")
				}
			}
		}
	}
	if set(e.BowlerPlayerID) && !ctx.BowlingSquad[*e.BowlerPlayerID] {
		c.AddCode(CodeNotInSquad, p+"bowler_player_id", "The bowler must be in the bowling team's squad.")
	}
	if set(e.FielderPlayerID) && !ctx.BowlingSquad[*e.FielderPlayerID] {
		c.AddCode(CodeNotInSquad, p+"fielder_player_id", "The fielder must be in the bowling team's squad, or entered by name as a substitute.")
	}
	nonNeg := func(f string, v int, max int) {
		if v < 0 || v > max {
			c.Add(p+f, "The value is out of range.")
		}
	}
	nonNeg("runs", e.Runs, 65535)
	nonNeg("fours", e.Fours, 255)
	nonNeg("sixes", e.Sixes, 255)
	if e.Minutes != nil {
		nonNeg("minutes", *e.Minutes, 65535)
	}
	if e.Balls != nil {
		nonNeg("balls", *e.Balls, 65535)
	}
	// BE §9.5: boundaries cannot exceed runs; balls cover boundaries.
	if e.Fours*4+e.Sixes*6 > e.Runs { //formulas:allow BE §9.5 hard rule, not a statistic
		c.Add(p+"runs", "Fours and sixes add up to more than the runs.")
	}
	if e.Balls != nil && *e.Balls < e.Fours+e.Sixes {
		c.Add(p+"balls", "Balls faced must be at least the number of fours and sixes.")
	}
	seen := map[int]bool{}
	var prevBalls, prevRuns *int
	for j, m := range sortedMilestones(e.Milestones) {
		mp := p + "milestones." + itoa(j) + "."
		if m.MilestoneRuns <= 0 || m.MilestoneRuns%50 != 0 {
			c.Add(mp+"milestone_runs", "Milestones are multiples of 50.")
		}
		if seen[m.MilestoneRuns] {
			c.Add(mp+"milestone_runs", "Each milestone can be listed once.")
		}
		seen[m.MilestoneRuns] = true
		if m.MilestoneRuns > e.Runs {
			c.Add(mp+"milestone_runs", "The batter did not reach this milestone.")
		}
		if m.Balls != nil && e.Balls != nil && *m.Balls > *e.Balls {
			c.Add(mp+"balls", "Milestone balls cannot exceed the batter's balls.")
		}
		if m.Minutes != nil && e.Minutes != nil && *m.Minutes > *e.Minutes {
			c.Add(mp+"minutes", "Milestone minutes cannot exceed the batter's minutes.")
		}
		if m.Balls != nil && prevBalls != nil && *m.Balls <= *prevBalls {
			c.Add(mp+"balls", "Milestone "+itoa(m.MilestoneRuns)+" must take more balls than milestone "+itoa(*prevRuns)+".")
		}
		if m.Balls != nil {
			b, r := *m.Balls, m.MilestoneRuns
			prevBalls, prevRuns = &b, &r
		}
	}
}

func sortedMilestones(ms []BatterMilestone) []BatterMilestone {
	out := append([]BatterMilestone(nil), ms...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].MilestoneRuns < out[j-1].MilestoneRuns; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// BowlingEntry is one row of the bowling card.
type BowlingEntry struct {
	ID            string
	BowlingOrder  int
	PlayerID      string
	BowlingTypeID *string
	LegalBalls    int
	Maidens       int
	RunsConceded  int
	Wickets       int
	Wides         int
	NoBalls       int
}

// ValidateBowlingCard checks the bowling card. currentTypes holds bowling
// type ids already stored on rows, so deactivated types stay valid there.
func ValidateBowlingCard(entries []BowlingEntry, ctx InningsCtx, ref RefData, currentTypes map[string]bool) error {
	var c Collector
	orders, players := map[int]bool{}, map[string]bool{}
	for i, e := range entries {
		p := "entries." + itoa(i) + "."
		if e.BowlingOrder < 1 || e.BowlingOrder > 255 {
			c.Add(p+"bowling_order", "The bowling order must be between 1 and 255.")
		} else if orders[e.BowlingOrder] {
			c.Add(p+"bowling_order", "Each bowling order number can be used once.")
		}
		orders[e.BowlingOrder] = true
		if e.PlayerID == "" {
			c.Add(p+"player_id", "The bowler is required.")
		} else if players[e.PlayerID] {
			c.Add(p+"player_id", "A bowler can appear once.")
		}
		players[e.PlayerID] = true
		if e.PlayerID != "" && !ctx.BowlingSquad[e.PlayerID] {
			c.AddCode(CodeNotInSquad, p+"player_id", "The bowler must be in the bowling team's squad.")
		}
		if set(e.BowlingTypeID) {
			active, ok := ref.BowlingTypes[*e.BowlingTypeID]
			if !ok {
				c.Add(p+"bowling_type_id", "The selected value does not exist.")
			} else if !active && !currentTypes[*e.BowlingTypeID] {
				c.Add(p+"bowling_type_id", "The selected value is no longer available.")
			}
		}
		if e.LegalBalls < 0 || e.LegalBalls > overs.MaxBalls {
			c.Add(p+"overs", "The overs are out of range.")
		}
		for _, x := range []struct {
			f      string
			v, max int
		}{{"maidens", e.Maidens, 255}, {"runs_conceded", e.RunsConceded, 65535}, {"wickets", e.Wickets, MaxBattingRows}, {"wides", e.Wides, 65535}, {"no_balls", e.NoBalls, 65535}} {
			if x.v < 0 || x.v > x.max {
				c.Add(p+x.f, "The value is out of range.")
			}
		}
	}
	return c.Err()
}

// FOWEntry is one fall-of-wicket row.
type FOWEntry struct {
	ID                     string
	WicketNumber           int
	Score                  int
	AtBalls                *int
	OutgoingBattingEntryID *string
}

// ValidateFallOfWickets checks FOW rows. dismissalOf maps every batting entry
// id of this innings to its dismissal type id ("" = did not bat).
func ValidateFallOfWickets(entries []FOWEntry, dismissalOf map[string]string, ref RefData) error {
	var c Collector
	numbers, outgoing := map[int]bool{}, map[string]bool{}
	for i, e := range entries {
		p := "entries." + itoa(i) + "."
		if e.WicketNumber < 1 || e.WicketNumber > MaxBattingRows {
			c.Add(p+"wicket_number", "The wicket number must be between 1 and 20.")
		} else if numbers[e.WicketNumber] {
			c.Add(p+"wicket_number", "Each wicket number can be used once.")
		}
		numbers[e.WicketNumber] = true
		if e.Score < 0 || e.Score > 65535 {
			c.Add(p+"score", "The score is out of range.")
		}
		if e.AtBalls != nil && (*e.AtBalls < 0 || *e.AtBalls > overs.MaxBalls) {
			c.Add(p+"over", "The over is out of range.")
		}
		if set(e.OutgoingBattingEntryID) {
			id := *e.OutgoingBattingEntryID
			d, inInnings := dismissalOf[id]
			switch {
			case !inInnings:
				c.Add(p+"outgoing_batting_entry_id", "The outgoing batter must be from this innings.")
			case d == "" || !ref.Dismissals[d].CountsAsWicket:
				c.Add(p+"outgoing_batting_entry_id", "The outgoing batter must have been dismissed.")
			}
			if outgoing[id] {
				c.Add(p+"outgoing_batting_entry_id", "A batter can fall only once.")
			}
			outgoing[id] = true
		}
	}
	return c.Err()
}

// TeamMilestone is an innings milestone (50, 100, …).
type TeamMilestone struct {
	ID            string
	MilestoneRuns int
	Minutes       *int
	Balls         *int
}

// ValidateTeamMilestones checks multiples of 50, unique.
func ValidateTeamMilestones(entries []TeamMilestone) error {
	var c Collector
	seen := map[int]bool{}
	for i, e := range entries {
		p := "entries." + itoa(i) + "."
		if e.MilestoneRuns <= 0 || e.MilestoneRuns%50 != 0 {
			c.Add(p+"milestone_runs", "Milestones are multiples of 50.")
		} else if seen[e.MilestoneRuns] {
			c.Add(p+"milestone_runs", "Each milestone can be listed once.")
		}
		seen[e.MilestoneRuns] = true
		if e.Minutes != nil && *e.Minutes < 0 {
			c.Add(p+"minutes", "The value is out of range.")
		}
		if e.Balls != nil && *e.Balls < 0 {
			c.Add(p+"balls", "The value is out of range.")
		}
	}
	return c.Err()
}

// OverEntry is one optional over-by-over row (BE Q2).
type OverEntry struct {
	ID             string
	OverNumber     int
	Runs           int
	Wickets        int
	BowlerPlayerID *string
}

// ValidateOvers checks the optional overs table.
func ValidateOvers(entries []OverEntry, ctx InningsCtx) error {
	var c Collector
	seen := map[int]bool{}
	for i, e := range entries {
		p := "overs." + itoa(i) + "."
		if e.OverNumber < 1 || e.OverNumber > 999 {
			c.Add(p+"over_number", "The over number must be between 1 and 999.")
		} else if seen[e.OverNumber] {
			c.Add(p+"over_number", "Each over can be listed once.")
		}
		seen[e.OverNumber] = true
		if e.Runs < 0 || e.Runs > 65535 {
			c.Add(p+"runs", "The value is out of range.")
		}
		if e.Wickets < 0 || e.Wickets > 255 {
			c.Add(p+"wickets", "The value is out of range.")
		}
		if set(e.BowlerPlayerID) && !ctx.BowlingSquad[*e.BowlerPlayerID] {
			c.AddCode(CodeNotInSquad, p+"bowler_player_id", "The bowler must be in the bowling team's squad.")
		}
	}
	return c.Err()
}
