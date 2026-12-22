package app

import (
	"context"
	"errors"
	"os"
	"slices"
	"time"

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/library"
	"github.com/kaset-player/kaset/internal/core/localmedia"
	"github.com/kaset-player/kaset/internal/core/player"
	"github.com/kaset-player/kaset/internal/core/queue"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

// PlaybackQueue is an ordered collection of YouTube results.
type PlaybackQueue = queue.Queue[youtube.Result]

// Playback is one cancellable interactive playback session backed by a player.Player.
type Playback struct {
	player   player.Player
	ended    chan error
	controls chan string
	seeks    chan struct{}
}

func newPlayback(p player.Player) *Playback {
	pb := &Playback{
		player:   p,
		ended:    make(chan error, 1),
		controls: make(chan string, 1),
		seeks:    make(chan struct{}, 1),
	}
	events := p.Events()
	if events == nil {
		close(pb.ended)
		return pb
	}
	go func() {
		defer close(pb.ended)
		sentEnd := false
		for ev := range events {
			switch ev.Kind {
			case player.EventControl:
				select {
				case pb.controls <- ev.Control:
				default:
				}
			case player.EventSeek:
				select {
				case pb.seeks <- struct{}{}:
				default:
				}
			case player.EventEnded:
				if !sentEnd {
					sentEnd = true
					pb.ended <- ev.Err
				}
			}
		}
	}()
	return pb
}

// StartPlayback starts the locally available copy of a video or streams it.
func (s *Service) StartPlayback(ctx context.Context, id string, volume int) (*Playback, error) {
	return s.StartPlaybackAt(ctx, id, volume, PlaybackMode{})
}

// PlaybackMode describes the local display and resume state.
type PlaybackMode struct {
	Video, Paused bool
	Position      float64
}

// StartPlaybackAt starts playback with the requested local display and resume state.
func (s *Service) StartPlaybackAt(ctx context.Context, id string, volume int, mode PlaybackMode) (*Playback, error) {
	return s.startPlayback(ctx, id, volume, mode, false, "")
}

func (s *Service) startPlayback(ctx context.Context, id string, volume int, mode PlaybackMode, syncRoom bool, cachedPath string) (*Playback, error) {
	if localmedia.IsLocalID(id) {
		return s.startLocalPlayback(ctx, id, volume, mode, syncRoom)
	}
	valid, err := youtube.VideoID(id)
	if err != nil {
		return nil, err
	}
	db, err := openLibrary(ctx)
	if err != nil {
		return nil, err
	}
	track, err := db.TrackByID(ctx, valid)
	_ = db.Close()
	if err != nil && !errors.Is(err, library.ErrNotFound) {
		return nil, err
	}
	settings, err := loadSettings()
	if err != nil {
		return nil, err
	}
	source := playbackSource(valid, track.Path)
	if mode.Video {
		source = youtube.WatchURL(valid)
	} else if !regularFile(track.Path) && regularFile(cachedPath) {
		source = cachedPath
	}
	return s.startPlaybackSource(ctx, source, volume, mode, syncRoom, false, false, settings)
}

func (s *Service) startLocalPlayback(ctx context.Context, id string, volume int, mode PlaybackMode, syncRoom bool) (*Playback, error) {
	db, err := openLibrary(ctx)
	if err != nil {
		return nil, err
	}
	track, err := db.TrackByID(ctx, id)
	_ = db.Close()
	if err != nil {
		return nil, i18n.Errorf("app.local_track_not_found_err", err)
	}
	if track.Missing || !regularFile(track.Path) {
		return nil, i18n.Err("app.local_file_missing")
	}
	if !localmedia.IsAllowedExtension(track.Path) {
		return nil, localmedia.ErrUnsupportedFormat
	}
	settings, err := loadSettings()
	if err != nil {
		return nil, err
	}
	mode.Video = false
	return s.startPlaybackSource(ctx, track.Path, volume, mode, syncRoom, false, true, settings)
}

func (s *Service) startPlaybackSource(
	ctx context.Context,
	source string,
	volume int,
	mode PlaybackMode,
	syncRoom, external, localOnly bool,
	settings config.Settings,
) (*Playback, error) {
	dir, err := config.NewRuntimeDir()
	if err != nil {
		return nil, err
	}
	opts := playerOptionsFromSettings(settings, mode, volume, syncRoom, external, localOnly, dir)
	p, err := s.startPlayer(ctx, opts)
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, err
	}
	pb := newPlayback(p)
	if err := p.SetVolume(ctx, volume); err != nil {
		pb.Close()
		_ = os.RemoveAll(dir)
		return nil, err
	}
	if err := p.Load(ctx, source); err != nil {
		pb.Close()
		_ = os.RemoveAll(dir)
		if localOnly {
			return nil, i18n.Errorf("app.local_playback_start", err)
		}
		return nil, i18n.Errorf("app.playback_start", err)
	}
	return pb, nil
}

