package core

import (
	"context"

	"github.com/upca/cricketsummary/internal/apperr"
	"github.com/upca/cricketsummary/internal/overs"
	"github.com/upca/cricketsummary/internal/rules"
)

// InningsInput is the editable innings header (BE §10.13). Overs travel as
// "O.B" notation and are stored as integer balls.
type InningsInput struct {
	InningsNumber        int     `json:"innings_number"`
	BattingTeamID        string  `json:"batting_team_id"`
	StartedAt            *string `json:"started_at"`
	FinishedAt           *string `json:"finished_at"`
	DurationMinutes      *int    `json:"duration_minutes"`
	CaptainPlayerID      *string `json:"captain_player_id"`
	WicketkeeperPlayerID *string `json:"wicketkeeper_player_id"`
	Overs                *string `json:"overs"`
	Wickets              *int    `json:"wickets"`
	Status               string  `json:"status"`
	Closure              *string `json:"closure"`
	Comments             *string `json:"comments"`
}

// ExtrasInput is the innings extras.
type ExtrasInput struct {
	Byes        int `json:"byes"`
	LegByes     int `json:"leg_byes"`
	Wides       int `json:"wides"`
	NoBalls     int `json:"no_balls"`
	PenaltyRuns int `json:"penalty_runs"`
}

// MilestoneInput is a batter or team milestone.
type MilestoneInput struct {
	MilestoneRuns int  `json:"milestone_runs"`
	Minutes       *int `json:"minutes"`
	Balls         *int `json:"balls"`
}

// BattingEntryInput is one batting row.
type BattingEntryInput struct {
	ID              string           `json:"id,omitempty"`
	BattingPosition int              `json:"batting_position"`
	PlayerID        string           `json:"player_id"`
	DismissalTypeID *string          `json:"dismissal_type_id"`
	FielderPlayerID *string          `json:"fielder_player_id"`
	FielderName     *string          `json:"fielder_name"`
	BowlerPlayerID  *string          `json:"bowler_player_id"`
	Runs            int              `json:"runs"`
	Minutes         *int             `json:"minutes"`
	Balls           *int             `json:"balls"`
	Fours           int              `json:"fours"`
	Sixes           int              `json:"sixes"`
	Milestones      []MilestoneInput `json:"milestones"`
}

// BowlingEntryInput is one bowling row.
type BowlingEntryInput struct {
	ID            string  `json:"id,omitempty"`
	BowlingOrder  int     `json:"bowling_order"`
	PlayerID      string  `json:"player_id"`
	BowlingTypeID *string `json:"bowling_type_id"`
	Overs         string  `json:"overs"`
	Maidens       int     `json:"maidens"`
	RunsConceded  int     `json:"runs_conceded"`
	Wickets       int     `json:"wickets"`
	Wides         int     `json:"wides"`
	NoBalls       int     `json:"no_balls"`
}

// FOWInput is one fall-of-wicket row.
type FOWInput struct {
	ID                     string  `json:"id,omitempty"`
	WicketNumber           int     `json:"wicket_number"`
	Score                  int     `json:"score"`
	Over                   *string `json:"over"`
	OutgoingBattingEntryID *string `json:"outgoing_batting_entry_id"`
}

// OverInput is one optional over-by-over row (BE Q2).
type OverInput struct {
	OverNumber     int     `json:"over_number"`
	Runs           int     `json:"runs"`
	Wickets        int     `json:"wickets"`
	BowlerPlayerID *string `json:"bowler_player_id"`
}

func parseOvers(c *rules.Collector, field string, s *string) *int {
	if s == nil || *s == "" {
		return nil
	}
	b, err := overs.FromNotation(*s)
	if err != nil {
		c.Add(field, err.Error())
		return nil
	}
	return &b
}

