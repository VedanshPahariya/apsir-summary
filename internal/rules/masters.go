package rules

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// NormalizeName trims and collapses inner whitespace (BE §9.6 step 1).
func NormalizeName(s string) string { return strings.Join(strings.Fields(s), " ") }

func checkLen(c *Collector, field, v string, min, max int) {
	n := utf8.RuneCountInString(v)
	if n < min || n > max {
		if min > 0 {
			c.Add(field, "Must be between "+itoa(min)+" and "+itoa(max)+" characters.")
		} else {
			c.Add(field, "Must be at most "+itoa(max)+" characters.")
		}
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

// ParseDate parses YYYY-MM-DD strictly.
func ParseDate(s string) (time.Time, bool) {
	t, err := time.Parse("2006-01-02", s)
	return t, err == nil && t.Format("2006-01-02") == s
}

// ParseTime parses HH:MM (24-hour) strictly.
func ParseTime(s string) bool {
	t, err := time.Parse("15:04", s)
	return err == nil && t.Format("15:04") == s
}

// MasterKind names the five simple masters.
type MasterKind string

// Master kinds and their BE table names.
const (
	KindTournament MasterKind = "tournaments"
	KindGround     MasterKind = "grounds"
	KindUmpire     MasterKind = "umpires"
	KindReferee    MasterKind = "referees"
	KindScorer     MasterKind = "scorers"
)

// SimpleMaster is a ground, umpire, referee or scorer.
type SimpleMaster struct {
	Name string
}

// ValidateSimpleMaster checks name 2–120 (BE §10.11). Name must already be normalized.
func ValidateSimpleMaster(m SimpleMaster) error {
	var c Collector
	checkLen(&c, "name", m.Name, 2, 120)
	return c.Err()
}

// Tournament is the editable tournament shape.
type Tournament struct {
	Name                  string
	Season                *string
	CompetitionCategoryID string
	ZoneID                *string
	StartDate, EndDate    *string
}

// ValidateTournament checks BE §10.11 rules. current is the stored row for
// updates (nil for creates) so deactivated references already set stay valid.
func ValidateTournament(t Tournament, current *Tournament, ref RefData) error {
	var c Collector
	checkLen(&c, "name", t.Name, 2, 150)
	if t.Season != nil {
		checkLen(&c, "season", *t.Season, 0, 20)
	}
	cat, ok := ref.Categories[t.CompetitionCategoryID]
	var curCat, curZone *string
	if current != nil {
		curCat, curZone = &current.CompetitionCategoryID, current.ZoneID
	}
	switch {
	case t.CompetitionCategoryID == "":
		c.Add("competition_category_id", "The competition category is required.")
	case !ok:
		c.Add("competition_category_id", "The selected value does not exist.")
	case !cat.Active && (curCat == nil || *curCat != t.CompetitionCategoryID):
		c.Add("competition_category_id", "The selected value is no longer available.")
	}
	if ok && cat.RequiresZone && (t.ZoneID == nil || *t.ZoneID == "") {
		c.Add("zone_id", "A zone is required for this competition category.")
	}
	checkActive(&c, "zone_id", t.ZoneID, curZone, ref.Zones)
	var start, end time.Time
	var hasStart, hasEnd bool
	if t.StartDate != nil {
		if start, hasStart = ParseDate(*t.StartDate); !hasStart {
			c.Add("start_date", "Must be a date like 2026-12-31.")
		}
	}
	if t.EndDate != nil {
		if end, hasEnd = ParseDate(*t.EndDate); !hasEnd {
			c.Add("end_date", "Must be a date like 2026-12-31.")
		}
	}
	if hasStart && hasEnd && end.Before(start) {
		c.Add("end_date", "The end date must be on or after the start date.")
	}
	return c.Err()
}

// Player is the editable player shape.
type Player struct {
	Name           string
	DistrictID     string
	ZoneID         *string
	PlayerTypeID   string
	BattingStyleID *string
	BowlingTypeIDs []string
	Age            int
	DateOfBirth    *string
}

// ValidatePlayer checks BE §10.9 and §9.3. today is the trusted local date.
func ValidatePlayer(p Player, current *Player, ref RefData, today time.Time) error {
	var c Collector
	checkLen(&c, "name", p.Name, 2, 120)
	var curD, curZ, curPT, curBS *string
	if current != nil {
		curD, curZ, curPT, curBS = &current.DistrictID, current.ZoneID, &current.PlayerTypeID, current.BattingStyleID
	}
	if p.DistrictID == "" {
		c.Add("district_id", "The district is required.")
	} else {
		checkActive(&c, "district_id", &p.DistrictID, curD, ref.Districts)
	}
	checkActive(&c, "zone_id", p.ZoneID, curZ, ref.Zones)

	pt, ok := ref.PlayerTypes[p.PlayerTypeID]
	switch {
	case p.PlayerTypeID == "":
		c.Add("player_type_id", "The player type is required.")
	case !ok:
		c.Add("player_type_id", "The selected value does not exist.")
	case !pt.Active && (curPT == nil || *curPT != p.PlayerTypeID):
		c.Add("player_type_id", "The selected value is no longer available.")
	}
	if ok && pt.RequiresBattingStyle && (p.BattingStyleID == nil || *p.BattingStyleID == "") {
		c.Add("batting_style_id", "A batting style is required for this player type.")
	}
	checkActive(&c, "batting_style_id", p.BattingStyleID, curBS, ref.BattingStyles)

	if ok {
		switch {
		case pt.RequiresBowlingType && len(p.BowlingTypeIDs) == 0:
			c.Add("bowling_type_ids", "Choose one or two bowling types.")
		case !pt.RequiresBowlingType && len(p.BowlingTypeIDs) > 0:
			c.Add("bowling_type_ids", "This player type does not take bowling types.")
		}
	}
	if len(p.BowlingTypeIDs) > 2 {
		c.AddCode(CodeTooManyBowlingTypes, "bowling_type_ids", "A player can have at most two bowling types.")
	}
	seen := map[string]bool{}
	var curBT map[string]bool
	if current != nil {
		curBT = map[string]bool{}
		for _, id := range current.BowlingTypeIDs {
			curBT[id] = true
		}
	}
	for i, id := range p.BowlingTypeIDs {
		f := "bowling_type_ids." + itoa(i)
		if seen[id] {
			c.Add(f, "The bowling types must be different.")
		}
		seen[id] = true
		active, exists := ref.BowlingTypes[id]
		if !exists {
			c.Add(f, "The selected value does not exist.")
		} else if !active && !curBT[id] {
			c.Add(f, "The selected value is no longer available.")
		}
	}
	if p.Age < 5 || p.Age > 80 {
		c.Add("age", "The age must be between 5 and 80.")
	}
	if p.DateOfBirth != nil && *p.DateOfBirth != "" {
		dob, ok := ParseDate(*p.DateOfBirth)
		y, m, d := today.Date()
		todayDate := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
		if !ok {
			c.Add("date_of_birth", "Must be a date like 2001-05-17.")
		} else if !dob.Before(todayDate) {
			c.Add("date_of_birth", "The date of birth must be before today.")
		}
	}
	return c.Err()
}

// Team is the editable team shape.
type Team struct {
	TeamName   string
	ShortName  *string
	ZoneID     *string
	DistrictID *string
}

// ValidateTeam checks BE §10.10.
func ValidateTeam(t Team, current *Team, ref RefData) error {
	var c Collector
	checkLen(&c, "team_name", t.TeamName, 2, 150)
	if t.ShortName != nil {
		checkLen(&c, "short_name", *t.ShortName, 0, 20)
	}
	var curZ, curD *string
	if current != nil {
		curZ, curD = current.ZoneID, current.DistrictID
	}
	checkActive(&c, "zone_id", t.ZoneID, curZ, ref.Zones)
	checkActive(&c, "district_id", t.DistrictID, curD, ref.Districts)
	return c.Err()
}
