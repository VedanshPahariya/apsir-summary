package formulas

import "testing"

func ip(n int) *int { return &n }

// consistentMatch returns a match whose single innings passes every check:
// 3 batters (2 out to bowlers, 1 run out), 2 bowlers, extras that add up.
func consistentMatch() MatchInput {
	in := InningsInput{
		ID: "inn1", Number: 1,
		Byes: 2, LegByes: 1, Wides: 3, NoBalls: 1, Penalty: 0,
		EnteredBalls: ip(60), EnteredWickets: ip(3), Duration: ip(62),
		StartedAt: "10:00", FinishedAt: "11:00",
		Batting: []BattingRow{
			{Position: 1, Batted: true, CountsAsWicket: true, CreditedToBowler: true, Runs: 40},
			{Position: 2, Batted: true, CountsAsWicket: true, CreditedToBowler: true, Runs: 20},
			{Position: 3, Batted: true, CountsAsWicket: true, CreditedToBowler: false, Runs: 10},
			{Position: 4, Batted: true, CountsAsWicket: false, Runs: 5},
		},
		// grand = 75 + 7 + 0 = 82; bowling extras = 3; bowlers' runs must be 79.
		Bowling: []BowlingRow{
			{LegalBalls: 30, RunsConceded: 40, Wickets: 1, Wides: 2, NoBalls: 1},
			{LegalBalls: 30, RunsConceded: 39, Wickets: 1, Wides: 1, NoBalls: 0},
		},
		FallOfWickets: []FOWRow{
			{WicketNumber: 1, Score: 30, AtBalls: ip(20)},
			{WicketNumber: 2, Score: 60, AtBalls: ip(40)},
			{WicketNumber: 3, Score: 75, AtBalls: ip(55)},
		},
		TeamMilestones: []MilestoneRow{{Runs: 50, Minutes: ip(35), Balls: ip(33)}},
	}
	return MatchInput{OversPerInnings: ip(10), ResultEntered: true, Innings: []InningsInput{in}}
}

func codes(f []Finding) map[string]bool {
	m := map[string]bool{}
	for _, x := range f {
		m[x.Code] = true
	}
	return m
}

func TestD4T1S3_ConsistentMatchHasNoFindings(t *testing.T) {
	if f := BEv1.Consistency(BEv1, consistentMatch()); len(f) != 0 {
		t.Fatalf("unexpected findings: %+v", f)
	}
}

func TestD4T1S3_EachCodeTriggers(t *testing.T) {
	breakers := map[string]func(m *MatchInput){
		BowlingRunsMismatch:    func(m *MatchInput) { m.Innings[0].Bowling[0].RunsConceded++ },
		BowlingWicketsMismatch: func(m *MatchInput) { m.Innings[0].Bowling[0].Wickets++ },
		WidesMismatch:          func(m *MatchInput) { m.Innings[0].Bowling[0].Wides++ },
		NoBallsMismatch:        func(m *MatchInput) { m.Innings[0].Bowling[1].NoBalls++ },
		BallsMismatch:          func(m *MatchInput) { m.Innings[0].EnteredBalls = ip(59) },
		WicketsMismatch:        func(m *MatchInput) { m.Innings[0].EnteredWickets = ip(4) },
		FOWCountMismatch:       func(m *MatchInput) { m.Innings[0].FallOfWickets = m.Innings[0].FallOfWickets[:2] },
		FOWOrder:               func(m *MatchInput) { m.Innings[0].FallOfWickets[1].Score = 25 },
		OversLimit:             func(m *MatchInput) { m.OversPerInnings = ip(9) },
		DurationMismatch:       func(m *MatchInput) { m.Innings[0].Duration = ip(66) },
		TeamMilestoneOrder:     func(m *MatchInput) { m.Innings[0].TeamMilestones[0].Runs = 100 },
		ResultMissing:          func(m *MatchInput) { m.ResultEntered = false },
	}
	if len(breakers) != len(ConsistencyCodes) {
		t.Fatalf("test covers %d codes, catalogue has %d", len(breakers), len(ConsistencyCodes))
	}
	for _, code := range ConsistencyCodes {
		m := consistentMatch()
		breakers[code](&m)
		got := codes(BEv1.Consistency(BEv1, m))
		if !got[code] {
			t.Errorf("%s did not trigger; got %v", code, got)
		}
	}
}

func TestD4T1S3_EdgeCases(t *testing.T) {
	// Duration across midnight within tolerance.
	m := consistentMatch()
	m.Innings[0].StartedAt, m.Innings[0].FinishedAt, m.Innings[0].Duration = "23:40", "00:40", ip(58)
	if codes(BEv1.Consistency(BEv1, m))[DurationMismatch] {
		t.Fatal("midnight wrap within 5 min flagged")
	}
	// FOW over going backwards is an order problem.
	m = consistentMatch()
	m.Innings[0].FallOfWickets[2].AtBalls = ip(10)
	if !codes(BEv1.Consistency(BEv1, m))[FOWOrder] {
		t.Fatal("over going backwards not flagged")
	}
	// Last FOW score above the grand total.
	m = consistentMatch()
	m.Innings[0].FallOfWickets[2].Score = 90
	if !codes(BEv1.Consistency(BEv1, m))[FOWOrder] {
		t.Fatal("FOW above total not flagged")
	}
	// Unlimited overs never trigger OVERS_LIMIT; unentered balls/wickets skip their checks.
	m = consistentMatch()
	m.OversPerInnings, m.Innings[0].EnteredBalls, m.Innings[0].EnteredWickets = nil, nil, nil
	if f := BEv1.Consistency(BEv1, m); len(f) != 0 {
		t.Fatalf("findings with optional values missing: %+v", f)
	}
}