// matchCtx builds the rules context of a match.
func (w *Writer) matchCtx(m Row) (rules.MatchCtx, error) {
	sq, err := w.squads(asStr(m["id"]))
	if err != nil {
		return rules.MatchCtx{}, err
	}
	rows, err := w.Rows(`SELECT id, innings_number FROM innings WHERE match_id = ? AND deleted_at IS NULL`, m["id"])
	if err != nil {
		return rules.MatchCtx{}, err
	}
	nums := map[int]string{}
	for _, r := range rows {
		nums[int(asInt(r["innings_number"]))] = asStr(r["id"])
	}
	return rules.MatchCtx{TeamAID: asStr(m["team_a_id"]), TeamBID: asStr(m["team_b_id"]), Squads: sq, InningsNumbers: nums}, nil
}

func (in InningsInput) norm() InningsInput {
	in.StartedAt, in.FinishedAt, in.CaptainPlayerID = blankToNil(in.StartedAt), blankToNil(in.FinishedAt), blankToNil(in.CaptainPlayerID)
	in.WicketkeeperPlayerID, in.Closure, in.Comments, in.Overs = blankToNil(in.WicketkeeperPlayerID), blankToNil(in.Closure), blankToNil(in.Comments), blankToNil(in.Overs)
	if in.Status == "" {
		in.Status = "not_started"
	}
	return in
}

func (w *Writer) validateInnings(in InningsInput, selfID string, m Row, extras ExtrasInput) (map[string]any, error) {
	mc, err := w.matchCtx(m)
	if err != nil {
		return nil, err
	}
	var c rules.Collector
	balls := parseOvers(&c, "overs", in.Overs)
	bowling := mc.BowlingTeamFor(in.BattingTeamID)
	c.Merge("", rules.ValidateInnings(rules.Innings{InningsNumber: in.InningsNumber, BattingTeamID: in.BattingTeamID, BowlingTeamID: bowling,
		StartedAt: in.StartedAt, FinishedAt: in.FinishedAt, DurationMinutes: in.DurationMinutes, CaptainPlayerID: in.CaptainPlayerID,
		WicketkeeperPlayerID: in.WicketkeeperPlayerID, Byes: extras.Byes, LegByes: extras.LegByes, Wides: extras.Wides,
		NoBalls: extras.NoBalls, Penalty: extras.PenaltyRuns, LegalBalls: balls, Wickets: in.Wickets, Status: in.Status,
		Closure: in.Closure, Comments: in.Comments}, selfID, mc))
	if err := c.Err(); err != nil {
		return nil, err
	}
	return map[string]any{"match_id": asStr(m["id"]), "innings_number": in.InningsNumber, "batting_team_id": in.BattingTeamID,
		"bowling_team_id": bowling, "started_at": in.StartedAt, "finished_at": in.FinishedAt, "duration_minutes": in.DurationMinutes,
		"captain_player_id": in.CaptainPlayerID, "wicketkeeper_player_id": in.WicketkeeperPlayerID, "legal_balls": balls,
		"wickets": in.Wickets, "status": in.Status, "closure": in.Closure, "comments": in.Comments}, nil
}

// CreateInnings adds an innings to a match.
func (e *Env) CreateInnings(ctx context.Context, matchID string, in InningsInput) (string, error) {
	in = in.norm()
	id := e.NewID()
	return id, e.Exec(ctx, func(w *Writer) error {
		m, err := w.loadMatchForEdit(matchID)
		if err != nil {
			return err
		}
		cols, err := w.validateInnings(in, id, m, ExtrasInput{})
		if err != nil {
			return err
		}
		for k, v := range map[string]any{"byes": 0, "leg_byes": 0, "wides": 0, "no_balls": 0, "penalty_runs": 0} {
			cols[k] = v
		}
		return w.Create("innings", id, cols)
	})
}

func (w *Writer) inningsForEdit(id string) (inn, match Row, err error) {
	inn, err = w.Live("innings", id)
	if err != nil {
		return nil, nil, err
	}
	if err := w.requireEdit("innings", inn); err != nil {
		return nil, nil, err
	}
	match, err = w.Live("matches", asStr(inn["match_id"]))
	return inn, match, err
}

