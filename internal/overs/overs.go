// Package overs converts between integer legal balls and "O.B" overs notation
// (BE §9.1). Overs are never stored as decimals: storage always holds balls.
package overs

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// BallsPerOver is the fixed number of legal balls in an over for notation.
// Rates use the formula set's overs base, not this constant.
const BallsPerOver = 6

// MaxBalls is the largest value notation can express ("999.5").
const MaxBalls = 999*BallsPerOver + 5

var pattern = regexp.MustCompile(`^\d{1,3}(\.[0-5])?$`)

// ErrInvalid is returned for notation that does not match ^\d{1,3}(\.[0-5])?$.
var ErrInvalid = errors.New("overs must look like 12 or 12.3, with 0-5 balls after the dot")

// ErrOutOfRange is returned for a negative or too large ball count.
var ErrOutOfRange = errors.New("overs out of range")

// FromNotation parses "O.B" notation into legal balls. "12.3" = 75.
func FromNotation(s string) (int, error) {
	s = strings.TrimSpace(s)
	if !pattern.MatchString(s) {
		return 0, ErrInvalid
	}
	whole, part, hasPart := strings.Cut(s, ".")
	o, err := strconv.Atoi(whole)
	if err != nil {
		return 0, ErrInvalid
	}
	b := 0
	if hasPart {
		if b, err = strconv.Atoi(part); err != nil {
			return 0, ErrInvalid
		}
	}
	return o*BallsPerOver + b, nil
}

// ToNotation renders legal balls as "O.B" ("12.3"), or "O" for whole overs
// ("12"). Both forms match the BE pattern. Whether BE echoes "12" or "12.0"
// is recorded in BACKEND_GAPS.md; parsing accepts either.
func ToNotation(balls int) (string, error) {
	if balls < 0 || balls > MaxBalls {
		return "", ErrOutOfRange
	}
	o, b := balls/BallsPerOver, balls%BallsPerOver
	if b == 0 {
		return strconv.Itoa(o), nil
	}
	return strconv.Itoa(o) + "." + strconv.Itoa(b), nil
}

// MustNotation is ToNotation for values already validated in range; out of
// range values render as "—" rather than panicking.
func MustNotation(balls int) string {
	s, err := ToNotation(balls)
	if err != nil {
		return "—"
	}
	return s
}

// Value is the DTO shape for overs: {overs: "12.3", legal_balls: 75}.
type Value struct {
	Overs      string `json:"overs"`
	LegalBalls int    `json:"legal_balls"`
}

// FromBalls builds a Value from a ball count.
func FromBalls(balls int) Value {
	return Value{Overs: MustNotation(balls), LegalBalls: balls}
}
