-- 0002: local operational tables (desktop §4.5). schema_migrations is created
-- by the migration runner itself, before any migration runs.

CREATE TABLE local_user (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  phone TEXT,
  username TEXT,
  name TEXT,
  roles TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(roles)),
  permissions TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(permissions)),
  two_factor_enabled INTEGER NOT NULL DEFAULT 0 CHECK (two_factor_enabled IN (0, 1)),
  must_change_password INTEGER NOT NULL DEFAULT 0 CHECK (must_change_password IN (0, 1)),
  updated_at TEXT NOT NULL
) STRICT;

CREATE TABLE app_settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL CHECK (json_valid(value)),
  updated_at TEXT NOT NULL
) STRICT;

CREATE TABLE sync_state (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  server_device_id TEXT,
  schema_version INTEGER NOT NULL DEFAULT 1,
  last_pulled_seq INTEGER NOT NULL DEFAULT 0 CHECK (last_pulled_seq >= 0),
  last_acked_seq INTEGER NOT NULL DEFAULT 0 CHECK (last_acked_seq >= 0),
  server_seq_seen INTEGER NOT NULL DEFAULT 0,
  oldest_retained_seq INTEGER,
  snapshot_id TEXT,
  snapshot_cursor_seq INTEGER,
  snapshot_status TEXT NOT NULL DEFAULT 'none' CHECK (snapshot_status IN ('none', 'running', 'complete')),
  snapshot_progress TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(snapshot_progress)),
  snapshot_started_at TEXT,
  snapshot_expires_at TEXT,
  snapshot_completed_at TEXT,
  last_push_at TEXT,
  last_pull_at TEXT,
  last_success_at TEXT,
  last_error_code TEXT,
  last_error_at TEXT,
  consecutive_failures INTEGER NOT NULL DEFAULT 0
) STRICT;
INSERT INTO sync_state (id) VALUES (1);

CREATE TABLE outbox (
  mutation_id TEXT PRIMARY KEY CHECK (length(mutation_id) = 36),
  seq INTEGER NOT NULL UNIQUE,
  resource_type TEXT NOT NULL,
  resource_id TEXT NOT NULL CHECK (length(resource_id) = 36),
  root_type TEXT NOT NULL,
  root_id TEXT NOT NULL,
  op TEXT NOT NULL CHECK (op IN ('create', 'update', 'delete')),
  fields TEXT CHECK (fields IS NULL OR json_valid(fields)),
  base_version INTEGER,
  client_changed_at TEXT NOT NULL,
  status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'in_flight', 'applied', 'merged', 'conflict_queued',
                                                             'rejected', 'deferred', 'access_removed', 'cancelled')),
  batch_id TEXT,
  first_sent_at TEXT,
  last_attempt_at TEXT,
  attempts INTEGER NOT NULL DEFAULT 0,
  next_attempt_at TEXT,
  result TEXT CHECK (result IS NULL OR json_valid(result)),
  resulting_version INTEGER,
  error_code TEXT,
  error_details TEXT CHECK (error_details IS NULL OR json_valid(error_details)),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK (op = 'delete' OR fields IS NOT NULL OR status = 'cancelled')
) STRICT;
CREATE INDEX outbox_status_seq ON outbox (status, seq);
CREATE INDEX outbox_resource ON outbox (resource_type, resource_id, status);
CREATE INDEX outbox_root ON outbox (root_id, status);

CREATE TABLE push_batches (
  batch_id TEXT PRIMARY KEY CHECK (length(batch_id) = 36),
  mutation_ids TEXT NOT NULL CHECK (json_valid(mutation_ids)),
  body BLOB NOT NULL,
  body_sha256 TEXT NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('in_flight', 'completed')),
  attempts INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  last_attempt_at TEXT,
  completed_at TEXT
) STRICT;
CREATE UNIQUE INDEX push_batches_one_in_flight ON push_batches (status) WHERE status = 'in_flight';

CREATE TABLE row_shadows (
  resource_type TEXT NOT NULL,
  resource_id TEXT NOT NULL,
  version INTEGER NOT NULL,
  record TEXT NOT NULL CHECK (json_valid(record)),
  saved_at TEXT NOT NULL,
  PRIMARY KEY (resource_type, resource_id)
) STRICT;

CREATE TABLE local_revisions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  match_id TEXT NOT NULL,
  entity_type TEXT NOT NULL,
  entity_id TEXT NOT NULL,
  operation TEXT NOT NULL CHECK (operation IN ('create', 'update', 'delete')),
  changed_fields TEXT NOT NULL CHECK (json_valid(changed_fields)),
  before TEXT CHECK (before IS NULL OR json_valid(before)),
  after TEXT CHECK (after IS NULL OR json_valid(after)),
  user_id TEXT NOT NULL,
  device_id TEXT,
  mutation_id TEXT,
  created_at TEXT NOT NULL
) STRICT;
CREATE INDEX local_revisions_match ON local_revisions (match_id, id);
CREATE INDEX local_revisions_mutation ON local_revisions (mutation_id);
CREATE TRIGGER local_revisions_no_update BEFORE UPDATE ON local_revisions
BEGIN SELECT RAISE(ABORT, 'local_revisions is append-only'); END;
CREATE TRIGGER local_revisions_no_delete BEFORE DELETE ON local_revisions
BEGIN SELECT RAISE(ABORT, 'local_revisions is append-only'); END;

CREATE TABLE sync_failures (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  occurred_at TEXT NOT NULL,
  phase TEXT NOT NULL CHECK (phase IN ('refresh', 'snapshot', 'push', 'pull', 'ack', 'status')),
  http_status INTEGER,
  error_code TEXT NOT NULL,
  message TEXT NOT NULL,
  retryable INTEGER NOT NULL CHECK (retryable IN (0, 1)),
  details TEXT CHECK (details IS NULL OR json_valid(details))
) STRICT;

CREATE TABLE missing_refs (
  resource_type TEXT NOT NULL,
  resource_id TEXT NOT NULL,
  referenced_by_type TEXT NOT NULL,
  referenced_by_id TEXT NOT NULL,
  first_seen_at TEXT NOT NULL,
  PRIMARY KEY (resource_type, resource_id, referenced_by_type, referenced_by_id)
) STRICT;

CREATE TABLE backup_catalog (
  id TEXT PRIMARY KEY,
  path TEXT NOT NULL,
  kind TEXT NOT NULL CHECK (kind IN ('hourly', 'daily', 'pre_migration', 'manual', 'pre_restore')),
  created_at TEXT NOT NULL,
  size_bytes INTEGER NOT NULL,
  sha256 TEXT NOT NULL,
  schema_version INTEGER NOT NULL,
  app_version TEXT NOT NULL,
  verified_at TEXT,
  verify_result TEXT
) STRICT;

CREATE TABLE recovery_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  occurred_at TEXT NOT NULL,
  kind TEXT NOT NULL,
  details TEXT CHECK (details IS NULL OR json_valid(details))
) STRICT;
