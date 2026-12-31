# UPCA Cricket Summary — desktop app

Offline-first Windows desktop app for UPCA scorecards. Go + Wails v3 + SQLite (WAL, `synchronous=FULL`), React + TypeScript. It signs in and syncs with the UPCA Laravel backend (`../backend`).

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

## Using it

Every read and write needs a signed-in user. There is no offline or developer profile.

1. The app talks to `http://apsir.cricweb.in/api/v1`. To work against a backend on this computer (`cd ../backend && php artisan serve`), sign out, choose **Change** next to the server address on the sign-in screen and enter `http://localhost:8000/api/v1`; clear the box to go back. Any other address must use HTTPS. The site has no certificate yet, so sign-in and data travel unencrypted; once it has one, change `APIBaseURL` in `internal/app/config.go` to `https://`.
2. Sign in with a backend account. The first sign-in downloads a snapshot of everything you can see; after that the app syncs every 5 minutes, 2 seconds after each change, and on **Sync now**.
3. Work offline as usual. Changes wait in the outbox until the server is reachable. Match sections (squads, batting, bowling, fall of wickets, milestones, overs, result) are sent through the REST section endpoints under the match lock; everything else goes through `/sync/push`.
4. Offline access lasts **30 days** from the last successful refresh. After that you are signed out (your local data is kept) and must sign in online.
5. With two-factor authentication on, the app asks for the authenticator code **at every launch**, online or offline. The code is checked on this PC. Five wrong codes lock the unlock for 30 s, doubling up to 15 min.
6. Super Admins see an extra **Super Admin** section: users, access, review queue, reference data. The server enforces every one of those permissions.

Data lives in `%LOCALAPPDATA%\UPCA\CricketSummary\users\<user id>\upca.db`, with verified backups in `backups\` (hourly while data changes, daily, before migrations, manual via Settings). Tokens and keys are kept in Windows Credential Manager, never in SQLite.

## Tests and checks

```bash
go vet . ./internal/... ./scripts/...
go test ./internal/...                 # Go suite (real SQLite files, real Credential Manager on Windows)
# against a running backend (logs in and out; never changes a password):
UPCA_CONTRACT_BASE_URL=http://localhost:8000/api/v1 UPCA_CONTRACT_USER=<user> UPCA_CONTRACT_PASSWORD=<password> go test ./internal/auth/ -run Contract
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
| `internal/apiclient` | Typed REST client for the backend (see `docs/api-integration.md`) |
| `internal/auth` | Sign-in, refresh, offline grant, local TOTP, device identity |
| `internal/syncengine` | Snapshot, pull, push, match section flush |
| `internal/bindings` | Wails services (the UI contract, see `docs/bindings.md`) |
| `internal/platform` | Paths, settings, Credential Manager, Windows specifics |
| `frontend/src/lib` | Typed client layer: AppError decoding, events |
| `frontend/src/screens`, `pages`, `shell` | Sign-in and unlock screens, app pages, navigation |

## Owner inputs still needed

- Cricket formulas: fill in `docs/FORMULAS.md` (all rows are provisional copies of the backend's).
- UI design and screen flow (phases D16+).
- See `docs/OPEN_QUESTIONS.md` (code signing, update channel, …).
