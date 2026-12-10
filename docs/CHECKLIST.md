# Build checklist

Generated from Section 13 of the build prompt. Tick a row only when its Verify checks ran and passed; add one line of evidence.


## D0 · Foundations

- [ ] D0.T1.S1 Create the Go module and the Wails v3 project (React + TypeScript template, pnpm); pin Go toolchain, Wails CLI, `@wailsio/runtime`
- [ ] D0.T1.S2 Tooling: golangci-lint config, ESLint, Prettier, Vitest, `sqlc` pinned as a Go tool; Taskfile tasks `gen`, `lint`, `test`, `build`
- [ ] D0.T1.S3 CI: a Windows job (build, lint, tests, binding drift) and a Linux job (`go test -race` on packages that build without Windows; Windows code behind build tags with fakes)
- [ ] D0.T2.S1 `docs/` files from Sections 1–12; `CHECKLIST.md` with every subtask of this section; `OPEN_QUESTIONS.md`; `DECISIONS.md`; `BACKEND_GAPS.md` seeded with Section 9.5
- [ ] D0.T2.S2 Collect BE artefacts into `docs/reference/`: BE prompt, and when published, `api.md`, OpenAPI export, grant sample + fixture, public keys
- [ ] D0.T2.S3 `internal/app` Kernel: ordered init and shutdown, worker supervisor (start, stop with context, panic recovery and restart with backoff), `config.go` with every Section 2.5 tunable

## D1 · Platform services

- [ ] D1.T1.S1 Paths: data root, per-user folders, `backups`, `quarantine`, `logs`
- [ ] D1.T1.S2 Global `settings.json`: versioned schema, atomic write (temp, flush, `MoveFileEx` with write-through), a corrupt file is moved aside and defaults are used with a notice
- [ ] D1.T1.S3 Logging: slog JSON, rotation (10 MB × 10), redacting handler for keys (`password`, `token`, `refresh_token`, `access_token`, `secret`, `code`, `recovery_code`, `otp`, `private_key`, `offline_grant`, `Authorization`) and values (`rt_…`, `Bearer …`)
- [ ] D1.T1.S4 Single instance with Wails' single-instance option; a second launch focuses the first window
- [ ] D1.T2.S1 `SecretStore` interface, wincred implementation, in-memory fake, 2,560-byte guard, `UPCA.CricketSummary/` prefix
- [ ] D1.T2.S2 `internal/clock`: trusted time, high-water mark, skew, rollback and jump detection, `FakeClock`
- [ ] D1.T2.S3 Windows power and session events: end-session runs the shutdown path; suspend and resume pause and resume workers

## D2 · Local database, durability and recovery

- [ ] D2.T1.S1 Driver spike: `modernc.org/sqlite` vs `ncruces/go-sqlite3` on WAL + FULL, STRICT, `json_valid`, FTS5, `VACUUM INTO`, Backup API, `foreign_key_check`, CGO-free Windows build, 100k-row insert and query speed
- [ ] D2.T1.S2 `store.Open`: writer and reader pools, pragmas and read-back check, `running.lock`, `BEGIN IMMEDIATE` helper with deadline, reader busy retries
- [ ] D2.T2.S1 Migration runner: embedded files, checksums, `user_version`, one transaction per migration, pre-migration backup hook, downgrade protection, rollback on failure
- [ ] D2.T2.S2 Migration 0001: every mirrored table (4.3) with BE columns, `CHECK`s, `UNIQUE`s, deferred foreign keys and local columns (4.4)
- [ ] D2.T2.S3 Migration 0002: operational tables (4.5), append-only triggers on `local_revisions`, indexes (4.6)
- [ ] D2.T2.S4 `sqlc` configuration with prepared queries; generation in `task gen`; CI drift check
- [ ] D2.T3.S1 Backup engine: `VACUUM INTO`, flush, SHA-256, verification, manifest, rename (5.4)
- [ ] D2.T3.S2 Backup schedule, retention and free-space check (Q-D8)
- [ ] D2.T3.S3 Export a backup to a chosen folder; restore with verification, `pre_restore` backup and swap
- [ ] D2.T4.S1 Startup health check (5.5): missing DB with backups → recovery state; `quick_check` every start; full check after an unclean exit or weekly
- [ ] D2.T4.S2 Corruption handling: stop writes, quarantine byte-identical copies, recovery state, `recovery_events` and `recovery.log`
- [ ] D2.T4.S3 Outbox salvage from a quarantined database (5.6 step 4)
- [ ] D2.T4.S4 Crash harness `upca-cli crashtest` (5.7) with a synthetic command (rows + outbox), kills during writes, backup and migration
- [ ] D2.T4.S5 Support commands in `upca-cli`: `db check`, `backup`, `restore`, `outbox dump`

