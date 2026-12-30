package core

import (
	"context"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/query"
	"github.com/upca/cricketsummary/internal/rules"
)

// MatchHeaderInput is the editable match header (BE §10.12).
type MatchHeaderInput struct {
	TournamentID     string  `json:"tournament_id"`
	ZoneID           *string `json:"zone_id"`
	MatchNumber      *string `json:"match_number"`
	TeamAID          string  `json:"team_a_id"`
	TeamBID          string  `json:"team_b_id"`
	OversPerInnings  *int    `json:"overs_per_innings"`
	TossWinnerTeamID *string `json:"toss_winner_team_id"`
	TossDecision     *string `json:"toss_decision"`
	MatchDate        string  `json:"match_date"`
	MatchTime        *string `json:"match_time"`
	GroundID         *string `json:"ground_id"`
}

// OfficialsInput is the match officials.
type OfficialsInput struct {
	Umpire1ID *string `json:"umpire_1_id"`
	Umpire2ID *string `json:"umpire_2_id"`
	RefereeID *string `json:"referee_id"`
	ScorerID  *string `json:"scorer_id"`
}

// ResultInput is the match result.
type ResultInput struct {
	ResultTypeID    *string `json:"result_type_id"`
	WinnerTeamID    *string `json:"winner_team_id"`
	WinMargin       *int    `json:"win_margin"`
	WinMarginType   *string `json:"win_margin_type"`
	ResultText      *string `json:"result_text"`
	PlayerOfMatchID *string `json:"player_of_match_id"`
}

func (in MatchHeaderInput) norm() MatchHeaderInput {
	in.ZoneID, in.MatchNumber, in.TossWinnerTeamID = blankToNil(in.ZoneID), blankToNil(in.MatchNumber), blankToNil(in.TossWinnerTeamID)
	in.TossDecision, in.MatchTime, in.GroundID = blankToNil(in.TossDecision), blankToNil(in.MatchTime), blankToNil(in.GroundID)
	return in
}

func (in MatchHeaderInput) rules() rules.MatchHeader {
	return rules.MatchHeader{TournamentID: in.TournamentID, ZoneID: in.ZoneID, MatchNumber: in.MatchNumber, TeamAID: in.TeamAID,
		TeamBID: in.TeamBID, OversPerInnings: in.OversPerInnings, TossWinnerTeamID: in.TossWinnerTeamID, TossDecision: in.TossDecision,
		MatchDate: in.MatchDate, MatchTime: in.MatchTime, GroundID: in.GroundID}
}

func (in MatchHeaderInput) cols() map[string]any {
	return map[string]any{"tournament_id": in.TournamentID, "zone_id": in.ZoneID, "match_number": in.MatchNumber,
		"team_a_id": in.TeamAID, "team_b_id": in.TeamBID, "overs_per_innings": in.OversPerInnings,
		"toss_winner_team_id": in.TossWinnerTeamID, "toss_decision": in.TossDecision, "match_date": in.MatchDate,
		"match_time": in.MatchTime, "ground_id": in.GroundID}
}

func (w *Writer) requireLive(c *rules.Collector, field, table string, id *string) error {
	if id == nil || *id == "" {
		return nil
	}
	r, err := w.Get(table, *id)
	if err != nil {
		return err
	}
	if r == nil || r["deleted_at"] != nil {
		c.Add(field, "The selected record does not exist.")
	}
	return nil
}

func (w *Writer) checkHeaderRefs(in MatchHeaderInput) error {
	var c rules.Collector
	for _, x := range []struct{ f, t string; id *string }{
		{"tournament_id", "tournaments", &in.TournamentID}, {"team_a_id", "teams", &in.TeamAID},
		{"team_b_id", "teams", &in.TeamBID}, {"ground_id", "grounds", in.GroundID},
	} {
		if err := w.requireLive(&c, x.f, x.t, x.id); err != nil {
			return err
		}
	}
	return c.Err()
}

// CreateMatch creates a match header. The zone defaults to the tournament's;
// this device holds the lock from creation (BE §8.6).
func (e *Env) CreateMatch(ctx context.Context, in MatchHeaderInput) (string, error) {
	in = in.norm()
	id := e.NewID()
	return id, e.Exec(ctx, func(w *Writer) error {
		ref, err := w.loadRefData()
		if err != nil {
			return err
		}
		if in.ZoneID == nil && in.TournamentID != "" {
			if t, err := w.Get("tournaments", in.TournamentID); err == nil && t != nil {
				in.ZoneID = strPtr(t["zone_id"])
			}
		}
		if err := rules.ValidateMatchHeader(in.rules(), nil, ref); err != nil {
			return err
		}
		if err := w.checkHeaderRefs(in); err != nil {
			return err
		}
		cols := in.cols()
		cols["status"] = "draft"
		return w.Create("matches", id, cols)
	})
}

