package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/kaset-player/kaset/internal/library"
	"github.com/kaset-player/kaset/internal/youtube"
)

// ImportPlaylist imports a YouTube playlist and processes requested offline downloads.
func (s *Service) ImportPlaylist(ctx context.Context, input, name string, offline bool) (string, error) {
	id, err := youtube.PlaylistID(input)
	if err != nil {
		return "", err
	}
	playlist, err := s.youtube.Playlist(ctx, id)
	if err != nil {
		return "", err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = strings.TrimSpace(playlist.Title)
		if name == "" {
			name = id
		}
	}
	db, err := openLibrary(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = db.Close() }()
	if err := db.Import(ctx, name, id, offline, tracksFromResults(playlist.Entries)); err != nil {
		return "", fmt.Errorf("playlist içe aktarılamadı %q: %w", name, err)
	}
	return name, s.downloadOffline(ctx, db, name)
}

// SyncPlaylist appends new remote tracks and reports absences.
func (s *Service) SyncPlaylist(ctx context.Context, name string) (library.SyncReport, error) {
	db, err := openLibrary(ctx)
	if err != nil {
		return library.SyncReport{}, err
	}
	defer func() { _ = db.Close() }()
	id, err := db.RemoteID(ctx, name)
	if err != nil {
		return library.SyncReport{}, fmt.Errorf("YouTube playlist %q: %w", name, err)
	}
	playlist, err := s.youtube.Playlist(ctx, id)
	if err != nil {
		return library.SyncReport{}, err
	}
	report, err := db.Sync(ctx, name, tracksFromResults(playlist.Entries))
	if err != nil {
		return report, err
	}
	return report, s.downloadOffline(ctx, db, name)
}

// SetPlaylistOffline changes offline mode and processes eligible downloads.
func (s *Service) SetPlaylistOffline(ctx context.Context, name string, offline bool) error {
	db, err := openLibrary(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if err := db.SetOffline(ctx, name, offline); err != nil {
		return fmt.Errorf("playlist offline ayarı %q: %w", name, err)
	}
	if offline {
		return s.downloadOffline(ctx, db, name)
	}
	return nil
}

func (s *Service) downloadOffline(ctx context.Context, db *library.Store, name string) error {
	ids, err := db.PendingOffline(ctx, name)
	if err != nil || len(ids) == 0 {
		return err
	}
	prefs, err := s.Preferences()
	if err != nil {
		return err
	}
	jobs := make(chan string, len(ids))
	for _, id := range ids {
		jobs <- id
	}
	close(jobs)
	failures := make(chan error, len(ids))
	var workers sync.WaitGroup
	for range min(prefs.MaxDownloads, len(ids)) {
		workers.Go(func() {
			for id := range jobs {
				if ctx.Err() != nil {
					return
				}
				if _, err := s.Download(ctx, id, ""); err != nil {
					failures <- fmt.Errorf("%s: %w", id, err)
				}
			}
		})
	}
	workers.Wait()
	close(failures)
	err = ctx.Err()
	for failure := range failures {
		err = errors.Join(err, failure)
	}
	if err != nil {
		return fmt.Errorf("playlist kaydedildi, bazı offline indirmeler tamamlanamadı: %w", err)
	}
	return nil
}

func tracksFromResults(results []youtube.Result) []library.Track {
	tracks := make([]library.Track, 0, len(results))
	for _, r := range results {
		tracks = append(tracks, savedTrack(r))
	}
	return tracks
}

// ExportPlaylist writes an extended M3U using local paths when available.
func (s *Service) ExportPlaylist(ctx context.Context, name string, out io.Writer) error {
	db, err := openLibrary(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	tracks, err := db.PlaylistTracks(ctx, name)
	if err != nil {
		return fmt.Errorf("playlist dışa aktar %q: %w", name, err)
	}
	var content strings.Builder
	content.WriteString("#EXTM3U\n")
	line := strings.NewReplacer("\n", " ", "\r", " ")
	for _, t := range tracks {
		title := t.Title
		if t.Artist != "" {
			title = t.Artist + " - " + title
		}
		source := playbackSource(t.ID, t.Path)
		if strings.ContainsAny(source, "\r\n") {
			source = youtube.WatchURL(t.ID)
		}
		fmt.Fprintf(&content, "#EXTINF:%d,%s\n%s\n", int(t.Duration), line.Replace(title), source)
	}
	_, err = io.WriteString(out, content.String())
	return err
}
