# UPCA Cricket Summary — desktop app

Offline-first Windows desktop app for UPCA scorecards. Go + Wails v3 + SQLite (WAL, `synchronous=FULL`), React + TypeScript. It syncs with the Laravel backend once that integration lands.

The build follows `docs/reference/desktop-build-prompt.md`. Progress is tracked row by row in [`docs/CHECKLIST.md`](docs/CHECKLIST.md); design changes are in [`docs/DECISIONS.md`](docs/DECISIONS.md), backend needs in [`docs/BACKEND_GAPS.md`](docs/BACKEND_GAPS.md).

## Requirements

- Windows 10 22H2 or Windows 11 (x64) with the WebView2 runtime
- Go 1.26.5 (pinned by `toolchain` in `go.mod`)
- Wails CLI v3.0.0: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0`
- Node.js 24 and pnpm

## Build and run

```bash
wails3 task build          # regenerates bindings, builds the frontend, produces bin/upca.exe
bin/upca.exe
wails3 task dev            # development mode with hot reload
```

## Using it today (no backend yet)

Online sign-in arrives with the backend integration. Until then a **developer profile** stores everything locally (it is never synced, and release builds refuse it):

1. Start the app. The developer console lists every binding method.
2. Run `DevService.StartProfile` (`["Developer", false]`; `true` for Super Admin). This seeds the reference data (dismissal and bowling types from the BE spec; placeholder zones and districts) and opens a local database.
3. Run `DevService.SeedFakeData` for a complete, consistent sample T20 match, or create your own: `MasterService.CreateTournament` → `TeamService.Create` → `PlayerService.Create` → `TeamService.AddPlayers` → `MatchService.Create` → `MatchService.SetSquad` → `InningsService.*`.
4. `MatchService.Get` returns the full scorecard with totals, rates and consistency warnings. Every change waits in the outbox (`SyncService.PendingChanges`) for the server.

Data lives in `%LOCALAPPDATA%\UPCA\CricketSummary\users\<user id>\upca.db`, with verified backups in `backups\` (hourly while data changes, daily, before migrations, manual via `SettingsService.BackupNow`).

## Tests and checks

```bash
go vet . ./internal/... ./scripts/...
go test ./internal/...                 # Go suite (real SQLite files, real Credential Manager on Windows)
go run ./scripts/gendocs -check        # docs/bindings.md, docs/FORMULAS.md, console catalogue up to date
cd frontend && pnpm typecheck && pnpm test
```

After changing a binding: `wails3 generate bindings -clean=true -ts -i` and `go run ./scripts/gendocs`.

## Layout

| Path | Role |
| --- | --- |
| `main.go` | Wails app: kernel, services, single instance, window |
| `internal/app` | Kernel: startup state machine, per-user session, workers, recovery |
| `internal/store` | SQLite: open + pragma checks, migrations, transactions, backup, restore |
| `internal/core` | Every local write: one command = one transaction (rows, outbox, revisions, l_calc) |
| `internal/rules` | BE §9.5 hard validation rules, roster limits, slot planner |
| `internal/formulas` | All cricket arithmetic, as swappable formula sets (`be_v1` provisional) |
| `internal/query` | Read models: lists, dashboard, scorecard, reference |
| `internal/bindings` | Wails services (the UI contract, see `docs/bindings.md`) |
| `internal/platform` | Paths, settings, Credential Manager, Windows specifics |
| `frontend/src/lib` | Typed client layer: AppError decoding, events |
| `frontend/src/devconsole` | Developer console (until the owner's UI spec arrives) |

## Owner inputs still needed

- Cricket formulas: fill in `docs/FORMULAS.md` (all rows are provisional copies of the backend's).
- UI design and screen flow (phases D16+).
- See `docs/OPEN_QUESTIONS.md` (logo, code signing, update channel, …).
