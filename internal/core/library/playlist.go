package library

import (
	"context"
	"database/sql"
	"errors"
)

// Playlist describes a saved ordered collection.
type Playlist struct {
	Name    string `json:"name"`
	Source  string `json:"source"`
	Offline bool   `json:"offline"`
	Count   int    `json:"track_count"`
}

// Track is the stored metadata for a YouTube or local audio track.
type Track struct {
	ID        string
	Title     string
	Artist    string
	Album     string
	Duration  float64
	Thumbnail string
	ThumbPath string
	Path      string
	Source    string
	FileSize  int64
	FileMtime int64
	SHA256    string
	Missing   bool
}

// CreatePlaylist saves an empty local playlist.
func (s *Store) CreatePlaylist(ctx context.Context, name string) error {
	_, err := s.db.ExecContext(ctx, "INSERT INTO playlists(name) VALUES (?)", name)
	return err
}

// Playlists returns all saved playlists with their track counts.
func (s *Store) Playlists(ctx context.Context) ([]Playlist, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.name, p.source, p.offline, count(t.track_id)
		FROM playlists p LEFT JOIN playlist_tracks t ON t.playlist_id = p.id
		GROUP BY p.id ORDER BY p.name COLLATE NOCASE, p.id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	list := []Playlist{}
	for rows.Next() {
		var p Playlist
		if err := rows.Scan(&p.Name, &p.Source, &p.Offline, &p.Count); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// PlaylistTracks returns the tracks in playlist order.
func (s *Store) PlaylistTracks(ctx context.Context, name string) ([]Track, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id, t.title, coalesce(t.artist, ''), coalesce(t.duration_sec,0),
			coalesce(t.thumbnail_url, ''), coalesce(t.file_path, '')
		FROM playlists p LEFT JOIN playlist_tracks pt ON pt.playlist_id = p.id
			LEFT JOIN tracks t ON t.id = pt.track_id
		WHERE p.name = ? ORDER BY pt.position`, name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	list := []Track{}
	found := false
	for rows.Next() {
		found = true
		var id, title sql.NullString
		var t Track
		if err := rows.Scan(&id, &title, &t.Artist, &t.Duration, &t.Thumbnail, &t.Path); err != nil {
			return nil, err
		}
		if id.Valid {
			t.ID, t.Title = id.String, title.String
			list = append(list, t)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrNotFound
	}
	return list, nil
}

func playlistID(ctx context.Context, tx *sql.Tx, name string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, "SELECT id FROM playlists WHERE name = ?", name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return id, err
}

func putTrack(ctx context.Context, tx *sql.Tx, track Track) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO tracks(id,title,artist,duration_sec,thumbnail_url)
		VALUES (?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET title = excluded.title,
		artist = coalesce(nullif(excluded.artist,''), tracks.artist),
		duration_sec = coalesce(nullif(excluded.duration_sec,0), tracks.duration_sec),
		thumbnail_url = coalesce(nullif(excluded.thumbnail_url,''), tracks.thumbnail_url)`,
		track.ID, track.Title, track.Artist, track.Duration, track.Thumbnail)
	return err
}

func appendTrack(ctx context.Context, tx *sql.Tx, id int64, track Track) error {
	if err := putTrack(ctx, tx, track); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO playlist_tracks(playlist_id,track_id,position)
		VALUES (?, ?, (SELECT coalesce(max(position)+1,0) FROM playlist_tracks WHERE playlist_id = ?))
		ON CONFLICT(playlist_id,track_id) DO NOTHING`, id, track.ID, id)
	return err
}

// AddTrack saves metadata and inserts a track once at the end of a playlist.
func (s *Store) AddTrack(ctx context.Context, name string, track Track) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	id, err := playlistID(ctx, tx, name)
	if err != nil {
		return err
	}
	if err := appendTrack(ctx, tx, id, track); err != nil {
		return err
	}
	if err := queueOffline(ctx, tx, id); err != nil {
		return err
	}
	return tx.Commit()
}

// RemoveTrack removes only the association and compacts the remaining positions.
func (s *Store) RemoveTrack(ctx context.Context, name, track string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	id, err := playlistID(ctx, tx, name)
	if err != nil {
		return err
	}
	var position int
	err = tx.QueryRowContext(ctx, `
		DELETE FROM playlist_tracks WHERE playlist_id = ? AND track_id = ? RETURNING position`, id, track).Scan(&position)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE playlist_tracks SET position = position - 1 WHERE playlist_id = ? AND position > ?`, id, position); err != nil {
		return err
	}
	if err := pruneQueue(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// DeletePlaylist removes a playlist and its track associations without deleting tracks or audio files.
func (s *Store) DeletePlaylist(ctx context.Context, name string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, "DELETE FROM playlists WHERE name = ?", name)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrNotFound
	}
	if err := pruneQueue(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}
