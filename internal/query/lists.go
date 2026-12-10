package query

import (
	"context"
	"database/sql"

	"github.com/upca/cricketsummary/internal/apperr"
)

// MatchListItem is one row of the match list.
type MatchListItem struct {
	ID          string  `json:"id"`
	MatchDate   string  `json:"match_date"`
	MatchTime   *string `json:"match_time"`
	MatchNumber *string `json:"match_number"`
	Tournament  Ref     `json:"tournament"`
	TeamA       Ref     `json:"team_a"`
	TeamB       Ref     `json:"team_b"`
	Status      string  `json:"status"`
	Result      *Ref    `json:"result_type"`
	Winner      *Ref    `json:"winner"`
	SyncState   string  `json:"sync_state"`
	Access      Access  `json:"access"`
}

var matchSorts = map[string]sortSpec{
	"-match_date": {expr: "x.match_date", desc: true},
	"match_date":  {expr: "x.match_date"},
}

// Matches lists visible matches (filters: tournament_id, zone_id,
// competition_category_id, team_id, status, date_from, date_to; q).
func (qq Queries) Matches(ctx context.Context, q ListQuery) (Page[MatchListItem], error) {
	if err := checkFilters(q.Filters, "tournament_id", "zone_id", "competition_category_id", "team_id", "status", "date_from", "date_to"); err != nil {
		return Page[MatchListItem]{}, err
	}
	s, _, err := pickSort(matchSorts, q.Sort, "-match_date")
	if err != nil {
		return Page[MatchListItem]{}, err
	}
	where := []string{"x.deleted_at IS NULL", "x.l_is_stub = 0"}
	var args []any
	f := q.Filters
	add := func(cond string, v any) { where = append(where, cond); args = append(args, v) }
	if v := f["tournament_id"]; v != "" {
		add("x.tournament_id = ?", v)
	}
	if v := f["zone_id"]; v != "" {
		add("x.zone_id = ?", v)
	}
	if v := f["competition_category_id"]; v != "" {
		add("t.competition_category_id = ?", v)
	}
	if v := f["team_id"]; v != "" {
		where = append(where, "(x.team_a_id = ? OR x.team_b_id = ?)")
		args = append(args, v, v)
	}
	if v := f["status"]; v != "" {
		add("x.status = ?", v)
	}
	if v := f["date_from"]; v != "" {
		add("x.match_date >= ?", v)
	}
	if v := f["date_to"]; v != "" {
		add("x.match_date <= ?", v)
	}
	if q.Q != "" {
		l := likeArg(q.Q)
		where = append(where, `(ta.team_name LIKE ? ESCAPE '\' OR tb.team_name LIKE ? ESCAPE '\' OR t.name LIKE ? ESCAPE '\' OR x.match_number LIKE ? ESCAPE '\')`)
		args = append(args, l, l, l, l)
	}
	sel := `SELECT x.id, x.match_date, x.match_time, x.match_number, x.tournament_id, coalesce(t.name, ''), x.team_a_id, coalesce(ta.team_name, ''),
		x.team_b_id, coalesce(tb.team_name, ''), x.status, x.result_type_id, rt.name, x.winner_team_id, tw.team_name,
		x.l_sync_state, x.l_access_level, x.l_access_reason, x.l_is_stub
		FROM matches x
		LEFT JOIN tournaments t ON t.id = x.tournament_id
		LEFT JOIN teams ta ON ta.id = x.team_a_id
		LEFT JOIN teams tb ON tb.id = x.team_b_id
		LEFT JOIN result_types rt ON rt.id = x.result_type_id
		LEFT JOIN teams tw ON tw.id = x.winner_team_id`
	return runPage(ctx, qq.DB, sel, where, args, s, q, func(rows *sql.Rows) (MatchListItem, any, string, error) {
		var m MatchListItem
		var mt, mn, rid, rname, wid, wname sql.NullString
		var stub int
		err := rows.Scan(&m.ID, &m.MatchDate, &mt, &mn, &m.Tournament.ID, &m.Tournament.Name, &m.TeamA.ID, &m.TeamA.Name,
			&m.TeamB.ID, &m.TeamB.Name, &m.Status, &rid, &rname, &wid, &wname, &m.SyncState, &m.Access.Level, &m.Access.Reason, &stub)
		m.MatchTime, m.MatchNumber, m.Result, m.Winner = ns(mt), ns(mn), refOf(rid, rname), refOf(wid, wname)
		m.Access.IsStub = stub == 1
		return m, m.MatchDate, m.ID, err
	})
}