func extrasOf(r Row) ExtrasInput {
	return ExtrasInput{Byes: int(asInt(r["byes"])), LegByes: int(asInt(r["leg_byes"])), Wides: int(asInt(r["wides"])),
		NoBalls: int(asInt(r["no_balls"])), PenaltyRuns: int(asInt(r["penalty_runs"]))}
}

// UpdateInnings edits the innings header.
func (e *Env) UpdateInnings(ctx context.Context, id string, in InningsInput) error {
	in = in.norm()
	return e.Exec(ctx, func(w *Writer) error {
		inn, m, err := w.inningsForEdit(id)
		if err != nil {
			return err
		}
		cols, err := w.validateInnings(in, id, m, extrasOf(inn))
		if err != nil {
			return err
		}
		delete(cols, "match_id")
		_, err = w.Update("innings", id, cols)
		return err
	})
}

// DeleteInnings deletes an innings (children follow it on the server).
func (e *Env) DeleteInnings(ctx context.Context, id string) error {
	return e.Exec(ctx, func(w *Writer) error {
		if _, _, err := w.inningsForEdit(id); err != nil {
			return err
		}
		return w.Delete("innings", id)
	})
}

// SetExtras sets byes, leg byes, wides, no-balls and penalty runs.
func (e *Env) SetExtras(ctx context.Context, inningsID string, in ExtrasInput) error {
	if err := rules.ValidateExtras(in.Byes, in.LegByes, in.Wides, in.NoBalls, in.PenaltyRuns); err != nil {
		return err
	}
	return e.Exec(ctx, func(w *Writer) error {
		if _, _, err := w.inningsForEdit(inningsID); err != nil {
			return err
		}
		_, err := w.Update("innings", inningsID, map[string]any{"byes": in.Byes, "leg_byes": in.LegByes, "wides": in.Wides,
			"no_balls": in.NoBalls, "penalty_runs": in.PenaltyRuns})
		return err
	})
}

// inningsCtx is the squads and fielding keeper of an innings.
func (w *Writer) inningsCtx(inn, m Row) (rules.InningsCtx, error) {
	sq, err := w.squads(asStr(m["id"]))
	if err != nil {
		return rules.InningsCtx{}, err
	}
	ctx := rules.InningsCtx{BattingSquad: sq[asStr(inn["batting_team_id"])], BowlingSquad: sq[asStr(inn["bowling_team_id"])]}
	// The fielding side's keeper is the keeper of the innings that side bats
	// in (BACKEND_GAPS #11); unknown → the server judges.
	rows, err := w.Rows(`SELECT wicketkeeper_player_id FROM innings WHERE match_id = ? AND batting_team_id = ? AND deleted_at IS NULL
		AND wicketkeeper_player_id IS NOT NULL ORDER BY innings_number LIMIT 1`, m["id"], inn["bowling_team_id"])
	if err != nil {
		return ctx, err
	}
	if len(rows) == 1 {
		ctx.KeeperID = strPtr(rows[0]["wicketkeeper_player_id"])
	}
	return ctx, nil
}

func (e BattingEntryInput) rules() rules.BattingEntry {
	ms := make([]rules.BatterMilestone, len(e.Milestones))
	for i, m := range e.Milestones {
		ms[i] = rules.BatterMilestone{MilestoneRuns: m.MilestoneRuns, Minutes: m.Minutes, Balls: m.Balls}
	}
	return rules.BattingEntry{ID: e.ID, BattingPosition: e.BattingPosition, PlayerID: e.PlayerID, DismissalTypeID: e.DismissalTypeID,
		FielderPlayerID: e.FielderPlayerID, FielderName: e.FielderName, BowlerPlayerID: e.BowlerPlayerID, Runs: e.Runs,
		Minutes: e.Minutes, Balls: e.Balls, Fours: e.Fours, Sixes: e.Sixes, Milestones: ms}
}

