# API surface (P15.T2.S1)

Every route under `/api/v1`, verified against the route table by
`php artisan upca:docs:verify`. Responses use the envelope
`{success, data, meta, error}`; `error` carries `{code, message, details}`.

## Authentication and health

Login, refresh rotation, logout, passwords and TOTP; every response carries a request id and, on auth routes, a fresh offline grant.

- **`auth.2fa.status`** — GET api/v1/auth/2fa
- **`auth.2fa.challenge`** — POST api/v1/auth/2fa/challenge
- **`auth.2fa.confirm`** — POST api/v1/auth/2fa/confirm
- **`auth.2fa.disable`** — POST api/v1/auth/2fa/disable
- **`auth.2fa.offline-secret`** — POST api/v1/auth/2fa/offline-secret
- **`auth.2fa.recovery-codes`** — POST api/v1/auth/2fa/recovery-codes
- **`auth.2fa.setup`** — POST api/v1/auth/2fa/setup
- **`auth.keys`** — GET api/v1/auth/keys
- **`auth.login`** — POST api/v1/auth/login
- **`logout`** — POST api/v1/auth/logout
- **`logout-all`** — POST api/v1/auth/logout-all
- **`me`** — GET api/v1/auth/me
- **`password.change`** — POST api/v1/auth/password/change
- **`password.forgot`** — POST api/v1/auth/password/forgot
- **`password.reset`** — POST api/v1/auth/password/reset
- **`auth.refresh`** — POST api/v1/auth/refresh
- **`health`** — GET api/v1/health

## Devices

The device registry a user owns; deactivation breaks its sessions and grants.

- **`devices.index`** — GET api/v1/devices
- **`devices.current`** — PUT api/v1/devices/current
- **`devices.wipe-confirm`** — POST api/v1/devices/wipe-confirm
- **`devices.update`** — PATCH api/v1/devices/{device}
- **`devices.revoke`** — DELETE api/v1/devices/{device}

## Users

Self-service profile and password; admin user management (Super Admin).

- **`admin.users.index`** — GET api/v1/admin/users
- **`admin.users.store`** — POST api/v1/admin/users
- **`admin.users.show`** — GET api/v1/admin/users/{user}
- **`admin.users.update`** — PATCH api/v1/admin/users/{user}
- **`admin.users.2fa-reset`** — POST api/v1/admin/users/{user}/2fa/reset
- **`admin.users.activate`** — POST api/v1/admin/users/{user}/activate
- **`admin.users.deactivate`** — POST api/v1/admin/users/{user}/deactivate
- **`admin.users.devices`** — GET api/v1/admin/users/{user}/devices
- **`admin.users.effective-access`** — GET api/v1/admin/users/{user}/effective-access
- **`admin.users.password-reset`** — POST api/v1/admin/users/{user}/password/reset
- **`admin.ownership.transfer`** — POST api/v1/admin/ownership/transfer
- **`admin.users.revoke-all`** — POST api/v1/admin/users/{user}/sessions/revoke-all

## Admin

Super Admin device/session revocation.

- **`admin.grants.index`** — GET api/v1/admin/access-grants
- **`admin.grants.store`** — POST api/v1/admin/access-grants
- **`admin.grants.revoke`** — DELETE api/v1/admin/access-grants/{grant}
- **`admin.devices.revoke`** — DELETE api/v1/admin/devices/{device}
- **`admin.matches.lock-transfer`** — POST api/v1/admin/matches/{id}/lock/transfer
- **`admin.matches.reopen`** — POST api/v1/admin/matches/{id}/reopen
- **`admin.reference.store`** — POST api/v1/admin/reference/{type}
- **`admin.reference.update`** — PATCH api/v1/admin/reference/{type}/{id}
- **`admin.reference.activate`** — POST api/v1/admin/reference/{type}/{id}/activate
- **`admin.reference.deactivate`** — POST api/v1/admin/reference/{type}/{id}/deactivate
- **`admin.roles`** — GET api/v1/admin/roles
- **`admin.blocks.index`** — GET api/v1/admin/visibility-blocks
- **`admin.blocks.store`** — POST api/v1/admin/visibility-blocks
- **`admin.blocks.lift`** — DELETE api/v1/admin/visibility-blocks/{block}
- **`admin.visibility.rebuild`** — POST api/v1/admin/visibility/rebuild

## Reference data

Global lookup types, active and inactive, with versions.

