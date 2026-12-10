# UPCA Cricket Summary — Go + Wails 3 Desktop Build Prompt

Dec 10, 2026 · @digihub

## 0. Instructions to the coding agent

You are a senior Go and desktop engineer. Build the **application logic** of the **UPCA Cricket Summary by AP Sir** Windows desktop app with Go + Wails 3 + SQLite. The app is offline-first and syncs with the Laravel backend. Two things arrive later from the product owner and must be easy to plug in: the **UI design and screen flow** (Section 12) and the **cricket formulas** (Section 8). Build everything else completely now: storage, auth, sync, business rules, PDF engine, and a typed binding API the UI will call.

### 0.1 Source documents and their names in this prompt

| Short name | Document | Authority |
| --- | --- | --- |
| **BE** | *UPCA Cricket Summary — Laravel Backend Build Prompt* (Dec 10, 2026) | Data model, field names, API contract, sync protocol, auth contract. Cited as BE §8.4. |
| **DS** | *UPCA Cricket Summary – Go + Wails 3 Desktop Application Development Specification* | Desktop behaviour: offline, durability, backup, PDF, security, performance. Cited as DS §5.3. |
| **This prompt** | Reconciles BE and DS and defines the desktop design | Wins only where BE and DS are silent or conflict. Every such point is listed in Section 1. |
| Backend repo artefacts | `docs/api.md`, the Scramble OpenAPI export, `docs/client-samples/offline_grant_verify.go` + fixture grant, published offline-grant public keys | Use the real files once the backend team publishes them. Until then, build against the contract in BE and the mock server (D5.T1.S2). |

### 0.2 How to use this document

1. Read the whole document once before writing code.
2. Create `docs/` in the repo and copy Sections 1–12 into: `decisions.md`, `architecture.md`, `auth.md`, `local-db.md`, `durability.md`, `write-path.md`, `sync.md`, `FORMULAS.md`, `api-integration.md`, `bindings.md`, `pdf.md`, `ui-placeholder.md`.
3. Create `docs/CHECKLIST.md` from Section 13. Every subtask is one checkbox line with its ID, for example `- [ ] D9.T3.S2 Pull page apply`. Desktop IDs start with **D** so they never clash with backend IDs (P…).
4. Create `docs/OPEN_QUESTIONS.md` (copy Section 1.3), `docs/DECISIONS.md`, and `docs/BACKEND_GAPS.md`. A backend gap is anything the desktop needs that BE does not provide. Record it, work around it with the mock server, and never invent server behaviour silently.
5. Work through Section 13 strictly in order. A phase starts only when every subtask of the phases it depends on is ticked.

### 0.3 Non-negotiable rules

- **Data safety beats speed.** A local write is reported as successful to the UI only after its SQLite transaction has committed with `synchronous = FULL`. Never relax durability for benchmarks.
- **One local write path.** Every change goes through one Go command in `internal/core`. The command runs in one SQLite transaction that writes the rows, bumps local metadata, appends the outbox mutation and, for the match aggregate, appends a local revision. Bindings call commands. React never writes and never sees SQL.
- **The server is the authority.** Server-computed values (innings caches, `display_name`, versions) replace local values when they arrive. Local calculations only fill the gap until the next sync.
- **All cricket arithmetic lives in `internal/formulas`.** No total, rate, average or consistency sum is computed anywhere else in Go or React. A test fails the build if it finds such code elsewhere (D4.T1.S4).
- **No hard-coded option lists.** Dismissal types, bowling types, categories, result types, zones and districts come from the local reference tables, which sync fills.
- **Secrets never leave Go.** Tokens, the offline grant, the TOTP secret and the device private key live in Windows Credential Manager or in Go memory. Never in SQLite, files, logs, events or binding results.
- **Client-generated UUIDv7** for every new record and mutation. A mutation is frozen after its first send attempt.
- **Never advance the sync cursor** before the page is committed. **Never mark a mutation synced** before the server returns its result.
- **No destructive automatic resets.** Delete local data only on an explicit server wipe instruction or a `revoke` change, as BE defines them.
- **Do not redesign the backend contract.** Names, types, codes and endpoints match BE exactly. Gaps go to `BACKEND_GAPS.md`.
- **Do not build the final UI.** Build the binding contract and the developer console (Section 12) only.
- **Do not silently change this design.** Write the change and its reason in `DECISIONS.md` first.
- If something is ambiguous and a wrong guess is costly, add it to `OPEN_QUESTIONS.md`, pick the safest reversible option, note it, and continue.

### 0.4 The loop for every subtask

A subtask is **not done because its code is written**. It is done when its checks pass.

1. **Understand.** Re-read the subtask, its Done-when and Verify lines, and the sections it cites. Write one line under the subtask in `CHECKLIST.md` saying what done means.
2. **Write the tests first** where practical. Name Go tests after the subtask: `TestD9T3S2_PullAppliesPageAtomically`. Name Vitest suites the same way.
3. **Implement** the smallest change that satisfies the criteria.
4. **Run the gate:**
   - `go vet ./...` and `golangci-lint run` (staticcheck, gosec, errcheck, revive enabled)
   - `go test ./... -run D9T3S2` for the subtask, then the full `go test ./...`
   - `go test -race ./...` in the Linux CI job (the race detector needs CGO, so the Windows job runs without it)
   - When bindings changed: `wails3 generate bindings`, then `git diff --exit-code frontend/bindings`
   - When frontend changed: `pnpm -C frontend typecheck && pnpm -C frontend lint && pnpm -C frontend test`
   - When app wiring changed: `wails3 task build` produces a runnable `.exe`
5. **Run the subtask's own Verify checks** from Section 13 exactly as written, including manual ones (launching the app, killing the process, reading a SQLite file).
6. **If anything fails:** find the cause, fix it, and go back to step 4. Never weaken or delete a test to make it pass unless the test contradicts this design; if it does, record that in `DECISIONS.md`.
7. **Only when everything passes:** tick the box, add one line of evidence (for example `✔ 14 tests, lint clean, killed process mid-write 20 times, 0 corrupt DBs`), and commit as `D9.T3.S2: <summary>`.

**Phase gate** at the end of every phase: full Go and frontend suites green, lint clean, `wails3 task build` succeeds, the app launches on Windows, `upca-cli db check` reports a healthy database (from D2 on), and every row of the phase is ticked with evidence. Fix anything that slipped before starting the next phase.

### 0.5 Tooling baseline

| Item | Choice |
| --- | --- |
| Go | Latest stable Go at project start (1.26 or newer), pinned with the `toolchain` line in `go.mod` |
| Desktop framework | Wails v3, latest stable 3.0.x, pinned to an exact version; `@wailsio/runtime` npm package at the same version |
| Frontend | React 19 + TypeScript (`strict`) + Vite, pnpm. UI libraries are chosen later with the owner's UI spec |
| Local database | SQLite 3.45+ via `modernc.org/sqlite` (pure Go, no CGO), using its online Backup API. Pin `modernc.org/libc` to the exact version the driver's `go.mod` names. Spike D2.T1.S1 confirms the choice; the fallback is `github.com/ncruces/go-sqlite3` |
| SQL access | `sqlc`-generated typed queries + a small hand-written transaction layer. No ORM |
| Migrations | Embedded `.sql` files and a custom runner (D2.T2.S1) |
| IDs | `github.com/google/uuid` (`NewV7`); UUIDv5 only to check deterministic reference ids |
| Crypto | `crypto/ed25519`, `golang.org/x/crypto/nacl/box`, `crypto/hmac` + `crypto/sha1` for TOTP (RFC 6238, own implementation with RFC test vectors) |
| Secure storage | Windows Credential Manager via `github.com/danieljoos/wincred` (per-user, DPAPI-protected) behind a `SecretStore` interface |
| HTTP | `net/http` with a tuned `Transport`, HTTP/2, gzip both ways |
| Logging | `log/slog` JSON handler + `gopkg.in/natefinch/lumberjack.v2` rotation + a redacting handler |
| PDF | Chosen in spike D11.T1.S1 from `github.com/johnfercher/maroto/v2`, `github.com/signintech/gopdf`, `github.com/go-pdf/fpdf` |
| Tests | `go test` + `github.com/stretchr/testify/require`, `go.uber.org/goleak`; Vitest for frontend logic |
| Quality | `golangci-lint`, ESLint, Prettier |
| Packaging | Wails Taskfile build, NSIS installer with the WebView2 Evergreen bootstrapper |
| Target | Windows 10 22H2 and Windows 11, x64. macOS and Linux are not shipped, but nothing Windows-only leaks outside `internal/platform` |

## 1. Decisions, assumptions and open questions

The owner confirmed the decisions in 1.1. The assumptions in 1.2 resolve gaps between BE and DS, and the agent builds on them unless the owner says otherwise. The questions in 1.3 do not block the build.

### 1.1 Confirmed by the product owner

| # | Topic | Decision |
| --- | --- | --- |
| O1 | Scope | By the end, the app has every feature BE offers a User and the Super Admin: viewing, data entry for masters, players, teams, matches and full scorecards, PDF, reports, sync and admin work. **This prompt builds all of that logic now.** |
| O2 | UI design and flow | The owner writes the UI design and screen flow later. Until then the agent builds the binding API and a plain developer console only (Section 12). |
| O3 | Formulas | The owner supplies the cricket formulas later. The agent builds a pluggable formula engine with **provisional** defaults taken from BE §9.4 and §9.9 (Section 8). |
| O4 | Super Admin features | All four groups: conflict review queue (with reopen and lock transfer); users, devices, password and 2FA reset; access grants, hides and ownership transfer; reference data editing. |
| O5 | Platform | Windows only in v1. |
| O6 | Reports | Computed locally from SQLite with the formula engine. They work offline and cover only what the user's device holds. |
| — | Inherited from BE | D1 roles, D2–D5 visibility, D6 field-level last write wins, D7 match locks and review queue, D8 match change history, A1–A10 assumptions. |

### 1.2 Desktop design assumptions (agent builds on these)

| # | Assumption | Why |
| --- | --- | --- |
| DA1 | **Every data write goes through the outbox and `POST /sync/push`, online or offline.** REST write endpoints for masters, players, teams, matches and scorecard sections are not used by the desktop. | One write path on the desktop mirrors BE's one write path. Online, a push runs within 2 seconds of the commit, so the user sees no difference. |
| DA2 | **Online-only operations** call REST directly and are never queued: login, refresh, logout, 2FA management, offline-secret provisioning, password change, device management, finalize, lock acquire / release, and every Super Admin operation. Each shows "Needs a connection" when offline. | These need an immediate server decision, and queuing them offline would mislead the user. |
| DA3 | **The device never computes visibility.** It holds exactly what snapshot and pull sent and uses each record's `_access` block for edit rights. A record created locally and not yet pushed is `owner`, `edit`. Stubs are read-only. | BE's `visibility_index` is the single source of truth. |
| DA4 | **Mutation coalescing.** A record has at most one *unsent* mutation. New edits fold into it. A create followed by edits stays one create. A create followed by a delete before any send removes both. | Cuts conflicts and respects BE §8.8: a mutation is frozen only from its first send attempt. |
| DA5 | **`base_version` is fixed at first send**, from the record's last server-confirmed version. Only one push batch is in flight at a time, and a batch holds at most one mutation per record. | Prevents a lock holder's own second edit from becoming a `stale_base` conflict (BE §8.6). |
| DA6 | **Shadow copies.** When a record first becomes dirty, its last server-confirmed state is saved in `row_shadows`. Discarding a rejected change restores the shadow. | Rejected edits must be reversible without a connection. |
| DA7 | **Server values win on arrival.** Innings caches, `display_name`, `name_seq` and `version` from the server overwrite local values. Local formula results go into `local_calc` columns and are shown only while the row is dirty. | BE: never trust client totals. |
| DA8 | **One database per app user** at `%LOCALAPPDATA%\UPCA\CricketSummary\users\<user_id>\upca.db`. One user is signed in at a time. The device UUID belongs to the Windows profile install. | Signing in as another user must never show the previous user's data. Local, not roaming, app data keeps SQLite off network profiles. |
| DA9 | **Local validation mirrors BE hard rules** (BE §9.5) for instant offline feedback. Consistency checks run through the formula engine and show as warnings. The server stays the final judge. | Offline scorers need immediate feedback. |
| DA10 | **Trusted time** = last `meta.server_time` plus elapsed monotonic time since it was received, persisted with a high-water mark (Section 3.6). | Stops clock rollback from extending offline access. |
| DA11 | Releasing a match lock first pushes every pending mutation of that match and refuses if any remain. | Otherwise the pending edits would arrive after release as `match_locked` conflicts. |
| DA12 | Reference data reaches the device only by sync. The installer ships no seed data. Data entry is disabled until the first snapshot completes. | BE's deterministic UUIDv5 ids then match by construction. |
| DA13 | The app runs as a single instance. A second launch focuses the first window. | Two processes writing one database and one outbox is a data-safety risk. |

### 1.3 Open questions (non-blocking; defaults in brackets)

