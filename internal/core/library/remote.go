package library

import (
	"context"
	"database/sql"
	"errors"
)

// SyncReport describes additions and remote absences retained locally.
type SyncReport struct {
	Added   int      `json:"added"`
	Missing []string `json:"missing"`
}

// Import saves the playlist and schedules its missing offline tracks atomically.
func (s *Store) Import(ctx context.Context, name, remote string, offline bool, tracks []Track) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var id int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO playlists(name,source,youtube_id,offline) VALUES (?,'youtube',?,?) RETURNING id`,
		name, remote, offline).Scan(&id)
	if err != nil {
		return err
	}
	for _, track := range tracks {
		if err := appendTrack(ctx, tx, id, track); err != nil {
			return err
		}
	}
	if err := queueOffline(ctx, tx, id); err != nil {
		return err
	}
	return tx.Commit()
}

// RemoteID finds the source identifier for an imported playlist.
func (s *Store) RemoteID(ctx context.Context, name string) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, "SELECT youtube_id FROM playlists WHERE name=? AND source='youtube'", name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return id, err
}

// Sync appends tracks absent locally and reports local tracks absent remotely.
func (s *Store) Sync(ctx context.Context, name string, tracks []Track) (SyncReport, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SyncReport{}, err
	}
	defer func() { _ = tx.Rollback() }()
	id, err := playlistID(ctx, tx, name)
	if err != nil {
		return SyncReport{}, err
	}
	rows, err := tx.QueryContext(ctx, "SELECT track_id FROM playlist_tracks WHERE playlist_id=? ORDER BY position", id)
	if err != nil {
		return SyncReport{}, err
	}
	var order []string
	local := make(map[string]bool)
	for rows.Next() {
		var track string
		if err := rows.Scan(&track); err != nil {
			_ = rows.Close()
			return SyncReport{}, err
		}
		order = append(order, track)
		local[track] = true
	}
	if err := rows.Close(); err != nil {
		return SyncReport{}, err
	}
	if err := rows.Err(); err != nil {
		return SyncReport{}, err
	}
	report := SyncReport{Missing: []string{}}
	remote := make(map[string]bool, len(tracks))
	for _, track := range tracks {
		remote[track.ID] = true
		if local[track.ID] {
			continue
		}
		if err := appendTrack(ctx, tx, id, track); err != nil {
			return SyncReport{}, err
		}
		local[track.ID] = true
		report.Added++
	}
	for _, track := range order {
		if !remote[track] {
			report.Missing = append(report.Missing, track)
		}
	}
	if err := queueOffline(ctx, tx, id); err != nil {
		return SyncReport{}, err
	}
	return report, tx.Commit()
}

// SetOffline updates a playlist and its pending download requests.
func (s *Store) SetOffline(ctx context.Context, name string, offline bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	id, err := playlistID(ctx, tx, name)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE playlists SET offline=? WHERE id=?", offline, id); err != nil {
		return err
	}
	if offline {
		if err := queueOffline(ctx, tx, id); err != nil {
			return err
		}
	} else if err := pruneQueue(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

func queueOffline(ctx context.Context, tx *sql.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO downloads(track_id,status)
		SELECT pt.track_id,'queued' FROM playlist_tracks pt
		JOIN playlists p ON p.id=pt.playlist_id JOIN tracks t ON t.id=pt.track_id
		WHERE p.id=? AND p.offline=1 AND t.file_path IS NULL
		ON CONFLICT(track_id) DO UPDATE SET status='queued', error=NULL, updated_at=CURRENT_TIMESTAMP
		WHERE downloads.status IN ('failed','done')`, id)
	return err
}

func pruneQueue(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `
		DELETE FROM downloads WHERE status='queued' AND NOT EXISTS (
			SELECT 1 FROM playlist_tracks pt JOIN playlists p ON p.id=pt.playlist_id
			WHERE pt.track_id=downloads.track_id AND p.offline=1)`)
	return err
}

// PendingOffline returns unfinished downloads requested by the named offline playlist.
func (s *Store) PendingOffline(ctx context.Context, name string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT pt.track_id FROM playlist_tracks pt JOIN playlists p ON p.id=pt.playlist_id
		JOIN tracks t ON t.id=pt.track_id JOIN downloads d ON d.track_id=pt.track_id
		WHERE p.name=? AND p.offline=1 AND t.file_path IS NULL AND d.status IN ('queued','running','failed')
		ORDER BY pt.position`, name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
