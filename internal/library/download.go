package library

import (
	"context"
	"database/sql"
	"errors"
)

// TrackByID returns a known track and any recorded download path.
func (s *Store) TrackByID(ctx context.Context, id string) (Track, error) {
	var t Track
	err := s.db.QueryRowContext(ctx, `
		SELECT id,title,coalesce(artist,''),coalesce(duration_sec,0),coalesce(thumbnail_url,''),coalesce(file_path,'')
		FROM tracks WHERE id = ?`, id).Scan(&t.ID, &t.Title, &t.Artist, &t.Duration, &t.Thumbnail, &t.Path)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return t, err
}

// BeginDownload records an attempt, preserving any existing track metadata.
func (s *Store) BeginDownload(ctx context.Context, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "INSERT INTO tracks(id,title) VALUES (?,?) ON CONFLICT(id) DO NOTHING", id, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO downloads(track_id,status,attempts) VALUES (?, 'running', 1)
		ON CONFLICT(track_id) DO UPDATE SET status='running', attempts=downloads.attempts+1,
			error=NULL, updated_at=CURRENT_TIMESTAMP`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// FinishDownload saves the finalized path and updates download state atomically.
func (s *Store) FinishDownload(ctx context.Context, t Track) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := putTrack(ctx, tx, t); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE tracks SET file_path=?, downloaded_at=CURRENT_TIMESTAMP WHERE id=?", t.Path, t.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO downloads(track_id,status) VALUES (?, 'done')
		ON CONFLICT(track_id) DO UPDATE SET status='done', error=NULL, updated_at=CURRENT_TIMESTAMP`, t.ID); err != nil {
		return err
	}
	return tx.Commit()
}

// FailDownload records the failure of a running attempt.
func (s *Store) FailDownload(ctx context.Context, id string, cause error) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE downloads SET status='failed', error=?, updated_at=CURRENT_TIMESTAMP WHERE track_id=? AND status='running'`, cause.Error(), id)
	return err
}

// DownloadedTracks lists tracks with a stored local file.
func (s *Store) DownloadedTracks(ctx context.Context) ([]Track, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,title,coalesce(artist,''),coalesce(duration_sec,0),coalesce(thumbnail_url,''),file_path
		FROM tracks WHERE file_path IS NOT NULL ORDER BY downloaded_at DESC, id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	list := []Track{}
	for rows.Next() {
		var t Track
		if err := rows.Scan(&t.ID, &t.Title, &t.Artist, &t.Duration, &t.Thumbnail, &t.Path); err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, rows.Err()
}