- **Q-D1 Formulas.** Every formula in Section 8 awaits the owner. \[Provisional set `be-v1` from BE §9.4 and §9.9; 2 decimal places, round half away from zero.\]
- **Q-D2 UI design and flow.** \[Developer console only, Section 12.\]
- **Q-D3 Name script.** Will player, team or ground names be written in Devanagari? \[No. PDF embeds Noto Sans for Latin text. Devanagari needs complex text shaping and would change the PDF library choice.\]
- **Q-D4 Logo.** The official UPCA logo file (SVG, or PNG of at least 1024 px) and permission to use it. \[Text placeholder; never an imitation of the logo.\]
- **Q-D5 Code signing.** Is a Windows code-signing certificate available? \[Unsigned builds; the signing step exists in the build and is skipped when no certificate is configured.\]
- **Q-D6 Updates.** How does a user get a new version after a 426? \[No auto-update in v1. The app shows the server's message and a download link if BE provides one; see `BACKEND_GAPS.md`.\]
- **Q-D7 Encryption at rest.** Should the local database be encrypted? \[No. Windows account security and BitLocker are relied on. SQLCipher would need CGO.\]
- **Q-D8 Backup retention.** \[Hourly while data changes, keep 24; daily, keep 14; before each migration, keep 5; manual backups kept until the user deletes them.\]
- **Q-D9 PDF page.** \[A4 portrait; one innings block per page; tables continue across pages with repeated headers.\]
- **Q-D10 Language.** \[English UI only.\]
- **Inherited from BE:** Q1 (bowler runs include wides and no-balls) is now a formula choice; Q2 (`innings_overs` optional) is supported; Q3 (email scorecard) is covered by local PDF export; Q5 (30-day offline limit) is read from the grant, never hard-coded.

## 2. Architecture

One Go process owns every important job: storage, auth, sync, rules, formulas and PDF. React is a view. It calls typed Go services through Wails bindings and reacts to Go events. Background workers sync, back up and checkpoint without blocking the UI.

&#91;embedded content: desktop architecture · layers inside one Go process\]

Calls only go down the layers. The highlighted formula engine is the part the owner's formulas replace.

### 2.1 Layers and their jobs

| Layer | Package | Responsibility | Must not |
| --- | --- | --- | --- |
| Bindings | `internal/bindings` | Wails services. Decode input DTOs, call a command or query, map errors to `AppError`, return DTOs | Hold business rules, open transactions, return secrets |
| Commands | `internal/core/...` | One user operation in one SQLite transaction: validate (rules), write rows, coalesce outbox, write local match revision, recompute local calcs, then nudge the sync worker | Call the network |
| Online operations | `internal/core/online` | Wrap REST calls that must succeed on the server first (DA2), then apply the server result locally in one transaction | Queue anything in the outbox |
| Queries | `internal/query` | Read models: dashboard, lists, scorecard view, lookups. Paginated, indexed, one query per list | Write |
| Rules | `internal/rules` | BE §9.5 hard rules, dismissal rules, roster and squad limits, overs notation. Pure functions over plain structs | Do IO; compute statistics (that is `formulas`) |
| Formulas | `internal/formulas` | Every cricket calculation, versioned and swappable (Section 8). Pure | Do IO |
| Sync | `internal/sync/...` | Snapshot, push, pull, ack, conflict bookkeeping, status | Bypass `store` transactions |
| API client | `internal/apiclient` | Typed REST for every BE endpoint the desktop uses (Section 9): envelope, headers, gzip, retries, error codes | Know about SQLite |
| Auth | `internal/auth/...` | Device identity, login, 2FA, token refresh, offline grant, offline TOTP, startup unlock | Store secrets anywhere but `SecretStore` |
| Store | `internal/store` | Open, pragmas, migrations, sqlc queries, transaction helper, backup, integrity, recovery | Contain business rules |
| Platform | `internal/platform` | Windows specifics: paths, Credential Manager, single instance, power and session events | Leak Windows types outside the package |
| Reports | `internal/reports` | SQL aggregation + formula engine | Load full match records into memory |
| PDF | `internal/pdf` | Scorecard PDF from a query read model | Read SQLite directly |
| Clock | `internal/clock` | Trusted time, high-water mark, rollback detection | Trust the wall clock alone |

### 2.2 Folder layout

```text
cmd/
  upca/                 main.go: builds the Kernel and runs the Wails app
  upca-cli/             support tool: db check | backup | restore | outbox dump | grant inspect | seed-fake | bench
internal/
  app/                  Kernel, lifecycle, worker supervisor, config, shutdown
  platform/             paths, secretstore (wincred), singleinstance, power events (all *_windows.go + fakes)
  logging/              slog setup, rotation, redaction
  clock/                trusted time
  store/
    db.go pragmas.go tx.go
    migrations/         0001_*.sql … (embedded)
    queries/            *.sql for sqlc
    gen/                sqlc output (generated, committed)
    backup/ integrity/ recovery/
  apiclient/            client.go envelope.go errors.go + one file per BE module
  auth/
    device/             device UUID, X25519 key pair
    session/            access token in memory, refresh rotation, request_id replay
    grant/              Ed25519 verify, key set, grant cache
    totp/               RFC 6238 verify, replay guard
    unlock/             startup state machine
  rules/                hard validation rules, dismissal rules, overs, limits
  formulas/
    registry.go         formula ids, interfaces, active set
    sets/be_v1/         provisional set from BE §9.4 and §9.9
    sets/owner_v1/      empty until the owner supplies formulas
    testdata/           golden fixtures per set
  core/
    outbox/ revisions/ locks/ calc/
    reference/ masters/ players/ teams/ matches/ innings/ sections/
    online/             REST-first operations, admin included
  query/                dashboard, lists, scorecard, lookups
  reports/
  sync/
    engine/ snapshot/ push/ pull/ apply/ conflicts/ status/
  pdf/
    layout/ fonts/ assets/
  bindings/             one Wails service per area (Section 10)
  testkit/              fake BE server, fixtures, builders, crash harness, FakeClock, FakeSecretStore
frontend/
  src/bindings/         generated by wails3 (committed, checked for drift)
  src/lib/              typed call wrappers, AppError decoding, event subscriptions
  src/devconsole/       developer console (Section 12)
build/                  Wails Taskfile, NSIS script, icons, Windows manifest, version info
docs/
```

### 2.3 Startup and background workers

The `Kernel` builds services in this order and fails soft at each step: paths → logging → single-instance lock → `SecretStore` → device identity → global settings → unlock state machine (Section 3.5). The user database opens only after unlock picks a user, so the splash screen never waits on SQLite for an unknown user.

| Worker | Trigger | Job |
| --- | --- | --- |
| `SyncWorker` (one goroutine, one cycle at a time) | 2 s after any committed command; every 5 min while online; network back; manual "Sync now" | Push then pull (Section 7). Emits `sync:state` events |
| `SessionKeeper` | 5 min before access-token expiry; after network back | `POST /auth/refresh`, store new grant |
| `ConnectivityMonitor` | Windows network-change events; `GET /health` every 30 s offline, backing off to 5 min | Sets online/offline state |
| `BackupWorker` | Hourly if data changed; daily; before migrations; manual | Online backup + verification (Section 5) |
| `CheckpointWorker` | Every 10 min and on idle; `TRUNCATE` at shutdown | WAL checkpoint |
| `GrantWatcher` | Every minute | Detects offline-grant expiry and clock rollback; locks the app when needed |

**Shutdown** (window close, Windows logoff, shutdown, or `WM_ENDSESSION`): stop accepting commands → wait up to 5 s for the running transaction → cancel the sync cycle (its state is safe by design) → `wal_checkpoint(TRUNCATE)` → close the database → flush logs. A kill at any point must still leave a consistent database (proved in D2.T4).

### 2.4 Errors crossing into the UI

Every binding returns either a result DTO or an `AppError`: `{code, message, details, retryable, needs_connection}`. Codes are one Go enum: every BE `error.code` (BE §10.1) plus local codes `LOCAL_VALIDATION`, `NEEDS_CONNECTION`, `NOT_READY` (no snapshot yet), `READ_ONLY` (stub, dependency, finalized), `DB_BUSY`, `DB_CORRUPT`, `DB_CONFIG_INVALID`, `SECURE_STORAGE_UNAVAILABLE`, `OFFLINE_GRANT_EXPIRED`, `CLOCK_ROLLBACK`, `TOTP_REQUIRED`, `REVIEW_REQUIRED` (a review-mode edit not yet confirmed), `INTERNAL`. Messages are plain English. No Go stack trace or SQL text ever reaches the UI.

### 2.5 Tunables (`internal/app/config.go`)

| Key | Default | Source |
| --- | --- | --- |
| `api.base_url` | set at build time with `-ldflags`; overridable in global settings for staging | — |
| `api.sync_schema_version` | 1 (sent as `X-Sync-Schema`) | BE §3.3 |
| `http.connect_timeout` / `request_timeout` / `push_timeout` | 10 s / 30 s / 60 s | — |
| `http.retry` | 5 tries, 1 s → 60 s exponential backoff with full jitter; honour `Retry-After` | BE §10.1 |
| `sync.push_debounce` | 2 s | DA1 |
| `sync.auto_interval` | 5 min | DS §10.7 |
| `sync.push_max_mutations` / `push_max_bytes` | 200 / 2 MB (before gzip) | BE §8.5 |
| `sync.pull_limit` / `snapshot_limit` | 500 / 1000 | BE §8.3–8.4 |
| `auth.refresh_before_expiry` | 5 min | BE §5.2 |
| `clock.rollback_tolerance` | 5 min | DA10 |
| `db.busy_timeout_ms` / `wal_autocheckpoint` | 5000 / 1000 pages | DS §5.3 |
| `backup.*` | per Q-D8 | Q-D8 |
| `ui.page_size_default` / `max` | 50 / 200 | BE §10.1 |

## 3. Authentication, secure storage and offline access

The desktop follows BE §5 exactly. A user logs in once per device. After that the app runs on a refresh session and, offline, on the Ed25519-signed offline grant, unlocked with a local TOTP code when the grant demands it. Every secret lives in Windows Credential Manager or in Go memory.

### 3.1 Secret inventory

Credential Manager target names use the prefix `UPCA.CricketSummary/`. Each entry is a small JSON blob, checked to stay under the 2,560-byte Credential Manager limit.

| Entry | Contents | Written | Deleted |
| --- | --- | --- | --- |
| `device/identity` | `device_uuid`, X25519 private key, public key | First launch on this Windows profile | Never (survives logout and reinstall) |
| `app/grant_keys` | Offline-grant public keys fetched from `GET /auth/keys` with their `kid` and expiry | After each successful fetch over TLS | Replaced on fetch |
| `user/<user_id>/session` | Refresh token, `session_id`, server `device_id`, `refresh_expires_at`, pending refresh `{request_id, old_token_hash, started_at}` | Login, refresh, password change | Logout, revoke, wipe |
| `user/<user_id>/grant` | Latest offline grant (compact string) | Login, refresh, every sync response that carries one | Logout, revoke, wipe |
| `user/<user_id>/totp` | TOTP secret (base32), `secret_version`, algorithm, digits, period | Offline-secret provisioning | 2FA disabled, version change, logout, wipe |
| `user/<user_id>/timeguard` | Last server time and matching wall time, wall-clock high-water mark, last known skew, last used TOTP step, failed-code counter and lockout end | Every sync, every minute while running, every TOTP attempt | Wipe |
| *(memory only)* | Access token and its expiry | Login, refresh | Process exit, logout |

The `SecretStore` interface (`Get`, `Put`, `Delete`, `List(prefix)`) has a Windows implementation and an in-memory fake for tests. If Credential Manager fails, the app shows `SECURE_STORAGE_UNAVAILABLE` and never falls back to a file.

Public keys are not secret, but a key added by an attacker would let them sign their own grant. So fetched keys are stored only in Credential Manager, and the keys compiled into the binary are always trusted.

### 3.2 Device identity

- On first launch, generate `device_uuid` (UUIDv7) and an X25519 key pair with `box.GenerateKey(crypto/rand.Reader)`. Store both in `device/identity`.
- `public_key` is sent as standard base64 of the 32 raw bytes (BE §10.3). The private key never leaves `internal/auth/device`.
- The device `name` defaults to the Windows computer name; `platform` is always `windows`; `os_version` comes from `RtlGetVersion`; `app_version` is the build version.

### 3.3 Login (online only)

1. `POST /auth/login` with `identifier`, `password` and the `device` block. The client trims the identifier and otherwise leaves normalisation to the server (BE §5.1).
2. **Tokens returned:** store the session and grant, keep the access token in memory, record `meta.server_time` in the time guard, store `user` (roles, permissions, flags) in the user database, and set `last_user_id` in global settings.
3. **`two_factor_required: true`:** show the code step and call `POST /auth/2fa/challenge` with `challenge_token` and either `code` or `recovery_code`. `410 CHALLENGE_EXPIRED` restarts the login.
4. **`must_change_password: true`:** only the change-password operation and logout are allowed (BE §5.6).
5. **`409 DEVICE_LIMIT_REACHED`:** show the returned device list. BE gives no way to revoke a device before login, so the user must revoke one from another device or ask the Super Admin. Record this in `BACKEND_GAPS.md`.
6. **`401 INVALID_CREDENTIALS`, `403 ACCOUNT_DISABLED`, `429 RATE_LIMITED`:** show the matching message; for 429 show the `Retry-After` wait.
7. **Open the user database** (create and migrate it if new). If no completed snapshot exists, start the initial snapshot (Section 7.2).
8. **Offline 2FA provisioning:** if the user has 2FA and the device has no TOTP secret for the grant's `totp_secret_version`, ask for a fresh code from a *later* 30-second step than the one used at the challenge (BE replay protection rejects the same step). Call `POST /auth/2fa/offline-secret`, open `sealed_secret` with `box.OpenAnonymous` using the device key pair, and store it with its version. Until this succeeds, offline unlock is impossible, and the app says so.

### 3.4 Session and refresh

- `SessionKeeper` refreshes 5 minutes before access-token expiry. A request that gets `401 UNAUTHENTICATED` triggers one refresh and one retry. Refresh is **single-flight**: concurrent callers wait for the same result.
- **Interrupted refresh (BE §5.2).** Before sending, write `{request_id, old_token_hash, started_at}` into the session entry. Send `refresh_token`, `request_id` and `device_uuid`. On success, write the new token and clear the pending marker. If the response is lost or the app dies, retry with the **same old token and same `request_id`**, but only within 100 seconds of `started_at` (the server replays for 120 s). After 100 s with no result, do not retry: require login, keep all local data, and log `REFRESH_OUTCOME_UNKNOWN`. Retrying later would look like token theft and revoke the session.
- Every login, refresh, challenge and sync response may carry a new offline grant. Verify it (3.6) before storing it; never replace a valid grant with an invalid one.

| Server answer | Desktop action |
| --- | --- |
| `401 SESSION_REVOKED`, `wipe: false` | Delete session, grant and TOTP entries; show login; keep the database |
| `401 SESSION_REVOKED`, `wipe: true` | Run the wipe procedure (3.8) |
| `401 REFRESH_REUSED` | Same as revoked without wipe |
| `403 ACCOUNT_DISABLED` | Lock the app; keep data until a wipe is ordered |
| `403 PASSWORD_CHANGE_REQUIRED` | Allow only change password and logout |
| `426 CLIENT_UPGRADE_REQUIRED` | Block sync; data entry continues locally; show the upgrade message |
| Network failure | Stay in the current state; `ConnectivityMonitor` retries |

### 3.5 Startup unlock

The startup state machine runs behind the splash screen and never blocks the UI thread. Each state emits `auth:state` (Section 10).

1. **No `last_user_id`, or no session entry** → `LOGIN_REQUIRED`.
2. **Online** (a `GET /health` answers within 3 s) → refresh. Success → `READY` (no TOTP prompt online). Each failure follows the table in 3.4. A network error falls through to step 3.
3. **Offline** → verify the stored grant (3.6). Invalid or missing → `LOGIN_REQUIRED` with local data kept. Expired → `CONNECT_TO_CONTINUE` (BE §5.4). Clock rollback → `CONNECT_TO_CONTINUE` with the reason.
4. Grant valid, `offline_unlock = totp_on_start` and `two_factor_enabled` → `TOTP_REQUIRED`. A missing or out-of-date secret → `CONNECT_TO_CONTINUE` with "Connect once to refresh your authenticator setup".
5. TOTP verified, or not required → open the database → `READY_OFFLINE`.

The prompt appears on **every launch**, including after a restart. A local TOTP success unlocks local use only. It is never presented as a server login, and sync still needs a valid refresh session.

### 3.6 Offline grant verification

The grant is `base64url(payload_json) . base64url(signature)`, signed over the exact payload bytes. BE's sample `docs/client-samples/offline_grant_verify.go` and its fixture are the source of truth; the desktop test suite must verify that fixture byte for byte.

All of these must hold, or the grant is rejected:

1. The signature verifies with `ed25519.Verify` under a key whose `kid` matches, from the embedded keys or `app/grant_keys`.
2. `user_id` equals the selected user; `device_id` and `session_id` equal the stored session entry.
3. `issued_at` ≤ trusted now + 5 min, and trusted now < `offline_until` (3.7).
4. `roles` and `two_factor_enabled` are taken from the grant, not from the database, while offline.

A changed byte, an unknown `kid`, or a payload that does not parse is rejected and logged as `GRANT_INVALID`, without the grant contents.

### 3.7 Trusted time and clock rollback

- After every server response with `meta.server_time`, store that time, the wall time and the skew (server − wall).
- While running, raise the wall-clock high-water mark every minute and at shutdown. Inside one run, Go's monotonic clock detects jumps.
- **Offline trusted now** = max(wall now, high-water mark). If wall now is more than 5 minutes behind the high-water mark, the clock was rolled back: refuse offline access with `CLOCK_ROLLBACK` until the app reconnects. Local data is kept.
- If the skew exceeds 2 minutes while online, tell the user Windows' clock is wrong. Offline TOTP checks use wall now + last known skew, so a wrong clock does not lock a user out.

### 3.8 Offline TOTP and wipe

**TOTP check** (RFC 6238; SHA-1, 6 digits, 30 s, as the provisioning response says):

- Accept the current step ±1 step, compared in constant time.
- Reject any step ≤ the last used step (replay). Persist the new last used step **before** unlocking.
- After 5 wrong codes, lock for 30 s, doubling up to 15 min. The counter and lockout persist across restarts.
- Recovery codes are refused offline with "Recovery codes need a connection".
- If the grant's `totp_secret_version` differs from the stored secret's, delete the secret and require reconnection. If the grant says 2FA is off, delete any stored secret.

**Wipe procedure** (only on `wipe: true`), resumable after a crash:

1. Write `wipe_pending = <user_id>` to global settings.
2. Close the user database and delete the user's folder: database, `-wal`, `-shm` and backups.
3. Call `POST /devices/wipe-confirm` with the refresh token and `device_uuid` (best effort; retried at next launch while the token is still held).
4. Delete every `user/<user_id>/` secret.
5. Clear `wipe_pending`.

On launch, a non-empty `wipe_pending` resumes at step 2 before anything else runs.

### 3.9 Other account operations

- **Logout** (`POST /auth/logout` when online): delete the session, grant and TOTP entries; keep the database. If the outbox has unsent mutations, warn first: they stay on this device and are sent the next time the same user logs in here.
- **Logout everywhere** (`POST /auth/logout-all` with password), **change password** (`POST /auth/password/change`, then store the fresh tokens), **forgot / reset password** (show `503 FEATURE_DISABLED` as "Ask your administrator") are online only.
- **2FA management** (`GET /auth/2fa`, setup, confirm, disable, regenerate recovery codes) is online only. After confirm, immediately run offline provisioning (3.3 step 8). Recovery codes are shown once and never stored.

## 4. Local SQLite database

The local database mirrors every BE table a device can receive, with **the same table names, column names, ids, enum codes and nullability**, plus a few local columns and local operational tables. All reads in normal use come from SQLite; the network is used only for sync and online-only operations.

### 4.1 Conventions

- One database file per app user (DA8). Pragmas and durability rules are in Section 5.
- Every table is `STRICT`. Every enum is `TEXT` with a `CHECK (col IN (…))` listing BE's values. Every BE `CHECK` and `UNIQUE` that SQLite can express is copied (slot ranges, `team_a_id <> team_b_id`, milestone multiples of 50, `UNIQUE (team_id, slot)` and so on).
- Foreign keys are declared `DEFERRABLE INITIALLY DEFERRED`, with `ON DELETE CASCADE` for aggregate children (innings → match, batting entry → innings, …) and `RESTRICT` elsewhere. `PRAGMA foreign_keys = ON` always.
- Columns that point at server-only tables (`owner_user_id`, `created_by`, `updated_by`, `*_device_id`, `finalized_by`, `locked_by_user_id`) are stored as received **without** a foreign key.
- Ids are stored exactly as the server sends them. New local rows get UUIDv7 from Go, never from SQLite.
- Soft delete: a local delete sets `deleted_at` and hides the row from queries. The row is hard-deleted (children cascade) when the server's `delete` change arrives.
- Times: dates `YYYY-MM-DD`, times `HH:MM`, timestamps ISO 8601 UTC with `Z`, all as received, so round trips are byte-identical.
- Overs are never stored as decimals: `legal_balls` and `at_balls` are integer balls (BE §9.1).
- `docs/local-db.md` holds the full DDL, a Mermaid ER diagram generated from the migrations, and the type map below.

### 4.2 Type mapping

| BE / MySQL | SQLite (STRICT) | Rule |
| --- | --- | --- |
| `CHAR(36)` UUID | `TEXT` | `CHECK (length(col) = 36)` |
| `VARCHAR(n)`, `TEXT` | `TEXT` | Length checked in Go rules, not SQL |
| `TINYINT`, `SMALLINT`, `INT`, `BIGINT` | `INTEGER` | Range `CHECK`s copied from BE |
| `BOOLEAN` | `INTEGER` | `CHECK (col IN (0, 1))` |
| `ENUM(…)` | `TEXT` | `CHECK (col IN (…))` with BE's exact values |
| `DATE` | `TEXT` | `YYYY-MM-DD` |
| `TIME` | `TEXT` | `HH:MM` as the API sends it |
| `TIMESTAMP(6)` | `TEXT` | ISO 8601 UTC with `Z`, microseconds kept |
| `JSON` | `TEXT` | `CHECK (json_valid(col))` |
| Integer balls (`legal_balls`, `at_balls`) | `INTEGER` | Never decimal overs |

### 4.3 Mirrored tables

Columns are exactly those of BE §6.3–6.7 and §6.1 (syncable columns and `field_clock` included), plus the local columns in 4.4.

| Group | Tables | Notes |
| --- | --- | --- |
| Reference | `zones`, `districts`, `competition_categories`, `player_types`, `batting_styles`, `bowling_types`, `dismissal_types`, `result_types` | Read-only for Users. Keep inactive rows; old records stay valid |
| Masters | `tournaments`, `grounds`, `umpires`, `referees`, `scorers` | Scoped roots |
| Players | `players`, `player_bowling_types` | `display_name`, `name_seq`, `dedupe_key` come from the server; a local create shows `name` until the push result returns the real `display_name` (BE §9.6 step 8) |
| Teams | `teams`, `team_players` | `team_players` rows are hard-deleted on the server; the `delete` change removes them locally |
| Matches | `matches`, `match_squads`, `innings`, `batting_entries`, `batting_milestones`, `bowling_entries`, `fall_of_wickets`, `innings_milestones`, `innings_overs` | Innings cache columns (`runs_by_bat`, `extras_total`, `grand_total`, `computed_wickets`, `totals_computed_at`) are stored as received and never written by local code |
| Conflicts | `sync_conflicts` | Only this user's rows, as sync delivers them (BE §8.3 last snapshot type) |
| History | `match_revisions` | A read cache filled from `GET /matches/{id}/revisions` when online. BE does not sync revisions; recorded in `BACKEND_GAPS.md` |

**Not mirrored** (server-only): `users` (except the signed-in user's profile, 4.5), `devices`, `device_sessions`, `refresh_tokens`, `personal_access_tokens`, 2FA tables, `login_challenges`, `access_grants`, `visibility_blocks`, `visibility_index`, `player_name_counters`, `sync_sequence`, `change_log`, server sync tables and `audit_logs`. Super Admin screens fetch users, grants, hides and the review queue on demand and keep them in memory only.

### 4.4 Local columns on every mirrored table

| Column | Type | Meaning |
| --- | --- | --- |
| `l_sync_state` | `TEXT` `CHECK IN ('synced','pending','in_flight','conflict','rejected')` | Derived from the outbox; kept on the row for fast list badges |
| `l_access_level` | `TEXT` `CHECK IN ('view','edit')` | From the record's `_access.level`; `edit` for unsynced local creates |
| `l_access_reason` | `TEXT` `CHECK IN ('owner','grant','dependency','stub','local')` | From `_access.reason`; `local` for unsynced creates |
| `l_is_stub` | `INTEGER` `CHECK IN (0,1)` | 1 = stub (only `id` and `display_name` or name are meaningful); read-only |
| `l_dirty_fields` | `TEXT` JSON array | Fields changed locally and not yet confirmed |
| `l_updated_at` | `TEXT` | Last local change time |

`innings` also gets `l_calc TEXT` (JSON of every formula output for that innings) and `l_calc_formula_set TEXT` (the formula set id that produced it). Section 8.5 says when each is shown.

A stub received from the server is stored in the same table with `l_is_stub = 1` and its non-key columns at neutral defaults. The partial `CHECK`s of the full row are written so stubs pass (`CHECK (l_is_stub = 1 OR <rule>)`).

### 4.5 Local operational tables

```text
schema_migrations   version INTEGER PK, name TEXT, checksum TEXT, applied_at TEXT, app_version TEXT

local_user          id TEXT PK, phone, username, name, roles JSON, permissions JSON,
                    two_factor_enabled INTEGER, must_change_password INTEGER, updated_at

app_settings        key TEXT PK, value JSON, updated_at          -- per-user, non-secret

sync_state          id INTEGER PK CHECK (id = 1),
                    server_device_id, schema_version,
                    last_pulled_seq, last_acked_seq, server_seq_seen, oldest_retained_seq,
                    snapshot_id, snapshot_cursor_seq,
                    snapshot_status CHECK IN ('none','running','complete'),
                    snapshot_progress JSON              -- {resource_type: last after_id}
                    snapshot_started_at, snapshot_expires_at, snapshot_completed_at,
                    last_push_at, last_pull_at, last_success_at,
                    last_error_code, last_error_at, consecutive_failures

outbox              mutation_id TEXT PK                  -- UUIDv7, the idempotency key
                    seq INTEGER NOT NULL UNIQUE          -- local creation order
                    resource_type, resource_id, root_type, root_id
                    op CHECK IN ('create','update','delete')
                    fields JSON NULL                     -- null for delete; merged while unsent
                    base_version INTEGER NULL            -- fixed at first send (DA5)
                    client_changed_at TEXT               -- latest edit; frozen at first send
                    status CHECK IN ('pending','in_flight','applied','merged','conflict_queued',
                                     'rejected','deferred','access_removed','cancelled')
                    batch_id NULL, first_sent_at NULL, last_attempt_at NULL, attempts INTEGER DEFAULT 0,
                    next_attempt_at NULL, result JSON NULL, resulting_version NULL,
                    error_code NULL, error_details JSON NULL, created_at, updated_at
                    INDEX (status, seq), INDEX (resource_type, resource_id, status), INDEX (root_id, status)

push_batches        batch_id TEXT PK, mutation_ids JSON, body_sha256 TEXT,
                    status CHECK IN ('in_flight','completed'), attempts, created_at, last_attempt_at, completed_at

row_shadows         resource_type, resource_id, version, record JSON, saved_at
                    PRIMARY KEY (resource_type, resource_id)

local_revisions     id INTEGER PK AUTOINCREMENT, match_id, entity_type, entity_id,
                    operation CHECK IN ('create','update','delete'),
                    changed_fields JSON, before JSON NULL, after JSON NULL,
                    user_id, device_id, mutation_id, created_at
                    -- BEFORE UPDATE / BEFORE DELETE triggers RAISE(ABORT): append-only

sync_failures       id INTEGER PK AUTOINCREMENT, occurred_at,
                    phase CHECK IN ('refresh','snapshot','push','pull','ack','status'),
                    http_status NULL, error_code, message, retryable INTEGER, details JSON

missing_refs        resource_type, resource_id, referenced_by_type, referenced_by_id, first_seen_at
                    PRIMARY KEY (resource_type, resource_id, referenced_by_type, referenced_by_id)

backup_catalog      id TEXT PK, path, kind CHECK IN ('hourly','daily','pre_migration','manual','pre_restore'),
                    created_at, size_bytes, sha256, schema_version, app_version, verified_at, verify_result

recovery_events     id INTEGER PK AUTOINCREMENT, occurred_at, kind, details JSON
```

`backup_catalog` and `recovery_events` are conveniences. The source of truth for backups is the JSON manifest written next to each backup file, and recovery events are also written to `recovery.log` in the data folder, because the database itself may be the broken part.

**Global settings** (not per user) live in `%LOCALAPPDATA%\UPCA\CricketSummary\settings.json`: `last_user_id`, `wipe_pending`, API base-URL override, log level, window placement. It is written atomically: temp file, `fsync`, rename.

### 4.6 Indexes for local queries

Copy BE's indexes, then add what the local screens need: `matches (match_date DESC)`, `matches (status, match_date)`, `matches (tournament_id, match_date)`, `matches (zone_id, match_date)`, `players (display_name COLLATE NOCASE)`, `teams (team_name COLLATE NOCASE)`, `tournaments (name COLLATE NOCASE)`, and `(l_sync_state)` on every scoped root. Search uses `LIKE` with `COLLATE NOCASE`. If benchmark D14.T1.S2 shows any search over 50 ms at the 10,000-match dataset, add an FTS5 index maintained by triggers and record it in `DECISIONS.md`.

### 4.7 Missing references during sync

A pull page can reference a record the device does not hold yet. The device must never stall on a foreign-key error:

1. Apply the page with deferred foreign keys.
2. Before commit, run `PRAGMA foreign_key_check` on the tables the page touched.
3. For each missing target, insert a placeholder stub (`l_is_stub = 1`, name "Unavailable") and a `missing_refs` row, then commit.
4. A later change for that record replaces the placeholder and deletes its `missing_refs` row. `GET /sync/status` lag plus a non-empty `missing_refs` after a full pull is logged as a warning.

## 5. Durability, backup and recovery

A committed local change must survive app closure, a crash, a kill, a Windows shutdown and a restart (DS §5.3). The app gets there with WAL plus `synchronous = FULL`, a single writer connection, verified backups, and a recovery screen that never silently replaces a database.

### 5.1 Connections and pragmas

- **One writer connection** (`MaxOpenConns = 1`) for every write, opening transactions with `BEGIN IMMEDIATE`. Writers never compete, so `SQLITE_BUSY` between writers cannot happen.
- **A reader pool** of 4 connections with `PRAGMA query_only = 1`. In WAL mode readers never block the writer.
- Applied to every connection when it opens:

```sql
PRAGMA journal_mode = WAL;          -- persistent; verified at open
PRAGMA synchronous = FULL;          -- WAL is synced on every commit
PRAGMA foreign_keys = ON;
PRAGMA busy_timeout = 5000;
PRAGMA wal_autocheckpoint = 1000;
PRAGMA temp_store = MEMORY;
PRAGMA cache_size = -20000;         -- 20 MB per connection
PRAGMA trusted_schema = OFF;
PRAGMA cell_size_check = ON;        -- detects some corruption earlier
```

- At open, read back `journal_mode`, `synchronous` and `foreign_keys`. If any differs, refuse writes and report `DB_CONFIG_INVALID`.
- A reader that gets `SQLITE_BUSY` retries 3 times with backoff, then returns `DB_BUSY`.
- `sqlc` is generated with prepared queries enabled. Statements are prepared once per connection.

### 5.2 Write rules

1. One command = one transaction. No network call inside a transaction.
2. The binding returns success only after `Commit()` returns nil.
3. Every transaction has a context deadline (default 5 s). On timeout it rolls back and returns `DB_BUSY`.
4. Never delete `-wal` or `-shm` files while the database is open, or at any time from code.
5. `CheckpointWorker` runs `wal_checkpoint(PASSIVE)` every 10 minutes and when idle, and `wal_checkpoint(TRUNCATE)` at clean shutdown.
6. A `running.lock` marker file is created when the database opens and removed at clean close. Finding it at startup means the last run ended abnormally.

### 5.3 Migrations

- Numbered `.sql` files are embedded with `embed`. `schema_migrations` stores each one's checksum. A changed checksum for an applied migration stops startup (a developer error, never a user error).
- Before any pending migration runs, take a `pre_migration` backup and verify it (5.4). No verified backup, no migration.
- Each migration runs in its own transaction. A table rebuild follows SQLite's documented 12-step procedure and runs `PRAGMA foreign_key_check` before commit.
- `PRAGMA user_version` is set to the latest migration number.
- **Downgrade protection:** a database with a newer schema than the app knows is opened read-only with "This data was saved by a newer version of the app".
- A failed migration rolls back, leaves the database untouched, and opens the recovery screen with "Restore the pre-migration backup" and "Export logs".

### 5.4 Backups

Backups live in the user's folder under `backups\`, named `upca-<kind>-<yyyymmddThhmmssZ>.db`. A wipe deletes them with the database. The user may also export a backup to any folder (a USB drive, for example).

**Method.** Run `VACUUM INTO '<target>.tmp'` on a reader connection. It reads one consistent snapshot inside a single read transaction, includes committed WAL content, and does not block the writer. If spike D2.T1.S1 finds a problem, use the driver's online Backup API instead. Never copy the `.db` file alone.

**Verification before a backup counts:**

1. `fsync` the temp file, then compute its SHA-256.
2. Open it read-only and run `PRAGMA integrity_check` (`quick_check` for hourly backups), `PRAGMA foreign_key_check`, the schema version check, and row counts of the main tables.
3. Rename `.tmp` to the final name and write the manifest `<file>.json`: `{id, kind, created_at, sha256, size_bytes, schema_version, app_version, row_counts, verify_result}`.

**Schedule and retention** (Q-D8): hourly when data changed since the last backup (keep 24), daily (keep 14), before every migration (keep 5), before every restore (`pre_restore`, keep 5), manual (kept until the user deletes it). Pruning deletes only verified backups older than the retention window and never the newest good backup of each kind. If free disk space is below twice the database size, skip the backup and warn the user.

### 5.5 Startup health check

1. **User folder exists but database is missing:** if backups exist, open the recovery screen; never create an empty database silently. With no backups and no completed snapshot, create a new database.
2. **Open** and verify pragmas (5.1).
3. **`PRAGMA quick_check`** on every start. A full `integrity_check` runs when `running.lock` was found, and once a week.
4. **Schema version** check, then migrations (5.3).
5. **Outbox sanity:** an `in_flight` batch is resent as-is by the next sync (Section 7.4). Mutations marked `in_flight` with no batch row go back to `pending` and are logged.

Every step reports progress to the splash screen through `app:startup` events. None blocks the UI thread.

### 5.6 Recovery workflow

A failed check, or `SQLITE_CORRUPT` / `SQLITE_NOTADB` at any time, stops all writes and emits `db:health` with state `corrupt`. The recovery screen offers these options. None runs without the user's choice.

1. **Quarantine first, always.** Close the database and copy `upca.db`, `-wal` and `-shm` into `quarantine\<timestamp>\`. Quarantined files are deleted only by the user, from settings, which shows their disk use.
2. **Restore the latest verified backup.** Copy it to a temp file, verify its SHA-256 against the manifest, run `integrity_check`, then rename it into place.
3. **Start fresh from the server** (online only). Create a new database and run a snapshot.
4. **Outbox salvage** after 2 or 3. If the quarantined database opens read-only, read its `outbox`. Every unsent mutation whose `mutation_id` is not in the new database is listed for the user, then re-applied through the normal command path so its rows and outbox entries come back. Sent mutations are not salvaged: the server already has them, and pull brings their result.
5. After a restore, sync pulls from the restored cursor. If the server answers `410 CURSOR_EXPIRED`, the app pushes, then runs a new snapshot.

Every recovery action writes a `recovery_events` row and a line in `recovery.log`.

### 5.7 What the crash tests must prove

The crash harness (D2.T4) starts the app's command layer in a child process that runs random commands and prints `ACK <mutation_id>` after each commit. The parent kills it with `TerminateProcess` at random moments, 200 times, including during a backup, a migration and a pull page apply. After each kill it reopens the database and checks:

- `integrity_check` returns `ok`.
- Every acknowledged mutation exists in the outbox, with its rows.
- Every row with `l_sync_state <> 'synced'` has a matching outbox mutation, and every non-final mutation has its row.
- `sync_state.last_pulled_seq` never points past a page that was not fully applied.

Power loss cannot be simulated in CI. Document a manual test: unplug a laptop mid-entry, three times, with the same checks.

## 6. Local write path, access, match locks and validation

Every local change is one command in `internal/core`, run in one SQLite transaction that writes the data, the outbox mutation and, for the match aggregate, a local revision. Nothing is written any other way.

### 6.1 Anatomy of a command

1. **Readiness:** a user is unlocked, the first snapshot is complete (`NOT_READY` otherwise), and `must_change_password` is false.
2. **Load** the current rows and the reference rows the rules need.
3. **Access check** (6.3). **Lock check** for the match aggregate (6.4).
4. **Validate** with `internal/rules` (6.5). Hard errors return `LOCAL_VALIDATION` with field paths that use BE's field names, so local and server errors render the same way.
5. `BEGIN IMMEDIATE`.
6. If the row is clean (`synced`), save its shadow (DA6).
7. Write the rows. New ids are UUIDv7.
8. Coalesce the outbox (6.2).
9. For the match aggregate, append a `local_revisions` row: entity, operation, changed fields, before, after, user, device, `mutation_id` (BE D8 on the device).
10. Recompute `l_calc` for affected innings with the active formula set (Section 8). Update the local match `status` prediction with the BE §9.8 rules (`draft` → `in_progress` → `completed`). `status` is never sent in a mutation; the server's value replaces it on pull.
11. Set `l_sync_state` and `l_dirty_fields`.
12. `COMMIT`. Only now does the binding report success.
13. Emit `data:changed` `{resource_type, ids, root_id}` and nudge `SyncWorker`.

### 6.2 Outbox coalescing

A mutation is **unsent** while its status is `pending` and it has never been in a batch. Sent mutations (`in_flight`, `deferred`, or any final status) are frozen (BE §8.8).

| Unsent mutation for the record | New local change | Result |
| --- | --- | --- |
| None | create | New `create` with every field |
| None | update | New `update` with only the fields that differ from the current row |
| None | delete | New `delete` with no fields |
| `create` | update | Fields merged into the `create` |
| `create` | delete | `create` becomes `cancelled`; the row and its children are hard-deleted locally; their unsent creates are cancelled too |
| `update` | update | Fields merged; later values win; `client_changed_at` = now |
| `update` | delete | Becomes a `delete` with no fields |
| `delete` | anything | Refused with `READ_ONLY` (record is being deleted) |
| Any update whose fields now equal the shadow | — | Mutation `cancelled`, row back to `synced`, shadow removed |
| A sent mutation exists | any change | New `pending` mutation, held until the sent one resolves (DA5) |

**Field names in `fields`.** Push fields use the names BE's REST FormRequests use for that resource, because BE validates push with the same rule classes (BE §8.5). Overs travel as `"O.B"` strings (`overs` on bowling entries and innings, `over` on fall of wickets). One mapping table per resource in `internal/core/outbox/fieldmap.go` converts local columns to push fields. D5.T2.S3 checks it against BE's `docs/api.md`; any doubt goes to `BACKEND_GAPS.md`.

**Fields never sent:** `version`, `status`, innings cache columns, `display_name`, `name_seq`, `dedupe_key`, `owner_user_id`, lock columns, audit columns and every `l_` column.

### 6.3 Access on the device

- **Super Admin** (`roles` contains `super_admin`): can edit everything the device holds, except stubs.
- **User:** a record is editable when `l_access_level = 'edit'` or it is an unsynced local create. Match children inherit from their match. `dependency` and `stub` records are read-only (`READ_ONLY`).
- **Create** is always allowed for an active user; the creator becomes the owner (BE §4.3).
- **Delete** of a scoped root: only when `owner_user_id` is the user, or for the Super Admin. A master, team or player referenced by a non-deleted local match returns `RESOURCE_IN_USE` before anything is queued. The server checks again.
- **Reference data** is edited only by the Super Admin, online, through REST (DA2).
- The binding `CanEdit(resource_type, id)` returns `{mode: "direct" | "review" | "read_only", reason}` so the UI can explain before the user starts typing.

### 6.4 Match locks on the device

| Situation | Mode | What happens on push |
| --- | --- | --- |
| This device created the match (it holds the lock from creation, BE §8.6) | `direct` | `applied` |
| `matches.locked_device_id` = this device's server id, not finalized | `direct` | `applied`, or `stale_base` if a review or admin edit changed the row |
| Another device holds the lock, or nobody does | `review` | `conflict_queued`, kind `match_locked` |
| Match is `finalized` | `review` | `conflict_queued`, kind `match_finalized` |
| User cannot edit the match | `read_only` | Never queued |

- **Review mode** must be confirmed by the user once per match per session ("Your changes will be sent to the Super Admin for review"). The edits are then made locally and queued like any other.
- **Acquire** (online): `POST /matches/{id}/lock`. `409 MATCH_LOCKED` shows the holder. Success updates the local match row.
- **Release** (online): push every pending mutation of the match first and refuse if any remain (DA11), then `DELETE /matches/{id}/lock`.
- **Finalize** (online): push pending mutations, run the local consistency checks and show them, then `POST /matches/{id}/finalize`. `422 MATCH_NOT_CONSISTENT` shows the server's findings. Only a Super Admin may send `override_reason`. Success applies the returned match and the released lock.
- **Admin:** reopen (`POST /admin/matches/{id}/reopen` with `reason`) and lock transfer (`POST /admin/matches/{id}/lock/transfer`).

### 6.5 Local validation (`internal/rules`)

The rules package implements every BE §9.5 hard error, the field rules from BE §10.9–10.13, and the type rules in BE §9.3, with BE's error codes (`VALIDATION_FAILED` with per-field details, `TEAM_FULL`, `SQUAD_FULL`, `TOO_MANY_BOWLING_TYPES`, `DISMISSAL_RULE`, `NOT_IN_SQUAD`, `RESOURCE_IN_USE`). Dismissal rules read the `dismissal_types` flags (`bowler_rule`, `fielder_rule`, `fielder_must_be_keeper`, `counts_as_wicket`), never dismissal codes. Player-type rules read `player_types.requires_batting_style` and `requires_bowling_type`. Tournament zone rules read `competition_categories.requires_zone`. Result rules read `result_types.requires_winner` and `allows_margin`.

`docs/write-path.md` lists each rule with its BE reference and its test name. One table-driven test per rule proves it rejects the bad case and accepts the good one.

Consistency checks (BE §9.5 warnings) are not rules: they compare formula outputs, so they live in the formula engine (Section 8.3).

### 6.6 Whole-section edits and unique slots

The UI will often edit a whole card at once (batting order, bowling order, squad, roster, fall of wickets). Commands such as `ReplaceBattingCard(innings_id, entries[])` compute the difference with the current rows and write creates, updates and deletes in one transaction, which produces one mutation per changed row.

Unique slots (`batting_position`, `bowling_order`, squad and roster `slot`, `wicket_number`, `outgoing_batting_entry_id`) can collide while rows swap places, both locally and on the server, which applies push mutations one at a time. The command orders the row changes so that no step collides, using a free slot as a temporary position. When the slots form a cycle with no free slot (for example 20 batters reordered), it deletes and recreates the affected rows with new ids, and the local revision records the reorder. Record in `BACKEND_GAPS.md` that a section-level push mutation, or deferred unique checks within a batch, would remove this workaround.

## 7. Sync engine

The desktop implements the client side of BE §8 exactly: snapshot once, then push before pull, pull until `has_more` is false, apply each page and its cursor in one transaction, then ack. Any step can be cut off and simply run again; nothing is lost or applied twice.

### 7.1 One sync cycle

`SyncWorker` runs one cycle at a time:

1. **Preconditions:** a user is unlocked, the app is online, sync is not blocked by a 426, and the access token is fresh (refresh first if needed).
2. **Snapshot** if `snapshot_status` is not `complete` (7.2).
3. **Push loop** until nothing is eligible (7.3–7.4). A network error ends the cycle; it never skips to pull.
4. **Pull loop** until `has_more = false` (7.5).
5. **Ack** (7.6).
6. **Status:** `GET /sync/status` every 5th cycle and after any `conflict_queued` result, to refresh lag, pending conflicts, oldest retained seq and the grant.
7. Emit `sync:state` (7.8).

Every HTTP call carries `Authorization`, `X-Device-Id`, `X-App-Version`, `X-Sync-Schema` and `Accept-Encoding: gzip` (BE §8.8).

### 7.2 Initial snapshot and re-snapshot

1. `POST /sync/snapshot` returns `snapshot_id`, `cursor_seq` and the resource types with counts. Store them with `snapshot_status = 'running'` and the 24-hour expiry.
2. Download each type in BE §8.3 order (a constant in code; a test asserts the server's list matches it) with `GET /sync/snapshot/{id}/{type}?after_id=&limit=1000`. Apply each page in one transaction and store `snapshot_progress[type] = next_after_id` in that same transaction. Add each id to a temporary `snapshot_seen` table.
3. An interrupted snapshot resumes from `snapshot_progress`. `410 SNAPSHOT_EXPIRED` starts a new snapshot; rows already applied stay and are overwritten by version.
4. `POST /sync/snapshot/{id}/complete`. Then, in one transaction: set `last_pulled_seq = cursor_seq`, mark the snapshot complete, and **sweep**: delete every local row that is `synced`, not dirty, and absent from `snapshot_seen`. Dirty rows are kept; their mutations decide their fate.
5. Pull from `cursor_seq` immediately.

Re-snapshot happens after `410 CURSOR_EXPIRED` (once the outbox has been pushed), after a recovery that chose "start fresh", or when the Super Admin or the user chooses "Resync everything". The app stays usable during it.

Progress (types done, rows done of total) is emitted as `sync:snapshot` events for the splash and status screens.

### 7.3 Building a push batch

- **Only one batch is ever in flight.** If `push_batches` has an `in_flight` row, resend that exact body (same `batch_id`, same bytes) before anything else.
- Otherwise, pick eligible mutations: `pending` or `deferred` with `next_attempt_at <= now`, in `seq` order, skipping any record that has an earlier unresolved mutation. At most one mutation per record. Stop at 200 mutations or 2 MB of JSON.
- **Freeze in one transaction, before sending:** set `base_version` from the row's current `version` (null for creates), freeze `client_changed_at`, set `batch_id`, `status = 'in_flight'`, `first_sent_at`, and insert the `push_batches` row with the exact gzipped request body and its SHA-256.
- Send `POST /sync/push` with `batch_id`, `schema_version` and the mutations (BE §8.5).
- A batch may be rebuilt under a new `batch_id` only when the server certainly did not process it: a 400 or 413 on the batch shape, or a 426. Mutation ids never change, so this is safe.

### 7.4 Applying push results

All results of one response are applied in one transaction, then the batch is marked `completed`. `duplicate: true` results are handled exactly like their stored status.

| Result | Mutation | Local row |
| --- | --- | --- |
| `applied` | Final; store `resulting_version` | `version` = resulting version. If no newer mutation waits for this record: `synced`, clear dirty fields, drop shadow. A returned `record` (for example a player's real `display_name`) is applied, except fields a newer mutation changes |
| `merged` | Final | Replace with the returned `record`, keeping fields a newer mutation changes. The lost values arrive by pull as `auto_resolved` conflicts |
| `conflict_queued` | Final | Keep the local values, mark `conflict` ("awaiting review"), keep the shadow. Pull later brings the outcome (7.5) |
| `rejected` | Final; store `error_code` and `errors` | Mark `rejected`. The user chooses **Discard** (restore the shadow; a rejected create deletes the local row and cancels its dependent unsent children) or **Fix and resend** (a new mutation with a new id from the current values) |
| `rejected` + `RECORD_DELETED` | Final | Tell the user, then delete the row locally |
| `rejected` + `STALE_DELETE` | Final | Apply the returned current record; the row is back |
| `rejected` + `FORBIDDEN` | Final | Restore the shadow; mark the row read-only |
| `deferred` (`DEPENDENCY_MISSING`) | Not final; `attempts + 1`; retry next cycle | Unchanged. After 10 deferrals it is listed as stuck in the sync issues view |

**Transport failures** (timeout, connection reset, 5xx, response lost): the batch stays `in_flight` and the next cycle resends the same body. `401` refreshes and resends. `426` stops sync and sets `upgrade_required`.

BE must not store a `deferred` result as final, or a retried mutation would come back as a duplicate `deferred` forever. Record this in `BACKEND_GAPS.md` for confirmation.

### 7.5 Pull and apply

`GET /sync/pull?cursor=<last_pulled_seq>&limit=500`, then apply the page in **one transaction**:

| `op` | Local action |
| --- | --- |
| `upsert` | Ignore if the record's `version` is lower than the local one. Clean row: replace it and set `_access` columns, `l_is_stub = 0`, `synced`. Dirty row (pending or in-flight mutation): **rebase**: update the shadow and every non-dirty field to the server record, keep dirty fields, set `version` to the server version |
| `delete` | Hard-delete the row and its aggregate children. Cancel their unsent mutations with reason `RECORD_DELETED`. If the user had pending edits, add a notice |
| `revoke` | Delete the row and its aggregate children. Their mutations become `access_removed` and stay visible for review and export (BE §8.4) |
| `stub` | Replace the row with a stub: keep `id` and `display_name` (or name), neutral defaults elsewhere, `l_is_stub = 1`, read-only |
| `sync_conflicts` upsert | Store it. `rejected` → restore the shadow of the related record if no newer edit exists. `accepted` and `merged` → the record's own upsert brings the new state. `auto_resolved` → shown in "merged changes" |
| Unknown `type` | Skip, log a warning, keep going (a schema mismatch would have produced a 426) |

Then: resolve missing references (4.7), set `last_pulled_seq = next_cursor`, `server_seq_seen`, `last_pull_at`, and **commit**. Repeat while `has_more`. `410 CURSOR_EXPIRED`: push everything pushable, then re-snapshot (7.2). Server-computed innings caches arrive inside the records; `l_calc` is recomputed only for innings that are still dirty.

### 7.6 Ack and status

- `POST /sync/ack {cursor}` after the pull loop. A failed ack is harmless; the next cycle repeats it. `last_acked_seq` updates on success.
- Every response's `meta.server_time` updates trusted time (3.7). Every `meta.offline_grant` is verified and stored (3.4).

### 7.7 What the user can inspect

Query bindings (Section 10) expose these lists, filterable by match:

| View | Source |
| --- | --- |
| Pending changes | outbox `pending`, `in_flight`, `deferred` |
| Failed uploads | outbox `rejected`, plus `sync_failures` for transport errors |
| Merged changes | `sync_conflicts` with status `auto_resolved` |
| Awaiting Super Admin review | outbox `conflict_queued` + `sync_conflicts` `pending` |
| Review outcomes | `sync_conflicts` `accepted`, `rejected`, `merged` |
| Access removed | outbox `access_removed` (exportable as JSON) |

### 7.8 Sync status

`sync:state` carries `{state, pending_count, failed_count, review_count, last_success_at, lag, snapshot_progress}`. State precedence, highest first: `upgrade_required`, `offline`, `syncing`, `failed` (last cycle failed), `conflict` (anything awaiting review or rejected), `pending` (unsent changes), `synced`. "Sync now" starts a cycle at once, or is ignored if one is running.

### 7.9 Interruptions

| Interrupted at | State on disk | Next cycle |
| --- | --- | --- |
| Killed while freezing a batch | Transaction rolled back; mutations still `pending` | Builds the batch again |
| Push sent, response lost or app killed | `in_flight` batch with its exact body | Resends the same `batch_id`; server returns stored results |
| Killed while applying push results | Rolled back; batch still `in_flight` | Resends; results come back as duplicates |
| Killed mid pull page | Rolled back; cursor unchanged | Pulls the same page again |
| Page committed, ack lost | Cursor advanced; `last_acked_seq` behind | Next pull from the new cursor; ack repeated |
| Snapshot interrupted | `snapshot_progress` per type | Resumes; after 24 h starts again |
| Refresh response lost | Pending refresh marker | Same token and `request_id` within 100 s; otherwise login (3.4) |
| Network drops mid-cycle | Whatever committed is consistent | `ConnectivityMonitor` resumes sync when online |

## 8. Formula engine (owner supplies formulas later)

Every cricket calculation is a named, versioned formula in `internal/formulas`. The app ships with a **provisional** set, `be_v1`, copied from BE §9.4, §9.5 and §9.9. When the owner supplies the real formulas, they go into a new set that overrides only what changed. No other code changes, and every screen, report, check and PDF picks them up.

### 8.1 Principles

- **One home.** Totals, rates, averages, consistency sums, thresholds and tolerances exist only in `internal/formulas`. Other packages call it. React never calculates; it shows values from DTOs.
- **A set is a Go struct of functions and parameters**, so a set that misses a formula does not compile. A new set starts as a copy of the previous one and overrides fields one at a time, so the owner can deliver formulas gradually.
- **Exact arithmetic.** Inputs are integers (runs, balls, minutes). Ratios use `math/big.Rat` and are rounded once, at the output, by the set's rounding rule. No `float64` in any formula.
- **Explicit nulls.** Division by zero returns null, never 0, `NaN` or infinity. Every formula states its null rule.
- **Flags, not codes.** Formulas read reference flags (`counts_as_wicket`, `credited_to_bowler`), never dismissal codes.
- **Labelled output.** Every computed value carries `{value, display, null, source: "server" | "local", formula_set}` so the UI and PDF can mark provisional results.

### 8.2 Catalogue and provisional set `be_v1`

| ID | Computes | Provisional definition (`be_v1`) | Null rule |
| --- | --- | --- | --- |
| `innings.runs_by_bat` | Runs scored by bat | Σ batting `runs` | — |
| `innings.extras_total` | Extra total | byes + leg byes + wides + no-balls | — |
| `innings.grand_total` | Grand total | runs by bat + extras total + penalty runs | — |
| `innings.computed_wickets` | Wickets from dismissals | count of batting rows whose dismissal `counts_as_wicket` | — |
| `innings.bowler_credited` | Wickets credited to bowlers | count whose dismissal `credited_to_bowler` | — |
| `innings.other_dismissals` | Wickets not credited to bowlers | computed wickets − bowler credited | — |
| `innings.bowling_extras_runs` | "Bowling Extras & Other Dismissals" R | byes + leg byes + penalty runs (BE A7; depends on Q1) | — |
| `innings.bowling_totals_runs` | Bowling totals R | Σ bowler `runs_conceded` + bowling extras runs | — |
| `innings.bowling_totals_wickets` | Bowling totals W | Σ bowler `wickets` + other dismissals | — |
| `innings.bowling_totals_balls` | Bowling totals O | Σ bowler `legal_balls` | — |
| `innings.balls_for_rate` | Balls used for rates | entered `legal_balls`, else bowling totals balls | — |
| `innings.run_rate` | Run rate | grand total ÷ (balls ÷ 6), 2 dp | null when balls = 0 |
| `innings.runs_per_wicket` | Runs per wicket | grand total ÷ computed wickets, 2 dp | null when wickets = 0 |
| `innings.duration_from_times` | Minutes between start and finish | finish − start, +1440 when finish < start | null when either time missing |
| `batting.innings` | Innings batted | rows with a dismissal type set (empty = did not bat) | — |
| `batting.not_outs` | Not outs | batted rows whose dismissal does not count as a wicket | — |
| `batting.average` | Batting average | runs ÷ dismissals, 2 dp | null when dismissals = 0 |
| `batting.strike_rate` | Batting strike rate | runs × 100 ÷ balls, 2 dp | null when balls = 0 |
| `batting.fifties` / `batting.hundreds` | Milestone innings | runs ≥ 50 and < 100 / runs ≥ 100 (thresholds are set parameters) | — |
| `batting.high_score` | Highest score | max runs, with `*` when not out | null when no innings |
| `bowling.average` | Bowling average | runs conceded ÷ wickets, 2 dp | null when wickets = 0 |
| `bowling.economy` | Economy | runs conceded ÷ (balls ÷ 6), 2 dp | null when balls = 0 |
| `bowling.strike_rate` | Bowling strike rate | balls ÷ wickets, 2 dp | null when wickets = 0 |
| `bowling.best` | Best bowling in one innings | most wickets, then fewest runs | null when no spells |
| `stats.match_counts` | Whether a match counts for statistics | status `completed` or `finalized` | — |

**Set parameters** (also part of the set): rounding (2 dp, half away from zero), fifty and hundred thresholds, the duration tolerance (5 min), and the overs base (6 balls per over).

### 8.3 Consistency checks

BE §9.5 consistency checks are formulas too, because each compares formula outputs. Each returns a finding `{code, severity: "warning", innings_id, path, message}` with BE's codes: `BOWLING_RUNS_MISMATCH`, `BOWLING_WICKETS_MISMATCH`, `WIDES_MISMATCH`, `NO_BALLS_MISMATCH`, `BALLS_MISMATCH`, `WICKETS_MISMATCH`, `FOW_COUNT_MISMATCH`, `FOW_ORDER`, `OVERS_LIMIT`, `DURATION_MISMATCH`, `TEAM_MILESTONE_ORDER`, `RESULT_MISSING`. The match validation binding runs them all and shows them as warnings while scoring; the server remains the judge at finalize.

### 8.4 Go shape

```go
package formulas

type Set struct {
    ID       SetID          // "be_v1", "owner_v1", …
    Status   Status         // Provisional | Confirmed
    Params   Params         // rounding, thresholds, tolerances, balls per over

    RunsByBat, ExtrasTotal, GrandTotal          func(InningsInput) int
    ComputedWickets, BowlerCredited             func(InningsInput) int
    BowlingExtrasRuns, BowlingTotalsRuns        func(InningsInput) int
    RunRate, RunsPerWicket                      func(InningsInput) Ratio   // nullable
    Consistency                                 func(MatchInput) []Finding
    BattingStats                                func(BattingAgg) BattingStats
    BowlingStats                                func(BowlingAgg) BowlingStats
    BetterBowling                               func(a, b Figure) bool
    MatchCounts                                 func(status string) bool
    // … one field per catalogue ID
}

var Active = sets.BEv1   // changed only by a release; see 8.6
```

Inputs are plain structs built by `internal/core/calc` and `internal/reports` from SQLite rows: no database handles, no reference codes. Reports aggregate raw sums and counts in SQL (`GROUP BY`) and pass thresholds from `Active.Params` as query parameters, then call the set's functions for every derived figure.

### 8.5 Which value is shown

| Innings state | Totals that BE caches (`runs_by_bat`, `extras_total`, `grand_total`, `computed_wickets`) | Everything else (rates, bowling rows, checks) |
| --- | --- | --- |
| Synced (clean) | Server cache, `source: "server"` | Computed locally from the synced rows with the active set |
| Dirty (local edits pending) | `l_calc`, `source: "local"` | `l_calc`, `source: "local"` |

When the active set is `Provisional`, every computed figure carries that status, and the PDF footer prints "Calculations: formula set be\_v1 (provisional)".

**Server parity.** BE computes its own caches. A diagnostic job compares the local result with the server cache for every clean innings and logs `FORMULA_PARITY_MISMATCH` with the innings id and both values. Ask BE to expose its formula set id in `GET /health` and `GET /sync/status` (`BACKEND_GAPS.md`); when it differs from the local active set, show a warning in settings.

### 8.6 Plugging in the owner's formulas

1. The owner fills `docs/FORMULAS.md`, one row per catalogue ID: description, formula, null rule, rounding, and at least three worked examples calculated by hand.
2. The agent creates `sets/owner_v1` as a copy of `be_v1` and overrides only the changed fields. A new catalogue ID (a formula the owner adds) is added to the struct, to every set, and to the read models that show it.
3. The owner's worked examples become golden vectors in `testdata/owner_v1/<id>.json`. `TestFormulaGoldenVectors` runs every vector of every set.
4. The same change is requested from BE, because server caches and finalize checks must agree. Until BE confirms, the item stays open in `BACKEND_GAPS.md`.
5. Switch `Active` and release. At startup, any innings whose `l_calc_formula_set` differs from the active set is recalculated in the background.

`docs/FORMULAS.md` starts with this template, one row per catalogue ID, every status `PROVISIONAL`:

| ID | Description | Provisional (`be_v1`) | Owner's formula | Null rule | Rounding | Worked examples | Status |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `innings.run_rate` | Run rate | grand total ÷ (balls ÷ 6) | *(owner)* | null when balls = 0 | 2 dp, half away from zero | *(owner)* | PROVISIONAL |

### 8.7 Keeping arithmetic in one place

`TestNoCricketArithmeticOutsideFormulas` scans Go files outside `internal/formulas` and fails on suspicious patterns (`/ 6`, `* 100`, `RunRate`, `Average`, `Economy`, `StrikeRate` computed rather than read). An ESLint rule does the same for `frontend/src`. A justified exception carries a `//formulas:allow <reason>` comment and an entry in `DECISIONS.md`.

## 9. API integration map

Every BE endpoint has exactly one role on the desktop: **called** (with its Go client method and trigger), **replaced by push** (writes go through the outbox, DA1), or **replaced by SQLite** (reads come from the local database, O6). `docs/api-integration.md` keeps this map, and test D5.T2.S3 fails if a BE endpoint in `docs/api.md` is missing from it.

### 9.1 Client conventions (`internal/apiclient`)

- Base URL `…/api/v1`. JSON in and out, snake\_case, gzip both ways (requests over 1 KB are gzipped).
- Headers on every authenticated call: `Authorization: Bearer`, `X-Device-Id` (server device id), `X-App-Version`, `X-Sync-Schema`, `Accept-Encoding: gzip`, and `X-Request-Id` (UUIDv7, also logged).
- One generic `do[T]` decodes the BE envelope (BE §10.1). A failure becomes `*APIError{http_status, code, message, details, retry_after, wipe, extra}`, where `extra` keeps payloads such as the device list on `DEVICE_LIMIT_REACHED` or the lock holder on `MATCH_LOCKED`.
- Retries only for idempotent calls (GET, push with the same batch, refresh with the same `request_id`, ack) on network errors, 429 (honouring `Retry-After`), 502, 503 and 504. Never retry login, 2FA codes or admin writes automatically.
- Optimistic concurrency for online REST writes: send `If-Match: <version>`; `409 VERSION_CONFLICT` returns the current record, which is applied locally before the user decides again.
- A cursor-list helper pages admin lists with `limit` and `cursor`.
- Response timing and status go to the debug log without bodies. Bodies are never logged in release builds.

### 9.2 Called by the desktop

| BE module | Endpoints | Go client | When |
| --- | --- | --- | --- |
| Health and keys | `GET /health`, `GET /auth/keys` | `System.Health`, `Auth.Keys` | Connectivity checks; keys at login and daily |
| Login and session | `POST /auth/login`, `/auth/2fa/challenge`, `/auth/refresh`, `/auth/logout`, `/auth/logout-all`, `GET /auth/me` | `Auth.*` | Section 3; `me` after each online start |
| Passwords | `POST /auth/password/change`, `/auth/password/forgot`, `/auth/password/reset` | `Auth.ChangePassword`, `Forgot`, `Reset` | User action; forgot and reset show `503 FEATURE_DISABLED` until SMS exists |
| Own devices | `GET /devices`, `PATCH /devices/{id}`, `PUT /devices/current`, `DELETE /devices/{id}`, `POST /devices/wipe-confirm` | `Devices.*` | Settings; `PUT /devices/current` after each online start with a changed app or OS version; wipe-confirm in 3.8 |
| Own 2FA | `GET /auth/2fa`, `POST /auth/2fa/setup`, `confirm`, `disable`, `recovery-codes`, `offline-secret` | `TwoFactor.*` | Settings; provisioning in 3.3 |
| Sync | `POST /sync/snapshot`, `GET /sync/snapshot/{id}/{type}`, `POST /sync/snapshot/{id}/complete`, `GET /sync/pull`, `POST /sync/push`, `POST /sync/ack`, `GET /sync/status`, `GET /sync/mutations/{mutation_id}` | `Sync.*` | Section 7; `mutations/{id}` resolves a mutation whose batch result is unknown after a 400 or 413 |
| Own conflicts | `GET /sync/conflicts` | `Sync.Conflicts` | Refresh of the review-outcome view when online (pull also delivers them) |
| Match control | `POST /matches/{id}/lock`, `DELETE /matches/{id}/lock`, `POST /matches/{id}/finalize`, `GET /matches/{id}/validation`, `GET /matches/{id}/revisions` | `Matches.*` | Section 6.4; server validation before finalize; revision history view |
| Record history | `GET /{resource}/{id}/history` for tournaments, grounds, umpires, referees, scorers, players, teams | `History.Get` | History view, online, owner or Super Admin |
| Admin: users | `GET /admin/users`, `POST /admin/users`, `GET` and `PATCH /admin/users/{id}`, `POST …/activate`, `…/deactivate`, `…/password/reset`, `GET /admin/roles`, `POST /admin/ownership/transfer` | `Admin.Users.*` | Super Admin screens |
| Admin: devices and 2FA | `GET /admin/users/{id}/devices`, `DELETE /admin/devices/{id}`, `POST /admin/users/{id}/sessions/revoke-all`, `POST /admin/users/{id}/2fa/reset` | `Admin.Devices.*` | Super Admin screens |
| Admin: access | `GET` and `POST /admin/access-grants`, `DELETE /admin/access-grants/{id}`, `GET` and `POST /admin/visibility-blocks`, `DELETE /admin/visibility-blocks/{id}`, `GET /admin/users/{id}/effective-access`, `POST /admin/visibility/rebuild` | `Admin.Access.*` | Super Admin screens; a sync runs after each change |
| Admin: reference data | `POST /admin/reference/{type}`, `PATCH /admin/reference/{type}/{id}`, `POST …/{id}/deactivate`, `POST …/{id}/activate` | `Admin.Reference.*` | Super Admin screens; a pull runs right after |
| Admin: review queue | `GET /admin/sync/conflicts`, `GET /admin/sync/conflicts/{id}`, `POST …/{id}/accept`, `…/reject`, `…/merge` | `Admin.Conflicts.*` | Super Admin screens; `merge` fields pass the same local rules as an edit |
| Admin: matches | `POST /admin/matches/{id}/reopen`, `POST /admin/matches/{id}/lock/transfer` | `Admin.Matches.*` | Super Admin screens |

### 9.3 Replaced by push mutations (never called for writes)

| BE REST write | Push `type` and `op` |
| --- | --- |
| `POST`, `PATCH`, `DELETE` on `/tournaments`, `/grounds`, `/umpires`, `/referees`, `/scorers`, `/players`, `/teams` | Same-named type; `create`, `update`, `delete` |
| `PUT /players/{id}/bowling-types` | `player_bowling_types` create and delete (slot 1 and 2) |
| `POST`, `PATCH`, `DELETE /teams/{id}/players…` | `team_players` create, update (captain and keeper flags), delete |
| `POST`, `PATCH`, `DELETE /matches…`, `PUT /matches/{id}/officials`, `PUT /matches/{id}/result` | `matches` create, update (officials and result fields), delete |
| `PUT /matches/{id}/squads/{team_id}` | `match_squads` create and delete |
| `POST /matches/{id}/innings`, `PATCH` and `DELETE /innings/{id}`, `PUT /innings/{id}/extras` | `innings` create, update, delete |
| `PUT /innings/{id}/batting`, `PATCH` and `DELETE /batting-entries/{id}` | `batting_entries` and `batting_milestones` rows |
| `PUT /innings/{id}/bowling`, `PATCH` and `DELETE /bowling-entries/{id}` | `bowling_entries` rows |
| `PUT /innings/{id}/fall-of-wickets`, `/milestones`, `/overs` | `fall_of_wickets`, `innings_milestones`, `innings_overs` rows |
| `?submit_for_review=1` on any match write | Not needed: a push from a non-holder becomes `conflict_queued` automatically (BE §8.6) |

### 9.4 Replaced by SQLite reads

- All `GET` lists and shows for reference data (`/reference`, `/zones`, `/districts`, `/competition-categories`, `/player-types`, `/batting-styles`, `/bowling-types`, `/dismissal-types`, `/result-types`), masters, players, teams, rosters, matches, innings and sections, `GET /innings/{id}/summary`, and `GET /tournaments/{id}/matches` and `/teams`.
- All report endpoints (`/dashboard/summary`, `/reports/…`, `/players/{id}/performance`). They are **not called in production** (O6). The dev-only parity test D14.T1.S3 calls them against the mock or staging server to compare with local results for the same visible data.

### 9.5 Backend gaps found while mapping

Copy these into `docs/BACKEND_GAPS.md` at D0 and ask the backend team to confirm or fix:

1. Push field names for overs (`overs` / `over` as "O.B" versus `legal_balls` / `at_balls`).
2. Whether `deferred` push results are stored as final in `sync_mutations` (they must not be).
3. No way to revoke a device when login returns `DEVICE_LIMIT_REACHED`.
4. `match_revisions` are not delivered by sync; the desktop fetches them on demand.
5. No section-level push mutation; unique slot swaps need the workaround in 6.6.
6. No formula set id in `/health` or `/sync/status` (8.5).
7. No app download URL or minimum version message in the 426 response (Q-D6).
8. Whether `scorecard.squad_requires_roster` is exposed to clients; the desktop assumes `true`.
9. Whether push `applied` results include the full `record` (needed for a player's real `display_name`).

## 10. Wails service bindings and events

The UI the owner designs later will talk to Go only through the services below and the events in 10.3. This is the contract the UI team builds against, so it is finished, typed, documented in `docs/bindings.md` and tested before any real screen exists.

### 10.1 Conventions

- One Wails service per area, registered with `application.NewService`. Every method takes `context.Context` first, so the UI can cancel. Wails runs each call on its own goroutine, so long work never blocks the window.
- DTOs use snake\_case JSON tags and mirror BE resource shapes: ids and dates as strings, overs as `{overs: "12.3", legal_balls: 75}`, access as `{level, reason, is_stub, mode}`, and `sync_state` on every record.
- Computed values use one shape: `{value, display, null, source, formula_set, provisional}` (Section 8.1).
- Lists take `{q, filters, sort, cursor, limit}` and return `{items, next_cursor, has_more}`. `limit` defaults to 50 and is capped at 200. Sort and filter keys are whitelisted per list.
- Errors are `AppError` (Section 2.4). Validation errors carry `details` keyed by BE field paths, for example `entries.3.fielder_player_id`.
- No binding returns a token, the grant, a TOTP secret, a private key or raw SQL. A test walks every DTO type by reflection and fails on fields named like secrets.
- Super Admin methods check the role locally and return `FORBIDDEN` early; the server enforces it again.
- Generated TypeScript bindings are committed. CI regenerates them and fails on any difference.

### 10.2 Services and methods

| Service | Methods |
| --- | --- |
| `AppService` | `StartupState`, `VersionInfo`, `DatabaseHealth`, `OpenLogsFolder` |
| `AuthService` | `Login(identifier, password)` → `{result: "ok" \| "two_factor_required" \| "device_limit" \| "password_change_required", devices?}`; `SubmitTwoFactor(code \| recovery_code)`; `ProvisionOfflineTOTP(code)`; `UnlockOffline(code)`; `Session` (user, roles, permissions, `offline_until`, 2FA status; no secrets); `Logout`; `LogoutAll(password)`; `ChangePassword(current, new, confirmation)`; `ForgotPassword(phone)`; `ResetPassword(phone, otp, new)` |
| `TwoFactorService` | `Status`, `BeginSetup(password)` → `{otpauth_uri, qr_svg, secret}`, `Confirm(code)` → recovery codes (shown once), `Disable(password, code)`, `RegenerateRecoveryCodes(password, code)` |
| `DeviceService` | `ListMine`, `Rename(id, name)`, `Revoke(id, wipe)` |
| `ReferenceService` | `All(include_inactive)` (every list in one call, for forms), `Zones`, `Districts(zone_id?)`, `CompetitionCategories`, `PlayerTypes`, `BattingStyles`, `BowlingTypes`, `DismissalTypes`, `ResultTypes` |
| `MasterService` | For kind `tournament`, `ground`, `umpire`, `referee`, `scorer`: `List(kind, query)`, `Get`, `Create`, `Update`, `Delete`, `History` (online) |
| `PlayerService` | `List(query)` with `q` and filters district, zone, type, style, bowling type, team; `Get`; `Create`; `Update`; `Delete`; `SetBowlingTypes(id, ids)`; `History` (online) |
| `TeamService` | `List`, `Get`, `Create`, `Update`, `Delete`, `Roster(team_id)`, `AddPlayers(team_id, player_ids)`, `SetRosterFlags(team_id, player_id, captain, keeper)`, `RemovePlayer`, `History` (online) |
| `MatchService` | `List(query)` with filters tournament, zone, category, team, status, date range and `q`; `DashboardSummary(filters)`; `Get(id)` → full scorecard DTO with every BE §2 field, both innings, milestones, FOW (with OG Bat position) and computed summaries; `CanEdit(id)`; `Create`; `UpdateHeader`; `Delete`; `SetSquad(match_id, team_id, player_ids)`; `SetOfficials`; `SetResult`; `Validate(id)` (local findings); `ServerValidate(id)` (online); `Finalize(id, override_reason?)`; `AcquireLock`; `ReleaseLock`; `Revisions(id, cursor)` (local revisions merged with server history when online) |
| `InningsService` | `Create`, `Update`, `Delete`, `ReplaceBatting(innings_id, entries)`, `UpdateBattingEntry`, `DeleteBattingEntry`, `ReplaceBowling`, `SetExtras`, `ReplaceFallOfWickets`, `ReplaceTeamMilestones`, `ReplaceOvers`, `Summary(innings_id)` |
| `ReportService` | One method per BE §10.15 report, same names and filters, computed locally: `PlayersByDistrict`, `PlayersByZone`, `PlayersByBattingStyle`, `PlayersByBowlingType`, `Tournaments`, `MatchesByTournament`, `MatchesByZoneCategory`, `TeamPlayers(team_id)`, `MatchResults`, `BattingLeaderboard(sort, min_innings)`, `BowlingLeaderboard(sort, min_overs)`, `PlayerPerformance(player_id)`, `InningsSummaries`, `InningsFallOfWickets(innings_id)` |
| `PdfService` | `SuggestedFileName(match_id)`, `ExportMatch(match_id)` (generates, opens the native save dialog, writes the file, returns the path or `cancelled`) |
| `SyncService` | `Status`, `SyncNow`, `PendingChanges(filter)`, `FailedChanges`, `MergedChanges`, `AwaitingReview`, `ReviewOutcomes`, `AccessRemoved`, `DiscardChange(mutation_id)`, `FixAndResend(mutation_id)`, `ExportAccessRemoved`, `ResyncEverything` |
| `SettingsService` | `Get`, `Update` (auto-sync on/off and interval, backup schedule), `DatabaseInfo` (paths, size, WAL size, schema version, last integrity result), `Backups`, `BackupNow`, `ExportBackup`, `RestoreBackup(id)`, `Quarantine`, `DeleteQuarantine(id)`, `ExportDiagnostics` (zip of logs and health, never secrets or the database) |
| `RecoveryService` | `State`, `RestoreLatestBackup`, `StartFresh`, `SalvageCandidates`, `ApplySalvage(mutation_ids)` |
| `AdminService` | Users: `List`, `Create`, `Get`, `Update`, `Activate`, `Deactivate(reason, wipe_devices)`, `ResetPassword`, `Devices(user_id)`, `RevokeDevice(id, wipe, reason)`, `RevokeAllSessions(user_id, wipe)`, `ResetTwoFactor(user_id, reason)`, `Roles`. Access: `Grants`, `CreateGrant`, `RevokeGrant`, `Blocks`, `CreateBlock(cascade)`, `LiftBlock`, `EffectiveAccess`, `RebuildVisibility`, `TransferOwnership`. Reference: `CreateReference(type)`, `UpdateReference`, `ActivateReference`, `DeactivateReference`. Review: `ConflictQueue(filters)`, `Conflict(id)` (with field-by-field diff), `Accept(id, note)`, `Reject(id, note)`, `Merge(id, fields, note)`. Matches: `Reopen(id, reason)`, `TransferLock(id, device_id?)` |
| `DevService` (build tag `dev` only) | `SeedFakeData`, `DumpOutbox`, `SimulateOffline(on)`, `SetClockSkew(seconds)`, `CrashAfterNextCommit` |

### 10.3 Events (Go → UI)

| Event | Payload | Emitted when |
| --- | --- | --- |
| `app:startup` | `{step, progress, message}` | Each startup step (splash screen) |
| `auth:state` | `{state, user?, reason?, offline_until?}` | Every unlock state change (Section 3.5) |
| `db:health` | `{state: "ok" \| "checking" \| "corrupt" \| "migrating" \| "recovering", detail}` | Health changes |
| `sync:state` | Section 7.8 | Every sync state change |
| `sync:snapshot` | `{type, rows_done, rows_total, types_done, types_total}` | Snapshot progress |
| `data:changed` | `{resource_type, ids, root_id}` | After every committed command and every pull page |
| `notice` | `{level, code, message, ref?}` | A server-deleted record you edited, access removed, formula parity mismatch, clock warning |
| `app:update_required` | `{message, download_url?}` | A 426 response |

Events are hints. The UI re-reads through bindings after an event and never treats an event payload as the source of truth.

## 11. PDF generation

The PDF is generated locally in Go, offline, from the same scorecard read model the match screen uses, and it follows the printed UPCA card (BE §2) block for block. No field is dropped because generic scorecards omit it.

### 11.1 Inputs and workflow

1. `PdfService.ExportMatch(match_id)` loads `query.ScorecardView` (never SQLite directly) and checks that the match, both teams and at least the header exist. Missing optional values print as "—".
2. The PDF is built in memory on a background goroutine.
3. The Wails native save dialog opens with the suggested name `UPCA_Match_<TeamA>_vs_<TeamB>_<YYYY-MM-DD>.pdf`. Team names keep only letters, digits, spaces, `_` and `-`, fall back to `short_name` when long, and the name stays under 120 characters.
4. The file is written to a temp name in the chosen folder, synced and renamed. A file locked by a PDF viewer, a full disk or a denied folder returns a plain message.
5. The binding returns the path, or `cancelled`.

### 11.2 Page and type

- A4 portrait, 12 mm margins (Q-D9). Noto Sans Regular and Bold embedded (SIL OFL), numbers right-aligned with tabular figures.
- Text is measured before it is placed. A cell's text wraps to two lines, then shrinks to no less than 7 pt; nothing overlaps or runs past a border.
- Tables that cross a page repeat their header row. An innings header never sits alone at the bottom of a page.

### 11.3 Content, in order

| Block | Fields |
| --- | --- |
| Header | Logo when the approved asset exists (Q-D4), "Uttar Pradesh Cricket Association", tournament, Team A vs Team B, overs per side, toss won by, decided to, date, time, ground |
| Innings header (each innings) | Innings of, started at, finished at, captain, wicketkeeper |
| Batting | Position, batter, how out, fielder (or substitute name), bowler, runs, minutes, balls, 4s, 6s; up to 20 rows |
| Batter milestones | Batter, then minutes and balls for 50, 100 and every further multiple of 50 reached |
| Extras | Byes, leg byes, wides, no-balls |
| Team milestones | 50, 100, 150, 200, 250, 300 and beyond: minutes and balls |
| Totals | Runs scored by bat, extra total, penalty runs, grand total, total innings time |
| Fall of wickets grid | One column per wicket with rows Score, OG Bat (outgoing batter's batting position) and Over ("O.B"); 10 columns per grid row, wrapping for an 11th wicket and beyond |
| Innings line | In … overs, for … wickets, runs per wicket, run rate |
| Bowling | Bowler, O, M, R, W, WD, NO, bowler type; then the "Bowling Extras & Other Dismissals" row and the Totals row |
| Comments | Innings comments |
| Match footer | Result, won the match by … runs / wickets, man of the match, umpire 1, umpire 2, match referee / observer, scorer |
| Page footer | Page x of y, generated time, app version, formula set (with "provisional" when it is), last sync time |

A match that is not `finalized` carries its status in the header ("DRAFT", "IN PROGRESS", "COMPLETED – NOT FINALIZED"). A match with unsynced local changes adds "Contains changes not yet synced".

### 11.4 Library spike and tests

Spike D11.T1.S1 compares `maroto/v2`, `signintech/gopdf` and `go-pdf/fpdf` on: TrueType embedding, text measurement, table page breaks with repeated headers, PNG images, licence, maintenance activity, and the time to render the 2-innings, 20-batter fixture (target under 500 ms). The result goes in `DECISIONS.md`. If Q-D3 later says names use Devanagari, the spike is redone with text shaping as a requirement.

Tests render the fixtures listed in DS §15.5 (complete match, both innings, 20 batting rows, more than 10 wickets, multi-page tables, long names, missing optional values, offline generation). CI extracts the text with `pdftotext` and compares it with an approved text snapshot, and renders pages with `pdftoppm` for a pixel diff against approved baselines. The owner's scan of page 1 of the physical UPCA card is the visual reference; the agent requests it at D11 and records the comparison.

## 12. UI placeholder policy

The owner will supply the UI design and screen flow later (O2). Until then the agent builds **no styled screens**: only a plain startup host and a developer console that exercises every binding and event. The real UI is added later as phases D16 onward, written in the same format as Section 13.

### 12.1 What to build now

- **Startup host.** A plain page that shows `app:startup`, `auth:state` and `db:health` as text lines. It proves startup never freezes the window. The animated splash and logo from DS §3 wait for the UI phase.
- **Developer console** (`frontend/src/devconsole/`). A list of services and methods; for each method a JSON input box pre-filled with an example, a Run button, the JSON result or `AppError`, and the call time. A live event log shows every event with its payload. Login, 2FA, offline unlock, data entry, sync and PDF export can all be driven from it.
- **Typed client layer** (`frontend/src/lib/`): thin wrappers over the generated bindings, `AppError` decoding, and an event subscription helper. The future UI reuses this layer unchanged.
- Window: resizable, minimum 1024 × 700, remembers size and position (global settings), single instance (DA13). WebView2 handles high-DPI scaling.

### 12.2 Rules that keep the future UI easy

- React holds no business rule, formula or option list. Everything comes from bindings.
- The console uses only the public bindings; no hidden back door exists for it.
- Frontend libraries for routing, data fetching, tables and components are chosen with the owner's UI spec, not now.

### 12.3 What the owner's UI spec needs to cover

The agent copies this checklist into `docs/ui-placeholder.md` so the owner can write against it:

- [ ] Screens: splash, login, 2FA code, offline unlock, "connect to continue", change password, dashboard and match list, match detail and scorecard, data-entry forms (masters, players, teams and rosters, match header, squads, officials, result, each innings section), sync status and issue lists, settings, backup and recovery, every Super Admin screen
- [ ] Screen flow and navigation, and which screens each role sees
- [ ] Design system: colours, type, spacing, components, light or dark
- [ ] Branding: the approved UPCA logo (Q-D4) and the splash animation brief
- [ ] Keyboard shortcuts and table behaviour (sorting, virtual scrolling for long lists)
- [ ] Empty, loading and error states
- [ ] For each screen, the bindings and events it uses (from Section 10)

## 13. Build plan: phases, tasks and subtasks

The logic build runs in 16 phases (D0–D15) and 125 subtasks. Each subtask has an ID (`D9.T3.S2` = phase 9, task 3, subtask 2), a **Done when** line (its acceptance criteria) and a **Verify** line (the exact checks to run before ticking it). For every row, follow the loop in Section 0.4: **implement → verify → if anything fails, fix and verify again → tick only when everything passes.** Phases D16 onward are reserved for the UI once the owner's spec arrives.

### 13.1 Phase order and dependencies

&#91;embedded content: phase dependencies · D0 to D15, UI reserved\]

Arrows show direct prerequisites; a phase also needs everything upstream of them. The highlighted formula engine is where the owner's formulas plug in, and the dashed UI phases start once the UI spec arrives.

**Phase gate** (end of every phase): Section 0.4's phase gate, plus every row of the phase ticked with evidence in `CHECKLIST.md`. Fix anything that fails before starting the next phase.

### D0 · Foundations

*Depends on: nothing.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| D0.T1.S1 | Create the Go module and the Wails v3 project (React + TypeScript template, pnpm); pin Go toolchain, Wails CLI, `@wailsio/runtime` | A blank window launches on Windows | `wails3 doctor` clean; `wails3 task build`; run the `.exe` on Windows 10 and 11 |
| D0.T1.S2 | Tooling: golangci-lint config, ESLint, Prettier, Vitest, `sqlc` pinned as a Go tool; Taskfile tasks `gen`, `lint`, `test`, `build` | All tools run clean on the empty app | `wails3 task lint` and `wails3 task test` green |
| D0.T1.S3 | CI: a Windows job (build, lint, tests, binding drift) and a Linux job (`go test -race` on packages that build without Windows; Windows code behind build tags with fakes) | Both jobs run on every push | Pipeline green; a deliberate lint error turns it red |
| D0.T2.S1 | `docs/` files from Sections 1–12; `CHECKLIST.md` with every subtask of this section; `OPEN_QUESTIONS.md`; `DECISIONS.md`; `BACKEND_GAPS.md` seeded with Section 9.5 | Checklist matches this plan exactly | `go run ./scripts/checkchecklist` reports 125 `- [ ]` lines, one per subtask ID |
| D0.T2.S2 | Collect BE artefacts into `docs/reference/`: BE prompt, and when published, `api.md`, OpenAPI export, grant sample + fixture, public keys | Each artefact present, or its absence logged in `BACKEND_GAPS.md` with a date | File listing; gap entries |
| D0.T2.S3 | `internal/app` Kernel: ordered init and shutdown, worker supervisor (start, stop with context, panic recovery and restart with backoff), `config.go` with every Section 2.5 tunable | Workers start and stop cleanly | Unit tests: init order; shutdown under 5 s cancels workers; a panicking worker is logged and restarted; `goleak` finds no leaked goroutine |

### D1 · Platform services

*Depends on: D0.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| D1.T1.S1 | Paths: data root, per-user folders, `backups`, `quarantine`, `logs` | Folders created under `%LOCALAPPDATA%`, never in the install folder | Windows test; `icacls` shows access for the user, SYSTEM and Administrators only |
| D1.T1.S2 | Global `settings.json`: versioned schema, atomic write (temp, flush, `MoveFileEx` with write-through), a corrupt file is moved aside and defaults are used with a notice | Settings survive a kill at any moment | Kill the writer mid-write 100 times; the file always parses; a corrupt-file test |
| D1.T1.S3 | Logging: slog JSON, rotation (10 MB × 10), redacting handler for keys (`password`, `token`, `refresh_token`, `access_token`, `secret`, `code`, `recovery_code`, `otp`, `private_key`, `offline_grant`, `Authorization`) and values (`rt_…`, `Bearer …`) | No secret can reach a log | Test logs each sensitive field and finds only `[REDACTED]`; grep for `rt_` in the test log returns nothing |
| D1.T1.S4 | Single instance with Wails' single-instance option; a second launch focuses the first window | Only one process runs | Launch twice: one process, first window focused |
| D1.T2.S1 | `SecretStore` interface, wincred implementation, in-memory fake, 2,560-byte guard, `UPCA.CricketSummary/` prefix | Contract tests pass on both implementations | Windows integration test (put, get, delete, list); oversize entry refused; entry visible in Credential Manager as a generic credential |
| D1.T2.S2 | `internal/clock`: trusted time, high-water mark, skew, rollback and jump detection, `FakeClock` | Matches Section 3.7 | Table tests: 6-minute rollback → `CLOCK_ROLLBACK`; 4 minutes → fine; forward jump fine; skew over 2 min → warning |
| D1.T2.S3 | Windows power and session events: end-session runs the shutdown path; suspend and resume pause and resume workers | Clean shutdown on log-off | Manual: log off with the app open → log shows clean shutdown and no `running.lock` remains; sleep and resume → sync resumes |

### D2 · Local database, durability and recovery

*Depends on: D1.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| D2.T1.S1 | Driver spike: `modernc.org/sqlite` vs `ncruces/go-sqlite3` on WAL + FULL, STRICT, `json_valid`, FTS5, `VACUUM INTO`, Backup API, `foreign_key_check`, CGO-free Windows build, 100k-row insert and query speed | Driver chosen with evidence | `docs/spikes/sqlite.md` with numbers; decision in `DECISIONS.md` |
| D2.T1.S2 | `store.Open`: writer and reader pools, pragmas and read-back check, `running.lock`, `BEGIN IMMEDIATE` helper with deadline, reader busy retries | Matches 5.1 and 5.2 | Tests: pragmas read back; 4 readers + 1 writer for 10,000 operations with no `SQLITE_BUSY`; a timed-out transaction rolls back |
| D2.T2.S1 | Migration runner: embedded files, checksums, `user_version`, one transaction per migration, pre-migration backup hook, downgrade protection, rollback on failure | Matches 5.3 | Tests: fresh apply; re-run is a no-op; changed checksum refuses start; newer schema opens read-only; a failing migration leaves the database byte-identical (compare `.dump` hashes) |
| D2.T2.S2 | Migration 0001: every mirrored table (4.3) with BE columns, `CHECK`s, `UNIQUE`s, deferred foreign keys and local columns (4.4) | Schema matches BE names and constraints | Table-driven test with one violating insert per constraint (roster slot 21, bowling slot 3, same team twice, milestone 75, batting position 21, …) all failing; `docs/local-db.md` DDL and Mermaid ER regenerate without diff |
| D2.T2.S3 | Migration 0002: operational tables (4.5), append-only triggers on `local_revisions`, indexes (4.6) | Matches 4.5 and 4.6 | `UPDATE local_revisions` raises; `EXPLAIN QUERY PLAN` of the dashboard queries uses the new indexes |
| D2.T2.S4 | `sqlc` configuration with prepared queries; generation in `task gen`; CI drift check | Generated code committed and current | `sqlc generate && git diff --exit-code`; `sqlc vet` |
| D2.T3.S1 | Backup engine: `VACUUM INTO`, flush, SHA-256, verification, manifest, rename (5.4) | A backup is consistent while writes continue | Back up while a writer inserts continuously: the backup verifies and holds an unbroken prefix of commits; manifest hash matches the file |
| D2.T3.S2 | Backup schedule, retention and free-space check (Q-D8) | Matches 5.4 | Time-travel tests: 24 hourly, 14 daily, 5 pre-migration kept; newest good backup of each kind never deleted; low disk → skipped with notice |
| D2.T3.S3 | Export a backup to a chosen folder; restore with verification, `pre_restore` backup and swap | Restore is safe and reversible | Test: damage current DB → restore → content equals the backup; a `pre_restore` backup exists |
| D2.T4.S1 | Startup health check (5.5): missing DB with backups → recovery state; `quick_check` every start; full check after an unclean exit or weekly | Matches 5.5 | One test per branch |
| D2.T4.S2 | Corruption handling: stop writes, quarantine byte-identical copies, recovery state, `recovery_events` and `recovery.log` | Matches 5.6 steps 1–3 | Test flips bytes in a page of a closed DB → open → state `corrupt`; quarantined files hash-equal to the originals; no write happened |
| D2.T4.S3 | Outbox salvage from a quarantined database (5.6 step 4) | Unsent work is recoverable | Test: newer DB with 5 unsent mutations quarantined, older backup restored → the 5 are listed and re-applied; already-sent ones are skipped |
| D2.T4.S4 | Crash harness `upca-cli crashtest` (5.7) with a synthetic command (rows + outbox), kills during writes, backup and migration | Proves durability of the storage layer | Windows run: 200 of 200 kills pass every check; report saved in `docs/evidence/` |
| D2.T4.S5 | Support commands in `upca-cli`: `db check`, `backup`, `restore`, `outbox dump` | Support staff can inspect a database without the UI | Each command tested on the fixture DB; none prints a secret |

### D3 · Rules and overs

*Depends on: D0. Pure Go, no database.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| D3.T1.S1 | `Overs` value object: `FromNotation`, `FromBalls`, `ToNotation`, ratio for rates; pattern `^\d{1,3}(\.[0-5])?$` | Matches BE §9.1 | Unit tests: `"0"`, `"0.5"`, `"12.3"` = 75, `"999.5"` pass; `"12.6"`, `"1.7"`, `"1000"` fail; round trip for 0–5,999 balls |
| D3.T1.S2 | `rules.RefData`: reference flags loaded once per command (dismissal, player type, category, result flags, active flags) | Rules never read codes | Test loads it from a fixture DB; a grep test finds no dismissal code string in `internal/rules` |
| D3.T2.S1 | Master, tournament, player and team field rules (BE §10.9–10.11, §9.3): name lengths and normalisation, category zone, date order, player type rules, 1–2 distinct bowling types, age 5–80, DOB before today | Each rule rejects the bad case with BE's field name | Table-driven tests, one good and one bad case per rule |
| D3.T2.S2 | Roster and squad rules: at most 20, lowest free slot, squad players on the roster, one default captain and one default keeper | Matches BE §9.7 | 20 pass; 21st → `TEAM_FULL` / `SQUAD_FULL`; non-roster squad player refused; gaps in slots are filled first |
| D3.T2.S3 | Match header, officials and result rules: different teams, toss winner in the match, umpire 1 ≠ umpire 2, `requires_winner`, `allows_margin`, player of the match in a squad, overs 1–999 | Matches BE §9.5 | One test per rule; TIE with a winner and WIN without a margin are both refused |
| D3.T2.S4 | Innings and section rules: innings number 1–4 unique, batting team in the match, bowling team derived, captain and keeper in the batting squad, batting ≤ 20 with unique positions and players, squad membership, dismissal flag rules (stumped by the keeper, caught and bowled allowed), 4s and 6s against runs, balls against boundaries, batter milestones, unique bowlers, FOW outgoing batter dismissed in the same innings, extras 0–999, team milestones in multiples of 50, unique over numbers | Every BE §9.5 hard error has a rule | One test per hard error listed in `docs/write-path.md`; 11th wicket accepted with 12 or more batters |
| D3.T2.S5 | Slot reorder planner (6.6): turns current and target slots into collision-free steps, using a free slot or delete-and-recreate | No step ever breaks a unique slot | Property test over random permutations of 1–20 with 0–5 free slots: replaying the steps on a model with the unique constraint never collides and ends at the target |

### D4 · Formula engine

*Depends on: D3. Pure Go, no database.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| D4.T1.S1 | Formula types: `Set`, `Params`, `Ratio` on `big.Rat`, rounding modes, `Computed`, `Status`, `Active` | Matches 8.1 and 8.4 | Unit tests: half-away rounding (2.345 → 2.35, −2.345 → −2.35); nulls propagate; no `float64` in the package (vet test) |
| D4.T1.S2 | Set `be_v1`: every catalogue ID in 8.2 | All formulas implemented | `TestFormulaGoldenVectors` green with at least 3 vectors per formula in `testdata/be_v1/`, null cases included |
| D4.T1.S3 | Consistency checks (8.3), all 12 codes | Matches BE §9.5 warnings | One triggering and one non-triggering test per code using a `ScorecardBuilder`; duration across midnight |
| D4.T1.S4 | Arithmetic guard (8.7): Go test and ESLint rule | Arithmetic outside the engine fails the build | Adding `x / 6` in a non-formula package makes the test fail; removing it passes |
| D4.T1.S5 | `docs/FORMULAS.md` generated from the registry with the 8.6 template, every row `PROVISIONAL` | The owner has a form to fill in | Generator output equals the committed file; row count equals the catalogue size |
| D4.T2.S1 | Fixture `testdata/scorecards/t20_complete.json`: a full two-innings match that adds up, with hand-written `be_v1` expected values (reuse BE's P11 fixture when available) | Fixture reviewed against 8.2 | Every `be_v1` output equals the hand-written value |
| D4.T2.S2 | Set switching: an `owner_v1` placeholder set that embeds `be_v1` and overrides nothing; `calc.NeedsRecalc(stored_set)` | Swapping sets needs no other code change | Test switches `Active` to `owner_v1` and back; all golden tests still pass |

### D5 · API client and mock server

*Depends on: D1.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| D5.T1.S1 | `apiclient` core: `do[T]`, envelope, `APIError`, headers, gzip both ways, `X-Request-Id`, timeouts, retry policy, `Retry-After` | Matches 9.1 | `httptest` tests: every BE error code decodes; gzip both ways; only idempotent calls retry; 429 waits for `Retry-After` on `FakeClock` |
| D5.T1.S2 | Mock BE server `internal/testkit/fakebe`: auth (login, 2FA challenge, refresh rotation, replay window, reuse revoke), keys and Ed25519 grant signing with a test key, devices, sealed offline secret, sync (snapshot, pull, push, ack, status) with a change log, per-user visibility, match locks, field merge, conflict queue, the admin endpoints in 9.2, and fault injection (drop the response after processing, delay, 5xx, 410) | The desktop can be built and tested without the real backend | The mock's own contract tests pass |
| D5.T1.S3 | Typed client modules for every endpoint in 9.2 | One Go method per called endpoint | One `httptest` test per method asserting method, path, body and headers |
| D5.T2.S1 | `docs/api-integration.md` from Section 9 | Map written | Reviewed against BE §10 by a second pass |
| D5.T2.S2 | Contract suite runnable against the mock or a real BE (`UPCA_CONTRACT_BASE_URL`): login, refresh, snapshot, push and pull round trip | Same suite proves the mock matches BE | Green against the mock; green against staging when available, otherwise logged in `BACKEND_GAPS.md` |
| D5.T2.S3 | Completeness checks: every endpoint in BE's `docs/api.md` or OpenAPI appears in the map; every push field in `fieldmap.go` exists in BE's request schemas | No endpoint or field is forgotten | Removing one endpoint from the map makes the test fail |

### D6 · Authentication and offline access

*Depends on: D2, D5.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| D6.T1.S1 | Device identity (3.2): UUIDv7 and X25519 key pair in `device/identity` | Created once and kept | Survives restart and reinstall; public key decodes to 32 bytes |
| D6.T1.S2 | Login (3.3 steps 1–7): every response branch, secrets stored, `local_user`, `last_user_id`, user database created and migrated | Matches 3.3 | One mock test per branch; Credential Manager holds the entries; scanning the SQLite file bytes finds no token |
| D6.T1.S3 | 2FA challenge and offline provisioning (3.3 step 8) with `box.OpenAnonymous` | Matches 3.3 | Mock test: a same-step code is refused and the app asks for the next code; the opened secret equals the mock's |
| D6.T2.S1 | `SessionKeeper`: memory-only access token, refresh 5 min early, one retry on 401, single-flight | Matches 3.4 | 50 concurrent calls with an expired token cause exactly one refresh |
| D6.T2.S2 | Interrupted refresh (pending marker, same `request_id` within 100 s, login after) | Matches 3.4 | Mock drops the response: a retry at 30 s is replayed; at 110 s no retry happens, the state is `LOGIN_REQUIRED`, data intact, and the mock never sees a reuse |
| D6.T2.S3 | Server answer table (3.4) | Each answer handled as specified | One test per row |
| D6.T3.S1 | Grant verification (3.6) and key handling | Matches 3.6 | BE's fixture verifies; one changed byte fails; unknown `kid` fails; wrong user, device or session fails; a key file planted on disk is ignored |
| D6.T3.S2 | Offline TOTP (3.8): RFC 6238 vectors, ±1 step, replay guard, persisted lockout, version change, skew-corrected time | Matches 3.8 | RFC 6238 test vectors pass; the same step twice is refused; 5 wrong codes lock for 30 s and the lock survives a restart |
| D6.T3.S3 | Unlock state machine (3.5) with `auth:state` events | Matches 3.5 | Table test over online/offline × grant valid/expired/invalid × 2FA on/off × secret present/stale × clock rollback; manual: network off, restart Windows, launch → TOTP prompt |
| D6.T4.S1 | Wipe procedure (3.8), resumable | Matches 3.8 | Mock returns `wipe: true` → user folder and secrets gone, wipe-confirm received; a kill between steps 2 and 4 is completed at next launch |
| D6.T4.S2 | Logout, logout everywhere, change password, forgot and reset (503) (3.9) | Matches 3.9 | Mock tests; logout keeps the database and outbox; the unsent-changes warning appears when needed |
| D6.T4.S3 | One database per user (DA8) | Users never see each other's data | Log in as A and create data; log out; log in as B → none of A's rows; back to A → A's rows are there |

### D7 · Local write path: masters, players, teams

*Depends on: D2, D3, D4, D6.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| D7.T1.S1 | Command framework (6.1): readiness, access hook, validation, transaction, shadow, outbox, revision hook, calc hook, events, sync nudge | A failed command leaves nothing behind | Inject a failure after each step in turn: no row, outbox entry or revision remains |
| D7.T1.S2 | Outbox coalescing (6.2), including cancel-on-revert | Every row of the 6.2 table holds | One test per table row |
| D7.T1.S3 | Field map per resource and never-sent fields (6.2) | Mutations carry only allowed push fields | Test per resource type: mutation keys are a subset of the allowed fields; no forbidden field appears |
| D7.T1.S4 | Device access and `CanEdit` (6.3) | Matches 6.3 | Tests: dependency and stub → `READ_ONLY`; delete by a non-owner refused; a master used by a live match → `RESOURCE_IN_USE` |
| D7.T2.S1 | Commands for the five masters: create, update, delete | Matches BE §10.11 rules | Tests assert rows and the exact outbox JSON |
| D7.T2.S2 | Player commands with bowling-type slots, name normalisation, provisional `display_name` = name | Matches BE §9.3 and §9.6 step 8 | BOWLER without types refused; a third type refused; a new player shows its plain name and `pending` |
| D7.T2.S3 | Team and roster commands: add players all-or-nothing in the lowest free slots, captain and keeper flags (one each), remove | Matches BE §9.7 | 20 players accepted; the 21st adds nobody; setting a second default captain clears the first |
| D7.T2.S4 | Delete semantics: local soft delete hides the record; create followed by delete before sending cancels both | Matches 4.1 and 6.2 | Deleted rows vanish from queries; the outbox is empty after create + delete |

### D8 · Match aggregate commands

*Depends on: D7.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| D8.T1.S1 | Match create, update and delete; zone defaults from the tournament; the creating device holds the lock locally; local status prediction (BE §9.8) | Matches 6.1 and 6.4 | Same team twice refused; a new match's `CanEdit` is `direct`; status moves to `in_progress` with the first batting row |
| D8.T1.S2 | Squads, officials and result commands | Matches BE §9.5 and §9.7 | 21st squad player → `SQUAD_FULL`; TIE with a winner refused; same umpire twice refused |
| D8.T1.S3 | Lock modes (6.4): `direct`, `review` with one confirmation per match per session, `read_only`; unconfirmed review edits return `REVIEW_REQUIRED` | Matches 6.4 | Non-holder edit without confirmation → `REVIEW_REQUIRED`; with confirmation → queued; finalized match → `review` |
| D8.T2.S1 | Innings commands | Matches BE §10.13 | Duplicate innings number refused; captain outside the batting squad refused |
| D8.T2.S2 | `ReplaceBatting`, row edits and batter milestones, using the slot planner | Matches 6.6 | 20 rows accepted, 21 refused; swapping positions 1 and 2 in a full card produces mutations the mock server applies in order without a unique error |
| D8.T2.S3 | `ReplaceBowling`, `SetExtras`, `ReplaceFallOfWickets`, team milestones, optional overs table | Matches BE §10.13 | `"4.2"` stored as 26 balls and returned as `"4.2"`; FOW outgoing batter not dismissed → refused |
| D8.T3.S1 | Local revisions for every aggregate write (BE D8 on the device) | Every change records who, what, before and after | Changing one field writes exactly one revision with that field, correct before and after values, the user and the device; revisions are append-only |
| D8.T3.S2 | `l_calc` recomputed on every innings or section write with the active set; set id stored; background recalculation when the set changes | Matches 8.5 and 8.6 step 5 | Entering the fixture through commands gives `l_calc` equal to the hand values; switching the set in a test recalculates every innings |

### D9 · Sync engine

*Depends on: D5, D6, D8.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| D9.T1.S1 | `SyncWorker`: cycle (7.1), triggers (2 s debounce, 5 min interval, network back, manual), one cycle at a time, cancellation | Matches 7.1 | 10 quick commits produce one push about 2 s later; "Sync now" during a cycle is ignored; shutdown cancels a cycle cleanly |
| D9.T1.S2 | `ConnectivityMonitor` | Online state is accurate | Mock availability toggled → state follows within 30 s; Windows network events trigger an immediate check |
| D9.T2.S1 | Snapshot: start, pages, resume, complete, sweep, 410, type-order assertion (7.2) | Matches 7.2 | Mock with 3 users: A's snapshot excludes B's private rows and includes stubs; a kill mid-snapshot resumes from `after_id`; 24 h later → 410 → restart; sweep removes stale clean rows and keeps dirty ones |
| D9.T3.S1 | Pull apply for every `op` (7.5), with rebase, version ordering and unknown types | Matches 7.5 | BE's example: device at seq 8, server at 12 → exactly the visible changes 9–12 applied; `delete`, `revoke`, `stub` tests; rebase keeps dirty fields |
| D9.T3.S2 | Pull page atomicity: page and cursor in one transaction; missing-reference placeholders (4.7) | Cursor never runs ahead of data | Kill mid-apply 50 times: the cursor never points past unapplied data; a page referencing an unknown team gets a placeholder that a later page replaces |
| D9.T3.S3 | `410 CURSOR_EXPIRED` path, ack, status, grant and time updates (7.6) | Matches 7.5 and 7.6 | Mock prunes → 410 → push, then re-snapshot; a failed ack is harmless |
| D9.T4.S1 | Batch builder and freeze (7.3): one batch in flight, one mutation per record, limits, `base_version` at first send, stored exact body | Matches 7.3 | 450 mutations → batches of at most 200 and 2 MB; a second edit of a record waits for the first; a resent body is byte-identical |
| D9.T4.S2 | Push result handling, every row of 7.4 including `duplicate` | Matches 7.4 | One test per row, with the mock forcing each result |
| D9.T4.S3 | Rejected changes: Discard (shadow restore, cascade cancel) and Fix and resend (new mutation id) | Matches 7.4 | A create rejected with `TEAM_FULL` by the server is discarded and the row removed; fix and resend is applied under a new id |
| D9.T4.S4 | Transport failures and batch rebuild rules | Nothing applied twice | Mock processes then drops the response → same batch resent → duplicates, no double apply; a 413 → rebuilt with a new `batch_id` and the same mutation ids |
| D9.T5.S1 | Conflict flows: `conflict_queued` keeps local values; pulled outcomes restore or replace them | Matches 7.4 and 7.5 | Scenario with the mock: admin rejects → shadow restored; admin accepts → server record arrives and the row is clean |
| D9.T5.S2 | Issue views (7.7) and `sync:state` precedence (7.8) | Matches 7.7 and 7.8 | One test per view; a precedence table test |
| D9.T6.S1 | Multi-device scenarios: two app instances with separate data folders against the mock; offline edits for "3 days" (time travel), reconnect, sync in both orders | Devices converge | Both local mirrors equal the server's visible state; no update is lost without a conflict record |
| D9.T6.S2 | Interruption matrix (7.9), every row | Matches 7.9 | One test per row |
| D9.T6.S3 | Crash harness rerun with real commands and pull apply (5.7) | Durability holds end to end | 200 kills, zero violations; report in `docs/evidence/` |

### D10 · Queries, bindings and developer console

*Depends on: D9.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| D10.T1.S1 | Queries: dashboard counts by status from local visible data, match list with filters, sort, search and keyset pagination, form lookups | Matches DS §7 and 10.2 | Fixture tests; `EXPLAIN QUERY PLAN` uses indexes; a list page on 10,000 matches under 50 ms |
| D10.T1.S2 | Scorecard read model: every BE §2 field, both innings, computed values with source and formula set, OG Bat as batting position, stub names | One query object feeds screen and PDF | Fixture → golden JSON; at most 12 SQL queries for a full match (instrumented) |
| D10.T2.S1 | Binding framework (10.1): service registration, context, `AppError` mapping, Super Admin guard, DTO secret scan | Matches 10.1 | Tests; adding a field named `token` to any DTO fails the scan |
| D10.T2.S2 | Services `App`, `Auth`, `TwoFactor`, `Device`, `Reference`, `Master`, `Player`, `Team`, `Match`, `Innings`, `Sync`, `Settings`, `Recovery` (10.2) | Every listed method exists and is tested | A Go test per method through the service; `wails3 generate bindings` shows no drift |
| D10.T2.S3 | Event emitter (10.3) with `data:changed` coalesced per 100 ms | Matches 10.3 | 1,000 rapid commits emit no more than 20 events per second; every event type has a test |
| D10.T3.S1 | Startup host, developer console and typed client layer (12.1) | Everything can be driven without real screens | Manual: from the console, log in → snapshot → create a player → sync → see it pulled on a second instance; Vitest covers `AppError` decoding |
| D10.T3.S2 | `docs/bindings.md` generated from Go doc comments with an example call per method | The UI team has a complete contract | Test fails if an exported method lacks a doc comment or an example |

### D11 · PDF

*Depends on: D10.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| D11.T1.S1 | Library spike (11.4) | Library chosen with evidence | `docs/spikes/pdf.md` with measurements; decision in `DECISIONS.md` |
| D11.T1.S2 | Layout primitives: measured text, wrap then shrink to 7 pt, tables with repeated headers and page breaks, keep-together blocks, grids | Nothing overlaps or overflows | Unit tests with very long names (measured width never exceeds the cell); a 3-page table repeats its header on each page |
| D11.T2.S1 | Scorecard template with every block of 11.3, in order | Matches the UPCA card | `pdftotext` of the fixture contains every label and value on a checklist built from BE §2 |
| D11.T2.S2 | Edge fixtures from DS §15.5 and approved visual baselines | Every edge case renders cleanly | Pixel diff within threshold; a 12-wicket FOW grid wraps to a second row; compared with the owner's card scan and noted in `docs/evidence/` |
| D11.T2.S3 | Export workflow (11.1) and `PdfService` binding: save dialog, filename cleaning, temp file and rename, plain errors | Works offline | Filename tests; manual: export with the network off; export over a file open in a PDF viewer gives a plain message |
| D11.T2.S4 | Status label, unsynced marker and formula footer | Matches 11.3 | Snapshot tests for draft, completed, finalized and dirty matches |

### D12 · Online operations and Super Admin

*Depends on: D10.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| D12.T1.S1 | Lock acquire, release (push first, DA11) and admin transfer | Matches 6.4 | Release refused while pending mutations remain; `MATCH_LOCKED` shows the holder; transfer updates both devices after sync |
| D12.T1.S2 | Finalize with server validation and Super Admin override; admin reopen | Matches 6.4 and BE §9.8 | Warnings → `MATCH_NOT_CONSISTENT` shown with findings; a User sending an override → `FORBIDDEN` before the network; Super Admin → finalized; later edits → `review` mode; reopen → `completed` |
| D12.T1.S3 | Revision and record history views: local revisions merged with server history, de-duplicated by mutation id | One history list per match | Tests with mixed local and server entries |
| D12.T2.S1 | Admin users, devices, sessions and 2FA reset (`AdminService`) | Matches 9.2 | Mock tests; a non-admin call returns `FORBIDDEN` with no request sent |
| D12.T2.S2 | Admin access: grants, hides with cascade, effective access, visibility rebuild, ownership transfer, then an immediate sync | Matches BE §4 and §10.7 | Mock: tournament grant → user B's device receives the match after sync; hide → `revoke` arrives and the match disappears from B's device |
| D12.T2.S3 | Admin reference data: create, update, activate, deactivate (no delete), then pull | Matches BE §10.8 | A deactivated value leaves new-entry lookups but still shows on old records |
| D12.T2.S4 | Admin review queue: list, field-by-field diff, accept, reject, merge (merge fields pass local rules) | Matches BE §10.14 | Scenario: user B's queued edit → admin accepts → B's device pulls the outcome and the new record |
| D12.T3.S1 | Own devices, 2FA management and settings operations through bindings | Matches 3.9 and 10.2 | Mock tests for rename, revoke (with wipe), 2FA setup, confirm, disable, regenerate |

### D13 · Reports

*Depends on: D10.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| D13.T1.S1 | `upca-cli seed-fake`: a small hand-checked dataset and `--large` (10,000 matches) | Both seed deterministically | The same seed produces the same database hash; `--large` completes |
| D13.T1.S2 | Report queries for every `ReportService` method: SQL `GROUP BY` for sums and counts, formulas for every derived figure, only matches where `stats.match_counts` is true | Matches BE §10.15 and Section 8 | Tests on the small dataset with expected numbers written into the test |
| D13.T1.S3 | `ReportService` bindings and filters | Matches 10.2 | Tests, including a user who sees only their own data |

### D14 · Performance and parity

*Depends on: D11, D12, D13.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| D14.T1.S1 | Benchmarks (DS §13.5) on a reference machine (4 cores, 8 GB, SSD, Windows 10): cold and warm start, dashboard, filters, opening a match, PDF, snapshot of 10,000 matches, incremental sync, backup, recovery | Targets met: window under 1.5 s, offline ready under 3 s, list page under 50 ms, match open under 100 ms, PDF under 1 s, backup of the large dataset under 10 s | `docs/perf.md` with measured numbers; no target claimed without a measurement |
| D14.T1.S2 | Search and list tuning; the FTS5 decision (4.6) | Every search under 50 ms on 10,000 matches | Benchmark output; decision in `DECISIONS.md` |
| D14.T1.S3 | Report parity against BE report endpoints (mock or staging) for the same visible data; formula parity job (8.5) | Local and server figures agree | Zero differences, or each difference explained in `DECISIONS.md` and `BACKEND_GAPS.md` |
| D14.T1.S4 | One-hour soak with a sync every minute and steady data entry | No leaks | Goroutine count flat; memory stable; report in `docs/evidence/` |

### D15 · Hardening and packaging

*Depends on: D14.*

| ID | Subtask | Done when | Verify |
| --- | --- | --- | --- |
| D15.T1.S1 | Security pass: secret inventory audit, log scan, DTO scan, no SQL exposed, `gosec` clean, `govulncheck` clean, HTTPS-only base URL in release builds, strict content security policy for the webview, no remote content loaded | `docs/security.md` checklist fully ticked | `govulncheck ./...` clean; after a full scenario run, the logs contain no `rt_`, password or code values |
| D15.T1.S2 | Error message audit | Every `AppError` code has a plain English message; no stack trace or SQL reaches the UI | Test iterates every code |
| D15.T2.S1 | Windows packaging: icon, version info, manifest (per-monitor DPI v2), per-user NSIS installer without admin rights, WebView2 Evergreen bootstrapper, Start menu shortcut, optional signing step (Q-D5) | A clean machine runs the app | Install on clean Windows 10 and 11 VMs with no Go or Node installed → app launches and logs in |
| D15.T2.S2 | Upgrade and uninstall: upgrade keeps data and migrates with a backup; uninstall keeps user data unless the user ticks "Also delete my data" | Data survives upgrades | VM: install v1 → enter data → install v1.1 → data intact; uninstall → data folder kept by default |
| D15.T2.S3 | `README.md` and final docs; `BACKEND_GAPS.md` and `OPEN_QUESTIONS.md` reviewed with the owner | A new developer can build from the README alone | Fresh machine → follow README → build and full test suite green |
| D15.T3.S1 | Final regression | Everything green | Full Go and frontend suites, crash harness, sync scenarios, benchmarks, `upca-cli db check`; every checklist row ticked with evidence |

### D16 onward · UI (reserved)

When the owner delivers the UI spec (12.3), the agent writes phases D16+ in this same format: one subtask per screen or flow, each with Done-when and Verify lines that name the bindings it uses and a manual check on Windows. The splash animation, logo, dashboard, match detail and every form from DS §3–§12 are built there, on top of the finished logic.

## 14. Testing strategy and definition of done

Every rule in this document has at least one test that fails when the rule breaks. Storage tests use real SQLite files, sync tests use the mock backend (and staging when available), and durability is proved by killing real processes.

### 14.1 Test layers

| Layer | Tool | Covers | Runs |
| --- | --- | --- | --- |
| Unit | `go test` | Overs, rules, formulas, coalescing, slot planner, clock, TOTP, grant verification | Every push, Linux and Windows |
| Store | `go test` on temp-dir SQLite files | Migrations, constraints, triggers, backup, restore, integrity | Every push |
| Integration | `go test -tags integration` + `fakebe` | Auth, sync, online operations, admin | Every push |
| Scenario | Two or more app kernels + `fakebe` + `FakeClock` | Multi-device convergence, offline days, conflicts, interruptions | Every push |
| Crash | `upca-cli crashtest` (child process killed with `TerminateProcess`) | Durability, outbox and cursor consistency | Nightly on Windows, and at D2 and D9 gates |
| Windows platform | `go test -tags windows` | Credential Manager, paths, ACLs, single instance, session end | Every push on the Windows runner |
| PDF | `pdftotext` snapshots + `pdftoppm` pixel diffs | Content and layout | Every push |
| Frontend | Vitest | Typed client layer, error decoding, console | Every push |
| Contract | Same suite against `fakebe` and staging | That the mock matches the real BE | Every push (mock); weekly and before release (staging) |
| Performance | `upca-cli bench` on the `--large` dataset | Section D14 targets | Manual, before release |
| Manual | Checklist in `docs/manual-tests.md` | Power loss, offline restart with TOTP, clean-VM install, upgrade | Before release |

### 14.2 Where each DS §15 test lives

| DS requirement | Subtasks |
| --- | --- |
| Database creation, migrations, foreign keys | D2.T2.S1, D2.T2.S2 |
| UUID generation, transaction rollback | D7.T1.S1, D2.T1.S2 |
| WAL, concurrent reads and writes | D2.T1.S2 |
| Backup and restore | D2.T3.S1 – D2.T3.S3 |
| Corruption detection, recovery after abnormal shutdown | D2.T4.S1 – D2.T4.S4, D9.T6.S3 |
| Online login, refresh rotation, revoked sessions | D6.T1.S2, D6.T2.S1 – D6.T2.S3 |
| Offline grant, invalid signature, expiry, device mismatch | D6.T3.S1, D6.T3.S3 |
| TOTP verification, replay, wrong clock | D6.T3.S2, D1.T2.S2 |
| Secure storage failures | D1.T2.S1 |
| Snapshot, snapshot restart | D9.T2.S1 |
| Incremental pull, cursor persistence, revocation | D9.T3.S1, D9.T3.S2 |
| Outbox creation, batch upload, duplicate prevention | D7.T1.S2, D9.T4.S1, D9.T4.S4 |
| Interrupted uploads and downloads | D9.T6.S2, D9.T3.S2 |
| Conflicts and rejected mutations | D9.T5.S1, D9.T4.S3 |
| Match retrieval and relationships | D10.T1.S2 |
| Innings, batting, bowling, dismissals, FOW, milestones | D8.T2.S1 – D8.T2.S3, D3.T2.S4 |
| Overs conversion | D3.T1.S1 |
| Innings totals and match results | D4.T1.S2, D4.T2.S1, D8.T1.S2 |
| PDF cases | D11.T2.S1 – D11.T2.S4 |
| UI tests | Logic covered at binding level (D6.T3.S3, D10.T3.S1); screens tested in D16+ |

### 14.3 Conventions

- Test names carry the subtask ID: `TestD9T3S2_…`, so `go test ./... -run D9T3S2` runs exactly that subtask's checks.
- Build tags: `windows`, `integration`, `crash`, `bench`.
- Every time-dependent test uses `FakeClock`. Every database test uses `t.TempDir()`.
- `internal/testkit` provides builders (`MatchBuilder`, `ScorecardBuilder`) that create a complete, consistent match in one call, so a test can break exactly one thing.
- Golden files change only with `-update` and a reviewed diff.

### 14.4 Definition of done

A **subtask** is done only when all of these are true:

1. Its Done-when line is true and its Verify checks ran and passed.
2. Its tests exist, carry its ID, and pass alone and in the full suite.
3. Lint is clean and generated code (sqlc, bindings, `FORMULAS.md`, `local-db.md`) has no drift.
4. Any new binding is documented in `docs/bindings.md`; any change to the design is in `DECISIONS.md`; any backend need is in `BACKEND_GAPS.md`.
5. The checklist row is ticked with one line of evidence and the work is committed with the subtask ID.

A **phase** is done when every subtask is done and the phase gate passes. The **logic build** is done when D15.T3.S1 passes, `OPEN_QUESTIONS.md` lists only questions the owner has seen, and the two owner inputs (formulas in `FORMULAS.md`, the UI spec for D16+) are the only work left open.