// PlayerListItem is one row of the player list.
type PlayerListItem struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	DisplayName  string `json:"display_name"`
	District     *Ref   `json:"district"`
	Zone         *Ref   `json:"zone"`
	PlayerType   *Ref   `json:"player_type"`
	BattingStyle *Ref   `json:"batting_style"`
	Age          *int   `json:"age"`
	SyncState    string `json:"sync_state"`
	Access       Access `json:"access"`
}

func nocaseSorts(col string) map[string]sortSpec {
	e := "x." + col + " COLLATE NOCASE"
	return map[string]sortSpec{"name": {expr: e}, "-name": {expr: e, desc: true}}
}

var (
	playerSorts = nocaseSorts("display_name")
	teamSorts   = nocaseSorts("team_name")
	masterSorts = nocaseSorts("name")
)

// Players lists visible players (filters: district_id, zone_id,
// player_type_id, batting_style_id, bowling_type_id, team_id; q).
func (qq Queries) Players(ctx context.Context, q ListQuery) (Page[PlayerListItem], error) {
	if err := checkFilters(q.Filters, "district_id", "zone_id", "player_type_id", "batting_style_id", "bowling_type_id", "team_id"); err != nil {
		return Page[PlayerListItem]{}, err
	}
	s, _, err := pickSort(playerSorts, q.Sort, "name")
	if err != nil {
		return Page[PlayerListItem]{}, err
	}
	where := []string{"x.deleted_at IS NULL", "x.l_is_stub = 0"}
	var args []any
	for _, k := range []string{"district_id", "zone_id", "player_type_id", "batting_style_id"} {
		if v := q.Filters[k]; v != "" {
			where = append(where, "x."+k+" = ?")
			args = append(args, v)
		}
	}
	if v := q.Filters["bowling_type_id"]; v != "" {
		where = append(where, "EXISTS (SELECT 1 FROM player_bowling_types b WHERE b.player_id = x.id AND b.bowling_type_id = ? AND b.deleted_at IS NULL)")
		args = append(args, v)
	}
	if v := q.Filters["team_id"]; v != "" {
		where = append(where, "EXISTS (SELECT 1 FROM team_players tp WHERE tp.player_id = x.id AND tp.team_id = ? AND tp.deleted_at IS NULL)")
		args = append(args, v)
	}
	if q.Q != "" {
		l := likeArg(q.Q)
		where = append(where, `(x.display_name LIKE ? ESCAPE '\' OR x.name LIKE ? ESCAPE '\')`)
		args = append(args, l, l)
	}
	sel := `SELECT x.id, x.display_name, x.name, x.display_name, x.district_id, d.name, x.zone_id, z.zone_name,
		x.player_type_id, pt.name, x.batting_style_id, bs.name, x.age, x.l_sync_state, x.l_access_level, x.l_access_reason
		FROM players x
		LEFT JOIN districts d ON d.id = x.district_id LEFT JOIN zones z ON z.id = x.zone_id
		LEFT JOIN player_types pt ON pt.id = x.player_type_id LEFT JOIN batting_styles bs ON bs.id = x.batting_style_id`
	return runPage(ctx, qq.DB, sel, where, args, s, q, func(rows *sql.Rows) (PlayerListItem, any, string, error) {
		var p PlayerListItem
		var sortName string
		var did, dn, zid, zn, ptid, ptn, bsid, bsn sql.NullString
		var age sql.NullInt64
		err := rows.Scan(&p.ID, &sortName, &p.Name, &p.DisplayName, &did, &dn, &zid, &zn, &ptid, &ptn, &bsid, &bsn, &age,
			&p.SyncState, &p.Access.Level, &p.Access.Reason)
		p.District, p.Zone, p.PlayerType, p.BattingStyle, p.Age = refOf(did, dn), refOf(zid, zn), refOf(ptid, ptn), refOf(bsid, bsn), ni(age)
		return p, sortName, p.ID, err
	})
}