## D3 · Rules and overs

- [ ] D3.T1.S1 `Overs` value object: `FromNotation`, `FromBalls`, `ToNotation`, ratio for rates; pattern `^\d{1,3}(\.[0-5])?$`
- [ ] D3.T1.S2 `rules.RefData`: reference flags loaded once per command (dismissal, player type, category, result flags, active flags)
- [ ] D3.T2.S1 Master, tournament, player and team field rules (BE §10.9–10.11, §9.3): name lengths and normalisation, category zone, date order, player type rules, 1–2 distinct bowling types, age 5–80, DOB before today
- [ ] D3.T2.S2 Roster and squad rules: at most 20, lowest free slot, squad players on the roster, one default captain and one default keeper
- [ ] D3.T2.S3 Match header, officials and result rules: different teams, toss winner in the match, umpire 1 ≠ umpire 2, `requires_winner`, `allows_margin`, player of the match in a squad, overs 1–999
- [ ] D3.T2.S4 Innings and section rules: innings number 1–4 unique, batting team in the match, bowling team derived, captain and keeper in the batting squad, batting ≤ 20 with unique positions and players, squad membership, dismissal flag rules (stumped by the keeper, caught and bowled allowed), 4s and 6s against runs, balls against boundaries, batter milestones, unique bowlers, FOW outgoing batter dismissed in the same innings, extras 0–999, team milestones in multiples of 50, unique over numbers
- [ ] D3.T2.S5 Slot reorder planner (6.6): turns current and target slots into collision-free steps, using a free slot or delete-and-recreate

## D4 · Formula engine

