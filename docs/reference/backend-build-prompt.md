# UPCA Cricket Summary — Laravel Backend Build Prompt

DB host --localhost, served by laragon
User name -- root
password -- admin123
db name -- apsir
## 0. Instructions to the coding agent

You are a senior Laravel engineer. Build the production backend for the **UPCA Cricket Summary** desktop app. The app is offline-first and built with Go + Wails 3. It keeps its own SQLite database and syncs with this backend whenever it gets online. This document is your complete brief. Sections 1–10 are the design and Section 11 is the build order. Section 12 is how you prove each piece works.

### 0.1 How to use this document

1. Read the whole document once before writing any code.
2. Create the repository's `docs/` folder and copy Sections 1–10 into it as separate files: `architecture.md`, `access-control.md`, `auth.md`, `schema.md`, `erd.md`, `sync.md`, `scorecard-rules.md`, `api.md`. Correct them there if you find a mistake, and record why in `docs/DECISIONS.md`.
3. Create `docs/CHECKLIST.md` from Section 11. Every subtask becomes one checkbox line with its ID, for example `- [ ] P3.T2.S4 Player display-name allocator`.
4. Create `docs/OPEN_QUESTIONS.md`. Copy the open questions from Section 1.3 into it.
5. Work through Section 11 strictly in order. A phase starts only when every subtask in the phases it depends on is ticked.

### 0.2 Non-negotiable rules

- **Server enforces every business rule.** The desktop app validates too, but the server never trusts it.
- **One write path.** REST controllers and the sync push handler both call the same Action classes. No controller writes to the database directly. That way every write is validated, recorded in the change log, audited and access-checked.
- **Every write runs inside a DB transaction.** That includes its change-log entry and revision record. Either all of it commits or none of it does.
- **Never trust client-sent totals.** Totals and calculated statistics are computed on the server (Section 9).
- **No hard-coded option lists in code paths that the client reads.** Dismissal types, bowling types, competition categories and result types live in reference tables and reach the client through sync.
- **UUID primary keys** on every table the client can create rows in. The client generates them (UUIDv7) so retries never duplicate.
- **Do not silently change the design.** If you must, write the change and its reason in `docs/DECISIONS.md` before you code it.
- If something is ambiguous and a wrong guess is costly, add it to `docs/OPEN_QUESTIONS.md`, pick the safest reversible option, note it, and continue.

### 0.3 The loop for every subtask

Repeat this loop for every subtask in Section 11. A subtask is **not done because its code is written**. It is done when its checks pass.

1. **Understand.** Re-read the subtask, its acceptance criteria and the design sections it cites. Write one line in `CHECKLIST.md` under the subtask saying what "done" means.
2. **Write the tests first** where practical (Pest feature or unit tests named after the subtask ID).
3. **Implement** the smallest change that satisfies the criteria.
4. **Run the gate:**
   - `php artisan migrate:fresh --seed` (whenever migrations or seeders changed)
   - `php artisan test --filter=<SubtaskTests>`, then the full `php artisan test`
   - `./vendor/bin/pint --test`
   - `./vendor/bin/phpstan analyse` (Larastan, level 8)
5. **Run the subtask's own "Verify" checks** from Section 11 exactly as written. They include manual checks such as an HTTP call or a SQL query.
6. **If anything fails:** find the cause, fix it, then go back to step 4. Never weaken or delete a test to make it pass unless the test itself contradicts this design; if it does, record that in `DECISIONS.md`.
7. **Only when everything passes:** tick the box and add one line of evidence, for example `✔ 18 tests, pint clean, phpstan clean, verified 21st player returns 422`. Then commit with the message `P3.T2.S4: <summary>`.

At the end of every phase, run the **phase gate**: full test suite, `migrate:fresh --seed`, a review of `CHECKLIST.md` for unticked items, and a re-read of that phase's acceptance criteria. Fix anything that slipped before starting the next phase.

### 0.4 Tooling baseline

| Item | Choice |
| --- | --- |
| Framework | Laravel 13 (PHP 8.3+, target PHP 8.4) |
| Database | MySQL 8.0.x or 8.4 LTS, InnoDB, `utf8mb4_0900_ai_ci`, strict mode on |
| Auth tokens | Laravel Sanctum (access tokens) + a custom refresh-session table (Section 5) |
| Roles and permissions | `spatie/laravel-permission` |
| TOTP | `pragmarx/google2fa` + `bacon/bacon-qr-code` (QR as SVG) |
| Offline-grant signing | Ed25519 via PHP's built-in `sodium` extension |
| Tests | Pest 3, MySQL test database (not SQLite, because locking and JSON behaviour must match production) |
| Quality | Laravel Pint, Larastan level 8 |
| API docs | `dedoc/scramble` (OpenAPI generated from FormRequests and Resources) |
| Queue and cache | Redis in production, `database` driver acceptable in dev |

API routes live under `/api/v1`. All responses are JSON.

List filtering, sorting and includes use `spatie/laravel-query-builder`.

## 1. Decisions and assumptions

The product owner confirmed the decisions in 1.1. The assumptions in 1.2 are the designer's best reading and the agent builds on them unless the owner says otherwise. The questions in 1.3 do not block the build.

### 1.1 Confirmed by the product owner

| # | Topic | Decision |
| --- | --- | --- |
| D1 | Roles | Exactly one kind of privileged account, **Super Admin**, sees and manages everything. Every other account is a **User**. A User is both scorer and admin of their own work. There is no separate scorer role. |
| D2 | Visibility | A User sees only records they created, plus records they have been granted. The Super Admin can **hide** any record from any User, including records that User created. A hide always beats ownership and grants. |
| D3 | What visibility covers | Matches and scorecards, players, teams, and the masters: tournaments, grounds, umpires, referees, scorers. |
| D4 | Grant levels | Access is granted **per tournament**, **per zone**, or **per single record**. |
| D5 | Who grants | Only the Super Admin grants, revokes, hides and unhides. |
| D6 | Conflicts on masters, players, teams | Last write wins, **per field**. Losing values are kept in the conflict log. |
| D7 | Conflicts on matches | A match is **locked to one owner device** while it is being scored. Edits from any other device go to a **review queue** for the Super Admin. A finalized match accepts edits only through that queue. |
| D8 | Match change history | **Every change to a match scorecard records who made it** (user, device, time, before and after values). The history is permanent and viewable. This is not required for players, grounds and other masters, which get the normal audit log only. |
| D9 | Desktop client | Go + Wails 3, local SQLite. The API stays client-agnostic REST + JSON. |
| D10 | Scorecard source | The UPCA physical scorecard (page 1) has been inspected. Section 2 lists every field on it. |

### 1.2 Design assumptions (agent may build on these)

| # | Assumption | Why |
| --- | --- | --- |
| A1 | **System reference data is global**: zones, districts, competition categories, dismissal types, bowling types, player types, result types. Every User can read it. Only the Super Admin edits it. | Grants are given per zone, so every User must be able to see the zone list. The desktop app needs dropdown values for every match. |
| A2 | Grants carry an access level, **view** or **edit**. The default is **view**. | The owner did not say whether a grant lets the grantee change data. View is the safe default. |
| A3 | **Dependency visibility**: if a User can see a match, they can read (not edit) the teams, players, tournament, ground and officials the match references. | Without this a granted match would render with blank names on the desktop. |
| A4 | When a User loses visibility of a record, their device **deletes its local copy** at the next sync. | Hiding is meaningless if the old copy stays on the laptop. |
| A5 | The Super Admin works from the same desktop app (admin screens appear only for that role). The backend has no web UI in v1. | The spec says the backend serves only the desktop app. |
| A6 | Password reset is **Super Admin–initiated** (temporary password + forced change). Self-service reset by SMS OTP is built behind an interface, disabled until an SMS provider is chosen. | Users log in by phone number but no SMS provider is named. |
| A7 | Bowler runs (R) include wides and no-balls, per current Laws of Cricket. The "Bowling Extras & Other Dismissals" row therefore shows byes + leg byes + penalty runs, and wickets not credited to a bowler. | Needed so the bowling Totals row equals the innings Grand Total. Confirm with UPCA scorers (Q1). |
| A8 | Fall-of-wickets and batting rows are not capped at 10 or 12. The batting card allows up to 20 batters per innings. | The spec requires up to 20 players and no artificial row limit. |
| A9 | Player `age` is stored as given, and an optional `date_of_birth` is added. | Age changes every year; DOB lets reports stay correct. Age remains part of the duplicate-name key as the spec requires. |
| A10 | Captain and wicketkeeper are stored **per innings**, exactly where the scorecard prints them. The team roster may also flag a default captain and wicketkeeper to pre-fill the form. | Matches the paper card; captains can change between matches. |

### 1.3 Open questions (non-blocking; defaults in brackets)

- **Q1.** Does UPCA count wides and no-ball runs in the bowler's R column? \[Yes, per A7.\]
- **Q2.** The spec asks for "over-by-over score details for overs 1–10". The scorecard's 1–10 grid is the **fall-of-wickets** grid, not an over-by-over grid (Section 2.5). Is an over-by-over record still wanted? \[Built as an optional table; nothing requires it.\]
- **Q3.** Should the server email or export the finished scorecard? The card says scorers must email it to UPCA after the match. \[Not in v1; a PDF/email endpoint is listed as a later task.\]
- **Q4.** Should a player type "All-rounder" exist? The spec lists only Batter and Bowler. \[Player types are a reference table, so it can be added without code changes.\]
- **Q5.** How long may a device stay offline before it must reconnect? \[30 days, configurable.\]
- **Q6.** Should a grant expire automatically? \[Optional `expires_at` on each grant.\]

## 2. What the UPCA scorecard contains

The physical card (Uttar Pradesh Cricket Association, page 1) holds **one match header, two innings blocks with identical layout, and one result footer**. It has four groups of fields the written spec does not mention: per-batter milestones, team milestones, the "OG Bat" row of the fall-of-wickets grid, and the "In … Overs / For … Wkts" line. All four must be stored. Every printed field is mapped below to the table and column that will hold it (Section 6).

### 2.1 Match header (printed once)

| Printed label | Meaning | Stored in |
| --- | --- | --- |
| Turnament | Tournament | `matches.tournament_id` |
| MATCH: … VS … | Team A vs Team B | `matches.team_a_id`, `matches.team_b_id` |
| Overs Match | Overs per side | `matches.overs_per_innings` (nullable = unlimited) |
| Toss Won by | Team that won the toss | `matches.toss_winner_team_id` |
| Decided to | Bat or bowl | `matches.toss_decision` (`bat` / `bowl`) |
| On Date | Match date | `matches.match_date` |
| at | Start time | `matches.match_time` |
| Ground | Venue | `matches.ground_id` |

### 2.2 Innings header (printed per innings)

| Printed label | Stored in |
| --- | --- |
| Innings of | `innings.batting_team_id` (bowling team derived as the other side) |
| Innings Started at | `innings.started_at` (time) |
| Innings Finished at | `innings.finished_at` (time) |
| Captain | `innings.captain_player_id` |
| Wicket Keeper | `innings.wicketkeeper_player_id` |

### 2.3 Batting card (rows 1–12 on paper; up to 20 in the system)

| Printed column | Stored in `batting_entries` |
| --- | --- |
| BATTER | `batting_position`, `player_id` |
| How Out | `dismissal_type_id` (12 options, Section 9.2) |
| Fielder | `fielder_player_id`, or `fielder_name` for a substitute not in the squad |
| Bowler | `bowler_player_id` |
| RUNS | `runs` |
| MIN | `minutes` |
| BLS | `balls` |
| 4s | `fours` |
| 6s | `sixes` |

### 2.4 Bowling card (rows 1–10 on paper; no fixed limit in the system)

| Printed row or column | Stored in |
| --- | --- |
| BOWLERS | `bowling_entries.player_id`, `bowling_order` |
| O | `bowling_entries.legal_balls` (integer balls; shown as overs notation, Section 9.1) |
| M | `maidens` |
| R | `runs_conceded` |
| W | `wickets` |
| WD | `wides` |
| NO | `no_balls` |
| BOWLER TYPE | `bowling_type_id` (the style bowled in this match, one of the 8 types) |
| Bowling Extras & Other Dismissals | Calculated per innings: runs not charged to bowlers, wickets not credited to bowlers (Section 9.4) |
| Totals | Calculated: sum of every bowler plus the extras row; must equal the innings Grand Total and total wickets |

### 2.5 Innings footer (printed per innings)

| Printed block | Fields | Stored in |
| --- | --- | --- |
| BATTER · 50 – Minutes / Balls · 100 – Minutes / Balls | Time and balls a batter took to reach 50 and 100 | `batting_milestones` (milestone\_runs, minutes, balls), any multiple of 50 |
| Extras – Byes, Leg-Byes, wides, No Balls | Innings extras by kind | `innings.byes`, `leg_byes`, `wides`, `no_balls` |
| Runs 50 in … Run 300 in (Minutes, Balls) | Time and balls the team took to reach 50, 100, 150, 200, 250, 300 | `innings_milestones` (milestone\_runs, minutes, balls); not capped at 300 |
| RUNS SCORED BY BAT | Sum of batters' runs | Calculated |
| EXTRA TOTAL | Byes + leg byes + wides + no balls | Calculated |
| PENALTY RUNS | Penalty runs awarded | `innings.penalty_runs` |
| Grand Total | Bat + extras + penalty | Calculated, cached |
| Total Innings Time … mins | Duration | `innings.duration_minutes` (entered; checked against start/finish times) |
| FOW grid, columns 1–10 | One column per wicket | `fall_of_wickets.wicket_number` |
|  Score row | Team score when the wicket fell | `fall_of_wickets.score` |
|  OG Bat row | **Outgoing batter**, written as the batting-order number | `fall_of_wickets.outgoing_batting_entry_id` |
|  Over row | Over in which it fell | `fall_of_wickets.at_balls` (integer balls) |
| In … Overs | Overs faced | `innings.legal_balls` |
| For … Wkts | Wickets fallen | `innings.wickets` (entered; checked against dismissals) |
| RUNS PER WICKET | Grand Total ÷ wickets | Calculated |
| RUN RATE | Grand Total ÷ overs | Calculated |
| Comments | Free text | `innings.comments` |

### 2.6 Match footer (printed once)

| Printed label | Stored in |
| --- | --- |
| Results | `matches.result_type_id` + `matches.result_text` |
| won the match by … Runs / Wickets | `matches.winner_team_id`, `win_margin`, `win_margin_type` |
| Man of the Match | `matches.player_of_match_id` |
| Umpire 1 | `matches.umpire_1_id` |
| Umpire 2 | `matches.umpire_2_id` |
| Match Refree / Observer | `matches.referee_id` |
| Scorer | `matches.scorer_id` |

### 2.7 Where the card differs from the written spec

- **The 1–10 grid is fall of wickets, not overs 1–10.** Its three rows are Score, OG Bat and Over for wickets 1 to 10. The spec's "over-by-over score details for overs 1–10" appears to be a misreading. The optional `innings_overs` table keeps that request covered (Q2).
- **Milestones are on the card and missing from the spec.** Batter 50/100 and team 50–300 times and balls must be stored.
- **"In … Overs, For … Wkts" are scorer-entered values.** Store them, and check them against the batting and FOW data.
- **The card says scorers must email it to UPCA after the match.** That is a candidate later feature (Q3).

## 3. Architecture

The backend is a modular Laravel monolith. Thin controllers sit on top of domain Action classes, and those Actions are the **only** code allowed to write data. The sync endpoints and the REST endpoints are two doors into the same Actions, so a record created offline and synced later is validated, access-checked and logged exactly like one created online.

&#91;embedded content: system architecture · desktop client, HTTP layer, single write path, supporting services\]

The desktop app writes locally first and queues each change in an outbox. When online, it pushes the outbox and pulls what changed on the server.

### 3.1 Layers and their jobs

| Layer | Responsibility | Must not |
| --- | --- | --- |
| Middleware | `ForceJsonResponse`, `auth:sanctum`, `EnsureDeviceActive` (device not revoked, session valid), `EnsureClientCompatible` (reads `X-App-Version` and `X-Sync-Schema`; returns 426 when too old), rate limiters | Contain business rules |
| FormRequest | Shape and type validation of input; authorization via Policies | Query across tables for business rules (Actions do that) |
| Controller | Map HTTP → Action → API Resource | Write to the database |
| Action | One business operation, inside one transaction: rule checks, locks, writes, change-log entry, match revision, audit entry | Know about HTTP |
| Query object | Read models for lists, dashboards and reports, always scoped by visibility | Write |
| Model | Relationships, casts, scopes | Hold business logic beyond simple accessors |

### 3.2 Folder layout

