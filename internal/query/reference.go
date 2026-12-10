package query

import (
	"context"
	"database/sql"
)

// RefItem is one reference row with its type-specific flags.
type RefItem struct {
	ID        string         `json:"id"`
	Code      string         `json:"code,omitempty"`
	Name      string         `json:"name"`
	IsActive  bool           `json:"is_active"`
	SortOrder int            `json:"sort_order"`
	Flags     map[string]any `json:"flags,omitempty"`
}

// ReferenceData is every reference list in one call, for forms.
type ReferenceData struct {
	Zones                 []RefItem `json:"zones"`
	Districts             []RefItem `json:"districts"`
	CompetitionCategories []RefItem `json:"competition_categories"`
	PlayerTypes           []RefItem `json:"player_types"`
	BattingStyles         []RefItem `json:"batting_styles"`
	BowlingTypes          []RefItem `json:"bowling_types"`
	DismissalTypes        []RefItem `json:"dismissal_types"`
	ResultTypes           []RefItem `json:"result_types"`
}

type refSpec struct {
	sql   string
	flags []string
}

var refSpecs = map[string]refSpec{
	"zones":                  {"SELECT id, code, zone_name, is_active, sort_order FROM zones", nil},
	"districts":              {"SELECT id, '', name, is_active, sort_order, zone_id FROM districts", []string{"zone_id"}},
	"competition_categories": {"SELECT id, code, name, is_active, sort_order, requires_zone FROM competition_categories", []string{"requires_zone"}},
	"player_types": {"SELECT id, code, name, is_active, sort_order, requires_batting_style, requires_bowling_type FROM player_types",
		[]string{"requires_batting_style", "requires_bowling_type"}},
	"batting_styles": {"SELECT id, code, name, is_active, 0 FROM batting_styles", nil},
	"bowling_types":  {"SELECT id, code, name, is_active, sort_order, family FROM bowling_types", []string{"family"}},
	"dismissal_types": {`SELECT id, code, name, is_active, sort_order, is_out, counts_as_wicket, credited_to_bowler, bowler_rule,
		fielder_rule, fielder_must_be_keeper FROM dismissal_types`,
		[]string{"is_out", "counts_as_wicket", "credited_to_bowler", "bowler_rule", "fielder_rule", "fielder_must_be_keeper"}},
	"result_types": {"SELECT id, code, name, is_active, 0, requires_winner, allows_margin FROM result_types", []string{"requires_winner", "allows_margin"}},
}

var boolFlags = map[string]bool{"requires_zone": true, "requires_batting_style": true, "requires_bowling_type": true, "is_out": true,
	"counts_as_wicket": true, "credited_to_bowler": true, "fielder_must_be_keeper": true, "requires_winner": true, "allows_margin": true}

// Reference returns one reference list. Inactive rows are included only
// when asked (old records keep showing them; new entries should not offer them).
func (qq Queries) Reference(ctx context.Context, table string, includeInactive bool, zoneID string) ([]RefItem, error) {
	spec, ok := refSpecs[table]
	if !ok {
		return nil, nil
	}
	q := spec.sql + " WHERE deleted_at IS NULL"
	var args []any
	if !includeInactive {
		q += " AND is_active = 1"
	}
	if table == "districts" && zoneID != "" {
		q += " AND zone_id = ?"
		args = append(args, zoneID)
	}
	q += " ORDER BY 5, 3"
	out := []RefItem{}
	err := qq.DB.Read(ctx, func(r *sql.DB) error {
		rows, err := r.QueryContext(ctx, q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var it RefItem
			var active int
			flags := make([]any, len(spec.flags))
			dest := []any{&it.ID, &it.Code, &it.Name, &active, &it.SortOrder}
			for i := range flags {
				dest = append(dest, &flags[i])
			}
			if err := rows.Scan(dest...); err != nil {
				return err
			}
			it.IsActive = active == 1
			if len(spec.flags) > 0 {
				it.Flags = map[string]any{}
				for i, f := range spec.flags {
					v := flags[i]
					if b, ok := v.([]byte); ok {
						v = string(b)
					}
					if boolFlags[f] {
						n, _ := v.(int64)
						v = n == 1
					}
					it.Flags[f] = v
				}
			}
			out = append(out, it)
		}
		return rows.Err()
	})
	return out, err
}

// AllReference returns every list in one call.
func (qq Queries) AllReference(ctx context.Context, includeInactive bool) (ReferenceData, error) {
	var d ReferenceData
	for table, dst := range map[string]*[]RefItem{
		"zones": &d.Zones, "districts": &d.Districts, "competition_categories": &d.CompetitionCategories,
		"player_types": &d.PlayerTypes, "batting_styles": &d.BattingStyles, "bowling_types": &d.BowlingTypes,
		"dismissal_types": &d.DismissalTypes, "result_types": &d.ResultTypes,
	} {
		items, err := qq.Reference(ctx, table, includeInactive, "")
		if err != nil {
			return d, err
		}
		*dst = items
	}
	return d, nil
}