- **`reference.index`** — GET api/v1/reference

## Masters

Tournaments and officials; writes are If-Match guarded and audited.

- **`grounds.index`** — GET api/v1/grounds
- **`grounds.store`** — POST api/v1/grounds
- **`grounds.show`** — GET api/v1/grounds/{id}
- **`grounds.update`** — PATCH api/v1/grounds/{id}
- **`grounds.destroy`** — DELETE api/v1/grounds/{id}
- **`grounds.history`** — GET api/v1/grounds/{id}/history
- **`referees.index`** — GET api/v1/referees
- **`referees.store`** — POST api/v1/referees
- **`referees.show`** — GET api/v1/referees/{id}
- **`referees.update`** — PATCH api/v1/referees/{id}
- **`referees.destroy`** — DELETE api/v1/referees/{id}
- **`referees.history`** — GET api/v1/referees/{id}/history
- **`reports.matches.by-tournament`** — GET api/v1/reports/matches/by-tournament
- **`reports.tournaments`** — GET api/v1/reports/tournaments
- **`scorers.index`** — GET api/v1/scorers
- **`scorers.store`** — POST api/v1/scorers
- **`scorers.show`** — GET api/v1/scorers/{id}
- **`scorers.update`** — PATCH api/v1/scorers/{id}
- **`scorers.destroy`** — DELETE api/v1/scorers/{id}
- **`scorers.history`** — GET api/v1/scorers/{id}/history
- **`tournaments.index`** — GET api/v1/tournaments
- **`tournaments.store`** — POST api/v1/tournaments
- **`tournaments.show`** — GET api/v1/tournaments/{id}
- **`tournaments.update`** — PATCH api/v1/tournaments/{id}
- **`tournaments.destroy`** — DELETE api/v1/tournaments/{id}
- **`tournaments.history`** — GET api/v1/tournaments/{id}/history
- **`umpires.index`** — GET api/v1/umpires
- **`umpires.store`** — POST api/v1/umpires
- **`umpires.show`** — GET api/v1/umpires/{id}
- **`umpires.update`** — PATCH api/v1/umpires/{id}
- **`umpires.destroy`** — DELETE api/v1/umpires/{id}
- **`umpires.history`** — GET api/v1/umpires/{id}/history

## Players

Player CRUD with bowling-type slots and the name dedupe allocator.

- **`player-types.index`** — GET api/v1/player-types
- **`players.index`** — GET api/v1/players
- **`players.store`** — POST api/v1/players
- **`players.show`** — GET api/v1/players/{id}
- **`players.update`** — PATCH api/v1/players/{id}
- **`players.destroy`** — DELETE api/v1/players/{id}
- **`players.bowling-types`** — PUT api/v1/players/{id}/bowling-types
- **`players.history`** — GET api/v1/players/{id}/history
- **`teams.roster`** — GET api/v1/teams/{id}/players
- **`teams.add-players`** — POST api/v1/teams/{id}/players
- **`teams.update-roster-row`** — PATCH api/v1/teams/{id}/players/{player_id}
- **`teams.remove-player`** — DELETE api/v1/teams/{id}/players/{player_id}

## Teams

Teams and their rosters; the 20-slot limit and unique slots are enforced.

- **`teams.index`** — GET api/v1/teams
- **`teams.store`** — POST api/v1/teams
- **`teams.show`** — GET api/v1/teams/{id}
- **`teams.update`** — PATCH api/v1/teams/{id}
- **`teams.destroy`** — DELETE api/v1/teams/{id}
- **`teams.history`** — GET api/v1/teams/{id}/history

## Matches and scorecards

Match lifecycle, locks, squads, officials, innings and every scorecard section; totals are computed, never stored from the client.

