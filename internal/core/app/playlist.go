package app

import (
	"context"

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/library"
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

// AddToPlaylist looks up a video and saves it to a playlist.
func (s *Service) AddToPlaylist(ctx context.Context, name, input string) error {
	id, err := youtube.VideoID(input)
	if err != nil {
		return err
	}
	db, err := openLibrary(ctx)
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

// RemoveFromPlaylist removes a video association.
func (s *Service) RemoveFromPlaylist(ctx context.Context, name, input string) error {
	id, err := youtube.VideoID(input)
	if err != nil {
		return err
	}
	db, err := openLibrary(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if err := db.RemoveTrack(ctx, name, id); err != nil {
		return i18n.Errorf("app.playlist_remove", name, err)
	}
	return nil
}