func (e BattingEntryInput) norm() BattingEntryInput {
	e.DismissalTypeID, e.FielderPlayerID, e.FielderName, e.BowlerPlayerID = blankToNil(e.DismissalTypeID), blankToNil(e.FielderPlayerID), blankToNil(e.FielderName), blankToNil(e.BowlerPlayerID)
	if e.FielderName != nil {
		n := rules.NormalizeName(*e.FielderName)
		e.FielderName = &n
	}
	return e
}

// ReplaceBatting replaces the whole batting card with its batter milestones.
func (e *Env) ReplaceBatting(ctx context.Context, inningsID string, entries []BattingEntryInput) error {
	return e.Exec(ctx, func(w *Writer) error { return w.replaceBatting(inningsID, entries) })
}

func (w *Writer) currentBatting(inningsID string) ([]BattingEntryInput, error) {
	rows, err := w.Rows(`SELECT * FROM batting_entries WHERE innings_id = ? AND deleted_at IS NULL ORDER BY batting_position`, inningsID)
	if err != nil {
		return nil, err
	}
	out := make([]BattingEntryInput, 0, len(rows))
	for _, r := range rows {
		ms, err := w.Rows(`SELECT milestone_runs, minutes, balls FROM batting_milestones WHERE batting_entry_id = ? AND deleted_at IS NULL ORDER BY milestone_runs`, r["id"])
		if err != nil {
			return nil, err
		}
		mi := make([]MilestoneInput, len(ms))
		for i, m := range ms {
			mi[i] = MilestoneInput{MilestoneRuns: int(asInt(m["milestone_runs"])), Minutes: intPtr(m["minutes"]), Balls: intPtr(m["balls"])}
		}
		out = append(out, BattingEntryInput{ID: asStr(r["id"]), BattingPosition: int(asInt(r["batting_position"])), PlayerID: asStr(r["player_id"]),
			DismissalTypeID: strPtr(r["dismissal_type_id"]), FielderPlayerID: strPtr(r["fielder_player_id"]), FielderName: strPtr(r["fielder_name"]),
			BowlerPlayerID: strPtr(r["bowler_player_id"]), Runs: int(asInt(r["runs"])), Minutes: intPtr(r["minutes"]), Balls: intPtr(r["balls"]),
			Fours: int(asInt(r["fours"])), Sixes: int(asInt(r["sixes"])), Milestones: mi})
	}
	return out, nil
}

