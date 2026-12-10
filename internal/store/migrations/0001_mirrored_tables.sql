-- 0001: every BE table a device can receive (BE §6.3–6.7, desktop §4.3),
-- same names, columns, ids and enum codes, plus local l_* columns (§4.4).
--
-- Conventions (DECISIONS.md):
--  * Every table is STRICT. Enums are TEXT with CHECK IN (BE values).
--  * FKs are DEFERRABLE INITIALLY DEFERRED. BE's RESTRICT becomes NO ACTION,
--    because SQLite applies RESTRICT immediately even when deferred, which
--    would break pull pages that delete before they re-insert.
--  * Aggregate children cascade from their parent on hard delete.
--  * Columns pointing at server-only tables (owner_user_id, created_by, …,
--    *_device_id, finalized_by, locked_by_user_id) have no FK.
--  * Stubs (l_is_stub = 1) keep id and name only; NOT NULL rules on roots that
--    can be stubbed are CHECK (l_is_stub = 1 OR …).
--  * Slot/position uniques are partial (WHERE deleted_at IS NULL) so a local
--    soft delete does not block the slot.
--  * version = 0 marks a local create the server has not confirmed yet.

-- ───────────────────────── Reference data ─────────────────────────

CREATE TABLE zones (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  zone_name TEXT NOT NULL,
  code TEXT NOT NULL,
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  sort_order INTEGER NOT NULL DEFAULT 0,
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  field_clock TEXT CHECK (field_clock IS NULL OR json_valid(field_clock)),
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT,
  UNIQUE (zone_name),
  UNIQUE (code)
) STRICT;

CREATE TABLE districts (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  name TEXT NOT NULL,
  zone_id TEXT REFERENCES zones (id) DEFERRABLE INITIALLY DEFERRED,
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  sort_order INTEGER NOT NULL DEFAULT 0,
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  field_clock TEXT CHECK (field_clock IS NULL OR json_valid(field_clock)),
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT,
  UNIQUE (name)
) STRICT;
CREATE INDEX districts_zone ON districts (zone_id);

CREATE TABLE competition_categories (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  code TEXT NOT NULL,
  name TEXT NOT NULL,
  requires_zone INTEGER NOT NULL DEFAULT 0 CHECK (requires_zone IN (0, 1)),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  sort_order INTEGER NOT NULL DEFAULT 0,
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  field_clock TEXT CHECK (field_clock IS NULL OR json_valid(field_clock)),
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT,
  UNIQUE (code)
) STRICT;

CREATE TABLE player_types (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  code TEXT NOT NULL,
  name TEXT NOT NULL,
  requires_batting_style INTEGER NOT NULL DEFAULT 0 CHECK (requires_batting_style IN (0, 1)),
  requires_bowling_type INTEGER NOT NULL DEFAULT 0 CHECK (requires_bowling_type IN (0, 1)),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  sort_order INTEGER NOT NULL DEFAULT 0,
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  field_clock TEXT CHECK (field_clock IS NULL OR json_valid(field_clock)),
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT,
  UNIQUE (code)
) STRICT;

CREATE TABLE batting_styles (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  code TEXT NOT NULL,
  name TEXT NOT NULL,
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  field_clock TEXT CHECK (field_clock IS NULL OR json_valid(field_clock)),
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT,
  UNIQUE (code)
) STRICT;

CREATE TABLE bowling_types (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  code TEXT NOT NULL,
  name TEXT NOT NULL,
  family TEXT NOT NULL CHECK (family IN ('fast', 'spin')),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  sort_order INTEGER NOT NULL DEFAULT 0,
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  field_clock TEXT CHECK (field_clock IS NULL OR json_valid(field_clock)),
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT,
  UNIQUE (code)
) STRICT;