func playerOptionsFromSettings(
	settings config.Settings,
	mode PlaybackMode,
	volume int,
	syncRoom, external, localOnly bool,
	dir string,
) player.Options {
	return player.Options{
		RuntimeDir:    dir,
		OwnRuntimeDir: true,
		Video:         mode.Video && !localOnly,
		Paused:        mode.Paused,
		Position:      mode.Position,
		Volume:        volume,
		SyncRoom:      syncRoom,
		LocalOnly:     localOnly,
		External:      external,
		Equalizer:     settings.Player.Equalizer,
		ExtraArgs:     slices.Clone(settings.Player.ExtraArgs),
	}
}

// Wait blocks until playback finishes or ctx is canceled.
func (p *Playback) Wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err, ok := <-p.ended:
		if !ok {
			return nil
		}
		return err
	}
}

// Close shuts down the underlying player backend.
func (p *Playback) Close() {
	if p != nil && p.player != nil {
		_ = p.player.Close()
	}
}

// RefreshState queries and updates the current playback state from the backend.
func (p *Playback) RefreshState(ctx context.Context) (player.PlayerState, error) {
	return p.player.RefreshState(ctx)
}

// State returns the latest cached playback state snapshot.
func (p *Playback) State() player.PlayerState {
	return p.player.State()
}

// Position returns the current playback position in seconds.
func (p *Playback) Position(ctx context.Context) (float64, error) {
	st, err := p.player.RefreshState(ctx)
	return st.Position, err
}

// Pause sets whether playback is paused.
func (p *Playback) Pause(ctx context.Context, paused bool) error {
	return p.player.SetPaused(ctx, paused)
}

// Seek changes the playback position by seconds.
func (p *Playback) Seek(ctx context.Context, seconds int) error {
	return p.player.Seek(ctx, float64(seconds))
}

// SeekTo moves playback to an absolute position in seconds.
func (p *Playback) SeekTo(ctx context.Context, seconds float64) error {
	return p.player.SeekTo(ctx, seconds)
}

// ShowText displays OSD text when supported by the active player backend.
func (p *Playback) ShowText(ctx context.Context, text string, duration time.Duration) error {
	return p.player.ShowText(ctx, text, duration)
}

// WaitReady waits until the player backend has loaded the media and can report its position.
func (p *Playback) WaitReady(ctx context.Context, video bool) error {
	waitCtx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	ticker := time.NewTicker(40 * time.Millisecond)
	defer ticker.Stop()
	for {
		if st, err := p.player.RefreshState(waitCtx); err == nil && st.Loaded {
			if !video || st.Seekable || st.Duration > 0 {
				return nil
			}
		}
		select {
		case <-waitCtx.Done():
			return waitCtx.Err()
		case <-ticker.C:
		}
	}
}

// Volume sets the playback volume.
func (p *Playback) Volume(ctx context.Context, volume int) error {
	return p.player.SetVolume(ctx, volume)
}

// PlaylistResults returns an ordered playlist in the same form as search results.
func (s *Service) PlaylistResults(ctx context.Context, name string) ([]youtube.Result, error) {
	db, err := openLibrary(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	tracks, err := db.PlaylistTracks(ctx, name)
	if err != nil {
		return nil, err
	}
	return resultsFromTracks(tracks), nil
}

// LibraryResults returns all downloaded tracks.
func (s *Service) LibraryResults(ctx context.Context) ([]youtube.Result, error) {
	db, err := openLibrary(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	tracks, err := db.DownloadedTracks(ctx)
	if err != nil {
		return nil, err
	}
	return resultsFromTracks(tracks), nil
}

func resultsFromTracks(tracks []library.Track) []youtube.Result {
	results := make([]youtube.Result, 0, len(tracks))
	for _, track := range tracks {
		watchURL := youtube.WatchURL(track.ID)
		if track.Source == "local" || localmedia.IsLocalID(track.ID) {
			watchURL = ""
		}
		results = append(results, youtube.Result{
			ID: track.ID, Title: track.Title, Artist: track.Artist,
			Duration: track.Duration, Thumbnail: track.Thumbnail, URL: watchURL,
		})
	}
	return results
}