func (w *Writer) replaceBatting(inningsID string, entries []BattingEntryInput) error {
	inn, m, err := w.inningsForEdit(inningsID)
	if err != nil {
		return err
	}
	ictx, err := w.inningsCtx(inn, m)
	if err != nil {
		return err
	}
	ref, err := w.loadRefData()
	if err != nil {
		return err
	}
	rs := make([]rules.BattingEntry, len(entries))
	for i := range entries {
		entries[i] = entries[i].norm()
		rs[i] = entries[i].rules()
	}
	if err := rules.ValidateBattingCard(rs, ictx, ref); err != nil {
		return err
	}
	// FOW rows that reference a batting entry about to be deleted are moved
	// out of the way first (deleted now, recreated after the card), so the
	// server never sees a delete of a referenced entry (Section 6.6).
	type parkedFOW struct {
		cols     map[string]any
		outgoing string
	}
	var parked []parkedFOW
	onDelete := func(entryID string) error {
		rows, err := w.Rows(`SELECT * FROM fall_of_wickets WHERE innings_id = ? AND outgoing_batting_entry_id = ? AND deleted_at IS NULL`, inningsID, entryID)
		if err != nil {
			return err
		}
		for _, f := range rows {
			parked = append(parked, parkedFOW{cols: map[string]any{"wicket_number": f["wicket_number"], "score": f["score"], "at_balls": f["at_balls"]}, outgoing: entryID})
			if err := w.Delete("fall_of_wickets", asStr(f["id"])); err != nil {
				return err
			}
		}
		return nil
	}
	se := make([]sectionEntry, len(entries))
	for i, e := range entries {
		se[i] = sectionEntry{ID: e.ID, Cols: map[string]any{"batting_position": e.BattingPosition, "player_id": e.PlayerID,
			"dismissal_type_id": e.DismissalTypeID, "fielder_player_id": e.FielderPlayerID, "fielder_name": e.FielderName,
			"bowler_player_id": e.BowlerPlayerID, "runs": e.Runs, "minutes": e.Minutes, "balls": e.Balls, "fours": e.Fours, "sixes": e.Sixes}}
	}
	ids, recreated, err := w.replaceSection(sectionSpec{table: "batting_entries", parentCol: "innings_id", parentID: inningsID,
		slotCol: "batting_position", uniqueCols: []string{"player_id"}, onDelete: onDelete}, se)
	if err != nil {
		return err
	}
	for i, e := range entries {
		ms := make([]sectionEntry, len(e.Milestones))
		existing, err := w.Rows(`SELECT id, milestone_runs FROM batting_milestones WHERE batting_entry_id = ? AND deleted_at IS NULL`, ids[i])
		if err != nil {
			return err
		}
		byRuns := map[int64]string{}
		for _, r := range existing {
			byRuns[asInt(r["milestone_runs"])] = asStr(r["id"])
		}
		for j, m := range e.Milestones {
			ms[j] = sectionEntry{ID: byRuns[int64(m.MilestoneRuns)], Cols: map[string]any{"milestone_runs": m.MilestoneRuns, "minutes": m.Minutes, "balls": m.Balls}}
		}
		if _, _, err := w.replaceSection(sectionSpec{table: "batting_milestones", parentCol: "batting_entry_id", parentID: ids[i],
			uniqueCols: []string{"milestone_runs"}}, ms); err != nil {
			return err
		}
	}
	for _, p := range parked {
		cols := p.cols
		cols["innings_id"] = inningsID
		if nid, ok := recreated[p.outgoing]; ok {
			cols["outgoing_batting_entry_id"] = nid
		} else {
			cols["outgoing_batting_entry_id"] = nil // the batter left the card
		}
		if err := w.Create("fall_of_wickets", w.NewID(), cols); err != nil {
			return err
		}
	}
	return nil
}

// UpdateBattingEntry changes one batting row (validated against the card).
func (e *Env) UpdateBattingEntry(ctx context.Context, id string, in BattingEntryInput) error {
	return e.Exec(ctx, func(w *Writer) error {
		be, err := w.Live("batting_entries", id)
		if err != nil {
			return err
		}
		card, err := w.currentBatting(asStr(be["innings_id"]))
		if err != nil {
			return err
		}
		in.ID = id
		for i := range card {
			if card[i].ID == id {
				card[i] = in
			}
		}
		return w.replaceBatting(asStr(be["innings_id"]), card)
	})
}

// DeleteBattingEntry removes one batting row.
func (e *Env) DeleteBattingEntry(ctx context.Context, id string) error {
	return e.Exec(ctx, func(w *Writer) error {
		be, err := w.Live("batting_entries", id)
		if err != nil {
			return err
		}
		card, err := w.currentBatting(asStr(be["innings_id"]))
		if err != nil {
			return err
		}
		out := card[:0]
		for _, c := range card {
			if c.ID != id {
				out = append(out, c)
			}
		}
		return w.replaceBatting(asStr(be["innings_id"]), out)
	})
}

