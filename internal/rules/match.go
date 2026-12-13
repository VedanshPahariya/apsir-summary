package rules

// MaxRoster is the team roster and match squad limit (BE §9.7).
const MaxRoster = 20

// PlanSlotAdd gives each new member the lowest free slot in 1..MaxRoster,
// all or nothing (BE §9.7). existing maps member id -> slot. fullCode is
// TEAM_FULL or SQUAD_FULL.
func PlanSlotAdd(fullCode, field string, existing map[string]int, add []string) (map[string]int, error) {
	var c Collector
	seen := map[string]bool{}
	for i, id := range add {
		f := field + "." + itoa(i)
		switch {
		case id == "":
			c.Add(f, "A player is required.")
		case seen[id]:
			c.Add(f, "The players must be different.")
		case existing[id] != 0:
			c.Add(f, "This player is already listed.")
		}
		seen[id] = true
	}
	if err := c.Err(); err != nil {
		return nil, err
	}
	if len(existing)+len(add) > MaxRoster {
		c.AddCode(fullCode, field, "At most "+itoa(MaxRoster)+" players are allowed; nobody was added.")
		return nil, c.Err()
	}
	used := map[int]bool{}
	for _, s := range existing {
		used[s] = true
	}
	out := make(map[string]int, len(add))
	next := 1
	for _, id := range add {
		for used[next] {
			next++
		}
		out[id] = next
		used[next] = true
	}
	return out, nil
}

// ValidateSquad checks a whole squad for one team (BE §9.7 step 6): at most
// 20 distinct players, each on the team roster when the roster is required.
func ValidateSquad(playerIDs []string, roster map[string]bool, requireRoster bool) error {
	var c Collector
	if len(playerIDs) > MaxRoster {
		c.AddCode(CodeSquadFull, "player_ids", "A squad can have at most "+itoa(MaxRoster)+" players.")
	}
	seen := map[string]bool{}
	for i, id := range playerIDs {
		f := "player_ids." + itoa(i)
		if seen[id] {
			c.Add(f, "The players must be different.")
		}
		seen[id] = true
		if requireRoster && !roster[id] {
			c.Add(f, "This player is not on the team's roster.")
		}
	}
	return c.Err()
}

// MatchHeader is the editable match header.
type MatchHeader struct {
	TournamentID     string
	ZoneID           *string
	MatchNumber      *string
	TeamAID, TeamBID string
	OversPerInnings  *int
	TossWinnerTeamID *string
	TossDecision     *string
	MatchDate        string
	MatchTime        *string
	GroundID         *string
}

// ValidateMatchHeader checks BE §10.12 / §9.5 header rules.
func ValidateMatchHeader(h MatchHeader, current *MatchHeader, ref RefData) error {
	var c Collector
	if h.TournamentID == "" {
		c.Add("tournament_id", "The tournament is required.")
	}
	if h.TeamAID == "" {
		c.Add("team_a_id", "Team A is required.")
	}
	if h.TeamBID == "" {
		c.Add("team_b_id", "Team B is required.")
	}
	if h.TeamAID != "" && h.TeamAID == h.TeamBID {
		c.Add("team_b_id", "Team B must be different from team A.")
	}
	var curZone *string
	if current != nil {
		curZone = current.ZoneID
	}
	checkActive(&c, "zone_id", h.ZoneID, curZone, ref.Zones)
	if h.MatchNumber != nil {
		checkLen(&c, "match_number", *h.MatchNumber, 0, 20)
	}
	// A match summary cannot be created or edited without overs, a ground
	// and the toss outcome (owner decision, stricter than the backend).
	if h.OversPerInnings == nil {
		c.Add("overs_per_innings", "Overs per side is required.")
	} else if *h.OversPerInnings < 1 || *h.OversPerInnings > 999 {
		c.Add("overs_per_innings", "Overs per side must be between 1 and 999.")
	}
	if h.GroundID == nil || *h.GroundID == "" {
		c.Add("ground_id", "The ground is required.")
	}
	if h.TossWinnerTeamID == nil || *h.TossWinnerTeamID == "" {
		c.Add("toss_winner_team_id", "The toss winner is required.")
	} else if *h.TossWinnerTeamID != h.TeamAID && *h.TossWinnerTeamID != h.TeamBID {
		c.Add("toss_winner_team_id", "The toss winner must be one of the two teams.")
	}
	if h.TossDecision == nil || *h.TossDecision == "" {
		c.Add("toss_decision", "The toss decision is required.")
	} else if *h.TossDecision != "bat" && *h.TossDecision != "bowl" {
		c.Add("toss_decision", "Must be bat or bowl.")
	}
	if _, ok := ParseDate(h.MatchDate); !ok {
		c.Add("match_date", "Must be a date like 2026-12-31.")
	}
	if h.MatchTime != nil && *h.MatchTime != "" && !ParseTime(*h.MatchTime) {
		c.Add("match_time", "Must be a time like 09:30.")
	}
	return c.Err()
}