func (w *Writer) loadMatchForEdit(id string) (Row, error) {
	return w.requireParentEditable("matches", id)
}

// UpdateMatchHeader edits the header. Teams cannot change once squads or
// innings exist (their rows would point at the old team).
func (e *Env) UpdateMatchHeader(ctx context.Context, id string, in MatchHeaderInput) error {
	in = in.norm()
	return e.Exec(ctx, func(w *Writer) error {
		m, err := w.loadMatchForEdit(id)
		if err != nil {
			return err
		}
		ref, err := w.loadRefData()
		if err != nil {
			return err
		}
		cur := rules.MatchHeader{ZoneID: strPtr(m["zone_id"])}
		if err := rules.ValidateMatchHeader(in.rules(), &cur, ref); err != nil {
			return err
		}
		if err := w.checkHeaderRefs(in); err != nil {
			return err
		}
		if in.TeamAID != asStr(m["team_a_id"]) || in.TeamBID != asStr(m["team_b_id"]) {
			var n int
			if err := w.tx.QueryRowContext(w.ctx, `SELECT (SELECT count(*) FROM match_squads WHERE match_id = ?1 AND deleted_at IS NULL)
				+ (SELECT count(*) FROM innings WHERE match_id = ?1 AND deleted_at IS NULL)`, id).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				return apperr.WithDetails(apperr.LocalValidation, map[string][]string{"team_a_id": {"Remove the squads and innings before changing the teams."}})
			}
		}
		_, err = w.Update("matches", id, in.cols())
		return err
	})
}

// DeleteMatch deletes a match: owner or Super Admin, never a finalized one.
func (e *Env) DeleteMatch(ctx context.Context, id string) error {
	return e.Exec(ctx, func(w *Writer) error {
		m, err := w.Live("matches", id)
		if err != nil {
			return err
		}
		if err := w.requireDeleteRoot(m); err != nil {
			return err
		}
		if asStr(m["status"]) == "finalized" {
			return apperr.New(apperr.MatchFinalized)
		}
		if err := w.requireEdit("matches", m); err != nil {
			return err
		}
		return w.Delete("matches", id)
	})
}

// squads returns team id -> set of player ids for a match.
func (w *Writer) squads(matchID string) (map[string]map[string]bool, error) {
	rows, err := w.Rows(`SELECT team_id, player_id FROM match_squads WHERE match_id = ? AND deleted_at IS NULL`, matchID)
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]bool{}
	for _, r := range rows {
		t := asStr(r["team_id"])
		if out[t] == nil {
			out[t] = map[string]bool{}
		}
		out[t][asStr(r["player_id"])] = true
	}
	return out, nil
}

// SetSquad replaces one team's squad for a match, in the given order (BE §9.7).
func (e *Env) SetSquad(ctx context.Context, matchID, teamID string, playerIDs []string) error {
	return e.Exec(ctx, func(w *Writer) error {
		m, err := w.loadMatchForEdit(matchID)
		if err != nil {
			return err
		}
		if teamID != asStr(m["team_a_id"]) && teamID != asStr(m["team_b_id"]) {
			return apperr.WithDetails(apperr.LocalValidation, map[string][]string{"team_id": {"The team must be one of the two teams."}})
		}
		ros, err := w.roster(teamID)
		if err != nil {
			return err
		}
		onRoster := map[string]bool{}
		for pid := range ros {
			onRoster[pid] = true
		}
		// scorecard.squad_requires_roster is assumed true (BACKEND_GAPS #8).
		if err := rules.ValidateSquad(playerIDs, onRoster, true); err != nil {
			return err
		}
		sq, err := w.squads(matchID)
		if err != nil {
			return err
		}
		var c rules.Collector
		for i, pid := range playerIDs {
			for t, set := range sq {
				if t != teamID && set[pid] {
					c.Add("player_ids."+itoa(i), "This player is already in the other team's squad.")
				}
			}
		}
		if err := c.Err(); err != nil {
			return err
		}
		existing, err := w.Rows(`SELECT id, player_id FROM match_squads WHERE match_id = ? AND team_id = ? AND deleted_at IS NULL`, matchID, teamID)
		if err != nil {
			return err
		}
		byPlayer := map[string]string{}
		for _, r := range existing {
			byPlayer[asStr(r["player_id"])] = asStr(r["id"])
		}
		// A player the card still names cannot leave the squad: they could
		// then join the other side of the same match.
		used, err := w.Rows(query.NamedPlayersSQL+` SELECT DISTINCT n.player_id AS player_id FROM named n WHERE n.team_id = ?2`, matchID, teamID)
		if err != nil {
			return err
		}
		keep := map[string]bool{}
		for _, pid := range playerIDs {
			keep[pid] = true
		}
		for _, r := range used {
			if pid := asStr(r["player_id"]); byPlayer[pid] != "" && !keep[pid] {
				c.Add("player_ids", "A player on the scorecard cannot leave the squad. Remove them from the card first.")
				return c.Err()
			}
		}
		entries := make([]sectionEntry, len(playerIDs))
		for i, pid := range playerIDs {
			entries[i] = sectionEntry{ID: byPlayer[pid], Cols: map[string]any{"player_id": pid, "slot": i + 1}}
		}
		_, _, err = w.replaceSection(sectionSpec{table: "match_squads", parentCol: "match_id", parentID: matchID,
			filterCol: "team_id", filterVal: teamID, slotCol: "slot", uniqueCols: []string{"player_id"}}, entries)
		return err
	})
}