// ReplaceBowling replaces the whole bowling card.
func (e *Env) ReplaceBowling(ctx context.Context, inningsID string, entries []BowlingEntryInput) error {
	return e.Exec(ctx, func(w *Writer) error {
		inn, m, err := w.inningsForEdit(inningsID)
		if err != nil {
			return err
		}
		ictx, err := w.inningsCtx(inn, m)
		if err != nil {
			return err
		}
		ref, err := w.loadRefData()
		if err != nil {
			return err
		}
		cur, err := w.Rows(`SELECT bowling_type_id FROM bowling_entries WHERE innings_id = ? AND deleted_at IS NULL AND bowling_type_id IS NOT NULL`, inningsID)
		if err != nil {
			return err
		}
		curTypes := map[string]bool{}
		for _, r := range cur {
			curTypes[asStr(r["bowling_type_id"])] = true
		}
		var c rules.Collector
		rs := make([]rules.BowlingEntry, len(entries))
		balls := make([]int, len(entries))
		for i, e := range entries {
			entries[i].BowlingTypeID = blankToNil(e.BowlingTypeID)
			b := 0
			if p := parseOvers(&c, "entries."+itoa(i)+".overs", &entries[i].Overs); p != nil {
				b = *p
			}
			balls[i] = b
			rs[i] = rules.BowlingEntry{ID: e.ID, BowlingOrder: e.BowlingOrder, PlayerID: e.PlayerID, BowlingTypeID: entries[i].BowlingTypeID,
				LegalBalls: b, Maidens: e.Maidens, RunsConceded: e.RunsConceded, Wickets: e.Wickets, Wides: e.Wides, NoBalls: e.NoBalls}
		}
		c.Merge("", rules.ValidateBowlingCard(rs, ictx, ref, curTypes))
		if err := c.Err(); err != nil {
			return err
		}
		se := make([]sectionEntry, len(entries))
		for i, e := range entries {
			se[i] = sectionEntry{ID: e.ID, Cols: map[string]any{"bowling_order": e.BowlingOrder, "player_id": e.PlayerID,
				"bowling_type_id": e.BowlingTypeID, "legal_balls": balls[i], "maidens": e.Maidens, "runs_conceded": e.RunsConceded,
				"wickets": e.Wickets, "wides": e.Wides, "no_balls": e.NoBalls}}
		}
		_, _, err = w.replaceSection(sectionSpec{table: "bowling_entries", parentCol: "innings_id", parentID: inningsID,
			slotCol: "bowling_order", uniqueCols: []string{"player_id"}}, se)
		return err
	})
}

// ReplaceFallOfWickets replaces the FOW grid.
func (e *Env) ReplaceFallOfWickets(ctx context.Context, inningsID string, entries []FOWInput) error {
	return e.Exec(ctx, func(w *Writer) error {
		if _, _, err := w.inningsForEdit(inningsID); err != nil {
			return err
		}
		ref, err := w.loadRefData()
		if err != nil {
			return err
		}
		bat, err := w.Rows(`SELECT id, coalesce(dismissal_type_id, '') AS d FROM batting_entries WHERE innings_id = ? AND deleted_at IS NULL`, inningsID)
		if err != nil {
			return err
		}
		dis := map[string]string{}
		for _, b := range bat {
			dis[asStr(b["id"])] = asStr(b["d"])
		}
		var c rules.Collector
		rs := make([]rules.FOWEntry, len(entries))
		at := make([]*int, len(entries))
		for i, e := range entries {
			entries[i].OutgoingBattingEntryID = blankToNil(e.OutgoingBattingEntryID)
			at[i] = parseOvers(&c, "entries."+itoa(i)+".over", e.Over)
			rs[i] = rules.FOWEntry{ID: e.ID, WicketNumber: e.WicketNumber, Score: e.Score, AtBalls: at[i], OutgoingBattingEntryID: entries[i].OutgoingBattingEntryID}
		}
		c.Merge("", rules.ValidateFallOfWickets(rs, dis, ref))
		if err := c.Err(); err != nil {
			return err
		}
		se := make([]sectionEntry, len(entries))
		for i, e := range entries {
			se[i] = sectionEntry{ID: e.ID, Cols: map[string]any{"wicket_number": e.WicketNumber, "score": e.Score, "at_balls": at[i],
				"outgoing_batting_entry_id": e.OutgoingBattingEntryID}}
		}
		_, _, err = w.replaceSection(sectionSpec{table: "fall_of_wickets", parentCol: "innings_id", parentID: inningsID,
			slotCol: "wicket_number", uniqueCols: []string{"outgoing_batting_entry_id"}}, se)
		return err
	})
}

