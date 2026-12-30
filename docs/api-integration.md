# API integration map

Every route in `docs/reference/openapi.json` (backend P0–P15, base `/api/v1`) and how the desktop app uses it.
Client code: `internal/apiclient` (envelope, `APIError`, retries, one refresh on 401). Section flush: `internal/syncengine/matchflush.go`.
`TestD5T2S3_EveryRouteIsMapped` fails when a route in the OpenAPI file is missing here.

## Conventions

- Envelope `{success,data,meta,error}`; errors become `*apiclient.APIError{Status,Code,Message,Details,RetryAfter,Wipe}`.
- Headers: `Authorization: Bearer` (memory-only access token), `X-Device-Id`, `X-App-Version`, `X-Sync-Schema`, `X-Request-Id` (UUIDv7), `Accept-Encoding: gzip`. Requests are not gzipped (BACKEND_GAPS #15).
- Retries only for idempotent calls, on network errors, 429 (`Retry-After`), 502, 503, 504. A 401 `UNAUTHENTICATED` triggers one single-flight refresh and one retry.
- Bodies are never logged; status, route and timing are.
- Local-first: business data is read from SQLite (snapshot + pull) and written through the outbox. Push carries LWW types; match sections go through the REST section flush (DECISIONS 2026-12-11, BACKEND_GAPS #17).

## Routes

| Route | Desktop use |
| --- | --- |
| `GET /admin/users/{user}/effective-access` | `Client.AdminEffectiveAccess` |
| `GET /admin/access-grants` | `Client.AdminGrants` |
| `POST /admin/access-grants` | `Client.AdminCreateGrant` |
| `DELETE /admin/access-grants/{grant}` | `Client.AdminRevokeGrant` |
| `GET /admin/visibility-blocks` | `Client.AdminBlocks` |
| `POST /admin/visibility-blocks` | `Client.AdminCreateBlock` |
| `DELETE /admin/visibility-blocks/{block}` | `Client.AdminLiftBlock` |
| `POST /admin/visibility/rebuild` | `Client.AdminRebuildVisibility` |
| `GET /admin/users` | `Client.AdminUsers` |
| `POST /admin/users` | `Client.AdminCreateUser` |
| `GET /admin/users/{user}` | `Client.AdminUser` |
| `PATCH /admin/users/{user}` | `Client.AdminUpdateUser` |
| `POST /admin/users/{user}/activate` | `Client.AdminActivateUser` |
| `POST /admin/users/{user}/deactivate` | `Client.AdminDeactivateUser` |
| `POST /admin/users/{user}/password/reset` | `Client.AdminResetPassword` |
| `POST /admin/users/{user}/2fa/reset` | `Client.AdminResetTwoFactor` |
| `GET /admin/users/{user}/devices` | `Client.AdminUserDevices` |
| `POST /admin/users/{user}/sessions/revoke-all` | `Client.AdminRevokeAllSessions` |
| `GET /admin/roles` | `Client.AdminRoles` |
| `DELETE /admin/devices/{device}` | `Client.AdminRevokeDevice` |
| `POST /auth/login` | `Client.Login` → `auth.Manager.Login` |
| `POST /auth/password/forgot` | `Client.ForgotPassword` → `AuthService.ForgotPassword` |
| `POST /auth/password/reset` | `Client.ResetPassword` → `AuthService.ResetPassword` |
| `POST /auth/refresh` | `Client.Refresh` → `Manager` single-flight refresh (pending `request_id` replay) |
| `GET /auth/keys` | `Client.Keys` → `app/grant_keys` |
| `GET /auth/me` | `Client.Me` → profile after login/refresh |
| `POST /auth/logout` | `Client.Logout` → `AuthService.Logout` |
| `POST /auth/logout-all` | `Client.LogoutAll` → `AuthService.LogoutAll` |
| `POST /auth/password/change` | `Client.ChangePassword` → `AuthService.ChangePassword` |
| `GET /admin/sync/conflicts` | `Client.AdminConflicts` |
| `GET /admin/sync/conflicts/{id}` | `Client.AdminConflict` |
| `POST /admin/sync/conflicts/{id}/accept` | `Client.AdminResolveConflict("accept")` |
| `POST /admin/sync/conflicts/{id}/reject` | `Client.AdminResolveConflict("reject")` |
| `POST /admin/sync/conflicts/{id}/merge` | `Client.AdminResolveConflict("merge")` |
| `GET /devices` | `Client.Devices` → `DeviceService.ListMine`, device-limit step |
| `PUT /devices/current` | `Client.UpdateCurrentDevice` → after online auth |
| `PATCH /devices/{device}` | `Client.RenameDevice` → `DeviceService.Rename` |
| `DELETE /devices/{device}` | `Client.RevokeDevice` → `DeviceService.Revoke`, device-limit step |
| `POST /devices/wipe-confirm` | `Client.WipeConfirm` → resumable wipe |
| `GET /health` | `Client.Health` → startup probe, sync connectivity backoff |
| `GET /matches/{matchId}/innings` | not used: data is read from the local database (snapshot + pull) |
| `POST /matches/{matchId}/innings` | section flush: create innings with client id |
| `GET /innings/{id}` | `Client.GetSection` existence check after a lost create |
| `PATCH /innings/{id}` | section flush: innings header (overs as "O.B") |
| `DELETE /innings/{id}` | section flush: innings delete |
| `GET /innings/{id}/batting` | not used: data is read from the local database (snapshot + pull) |
| `PUT /innings/{id}/batting` | section flush: batting with milestones |
| `GET /innings/{id}/bowling` | not used: data is read from the local database (snapshot + pull) |
| `PUT /innings/{id}/bowling` | section flush: bowling |
| `GET /innings/{id}/summary` | not used: data is read from the local database (snapshot + pull) |
| `PUT /innings/{id}/extras` | section flush: extras |
| `GET /innings/{id}/fall-of-wickets` | not used: data is read from the local database (snapshot + pull) |
| `PUT /innings/{id}/fall-of-wickets` | section flush: fall of wickets |
| `GET /innings/{id}/milestones` | not used: data is read from the local database (snapshot + pull) |
| `PUT /innings/{id}/milestones` | section flush: innings milestones |
| `GET /innings/{id}/overs` | not used: data is read from the local database (snapshot + pull) |
| `PUT /innings/{id}/overs` | section flush: over-by-over |
| `GET /grounds` | not used: data is read from the local database (snapshot + pull) |
| `POST /grounds` | not used: local edits go through `/sync/push` or the section flush |
| `GET /grounds/{id}` | not used: data is read from the local database (snapshot + pull) |
| `PATCH /grounds/{id}` | not used: local edits go through `/sync/push` or the section flush |
| `DELETE /grounds/{id}` | not used: local edits go through `/sync/push` or the section flush |
| `GET /grounds/{id}/history` | `Client.History` → `MasterService.History` |
| `GET /umpires` | not used: data is read from the local database (snapshot + pull) |
| `POST /umpires` | not used: local edits go through `/sync/push` or the section flush |
| `GET /umpires/{id}` | not used: data is read from the local database (snapshot + pull) |
| `PATCH /umpires/{id}` | not used: local edits go through `/sync/push` or the section flush |
| `DELETE /umpires/{id}` | not used: local edits go through `/sync/push` or the section flush |
| `GET /umpires/{id}/history` | `Client.History` → `MasterService.History` |
| `GET /referees` | not used: data is read from the local database (snapshot + pull) |
| `POST /referees` | not used: local edits go through `/sync/push` or the section flush |
| `GET /referees/{id}` | not used: data is read from the local database (snapshot + pull) |
| `PATCH /referees/{id}` | not used: local edits go through `/sync/push` or the section flush |
| `DELETE /referees/{id}` | not used: local edits go through `/sync/push` or the section flush |
| `GET /referees/{id}/history` | `Client.History` → `MasterService.History` |
| `GET /scorers` | not used: data is read from the local database (snapshot + pull) |
| `POST /scorers` | not used: local edits go through `/sync/push` or the section flush |
| `GET /scorers/{id}` | not used: data is read from the local database (snapshot + pull) |
| `PATCH /scorers/{id}` | not used: local edits go through `/sync/push` or the section flush |
| `DELETE /scorers/{id}` | not used: local edits go through `/sync/push` or the section flush |
| `GET /scorers/{id}/history` | `Client.History` → `MasterService.History` |
| `GET /matches` | not used: data is read from the local database (snapshot + pull) |
| `POST /matches` | section flush: create match with client id |
| `GET /matches/{id}` | `Client.GetSection` existence check after a lost create |
| `PATCH /matches/{id}` | section flush: match header |
| `DELETE /matches/{id}` | `Client.DeleteMatch` (If-Match) → section flush |
| `PUT /matches/{id}/squads/{teamId}` | section flush: squads (`player_ids`) |
| `PUT /matches/{id}/officials` | not used: local edits go through `/sync/push` or the section flush |
| `GET /matches/{id}/result` | not used: data is read from the local database (snapshot + pull) |
| `PUT /matches/{id}/result` | section flush: result |
| `POST /matches/{id}/lock` | `Client.AcquireLock` → flush, `MatchService.AcquireLock` |
| `DELETE /matches/{id}/lock` | `Client.ReleaseLock` → `MatchService.ReleaseLock` |
| `GET /matches/{id}/revisions` | `Client.Revisions` → `MatchService.ServerRevisions` |
| `GET /matches/{id}/validation` | `Client.MatchValidation` → `MatchService.ServerValidate` |
| `POST /matches/{id}/finalize` | `Client.Finalize` → `MatchService.Finalize` |
| `POST /admin/matches/{id}/lock/transfer` | `Client.AdminTransferLock` → `AdminService` |
| `POST /admin/matches/{id}/reopen` | `Client.AdminReopenMatch` → `AdminService` |
| `POST /admin/ownership/transfer` | `Client.AdminTransferOwnership` → `AdminService` |
| `GET /players` | not used: data is read from the local database (snapshot + pull) |
| `POST /players` | not used: local edits go through `/sync/push` or the section flush |
| `GET /players/{id}` | not used: data is read from the local database (snapshot + pull) |
| `PATCH /players/{id}` | not used: local edits go through `/sync/push` or the section flush |
| `DELETE /players/{id}` | not used: local edits go through `/sync/push` or the section flush |
| `PUT /players/{id}/bowling-types` | not used: local edits go through `/sync/push` or the section flush |
| `GET /players/{id}/history` | `Client.History` → `MasterService.History` |
| `GET /reference` | `Client.Reference`: right after a reference value is saved, and every 30 minutes in a sync cycle |
| `GET /zones` | not used: data is read from the local database (snapshot + pull) |
| `GET /districts` | not used: data is read from the local database (snapshot + pull) |
| `GET /competition-categories` | not used: data is read from the local database (snapshot + pull) |
| `GET /player-types` | not used: data is read from the local database (snapshot + pull) |
| `GET /batting-styles` | not used: data is read from the local database (snapshot + pull) |
| `GET /bowling-types` | not used: data is read from the local database (snapshot + pull) |
| `GET /dismissal-types` | not used: data is read from the local database (snapshot + pull) |
| `GET /result-types` | not used: data is read from the local database (snapshot + pull) |
| `POST /admin/reference/{type}` | `Client.AdminCreateReference` |
| `PATCH /admin/reference/{type}/{id}` | `Client.AdminUpdateReference` (If-Match) |
| `POST /admin/reference/{type}/{id}/deactivate` | `Client.AdminSetReferenceActive(false)` |
| `POST /admin/reference/{type}/{id}/activate` | `Client.AdminSetReferenceActive(true)` |
| `GET /dashboard/summary` | not used: reports and dashboard are computed locally from synced data |
| `GET /reports/players/by-district` | not used: reports and dashboard are computed locally from synced data |
| `GET /reports/players/by-zone` | not used: reports and dashboard are computed locally from synced data |
| `GET /reports/players/by-batting-style` | not used: reports and dashboard are computed locally from synced data |
| `GET /reports/players/by-bowling-type` | not used: reports and dashboard are computed locally from synced data |
| `GET /reports/tournaments` | not used: reports and dashboard are computed locally from synced data |
| `GET /reports/matches/by-tournament` | not used: reports and dashboard are computed locally from synced data |
| `GET /reports/matches/by-zone-category` | not used: reports and dashboard are computed locally from synced data |
| `GET /reports/matches/results` | not used: reports and dashboard are computed locally from synced data |
| `GET /reports/teams/{id}/players` | not used: reports and dashboard are computed locally from synced data |
| `GET /reports/batting` | not used: reports and dashboard are computed locally from synced data |
| `GET /reports/bowling` | not used: reports and dashboard are computed locally from synced data |
| `GET /reports/players/{id}/performance` | not used: reports and dashboard are computed locally from synced data |
| `GET /reports/innings` | not used: reports and dashboard are computed locally from synced data |
| `GET /reports/innings/{id}/fall-of-wickets` | not used: reports and dashboard are computed locally from synced data |
| `POST /sync/push` | `Client.Push` (exact frozen body) → `syncengine` push |
| `GET /sync/pull` | `Client.Pull` → `syncengine` pull |
| `POST /sync/snapshot` | `Client.StartSnapshot` → `syncengine` snapshot |
| `GET /sync/snapshot/{snapshotId}/{resourceType}` | `Client.SnapshotPage` → snapshot pages |
| `POST /sync/snapshot/{snapshotId}/complete` | `Client.CompleteSnapshot` → complete and sweep |
| `GET /sync/status` | `Client.SyncStatus` (every 5th cycle) |
| `POST /sync/ack` | `Client.Ack` |
| `GET /sync/mutations/{mutationId}` | `Client.Mutation` → outcome lookup |
| `GET /sync/conflicts` | not used: own conflict outcomes arrive through pull (`sync_conflicts`) |
| `GET /teams` | not used: data is read from the local database (snapshot + pull) |
| `POST /teams` | not used: local edits go through `/sync/push` or the section flush |
| `GET /teams/{id}` | not used: data is read from the local database (snapshot + pull) |
| `PATCH /teams/{id}` | not used: local edits go through `/sync/push` or the section flush |
| `DELETE /teams/{id}` | not used: local edits go through `/sync/push` or the section flush |
| `GET /teams/{id}/players` | not used: data is read from the local database (snapshot + pull) |
| `POST /teams/{id}/players` | not used: local edits go through `/sync/push` or the section flush |
| `PATCH /teams/{id}/players/{playerId}` | not used: local edits go through `/sync/push` or the section flush |
| `DELETE /teams/{id}/players/{playerId}` | not used: local edits go through `/sync/push` or the section flush |
| `GET /teams/{id}/history` | `Client.History` → `MasterService.History` |
| `GET /tournaments` | not used: data is read from the local database (snapshot + pull) |
| `POST /tournaments` | not used: local edits go through `/sync/push` or the section flush |
| `GET /tournaments/{id}` | not used: data is read from the local database (snapshot + pull) |
| `PATCH /tournaments/{id}` | not used: local edits go through `/sync/push` or the section flush |
| `DELETE /tournaments/{id}` | not used: local edits go through `/sync/push` or the section flush |
| `GET /tournaments/{id}/history` | `Client.History` → `MasterService.History` |
| `POST /auth/2fa/challenge` | `Client.Challenge` → `Manager.SubmitTwoFactor` |
| `GET /auth/2fa` | `Client.TwoFactorStatus` → `TwoFactorService.Status` |
| `POST /auth/2fa/setup` | `Client.TwoFactorSetup` → `TwoFactorService.BeginSetup` |
| `POST /auth/2fa/confirm` | `Client.TwoFactorConfirm` → `TwoFactorService.Confirm` |
| `POST /auth/2fa/disable` | `Client.TwoFactorDisable` → `TwoFactorService.Disable` |
| `POST /auth/2fa/recovery-codes` | `Client.TwoFactorRecoveryCodes` → `TwoFactorService.RegenerateRecoveryCodes` |
| `POST /auth/2fa/offline-secret` | `Client.OfflineSecret` → `Manager.ProvisionTOTP` (`box.OpenAnonymous`) |

165 routes; 91 used by the desktop app, 74 deliberately unused.
