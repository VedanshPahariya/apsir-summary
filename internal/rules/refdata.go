package rules

// Dismissal rule values (BE §6.3 enums).
const (
	RuleRequired  = "required"
	RuleOptional  = "optional"
	RuleForbidden = "forbidden"
)

// DismissalFlags are the flags of one dismissal_types row.
type DismissalFlags struct {
	Active              bool
	IsOut               bool
	CountsAsWicket      bool
	CreditedToBowler    bool
	BowlerRule          string // required | forbidden
	FielderRule         string // required | optional | forbidden
	FielderMustBeKeeper bool
}

// PlayerTypeFlags are the flags of one player_types row.
type PlayerTypeFlags struct {
	Active               bool
	RequiresBattingStyle bool
	RequiresBowlingType  bool
}

// CategoryFlags are the flags of one competition_categories row.
type CategoryFlags struct {
	Active       bool
	RequiresZone bool
}

// ResultFlags are the flags of one result_types row.
type ResultFlags struct {
	Active         bool
	RequiresWinner bool
	AllowsMargin   bool
}

// RefData is the reference data a command's rules need, loaded once per
// command from SQLite. Keys are reference ids. Rules never see codes.
type RefData struct {
	Zones         map[string]bool // id -> active
	Districts     map[string]bool
	BattingStyles map[string]bool
	BowlingTypes  map[string]bool
	Categories    map[string]CategoryFlags
	PlayerTypes   map[string]PlayerTypeFlags
	Dismissals    map[string]DismissalFlags
	Results       map[string]ResultFlags
}

// checkActive validates an optional reference id: it must exist, and must be
// active unless it equals the record's current (already stored) value, so old
// records stay valid after a value is deactivated (BE §6.3).
func checkActive(c *Collector, field string, id *string, current *string, table map[string]bool) {
	if id == nil || *id == "" {
		return
	}
	active, ok := table[*id]
	switch {
	case !ok:
		c.Add(field, "The selected value does not exist.")
	case !active && (current == nil || *current != *id):
		c.Add(field, "The selected value is no longer available.")
	}
}
