CREATE TABLE local_folders (
  path     TEXT PRIMARY KEY,
  added_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

ALTER TABLE tracks ADD COLUMN source TEXT NOT NULL DEFAULT 'youtube';
ALTER TABLE tracks ADD COLUMN file_size INTEGER;
ALTER TABLE tracks ADD COLUMN file_mtime INTEGER;
ALTER TABLE tracks ADD COLUMN sha256 TEXT;
ALTER TABLE tracks ADD COLUMN missing INTEGER NOT NULL DEFAULT 0;

CREATE INDEX idx_tracks_source_missing ON tracks(source, missing);
CREATE INDEX idx_tracks_sha256 ON tracks(sha256) WHERE sha256 IS NOT NULL;

CREATE TABLE local_match_approvals (
  remote_key  TEXT PRIMARY KEY,
  track_id    TEXT NOT NULL REFERENCES tracks(id) ON DELETE CASCADE,
  approved_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