// SetOfficials sets umpires, referee and scorer.
func (e *Env) SetOfficials(ctx context.Context, matchID string, in OfficialsInput) error {
	in.Umpire1ID, in.Umpire2ID, in.RefereeID, in.ScorerID = blankToNil(in.Umpire1ID), blankToNil(in.Umpire2ID), blankToNil(in.RefereeID), blankToNil(in.ScorerID)
	return e.Exec(ctx, func(w *Writer) error {
		if _, err := w.loadMatchForEdit(matchID); err != nil {
			return err
		}
		if err := rules.ValidateOfficials(rules.Officials{Umpire1ID: in.Umpire1ID, Umpire2ID: in.Umpire2ID, RefereeID: in.RefereeID, ScorerID: in.ScorerID}); err != nil {
			return err
		}
		var c rules.Collector
		for _, x := range []struct{ f, t string; id *string }{
			{"umpire_1_id", "umpires", in.Umpire1ID}, {"umpire_2_id", "umpires", in.Umpire2ID},
			{"referee_id", "referees", in.RefereeID}, {"scorer_id", "scorers", in.ScorerID},
		} {
			if err := w.requireLive(&c, x.f, x.t, x.id); err != nil {
				return err
			}
		}
		if err := c.Err(); err != nil {
			return err
		}
		_, err := w.Update("matches", matchID, map[string]any{"umpire_1_id": in.Umpire1ID, "umpire_2_id": in.Umpire2ID,
			"referee_id": in.RefereeID, "scorer_id": in.ScorerID})
		return err
	})
}

// SetResult sets (or clears, with a nil result type) the match result.
func (e *Env) SetResult(ctx context.Context, matchID string, in ResultInput) error {
	in.ResultTypeID, in.WinnerTeamID, in.WinMarginType = blankToNil(in.ResultTypeID), blankToNil(in.WinnerTeamID), blankToNil(in.WinMarginType)
	in.ResultText, in.PlayerOfMatchID = blankToNil(in.ResultText), blankToNil(in.PlayerOfMatchID)
	return e.Exec(ctx, func(w *Writer) error {
		m, err := w.loadMatchForEdit(matchID)
		if err != nil {
			return err
		}
		ref, err := w.loadRefData()
		if err != nil {
			return err
		}
		sq, err := w.squads(matchID)
		if err != nil {
			return err
		}
		all := map[string]bool{}
		for _, set := range sq {
			for p := range set {
				all[p] = true
			}
		}
		cur := rules.Result{ResultTypeID: strPtr(m["result_type_id"])}
		if err := rules.ValidateResult(rules.Result{ResultTypeID: in.ResultTypeID, WinnerTeamID: in.WinnerTeamID, WinMargin: in.WinMargin,
			WinMarginType: in.WinMarginType, ResultText: in.ResultText, PlayerOfMatchID: in.PlayerOfMatchID},
			&cur, asStr(m["team_a_id"]), asStr(m["team_b_id"]), all, ref); err != nil {
			return err
		}
		_, err = w.Update("matches", matchID, map[string]any{"result_type_id": in.ResultTypeID, "winner_team_id": in.WinnerTeamID,
			"win_margin": in.WinMargin, "win_margin_type": in.WinMarginType, "result_text": in.ResultText, "player_of_match_id": in.PlayerOfMatchID})
		return err
	})
}