```text
app/
  Domain/
    Auth/          Actions/, TokenService, RefreshSessionService, OfflineGrantSigner, TwoFactorService
    Access/        VisibilityService, VisibilityIndexer, Actions/ (Grant, Revoke, Hide, Unhide)
    Reference/     Actions/ for zones, districts, categories, dismissal/bowling/player/result types
    Masters/       Actions/ for tournaments, grounds, umpires, referees, scorers
    Players/       Actions/, DisplayNameAllocator, BowlingTypeRules
    Teams/         Actions/, RosterLimitGuard
    Matches/       Actions/, MatchLockService, ScorecardCalculator, ScorecardValidator, MatchRevisionRecorder
    Sync/          SequenceAllocator, ChangeRecorder, SnapshotService, PullService,
                   PushProcessor, MutationHandlers/, FieldMerger, ConflictService
    Reporting/     DashboardQuery, BattingStatsQuery, BowlingStatsQuery, PlayerPerformanceQuery
    Audit/         AuditLogger
  Http/
    Controllers/Api/V1/   one controller per resource + SyncController
    Requests/Api/V1/      one FormRequest per write endpoint
    Resources/Api/V1/     one API Resource per model
    Middleware/
  Models/
  Policies/
  Support/         ApiResponse, Overs (value object), ErrorCode enum, ClientVersion
config/upca.php    every tunable number in this document
database/migrations, seeders (ReferenceDataSeeder, SuperAdminSeeder, DemoDataSeeder)
tests/Feature/<Module>/, tests/Unit/
docs/
```

### 3.3 Tunables in `config/upca.php`

| Key | Default | Used by |
| --- | --- | --- |
| `auth.access_token_ttl_minutes` | 60 | Sanctum token expiry |
| `auth.refresh_ttl_days` | 90 (sliding) | Refresh sessions |
| `auth.offline_grant_days` | 30 | Signed offline grant (Q5) |
| `auth.login_max_attempts` | 5 per 15 min per identifier + IP | Login throttle |
| `teams.max_players` | 20 | Roster limit |
| `scorecard.max_batters_per_innings` | 20 | Batting card |
| `sync.pull_page_size` | 500 changes | Pull |
| `sync.push_max_mutations` | 200 per batch | Push |
| `sync.snapshot_page_size` | 1000 rows | Snapshot |
| `sync.tombstone_retention_days` | 180 | Change-log cleanup |
| `sync.min_schema_version` | 1 | Client compatibility |

Two more keys are used later: `auth.max_devices_per_user` (default 5, Section 5.5) and `scorecard.squad_requires_roster` (default `true`, Section 9.7).

### 3.4 Background work

- **Queue jobs:** `RebuildVisibilityForUser`, `RebuildVisibilityForRecord`, `PruneChangeLog`, `PruneExpiredSessions`.
- **Scheduler:** prune expired refresh sessions daily; prune change log and sync mutations past retention weekly; expire grants with `expires_at` in the past every 10 minutes.
- Visibility rebuilds for a **single** record run synchronously inside the write transaction. Bulk rebuilds (a zone or tournament grant) run on the queue and emit change-log rows when done.

## 4. Access control

A User can see a record only if they **own it, were granted it, or need it to display something they can see**, and the Super Admin has not hidden it from them. The Super Admin bypasses every check. A precomputed `visibility_index` table answers "what can this user see" in one indexed join. Lists, dashboards and sync all use that same table, so they can never disagree.

### 4.1 Roles and permissions

- Use `spatie/laravel-permission` with two roles: `super_admin` and `user`. The `users` table has no role column.
- `Gate::before` returns `true` for `super_admin`, so policies only describe User rules.
- Super-Admin-only abilities are named permissions (`users.manage`, `access.grant`, `access.hide`, `reference.manage`, `conflicts.resolve`, `matches.reopen`, `devices.manage_any`) so a future limited-admin role needs no code change.
- The seeder creates one Super Admin from `.env` values (`UPCA_ADMIN_PHONE`, `UPCA_ADMIN_USERNAME`, `UPCA_ADMIN_PASSWORD`), with `must_change_password = true`.

### 4.2 Ownership

Every visibility-scoped table carries `owner_user_id` (set to the creator) plus `created_by`, `updated_by`, `created_device_id`, `updated_device_id`. The Super Admin may reassign ownership; that is audited and triggers a visibility rebuild for both users.

### 4.3 What each grant covers

A grant has a scope (tournament, zone or record) and an access level (`view` or `edit`, default `view`).

| Resource | Owner | Record grant | Tournament grant covers it when | Zone grant covers it when | Readable as a dependency when |
| --- | --- | --- | --- | --- | --- |
| Tournament | yes | yes | it is that tournament | `tournaments.zone_id` = zone | a visible match belongs to it |
| Match and all its children (innings, batting, bowling, FOW, milestones, overs, revisions) | yes | yes | `matches.tournament_id` = tournament | `matches.zone_id` = zone | never (matches are top-level) |
| Team | yes | yes | no (covered by dependency) | `teams.zone_id` = zone | it plays in a visible match |
| Player | yes | yes | no (covered by dependency) | `players.zone_id` = zone | in a visible match's squad or card, or on a visible team's roster |
| Ground, umpire, referee, scorer | yes | yes | no (covered by dependency) | no | a visible match references it |
| Reference data (A1) | n/a | n/a | n/a | n/a | always visible to every User |

Rules that apply to the table above:

- **Dependency visibility is read-only.** It never grants edit rights.
- **An `edit` grant** lets the grantee change the records the grant directly covers, never their dependencies.
- **Children inherit from their aggregate root.** Innings, batting entries and the rest are visible and editable exactly when their match is.
- **Creating is always allowed** for an active User. The creator becomes the owner.
- **Deleting** (soft) is allowed for the owner and the Super Admin. A master still referenced by a non-deleted match cannot be deleted (409 `RESOURCE_IN_USE`).

### 4.4 Hides

- A hide (`visibility_blocks` row) removes one record from one User, **even if they own it or hold a grant**. It also removes that record's aggregate children (hiding a match hides its innings).
- Hiding a tournament or zone with `cascade: true` creates one block per covered match, so each can later be lifted individually.
- **Stub rule.** A hidden player, team or master that is still referenced by a match the User can see is sent as a **stub**: `id`, `display_name`, `is_stub: true`, nothing else. Scorecards then still render names, while the full record, lists and reports exclude it. Stubs are read-only.
- Lifting a hide deletes nothing. It sets `lifted_at` and `lifted_by`, then rebuilds visibility.

### 4.5 The effective rule

```text
can_view(u, r)  = u is super_admin
                  OR ( u.is_active
                       AND NOT blocked(u, root(r))
                       AND ( owner(root(r)) = u
                             OR any active grant of u covers root(r)
                             OR r is a dependency of something u can_view ) )

can_edit(u, r)  = u is super_admin
                  OR ( u.is_active
                       AND NOT blocked(u, root(r))
                       AND ( owner(root(r)) = u OR an active EDIT grant of u covers root(r) )
                       AND match_write_allowed(u, device, r) )     -- Section 8.6 locks

active grant    = revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())
```

### 4.6 Visibility index

- Table `visibility_index(user_id, resource_type, resource_id, reason, access_level)`, primary key `(user_id, resource_type, resource_id)`, secondary index `(resource_type, resource_id)`. `reason` is one of `owner`, `grant`, `dependency`, `stub`. Super Admins are not indexed.
- `VisibilityIndexer::rebuildForUser(User)` computes the full set from the rules in 4.3–4.5, diffs it against the stored rows, applies the diff, and writes **targeted change-log rows** (Section 8): `upsert` for each newly visible record, `revoke` for each record no longer visible, `stub` for each record that became a stub.
- `VisibilityIndexer::rebuildForRecord(type, id)` does the same for every user affected by one record. It runs inside the write transaction.

Events that trigger a rebuild:

| Event | Rebuild |
| --- | --- |
| Record created | for the record (owner gets `owner` row; zone and tournament grantees get `grant` rows; dependencies refreshed) |
| A match's tournament, zone, teams, squad, officials or ground changed | for the record |
| Team roster changed | for the team |
| Grant created, revoked or expired | for the user (queued if scope is tournament or zone) |
| Hide created or lifted | for the user |
| Owner reassigned | for both users |
| User deactivated | index rows kept; sessions revoked (Section 5) |

An Artisan command `upca:visibility:verify {user?}` recomputes from the rules and compares with the stored index. It must report **zero differences**; a feature test runs it after every access scenario.

## 5. Authentication, devices and offline access

Users log in once per device. After that, the app runs on a **refresh session** bound to that device, plus a **signed offline grant** that lets it open without internet for up to 30 days. Passwords are needed again only when the session is revoked, expires, or the user changes password. Locking the app never deletes local data; only an explicit remote wipe does.

### 5.1 Login identifiers

- One `identifier` field. If it matches `^[6-9]\d{9}$` it is treated as a phone number, otherwise as a username.
- Phones are stored as exactly 10 digits (strip spaces, `+91`, leading `0` before validating).
- Usernames are stored lowercase, 3–30 characters of `[a-z0-9._]`, unique.
- Failed logins always return the same `INVALID_CREDENTIALS` error, whether the account exists or not.

### 5.2 Tokens and sessions

| Credential | Form | Lifetime | Stored on server as | Stored on desktop in |
| --- | --- | --- | --- | --- |
| Access token | Sanctum token, `Authorization: Bearer` | 60 min | `personal_access_tokens` (hashed) + `device_session_id` column | Memory only |
| Refresh token | 64 random bytes, base64url, prefix `rt_` | 90 days sliding; 365 days absolute | SHA-256 hash in `refresh_tokens` | OS keychain |
| Offline grant | Ed25519-signed JSON | 30 days from issue | Not stored (stateless); key pair in `.env` | OS keychain |
| TOTP secret (if 2FA on) | Base32, sealed to the device's public key | Until 2FA reset | Encrypted column in `user_two_factor` | OS keychain |

**Refresh rotation.** Every successful refresh returns a new refresh token and marks the old one `rotated_at`. Presenting a token that was already rotated means it was stolen or replayed, so the whole device session is revoked and an audit entry `REFRESH_TOKEN_REUSE` is written.

**Interrupted refresh.** The client sends a `request_id` (UUID) with every refresh. The server stores the encrypted response against that `request_id` for 120 seconds. If the client retries with the same old token and the same `request_id` inside that window, the server replays the stored response instead of treating it as reuse. This stops a dropped network response from logging the user out.

**Access-token check.** Middleware `EnsureDeviceActive` loads the token's device session and rejects it (401 `SESSION_REVOKED`) if the session is revoked or expired, the device is revoked, or the user is inactive.

### 5.3 Offline grant

The grant is a compact JSON payload plus an Ed25519 signature, issued on login, refresh and every sync. Its payload is:

```json
{
  "kid": "2026-12",
  "user_id": "0193…",
  "device_id": "0193…",
  "session_id": "0193…",
  "roles": ["user"],
  "two_factor_enabled": true,
  "totp_secret_version": 3,
  "offline_unlock": "totp_on_start",
  "issued_at": "2026-12-10T09:00:00Z",
  "offline_until": "2027-01-09T09:00:00Z"
}
```

The desktop app ships with the server's public keys and can fetch new ones from `GET /auth/keys`, so a user cannot extend their own offline period by editing a file. Keys rotate by `kid`; old public keys stay published for 60 days.

### 5.4 What the desktop app does on start

| Situation | Server call | Result |
| --- | --- | --- |
| Online, refresh token valid | `POST /auth/refresh` | New tokens and grant; app opens; background sync starts |
| Online, session revoked, `wipe: false` | 401 `SESSION_REVOKED` | App shows login; local data kept |
| Online, session revoked, `wipe: true` | 401 `SESSION_REVOKED` with `wipe: true` | App deletes local database and keychain entries, then shows login |
| Online, account deactivated | 403 `ACCOUNT_DISABLED` | App locks; local data kept until a wipe is ordered |
| Offline, grant valid | none | App opens; asks for a TOTP code first if `offline_unlock = totp_on_start` |
| Offline, grant expired | none | App shows "Connect to continue"; local data kept and readable after re-auth |

### 5.5 Devices

- The client generates a `device_uuid` at install and keeps it in the keychain. It also generates an X25519 key pair and sends the public key at login.
- `devices` is unique per `(user_id, device_uuid)`. Logging in again on the same device revokes that device's previous session.
- At most `auth.max_devices_per_user` (default 5) active devices; login beyond that returns 409 `DEVICE_LIMIT_REACHED` with the device list, so the user can revoke one.
- Users list, rename and revoke their own devices. The Super Admin can revoke any device, with or without remote wipe.

### 5.6 Passwords

- Hash with Argon2id (`config/hashing.php` driver `argon2id`). Minimum 8 characters with letters and digits.
- **Change password:** requires the current password, revokes every other session of the user, keeps the current one, and returns fresh tokens.
- **Admin reset:** the Super Admin sets a temporary password; `must_change_password = true`; all sessions revoked. While the flag is set, only `me`, `change-password` and `logout` are allowed (403 `PASSWORD_CHANGE_REQUIRED`).
- **Self-service reset by SMS OTP** is built behind a `PasswordResetChannel` interface with a disabled `NullChannel` until a provider is chosen (A6).
- Throttles: 5 attempts per 15 minutes per identifier + IP; 30 per hour per IP; lockout responses return 429 with `Retry-After`.

### 5.7 Two-factor authentication (TOTP)

- **Setup.** `POST /auth/2fa/setup` (needs password) creates a pending 160-bit secret and returns the `otpauth://totp/UPCA%20Cricket:{username}?secret=…&issuer=UPCA%20Cricket&digits=6&period=30` URI and a QR code as SVG.
- **Confirm.** `POST /auth/2fa/confirm` with a valid code enables 2FA and returns 10 single-use recovery codes, **shown once**, stored hashed.
- **Online verification.** Allow ±1 time step. Store `last_used_timestep` and reject a code from a step already used (replay protection).
- **Login with 2FA.** The password step returns `two_factor_required: true` and a `challenge_token` valid for 5 minutes, single use, bound to the device. `POST /auth/2fa/challenge` with a code or recovery code finishes login.
- **Offline provisioning.** `POST /auth/2fa/offline-secret` (needs a fresh TOTP code) returns the secret **sealed to the device's X25519 public key** (libsodium `crypto_box_seal`; Go opens it with `golang.org/x/crypto/nacl/box.OpenAnonymous`). Every provisioning is audited.
- **Offline verification** happens only in the desktop app, using the stored secret. The server cannot see or verify offline codes, and offline replay protection is the client's job. Recovery codes work **online only**.
- **Disable / reset.** The user disables 2FA with password + code. The Super Admin can reset a user's 2FA. Either action increments `totp_secret_version`; the next grant tells devices to discard the old secret.

## 6. Database schema