// ReplaceTeamMilestones replaces the team milestones (50, 100, …), keyed by runs.
func (e *Env) ReplaceTeamMilestones(ctx context.Context, inningsID string, entries []MilestoneInput) error {
	return e.Exec(ctx, func(w *Writer) error {
		if _, _, err := w.inningsForEdit(inningsID); err != nil {
			return err
		}
		rs := make([]rules.TeamMilestone, len(entries))
		for i, m := range entries {
			rs[i] = rules.TeamMilestone{MilestoneRuns: m.MilestoneRuns, Minutes: m.Minutes, Balls: m.Balls}
		}
		if err := rules.ValidateTeamMilestones(rs); err != nil {
			return err
		}
		return w.replaceKeyed("innings_milestones", inningsID, "milestone_runs", len(entries), func(i int) (int, map[string]any) {
			m := entries[i]
			return m.MilestoneRuns, map[string]any{"milestone_runs": m.MilestoneRuns, "minutes": m.Minutes, "balls": m.Balls}
		})
	})
}

// ReplaceOvers replaces the optional over-by-over table, keyed by over number.
func (e *Env) ReplaceOvers(ctx context.Context, inningsID string, entries []OverInput) error {
	return e.Exec(ctx, func(w *Writer) error {
		inn, m, err := w.inningsForEdit(inningsID)
		if err != nil {
			return err
		}
		ictx, err := w.inningsCtx(inn, m)
		if err != nil {
			return err
		}
		rs := make([]rules.OverEntry, len(entries))
		for i, o := range entries {
			entries[i].BowlerPlayerID = blankToNil(o.BowlerPlayerID)
			rs[i] = rules.OverEntry{OverNumber: o.OverNumber, Runs: o.Runs, Wickets: o.Wickets, BowlerPlayerID: entries[i].BowlerPlayerID}
		}
		if err := rules.ValidateOvers(rs, ictx); err != nil {
			return err
		}
		return w.replaceKeyed("innings_overs", inningsID, "over_number", len(entries), func(i int) (int, map[string]any) {
			o := entries[i]
			return o.OverNumber, map[string]any{"over_number": o.OverNumber, "runs": o.Runs, "wickets": o.Wickets, "bowler_player_id": o.BowlerPlayerID}
		})
	})
}

// replaceKeyed replaces child rows matched by a unique key column.
func (w *Writer) replaceKeyed(table, inningsID, keyCol string, n int, entry func(i int) (int, map[string]any)) error {
	existing, err := w.Rows("SELECT id, "+ident(keyCol)+" AS k FROM "+ident(table)+" WHERE innings_id = ? AND deleted_at IS NULL", inningsID)
	if err != nil {
		return err
	}
	byKey := map[int64]string{}
	for _, r := range existing {
		byKey[asInt(r["k"])] = asStr(r["id"])
	}
	se := make([]sectionEntry, n)
	for i := 0; i < n; i++ {
		k, cols := entry(i)
		se[i] = sectionEntry{ID: byKey[int64(k)], Cols: cols}
	}
	_, _, err = w.replaceSection(sectionSpec{table: table, parentCol: "innings_id", parentID: inningsID, uniqueCols: []string{keyCol}}, se)
	return err
}

// ErrNoInnings is returned when an innings id does not exist.
var ErrNoInnings = apperr.New(apperr.NotFound)
