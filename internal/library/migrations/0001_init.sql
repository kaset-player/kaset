CREATE TABLE tracks (
  id            TEXT PRIMARY KEY,          -- YouTube video id
  title         TEXT NOT NULL,
  artist        TEXT,                      -- artist yoksa uploader
  album         TEXT,
  duration_sec  INTEGER,
  thumbnail_url TEXT,
  thumb_path    TEXT,                      -- önbellekteki jpg
  file_path     TEXT,                      -- NULL = indirilmemiş
  downloaded_at DATETIME,
  added_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE playlists (
  id           INTEGER PRIMARY KEY,
  name         TEXT NOT NULL UNIQUE,
  source       TEXT NOT NULL DEFAULT 'local',  -- 'local' | 'youtube'
  youtube_id   TEXT,                           -- içe aktarılanlar için
  offline      INTEGER NOT NULL DEFAULT 0,     -- 1 = tüm şarkılar indirilmiş tutulur
  created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE playlist_tracks (
  playlist_id INTEGER NOT NULL REFERENCES playlists(id) ON DELETE CASCADE,
  track_id    TEXT    NOT NULL REFERENCES tracks(id),
  position    INTEGER NOT NULL,
  added_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (playlist_id, track_id)
);

CREATE TABLE downloads (
  track_id   TEXT PRIMARY KEY REFERENCES tracks(id),
  status     TEXT NOT NULL,    -- queued | running | done | failed
  error      TEXT,
  attempts   INTEGER NOT NULL DEFAULT 0,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
