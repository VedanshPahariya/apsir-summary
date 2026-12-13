package query

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/upca/cricketsummary/internal/apperr"
)

// PlayerDetail is one player with bowling types and teams.
type PlayerDetail struct {
	PlayerListItem
	DateOfBirth  *string `json:"date_of_birth"`
	NameSeq      *int    `json:"name_seq"`
	BowlingTypes []Ref   `json:"bowling_types"`
	Teams        []Ref   `json:"teams"`
	Version      int     `json:"version"`
	OwnerUserID  *string `json:"owner_user_id"`
}

// Player returns one player.
func (qq Queries) Player(ctx context.Context, id string) (*PlayerDetail, error) {
	var d *PlayerDetail
	err := qq.DB.Read(ctx, func(r *sql.DB) error {
		var p PlayerDetail
		var did, dn, zid, zn, ptid, ptn, bsid, bsn, dob, owner sql.NullString
		var age, seq sql.NullInt64
		var stub int
		err := r.QueryRowContext(ctx, `SELECT x.id, x.name, x.display_name, x.district_id, d.name, x.zone_id, z.zone_name, x.player_type_id, pt.name,
			x.batting_style_id, bs.name, x.age, x.date_of_birth, x.name_seq, x.version, x.owner_user_id, x.l_sync_state, x.l_access_level, x.l_access_reason, x.l_is_stub
			FROM players x LEFT JOIN districts d ON d.id = x.district_id LEFT JOIN zones z ON z.id = x.zone_id
			LEFT JOIN player_types pt ON pt.id = x.player_type_id LEFT JOIN batting_styles bs ON bs.id = x.batting_style_id
			WHERE x.id = ? AND x.deleted_at IS NULL`, id).Scan(&p.ID, &p.Name, &p.DisplayName, &did, &dn, &zid, &zn, &ptid, &ptn, &bsid, &bsn,
			&age, &dob, &seq, &p.Version, &owner, &p.SyncState, &p.Access.Level, &p.Access.Reason, &stub)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		p.District, p.Zone, p.PlayerType, p.BattingStyle = refOf(did, dn), refOf(zid, zn), refOf(ptid, ptn), refOf(bsid, bsn)
		p.Age, p.DateOfBirth, p.NameSeq, p.OwnerUserID, p.Access.IsStub = ni(age), ns(dob), ni(seq), ns(owner), stub == 1
		if p.BowlingTypes, err = refs(ctx, r, `SELECT b.bowling_type_id, t.name FROM player_bowling_types b JOIN bowling_types t ON t.id = b.bowling_type_id
			WHERE b.player_id = ? AND b.deleted_at IS NULL ORDER BY b.slot`, id); err != nil {
			return err
		}
		if p.Teams, err = refs(ctx, r, `SELECT t.id, t.team_name FROM team_players tp JOIN teams t ON t.id = tp.team_id
			WHERE tp.player_id = ? AND tp.deleted_at IS NULL AND t.deleted_at IS NULL ORDER BY t.team_name`, id); err != nil {
			return err
		}
		d = &p
		return nil
	})
	if err == nil && d == nil {
		return nil, apperr.New(apperr.NotFound)
	}
	return d, err
}

