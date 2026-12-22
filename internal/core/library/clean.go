package library

import (
	"context"
	"database/sql"
	"errors"
)

// Orphan is a downloaded file with no playlist references.
type Orphan struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

const unreferenced = ` NOT EXISTS (SELECT 1 FROM playlist_tracks WHERE track_id=tracks.id)`

// Orphans lists downloaded tracks that are absent from all playlists.
// Local user-owned tracks are never considered orphans.
func (s *Store) Orphans(ctx context.Context) ([]Orphan, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,file_path FROM tracks
		WHERE file_path IS NOT NULL AND source != 'local' AND`+unreferenced+` ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := []Orphan{}
	for rows.Next() {
		var item Orphan
		if err := rows.Scan(&item.ID, &item.Path); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// CleanOrphan rechecks references and removes the file while holding a write transaction.
func (s *Store) CleanOrphan(ctx context.Context, item Orphan, remove func(string) error) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var path string
	err = tx.QueryRowContext(ctx, `SELECT file_path FROM tracks WHERE id=? AND file_path=? AND source != 'local' AND`+unreferenced, item.ID, item.Path).Scan(&path)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := remove(path); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM downloads WHERE track_id=?", item.ID); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE tracks SET file_path=NULL, downloaded_at=NULL WHERE id=?", item.ID); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
