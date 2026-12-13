# Offline-first Sync Protocol

Derived from the build prompt, Section 8.

## Cycle

1. Refresh token if needed → `POST /auth/refresh`.
2. `POST /sync/push {batch_id, mutations[]}` → per-mutation results.
3. Loop `GET /sync/pull?cursor=N` until `has_more = false`.
4. `POST /sync/ack {cursor}`.

## Ordering guarantee

Seqs are allocated **at the end of each write transaction, under a row lock** on `sync_sequence` (single row): `SELECT … FOR UPDATE`, assign `last_seq+1…+n`, insert `change_log` rows, set `last_change_seq` on changed rows, commit. Seq order equals commit order. The lock is held only milliseconds.

## Snapshot (initial download)

1. `POST /sync/snapshot` records `last_seq` as `cursor_seq`, returns resource types + counts.
2. `GET /sync/snapshot/{id}/{type}?after_id=&limit=1000` in fixed order: reference → masters → players → player_bowling_types → teams → team_players → matches → match_squads → innings → batting_entries → batting_milestones → bowling_entries → fall_of_wickets → innings_milestones → innings_overs → user's sync_conflicts. Keyset-paginated by `id`; resumable via `after_id`; expires after 24 h.
3. `POST /sync/snapshot/{id}/complete` sets the device cursor to `cursor_seq`; client then pulls from there.

## Pull

- Scan `change_log` where `seq > cursor` and (`audience_user_id` NULL or = user), seq order.
- Keep if targeted at user or root in `visibility_index` (Super Admin: all).
- De-duplicate per resource: earliest position, latest state (parents stay ahead of children).
- Serialize with the same API Resources REST uses.
- `next_cursor` = last **scanned** seq.
- `op` meanings: `upsert` (replace if version newer), `delete` (remove locally), `revoke` (lost access: delete row + children; move outbox items to "access removed"), `stub` (keep only id + display_name; read-only).
- Cursor older than oldest retained row → 410 `CURSOR_EXPIRED` ⇒ push, then snapshot.

## Push

- `create` sends all fields; `update` only changed fields; `delete` none. `base_version` = last-seen version (null for create). Limits: 200 mutations / 2 MB; gzip accepted.
- Batch idempotency: completed batch returns stored results. Mutation idempotency: existing `mutation_id` returns stored result with `duplicate: true`.
- Per mutation: validate with the same rule classes as REST, check access and conflict rules, apply through the Action in **its own transaction** (sync_mutations row inserted in the same transaction). Missing parent → `deferred` + `DEPENDENCY_MISSING`.
- Result statuses: `applied` (store returned version), `merged` (replace local row with returned record), `conflict_queued` (await review), `rejected` (show errors), `deferred` (retry).

## Conflict rules

**Field-level LWW (players, teams, rosters, masters):** `base_version` current → apply. Else per incoming field: unchanged since base → apply; changed → later `client_changed_at` wins (clamped to server time; tie keeps server). Losers stored as `auto_resolved` conflicts; result `merged`. Update on deleted → `RECORD_DELETED`. Stale delete → `STALE_DELETE`. Business-rule violations never merge.

**Match aggregate (lock + review):**

| Situation | Result |
| --- | --- |
| Lock holder, not finalized, base current | `applied` + revision |
| Lock holder, stale base | `conflict_queued` (stale_base) |
| No/other lock holder | `conflict_queued` (match_locked) |
| Finalized | `conflict_queued` (match_finalized) |
| Cannot edit | `rejected` FORBIDDEN |

Lock holder review outcome: accept / reject / merge; revision records submitter as `user_id`, Super Admin as `approved_by`.

## Pruning and device health

- `ack` records `last_acked_seq`. `PruneChangeLog` removes rows past 180 days, then hard-deletes stale soft-deleted records. `sync_mutations`/`sync_batches` kept 180 days.
- `GET /sync/status`: server seq, cursor, lag, pending conflicts, oldest retained seq, server time, fresh offline grant.

## Client contract (simulated in backend tests)

- UUIDv7 ids; outbox in creation order; never change a mutation after first send.
- Push before pull; pull until done.
- Apply each pull page in one SQLite transaction with deferred FKs; save cursor in it; then ack.
- 426 → block sync, prompt update. 410 → push, then snapshot. 401 `SESSION_REVOKED` + wipe → delete local DB + keychain.
- Headers: `X-App-Version`, `X-Sync-Schema`, `X-Device-Id`, `Accept-Encoding: gzip`.
