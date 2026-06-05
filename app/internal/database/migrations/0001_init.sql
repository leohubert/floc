CREATE TABLE meta (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

CREATE TABLE wine (
  id             TEXT PRIMARY KEY,
  lwin           TEXT NOT NULL DEFAULT '',
  name           TEXT NOT NULL,
  name_norm      TEXT NOT NULL,
  producer       TEXT NOT NULL DEFAULT '',
  wine_type      INTEGER NOT NULL,
  color          INTEGER NOT NULL,
  country        TEXT NOT NULL DEFAULT '',
  region         TEXT NOT NULL DEFAULT '',
  appellation    TEXT NOT NULL DEFAULT '',
  appellation_id TEXT NOT NULL DEFAULT '',
  grapes         TEXT NOT NULL DEFAULT '',
  photo_url      TEXT NOT NULL DEFAULT '',
  first_vintage  INTEGER,
  last_vintage   INTEGER,
  pb             BLOB NOT NULL
);
CREATE INDEX idx_wine_type_region ON wine(wine_type, region, appellation);

CREATE TABLE cave (
  id         TEXT PRIMARY KEY,
  name       TEXT NOT NULL,
  rows       INTEGER NOT NULL,
  columns    INTEGER NOT NULL,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL
);

CREATE TABLE cellar_bottle (
  id               TEXT PRIMARY KEY,
  wine_id          TEXT NOT NULL DEFAULT '',
  display_name     TEXT NOT NULL,
  producer         TEXT NOT NULL DEFAULT '',
  wine_type        INTEGER NOT NULL,
  color            INTEGER NOT NULL,
  region           TEXT NOT NULL DEFAULT '',
  appellation      TEXT NOT NULL DEFAULT '',
  grapes           TEXT NOT NULL DEFAULT '',
  photo_url        TEXT NOT NULL DEFAULT '',
  vintage          INTEGER NOT NULL,
  format           INTEGER NOT NULL,
  quantity         INTEGER NOT NULL,
  cave_id          TEXT NOT NULL,
  placed           INTEGER NOT NULL DEFAULT 0,
  row              INTEGER NOT NULL DEFAULT 0,
  col              INTEGER NOT NULL DEFAULT 0,
  override_from    INTEGER,
  override_to      INTEGER,
  override_note    TEXT NOT NULL DEFAULT '',
  added_at         INTEGER NOT NULL,
  added_by_user_id TEXT NOT NULL DEFAULT ''
);
CREATE INDEX idx_bottle_cave ON cellar_bottle(cave_id);
CREATE UNIQUE INDEX idx_bottle_slot ON cellar_bottle(cave_id, row, col) WHERE placed = 1;
