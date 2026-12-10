// Package core holds every local write (Section 6). Each user operation is
// one command run in one SQLite transaction that writes the rows, coalesces
// the outbox, appends a local revision for the match aggregate, recomputes
// l_calc, and only then commits. Bindings call commands; React never writes.
package core

import (
	"fmt"

	"github.com/upca/cricketsummary/internal/overs"
)

// Resource describes one mirrored, writable table.
type Resource struct {
	Table      string
	Scoped     bool   // scoped root with owner_user_id
	Match      bool   // part of the match aggregate (lock rules, revisions)
	Parent     string // column pointing at the parent row ("" for roots)
	ParentType string // parent table
	// PushFields are the local columns sent in push `fields` (Section 6.2),
	// in BE's REST FormRequest names except the overs mapping below.
	PushFields []string
}

// Resources lists every table the desktop writes.
var Resources = map[string]Resource{
	"tournaments": {Table: "tournaments", Scoped: true, PushFields: []string{"name", "season", "competition_category_id", "zone_id", "start_date", "end_date"}},
	"grounds":     {Table: "grounds", Scoped: true, PushFields: []string{"name"}},
	"umpires":     {Table: "umpires", Scoped: true, PushFields: []string{"name"}},
	"referees":    {Table: "referees", Scoped: true, PushFields: []string{"name"}},
	"scorers":     {Table: "scorers", Scoped: true, PushFields: []string{"name"}},
	"players": {Table: "players", Scoped: true, PushFields: []string{"name", "district_id", "zone_id", "player_type_id",
		"batting_style_id", "age", "date_of_birth"}},
	"player_bowling_types": {Table: "player_bowling_types", Parent: "player_id", ParentType: "players",
		PushFields: []string{"player_id", "bowling_type_id", "slot"}},
	"teams": {Table: "teams", Scoped: true, PushFields: []string{"team_name", "short_name", "zone_id", "district_id"}},
	"team_players": {Table: "team_players", Parent: "team_id", ParentType: "teams",
		PushFields: []string{"team_id", "player_id", "slot", "is_default_captain", "is_default_wicketkeeper", "joined_at"}},
	"matches": {Table: "matches", Scoped: true, Match: true, PushFields: []string{"tournament_id", "zone_id", "match_number",
		"team_a_id", "team_b_id", "overs_per_innings", "toss_winner_team_id", "toss_decision", "match_date", "match_time",
		"ground_id", "umpire_1_id", "umpire_2_id", "referee_id", "scorer_id", "result_type_id", "winner_team_id",
		"win_margin", "win_margin_type", "result_text", "player_of_match_id"}},
	"match_squads": {Table: "match_squads", Match: true, Parent: "match_id", ParentType: "matches",
		PushFields: []string{"match_id", "team_id", "player_id", "slot"}},
	"innings": {Table: "innings", Match: true, Parent: "match_id", ParentType: "matches",
		PushFields: []string{"match_id", "innings_number", "batting_team_id", "started_at", "finished_at", "duration_minutes",
			"captain_player_id", "wicketkeeper_player_id", "byes", "leg_byes", "wides", "no_balls", "penalty_runs",
			"legal_balls", "wickets", "status", "closure", "comments"}},
	"batting_entries": {Table: "batting_entries", Match: true, Parent: "innings_id", ParentType: "innings",
		PushFields: []string{"innings_id", "batting_position", "player_id", "dismissal_type_id", "fielder_player_id",
			"fielder_name", "bowler_player_id", "runs", "minutes", "balls", "fours", "sixes"}},
	"batting_milestones": {Table: "batting_milestones", Match: true, Parent: "batting_entry_id", ParentType: "batting_entries",
		PushFields: []string{"batting_entry_id", "milestone_runs", "minutes", "balls"}},
	"bowling_entries": {Table: "bowling_entries", Match: true, Parent: "innings_id", ParentType: "innings",
		PushFields: []string{"innings_id", "bowling_order", "player_id", "bowling_type_id", "legal_balls", "maidens",
			"runs_conceded", "wickets", "wides", "no_balls"}},
	"fall_of_wickets": {Table: "fall_of_wickets", Match: true, Parent: "innings_id", ParentType: "innings",
		PushFields: []string{"innings_id", "wicket_number", "score", "at_balls", "outgoing_batting_entry_id"}},
	"innings_milestones": {Table: "innings_milestones", Match: true, Parent: "innings_id", ParentType: "innings",
		PushFields: []string{"innings_id", "milestone_runs", "minutes", "balls"}},
	"innings_overs": {Table: "innings_overs", Match: true, Parent: "innings_id", ParentType: "innings",
		PushFields: []string{"innings_id", "over_number", "runs", "wickets", "bowler_player_id"}},
}

// NeverSent columns must never appear in push fields (Section 6.2).
var NeverSent = map[string]bool{
	"id": true, "version": true, "runs_by_bat": true, "extras_total": true, "grand_total": true,
	"computed_wickets": true, "totals_computed_at": true, "display_name": true, "name_seq": true, "dedupe_key": true,
	"owner_user_id": true, "locked_device_id": true, "locked_by_user_id": true, "locked_at": true,
	"finalized_at": true, "finalized_by": true, "created_by": true, "updated_by": true, "created_device_id": true,
	"updated_device_id": true, "created_at": true, "updated_at": true, "deleted_at": true, "last_change_seq": true,
	"field_clock": true, "bowling_team_id": true,
}

// boolColumns are sent as JSON booleans.
var boolColumns = map[string]bool{"is_default_captain": true, "is_default_wicketkeeper": true}

// PushName maps a local column to its push field name. Overs travel as
// "O.B" strings: `overs` on bowling entries and innings, `over` on FOW.
func PushName(table, col string) string {
	switch {
	case col == "legal_balls" && (table == "bowling_entries" || table == "innings"):
		return "overs"
	case col == "at_balls" && table == "fall_of_wickets":
		return "over"
	}
	return col
}

// PushValue converts a stored value to its push JSON value.
func PushValue(table, col string, v any) any {
	if v == nil {
		return nil
	}
	if boolColumns[col] {
		return asInt(v) != 0
	}
	if PushName(table, col) != col {
		return overs.MustNotation(int(asInt(v)))
	}
	return v
}

// pushFields builds the push `fields` object for the given local columns.
func pushFields(table string, row Row, cols []string) map[string]any {
	out := make(map[string]any, len(cols))
	for _, c := range cols {
		out[PushName(table, c)] = PushValue(table, c, row[c])
	}
	return out
}

func resource(table string) (Resource, error) {
	r, ok := Resources[table]
	if !ok {
		return Resource{}, fmt.Errorf("core: %q is not a writable resource", table)
	}
	return r, nil
}

func isPushField(r Resource, col string) bool {
	for _, c := range r.PushFields {
		if c == col {
			return true
		}
	}
	return false
}