- **`innings.show`** — GET api/v1/innings/{id}
- **`innings.update`** — PATCH api/v1/innings/{id}
- **`innings.destroy`** — DELETE api/v1/innings/{id}
- **`innings.batting`** — GET api/v1/innings/{id}/batting
- **`innings.batting.put`** — PUT api/v1/innings/{id}/batting
- **`innings.bowling`** — GET api/v1/innings/{id}/bowling
- **`innings.bowling.put`** — PUT api/v1/innings/{id}/bowling
- **`innings.extras`** — PUT api/v1/innings/{id}/extras
- **`innings.fow`** — GET api/v1/innings/{id}/fall-of-wickets
- **`innings.fow.put`** — PUT api/v1/innings/{id}/fall-of-wickets
- **`innings.milestones`** — GET api/v1/innings/{id}/milestones
- **`innings.milestones.put`** — PUT api/v1/innings/{id}/milestones
- **`innings.overs`** — GET api/v1/innings/{id}/overs
- **`innings.overs.put`** — PUT api/v1/innings/{id}/overs
- **`innings.summary`** — GET api/v1/innings/{id}/summary
- **`matches.index`** — GET api/v1/matches
- **`matches.store`** — POST api/v1/matches
- **`matches.show`** — GET api/v1/matches/{id}
- **`matches.update`** — PATCH api/v1/matches/{id}
- **`matches.destroy`** — DELETE api/v1/matches/{id}
- **`matches.finalize`** — POST api/v1/matches/{id}/finalize
- **`matches.innings.index`** — GET api/v1/matches/{id}/innings
- **`matches.innings.store`** — POST api/v1/matches/{id}/innings
- **`matches.lock`** — POST api/v1/matches/{id}/lock
- **`matches.unlock`** — DELETE api/v1/matches/{id}/lock
- **`matches.officials`** — PUT api/v1/matches/{id}/officials
- **`matches.result`** — GET api/v1/matches/{id}/result
- **`matches.result.put`** — PUT api/v1/matches/{id}/result
- **`matches.revisions`** — GET api/v1/matches/{id}/revisions
- **`matches.squads`** — PUT api/v1/matches/{id}/squads/{team_id}
- **`matches.validation`** — GET api/v1/matches/{id}/validation
- **`reports.innings`** — GET api/v1/reports/innings
- **`reports.innings.fow`** — GET api/v1/reports/innings/{id}/fall-of-wickets
- **`reports.matches.by-zone-category`** — GET api/v1/reports/matches/by-zone-category
- **`reports.matches.results`** — GET api/v1/reports/matches/results

## Sync

The offline protocol: snapshot, pull, push, ack, status and both conflict views.

- **`admin.conflicts.index`** — GET api/v1/admin/sync/conflicts
- **`admin.conflicts.show`** — GET api/v1/admin/sync/conflicts/{id}
- **`admin.conflicts.accept`** — POST api/v1/admin/sync/conflicts/{id}/accept
- **`admin.conflicts.merge`** — POST api/v1/admin/sync/conflicts/{id}/merge
- **`admin.conflicts.reject`** — POST api/v1/admin/sync/conflicts/{id}/reject
- **`sync.ack`** — POST api/v1/sync/ack
- **`sync.conflicts`** — GET api/v1/sync/conflicts
- **`sync.mutation`** — GET api/v1/sync/mutations/{mutationId}
- **`sync.pull`** — GET api/v1/sync/pull
- **`sync.push`** — POST api/v1/sync/push
- **`sync.snapshot.start`** — POST api/v1/sync/snapshot
- **`sync.snapshot.complete`** — POST api/v1/sync/snapshot/{snapshotId}/complete
- **`sync.snapshot.page`** — GET api/v1/sync/snapshot/{snapshotId}/{resourceType}
- **`sync.status`** — GET api/v1/sync/status

## Dashboard and reports

Visibility-scoped SQL aggregates; statistics count completed and finalized matches only.

- **`dashboard.summary`** — GET api/v1/dashboard/summary
- **`reports.batting`** — GET api/v1/reports/batting
- **`reports.bowling`** — GET api/v1/reports/bowling
- **`reports.players.by-batting-style`** — GET api/v1/reports/players/by-batting-style
- **`reports.players.by-bowling-type`** — GET api/v1/reports/players/by-bowling-type
- **`reports.players.by-district`** — GET api/v1/reports/players/by-district
- **`reports.players.by-zone`** — GET api/v1/reports/players/by-zone
- **`reports.players.performance`** — GET api/v1/reports/players/{id}/performance
- **`reports.teams.players`** — GET api/v1/reports/teams/{id}/players

## Other

- **`batting-styles.index`** — GET api/v1/batting-styles
- **`bowling-types.index`** — GET api/v1/bowling-types
- **`competition-categories.index`** — GET api/v1/competition-categories
- **`dismissal-types.index`** — GET api/v1/dismissal-types
- **`districts.index`** — GET api/v1/districts
- **`result-types.index`** — GET api/v1/result-types
- **`zones.index`** — GET api/v1/zones