CREATE TABLE dismissal_types (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  code TEXT NOT NULL,
  name TEXT NOT NULL,
  sort_order INTEGER NOT NULL DEFAULT 0,
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  is_out INTEGER NOT NULL CHECK (is_out IN (0, 1)),
  counts_as_wicket INTEGER NOT NULL CHECK (counts_as_wicket IN (0, 1)),
  credited_to_bowler INTEGER NOT NULL CHECK (credited_to_bowler IN (0, 1)),
  bowler_rule TEXT NOT NULL CHECK (bowler_rule IN ('required', 'forbidden')),
  fielder_rule TEXT NOT NULL CHECK (fielder_rule IN ('required', 'optional', 'forbidden')),
  fielder_must_be_keeper INTEGER NOT NULL DEFAULT 0 CHECK (fielder_must_be_keeper IN (0, 1)),
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  field_clock TEXT CHECK (field_clock IS NULL OR json_valid(field_clock)),
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT,
  UNIQUE (code)
) STRICT;

CREATE TABLE result_types (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  code TEXT NOT NULL,
  name TEXT NOT NULL,
  requires_winner INTEGER NOT NULL DEFAULT 0 CHECK (requires_winner IN (0, 1)),
  allows_margin INTEGER NOT NULL DEFAULT 0 CHECK (allows_margin IN (0, 1)),
  is_active INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  field_clock TEXT CHECK (field_clock IS NULL OR json_valid(field_clock)),
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT,
  UNIQUE (code)
) STRICT;

-- ───────────────────────── Masters (scoped roots) ─────────────────────────

CREATE TABLE tournaments (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  name TEXT NOT NULL,
  season TEXT,
  competition_category_id TEXT REFERENCES competition_categories (id) DEFERRABLE INITIALLY DEFERRED,
  zone_id TEXT REFERENCES zones (id) DEFERRABLE INITIALLY DEFERRED,
  start_date TEXT,
  end_date TEXT,
  owner_user_id TEXT,
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  field_clock TEXT CHECK (field_clock IS NULL OR json_valid(field_clock)),
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT,
  CHECK (l_is_stub = 1 OR (competition_category_id IS NOT NULL AND owner_user_id IS NOT NULL)),
  CHECK (start_date IS NULL OR end_date IS NULL OR end_date >= start_date)
) STRICT;
CREATE INDEX tournaments_category_zone ON tournaments (competition_category_id, zone_id);
CREATE INDEX tournaments_name ON tournaments (name COLLATE NOCASE);
CREATE INDEX tournaments_owner ON tournaments (owner_user_id);
CREATE INDEX tournaments_sync ON tournaments (l_sync_state);

CREATE TABLE grounds (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  name TEXT NOT NULL,
  owner_user_id TEXT,
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  field_clock TEXT CHECK (field_clock IS NULL OR json_valid(field_clock)),
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT,
  CHECK (l_is_stub = 1 OR owner_user_id IS NOT NULL)
) STRICT;
CREATE INDEX grounds_name ON grounds (name COLLATE NOCASE);
CREATE INDEX grounds_sync ON grounds (l_sync_state);

CREATE TABLE umpires (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  name TEXT NOT NULL,
  owner_user_id TEXT,
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  field_clock TEXT CHECK (field_clock IS NULL OR json_valid(field_clock)),
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT,
  CHECK (l_is_stub = 1 OR owner_user_id IS NOT NULL)
) STRICT;
CREATE INDEX umpires_name ON umpires (name COLLATE NOCASE);
CREATE INDEX umpires_sync ON umpires (l_sync_state);

CREATE TABLE referees (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  name TEXT NOT NULL,
  owner_user_id TEXT,
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  field_clock TEXT CHECK (field_clock IS NULL OR json_valid(field_clock)),
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT,
  CHECK (l_is_stub = 1 OR owner_user_id IS NOT NULL)
) STRICT;
CREATE INDEX referees_name ON referees (name COLLATE NOCASE);
CREATE INDEX referees_sync ON referees (l_sync_state);

CREATE TABLE scorers (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  name TEXT NOT NULL,
  owner_user_id TEXT,
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  field_clock TEXT CHECK (field_clock IS NULL OR json_valid(field_clock)),
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT,
  CHECK (l_is_stub = 1 OR owner_user_id IS NOT NULL)
) STRICT;
CREATE INDEX scorers_name ON scorers (name COLLATE NOCASE);
CREATE INDEX scorers_sync ON scorers (l_sync_state);

