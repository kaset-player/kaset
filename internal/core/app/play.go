package app

import (
	"context"
	"errors"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/kaset-player/kaset/internal/core/config"
	"github.com/kaset-player/kaset/internal/core/i18n"
	"github.com/kaset-player/kaset/internal/core/library"
	"github.com/kaset-player/kaset/internal/core/player"
	"github.com/kaset-player/kaset/internal/core/youtube"
)

// PlayFile plays a local audio file until it finishes or ctx is canceled.
func (s *Service) PlayFile(ctx context.Context, name string) error {
	path, err := filepath.Abs(name)
	if err != nil {
		return i18n.Errorf("app.path_resolve", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return i18n.Errorf("app.audio_open", err)
	}
	if !info.Mode().IsRegular() {
		return i18n.Errorf("app.regular_audio_required", name)
	}

	return s.playSources(ctx, []string{path})
}

// Play resolves a local file, a YouTube video or a saved playlist.
func (s *Service) Play(ctx context.Context, target string, shuffle bool) error {
	if regularFile(target) {
		return s.PlayFile(ctx, target)
	}
	db, err := openLibrary(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	tracks, err := db.PlaylistTracks(ctx, target)
	if errors.Is(err, library.ErrNotFound) {
		id, idErr := youtube.VideoID(target)
		if idErr != nil {
			return i18n.Errorf("app.target_not_found", target)
		}
		track, err := db.TrackByID(ctx, id)
		if err != nil && !errors.Is(err, library.ErrNotFound) {
			return err
		}
		track.ID = id
		tracks = []library.Track{track}
	} else if err != nil {
		return err
	}
	if len(tracks) == 0 {
		return i18n.Errorf("app.playlist_empty", target)
	}
	if shuffle {
		rand.Shuffle(len(tracks), func(i, j int) { tracks[i], tracks[j] = tracks[j], tracks[i] })
	}
	sources := make([]string, 0, len(tracks))
	for _, track := range tracks {
		sources = append(sources, playbackSource(track.ID, track.Path))
	}
	return s.playSources(ctx, sources)
}

func playbackSource(id, path string) string {
	if regularFile(path) {
		return path
	}
	return youtube.WatchURL(id)
}

func (s *Service) playSources(ctx context.Context, sources []string) error {
	dir, err := config.NewRuntimeDir()
	if err != nil {
		return i18n.Errorf("app.mpv_socket_dir", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	settings, err := loadSettings()
	if err != nil {
		return err
	}
	session, err := player.Start(ctx, filepath.Join(dir, "mpv.sock"), playerArgs(settings)...)
	if err != nil {
		return err
	}
	defer session.Close()
	p := player.New(session)
	if err := p.Volume(ctx, settings.Player.Volume); err != nil {
		return err
	}

	mediaCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	states := make(chan MediaState, 1)
	actions := make(chan MediaAction, 16)
	go func() {
		_ = RunMedia(mediaCtx, states, func(action MediaAction) {
			select {
			case actions <- action:
			case <-mediaCtx.Done():
			}
		})
	}()
	for i, source := range sources {
		if err := p.Load(ctx, source); err != nil {
			return err
		}
		state := MediaState{
			ID: strconv.Itoa(i + 1), Title: filepath.Base(source), Volume: settings.Player.Volume,
			Status: "Playing", CanPlay: true, CanSeek: true,
		}
		if id, err := youtube.VideoID(source); err == nil {
			state.ID, state.Title = id, id
		}
		stop, err := awaitPlayback(ctx, session, p, &state, states, actions)
		settings.Player.Volume = state.Volume
		if err != nil || stop {
			return err
		}
	}
	return nil
}

func awaitPlayback(ctx context.Context, session *player.Session, p *player.Player, state *MediaState, states chan MediaState, actions <-chan MediaAction) (bool, error) {
	wait, cancel := context.WithCancel(ctx)
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- session.Wait(wait) }()
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-states:
		default:
		}
		states <- *state
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case err := <-finished:
			return false, err
		case <-ticker.C:
			read, stop := context.WithTimeout(ctx, 300*time.Millisecond)
			if pos, err := p.Position(read); err == nil {
				state.Position = pos
			}
			stop()
		case action := <-actions:
			switch action.Name {
			case "stop":
				return true, nil
			case "play", "pause", "toggle":
				paused := action.Name == "pause" || action.Name == "toggle" && state.Status != "Paused"
				if p.SetPaused(ctx, paused) == nil {
					state.Status = "Playing"
					if paused {
						state.Status = "Paused"
					}
				}
			case "seek":
				_ = p.Seek(ctx, int(action.Value))
			case "volume":
				volume := int(action.Value*100 + 0.5)
				if p.Volume(ctx, volume) == nil {
					state.Volume = volume
				}
			}
		}
	}
}
