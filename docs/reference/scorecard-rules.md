# Scorecard Rules and Calculations

Derived from the build prompt, Section 9.

## Overs

Stored as integer legal balls; API notation `"O.B"` with B ∈ 0–5 (`^\d{1,3}(\.[0-5])?$`); `"12.3"` = 75 balls; `"12.6"` invalid. `Support\Overs` value object: `fromNotation`, `fromBalls`, `toNotation`, `asDecimalOvers` (only for rates).

## Dismissal types (seed)

| Code | Label | Out | Wicket | Bowler credit | Bowler | Fielder |
| --- | --- | --- | --- | --- | --- | --- |
| BOWLED | Bowled | y | y | y | required | forbidden |
| CAUGHT | Caught | y | y | y | required | required (may equal bowler) |
| STUMPED | Stump | y | y | y | required | required = innings keeper |
| RUN_OUT | Run Out | y | y | n | forbidden | optional |
| LBW | LBW | y | y | y | required | forbidden |
| HIT_BALL_TWICE | Hit the Ball Twice | y | y | n | forbidden | forbidden |
| HIT_WICKET | Hit Wicket | y | y | y | required | forbidden |
| OTF | Obstructing the Field | y | y | n | forbidden | forbidden |
| TIMED_OUT | Timed Out | y | y | n | forbidden | forbidden |
| RETIRED_OUT | Retired Out | y | y | n | forbidden | forbidden |
| RETIRED_NOT_OUT | Retired Not Out | n | n | n | forbidden | forbidden |
| NOT_OUT | Not Out | n | n | n | forbidden | forbidden |

No dismissal type on a batting row = did not bat.

## Bowling types (seed)

RAF/RAM/LAF/LAM (fast), RAOB/RALB/LAC/LAO (spin). Player types: BATTER (batting style required, no bowling types), BOWLER (1–2 bowling types required, batting style optional). Batting styles: LHB, RHB. Categories: ZONE (zone required), INTER_DISTRICT, INTER_ZONAL.

## Innings calculations (ScorecardCalculator, same transaction as writes)

```text
runs_by_bat           = Σ batting_entries.runs
extras_total          = byes + leg_byes + wides + no_balls
grand_total           = runs_by_bat + extras_total + penalty_runs
computed_wickets       = count(dismissal counts_as_wicket)
bowler_credited       = count(credited_to_bowler)
other_dismissals      = computed_wickets − bowler_credited
bowling_extras_runs   = byes + leg_byes + penalty_runs          -- A7
bowling_totals_runs   = Σ runs_conceded + bowling_extras_runs
bowling_totals_wkts   = Σ bowling wickets + other_dismissals
bowling_totals_balls  = Σ bowling legal_balls
run_rate              = grand_total ÷ (balls ÷ 6), 2 dp; null when 0 balls
runs_per_wicket       = grand_total ÷ computed_wickets, 2 dp; null when 0
```

Run rate / runs per wicket never stored; computed in Resources and reports. `balls` = entered innings.legal_balls, else bowling_totals_balls.

## Hard errors (422, always)

- Types, ranges, CHECK/unique constraints; batting position 1–20; ≤20 squad players per team per match.
- `team_a ≠ team_b`; toss winner, innings batting team, winner ∈ match teams; bowling team = the other one.
- Batter in batting team's squad; bowler/fielder in bowling team's squad (or `fielder_name` for substitute).
- Dismissal rules per the table above (Stump's fielder = innings wicketkeeper).
- `fours×4 + sixes×6 ≤ runs`; if balls given, `balls ≥ fours + sixes`.
- Batter milestones: `milestone_runs ≤ runs`; balls/minutes ≤ batter's; later milestones take more balls.
- FOW outgoing entry same innings, dismissed counting as wicket.
- Captain and keeper in batting team's squad; umpire 1 ≠ umpire 2.
- Result rules: requires_winner → winner required; allows_margin → margin + type required.

## Consistency checks (warnings; all must pass to finalize)

| Code | Check |
| --- | --- |
| BOWLING_RUNS_MISMATCH | bowling_totals_runs = grand_total |
| BOWLING_WICKETS_MISMATCH | bowling_totals_wkts = computed_wickets |
| WIDES_MISMATCH | Σ bowler wides = innings wides |
| NO_BALLS_MISMATCH | Σ bowler no_balls = innings no_balls |
| BALLS_MISMATCH | entered legal_balls = bowling_totals_balls |
| WICKETS_MISMATCH | entered wickets = computed_wickets |
| FOW_COUNT_MISMATCH | FOW rows = computed_wickets |
| FOW_ORDER | scores/balls non-decreasing; last score ≤ grand total |
| OVERS_LIMIT | innings balls ≤ overs_per_innings × 6 |
| DURATION_MISMATCH | duration within 5 min of finish − start (midnight wrap) |
| TEAM_MILESTONE_ORDER | milestones ≤ grand total, balls/minutes increasing |
| RESULT_MISSING | result entered before finalize |

`GET /matches/{id}/validation` returns `{code, severity, innings_id, path, message}`. Finalize with warnings → 422 `MATCH_NOT_CONSISTENT`; Super Admin override with audited `override_reason`.

## Duplicate player names

`dedupe_key = sha256(lower(name) | district_id | (zone_id ?? 'none') | player_type_id | age)`. Atomic seq via `INSERT … ON DUPLICATE KEY UPDATE last_seq = LAST_INSERT_ID(last_seq + 1)`; display_name = name (seq 1) or `{name} -{seq}`. Seqs never reused; key-attribute change reallocates under new key and rebuilds display_name.

## Team roster limit (20)

Lock team row `FOR UPDATE`, count, all-or-nothing (422 `TEAM_FULL`), lowest free slots 1–20; DB uniques + CHECK are the last line of defence. Squads: same pattern per (match, team); squad players must be on the roster unless `scorecard.squad_requires_roster` is false.

## Match lifecycle

draft → in_progress (first innings start or batting row) → completed (result saved) → finalized (all checks pass; lock released). Finalized: edits only via review queue; Super Admin may reopen with reason. Every status change writes a revision.

## Reporting formulas

- Batting average = runs ÷ dismissals (null when 0); strike rate = runs × 100 ÷ balls.
- Bowling average = runs ÷ wickets; economy = runs ÷ (balls÷6); strike rate = balls ÷ wickets; best bowling = most wickets then fewest runs in one innings.
- Only `completed`/`finalized` matches count toward statistics.
