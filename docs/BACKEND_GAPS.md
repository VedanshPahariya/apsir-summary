# Backend gaps

Things the desktop needs that BE does not (yet) provide. Each is worked around with the mock server and must be confirmed by the backend team. Never invent server behaviour silently.

| # | Date | Gap | Desktop workaround | Status |
| --- | --- | --- | --- | --- |
| 1 | 2026-12-10 | Push field names for overs: `overs` / `over` as `"O.B"` strings versus `legal_balls` / `at_balls`. | Push sends `overs` (bowling entries, innings) and `over` (FOW) as `"O.B"`, mirroring the REST FormRequests. | Answered: push section updates take `legal_balls`/`at_balls`, REST takes "O.B"; the desktop sends sections only through REST (decision 2026-12-11) |
| 2 | 2026-12-10 | Whether `deferred` push results are stored as final in `sync_mutations`. They must not be, or a retried mutation returns a stored `deferred` forever. | None possible on the client; retries after 10 deferrals are listed as stuck. | Answered: BE deletes a deferred row on retry (BE DECISIONS P12.T4.S2) |
| 3 | 2026-12-10 | No way to revoke a device when login returns `DEVICE_LIMIT_REACHED` (no session yet). | Show the device list; user revokes from another device or asks the Super Admin. | Open |
| 4 | 2026-12-10 | `match_revisions` are not delivered by sync. | Fetched on demand from `GET /matches/{id}/revisions` when online, cached in `match_revisions`. | Open |
| 5 | 2026-12-10 | No section-level push mutation; unique slot swaps need the planner workaround (desktop §6.6). | Slot planner with free-slot parking or delete-and-recreate. Deferred unique checks within a batch would remove this. | Open |
| 6 | 2026-12-10 | No formula set id in `GET /health` or `GET /sync/status`. | Formula parity job logs mismatches; settings cannot show the server's set id. | Open |
| 7 | 2026-12-10 | No download URL or minimum-version message in the 426 response. | Show the server message only. | Open |
| 8 | 2026-12-10 | Is `scorecard.squad_requires_roster` exposed to clients? | Desktop assumes `true`. | Open |
| 9 | 2026-12-10 | Do push `applied` results include the full `record` (needed for a player's real `display_name`)? | Display name stays the plain name until pull brings the record. | Answered: `applied` carries `record` (`MatchMutationHandler`, LWW handlers) and the desktop applies it |
| 10 | 2026-12-10 | The implemented envelope's `meta` carries only `request_id`; `meta.server_time` and `meta.offline_grant` (BE §8.4 example) are not emitted yet. | Trusted time falls back to the HTTP `Date` header; grants are taken from login/refresh bodies. | Open |
| 11 | 2026-12-10 | Which wicketkeeper a stumping's fielder is compared with: BE requires the innings `wicketkeeper_player_id` to be in the **batting** squad, but the stumping keeper fields for the **bowling** side. | Desktop compares with the fielding side's keeper (the other innings' keeper) and skips the check when unknown. | Open |
| 12 | 2026-12-10 | UUIDv5 namespace for deterministic reference ids (BE §6.1) is not published. | Desktop never generates reference ids; it only stores what sync delivers (DA12). The dev seed uses its own namespace and is never synced. | Open |
| 13 | 2026-12-10 | BE artefacts not yet published: Scramble OpenAPI export, full per-endpoint `docs/api.md`, published key list. The grant sample + fixture **are** published and copied to `docs/reference/`. | Build against the BE build prompt contract and the mock server. | Closed: `openapi.json`, `api.md` published and copied |
| 14 | 2026-12-10 | Whole-overs notation in responses: `"12"` or `"12.0"`? | Desktop accepts both and emits `"12"`. | Answered: BE renders `"12"` |
| 15 | 2026-12-11 | BE does not decode gzipped request bodies (§8.5 says "gzip accepted"). | Requests are plain JSON. | Open |
| 16 | 2026-12-11 | Pull and snapshot rows carry no access level or reason, so edit grants and read-only dependencies look the same. | Owner/Super Admin edit; other visible roots edit optimistically, and a `FORBIDDEN` result marks them read-only (DECISIONS 2026-12-11). | Open |
| 17 | 2026-12-11 | Push refuses section-row creates, squads, match deletes and innings extras/result fields; `CreateInningsAction` needs the squad on the server first. | Match aggregate flushed through REST in dependency order (DECISIONS 2026-12-11). | Open |
| 18 | 2026-12-11 | Section PUTs require a non-empty `entries` and squads need at least one player, so a section the user emptied cannot be cleared on the server. | The PUT is sent; BE's 422 shows in "Rejected" with its message. | Open |
| 19 | 2026-12-11 | `docs/sync.md` lists the user's `sync_conflicts` as the last snapshot type; the snapshot endpoint's type list does not include it. | Conflicts arrive by pull and `GET /sync/conflicts`. | Open |
| 20 | 2026-12-30 | Ordinary users cannot add a district: `POST /admin/reference/{type}` is Super Admin only and push has no district type. | Only a Super Admin can add one while creating a player (online); others are told to ask. | Open |