- [ ] D4.T1.S1 Formula types: `Set`, `Params`, `Ratio` on `big.Rat`, rounding modes, `Computed`, `Status`, `Active`
- [ ] D4.T1.S2 Set `be_v1`: every catalogue ID in 8.2
- [ ] D4.T1.S3 Consistency checks (8.3), all 12 codes
- [ ] D4.T1.S4 Arithmetic guard (8.7): Go test and ESLint rule
- [ ] D4.T1.S5 `docs/FORMULAS.md` generated from the registry with the 8.6 template, every row `PROVISIONAL`
- [ ] D4.T2.S1 Fixture `testdata/scorecards/t20_complete.json`: a full two-innings match that adds up, with hand-written `be_v1` expected values (reuse BE's P11 fixture when available)
- [ ] D4.T2.S2 Set switching: an `owner_v1` placeholder set that embeds `be_v1` and overrides nothing; `calc.NeedsRecalc(stored_set)`

## D5 · API client and mock server

- [ ] D5.T1.S1 `apiclient` core: `do[T]`, envelope, `APIError`, headers, gzip both ways, `X-Request-Id`, timeouts, retry policy, `Retry-After`
- [ ] D5.T1.S2 Mock BE server `internal/testkit/fakebe`: auth (login, 2FA challenge, refresh rotation, replay window, reuse revoke), keys and Ed25519 grant signing with a test key, devices, sealed offline secret, sync (snapshot, pull, push, ack, status) with a change log, per-user visibility, match locks, field merge, conflict queue, the admin endpoints in 9.2, and fault injection (drop the response after processing, delay, 5xx, 410)
- [ ] D5.T1.S3 Typed client modules for every endpoint in 9.2
- [ ] D5.T2.S1 `docs/api-integration.md` from Section 9
- [ ] D5.T2.S2 Contract suite runnable against the mock or a real BE (`UPCA_CONTRACT_BASE_URL`): login, refresh, snapshot, push and pull round trip
- [ ] D5.T2.S3 Completeness checks: every endpoint in BE's `docs/api.md` or OpenAPI appears in the map; every push field in `fieldmap.go` exists in BE's request schemas

## D6 · Authentication and offline access

- [ ] D6.T1.S1 Device identity (3.2): UUIDv7 and X25519 key pair in `device/identity`
- [ ] D6.T1.S2 Login (3.3 steps 1–7): every response branch, secrets stored, `local_user`, `last_user_id`, user database created and migrated
- [ ] D6.T1.S3 2FA challenge and offline provisioning (3.3 step 8) with `box.OpenAnonymous`
- [ ] D6.T2.S1 `SessionKeeper`: memory-only access token, refresh 5 min early, one retry on 401, single-flight
- [ ] D6.T2.S2 Interrupted refresh (pending marker, same `request_id` within 100 s, login after)
- [ ] D6.T2.S3 Server answer table (3.4)
- [ ] D6.T3.S1 Grant verification (3.6) and key handling
- [ ] D6.T3.S2 Offline TOTP (3.8): RFC 6238 vectors, ±1 step, replay guard, persisted lockout, version change, skew-corrected time
- [ ] D6.T3.S3 Unlock state machine (3.5) with `auth:state` events
- [ ] D6.T4.S1 Wipe procedure (3.8), resumable
- [ ] D6.T4.S2 Logout, logout everywhere, change password, forgot and reset (503) (3.9)
- [ ] D6.T4.S3 One database per user (DA8)

## D7 · Local write path: masters, players, teams

- [ ] D7.T1.S1 Command framework (6.1): readiness, access hook, validation, transaction, shadow, outbox, revision hook, calc hook, events, sync nudge
- [ ] D7.T1.S2 Outbox coalescing (6.2), including cancel-on-revert
- [ ] D7.T1.S3 Field map per resource and never-sent fields (6.2)
- [ ] D7.T1.S4 Device access and `CanEdit` (6.3)
- [ ] D7.T2.S1 Commands for the five masters: create, update, delete
- [ ] D7.T2.S2 Player commands with bowling-type slots, name normalisation, provisional `display_name` = name
- [ ] D7.T2.S3 Team and roster commands: add players all-or-nothing in the lowest free slots, captain and keeper flags (one each), remove
- [ ] D7.T2.S4 Delete semantics: local soft delete hides the record; create followed by delete before sending cancels both

## D8 · Match aggregate commands

- [ ] D8.T1.S1 Match create, update and delete; zone defaults from the tournament; the creating device holds the lock locally; local status prediction (BE §9.8)
- [ ] D8.T1.S2 Squads, officials and result commands
- [ ] D8.T1.S3 Lock modes (6.4): `direct`, `review` with one confirmation per match per session, `read_only`; unconfirmed review edits return `REVIEW_REQUIRED`
- [ ] D8.T2.S1 Innings commands
- [ ] D8.T2.S2 `ReplaceBatting`, row edits and batter milestones, using the slot planner
- [ ] D8.T2.S3 `ReplaceBowling`, `SetExtras`, `ReplaceFallOfWickets`, team milestones, optional overs table
- [ ] D8.T3.S1 Local revisions for every aggregate write (BE D8 on the device)
- [ ] D8.T3.S2 `l_calc` recomputed on every innings or section write with the active set; set id stored; background recalculation when the set changes

## D9 · Sync engine

- [ ] D9.T1.S1 `SyncWorker`: cycle (7.1), triggers (2 s debounce, 5 min interval, network back, manual), one cycle at a time, cancellation
- [ ] D9.T1.S2 `ConnectivityMonitor`
- [ ] D9.T2.S1 Snapshot: start, pages, resume, complete, sweep, 410, type-order assertion (7.2)
- [ ] D9.T3.S1 Pull apply for every `op` (7.5), with rebase, version ordering and unknown types
- [ ] D9.T3.S2 Pull page atomicity: page and cursor in one transaction; missing-reference placeholders (4.7)
- [ ] D9.T3.S3 `410 CURSOR_EXPIRED` path, ack, status, grant and time updates (7.6)
- [ ] D9.T4.S1 Batch builder and freeze (7.3): one batch in flight, one mutation per record, limits, `base_version` at first send, stored exact body
- [ ] D9.T4.S2 Push result handling, every row of 7.4 including `duplicate`
- [ ] D9.T4.S3 Rejected changes: Discard (shadow restore, cascade cancel) and Fix and resend (new mutation id)
- [ ] D9.T4.S4 Transport failures and batch rebuild rules
- [ ] D9.T5.S1 Conflict flows: `conflict_queued` keeps local values; pulled outcomes restore or replace them
- [ ] D9.T5.S2 Issue views (7.7) and `sync:state` precedence (7.8)
- [ ] D9.T6.S1 Multi-device scenarios: two app instances with separate data folders against the mock; offline edits for "3 days" (time travel), reconnect, sync in both orders
- [ ] D9.T6.S2 Interruption matrix (7.9), every row
- [ ] D9.T6.S3 Crash harness rerun with real commands and pull apply (5.7)

## D10 · Queries, bindings and developer console

- [ ] D10.T1.S1 Queries: dashboard counts by status from local visible data, match list with filters, sort, search and keyset pagination, form lookups
- [ ] D10.T1.S2 Scorecard read model: every BE §2 field, both innings, computed values with source and formula set, OG Bat as batting position, stub names
- [ ] D10.T2.S1 Binding framework (10.1): service registration, context, `AppError` mapping, Super Admin guard, DTO secret scan
- [ ] D10.T2.S2 Services `App`, `Auth`, `TwoFactor`, `Device`, `Reference`, `Master`, `Player`, `Team`, `Match`, `Innings`, `Sync`, `Settings`, `Recovery` (10.2)
- [ ] D10.T2.S3 Event emitter (10.3) with `data:changed` coalesced per 100 ms
- [ ] D10.T3.S1 Startup host, developer console and typed client layer (12.1)
- [ ] D10.T3.S2 `docs/bindings.md` generated from Go doc comments with an example call per method

## D11 · PDF

- [ ] D11.T1.S1 Library spike (11.4)
- [ ] D11.T1.S2 Layout primitives: measured text, wrap then shrink to 7 pt, tables with repeated headers and page breaks, keep-together blocks, grids
- [ ] D11.T2.S1 Scorecard template with every block of 11.3, in order
- [ ] D11.T2.S2 Edge fixtures from DS §15.5 and approved visual baselines
- [ ] D11.T2.S3 Export workflow (11.1) and `PdfService` binding: save dialog, filename cleaning, temp file and rename, plain errors
- [ ] D11.T2.S4 Status label, unsynced marker and formula footer

## D12 · Online operations and Super Admin

- [ ] D12.T1.S1 Lock acquire, release (push first, DA11) and admin transfer
- [ ] D12.T1.S2 Finalize with server validation and Super Admin override; admin reopen
- [ ] D12.T1.S3 Revision and record history views: local revisions merged with server history, de-duplicated by mutation id
- [ ] D12.T2.S1 Admin users, devices, sessions and 2FA reset (`AdminService`)
- [ ] D12.T2.S2 Admin access: grants, hides with cascade, effective access, visibility rebuild, ownership transfer, then an immediate sync
- [ ] D12.T2.S3 Admin reference data: create, update, activate, deactivate (no delete), then pull
- [ ] D12.T2.S4 Admin review queue: list, field-by-field diff, accept, reject, merge (merge fields pass local rules)
- [ ] D12.T3.S1 Own devices, 2FA management and settings operations through bindings

## D13 · Reports

- [ ] D13.T1.S1 `upca-cli seed-fake`: a small hand-checked dataset and `--large` (10,000 matches)
- [ ] D13.T1.S2 Report queries for every `ReportService` method: SQL `GROUP BY` for sums and counts, formulas for every derived figure, only matches where `stats.match_counts` is true
- [ ] D13.T1.S3 `ReportService` bindings and filters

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
