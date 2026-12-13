-- 0003: sync engine bookkeeping (desktop §7.2). snapshot_seen records every
-- id a snapshot delivered so completion can sweep rows the server no longer
-- shows this user. It is cleared when a snapshot starts and completes.

CREATE TABLE snapshot_seen (
  resource_type TEXT NOT NULL,
  resource_id TEXT NOT NULL,
  PRIMARY KEY (resource_type, resource_id)
) STRICT, WITHOUT ROWID;