// TeamListItem is one row of the team list.
type TeamListItem struct {
	ID          string  `json:"id"`
	TeamName    string  `json:"team_name"`
	ShortName   *string `json:"short_name"`
	Zone        *Ref    `json:"zone"`
	District    *Ref    `json:"district"`
	RosterCount int     `json:"roster_count"`
	SyncState   string  `json:"sync_state"`
	Access      Access  `json:"access"`
}

// Teams lists visible teams (filters: zone_id, district_id; q).
func (qq Queries) Teams(ctx context.Context, q ListQuery) (Page[TeamListItem], error) {
	if err := checkFilters(q.Filters, "zone_id", "district_id"); err != nil {
		return Page[TeamListItem]{}, err
	}
	s, _, err := pickSort(teamSorts, q.Sort, "name")
	if err != nil {
		return Page[TeamListItem]{}, err
	}
	where := []string{"x.deleted_at IS NULL", "x.l_is_stub = 0"}
	var args []any
	for _, k := range []string{"zone_id", "district_id"} {
		if v := q.Filters[k]; v != "" {
			where = append(where, "x."+k+" = ?")
			args = append(args, v)
		}
	}
	if q.Q != "" {
		l := likeArg(q.Q)
		where = append(where, `(x.team_name LIKE ? ESCAPE '\' OR x.short_name LIKE ? ESCAPE '\')`)
		args = append(args, l, l)
	}
	sel := `SELECT x.id, x.team_name, x.team_name, x.short_name, x.zone_id, z.zone_name, x.district_id, d.name,
		(SELECT count(*) FROM team_players tp WHERE tp.team_id = x.id AND tp.deleted_at IS NULL), x.l_sync_state, x.l_access_level, x.l_access_reason
		FROM teams x
		LEFT JOIN zones z ON z.id = x.zone_id LEFT JOIN districts d ON d.id = x.district_id`
	return runPage(ctx, qq.DB, sel, where, args, s, q, func(rows *sql.Rows) (TeamListItem, any, string, error) {
		var t TeamListItem
		var sortName string
		var sn, zid, zn, did, dn sql.NullString
		err := rows.Scan(&t.ID, &sortName, &t.TeamName, &sn, &zid, &zn, &did, &dn, &t.RosterCount, &t.SyncState, &t.Access.Level, &t.Access.Reason)
		t.ShortName, t.Zone, t.District = ns(sn), refOf(zid, zn), refOf(did, dn)
		return t, sortName, t.ID, err
	})
}

// MasterListItem is one row of a master list. Tournament-only fields are nil
// for other kinds.
type MasterListItem struct {
	ID                  string  `json:"id"`
	Name                string  `json:"name"`
	Season              *string `json:"season,omitempty"`
	CompetitionCategory *Ref    `json:"competition_category,omitempty"`
	Zone                *Ref    `json:"zone,omitempty"`
	StartDate           *string `json:"start_date,omitempty"`
	EndDate             *string `json:"end_date,omitempty"`
	OwnerUserID         *string `json:"owner_user_id"`
	SyncState           string  `json:"sync_state"`
	Access              Access  `json:"access"`
}

// MasterTables maps master kinds to tables.
var MasterTables = map[string]string{"tournament": "tournaments", "ground": "grounds", "umpire": "umpires", "referee": "referees", "scorer": "scorers"}

