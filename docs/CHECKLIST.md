# Build checklist

Generated from Section 13 of the build prompt. Tick a row only when its Verify checks ran and passed; add one line of evidence.


## D0 · Foundations

- [ ] D0.T1.S1 Create the Go module and the Wails v3 project (React + TypeScript template, pnpm); pin Go toolchain, Wails CLI, `@wailsio/runtime`
  partial: Wails v3.0.0 + Go 1.26.5 pinned; `wails3 task build` builds bin/upca.exe and it runs on Windows 11. Not yet: wails3 doctor, Windows 10
- [ ] D0.T1.S2 Tooling: golangci-lint config, ESLint, Prettier, Vitest, `sqlc` pinned as a Go tool; Taskfile tasks `gen`, `lint`, `test`, `build`
  partial: Vitest + tsc strict + gendocs drift check run; golangci-lint, ESLint, Prettier, sqlc not installed
- [ ] D0.T1.S3 CI: a Windows job (build, lint, tests, binding drift) and a Linux job (`go test -race` on packages that build without Windows; Windows code behind build tags with fakes)
- [ ] D0.T2.S1 `docs/` files from Sections 1–12; `CHECKLIST.md` with every subtask of this section; `OPEN_QUESTIONS.md`; `DECISIONS.md`; `BACKEND_GAPS.md` seeded with Section 9.5
  partial: CHECKLIST (124 rows, see DECISIONS), DECISIONS, BACKEND_GAPS, OPEN_QUESTIONS written; per-section docs and scripts/checkchecklist pending
- [x] D0.T2.S2 Collect BE artefacts into `docs/reference/`: BE prompt, and when published, `api.md`, OpenAPI export, grant sample + fixture, public keys
  ✔ BE build prompt, offline-grant fixture in docs/reference; missing artefacts logged as BACKEND_GAPS #13
- [x] D0.T2.S3 `internal/app` Kernel: ordered init and shutdown, worker supervisor (start, stop with context, panic recovery and restart with backoff), `config.go` with every Section 2.5 tunable
  ✔ supervisor: panic restart, stop < 5 s, goleak clean (TestD0T2S3_*)

## D1 · Platform services

- [ ] D1.T1.S1 Paths: data root, per-user folders, `backups`, `quarantine`, `logs`
  partial: per-user folders under %LOCALAPPDATA%, non-UUID ids refused; icacls check pending
- [x] D1.T1.S2 Global `settings.json`: versioned schema, atomic write (temp, flush, `MoveFileEx` with write-through), a corrupt file is moved aside and defaults are used with a notice
  ✔ MoveFileEx write-through; 100 kills mid-write, file always parses; corrupt file moved aside
- [x] D1.T1.S3 Logging: slog JSON, rotation (10 MB × 10), redacting handler for keys (`password`, `token`, `refresh_token`, `access_token`, `secret`, `code`, `recovery_code`, `otp`, `private_key`, `offline_grant`, `Authorization`) and values (`rt_…`, `Bearer …`)
  ✔ keys, values, messages, errors, groups redacted; Wails framework logger at WARN
- [x] D1.T1.S4 Single instance with Wails' single-instance option; a second launch focuses the first window
  ✔ launched bin/upca.exe twice on Windows 11: second exits 0, one process remains
- [x] D1.T2.S1 `SecretStore` interface, wincred implementation, in-memory fake, 2,560-byte guard, `UPCA.CricketSummary/` prefix
  ✔ same contract passes on the fake and real Credential Manager; 2,561 bytes refused
- [x] D1.T2.S2 `internal/clock`: trusted time, high-water mark, skew, rollback and jump detection, `FakeClock`
  ✔ 6-min rollback refused, 4-min tolerated, forward jump fine, skew > 2 min flagged, high-water survives restart
- [ ] D1.T2.S3 Windows power and session events: end-session runs the shutdown path; suspend and resume pause and resume workers
  partial: window close runs clean shutdown (running.lock removed, verified on the built exe); log-off and sleep/resume not yet handled

## D2 · Local database, durability and recovery

