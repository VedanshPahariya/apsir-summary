// Package rules implements BE §9.5 hard validation rules, the field rules of
// BE §10.9–10.13 and the type rules of BE §9.3 as pure functions over plain
// structs. Rules read reference flags, never reference codes. Field paths use
// BE's names (for example "entries.3.fielder_player_id") so local and server
// errors render the same way.
package rules

import (
	"sort"
	"strings"
)

// BE error codes produced by rules.
const (
	CodeValidationFailed    = "VALIDATION_FAILED"
	CodeTeamFull            = "TEAM_FULL"
	CodeSquadFull           = "SQUAD_FULL"
	CodeTooManyBowlingTypes = "TOO_MANY_BOWLING_TYPES"
	CodeDismissalRule       = "DISMISSAL_RULE"
	CodeNotInSquad          = "NOT_IN_SQUAD"
	CodeResourceInUse       = "RESOURCE_IN_USE"
)

// Error is a rule violation with BE's code and per-field messages.
type Error struct {
	Code    string
	Details map[string][]string
}

func (e *Error) Error() string {
	keys := make([]string, 0, len(e.Details))
	for k := range e.Details {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+": "+strings.Join(e.Details[k], "; "))
	}
	return e.Code + " (" + strings.Join(parts, ", ") + ")"
}

// Has reports whether field has a message (test helper and UI hint).
func (e *Error) Has(field string) bool { _, ok := e.Details[field]; return ok }

// Collector gathers field messages; the first specific code wins over
// VALIDATION_FAILED.
type Collector struct {
	code    string
	details map[string][]string
}

// Add records a VALIDATION_FAILED message for field.
func (c *Collector) Add(field, msg string) { c.AddCode(CodeValidationFailed, field, msg) }

// AddCode records a message with a specific BE code.
func (c *Collector) AddCode(code, field, msg string) {
	if c.details == nil {
		c.details = map[string][]string{}
	}
	c.details[field] = append(c.details[field], msg)
	if c.code == "" || (c.code == CodeValidationFailed && code != CodeValidationFailed) {
		c.code = code
	}
}

// Merge copies another error's details under a path prefix.
func (c *Collector) Merge(prefix string, err error) {
	e, ok := err.(*Error)
	if !ok || e == nil {
		return
	}
	for f, msgs := range e.Details {
		for _, m := range msgs {
			c.AddCode(e.Code, prefix+f, m)
		}
	}
}

// Err returns nil when nothing was added.
func (c *Collector) Err() error {
	if len(c.details) == 0 {
		return nil
	}
	return &Error{Code: c.code, Details: c.details}
}

// AsError returns err as *Error when it is one.
func AsError(err error) (*Error, bool) {
	e, ok := err.(*Error)
	return e, ok
}