// Officials are the match officials.
type Officials struct {
	Umpire1ID, Umpire2ID, RefereeID, ScorerID *string
}

// ValidateOfficials checks umpire 1 ≠ umpire 2.
func ValidateOfficials(o Officials) error {
	var c Collector
	if o.Umpire1ID != nil && o.Umpire2ID != nil && *o.Umpire1ID != "" && *o.Umpire1ID == *o.Umpire2ID {
		c.Add("umpire_2_id", "Umpire 2 must be different from umpire 1.")
	}
	return c.Err()
}

// Result is the match result.
type Result struct {
	ResultTypeID    *string
	WinnerTeamID    *string
	WinMargin       *int
	WinMarginType   *string
	ResultText      *string
	PlayerOfMatchID *string
}

func set(p *string) bool { return p != nil && *p != "" }

// ValidateResult checks BE §9.5 result rules using result-type flags.
// squadPlayers is every player in either match squad.
func ValidateResult(r Result, current *Result, teamA, teamB string, squadPlayers map[string]bool, ref RefData) error {
	var c Collector
	var flags ResultFlags
	if set(r.ResultTypeID) {
		f, ok := ref.Results[*r.ResultTypeID]
		var cur *string
		if current != nil {
			cur = current.ResultTypeID
		}
		switch {
		case !ok:
			c.Add("result_type_id", "The selected value does not exist.")
		case !f.Active && (cur == nil || *cur != *r.ResultTypeID):
			c.Add("result_type_id", "The selected value is no longer available.")
		}
		flags = f
	}
	if flags.RequiresWinner {
		if !set(r.WinnerTeamID) {
			c.Add("winner_team_id", "This result needs a winning team.")
		}
	} else {
		if set(r.WinnerTeamID) {
			c.Add("winner_team_id", "This result cannot have a winner.")
		}
		if r.WinMargin != nil || set(r.WinMarginType) {
			c.Add("win_margin", "This result cannot have a margin.")
		}
	}
	if set(r.WinnerTeamID) && *r.WinnerTeamID != teamA && *r.WinnerTeamID != teamB {
		c.Add("winner_team_id", "The winner must be one of the two teams.")
	}
	if flags.AllowsMargin {
		if r.WinMargin == nil {
			c.Add("win_margin", "The winning margin is required.")
		}
		if !set(r.WinMarginType) {
			c.Add("win_margin_type", "Choose runs or wickets.")
		}
	} else if flags.RequiresWinner && (r.WinMargin != nil || set(r.WinMarginType)) {
		c.Add("win_margin", "This result cannot have a margin.")
	}
	if r.WinMargin != nil && (*r.WinMargin < 0 || *r.WinMargin > 65535) {
		c.Add("win_margin", "The margin is out of range.")
	}
	if set(r.WinMarginType) && *r.WinMarginType != "runs" && *r.WinMarginType != "wickets" {
		c.Add("win_margin_type", "Must be runs or wickets.")
	}
	if r.ResultText != nil {
		checkLen(&c, "result_text", *r.ResultText, 0, 255)
	}
	if set(r.PlayerOfMatchID) && !squadPlayers[*r.PlayerOfMatchID] {
		c.AddCode(CodeNotInSquad, "player_of_match_id", "The player of the match must be in a match squad.")
	}
	return c.Err()
}