The schema has 52 application tables in eight groups (5 of them are spatie's role tables), plus Laravel's own queue and cache tables. Every table the desktop app can write to uses a **client-generated UUIDv7 primary key**, a `version` counter and soft deletes, so offline creates and retries are safe. Business limits are enforced twice: in the Action, and by a database constraint wherever MySQL can express it (unique slots, `CHECK` ranges, foreign keys).

### 6.1 Conventions

- MySQL 8, InnoDB, `utf8mb4_0900_ai_ci`, strict mode. Timestamps are `TIMESTAMP(6)` in UTC.
- Primary keys: `CHAR(36)` UUIDv7 (Laravel `HasUuids`). Exceptions are append-only logs, which use `BIGINT UNSIGNED` auto-increment.
- Reference rows are seeded with **deterministic UUIDv5** ids derived from their `code`, so every environment and every desktop install shares the same ids.
- Foreign keys are real constraints. Use `ON DELETE RESTRICT` everywhere except pure child rows of an aggregate, which use `CASCADE`. Soft-deleted parents are never hard-deleted while referenced.
- Spec naming kept where it was given: `teams.team_name`, `zones.zone_name`. The spec's `users.last_login` is `last_login_at`. The spec's `match_summaries`, `batting_summaries` and `bowling_summaries` are implemented as `matches` + `innings`, `batting_entries` and `bowling_entries` (the spec allows an equivalent structure). Record this mapping in `docs/DECISIONS.md`.

**Syncable columns.** Every table marked *(syncable)* below also has these columns, supplied by a `Syncable` trait and a `$table->syncable()` migration macro:

```text
version            INT UNSIGNED NOT NULL DEFAULT 1      -- +1 on every write
created_by         CHAR(36) NULL FK users
updated_by         CHAR(36) NULL FK users
created_device_id  CHAR(36) NULL FK devices
updated_device_id  CHAR(36) NULL FK devices
created_at         TIMESTAMP(6)
updated_at         TIMESTAMP(6)
deleted_at         TIMESTAMP(6) NULL                    -- soft delete = tombstone
last_change_seq    BIGINT UNSIGNED NULL                 -- seq of its latest change_log row
```

**Scoped roots** (tournaments, grounds, umpires, referees, scorers, players, teams, matches) also have `owner_user_id CHAR(36) NOT NULL FK users`, indexed.

**Field clocks.** Syncable tables **outside** the match aggregate (reference tables, masters, players, player\_bowling\_types, teams, team\_players) also have `field_clock JSON NULL`. It maps each field name to `{"v": version, "at": server_time}` of that field's last change. Field-level merging (Section 8.6) depends on it.

### 6.2 Identity and authentication

```text
users
  id CHAR(36) PK
  phone CHAR(10) NOT NULL UNIQUE                         -- 10-digit mobile
  username VARCHAR(30) NOT NULL UNIQUE                   -- lowercase
  password VARCHAR(255) NOT NULL                         -- argon2id
  name VARCHAR(120) NOT NULL
  is_active BOOLEAN NOT NULL DEFAULT TRUE
  must_change_password BOOLEAN NOT NULL DEFAULT FALSE
  last_login_at TIMESTAMP(6) NULL
  deactivated_at TIMESTAMP(6) NULL, deactivated_by CHAR(36) NULL FK users
  created_at, updated_at
  -- role: via spatie tables roles, permissions, model_has_roles, model_has_permissions, role_has_permissions (UUID morph keys)

devices
  id CHAR(36) PK, user_id FK users
  device_uuid CHAR(36) NOT NULL                          -- generated by client at install
  name VARCHAR(100), platform ENUM('windows','macos','linux'), os_version VARCHAR(50), app_version VARCHAR(20)
  public_key VARCHAR(64) NOT NULL                        -- X25519, base64
  first_seen_at, last_seen_at TIMESTAMP(6), last_ip VARCHAR(45)
  revoked_at TIMESTAMP(6) NULL, revoked_by CHAR(36) NULL, revoke_reason VARCHAR(100) NULL
  wipe_requested_at TIMESTAMP(6) NULL, wipe_confirmed_at TIMESTAMP(6) NULL
  UNIQUE (user_id, device_uuid)

device_sessions
  id CHAR(36) PK, user_id FK, device_id FK devices
  created_at, last_used_at, expires_at (sliding), absolute_expires_at
  revoked_at NULL, revoked_by NULL
  revoke_reason ENUM('logout','password_change','admin','reuse_detected','new_login','deactivated','expired') NULL
  INDEX (user_id, revoked_at), INDEX (device_id)

refresh_tokens
  id CHAR(36) PK, device_session_id FK device_sessions ON DELETE CASCADE
  token_hash CHAR(64) NOT NULL UNIQUE                    -- sha256
  issued_at, rotated_at NULL, replaced_by_id CHAR(36) NULL
  last_request_id CHAR(36) NULL, replay_payload TEXT NULL (encrypted), replay_expires_at NULL

personal_access_tokens                                   -- Sanctum, plus:
  device_session_id CHAR(36) NOT NULL FK device_sessions ON DELETE CASCADE

user_two_factor
  user_id CHAR(36) PK FK users
  secret TEXT NOT NULL (encrypted cast)
  status ENUM('pending','enabled')
  confirmed_at NULL, last_used_timestep BIGINT NULL, secret_version INT UNSIGNED NOT NULL DEFAULT 1

two_factor_recovery_codes
  id CHAR(36) PK, user_id FK, code_hash VARCHAR(255), used_at NULL

login_challenges
  id CHAR(36) PK, user_id FK, device_uuid CHAR(36), token_hash CHAR(64) UNIQUE
  expires_at, used_at NULL, attempts TINYINT UNSIGNED DEFAULT 0
```

### 6.3 Reference data (global; Super Admin edits; all syncable)

```text
zones                  id, zone_name VARCHAR(80) UNIQUE, code VARCHAR(20) UNIQUE, is_active, sort_order
districts              id, name VARCHAR(80) UNIQUE, zone_id NULL FK zones, is_active, sort_order
competition_categories id, code UNIQUE ('ZONE','INTER_DISTRICT','INTER_ZONAL'), name, requires_zone BOOLEAN,
                       is_active, sort_order
player_types           id, code UNIQUE ('BATTER','BOWLER'), name, requires_batting_style BOOLEAN,
                       requires_bowling_type BOOLEAN, is_active, sort_order
batting_styles         id, code UNIQUE ('LHB','RHB'), name ('Left Hand Batsman','Right Hand Batsman'), is_active
bowling_types          id, code UNIQUE, name, family ENUM('fast','spin'), is_active, sort_order
dismissal_types        id, code UNIQUE, name, sort_order, is_active,
                       is_out BOOLEAN, counts_as_wicket BOOLEAN, credited_to_bowler BOOLEAN,
                       bowler_rule ENUM('required','forbidden'),
                       fielder_rule ENUM('required','optional','forbidden'),
                       fielder_must_be_keeper BOOLEAN
result_types           id, code UNIQUE ('WIN','TIE','DRAW','NO_RESULT','ABANDONED','AWARDED'), name,
                       requires_winner BOOLEAN, allows_margin BOOLEAN, is_active
```

No reference table is ever hard-deleted. Deactivating hides an option from new entries but keeps old records valid. The seed values for bowling and dismissal types are in Section 9.

### 6.4 Masters (scoped roots; syncable)

```text
tournaments  id, name VARCHAR(150), season VARCHAR(20) NULL,
             competition_category_id FK, zone_id NULL FK zones,   -- zone required when category.requires_zone
             start_date DATE NULL, end_date DATE NULL, owner_user_id
             INDEX (competition_category_id, zone_id), INDEX (name)
grounds      id, name VARCHAR(150), owner_user_id, INDEX (name)
umpires      id, name VARCHAR(120), owner_user_id, INDEX (name)
referees     id, name VARCHAR(120), owner_user_id, INDEX (name)     -- also used as match observer
scorers      id, name VARCHAR(120), owner_user_id, INDEX (name)
```

### 6.5 Players

```text
players (syncable, scoped)
  id, name VARCHAR(120) NOT NULL                          -- original name as typed (trimmed, single spaces)
  display_name VARCHAR(140) NOT NULL                      -- name, or "name -N" when N > 1
  name_seq SMALLINT UNSIGNED NOT NULL                     -- 1, 2, 3 …
  dedupe_key CHAR(64) NOT NULL                            -- sha256 (Section 9.6)
  district_id FK districts NOT NULL
  zone_id FK zones NULL
  player_type_id FK player_types NOT NULL
  batting_style_id FK batting_styles NULL
  age TINYINT UNSIGNED NOT NULL  CHECK (age BETWEEN 5 AND 80)
  date_of_birth DATE NULL
  owner_user_id
  UNIQUE (dedupe_key, name_seq)
  INDEX (display_name), INDEX (district_id), INDEX (zone_id), INDEX (player_type_id), INDEX (batting_style_id)

player_name_counters
  dedupe_key CHAR(64) PK, last_seq INT UNSIGNED NOT NULL, updated_at

player_bowling_types (syncable)
  id, player_id FK players ON DELETE CASCADE, bowling_type_id FK bowling_types
  slot TINYINT UNSIGNED NOT NULL  CHECK (slot IN (1, 2))  -- 1 = primary, 2 = secondary
  UNIQUE (player_id, bowling_type_id)                     -- no duplicate style
  UNIQUE (player_id, slot)                                -- at most two styles
```

### 6.6 Teams

```text
teams (syncable, scoped)
  id, team_name VARCHAR(150), short_name VARCHAR(20) NULL,
  zone_id NULL FK zones, district_id NULL FK districts, owner_user_id
  INDEX (team_name), INDEX (zone_id)

team_players (syncable; HARD-deleted, tombstone via change_log)
  id, team_id FK teams ON DELETE CASCADE, player_id FK players
  slot TINYINT UNSIGNED NOT NULL  CHECK (slot BETWEEN 1 AND 20)
  is_default_captain BOOLEAN DEFAULT FALSE, is_default_wicketkeeper BOOLEAN DEFAULT FALSE
  joined_at DATE NULL
  UNIQUE (team_id, player_id)
  UNIQUE (team_id, slot)                                  -- the database itself cannot hold a 21st player
  INDEX (player_id)
```

### 6.7 Matches and scorecards (all syncable; children cascade from their match)

```text
matches (scoped root)
  id, tournament_id FK, zone_id NULL FK zones (defaults to tournament's), match_number VARCHAR(20) NULL
  team_a_id FK teams, team_b_id FK teams  CHECK (team_a_id <> team_b_id)
  overs_per_innings SMALLINT UNSIGNED NULL               -- NULL = unlimited
  toss_winner_team_id NULL FK teams, toss_decision ENUM('bat','bowl') NULL
  match_date DATE NOT NULL, match_time TIME NULL, ground_id NULL FK grounds
  umpire_1_id NULL FK umpires, umpire_2_id NULL FK umpires, referee_id NULL FK referees, scorer_id NULL FK scorers
  result_type_id NULL FK result_types, winner_team_id NULL FK teams
  win_margin SMALLINT UNSIGNED NULL, win_margin_type ENUM('runs','wickets') NULL
  result_text VARCHAR(255) NULL, player_of_match_id NULL FK players
  status ENUM('draft','in_progress','completed','finalized') NOT NULL DEFAULT 'draft'
  finalized_at NULL, finalized_by NULL FK users
  locked_device_id NULL FK devices, locked_by_user_id NULL FK users, locked_at NULL
  owner_user_id
  INDEX (tournament_id, match_date), INDEX (zone_id, match_date), INDEX (match_date),
  INDEX (team_a_id), INDEX (team_b_id), INDEX (status), INDEX (result_type_id)

match_squads
  id, match_id FK CASCADE, team_id FK teams, player_id FK players
  slot TINYINT UNSIGNED NOT NULL  CHECK (slot BETWEEN 1 AND 20)
  UNIQUE (match_id, player_id), UNIQUE (match_id, team_id, slot)

innings
  id, match_id FK CASCADE, innings_number TINYINT UNSIGNED  CHECK (innings_number BETWEEN 1 AND 4)
  batting_team_id FK teams, bowling_team_id FK teams  CHECK (batting_team_id <> bowling_team_id)
  started_at TIME NULL, finished_at TIME NULL, duration_minutes SMALLINT UNSIGNED NULL
  captain_player_id NULL FK players, wicketkeeper_player_id NULL FK players
  byes, leg_byes, wides, no_balls, penalty_runs SMALLINT UNSIGNED NOT NULL DEFAULT 0
  legal_balls SMALLINT UNSIGNED NULL                     -- "In … Overs", as entered
  wickets TINYINT UNSIGNED NULL                          -- "For … Wkts", as entered
  status ENUM('not_started','in_progress','closed') DEFAULT 'not_started'
  closure ENUM('all_out','overs_complete','declared','target_reached','abandoned','other') NULL
  comments TEXT NULL
  -- server-computed cache (never accepted from clients):
  runs_by_bat SMALLINT UNSIGNED, extras_total SMALLINT UNSIGNED, grand_total SMALLINT UNSIGNED,
  computed_wickets TINYINT UNSIGNED, totals_computed_at TIMESTAMP(6)
  UNIQUE (match_id, innings_number), INDEX (batting_team_id)

batting_entries
  id, innings_id FK CASCADE, batting_position TINYINT UNSIGNED  CHECK (batting_position BETWEEN 1 AND 20)
  player_id FK players, dismissal_type_id NULL FK dismissal_types   -- NULL = did not bat
  fielder_player_id NULL FK players, fielder_name VARCHAR(120) NULL  -- name for an unregistered substitute
  bowler_player_id NULL FK players
  runs SMALLINT UNSIGNED DEFAULT 0, minutes SMALLINT UNSIGNED NULL, balls SMALLINT UNSIGNED NULL,
  fours TINYINT UNSIGNED DEFAULT 0, sixes TINYINT UNSIGNED DEFAULT 0
  UNIQUE (innings_id, batting_position), UNIQUE (innings_id, player_id)
  INDEX (player_id), INDEX (bowler_player_id), INDEX (fielder_player_id), INDEX (dismissal_type_id)

batting_milestones
  id, batting_entry_id FK CASCADE, milestone_runs SMALLINT UNSIGNED  CHECK (milestone_runs > 0 AND milestone_runs % 50 = 0)
  minutes SMALLINT UNSIGNED NULL, balls SMALLINT UNSIGNED NULL
  UNIQUE (batting_entry_id, milestone_runs)

bowling_entries
  id, innings_id FK CASCADE, bowling_order TINYINT UNSIGNED, player_id FK players, bowling_type_id NULL FK bowling_types
  legal_balls SMALLINT UNSIGNED DEFAULT 0, maidens TINYINT UNSIGNED DEFAULT 0, runs_conceded SMALLINT UNSIGNED DEFAULT 0,
  wickets TINYINT UNSIGNED DEFAULT 0, wides SMALLINT UNSIGNED DEFAULT 0, no_balls SMALLINT UNSIGNED DEFAULT 0
  UNIQUE (innings_id, player_id), UNIQUE (innings_id, bowling_order), INDEX (player_id), INDEX (bowling_type_id)

fall_of_wickets
  id, innings_id FK CASCADE, wicket_number TINYINT UNSIGNED  CHECK (wicket_number >= 1)
  score SMALLINT UNSIGNED, at_balls SMALLINT UNSIGNED NULL, outgoing_batting_entry_id NULL FK batting_entries
  UNIQUE (innings_id, wicket_number), UNIQUE (innings_id, outgoing_batting_entry_id)

innings_milestones
  id, innings_id FK CASCADE, milestone_runs SMALLINT UNSIGNED  CHECK (milestone_runs > 0 AND milestone_runs % 50 = 0)
  minutes SMALLINT UNSIGNED NULL, balls SMALLINT UNSIGNED NULL
  UNIQUE (innings_id, milestone_runs)

innings_overs (optional, Q2)
  id, innings_id FK CASCADE, over_number SMALLINT UNSIGNED  CHECK (over_number >= 1)
  runs SMALLINT UNSIGNED, wickets TINYINT UNSIGNED DEFAULT 0, bowler_player_id NULL FK players
  UNIQUE (innings_id, over_number)

match_revisions (append-only; BIGINT PK)
  id BIGINT UNSIGNED AUTO_INCREMENT PK, match_id FK matches
  entity_type VARCHAR(40), entity_id CHAR(36), operation ENUM('create','update','delete')
  changed_fields JSON, before JSON NULL, after JSON NULL
  user_id FK users NOT NULL                              -- the person who made the change (D8)
  device_id NULL FK devices, approved_by NULL FK users   -- Super Admin, when it came through review
  source ENUM('rest','sync','conflict_resolution','admin'), sync_mutation_id CHAR(36) NULL
  client_changed_at TIMESTAMP(6) NULL, server_changed_at TIMESTAMP(6) NOT NULL, match_version INT UNSIGNED
  INDEX (match_id, id), INDEX (user_id, server_changed_at)
  -- BEFORE UPDATE and BEFORE DELETE triggers raise SIGNAL: rows can never change
```

### 6.8 Access control

```text
access_grants
  id, user_id FK users, scope_type ENUM('tournament','zone','record')
  tournament_id NULL FK tournaments, zone_id NULL FK zones
  resource_type VARCHAR(40) NULL, resource_id CHAR(36) NULL
  access_level ENUM('view','edit') NOT NULL DEFAULT 'view'
  granted_by FK users, granted_at, expires_at NULL, revoked_at NULL, revoked_by NULL, note VARCHAR(255) NULL
  CHECK ((scope_type='tournament' AND tournament_id IS NOT NULL AND zone_id IS NULL AND resource_id IS NULL)
      OR (scope_type='zone' AND zone_id IS NOT NULL AND tournament_id IS NULL AND resource_id IS NULL)
      OR (scope_type='record' AND resource_type IS NOT NULL AND resource_id IS NOT NULL
          AND tournament_id IS NULL AND zone_id IS NULL))
  INDEX (user_id, revoked_at), INDEX (tournament_id), INDEX (zone_id), INDEX (resource_type, resource_id)

visibility_blocks
  id, user_id FK, resource_type VARCHAR(40), resource_id CHAR(36), reason VARCHAR(255) NULL
  hidden_by FK users, hidden_at, lifted_at NULL, lifted_by NULL
  INDEX (user_id, resource_type, resource_id, lifted_at)

visibility_index
  user_id, resource_type VARCHAR(40), resource_id CHAR(36),
  reason ENUM('owner','grant','dependency','stub'), access_level ENUM('view','edit')
  PRIMARY KEY (user_id, resource_type, resource_id), INDEX (resource_type, resource_id)
```

### 6.9 Sync and audit

```text
sync_sequence           id TINYINT PK (always 1), last_seq BIGINT UNSIGNED NOT NULL

change_log
  seq BIGINT UNSIGNED PK                                  -- allocated from sync_sequence, NOT auto-increment
  resource_type VARCHAR(40), resource_id CHAR(36)
  root_type VARCHAR(40), root_id CHAR(36)                 -- aggregate root, e.g. the match of a batting entry
  operation ENUM('upsert','delete','revoke','stub')
  audience_user_id CHAR(36) NULL                          -- NULL = everyone who can see it; set = only this user
  version INT UNSIGNED, changed_by CHAR(36) NULL, device_id CHAR(36) NULL, changed_at TIMESTAMP(6)
  INDEX (audience_user_id, seq), INDEX (root_type, root_id, seq), INDEX (changed_at)

device_sync_state
  device_id PK FK devices, user_id FK
  last_pulled_seq BIGINT UNSIGNED DEFAULT 0, last_acked_seq BIGINT UNSIGNED DEFAULT 0
  snapshot_completed_at NULL, last_push_at NULL, last_pull_at NULL, schema_version SMALLINT, app_version VARCHAR(20)

sync_snapshots
  id CHAR(36) PK, device_id FK, user_id FK, cursor_seq BIGINT UNSIGNED, started_at, completed_at NULL, expires_at

sync_batches
  id CHAR(36) PK (client batch_id), device_id FK, user_id FK, received_at, completed_at NULL,
  mutation_count SMALLINT, status ENUM('processing','completed','completed_with_errors')

sync_mutations
  id CHAR(36) PK (client mutation_id — the idempotency key), batch_id FK sync_batches, device_id, user_id
  resource_type VARCHAR(40), resource_id CHAR(36), operation ENUM('create','update','delete')
  base_version INT UNSIGNED NULL, payload JSON, client_changed_at TIMESTAMP(6) NULL
  status ENUM('applied','merged','conflict_queued','rejected','deferred')
  result JSON, resulting_version INT UNSIGNED NULL, error_code VARCHAR(60) NULL, processed_at
  INDEX (device_id, processed_at), INDEX (resource_type, resource_id)

sync_conflicts
  id CHAR(36) PK, match_id NULL FK matches, resource_type, resource_id, mutation_id FK sync_mutations
  user_id FK, device_id FK
  kind ENUM('match_locked','match_finalized','stale_base','field_overwrite','stale_delete')
  base_version, server_version, incoming JSON, server_snapshot JSON
  status ENUM('pending','accepted','rejected','merged','auto_resolved')
  resolved_by NULL FK users, resolved_at NULL, resolution_note VARCHAR(500) NULL, resulting_version NULL
  INDEX (status, match_id), INDEX (user_id, status)

audit_logs (append-only; BIGINT PK)
  id, actor_user_id NULL, actor_device_id NULL, action VARCHAR(60), subject_type VARCHAR(40), subject_id CHAR(36) NULL,
  old JSON NULL, new JSON NULL, ip VARCHAR(45) NULL, user_agent VARCHAR(255) NULL, created_at TIMESTAMP(6)
  INDEX (subject_type, subject_id), INDEX (actor_user_id, created_at), INDEX (action, created_at)
```

## 7. ER diagrams

The cricket domain centres on `matches`: each match points to one tournament, two teams, a ground and four officials, and owns its innings. Each innings owns its batting, bowling, fall-of-wickets, milestone and over rows. The diagrams are in Mermaid so the agent can paste them into `docs/erd.md` unchanged.

### 7.1 Cricket domain

```mermaid
erDiagram
    ZONES ||--o{ DISTRICTS : contains
    ZONES |o--o{ PLAYERS : "zone (nullable)"
    DISTRICTS ||--o{ PLAYERS : "district"
    PLAYER_TYPES ||--o{ PLAYERS : "type"
    BATTING_STYLES |o--o{ PLAYERS : "LHB / RHB"
    PLAYERS ||--o{ PLAYER_BOWLING_TYPES : "max 2"
    BOWLING_TYPES ||--o{ PLAYER_BOWLING_TYPES : "style"

    TEAMS ||--o{ TEAM_PLAYERS : "roster, max 20"
    PLAYERS ||--o{ TEAM_PLAYERS : "plays for"
    ZONES |o--o{ TEAMS : "zone"

    COMPETITION_CATEGORIES ||--o{ TOURNAMENTS : "category"
    ZONES |o--o{ TOURNAMENTS : "zone"
    TOURNAMENTS ||--o{ MATCHES : "has"
    ZONES |o--o{ MATCHES : "zone"
    TEAMS ||--o{ MATCHES : "team A / team B / toss / winner"
    GROUNDS |o--o{ MATCHES : "venue"
    UMPIRES |o--o{ MATCHES : "umpire 1 / umpire 2"
    REFEREES |o--o{ MATCHES : "referee / observer"
    SCORERS |o--o{ MATCHES : "scorer"
    RESULT_TYPES |o--o{ MATCHES : "result"
    PLAYERS |o--o{ MATCHES : "man of the match"

    MATCHES ||--o{ MATCH_SQUADS : "squad, max 20 per team"
    MATCHES ||--o{ INNINGS : "1 to 4"
    MATCHES ||--o{ MATCH_REVISIONS : "who changed what"
    INNINGS ||--o{ BATTING_ENTRIES : "up to 20"
    INNINGS ||--o{ BOWLING_ENTRIES : "bowlers"
    INNINGS ||--o{ FALL_OF_WICKETS : "wickets"
    INNINGS ||--o{ INNINGS_MILESTONES : "50, 100, 150 …"
    INNINGS ||--o{ INNINGS_OVERS : "optional"
    BATTING_ENTRIES ||--o{ BATTING_MILESTONES : "50, 100 …"
    BATTING_ENTRIES |o--o| FALL_OF_WICKETS : "OG Bat"
    DISMISSAL_TYPES |o--o{ BATTING_ENTRIES : "how out"
    PLAYERS ||--o{ BATTING_ENTRIES : "batter / fielder / bowler"
    PLAYERS ||--o{ BOWLING_ENTRIES : "bowler"
    BOWLING_TYPES |o--o{ BOWLING_ENTRIES : "bowler type"
```

### 7.2 Identity, access and sync

```mermaid
erDiagram
    USERS ||--o{ DEVICES : "registers"
    DEVICES ||--o{ DEVICE_SESSIONS : "one active"
    DEVICE_SESSIONS ||--o{ REFRESH_TOKENS : "rotation chain"
    DEVICE_SESSIONS ||--o{ PERSONAL_ACCESS_TOKENS : "access tokens"
    USERS ||--o| USER_TWO_FACTOR : "TOTP"
    USERS ||--o{ TWO_FACTOR_RECOVERY_CODES : "10 codes"
    USERS ||--o{ LOGIN_CHALLENGES : "2FA step"
    USERS }o--o{ ROLES : "spatie"

    USERS ||--o{ ACCESS_GRANTS : "receives"
    TOURNAMENTS |o--o{ ACCESS_GRANTS : "tournament scope"
    ZONES |o--o{ ACCESS_GRANTS : "zone scope"
    USERS ||--o{ VISIBILITY_BLOCKS : "hidden from"
    USERS ||--o{ VISIBILITY_INDEX : "can see"

    DEVICES ||--|| DEVICE_SYNC_STATE : "cursor"
    DEVICES ||--o{ SYNC_SNAPSHOTS : "initial download"
    DEVICES ||--o{ SYNC_BATCHES : "uploads"
    SYNC_BATCHES ||--o{ SYNC_MUTATIONS : "contains"
    SYNC_MUTATIONS |o--o| SYNC_CONFLICTS : "may raise"
    MATCHES |o--o{ SYNC_CONFLICTS : "review queue"
    USERS ||--o{ AUDIT_LOGS : "acts"
```

`change_log` and `sync_sequence` stand alone. `change_log` refers to any syncable row by `(resource_type, resource_id)`, so it has no foreign keys.

## 8. Offline-first sync protocol

Sync works on a **global change sequence**: every committed write gets a strictly increasing `seq` in `change_log`. Each device remembers the last `seq` it applied. It uploads its outbox with idempotent mutation IDs, then downloads only changes after its cursor, filtered to what its user may see. Any request can be cut off mid-way and simply retried; nothing is lost or applied twice.

### 8.1 One sync cycle

```mermaid
sequenceDiagram
    participant D as Desktop (Go)
    participant S as Laravel
    D->>S: POST /auth/refresh (if access token expired)
    S-->>D: tokens + offline grant
    D->>S: POST /sync/push {batch_id, mutations[]}
    S-->>D: per-mutation results (applied / merged / conflict_queued / rejected / duplicate)
    loop until has_more = false
        D->>S: GET /sync/pull?cursor=N
        S-->>D: changes[], next_cursor, has_more
        D->>D: apply page + save cursor in one SQLite transaction
    end
    D->>S: POST /sync/ack {cursor}
```

### 8.2 Recording changes (the ordering guarantee)

Auto-increment IDs are not safe as a cursor. A transaction that took ID 41 can commit after one that took ID 42; a device that already read 42 would then skip 41 forever. So the sequence is allocated **at the end of each write transaction, under a row lock**:

1. During an Action, `ChangeRecorder` collects `(resource_type, resource_id, root_type, root_id, operation, version)` in memory.
2. As the Action's last step, still inside the transaction: `SELECT last_seq FROM sync_sequence WHERE id = 1 FOR UPDATE`, assign `last_seq + 1 … last_seq + n`, update the counter, insert the `change_log` rows, set `last_change_seq` on the changed rows.
3. Commit releases the lock. Because the next writer waits on that lock, **seq order equals commit order**.

The lock is held only for the last few milliseconds of each write. A concurrency test (Section 12) must prove that pulls never miss a committed change.

### 8.3 Initial download (snapshot)

1. `POST /sync/snapshot` — the server reads `last_seq` **first**, stores it as the snapshot's `cursor_seq`, and returns the list of resource types with row counts.
2. `GET /sync/snapshot/{snapshot_id}/{resource_type}?after_id=&limit=1000` — the client downloads each type in this order, keyset-paginated by `id`: reference tables → tournaments, grounds, umpires, referees, scorers → players → player\_bowling\_types → teams → team\_players → matches → match\_squads → innings → batting\_entries → batting\_milestones → bowling\_entries → fall\_of\_wickets → innings\_milestones → innings\_overs → the user's own sync\_conflicts.
3. `POST /sync/snapshot/{snapshot_id}/complete` — sets the device cursor to `cursor_seq`.
4. The client immediately pulls from `cursor_seq`. Anything that changed during the download arrives again and overwrites by `version`.

An interrupted snapshot resumes from the last `after_id`. A snapshot expires after 24 hours and must be restarted.

### 8.4 Pull

`GET /sync/pull?cursor=N&limit=500`

1. Scan `change_log` rows with `seq > N` and (`audience_user_id IS NULL` or `= user`), in `seq` order.
2. Keep a row if it is targeted at this user, or if its `(root_type, root_id)` is in the user's `visibility_index` (Super Admin: always). Index rows of soft-deleted records stay until pruning, so deletes still reach devices that saw the record.
3. **De-duplicate per resource**: keep the **earliest position** but the **latest state**. Parents created before their children therefore stay ahead of them in the page.
4. Load the current state of each kept resource in one query per type and serialize it with the same API Resource used by REST.
5. Return `next_cursor` = the seq of the last row **scanned** (not just returned), so filtered-out rows are not scanned again.

```json
{
  "success": true,
  "data": {
    "changes": [
      {"seq": 1042, "type": "players", "id": "0193…", "op": "upsert", "version": 4, "record": {"…": "…"}},
      {"seq": 1043, "type": "team_players", "id": "0193…", "op": "delete", "version": 2},
      {"seq": 1050, "type": "matches", "id": "0193…", "op": "revoke"},
      {"seq": 1051, "type": "players", "id": "0193…", "op": "stub", "record": {"id": "0193…", "display_name": "Abhishek Kumar -2", "is_stub": true}}
    ],
    "next_cursor": 1051,
    "has_more": false,
    "server_seq": 1051
  },
  "meta": {"server_time": "2026-12-10T09:00:00Z", "offline_grant": "…"}
}
```

| `op` | Meaning for the client |
| --- | --- |
| `upsert` | Insert or replace the row if `version` is newer than the local one |
| `delete` | Soft-deleted or removed on the server: delete locally |
| `revoke` | The user lost access: delete the row and its aggregate children; move any pending outbox items for it to "access removed" |
| `stub` | Keep only `id` and `display_name`; read-only |

If `N` is older than the oldest retained `change_log` row, the server returns **410 `CURSOR_EXPIRED`**. The client must push its outbox, then run a new snapshot.

### 8.5 Push

`POST /sync/push`

```json
{
  "batch_id": "0193…",
  "schema_version": 1,
  "mutations": [
    {
      "mutation_id": "0193…",
      "type": "batting_entries",
      "id": "0193…",
      "op": "update",
      "base_version": 3,
      "fields": {"runs": 47, "balls": 39, "fours": 6},
      "client_changed_at": "2026-12-08T14:31:07Z"
    }
  ]
}
```

- `create` sends every field; `update` sends **only changed fields**; `delete` sends no fields. `base_version` is the version the client last saw (null for create).
- Limits: 200 mutations and 2 MB per batch; gzip request bodies accepted.

Server processing, in order:

1. If `batch_id` already completed, return its stored results.
2. For each mutation, in the order sent:
   1. If `mutation_id` already exists in `sync_mutations`, return its stored result with `duplicate: true`.
   2. Find the handler for `type`. Validate `fields` with the **same rule classes** the REST FormRequest uses.
   3. Check access (Section 4) and the conflict rules (8.6).
   4. Apply through the Action, in **its own transaction**. Insert the `sync_mutations` row **in that same transaction**, so a mutation is either applied and recorded, or neither.
   5. If a referenced parent does not exist yet (for example its create failed earlier in the batch), return `deferred` with `DEPENDENCY_MISSING`. The client keeps it and retries next cycle.
3. Respond with one result per mutation:

| `status` | Meaning | Client action |
| --- | --- | --- |
| `applied` | Written as sent | Mark synced; store returned `version` |
| `merged` | Written, but some fields lost to a newer server value | Replace local row with returned `record` |
| `conflict_queued` | Not written; waiting for Super Admin review | Keep local edit flagged "awaiting review"; outcome arrives by pull |
| `rejected` | Invalid or not allowed (`errors` explain) | Show the user; drop or let them fix |
| `deferred` | Parent missing | Retry next cycle |

If the response is lost, the client resends the **same** `batch_id` and `mutation_id`s and receives the same results.

### 8.6 Conflict rules

**Players, teams, rosters and masters — field-level last write wins (D6).**

- These tables carry `field_clock JSON`: for each field, the version and server time of its last change.
- `base_version` equals the current version → apply.
- Otherwise, for each incoming field: if the field has not changed since `base_version`, apply it. If it has, the later `client_changed_at` wins. Client times are clamped to no later than server time; a tie keeps the server value. Each lost value is stored as an `auto_resolved` `sync_conflicts` row, and the result is `merged`.
- Update on a deleted record → `rejected`, `RECORD_DELETED`.
- Delete when the record changed after `base_version` → not deleted; `rejected`, `STALE_DELETE`, with the current record.
- Business-rule violations (21st player, third bowling type) are never merged → `rejected`.

**Matches and everything inside them — lock + review (D7).**

| Situation | Result |
| --- | --- |
| Pushing device holds the match lock, match not finalized, `base_version` current | `applied` + match revision |
| Lock holder, but `base_version` is stale (the row changed by an accepted review or a Super Admin edit) | `conflict_queued`, kind `stale_base` |
| Another device, or nobody holds the lock | `conflict_queued`, kind `match_locked` |
| Match is finalized | `conflict_queued`, kind `match_finalized` |
| User cannot edit the match | `rejected`, `FORBIDDEN` |

- The device that **creates** a match holds its lock. The lock moves only when the holder releases it, when an unlocked match is acquired online, or when the Super Admin transfers it (Section 10.13).
- A queued conflict changes nothing in the match. The Super Admin reviews it side by side and chooses **accept** (apply incoming fields on top of the current state), **reject**, or **merge** (apply an edited version).
- When accepted or merged, the revision records the **submitter** as `user_id` and the Super Admin as `approved_by` (D8).
- Each user receives their own `sync_conflicts` rows by pull, so the desktop can show "awaiting review / accepted / rejected".

### 8.7 Pruning and device health

- `POST /sync/ack {cursor}` records `last_acked_seq` after the client commits a pull.
- `PruneChangeLog` deletes `change_log` rows older than `sync.tombstone_retention_days` (180), then hard-deletes soft-deleted records past retention and their index rows. Devices whose cursor is older receive 410 and re-snapshot.
- `sync_mutations` and `sync_batches` are kept 180 days for idempotency, then pruned.
- `GET /sync/status` returns server seq, the device's cursor and lag, pending conflicts for the user, oldest retained seq, server time and a fresh offline grant.

### 8.8 Contract for the Go desktop client

These rules belong in the desktop app, but the backend's tests simulate them, so they are listed here.

- Generate every id as UUIDv7. Keep an **outbox** table of mutations in creation order; never change a mutation after its first send attempt.
- Always **push before pull**. Pull until `has_more` is false.
- Apply each pull page in **one SQLite transaction** with `PRAGMA defer_foreign_keys = ON`, saving the cursor in that same transaction. Then call ack.
- On 426, block sync and prompt for an app update. On 410, push, then snapshot. On 401 `SESSION_REVOKED` with `wipe: true`, delete the local database and keychain entries.
- Send headers `X-App-Version`, `X-Sync-Schema`, `X-Device-Id` and `Accept-Encoding: gzip` on every call.

## 9. Scorecard rules and calculations

The server stores only what a scorer writes on the card. It computes every total and rate itself and checks that the card adds up. Two kinds of check exist. **Hard errors** reject a write at any time. **Consistency checks** are warnings while the match is being scored, and must all pass before the match can be finalized.

### 9.1 Overs

- Overs are stored as an integer count of **legal balls** (`legal_balls`, `at_balls`). Never store overs as a decimal.
- The API accepts and returns overs notation as a string `"O.B"` where B is 0–5, matching `^\d{1,3}(\.[0-5])?$`. `"12.3"` = 75 balls. `"12.6"` is invalid.
- Responses include both forms: `"overs": "12.3", "legal_balls": 75`.
- Implement as a `Support\Overs` value object with `fromNotation()`, `fromBalls()`, `toNotation()`, `asDecimalOvers()` (balls ÷ 6, used only for rates). Cover it with unit tests, including 0, 0.5, 1.0 and 999.5.

### 9.2 Dismissal types (seed data)

| Code | Label shown | Out? | Counts as wicket | Credited to bowler | Bowler | Fielder |
| --- | --- | --- | --- | --- | --- | --- |
| BOWLED | Bowled | yes | yes | yes | required | forbidden |
| CAUGHT | Caught | yes | yes | yes | required | required (may equal bowler: caught and bowled) |
| STUMPED | Stump | yes | yes | yes | required | required, must be the innings wicketkeeper |
| RUN\_OUT | Run Out | yes | yes | no | forbidden | optional |
| LBW | LBW | yes | yes | yes | required | forbidden |
| HIT\_BALL\_TWICE | Hit the Ball Twice | yes | yes | no | forbidden | forbidden |
| HIT\_WICKET | Hit Wicket | yes | yes | yes | required | forbidden |
| OTF | OTF (Obstructing the Field) | yes | yes | no | forbidden | forbidden |
| TIMED\_OUT | Timed Out | yes | yes | no | forbidden | forbidden |
| RETIRED\_OUT | Retired Out | yes | yes | no | forbidden | forbidden |
| RETIRED\_NOT\_OUT | Retired Not Out | no | no | no | forbidden | forbidden |
| NOT\_OUT | Not Out | no | no | no | forbidden | forbidden |

A batting row with no dismissal type means "did not bat".

### 9.3 Bowling types (seed data)

| Code | Label | Family |
| --- | --- | --- |
| RAF | Right Arm Fast | fast |
| RAM | Right Arm Medium Pace | fast |
| LAF | Left Arm Fast | fast |
| LAM | Left Arm Medium Pace | fast |
| RAOB | Right Arm Off Break | spin |
| RALB | Right Arm Leg Break | spin |
| LAC | Left Arm Chinaman | spin |
| LAO | Left Arm Orthodox | spin |

Player types are BATTER (batting style required, bowling types not allowed) and BOWLER (one or two bowling types required, batting style optional). Batting styles are LHB and RHB. Competition categories are ZONE (zone required), INTER\_DISTRICT and INTER\_ZONAL. Result types are in 6.3.

### 9.4 Innings calculations (`ScorecardCalculator`)

Run after every write to an innings or its children, in the same transaction; store the results in the innings cache columns.

```text
runs_by_bat           = Σ batting_entries.runs
extras_total          = byes + leg_byes + wides + no_balls
grand_total           = runs_by_bat + extras_total + penalty_runs
computed_wickets      = count(batting entries whose dismissal counts_as_wicket)
bowler_credited       = count(batting entries whose dismissal is credited_to_bowler)
other_dismissals      = computed_wickets − bowler_credited
bowling_extras_runs   = byes + leg_byes + penalty_runs                 -- "Bowling Extras & Other Dismissals" R (A7)
bowling_totals_runs   = Σ bowling_entries.runs_conceded + bowling_extras_runs
bowling_totals_wkts   = Σ bowling_entries.wickets + other_dismissals
bowling_totals_balls  = Σ bowling_entries.legal_balls
run_rate              = grand_total ÷ (balls ÷ 6), 2 decimals; null when balls = 0
runs_per_wicket       = grand_total ÷ computed_wickets, 2 decimals; null when 0 wickets
```

`balls` for run rate is the entered `innings.legal_balls`, or `bowling_totals_balls` when not entered. Run rate and runs per wicket are **never stored**; they are computed in the API Resource and in report queries.

### 9.5 Validation catalogue

**Hard errors (422, rejected at any time):**

- Types, ranges, `CHECK` and unique constraints from Section 6; batting position 1–20; maximum 20 squad players per team per match.
- `team_a_id ≠ team_b_id`; toss winner, innings batting team and match winner must be one of the two teams; innings bowling team is the other one.
- Batter must be in the batting team's match squad. Bowler and fielder must be in the bowling team's squad (or `fielder_name` for a substitute).
- Dismissal rules from 9.2: a bowler or fielder that is forbidden must be empty; a required one must be present; Stump's fielder must be that innings' wicketkeeper.
- `fours × 4 + sixes × 6 ≤ runs`. If balls is given, `balls ≥ fours + sixes`.
- Batter milestone: `milestone_runs ≤ runs`; its balls and minutes ≤ the batter's balls and minutes; later milestones take more balls than earlier ones.
- FOW `outgoing_batting_entry_id` must belong to the same innings and have a dismissal that counts as a wicket.
- Captain and wicketkeeper must be in the batting team's squad.
- Umpire 1 ≠ umpire 2.
- Result: `requires_winner` → winner required; otherwise winner and margin must be empty. `allows_margin` → margin and margin type required.

**Consistency checks (warnings while scoring; all must pass to finalize):**

| Code | Check |
| --- | --- |
| `BOWLING_RUNS_MISMATCH` | `bowling_totals_runs = grand_total` |
| `BOWLING_WICKETS_MISMATCH` | `bowling_totals_wkts = computed_wickets` |
| `WIDES_MISMATCH` | Σ bowler `wides` = innings `wides` |
| `NO_BALLS_MISMATCH` | Σ bowler `no_balls` = innings `no_balls` |
| `BALLS_MISMATCH` | entered `legal_balls` = `bowling_totals_balls` |
| `WICKETS_MISMATCH` | entered `wickets` = `computed_wickets` |
| `FOW_COUNT_MISMATCH` | number of FOW rows = `computed_wickets` |
| `FOW_ORDER` | FOW scores and balls never decrease as wicket number rises; last FOW score ≤ grand total |
| `OVERS_LIMIT` | innings balls ≤ `overs_per_innings × 6` |
| `DURATION_MISMATCH` | `duration_minutes` within 5 minutes of finish − start (allowing midnight wrap) |
| `TEAM_MILESTONE_ORDER` | team milestones ≤ grand total, balls and minutes increasing |
| `RESULT_MISSING` | a result is entered before finalizing |

`GET /matches/{id}/validation` returns every finding as `{code, severity, innings_id, path, message}`. Finalizing with warnings is refused (422 `MATCH_NOT_CONSISTENT`). The Super Admin may finalize anyway with `override_reason`, which is audited.

### 9.6 Players with identical names

1. Normalize the name: trim, collapse inner spaces. Store it in `players.name` unchanged otherwise.
2. `dedupe_key = sha256(lower(name) | district_id | (zone_id ?? 'none') | player_type_id | age)`. The literal `'none'` makes NULL zones compare equal.
3. Inside the create transaction, allocate the sequence atomically:

```sql
INSERT INTO player_name_counters (dedupe_key, last_seq, updated_at)
VALUES (?, LAST_INSERT_ID(1), NOW(6))
ON DUPLICATE KEY UPDATE last_seq = LAST_INSERT_ID(last_seq + 1), updated_at = NOW(6);
SELECT LAST_INSERT_ID();   -- this connection's new name_seq
```

4. `display_name` = `name` when seq is 1, otherwise `"{name} -{seq}"`, e.g. "Abhishek Kumar -2".
5. The counter row stays locked until commit, so simultaneous registrations get 1, 2, 3 with no gaps or repeats. `UNIQUE (dedupe_key, name_seq)` is the last line of defence.
6. Sequence numbers are never reused, even after a delete.
7. If an update changes any key attribute, allocate a new seq under the new key and rebuild `display_name`. Audit the rename.
8. A player created offline shows the plain name locally; the push result returns the real `display_name`.

### 9.7 Team roster limit (20)

1. `AddPlayersToTeam` locks the team: `SELECT … FROM teams WHERE id = ? FOR UPDATE`.
2. Count current roster rows. If count + new players > 20 → 422 `TEAM_FULL` and add none (all or nothing).
3. Give each new player the lowest free `slot` from 1–20.
4. `UNIQUE (team_id, slot)` with `CHECK (slot BETWEEN 1 AND 20)` makes a 21st row impossible even if application code is wrong.
5. The same player may be on several teams. A `PlayerTeamRule` hook exists for future limits (for example one team per tournament).
6. Match squads follow the same pattern per `(match, team)`. Squad players must be on that team's roster unless `scorecard.squad_requires_roster` is false.

### 9.8 Match lifecycle

| Status | Entered when | Who can change the match |
| --- | --- | --- |
| `draft` | created | lock-holding device of an editor |
| `in_progress` | first innings gets a start time or a batting row | lock-holding device of an editor |
| `completed` | a result is saved | lock-holding device of an editor |
| `finalized` | `POST /matches/{id}/finalize` passes every check | nobody directly; edits go to the review queue; the Super Admin may reopen to `completed` with a reason |

Finalizing releases the device lock. Every status change writes a match revision.

### 9.9 Reporting formulas

- Batting average = runs ÷ dismissals (entries whose dismissal counts as a wicket); null when 0.
- Strike rate = runs × 100 ÷ balls.
- Bowling average = runs conceded ÷ wickets. Economy = runs conceded ÷ (balls ÷ 6). Bowling strike rate = balls ÷ wickets.
- Best bowling = most wickets, then fewest runs, in one innings.
- Only matches with status `completed` or `finalized` count toward statistics.

## 10. API conventions and endpoint inventory

There are about 170 endpoints in 24 modules, all under `/api/v1`, all JSON, all sharing one response envelope. Section 10.1 gives the rules every endpoint follows, so each table row below lists only what is specific to it. The agent writes the **full per-endpoint documentation** (method, URL, auth, authorization, parameters, body, validation, response, errors, pagination, sync behaviour) into `docs/api.md` as part of the subtask that builds the endpoint. Scramble generates the OpenAPI file from the FormRequests and Resources.

### 10.1 Rules every endpoint follows

**Format.** Request and response bodies use snake\_case. Ids are UUID strings. Dates are `YYYY-MM-DD`, times `HH:MM` (24-hour), timestamps ISO 8601 UTC with `Z`. Overs are strings in `"O.B"` notation.

**Envelope.**

```json
{ "success": true,  "data": { }, "meta": { "request_id": "…", "next_cursor": "…", "has_more": true } }
{ "success": false, "error": { "code": "VALIDATION_FAILED", "message": "The given data was invalid.", "details": { "age": ["The age must be between 5 and 80."] } }, "meta": { "request_id": "…" } }
```

**Status codes and error codes.**

| HTTP | `error.code` values |
| --- | --- |
| 200 / 201 | Success (201 for creates). 202 for queued work and edits submitted for review. 204 for logout and deletes |
| 400 | `MALFORMED_REQUEST` |
| 401 | `UNAUTHENTICATED`, `INVALID_CREDENTIALS`, `SESSION_REVOKED` (with `wipe` flag), `REFRESH_REUSED`, `INVALID_2FA_CODE` |
| 403 | `FORBIDDEN`, `ACCOUNT_DISABLED`, `PASSWORD_CHANGE_REQUIRED` |
| 404 | `NOT_FOUND` — also returned for records that exist but are not visible, so existence never leaks |
| 409 | `VERSION_CONFLICT` (returns current record), `ID_CONFLICT`, `RESOURCE_IN_USE`, `MATCH_LOCKED` (returns lock holder), `MATCH_FINALIZED`, `DEVICE_LIMIT_REACHED` |
| 410 | `CURSOR_EXPIRED`, `CHALLENGE_EXPIRED`, `SNAPSHOT_EXPIRED` |
| 422 | `VALIDATION_FAILED`, `TEAM_FULL`, `SQUAD_FULL`, `TOO_MANY_BOWLING_TYPES`, `MATCH_NOT_CONSISTENT`, `DISMISSAL_RULE`, `NOT_IN_SQUAD` |
| 426 | `CLIENT_UPGRADE_REQUIRED` |
| 429 | `RATE_LIMITED` (with `Retry-After`) |
| 503 | `FEATURE_DISABLED` |

Keep the codes in one `ErrorCode` PHP enum. The exception handler renders every error in the envelope; no stack traces outside `local`.

**Headers.** Every authenticated call sends `Authorization: Bearer`, `X-Device-Id`, `X-App-Version`, `X-Sync-Schema`. The device id must match the token's device, otherwise 401.

**Creates are idempotent.** The client sends the new record's `id` (UUIDv7). Repeating a create with the same id and same content returns 200 with the existing record; different content returns 409 `ID_CONFLICT`.

**Updates are version-checked.** `PATCH`, `PUT` and `DELETE` require `If-Match: <version>`. A mismatch returns 409 `VERSION_CONFLICT` with the current record. REST never merges silently; only sync push merges (Section 8.6).

**Match locks over REST.** REST writes to a match count as coming from the calling device. A non-holder gets 409 `MATCH_LOCKED`. Adding `?submit_for_review=1` turns the same write into a review-queue item and returns 202 with `conflict_id`.

**Lists.** Cursor pagination: `?limit=` (default 50, max 200) and `?cursor=`; `meta.next_cursor` and `meta.has_more` in the response. Filters use `?filter[field]=value`; search uses `?q=`; sort uses `?sort=-match_date,name` from a whitelist; related data uses `?include=` from a whitelist. Lists, shows and reports only ever return visible records.

**Record shape.** Every resource includes `id`, `version`, `created_at`, `updated_at`, `deleted_at`, `owner_user_id` (scoped roots) and `_access: {"level": "view|edit", "is_stub": false, "reason": "owner|grant|dependency"}`. Sync uses the exact same resource classes.

**Sync behaviour.** Every successful write, by any endpoint, adds `change_log` rows and therefore reaches other devices on their next pull. Rows below therefore omit sync notes unless the endpoint is special.

**Rate limits.** Login, 2FA and password endpoints: 5 per 15 minutes per identifier + IP. General API: 120 per minute per user. Push: 30 per minute per device. Pull and snapshot: 120 per minute per device.

### 10.2 Standard CRUD contract

Used by tournaments, grounds, umpires, referees, scorers, players and teams. Each module's table only adds what differs.

| Method | Path | Who | Returns |
| --- | --- | --- | --- |
| GET | `/{resource}` | any active user; only visible rows | paged list |
| POST | `/{resource}` | any active user; caller becomes owner | 201 record |
| GET | `/{resource}/{id}` | `can_view` | record |
| PATCH | `/{resource}/{id}` | `can_edit`; `If-Match` | record |
| DELETE | `/{resource}/{id}` | owner or Super Admin; `If-Match` | 204; 409 `RESOURCE_IN_USE` if a live match references it |
| GET | `/{resource}/{id}/history` | owner or Super Admin | audit entries, paged |

### 10.3 Authentication (module 1)

| Method | Path | Who | Input (key validation) | Returns |
| --- | --- | --- | --- | --- |
| POST | `/auth/login` | public | `identifier` required; `password` required; `device.device_uuid` uuid; `device.name` ≤100; `device.platform` in windows, macos, linux; `device.app_version`; `device.public_key` base64 of 32 bytes | tokens, offline grant, user, device — or `two_factor_required` + `challenge_token` |
| POST | `/auth/2fa/challenge` | public | `challenge_token`; exactly one of `code` (6 digits) or `recovery_code` | tokens, offline grant |
| POST | `/auth/refresh` | refresh token | `refresh_token`, `request_id` uuid, `device_uuid` | new tokens, offline grant |
| POST | `/auth/logout` | bearer | — | 204; revokes this session |
| POST | `/auth/logout-all` | bearer | `password` | 204; revokes every session of the user |
| GET | `/auth/me` | bearer | — | user, roles, permissions, 2FA status, current device |
| POST | `/auth/password/change` | bearer | `current_password`; `new_password` min 8, letters + digits, confirmed, different | fresh tokens; other sessions revoked |
| POST | `/auth/password/forgot` | public | `phone` | 202, or 503 `FEATURE_DISABLED` until SMS is configured |
| POST | `/auth/password/reset` | public | `phone`, `otp`, `new_password` | 200, or 503 `FEATURE_DISABLED` |
| GET | `/auth/keys` | public | — | offline-grant public keys with `kid` |
| GET | `/health` | public | — | status, database reachability, app version |

Example login response:

```json
{
  "success": true,
  "data": {
    "access_token": "1|q8…",
    "access_expires_at": "2026-12-10T10:00:00Z",
    "refresh_token": "rt_Vf3…",
    "refresh_expires_at": "2027-03-10T09:00:00Z",
    "offline_grant": "eyJraWQiOi….MEUCIQ…",
    "user": {"id": "0193…", "name": "Ravi Shukla", "username": "ravi", "phone": "9876543210", "roles": ["user"], "two_factor_enabled": false, "must_change_password": false},
    "device": {"id": "0193…", "name": "Scorer laptop", "platform": "windows"}
  },
  "meta": {"request_id": "…"}
}
```

### 10.4 Users (module 2, Super Admin)

| Method | Path | Input | Returns |
| --- | --- | --- | --- |
| GET | `/admin/users` | `q`, `filter[is_active]`, `filter[role]` | paged users |
| POST | `/admin/users` | `phone` 10 digits unique; `username` unique; `name`; `role` in super\_admin, user; temporary `password` | 201 user; `must_change_password = true` |
| GET | `/admin/users/{id}` | — | user + devices + grant count |
| PATCH | `/admin/users/{id}` | `name`, `phone`, `username`, `role` | user |
| POST | `/admin/users/{id}/activate` | — | user |
| POST | `/admin/users/{id}/deactivate` | `reason`, `wipe_devices` bool | user; all sessions revoked |
| POST | `/admin/users/{id}/password/reset` | — | temporary password shown once; sessions revoked |
| POST | `/admin/ownership/transfer` | `from_user_id`, `to_user_id`, optional `resource_type` + `resource_ids[]` | 202; visibility rebuilt for both |
| GET | `/admin/roles` | — | roles with permissions |

### 10.5 Devices and sessions (module 3)

| Method | Path | Who | Input | Returns |
| --- | --- | --- | --- | --- |
| GET | `/devices` | self | — | own devices with `last_seen_at`, `is_current` |
| PATCH | `/devices/{id}` | self | `name` | device |
| PUT | `/devices/current` | self | `app_version`, `os_version` | device |
| DELETE | `/devices/{id}` | self | `wipe` bool | 204; session revoked |
| POST | `/devices/wipe-confirm` | refresh token | `refresh_token`, `device_uuid` | 204; sets `wipe_confirmed_at` |
| GET | `/admin/users/{id}/devices` | Super Admin | — | devices + sync lag |
| DELETE | `/admin/devices/{id}` | Super Admin | `wipe` bool, `reason` | 204 |
| POST | `/admin/users/{id}/sessions/revoke-all` | Super Admin | `wipe` bool | 204 |

### 10.6 Two-factor authentication (module 4)

| Method | Path | Who | Input | Returns |
| --- | --- | --- | --- | --- |
| GET | `/auth/2fa` | self | — | `enabled`, `confirmed_at`, `secret_version`, unused recovery code count |
| POST | `/auth/2fa/setup` | self | `password` | `otpauth_uri`, `qr_svg`, `secret` (manual entry) |
| POST | `/auth/2fa/confirm` | self | `code` | 10 `recovery_codes`, shown once |
| POST | `/auth/2fa/disable` | self | `password`, `code` | 204 |
| POST | `/auth/2fa/recovery-codes` | self | `password`, `code` | 10 new codes; old ones invalid |
| POST | `/auth/2fa/offline-secret` | self, registered device | `code` | `sealed_secret`, `secret_version`, `algorithm` SHA1, `digits` 6, `period` 30 |
| POST | `/admin/users/{id}/2fa/reset` | Super Admin | `reason` | 204; version incremented |

### 10.7 Access control (part of module 2, Super Admin)

| Method | Path | Input | Returns |
| --- | --- | --- | --- |
| GET | `/admin/access-grants` | `filter[user_id]`, `filter[scope_type]`, `filter[active]` | paged grants |
| POST | `/admin/access-grants` | `user_id`; `scope_type`; `tournament_id` / `zone_id` / `resource_type` + `resource_id` matching the scope; `access_level`; optional `expires_at` (future), `note` | 201 grant; 202 when the rebuild is queued |
| DELETE | `/admin/access-grants/{id}` | — | 204; revoked, rebuild |
| GET | `/admin/visibility-blocks` | `filter[user_id]`, `filter[active]` | paged hides |
| POST | `/admin/visibility-blocks` | `user_id`, `resource_type`, `resource_id`, `reason`, `cascade` bool | 201 |
| DELETE | `/admin/visibility-blocks/{id}` | — | 204; lifted |
| GET | `/admin/users/{id}/effective-access` | `resource_type`, `resource_id` | `visible`, `access_level`, `reason`, `blocked_by` |
| POST | `/admin/visibility/rebuild` | optional `user_id` | 202 |

### 10.8 Reference data: districts, zones, categories and types (modules 8 and 14)

| Method | Path | Who | Notes |
| --- | --- | --- | --- |
| GET | `/reference` | any user | every reference list in one response, active and inactive, with versions |
| GET | `/zones`, `/districts`, `/competition-categories`, `/player-types`, `/batting-styles`, `/bowling-types`, `/dismissal-types`, `/result-types` | any user | `filter[is_active]`; districts also `filter[zone_id]` |
| POST | `/admin/reference/{type}` | Super Admin | `code` unique upper-snake, `name` unique, type-specific flags |
| PATCH | `/admin/reference/{type}/{id}` | Super Admin | name, flags, `sort_order`; `code` is immutable |
| POST | `/admin/reference/{type}/{id}/deactivate` and `/activate` | Super Admin | never deleted |

### 10.9 Players (module 5)

Standard CRUD (10.2) on `/players`, plus:

| Method | Path | Input (key validation) | Returns |
| --- | --- | --- | --- |
| GET | `/players` | `q` (matches name or display name); `filter[district_id]`, `[zone_id]`, `[player_type_id]`, `[batting_style_id]`, `[bowling_type_id]`, `[team_id]` | paged players |
| POST | `/players` | `id` uuid; `name` 2–120; `district_id` active; `zone_id` nullable active; `player_type_id`; `batting_style_id` required when type requires it; `bowling_type_ids` 1–2 distinct, required for BOWLER, prohibited for BATTER; `age` 5–80; `date_of_birth` optional, before today | 201 player with `display_name`, `name_seq`, `bowling_types` |
| PUT | `/players/{id}/bowling-types` | `bowling_type_ids` 1–2 distinct; `If-Match` | player |
| GET | `/players/{id}/performance` | `filter[tournament_id]`, date range | see 10.15 |

### 10.10 Teams and rosters (modules 6 and 7)

Standard CRUD on `/teams` (`team_name` 2–150, `short_name` ≤20, `zone_id`, `district_id`), plus:

| Method | Path | Input | Returns |
| --- | --- | --- | --- |
| GET | `/teams/{id}/players` | — | roster with slot and captain / wicketkeeper flags |
| POST | `/teams/{id}/players` | `player_ids` 1–20 distinct, visible | updated roster; 422 `TEAM_FULL` adds nobody |
| PATCH | `/teams/{id}/players/{player_id}` | `is_default_captain`, `is_default_wicketkeeper` (one of each per team) | roster row |
| DELETE | `/teams/{id}/players/{player_id}` | — | 204 |

### 10.11 Tournaments, grounds, umpires, referees, scorers (modules 9–13)

Standard CRUD on `/tournaments`, `/grounds`, `/umpires`, `/referees`, `/scorers`. Tournaments take `name`, `season`, `competition_category_id` (active), `zone_id` (required when the category requires it), `start_date`, `end_date` ≥ start. The others take `name` 2–120. Extra endpoints: `GET /tournaments/{id}/matches` and `GET /tournaments/{id}/teams` (teams appearing in its matches).

### 10.12 Matches and results (modules 15 and 22)

| Method | Path | Input (key validation) | Returns |
| --- | --- | --- | --- |
| GET | `/matches` | `filter[tournament_id]`, `[zone_id]`, `[competition_category_id]`, `[team_id]`, `[status]`, `[date_from]`, `[date_to]`; `q` | paged match headers |
| POST | `/matches` | `id`; `tournament_id`; `team_a_id` ≠ `team_b_id`; `match_date`; optional `zone_id`, `match_number`, `overs_per_innings` 1–999, `match_time`, `ground_id`, `toss_winner_team_id` (one of the teams), `toss_decision`, officials | 201; calling device receives the lock |
| GET | `/matches/{id}` | `include=squads,innings.batting.milestones,innings.bowling,innings.fall_of_wickets,innings.milestones,innings.overs` | full scorecard with computed summaries |
| PATCH | `/matches/{id}` | header fields; lock rules | match |
| DELETE | `/matches/{id}` | owner or Super Admin; not finalized | 204 |
| PUT | `/matches/{id}/squads/{team_id}` | `player_ids` ≤20 distinct, on roster | squad |
| PUT | `/matches/{id}/officials` | `umpire_1_id` ≠ `umpire_2_id`, `referee_id`, `scorer_id` | match |
| GET / PUT | `/matches/{id}/result` | `result_type_id`; `winner_team_id`, `win_margin`, `win_margin_type` per result type; `result_text` ≤255; `player_of_match_id` in a squad | result |
| GET | `/matches/{id}/validation` | — | findings list (9.5) |
| POST | `/matches/{id}/finalize` | `override_reason` (Super Admin only) | match; 422 `MATCH_NOT_CONSISTENT` with findings |
| POST | `/admin/matches/{id}/reopen` | `reason` | match back to `completed` |
| POST | `/matches/{id}/lock` | — | lock acquired; 409 `MATCH_LOCKED` with holder |
| DELETE | `/matches/{id}/lock` | holder only | 204 |
| POST | `/admin/matches/{id}/lock/transfer` | `device_id` or null | match |
| GET | `/matches/{id}/revisions` | `filter[entity_type]`, `filter[user_id]`, cursor | who changed what and when, with before / after |

### 10.13 Innings and scorecard sections (modules 16–21)

All of these obey the match lock and `?submit_for_review=1`. Each `PUT` replaces the whole section in one transaction: rows not listed are deleted, listed rows are created or updated by `id`. Every response includes the recomputed innings summary.

| Method | Path | Input (key validation) |
| --- | --- | --- |
| GET / POST | `/matches/{id}/innings` | `id`, `innings_number` 1–4 unique, `batting_team_id` (a match team), `started_at`, `captain_player_id`, `wicketkeeper_player_id` |
| GET / PATCH / DELETE | `/innings/{id}` | `started_at`, `finished_at`, `duration_minutes`, captain, wicketkeeper, `status`, `closure`, `comments` ≤2000, `overs` ("O.B"), `wickets` |
| GET / PUT | `/innings/{id}/batting` | `entries[]` ≤20: `id`, `batting_position` 1–20 unique, `player_id` unique, `dismissal_type_id`, `fielder_player_id` or `fielder_name`, `bowler_player_id`, `runs`, `minutes`, `balls`, `fours`, `sixes`, `milestones[]` (`milestone_runs` multiple of 50, `minutes`, `balls`) |
| PATCH / DELETE | `/batting-entries/{id}` | one row |
| GET / PUT | `/innings/{id}/bowling` | `entries[]`: `id`, `bowling_order`, `player_id` unique, `bowling_type_id`, `overs` ("O.B"), `maidens`, `runs_conceded`, `wickets`, `wides`, `no_balls` |
| PATCH / DELETE | `/bowling-entries/{id}` | one row |
| GET | `/innings/{id}/summary` | returns runs by bat, extras by kind, extra total, penalty, grand total, overs, wickets, run rate, runs per wicket, bowling extras row, bowling totals row, duration |
| PUT | `/innings/{id}/extras` | `byes`, `leg_byes`, `wides`, `no_balls`, `penalty_runs` 0–999 |
| GET / PUT | `/innings/{id}/fall-of-wickets` | `entries[]`: `id`, `wicket_number` ≥1 unique, `score`, `over` ("O.B"), `outgoing_batting_entry_id` |
| GET / PUT | `/innings/{id}/milestones` | `entries[]`: `milestone_runs` multiple of 50 unique, `minutes`, `balls` |
| GET / PUT | `/innings/{id}/overs` | `overs[]`: `over_number` ≥1 unique, `runs`, `wickets`, `bowler_player_id` (optional module, Q2) |

### 10.14 Conflict review

| Method | Path | Who | Input | Returns |
| --- | --- | --- | --- | --- |
| GET | `/sync/conflicts` | self | `filter[status]` | own submissions and their outcomes |
| GET | `/admin/sync/conflicts` | Super Admin | `filter[status]`, `[match_id]`, `[user_id]`, `[kind]` | paged queue, oldest first |
| GET | `/admin/sync/conflicts/{id}` | Super Admin | — | incoming fields, current record, field-by-field diff, submitter, device, times |
| POST | `/admin/sync/conflicts/{id}/accept` | Super Admin | `note` | applied; revision with submitter + `approved_by` |
| POST | `/admin/sync/conflicts/{id}/reject` | Super Admin | `note` required | rejected |
| POST | `/admin/sync/conflicts/{id}/merge` | Super Admin | `fields` (validated like the original write), `note` | applied |

### 10.15 Dashboard and reports (module 23)

All reports accept `filter[tournament_id]`, `[zone_id]`, `[competition_category_id]`, `[date_from]`, `[date_to]`, count only `completed` and `finalized` matches for statistics, and aggregate in SQL with `GROUP BY`. None loads full match records. Target: under 300 ms at 10,000 matches.

| Method | Path | Returns |
| --- | --- | --- |
| GET | `/dashboard/summary` | counts of teams, players, tournaments, matches by status |
| GET | `/reports/players/by-district` | `[{district_id, name, count}]` |
| GET | `/reports/players/by-zone` | same per zone, plus "no zone" |
| GET | `/reports/players/by-batting-style` | LHB / RHB / not set |
| GET | `/reports/players/by-bowling-type` | per bowling type (a player with two types counts in both) |
| GET | `/reports/tournaments` | tournaments with category, zone, match counts, date span |
| GET | `/reports/matches/by-tournament` | match counts per tournament and status |
| GET | `/reports/matches/by-zone-category` | match counts per zone × category |
| GET | `/reports/teams/{id}/players` | roster with each player's batting and bowling aggregates |
| GET | `/reports/matches/results` | paged results: teams, result, margin, player of the match |
| GET | `/reports/batting` | leaderboard: matches, innings, not outs, runs, high score, average, strike rate, 50s, 100s, 4s, 6s; `sort`, `min_innings` |
| GET | `/reports/bowling` | leaderboard: overs, maidens, runs, wickets, best, average, economy, strike rate; `sort`, `min_overs` |
| GET | `/reports/players/{id}/performance` | career totals and per-match rows for batting and bowling |
| GET | `/reports/innings` | paged innings summaries from the cached totals |
| GET | `/reports/innings/{id}/fall-of-wickets` | FOW rows with outgoing batter names |

### 10.16 Sync (module 24)

| Method | Path | Input | Returns |
| --- | --- | --- | --- |
| POST | `/sync/snapshot` | — | `snapshot_id`, `cursor_seq`, resource types with counts |
| GET | `/sync/snapshot/{id}/{resource_type}` | `after_id`, `limit` ≤1000 | rows, `next_after_id`, `has_more` |
| POST | `/sync/snapshot/{id}/complete` | — | device cursor set |
| GET | `/sync/pull` | `cursor`, `limit` ≤500 | Section 8.4 |
| POST | `/sync/push` | Section 8.5 | per-mutation results |
| POST | `/sync/ack` | `cursor` | 204 |
| GET | `/sync/status` | — | Section 8.7 |
| GET | `/sync/mutations/{mutation_id}` | — | stored result of one mutation |

## 11. Build plan: phases, tasks and subtasks

The build runs in 16 phases (P0–P15) and 119 subtasks. Each subtask has an ID (`P7.T2.S1` = phase 7, task 2, subtask 1), a "Done when" line (its acceptance criteria) and a "Verify" line: the exact checks to run before ticking it. Follow the loop in Section 0.3 for every row: **implement → verify → if anything fails, fix and verify again → tick only when everything passes.**

### 11.1 Phase order and dependencies

```mermaid
flowchart LR
    P0[P0 Foundations] --> P1[P1 Users and login]
    P1 --> P2[P2 Devices and offline grant]
    P2 --> P3[P3 Two-factor]
    P1 --> P4[P4 Access control core]
    P4 --> P5[P5 Reference data]
    P5 --> P6[P6 Masters]
    P5 --> P7[P7 Players]
    P7 --> P8[P8 Teams]
    P6 --> P9[P9 Matches]
    P8 --> P9
    P2 --> P9
    P9 --> P10[P10 Innings and scorecard sections]
    P10 --> P11[P11 Scorecard engine and finalize]
    P11 --> P12[P12 Sync endpoints]
    P3 --> P12
    P12 --> P13[P13 Conflict review]
    P11 --> P14[P14 Dashboard and reports]
    P13 --> P15[P15 Hardening and delivery]
    P14 --> P15
```

The change log and the Action pattern are built in P0, so every phase after it records sync changes from its first write. Each resource phase (P6–P10) registers that resource's visibility rules and its sync push handler as part of its own subtasks, so P12 only adds the endpoints that tie them together.

**Phase gate (end of every phase):** `migrate:fresh --seed` succeeds; the full test suite, Pint and Larastan pass; `upca:visibility:verify` reports zero differences (from P4 onward); every row of the phase is ticked with evidence in `CHECKLIST.md`. Fix anything that fails before starting the next phase.

### P0 · Foundations

*Depends on: nothing.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| P0.T1.S1 | Create Laravel 13 app on PHP 8.4; MySQL 8 connection; strict mode; `utf8mb4_0900_ai_ci`; UTC; separate `upca_test` database | App boots against MySQL; tests use `upca_test` | `php artisan about` shows mysql; `SELECT @@sql_mode` contains `STRICT_TRANS_TABLES`; `php artisan test` green |
| P0.T1.S2 | Install Sanctum, spatie/laravel-permission, spatie/laravel-query-builder, pragmarx/google2fa, bacon/bacon-qr-code, dedoc/scramble, Pest 3, Larastan, Pint; configure Larastan level 8 | All tools run clean on the empty app | `composer validate --strict`; `./vendor/bin/phpstan analyse`; `./vendor/bin/pint --test` |
| P0.T1.S3 | Create `docs/` files listed in Section 0.1, with every subtask of this section in `CHECKLIST.md` | Checklist matches this plan exactly | Count of `- [ ]` lines equals the number of subtask rows in Section 11 |
| P0.T1.S4 | `config/upca.php` with every key from Section 3.3 | Keys readable with defaults | Unit test asserts each key and default |
| P0.T2.S1 | `ApiResponse`, `ErrorCode` enum, exception handler rendering every error in the envelope | Validation, auth, authorization, not-found, throttle, domain and unexpected errors all match 10.1 | Feature test per error type against test-only routes; JSON structure asserted; no stack trace when `APP_DEBUG=false` |
| P0.T2.S2 | Middleware `ForceJsonResponse`, `EnsureClientCompatible`, request id in `meta` | Old `X-Sync-Schema` gets 426; any request gets JSON | Feature tests for 426 and for a request without `Accept` header |
| P0.T2.S3 | `/api/v1` route groups; named rate limiters `auth`, `api`, `sync-push`, `sync-pull` | Limiters match 10.1 | `php artisan route:list --path=api/v1`; test that the 6th call to a throttled test route returns 429 with `Retry-After` |
| P0.T2.S4 | List helper: cursor pagination, whitelisted filter, sort, include, `q` | Unknown filter or sort returns 422 | Unit tests for the helper; feature test on a test resource |
| P0.T3.S1 | `RequestContext` service: current user, device, source (`rest`, `sync`, `admin`), `client_changed_at` | Available to every Action | Unit test |
| P0.T3.S2 | Migration macros `syncable()` and `ownedScope()`; `Syncable` trait (UUIDv7, version +1 per save, created/updated by and device from context, soft deletes, `field_clock` for opted-in models) | Behaviour matches 6.1 | Unit tests on a test model: version increments by exactly 1; `field_clock` changes only for changed fields; creator fields filled |
| P0.T3.S3 | `sync_sequence`, `change_log`; `SequenceAllocator`; `ChangeRecorder` that buffers changes and flushes them as the last step of the transaction (Section 8.2) | Every committed write has change rows with contiguous, commit-ordered seqs | Unit test; command `upca:dev:concurrent-writes --workers=8 --writes=200` then assert seqs 1–1600 with no gaps and no duplicates |
| P0.T3.S4 | `audit_logs` + `AuditLogger`; model refuses update and delete | Audit rows are append-only | Test that update or delete of an audit row throws |
| P0.T3.S5 | Abstract `Action` base: transaction, access hook, change recording, audit hook | A failing Action leaves no row, change or audit behind | Test: an Action that throws after writing leaves all three tables unchanged |

### P1 · Users and login

*Depends on: P0.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| P1.T1.S1 | `users` migration, model, factory; spatie tables with UUID morph keys; roles and permissions seeder; `SuperAdminSeeder` from `.env` | Phone and username unique; Super Admin seeded with `must_change_password` | `migrate:fresh --seed`; DB-level duplicate insert fails; test asserts seeded admin |
| P1.T1.S2 | `Gate::before` for `super_admin`; permission names from 4.1 | Super Admin passes any ability, user does not | Policy unit tests |
| P1.T2.S1 | Identifier resolver and phone normaliser | `+91 98765 43210`, `09876543210` → `9876543210`; `Ravi` → `ravi` | Unit tests incl. invalid phones |
| P1.T2.S2 | `POST /auth/login` (no 2FA yet): Argon2id check, active check, device register or update, device limit, session, refresh token, Sanctum token linked to session, `last_login_at`, audit | Behaviour matches 5.1, 5.2, 5.5 | Tests: login by phone and by username; wrong password and unknown user give identical 401; inactive → 403; 6th device → 409 with list; second login on same device revokes first session |
| P1.T2.S3 | Login throttling | 6th failed attempt in 15 minutes → 429 | Feature test with `Retry-After` assertion |
| P1.T3.S1 | `EnsureDeviceActive` middleware | Revoked session, revoked device or inactive user → 401 or 403 with right code and `wipe` flag | Feature tests for each case |
| P1.T3.S2 | `POST /auth/refresh`: rotation, reuse detection, `request_id` replay window | Matches 5.2 | Tests: normal rotation; reuse of a rotated token revokes the session and audits; same `request_id` within 120 s returns the identical body; after 120 s it counts as reuse |
| P1.T3.S3 | Sliding 90-day and absolute 365-day expiry | Expired sessions rejected | `$this->travel(91)->days()` and 366-day tests |
| P1.T3.S4 | `logout`, `logout-all`, `me` | Matches 10.3 | Feature tests; token unusable after logout |
| P1.T4.S1 | Change password | Other sessions revoked, current kept, fresh tokens returned | Feature test with two devices |
| P1.T4.S2 | `must_change_password` guard | Only `me`, `change-password`, `logout` allowed | Feature test: other route → 403 `PASSWORD_CHANGE_REQUIRED` |
| P1.T4.S3 | Admin password reset; `PasswordResetChannel` interface + `NullChannel`; `forgot` and `reset` return 503 | Matches 5.6 | Feature tests |
| P1.T5.S1 | User management endpoints (10.4) except ownership transfer | Super Admin only; deactivation revokes sessions | Feature tests incl. user → 403 |

### P2 · Devices and offline grant

*Depends on: P1.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| P2.T1.S1 | Own-device endpoints: list, rename, update current, revoke (with wipe), wipe-confirm | Matches 10.5 | Feature tests; another user's device id returns 404 |
| P2.T1.S2 | Admin device endpoints and revoke-all | Matches 10.5 | Feature tests |
| P2.T1.S3 | Scheduled prune of expired sessions and used challenges | Old rows removed | Command test with time travel |
| P2.T2.S1 | `OfflineGrantSigner` (Ed25519 via sodium); `upca:keys:generate`; `kid` rotation; `GET /auth/keys` | Grant matches 5.3; old keys listed 60 days | Unit tests: sign and verify; one changed byte fails verification; expired kid not listed |
| P2.T2.S2 | Attach the grant to login, refresh, 2FA challenge and (later) sync responses | `offline_until` = now + 30 days | Feature tests decode and verify the grant |
| P2.T2.S3 | Go verification sample in `docs/client-samples/offline_grant_verify.go` plus a fixture grant | Desktop team can verify the same bytes | PHP test verifies the fixture; if Go is installed, `go test` on the sample passes |

### P3 · Two-factor authentication

*Depends on: P2.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| P3.T1.S1 | `user_two_factor`, `two_factor_recovery_codes`, `login_challenges` migrations; `TwoFactorService` (secret, URI, QR SVG, verify ±1 step, replay block) | Matches 5.7 | Unit tests at a frozen time: code valid at t and t+30 s, invalid at t+90 s; same step used twice rejected |
| P3.T1.S2 | Setup, confirm, disable, regenerate-recovery endpoints | Secret encrypted at rest; recovery codes hashed, shown once | Feature tests; raw DB read shows no plaintext secret or code |
| P3.T1.S3 | 2FA login challenge | Challenge expires in 5 minutes, single use, device-bound; recovery code works once | Feature tests for each |
| P3.T1.S4 | `POST /auth/2fa/offline-secret` with sealed box | Only the device's private key can open it; audited | Test generates a device key pair, opens the sealed secret with `sodium_crypto_box_seal_open`, compares |
| P3.T1.S5 | Admin 2FA reset; `totp_secret_version` in the grant | Version increments on disable and reset | Feature test checks grant before and after |

### P4 · Access control core

*Depends on: P1.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| P4.T1.S1 | `access_grants`, `visibility_blocks`, `visibility_index` migrations with the `CHECK` from 6.8 | Inconsistent grant rows impossible | Raw SQL insert of a zone grant without `zone_id` fails |
| P4.T1.S2 | `VisibilityService` rule engine with pluggable per-resource `CoverageProvider`s (owner, record grant, tournament grant, zone grant, dependencies, stub rule) | Implements 4.3–4.5 | Unit tests using fake providers for every branch of `can_view` and `can_edit` |
| P4.T1.S3 | `VisibilityIndexer::rebuildForUser` and `rebuildForRecord` with diff and targeted change rows | Adds give `upsert`, removals give `revoke`, stubs give `stub` | Unit tests on the emitted change rows |
| P4.T1.S4 | `VisibleTo` query scope and base Policy used by every resource | One place decides visibility | Unit test; later phases reuse it |
| P4.T2.S1 | Grant, revoke, hide (with cascade), lift Actions and endpoints (10.7); queued rebuild for tournament and zone scopes; grant-expiry scheduler | Matches 4.4 and 10.7 | Feature tests per endpoint; expired grant disappears after scheduler run |
| P4.T2.S2 | `effective-access` and `visibility/rebuild` endpoints | Explains why a user sees a record | Feature test asserts `reason` and `blocked_by` |
| P4.T2.S3 | `upca:visibility:verify {user?}` command | Recomputes from rules and diffs the index | Command returns exit code 0 on a consistent DB and non-zero after a manual corruption of one index row |

### P5 · Reference data

*Depends on: P4.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| P5.T1.S1 | Migrations and models for the 8 reference tables (6.3), with `field_clock` | Columns and uniques as specified | `migrate:fresh`; DB rejects duplicate `code` |
| P5.T1.S2 | `ReferenceDataSeeder` with deterministic UUIDv5 ids and the values in 9.2 and 9.3, plus zones and districts list placeholder (owner supplies the real list) | Seeding twice changes nothing; ids identical on every fresh DB | Test seeds twice and compares; test asserts the known UUID of `BOWLED` |
| P5.T1.S3 | `ActiveReference` validation rule | Inactive values rejected for new writes; existing records stay valid | Unit test |
| P5.T2.S1 | `GET /reference` and the per-type lists (10.8) | Any active user can read | Feature tests |
| P5.T2.S2 | Super Admin create, update, activate, deactivate; `code` immutable; no delete route | Matches 10.8 | Feature tests: user → 403; changing `code` → 422; deactivated value refused on a new player in P7 |
| P5.T2.S3 | Sync push handlers for reference types (Super Admin only) | Registered in the handler registry used by P12 | Unit test that the registry resolves each type |

### P6 · Masters: tournaments, grounds, umpires, referees, scorers

*Depends on: P5.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| P6.T1.S1 | Tournaments: migration, model, Actions, FormRequests, Resource, controller, Policy; zone required when the category requires it | Standard CRUD (10.2) works | Feature tests for each verb, validation failures and 409 on stale `If-Match` |
| P6.T1.S2 | Tournament `CoverageProvider`: owner, record grant, tournament grant, zone grant | Matches 4.3 | Tests: user B gets 404 on A's tournament; after a tournament grant B sees it; after a hide B gets 404 again; `upca:visibility:verify` = 0 |
| P6.T1.S3 | Tournament sync handler with field-level merge enabled | Registered | Unit test |
| P6.T2.S1 | Grounds, umpires, referees, scorers via one shared generator or base classes | Same contract as tournaments | One shared feature test dataset run against all four |
| P6.T2.S2 | Coverage providers and sync handlers for the four | Owner and record grants work; dependency rules added in P9 | Feature tests |
| P6.T3.S1 | `GET /{resource}/{id}/history` from audit logs | Owner and Super Admin only | Feature test |

### P7 · Players

*Depends on: P5.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| P7.T1.S1 | `players`, `player_name_counters`, `player_bowling_types` migrations with the uniques and `CHECK (slot IN (1,2))` | A third bowling type or a duplicate style cannot be stored | Raw SQL inserts of slot 3 and of a duplicate style both fail |
| P7.T1.S2 | `DisplayNameAllocator` (9.6) | Identical players get `X`, `X -2`, `X -3`; NULL zones count as equal; changing any key field changes the counter | Unit tests; **concurrency test**: 10 parallel processes create the same player → seqs 1–10 exactly once each |
| P7.T1.S3 | `CreatePlayer`, `UpdatePlayer`, `DeletePlayer` Actions with type rules (BATTER needs batting style and no bowling types; BOWLER needs 1–2 bowling types) | Matches 9.3 and 10.9 | Feature tests for each rule; delete then re-create does not reuse a seq |
| P7.T1.S4 | Endpoints, filters (`q`, district, zone, type, style, bowling type, team), `PUT /players/{id}/bowling-types` | Matches 10.9 | Feature tests incl. filter combinations |
| P7.T1.S5 | Player `CoverageProvider` (owner, record grant, zone grant; dependency hooks for P8 and P9) and sync handler | Matches 4.3 | Feature tests; verify command = 0 |

### P8 · Teams and rosters

*Depends on: P7.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| P8.T1.S1 | `teams` and `team_players` migrations with `UNIQUE (team_id, slot)` and `CHECK (slot BETWEEN 1 AND 20)` | The database alone refuses a 21st roster row | Raw SQL insert of slot 21 fails; duplicate slot fails; duplicate player fails |
| P8.T1.S2 | Team CRUD, Resource, Policy | Standard contract | Feature tests |
| P8.T2.S1 | `AddPlayersToTeam` with team row lock, all-or-nothing, lowest free slot; `RemovePlayerFromTeam`; default captain and wicketkeeper flags (one each) | Matches 9.7 | Tests: 20 players OK; 21st → 422 `TEAM_FULL` adds nobody; **concurrency test**: two parallel requests each adding 6 players to a 10-player team → exactly one succeeds, final roster = 16 |
| P8.T2.S2 | Same player on two teams allowed; `PlayerTeamRule` hook present | Matches 9.7 step 5 | Feature test |
| P8.T3.S1 | Team `CoverageProvider` (owner, record grant, zone grant); roster players become dependency-visible; sync handlers for teams and team\_players | Matches 4.3 | Tests: granted team shows its players read-only (`_access.reason = dependency`); edit on them → 403 |

### P9 · Matches, locks and revisions

*Depends on: P2, P6, P8.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| P9.T1.S1 | `matches`, `match_squads`, `match_revisions` migrations; MySQL triggers blocking UPDATE and DELETE on `match_revisions` | Revisions can never change | Raw `UPDATE match_revisions …` raises an error |
| P9.T1.S2 | `sync_conflicts` migration (needed now for review submissions) | As 6.9 | `migrate:fresh` |
| P9.T2.S1 | Create, update, delete match Actions with the hard rules from 9.5; zone defaults from tournament; creating device takes the lock | Matches 10.12 | Feature tests incl. same team twice → 422; toss winner not in match → 422 |
| P9.T2.S2 | `MatchRevisionRecorder`: every write anywhere in the match aggregate writes one revision with user, device, source, before, after, changed fields | Requirement D8 met | Test: change one field → one revision whose `changed_fields` = that field and before/after correct; revision `user_id` = caller |
| P9.T2.S3 | `MatchLockService`: acquire, release, admin transfer; REST lock enforcement; `?submit_for_review=1` creates a `sync_conflicts` row and returns 202 | Matches 8.6 and 10.12 | Tests: holder writes; non-holder → 409 with holder; review submission → 202 and nothing changes in the match |
| P9.T2.S4 | Squads endpoint (≤20 per team, roster rule, slot constraint) | Matches 9.7 step 6 | Tests: 21st → 422 `SQUAD_FULL`; non-roster player → 422 |
| P9.T2.S5 | Officials and result endpoints with result-type rules | Matches 9.5 result rules | Tests: TIE with winner → 422; WIN without margin → 422; same umpire twice → 422 |
| P9.T3.S1 | Match `CoverageProvider` (owner, record, tournament grant, zone grant) and dependency visibility for tournament, teams, squad players, ground, officials; stubs for hidden dependencies | Matches 4.3 and 4.4 | Tests: granted match shows its teams and players read-only; hidden player appears as a stub in that match; verify command = 0 |
| P9.T3.S2 | `RESOURCE_IN_USE` when deleting a master, team or player used by a live match | Matches 10.2 | Feature tests for each master type |
| P9.T3.S3 | `POST /admin/ownership/transfer` | Visibility rebuilt for both users | Feature test + verify command |
| P9.T3.S4 | `GET /matches/{id}/revisions` | Paged history with user names | Feature test |

### P10 · Innings and scorecard sections

*Depends on: P9.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| P10.T1.S1 | `Support\Overs` value object | Matches 9.1 | Unit tests: `"0"`, `"0.5"`, `"12.3"` = 75, `"999.5"`; `"12.6"` and `"1.7"` rejected |
| P10.T1.S2 | `innings` migration and Actions (create, update, delete); batting team must be a match team; bowling team derived; captain and wicketkeeper in the batting squad | Matches 6.7 and 9.5 | Feature tests incl. duplicate `innings_number` → 422 |
| P10.T2.S1 | `batting_entries` + `batting_milestones` migrations; `PUT /innings/{id}/batting` (atomic replace), row PATCH and DELETE | Up to 20 batters; all hard rules from 9.5 | Tests: 20 rows OK, 21 → 422; batter not in squad → 422 `NOT_IN_SQUAD`; Stump with a non-keeper → 422 `DISMISSAL_RULE`; caught and bowled OK; 4×4+6×6 > runs → 422; milestone beyond runs → 422 |
| P10.T2.S2 | `bowling_entries` migration and `PUT /innings/{id}/bowling` with overs notation | Matches 10.13 | Tests: `"4.2"` stored as 26 balls and returned as `"4.2"`; duplicate bowler → 422 |
| P10.T2.S3 | `PUT /innings/{id}/extras` | Byes, leg byes, wides, no balls, penalty stored separately | Feature test |
| P10.T2.S4 | `fall_of_wickets` migration and endpoint | Outgoing batter must be dismissed in the same innings; no fixed limit of 10 | Tests incl. 11th wicket allowed when 12+ batters |
| P10.T2.S5 | `innings_milestones` and optional `innings_overs` migrations and endpoints | Matches 10.13 | Feature tests |
| P10.T3.S1 | Every section writes revisions and change rows and obeys the lock and review submission | Requirement D7, D8 | One test per section: non-holder → 409; review → 202; holder → revision row exists |
| P10.T3.S2 | Sync push handlers for innings and every section type | Registered | Unit test that the registry resolves each type |

### P11 · Scorecard engine, validation and finalize

*Depends on: P10.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| P11.T1.S1 | Build fixture `tests/Fixtures/scorecards/t20_complete.json`: a full two-innings match whose numbers add up, with expected totals written by hand | Fixture reviewed against 9.4 | Fixture test loads it through the REST endpoints without errors |
| P11.T1.S2 | `ScorecardCalculator` writing the innings cache columns in the same transaction as every section write | Matches 9.4 | Fixture test: runs by bat, extras total, grand total, wickets, bowling extras row and totals row equal the hand-written values |
| P11.T1.S3 | `GET /innings/{id}/summary`; run rate and runs per wicket computed, not stored | Matches 10.13 | Tests incl. 0 balls → run rate null; 0 wickets → runs per wicket null |
| P11.T2.S1 | `ScorecardValidator` with every code in 9.5 | Hard errors reject writes; consistency codes reported as warnings | One test per code that triggers it and one that does not |
| P11.T2.S2 | `GET /matches/{id}/validation` | Returns all findings with paths | Feature test on a deliberately broken copy of the fixture |
| P11.T3.S1 | Status transitions (`draft` → `in_progress` → `completed`); `POST /finalize` (lock released; Super Admin override with audited reason); `POST /admin/matches/{id}/reopen` | Matches 9.8 | Tests: finalize with warnings → 422 `MATCH_NOT_CONSISTENT`; override by user → 403; by Super Admin → 200 + audit; any write after finalize → 409 `MATCH_FINALIZED` |
| P11.T3.S2 | `GET /matches/{id}` with every include and computed summaries | No N+1 queries | Test counts queries with `DB::listen` (≤ 15 for the fixture) |

### P12 · Sync endpoints

*Depends on: P3, P11.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| P12.T1.S1 | `device_sync_state`, `sync_snapshots`, `sync_batches`, `sync_mutations` migrations | As 6.9 | `migrate:fresh` |
| P12.T2.S1 | Snapshot start, page, complete (8.3) with visibility, type order, stubs and expiry | A device downloads exactly what its user may see | Tests: user A's snapshot excludes B's private rows; includes stubs; resumes from `after_id`; after 24 h → 410 `SNAPSHOT_EXPIRED` |
| P12.T3.S1 | `PullService` (8.4): audience filter, visibility filter, de-duplicate keeping earliest position and latest state, `next_cursor` = last scanned | Matches 8.4 | **The spec's example:** device at seq 8, server at 12 → pull returns exactly the visible changes 9–12 and nothing else; delete → `delete`; lost access → `revoke`; hidden dependency → `stub` |
| P12.T3.S2 | Cursor older than retention → 410 `CURSOR_EXPIRED` | Matches 8.4 | Feature test after running the prune job |
| P12.T4.S1 | Mutation handler registry completed for every syncable type; handlers call the same Actions and rule classes as REST | REST and push give identical results | Data-provider test: for each type, create/update/delete via push and via REST produce identical rows |
| P12.T4.S2 | `PushProcessor` (8.5): batch and mutation idempotency, one transaction per mutation (recording `sync_mutations` inside it), `deferred` for missing parents | Matches 8.5 | Tests: same batch sent twice → identical results, one row; exception injected after mutation 3 → retry applies 4–N, no duplicates; child before parent → `deferred`, succeeds next cycle |
| P12.T4.S3 | `FieldMerger` for non-match types using `field_clock` | Matches 8.6 | Tests: two devices change different fields → both kept (`merged`); same field → later client time wins, loser stored as `auto_resolved`; client time in the future is clamped |
| P12.T4.S4 | Match lock rules in push | Each row of the 8.6 table | One test per row: `applied`, `stale_base`, `match_locked`, `match_finalized`, `FORBIDDEN` |
| P12.T4.S5 | Delete and update edge cases | `RECORD_DELETED`, `STALE_DELETE` | Feature tests |
| P12.T5.S1 | `ack`, `status`, `GET /sync/mutations/{id}`; offline grant in sync `meta` | Matches 8.7 and 10.16 | Feature tests |
| P12.T5.S2 | `PruneChangeLog` and mutation pruning | Matches 8.7 | Command test with time travel |
| P12.T6.S1 | **Offline simulation harness** `tests/Support/FakeDesktopClient.php`: keeps a local SQLite mirror and outbox, follows the client contract in 8.8 | Two or more fake clients can go offline, edit, reconnect and sync | Scenario test: two clients edit the same player offline for "3 days" (time travel), sync in both orders → both mirrors equal the server; no update lost without a conflict record |
| P12.T6.S2 | Interrupted-sync scenarios | No loss, no duplicates | Tests: response dropped after push → resend gives same results; pull page applied but ack lost → next pull from the same cursor is harmless; refresh response dropped → replay window keeps the session |
| P12.T6.S3 | **Pull-under-load test**: run `upca:dev:concurrent-writes` while a loop pulls | Nothing is ever skipped | Union of seqs seen by the puller equals every committed seq |

### P13 · Conflict review

*Depends on: P12.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| P13.T1.S1 | Admin queue endpoints and field-by-field diff (10.14) | Queue lists pending items oldest first | Feature tests |
| P13.T1.S2 | Accept, reject, merge Actions; revisions record the submitter as `user_id` and the Super Admin as `approved_by` | Requirement D7, D8 | Tests per action; revision columns asserted |
| P13.T1.S3 | Users receive their own `sync_conflicts` rows by pull; `GET /sync/conflicts` | Desktop can show outcomes | Scenario test with `FakeDesktopClient` |

### P14 · Dashboard and reports

*Depends on: P11 (and P4 for scoping).*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| P14.T1.S1 | `DemoDataSeeder` with a small hand-checked dataset and a `--large` option (10,000 matches) | Both modes seed cleanly | `php artisan db:seed --class=DemoDataSeeder`; `--large` finishes |
| P14.T1.S2 | Query objects for every report in 10.15, joined to `visibility_index` (Super Admin unjoined) | Numbers match hand calculations | Tests on the small dataset with expected numbers written in the test |
| P14.T1.S3 | Report endpoints and filters | Matches 10.15 | Feature tests incl. a user seeing only their own data |
| P14.T2.S1 | Performance | Every report under 300 ms on the large dataset | Timing test (skipped in CI by default, run manually); `EXPLAIN` shows index use on `batting_entries`, `bowling_entries`, `matches` |

### P15 · Hardening and delivery

*Depends on: P13, P14.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| P15.T1.S1 | Security pass: `$fillable` on every model; no string-interpolated SQL; tokens, passwords, TOTP secrets and recovery codes never logged; TrustProxies and HSTS for HTTPS | Checklist in `docs/security.md` all ticked | `grep -rn "DB::raw\|whereRaw\|selectRaw" app/` reviewed one by one; test that logs contain no `rt_` token after a login |
| P15.T1.S2 | Audit coverage: login success and failure, logout, refresh reuse, password change and reset, 2FA changes and offline-secret provisioning, grants, hides, ownership transfer, deactivation, finalize, reopen, override, conflict resolutions | Each action writes exactly one audit row | Data-provider test over the list |
| P15.T2.S1 | API docs: Scramble OpenAPI export; `docs/api.md` with every endpoint documented as Section 10 requires | Docs match routes | Script compares `php artisan route:list --json` with the endpoints in `docs/api.md`; zero missing |
| P15.T2.S2 | Deployment kit: `.env.example`, queue worker and scheduler (Supervisor configs), key generation, MySQL backup note, `README.md` | A new developer can run it from the README alone | Fresh clone → follow README → `php artisan test` green |
| P15.T3.S1 | Final regression | Everything green | `migrate:fresh --seed`; full suite; Larastan; Pint; coverage ≥ 85% on `app/Domain`; `upca:visibility:verify` = 0; every checklist row ticked with evidence |

## 12. Testing strategy and definition of done

Every business rule in this document has at least one test that fails when the rule is broken. Tests run on MySQL, because row locks, `CHECK` constraints, triggers and JSON behave differently on SQLite. Concurrency and sync tests run real parallel processes, because a single test process cannot prove that two requests never collide.

### 12.1 Test layers

| Layer | Tool | Covers | Database handling |
| --- | --- | --- | --- |
| Unit | Pest | `Overs`, identifier resolver, `TwoFactorService`, `OfflineGrantSigner`, `ScorecardCalculator`, `FieldMerger`, visibility rule engine | None or in-memory |
| Database | Pest + MySQL | Constraints, `CHECK`s, uniques, triggers, seeders | `RefreshDatabase` |
| Feature (API) | Pest HTTP tests | Every endpoint: success, each validation rule, 401/403/404/409/422, envelope shape | `RefreshDatabase` |
| Concurrency | Laravel `Process::pool` running Artisan helper commands in parallel | Sequence ordering, player suffixes, roster limit, squad limit | `DatabaseTruncation` (other processes must see committed rows) |
| Sync scenarios | `FakeDesktopClient` harness | Offline edits, interrupted requests, conflicts, convergence | `DatabaseTruncation` |
| Performance | Manual timing suite on the `--large` seed | Reports under 300 ms; `EXPLAIN` uses indexes | Dedicated seeded DB |

Test files live in `tests/Feature/<Module>/` and `tests/Unit/<Module>/`. Name each test after the rule it protects and tag it with the subtask ID, for example `it('refuses a 21st roster player')->group('P8.T2.S1')`. Then `php artisan test --group=P8.T2.S1` runs exactly that subtask's checks.

### 12.2 Where each required test lives

| Required test (from the spec) | Subtasks |
| --- | --- |
| Authentication and token renewal | P1.T2.S2, P1.T3.S2, P1.T3.S3 |
| Offline-compatible session behaviour | P2.T2.S1, P2.T2.S2, P12.T6.S2 |
| TOTP provisioning and verification | P3.T1.S1 – P3.T1.S5 |
| User permissions | P1.T1.S2, P4.T2.S1, every coverage-provider subtask |
| Player registration | P7.T1.S3, P7.T1.S4 |
| Duplicate player names | P7.T1.S2 (incl. concurrency) |
| Multiple bowling types | P7.T1.S1, P7.T1.S3 |
| Team maximum of 20 players | P8.T1.S1, P8.T2.S1 (incl. concurrency) |
| Match creation | P9.T2.S1 |
| Multiple innings | P10.T1.S2 |
| Batting summaries with up to 20 players | P10.T2.S1 |
| Bowling statistics | P10.T2.S2, P14.T1.S2 |
| Extras and totals | P10.T2.S3, P11.T1.S2 |
| Fall of wickets | P10.T2.S4, P11.T2.S1 |
| Match results | P9.T2.S5 |
| Incremental synchronization | P12.T3.S1 |
| Interrupted synchronization | P12.T4.S2, P12.T6.S2 |
| Duplicate upload prevention | P12.T4.S2 |
| Concurrent updates | P0.T3.S3, P12.T4.S3, P12.T6.S3 |
| Conflict resolution | P12.T4.S3, P12.T4.S4, P13.T1.S2 |
| Dashboard calculations | P14.T1.S2 |
| Match change history (D8) | P9.T2.S2, P10.T3.S1, P13.T1.S2 |
| Hidden and granted visibility (D2–D5) | P4.T2.S1, P6.T1.S2, P9.T3.S1, P12.T2.S1 |

### 12.3 Factories and fixtures

- A factory for every model, with states such as `batter()`, `bowler()`, `inactive()`, `finalized()`, `lockedTo($device)`.
- A `ScorecardBuilder` test helper that builds a complete, consistent innings in one call, so tests can break exactly one thing.
- The hand-checked fixture `t20_complete.json` (P11.T1.S1) is the reference for every calculation test.
- Freeze time (`$this->freezeTime()`) in every TOTP, expiry and conflict test.

### 12.4 Definition of done

A **subtask** is done only when all of these are true:

1. Its "Done when" line is true and its "Verify" checks were run and passed.
2. Its tests exist, are tagged with its ID, and pass alone and in the full suite.
3. Pint and Larastan pass.
4. Any new endpoint is documented in `docs/api.md` with method, URL, auth, authorization, parameters, body, validation, response, errors, pagination and sync behaviour.
5. Any change from this design is written in `docs/DECISIONS.md`.
6. The checklist row is ticked with one line of evidence, and the work is committed with the subtask ID.

A **phase** is done when every subtask is done and the phase gate in Section 11.1 passes. The **project** is done when P15.T3.S1 passes and `docs/OPEN_QUESTIONS.md` lists only questions the product owner has seen.