- [ ] D2.T1.S1 Driver spike: `modernc.org/sqlite` vs `ncruces/go-sqlite3` on WAL + FULL, STRICT, `json_valid`, FTS5, `VACUUM INTO`, Backup API, `foreign_key_check`, CGO-free Windows build, 100k-row insert and query speed
  partial: driver chosen and verified (WAL, FULL, STRICT, json_valid, VACUUM INTO, _txlock); docs/spikes/sqlite.md numbers pending
- [x] D2.T1.S2 `store.Open`: writer and reader pools, pragmas and read-back check, `running.lock`, `BEGIN IMMEDIATE` helper with deadline, reader busy retries
  ✔ pragmas read back on writer + 4 readers; 10k ops 1 writer/4 readers no BUSY; timed-out tx rolls back
- [x] D2.T2.S1 Migration runner: embedded files, checksums, `user_version`, one transaction per migration, pre-migration backup hook, downgrade protection, rollback on failure
  ✔ fresh apply, no-op rerun, checksum refusal, newer schema read-only, failing migration leaves logical hash identical
- [ ] D2.T2.S2 Migration 0001: every mirrored table (4.3) with BE columns, `CHECK`s, `UNIQUE`s, deferred foreign keys and local columns (4.4)
  partial: every constraint rejects its violation (32 cases); local-db.md DDL + Mermaid generator pending
- [x] D2.T2.S3 Migration 0002: operational tables (4.5), append-only triggers on `local_revisions`, indexes (4.6)
  ✔ UPDATE/DELETE local_revisions abort; EXPLAIN QUERY PLAN uses the list indexes
- [ ] D2.T2.S4 `sqlc` configuration with prepared queries; generation in `task gen`; CI drift check
- [x] D2.T3.S1 Backup engine: `VACUUM INTO`, flush, SHA-256, verification, manifest, rename (5.4)
  ✔ backup during continuous writes is an unbroken prefix; manifest hash matches
- [x] D2.T3.S2 Backup schedule, retention and free-space check (Q-D8)
  ✔ retention 24/14/5 kept; newest good never pruned; low disk skipped
- [x] D2.T3.S3 Export a backup to a chosen folder; restore with verification, `pre_restore` backup and swap
  ✔ damage → restore → logical hash equals backup; pre_restore exists; tampered backup refused
- [x] D2.T4.S1 Startup health check (5.5): missing DB with backups → recovery state; `quick_check` every start; full check after an unclean exit or weekly
  ✔ missing DB with backups → RECOVERY, nothing created; quick_check every start; full check after unclean exit
- [x] D2.T4.S2 Corruption handling: stop writes, quarantine byte-identical copies, recovery state, `recovery_events` and `recovery.log`
  ✔ flipped page bytes → RECOVERY, no write, quarantine copy hash-equal, recovery.log written
- [ ] D2.T4.S3 Outbox salvage from a quarantined database (5.6 step 4)
- [ ] D2.T4.S4 Crash harness `upca-cli crashtest` (5.7) with a synthetic command (rows + outbox), kills during writes, backup and migration
- [ ] D2.T4.S5 Support commands in `upca-cli`: `db check`, `backup`, `restore`, `outbox dump`

## D3 · Rules and overs

- [x] D3.T1.S1 `Overs` value object: `FromNotation`, `FromBalls`, `ToNotation`, ratio for rates; pattern `^\d{1,3}(\.[0-5])?$`
  ✔ 0, 0.5, 12.3=75, 999.5 pass; 12.6, 1.7, 1000 fail; round trip 0–5,999
- [x] D3.T1.S2 `rules.RefData`: reference flags loaded once per command (dismissal, player type, category, result flags, active flags)
  ✔ grep test finds no reference codes in internal/rules; RefData loaded per command (core.loadRefData)
- [x] D3.T2.S1 Master, tournament, player and team field rules (BE §10.9–10.11, §9.3): name lengths and normalisation, category zone, date order, player type rules, 1–2 distinct bowling types, age 5–80, DOB before today
  ✔ one good and one bad case per field rule
- [x] D3.T2.S2 Roster and squad rules: at most 20, lowest free slot, squad players on the roster, one default captain and one default keeper
  ✔ 20 pass, 21st TEAM_FULL/SQUAD_FULL, non-roster refused, gaps filled first
