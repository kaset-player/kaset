package library

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// AddLocalFolder registers a canonical folder path for local media scanning.
func (s *Store) AddLocalFolder(ctx context.Context, path string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO local_folders(path) VALUES (?)
		ON CONFLICT(path) DO NOTHING`, path)
	return err
}

// RemoveLocalFolder unregisters a configured local media folder.
func (s *Store) RemoveLocalFolder(ctx context.Context, path string) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM local_folders WHERE path = ?", path)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// LocalFolders returns all configured local media folders in alphabetical order.
func (s *Store) LocalFolders(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT path FROM local_folders ORDER BY path")
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	folders := []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		folders = append(folders, p)
	}
	return folders, rows.Err()
}

// UpsertLocalTrack inserts or updates a scanned local audio track.
// If size or modification time changed, any cached SHA-256 digest is cleared.
func (s *Store) UpsertLocalTrack(ctx context.Context, t Track) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO tracks(
			id, title, artist, album, duration_sec, thumb_path, file_path,
			source, file_size, file_mtime, missing
		) VALUES (?, ?, ?, ?, ?, ?, ?, 'local', ?, ?, 0)
		ON CONFLICT(id) DO UPDATE SET
			title = excluded.title,
			artist = excluded.artist,
			album = excluded.album,
			duration_sec = excluded.duration_sec,
			thumb_path = excluded.thumb_path,
			file_path = excluded.file_path,
			source = 'local',
			sha256 = CASE
				WHEN coalesce(tracks.file_size, -1) != excluded.file_size
				  OR coalesce(tracks.file_mtime, -1) != excluded.file_mtime
				THEN NULL
				ELSE tracks.sha256
			END,
			file_size = excluded.file_size,
			file_mtime = excluded.file_mtime,
			missing = 0`,
		t.ID, t.Title, t.Artist, t.Album, t.Duration, t.ThumbPath, t.Path,
		t.FileSize, t.FileMtime,
	)
	return err
}

// MarkMissingLocalTracks updates the missing flag for all local tracks based on
// the set of file paths observed during a full scan across all configured folders.
// Returns the number of tracks currently marked missing.
func (s *Store) MarkMissingLocalTracks(ctx context.Context, seenPaths map[string]bool) (int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(ctx, `
		SELECT id, coalesce(file_path, ''), coalesce(missing, 0)
		FROM tracks WHERE source = 'local'`)
	if err != nil {
		return 0, err
	}
	type row struct {
		id      string
		path    string
		missing int
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.path, &r.missing); err != nil {
			_ = rows.Close()
			return 0, err
		}
		all = append(all, r)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	missingCount := 0
	for _, r := range all {
		wantMissing := 1
		if seenPaths[r.path] {
			wantMissing = 0
		}
		if wantMissing == 1 {
			missingCount++
		}
		if r.missing != wantMissing {
			if _, err := tx.ExecContext(ctx, "UPDATE tracks SET missing = ? WHERE id = ?", wantMissing, r.id); err != nil {
				return 0, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return missingCount, nil
}

// LocalTracks lists indexed local audio tracks.
func (s *Store) LocalTracks(ctx context.Context, includeMissing bool) ([]Track, error) {
	query := `
		SELECT id, title, coalesce(artist,''), coalesce(album,''), coalesce(duration_sec,0),
			coalesce(thumbnail_url,''), coalesce(thumb_path,''), coalesce(file_path,''),
			coalesce(source,'local'), coalesce(file_size,0), coalesce(file_mtime,0),
			coalesce(sha256,''), coalesce(missing,0)
		FROM tracks WHERE source = 'local'`
	if !includeMissing {
		query += " AND missing = 0"
	}
	query += " ORDER BY artist COLLATE NOCASE, album COLLATE NOCASE, title COLLATE NOCASE, id"
	return s.scanLocalTracks(ctx, query)
}

// SearchLocalTracks searches non-missing local tracks by title, artist, or album.
func (s *Store) SearchLocalTracks(ctx context.Context, query string) ([]Track, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return s.LocalTracks(ctx, false)
	}
	like := "%" + strings.ToLower(q) + "%"
	return s.scanLocalTracks(ctx, `
		SELECT id, title, coalesce(artist,''), coalesce(album,''), coalesce(duration_sec,0),
			coalesce(thumbnail_url,''), coalesce(thumb_path,''), coalesce(file_path,''),
			coalesce(source,'local'), coalesce(file_size,0), coalesce(file_mtime,0),
			coalesce(sha256,''), coalesce(missing,0)
		FROM tracks
		WHERE source = 'local' AND missing = 0
		  AND (lower(title) LIKE ? OR lower(coalesce(artist,'')) LIKE ? OR lower(coalesce(album,'')) LIKE ?)
		ORDER BY title COLLATE NOCASE, id`, like, like, like)
}

func (s *Store) scanLocalTracks(ctx context.Context, query string, args ...any) ([]Track, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	list := []Track{}
	for rows.Next() {
		var t Track
		var missing int
		if err := rows.Scan(
			&t.ID, &t.Title, &t.Artist, &t.Album, &t.Duration,
			&t.Thumbnail, &t.ThumbPath, &t.Path,
			&t.Source, &t.FileSize, &t.FileMtime,
			&t.SHA256, &missing,
		); err != nil {
			return nil, err
		}
		t.Missing = missing != 0
		list = append(list, t)
	}
	return list, rows.Err()
}

// UpdateTrackSHA256 caches the computed SHA-256 content digest for a track.
func (s *Store) UpdateTrackSHA256(ctx context.Context, id, sum string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE tracks SET sha256 = ? WHERE id = ?", sum, id)
	return err
}

// SaveLocalMatchApproval remembers a user-approved probable local match.
func (s *Store) SaveLocalMatchApproval(ctx context.Context, remoteKey, trackID string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO local_match_approvals(remote_key, track_id) VALUES (?, ?)
		ON CONFLICT(remote_key) DO UPDATE SET track_id = excluded.track_id, approved_at = CURRENT_TIMESTAMP`,
		remoteKey, trackID)
	return err
}

// LocalMatchApproval looks up a previously approved local track ID for a remote descriptor key.
func (s *Store) LocalMatchApproval(ctx context.Context, remoteKey string) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, "SELECT track_id FROM local_match_approvals WHERE remote_key = ?", remoteKey).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}