-- ───────────────────────── Players ─────────────────────────

CREATE TABLE players (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  name TEXT NOT NULL,
  display_name TEXT NOT NULL,
  name_seq INTEGER CHECK (name_seq IS NULL OR name_seq >= 1),
  dedupe_key TEXT CHECK (dedupe_key IS NULL OR length(dedupe_key) = 64),
  district_id TEXT REFERENCES districts (id) DEFERRABLE INITIALLY DEFERRED,
  zone_id TEXT REFERENCES zones (id) DEFERRABLE INITIALLY DEFERRED,
  player_type_id TEXT REFERENCES player_types (id) DEFERRABLE INITIALLY DEFERRED,
  batting_style_id TEXT REFERENCES batting_styles (id) DEFERRABLE INITIALLY DEFERRED,
  age INTEGER,
  date_of_birth TEXT,
  owner_user_id TEXT,
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  field_clock TEXT CHECK (field_clock IS NULL OR json_valid(field_clock)),
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT,
  CHECK (l_is_stub = 1 OR (district_id IS NOT NULL AND player_type_id IS NOT NULL AND owner_user_id IS NOT NULL
                            AND age IS NOT NULL AND age BETWEEN 5 AND 80))
) STRICT;
CREATE UNIQUE INDEX players_dedupe ON players (dedupe_key, name_seq);
CREATE INDEX players_display_name ON players (display_name COLLATE NOCASE);
CREATE INDEX players_district ON players (district_id);
CREATE INDEX players_zone ON players (zone_id);
CREATE INDEX players_type ON players (player_type_id);
CREATE INDEX players_style ON players (batting_style_id);
CREATE INDEX players_owner ON players (owner_user_id);
CREATE INDEX players_sync ON players (l_sync_state);