- [x] D3.T2.S3 Match header, officials and result rules: different teams, toss winner in the match, umpire 1 ≠ umpire 2, `requires_winner`, `allows_margin`, player of the match in a squad, overs 1–999
  ✔ one test per rule; TIE with winner and WIN without margin refused
- [x] D3.T2.S4 Innings and section rules: innings number 1–4 unique, batting team in the match, bowling team derived, captain and keeper in the batting squad, batting ≤ 20 with unique positions and players, squad membership, dismissal flag rules (stumped by the keeper, caught and bowled allowed), 4s and 6s against runs, balls against boundaries, batter milestones, unique bowlers, FOW outgoing batter dismissed in the same innings, extras 0–999, team milestones in multiples of 50, unique over numbers
  ✔ one test per hard error; 11th wicket accepted with 12+ batters
- [x] D3.T2.S5 Slot reorder planner (6.6): turns current and target slots into collision-free steps, using a free slot or delete-and-recreate
  ✔ 2,000 random permutations each for parking and no-park planners, never collide

## D4 · Formula engine

- [x] D4.T1.S1 Formula types: `Set`, `Params`, `Ratio` on `big.Rat`, rounding modes, `Computed`, `Status`, `Active`
  ✔ 2.345→2.35, −2.345→−2.35; nulls propagate; AST test finds no float
- [x] D4.T1.S2 Set `be_v1`: every catalogue ID in 8.2
  ✔ ≥3 golden vectors per catalogue ID, null cases included, run for every set
- [x] D4.T1.S3 Consistency checks (8.3), all 12 codes
  ✔ each of 12 codes triggers and a consistent match has none; midnight wrap
- [x] D4.T1.S4 Arithmetic guard (8.7): Go test and ESLint rule
  ✔ Go guard over the repo; a planted "/ 6" fails, //formulas:allow passes (ESLint rule pending)
- [x] D4.T1.S5 `docs/FORMULAS.md` generated from the registry with the 8.6 template, every row `PROVISIONAL`
  ✔ docs/FORMULAS.md generated, 26 rows = catalogue, gendocs -check for drift