func refs(ctx context.Context, r *sql.DB, q string, args ...any) ([]Ref, error) {
	rows, err := r.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Ref{}
	for rows.Next() {
		var x Ref
		if err := rows.Scan(&x.ID, &x.Name); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// RosterEntry is one team_players row.
type RosterEntry struct {
	ID                    string  `json:"id"`
	Slot                  int     `json:"slot"`
	Player                Ref     `json:"player"`
	IsDefaultCaptain      bool    `json:"is_default_captain"`
	IsDefaultWicketkeeper bool    `json:"is_default_wicketkeeper"`
	JoinedAt              *string `json:"joined_at"`
	SyncState             string  `json:"sync_state"`
}

// TeamDetail is one team with its roster.
type TeamDetail struct {
	TeamListItem
	Version     int           `json:"version"`
	OwnerUserID *string       `json:"owner_user_id"`
	Roster      []RosterEntry `json:"roster"`
}

// Team returns one team with its roster.
func (qq Queries) Team(ctx context.Context, id string) (*TeamDetail, error) {
	var d *TeamDetail
	err := qq.DB.Read(ctx, func(r *sql.DB) error {
		var t TeamDetail
		var sn, zid, zn, did, dn, owner sql.NullString
		err := r.QueryRowContext(ctx, `SELECT x.id, x.team_name, x.short_name, x.zone_id, z.zone_name, x.district_id, d.name, x.version, x.owner_user_id,
			x.l_sync_state, x.l_access_level, x.l_access_reason FROM teams x LEFT JOIN zones z ON z.id = x.zone_id LEFT JOIN districts d ON d.id = x.district_id
			WHERE x.id = ? AND x.deleted_at IS NULL`, id).Scan(&t.ID, &t.TeamName, &sn, &zid, &zn, &did, &dn, &t.Version, &owner, &t.SyncState, &t.Access.Level, &t.Access.Reason)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		t.ShortName, t.Zone, t.District, t.OwnerUserID = ns(sn), refOf(zid, zn), refOf(did, dn), ns(owner)
		roster, err := qq.roster(ctx, r, id)
		if err != nil {
			return err
		}
		t.Roster, t.RosterCount = roster, len(roster)
		d = &t
		return nil
	})
	if err == nil && d == nil {
		return nil, apperr.New(apperr.NotFound)
	}
	return d, err
}

func (qq Queries) roster(ctx context.Context, r *sql.DB, teamID string) ([]RosterEntry, error) {
	rows, err := r.QueryContext(ctx, `SELECT tp.id, tp.slot, tp.player_id, coalesce(p.display_name, ''), tp.is_default_captain, tp.is_default_wicketkeeper,
		tp.joined_at, tp.l_sync_state FROM team_players tp LEFT JOIN players p ON p.id = tp.player_id
		WHERE tp.team_id = ? AND tp.deleted_at IS NULL ORDER BY tp.slot`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RosterEntry{}
	for rows.Next() {
		var e RosterEntry
		var c, k int
		var j sql.NullString
		if err := rows.Scan(&e.ID, &e.Slot, &e.Player.ID, &e.Player.Name, &c, &k, &j, &e.SyncState); err != nil {
			return nil, err
		}
		e.IsDefaultCaptain, e.IsDefaultWicketkeeper, e.JoinedAt = c == 1, k == 1, ns(j)
		out = append(out, e)
	}
	return out, rows.Err()
}

// Roster returns a team's roster.
func (qq Queries) Roster(ctx context.Context, teamID string) ([]RosterEntry, error) {
	var out []RosterEntry
	err := qq.DB.Read(ctx, func(r *sql.DB) error {
		var err error
		out, err = qq.roster(ctx, r, teamID)
		return err
	})
	return out, err
}

// Master returns one master record of a kind.
func (qq Queries) Master(ctx context.Context, kind, id string) (*MasterListItem, error) {
	table, ok := MasterTables[kind]
	if !ok {
		return nil, apperr.WithMessage(apperr.ValidationFailed, "Unknown master kind.")
	}
	extra := ", NULL, NULL, NULL, NULL, NULL"
	if table == "tournaments" {
		extra = ", season, competition_category_id, zone_id, start_date, end_date"
	}
	var m *MasterListItem
	err := qq.DB.Read(ctx, func(r *sql.DB) error {
		var x MasterListItem
		var owner, season, cc, zone, sd, ed sql.NullString
		err := r.QueryRowContext(ctx, "SELECT id, name, owner_user_id, l_sync_state, l_access_level, l_access_reason"+extra+" FROM "+table+
			" WHERE id = ? AND deleted_at IS NULL", id).Scan(&x.ID, &x.Name, &owner, &x.SyncState, &x.Access.Level, &x.Access.Reason, &season, &cc, &zone, &sd, &ed)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		x.OwnerUserID, x.Season, x.StartDate, x.EndDate = ns(owner), ns(season), ns(sd), ns(ed)
		if cc.Valid {
			x.CompetitionCategory = &Ref{ID: cc.String}
		}
		if zone.Valid {
			x.Zone = &Ref{ID: zone.String}
		}
		m = &x
		return nil
	})
	if err == nil && m == nil {
		return nil, apperr.New(apperr.NotFound)
	}
	return m, err
}

// Revision is one local revision (BE D8 on the device).
type Revision struct {
	ID            int64           `json:"id"`
	EntityType    string          `json:"entity_type"`
	EntityID      string          `json:"entity_id"`
	Operation     string          `json:"operation"`
	ChangedFields json.RawMessage `json:"changed_fields"`
	Before        json.RawMessage `json:"before"`
	After         json.RawMessage `json:"after"`
	UserID        string          `json:"user_id"`
	DeviceID      *string         `json:"device_id"`
	MutationID    *string         `json:"mutation_id"`
	CreatedAt     string          `json:"created_at"`
	Source        string          `json:"source"` // "local" (server history merges in online)
}

// Revisions lists a match's local revisions, newest first, paged by id.
func (qq Queries) Revisions(ctx context.Context, matchID string, q ListQuery) (Page[Revision], error) {
	s := sortSpec{expr: "x.id", desc: true}
	sel := `SELECT x.id, x.entity_type, x.entity_id, x.operation, x.changed_fields, coalesce(x.before, 'null'), coalesce(x.after, 'null'),
		x.user_id, x.device_id, x.mutation_id, x.created_at FROM local_revisions x`
	return runPage(ctx, qq.DB, sel, []string{"x.match_id = ?"}, []any{matchID}, s, q, func(rows *sql.Rows) (Revision, any, string, error) {
		var v Revision
		var cf, b, a string
		var dev, mid sql.NullString
		err := rows.Scan(&v.ID, &v.EntityType, &v.EntityID, &v.Operation, &cf, &b, &a, &v.UserID, &dev, &mid, &v.CreatedAt)
		v.ChangedFields, v.Before, v.After, v.DeviceID, v.MutationID, v.Source = json.RawMessage(cf), json.RawMessage(b), json.RawMessage(a), ns(dev), ns(mid), "local"
		return v, v.ID, itoa64(v.ID), err
	})
}

func itoa64(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// OutboxItem is one queued change, for the sync issue views (Section 7.7).
type OutboxItem struct {
	MutationID      string          `json:"mutation_id"`
	Seq             int64           `json:"seq"`
	ResourceType    string          `json:"resource_type"`
	ResourceID      string          `json:"resource_id"`
	RootType        string          `json:"root_type"`
	RootID          string          `json:"root_id"`
	Op              string          `json:"op"`
	Fields          json.RawMessage `json:"fields"`
	Status          string          `json:"status"`
	Attempts        int             `json:"attempts"`
	ErrorCode       *string         `json:"error_code"`
	ErrorDetails    json.RawMessage `json:"error_details"`
	ClientChangedAt string          `json:"client_changed_at"`
}

// Outbox lists mutations with the given statuses, optionally for one root.
func (qq Queries) Outbox(ctx context.Context, statuses []string, rootID string, q ListQuery) (Page[OutboxItem], error) {
	where := []string{}
	var args []any
	if len(statuses) > 0 {
		in := "x.status IN ("
		for i, s := range statuses {
			if i > 0 {
				in += ", "
			}
			in += "?"
			args = append(args, s)
		}
		where = append(where, in+")")
	}
	if rootID != "" {
		where = append(where, "x.root_id = ?")
		args = append(args, rootID)
	}
	sel := `SELECT x.mutation_id, x.seq, x.resource_type, x.resource_id, x.root_type, x.root_id, x.op, coalesce(x.fields, 'null'), x.status,
		x.attempts, x.error_code, coalesce(x.error_details, 'null'), x.client_changed_at FROM outbox x`
	s := sortSpec{expr: "x.seq", tie: "x.mutation_id"}
	return runPage(ctx, qq.DB, sel, where, args, s, q, func(rows *sql.Rows) (OutboxItem, any, string, error) {
		var o OutboxItem
		var f, ed string
		var ec sql.NullString
		err := rows.Scan(&o.MutationID, &o.Seq, &o.ResourceType, &o.ResourceID, &o.RootType, &o.RootID, &o.Op, &f, &o.Status, &o.Attempts, &ec, &ed, &o.ClientChangedAt)
		o.Fields, o.ErrorCode, o.ErrorDetails = json.RawMessage(f), ns(ec), json.RawMessage(ed)
		return o, o.Seq, o.MutationID, err
	})
}

// SyncCounts are the badge counts for sync:state (Section 7.8).
type SyncCounts struct {
	Pending  int `json:"pending_count"`
	Failed   int `json:"failed_count"`
	Review   int `json:"review_count"`
	Conflict int `json:"conflict_count"`
}

// SyncCounts counts outbox and conflict states.
func (qq Queries) SyncCounts(ctx context.Context) (SyncCounts, error) {
	var c SyncCounts
	err := qq.DB.Read(ctx, func(r *sql.DB) error {
		return r.QueryRowContext(ctx, `SELECT
			(SELECT count(*) FROM outbox WHERE status IN ('pending', 'in_flight', 'deferred')),
			(SELECT count(*) FROM outbox WHERE status = 'rejected'),
			(SELECT count(*) FROM outbox WHERE status = 'conflict_queued') + (SELECT count(*) FROM sync_conflicts WHERE status = 'pending'),
			(SELECT count(*) FROM sync_conflicts WHERE status = 'auto_resolved')`).Scan(&c.Pending, &c.Failed, &c.Review, &c.Conflict)
	})
	return c, err
}

// ConflictItem is a sync_conflicts row as the sync views show it.
type ConflictItem struct {
	ID             string          `json:"id"`
	MatchID        *string         `json:"match_id"`
	ResourceType   string          `json:"resource_type"`
	ResourceID     string          `json:"resource_id"`
	MutationID     *string         `json:"mutation_id"`
	Kind           string          `json:"kind"`
	Status         string          `json:"status"`
	Incoming       json.RawMessage `json:"incoming"`
	ResolutionNote *string         `json:"resolution_note"`
	ResolvedAt     *string         `json:"resolved_at"`
	CreatedAt      *string         `json:"created_at"`
}

// Conflicts lists sync_conflicts rows with the given statuses (desktop §7.7).
func (qq Queries) Conflicts(ctx context.Context, statuses []string, rootID string, q ListQuery) (Page[ConflictItem], error) {
	where := []string{}
	var args []any
	if len(statuses) > 0 {
		in := "c.status IN ("
		for i, s := range statuses {
			if i > 0 {
				in += ", "
			}
			in += "?"
			args = append(args, s)
		}
		where = append(where, in+")")
	}
	if rootID != "" {
		where = append(where, "c.match_id = ?")
		args = append(args, rootID)
	}
	sel := `SELECT c.id, c.match_id, c.resource_type, c.resource_id, c.mutation_id, c.kind, c.status, coalesce(c.incoming, 'null'),
		c.resolution_note, c.resolved_at, c.created_at FROM sync_conflicts c`
	s := sortSpec{expr: "c.created_at", tie: "c.id"}
	return runPage(ctx, qq.DB, sel, where, args, s, q, func(rows *sql.Rows) (ConflictItem, any, string, error) {
		var c ConflictItem
		var inc string
		var mid, mut, note, res, cr sql.NullString
		err := rows.Scan(&c.ID, &mid, &c.ResourceType, &c.ResourceID, &mut, &c.Kind, &c.Status, &inc, &note, &res, &cr)
		c.MatchID, c.MutationID, c.ResolutionNote, c.ResolvedAt, c.CreatedAt = ns(mid), ns(mut), ns(note), ns(res), ns(cr)
		c.Incoming = json.RawMessage(inc)
		return c, c.ID, c.ID, err
	})
}