CREATE TABLE player_bowling_types (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  player_id TEXT NOT NULL REFERENCES players (id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
  bowling_type_id TEXT NOT NULL REFERENCES bowling_types (id) DEFERRABLE INITIALLY DEFERRED,
  slot INTEGER NOT NULL CHECK (slot IN (1, 2)),
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  field_clock TEXT CHECK (field_clock IS NULL OR json_valid(field_clock)),
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT
) STRICT;
CREATE UNIQUE INDEX pbt_player_type ON player_bowling_types (player_id, bowling_type_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX pbt_player_slot ON player_bowling_types (player_id, slot) WHERE deleted_at IS NULL;
CREATE INDEX pbt_type ON player_bowling_types (bowling_type_id);

-- ───────────────────────── Teams ─────────────────────────

CREATE TABLE teams (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  team_name TEXT NOT NULL,
  short_name TEXT,
  zone_id TEXT REFERENCES zones (id) DEFERRABLE INITIALLY DEFERRED,
  district_id TEXT REFERENCES districts (id) DEFERRABLE INITIALLY DEFERRED,
  owner_user_id TEXT,
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  field_clock TEXT CHECK (field_clock IS NULL OR json_valid(field_clock)),
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT,
  CHECK (l_is_stub = 1 OR owner_user_id IS NOT NULL)
) STRICT;
CREATE INDEX teams_name ON teams (team_name COLLATE NOCASE);
CREATE INDEX teams_zone ON teams (zone_id);
CREATE INDEX teams_owner ON teams (owner_user_id);
CREATE INDEX teams_sync ON teams (l_sync_state);

CREATE TABLE team_players (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  team_id TEXT NOT NULL REFERENCES teams (id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
  player_id TEXT NOT NULL REFERENCES players (id) DEFERRABLE INITIALLY DEFERRED,
  slot INTEGER NOT NULL CHECK (slot BETWEEN 1 AND 20),
  is_default_captain INTEGER NOT NULL DEFAULT 0 CHECK (is_default_captain IN (0, 1)),
  is_default_wicketkeeper INTEGER NOT NULL DEFAULT 0 CHECK (is_default_wicketkeeper IN (0, 1)),
  joined_at TEXT,
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  field_clock TEXT CHECK (field_clock IS NULL OR json_valid(field_clock)),
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT
) STRICT;
CREATE UNIQUE INDEX team_players_player ON team_players (team_id, player_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX team_players_slot ON team_players (team_id, slot) WHERE deleted_at IS NULL;
CREATE INDEX team_players_player_idx ON team_players (player_id);

-- ───────────────────────── Matches and scorecards ─────────────────────────

CREATE TABLE matches (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  tournament_id TEXT REFERENCES tournaments (id) DEFERRABLE INITIALLY DEFERRED,
  zone_id TEXT REFERENCES zones (id) DEFERRABLE INITIALLY DEFERRED,
  match_number TEXT,
  team_a_id TEXT REFERENCES teams (id) DEFERRABLE INITIALLY DEFERRED,
  team_b_id TEXT REFERENCES teams (id) DEFERRABLE INITIALLY DEFERRED,
  overs_per_innings INTEGER CHECK (overs_per_innings IS NULL OR overs_per_innings BETWEEN 1 AND 999),
  toss_winner_team_id TEXT REFERENCES teams (id) DEFERRABLE INITIALLY DEFERRED,
  toss_decision TEXT CHECK (toss_decision IS NULL OR toss_decision IN ('bat', 'bowl')),
  match_date TEXT,
  match_time TEXT,
  ground_id TEXT REFERENCES grounds (id) DEFERRABLE INITIALLY DEFERRED,
  umpire_1_id TEXT REFERENCES umpires (id) DEFERRABLE INITIALLY DEFERRED,
  umpire_2_id TEXT REFERENCES umpires (id) DEFERRABLE INITIALLY DEFERRED,
  referee_id TEXT REFERENCES referees (id) DEFERRABLE INITIALLY DEFERRED,
  scorer_id TEXT REFERENCES scorers (id) DEFERRABLE INITIALLY DEFERRED,
  result_type_id TEXT REFERENCES result_types (id) DEFERRABLE INITIALLY DEFERRED,
  winner_team_id TEXT REFERENCES teams (id) DEFERRABLE INITIALLY DEFERRED,
  win_margin INTEGER CHECK (win_margin IS NULL OR win_margin >= 0),
  win_margin_type TEXT CHECK (win_margin_type IS NULL OR win_margin_type IN ('runs', 'wickets')),
  result_text TEXT,
  player_of_match_id TEXT REFERENCES players (id) DEFERRABLE INITIALLY DEFERRED,
  status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'in_progress', 'completed', 'finalized')),
  finalized_at TEXT,
  finalized_by TEXT,
  locked_device_id TEXT,
  locked_by_user_id TEXT,
  locked_at TEXT,
  owner_user_id TEXT,
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT,
  CHECK (l_is_stub = 1 OR (tournament_id IS NOT NULL AND team_a_id IS NOT NULL AND team_b_id IS NOT NULL
                            AND match_date IS NOT NULL AND owner_user_id IS NOT NULL)),
  CHECK (team_a_id IS NULL OR team_a_id <> team_b_id)
) STRICT;
CREATE INDEX matches_tournament_date ON matches (tournament_id, match_date);
CREATE INDEX matches_zone_date ON matches (zone_id, match_date);
CREATE INDEX matches_date ON matches (match_date DESC);
CREATE INDEX matches_status_date ON matches (status, match_date);
CREATE INDEX matches_team_a ON matches (team_a_id);
CREATE INDEX matches_team_b ON matches (team_b_id);
CREATE INDEX matches_result_type ON matches (result_type_id);
CREATE INDEX matches_owner ON matches (owner_user_id);
CREATE INDEX matches_sync ON matches (l_sync_state);

CREATE TABLE match_squads (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  match_id TEXT NOT NULL REFERENCES matches (id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
  team_id TEXT NOT NULL REFERENCES teams (id) DEFERRABLE INITIALLY DEFERRED,
  player_id TEXT NOT NULL REFERENCES players (id) DEFERRABLE INITIALLY DEFERRED,
  slot INTEGER NOT NULL CHECK (slot BETWEEN 1 AND 20),
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT
) STRICT;
CREATE UNIQUE INDEX match_squads_player ON match_squads (match_id, player_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX match_squads_slot ON match_squads (match_id, team_id, slot) WHERE deleted_at IS NULL;
CREATE INDEX match_squads_player_idx ON match_squads (player_id);

CREATE TABLE innings (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  match_id TEXT NOT NULL REFERENCES matches (id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
  innings_number INTEGER NOT NULL CHECK (innings_number BETWEEN 1 AND 4),
  batting_team_id TEXT NOT NULL REFERENCES teams (id) DEFERRABLE INITIALLY DEFERRED,
  bowling_team_id TEXT NOT NULL REFERENCES teams (id) DEFERRABLE INITIALLY DEFERRED,
  started_at TEXT,
  finished_at TEXT,
  duration_minutes INTEGER CHECK (duration_minutes IS NULL OR duration_minutes >= 0),
  captain_player_id TEXT REFERENCES players (id) DEFERRABLE INITIALLY DEFERRED,
  wicketkeeper_player_id TEXT REFERENCES players (id) DEFERRABLE INITIALLY DEFERRED,
  byes INTEGER NOT NULL DEFAULT 0 CHECK (byes BETWEEN 0 AND 999),
  leg_byes INTEGER NOT NULL DEFAULT 0 CHECK (leg_byes BETWEEN 0 AND 999),
  wides INTEGER NOT NULL DEFAULT 0 CHECK (wides BETWEEN 0 AND 999),
  no_balls INTEGER NOT NULL DEFAULT 0 CHECK (no_balls BETWEEN 0 AND 999),
  penalty_runs INTEGER NOT NULL DEFAULT 0 CHECK (penalty_runs BETWEEN 0 AND 999),
  legal_balls INTEGER CHECK (legal_balls IS NULL OR legal_balls >= 0),
  wickets INTEGER CHECK (wickets IS NULL OR wickets >= 0),
  status TEXT NOT NULL DEFAULT 'not_started' CHECK (status IN ('not_started', 'in_progress', 'closed')),
  closure TEXT CHECK (closure IS NULL OR closure IN ('all_out', 'overs_complete', 'declared', 'target_reached', 'abandoned', 'other')),
  comments TEXT,
  runs_by_bat INTEGER,
  extras_total INTEGER,
  grand_total INTEGER,
  computed_wickets INTEGER,
  totals_computed_at TEXT,
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT,
  l_calc TEXT CHECK (l_calc IS NULL OR json_valid(l_calc)),
  l_calc_formula_set TEXT,
  CHECK (batting_team_id <> bowling_team_id)
) STRICT;
CREATE UNIQUE INDEX innings_number ON innings (match_id, innings_number) WHERE deleted_at IS NULL;
CREATE INDEX innings_batting_team ON innings (batting_team_id);

CREATE TABLE batting_entries (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  innings_id TEXT NOT NULL REFERENCES innings (id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
  batting_position INTEGER NOT NULL CHECK (batting_position BETWEEN 1 AND 20),
  player_id TEXT NOT NULL REFERENCES players (id) DEFERRABLE INITIALLY DEFERRED,
  dismissal_type_id TEXT REFERENCES dismissal_types (id) DEFERRABLE INITIALLY DEFERRED,
  fielder_player_id TEXT REFERENCES players (id) DEFERRABLE INITIALLY DEFERRED,
  fielder_name TEXT,
  bowler_player_id TEXT REFERENCES players (id) DEFERRABLE INITIALLY DEFERRED,
  runs INTEGER NOT NULL DEFAULT 0 CHECK (runs >= 0),
  minutes INTEGER CHECK (minutes IS NULL OR minutes >= 0),
  balls INTEGER CHECK (balls IS NULL OR balls >= 0),
  fours INTEGER NOT NULL DEFAULT 0 CHECK (fours >= 0),
  sixes INTEGER NOT NULL DEFAULT 0 CHECK (sixes >= 0),
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT
) STRICT;
CREATE UNIQUE INDEX batting_position ON batting_entries (innings_id, batting_position) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX batting_player ON batting_entries (innings_id, player_id) WHERE deleted_at IS NULL;
CREATE INDEX batting_player_idx ON batting_entries (player_id);
CREATE INDEX batting_bowler ON batting_entries (bowler_player_id);
CREATE INDEX batting_fielder ON batting_entries (fielder_player_id);
CREATE INDEX batting_dismissal ON batting_entries (dismissal_type_id);

CREATE TABLE batting_milestones (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  batting_entry_id TEXT NOT NULL REFERENCES batting_entries (id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
  milestone_runs INTEGER NOT NULL CHECK (milestone_runs > 0 AND milestone_runs % 50 = 0),
  minutes INTEGER CHECK (minutes IS NULL OR minutes >= 0),
  balls INTEGER CHECK (balls IS NULL OR balls >= 0),
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT
) STRICT;
CREATE UNIQUE INDEX batting_milestone ON batting_milestones (batting_entry_id, milestone_runs) WHERE deleted_at IS NULL;

CREATE TABLE bowling_entries (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  innings_id TEXT NOT NULL REFERENCES innings (id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
  bowling_order INTEGER NOT NULL CHECK (bowling_order >= 1),
  player_id TEXT NOT NULL REFERENCES players (id) DEFERRABLE INITIALLY DEFERRED,
  bowling_type_id TEXT REFERENCES bowling_types (id) DEFERRABLE INITIALLY DEFERRED,
  legal_balls INTEGER NOT NULL DEFAULT 0 CHECK (legal_balls >= 0),
  maidens INTEGER NOT NULL DEFAULT 0 CHECK (maidens >= 0),
  runs_conceded INTEGER NOT NULL DEFAULT 0 CHECK (runs_conceded >= 0),
  wickets INTEGER NOT NULL DEFAULT 0 CHECK (wickets >= 0),
  wides INTEGER NOT NULL DEFAULT 0 CHECK (wides >= 0),
  no_balls INTEGER NOT NULL DEFAULT 0 CHECK (no_balls >= 0),
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT
) STRICT;
CREATE UNIQUE INDEX bowling_player ON bowling_entries (innings_id, player_id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX bowling_order ON bowling_entries (innings_id, bowling_order) WHERE deleted_at IS NULL;
CREATE INDEX bowling_player_idx ON bowling_entries (player_id);
CREATE INDEX bowling_type_idx ON bowling_entries (bowling_type_id);

CREATE TABLE fall_of_wickets (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  innings_id TEXT NOT NULL REFERENCES innings (id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
  wicket_number INTEGER NOT NULL CHECK (wicket_number >= 1),
  score INTEGER NOT NULL DEFAULT 0 CHECK (score >= 0),
  at_balls INTEGER CHECK (at_balls IS NULL OR at_balls >= 0),
  outgoing_batting_entry_id TEXT REFERENCES batting_entries (id) DEFERRABLE INITIALLY DEFERRED,
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT
) STRICT;
CREATE UNIQUE INDEX fow_number ON fall_of_wickets (innings_id, wicket_number) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX fow_outgoing ON fall_of_wickets (innings_id, outgoing_batting_entry_id) WHERE deleted_at IS NULL;

CREATE TABLE innings_milestones (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  innings_id TEXT NOT NULL REFERENCES innings (id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
  milestone_runs INTEGER NOT NULL CHECK (milestone_runs > 0 AND milestone_runs % 50 = 0),
  minutes INTEGER CHECK (minutes IS NULL OR minutes >= 0),
  balls INTEGER CHECK (balls IS NULL OR balls >= 0),
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT
) STRICT;
CREATE UNIQUE INDEX innings_milestone ON innings_milestones (innings_id, milestone_runs) WHERE deleted_at IS NULL;

CREATE TABLE innings_overs (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  innings_id TEXT NOT NULL REFERENCES innings (id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED,
  over_number INTEGER NOT NULL CHECK (over_number >= 1),
  runs INTEGER NOT NULL DEFAULT 0 CHECK (runs >= 0),
  wickets INTEGER NOT NULL DEFAULT 0 CHECK (wickets >= 0),
  bowler_player_id TEXT REFERENCES players (id) DEFERRABLE INITIALLY DEFERRED,
  version INTEGER NOT NULL DEFAULT 1 CHECK (version >= 0),
  created_by TEXT, updated_by TEXT, created_device_id TEXT, updated_device_id TEXT,
  created_at TEXT, updated_at TEXT, deleted_at TEXT, last_change_seq INTEGER,
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'dependency' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT
) STRICT;
CREATE UNIQUE INDEX innings_over ON innings_overs (innings_id, over_number) WHERE deleted_at IS NULL;

-- ───────────────────────── Conflicts and history ─────────────────────────

-- Only this user's rows, as sync delivers them. No FK on match_id: a
-- conflict outlives a revoked match.
CREATE TABLE sync_conflicts (
  id TEXT PRIMARY KEY CHECK (length(id) = 36),
  match_id TEXT,
  resource_type TEXT NOT NULL,
  resource_id TEXT NOT NULL,
  mutation_id TEXT,
  user_id TEXT,
  device_id TEXT,
  kind TEXT NOT NULL CHECK (kind IN ('match_locked', 'match_finalized', 'stale_base', 'field_overwrite', 'stale_delete')),
  base_version INTEGER,
  server_version INTEGER,
  incoming TEXT CHECK (incoming IS NULL OR json_valid(incoming)),
  server_snapshot TEXT CHECK (server_snapshot IS NULL OR json_valid(server_snapshot)),
  status TEXT NOT NULL CHECK (status IN ('pending', 'accepted', 'rejected', 'merged', 'auto_resolved')),
  resolved_by TEXT,
  resolved_at TEXT,
  resolution_note TEXT,
  resulting_version INTEGER,
  created_at TEXT,
  updated_at TEXT,
  l_sync_state TEXT NOT NULL DEFAULT 'synced' CHECK (l_sync_state IN ('synced','pending','in_flight','conflict','rejected')),
  l_access_level TEXT NOT NULL DEFAULT 'view' CHECK (l_access_level IN ('view','edit')),
  l_access_reason TEXT NOT NULL DEFAULT 'owner' CHECK (l_access_reason IN ('owner','grant','dependency','stub','local')),
  l_is_stub INTEGER NOT NULL DEFAULT 0 CHECK (l_is_stub IN (0, 1)),
  l_dirty_fields TEXT NOT NULL DEFAULT '[]' CHECK (json_valid(l_dirty_fields)),
  l_updated_at TEXT
) STRICT;
CREATE INDEX sync_conflicts_status ON sync_conflicts (status, match_id);
CREATE INDEX sync_conflicts_mutation ON sync_conflicts (mutation_id);

-- A read cache of GET /matches/{id}/revisions (BE does not sync revisions).
CREATE TABLE match_revisions (
  id INTEGER PRIMARY KEY,
  match_id TEXT NOT NULL,
  entity_type TEXT NOT NULL,
  entity_id TEXT NOT NULL,
  operation TEXT NOT NULL CHECK (operation IN ('create', 'update', 'delete')),
  changed_fields TEXT CHECK (changed_fields IS NULL OR json_valid(changed_fields)),
  before TEXT CHECK (before IS NULL OR json_valid(before)),
  after TEXT CHECK (after IS NULL OR json_valid(after)),
  user_id TEXT NOT NULL,
  device_id TEXT,
  approved_by TEXT,
  source TEXT CHECK (source IS NULL OR source IN ('rest', 'sync', 'conflict_resolution', 'admin')),
  sync_mutation_id TEXT,
  client_changed_at TEXT,
  server_changed_at TEXT NOT NULL,
  match_version INTEGER,
  fetched_at TEXT NOT NULL
) STRICT;
CREATE INDEX match_revisions_match ON match_revisions (match_id, id);
