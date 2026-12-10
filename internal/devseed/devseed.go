// Package devseed loads BE's reference seed data (BE §6.3, §9.2, §9.3) into a
// local database and marks the first snapshot complete, so the app can be
// developed and tested offline before the backend serves snapshots (Q-D11).
//
// It is for development and tests only: release builds refuse it, ids use a
// private dev namespace (BE's UUIDv5 namespace is unpublished, BACKEND_GAPS
// #12), and nothing it writes is ever queued for sync.
package devseed

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/upca/cricketsummary/internal/store"
)

// namespace is a dev-only UUIDv5 namespace. Never sent to the server.
var namespace = uuid.MustParse("6b1d9c1e-2f0a-4c3e-9d55-7a0f1e2d3c4b")

// ID returns the deterministic dev id of a reference row.
func ID(table, code string) string { return uuid.NewSHA1(namespace, []byte(table+":"+code)).String() }

type dismissal struct {
	code, name                      string
	out, wicket, credited           bool
	bowler, fielder                 string
	keeper                          bool
}

// Dismissals is BE §9.2 exactly.
var Dismissals = []dismissal{
	{"BOWLED", "Bowled", true, true, true, "required", "forbidden", false},
	{"CAUGHT", "Caught", true, true, true, "required", "required", false},
	{"STUMPED", "Stump", true, true, true, "required", "required", true},
	{"RUN_OUT", "Run Out", true, true, false, "forbidden", "optional", false},
	{"LBW", "LBW", true, true, true, "required", "forbidden", false},
	{"HIT_BALL_TWICE", "Hit the Ball Twice", true, true, false, "forbidden", "forbidden", false},
	{"HIT_WICKET", "Hit Wicket", true, true, true, "required", "forbidden", false},
	{"OTF", "OTF (Obstructing the Field)", true, true, false, "forbidden", "forbidden", false},
	{"TIMED_OUT", "Timed Out", true, true, false, "forbidden", "forbidden", false},
	{"RETIRED_OUT", "Retired Out", true, true, false, "forbidden", "forbidden", false},
	{"RETIRED_NOT_OUT", "Retired Not Out", false, false, false, "forbidden", "forbidden", false},
	{"NOT_OUT", "Not Out", false, false, false, "forbidden", "forbidden", false},
}

// BowlingTypes is BE §9.3 exactly: code, label, family.
var BowlingTypes = [][3]string{
	{"RAF", "Right Arm Fast", "fast"}, {"RAM", "Right Arm Medium Pace", "fast"},
	{"LAF", "Left Arm Fast", "fast"}, {"LAM", "Left Arm Medium Pace", "fast"},
	{"RAOB", "Right Arm Off Break", "spin"}, {"RALB", "Right Arm Leg Break", "spin"},
	{"LAC", "Left Arm Chinaman", "spin"}, {"LAO", "Left Arm Orthodox", "spin"},
}

// Zones and districts are placeholders for development; the real lists come
// from the server.
var Zones = [][2]string{{"DEV_KANPUR", "Kanpur Zone (dev)"}, {"DEV_LUCKNOW", "Lucknow Zone (dev)"}, {"DEV_AGRA", "Agra Zone (dev)"}}

// Districts are placeholder districts: name, zone code.
var Districts = [][2]string{{"Kanpur Nagar (dev)", "DEV_KANPUR"}, {"Lucknow (dev)", "DEV_LUCKNOW"}, {"Agra (dev)", "DEV_AGRA"}, {"Unnao (dev)", "DEV_KANPUR"}}

// Options configure Seed.
type Options struct {
	UserID   string
	UserName string
	Roles    []string // default ["user"]
	Now      time.Time
}