// Masters lists one kind of master (tournaments also filter by
// competition_category_id and zone_id).
func (qq Queries) Masters(ctx context.Context, kind string, q ListQuery) (Page[MasterListItem], error) {
	table, ok := MasterTables[kind]
	if !ok {
		return Page[MasterListItem]{}, apperr.WithMessage(apperr.ValidationFailed, "Unknown master kind.")
	}
	allowed := []string{}
	if table == "tournaments" {
		allowed = []string{"competition_category_id", "zone_id"}
	}
	if err := checkFilters(q.Filters, allowed...); err != nil {
		return Page[MasterListItem]{}, err
	}
	s, _, err := pickSort(masterSorts, q.Sort, "name")
	if err != nil {
		return Page[MasterListItem]{}, err
	}
	where := []string{"x.deleted_at IS NULL", "x.l_is_stub = 0"}
	var args []any
	for _, k := range allowed {
		if v := q.Filters[k]; v != "" {
			where = append(where, "x."+k+" = ?")
			args = append(args, v)
		}
	}
	if q.Q != "" {
		where = append(where, `x.name LIKE ? ESCAPE '\'`)
		args = append(args, likeArg(q.Q))
	}
	extra := "NULL, NULL, NULL, NULL, NULL, NULL, NULL"
	join := ""
	if table == "tournaments" {
		extra = "x.season, x.competition_category_id, cc.name, x.zone_id, z.zone_name, x.start_date, x.end_date"
		join = " LEFT JOIN competition_categories cc ON cc.id = x.competition_category_id LEFT JOIN zones z ON z.id = x.zone_id"
	}
	sel := `SELECT x.id, x.name, x.name, ` + extra + `, x.owner_user_id, x.l_sync_state, x.l_access_level, x.l_access_reason
		FROM ` + table + ` x` + join
	return runPage(ctx, qq.DB, sel, where, args, s, q, func(rows *sql.Rows) (MasterListItem, any, string, error) {
		var m MasterListItem
		var sortName string
		var season, ccid, ccn, zid, zn, sd, ed, owner sql.NullString
		err := rows.Scan(&m.ID, &sortName, &m.Name, &season, &ccid, &ccn, &zid, &zn, &sd, &ed, &owner, &m.SyncState, &m.Access.Level, &m.Access.Reason)
		m.Season, m.CompetitionCategory, m.Zone, m.StartDate, m.EndDate, m.OwnerUserID = ns(season), refOf(ccid, ccn), refOf(zid, zn), ns(sd), ns(ed), ns(owner)
		return m, sortName, m.ID, err
	})
}

// Dashboard is the local dashboard summary (BE §10.15 /dashboard/summary,
// computed from what this device holds).
type Dashboard struct {
	Teams            int            `json:"teams"`
	Players          int            `json:"players"`
	Tournaments      int            `json:"tournaments"`
	Matches          int            `json:"matches"`
	MatchesByStatus  map[string]int `json:"matches_by_status"`
	PendingChanges   int            `json:"pending_changes"`
	LastSyncSuccess  *string        `json:"last_sync_success_at"`
	SnapshotComplete bool           `json:"snapshot_complete"`
}

// DashboardSummary counts visible records. Filters narrow the match counts
// (tournament_id, zone_id, date_from, date_to).
func (qq Queries) DashboardSummary(ctx context.Context, filters map[string]string) (Dashboard, error) {
	if err := checkFilters(filters, "tournament_id", "zone_id", "date_from", "date_to"); err != nil {
		return Dashboard{}, err
	}
	d := Dashboard{MatchesByStatus: map[string]int{"draft": 0, "in_progress": 0, "completed": 0, "finalized": 0}}
	mw := "deleted_at IS NULL AND l_is_stub = 0"
	var margs []any
	for k, col := range map[string]string{"tournament_id": "tournament_id = ?", "zone_id": "zone_id = ?", "date_from": "match_date >= ?", "date_to": "match_date <= ?"} {
		if v := filters[k]; v != "" {
			mw += " AND " + col
			margs = append(margs, v)
		}
	}
	err := qq.DB.Read(ctx, func(r *sql.DB) error {
		if err := r.QueryRowContext(ctx, `SELECT
			(SELECT count(*) FROM teams WHERE deleted_at IS NULL AND l_is_stub = 0),
			(SELECT count(*) FROM players WHERE deleted_at IS NULL AND l_is_stub = 0),
			(SELECT count(*) FROM tournaments WHERE deleted_at IS NULL AND l_is_stub = 0),
			(SELECT count(*) FROM outbox WHERE status IN ('pending', 'in_flight', 'deferred'))`).Scan(&d.Teams, &d.Players, &d.Tournaments, &d.PendingChanges); err != nil {
			return err
		}
		rows, err := r.QueryContext(ctx, "SELECT status, count(*) FROM matches WHERE "+mw+" GROUP BY status", margs...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var st string
			var n int
			if err := rows.Scan(&st, &n); err != nil {
				return err
			}
			d.MatchesByStatus[st] = n
			d.Matches += n
		}
		if err := rows.Err(); err != nil {
			return err
		}
		var last sql.NullString
		var snap string
		if err := r.QueryRowContext(ctx, "SELECT last_success_at, snapshot_status FROM sync_state WHERE id = 1").Scan(&last, &snap); err != nil {
			return err
		}
		d.LastSyncSuccess, d.SnapshotComplete = ns(last), snap == "complete"
		return nil
	})
	return d, err
}