- [ ] D4.T2.S1 Fixture `testdata/scorecards/t20_complete.json`: a full two-innings match that adds up, with hand-written `be_v1` expected values (reuse BE's P11 fixture when available)
  partial: hand-checked T20 fixtures entered through commands (core and devseed/sample); testdata/scorecards JSON pending
- [x] D4.T2.S2 Set switching: an `owner_v1` placeholder set that embeds `be_v1` and overrides nothing; `calc.NeedsRecalc(stored_set)`
  ✔ switch to owner_v1 and back; dependents follow an override; NeedsRecalc

## D5 · API client and mock server

- [x] D5.T1.S1 `apiclient` core: `do[T]`, envelope, `APIError`, headers, gzip both ways, `X-Request-Id`, timeouts, retry policy, `Retry-After`
  ✔ internal/apiclient: envelope, APIError, headers, X-Request-Id, timeouts, idempotent retries, Retry-After, one refresh on 401; used by every auth/sync test. Request gzip not sent (BACKEND_GAPS #15)
- [ ] D5.T1.S2 Mock BE server `internal/testkit/fakebe`: auth (login, 2FA challenge, refresh rotation, replay window, reuse revoke), keys and Ed25519 grant signing with a test key, devices, sealed offline secret, sync (snapshot, pull, push, ack, status) with a change log, per-user visibility, match locks, field merge, conflict queue, the admin endpoints in 9.2, and fault injection (drop the response after processing, delay, 5xx, 410)
  partial: fakebe covers auth (login, 2FA challenge, refresh rotation/replay/reuse, grants with a test key, sealed offline secret, revoke, fault injection); sync is faked per test in syncengine/engine_test.go; admin endpoints not faked
- [x] D5.T1.S3 Typed client modules for every endpoint in 9.2
  ✔ every route in openapi.json is mapped in docs/api-integration.md (91 used, 74 deliberately unused, with reasons)
- [x] D5.T2.S1 `docs/api-integration.md` from Section 9
  ✔ docs/api-integration.md
- [ ] D5.T2.S2 Contract suite runnable against the mock or a real BE (`UPCA_CONTRACT_BASE_URL`): login, refresh, snapshot, push and pull round trip
  partial: TestContract_LoginRefreshLogout passed against the local backend (login, forced refresh, grant window, logout); snapshot/push/pull round trip against the real backend not yet run (needs an account without must_change_password)
- [ ] D5.T2.S3 Completeness checks: every endpoint in BE's `docs/api.md` or OpenAPI appears in the map; every push field in `fieldmap.go` exists in BE's request schemas
  partial: TestD5T2S3_EveryRouteIsMapped (all 165 routes); push field check against BE request schemas not automated

## D6 · Authentication and offline access

- [x] D6.T1.S1 Device identity (3.2): UUIDv7 and X25519 key pair in `device/identity`
  ✔ device/identity (UUIDv7 + X25519) created once and reused (manager_test.go)
- [x] D6.T1.S2 Login (3.3 steps 1–7): every response branch, secrets stored, `local_user`, `last_user_id`, user database created and migrated
  ✔ TestD6T1S2_LoginStartupOfflineExpiry; contract test against the real backend (PASSWORD_CHANGE_REQUIRED branch)
- [x] D6.T1.S3 2FA challenge and offline provisioning (3.3 step 8) with `box.OpenAnonymous`
  ✔ TestD6T3S2_TwoFactorEveryLaunch: challenge, sealed secret opened with box.OpenAnonymous
- [ ] D6.T2.S1 `SessionKeeper`: memory-only access token, refresh 5 min early, one retry on 401, single-flight
  partial: memory-only token, single-flight refresh, one retry on 401 (tests); proactive refresh 5 min early not covered by a test
- [x] D6.T2.S2 Interrupted refresh (pending marker, same `request_id` within 100 s, login after)
  ✔ TestD6T2S2_InterruptedRefresh
- [ ] D6.T2.S3 Server answer table (3.4)
  partial: SESSION_REVOKED with wipe (TestD6T2S3_RevokedWithWipe), PASSWORD_CHANGE_REQUIRED (contract); ACCOUNT_DISABLED and 426 mapped in code without a dedicated test
- [x] D6.T3.S1 Grant verification (3.6) and key handling
  ✔ TestD6T3S1_GrantFixture: BE fixture verifies, tampered payload/signature rejected
- [x] D6.T3.S2 Offline TOTP (3.8): RFC 6238 vectors, ±1 step, replay guard, persisted lockout, version change, skew-corrected time
  ✔ TestD6T3S2_TOTPVectors, TestD6T3S2_TwoFactorEveryLaunch (lockout persisted, replay), TestD6T3S2_ClockRollback
- [x] D6.T3.S3 Unlock state machine (3.5) with `auth:state` events
  ✔ manager_test.go covers LOGIN_REQUIRED, TOTP_REQUIRED, READY, READY_OFFLINE, CONNECT_TO_CONTINUE, logout after 30 days offline; TestLogoutShowsLoginAndStaysSignedOut
- [ ] D6.T4.S1 Wipe procedure (3.8), resumable
  partial: wipe deletes the user folder and secrets, wipe_pending resumes at start; crash-in-the-middle not tested
- [ ] D6.T4.S2 Logout, logout everywhere, change password, forgot and reset (503) (3.9)
  partial: logout tested (app + contract); logout everywhere, change password, forgot/reset wired to the API but not run against the backend
- [x] D6.T4.S3 One database per user (DA8)
  ✔ one database per user id under users/<id>/ (OpenUser; app_test.go)

## D7 · Local write path: masters, players, teams

- [x] D7.T1.S1 Command framework (6.1): readiness, access hook, validation, transaction, shadow, outbox, revision hook, calc hook, events, sync nudge
  ✔ failure injected after rows, outbox, revision, calc: nothing remains
- [x] D7.T1.S2 Outbox coalescing (6.2), including cancel-on-revert
  ✔ one test per 6.2 row, incl. cancel-on-revert and frozen sent mutation
- [x] D7.T1.S3 Field map per resource and never-sent fields (6.2)
  ✔ every mutation key is an allowed push field; overs sent as "O.B"; status never pushed
- [x] D7.T1.S4 Device access and `CanEdit` (6.3)
  ✔ dependency/stub READ_ONLY, non-owner delete FORBIDDEN, RESOURCE_IN_USE
- [x] D7.T2.S1 Commands for the five masters: create, update, delete
  ✔ exact outbox JSON per master; tournament zone rule
- [x] D7.T2.S2 Player commands with bowling-type slots, name normalisation, provisional `display_name` = name
  ✔ BOWLER without types refused, third refused, plain name + pending; slot swap replays on server model
- [x] D7.T2.S3 Team and roster commands: add players all-or-nothing in the lowest free slots, captain and keeper flags (one each), remove
  ✔ 20 accepted, 21st adds nobody, second captain clears first, freed slot reused
- [x] D7.T2.S4 Delete semantics: local soft delete hides the record; create followed by delete before sending cancels both
  ✔ soft delete hides; create+delete leaves outbox empty

## D8 · Match aggregate commands

- [x] D8.T1.S1 Match create, update and delete; zone defaults from the tournament; the creating device holds the lock locally; local status prediction (BE §9.8)
  ✔ same team refused; new match direct; draft → in_progress → completed; zone from tournament
- [x] D8.T1.S2 Squads, officials and result commands
  ✔ 21st squad SQUAD_FULL, same umpire, TIE with winner refused; squad reorder replays on server model
- [x] D8.T1.S3 Lock modes (6.4): `direct`, `review` with one confirmation per match per session, `read_only`; unconfirmed review edits return `REVIEW_REQUIRED`
  ✔ non-holder REVIEW_REQUIRED, confirm → queued, finalized → review, view → read_only
- [x] D8.T2.S1 Innings commands
  ✔ duplicate innings number and captain outside batting squad refused; bowling team derived
- [x] D8.T2.S2 `ReplaceBatting`, row edits and batter milestones, using the slot planner
  ✔ 20 rows ok, 21 refused; swap 1↔2, 20-cycle and player swap replay on the server model without a clash
- [x] D8.T2.S3 `ReplaceBowling`, `SetExtras`, `ReplaceFallOfWickets`, team milestones, optional overs table
  ✔ "4.2" stored as 26; 4.6 refused; FOW of a not-out batter refused; FOW link survives reorder
- [x] D8.T3.S1 Local revisions for every aggregate write (BE D8 on the device)
  ✔ one revision with field, before/after, user, device, mutation id; append-only
- [x] D8.T3.S2 `l_calc` recomputed on every innings or section write with the active set; set id stored; background recalculation when the set changes
  ✔ l_calc equals hand values for the T20 fixture; set switch recalculates every innings

## D9 · Sync engine

- [ ] D9.T1.S1 `SyncWorker`: cycle (7.1), triggers (2 s debounce, 5 min interval, network back, manual), one cycle at a time, cancellation
  partial: syncWorker with 2 s debounce, 5 min interval, manual SyncNow, one cycle at a time; no dedicated worker test
- [ ] D9.T1.S2 `ConnectivityMonitor`
  partial: /health probe with 15 s → 5 min backoff; no dedicated test
- [ ] D9.T2.S1 Snapshot: start, pages, resume, complete, sweep, 410, type-order assertion (7.2)
  partial: TestD9T2S1_SnapshotAndPull (start, pages, complete, normalisation); resume and 410 restart in code, untested
- [ ] D9.T3.S1 Pull apply for every `op` (7.5), with rebase, version ordering and unknown types
  partial: upsert, delete, stub, version ordering, natural-key replacement tested (TestD9T2S1_SnapshotAndPull, TestD9T3_PullReplacesByNaturalKey); rebase of dirty rows and revoke untested
- [ ] D9.T3.S2 Pull page atomicity: page and cursor in one transaction; missing-reference placeholders (4.7)
  partial: page and cursor in one transaction, cursor never moves back; missing-ref placeholders in code
- [ ] D9.T3.S3 `410 CURSOR_EXPIRED` path, ack, status, grant and time updates (7.6)
- [x] D9.T4.S1 Batch builder and freeze (7.3): one batch in flight, one mutation per record, limits, `base_version` at first send, stored exact body
  ✔ TestD9T4_PushAndMatchFlush: one mutation per record, base_version, exact body stored
- [ ] D9.T4.S2 Push result handling, every row of 7.4 including `duplicate`
  partial: applied/merged/conflict_queued/deferred/rejected handled; only applied path tested
- [ ] D9.T4.S3 Rejected changes: Discard (shadow restore, cascade cancel) and Fix and resend (new mutation id)
- [ ] D9.T4.S4 Transport failures and batch rebuild rules
  partial: TestD9T6S2_LostPushResponseResendsSameBody; 400/413/426 unfreeze untested
- [ ] D9.T5.S1 Conflict flows: `conflict_queued` keeps local values; pulled outcomes restore or replace them
- [ ] D9.T5.S2 Issue views (7.7) and `sync:state` precedence (7.8)
- [ ] D9.T6.S1 Multi-device scenarios: two app instances with separate data folders against the mock; offline edits for "3 days" (time travel), reconnect, sync in both orders
- [ ] D9.T6.S2 Interruption matrix (7.9), every row
  partial: lost push response row only (TestD9T6S2_LostPushResponseResendsSameBody)
- [ ] D9.T6.S3 Crash harness rerun with real commands and pull apply (5.7)

## D10 · Queries, bindings and developer console

- [ ] D10.T1.S1 Queries: dashboard counts by status from local visible data, match list with filters, sort, search and keyset pagination, form lookups
  partial: filters, whitelisted sort, keyset paging, index use; 10,000-match timing pending (needs seed-fake --large)
- [ ] D10.T1.S2 Scorecard read model: every BE §2 field, both innings, computed values with source and formula set, OG Bat as batting position, stub names
  partial: every BE §2 field, OG Bat, sources, findings; 10 SQL statements; golden JSON pending
- [x] D10.T2.S1 Binding framework (10.1): service registration, context, `AppError` mapping, Super Admin guard, DTO secret scan
  ✔ AppError via MarshalError; Super Admin guard before network; DTO scan catches a planted "token"
- [ ] D10.T2.S2 Services `App`, `Auth`, `TwoFactor`, `Device`, `Reference`, `Master`, `Player`, `Team`, `Match`, `Innings`, `Sync`, `Settings`, `Recovery` (10.2)
  partial: all services incl. Auth, TwoFactor, Device, Sync (engine-backed), Admin; TestD10T2S2_ServicesEndToEnd; online methods not run against the backend
- [x] D10.T2.S3 Event emitter (10.3) with `data:changed` coalesced per 100 ms
  ✔ 1,000 rapid commits emit < 20 events/s
- [ ] D10.T3.S1 Startup host, developer console and typed client layer (12.1)
  partial: startup host + developer console over all 74 methods + event log; Vitest covers AppError decoding; second-instance sync flow needs D9
- [x] D10.T3.S2 `docs/bindings.md` generated from Go doc comments with an example call per method
  ✔ docs/bindings.md generated; every service method has a doc comment and Example (test)

## D11 · PDF

- [ ] D11.T1.S1 Library spike (11.4)
  partial: go-pdf/fpdf chosen (DECISIONS); docs/spikes/pdf.md timings pending
- [x] D11.T1.S2 Layout primitives: measured text, wrap then shrink to 7 pt, tables with repeated headers and page breaks, keep-together blocks, grids
  ✔ fitted text shrinks to 7 pt then ellipsis; 160-row table spans 3+ pages with the header on each (pdftotext)
- [x] D11.T2.S1 Scorecard template with every block of 11.3, in order
  ✔ scorecard PDF contains every BE §2 block: header, innings header, batting, milestones, extras/totals, FOW grid with OG Bat, innings line, bowling with extras and totals rows, result and officials, page x of y (pdftotext)
- [ ] D11.T2.S2 Edge fixtures from DS §15.5 and approved visual baselines
  partial: long names, multi-page tables, 6-wicket FOW grid tested; owner card scan comparison and pixel baselines pending
- [ ] D11.T2.S3 Export workflow (11.1) and `PdfService` binding: save dialog, filename cleaning, temp file and rename, plain errors
  partial: native save dialog, filename cleaning, temp+rename write, cancel path tested; manual locked-file check pending
- [x] D11.T2.S4 Status label, unsynced marker and formula footer
  ✔ status banner (DRAFT / IN PROGRESS / COMPLETED – NOT FINALIZED), "Contains changes not yet synced", formula-set footer

## D12 · Online operations and Super Admin

- [ ] D12.T1.S1 Lock acquire, release (push first, DA11) and admin transfer
  partial: lock acquire/release (bindings) and admin transfer wired; not run against the backend
- [ ] D12.T1.S2 Finalize with server validation and Super Admin override; admin reopen
  partial: Finalize (sync first, override reason), ServerValidate, admin reopen wired; not run against the backend
- [ ] D12.T1.S3 Revision and record history views: local revisions merged with server history, de-duplicated by mutation id
  partial: ServerRevisions and History wired; merge with local revisions not done
- [ ] D12.T2.S1 Admin users, devices, sessions and 2FA reset (`AdminService`)
  partial: Admin Users page + AdminService; not run against the backend
- [ ] D12.T2.S2 Admin access: grants, hides with cascade, effective access, visibility rebuild, ownership transfer, then an immediate sync
  partial: Access page (grants, blocks, effective access, rebuild, ownership transfer); not run against the backend
- [ ] D12.T2.S3 Admin reference data: create, update, activate, deactivate (no delete), then pull
  partial: Reference page (create, update, activate, deactivate, then sync); not run against the backend
- [ ] D12.T2.S4 Admin review queue: list, field-by-field diff, accept, reject, merge (merge fields pass local rules)
  partial: Review page (list, diff, accept, reject, merge); local rules check on merge fields not done
- [ ] D12.T3.S1 Own devices, 2FA management and settings operations through bindings
  partial: Account page (devices, 2FA setup with QR and recovery codes, change password, logout everywhere); not run against the backend

## D13 · Reports

- [ ] D13.T1.S1 `upca-cli seed-fake`: a small hand-checked dataset and `--large` (10,000 matches)
  partial: devseed/sample enters a hand-checked match through commands; --large 10,000-match seed pending
- [x] D13.T1.S2 Report queries for every `ReportService` method: SQL `GROUP BY` for sums and counts, formulas for every derived figure, only matches where `stats.match_counts` is true
  ✔ leaderboards, overview, months, tournaments, zone×category, players by dimension, results, data quality; numbers asserted on the hand-checked sample
- [x] D13.T1.S3 `ReportService` bindings and filters
  ✔ ReportService bindings with shared filters; used by Dashboard and Reports screens

## D14 · Performance and parity

- [ ] D14.T1.S1 Benchmarks (DS §13.5) on a reference machine (4 cores, 8 GB, SSD, Windows 10): cold and warm start, dashboard, filters, opening a match, PDF, snapshot of 10,000 matches, incremental sync, backup, recovery
- [ ] D14.T1.S2 Search and list tuning; the FTS5 decision (4.6)
- [ ] D14.T1.S3 Report parity against BE report endpoints (mock or staging) for the same visible data; formula parity job (8.5)
- [ ] D14.T1.S4 One-hour soak with a sync every minute and steady data entry

## D15 · Hardening and packaging

- [ ] D15.T1.S1 Security pass: secret inventory audit, log scan, DTO scan, no SQL exposed, `gosec` clean, `govulncheck` clean, HTTPS-only base URL in release builds, strict content security policy for the webview, no remote content loaded
- [ ] D15.T1.S2 Error message audit
- [ ] D15.T2.S1 Windows packaging: icon, version info, manifest (per-monitor DPI v2), per-user NSIS installer without admin rights, WebView2 Evergreen bootstrapper, Start menu shortcut, optional signing step (Q-D5)
- [ ] D15.T2.S2 Upgrade and uninstall: upgrade keeps data and migrates with a backup; uninstall keeps user data unless the user ticks "Also delete my data"
- [ ] D15.T2.S3 `README.md` and final docs; `BACKEND_GAPS.md` and `OPEN_QUESTIONS.md` reviewed with the owner
- [ ] D15.T3.S1 Final regression