// Seed inserts reference data, a local user and a completed snapshot state.
// It is idempotent: existing rows are left alone.
func Seed(ctx context.Context, db *store.DB, o Options) error {
	if o.Now.IsZero() {
		o.Now = time.Now()
	}
	if len(o.Roles) == 0 {
		o.Roles = []string{"user"}
	}
	now := o.Now.UTC().Format("2006-01-02T15:04:05.000000Z")
	return db.Write(ctx, func(tx store.Tx) error {
		ex := func(q string, args ...any) error {
			_, err := tx.ExecContext(ctx, q, args...)
			if err != nil {
				return fmt.Errorf("%s: %w", q, err)
			}
			return nil
		}
		for i, z := range Zones {
			if err := ex(`INSERT OR IGNORE INTO zones (id, zone_name, code, sort_order, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
				ID("zones", z[0]), z[1], z[0], i+1, now, now); err != nil {
				return err
			}
		}
		for i, d := range Districts {
			if err := ex(`INSERT OR IGNORE INTO districts (id, name, zone_id, sort_order, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
				ID("districts", d[0]), d[0], ID("zones", d[1]), i+1, now, now); err != nil {
				return err
			}
		}
		for i, c := range [][3]any{{"ZONE", "Zone", 1}, {"INTER_DISTRICT", "Inter District", 0}, {"INTER_ZONAL", "Inter Zonal", 0}} {
			if err := ex(`INSERT OR IGNORE INTO competition_categories (id, code, name, requires_zone, sort_order, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
				ID("competition_categories", c[0].(string)), c[0], c[1], c[2], i+1, now, now); err != nil {
				return err
			}
		}
		for i, p := range [][4]any{{"BATTER", "Batter", 1, 0}, {"BOWLER", "Bowler", 0, 1}} {
			if err := ex(`INSERT OR IGNORE INTO player_types (id, code, name, requires_batting_style, requires_bowling_type, sort_order, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, ID("player_types", p[0].(string)), p[0], p[1], p[2], p[3], i+1, now, now); err != nil {
				return err
			}
		}
		for _, b := range [][2]string{{"LHB", "Left Hand Batsman"}, {"RHB", "Right Hand Batsman"}} {
			if err := ex(`INSERT OR IGNORE INTO batting_styles (id, code, name, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
				ID("batting_styles", b[0]), b[0], b[1], now, now); err != nil {
				return err
			}
		}
		for i, b := range BowlingTypes {
			if err := ex(`INSERT OR IGNORE INTO bowling_types (id, code, name, family, sort_order, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
				ID("bowling_types", b[0]), b[0], b[1], b[2], i+1, now, now); err != nil {
				return err
			}
		}
		for i, d := range Dismissals {
			if err := ex(`INSERT OR IGNORE INTO dismissal_types (id, code, name, sort_order, is_out, counts_as_wicket, credited_to_bowler,
				bowler_rule, fielder_rule, fielder_must_be_keeper, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				ID("dismissal_types", d.code), d.code, d.name, i+1, d.out, d.wicket, d.credited, d.bowler, d.fielder, d.keeper, now, now); err != nil {
				return err
			}
		}
		for _, r := range [][4]any{{"WIN", "Win", 1, 1}, {"TIE", "Tie", 0, 0}, {"DRAW", "Draw", 0, 0}, {"NO_RESULT", "No Result", 0, 0},
			{"ABANDONED", "Abandoned", 0, 0}, {"AWARDED", "Awarded", 1, 0}} {
			if err := ex(`INSERT OR IGNORE INTO result_types (id, code, name, requires_winner, allows_margin, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
				ID("result_types", r[0].(string)), r[0], r[1], r[2], r[3], now, now); err != nil {
				return err
			}
		}
		roles := `["` + o.Roles[0] + `"]`
		if len(o.Roles) > 1 {
			roles = `["` + o.Roles[0] + `","` + o.Roles[1] + `"]`
		}
		if err := ex(`INSERT INTO local_user (id, name, username, roles, updated_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET roles = excluded.roles, updated_at = excluded.updated_at`,
			o.UserID, o.UserName, "dev", roles, now); err != nil {
			return err
		}
		return ex(`UPDATE sync_state SET snapshot_status = 'complete', snapshot_completed_at = coalesce(snapshot_completed_at, ?) WHERE id = 1`, now)
	})
}
