package app

import (
	"context"

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/library"
	"github.com/kaset-player/kaset/internal/core/localmedia"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

func (s *Service) openLibrary(ctx context.Context) (*library.Store, error) {
	paths, err := config.ResolvePaths()
	if err != nil {
		return nil, err
	}
	if err := ensureAppData(ctx, paths, s.Frontend()); err != nil {
		return nil, err
	}
	return library.Open(ctx, paths.Library)
}

func openLibrary(ctx context.Context) (*library.Store, error) {
	paths, err := config.ResolvePaths()
	if err != nil {
		return nil, err
	}
	if err := ensureAppData(ctx, paths, FrontendTUI); err != nil {
		return nil, err
	}
	return library.Open(ctx, paths.Library)
}

func savedTrack(result youtube.Result) library.Track {
	return library.Track{
		ID: result.ID, Title: result.Title, Artist: result.Artist,
		Duration: result.Duration, Thumbnail: result.Thumbnail,
	}
}

// CreatePlaylist creates an empty local playlist.
func (s *Service) CreatePlaylist(ctx context.Context, name string) error {
	db, err := openLibrary(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if err := db.CreatePlaylist(ctx, name); err != nil {
		return i18n.Errorf("app.playlist_create", name, err)
	}
	return nil
}

// Playlists lists local library playlists.
func (s *Service) Playlists(ctx context.Context) ([]library.Playlist, error) {
	db, err := openLibrary(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	return db.Playlists(ctx)
}

// AddToPlaylist looks up a video or indexed local track and saves it to a playlist.
func (s *Service) AddToPlaylist(ctx context.Context, name, input string) error {
	if localmedia.IsLocalID(input) {
		db, err := s.openLibrary(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = db.Close() }()
		localTrack, err := db.TrackByID(ctx, input)
		if err != nil {
			return i18n.Errorf("app.playlist_add", name, err)
		}
		tracks, err := db.PlaylistTracks(ctx, name)
		if err != nil {
			return i18n.Errorf("app.playlist_add", name, err)
		}
		for _, track := range tracks {
			if track.ID == input {
				return nil
			}
		}
		if err := db.AddTrack(ctx, name, localTrack); err != nil {
			return i18n.Errorf("app.playlist_add_track", name, err)
		}
		return nil
	}
	id, err := youtube.VideoID(input)
	if err != nil {
		return err
	}
	db, err := s.openLibrary(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	tracks, err := db.PlaylistTracks(ctx, name)
	if err != nil {
		return i18n.Errorf("app.playlist_add", name, err)
	}
	for _, track := range tracks {
		if track.ID == id {
			return s.downloadOffline(ctx, db, name)
		}
	}
	result, err := s.youtube.Metadata(ctx, id)
	if err != nil {
		return err
	}
	if err := db.AddTrack(ctx, name, savedTrack(result)); err != nil {
		return i18n.Errorf("app.playlist_add_track", name, err)
	}
	return s.downloadOffline(ctx, db, name)
}

// RemoveFromPlaylist removes a video or local track association from a playlist.
func (s *Service) RemoveFromPlaylist(ctx context.Context, name, input string) error {
	id := input
	if !localmedia.IsLocalID(input) {
		var err error
		id, err = youtube.VideoID(input)
		if err != nil {
			return err
		}
	}
	db, err := s.openLibrary(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if err := db.RemoveTrack(ctx, name, id); err != nil {
		return i18n.Errorf("app.playlist_remove", name, err)
	}
	return nil
}

// DeletePlaylist deletes a saved playlist without removing downloaded or local audio files.
func (s *Service) DeletePlaylist(ctx context.Context, name string) error {
	db, err := s.openLibrary(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	return db.DeletePlaylist(ctx, name)
}

// TrackBadges returns sets of downloaded YouTube track IDs and indexed local track IDs.
func (s *Service) TrackBadges(ctx context.Context) (downloaded map[string]bool, local map[string]bool, err error) {
	db, err := s.openLibrary(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = db.Close() }()
	tracks, err := db.DownloadedTracks(ctx)
	if err != nil {
		return nil, nil, err
	}
	downloaded = make(map[string]bool, len(tracks))
	local = make(map[string]bool)
	for _, tr := range tracks {
		if tr.Source == "local" || localmedia.IsLocalID(tr.ID) {
			local[tr.ID] = true
		} else {
			downloaded[tr.ID] = true
		}
	}
	return downloaded, local, nil
}
